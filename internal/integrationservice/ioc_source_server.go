package integrationservice

import (
	"context"
	"crypto/x509"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/types/known/timestamppb"

	integrationv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/integrationservice/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/integrationservicecontract"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/outbound"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
	"github.com/duongbui234/edr-server-go/internal/platform/secretbox"
)

const (
	// iocSaveLookup là hạn phân giải tên lúc lưu, trong 5 giây mà API Gateway cho cả lời gọi.
	iocSaveLookup = 2 * time.Second
	// iocTestDeadline là hạn của cả RPC kéo thử, ngắn hơn 45 giây của API Gateway (mục 39.7).
	iocTestDeadline = 40 * time.Second
	// iocTestHold là thời gian giữ việc của một lần kéo thử. Tiến trình chết giữa chừng thì
	// nguồn tự được nhả sau đó.
	iocTestHold = 60 * time.Second
	// iocTestSlots là số lần kéo thử chạy cùng lúc trong một bản service: với server trả dữ liệu
	// lớn, mỗi lần giữ tới hàng trăm MiB (trần tổng byte, mục 37.4), nên bấm liền nhiều nguồn
	// không được cộng dồn không giới hạn (Đ48).
	iocTestSlots = 2
)

// iocSourceAdmin phục vụ IocSourceService trên cùng Server với các RPC cấu hình khác. RPC thêm vào
// hợp đồng mà chưa làm thì rơi về UnimplementedIocSourceServiceServer, trả UNIMPLEMENTED.
type iocSourceAdmin struct {
	integrationv1.UnimplementedIocSourceServiceServer
	*Server
}

// ListIocSources trả cấu hình mọi nguồn theo tên, không có mật khẩu, token hay bản mã của
// chúng: chỉ cờ đã lưu và còn mở được.
//
// Lỗi: PERMISSION_DENIED khi không phải Administrator, UNAVAILABLE khi không đọc được kho.
func (s iocSourceAdmin) ListIocSources(ctx context.Context, req *integrationv1.ListIocSourcesRequest) (*integrationv1.ListIocSourcesResponse, error) {
	if _, err := requireAdmin(req.GetActor()); err != nil {
		return nil, err
	}
	views, err := s.store.IocSources(ctx)
	if err != nil {
		s.log.ErrorContext(ctx, "đọc các nguồn IoC", "err", err)
		return nil, unavailable("chưa đọc được các nguồn IoC")
	}
	out := &integrationv1.ListIocSourcesResponse{}
	for _, view := range views {
		out.Sources = append(out.Sources, s.iocConfig(view.source))
	}
	return out, nil
}

