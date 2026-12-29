package detectionengine_test

// Danh sách IoC của một nguồn tin qua hai RPC giao và xoá, trên PostgreSQL thật (06.17 mục 20 tới 22, ca kiểm ở mục
// 29). Bên gọi mang đúng danh tính mTLS của Integration Service.

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	dev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/detectionenginecontract"
	"github.com/duongbui234/edr-server-go/internal/detectionengine"
	"github.com/duongbui234/edr-server-go/internal/detectionengine/ledger"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// Hạn và phiên bản của giá trị giao thử. Hạn cố định trong một lần chạy để giao lại cùng nội dung là giống hệt.
var (
	sourceExpiry = time.Now().UTC().Add(30 * 24 * time.Hour).Truncate(time.Second)
	versionZero  = time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC) // Cũ hơn phiên bản các test giao lần đầu.
	versionOne   = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	versionTwo   = time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
)

// sourceIoc dựng một giá trị được giao: còn hạn 30 ngày, mức theo loại như nguồn mặc định, mọi đối tượng mang phiên
// bản version. value phải ở dạng chuẩn của iocread.
func sourceIoc(value string, version time.Time) *dev1.SourceIoc {
	kind, severity := "ip", int32(3)
	switch len(value) {
	case 64:
		kind, severity = "sha256", 4
	case 40:
		kind, severity = "sha1", 4
	case 32:
		kind, severity = "md5", 4
	}
	return &dev1.SourceIoc{
		Value: value, Kind: kind, SeverityId: severity, Description: "Chỉ dấu của nguồn",
		ExpiresAt: timestamppb.New(sourceExpiry), SourceVersion: timestamppb.New(version), LiveVersion: timestamppb.New(version),
	}
}

// sourceIocs dựng nhiều giá trị cùng phiên bản.
func sourceIocs(version time.Time, values ...string) []*dev1.SourceIoc {
	out := make([]*dev1.SourceIoc, len(values))
	for i, value := range values {
		out[i] = sourceIoc(value, version)
	}
	return out
}

// sourceLab là lab đã seed luật IoC, cổng gRPC của nó và một client mang danh tính Integration Service.
type sourceLab struct {
	*lab
	api    *rulesAPI
	client dev1.DetectionEngineServiceClient // Integration Service.
}

// newSourceLab dựng một sourceLab.
func newSourceLab(t *testing.T) *sourceLab {
	t.Helper()
	l, api := iocLab(t)
	return &sourceLab{lab: l, api: api, client: integrationClient(t, api)}
}

// integrationClient nối vào cổng của api bằng cặp chứng chỉ gọi đi của Integration Service.
func integrationClient(t *testing.T, api *rulesAPI) dev1.DetectionEngineServiceClient {
	t.Helper()
	conn, err := api.load(t, mtls.IntegrationService, mtls.ClientPairDir).Dial(api.address, mtls.DetectionEngine)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, conn.Close()) })
	return dev1.NewDetectionEngineServiceClient(conn)
}

// sourceHeader là phần đầu mặc định của một lần giao do vòng kéo: trần lớn nhất, không xác nhận, không khôi phục.
func sourceHeader(source uuid.UUID, name string, count int) *dev1.SourceIocHeader {
	return &dev1.SourceIocHeader{
		SourceId: source.String(), SourceName: name, MaxIocs: contract.MaxSourceIocs, ValueCount: uint32(count), RequestId: uuid.NewString(),
	}
}

// stream gửi header rồi values theo từng chunk đúng cỡ hợp đồng, và trả phản hồi hay lỗi của server.
func stream(t *testing.T, client dev1.DetectionEngineServiceClient, header *dev1.SourceIocHeader, values []*dev1.SourceIoc) (*dev1.ApplySourceIocListResponse, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute) // Hạn như Integration Service đặt.
	defer cancel()
	call, err := client.ApplySourceIocList(ctx)
	if err != nil {
		return nil, err
	}
	parts := []*dev1.ApplySourceIocListRequest{{Part: &dev1.ApplySourceIocListRequest_Header{Header: header}}}
	for chunk := range slices.Chunk(values, contract.SourceIocChunkSize) {
		parts = append(parts, &dev1.ApplySourceIocListRequest{Part: &dev1.ApplySourceIocListRequest_Chunk{Chunk: &dev1.SourceIocChunk{Values: chunk}}})
	}
	for _, part := range parts {
		if err := call.Send(part); err != nil {
			require.ErrorIs(t, err, io.EOF, "server đã trả lời: lỗi thật nằm ở CloseAndRecv")
			break
		}
	}
	return call.CloseAndRecv()
}

// deliver giao trọn values của một nguồn như vòng kéo và đòi thành công; edits sửa phần đầu trước khi gửi.
func (l *sourceLab) deliver(t *testing.T, source uuid.UUID, name string, values []*dev1.SourceIoc, edits ...func(*dev1.SourceIocHeader)) *dev1.ApplySourceIocListResponse {
	t.Helper()
	header := sourceHeader(source, name, len(values))
	for _, edit := range edits {
		edit(header)
	}
	resp, err := stream(t, l.client, header, values)
	require.NoError(t, err)
	return resp
}

// restoreOnly đánh dấu lần giao là lượt giao lại để khôi phục.
func restoreOnly(h *dev1.SourceIocHeader) { h.RestoreOnly = true }

// active trả các giá trị đang hiệu lực.
func (l *sourceLab) active(t *testing.T) []string { t.Helper(); return l.api.active(t) }

