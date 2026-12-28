package integrationservice_test

// Lời gọi của Alert Management tới Integration Service: ai được gọi, lời sai khuôn, kho lỗi,
// lô lớn, giao chồng nhau và đối soát sau khôi phục (06.22 mục 22.1 và 25).

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	integrationv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/integrationservice/v1"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

// failItemInserts làm mọi câu chèn mục của address lỗi với SQLSTATE code.
func (e *emailLab) failItemInserts(t *testing.T, address, code string) {
	t.Helper()
	for _, statement := range []string{
		`CREATE FUNCTION email_test_refuse() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			RAISE EXCEPTION 'lỗi do bài test' USING ERRCODE = '` + code + `';
		END $$`,
		"CREATE TRIGGER email_test_refuse BEFORE INSERT ON email_item FOR EACH ROW WHEN (NEW.address = '" + address +
			"') EXECUTE FUNCTION email_test_refuse()",
	} {
		_, err := e.admin.ExecContext(t.Context(), statement)
		require.NoError(t, err)
	}
}

// Chỉ Alert Management được giao cảnh báo, và nó không được gọi việc cấu hình.
func TestOnlyAlertManagementMayDeliver(t *testing.T) {
	t.Parallel()
	e := newEmailLab(t, emailSetup{stopped: true})
	gateway := integrationv1.NewEmailDeliveryServiceClient(e.conn(t, mtls.APIGateway))
	_, err := gateway.DeliverEmailMatches(t.Context(), &integrationv1.DeliverEmailMatchesRequest{})
	require.Equal(t, codes.PermissionDenied, status.Code(err), err)
	_, err = gateway.ReconcileEmailMatches(t.Context(), &integrationv1.ReconcileEmailMatchesRequest{})
	require.Equal(t, codes.PermissionDenied, status.Code(err), err)
	admin := integrationv1.NewEmailAdminServiceClient(e.conn(t, mtls.AlertManagement))
	_, err = admin.GetSmtpConfig(t.Context(), &integrationv1.GetSmtpConfigRequest{Actor: actor("admin")})
	require.Equal(t, codes.PermissionDenied, status.Code(err), err)
}

// Lời sai khuôn bị từ chối trọn và không ghi gì.
func TestMalformedDeliveryIsRejectedWhole(t *testing.T) {
	t.Parallel()
	e := newEmailLab(t, emailSetup{stopped: true})
	valid := func() *integrationv1.DeliverEmailMatchesRequest {
		rule := testRule("Kho", "truc@example.test")
		return &integrationv1.DeliverEmailMatchesRequest{
			Rules:   []*integrationv1.EmailRuleSnapshot{rule},
			Matches: []*integrationv1.EmailMatch{e.testMatch(rule, 5, "gấp")},
		}
	}
	for name, breakIt := range map[string]func(*integrationv1.DeliverEmailMatchesRequest){
		"ID quy tắc":       func(r *integrationv1.DeliverEmailMatchesRequest) { r.Rules[0].RuleId = "x" },
		"không người nhận": func(r *integrationv1.DeliverEmailMatchesRequest) { r.Rules[0].Recipients = nil },
		"21 người nhận":    func(r *integrationv1.DeliverEmailMatchesRequest) { r.Rules[0].Recipients = addresses(21) },
		"địa chỉ chèn lệnh": func(r *integrationv1.DeliverEmailMatchesRequest) {
			r.Rules[0].Recipients = []string{"a@example.test>\r\nRCPT TO:<b@example.test"}
		},
		"địa chỉ chữ hoa": func(r *integrationv1.DeliverEmailMatchesRequest) { r.Rules[0].Recipients = []string{"A@example.test"} },
		"cửa sổ 6 phút":   func(r *integrationv1.DeliverEmailMatchesRequest) { r.Rules[0].DigestMinutes = 6 },
		"ID nhóm":         func(r *integrationv1.DeliverEmailMatchesRequest) { r.Rules[0].GroupId = "x" },
		"quy tắc lặp": func(r *integrationv1.DeliverEmailMatchesRequest) {
			r.Rules = append(r.Rules, proto.CloneOf(r.Rules[0]))
		},
		"quy tắc không kèm": func(r *integrationv1.DeliverEmailMatchesRequest) { r.Rules = nil },
		"alert_id ngắn":     func(r *integrationv1.DeliverEmailMatchesRequest) { r.Matches[0].AlertId = []byte{1} },
		"mức 1":             func(r *integrationv1.DeliverEmailMatchesRequest) { r.Matches[0].SeverityId = 1 },
		"thiếu lúc khớp":    func(r *integrationv1.DeliverEmailMatchesRequest) { r.Matches[0].MatchedAt = nil },
		"giờ ngoài miền": func(r *integrationv1.DeliverEmailMatchesRequest) {
			r.Matches[0].TopicAt = &timestamppb.Timestamp{Seconds: 1 << 60}
		},
		"201 cảnh báo": func(r *integrationv1.DeliverEmailMatchesRequest) { r.Matches = repeat(r.Matches[0], 201) },
		"cập nhật sai": func(r *integrationv1.DeliverEmailMatchesRequest) { r.Updates = []*integrationv1.EmailMatchUpdate{{}} },
		"thư báo sai quy tắc": func(r *integrationv1.DeliverEmailMatchesRequest) {
			r.Notices = []*integrationv1.EmailRuleNotice{{NoticeId: uuid.NewString(), RuleId: uuid.NewString()}}
		},
	} {
		request := valid()
		breakIt(request)
		_, err := e.delivery.DeliverEmailMatches(t.Context(), request)
		require.Equal(t, codes.InvalidArgument, status.Code(err), "%s: %v", name, err)
	}
	require.Zero(t, e.count(t, "SELECT count(*) FROM email_item"))
	require.Zero(t, e.count(t, "SELECT count(*) FROM email_rule"))
	e.deliver(t, valid()) // Bản không sửa gì thì được nhận: bảng trên hỏng đúng vì chỗ sửa.
}

