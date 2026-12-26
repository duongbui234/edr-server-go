package integration

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// sessionAnswers là điều Agent Management trả ở bốn chỗ kiểm phiên của một bản cài, dưới dạng tên lý do. Danh sách thu hồi là
// chỗ thứ năm, xem revokedEntry.
type sessionAnswers struct {
	open   string // OpenSession: phiên mới.
	check  string // CheckSessions: đối chiếu phiên đang giữ.
	fetch  string // lockCurrentSession, qua FetchCommands. GetUninstallSecret, FetchPolicy dùng cùng hàm.
	uplink string // lockUplink, qua ReserveUplink. CommitUplink và DeclareGap dùng cùng hàm.
}

// sessionAnswers hỏi cả bốn chỗ cho phiên g đang giữ. "" là được chấp nhận.
func (l *commandLab) sessionAnswers(t *testing.T, g *gatewayCaller) sessionAnswers {
	t.Helper()
	var out sessionAnswers
	held := *g // OpenSession thành công sẽ thay phiên, nên hỏi nó sau cùng và trên bản sao.
	_, standing := waiting(t, g)
	if standing != am.SessionStanding_SESSION_STANDING_CURRENT {
		out.check = rpcerr.EnumReason(standing)
	}
	refused := func(err error) string {
		t.Helper()
		if err == nil {
			return ""
		}
		requireCommandError(t, err, codes.PermissionDenied, rpcerr.Reason(err))
		return rpcerr.Reason(err)
	}
	_, err := l.fetch(t, g)
	out.fetch = refused(err)
	_, err = g.reserve(uplink.Stream_STREAM_TELEMETRY, 1, fingerprints("phien", 1, 1))
	out.uplink = refused(err)
	_, err = held.open()
	out.open = refused(err)
	return out
}

// revokedEntry tìm chứng chỉ serial trong danh sách thu hồi. Trả found = false khi nó không có ở đó.
func revokedEntry(t *testing.T, l *lab, agentID, serial string) (entry *am.RevokedCertificate, found bool) {
	t.Helper()
	// Database dùng chung với bài khác nên bắt đầu ngay trước chứng chỉ này thay vì đọc từ đầu.
	after := countRows(t, managementOwnerDB, `SELECT COALESCE(max(revocation_seq), 1) - 1 FROM agent_certificate WHERE agent_id = $1`, agentID)
	page, err := am.NewAgentManagementServiceClient(l.agentManagement).ListRevokedCertificates(t.Context(),
		&am.ListRevokedCertificatesRequest{AfterSeq: int64(after), PageSize: 1})
	require.NoError(t, err)
	for _, entry := range page.GetCertificates() {
		if entry.GetSerialHex() == serial {
			return entry, true
		}
	}
	return nil, false
}