// ruleSeq trả change_seq của luật "Đối chiếu IoC": đổi là lượt quét đang chạy bị bỏ.
func (l *sourceLab) ruleSeq(t *testing.T) int {
	t.Helper()
	return l.number(t, `SELECT change_seq FROM rule WHERE rule_id = $1`, ledger.IocRuleID)
}

// applied trả số dòng kiểm toán của các lần giao làm đổi thứ được đối chiếu.
func (l *sourceLab) applied(t *testing.T) int {
	t.Helper()
	return l.number(t, `SELECT count(*) FROM audit_events WHERE action = 'ioc.source_apply' AND outcome = 'success'`)
}

// Lần giao đầu tạo danh sách mang tên nguồn, ghi kiểm toán và đối chiếu lùi 7 ngày; giao lại không ghi gì; đổi tên,
// thêm và bỏ đi theo nguồn.
func TestSourceDeliveryCreatesAndReplacesTheList(t *testing.T) {
	t.Parallel()
	l := newSourceLab(t)
	source := uuid.New()
	first := sourceIocs(versionOne, ipOne, shaOne)

	resp := l.deliver(t, source, "Nguồn thử", first)

	require.False(t, resp.GetHeld())
	require.Zero(t, resp.GetCurrent())
	require.EqualValues(t, 2, resp.GetAdded())
	require.EqualValues(t, 2, resp.GetInList())
	require.NotEmpty(t, resp.GetScanId())
	lists := l.api.iocLists(t)
	require.Len(t, lists, 1)
	require.Equal(t, "Nguồn thử", lists[0].GetName())
	require.Equal(t, source.String(), lists[0].GetSourceId())
	require.Equal(t, "integration-service", lists[0].GetImportedBy())
	require.Empty(t, lists[0].GetFileName())
	require.EqualValues(t, 2, lists[0].GetActive())
	entries := l.api.iocEntries(t, &dev1.ListIocEntriesRequest{}).GetEntries()
	require.Len(t, entries, 2)
	require.Equal(t, ipOne, entries[0].GetValue())
	require.EqualValues(t, 3, entries[0].GetSeverityId(), "IP: Trung bình")
	require.EqualValues(t, 4, entries[1].GetSeverityId(), "mã băm: Cao")
	require.Equal(t, "Chỉ dấu của nguồn", entries[1].GetDescription())
	require.Equal(t, sourceExpiry, entries[1].GetExpiresAt().AsTime())

	list := l.number(t, `SELECT count(*) FROM audit_events WHERE action = 'ioc.source_apply' AND outcome = 'success' AND event_type = 'ioc_change'
		AND actor_type = 'system' AND actor_id = 'integration-service' AND object_type = 'ioc_list' AND object_id = $1
		AND details->>'source_id' = $2 AND details->>'delivered' = '2' AND details->>'added' = '2'`, lists[0].GetListId(), source.String())
	require.Equal(t, 1, list)
	gaps := l.tasks(t, ledger.IocRuleID, "gap")
	require.Len(t, gaps, 1)
	require.Equal(t, "ioc", gaps[0].Reason)
	require.Equal(t, mark.Add(-7*24*time.Hour), gaps[0].From)
	require.Equal(t, mark, gaps[0].To)
	require.Equal(t, []string{ipOne + "," + shaOne}, retroValues(t, l.lab, "ioc"))

	// Giao lại đúng nội dung đó: lượt quét đang chạy không bị bỏ, không kiểm toán, không việc đối chiếu.
	seq := l.ruleSeq(t)
	resp = l.deliver(t, source, "Nguồn thử", first)
	require.Zero(t, resp.GetAdded())
	require.Zero(t, resp.GetRemoved())
	require.Empty(t, resp.GetScanId())
	require.EqualValues(t, 2, resp.GetCurrent())
	require.Equal(t, seq, l.ruleSeq(t))
	require.Equal(t, 1, l.applied(t))
	require.Equal(t, 1, l.number(t, `SELECT revision FROM ioc_list`))

	// Chỉ phiên bản đổi: ghi phiên bản, nhưng thứ được đối chiếu không đổi.
	l.deliver(t, source, "Nguồn thử", sourceIocs(versionTwo, ipOne, shaOne))
	require.Equal(t, 2, l.number(t, `SELECT count(*) FROM ioc_entry WHERE source_version = $1`, versionTwo))
	require.Equal(t, seq, l.ruleSeq(t))
	require.Equal(t, 1, l.applied(t))

	// Đổi tên nguồn đổi tên danh sách.
	l.deliver(t, source, "Nguồn đổi tên", sourceIocs(versionTwo, ipOne, shaOne))
	require.Equal(t, "Nguồn đổi tên", l.api.iocLists(t)[0].GetName())
	require.Equal(t, 2, l.number(t, `SELECT revision FROM ioc_list`))
	require.Equal(t, 2, l.applied(t))

	// Bỏ đúng một nửa thì không bị giữ; giá trị mới được đối chiếu lùi.
	resp = l.deliver(t, source, "Nguồn đổi tên", sourceIocs(versionTwo, ipOne, ipTwo))
	require.False(t, resp.GetHeld())
	require.EqualValues(t, 1, resp.GetAdded())
	require.EqualValues(t, 1, resp.GetRemoved())
	require.EqualValues(t, 1, resp.GetWouldRemove())
	require.NotEmpty(t, resp.GetScanId())
	require.Equal(t, []string{ipTwo, ipOne}, l.active(t))
	require.Greater(t, l.ruleSeq(t), seq)
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM ioc_list`), "vẫn một danh sách của nguồn")
}

// Lần giao làm mất quá nửa danh sách bị giữ: không gỡ gì tới khi Administrator đồng ý đúng số đó.
func TestSourceDeliveryHoldsAListThatWouldLoseHalf(t *testing.T) {
	t.Parallel()
	l := newSourceLab(t)
	source := uuid.New()
	l.deliver(t, source, "Nguồn thử", sourceIocs(versionOne, ipOne, ipTwo, ipThree, shaOne))
	short := sourceIocs(versionTwo, ipOne)
	seq := l.ruleSeq(t)

	for range 2 { // Lần sau cũng vậy: giữ không tự hết.
		resp := l.deliver(t, source, "Nguồn thử", short)
		require.True(t, resp.GetHeld())
		require.EqualValues(t, 4, resp.GetCurrent())
		require.EqualValues(t, 3, resp.GetWouldRemove())
		require.Zero(t, resp.GetRemoved())
		require.EqualValues(t, 4, resp.GetInList())
	}
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM ioc_list WHERE held`))
	require.Len(t, l.active(t), 4)
	// Chỉ lần bắt đầu giữ được ghi kiểm toán; nó không đổi thứ được đối chiếu nên lượt quét đang chạy không bị bỏ.
	require.Equal(t, 2, l.applied(t))
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM audit_events WHERE action = 'ioc.source_apply'
		AND details->>'held' = 'true' AND details->>'would_remove' = '3' AND details->>'removed' = '0'`))
	require.Equal(t, seq, l.ruleSeq(t))
	require.Equal(t, 1, l.number(t, `SELECT revision FROM ioc_list`))

	// Read-only không xác nhận được.
	header := sourceHeader(source, "Nguồn thử", len(short))
	header.Actor, header.AcceptRemovalUpTo = actor(), 3
	_, err := stream(t, l.client, header, short)
	require.Equal(t, codes.PermissionDenied, status.Code(err), "%v", err)
	require.Len(t, l.active(t), 4)

	who := &am.AdminActor{UserId: uuid.NewString(), Role: "administrator", Ip: "192.0.2.9", AllGroups: true}
	resp := l.deliver(t, source, "Nguồn thử", short, func(h *dev1.SourceIocHeader) { h.Actor, h.AcceptRemovalUpTo = who, 3 })

	require.False(t, resp.GetHeld())
	require.EqualValues(t, 3, resp.GetRemoved())
	require.Equal(t, []string{ipOne}, l.active(t))
	require.Zero(t, l.number(t, `SELECT count(*) FROM ioc_list WHERE held`))
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM audit_events WHERE action = 'ioc.source_apply' AND actor_type = 'user'
		AND actor_id = $1 AND actor_ip = $2 AND details->>'accept_removal' = '3' AND details->>'removed' = '3'`, who.GetUserId(), who.GetIp()))
}

