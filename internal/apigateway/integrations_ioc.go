package apigateway

// Các tuyến nguồn IoC của trang Tích hợp (06.22 mục 41.3): liệt kê, khai, sửa, kéo thử, bật,
// tắt, xoá, áp hoặc bỏ bản kéo chờ, cùng thẻ tình trạng trong GET /api/v1/integrations.

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"
	"unicode/utf8"

	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	integrationv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/integrationservice/v1"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	integrations "github.com/duongbui234/edr-server-go/internal/contract/integrationservicecontract"
)

// iocSourceRPCTimeout là hạn của kéo thử, bật, tắt, xoá và quyết bản kéo chờ: kéo thử và việc áp chạy tới 40 giây ở
// dịch vụ, tắt đợi lượt giao đang chạy tới 30 giây, xoá thêm tối đa 10 giây gọi Detection engine. Ngắn hơn
// WriteTimeout 60 giây của cổng HTTPS.
const iocSourceRPCTimeout = 45 * time.Second

// iocRefusals đổi reason của lời bị từ chối vì tình trạng nguồn thành mã 409 và câu cho người
// dùng.
var iocRefusals = map[string]struct{ code, message string }{
	integrations.ReasonIocSourceNameTaken: {integrations.ReasonIocSourceNameTaken, "Tên này đã dùng cho một nguồn khác."},
	integrations.ReasonIocSourceLimit:     {integrations.ReasonIocSourceLimit, "Đã đủ 20 nguồn IoC."},
	integrations.ReasonIocSourceNotTested: {integrations.ReasonIocSourceNotTested, "Nguồn chưa kéo thử được. Hãy kéo thử rồi bật."},
	integrations.ReasonIocSourceBusy:      {"IOC_SOURCE_BUSY", "Nguồn đang bận. Hãy thử lại sau ít phút."},
	integrations.CodeSecretRequired:       {integrations.CodeSecretRequired, "Phải nhập lại mật khẩu hoặc token của nguồn."},
	integrations.ReasonIocPullChanged:     {"IOC_PULL_CHANGED", "Bản kéo đang chờ đã đổi. Hãy xem lại số mới rồi bấm lại."},
}

// WithIocSourceAdmin gắn client nguồn IoC của Integration Service. Không gắn, hoặc gắn nil, thì
// các tuyến nguồn IoC trả 503.
func WithIocSourceAdmin(client integrationv1.IocSourceServiceClient) Option {
	return func(g *gateway) { g.iocSources = client }
}

// registerIocSources nối các tuyến nguồn IoC. Cả lượt liệt kê cũng cần integrations.write: URL
// và tài khoản của nguồn chỉ dành cho Administrator.
func (g *gateway) registerIocSources() {
	g.protected(http.MethodGet, integrations.IocSourcesPath, integrations.IntegrationsWrite, g.listIocSources)
	g.protected(http.MethodPost, integrations.IocSourcesPath, integrations.IntegrationsWrite, g.createIocSource)
	g.protected(http.MethodPut, integrations.IocSourcePath, integrations.IntegrationsWrite, g.updateIocSource)
	g.protected(http.MethodDelete, integrations.IocSourcePath, integrations.IntegrationsWrite, g.deleteIocSource)
	g.protected(http.MethodPost, integrations.IocSourceTestPath, integrations.IntegrationsWrite, g.testIocSource)
	g.protected(http.MethodPost, integrations.IocSourceEnablePath, integrations.IntegrationsWrite, g.enableIocSource)
	g.protected(http.MethodPost, integrations.IocSourceDisablePath, integrations.IntegrationsWrite, g.disableIocSource)
	g.protected(http.MethodPost, integrations.IocSourcePullPath, integrations.IntegrationsWrite, g.decideIocPull)
}

