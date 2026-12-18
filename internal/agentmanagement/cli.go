package agentmanagement

import (
	"context"
	"crypto/x509"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
)

// IsCommand báo args (os.Args[1:]) có phải lệnh con của Agent Management
// không, để hàm main chọn chạy lệnh con thay cho service.
func IsCommand(args []string) bool {
	return len(args) > 0 && (args[0] == "ca" || args[0] == "token" || args[0] == "cert")
}

// Command chạy một lệnh con vận hành của Agent Management. Phase 0 chưa có
// console, nên CA và token đăng ký được tạo bằng lệnh con (06.11 việc mở 6):
//
//	ca init               tạo CA trong EDR_AGENT_MANAGEMENT_CA_DIR nếu chưa có;
//	                      --public-out chép chứng chỉ CA (công khai) ra nơi khác.
//	ca issue-gateway-cert cấp chứng chỉ server cho Agent Gateway vào --out-dir.
//	token create          tạo token đăng ký, in token ra stdout.
//	cert revoke           thu hồi chứng chỉ agent theo --agent-id hoặc --serial,
//	                      in số sê-ri và thứ tự thu hồi.
//
// Tham số:
//   - ctx:    huỷ khi nhận tín hiệu dừng.
//   - args:   os.Args[1:], ví dụ ["token", "create", "--group", "lab"].
//   - stdout: nơi in kết quả (token); log và lỗi ra stderr.
//
// Trả lỗi khi lệnh, cờ hay biến môi trường sai, hoặc lệnh thất bại.
func Command(ctx context.Context, args []string, stdout io.Writer) error {
	if len(args) < 2 {
		return errors.New("dùng: edr-agent-management ca init | ca issue-gateway-cert | token create | cert revoke")
	}
	switch args[0] + " " + args[1] {
	case "ca init":
		return caInitCommand(args[2:], stdout)
	case "ca issue-gateway-cert":
		return issueGatewayCertCommand(args[2:], stdout)
	case "token create":
		return tokenCreateCommand(ctx, args[2:], stdout)
	case "cert revoke":
		return certRevokeCommand(ctx, args[2:], stdout)
	default:
		return fmt.Errorf("không có lệnh con %q", args[0]+" "+args[1])
	}
}

// caInitCommand: "ca init [--public-out FILE]". Tạo CA nếu chưa có (chạy lại
// vô hại), rồi chép chứng chỉ CA ra --public-out để phát cho Gateway và agent.
//
// Tham số:
//   - args:   cờ của lệnh con (phần sau "ca init" trên dòng lệnh).
//   - stdout: nơi in kết quả cho người vận hành hoặc script.
//
// Trả lỗi khi cờ sai, thiếu EDR_AGENT_MANAGEMENT_CA_DIR, hoặc không tạo, mở hay chép được CA.
func caInitCommand(args []string, stdout io.Writer) error {
	fl := flag.NewFlagSet("ca init", flag.ContinueOnError)
	publicOut := fl.String("public-out", "", "chép chứng chỉ CA (công khai) ra tệp này, ví dụ volume Gateway và agent đọc")
	if err := fl.Parse(args); err != nil {
		return err
	}
	dir, err := caDirFromEnv()
	if err != nil {
		return err
	}
	ca, err := InitCA(dir, time.Now())
	if err != nil {
		return err
	}
	if *publicOut != "" {
		if err := writeFileAtomic(*publicOut, ca.CertPEM(), 0o644); err != nil {
			return err
		}
	}
	_, err = fmt.Fprintf(stdout, "CA sẵn sàng trong %s (hết hạn %s)\n", dir, ca.cert.NotAfter.Format(time.DateOnly))
	return err
}