// Trang IoC không nhập đè hay xoá được danh sách của nguồn; thu hồi và loại trừ từng IoC thì được.
func TestSourceListIsNotImportedOrDeletedFromTheIocPage(t *testing.T) {
	t.Parallel()
	l := newSourceLab(t)
	source := uuid.New()
	l.deliver(t, source, "Nguồn thử", sourceIocs(versionOne, ipOne, ipTwo))
	list := l.api.iocLists(t)[0]

	for _, dry := range []bool{true, false} {
		_, err := l.api.importIoc(t, analyst(), "NGUỒN THỬ", 1, dry, csvFile("value", ipThree))
		require.Equal(t, codes.FailedPrecondition, status.Code(err), "%v", err)
		require.Equal(t, contract.IocListFromSourceReason, rpcerr.Reason(err))
	}
	err := l.api.deleteList(t, analyst(), list.GetListId(), list.GetRevision(), "dọn")
	require.Equal(t, codes.FailedPrecondition, status.Code(err), "%v", err)
	require.Equal(t, contract.IocListFromSourceReason, rpcerr.Reason(err))
	require.Equal(t, []string{ipTwo, ipOne}, l.active(t))
	require.Equal(t, 2, l.number(t, `SELECT count(*) FROM audit_events WHERE outcome = 'failure' AND reason_code = 'list_from_source'`))

	_, err = l.api.revoke(t, analyst(), ipOne, "báo nhầm")
	require.NoError(t, err)
	_, err = l.api.exclude(t, analyst(), ipTwo, "máy chủ của tổ chức")
	require.NoError(t, err)
	require.Empty(t, l.active(t))
}