// TestOnlyEndedInstallationsHearUnenrolled: UNENROLLED chỉ khi vòng đời đã kết thúc, và vòng đời xét trước thu hồi, ở cả
// năm chỗ (LLD 9.7 mục 3.3, Đ10). Agent nghe UNENROLLED là xoá khoá và hàng đợi, nên server không nhận ra nó hoặc thấy chứng
// chỉ ngoài thời hạn thì không được nói câu đó.
func TestOnlyEndedInstallationsHearUnenrolled(t *testing.T) {
	t.Parallel()
	l := startUnenrollLab(t)
	ended := sessionAnswers{open: "UNENROLLED", check: "UNENROLLED", fetch: "UNENROLLED", uplink: "UNENROLLED"}
	revoked := sessionAnswers{open: "CERT_REVOKED", check: "CERT_REVOKED", fetch: "CERT_REVOKED", uplink: "CERT_REVOKED"}
	unrecognized := sessionAnswers{open: "NOT_RECOGNIZED", check: "CLOSED", fetch: "SESSION_CLOSED", uplink: "SESSION_CLOSED"}
	setLifecycle := func(lifecycle string) func(*testing.T, *gatewayCaller) {
		return func(t *testing.T, g *gatewayCaller) {
			// Bảng đòi replaced_by khi bị thay thế; trỏ về chính nó vì bài này không xem bản cài mới.
			execOwner(t, `
				UPDATE agent SET lifecycle = $2::agent_lifecycle, replaced_by = CASE WHEN $2 = 'replaced' THEN agent_id END
				WHERE agent_id = $1`, g.id.AgentID, lifecycle)
		}
	}
	revoke := func(t *testing.T, g *gatewayCaller) { l.revoke(t, g.id.AgentID) }
	for _, tc := range []struct {
		name   string
		change []func(t *testing.T, g *gatewayCaller) // Làm sau khi phiên đã mở.
		want   sessionAnswers
		listed bool // Có trong danh sách thu hồi.
		ended  bool // agent_ended ở danh sách thu hồi.
	}{
		{name: "đang hoạt động"},
		{"đã huỷ đăng ký", []func(*testing.T, *gatewayCaller){func(t *testing.T, g *gatewayCaller) { l.unenroll(t, g.id.AgentID) }}, ended, true, true},
		{"thu hồi khẩn cấp rồi huỷ đăng ký", []func(*testing.T, *gatewayCaller){revoke, func(t *testing.T, g *gatewayCaller) { l.unenroll(t, g.id.AgentID) }}, ended, true, true},
		{"đã gỡ", []func(*testing.T, *gatewayCaller){revoke, setLifecycle("uninstalled")}, ended, true, true},
		{"bị thay thế", []func(*testing.T, *gatewayCaller){revoke, setLifecycle("replaced")}, ended, true, true},
		{"đã kết thúc, chứng chỉ ngoài thời hạn", []func(*testing.T, *gatewayCaller){setLifecycle("unenrolled"), func(t *testing.T, g *gatewayCaller) {
			moveValidity(t, g.id.AgentID, 6*time.Hour, 10*time.Hour)
		}}, ended, false, false},
		{"chỉ bị thu hồi", []func(*testing.T, *gatewayCaller){revoke}, revoked, true, false},
		{"thu hồi và ngoài thời hạn", []func(*testing.T, *gatewayCaller){revoke, func(t *testing.T, g *gatewayCaller) {
			moveValidity(t, g.id.AgentID, -10*time.Hour, -time.Hour)
		}}, revoked, true, false},
		// Chứng chỉ mới cấp chỉ lùi một giờ, nên đồng hồ PostgreSQL lùi bảy giờ là nó "chưa có hiệu lực" sáu giờ nữa.
		{"đồng hồ PostgreSQL lùi bảy giờ", []func(*testing.T, *gatewayCaller){func(t *testing.T, g *gatewayCaller) {
			moveValidity(t, g.id.AgentID, 6*time.Hour, 24*3650*time.Hour)
		}}, unrecognized, false, false},
		{"chứng chỉ hết hạn", []func(*testing.T, *gatewayCaller){func(t *testing.T, g *gatewayCaller) {
			moveValidity(t, g.id.AgentID, -10*time.Hour, -time.Hour)
		}}, unrecognized, false, false},
		// Database lùi về bản sao cũ: Agent CA đã ký chứng chỉ nhưng không còn dòng nào.
		{"không có hồ sơ bản cài", []func(*testing.T, *gatewayCaller){func(_ *testing.T, g *gatewayCaller) {
			g.id.AgentID = uuid.NewString()
			g.session = &am.SessionRef{AgentId: g.id.AgentID, SessionId: uuid.NewString()}
		}}, unrecognized, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			id, _ := enrolledAgent(t, l.lab, l.createToken(t, 1))
			g := l.asGateway(t, "gateway-ket-thuc", id, newQueueEpoch())
			openScanSession(t, g, scanKind)
			for _, change := range tc.change {
				change(t, g)
			}
			require.Equal(t, tc.want, l.sessionAnswers(t, g))
			entry, listed := revokedEntry(t, l.lab, id.AgentID, g.record.serialHex)
			require.Equal(t, tc.listed, listed)
			require.Equal(t, tc.ended, entry.GetAgentEnded())
		})
	}

	t.Run("không có hồ sơ chứng chỉ", func(t *testing.T) {
		id, _ := enrolledAgent(t, l.lab, l.createToken(t, 1))
		g := l.asGateway(t, "gateway-ket-thuc", id, newQueueEpoch())
		g.record.serialHex = "abc123" // Agent CA đã ký, server không còn dòng nào.
		_, err := g.open()
		requireCommandError(t, err, codes.PermissionDenied, "NOT_RECOGNIZED")
	})

	t.Run("thu hồi xét trước việc sai bản cài", func(t *testing.T) {
		id, _ := enrolledAgent(t, l.lab, l.createToken(t, 1))
		g := l.asGateway(t, "gateway-ket-thuc", id, newQueueEpoch())
		l.revoke(t, id.AgentID)
		g.id.InstallID = uuid.NewString()
		_, err := g.open()
		requireCommandError(t, err, codes.PermissionDenied, "CERT_REVOKED")
	})

	t.Run("giờ đúng lại thì mở được", func(t *testing.T) {
		id, _ := enrolledAgent(t, l.lab, l.createToken(t, 1))
		g := l.asGateway(t, "gateway-ket-thuc", id, newQueueEpoch())
		moveValidity(t, id.AgentID, 6*time.Hour, 10*time.Hour)
		_, err := g.open()
		requireCommandError(t, err, codes.PermissionDenied, "NOT_RECOGNIZED")
		moveValidity(t, id.AgentID, -time.Hour, 10*time.Hour)
		_, err = g.open()
		require.NoError(t, err)
	})

	t.Run("phiên cũ của bản cài đã huỷ", func(t *testing.T) {
		id, _ := enrolledAgent(t, l.lab, l.createToken(t, 1))
		epoch := newQueueEpoch()
		old, current := l.asGateway(t, "gateway-cu", id, epoch), l.asGateway(t, "gateway-moi", id, epoch)
		openScanSession(t, old, scanKind)
		openScanSession(t, current, scanKind)
		l.unenroll(t, id.AgentID)
		require.Equal(t, ended, l.sessionAnswers(t, old), "vòng đời xét trước cả việc phiên đã bị thay")
	})
}