// issueGatewayCertCommand: "ca issue-gateway-cert --out-dir DIR --dns a,b
// [--ip x] [--validity 8760h] [--force]". Ghi tls.crt và tls.key vào --out-dir.
// Chứng chỉ có sẵn còn hạn trên 30 ngày, do CA này ký, thì giữ nguyên, để
// dựng lại lab không đổi chứng chỉ vô cớ.
//
// Tham số:
//   - args:   cờ của lệnh con (phần sau "ca issue-gateway-cert" trên dòng lệnh).
//   - stdout: nơi in kết quả cho người vận hành hoặc script.
//
// Trả lỗi khi cờ sai, thiếu EDR_AGENT_MANAGEMENT_CA_DIR, hoặc không mở được CA, không cấp hay ghi được chứng chỉ.
func issueGatewayCertCommand(args []string, stdout io.Writer) error {
	fl := flag.NewFlagSet("ca issue-gateway-cert", flag.ContinueOnError)
	outDir := fl.String("out-dir", "", "thư mục ghi tls.crt, tls.key của Gateway (bắt buộc)")
	dnsList := fl.String("dns", "", "tên DNS của Gateway, cách nhau bằng dấu phẩy, ví dụ agent-gateway,localhost")
	ipList := fl.String("ip", "", "IP của Gateway, cách nhau bằng dấu phẩy")
	// 1 năm: đề xuất của 06.11 (việc mở 13).
	validity := fl.Duration("validity", 365*24*time.Hour, "hạn chứng chỉ Gateway")
	force := fl.Bool("force", false, "cấp lại kể cả khi chứng chỉ có sẵn còn hạn")
	if err := fl.Parse(args); err != nil {
		return err
	}
	if *outDir == "" {
		return errors.New("thiếu --out-dir")
	}
	dns := splitList(*dnsList)
	var ips []net.IP
	for _, s := range splitList(*ipList) {
		ip := net.ParseIP(s)
		if ip == nil {
			return fmt.Errorf("--ip %q không phải IP", s)
		}
		ips = append(ips, ip)
	}
	dir, err := caDirFromEnv()
	if err != nil {
		return err
	}
	ca, err := LoadCA(dir)
	if err != nil {
		return err
	}
	certPath := filepath.Join(*outDir, "tls.crt")
	keyPath := filepath.Join(*outDir, "tls.key")
	if !*force && gatewayCertStillGood(ca, certPath) {
		_, err := fmt.Fprintf(stdout, "giữ nguyên chứng chỉ Gateway %s\n", certPath)
		return err
	}
	certPEM, keyPEM, err := ca.IssueServerCert(dns, ips, *validity)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(*outDir, 0o700); err != nil {
		return fmt.Errorf("tạo %s: %w", *outDir, err)
	}
	// Khoá trước, chứng chỉ sau: lần chạy sau thấy chứng chỉ mới là đã có đủ cặp.
	if err := writeFileAtomic(keyPath, keyPEM, 0o600); err != nil {
		return err
	}
	if err := writeFileAtomic(certPath, certPEM, 0o644); err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "đã cấp chứng chỉ Gateway %s\n", certPath)
	return err
}

// gatewayCertStillGood báo chứng chỉ ở path còn dùng được: đọc được, do ca
// ký cho serverAuth, còn hạn trên 30 ngày. Lỗi nào cũng coi là "không", để
// lệnh cấp lại.
//
// Tham số:
//   - ca:   CA đang dùng; chứng chỉ do CA khác ký (CA đã bị tạo lại) thì cấp lại.
//   - path: tệp tls.crt có sẵn trong --out-dir.
func gatewayCertStillGood(ca *CA, path string) bool {
	der, err := readPEM(path, "CERTIFICATE")
	if err != nil {
		return false
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return false
	}
	roots := x509.NewCertPool()
	roots.AddCert(ca.cert)
	_, err = cert.Verify(x509.VerifyOptions{
		Roots:       roots,
		CurrentTime: time.Now().Add(30 * 24 * time.Hour),
		KeyUsages:   []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	})
	return err == nil
}