// Thu hồi của SOC đứng qua mọi lần giao sau, kể cả khi nguồn bỏ rồi đưa lại; chỉ phiên bản mới hơn còn hạn, tới bằng
// một lần kéo, mới làm IoC hiệu lực lại.
func TestRevocationSurvivesLaterDeliveries(t *testing.T) {
	t.Parallel()
	l := newSourceLab(t)
	source := uuid.New()
	all := sourceIocs(versionOne, ipOne, ipTwo, ipThree)
	l.deliver(t, source, "Nguồn thử", all)
	_, err := l.api.revoke(t, analyst(), ipOne, "báo nhầm")
	require.NoError(t, err)
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM ioc_source_revocation WHERE value = $1`, ipOne))
	others := []string{ipThree, ipTwo}
	retro := l.number(t, `SELECT count(*) FROM ioc_retro WHERE value = $1`, ipOne)

	l.deliver(t, source, "Nguồn thử", all)
	require.Equal(t, others, l.active(t), "giao lại cùng phiên bản")
	l.deliver(t, source, "Nguồn thử", sourceIocs(versionOne, ipTwo, ipThree))
	require.Equal(t, 0, l.number(t, `SELECT count(*) FROM ioc_entry WHERE value = $1`, ipOne), "nguồn bỏ")
	l.deliver(t, source, "Nguồn thử", all)
	require.Equal(t, others, l.active(t), "nguồn đưa lại cùng phiên bản")
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM ioc_entry WHERE value = $1 AND revoked_at IS NOT NULL`, ipOne))
	require.Equal(t, retro, l.number(t, `SELECT count(*) FROM ioc_retro WHERE value = $1`, ipOne))
	// Nguồn lùi về phiên bản cũ, rồi phát lại đúng phiên bản đã thu hồi: mốc so vẫn là phiên bản lúc thu hồi.
	l.deliver(t, source, "Nguồn thử", []*dev1.SourceIoc{sourceIoc(ipOne, versionZero), sourceIoc(ipTwo, versionOne), sourceIoc(ipThree, versionOne)})
	require.Equal(t, others, l.active(t), "nguồn phát lại phiên bản cũ")
	l.deliver(t, source, "Nguồn thử", all)
	require.Equal(t, others, l.active(t), "nguồn phát lại đúng phiên bản đã thu hồi")

	// Lượt giao lại để khôi phục không được bỏ lần thu hồi, kể cả khi bản chép mang phiên bản mới.
	newer := []*dev1.SourceIoc{sourceIoc(ipOne, versionTwo), sourceIoc(ipTwo, versionOne), sourceIoc(ipThree, versionOne)}
	l.deliver(t, source, "Nguồn thử", newer, restoreOnly)
	require.Equal(t, others, l.active(t))

	resp := l.deliver(t, source, "Nguồn thử", newer)

	require.NotEmpty(t, resp.GetScanId(), "hiệu lực lại thì được đối chiếu lùi")
	require.Equal(t, []string{ipThree, ipTwo, ipOne}, l.active(t))
	require.Zero(t, l.number(t, `SELECT count(*) FROM ioc_source_revocation`))
}

// listID trả ID danh sách mang tên name.
func (l *sourceLab) listID(t *testing.T, name string) string {
	t.Helper()
	for _, list := range l.api.iocLists(t) {
		if list.GetName() == name {
			return list.GetListId()
		}
	}
	require.FailNow(t, "không có danh sách "+name)
	return ""
}

// holders trả tên các danh sách mà value đang có hiệu lực ở đó, xếp theo tên.
func (l *sourceLab) holders(t *testing.T, value string) []string {
	t.Helper()
	out := []string{}
	for _, entry := range l.api.iocEntries(t, &dev1.ListIocEntriesRequest{Value: value, State: dev1.IocState_IOC_STATE_ACTIVE}).GetEntries() {
		out = append(out, entry.GetListName())
	}
	slices.Sort(out)
	return out
}

// Thu hồi ở dòng của một nguồn chỉ có tác dụng ở danh sách của nguồn đó (Đ53): danh sách nhập tay và nguồn khác có cùng
// giá trị vẫn được đối chiếu, và lần giao của nguồn khác không gỡ được dấu ấy.
func TestRevokingOnASourceListLeavesOtherListsAlone(t *testing.T) {
	t.Parallel()
	l := newSourceLab(t)
	certA, certB := uuid.New(), uuid.New()
	l.api.imported(t, "Chiến dịch X", 0, csvFile("value", ipOne))
	l.deliver(t, certA, "CERT-A", sourceIocs(versionOne, ipOne, ipTwo))
	l.deliver(t, certB, "CERT-B", sourceIocs(versionOne, ipOne))
	list, seq, who := l.listID(t, "CERT-A"), l.ruleSeq(t), analyst()

	resp, err := l.api.revokeIn(t, who, list, " "+ipOne+" ", "báo nhầm")

	require.NoError(t, err)
	require.EqualValues(t, 1, resp.GetLists())
	require.Equal(t, []string{"CERT-B", "Chiến dịch X"}, l.holders(t, ipOne))
	require.Greater(t, l.ruleSeq(t), seq, "lượt quét đang chạy phải đọc lại")
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM ioc_source_revocation`))
	// Kiểm toán nói rõ ở danh sách nào: cùng một giá trị có thể bị thu hồi ở từng danh sách một.
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM audit_events WHERE action = 'ioc.revoke' AND outcome = 'success' AND object_id = $1
		AND actor_id = $2 AND details->>'lists' = '1' AND details->>'list_id' = $3 AND details->>'list' = 'CERT-A'`, ipOne, who.GetUserId(), list))
	for _, entry := range l.api.iocEntries(t, &dev1.ListIocEntriesRequest{Value: ipOne}).GetEntries() {
		want := map[string]string{"CERT-A": certA.String(), "CERT-B": certB.String(), "Chiến dịch X": ""}[entry.GetListName()]
		require.Equal(t, want, entry.GetSourceId(), "trang IoC cần biết dòng nào là của nguồn: %s", entry.GetListName())
	}

	// Còn ở danh sách khác nhưng danh sách này không còn gì để thu hồi.
	_, err = l.api.revokeIn(t, who, list, ipOne, "lần nữa")
	require.Equal(t, codes.NotFound, status.Code(err), "%v", err)
	require.Equal(t, contract.IocNotFoundReason, rpcerr.Reason(err))

	l.deliver(t, certB, "CERT-B", sourceIocs(versionTwo, ipOne))
	l.deliver(t, certA, "CERT-A", sourceIocs(versionOne, ipOne, ipTwo))
	require.Equal(t, []string{"CERT-B", "Chiến dịch X"}, l.holders(t, ipOne), "phiên bản mới của nguồn B không phải của nguồn A")
}

