package agentsim

import (
	"bytes"
	"context"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
)

// Tên ngắn cho các trạng thái bí mật trong bài thử.
const (
	secretPending  = uplinkv1.UninstallSecretState_UNINSTALL_SECRET_STATE_PENDING
	secretAcked    = uplinkv1.UninstallSecretState_UNINSTALL_SECRET_STATE_ACKNOWLEDGED
	secretLost     = uplinkv1.UninstallSecretState_UNINSTALL_SECRET_STATE_LOST
	secretDeferred = uplinkv1.UninstallSecretState_UNINSTALL_SECRET_STATE_DEFERRED
)

// secretStatus dựng UninstallSecretSession với phiên bản version, server đang dùng current.
func secretStatus(state uplinkv1.UninstallSecretState, version, current uint64) *uplinkv1.UninstallSecretSession {
	return &uplinkv1.UninstallSecretSession{State: state, SecretVersion: version, CurrentVersion: current}
}

// statusFrame bọc secretStatus thành frame gửi giữa phiên.
func statusFrame(state uplinkv1.UninstallSecretState, version, current uint64) *uplinkv1.GatewayFrame {
	return &uplinkv1.GatewayFrame{Body: &uplinkv1.GatewayFrame_UninstallSecretSession{UninstallSecretSession: secretStatus(state, version, current)}}
}

// offerFrame dựng frame giao bí mật version, mỗi byte là fill.
func offerFrame(version, current uint64, fill byte) *uplinkv1.GatewayFrame {
	return &uplinkv1.GatewayFrame{Body: &uplinkv1.GatewayFrame_UninstallSecretOffer{UninstallSecretOffer: &uplinkv1.UninstallSecretOffer{
		SecretVersion: version, Secret: secretOf(fill), CurrentVersion: current,
	}}}
}

// secretLab là một phiên đang mở với cổng giả mà bài thử đẩy frame tuỳ ý và đọc từng báo cáo của Agent.
type secretLab struct {
	t       *testing.T
	st      *State
	id      Identity
	clock   *manualClock
	session *Session
	push    chan *uplinkv1.GatewayFrame // Frame cổng sẽ gửi, theo thứ tự.
	reports chan string                 // Báo cáo đã nhận, dạng "STORED 2".
	hello   *uplinkv1.Hello             // Hello của phiên.
}

// openSecretLab mở một phiên với HelloResult result. held là các phiên bản Agent đang giữ từ trước; first là các frame
// cổng gửi ngay sau HelloResult; codes = false là đóng vai Agent chưa biết kiểm mã.
func openSecretLab(t *testing.T, result *uplinkv1.HelloResult, held []int64, codes bool, first ...*uplinkv1.GatewayFrame) *secretLab {
	t.Helper()
	l := &secretLab{t: t, clock: newManualClock(), push: make(chan *uplinkv1.GatewayFrame, 32), reports: make(chan string, 32)}
	for _, f := range first {
		l.push <- f
	}
	hellos := make(chan *uplinkv1.Hello, 1)
	g := helloGateway(t, func(_ int, got *uplinkv1.Hello) *uplinkv1.HelloResult {
		hellos <- got
		return result
	}, func(_ int, stream uplinkv1.AgentSession_ConnectServer) error {
		closed := make(chan struct{})
		go func() {
			defer close(closed)
			for {
				f, err := stream.Recv()
				if err != nil {
					return
				}
				if r := f.GetUninstallSecretReport(); r != nil {
					kind := bytes.TrimPrefix([]byte(r.GetKind().String()), []byte("UNINSTALL_SECRET_REPORT_KIND_"))
					l.reports <- string(kind) + " " + string('0'+rune(r.GetSecretVersion()))
				} else if b := f.GetBatch(); b != nil {
					l.push <- ackOf(b)
				}
			}
		}()
		for {
			select {
			case f := <-l.push:
				if err := stream.Send(f); err != nil {
					return err
				}
			case <-closed:
				return nil
			}
		}
	})
	var cfg Config
	cfg, l.id, l.st = agentOf(t, g)
	for _, v := range held {
		require.NoError(t, l.st.saveSecret(t.Context(), l.id.AgentID, v, 0, secretOf(byte(v))))
	}
	cfg.Clock, cfg.SupportsUninstallSecret, cfg.SupportsUninstallCode = l.clock, true, codes
	var err error
	l.session, err = OpenSession(t.Context(), cfg, l.id, l.st)
	require.NoError(t, err)
	t.Cleanup(l.session.Close)
	l.hello = receive(t, hellos)
	return l
}

