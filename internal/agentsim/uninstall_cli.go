package agentsim

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
)

// Tệp này nối vòng đời của bản cài vào lệnh edr-agent-sim: gỡ bằng mã, đăng ký lại, và xem tình trạng bản cài (xem chú
// thích của Main, mục "Gỡ và đăng ký lại").

// errNoCode: lệnh uninstall không nhận được mã nào.
var errNoCode = errors.New("thiếu mã gỡ: đặt EDR_AGENT_SIM_UNINSTALL_CODE hoặc gõ mã vào stdin, mỗi dòng một mã")

// errNoCodeAccepted: đã thử hết các mã được đưa. Câu nói vì sao của từng mã đã in ra stdout.
var errNoCodeAccepted = errors.New("chưa gỡ Agent: không mã nào được nhận")

// runUninstallCommand là lệnh con uninstall: kiểm mã gỡ rồi gỡ Agent, hoặc gỡ tiếp lần gỡ dở mà không hỏi mã.
//
// Mã đọc từ EDR_AGENT_SIM_UNINSTALL_CODE (một mã), hoặc từ stdin, mỗi dòng một mã, tới khi có mã được nhận. Không nhận mã
// qua tham số dòng lệnh: mọi người trên Máy đọc được danh sách tiến trình. Mỗi lần chạy lệnh tính là một lần Agent khởi
// động, nên chạy lại lúc đang khoá thì khoá lại đủ 15 phút; muốn chờ hết khoá thì giữ lệnh đang đọc stdin.
//
// Mỗi mã bị từ chối in một câu cho người ở Máy. Trả nil khi đã gỡ xong; errNoCode, errNoCodeAccepted, lỗi khi đóng vai
// Agent bản cũ, hoặc lỗi của Uninstaller. Không lỗi nào chứa mã.
func runUninstallCommand(ctx context.Context, env cliEnv) error {
	if env.sim.uninstallCodeVersion() == 0 {
		return errors.New("đang đóng vai Agent chưa biết kiểm mã gỡ: EDR_AGENT_SIM_SUPPORTS_UNINSTALL_CODE và EDR_AGENT_SIM_SUPPORTS_UNINSTALL_SECRET phải là true")
	}
	u, err := NewUninstaller(ctx, env.sim, env.st)
	if err != nil {
		return err
	}
	u.Zone = env.cfg.Timezone.location()
	if uninstalling, err := isUninstalling(ctx, env.st.db); err != nil {
		return err
	} else if uninstalling {
		return finishUninstall(ctx, env, u)
	}
	refusal := errNoCode
	for typed, err := range typedCodes(ctx, env) {
		if err != nil {
			return err
		}
		err = u.Authorize(ctx, typed)
		var refused *CodeRefusedError
		if errors.As(err, &refused) {
			if _, err := fmt.Fprintln(env.stdout, refused.Message); err != nil {
				return err
			}
			refusal = errNoCodeAccepted
			continue
		}
		if err != nil {
			return err
		}
		return finishUninstall(ctx, env, u)
	}
	return refusal
}

// typedCodes duyệt các mã người ở Máy đưa vào. Dừng khi hết stdin; lỗi đọc stdin hay ctx bị huỷ là phần tử cuối.
func typedCodes(ctx context.Context, env cliEnv) func(yield func(string, error) bool) {
	return func(yield func(string, error) bool) {
		if env.cfg.UninstallCode != "" {
			yield(env.cfg.UninstallCode, nil)
			return
		}
		lines, failed := make(chan string), make(chan error, 1)
		done := make(chan struct{})
		defer close(done)
		// Đọc trên goroutine riêng: lần đọc bàn phím không huỷ được, mà Ctrl+C phải dừng được lệnh. Goroutine thoát ở dòng
		// kế tiếp hoặc khi hết stdin; lệnh thoát trước thì nó mất theo tiến trình.
		go func() {
			defer close(lines)
			scanner := bufio.NewScanner(env.stdin)
			for scanner.Scan() {
				select {
				case lines <- scanner.Text():
				case <-done:
					return
				}
			}
			failed <- scanner.Err()
		}()
		for {
			select {
			case <-ctx.Done():
				yield("", ctx.Err())
				return
			case line, open := <-lines:
				if !open {
					if err := <-failed; err != nil {
						yield("", fmt.Errorf("đọc mã gỡ từ stdin: %w", err))
					}
					return
				}
				if !yield(line, nil) {
					return
				}
			}
		}
	}
}

// finishUninstall chạy Uninstaller.Remove rồi in một dòng kết quả cho script. Trả lỗi của Remove hoặc lỗi in.
func finishUninstall(ctx context.Context, env cliEnv, u *Uninstaller) error {
	report, err := u.Remove(ctx)
	if err != nil {
		return fmt.Errorf("gỡ Agent: %w", err)
	}
	_, err = fmt.Fprintf(env.stdout, "uninstalled agent_id=%s report=%s\n", report.AgentID, report.Outcome)
	return err
}