// iocSourceStatusJSON là IocSourceStatus ở REST. Không có URL hay tài khoản, vì cả ba vai trò
// đọc được.
type iocSourceStatusJSON struct {
	SourceID      string           `json:"source_id"`       // Để mở cấu hình.
	Name          string           `json:"name"`            // Tên nguồn.
	State         string           `json:"state"`           // declared, tested, enabled hoặc disabled.
	LastOKAt      *string          `json:"last_ok_at"`      // Lần gần nhất bộ phát hiện đã nhận.
	LastAttemptAt *string          `json:"last_attempt_at"` // Lần kéo gần nhất.
	LastErrorCode string           `json:"last_error_code"` // Rỗng khi lượt gần nhất ổn.
	LastErrorAt   *string          `json:"last_error_at"`   // Giờ của lỗi trên.
	FailingSince  *string          `json:"failing_since"`   // null khi đang khoẻ.
	Indicators    uint32           `json:"indicators"`      // Số chỉ dấu nguồn đang có.
	Accepted      uint32           `json:"accepted"`        // Số giá trị còn hạn đã nhận.
	InList        uint32           `json:"in_list"`         // Số đang trong danh sách.
	Dropped       uint32           `json:"dropped"`         // Số bỏ vì trần.
	Skipped       []iocSkippedJSON `json:"skipped"`         // [] khi không bỏ gì.
	Held          *iocHeldJSON     `json:"held"`            // Bản kéo chờ xác nhận; null khi không có.
}

// iocHeldJSON là bản kéo đang chờ. Danh sách cũ vẫn được đối chiếu.
type iocHeldJSON struct {
	PullID      string  `json:"pull_id"`      // Gửi lại khi áp hay bỏ, để không trả lời nhầm bản khác.
	Current     uint32  `json:"current"`      // Số IoC đang được đối chiếu lúc bị giữ.
	WouldRemove uint32  `json:"would_remove"` // Số sẽ mất nếu áp.
	Since       *string `json:"since"`        // Bắt đầu chờ lúc nào.
}

// iocSkippedJSON là số bị bỏ vì một lý do.
type iocSkippedJSON struct {
	Code  string `json:"code"`  // Mã ở 06.17 mục 18.2, hoặc EXPIRED.
	Count uint32 `json:"count"` // Số chỉ dấu hay số giá trị.
}

// toIocSkippedJSON đổi số bỏ qua; make thay vì nil để JSON là [] chứ không phải null.
func toIocSkippedJSON(list []*integrationv1.IocSkipped) []iocSkippedJSON {
	out := make([]iocSkippedJSON, 0, len(list))
	for _, item := range list {
		out = append(out, iocSkippedJSON{Code: item.GetCode(), Count: item.GetCount()})
	}
	return out
}

// toIocStatusJSON đổi tình trạng các nguồn sang REST. ok=false khi có trạng thái Gateway chưa
// biết, như với SIEM.
func toIocStatusJSON(sources []*integrationv1.IocSourceStatus) ([]iocSourceStatusJSON, bool) {
	out := make([]iocSourceStatusJSON, 0, len(sources))
	for _, source := range sources {
		state := integrations.IocStateName(source.GetState())
		if state == "" {
			return nil, false
		}
		var held *iocHeldJSON
		if pull := source.GetHeld(); pull != nil {
			held = &iocHeldJSON{
				PullID: pull.GetPullId(), Current: pull.GetCurrent(), WouldRemove: pull.GetWouldRemove(),
				Since: optionalEventTime(pull.Since),
			}
		}
		out = append(out, iocSourceStatusJSON{
			SourceID: source.GetSourceId(), Name: source.GetName(), State: state,
			LastOKAt:      optionalEventTime(source.LastOkAt),
			LastAttemptAt: optionalEventTime(source.LastAttemptAt),
			LastErrorCode: source.GetLastErrorCode(),
			LastErrorAt:   optionalEventTime(source.LastErrorAt),
			FailingSince:  optionalEventTime(source.FailingSince),
			Indicators:    source.GetIndicators(), Accepted: source.GetAccepted(),
			InList: source.GetInList(), Dropped: source.GetDropped(),
			Skipped: toIocSkippedJSON(source.GetSkipped()), Held: held,
		})
	}
	return out, true
}

// iocSettingsJSON là phần cấu hình người dùng đặt, dùng cho cả đọc lẫn ghi.
type iocSettingsJSON struct {
	Name            string `json:"name"`             // Tên nguồn, cũng là tên danh sách IoC.
	URL             string `json:"url"`              // URL collection TAXII.
	AuthKind        string `json:"auth_kind"`        // none, basic hoặc bearer.
	Username        string `json:"username"`         // Chỉ với basic.
	IntervalSeconds uint32 `json:"interval_seconds"` // Chu kỳ kéo.
	ValidityDays    uint32 `json:"validity_days"`    // Hạn của chỉ dấu không tự nói hạn.
	SeveritySHA256  uint32 `json:"severity_sha256"`  // Mức độ theo loại.
	SeveritySHA1    uint32 `json:"severity_sha1"`
	SeverityMD5     uint32 `json:"severity_md5"`
	SeverityIP      uint32 `json:"severity_ip"`
	MaxIocs         uint32 `json:"max_iocs"` // Trần số IoC của danh sách.
}