// Thu hồi ở dòng của danh sách nhập từ tệp, hay từ một cảnh báo, giữ quy tắc cũ (Đ5): mọi danh sách, và danh sách nguồn
// cũng nhớ. Nhập lại tệp chỉ làm giá trị sống lại ở danh sách tệp.
func TestRevokingOnAFileListStillStopsEveryList(t *testing.T) {
	t.Parallel()
	for name, pick := range map[string]func(*testing.T, *sourceLab) string{
		"dòng của danh sách tệp": func(t *testing.T, l *sourceLab) string { t.Helper(); return l.listID(t, "Chiến dịch X") },
		"từ một cảnh báo":        func(*testing.T, *sourceLab) string { return "" },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			l := newSourceLab(t)
			source := uuid.New()
			l.api.imported(t, "Chiến dịch X", 0, csvFile("value", ipOne))
			l.deliver(t, source, "CERT-A", sourceIocs(versionOne, ipOne, ipTwo))

			resp, err := l.api.revokeIn(t, analyst(), pick(t, l), ipOne, "báo nhầm")

			require.NoError(t, err)
			require.EqualValues(t, 2, resp.GetLists())
			require.Empty(t, l.holders(t, ipOne))
			require.Equal(t, 1, l.number(t, `SELECT count(*) FROM audit_events WHERE action = 'ioc.revoke' AND outcome = 'success'
				AND details->>'lists' = '2' AND NOT details ? 'list_id' AND NOT details ? 'list'`))

			l.api.imported(t, "Chiến dịch X", 1, csvFile("value", ipOne))
			l.deliver(t, source, "CERT-A", sourceIocs(versionOne, ipOne, ipTwo))
			require.Equal(t, []string{"Chiến dịch X"}, l.holders(t, ipOne))
		})
	}
}

