package detectionengine_test

// Danh sách IoC qua cổng gRPC trên PostgreSQL thật (LLD 06.17 mục 3, 5.1, 5.3): luật hệ
// thống, nhập, xem, lọc, phân quyền và kiểm toán.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	dev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	"github.com/duongbui234/edr-server-go/internal/detectionengine/ledger"
	"github.com/duongbui234/edr-server-go/internal/eventread"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// Các giá trị IoC giả, đúng khuôn: hai SHA-256 và ba IP công cộng dành cho tài liệu.
var (
	shaOne = strings.Repeat("a1", 32)
	shaTwo = strings.Repeat("b2", 32)
)

const (
	ipOne   = "203.0.113.10"
	ipTwo   = "198.51.100.20"
	ipThree = "192.0.2.30"
)

// csvFile ghép các dòng thành một tệp CSV, dòng đầu là tên cột.
func csvFile(lines ...string) []byte { return []byte(strings.Join(lines, "\n") + "\n") }

// iocLab dựng một lab đã có luật "Đối chiếu IoC" với mốc là mark, và cổng gRPC của nó.
func iocLab(t *testing.T) (*lab, *rulesAPI) {
	t.Helper()
	l := newLab(t, limits)
	require.True(t, seedIocRule(t, l))
	return l, serveRules(t, l)
}

// seedIocRule chạy phần của lệnh seed tạo luật IoC và trả true khi vừa tạo.
func seedIocRule(t *testing.T, l *lab) bool {
	t.Helper()
	rec := audit.New("detection-engine", slog.New(slog.DiscardHandler), prometheus.NewRegistry())
	created, err := l.EnsureIocRule(t.Context(), mark, rec)
	require.NoError(t, err)
	return created
}

// importIoc nhập (hoặc kiểm, khi dry) content vào danh sách name.
func (a *rulesAPI) importIoc(t *testing.T, who *am.AdminActor, name string, revision int32, dry bool, content []byte) (*dev1.ImportIocListResponse, error) {
	t.Helper()
	return a.client.ImportIocList(t.Context(), &dev1.ImportIocListRequest{
		Actor: who, RequestId: uuid.NewString(), ListName: name, FileName: "nguon.csv", Content: content,
		ExpectedRevision: revision, DryRun: dry,
	})
}

// imported nhập thật content và đòi phải thành công.
func (a *rulesAPI) imported(t *testing.T, name string, revision int32, content []byte) *dev1.ImportIocListResponse {
	t.Helper()
	resp, err := a.importIoc(t, analyst(), name, revision, false, content)
	require.NoError(t, err)
	require.Empty(t, resp.GetErrors())
	require.True(t, resp.GetCommitted())
	return resp
}

// iocLists đọc các danh sách IoC.
func (a *rulesAPI) iocLists(t *testing.T) []*dev1.IocList {
	t.Helper()
	resp, err := a.client.ListIocLists(t.Context(), &dev1.ListIocListsRequest{Actor: actor()})
	require.NoError(t, err)
	return resp.GetLists()
}

// iocEntries đọc một trang IoC theo req; actor được điền sẵn.
func (a *rulesAPI) iocEntries(t *testing.T, req *dev1.ListIocEntriesRequest) *dev1.ListIocEntriesResponse {
	t.Helper()
	req.Actor = actor()
	resp, err := a.client.ListIocEntries(t.Context(), req)
	require.NoError(t, err)
	return resp
}

// values trả giá trị và tình trạng của mỗi dòng, dạng "giá-trị TÌNH_TRẠNG".
func values(resp *dev1.ListIocEntriesResponse) []string {
	var out []string
	for _, e := range resp.GetEntries() {
		out = append(out, e.GetValue()+" "+strings.TrimPrefix(e.GetState().String(), "IOC_STATE_"))
	}
	return out
}

