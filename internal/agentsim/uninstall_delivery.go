package agentsim

import (
	"context"
	"errors"
	"math"
	"time"

	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/uplinkcontract"
)

// Tệp này nghe server nói về bí mật mã gỡ trong một phiên và báo lại (LLD 9.7 mục 6.1, 6.2 bước 4). Phần lưu trên đĩa ở
// uninstall_secret.go.

const (
	// secretReportEvery: nhịp báo lại một báo cáo mà server chưa trả lời.
	secretReportEvery = time.Minute
	// secretReportRepeats: số lần báo lại tối đa, sau lần báo đầu. Hết lượt thì chờ phiên sau: current_version trong
	// HelloResult nói lại đúng điều Agent đang chờ.
	secretReportRepeats = 5
	// secretBacklog: số frame về bí mật chờ xử lý trong một phiên. Gateway đúng chỉ gửi một frame cho mỗi báo cáo hoặc
	// mỗi lần giao.
	secretBacklog = 8
)

// errSecretFrame: frame về bí mật mã gỡ thiếu phiên bản hoặc sai khuôn. Không nói nội dung.
var errSecretFrame = errors.New("cổng Agent gửi tin về bí mật mã gỡ sai dạng")

// secretStore là chỗ giữ bí mật mà secretDesk cần; *installSecrets ở Agent, một bản trong bộ nhớ ở bài mô phỏng.
type secretStore interface {
	// save lưu một bí mật cạnh các bí mật đang có; trả nil mới được báo STORED.
	save(ctx context.Context, version, current int64, value []byte) error
	// use ghi nhận phiên bản server đang dùng; trả false khi Agent không giữ nó.
	use(ctx context.Context, current int64) (held bool, err error)
	// holds như use nhưng không bao giờ bỏ bí mật nào.
	holds(ctx context.Context, version int64) (bool, error)
}

// installSecrets là secretStore của một bản cài trên tệp trạng thái.
type installSecrets struct {
	st      *State
	agentID string // Bản cài của phiên; tin về bản cài khác bị State từ chối.
}

// save gọi State.saveSecret cho bản cài của phiên.
func (s *installSecrets) save(ctx context.Context, version, current int64, value []byte) error {
	return s.st.saveSecret(ctx, s.agentID, version, current, value)
}

// use gọi State.useSecret cho bản cài của phiên.
func (s *installSecrets) use(ctx context.Context, current int64) (bool, error) {
	return s.st.useSecret(ctx, s.agentID, current)
}

// holds gọi State.holdsSecret cho bản cài của phiên.
func (s *installSecrets) holds(ctx context.Context, version int64) (bool, error) {
	return s.st.holdsSecret(ctx, s.agentID, version)
}

// secretDesk giữ các báo cáo về bí mật mà một phiên còn nợ server. Tạo mới cho mỗi phiên, vì Agent chỉ được báo về bí
// mật mà chính phiên đó đã nhắc tới. Mỗi lúc chỉ một goroutine dùng.
type secretDesk struct {
	store secretStore
	// known: Agent hiểu current_version. false là đóng vai Agent bản cũ: bỏ qua trường đó.
	known bool
	// repeats: số lần báo lại; 0 khi Gateway bản cũ không trả lời báo cáo, nên báo lại chỉ tốn công (mục 8.1).
	repeats int
	// stored, lost: báo cáo STORED và LOST gần nhất, mỗi loại nhiều nhất một.
	stored, lost owedReport
}

// owedReport là một báo cáo đã gửi mà server có thể chưa ghi nhận.
type owedReport struct {
	version int64 // Phiên bản báo cáo nói tới; 0 khi không nợ gì.
	left    int   // Số lần còn được báo lại; 0 là không phải báo nữa.
}

