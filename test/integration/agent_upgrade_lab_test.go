package integration

// Agent giả lập tự nâng cấp qua Agent Management, Agent Gateway và Redpanda thật (06.21 mục 18, ca 9, 11, 12; phiếu Phase 6
// số 10). lab-smoke đi cùng đường này trên Compose; các bài ở đây dừng được đúng giữa lúc tải.

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentgateway"
	"github.com/duongbui234/edr-server-go/internal/agentmanagement"
	"github.com/duongbui234/edr-server-go/internal/agentsim"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract/packagetest"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

// upgradeMachine là một Máy chạy Agent giả lập 1.0.0 trong nhóm "Kế toán", nối tới một Agent Gateway thật.
type upgradeMachine struct {
	*upgradeLab
	gateway   agentgateway.Options // Để dựng lại Gateway sau khi giết.
	addr      string               // Địa chỉ cổng Agent.
	kill      func()               // Cắt Gateway ngay, như tiến trình bị giết.
	store     string               // Kho gói mà Gateway đọc.
	publisher *packagetest.Publisher
	cfg       agentsim.Config   // Đường từ Agent tới Gateway.
	path      string            // Tệp trạng thái của Máy.
	id        agentsim.Identity // Danh tính lúc đăng ký.
	machineID string
	epoch     []byte                         // queue_epoch lúc đăng ký.
	running   atomic.Pointer[agentsim.State] // Trạng thái mà chương trình đang chạy mở; mỗi lần khởi động là một bản mới.
	events    chan agentsim.UpgradeEvent     // Mỗi lần hỏi server và mỗi lượt tải. Đủ chỗ cho cả bài.
}

// startUpgradeMachine dựng lab, Gateway và Máy đã đăng ký. Agent chưa chạy: bài thử gọi run.
func startUpgradeMachine(t *testing.T) *upgradeMachine {
	t.Helper()
	l := startUpgradeLab(t, nil)
	m := &upgradeMachine{
		upgradeLab: l, store: t.TempDir(), publisher: packagetest.NewPublisher(t), path: filepath.Join(t.TempDir(), "agent.db"),
		events: make(chan agentsim.UpgradeEvent, 64),
	}
	m.startGateway()
	group := l.group("Kế toán", "")
	token, err := agentmanagement.CreateToken(t.Context(), l.runtime, agentmanagement.TokenSpec{Group: "Kế toán", MaxUses: 1, TTL: time.Hour, CreatedBy: "test"})
	require.NoError(t, err)
	m.cfg.Token = token
	m.withState(func(st *agentsim.State) {
		m.id, _, err = agentsim.EnsureEnrolled(t.Context(), m.cfg, st)
		require.NoError(t, err)
		m.epoch = queueEpochOf(t, st)
	})
	m.cfg.Token = "" // Đăng ký lại là lỗi, nên chạy được nghĩa là vẫn dùng danh tính cũ.
	require.NoError(t, l.super.QueryRowContext(t.Context(),
		`SELECT machine_id FROM agent WHERE agent_id = $1 AND group_id = $2`, m.id.AgentID, group).Scan(&m.machineID))
	return m
}

// startGateway chạy Agent Gateway nối Agent Management của lab, đọc kho gói m.store và ghi lô lên Redpanda dùng chung.
func (m *upgradeMachine) startGateway() {
	t := m.t
	t.Helper()
	certificate, key, err := m.ca.IssueServerCert([]string{gatewayServerName}, nil, time.Hour)
	require.NoError(t, err)
	server, err := tls.X509KeyPair(certificate, key)
	require.NoError(t, err)
	pool := x509.NewCertPool()
	pool.AppendCertsFromPEM(m.ca.CertPEM())
	conn, err := agentgateway.DialAgentManagement(m.address, loadInternalIdentity(t, m.identities, mtls.AgentGateway))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	log := slog.New(slog.DiscardHandler)
	revocations := agentgateway.NewRevocationList(conn, agentgateway.RevocationOptions{
		PollInterval: revocationPollForTests, ReloadInterval: time.Hour, MaxStaleness: time.Hour, CallTimeout: 5 * time.Second, Log: log,
	})
	runUntilStopped(t, revocations.Run)
	require.Eventually(t, func() bool { return revocations.Ready(t.Context()) == nil }, sessionTimeout, 10*time.Millisecond)
	root, err := os.OpenRoot(m.store)
	require.NoError(t, err)
	t.Cleanup(func() { _ = root.Close() })
	writer, err := agentgateway.NewKafkaBusWriter(eventBrokers)
	require.NoError(t, err)
	t.Cleanup(writer.Close)
	m.gateway = agentgateway.Options{
		ServerCertificate: server, ClientCAs: pool, AgentManagement: conn, Revocations: revocations, Packages: root,
		RawWriter: writer, StatusWriter: writer, CommandResultWriter: writer,
		EnrollTimeout: 5 * time.Second, AgentManagementTimeout: 5 * time.Second, BusWriteTimeout: 5 * time.Second,
		HeartbeatInterval: time.Minute, MaxConcurrentBatches: 64, MaxDownloads: 32, InstanceID: "nang-cap", Log: log,
	}
	m.addr, _, m.kill = serveLabGatewayWithCrash(t, m.gateway)
	m.cfg = agentsim.Config{GatewayAddr: m.addr, ServerName: gatewayServerName, RootCAs: pool, Hostname: "KT-05", ReplyTimeout: 10 * time.Second, Log: log,
		TrialPeriod: 200 * time.Millisecond, // Mặc định 10 phút; các bài ở đây chờ Máy chốt ngăn mới theo giờ thật.
	}
}

