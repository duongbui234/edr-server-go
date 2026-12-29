package integrationservice

// Kéo thử một nguồn IoC (06.22 mục 39.7): đọc vài trang bằng đúng client TAXII và luật đọc STIX
// của lượt kéo thật, chỉ trả số đếm. Không ghi bản chép, không gọi Detection engine.

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	integrationv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/integrationservice/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/integrationservicecontract"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/outbound"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/taxii"
	"github.com/duongbui234/edr-server-go/internal/iocread"
)

const (
	iocTestPages    = 10               // Số trang nhiều nhất của một lần kéo thử.
	iocTestPull     = 30 * time.Second // Hạn của riêng phần đọc nguồn, khi ServerOptions không đặt.
	iocTestExamples = 20               // Số ví dụ bị bỏ trả về.
	iocMaxObjectID  = 100              // Độ dài nhiều nhất của ID đối tượng đưa ra trang.
	// iocWindowSlack nới cửa sổ added_after cho đồng hồ hai máy lệch nhau (mục 39.3).
	iocWindowSlack = time.Hour
	// iocExpired là mã đếm giá trị đã hết hạn: lượt kéo không thêm mới chúng.
	iocExpired = "EXPIRED"
)

// TestIocSource kéo thử bằng cấu hình đã lưu. Nối được, đăng nhập được, đúng TAXII 2.1 và đọc
// được trang đầu thì ghi nguồn đã kéo thử và trả số đếm; không thì trả OK kèm error_code.
//
// Lỗi: PERMISSION_DENIED; NOT_FOUND; ABORTED (SOURCE_BUSY) khi nguồn đang có lượt khác hay
// service đang chạy đủ số lần kéo thử; UNAVAILABLE khi không đọc, ghi được kho hay kiểm toán.
func (s iocSourceAdmin) TestIocSource(ctx context.Context, req *integrationv1.TestIocSourceRequest) (*integrationv1.TestIocSourceResponse, error) {
	who, err := requireAdmin(req.GetActor())
	if err != nil {
		return nil, err
	}
	id, err := sourceID(req.GetSourceId())
	if err != nil {
		return nil, err
	}
	request := requestID(req.GetRequestId())
	// refuse ghi kiểm toán của lần thử không chạy được.
	refuse := func(reason string, details map[string]any) {
		s.recordIocRefusal(ctx, iocEvent(who, request, contract.ActionIocSourceTest, id, reason, details))
	}
	select {
	case s.testSlots <- struct{}{}:
		defer func() { <-s.testSlots }()
	default: // Xếp hàng sẽ ăn hết hạn của người bấm: từ chối ngay để họ thử lại.
		return nil, s.iocError(ctx, "kéo thử nguồn IoC", errSourceBusy, refuse)
	}
	ctx, cancel := context.WithTimeout(ctx, iocTestDeadline)
	defer cancel()
	// Giữ việc trước khi đọc cấu hình: mỗi nguồn chỉ có một kết nối đang chạy.
	claim := uuid.New()
	if err := s.store.ClaimIocSource(ctx, id, claim, iocTestHold); err != nil {
		return nil, s.iocError(ctx, "kéo thử nguồn IoC", err, refuse)
	}
	source, err := s.store.IocSource(ctx, id)
	if err != nil {
		return nil, s.iocError(ctx, "kéo thử nguồn IoC", err, refuse) // Việc đã giữ tự hết hạn.
	}
	now := s.now() // Một mốc cho cả cửa sổ kéo lẫn việc xét hạn.
	result, pullErr := s.pullForTest(ctx, source, now)

	response := &integrationv1.TestIocSourceResponse{}
	// Đọc trọn được trang đầu là đủ biết cấu hình đúng; hỏng ở trang sau chỉ làm số đếm thiếu.
	passed := pullErr == nil || result.Pages > 0
	// Trừ khi nguồn đã quá một trần của mục 37.4, ở bất kỳ trang nào: trần byte hay phần tử do client báo, trần giá trị do
	// readMirror đếm trên phần đã đọc. Mọi lượt kéo thật đều hỏng ở đó, nên cho đạt thì nguồn bật được rồi không bao giờ
	// nạp được gì (mục 39.7).
	if passed {
		if _, err := readMirror(result, maxMirrorValues); err != nil {
			pullErr = &outbound.Error{Code: contract.CodeTAXIITooLarge, Err: err}
		}
		passed = pullErr == nil || outbound.Code(pullErr) != contract.CodeTAXIITooLarge
	}
	details := iocDetails(source)
	reason := ""
	outcome := pullError
	if passed {
		outcome = pullOK
		summarizeIocPull(response, result, source.ValidityDays, now)
		response.Partial = response.Partial || result.Partial || pullErr != nil
		details["pages"], details["indicators"] = result.Pages, response.Indicators
		details["accepted"], details["partial"] = response.Accepted, response.Partial
		if pullErr != nil {
			details["error_code"] = outbound.Code(pullErr) // Đọc được trang đầu rồi mới hỏng.
		}
	} else {
		response.ErrorCode = outbound.Code(pullErr)
		reason = reasonCode(response.ErrorCode)
	}
	if pullErr != nil {
		// Lỗi của client không mang URL đầy đủ, header hay nội dung trả về.
		s.log.WarnContext(ctx, "kéo thử nguồn IoC không trọn vẹn",
			"source_id", id, "error_code", outbound.Code(pullErr), "pages", result.Pages, "err", pullErr)
	}
	s.iocMetrics.pulls.WithLabelValues(pullKindTest, outcome).Inc()
	// WithoutCancel: người gọi huỷ yêu cầu vẫn phải nhả việc đã giữ và ghi được dấu vết.
	after, cancelAfter := context.WithTimeout(context.WithoutCancel(ctx), auditTimeout)
	defer cancelAfter()
	event := iocEvent(who, request, contract.ActionIocSourceTest, id, reason, details)
	if err := s.store.FinishIocTest(after, source, claim, passed, event); err != nil {
		return nil, s.iocError(after, "ghi kết quả kéo thử", err, refuse)
	}
	return response, nil
}