// Thiếu lệnh seed thì không nhập được: danh sách không có luật nào đối chiếu sẽ làm người
// nhập tin là đang được bảo vệ.
func TestIocImportNeedsTheSeededRule(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	api := serveRules(t, l)

	_, err := api.importIoc(t, analyst(), "Nguồn A", 0, false, csvFile("value", ipOne))

	require.Equal(t, codes.Unavailable, status.Code(err), "%v", err)
	require.Equal(t, "IOC_NOT_READY", rpcerr.Reason(err))
	require.Empty(t, api.iocLists(t))
	require.Equal(t, []string{"ioc.import failure not_ready"}, l.auditTrail(t))

	require.True(t, seedIocRule(t, l))
	require.False(t, seedIocRule(t, l), "chạy lại seed không tạo luật thứ hai")
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM rule WHERE source = 'system' AND mode = 'alert'`))
	api.imported(t, "Nguồn A", 0, csvFile("value", ipOne))
}

// Kiểm tệp chỉ so; Nhập ghi danh sách, kiểm toán và việc đối chiếu lùi 7 ngày cho giá trị
// mới; nhập lại cùng tên thay trọn nội dung.
func TestIocImportReplacesTheList(t *testing.T) {
	t.Parallel()
	l, api := iocLab(t)
	who := analyst()
	who.Username = "phân-tích-1"
	first := csvFile("value,type,severity,expires_at,description",
		shaOne+",sha256,critical,2027-06-01,Mã độc A",
		ipOne+",ip,,,Máy chủ điều khiển",
		ipTwo+",,low,,")

	// Kiểm tệp: báo điều sẽ xảy ra, không ghi gì.
	seq := l.number(t, `SELECT change_seq FROM rule WHERE rule_id = $1`, ledger.IocRuleID)
	dry, err := api.importIoc(t, who, "Nguồn A", 0, true, first)
	require.NoError(t, err)
	require.False(t, dry.GetCommitted())
	require.EqualValues(t, 3, dry.GetSummary().GetAdded())
	require.EqualValues(t, 3, dry.GetSummary().GetActiveTotal())
	require.Empty(t, api.iocLists(t))
	require.Zero(t, l.number(t, `SELECT count(*) FROM audit_events WHERE action = 'ioc.import'`))
	require.Empty(t, l.tasks(t, ledger.IocRuleID, "gap"))
	require.Equal(t, seq, l.number(t, `SELECT change_seq FROM rule WHERE rule_id = $1`, ledger.IocRuleID))

	// Nhập.
	resp, err := api.importIoc(t, who, "Nguồn A", 0, false, first)
	require.NoError(t, err)
	require.True(t, resp.GetCommitted())
	require.NotEmpty(t, resp.GetListId())
	require.NotEmpty(t, resp.GetScanId())
	lists := api.iocLists(t)
	require.Len(t, lists, 1)
	require.Equal(t, "Nguồn A", lists[0].GetName())
	require.EqualValues(t, 1, lists[0].GetRevision())
	require.Equal(t, "nguon.csv", lists[0].GetFileName())
	require.Equal(t, "phân-tích-1", lists[0].GetImportedBy())
	require.EqualValues(t, 3, lists[0].GetActive())

	entries := api.iocEntries(t, &dev1.ListIocEntriesRequest{}).GetEntries()
	require.Len(t, entries, 3)
	require.Equal(t, ipTwo, entries[0].GetValue(), "xếp theo giá trị")
	require.EqualValues(t, 2, entries[0].GetSeverityId(), "low")
	require.Equal(t, ipOne, entries[1].GetValue())
	require.EqualValues(t, 3, entries[1].GetSeverityId(), "cột trống: IP là medium")
	require.WithinDuration(t, time.Now().Add(90*24*time.Hour), entries[1].GetExpiresAt().AsTime(), time.Minute)
	require.Equal(t, shaOne, entries[2].GetValue())
	require.Equal(t, "sha256", entries[2].GetKind())
	require.Equal(t, "Mã độc A", entries[2].GetDescription())
	require.Equal(t, time.Date(2027, 6, 1, 17, 0, 0, 0, time.UTC), entries[2].GetExpiresAt().AsTime(), "hết ngày 01/06 theo giờ Việt Nam")

	// Giá trị mới được đối chiếu lùi 7 ngày tính từ mốc hiện tại của luật, có cảnh báo.
	gaps := l.tasks(t, ledger.IocRuleID, "gap")
	require.Len(t, gaps, 1)
	require.Equal(t, "ioc", gaps[0].Reason)
	require.Equal(t, mark.Add(-7*24*time.Hour), gaps[0].From)
	require.Equal(t, mark, gaps[0].To)
	require.Equal(t, 3, l.number(t, `SELECT count(*) FROM ioc_retro`))
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM scan_task WHERE kind = 'gap' AND alert_only`))
	require.Greater(t, l.number(t, `SELECT change_seq FROM rule WHERE rule_id = $1`, ledger.IocRuleID), seq)

	digest := sha256.Sum256(first)
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM audit_events WHERE action = 'ioc.import' AND outcome = 'success' AND event_type = 'ioc_change'
		AND object_type = 'ioc_list' AND object_id = $1 AND actor_id = $2 AND details->>'sha256' = $3 AND details->>'added' = '3' AND details->>'list' = 'Nguồn A'`,
		resp.GetListId(), who.GetUserId(), hex.EncodeToString(digest[:])))

	// Nhập lại cùng tên (không phân biệt hoa thường): thêm một, giữ hai, bỏ một.
	second := csvFile("value;severity", shaOne+";low", ipOne+";", ipThree+";")
	again := api.imported(t, "nguồn a", 1, second)
	require.EqualValues(t, 1, again.GetSummary().GetAdded())
	require.EqualValues(t, 2, again.GetSummary().GetKept())
	require.EqualValues(t, 1, again.GetSummary().GetRemoved())
	require.Equal(t, resp.GetListId(), again.GetListId())
	require.Equal(t, []string{ipThree + " ACTIVE", ipOne + " ACTIVE", shaOne + " ACTIVE"}, values(api.iocEntries(t, &dev1.ListIocEntriesRequest{})))
	lists = api.iocLists(t)
	require.Len(t, lists, 1)
	require.EqualValues(t, 2, lists[0].GetRevision())
	require.Equal(t, "Nguồn A", lists[0].GetName(), "giữ cách viết của lần đầu")
	require.Equal(t, 4, l.number(t, `SELECT count(*) FROM ioc_retro`), "chỉ giá trị mới được đối chiếu lùi")
}

// Hai người nhập cùng một danh sách: người sau phải xem lại trước khi đè.
func TestIocImportRefusesAStaleRevision(t *testing.T) {
	t.Parallel()
	l, api := iocLab(t)
	api.imported(t, "Nguồn A", 0, csvFile("value", ipOne))

	for name, revision := range map[string]int32{"Nguồn A": 0, "NGUỒN A": 7, "Chưa có": 1} {
		_, err := api.importIoc(t, analyst(), name, revision, false, csvFile("value", ipTwo))
		require.Equal(t, codes.Aborted, status.Code(err), "%s: %v", name, err)
		require.Equal(t, "IOC_LIST_CHANGED", rpcerr.Reason(err), name)
	}

	require.Equal(t, []string{ipOne + " ACTIVE"}, values(api.iocEntries(t, &dev1.ListIocEntriesRequest{})))
	require.Equal(t, 3, l.number(t, `SELECT count(*) FROM audit_events WHERE action = 'ioc.import' AND reason_code = 'list_changed'`))
}

// Một dòng sai thì không nhập dòng nào; phản hồi chỉ đúng chỗ sai.
func TestIocImportRejectsTheWholeFileOnOneBadRow(t *testing.T) {
	t.Parallel()
	l, api := iocLab(t)
	api.imported(t, "Nguồn A", 0, csvFile("value", ipOne))
	bad := csvFile("value", ipTwo, "10.0.0.8", "evil.example")

	for _, dry := range []bool{true, false} {
		resp, err := api.importIoc(t, analyst(), "Nguồn A", 1, dry, bad)
		require.NoError(t, err)
		require.False(t, resp.GetCommitted())
		require.Nil(t, resp.GetSummary())
		require.EqualValues(t, 2, resp.GetErrorCount())
		require.Len(t, resp.GetErrors(), 2)
		require.EqualValues(t, 3, resp.GetErrors()[0].GetLine())
		require.Equal(t, "IP_INTERNAL", resp.GetErrors()[0].GetCode())
		require.Equal(t, "VALUE_UNSUPPORTED", resp.GetErrors()[1].GetCode())
	}

	require.Equal(t, []string{ipOne + " ACTIVE"}, values(api.iocEntries(t, &dev1.ListIocEntriesRequest{})))
	require.Equal(t, []string{"ioc.import success", "ioc.import failure file_invalid"}, l.auditTrail(t)[1:], "lần kiểm không ghi")
}

// Hết hạn, bị loại trừ và đã thu hồi: vẫn nhận, đếm riêng; nhập lại làm giá trị đã thu hồi
// có hiệu lực.
func TestIocImportCountsExpiredExcludedAndRevived(t *testing.T) {
	t.Parallel()
	_, api := iocLab(t)
	api.imported(t, "Nguồn A", 0, csvFile("value", ipOne, ipTwo))
	who := analyst()
	who.Username = "người khác"
	_, err := api.revoke(t, who, ipOne, "báo nhầm")
	require.NoError(t, err)
	_, err = api.exclude(t, who, ipThree, "máy chủ của tổ chức")
	require.NoError(t, err)

	revoked := api.iocEntries(t, &dev1.ListIocEntriesRequest{State: dev1.IocState_IOC_STATE_REVOKED}).GetEntries()
	require.Len(t, revoked, 1)
	require.Equal(t, "người khác", revoked[0].GetRevokedBy())
	require.Equal(t, "báo nhầm", revoked[0].GetRevokeReason())
	require.NotNil(t, revoked[0].GetRevokedAt())

	resp := api.imported(t, "Nguồn A", 1, csvFile("value,expires_at", ipOne+",", ipTwo+",2026-01-01", ipThree+",", ipOne+","))

	summary := resp.GetSummary()
	require.EqualValues(t, 1, summary.GetRevived())
	require.EqualValues(t, 1, summary.GetExpired())
	require.EqualValues(t, 1, summary.GetExcluded())
	require.EqualValues(t, 1, summary.GetDuplicated())
	require.EqualValues(t, 1, summary.GetActiveTotal())
	require.Equal(t, []string{ipThree + " EXCLUDED", ipTwo + " EXPIRED", ipOne + " ACTIVE"}, values(api.iocEntries(t, &dev1.ListIocEntriesRequest{})))
	one := api.iocLists(t)[0]
	require.Equal(t, []int32{1, 1, 0, 1}, []int32{one.GetActive(), one.GetExpired(), one.GetRevoked(), one.GetExcluded()})
}

// Trần 50.000 giá trị đang hiệu lực: lần nhập vượt trần bị từ chối, giá trị đã có sẵn thì
// không tính thêm.
func TestIocImportStopsAtTheActiveLimit(t *testing.T) {
	t.Parallel()
	l, api := iocLab(t)
	first := api.imported(t, "Đầy", 0, csvFile("value", ipOne))
	l.exec(t, `INSERT INTO ioc_entry (list_id, value, kind, severity_id, description, expires_at)
		SELECT $1, md5(n::text), 'md5', 3, '', now() + interval '1 day' FROM generate_series(1, 49999) AS n`, first.GetListId())

	for _, dry := range []bool{true, false} {
		_, err := api.importIoc(t, analyst(), "Thêm", 0, dry, csvFile("value", ipTwo))
		require.Equal(t, codes.FailedPrecondition, status.Code(err), "%v", err)
		require.Equal(t, "IOC_LIMIT", rpcerr.Reason(err))
		info, ok := status.Convert(err).Details()[0].(*errdetails.ErrorInfo)
		require.True(t, ok)
		require.Equal(t, map[string]string{"active": "50000", "adding": "1"}, info.GetMetadata())
	}
	require.Len(t, api.iocLists(t), 1)

	same := api.imported(t, "Thêm", 0, csvFile("value", ipOne))
	require.EqualValues(t, 50000, same.GetSummary().GetActiveTotal())
	require.Empty(t, same.GetScanId(), "không có giá trị mới có hiệu lực thì không đối chiếu lùi")
}

// Không ghi được kiểm toán thì danh sách cũ còn nguyên.
func TestIocImportIsNotSavedWithoutItsAuditRecord(t *testing.T) {
	t.Parallel()
	l, api := iocLab(t)
	api.imported(t, "Nguồn A", 0, csvFile("value", ipOne))
	l.exec(t, `REVOKE INSERT ON audit_events FROM detection_engine_runtime`)

	_, err := api.importIoc(t, analyst(), "Nguồn A", 1, false, csvFile("value", ipTwo))

	require.Equal(t, codes.Unavailable, status.Code(err), "%v", err)
	require.Equal(t, []string{ipOne + " ACTIVE"}, values(api.iocEntries(t, &dev1.ListIocEntriesRequest{})))
	require.Equal(t, 1, l.number(t, `SELECT revision FROM ioc_list`))
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM scan_task WHERE kind = 'gap'`))
}