// addresses trả n địa chỉ khác nhau.
func addresses(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("nguoi%d@example.test", i)
	}
	return out
}

// repeat trả n bản của match.
func repeat(match *integrationv1.EmailMatch, n int) []*integrationv1.EmailMatch {
	out := make([]*integrationv1.EmailMatch, n)
	for i := range out {
		out[i] = match
	}
	return out
}

// Kho từ chối dữ liệu là INTERNAL, kho lỗi tạm là UNAVAILABLE; cả hai không ghi gì.
func TestStoreFailuresDuringDeliveryWriteNothing(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		sqlstate string     // Lỗi kho trả ở câu chèn.
		code     codes.Code // Mã gRPC bên gọi nhận.
	}{
		"vi phạm ràng buộc": {sqlstate: "23514", code: codes.Internal},
		"tranh chấp":        {sqlstate: "40001", code: codes.Unavailable},
		"kho đang tắt":      {sqlstate: "57P01", code: codes.Unavailable},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newEmailLab(t, emailSetup{stopped: true})
			e.failItemInserts(t, "hong@example.test", tt.sqlstate)
			rule := testRule("Kho", "tot@example.test", "hong@example.test")
			_, err := e.delivery.DeliverEmailMatches(t.Context(), &integrationv1.DeliverEmailMatchesRequest{
				Rules:   []*integrationv1.EmailRuleSnapshot{rule},
				Matches: []*integrationv1.EmailMatch{e.testMatch(rule, 5, "gấp")},
			})
			require.Equal(t, tt.code, status.Code(err), err)
			require.NotContains(t, status.Convert(err).Message(), "bài test", "chi tiết kho không ra khỏi dịch vụ")
			require.Zero(t, e.count(t, "SELECT count(*) FROM email_item"))
			require.Zero(t, e.count(t, "SELECT count(*) FROM email_rule"))
			require.NotContains(t, e.logs.String(), "@example.test", "log không mang địa chỉ người nhận")
		})
	}
}

// Chuỗi quá dài hay có ký tự điều khiển không làm hỏng lô: chúng được làm sạch và cắt.
func TestLongNamesDoNotBreakTheBatch(t *testing.T) {
	t.Parallel()
	e := newEmailLab(t, emailSetup{stopped: true})
	rule := testRule("tên\x00"+strings.Repeat("đ", 500), "truc@example.test")
	match := e.testMatch(rule, 5, "luật\x00\r\n"+strings.Repeat("ộ", 500))
	match.Hostnames = repeatString("máy\x00"+strings.Repeat("y", 1000), 50)
	match.GroupNames = []string{strings.Repeat("n", 1000)}
	e.send(t, rule, match)
	require.Equal(t, 100, e.count(t, "SELECT char_length(name) FROM email_rule"))
	require.Equal(t, 200, e.count(t, "SELECT char_length(detection_name) FROM email_item"))
	require.Equal(t, 10, e.count(t, "SELECT cardinality(hostnames) FROM email_item"))
	require.Equal(t, 255, e.count(t, "SELECT max(char_length(h)) FROM email_item, unnest(hostnames) AS h"))
	require.Equal(t, 200, e.count(t, "SELECT char_length(group_names[1]) FROM email_item"))
}

// repeatString trả n bản của value.
func repeatString(value string, n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = value
	}
	return out
}

// Lô lớn nhất: 200 cảnh báo, mỗi quy tắc 20 người nhận, mọi chuỗi ở trần, xong trong hạn 10
// giây của bên gọi.
func TestTheLargestBatchFitsTheCallDeadline(t *testing.T) {
	t.Parallel()
	e := newEmailLab(t, emailSetup{stopped: true})
	request := &integrationv1.DeliverEmailMatchesRequest{}
	for i := range 200 {
		rule := testRule(strings.Repeat("q", 100), addresses(20)...)
		match := e.testMatch(rule, 4, strings.Repeat("l", 200))
		match.Hostnames = repeatString(strings.Repeat("m", 255), 10)
		match.GroupNames = repeatString(strings.Repeat("n", 200), 10)
		request.Rules = append(request.Rules, rule)
		request.Matches = append(request.Matches, match)
		require.Len(t, request.Matches, i+1)
	}
	require.Less(t, proto.Size(request), 3<<20, "trong trần 3 MiB của bên gọi")
	started := time.Now()
	e.deliver(t, request)
	require.Less(t, time.Since(started), 10*time.Second)
	require.Equal(t, 4000, e.count(t, "SELECT count(*) FROM email_item"))
	t.Logf("4000 mục, %d byte, xong sau %s", proto.Size(request), time.Since(started).Round(time.Millisecond))
}