// SaveIocSource khai (source_id rỗng) hoặc sửa một nguồn, cùng bản ghi kiểm toán. Không nối
// tới server TAXII: kéo thử là RPC riêng.
//
// Lỗi: PERMISSION_DENIED; INVALID_ARGUMENT kèm từng ô sai (gồm SECRET_REQUIRED khi đổi đích
// mà không nhập lại bí mật, ADDRESS_BLOCKED); NOT_FOUND; ABORTED (VERSION_CONFLICT,
// SOURCE_BUSY); ALREADY_EXISTS khi trùng tên; FAILED_PRECONDITION khi đã đủ 20 nguồn;
// UNAVAILABLE khi không ghi được kho, kiểm toán hay chưa có tệp khoá.
func (s iocSourceAdmin) SaveIocSource(ctx context.Context, req *integrationv1.SaveIocSourceRequest) (*integrationv1.SaveIocSourceResponse, error) {
	defer clear(req.GetSecret()) // Bí mật trong yêu cầu được xoá ở mọi nhánh, kể cả khi bị từ chối.
	who, err := requireAdmin(req.GetActor())
	if err != nil {
		return nil, err
	}
	request := requestID(req.GetRequestId())
	save := iocSave{create: req.GetSourceId() == "", expected: req.GetVersion()}
	action := contract.ActionIocSourceUpdate
	if save.create {
		action, save.id, save.expected = contract.ActionIocSourceCreate, uuid.New(), 0
	} else if save.id, err = sourceID(req.GetSourceId()); err != nil {
		return nil, err
	}
	// refuse ghi lời bị từ chối ngoài giao dịch đã rollback. Nguồn chưa được tạo thì không có ID.
	refuse := func(reason string, details map[string]any) {
		object := save.id
		if save.create {
			object = uuid.Nil
		}
		s.recordIocRefusal(ctx, iocEvent(who, request, action, object, reason, details))
	}
	draft, violations := parseIocDraft(req)
	if len(violations) > 0 {
		refuse("validation_failed", map[string]any{"fields": violations})
		return nil, validationError(violations)
	}
	draft.id = save.id
	host, port := draft.settings.endpoint()
	// Phân giải ngay để người khai thấy sớm; chốt thật vẫn là lúc nối (mục 37.1).
	lookup, cancel := context.WithTimeout(ctx, iocSaveLookup)
	blocked := s.dialer.Blocked(lookup, host)
	cancel()
	if blocked {
		refuse("address_blocked", map[string]any{"host": host, "port": port})
		return nil, validationError(map[string]string{"url": contract.FieldAddressBlocked})
	}
	// Đọc tệp khoá trước khi mở giao dịch: thiếu tệp thì không đụng tới database.
	var box *secretbox.Box
	if draft.secret != nil {
		if box, err = secretbox.Load(s.keyDir, s.keyVersion); err != nil {
			s.log.ErrorContext(ctx, "chưa dùng được tệp khoá để lưu bí mật", "err", err)
			return nil, unavailable("chưa lưu được bí mật")
		}
	}
	source, disabled, err := s.store.SaveIocSource(ctx, save, func(current *iocSource) (iocSource, audit.Event, error) {
		next, changed, err := draft.apply(current, func(next iocSource, plain []byte) ([]byte, string) {
			return box.Seal(plain, iocSecretAAD(next)), box.Version()
		})
		if err != nil {
			return iocSource{}, audit.Event{}, err
		}
		details := iocDetails(next)
		details["changed"] = changed
		return next, iocEvent(who, request, action, next.ID, "", details), nil
	})
	switch {
	case errors.Is(err, errSecretRequired):
		// Ghi đích người gọi định chuyển tới: đây là lúc ai đó muốn trỏ bí mật đã lưu đi nơi khác.
		refuse("secret_required", map[string]any{"host": host, "port": port})
		return nil, validationError(map[string]string{"secret": contract.FieldSecretRequired})
	case err != nil:
		return nil, s.iocError(ctx, "lưu nguồn IoC", err, refuse)
	}
	return &integrationv1.SaveIocSourceResponse{Source: s.iocConfig(source), DisabledByChange: disabled}, nil
}

// SetIocSourceEnabled bật hoặc tắt một nguồn, cùng bản ghi kiểm toán. Bật đòi URL hiện tại đã
// kéo thử được và bí mật còn mở được. Tắt giữ IoC đang có tới hạn.
//
// Lỗi: PERMISSION_DENIED; NOT_FOUND; FAILED_PRECONDITION (IOC_SOURCE_NOT_TESTED,
// SECRET_REQUIRED); ABORTED (VERSION_CONFLICT, SOURCE_BUSY); UNAVAILABLE.
func (s iocSourceAdmin) SetIocSourceEnabled(ctx context.Context, req *integrationv1.SetIocSourceEnabledRequest) (*integrationv1.SetIocSourceEnabledResponse, error) {
	who, err := requireAdmin(req.GetActor())
	if err != nil {
		return nil, err
	}
	id, err := sourceID(req.GetSourceId())
	if err != nil {
		return nil, err
	}
	request, action := requestID(req.GetRequestId()), contract.ActionIocSourceDisable
	if req.GetEnabled() {
		action = contract.ActionIocSourceEnable
	}
	version, err := s.store.SetIocSourceEnabled(ctx, id, req.GetVersion(), req.GetEnabled(), s.iocSecretReadable,
		func(source iocSource) audit.Event { return iocEvent(who, request, action, id, "", iocDetails(source)) })
	if err != nil {
		return nil, s.iocError(ctx, "bật tắt nguồn IoC", err, func(reason string, details map[string]any) {
			s.recordIocRefusal(ctx, iocEvent(who, request, action, id, reason, details))
		})
	}
	return &integrationv1.SetIocSourceEnabledResponse{Version: version}, nil
}