// Danh sách sai khuôn hay không còn thì từ chối, không lặng lẽ thu hồi ở mọi danh sách.
func TestRevokingOnAMissingListChangesNothing(t *testing.T) {
	t.Parallel()
	l := newSourceLab(t)
	l.api.imported(t, "Chiến dịch X", 0, csvFile("value", ipOne))
	l.deliver(t, uuid.New(), "CERT-A", sourceIocs(versionOne, ipOne))

	_, err := l.api.revokeIn(t, analyst(), "CERT-A", ipOne, "báo nhầm")
	require.Equal(t, codes.InvalidArgument, status.Code(err), "%v", err)
	_, err = l.api.revokeIn(t, analyst(), uuid.NewString(), ipOne, "báo nhầm") // Nguồn vừa bị xoá ở trang khác.
	require.Equal(t, codes.NotFound, status.Code(err), "%v", err)
	require.Equal(t, contract.IocListNotFoundReason, rpcerr.Reason(err))

	require.Equal(t, []string{"CERT-A", "Chiến dịch X"}, l.holders(t, ipOne))
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM audit_events WHERE action = 'ioc.revoke' AND outcome = 'failure' AND reason_code = 'not_found'`))
}

// Thu hồi và một lần giao cùng phiên bản tới cùng lúc: hai giao dịch xếp hàng ở khoá luật, chạy theo thứ tự nào thì kết
// quả cuối cũng là đã thu hồi. Lần giao đổi hạn của mọi giá trị, nên nó ghi đè đúng dòng đang bị thu hồi.
func TestRevocationRacingADeliveryWins(t *testing.T) {
	t.Parallel()
	for name, revokeFirst := range map[string]bool{"thu hồi trước": true, "lần giao trước": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			l := newSourceLab(t)
			source := uuid.New()
			l.deliver(t, source, "CERT-A", sourceIocs(versionOne, ipOne, ipTwo))
			list := l.listID(t, "CERT-A")
			later := sourceIocs(versionOne, ipOne, ipTwo)
			for _, value := range later {
				value.ExpiresAt = timestamppb.New(sourceExpiry.Add(24 * time.Hour))
			}
			results := make(chan error, 2)
			revoke := func() {
				_, err := l.api.client.RevokeIoc(t.Context(), &dev1.RevokeIocRequest{
					Actor: analyst(), RequestId: uuid.NewString(), Value: ipOne, Reason: "báo nhầm", ListId: list,
				})
				results <- err
			}
			deliver := func() {
				var err error
				defer func() { results <- err }() // stream có require: hỏng giữa chừng thì bên chờ vẫn được thả.
				_, err = stream(t, l.client, sourceHeader(source, "CERT-A", len(later)), later)
			}
			first, second := deliver, revoke
			if revokeFirst {
				first, second = revoke, deliver
			}

			release := l.lock(t, `SELECT 1 FROM rule WHERE rule_id = $1 FOR UPDATE`, ledger.IocRuleID)
			go first()
			l.waiting(t, 1) // PostgreSQL cho phiên đứng trước đi trước.
			go second()
			release(2)

			require.NoError(t, <-results)
			require.NoError(t, <-results)
			require.Equal(t, []string{ipTwo}, l.active(t))
			require.Equal(t, 1, l.number(t, `SELECT count(*) FROM ioc_entry WHERE value = $1 AND revoked_at IS NOT NULL AND expires_at = $2`,
				ipOne, sourceExpiry.Add(24*time.Hour)), "lần giao vẫn được ghi")
		})
	}
}

// Nội dung sai, bên gọi sai, tên trùng, chưa seed hay không ghi được kiểm toán: không có gì được ghi.
func TestSourceDeliveryRefusals(t *testing.T) {
	t.Parallel()
	l := newSourceLab(t)
	source := uuid.New()
	good := sourceIocs(versionOne, ipOne, ipTwo)

	// Danh tính mTLS: mỗi RPC một bên gọi.
	_, err := stream(t, l.api.client, sourceHeader(source, "Nguồn thử", 2), good)
	require.Equal(t, codes.PermissionDenied, status.Code(err), "%v", err)
	_, err = l.api.client.DeleteSourceIocList(t.Context(), &dev1.DeleteSourceIocListRequest{SourceId: source.String(), Actor: analyst()})
	require.Equal(t, codes.PermissionDenied, status.Code(err), "%v", err)
	_, err = l.client.ImportIocList(t.Context(), &dev1.ImportIocListRequest{Actor: analyst(), ListName: "A", FileName: "a.csv", Content: csvFile("value", ipOne)})
	require.Equal(t, codes.PermissionDenied, status.Code(err), "%v", err)

	edited := func(edit func(*dev1.SourceIoc)) []*dev1.SourceIoc {
		values := sourceIocs(versionOne, ipOne, shaOne)
		edit(values[1])
		return values
	}
	for name, c := range map[string]struct {
		header func(*dev1.SourceIocHeader)
		values []*dev1.SourceIoc
	}{
		"ID nguồn trống":       {header: func(h *dev1.SourceIocHeader) { h.SourceId = "" }},
		"tên xuống dòng":       {header: func(h *dev1.SourceIocHeader) { h.SourceName = "a\nb" }},
		"tên quá dài":          {header: func(h *dev1.SourceIocHeader) { h.SourceName = strings.Repeat("ă", 101) }},
		"trần quá nhỏ":         {header: func(h *dev1.SourceIocHeader) { h.MaxIocs = contract.MinSourceCap - 1 }},
		"trần quá lớn":         {header: func(h *dev1.SourceIocHeader) { h.MaxIocs = contract.MaxSourceIocs + 1 }},
		"thiếu giá trị":        {header: func(h *dev1.SourceIocHeader) { h.ValueCount = 3 }},
		"thừa giá trị":         {header: func(h *dev1.SourceIocHeader) { h.ValueCount = 1 }},
		"trùng":                {values: sourceIocs(versionOne, ipOne, ipOne)},
		"chữ hoa":              {values: edited(func(v *dev1.SourceIoc) { v.Value = strings.ToUpper(v.Value) })},
		"sai loại":             {values: edited(func(v *dev1.SourceIoc) { v.Kind = "md5" })},
		"IP nội bộ":            {values: edited(func(v *dev1.SourceIoc) { v.Value, v.Kind = "10.0.0.1", "ip" })},
		"mức thấp quá":         {values: edited(func(v *dev1.SourceIoc) { v.SeverityId = 1 })},
		"mô tả xuống dòng":     {values: edited(func(v *dev1.SourceIoc) { v.Description = "a\nb" })},
		"thiếu hạn":            {values: edited(func(v *dev1.SourceIoc) { v.ExpiresAt = nil })},
		"thiếu phiên bản":      {values: edited(func(v *dev1.SourceIoc) { v.SourceVersion = nil })},
		"phiên bản ngoài miền": {values: edited(func(v *dev1.SourceIoc) { v.SourceVersion = &timestamppb.Timestamp{Seconds: -70_000_000_000} })},
	} {
		values := c.values
		if values == nil {
			values = good
		}
		header := sourceHeader(source, "Nguồn thử", len(values))
		if c.header != nil {
			c.header(header)
		}
		_, err := stream(t, l.client, header, values)
		require.Equal(t, codes.InvalidArgument, status.Code(err), "%s: %v", name, err)
	}
	require.Empty(t, l.api.iocLists(t))

	// Một danh sách nhập tay đã mang tên nguồn.
	l.api.imported(t, "Trùng tên", 0, csvFile("value", ipThree))
	_, err = stream(t, l.client, sourceHeader(source, "trùng TÊN", 2), good)
	require.Equal(t, codes.AlreadyExists, status.Code(err), "%v", err)
	require.Equal(t, contract.IocListNameTakenReason, rpcerr.Reason(err))
	require.Equal(t, []string{ipThree}, l.active(t))

	// Không ghi được kiểm toán thì không ghi danh sách.
	l.exec(t, `REVOKE INSERT ON audit_events FROM detection_engine_runtime`)
	_, err = stream(t, l.client, sourceHeader(source, "Nguồn thử", 2), good)
	require.Equal(t, codes.Unavailable, status.Code(err), "%v", err)
	require.Equal(t, []string{ipThree}, l.active(t))
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM ioc_list`))

	// Chưa chạy seed.
	unseeded := newLab(t, limits)
	_, err = stream(t, integrationClient(t, serveRules(t, unseeded)), sourceHeader(source, "Nguồn thử", 2), good)
	require.Equal(t, codes.Unavailable, status.Code(err), "%v", err)
	require.Equal(t, contract.IocNotReadyReason, rpcerr.Reason(err))
}