// Các lần giao chồng nhau của cùng một lô không sinh mục thứ hai và không lỗi.
func TestOverlappingDeliveriesAddOneItem(t *testing.T) {
	t.Parallel()
	e := newEmailLab(t, emailSetup{stopped: true})
	rule := testRule("Kho", "truc@example.test", "ktv@example.test")
	request := &integrationv1.DeliverEmailMatchesRequest{
		Rules:   []*integrationv1.EmailRuleSnapshot{rule},
		Matches: []*integrationv1.EmailMatch{e.testMatch(rule, 5, "một"), e.testMatch(rule, 4, "hai")},
	}
	reversed := proto.CloneOf(request)
	reversed.Matches[0], reversed.Matches[1] = reversed.Matches[1], reversed.Matches[0]
	var calls sync.WaitGroup
	errs := make([]error, 8)
	for i := range errs {
		calls.Go(func() {
			req := request
			if i%2 == 1 {
				req = reversed
			}
			_, errs[i] = e.delivery.DeliverEmailMatches(t.Context(), req)
		})
	}
	calls.Wait()
	for _, err := range errs {
		require.NoError(t, err)
	}
	require.Equal(t, 4, e.count(t, "SELECT count(*) FROM email_item"))
}

// keyOf là khoá đối soát của một lần khớp.
func keyOf(match *integrationv1.EmailMatch) *integrationv1.EmailMatchKey {
	return &integrationv1.EmailMatchKey{RuleId: match.GetRuleId(), AlertId: match.GetAlertId(), MatchedAt: match.GetMatchedAt()}
}

// markRestoredSQL trả câu mark_restored mà scripts/lab-restore.sh chạy sau khi khôi phục database của Integration
// Service. Bài thử đọc từ script thay vì chép lại, nên xoá hay sửa sai câu đó thì bài hỏng.
func markRestoredSQL(t *testing.T) string {
	t.Helper()
	script, err := os.ReadFile("../../../scripts/lab-restore.sh")
	require.NoError(t, err)
	// Câu nằm trong dòng echo có chú thích mark_restored, không chứa dấu nháy kép.
	match := regexp.MustCompile(`echo "([^"]+)" \| # mark_restored`).FindSubmatch(script)
	require.NotNil(t, match, "lab-restore.sh không còn câu mark_restored")
	return string(match[1])
}

// Đối soát trả đúng các lần khớp chưa có, kể cả lần khớp mới của cảnh báo đã có mục cũ; sau
// khi khôi phục kho và chạy mark_restored, không thiếu thư và thư lặp ghi "có thể trùng"
// (Đ28).
func TestReconcileAfterRestore(t *testing.T) {
	t.Parallel()
	e := newEmailLab(t, emailSetup{stopped: true})
	rule := testRule("Kho", "truc@example.test")
	kept, lost, old := e.testMatch(rule, 5, "còn"), e.testMatch(rule, 5, "mất"), e.testMatch(rule, 4, "cũ")
	old.TooOld = true
	e.send(t, rule, kept, old)

	newer := proto.CloneOf(old)
	newer.TooOld = false
	newer.MatchedAt = timestamppb.New(old.GetMatchedAt().AsTime().Add(time.Second))
	response, err := e.delivery.ReconcileEmailMatches(t.Context(), &integrationv1.ReconcileEmailMatchesRequest{
		Keys: []*integrationv1.EmailMatchKey{keyOf(kept), keyOf(lost), keyOf(old), keyOf(newer)},
	})
	require.NoError(t, err)
	require.Len(t, response.GetMissing(), 2)
	require.True(t, proto.Equal(keyOf(lost), response.GetMissing()[0]))
	require.True(t, proto.Equal(keyOf(newer), response.GetMissing()[1]))

	// Bước của người vận hành sau khi khôi phục (06.22 mục 25): chạy đúng câu mà script khôi phục chạy.
	_, err = e.admin.ExecContext(t.Context(), markRestoredSQL(t))
	require.NoError(t, err)
	lost.Redelivery, newer.Redelivery = true, true
	e.send(t, rule, lost, newer)
	require.Equal(t, 3, e.count(t, "SELECT count(*) FROM email_item WHERE state = 'pending' AND possibly_duplicate"))
	e.advance(5*time.Minute + time.Second) // Qua cửa sổ gom của mục mức Cao: cả ba đi một thư.
	e.start(t, nil)
	mails := e.waitMails(t, 1)
	for _, name := range []string{"còn", "mất", "cũ"} {
		require.Contains(t, mails[0].Body, name)
	}
}