// tick cho đồng hồ qua một nhịp báo lại, sau khi Agent đã hẹn giờ cho nhịp đó.
func (l *secretLab) tick() {
	l.t.Helper()
	l.clock.await(l.t, secretReportEvery)
	l.clock.advance(secretReportEvery)
}

// holds kiểm Agent giữ đúng các phiên bản want, sau khi nó xử lý xong các frame đã đẩy.
func (l *secretLab) holds(want ...int64) {
	l.t.Helper()
	require.EventuallyWithT(l.t, func(c *assert.CollectT) { require.Equal(c, want, secretVersions(l.t, l.st, l.id.AgentID)) }, 10*time.Second, 5*time.Millisecond)
}

// Cấp lại bí mật giữa phiên: Agent lưu cái mới cạnh cái cũ rồi báo STORED, và báo lại mỗi 60 giây tới khi nghe server đã
// ghi nhận. Chỉ lúc đó cái cũ mới bị bỏ.
func TestRotationMidSessionKeepsBothUntilAcknowledged(t *testing.T) {
	l := openSecretLab(t, &uplinkv1.HelloResult{AcceptsUninstallEvent: true, UninstallSecretSession: secretStatus(secretAcked, 1, 1)}, []int64{1}, true)
	require.Equal(t, uint32(1), l.hello.GetUninstallCodeVersion())
	l.push <- offerFrame(2, 1, 2)
	require.Equal(t, "STORED 2", receive(t, l.reports))
	l.holds(1, 2)
	l.tick()
	require.Equal(t, "STORED 2", receive(t, l.reports), "server chưa trả lời thì báo lại")
	l.push <- statusFrame(secretAcked, 2, 2)
	l.holds(2)

	// Hết nợ thì không báo lại nữa: báo cáo kế tiếp là của lần cấp lại sau.
	l.clock.advance(10 * secretReportEvery)
	l.push <- offerFrame(3, 2, 3)
	require.Equal(t, "STORED 3", receive(t, l.reports))
	l.holds(2, 3)
}

// Mất tin ACKNOWLEDGED rồi cấp lại lần nữa: lần giao kế tiếp nói server đang dùng phiên bản 2, nên Agent bỏ 1 và giữ cả 2
// lẫn 3. Bỏ 2 vì vừa có 3 là bỏ đúng bí mật server đang dùng.
func TestLostAcknowledgementThenSecondRotation(t *testing.T) {
	l := openSecretLab(t, &uplinkv1.HelloResult{AcceptsUninstallEvent: true, UninstallSecretSession: secretStatus(secretAcked, 1, 1)}, []int64{1}, true)
	l.push <- offerFrame(2, 1, 2)
	require.Equal(t, "STORED 2", receive(t, l.reports))
	l.push <- offerFrame(3, 2, 3) // Server đã ghi nhận 2 nhưng tin báo bị mất.
	require.Equal(t, "STORED 3", receive(t, l.reports))
	l.holds(2, 3)
}