// pullForTest đọc nguồn một lần bằng cấu hình source, từ cửa sổ của lượt kéo toàn bộ.
//
// Tham số:
//   - source: cấu hình đã lưu.
//   - now:    giờ của tiến trình, để tính added_after.
//
// Trả phần đã đọc trọn, và *outbound.Error khi lượt đọc hỏng.
func (s *Server) pullForTest(ctx context.Context, source iocSource, now time.Time) (taxii.Result, error) {
	authorization, err := iocAuthorization(s.keyDir, source)
	if err != nil {
		return taxii.Result{}, err
	}
	roots, err := iocRoots(source)
	if err != nil {
		return taxii.Result{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, s.testPull)
	defer cancel()
	window := time.Duration(source.ValidityDays)*24*time.Hour + iocWindowSlack
	return s.taxii.Read(ctx,
		taxii.Endpoint{URL: source.URL, Authorization: authorization, RootCAs: roots},
		taxii.Query{AddedAfter: now.Add(-window), MaxPages: iocTestPages})
}

// iocAuthorization mở bí mật đã lưu bằng khoá ở keyDir và dựng giá trị header Authorization;
// rỗng khi nguồn không đăng nhập.
//
// Lỗi: *outbound.Error mã SECRET_REQUIRED khi không mở được bí mật.
func iocAuthorization(keyDir string, source iocSource) (string, error) {
	if source.AuthKind == contract.IocAuthNone {
		return "", nil
	}
	secret, err := openIocSecret(keyDir, source)
	defer clear(secret) // Chỉ còn lại bản trong header, sống tới hết lượt đọc.
	if err != nil {
		return "", &outbound.Error{Code: contract.CodeSecretRequired, Err: err}
	}
	if source.AuthKind == contract.IocAuthBasic {
		return taxii.BasicAuthorization(source.Username, secret), nil
	}
	return taxii.BearerAuthorization(secret), nil
}

// summarizeIocPull chạy luật đọc STIX (06.17 mục 18) trên các đối tượng đã kéo và điền số đếm
// vào response. Người gọi đã kiểm trần giá trị bằng readMirror, nên số giá trị đếm ở đây có giới hạn.
//
// Tham số:
//   - response:     phản hồi đang dựng.
//   - result:       những gì client TAXII đọc được.
//   - validityDays: hạn của chỉ dấu không tự nói valid_until.
//   - now:          giờ xét hạn.
func summarizeIocPull(response *integrationv1.TestIocSourceResponse, result taxii.Result, validityDays int, now time.Time) {
	validity := time.Duration(validityDays) * 24 * time.Hour
	live := map[string]bool{} // Giá trị → còn hạn ở ít nhất một chỉ dấu.
	report := iocread.Read(result.Objects, func(indicator iocread.Indicator) bool {
		expires := indicator.ValidUntil
		if expires.IsZero() {
			from := indicator.Modified
			if from.After(now) { // modified ở tương lai không được làm hạn dài thêm (06.17 mục 18.4).
				from = now
			}
			expires = from.Add(validity)
		}
		for _, value := range indicator.Values {
			live[value.Value] = live[value.Value] || expires.After(now)
		}
		return true
	})

	accepted := 0
	for _, alive := range live {
		if alive {
			accepted++
		}
	}
	response.Accepted = count(accepted)
	response.Indicators = count(report.Indicators + result.Bad) // Phần tử client bỏ cũng là chỉ dấu hỏng.
	bad := result.Bad
	for _, skip := range report.Skipped {
		n := skip.N
		if skip.Code == iocread.BadObject {
			n, bad = n+bad, 0
		}
		response.Skipped = append(response.Skipped, &integrationv1.IocSkipped{Code: skip.Code, Count: count(n)})
	}
	if bad > 0 { // BAD_OBJECT đứng đầu bảng mã nên chèn lên đầu.
		response.Skipped = slices.Insert(response.Skipped, 0, &integrationv1.IocSkipped{Code: iocread.BadObject, Count: count(bad)})
	}
	if expired := len(live) - accepted; expired > 0 {
		response.Skipped = append(response.Skipped, &integrationv1.IocSkipped{Code: iocExpired, Count: count(expired)})
	}
	for _, skip := range report.Examples[:min(len(report.Examples), iocTestExamples)] {
		response.Examples = append(response.Examples, &integrationv1.IocSkippedExample{
			ObjectId: objectID(result.Objects[skip.Position-1]), // Position đếm từ 1.
			Code:     skip.Code,
		})
	}
}

// objectID đọc id của một đối tượng để người cấu hình tra trên server TAXII. Giá trị do server
// đặt và đi thẳng ra trang, nên chỉ nhận chuỗi ASCII in được, đủ ngắn; không thì rỗng.
func objectID(data json.RawMessage) string {
	var object struct {
		ID string `json:"id"` // id STIX, dạng "indicator--<uuid>".
	}
	if json.Unmarshal(data, &object) != nil || len(object.ID) > iocMaxObjectID ||
		strings.ContainsFunc(object.ID, func(r rune) bool { return r < '!' || r > '~' }) {
		return ""
	}
	return object.ID
}