// iocSourceJSON là cấu hình một nguồn. Không trường nào mang mật khẩu hay token.
type iocSourceJSON struct {
	SourceID string `json:"source_id"` // ID trong đường dẫn.
	Version  uint64 `json:"version"`   // Gửi lại khi sửa, bật, tắt.
	iocSettingsJSON
	CA             []certificateJSON `json:"ca"`              // CA riêng; [] là CA hệ thống.
	HasSecret      bool              `json:"has_secret"`      // Đã lưu mật khẩu hay token.
	SecretReadable bool              `json:"secret_readable"` // false: phải nhập lại.
}

// iocSourcesJSON là thân GET /api/v1/integrations/ioc-sources.
type iocSourcesJSON struct {
	Sources []iocSourceJSON `json:"sources"` // Theo tên; [] khi chưa khai.
}

// iocSavedJSON là thân trả về của POST và PUT.
type iocSavedJSON struct {
	SourceID         string `json:"source_id"`          // Nguồn vừa lưu.
	Version          uint64 `json:"version"`            // Bản mới.
	DisabledByChange bool   `json:"disabled_by_change"` // Đổi URL nên nguồn vừa bị tắt.
}

// iocTestJSON là thân trả về của POST …/test.
type iocTestJSON struct {
	ErrorCode  string           `json:"error_code"` // Rỗng khi kéo thử được.
	Indicators uint32           `json:"indicators"` // Số chỉ dấu đã đọc.
	Accepted   uint32           `json:"accepted"`   // Số giá trị sẽ nhận.
	Skipped    []iocSkippedJSON `json:"skipped"`    // Số bỏ qua theo lý do.
	Partial    bool             `json:"partial"`    // Mới đọc phần đầu của nguồn.
	Examples   []iocExampleJSON `json:"examples"`   // Vài chỉ dấu bị bỏ.
}

// iocExampleJSON là một ví dụ bị bỏ.
type iocExampleJSON struct {
	ObjectID string `json:"object_id"` // id STIX; rỗng khi không đọc được.
	Code     string `json:"code"`      // Lý do.
}

// iocToggleJSON là thân của bật, tắt và phản hồi của chúng.
type iocToggleJSON struct {
	Version *uint64 `json:"version"` // Bản người bấm đang thấy; con trỏ để thiếu là lỗi.
}

// iocRequest kiểm hai điều chung: không có tham số truy vấn, và Gateway đã được gắn client.
// Sai thì tự trả lỗi và trả false.
func (g *gateway) iocRequest(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest) bool {
	if r.URL.RawQuery != "" {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return false
	}
	if g.iocSources == nil {
		writeAuthError(w, session.GetRequestId(), auth.Unavailable)
		return false
	}
	return true
}

// iocSourceID đọc ID nguồn trong đường dẫn; không đúng dạng UUID thì tự trả 400.
func (g *gateway) iocSourceID(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest) (string, bool) {
	id := r.PathValue(integrations.IocSourceID)
	if !queryUUID(id) {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return "", false
	}
	return id, true
}