// Báo lại tối đa năm lần rồi thôi, để server hỏng không nhận báo cáo mãi.
func TestSecretReportRepeatsFiveTimes(t *testing.T) {
	l := openSecretLab(t, &uplinkv1.HelloResult{AcceptsUninstallEvent: true, UninstallSecretSession: secretStatus(secretPending, 1, 0)}, nil, true,
		offerFrame(1, 0, 1))
	require.Equal(t, "STORED 1", receive(t, l.reports))
	for range secretReportRepeats {
		l.tick()
		require.Equal(t, "STORED 1", receive(t, l.reports))
	}
	l.clock.advance(10 * secretReportEvery)
	l.push <- statusFrame(secretAcked, 9, 9) // Báo cáo kế tiếp phải là của tin này.
	require.Equal(t, "LOST 9", receive(t, l.reports))
}

// Server đang dùng một bí mật Agent không giữ (vừa khôi phục database): Agent báo mất, báo lại tới khi nghe LOST, và
// không bỏ bí mật nào.
func TestMissingCurrentSecretIsReportedLost(t *testing.T) {
	l := openSecretLab(t, &uplinkv1.HelloResult{AcceptsUninstallEvent: true, UninstallSecretSession: secretStatus(secretAcked, 2, 2)}, []int64{1, 3}, true)
	require.Equal(t, "LOST 2", receive(t, l.reports))
	l.tick()
	require.Equal(t, "LOST 2", receive(t, l.reports))
	l.push <- statusFrame(secretLost, 2, 2)
	l.push <- offerFrame(4, 2, 4)
	require.Equal(t, "STORED 4", receive(t, l.reports), "đã nghe LOST thì không báo mất lần nữa")
	l.holds(1, 3, 4)
}

// Phiên mở lúc đường bí mật của server lỗi thì Agent không báo gì, kể cả báo cáo còn nợ từ phiên trước: phiên này chưa
// nhắc tới bí mật nào. Server hỏi lại được thì phiên tiếp tục như thường.
func TestDeferredSessionStaysSilent(t *testing.T) {
	l := openSecretLab(t, &uplinkv1.HelloResult{AcceptsUninstallEvent: true, UninstallSecretSession: secretStatus(secretDeferred, 0, 0)}, []int64{1, 2}, true)
	enqueueRecords(t, l.st, 1)
	_, err := l.session.Flush(t.Context())
	require.NoError(t, err)
	require.Empty(t, l.reports)
	l.push <- statusFrame(secretAcked, 2, 2)
	l.holds(2)
	require.Empty(t, l.reports)
}

// Gateway bản cũ không nói đang dùng phiên bản nào: Agent báo một lần, không báo lại, và không bỏ bí mật nào.
func TestOldGatewayKeepsOldBehaviour(t *testing.T) {
	l := openSecretLab(t, &uplinkv1.HelloResult{UninstallSecretSession: secretStatus(secretPending, 2, 0)}, []int64{1}, true, offerFrame(2, 0, 2))
	require.Equal(t, "STORED 2", receive(t, l.reports))
	l.clock.advance(10 * secretReportEvery)
	l.push <- statusFrame(secretAcked, 2, 0)
	l.push <- statusFrame(secretAcked, 7, 0)
	require.Equal(t, "LOST 7", receive(t, l.reports), "không có lần báo lại STORED nào xen vào")
	l.holds(1, 2)
}

// Đóng vai Agent chưa biết kiểm mã: Hello không khai phiên bản, và frame về bí mật giữa phiên bị bỏ mà phiên vẫn chạy.
func TestAgentWithoutCodeSupportIgnoresMidSessionSecrets(t *testing.T) {
	l := openSecretLab(t, &uplinkv1.HelloResult{AcceptsUninstallEvent: true, UninstallSecretSession: secretStatus(secretAcked, 1, 1)}, []int64{1}, false)
	require.Zero(t, l.hello.GetUninstallCodeVersion())
	l.push <- offerFrame(2, 1, 2)
	l.push <- statusFrame(secretAcked, 2, 2)
	enqueueRecords(t, l.st, 1)
	got, err := l.session.Flush(t.Context())
	require.NoError(t, err)
	require.Equal(t, int64(1), got.Acked)
	require.Empty(t, l.reports)
	l.holds(1)
}