// Trang IoC lọc theo danh sách, loại, tình trạng, phần đầu giá trị và chia trang.
func TestIocEntriesAreFilteredAndPaged(t *testing.T) {
	t.Parallel()
	_, api := iocLab(t)
	a := api.imported(t, "A", 0, csvFile("value", shaOne, shaTwo, ipOne)).GetListId()
	api.imported(t, "B", 0, csvFile("value,expires_at", ipOne+",", ipTwo+",2026-01-01"))

	entries := func(req *dev1.ListIocEntriesRequest) []string { return values(api.iocEntries(t, req)) }
	require.Equal(t, []string{ipOne + " ACTIVE", shaOne + " ACTIVE", shaTwo + " ACTIVE"}, entries(&dev1.ListIocEntriesRequest{ListId: a}))
	require.Equal(t, []string{shaOne + " ACTIVE", shaTwo + " ACTIVE"}, entries(&dev1.ListIocEntriesRequest{Kind: "sha256"}))
	require.Equal(t, []string{ipTwo + " EXPIRED"}, entries(&dev1.ListIocEntriesRequest{State: dev1.IocState_IOC_STATE_EXPIRED}))
	require.Equal(t, []string{shaTwo + " ACTIVE"}, entries(&dev1.ListIocEntriesRequest{Q: " B2B2 "}))
	require.Empty(t, entries(&dev1.ListIocEntriesRequest{Q: "%"}), "ký tự đại diện là chữ thường")
	require.Empty(t, entries(&dev1.ListIocEntriesRequest{Q: "_03.0"}))
	// value chỉ lấy đúng một giá trị, ở mọi danh sách có nó: đi từ cảnh báo tới IoC không được kéo theo
	// địa chỉ khác có cùng phần đầu.
	require.Equal(t, []string{ipOne + " ACTIVE", ipOne + " ACTIVE"}, entries(&dev1.ListIocEntriesRequest{Value: " " + ipOne}))
	require.Empty(t, entries(&dev1.ListIocEntriesRequest{Value: ipOne[:len(ipOne)-1]}))

	// Đi hết các trang hai dòng: không lặp, không sót, kể cả giá trị có ở hai danh sách.
	var seen []string
	cursor := ""
	for range 5 {
		page := api.iocEntries(t, &dev1.ListIocEntriesRequest{Limit: 2, Cursor: cursor})
		require.LessOrEqual(t, len(page.GetEntries()), 2)
		for _, e := range page.GetEntries() {
			seen = append(seen, e.GetValue()+" "+e.GetListName())
		}
		if cursor = page.GetNextCursor(); cursor == "" {
			break
		}
	}
	require.ElementsMatch(t, []string{ipTwo + " B", ipOne + " A", ipOne + " B", shaOne + " A", shaTwo + " A"}, seen)
	require.Len(t, seen, 5)

	for name, req := range map[string]*dev1.ListIocEntriesRequest{
		"loại lạ":         {Kind: "domain"},
		"tình trạng lạ":   {State: 99},
		"ID sai":          {ListId: "abc"},
		"limit quá trần":  {Limit: 201},
		"limit âm":        {Limit: -1},
		"cursor sai":      {Cursor: "!!"},
		"từ tìm quá dài":  {Q: strings.Repeat("a", 65)},
		"cursor vô nghĩa": {Cursor: "YWJj"},
		"giá trị quá dài": {Value: strings.Repeat("a", 65)},
	} {
		req.Actor = actor()
		_, err := api.client.ListIocEntries(t.Context(), req)
		require.Equal(t, codes.InvalidArgument, status.Code(err), "%s: %v", name, err)
	}
}

// Read-only xem được mà không đổi được; chỉ API Gateway gọi được; tham số sai bị từ chối.
func TestIocAccessAndArguments(t *testing.T) {
	t.Parallel()
	l, api := iocLab(t)
	content := csvFile("value", ipOne)

	for _, dry := range []bool{true, false} {
		_, err := api.importIoc(t, actor(), "Nguồn A", 0, dry, content)
		require.Equal(t, codes.PermissionDenied, status.Code(err), "%v", err)
	}
	require.Equal(t, []string{"ioc.import failure forbidden"}, l.auditTrail(t)[1:])
	require.Empty(t, api.iocLists(t))

	// Service khác bị chặn ngay ở bắt tay mTLS, như mọi RPC của Detection engine.
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	_, err := api.dial(t, mtls.AgentGateway).ListIocLists(ctx, &dev1.ListIocListsRequest{Actor: actor()})
	require.Equal(t, codes.Unavailable, status.Code(err), "%v", err)

	for name, req := range map[string]*dev1.ImportIocListRequest{
		"tên trống":       {ListName: "  ", FileName: "a.csv"},
		"tên quá dài":     {ListName: strings.Repeat("ă", 101), FileName: "a.csv"},
		"tên xuống dòng":  {ListName: "a\nb", FileName: "a.csv"},
		"thiếu tên tệp":   {ListName: "A"},
		"số danh sách âm": {ListName: "A", FileName: "a.csv", ExpectedRevision: -1},
	} {
		req.Actor, req.Content = analyst(), content
		_, err := api.client.ImportIocList(t.Context(), req)
		require.Equal(t, codes.InvalidArgument, status.Code(err), "%s: %v", name, err)
	}
}

// Luật "Đối chiếu IoC" đi làn riêng, tạm dừng được mà không chạy thử được, và hiện ở trang
// Luật không bị coi là chậm chỉ vì đang đối chiếu lùi.
func TestIocRuleRunsInItsOwnLane(t *testing.T) {
	t.Parallel()
	l, api := iocLab(t)
	l.rule(t, spec{}) // Một luật lọc của SOC.
	api.imported(t, "Nguồn A", 0, csvFile("value", ipOne))

	// Làn lọc chỉ nhận luật của SOC, làn IoC chỉ nhận luật IoC.
	for lane, language := range map[ledger.Lane]string{ledger.Filters: "pipe", ledger.Indicators: "ioc"} {
		lot := l.claim(t, lane)
		require.Len(t, lot.Rules, 1, fmt.Sprint(lane))
		require.Equal(t, language, lot.Rules[0].Language)
	}

	var rule *dev1.Rule
	for _, r := range api.list(t) {
		if r.GetRuleId() == ledger.IocRuleID.String() {
			rule = r
		}
	}
	require.NotNil(t, rule)
	require.Equal(t, "system", rule.GetSource())
	require.Equal(t, "Đối chiếu IoC", rule.GetContent().GetName())
	require.Zero(t, rule.GetHealth().GetUnscannedSeconds())

	_, err := api.setMode(t, analyst(), rule, dev1.RuleMode_RULE_MODE_TRIAL)
	require.Equal(t, "RULE_MODE_NOT_ALLOWED", rpcerr.Reason(err), "%v", err)
	paused, err := api.setMode(t, analyst(), rule, dev1.RuleMode_RULE_MODE_PAUSED)
	require.NoError(t, err)
	_, err = api.setMode(t, analyst(), paused, dev1.RuleMode_RULE_MODE_ALERT)
	require.NoError(t, err)
}

// revoke thu hồi value với lý do reason, như khi bấm từ một cảnh báo: không có danh sách nào được chọn.
func (a *rulesAPI) revoke(t *testing.T, who *am.AdminActor, value, reason string) (*dev1.RevokeIocResponse, error) {
	t.Helper()
	return a.revokeIn(t, who, "", value, reason)
}

// revokeIn như revoke nhưng bấm ở dòng của danh sách list, như trang IoC gửi lên.
func (a *rulesAPI) revokeIn(t *testing.T, who *am.AdminActor, list, value, reason string) (*dev1.RevokeIocResponse, error) {
	t.Helper()
	return a.client.RevokeIoc(t.Context(), &dev1.RevokeIocRequest{
		Actor:     who,              // Người thu hồi; vai trò quyết định được làm hay không.
		RequestId: uuid.NewString(), // Mỗi lượt gọi một mã, như API Gateway.
		Value:     value,            // Giá trị cần thu hồi, chưa chuẩn hoá.
		Reason:    reason,           // Bắt buộc; trống thì bị từ chối.
		ListId:    list,             // Danh sách của dòng được bấm; rỗng là mọi danh sách.
	})
}

// exclude loại trừ value với lý do reason.
func (a *rulesAPI) exclude(t *testing.T, who *am.AdminActor, value, reason string) (*dev1.AddIocExclusionResponse, error) {
	t.Helper()
	return a.client.AddIocExclusion(t.Context(), &dev1.AddIocExclusionRequest{Actor: who, RequestId: uuid.NewString(), Value: value, Reason: reason})
}

// unexclude bỏ loại trừ value với lý do reason.
func (a *rulesAPI) unexclude(t *testing.T, who *am.AdminActor, value, reason string) (*dev1.RemoveIocExclusionResponse, error) {
	t.Helper()
	return a.client.RemoveIocExclusion(t.Context(), &dev1.RemoveIocExclusionRequest{Actor: who, RequestId: uuid.NewString(), Value: value, Reason: reason})
}

// deleteList xoá danh sách id ở đúng số revision.
func (a *rulesAPI) deleteList(t *testing.T, who *am.AdminActor, id string, revision int32, reason string) error {
	t.Helper()
	_, err := a.client.DeleteIocList(t.Context(), &dev1.DeleteIocListRequest{
		Actor: who, RequestId: uuid.NewString(), ListId: id, ExpectedRevision: revision, Reason: reason,
	})
	return err
}

// exclusions trả giá trị của một trang danh sách loại trừ và cursor của trang sau.
func (a *rulesAPI) exclusions(t *testing.T, limit int32, cursor string) ([]string, string) {
	t.Helper()
	resp, err := a.client.ListIocExclusions(t.Context(), &dev1.ListIocExclusionsRequest{Actor: actor(), Limit: limit, Cursor: cursor})
	require.NoError(t, err)
	var out []string
	for _, x := range resp.GetExclusions() {
		out = append(out, x.GetValue())
	}
	return out, resp.GetNextCursor()
}

// active trả các giá trị đang hiệu lực, mỗi giá trị một lần: đúng tập mà vòng quét đối chiếu.
func (a *rulesAPI) active(t *testing.T) []string {
	t.Helper()
	resp := a.iocEntries(t, &dev1.ListIocEntriesRequest{State: dev1.IocState_IOC_STATE_ACTIVE})
	var out []string
	for _, e := range resp.GetEntries() {
		if len(out) == 0 || out[len(out)-1] != e.GetValue() {
			out = append(out, e.GetValue())
		}
	}
	return out
}