// tokenCreateCommand: "token create --group NAME --max-uses N --ttl D". In
// token nguyên văn ra stdout, một dòng, để script đọc được; token không ghi
// vào log.
//
// Tham số:
//   - ctx:    huỷ khi nhận tín hiệu dừng.
//   - args:   cờ của lệnh con (phần sau "token create").
//   - stdout: nơi in token.
//
// Trả lỗi khi cờ sai, thiếu EDR_AGENT_MANAGEMENT_DATABASE_URL, hoặc database lỗi.
func tokenCreateCommand(ctx context.Context, args []string, stdout io.Writer) error {
	fl := flag.NewFlagSet("token create", flag.ContinueOnError)
	group := fl.String("group", "lab", "nhóm máy agent vào khi đăng ký")
	maxUses := fl.Int("max-uses", 1, "số lần đăng ký tối đa")
	ttl := fl.Duration("ttl", 24*time.Hour, "thời gian token còn dùng được")
	if err := fl.Parse(args); err != nil {
		return err
	}
	db, err := openDatabaseFromEnv(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	token, err := CreateToken(ctx, db, TokenSpec{Group: *group, MaxUses: *maxUses, TTL: *ttl, CreatedBy: "cli"})
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(stdout, token)
	return err
}

// certRevokeCommand là lệnh "cert revoke": thu hồi chứng chỉ agent (vai
// Admin; Phase 0 chưa có console). Gateway thấy thu hồi trong một chu kỳ hỏi
// danh sách (EDR_AGENT_GATEWAY_REVOCATION_POLL_INTERVAL).
//
// Tham số:
//   - ctx:    huỷ khi nhận tín hiệu dừng.
//   - args:   cờ --agent-id hoặc --serial (đúng một).
//   - stdout: mỗi chứng chỉ vừa thu hồi một dòng
//     "revoked serial=… agent_id=… revocation_seq=…"; đã thu hồi từ trước thì
//     một dòng "already revoked".
//
// Trả lỗi khi cờ sai, thiếu EDR_AGENT_MANAGEMENT_DATABASE_URL, không có
// chứng chỉ nào khớp, hay database lỗi.
func certRevokeCommand(ctx context.Context, args []string, stdout io.Writer) error {
	fl := flag.NewFlagSet("cert revoke", flag.ContinueOnError)
	agentID := fl.String("agent-id", "", "thu hồi chứng chỉ còn hiệu lực của agent này")
	serial := fl.String("serial", "", "thu hồi chứng chỉ có số sê-ri này (hex thường)")
	if err := fl.Parse(args); err != nil {
		return err
	}
	var spec RevokeSpec
	if *agentID != "" {
		id, err := uuid.Parse(*agentID)
		if err != nil {
			return fmt.Errorf("--agent-id %q không phải UUID", *agentID)
		}
		spec.AgentID = id
	}
	spec.SerialHex = *serial
	db, err := openDatabaseFromEnv(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	revoked, err := RevokeCertificates(ctx, db, spec)
	if err != nil {
		return err
	}
	if len(revoked) == 0 {
		_, err = fmt.Fprintln(stdout, "already revoked")
		return err
	}
	for _, r := range revoked {
		if _, err := fmt.Fprintf(stdout, "revoked serial=%s agent_id=%s revocation_seq=%d\n", r.SerialHex, r.AgentID, r.RevocationSeq); err != nil {
			return err
		}
	}
	return nil
}

// openDatabaseFromEnv mở database của Agent Management cho lệnh con, theo
// EDR_AGENT_MANAGEMENT_DATABASE_URL (cùng biến service dùng), và chạy
// migration (không làm gì nếu đã chạy) để lệnh dùng được cả khi service chưa
// khởi động lần nào.
//
// Tham số:
//   - ctx: huỷ khi nhận tín hiệu dừng.
//
// Trả database đã mở, phía gọi Close; lỗi khi thiếu biến, không kết nối
// được hay migration lỗi.
func openDatabaseFromEnv(ctx context.Context) (*sql.DB, error) {
	dsn := os.Getenv("EDR_AGENT_MANAGEMENT_DATABASE_URL")
	if dsn == "" {
		return nil, errors.New("thiếu biến môi trường EDR_AGENT_MANAGEMENT_DATABASE_URL")
	}
	db, err := postgres.Open(ctx, dsn)
	if err != nil {
		return nil, err
	}
	if err := Migrate(ctx, db); err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil
}

// caDirFromEnv đọc EDR_AGENT_MANAGEMENT_CA_DIR, cùng biến service dùng, để
// lệnh con và service không trỏ nhầm hai thư mục khác nhau.
//
// Trả lỗi khi biến chưa đặt.
func caDirFromEnv() (string, error) {
	dir := os.Getenv("EDR_AGENT_MANAGEMENT_CA_DIR")
	if dir == "" {
		return "", errors.New("thiếu biến môi trường EDR_AGENT_MANAGEMENT_CA_DIR")
	}
	return dir, nil
}

// splitList tách giá trị cờ dạng danh sách, "a, b,,c" thành ["a" "b" "c"].
//
// Tham số:
//   - s: giá trị cờ --dns hoặc --ip; rỗng thì trả danh sách rỗng.
func splitList(s string) []string {
	var out []string
	for part := range strings.SplitSeq(s, ",") {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}