// Không lưu được bí mật mới (đĩa đầy) thì không báo gì và phiên vẫn chạy; server giao lại thì lưu và báo.
func TestUnsavedSecretIsNotReported(t *testing.T) {
	l := openSecretLab(t, &uplinkv1.HelloResult{AcceptsUninstallEvent: true, UninstallSecretSession: secretStatus(secretAcked, 1, 1)}, []int64{1}, true)
	_, err := l.st.db.ExecContext(t.Context(), `CREATE TRIGGER full BEFORE INSERT ON uninstall_secret WHEN NEW.version = 2 BEGIN SELECT RAISE(ABORT, 'đĩa đầy'); END`)
	require.NoError(t, err)
	l.push <- offerFrame(2, 1, 2)
	l.push <- offerFrame(3, 1, 3)
	require.Equal(t, "STORED 3", receive(t, l.reports), "không báo phiên bản 2")
	l.holds(1, 3)
	_, err = l.st.db.ExecContext(t.Context(), `DROP TRIGGER full`)
	require.NoError(t, err)
	l.push <- offerFrame(2, 1, 2)
	require.Equal(t, "STORED 2", receive(t, l.reports))
}

// memorySecrets là secretStore trong bộ nhớ, dùng đúng hàm quy tắc của State, cho bài mô phỏng chạy nhanh.
type memorySecrets struct {
	values map[int64]byte // Phiên bản và byte đầu của bí mật.
	full   bool           // Đĩa đầy: lần lưu kế tiếp lỗi.
}

// versions trả các phiên bản đang giữ, tăng dần.
func (m *memorySecrets) versions() []int64 {
	held := make([]int64, 0, len(m.values))
	for v := range m.values {
		held = append(held, v)
	}
	slices.Sort(held)
	return held
}

// save như State.saveSecret.
func (m *memorySecrets) save(_ context.Context, version, current int64, value []byte) error {
	if m.full {
		return errSecretChanged // Lỗi nào cũng như nhau với secretDesk: không lưu được.
	}
	if old, ok := m.values[version]; ok && old != value[0] {
		return errSecretChanged
	}
	m.values[version] = value[0]
	m.drop(current, version)
	return nil
}

// use như State.useSecret.
func (m *memorySecrets) use(_ context.Context, current int64) (bool, error) {
	_, held := m.values[current]
	m.drop(current, 0)
	return held, nil
}

// holds như State.holdsSecret.
func (m *memorySecrets) holds(_ context.Context, version int64) (bool, error) {
	_, held := m.values[version]
	return held, nil
}

// drop áp droppedSecrets.
func (m *memorySecrets) drop(current, offered int64) {
	for _, v := range droppedSecrets(m.versions(), current, offered) {
		delete(m.values, v)
	}
}

// secretServer là phần server của mục 6.2, đủ để biết nó tính mã bằng bí mật nào.
type secretServer struct {
	version   int64 // Bí mật hiện tại.
	value     byte
	confirmed bool // Agent từng xác nhận đã lưu bí mật hiện tại; chưa thì không cấp mã.
	lost      bool // Agent đã báo mất: trang hiện "Cần xử lý", không cấp mã.
	pending   int64
	pendValue byte
}

// current là current_version server nói xuống: 0 khi chưa có bí mật nào được xác nhận.
func (s *secretServer) current() uint64 {
	if !s.confirmed {
		return 0
	}
	return uint64(s.version) // #nosec G115 -- phiên bản luôn dương.
}

// status là UninstallSecretSession sau một báo cáo hoặc lúc mở phiên.
func (s *secretServer) status() *uplinkv1.UninstallSecretSession {
	switch {
	case s.pending != 0:
		return secretStatus(secretPending, uint64(s.pending), s.current()) // #nosec G115 -- dương.
	case !s.confirmed:
		return secretStatus(secretPending, uint64(s.version), 0) // #nosec G115 -- dương.
	case s.lost:
		return secretStatus(secretLost, s.current(), s.current())
	}
	return secretStatus(secretAcked, s.current(), s.current())
}