// Xoá nguồn xoá danh sách và để lại bia mộ: lần giao tới muộn bị từ chối, xoá lần hai không ghi gì.
func TestDeletedSourceStaysDeleted(t *testing.T) {
	t.Parallel()
	l := newSourceLab(t)
	source := uuid.New()
	values := sourceIocs(versionOne, ipOne, ipTwo)
	l.deliver(t, source, "Nguồn thử", values)
	_, err := l.api.revoke(t, analyst(), ipOne, "báo nhầm") // Trí nhớ thu hồi đi theo danh sách.
	require.NoError(t, err)
	remove := func(id uuid.UUID, who *am.AdminActor) (*dev1.DeleteSourceIocListResponse, error) {
		return l.client.DeleteSourceIocList(t.Context(), &dev1.DeleteSourceIocListRequest{SourceId: id.String(), Actor: who, RequestId: uuid.NewString()})
	}

	_, err = remove(source, actor())
	require.Equal(t, codes.PermissionDenied, status.Code(err), "có người bấm thì vai trò phải được đổi danh sách: %v", err)

	seq := l.ruleSeq(t)
	resp, err := remove(source, analyst())
	require.NoError(t, err)
	require.EqualValues(t, 2, resp.GetRemoved())
	require.Empty(t, l.api.iocLists(t))
	require.Zero(t, l.number(t, `SELECT count(*) FROM ioc_entry`))
	require.Zero(t, l.number(t, `SELECT count(*) FROM ioc_source_revocation`))
	require.Greater(t, l.ruleSeq(t), seq)

	resp, err = remove(source, analyst())
	require.NoError(t, err)
	require.Zero(t, resp.GetRemoved())
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM audit_events WHERE action = 'ioc.source_delete'`))

	_, err = stream(t, l.client, sourceHeader(source, "Nguồn thử", 2), values)
	require.Equal(t, codes.FailedPrecondition, status.Code(err), "%v", err)
	require.Equal(t, contract.IocSourceDeletedReason, rpcerr.Reason(err))
	require.Empty(t, l.api.iocLists(t))

	// Nguồn chưa giao lần nào cũng để lại bia mộ: lần giao đang trên đường không tạo danh sách mồ côi.
	early := uuid.New()
	_, err = remove(early, analyst())
	require.NoError(t, err)
	_, err = stream(t, l.client, sourceHeader(early, "Nguồn sớm", 2), values)
	require.Equal(t, contract.IocSourceDeletedReason, rpcerr.Reason(err))

	// Lượt gọi lại của Integration Service không mang tên ai: vẫn gỡ được, kiểm toán ghi là hệ thống.
	late := uuid.New()
	l.deliver(t, late, "Nguồn muộn", values)
	resp, err = remove(late, nil)
	require.NoError(t, err)
	require.EqualValues(t, 2, resp.GetRemoved())
	require.Equal(t, 1, l.number(t,
		`SELECT count(*) FROM audit_events WHERE action = 'ioc.source_delete' AND actor_type = 'system'`))
}

// Gỡ danh sách của nguồn không đụng cảnh báo đã sinh ra từ IoC của nó.
func TestAlertsSurviveTheDeletionOfTheirSourceList(t *testing.T) {
	t.Parallel()
	l := newSourceLab(t)
	source := uuid.New()
	l.deliver(t, source, "Nguồn thử", sourceIocs(versionOne, ipOne))
	iocStep(t, l.lab, iocHit(ipOne, 10))
	before := l.messages(t, ledger.IocRuleID)
	require.Len(t, before, 1, "một cảnh báo từ IoC của nguồn")

	_, err := l.client.DeleteSourceIocList(t.Context(), &dev1.DeleteSourceIocListRequest{
		SourceId: source.String(), Actor: analyst(), RequestId: uuid.NewString(),
	})
	require.NoError(t, err)

	require.Empty(t, l.api.iocLists(t))
	require.Equal(t, before, l.messages(t, ledger.IocRuleID))
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM alert_group WHERE rule_id = $1`, ledger.IocRuleID))
}