// iocError đổi lỗi của kho sang lỗi gRPC, ghi kiểm toán lời bị từ chối bằng refuse.
func (s *Server) iocError(ctx context.Context, what string, err error, refuse func(reason string, details map[string]any)) error {
	for _, known := range []struct {
		err     error
		code    codes.Code
		reason  string // ErrorInfo.reason mà API Gateway rẽ nhánh.
		audit   string // reason_code của kiểm toán.
		message string
	}{
		{errVersionConflict, codes.Aborted, contract.ReasonVersionConflict, "version_conflict", "cấu hình đã được người khác lưu"},
		{errSourceNotFound, codes.NotFound, contract.ReasonIocSourceNotFound, "not_found", "không có nguồn này"},
		{errSourceNameTaken, codes.AlreadyExists, contract.ReasonIocSourceNameTaken, "name_taken", "tên đã dùng cho nguồn khác"},
		{errSourceLimit, codes.FailedPrecondition, contract.ReasonIocSourceLimit, "source_limit", "đã đủ số nguồn tối đa"},
		{errSourceBusy, codes.Aborted, contract.ReasonIocSourceBusy, "source_busy", "nguồn đang bận, thử lại sau"},
		{errSourceNotTested, codes.FailedPrecondition, contract.ReasonIocSourceNotTested, "not_tested", "nguồn chưa kéo thử được"},
		{errSecretRequired, codes.FailedPrecondition, contract.CodeSecretRequired, "secret_required", "phải nhập lại mật khẩu hoặc token"},
		{errPullChanged, codes.Aborted, contract.ReasonIocPullChanged, "pull_changed", "bản kéo đang chờ đã đổi"},
	} {
		if errors.Is(err, known.err) {
			refuse(known.audit, nil)
			return rpcerr.New(known.code, contract.Domain, known.reason, known.message)
		}
	}
	s.log.ErrorContext(ctx, what, "err", err)
	return unavailable("chưa " + what + " được")
}

// sourceID đọc ID nguồn từ yêu cầu; sai khuôn cũng là không có nguồn đó.
func sourceID(value string) (uuid.UUID, error) {
	id, err := uuid.Parse(value)
	if err != nil {
		return uuid.Nil, rpcerr.New(codes.NotFound, contract.Domain, contract.ReasonIocSourceNotFound, "không có nguồn này")
	}
	return id, nil
}

// iocConfig dựng cấu hình mà Administrator đọc được.
func (s *Server) iocConfig(source iocSource) *integrationv1.IocSourceConfig {
	return &integrationv1.IocSourceConfig{
		SourceId: source.ID.String(),
		Version:  source.Version,
		Settings: &integrationv1.IocSourceSettings{
			Name:            source.Name,
			Url:             source.URL,
			AuthKind:        contract.IocAuthOf(source.AuthKind),
			Username:        source.Username,
			IntervalSeconds: uint32(source.IntervalSeconds), // #nosec G115 -- CHECK của bảng giữ trong 900–86400.
			ValidityDays:    uint32(source.ValidityDays),    // #nosec G115 -- 1–365.
			SeveritySha256:  uint32(source.SeveritySHA256),  // #nosec G115 -- 2–5.
			SeveritySha1:    uint32(source.SeveritySHA1),    // #nosec G115 -- 2–5.
			SeverityMd5:     uint32(source.SeverityMD5),     // #nosec G115 -- 2–5.
			SeverityIp:      uint32(source.SeverityIP),      // #nosec G115 -- 2–5.
			MaxIocs:         uint32(source.MaxIocs),         // #nosec G115 -- 1–40000.
		},
		Ca:             certificateInfos(source.CAPEM),
		HasSecret:      source.Sealed != nil,
		SecretReadable: s.iocSecretReadable(source),
	}
}

// iocSecretReadable cho biết bí mật đã lưu còn mở được. Không có bí mật thì tính là được.
func (s *Server) iocSecretReadable(source iocSource) bool {
	if source.Sealed == nil {
		return true
	}
	plain, err := openIocSecret(s.keyDir, source)
	clear(plain) // Chỉ cần biết mở được.
	return err == nil
}

// iocRoots trả CA tin cậy của nguồn; nil là CA hệ thống.
func iocRoots(source iocSource) (*x509.CertPool, error) {
	if source.CAPEM == "" {
		return nil, nil
	}
	roots := x509.NewCertPool() // Có CA riêng thì chỉ tin CA đó.
	if !roots.AppendCertsFromPEM([]byte(source.CAPEM)) {
		return nil, &outbound.Error{Code: contract.CodeTLSUnknownCA, Err: errors.New("CA đã lưu không đọc được")}
	}
	return roots, nil
}

// iocDetails là phần chung của chi tiết kiểm toán: tên, host, cổng và các số, không có bí mật
// hay URL đầy đủ (mục 42).
func iocDetails(source iocSource) map[string]any {
	host, port := source.endpoint()
	details := map[string]any{
		"name": source.Name, "host": host, "port": port, "auth_kind": source.AuthKind,
		"interval_seconds": source.IntervalSeconds, "validity_days": source.ValidityDays, "max_iocs": source.MaxIocs,
		"severity": map[string]int{
			"sha256": source.SeveritySHA256, "sha1": source.SeveritySHA1, "md5": source.SeverityMD5, "ip": source.SeverityIP,
		},
	}
	if source.CAPEM != "" {
		details["ca_sha256"] = digest(source.CAPEM) // Đủ để biết đã đổi sang CA nào.
	}
	return details
}