// newSecretDesk dựng sổ báo cáo cho phiên vừa mở.
//
// Tham số:
//   - store: chỗ giữ bí mật của bản cài.
//   - known: Agent khai uninstall_code_version từ 1.
//   - hello: HelloResult của phiên, cho biết Gateway có trả lời báo cáo không.
func newSecretDesk(store secretStore, known bool, hello *uplink.HelloResult) *secretDesk {
	d := &secretDesk{store: store, known: known}
	if known && hello.GetAcceptsUninstallEvent() {
		d.repeats = secretReportRepeats
	}
	return d
}

// offered nhận một bí mật server giao: lưu trước, báo STORED sau.
//
// Tham số:
//   - offer: bí mật và phiên bản server đang dùng. Bí mật dạng rõ được xoá khỏi bộ nhớ ở mọi nhánh thoát.
//
// Trả các báo cáo phải gửi, theo thứ tự. LOST đi trước STORED: server ghi nhận STORED xong thì phiên bản bị mất không
// còn là cái đang dùng nữa. Không lưu được thì không báo gì và trả lỗi; server giao lại sau.
func (d *secretDesk) offered(ctx context.Context, offer *uplink.UninstallSecretOffer) ([]*uplink.UninstallSecretReport, error) {
	defer clear(offer.GetSecret())
	version, current, err := secretNumbers(offer.GetSecretVersion(), offer.GetCurrentVersion())
	if err != nil {
		return nil, err
	}
	if version == 0 || len(offer.GetSecret()) != uplinkcontract.UninstallSecretBytes {
		return nil, errSecretFrame
	}
	if !d.known {
		current = 0
	}
	if err := d.store.save(ctx, version, current, offer.GetSecret()); err != nil {
		return nil, err
	}
	reports, err := d.serverUses(ctx, current, false)
	if err != nil {
		return nil, err
	}
	d.stored = owedReport{version: version, left: d.repeats}
	return append(reports, storedReport(version)), nil
}

// heard nhận trạng thái bí mật server nói, trong HelloResult hoặc giữa phiên.
//
// Trả báo cáo LOST khi Agent không giữ phiên bản server đang dùng và server chưa biết điều đó; nil khi không có gì phải
// báo. PENDING thì bí mật tới trong frame kế tiếp, qua offered. Lỗi errSecretFrame hoặc lỗi đĩa.
func (d *secretDesk) heard(ctx context.Context, session *uplink.UninstallSecretSession) ([]*uplink.UninstallSecretReport, error) {
	if session.GetState() == uplink.UninstallSecretState_UNINSTALL_SECRET_STATE_DEFERRED {
		return nil, nil // Đường bí mật của server đang lỗi: chưa biết gì.
	}
	version, current, err := secretNumbers(session.GetSecretVersion(), session.GetCurrentVersion())
	if err != nil {
		return nil, err
	}
	if !d.known {
		current = 0
	}
	switch session.GetState() {
	case uplink.UninstallSecretState_UNINSTALL_SECRET_STATE_PENDING:
		return d.serverUses(ctx, current, false)
	case uplink.UninstallSecretState_UNINSTALL_SECRET_STATE_ACKNOWLEDGED:
		if version == d.stored.version {
			d.stored = owedReport{}
		}
		if current == 0 { // Gateway cũ chỉ nói phiên bản đã ghi nhận.
			return d.checkHeld(ctx, version)
		}
		return d.serverUses(ctx, current, false)
	case uplink.UninstallSecretState_UNINSTALL_SECRET_STATE_LOST:
		return d.serverUses(ctx, current, true)
	default:
		return nil, errSecretFrame
	}
}

// checkHeld là hành vi với Gateway bản cũ: xem Agent còn giữ phiên bản server đã ghi nhận không mà không bỏ bí mật nào,
// vì quy tắc bỏ chỉ dựa vào current_version. Trả báo cáo LOST khi không còn; lỗi đĩa.
func (d *secretDesk) checkHeld(ctx context.Context, version int64) ([]*uplink.UninstallSecretReport, error) {
	if version == 0 {
		return nil, errSecretFrame
	}
	held, err := d.store.holds(ctx, version)
	if err != nil || held {
		return nil, err
	}
	d.lost = owedReport{version: version, left: d.repeats}
	return []*uplink.UninstallSecretReport{lostReport(version)}, nil
}