// removeLeftovers xử lý lệnh uninstall trên Máy không còn tệp trạng thái ở path: lần gỡ trước có thể chết khi mới xoá tệp
// chính, nên xoá nốt hai tệp cạnh nó. Kiểm trước khi mở State, vì mở là tạo lại tệp.
//
// Trả true khi Máy không có Agent nào; lỗi khi không xem hoặc không xoá được tệp.
func removeLeftovers(path string) (bool, error) {
	_, err := os.Stat(path)
	if err == nil {
		return false, nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return false, fmt.Errorf("xem tệp trạng thái: %w", err)
	}
	return true, RemoveState(path)
}

// runReenrollCommand là lệnh con reenroll: đăng ký một bản cài mới bằng token trên Máy đã có Agent (Reenroll). Trả lỗi của
// Reenroll hay in không được.
func runReenrollCommand(ctx context.Context, env cliEnv) error {
	id, err := Reenroll(ctx, env.sim, env.st)
	if err != nil {
		return err
	}
	return printEnrolled(env.stdout, id)
}

// printEnrolled in dòng kết quả của một lần đăng ký mới. Trả lỗi in.
func printEnrolled(w io.Writer, id Identity) error {
	_, err := fmt.Fprintf(w, "enrolled agent_id=%s\n", id.AgentID)
	return err
}

// InstallState là tình trạng bản cài trên Máy, đọc từ đĩa mà không nối Gateway. Không có khoá, bí mật hay mã nào.
type InstallState struct {
	// State: none (chưa cài), enrolling (chưa có chứng chỉ), active, unenrolled, cert_revoked hoặc uninstalling.
	State          string  `json:"state"`
	AgentID        string  `json:"agent_id"`        // Bản cài hiện tại; rỗng khi chưa đăng ký xong.
	InstallID      string  `json:"install_id"`      // Đổi sau mỗi lần đăng ký lại.
	HasKey         bool    `json:"has_key"`         // Còn khoá riêng; false sau khi dọn.
	HasCertificate bool    `json:"has_certificate"` // Còn chứng chỉ.
	Reenrolling    bool    `json:"reenrolling"`     // Có một bản cài mới đang xin đăng ký.
	SecretVersions []int64 `json:"secret_versions"` // Các bí mật mã gỡ đang giữ của bản cài hiện tại, tăng dần.
	OldSecrets     int     `json:"old_secrets"`     // Số bí mật còn giữ của bản cài trước.
	CodeFailures   int     `json:"code_failures"`   // Số lần gõ sai mã liên tiếp; 5 là đang khoá.
	QueuedRecords  int     `json:"queued_records"`  // Số bản ghi chờ gửi, mọi luồng.
	Quarantined    int     `json:"quarantined"`     // Số mục trong sổ cách ly.
}

// InstallState đọc tình trạng bản cài, cho lab và bài thử so với server. Trả lỗi khi đọc tệp lỗi.
func (s *State) InstallState(ctx context.Context) (InstallState, error) {
	current, installed, err := s.loadIdentity(ctx, currentInstall)
	if err != nil {
		return InstallState{}, err
	}
	out := InstallState{
		State: "active", AgentID: current.agentID, InstallID: current.installID,
		HasKey: current.privateKey != nil, HasCertificate: current.certificate != nil,
	}
	uninstalling, err := isUninstalling(ctx, s.db)
	if err != nil {
		return InstallState{}, err
	}
	switch {
	case uninstalling:
		out.State = "uninstalling"
	case !installed:
		out.State = "none"
	case current.ended == uplinkv1.CloseReason_CLOSE_REASON_UNENROLLED:
		out.State = "unenrolled"
	case current.ended == uplinkv1.CloseReason_CLOSE_REASON_CERT_REVOKED:
		out.State = "cert_revoked"
	case current.agentID == "":
		out.State = "enrolling"
	}
	held, err := heldVersions(ctx, s.db, current.agentID)
	if err != nil {
		return InstallState{}, err
	}
	out.SecretVersions = append([]int64{}, held...) // Không nil, để in ra [] thay vì null.
	if err := s.db.QueryRowContext(ctx, `
		SELECT EXISTS (SELECT 1 FROM identity WHERE id = ?), (SELECT count(*) FROM uninstall_secret WHERE agent_id <> ?),
		       (SELECT failures FROM uninstall_attempt WHERE id = 1), (SELECT count(*) FROM queue_record), (SELECT count(*) FROM quarantine_item)`,
		nextInstall, current.agentID).Scan(&out.Reenrolling, &out.OldSecrets, &out.CodeFailures, &out.QueuedRecords, &out.Quarantined); err != nil {
		return InstallState{}, fmt.Errorf("đọc tình trạng bản cài: %w", err)
	}
	return out, nil
}

// runInstallStateCommand là lệnh con install-state: in InstallState thành một dòng JSON. Trả lỗi khi đọc tệp trạng thái
// lỗi hay in không được.
func runInstallStateCommand(ctx context.Context, env cliEnv) error {
	state, err := env.st.InstallState(ctx)
	if err != nil {
		return err
	}
	return printJSON(env.stdout, state)
}