// iocEvent dựng bản ghi kiểm toán của một việc trên nguồn IoC.
//
// Tham số: như siemEvent; source là uuid.Nil khi nguồn chưa được tạo.
func iocEvent(who caller, request uuid.UUID, action string, source uuid.UUID, reason string, details map[string]any) audit.Event {
	event := siemEvent(who, request, action, reason, nil) // Cùng người, cùng cách ghi kết quả.
	event.ObjectType, event.ObjectID = "ioc_source", ""
	if source != uuid.Nil {
		event.ObjectID = source.String()
	}
	if details != nil {
		// Chỉ gồm chuỗi, số, slice chuỗi và map chuỗi nên Marshal không lỗi.
		event.Details, _ = json.Marshal(details)
	}
	return event
}

// recordIocRefusal ghi một lời bị từ chối. Không ghi được thì vẫn từ chối; audit đã ghi log.
func (s *Server) recordIocRefusal(ctx context.Context, event audit.Event) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), auditTimeout)
	defer cancel()
	_ = s.store.RecordAudit(ctx, event)
}

// iocSkipped đổi số bỏ qua theo lý do sang hợp đồng, xếp theo mã để hai lần đọc cho cùng thứ tự.
func iocSkipped(counts map[string]int) []*integrationv1.IocSkipped {
	var out []*integrationv1.IocSkipped
	for _, code := range slices.Sorted(maps.Keys(counts)) {
		out = append(out, &integrationv1.IocSkipped{Code: code, Count: count(counts[code])})
	}
	return out
}

// count đổi một số đếm không âm sang uint32 của hợp đồng.
func count[T int | int64](n T) uint32 {
	return uint32(max(n, 0)) // #nosec G115 -- số đếm của một nguồn, xa trần 2^32.
}

// iocOverview dựng tình trạng mọi nguồn cho trang Tích hợp, không kèm URL hay tài khoản.
func (s *Server) iocOverview(ctx context.Context) ([]*integrationv1.IocSourceStatus, error) {
	views, err := s.store.IocSources(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]*integrationv1.IocSourceStatus, 0, len(views))
	for _, view := range views {
		status := &integrationv1.IocSourceStatus{
			SourceId:      view.source.ID.String(),
			Name:          view.source.Name,
			State:         iocState(view),
			LastOkAt:      timestamp(view.lastOKAt),      // Vắng khi chưa lần nào giao được.
			LastAttemptAt: timestamp(view.lastAttemptAt), // Vắng khi chưa kéo lần nào.
			LastErrorCode: view.lastErrorCode,
			LastErrorAt:   timestamp(view.lastErrorAt),
			FailingSince:  timestamp(view.failingSince), // Vắng khi đang khoẻ.
			Indicators:    count(view.indicators),
			Accepted:      count(view.accepted),
			InList:        count(view.inList),
			Dropped:       count(view.dropped),
			Skipped:       iocSkipped(view.skipped),
		}
		if view.heldSince.Valid {
			status.Held = &integrationv1.IocHeldPull{
				PullId:      view.heldFullID.UUID.String(),  // Người bấm gửi lại, để không áp nhầm bản khác.
				Current:     count(view.heldCurrent.Int64),  // Số đang được đối chiếu.
				WouldRemove: count(view.heldRemoving.Int64), // Số sẽ mất nếu xác nhận.
				Since:       timestamp(view.heldSince),      // Lúc bắt đầu chờ.
			}
		}
		// Mất tệp khoá không ghi gì vào kho: tính lúc đọc, như thẻ SIEM và email.
		if !s.iocSecretReadable(view.source) {
			status.LastErrorCode, status.LastErrorAt = contract.CodeSecretRequired, (*timestamppb.Timestamp)(nil)
		}
		out = append(out, status)
	}
	return out, nil
}

// iocState suy trạng thái của một nguồn (mục 38.1).
func iocState(view iocView) integrationv1.IocSourceState {
	switch {
	case view.source.Enabled:
		return integrationv1.IocSourceState_IOC_SOURCE_STATE_ENABLED
	case !view.source.tested(): // Cả nguồn đã bật rồi đổi URL: phải kéo thử lại.
		return integrationv1.IocSourceState_IOC_SOURCE_STATE_DECLARED
	case view.enabledAt.Valid:
		return integrationv1.IocSourceState_IOC_SOURCE_STATE_DISABLED
	default:
		return integrationv1.IocSourceState_IOC_SOURCE_STATE_TESTED
	}
}

// reasonCode đổi mã lỗi viết hoa thành reason_code của kiểm toán.
func reasonCode(code string) string { return strings.ToLower(code) }