// Thu hồi đánh dấu giá trị ở mọi danh sách đang có nó; nhập lại tệp còn giá trị đó thì nó
// có hiệu lực lại ở danh sách được nhập, và lần kiểm nói trước.
func TestIocRevokeStopsTheValueOnEveryList(t *testing.T) {
	t.Parallel()
	l, api := iocLab(t)
	api.imported(t, "A", 0, csvFile("value", ipOne, ipTwo))
	api.imported(t, "B", 0, csvFile("value", ipOne))
	seq := l.number(t, `SELECT change_seq FROM rule WHERE rule_id = $1`, ledger.IocRuleID)
	who := analyst()
	who.Username = "phân-tích-2"

	// Gõ kiểu IPv4 viết trong IPv6 vẫn là cùng một giá trị.
	resp, err := api.revoke(t, who, " ::ffff:"+ipOne+" ", "  máy chủ đã sạch ")

	require.NoError(t, err)
	require.EqualValues(t, 2, resp.GetLists())
	require.Equal(t, []string{ipTwo}, api.active(t))
	revoked := api.iocEntries(t, &dev1.ListIocEntriesRequest{State: dev1.IocState_IOC_STATE_REVOKED}).GetEntries()
	require.Len(t, revoked, 2)
	require.Equal(t, "phân-tích-2", revoked[0].GetRevokedBy())
	require.Equal(t, "máy chủ đã sạch", revoked[0].GetRevokeReason())
	require.Greater(t, l.number(t, `SELECT change_seq FROM rule WHERE rule_id = $1`, ledger.IocRuleID), seq, "lượt quét đang chạy phải đọc lại")
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM audit_events WHERE action = 'ioc.revoke' AND outcome = 'success' AND event_type = 'ioc_change'
		AND object_type = 'ioc' AND object_id = $1 AND actor_id = $2 AND details->>'reason' = 'máy chủ đã sạch' AND details->>'lists' = '2'`,
		ipOne, who.GetUserId()))

	// Không còn gì để thu hồi: báo rõ, không ghi một lý do chẳng gắn vào đâu.
	_, err = api.revoke(t, who, ipOne, "lần nữa")
	require.Equal(t, codes.NotFound, status.Code(err), "%v", err)
	require.Equal(t, "IOC_NOT_FOUND", rpcerr.Reason(err))
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM audit_events WHERE action = 'ioc.revoke' AND reason_code = 'not_found'`))

	dry, err := api.importIoc(t, analyst(), "A", 1, true, csvFile("value", ipOne, ipTwo))
	require.NoError(t, err)
	require.EqualValues(t, 1, dry.GetSummary().GetRevived())
	// Đóng việc đối chiếu lùi cũ: còn việc chờ thì giá trị sống lại được nối vào đó (06.17 mục 22), và số việc không nói được gì.
	l.exec(t, `UPDATE scan_task SET state = 'done' WHERE reason = 'ioc'`)
	tasks := len(l.tasks(t, ledger.IocRuleID, "gap"))
	api.imported(t, "A", 1, csvFile("value", ipOne, ipTwo))
	require.Equal(t, []string{ipTwo, ipOne}, api.active(t))
	require.Len(t, l.tasks(t, ledger.IocRuleID, "gap"), tasks+1, "giá trị sống lại được đối chiếu lùi")
	one := api.iocEntries(t, &dev1.ListIocEntriesRequest{State: dev1.IocState_IOC_STATE_REVOKED}).GetEntries()
	require.Len(t, one, 1)
	require.Equal(t, "B", one[0].GetListName(), "danh sách không nhập lại giữ dấu thu hồi")
}

// Loại trừ tắt giá trị ở mọi danh sách, kể cả danh sách nhập sau; bỏ loại trừ thì có hiệu
// lực lại và được đối chiếu lùi.
func TestIocExclusionCoversLaterLists(t *testing.T) {
	t.Parallel()
	l, api := iocLab(t)
	who := analyst()
	who.Username = "phân-tích-3"

	// Loại trừ được cả giá trị chưa danh sách nào có.
	added, err := api.exclude(t, who, strings.ToUpper(shaOne), "công cụ nội bộ")
	require.NoError(t, err)
	require.Equal(t, shaOne, added.GetExclusion().GetValue())
	require.Equal(t, "sha256", added.GetExclusion().GetKind())
	require.Equal(t, "công cụ nội bộ", added.GetExclusion().GetReason())
	require.Equal(t, "phân-tích-3", added.GetExclusion().GetCreatedBy())
	require.WithinDuration(t, time.Now(), added.GetExclusion().GetCreatedAt().AsTime(), time.Minute)

	resp := api.imported(t, "A", 0, csvFile("value", shaOne, ipOne))
	require.EqualValues(t, 1, resp.GetSummary().GetExcluded())
	api.imported(t, "B", 0, csvFile("value", shaOne))
	require.Equal(t, []string{ipOne}, api.active(t))
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM ioc_retro`), "giá trị bị loại trừ không đối chiếu lùi")

	_, err = api.exclude(t, who, shaOne, "lần nữa")
	require.Equal(t, codes.AlreadyExists, status.Code(err), "%v", err)
	require.Equal(t, "IOC_ALREADY_EXCLUDED", rpcerr.Reason(err))

	_, err = api.exclude(t, who, ipTwo, "máy quét của đội")
	require.NoError(t, err)
	page, cursor := api.exclusions(t, 1, "")
	require.Equal(t, []string{ipTwo}, page, "xếp theo giá trị")
	page, cursor = api.exclusions(t, 1, cursor)
	require.Equal(t, []string{shaOne}, page)
	require.Empty(t, cursor)

	removed, err := api.unexclude(t, who, shaOne, "hoá ra là mã độc thật")
	require.NoError(t, err)
	require.NotEmpty(t, removed.GetScanId())
	require.Equal(t, []string{ipOne, shaOne}, api.active(t))
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM ioc_retro WHERE task_id = $1 AND value = $2`, removed.GetScanId(), shaOne))
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM scan_task WHERE task_id = $1 AND reason = 'ioc' AND scan_to = $2 AND alert_only`,
		removed.GetScanId(), mark))

	// Bỏ loại trừ một giá trị chưa danh sách nào có: không có gì để đối chiếu lùi.
	none, err := api.unexclude(t, who, ipTwo, "máy quét đã ngừng")
	require.NoError(t, err)
	require.Empty(t, none.GetScanId())
	_, err = api.unexclude(t, who, ipTwo, "lần nữa")
	require.Equal(t, codes.NotFound, status.Code(err), "%v", err)

	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM audit_events WHERE action = 'ioc.exclude' AND outcome = 'success'
		AND object_id = $1 AND details->>'reason' = 'công cụ nội bộ'`, shaOne))
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM audit_events WHERE action = 'ioc.unexclude' AND outcome = 'success'
		AND object_id = $1 AND details->>'reason' = 'hoá ra là mã độc thật' AND details->>'excluded_reason' = 'công cụ nội bộ'`, shaOne))
}

// Danh sách loại trừ đầy thì từ chối thêm.
func TestIocExclusionsStopAtTheLimit(t *testing.T) {
	t.Parallel()
	l, api := iocLab(t)
	l.exec(t, `INSERT INTO ioc_exclusion (value, kind, reason, created_by, created_by_name)
		SELECT md5(n::text), 'md5', 'x', $1, 'x' FROM generate_series(1, 10000) AS n`, uuid.New())

	_, err := api.exclude(t, analyst(), ipOne, "thêm một")

	require.Equal(t, codes.FailedPrecondition, status.Code(err), "%v", err)
	require.Equal(t, "IOC_EXCLUSION_LIMIT", rpcerr.Reason(err))
}

// Xoá một danh sách: giá trị còn ở danh sách khác vẫn có hiệu lực.
func TestIocDeleteListKeepsValuesHeldElsewhere(t *testing.T) {
	t.Parallel()
	l, api := iocLab(t)
	a := api.imported(t, "A", 0, csvFile("value", ipOne, ipTwo)).GetListId()
	api.imported(t, "B", 0, csvFile("value", ipOne))
	seq := l.number(t, `SELECT change_seq FROM rule WHERE rule_id = $1`, ledger.IocRuleID)

	err := api.deleteList(t, analyst(), a, 2, "hết dùng")
	require.Equal(t, codes.Aborted, status.Code(err), "%v", err)
	require.Equal(t, "IOC_LIST_CHANGED", rpcerr.Reason(err))

	require.NoError(t, api.deleteList(t, analyst(), a, 1, "hết dùng"))

	require.Len(t, api.iocLists(t), 1)
	require.Equal(t, []string{ipOne}, api.active(t))
	require.Greater(t, l.number(t, `SELECT change_seq FROM rule WHERE rule_id = $1`, ledger.IocRuleID), seq)
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM audit_events WHERE action = 'ioc.delete_list' AND outcome = 'success'
		AND object_type = 'ioc_list' AND object_id = $1 AND details->>'list' = 'A' AND details->>'entries' = '2' AND details->>'reason' = 'hết dùng'`, a))

	err = api.deleteList(t, analyst(), a, 1, "lần nữa")
	require.Equal(t, codes.NotFound, status.Code(err), "%v", err)
	require.Equal(t, "IOC_LIST_NOT_FOUND", rpcerr.Reason(err))
}

