package agentmanagement

import (
	"context"
	"crypto/x509"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/caarlos0/env/v11"
	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
)

// commandGroups là các nhóm lệnh con của Agent Management (từ đầu của
// os.Args[1:]); Command rẽ nhánh theo nhóm rồi theo lệnh. Thêm nhóm mới thì
// thêm vào đây, vào Command và vào chuỗi hướng dẫn bên dưới.
var commandGroups = []string{"ca", "group", "token", "cert", "migrate", "uninstall-key", "receive-cursor", "receive-hold", "command"}

// IsCommand báo args (os.Args[1:]) có phải lệnh con của Agent Management
// không, để hàm main chọn chạy lệnh con thay cho service.
//
// Tham số:
//   - args: os.Args[1:].
//
// Trả true khi từ đầu là một nhóm trong commandGroups.
func IsCommand(args []string) bool {
	return len(args) > 0 && slices.Contains(commandGroups, args[0])
}

// Command chạy một lệnh con vận hành của Agent Management theo 06.11:
//
//	ca init               tạo CA trong EDR_AGENT_MANAGEMENT_CA_DIR nếu chưa có;
//	                      --public-out chép chứng chỉ CA (công khai) ra nơi khác.
//	ca issue-gateway-cert cấp chứng chỉ server cho Agent Gateway vào --out-dir.
//	ca provision-internal tạo Internal CA và cấp hoặc thay chứng chỉ dịch vụ theo ADR 0008.
//	group create          chuẩn bị nhóm Máy của lab; chạy lại giữ nhóm đã có.
//	token create          tạo token đăng ký, in token ra stdout.
//	cert revoke           thu hồi chứng chỉ agent theo --agent-id hoặc --serial,
//	                      in số sê-ri và thứ tự thu hồi.
//	migrate               đổi lược đồ bằng role migration trước khi phục vụ.
//	uninstall-key init    tạo khoá mã gỡ riêng khi chuẩn bị volume lab.
//	receive-cursor import chép mốc Phase 1 từ stdin (tài liệu của
//	                      "edr-agent-gateway receive-cursor export") khi nâng
//	                      cấp lên Phase 2 (Q14); chạy bằng role migration.
//	receive-hold restore  lập phạm vi chặn sau khi restore PostgreSQL, khi các
//	                      dịch vụ còn dừng (06.1 Q50); role agent_management_restore.
//	receive-hold reconcile
//	                      đối soát và thu hẹp phạm vi chặn; --agent giới hạn Agent.
//	command restored keep|cancel
//	                      giữ hay huỷ lệnh đang chờ sau khi restore PostgreSQL,
//	                      khi các dịch vụ còn dừng (LLD 9.3 mục 10.3).
//
// Tham số:
//   - ctx:    huỷ khi nhận tín hiệu dừng.
//   - args:   os.Args[1:], ví dụ ["token", "create", "--group", "lab"].
//   - stdout: nơi in kết quả (token); log và lỗi ra stderr.
//
// Trả lỗi khi lệnh, cờ hay biến môi trường sai, hoặc lệnh thất bại.
func Command(ctx context.Context, args []string, stdout io.Writer) error {
	if len(args) == 1 && args[0] == "migrate" {
		return postgres.RunMigrationCommand(ctx, "EDR_AGENT_MANAGEMENT_DATABASE_URL", Migrate)
	}
	if len(args) < 2 {
		return errors.New("dùng: edr-agent-management migrate | ca init | ca issue-gateway-cert | group create | token create | cert revoke | receive-cursor import | receive-hold restore | receive-hold reconcile | command restored")
	}
	if args[0] == "receive-hold" {
		return receiveHoldCommand(ctx, args[1:], stdout)
	}
	switch args[0] + " " + args[1] {
	case "uninstall-key init":
		if len(args) != 2 {
			return errors.New("dùng: edr-agent-management uninstall-key init")
		}
		version := os.Getenv("EDR_AGENT_MANAGEMENT_UNINSTALL_KEY_VERSION")
		if version == "" {
			version = "v1"
		}
		return initUninstallKey(os.Getenv("EDR_AGENT_MANAGEMENT_UNINSTALL_KEY_DIR"), version)
	case "ca init":
		return caInitCommand(args[2:], stdout)
	case "ca issue-gateway-cert":
		return issueGatewayCertCommand(args[2:], stdout)
	case "ca provision-internal":
		return provisionInternalCACommand(args[2:], stdout)
	case "group create":
		return groupCreateCommand(ctx, args[2:], stdout)
	case "token create":
		return tokenCreateCommand(ctx, args[2:], stdout)
	case "cert revoke":
		return certRevokeCommand(ctx, args[2:], stdout)
	case "receive-cursor import":
		if len(args) != 2 {
			return errors.New("dùng: edr-agent-management receive-cursor import < tài-liệu.json")
		}
		// Tài liệu đi qua stdin để người vận hành nối thẳng hai lệnh hoặc
		// đọc từ tệp, không cần mount chung thư mục giữa hai container.
		return importCommand(ctx, os.Stdin, stdout)
	case "command restored":
		return commandRestoredCommand(ctx, args[2:], stdout)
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

// cliActorID lấy UID hiệu dụng của tiến trình do hệ điều hành xác định,
// gắn tiền tố để kiểm toán phân biệt với UUID người dùng Web Console.
func cliActorID() string {
	return "cli:" + strconv.Itoa(os.Geteuid())
}

// groupCreateCommand chuẩn bị nhóm trước khi cấp token qua CLI. args chứa
// cờ --name, stdout in ID nhóm. Trả lỗi cờ, cấu hình (gồm EDR_AGENT_MANAGEMENT_UPGRADE_JITTER) hoặc giao
// dịch/kiểm toán.
func groupCreateCommand(ctx context.Context, args []string, stdout io.Writer) error {
	fl := flag.NewFlagSet("group create", flag.ContinueOnError)
	name := fl.String("name", "lab", "tên nhóm Máy")
	if err := fl.Parse(args); err != nil {
		return err
	}
	if fl.NArg() != 0 {
		return adminInvalid()
	}
	// Tạo nhóm ghi lại cây, nên lệnh phải dùng đúng khoảng chờ mà service đang dùng; giá trị khác sẽ đổi nội dung phiên
	// bản đích của mọi nhóm.
	upgrade, err := env.ParseAs[UpgradeConfig]()
	if err != nil {
		return fmt.Errorf("đọc cấu hình nâng cấp: %w", err)
	}
	if err := upgrade.check(); err != nil {
		return err
	}
	db, err := postgres.OpenFromEnv(ctx, "EDR_AGENT_MANAGEMENT_DATABASE_URL")
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	s := administrationService{db: db, gate: newTreeGate(), audit: audit.New(mtls.AgentManagement, slog.Default(), prometheus.NewRegistry()), jitter: upgrade.UpgradeJitter}
	group, err := s.createGroup(ctx, *name, rootGroupID, operatorEvent(cliActorID()), true)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(stdout, group.GetGroupId())
	return err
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
	if fl.NArg() != 0 {
		return adminInvalid()
	}
	db, err := postgres.OpenFromEnv(ctx, "EDR_AGENT_MANAGEMENT_DATABASE_URL")
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	token, err := CreateToken(ctx, db, TokenSpec{Group: strings.TrimSpace(*group), MaxUses: *maxUses, TTL: *ttl, CreatedBy: cliActorID()})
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
// Lệnh bị huỷ theo mà không ghi được kiểm toán thì in mã các lệnh đó ra stderr.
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
	db, err := postgres.OpenFromEnv(ctx, "EDR_AGENT_MANAGEMENT_DATABASE_URL")
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	spec.RequestedBy = cliActorID()
	revocation, err := RevokeCertificates(ctx, db, spec)
	if err != nil {
		return err
	}
	revoked := revocation.Certificates
	if ids := revocation.UnauditedCommands; len(ids) > 0 {
		// stderr, để script đọc stdout không gặp dòng lạ. Không in được cảnh báo thì vẫn phải
		// in kết quả thu hồi, nên bỏ qua lỗi.
		_, _ = fmt.Fprintf(os.Stderr, "đã thu hồi và huỷ các lệnh %v, nhưng không ghi được kiểm toán của chúng\n", ids)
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