// serverUses áp điều server vừa nói: nó đang tính mã bằng phiên bản current. Bỏ các bí mật cũ hơn khi đang giữ current.
//
// Tham số:
//   - current:   0 khi server chưa ghi nhận bí mật nào, hoặc không nói.
//   - knownLost: server đã biết Agent mất phiên bản này, nên không báo nữa.
//
// Trả báo cáo LOST khi Agent không giữ current; lỗi đĩa, khi đó không báo gì.
func (d *secretDesk) serverUses(ctx context.Context, current int64, knownLost bool) ([]*uplink.UninstallSecretReport, error) {
	if current == 0 {
		return nil, nil
	}
	if d.stored.version == current {
		d.stored = owedReport{} // Đang dùng tức là đã ghi nhận, dù tin ACKNOWLEDGED có bị mất.
	}
	held, err := d.store.use(ctx, current)
	if err != nil {
		return nil, err
	}
	switch {
	case held:
		d.lost = owedReport{}
		return nil, nil
	case knownLost:
		d.lost = owedReport{version: current} // Hết nợ, nhưng nhớ để tin sau nói lại phiên bản này thì không báo nữa.
		return nil, nil
	case d.lost.version == current:
		return nil, nil // Đã báo trong phiên này; nhịp báo lại lo phần còn lại.
	}
	d.lost = owedReport{version: current, left: d.repeats}
	return []*uplink.UninstallSecretReport{lostReport(current)}, nil
}

// owes cho biết còn báo cáo nào phải báo lại không.
func (d *secretDesk) owes() bool { return d.stored.left > 0 || d.lost.left > 0 }

// again trả các báo cáo phải báo lại ở nhịp này và trừ lượt của chúng.
func (d *secretDesk) again() []*uplink.UninstallSecretReport {
	var reports []*uplink.UninstallSecretReport
	if d.lost.left > 0 {
		d.lost.left--
		reports = append(reports, lostReport(d.lost.version))
	}
	if d.stored.left > 0 {
		d.stored.left--
		reports = append(reports, storedReport(d.stored.version))
	}
	return reports
}

// secretNumbers đổi hai số phiên bản của một frame sang kiểu lưu trên đĩa. Trả errSecretFrame khi số quá lớn.
func secretNumbers(version, current uint64) (int64, int64, error) {
	if version > math.MaxInt64 || current > math.MaxInt64 {
		return 0, 0, errSecretFrame
	}
	return int64(version), int64(current), nil // #nosec G115 -- vừa kiểm.
}

// storedReport dựng báo cáo đã lưu bí mật version.
func storedReport(version int64) *uplink.UninstallSecretReport {
	return secretReport(version, uplink.UninstallSecretReportKind_UNINSTALL_SECRET_REPORT_KIND_STORED)
}

// lostReport dựng báo cáo không còn giữ bí mật version.
func lostReport(version int64) *uplink.UninstallSecretReport {
	return secretReport(version, uplink.UninstallSecretReportKind_UNINSTALL_SECRET_REPORT_KIND_LOST)
}

// secretReport dựng một báo cáo về bí mật version.
func secretReport(version int64, kind uplink.UninstallSecretReportKind) *uplink.UninstallSecretReport {
	return &uplink.UninstallSecretReport{SecretVersion: uint64(version), Kind: kind} // #nosec G115 -- Phiên bản trên đĩa luôn dương.
}