// listIocSources trả cấu hình mọi nguồn cho Administrator.
//
// Tham số:
//   - session: yêu cầu đã gửi Check, cho ID của yêu cầu.
//   - actor:   danh tính do Check trả.
func (g *gateway) listIocSources(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	if !g.iocRequest(w, r, session) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), integrationRPCTimeout)
	defer cancel()
	out, err := g.iocSources.ListIocSources(ctx, &integrationv1.ListIocSourcesRequest{
		Actor: adminActor(actor), RequestId: session.GetRequestId(),
	})
	if err != nil {
		writeIntegrationError(w, session.GetRequestId(), err)
		return
	}
	body := iocSourcesJSON{Sources: make([]iocSourceJSON, 0, len(out.GetSources()))}
	for _, source := range out.GetSources() {
		settings := source.GetSettings()
		item := iocSourceJSON{
			SourceID: source.GetSourceId(), Version: source.GetVersion(),
			iocSettingsJSON: iocSettingsJSON{
				Name: settings.GetName(), URL: settings.GetUrl(), Username: settings.GetUsername(),
				AuthKind:        integrations.IocAuthName(settings.GetAuthKind()),
				IntervalSeconds: settings.GetIntervalSeconds(), ValidityDays: settings.GetValidityDays(),
				SeveritySHA256: settings.GetSeveritySha256(), SeveritySHA1: settings.GetSeveritySha1(),
				SeverityMD5: settings.GetSeverityMd5(), SeverityIP: settings.GetSeverityIp(), MaxIocs: settings.GetMaxIocs(),
			},
			CA:        make([]certificateJSON, 0, len(source.GetCa())),
			HasSecret: source.GetHasSecret(), SecretReadable: source.GetSecretReadable(),
		}
		for _, info := range source.GetCa() {
			item.CA = append(item.CA, toCertificateJSON(info))
		}
		body.Sources = append(body.Sources, item)
	}
	w.Header().Set("Cache-Control", "no-store") // Cấu hình gắn với quyền của một phiên.
	writeJSON(w, http.StatusOK, body)
}

// createIocSource khai một nguồn mới. Trả 201.
func (g *gateway) createIocSource(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	if !g.iocRequest(w, r, session) {
		return
	}
	g.saveIocSource(w, r, session, actor, "", http.StatusCreated)
}

// updateIocSource sửa một nguồn.
func (g *gateway) updateIocSource(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	if !g.iocRequest(w, r, session) {
		return
	}
	id, ok := g.iocSourceID(w, r, session)
	if !ok {
		return
	}
	g.saveIocSource(w, r, session, actor, id, http.StatusOK)
}

// saveIocSource đọc thân, gọi SaveIocSource và trả status khi lưu được. Gateway chỉ kiểm khuôn
// của thân; giá trị từng ô do Integration Service kiểm và trả 422 kèm "fields".
//
// Tham số:
//   - sourceID: rỗng khi khai mới.
//   - status:   mã HTTP khi thành công.
func (g *gateway) saveIocSource(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity, sourceID string, status int) {
	request, ok := readIocSourceBody(w, r, sourceID == "")
	if !ok {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	request.Actor, request.RequestId, request.SourceId = adminActor(actor), session.GetRequestId(), sourceID
	ctx, cancel := context.WithTimeout(r.Context(), integrationRPCTimeout)
	defer cancel()
	// Từ đây bí mật (nếu có) thuộc message đã gửi: không sửa nữa (CODING_STANDARDS, "Bí mật trong bộ nhớ").
	out, err := g.iocSources.SaveIocSource(ctx, request)
	if err != nil {
		writeIntegrationError(w, session.GetRequestId(), err)
		return
	}
	writeJSON(w, status, iocSavedJSON{
		SourceID: out.GetSource().GetSourceId(), Version: out.GetSource().GetVersion(),
		DisabledByChange: out.GetDisabledByChange(),
	})
}

// readIocSourceBody đọc thân POST hay PUT thành yêu cầu lưu, chưa có actor và ID. Mọi bản chép
// của thân được xoá trước khi trả về.
//
// Tham số create: khai mới thì thân không được có version, sửa thì phải có.
//
// Trả false khi thân quá contract.MaxIocSourceBody, không phải UTF-8 hay JSON, thiếu một trường
// cấu hình, có trường lạ, hoặc sai kiểu.
func readIocSourceBody(w http.ResponseWriter, r *http.Request, create bool) (*integrationv1.SaveIocSourceRequest, bool) {
	// Cấp đủ ngay từ đầu: io.ReadAll nới dần bộ đệm và bỏ lại những bản chép không xoá được.
	buffer := make([]byte, integrations.MaxIocSourceBody+1)
	defer clear(buffer)
	n, err := io.ReadFull(http.MaxBytesReader(w, r.Body, integrations.MaxIocSourceBody), buffer)
	if !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) || !utf8.Valid(buffer[:n]) {
		return nil, false
	}
	body, ok := readObject(buffer[:n], "version", "name", "url", "auth_kind", "username", "secret", "ca_pem",
		"interval_seconds", "validity_days", "severity_sha256", "severity_sha1", "severity_md5", "severity_ip", "max_iocs")
	defer clearObject(body)
	if !ok {
		return nil, false
	}
	var version *uint64
	var name, url, authKind, username, caPEM *string
	var interval, validity, sha256, sha1, md5, ip, maxIocs *uint32
	for field, out := range map[string]any{
		"version": &version, "name": &name, "url": &url, "auth_kind": &authKind, "username": &username,
		"ca_pem": &caPEM, "interval_seconds": &interval, "validity_days": &validity,
		"severity_sha256": &sha256, "severity_sha1": &sha1, "severity_md5": &md5, "severity_ip": &ip, "max_iocs": &maxIocs,
	} {
		if !body.take(field, out) {
			return nil, false
		}
	}
	if (version == nil) != create || name == nil || url == nil || authKind == nil || username == nil || interval == nil ||
		validity == nil || sha256 == nil || sha1 == nil || md5 == nil || ip == nil || maxIocs == nil {
		return nil, false
	}
	out := &integrationv1.SaveIocSourceRequest{
		Settings: &integrationv1.IocSourceSettings{
			Name: *name, Url: *url, Username: *username,
			AuthKind:        integrations.IocAuthOf(*authKind), // Tên lạ thành UNSPECIFIED; dịch vụ trả 422.
			IntervalSeconds: *interval, ValidityDays: *validity,
			SeveritySha256: *sha256, SeveritySha1: *sha1, SeverityMd5: *md5, SeverityIp: *ip, MaxIocs: *maxIocs,
		},
		CaPem: caPEM, // Vắng: giữ CA đang có; chuỗi rỗng: dùng CA hệ thống.
	}
	if version != nil {
		out.Version = *version
	}
	// Đọc thẳng ra byte, không qua string, để xoá được. Vắng hay null: giữ bí mật đang lưu.
	// Chuỗi rỗng đi tiếp để dịch vụ báo ô bắt buộc.
	if raw, present := body["secret"]; present && string(raw) != "null" {
		if out.Secret, ok = unquoteSecret(raw); !ok {
			return nil, false
		}
	}
	return out, true
}