// Trần của nguồn giữ giá trị mới nhất, và các nguồn cộng lại không quá 40.000 để tệp nhập tay còn chỗ.
func TestSourceListsShareTheCaps(t *testing.T) {
	t.Parallel()
	l := newSourceLab(t)
	manual := []string{"value"}
	for i := range 9000 {
		manual = append(manual, fmt.Sprintf("11.0.%d.%d", i/250, i%250+1))
	}
	l.api.imported(t, "Nhập tay", 0, csvFile(manual...))
	// hashes trả n mã MD5 giả từ số first; số lớn hơn mang phiên bản mới hơn.
	hashes := func(first, n int) []*dev1.SourceIoc {
		out := make([]*dev1.SourceIoc, n)
		for i := range out {
			out[i] = sourceIoc(fmt.Sprintf("%032x", first+i), versionOne.Add(time.Duration(first+i)*time.Second))
		}
		return out
	}
	of := func(max uint32) func(*dev1.SourceIocHeader) {
		return func(h *dev1.SourceIocHeader) { h.MaxIocs = max }
	}
	sources := []uuid.UUID{uuid.New(), uuid.New(), uuid.New()}
	held := func(source uuid.UUID) int {
		return l.number(t, `SELECT count(*) FROM ioc_entry AS e JOIN ioc_list AS l USING (list_id) WHERE l.source_id = $1`, source)
	}

	resp := l.deliver(t, sources[0], "Nguồn một", hashes(1, 37000), of(20000))
	require.EqualValues(t, 20000, resp.GetInList())
	require.EqualValues(t, 17000, resp.GetDropped())
	require.Equal(t, 20000, held(sources[0]))
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM ioc_entry WHERE value = $1`, fmt.Sprintf("%032x", 37000)), "giữ giá trị mới nhất")
	require.Zero(t, l.number(t, `SELECT count(*) FROM ioc_entry WHERE value = $1`, fmt.Sprintf("%032x", 17000)))
	// Giao lại đúng nội dung: trần cắt không tính là mất, và không ghi gì.
	resp = l.deliver(t, sources[0], "Nguồn một", hashes(1, 37000), of(20000))
	require.False(t, resp.GetHeld())
	require.Zero(t, resp.GetAdded())
	require.Zero(t, resp.GetRemoved())
	require.Empty(t, resp.GetScanId())

	resp = l.deliver(t, sources[1], "Nguồn hai", hashes(100000, 25000), of(contract.MaxSourceIocs))
	require.EqualValues(t, 20000, resp.GetInList(), "phần còn lại của 40.000")
	require.EqualValues(t, 5000, resp.GetDropped())
	resp = l.deliver(t, sources[2], "Nguồn ba", hashes(200000, 1000), of(20000))
	require.Zero(t, resp.GetInList())
	require.EqualValues(t, 1000, resp.GetDropped())
	require.LessOrEqual(t, held(sources[0])+held(sources[1])+held(sources[2]), contract.MaxSourceIocs)

	// Tệp nhập tay vẫn còn chỗ.
	l.api.imported(t, "Thêm tay", 0, csvFile("value", ipThree))
}

// Nhiều lần giao liên tiếp không xếp chồng việc đối chiếu lùi: tối đa một việc đang quét và một việc chờ gộp mọi giá trị
// mới, làn quét bù chỉ nhận từng việc một, và khoảng trống của luật khác không bị chặn (Đ52).
func TestSourceRetroTasksAreMergedAndRunOneAtATime(t *testing.T) {
	t.Parallel()
	l := newSourceLab(t)
	source := uuid.New()
	values := []string{ipOne}
	l.deliver(t, source, "Nguồn thử", sourceIocs(versionOne, values...))
	first, seen := retroLot(t, l.lab)
	require.Equal(t, []string{ipOne}, seen)

	for _, value := range []string{ipTwo, ipThree} {
		values = append(values, value)
		l.deliver(t, source, "Nguồn thử", sourceIocs(versionOne, values...))
	}
	require.ElementsMatch(t, []string{ipOne, ipThree + "," + ipTwo}, retroValues(t, l.lab, "ioc"), "một việc đang quét, một việc chờ gộp hai lần giao")

	other := l.rule(t, spec{})
	l.exec(t, `INSERT INTO scan_task (task_id, rule_id, kind, reason, state, scan_from, scan_to, next_run_at)
		VALUES (gen_random_uuid(), $1, 'gap', 'failed', 'active', $2::timestamptz, $2::timestamptz + interval '10 minutes', clock_timestamp())`, other, mark)
	lot := l.claim(t, ledger.Backfill)
	require.Equal(t, other, lot.Rules[0].ID, "luật khác vẫn tiến")
	l.due(t)
	blocked, err := l.Claim(t.Context(), ledger.Backfill)
	require.NoError(t, err)
	require.Nil(t, blocked, "việc ioc thứ hai chờ việc thứ nhất xong: %v", first.Rules[0].ID)

	l.exec(t, `UPDATE scan_task SET state = 'done', claim_id = NULL, claimed_until = NULL, finished_at = clock_timestamp() WHERE task_id IN (
		SELECT task_id FROM ioc_retro WHERE value = $1)`, ipOne)
	_, seen = retroLot(t, l.lab)
	require.Equal(t, []string{ipThree, ipTwo}, seen)
}

// Lệnh vận hành liệt kê và xoá danh sách nguồn, qua đúng đường xoá, bia mộ và kiểm toán.
func TestIocSourceCommand(t *testing.T) {
	l := newSourceLab(t)
	source := uuid.New()
	l.deliver(t, source, "Nguồn mồ côi", sourceIocs(versionOne, ipOne, ipTwo))
	var database string
	require.NoError(t, l.admin.QueryRowContext(t.Context(), `SELECT current_database()`).Scan(&database))
	t.Setenv(detectionengine.DatabaseEnv, dsnFor(database, "detection_engine_runtime"))
	run := func(args ...string) (string, error) {
		var out strings.Builder
		err := detectionengine.IocSourceCommand(t.Context(), args, &out)
		return out.String(), err
	}

	out, err := run("list")
	require.NoError(t, err)
	require.Equal(t, fmt.Sprintf("%s\t%q\t2\n", source, "Nguồn mồ côi"), out)
	for _, args := range [][]string{nil, {"delete"}, {"delete", "abc"}, {"list", "x"}} {
		_, err := run(args...)
		require.ErrorIs(t, err, detectionengine.ErrIocSourceUsage, "%v", args)
	}
	_, err = run("delete", uuid.NewString())
	require.ErrorContains(t, err, "không có danh sách của nguồn")

	out, err = run("delete", source.String())

	require.NoError(t, err)
	require.Contains(t, out, "2 dòng")
	require.Empty(t, l.api.iocLists(t))
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM audit_events WHERE action = 'ioc.source_delete' AND actor_type = 'operator'
		AND actor_id LIKE 'cli:%' AND details->>'entries' = '2'`))
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM ioc_source_tombstone WHERE source_id = $1`, source))
}