// Tập đang hiệu lực đúng sau từng bước của một chuỗi thao tác.
func TestIocActiveSetThroughAChainOfChanges(t *testing.T) {
	t.Parallel()
	_, api := iocLab(t)
	who := analyst()

	a := api.imported(t, "A", 0, csvFile("value", ipOne, ipTwo)).GetListId()
	require.Equal(t, []string{ipTwo, ipOne}, api.active(t), "nhập")
	_, err := api.revoke(t, who, ipOne, "sai")
	require.NoError(t, err)
	require.Equal(t, []string{ipTwo}, api.active(t), "thu hồi")
	api.imported(t, "A", 1, csvFile("value", ipOne, ipTwo, ipThree))
	require.Equal(t, []string{ipThree, ipTwo, ipOne}, api.active(t), "nhập lại")
	_, err = api.exclude(t, who, ipTwo, "máy của đội")
	require.NoError(t, err)
	require.Equal(t, []string{ipThree, ipOne}, api.active(t), "loại trừ")
	api.imported(t, "A", 2, csvFile("value", ipOne, ipTwo))
	require.Equal(t, []string{ipOne}, api.active(t), "nhập lại không gỡ loại trừ")
	_, err = api.unexclude(t, who, ipTwo, "máy đã trả lại")
	require.NoError(t, err)
	require.Equal(t, []string{ipTwo, ipOne}, api.active(t), "bỏ loại trừ")
	require.NoError(t, api.deleteList(t, who, a, 3, "bỏ cả danh sách"))
	require.Empty(t, api.active(t), "xoá danh sách")
}

// Mọi thao tác đổi danh sách đòi quyền ghi, giá trị đúng khuôn và lý do.
func TestIocChangesNeedAWriterAndAReason(t *testing.T) {
	t.Parallel()
	l, api := iocLab(t)
	a := api.imported(t, "A", 0, csvFile("value", ipOne)).GetListId()
	before := len(l.auditTrail(t))

	_, err := api.revoke(t, actor(), ipOne, "thử")
	require.Equal(t, codes.PermissionDenied, status.Code(err), "%v", err)
	_, err = api.exclude(t, actor(), ipOne, "thử")
	require.Equal(t, codes.PermissionDenied, status.Code(err), "%v", err)
	_, err = api.unexclude(t, actor(), ipOne, "thử")
	require.Equal(t, codes.PermissionDenied, status.Code(err), "%v", err)
	require.Equal(t, codes.PermissionDenied, status.Code(api.deleteList(t, actor(), a, 1, "thử")))
	require.Equal(t, []string{
		"ioc.revoke failure forbidden", "ioc.exclude failure forbidden",
		"ioc.unexclude failure forbidden", "ioc.delete_list failure forbidden",
	}, l.auditTrail(t)[before:])
	require.Equal(t, []string{ipOne}, api.active(t))

	for name, value := range map[string]string{"trống": " ", "tên miền": "evil.example", "IP nội bộ": "10.0.0.8", "chữ lạ": "abc"} {
		_, err := api.revoke(t, analyst(), value, "lý do")
		require.Equal(t, codes.InvalidArgument, status.Code(err), "thu hồi %s: %v", name, err)
		_, err = api.exclude(t, analyst(), value, "lý do")
		require.Equal(t, codes.InvalidArgument, status.Code(err), "loại trừ %s: %v", name, err)
	}
	for name, reason := range map[string]string{"trống": "  ", "quá dài": strings.Repeat("ă", 501), "xuống dòng": "a\nb"} {
		_, err := api.revoke(t, analyst(), ipOne, reason)
		require.Equal(t, codes.InvalidArgument, status.Code(err), "thu hồi, lý do %s: %v", name, err)
		_, err = api.exclude(t, analyst(), ipOne, reason)
		require.Equal(t, codes.InvalidArgument, status.Code(err), "loại trừ, lý do %s: %v", name, err)
		_, err = api.unexclude(t, analyst(), ipOne, reason)
		require.Equal(t, codes.InvalidArgument, status.Code(err), "bỏ loại trừ, lý do %s: %v", name, err)
		require.Equal(t, codes.InvalidArgument, status.Code(api.deleteList(t, analyst(), a, 1, reason)), "xoá, lý do %s", name)
	}
	require.Equal(t, codes.InvalidArgument, status.Code(api.deleteList(t, analyst(), "abc", 1, "lý do")))
	for name, req := range map[string]*dev1.ListIocExclusionsRequest{"limit quá trần": {Limit: 201}, "limit âm": {Limit: -1}, "cursor sai": {Cursor: "!!"}} {
		req.Actor = actor()
		_, err := api.client.ListIocExclusions(t.Context(), req)
		require.Equal(t, codes.InvalidArgument, status.Code(err), "%s: %v", name, err)
	}
}

// Lượt dọn xoá IoC đã hết hạn quá 30 ngày; danh sách rỗng vẫn giữ.
func TestCleanupDropsLongExpiredIocs(t *testing.T) {
	t.Parallel()
	l, api := iocLab(t)
	day := func(ago int) string { return time.Now().UTC().AddDate(0, 0, -ago).Format("2006-01-02") }
	api.imported(t, "Cũ", 0, csvFile("value,expires_at", ipOne+","+day(40)))
	api.imported(t, "Lẫn", 0, csvFile("value,expires_at", ipOne+","+day(40), ipTwo+","+day(20), ipThree+","))

	l.sweep(t)

	require.Equal(t, []string{ipThree + " ACTIVE", ipTwo + " EXPIRED"}, values(api.iocEntries(t, &dev1.ListIocEntriesRequest{})))
	lists := api.iocLists(t)
	require.Len(t, lists, 2)
	require.Zero(t, lists[0].GetActive()+lists[0].GetExpired()+lists[0].GetRevoked()+lists[0].GetExcluded(), "danh sách rỗng vẫn còn")
}

// Số IoC đang hiệu lực theo loại, cho số đo edr_ioc_active: giá trị ở nhiều danh sách đếm một
// lần; giá trị đã hết hạn, đã thu hồi hay bị loại trừ thì không đếm.
func TestBacklogCountsIndicatorsInEffectByKind(t *testing.T) {
	t.Parallel()
	l, api := iocLab(t)
	yesterday := time.Now().UTC().AddDate(0, 0, -1).Format("2006-01-02")
	hash := strings.Repeat("a", 64)
	api.imported(t, "A", 0, csvFile("value,expires_at", ipOne+",", ipTwo+",", ipThree+","+yesterday, hash+","))
	api.imported(t, "B", 0, csvFile("value", ipOne))
	counts := func() map[string]int {
		backlog, err := l.Backlog(t.Context())
		require.NoError(t, err)
		return backlog.Iocs
	}
	require.Equal(t, map[string]int{"ip": 2, "sha256": 1}, counts())

	_, err := api.revoke(t, analyst(), ipTwo, "đã sạch")
	require.NoError(t, err)
	_, err = api.exclude(t, analyst(), hash, "tệp của công ty")
	require.NoError(t, err)

	require.Equal(t, map[string]int{"ip": 1}, counts())
}

// iocHit trả sự kiện số n khớp IoC value, đúng khuôn eventread trả: thực thể là cặp IoC và
// bản cài 1, đối tượng mang giá trị đứng đầu, mức độ để trống vì lấy theo IoC.
func iocHit(value string, n int) eventread.Match {
	m := hit(fmt.Sprintf(`["%s","%s"]`, value, agentID(1)), n)
	m.Indicator, m.Severity = value, 0
	own := alertcontract.Observable{Name: "dst_endpoint.ip", Type: alertcontract.ObservableIP, Value: value}
	if len(value) == 64 {
		own.Name, own.Type = "file.hash.sha256", alertcontract.ObservableHash
	}
	m.Observables = append([]alertcontract.Observable{own}, m.Observables...)
	return m
}

// iocStep nhận một lô của làn IoC, đọc danh sách như vòng quét, rồi ghi matches cho lát kế
// tiếp. Trả lát đó và các giá trị vòng quét phải tìm cùng hạn của chúng.
func iocStep(t *testing.T, l *lab, matches ...eventread.Match) (eventread.Slice, map[string]time.Time) {
	t.Helper()
	lot := l.claim(t, ledger.Indicators)
	iocs, err := l.Indicators(t.Context(), lot)
	require.NoError(t, err)
	s := l.slice(t, lot)
	require.NoError(t, l.Commit(t.Context(), lot, l.seq(t), s, eventread.Result{Matches: matches}))
	return s, iocs
}

// alertsByValue trả bản tin của luật IoC theo giá trị IoC. Mỗi giá trị phải có đúng một.
func alertsByValue(t *testing.T, l *lab) map[string]alertcontract.Message {
	t.Helper()
	out := map[string]alertcontract.Message{}
	for _, m := range l.messages(t, ledger.IocRuleID) {
		require.NotNil(t, m.IoC)
		require.NotContains(t, out, m.IoC.Value)
		out[m.IoC.Value] = m
	}
	return out
}

