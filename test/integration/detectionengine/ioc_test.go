package detectionengine_test

// Danh sách IoC qua cổng gRPC trên PostgreSQL thật (LLD 06.17 mục 3, 5.1, 5.3): luật hệ
// thống, nhập, xem, lọc, phân quyền và kiểm toán.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	dev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"
	"github.com/duongbui234/edr-server-go/internal/detectionengine/ledger"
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
// có hiệu lực. Thu hồi và loại trừ dựng bằng SQL vì RPC của chúng là ticket sau.
func TestIocImportCountsExpiredExcludedAndRevived(t *testing.T) {
	t.Parallel()
	l, api := iocLab(t)
	api.imported(t, "Nguồn A", 0, csvFile("value", ipOne, ipTwo))
	l.exec(t, `UPDATE ioc_entry SET revoked_at = now(), revoked_by = 'người khác', revoke_reason = 'báo nhầm' WHERE value = $1`, ipOne)
	l.exec(t, `INSERT INTO ioc_exclusion (value, kind, reason, created_by, created_by_name) VALUES ($1, 'ip', 'máy chủ nội bộ', $2, 'người khác')`, ipThree, uuid.New())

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