// withState mở trạng thái của Máy cho một việc rồi đóng. Chỉ dùng khi Agent không chạy.
func (m *upgradeMachine) withState(use func(*agentsim.State)) {
	m.t.Helper()
	st, err := agentsim.OpenState(m.t.Context(), m.path)
	require.NoError(m.t, err)
	defer func() { require.NoError(m.t, st.Close()) }()
	use(st)
}

// enqueue xếp ba bản ghi KT-05 vào hàng đợi của Agent đang chạy rồi chờ server Ack tới số seq.
func (m *upgradeMachine) enqueue(seq int64) {
	m.t.Helper()
	st := m.running.Load() // Hold chỉ được báo có bản ghi mới qua đúng State nó đang giữ.
	enqueueKT05(m.t, st)
	require.Eventually(m.t, func() bool {
		progress, err := st.Progress(m.t.Context(), uplink.Stream_STREAM_TELEMETRY)
		return err == nil && progress.AckedSeq == seq
	}, sessionTimeout, 20*time.Millisecond, "chờ mốc %d", seq)
}

// release phát hành phiên bản version với các tệp files, ghi nó vào danh mục như Update Service vừa báo rồi đặt làm đích của
// nhóm. stored là nội dung thật nằm trong kho; khác files là gói đã bị tráo sau khi ký. Trả manifest và phần đầu đã ký.
func (m *upgradeMachine) release(version packagecontract.Version, files, stored []packagetest.Content) (packagecontract.Manifest, packagecontract.Header) {
	t := m.t
	t.Helper()
	manifest := packagecontract.Manifest{
		Kind: packagecontract.KindAgent, Version: version, MinServerVersion: packagecontract.Version{0, 6, 0},
		ReleasedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
	}
	header := m.publisher.Sign(t, manifest, packagecontract.KindAgent, files...)
	packagetest.Put(t, m.store, manifest, header, stored...)
	id := header.ContentID()
	var size int
	for _, file := range files {
		size += len(file.Data)
	}
	m.exec(`INSERT INTO package_catalog (kind, version, manifest_sha256, total_bytes, released_at, imported_at)
	        VALUES ('agent', $1, $2, $3, now(), now())`, version.String(), id[:], size)
	var group string
	require.NoError(t, m.super.QueryRowContext(t.Context(), `SELECT group_id FROM agent WHERE agent_id = $1`, m.id.AgentID).Scan(&group))
	m.saveTarget(group, toVersion(version.String()))
	return manifest, header
}

// run chạy Agent như lệnh session: bộ khởi động chọn ngăn, và Agent tự chạy lại sau khi cài. permitted được gọi lúc Agent vừa
// được phép cài, trước khi đụng tới ngăn trống; nil thì bỏ qua. Hàm này chạy trên goroutine của Agent, nên nó trả lỗi thay vì
// gọi require; lỗi dừng Agent. Trả hàm dừng Agent và kiểm nó dừng êm.
func (m *upgradeMachine) run(permitted func() error) (stop func()) {
	t := m.t
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		done <- agentsim.RunPrograms(ctx, m.path, packagecontract.Version{1, 0, 0}, func(ctx context.Context, program *agentsim.Program) error {
			st, err := program.OpenState(ctx, m.path) // Mỗi lần khởi động đọc lại mọi thứ từ đĩa.
			if err != nil {
				return err
			}
			defer func() { _ = st.Close() }()
			m.running.Store(st)
			cfg := m.cfg
			cfg.Commands = &agentsim.CommandSupport{}
			cfg.Policy = agentsim.SimulatedPolicy(agentsim.PolicyOn, time.UTC, nil, nil)
			cfg.Files = agentsim.SimulatedFiles(agentsim.FilesOn, "", nil)
			cfg.Upgrade = &agentsim.UpgradeSupport{
				Program: program, Keys: m.publisher.Keys(t),
				OnUpgrade: func(e agentsim.UpgradeEvent) { m.events <- e },
				Step: func(step agentsim.UpgradeStep) error {
					if step != agentsim.UpgradePermitted || permitted == nil {
						return nil
					}
					return permitted()
				},
			}
			return program.Hold(ctx, cfg, m.id, st, func(agentsim.DeliverReport) error { return nil })
		})
	}()
	return func() {
		t.Helper()
		cancel()
		require.NoError(t, <-done)
	}
}