// Mỗi IoC khớp thành một cảnh báo nguồn ioc mang tên, mô tả, mức độ và danh sách của nó
// (06.17 mục 6). Nằm ở hai danh sách thì lấy mức cao nhất.
func TestIocMatchBecomesAnAlertThatNamesTheIndicator(t *testing.T) {
	t.Parallel()
	l, api := iocLab(t)
	api.imported(t, "Chiến dịch X", 0, csvFile("value,description", shaOne+",Trình tải của chiến dịch X", ipOne+","))
	api.imported(t, "Nguồn B", 0, csvFile("value,severity", ipOne+",critical"))

	_, iocs := iocStep(t, l, iocHit(shaOne, 10), iocHit(ipOne, 11))

	require.ElementsMatch(t, []string{shaOne, ipOne}, slices.Collect(maps.Keys(iocs)))
	got := alertsByValue(t, l)
	require.Len(t, got, 2)

	file := got[shaOne]
	require.Equal(t, alertcontract.SourceIoC, file.Source)
	require.Equal(t, "Phát hiện IoC SHA-256 a1a1a1a1…a1a1a1a1", file.Title)
	require.Equal(t, "Đối chiếu IoC", file.AnalyticName)
	require.Equal(t, "Trình tải của chiến dịch X\nCó trong danh sách: Chiến dịch X.", file.Description)
	require.Equal(t, alertcontract.SeverityHigh, file.Severity)
	require.Equal(t, &alertcontract.Indicator{Kind: "sha256", Value: shaOne, Lists: []string{"Chiến dịch X"}}, file.IoC)
	require.Equal(t, []string{"edr.ioc", "edr.agent_id"}, file.EntityFields)
	require.Equal(t, fmt.Sprintf(`["%s","%s"]`, shaOne, agentID(1)), file.EntityValue)
	require.Equal(t, alertcontract.Observable{Name: "file.hash.sha256", Type: alertcontract.ObservableHash, Value: shaOne}, file.Observables[0])
	require.EqualValues(t, 1, file.Count)

	address := got[ipOne]
	require.Equal(t, "Phát hiện IoC "+ipOne, address.Title)
	require.Equal(t, alertcontract.SeverityCritical, address.Severity)
	require.Equal(t, []string{"Nguồn B", "Chiến dịch X"}, address.IoC.Lists, "danh sách mức cao nhất đứng trước")
	require.Equal(t, "Có trong danh sách: Nguồn B, Chiến dịch X.", address.Description)

	// Sổ khớp ghi theo từng IoC, còn số đếm của ngày là của cả luật (06.17 mục 5.3).
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM rule_match WHERE rule_id = $1 AND scope = 'alert:' || $2`, ledger.IocRuleID, shaOne))
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM rule_match WHERE rule_id = $1 AND scope = 'alert:' || $2`, ledger.IocRuleID, ipOne))
	require.Equal(t, 2, l.number(t, `SELECT matches FROM rule_day WHERE rule_id = $1 AND scope = 'alert'`, ledger.IocRuleID))
	require.Equal(t, 2, l.number(t, `SELECT matches FROM rule_day_group WHERE rule_id = $1 AND scope = 'alert'`, ledger.IocRuleID))
}

// Sổ khớp loại trùng theo cả IoC: sự kiện đã báo vì IoC này vẫn báo được IoC nhập sau, còn
// phát lại không tăng số lần.
func TestIocMatchIsKeptOncePerIndicator(t *testing.T) {
	t.Parallel()
	l, api := iocLab(t)
	api.imported(t, "A", 0, csvFile("value", ipOne))
	iocStep(t, l, iocHit(ipOne, 10))
	api.imported(t, "B", 0, csvFile("value", ipTwo))
	replay := func() {
		l.exec(t, `UPDATE scan_task SET scan_from = $2 WHERE rule_id = $1 AND kind = 'live'`, ledger.IocRuleID, mark)
		l.passCooldown(t)
		iocStep(t, l, iocHit(ipOne, 10), iocHit(ipTwo, 10))
	}

	replay()
	replay()

	require.Len(t, l.messages(t, ledger.IocRuleID), 2, "mỗi IoC một bản tin")
	require.Equal(t, 2, l.sent(t, ledger.IocRuleID))
	require.Equal(t, 2, l.matched(t, ledger.IocRuleID))

	// Trang sự kiện thấy cả hai lần khớp của luật IoC.
	found, err := l.EventMatches(t.Context(), eventID(10), eventread.Scope{All: true}, 10)
	require.NoError(t, err)
	require.Len(t, found, 2)
	require.Equal(t, "Đối chiếu IoC", found[0].RuleName)
}

// Danh sách đổi giữa lúc đọc kho và lúc ghi: kết quả bị bỏ, mốc đứng yên, lượt sau đọc lại
// đúng lát đó bằng danh sách mới (06.17 mục 5.1).
func TestIocListChangeRereadsTheSlice(t *testing.T) {
	t.Parallel()
	l, api := iocLab(t)
	api.imported(t, "A", 0, csvFile("value", ipOne))
	lot := l.claim(t, ledger.Indicators)
	iocs, err := l.Indicators(t.Context(), lot)
	require.NoError(t, err)
	require.ElementsMatch(t, []string{ipOne}, slices.Collect(maps.Keys(iocs)))
	s := l.slice(t, lot)
	api.imported(t, "B", 0, csvFile("value", ipTwo))

	require.NoError(t, l.Commit(t.Context(), lot, l.seq(t), s, eventread.Result{Matches: []eventread.Match{iocHit(ipOne, 10)}}))

	require.Zero(t, l.matched(t, ledger.IocRuleID))
	require.Empty(t, l.messages(t, ledger.IocRuleID))
	again, iocs := iocStep(t, l, iocHit(ipOne, 10), iocHit(ipTwo, 10))
	require.True(t, s.From.Equal(again.From), "lát trước %s, lát sau %s", s.From, again.From)
	require.ElementsMatch(t, []string{ipOne, ipTwo}, slices.Collect(maps.Keys(iocs)))
	require.Equal(t, 2, l.matched(t, ledger.IocRuleID))
}

// Vòng quét không tìm giá trị đã thu hồi hay loại trừ. Giá trị hết hạn vẫn được đưa ra cùng
// hạn của nó, để sự kiện trước hạn còn được đối chiếu; mức độ và tên danh sách chỉ lấy từ
// dòng còn hạn ở đầu lát.
func TestIocIndicatorsFollowTheStateOfEachEntry(t *testing.T) {
	t.Parallel()
	l, api := iocLab(t)
	api.imported(t, "Cũ", 0, csvFile("value,severity,expires_at", ipOne+",critical,2026-12-01", ipTwo+",high,2026-12-20T09:02:00Z"))
	api.imported(t, "Mới", 0, csvFile("value,severity,expires_at",
		ipOne+",low,2027-06-01", ipThree+",high,2027-06-01", shaOne+",high,2027-06-01"))
	_, err := api.revoke(t, analyst(), ipThree, "báo nhầm")
	require.NoError(t, err)
	_, err = api.client.AddIocExclusion(t.Context(), &dev1.AddIocExclusionRequest{
		Actor: analyst(), RequestId: uuid.NewString(), Value: shaOne, Reason: "trình cập nhật nội bộ"})
	require.NoError(t, err)

	_, iocs := iocStep(t, l, iocHit(ipOne, 10))

	require.ElementsMatch(t, []string{ipOne, ipTwo}, slices.Collect(maps.Keys(iocs)))
	require.True(t, iocs[ipTwo].Equal(mark.Add(2*time.Minute)), "%s", iocs[ipTwo])
	require.True(t, iocs[ipOne].After(mark.AddDate(0, 5, 0)), "%s", iocs[ipOne])
	got := alertsByValue(t, l)[ipOne]
	require.Equal(t, alertcontract.SeverityLow, got.Severity, "dòng critical đã hết hạn trước lát này")
	require.Equal(t, []string{"Mới"}, got.IoC.Lists)
}

// iocHitFrom như iocHit nhưng từ bản cài thứ agent.
func iocHitFrom(value string, agent, n int) eventread.Match {
	m := iocHit(value, n)
	m.AgentID, m.Entity = agentID(agent), fmt.Sprintf(`["%s","%s"]`, value, agentID(agent))
	return m
}

// iocStored đếm kết quả đã vào sổ khớp của IoC value từ bản cài agent.
func iocStored(t *testing.T, l *lab, value string, agent int) int {
	t.Helper()
	return l.number(t, `SELECT count(*) FROM rule_match WHERE rule_id = $1 AND scope = 'alert:' || $2 AND agent_id = $3`,
		ledger.IocRuleID, value, agentID(agent))
}

// ruleDay đọc số đếm của ngày của luật IoC ở scope; 0 khi chưa có dòng nào.
func ruleDay(t *testing.T, l *lab, scope string) int {
	t.Helper()
	return l.number(t, `SELECT coalesce(sum(matches), 0) FROM rule_day WHERE rule_id = $1 AND scope = $2`, ledger.IocRuleID, scope)
}