// offer là bí mật phải giao: cái đang chờ, hoặc cái đầu tiên chưa được xác nhận. nil khi không có.
func (s *secretServer) offer() *uplinkv1.UninstallSecretOffer {
	switch {
	case s.pending != 0:
		return offerFrame(uint64(s.pending), s.current(), s.pendValue).GetUninstallSecretOffer() // #nosec G115 -- dương.
	case !s.confirmed:
		return offerFrame(uint64(s.version), 0, s.value).GetUninstallSecretOffer() // #nosec G115 -- dương.
	}
	return nil
}

// receive áp một báo cáo của Agent, như Agent Management: chỉ nhận STORED cho đúng phiên bản phiên này đã giao. Trả true
// khi một lần cấp lại vừa xong.
func (s *secretServer) receive(r *uplinkv1.UninstallSecretReport, offered int64) bool {
	version := int64(r.GetSecretVersion()) // #nosec G115 -- Agent chép lại số của server.
	switch {
	case r.GetKind() == uplinkv1.UninstallSecretReportKind_UNINSTALL_SECRET_REPORT_KIND_LOST:
		s.lost = s.lost || version == s.version && s.confirmed
	case version == offered && version == s.pending:
		s.version, s.value, s.confirmed, s.lost, s.pending = s.pending, s.pendValue, true, false, 0
		return true
	case version == offered && version == s.version:
		s.confirmed = true
	}
	return false
}

// secretWorld là một chuỗi mô phỏng: server, Agent, và phiên giữa hai bên với các tin đang trên đường.
type secretWorld struct {
	random  *rand.Rand
	server  secretServer
	backups []secretServer
	warned  bool  // Trang đang cảnh báo mã có thể sai, từ lúc khôi phục tới khi hai bên đối chiếu xong một phiên.
	clock   int64 // Giờ PostgreSQL, mili giây, chỉ tăng.
	agent   *memorySecrets

	desk    *secretDesk                       // nil khi không có phiên.
	offered int64                             // Phiên bản phiên này đã được giao.
	down    []any                             // Tin xuống Agent: *UninstallSecretSession hoặc *UninstallSecretOffer.
	up      []*uplinkv1.UninstallSecretReport // Báo cáo lên server.
	clean   bool                              // Phiên này chưa mất tin nào, và Agent chưa lần nào không lưu được.

	rotated int // Số lần cấp lại đã xong, để biết bài thử thật sự đi qua ca cần thử.
}

// open mở phiên mới, bỏ mọi tin còn trên đường của phiên cũ: server từ chối báo cáo từ phiên đã bị thay.
func (w *secretWorld) open() {
	w.desk = newSecretDesk(w.agent, true, &uplinkv1.HelloResult{AcceptsUninstallEvent: true})
	w.down, w.up, w.offered, w.clean = []any{w.server.status()}, nil, 0, true
	w.deliver()
}

// deliver xếp bí mật phải giao vào đường xuống.
func (w *secretWorld) deliver() {
	if offer := w.server.offer(); offer != nil {
		w.down, w.offered = append(w.down, offer), int64(offer.GetSecretVersion()) // #nosec G115 -- dương.
	}
}