// reconcileUninstallSecret xử lý phần bí mật của HelloResult trước khi phiên được dùng: nghe server đang dùng phiên bản
// nào, và khi có PENDING thì chờ bí mật, lưu rồi báo STORED.
//
// Lưu hay đọc đĩa lỗi thì ghi log và không báo gì; phiên vẫn dùng được, server giao lại sau. Lỗi trả về là lý do phiên
// không dùng được: Gateway trả sai dạng, đóng phiên trước khi nhận báo cáo (Session.send), hay quá hạn chờ
// (ErrReplyTimeout), để vòng gửi biết nối lại hay dừng.
func (s *Session) reconcileUninstallSecret(ctx context.Context) error {
	session := s.Hello.GetUninstallSecretSession()
	if session == nil {
		return nil
	}
	pending := session.GetState() == uplink.UninstallSecretState_UNINSTALL_SECRET_STATE_PENDING
	if pending && session.GetSecretVersion() == 0 {
		return errSecretFrame
	}
	reports, err := s.desk.heard(ctx, session)
	if err := s.answerSecret(ctx, reports, err); err != nil || !pending {
		return err
	}
	expired := s.limitReply()
	frame, err := s.frames.wait(s.frames.secrets)
	if expired() {
		err = ErrReplyTimeout
	}
	offer := frame.GetUninstallSecretOffer()
	defer clear(offer.GetSecret())
	if err != nil {
		return err
	}
	if offer.GetSecretVersion() != session.GetSecretVersion() {
		return errSecretFrame
	}
	reports, err = s.desk.offered(ctx, offer)
	return s.answerSecret(ctx, reports, err)
}

// answerSecret gửi các báo cáo của một tin về bí mật vừa xử lý.
//
// Tham số:
//   - reports: báo cáo phải gửi, theo thứ tự.
//   - err:     lỗi khi xử lý tin. errSecretFrame là lỗi của Gateway nên trả lại; lỗi đĩa chỉ ghi log.
//
// Trả lỗi như Session.send.
func (s *Session) answerSecret(ctx context.Context, reports []*uplink.UninstallSecretReport, err error) error {
	if errors.Is(err, errSecretFrame) {
		return err
	}
	if err != nil {
		s.log.WarnContext(ctx, "chưa xử lý được tin về bí mật mã gỡ, chờ server giao lại", "err", err)
	}
	for _, report := range reports {
		if err := s.send(&uplink.AgentFrame{Body: &uplink.AgentFrame_UninstallSecretReport{UninstallSecretReport: report}}); err != nil {
			return err
		}
	}
	return nil
}

// serveSecrets nhận bí mật và trạng thái server gửi giữa phiên, và báo lại mỗi secretReportEvery các báo cáo chưa được
// trả lời, tới khi phiên kết thúc hoặc Close được gọi. Chạy trên goroutine riêng vì goroutine đọc không được gọi send.
//
// Tham số:
//   - ctx: không huỷ theo phiên, để không bỏ dở giữa một giao dịch.
func (s *Session) serveSecrets(ctx context.Context) {
	defer close(s.secretsDone)
	var due <-chan time.Time // Hẹn giờ báo lại; nil khi không nợ gì.
	if s.desk.owes() {
		due = s.clock.After(secretReportEvery)
	}
	for {
		var (
			reports []*uplink.UninstallSecretReport
			err     error
		)
		select {
		case <-s.stopSecrets:
			return
		case <-s.frames.ended:
			return
		case frame := <-s.frames.secrets:
			if offer := frame.GetUninstallSecretOffer(); offer != nil {
				reports, err = s.desk.offered(ctx, offer)
			} else {
				reports, err = s.desk.heard(ctx, frame.GetUninstallSecretSession())
			}
			if errors.Is(err, errSecretFrame) {
				s.log.WarnContext(ctx, "bỏ một tin về bí mật mã gỡ", "err", err)
				err = nil
			}
		case <-due:
			due, reports = nil, s.desk.again()
		}
		if s.answerSecret(ctx, reports, err) != nil {
			return // Phiên đã hỏng; vòng gửi nhận cùng lý do.
		}
		switch {
		case !s.desk.owes():
			due = nil
		case due == nil || len(reports) > 0:
			due = s.clock.After(secretReportEvery)
		}
	}
}