// Một IoC quá 5.000 kết quả trong ngày thì mỗi cảnh báo của nó chỉ giữ tới 20 kết quả; Máy mới
// chạm tới nó vẫn có cảnh báo, IoC khác không bị ảnh hưởng, và số đếm của cả luật vẫn tính mọi
// kết quả đã lưu (06.17 mục 5.4).
func TestNoisyIocKeepsFewResultsPerAlert(t *testing.T) {
	t.Parallel()
	l, api := iocLab(t)
	api.imported(t, "A", 0, csvFile("value", ipOne, ipTwo))
	n := 0
	hits := func(value string, agent, count int) []eventread.Match {
		var out []eventread.Match
		for range count {
			n++
			out = append(out, iocHitFrom(value, agent, n))
		}
		return out
	}
	// Năm Máy, mỗi Máy 1.000 lần (trần của một cảnh báo): đúng 5.000 kết quả của ipOne.
	var first []eventread.Match
	for agent := 1; agent <= 5; agent++ {
		first = append(first, hits(ipOne, agent, 1000)...)
	}
	iocStep(t, l, first...)
	require.Equal(t, 5000, ruleDay(t, l, "alert:"+ipOne), "dưới mức riêng của IoC thì lưu như luật khác")

	iocStep(t, l, append(hits(ipOne, 6, 100), hits(ipTwo, 6, 100)...)...)

	require.Equal(t, 20, iocStored(t, l, ipOne, 6))
	require.Equal(t, 100, iocStored(t, l, ipTwo, 6), "IoC khác không bị hạ trần")
	require.Equal(t, 5020, ruleDay(t, l, "alert:"+ipOne))
	require.Equal(t, 100, ruleDay(t, l, "alert:"+ipTwo))
	require.Equal(t, 5120, ruleDay(t, l, "alert"), "số trên trang Luật là tổng mọi kết quả đã lưu")
	require.Equal(t, 5120, l.number(t, `SELECT sum(matches) FROM rule_day_group WHERE rule_id = $1`, ledger.IocRuleID),
		"số theo nhóm không có dòng riêng của từng IoC")
	entities := []string{}
	for _, m := range l.messages(t, ledger.IocRuleID) {
		entities = append(entities, m.EntityValue)
	}
	require.Contains(t, entities, iocHitFrom(ipOne, 6, 0).Entity, "Máy mới chạm tới IoC ồn vẫn có cảnh báo")
}

// Kết quả đầu của mỗi cảnh báo IoC không bao giờ bị bỏ, kể cả khi luật đã qua trần ngày, ở quét
// mới lẫn quét bù (06.17 mục 5.4): không thì một IoC rất ồn ăn hết trần chung và mọi IoC khác im
// tới hết ngày.
func TestFirstResultOfEveryIocAlertSurvivesTheDailyCap(t *testing.T) {
	t.Parallel()
	small := limits
	small.DailyMatches = 5 // Trần cuối của một ngày là 10.
	l := newLab(t, small)
	require.True(t, seedIocRule(t, l))
	api := serveRules(t, l)
	api.imported(t, "A", 0, csvFile("value", ipOne, ipTwo))
	hits := func(value string, agent, from, count int) []eventread.Match {
		var out []eventread.Match
		for i := range count {
			out = append(out, iocHitFrom(value, agent, from+i))
		}
		return out
	}
	iocStep(t, l, hits(ipOne, 1, 100, 30)...)
	require.Equal(t, 10, iocStored(t, l, ipOne, 1))

	iocStep(t, l, slices.Concat(hits(ipOne, 1, 200, 3), hits(ipTwo, 1, 300, 3), hits(ipOne, 2, 400, 3))...)

	require.Equal(t, 10, iocStored(t, l, ipOne, 1), "cảnh báo đã có kết quả thì theo trần chung")
	require.Equal(t, 1, iocStored(t, l, ipTwo, 1), "IoC khác vẫn được báo")
	require.Equal(t, 1, iocStored(t, l, ipOne, 2), "Máy mới vẫn được báo")
	require.Len(t, l.messages(t, ledger.IocRuleID), 3)
	require.Positive(t, l.number(t, `SELECT count(*) FROM scan_task WHERE rule_id = $1 AND kind = 'gap' AND reason = 'overflow'`, ledger.IocRuleID),
		"phần bị bỏ thành khoảng trống")

	// Quét bù khoảng trống đó: Máy mới vẫn được báo, số riêng của IoC cộng thêm, còn số của
	// cả luật trong ngày không đổi vì quét bù đếm trên khoảng trống.
	// Việc đối chiếu lùi của lần nhập (lý do ioc) thuộc ticket 42: đóng lại để làn quét bù nhận
	// đúng khoảng trống này.
	l.exec(t, `UPDATE scan_task SET state = CASE reason WHEN 'overflow' THEN 'active' ELSE 'done' END WHERE rule_id = $1 AND kind = 'gap'`, ledger.IocRuleID)
	total, ofTwo := ruleDay(t, l, "alert"), ruleDay(t, l, "alert:"+ipTwo)
	lot := l.claim(t, ledger.Backfill)
	_, err := l.Indicators(t.Context(), lot)
	require.NoError(t, err)
	require.NoError(t, l.Commit(t.Context(), lot, l.seq(t), l.slice(t, lot), eventread.Result{Matches: hits(ipTwo, 3, 500, 2)}))

	require.Equal(t, 2, iocStored(t, l, ipTwo, 3))
	require.Equal(t, ofTwo+2, ruleDay(t, l, "alert:"+ipTwo))
	require.Equal(t, total, ruleDay(t, l, "alert"))
}

// Số đếm riêng của từng IoC chỉ dùng trong ngày phát hiện đang chạy. Giữ cả năm như số của luật
// thì 50.000 IoC sinh hàng triệu dòng không ai đọc.
func TestCleanupDropsOldPerIndicatorCounters(t *testing.T) {
	t.Parallel()
	l, _ := iocLab(t)
	for _, row := range []struct {
		scope string
		ago   int // Số ngày trước hôm nay, theo UTC.
	}{{"alert", 3}, {"alert:" + ipOne, 3}, {"alert:" + ipTwo, 1}, {"alert:" + ipThree, 0}} {
		l.exec(t, `INSERT INTO rule_day (rule_id, scope, day, matches) VALUES ($1, $2, (now() AT TIME ZONE 'utc')::date - $3::integer, 1)`,
			ledger.IocRuleID, row.scope, row.ago)
	}

	l.sweep(t)

	require.Equal(t, 1, ruleDay(t, l, "alert"), "số của luật giữ 365 ngày")
	require.Zero(t, ruleDay(t, l, "alert:"+ipOne))
	require.Equal(t, 1, ruleDay(t, l, "alert:"+ipTwo), "hôm qua theo UTC có thể vẫn là ngày phát hiện đang chạy")
	require.Equal(t, 1, ruleDay(t, l, "alert:"+ipThree))
}

// retroLot nhận một việc của làn quét bù và đọc các giá trị nó phải tìm, như vòng quét.
func retroLot(t *testing.T, l *lab) (*ledger.Lot, []string) {
	t.Helper()
	lot := l.claim(t, ledger.Backfill)
	iocs, err := l.Indicators(t.Context(), lot)
	require.NoError(t, err)
	return lot, slices.Sorted(maps.Keys(iocs))
}

// retroValues trả giá trị phải tìm của mỗi khoảng trống lý do reason, mỗi khoảng một chuỗi.
func retroValues(t *testing.T, l *lab, reason string) []string {
	t.Helper()
	return l.kept(t, `SELECT coalesce((SELECT string_agg(r.value, ',' ORDER BY r.value) FROM ioc_retro AS r WHERE r.task_id = g.task_id), '')
		FROM scan_task AS g WHERE g.kind = 'gap' AND g.reason = '`+reason+`' ORDER BY g.scan_from, g.scan_to`)
}

// Việc đối chiếu lùi phủ đúng 7 ngày ngay trước mốc của lượt quét mới, và chỉ tìm các giá trị
// trước đó chưa hiệu lực. Khoảng trống lý do khác của luật IoC dùng cả danh sách (06.17 mục 5.1).
func TestIocRetroLooksOnlyForTheNewValues(t *testing.T) {
	t.Parallel()
	l, api := iocLab(t)
	api.imported(t, "A", 0, csvFile("value", ipOne))
	_, first := retroLot(t, l)                              // Việc đang quét: lần nhập sau không nối vào được (06.17 mục 22).
	api.imported(t, "B", 0, csvFile("value", ipOne, ipTwo)) // ipOne đã hiệu lực: không lùi lại nó.
	require.ElementsMatch(t, []string{ipOne, ipTwo}, retroValues(t, l, "ioc"))
	for _, task := range l.tasks(t, ledger.IocRuleID, "gap") {
		require.Equal(t, mark.AddDate(0, 0, -7), task.From)
		require.Equal(t, mark, task.To, "không hở, không chồng với lượt quét mới")
	}
	// Việc đầu xong thì làn quét bù mới nhận việc ioc kế tiếp.
	l.exec(t, `UPDATE scan_task SET state = 'done', claim_id = NULL, claimed_until = NULL
		WHERE task_id IN (SELECT task_id FROM ioc_retro WHERE value = $1)`, ipOne)
	_, second := retroLot(t, l)
	require.Equal(t, []string{ipOne}, first)
	require.Equal(t, []string{ipTwo}, second)

	l.addGap(t, ledger.IocRuleID, "manual", "active", mark.Add(-time.Hour), mark)
	_, all := retroLot(t, l)
	require.Equal(t, []string{ipTwo, ipOne}, all)
}