// testIocSource kéo thử bằng cấu hình đã lưu. Không nhận thân. Server TAXII lỗi vẫn là 200 kèm
// error_code; 409 khi nguồn đang bận.
func (g *gateway) testIocSource(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	if !g.iocRequest(w, r, session) {
		return
	}
	id, ok := g.iocSourceID(w, r, session)
	if !ok {
		return
	}
	if r.ContentLength != 0 {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), iocSourceRPCTimeout)
	defer cancel()
	out, err := g.iocSources.TestIocSource(ctx, &integrationv1.TestIocSourceRequest{
		Actor: adminActor(actor), RequestId: session.GetRequestId(), SourceId: id,
	})
	if err != nil {
		writeIntegrationError(w, session.GetRequestId(), err)
		return
	}
	body := iocTestJSON{
		ErrorCode: out.GetErrorCode(), Indicators: out.GetIndicators(), Accepted: out.GetAccepted(),
		Skipped: toIocSkippedJSON(out.GetSkipped()), Partial: out.GetPartial(),
		Examples: make([]iocExampleJSON, 0, len(out.GetExamples())),
	}
	for _, example := range out.GetExamples() {
		body.Examples = append(body.Examples, iocExampleJSON{ObjectID: example.GetObjectId(), Code: example.GetCode()})
	}
	writeJSON(w, http.StatusOK, body)
}

// enableIocSource bật một nguồn đã kéo thử được.
func (g *gateway) enableIocSource(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	g.setIocSourceEnabled(w, r, session, actor, true)
}

// disableIocSource tắt một nguồn.
func (g *gateway) disableIocSource(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	g.setIocSourceEnabled(w, r, session, actor, false)
}

// setIocSourceEnabled đọc {"version": n}, gọi SetIocSourceEnabled và trả version mới.
func (g *gateway) setIocSourceEnabled(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity, enabled bool) {
	if !g.iocRequest(w, r, session) {
		return
	}
	id, ok := g.iocSourceID(w, r, session)
	if !ok {
		return
	}
	var body iocToggleJSON
	if !readJSON(w, r, &body) || body.Version == nil {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), iocSourceRPCTimeout)
	defer cancel()
	out, err := g.iocSources.SetIocSourceEnabled(ctx, &integrationv1.SetIocSourceEnabledRequest{
		Actor: adminActor(actor), RequestId: session.GetRequestId(), SourceId: id, Enabled: enabled, Version: *body.Version,
	})
	if err != nil {
		writeIntegrationError(w, session.GetRequestId(), err)
		return
	}
	version := out.GetVersion()
	writeJSON(w, http.StatusOK, iocToggleJSON{Version: &version})
}