// shows đọc trạng thái nâng cấp của Máy trên trang, kèm lý do.
func (m *upgradeMachine) shows() (state, reason string) {
	m.t.Helper()
	upgrade := m.machine(m.machineID).GetUpgrade()
	return upgrade.GetState(), upgrade.GetReason()
}

// requireShown chờ trang Máy hiện trạng thái state.
func (m *upgradeMachine) requireShown(state string) *am.Machine {
	m.t.Helper()
	require.Eventually(m.t, func() bool { got, _ := m.shows(); return got == state }, sessionTimeout, 20*time.Millisecond, "chờ trạng thái %s", state)
	return m.machine(m.machineID)
}

// installed đọc bản đang chạy và việc dở trên đĩa của Máy.
func (m *upgradeMachine) installed() agentsim.UpgradeState {
	m.t.Helper()
	state, err := agentsim.ReadUpgradeState(m.path, packagecontract.Version{1, 0, 0})
	require.NoError(m.t, err)
	return state
}

// requireSameAgent kiểm Máy vẫn là bản cài đã đăng ký, cùng chứng chỉ và hàng đợi, và server nhận đủ bản ghi 1..last, mỗi số
// đúng một lần.
func (m *upgradeMachine) requireSameAgent(last int64) {
	t := m.t
	t.Helper()
	require.Equal(t, 1, m.count(`SELECT count(*) FROM agent`), "không đăng ký thêm bản cài nào")
	require.Equal(t, 1, m.count(`SELECT count(*) FROM agent a JOIN agent_certificate c USING (agent_id)
		WHERE a.agent_id = $1 AND a.install_id = $2 AND c.revoked_at IS NULL`, m.id.AgentID, m.id.InstallID))
	m.withState(func(st *agentsim.State) { require.Equal(t, m.epoch, queueEpochOf(t, st)) })
	next := int64(1)
	for _, envelope := range rawEnvelopes(t, m.id.AgentID) {
		batch := envelope.GetBatch()
		require.Equal(t, m.epoch, envelope.GetQueueEpoch())
		require.Equal(t, next, batch.GetFirstSeq())
		next += int64(batch.GetCount())
	}
	require.Equal(t, last, next-1)
}