// Thu hồi một giá trị lúc đang đối chiếu lùi: lát đang đọc bị bỏ, và phần còn lại không tìm
// giá trị đó nữa.
func TestIocRetroStopsLookingForARevokedValue(t *testing.T) {
	t.Parallel()
	l, api := iocLab(t)
	api.imported(t, "A", 0, csvFile("value", ipOne))
	lot, looked := retroLot(t, l)
	require.Equal(t, []string{ipOne}, looked)
	s := l.slice(t, lot)
	_, err := api.revoke(t, analyst(), ipOne, "nhầm")
	require.NoError(t, err)

	require.NoError(t, l.Commit(t.Context(), lot, l.seq(t), s, eventread.Result{Matches: []eventread.Match{iocHit(ipOne, -60)}}))

	require.Zero(t, l.matched(t, ledger.IocRuleID))
	again, looked := retroLot(t, l)
	require.Empty(t, looked)
	require.NoError(t, l.Commit(t.Context(), again, l.seq(t), l.slice(t, again), eventread.Result{}))
}

// Luật tạm dừng thì việc đối chiếu lùi chờ; chạy lại thì chạy (ticket 42).
func TestIocRetroWaitsWhileTheRuleIsPaused(t *testing.T) {
	t.Parallel()
	l, api := iocLab(t)
	current := func() *dev1.Rule {
		rules := api.list(t)
		i := slices.IndexFunc(rules, func(r *dev1.Rule) bool { return r.GetRuleId() == ledger.IocRuleID.String() })
		require.GreaterOrEqual(t, i, 0)
		return rules[i]
	}
	_, err := api.setMode(t, analyst(), current(), dev1.RuleMode_RULE_MODE_PAUSED)
	require.NoError(t, err)
	api.imported(t, "A", 0, csvFile("value", ipOne))

	l.due(t)
	lot, err := l.Claim(t.Context(), ledger.Backfill)
	require.NoError(t, err)
	require.Nil(t, lot, "tạm dừng thì chưa đối chiếu lùi")

	// Nhập tệp đổi số thay đổi của luật, nên đọc lại luật trước khi bật.
	_, err = api.setMode(t, analyst(), current(), dev1.RuleMode_RULE_MODE_ALERT)
	require.NoError(t, err)
	_, looked := retroLot(t, l)
	require.Equal(t, []string{ipOne}, looked)
}

// Phần quá nhiều kết quả của đối chiếu lùi thành khoảng trống chờ người quyết mang đúng giá
// trị của việc mẹ. Hai việc lùi khác giá trị không nối vào một khoảng, không thì quét bù
// khoảng đó bỏ sót giá trị của việc kia.
func TestIocRetroOverflowKeepsItsValues(t *testing.T) {
	t.Parallel()
	l, api := iocLab(t)
	compact := func(lot *ledger.Lot) eventread.Slice {
		s := l.slice(t, lot)
		s.Compact, s.To = true, s.From.Add(5*time.Minute)
		require.NoError(t, l.Commit(t.Context(), lot, l.seq(t), s, eventread.Result{}))
		return s
	}
	api.imported(t, "A", 0, csvFile("value", ipOne))
	lot, _ := retroLot(t, l)
	compact(lot)
	lot, _ = retroLot(t, l)
	second := compact(lot) // Lát kế tiếp nối vào khoảng vừa ghi.
	require.Equal(t, []string{ipOne}, retroValues(t, l, "overflow"))

	// Việc lùi thứ hai, khác giá trị, bắt đầu đúng nơi khoảng trống kia kết thúc.
	l.exec(t, `UPDATE scan_task SET state = 'done' WHERE reason = 'ioc'`)
	api.imported(t, "B", 0, csvFile("value", ipTwo))
	l.exec(t, `UPDATE scan_task SET scan_from = $1 WHERE reason = 'ioc' AND state = 'active'`, second.To)
	lot, _ = retroLot(t, l)
	compact(lot)

	require.Equal(t, []string{ipOne, ipTwo}, retroValues(t, l, "overflow"))

	// Người chọn quét bù một khoảng: chỉ tìm giá trị của khoảng đó.
	l.exec(t, `UPDATE scan_task SET state = 'done' WHERE reason = 'ioc'`)
	l.exec(t, `UPDATE scan_task SET state = 'active' WHERE reason = 'overflow' AND scan_from = $1`, mark.AddDate(0, 0, -7))
	_, looked := retroLot(t, l)
	require.Equal(t, []string{ipOne}, looked)
}

// Gỡ chặn sau khôi phục thì luật IoC xét lại phần vừa gỡ của 7 ngày qua, vì đối chiếu lùi
// không đọc được phần đang bị chặn dù nó có trước khi bật luật (06.17 mục 5.1).
func TestIocReleasedRangesAreRereadForSevenDays(t *testing.T) {
	t.Parallel()
	l, _ := iocLab(t)
	l.sync(t, blocked(t, [2]int64{1, 10}))

	l.sync(t, blocked(t))

	gaps := l.tasks(t, ledger.IocRuleID, "gap")
	require.Len(t, gaps, 1)
	require.Equal(t, "released", gaps[0].Reason)
	require.Equal(t, mark.AddDate(0, 0, -7), gaps[0].From)
	require.Equal(t, mark, gaps[0].To)
}

// Trang IoC thấy mỗi danh sách còn phải tìm lùi bao lâu, và còn đoạn nào chờ người quyết; số
// đo cộng phần còn lại của mọi việc lùi.
func TestIocRetroProgressByListAndMetric(t *testing.T) {
	t.Parallel()
	l, api := iocLab(t)
	progress := func() (map[string]time.Duration, map[string]bool, time.Duration) {
		lists, err := l.IocLists(t.Context())
		require.NoError(t, err)
		remaining, incomplete := map[string]time.Duration{}, map[string]bool{}
		for _, list := range lists {
			remaining[list.Name], incomplete[list.Name] = list.RetroRemaining, list.RetroIncomplete
		}
		backlog, err := l.Backlog(t.Context())
		require.NoError(t, err)
		return remaining, incomplete, backlog.Retro
	}
	const week = 7 * 24 * time.Hour
	api.imported(t, "A", 0, csvFile("value", ipOne))
	l.claim(t, ledger.Backfill) // Việc của A đang được quét, nên lần nhập B có việc riêng (06.17 mục 22).
	api.imported(t, "B", 0, csvFile("value", ipTwo))
	l.exec(t, `UPDATE scan_task SET scan_from = $2 WHERE reason = 'ioc'
		AND task_id IN (SELECT task_id FROM ioc_retro WHERE value = $1)`, ipTwo, mark.Add(-24*time.Hour))

	remaining, incomplete, total := progress()
	require.Equal(t, map[string]time.Duration{"A": week, "B": 24 * time.Hour}, remaining)
	require.Equal(t, map[string]bool{"A": false, "B": false}, incomplete)
	require.Equal(t, week+24*time.Hour, total)
	require.EqualValues(t, week.Seconds(), api.iocLists(t)[0].GetRetroRemainingSeconds())

	l.exec(t, `UPDATE scan_task SET state = 'done' WHERE reason = 'ioc'`)
	l.addGap(t, ledger.IocRuleID, "overflow", "waiting", mark.Add(-time.Hour), mark)
	l.exec(t, `INSERT INTO ioc_retro (task_id, value) SELECT task_id, $1 FROM scan_task WHERE reason = 'overflow'`, ipTwo)

	remaining, incomplete, total = progress()
	require.Equal(t, map[string]time.Duration{"A": 0, "B": 0}, remaining)
	require.Equal(t, map[string]bool{"A": false, "B": true}, incomplete)
	require.Zero(t, total, "đoạn chờ người quyết không phải việc đang chạy")
}

// "Lần khớp gần nhất" của một IoC là giờ phát sinh của sự kiện khớp mới nhất còn trong sổ, và chỉ tính bản cài
// thuộc nhóm người gọi được xem (06.17 mục 7): người của nhóm này không được biết Máy của nhóm kia đã chạm nó.
func TestIocEntriesShowTheLastMatchWithinTheViewersGroups(t *testing.T) {
	t.Parallel()
	l, api := iocLab(t)
	api.imported(t, "A", 0, csvFile("value", ipOne, ipTwo))
	mine, theirs := iocHitFrom(ipOne, 1, 10), iocHitFrom(ipOne, 2, 20)
	otherGroup := uuid.New()
	theirs.GroupID = otherGroup
	iocStep(t, l, mine, theirs)

	last := func(value string, edit func(*am.AdminActor)) *timestamppb.Timestamp {
		t.Helper()
		viewer := actor()
		edit(viewer)
		resp, err := api.client.ListIocEntries(t.Context(), &dev1.ListIocEntriesRequest{Actor: viewer, Value: value})
		require.NoError(t, err)
		require.Len(t, resp.GetEntries(), 1)
		return resp.GetEntries()[0].GetLastMatchAt()
	}
	only := func(groups ...uuid.UUID) func(*am.AdminActor) {
		return func(a *am.AdminActor) {
			a.AllGroups, a.GroupIds = false, nil
			for _, g := range groups {
				a.GroupIds = append(a.GroupIds, g.String())
			}
		}
	}
	require.Equal(t, theirs.Time, last(ipOne, func(*am.AdminActor) {}).AsTime(), "người xem mọi nhóm")
	require.Equal(t, mine.Time, last(ipOne, only(groupA)).AsTime())
	require.Nil(t, last(ipOne, only(uuid.New())), "nhóm chưa có Máy nào chạm tới")
	require.Nil(t, last(ipOne, only()), "tài khoản không được xem nhóm nào")
	require.Nil(t, last(ipTwo, func(*am.AdminActor) {}), "IoC chưa khớp lần nào")
}