// iocDeletedJSON là thân trả về của DELETE.
type iocDeletedJSON struct {
	RemovedValues      uint32 `json:"removed_values"`       // Số IoC đã xoá ở bộ phát hiện; 0 khi chưa gỡ được.
	ListRemovalPending bool   `json:"list_removal_pending"` // true: nguồn đã xoá, danh sách được gỡ khi bộ phát hiện trả lời.
}

// deleteIocSource xoá một nguồn và danh sách IoC của nó. Bắt buộc đúng một tham số ?version=, là bản người bấm đang
// thấy; thiếu, sai dạng hay có tham số khác là 400. Bản đã cũ là 409 INTEGRATION_VERSION_CONFLICT, nguồn đang bận là
// 409 IOC_SOURCE_BUSY. Bộ phát hiện không trả lời vẫn là 200 với list_removal_pending.
//
// Tham số: như listIocSources. Không dùng iocRequest vì hàm đó từ chối mọi tham số truy vấn.
func (g *gateway) deleteIocSource(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	id, ok := g.iocSourceID(w, r, session)
	if !ok {
		return
	}
	query, err := url.ParseQuery(r.URL.RawQuery)
	version, versionErr := strconv.ParseUint(query.Get("version"), 10, 64)
	if err != nil || len(query) != 1 || len(query["version"]) != 1 || versionErr != nil || version == 0 {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	if g.iocSources == nil {
		writeAuthError(w, session.GetRequestId(), auth.Unavailable)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), iocSourceRPCTimeout)
	defer cancel()
	out, err := g.iocSources.DeleteIocSource(ctx, &integrationv1.DeleteIocSourceRequest{
		Actor: adminActor(actor), RequestId: session.GetRequestId(), SourceId: id, Version: version,
	})
	if err != nil {
		writeIntegrationError(w, session.GetRequestId(), err)
		return
	}
	writeJSON(w, http.StatusOK, iocDeletedJSON{
		RemovedValues: out.GetRemovedValues(), ListRemovalPending: out.GetListRemovalPending(),
	})
}

// iocPullDecisionJSON là thân của POST …/pull. Cả ba ô bắt buộc, nên dùng con trỏ để thiếu là lỗi.
type iocPullDecisionJSON struct {
	PullID      *string `json:"pull_id"`      // Của bản người bấm đang thấy.
	WouldRemove *uint32 `json:"would_remove"` // Số sẽ mất người bấm đang thấy.
	Accept      *bool   `json:"accept"`       // true: áp; false: bỏ.
}

// iocPulledJSON là thân trả về của POST …/pull.
type iocPulledJSON struct {
	RemovedValues uint32 `json:"removed_values"` // Số IoC đã gỡ; 0 khi bỏ.
}

// decideIocPull áp hoặc bỏ bản kéo đang chờ của một nguồn. Thân sai khuôn là 400; bản hay số đã đổi là 409
// IOC_PULL_CHANGED, nguồn đang bận là 409 IOC_SOURCE_BUSY; bộ phát hiện không trả lời là 503.
//
// Tham số: như listIocSources.
func (g *gateway) decideIocPull(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	if !g.iocRequest(w, r, session) {
		return
	}
	id, ok := g.iocSourceID(w, r, session)
	if !ok {
		return
	}
	var body iocPullDecisionJSON
	if !readJSON(w, r, &body) || body.PullID == nil || body.WouldRemove == nil || body.Accept == nil || !queryUUID(*body.PullID) {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), iocSourceRPCTimeout)
	defer cancel()
	out, err := g.iocSources.DecideIocPull(ctx, &integrationv1.DecideIocPullRequest{
		Actor: adminActor(actor), RequestId: session.GetRequestId(), SourceId: id,
		PullId: *body.PullID, WouldRemove: *body.WouldRemove, Accept: *body.Accept,
	})
	if err != nil {
		writeIntegrationError(w, session.GetRequestId(), err)
		return
	}
	writeJSON(w, http.StatusOK, iocPulledJSON{RemovedValues: out.GetRemovedValues()})
}