// TestAgentUpgradesAcrossAGatewayKilledMidDownload (ca 9, 11): Gateway bị giết đúng lúc Agent đang ở giữa tệp. Agent nối lại,
// xin phép lại, tải nốt phần còn thiếu, cài rồi mở phiên bằng 1.1.0. Trang Máy đi qua bốn trạng thái; sự kiện gửi trước, trong
// và sau lúc nâng cấp đều tới server đúng một lần.
func TestAgentUpgradesAcrossAGatewayKilledMidDownload(t *testing.T) {
	t.Parallel()
	m := startUpgradeMachine(t)
	files := []packagetest.Content{{Name: "edr-agent.bin", Data: bytes.Repeat([]byte("bản 1.1.0 "), 200<<10)}, {Name: "notes.txt", Data: []byte("ghi chú")}}
	m.release(packagecontract.Version{1, 1, 0}, files, files)
	state, _ := m.shows()
	require.Equal(t, contract.UpgradeWaiting, state)

	proxy := startHoldingProxy(t, m.addr, 1<<20) // Phiên không bao giờ nhận tới 1 MiB, nên chỉ lượt tải bị giữ.
	m.cfg.GatewayAddr = proxy.addr
	var whenPermitted string // Trang Máy lúc Agent vừa được phép cài. Chỉ đọc sau khi Agent dừng.
	stop := m.run(func() error {
		out, err := m.admin.GetMachine(t.Context(), &am.GetMachineRequest{Actor: commandActor("read_only"), MachineId: m.machineID})
		whenPermitted = out.GetMachine().GetUpgrade().GetState()
		return err
	})
	select {
	case <-proxy.held:
	case <-time.After(sessionTimeout):
		t.Fatal("Agent không bắt đầu tải")
	}
	m.requireShown(contract.UpgradeDownloading)
	m.enqueue(3) // Đang tải vẫn gửi sự kiện.

	m.kill()
	proxy.release()
	serveLabGatewayAt(t, m.gateway, m.addr)

	require.Equal(t, "1.1.0", m.requireShown(contract.UpgradeOnTarget).GetAgentVersion())
	m.enqueue(6)
	// Ngăn được chốt trước, việc và gói đã tải được dọn ngay sau đó trên goroutine nâng cấp. Chỉ chờ chốt rồi dừng Agent thì
	// có lúc dừng đúng giữa hai bước, và phép so trạng thái bên dưới đỏ oan.
	require.Eventually(t, func() bool {
		state := m.installed() // Đọc đĩa của Máy, không ghi gì nên đọc được khi Agent còn chạy.
		return !state.OnTrial && state.Task == nil && len(state.Downloads) == 0
	}, sessionTimeout, 20*time.Millisecond, "chưa chốt ngăn mới và dọn xong")
	stop()

	require.Equal(t, contract.UpgradeRestarting, whenPermitted, "server ghi trạng thái rồi mới cho phép")
	require.Equal(t, agentsim.UpgradeState{Version: "1.1.0", Slot: "b", Target: "1.1.0", Failed: []agentsim.UpgradeRecord{}, Downloads: map[string]int64{}}, m.installed())
	close(m.events)                // Agent đã dừng nên không ai ghi nữa.
	var last agentsim.UpgradeEvent // Lượt tải cuối; lượt bị đứt theo phiên không được báo.
	for e := range m.events {
		if e.Answer == "" {
			last = e
		}
	}
	require.NoError(t, last.Err)
	require.Positive(t, last.Resumed, "tải tiếp phần còn thiếu")
	require.EqualValues(t, len(files[0].Data)+len(files[1].Data), last.Downloaded+last.Resumed, "không byte nào tải hai lần")
	require.EqualValues(t, 1, m.counted("upgraded"))
	m.requireSameAgent(6)
}

// TestTamperedPackageLeavesTheRunningAgentAlone (ca 12): một tệp trong kho bị tráo sau khi ký. Agent từ chối gói, trang Máy nói
// lý do, và Agent vẫn chạy bản cũ, vẫn gửi sự kiện. Phát hành bản sửa thì Máy lên được bản đó, kể cả khi gói được ký thêm một
// chữ ký số sau lúc đặt đích: mã nội dung không đổi, và Agent bỏ qua chữ ký số của khoá nó chưa biết.
func TestTamperedPackageLeavesTheRunningAgentAlone(t *testing.T) {
	t.Parallel()
	m := startUpgradeMachine(t)
	good := []packagetest.Content{{Name: "edr-agent.bin", Data: bytes.Repeat([]byte("a"), 64<<10)}}
	tampered := []packagetest.Content{{Name: "edr-agent.bin", Data: append(bytes.Repeat([]byte("a"), 64<<10-1), 'b')}}
	m.release(packagecontract.Version{1, 1, 0}, good, tampered)
	stop := m.run(nil)

	m.requireShown(contract.UpgradeFailed)
	upgrade := m.machine(m.machineID).GetUpgrade()
	require.Equal(t, contract.UpgradeReasonPackageInvalid, upgrade.GetReason())
	require.NotEmpty(t, strings.TrimSpace(upgrade.GetDetail()))
	require.Equal(t, "1.0.0", m.machine(m.machineID).GetAgentVersion())
	m.enqueue(3)
	installed := m.installed()
	require.Equal(t, []any{"1.0.0", "a", false}, []any{installed.Version, installed.Slot, installed.OnTrial})
	require.Empty(t, installed.Downloads, "không giữ gói hỏng")
	require.EqualValues(t, 1, m.counted("failed"))

	manifest, header := m.release(packagecontract.Version{1, 1, 1}, good, good)
	added := packagetest.NewPublisher(t).Sign(t, manifest, packagecontract.KindAgent, good...)
	header.Signatures = append(added.Signatures, header.Signatures...)
	packagetest.Put(t, m.store, manifest, header, good...)
	stop() // Mở lại phiên để nhận đích mới ngay, không chờ nhịp đối chiếu của Gateway.
	stop = m.run(nil)
	require.Equal(t, "1.1.1", m.requireShown(contract.UpgradeOnTarget).GetAgentVersion())
	m.enqueue(6)
	stop()
	m.requireSameAgent(6)
}