// step làm một việc ngẫu nhiên: cấp lại, mở phiên, chuyển một tin (có thể mất, lặp hoặc tới sai thứ tự), tới nhịp báo
// lại, đứt mạng, sao lưu hay khôi phục database.
func (w *secretWorld) step(t *testing.T) {
	w.clock += 1 + w.random.Int64N(1000)
	switch n := w.random.IntN(100); {
	case n < 10: // Administrator bấm Cấp lại; đang có lần chờ thì giữ bí mật đang chờ.
		if w.server.confirmed && w.server.pending == 0 {
			w.server.pending, w.server.pendValue = max(w.server.version+1, w.clock), byte(w.random.IntN(256))
		}
	case n < 18:
		w.open()
	case n < 22:
		w.desk = nil // Đứt mạng.
	case n < 25:
		w.backups = append(w.backups, w.server)
	case n < 28 && len(w.backups) > 0: // Khôi phục bất kỳ bản sao nào, cũ hơn hay mới hơn bản đang chạy.
		w.server, w.warned, w.desk = w.backups[w.random.IntN(len(w.backups))], true, nil
	case w.desk == nil:
	case n < 34: // Thông báo có bí mật mới, hoặc giao lại sau một giờ.
		w.deliver()
	case n < 40:
		w.up = append(w.up, w.desk.again()...)
	case n < 70 && len(w.down) > 0:
		w.arrive(t)
	case len(w.up) > 0:
		i := w.random.IntN(len(w.up))
		report := w.up[i]
		if w.random.IntN(8) != 0 { // Không lặp.
			w.up = slices.Delete(w.up, i, i+1)
		}
		if w.random.IntN(8) == 0 {
			w.clean = false // Mất trước khi tới server.
			return
		}
		if w.server.receive(report, w.offered) {
			w.rotated++
		}
		w.down = append(w.down, w.server.status())
	case len(w.down) == 0 && w.clean:
		w.warned = false // Phiên đã yên: mọi tin hai chiều đều tới.
	}
}

// arrive đưa một tin xuống tới Agent, hoặc làm mất nó.
func (w *secretWorld) arrive(t *testing.T) {
	i := 0
	if w.random.IntN(4) == 0 {
		i = w.random.IntN(len(w.down)) // Tới sai thứ tự.
	}
	message := w.down[i]
	w.down = slices.Delete(w.down, i, i+1)
	if w.random.IntN(8) == 0 {
		w.clean = false
		return
	}
	w.agent.full = w.random.IntN(10) == 0
	var (
		reports []*uplinkv1.UninstallSecretReport
		err     error
	)
	if offer, ok := message.(*uplinkv1.UninstallSecretOffer); ok {
		reports, err = w.desk.offered(t.Context(), offer)
	} else {
		reports, err = w.desk.heard(t.Context(), message.(*uplinkv1.UninstallSecretSession))
	}
	w.clean = w.clean && err == nil
	w.up = append(w.up, reports...)
}

// Mô phỏng ngẫu nhiên với hạt giống cố định: tin mất, lặp, tới trễ, đứt mạng, đầy đĩa, cấp lại chồng nhau, khôi phục bản
// cũ và bản mới. Lúc nào server còn cấp mã mà trang không cảnh báo thì Agent phải giữ đúng bí mật server đang dùng, và
// không bao giờ giữ quá trần.
func TestAgentAlwaysHoldsTheSecretServerUses(t *testing.T) {
	rotated, checked := 0, 0
	for chain := range uint64(5000) {
		w := &secretWorld{
			random: rand.New(rand.NewPCG(chain, 907)), // #nosec G404 -- hạt giống cố định để lần nào cũng chạy như nhau.
			server: secretServer{version: 1, value: 1}, agent: &memorySecrets{values: map[int64]byte{}}, clock: 1000,
		}
		for step := range 120 {
			w.step(t)
			if len(w.agent.values) > maxUninstallSecrets {
				require.FailNow(t, "giữ quá trần", "chuỗi %d bước %d: %v", chain, step, w.agent.values)
			}
			if !w.server.confirmed || w.server.lost || w.warned {
				continue
			}
			checked++
			value, held := w.agent.values[w.server.version]
			if !held || value != w.server.value {
				require.FailNow(t, "server dùng bí mật Agent không giữ", "chuỗi %d bước %d: server %+v, Agent %v", chain, step, w.server, w.agent.values)
			}
		}
		rotated += w.rotated
	}
	require.Greater(t, rotated, 5000, "mỗi chuỗi trung bình phải có một lần cấp lại xong")
	require.Greater(t, checked, 100000)
}
