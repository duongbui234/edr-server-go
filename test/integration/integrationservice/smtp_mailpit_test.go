package integrationservice_test

// Máy chủ thư giả của lab là Mailpit (06.22 mục 28). Bài này chạy đúng image đó với đúng các cờ của Compose
// và đẩy thư thử qua nó, để chắc nó thật sự bắt STARTTLS, bắt đăng nhập và cho đọc thư qua API trước khi lab
// dựa vào nó (06.22 mục 31, việc mở 4).

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/textproto"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	dockercontainer "github.com/moby/moby/api/types/container"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"

	integrationv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/integrationservice/v1"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	contract "github.com/duongbui234/edr-server-go/internal/contract/integrationservicecontract"
	"github.com/duongbui234/edr-server-go/internal/integrationservice"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/outbound/tlstest"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

// mailpitImage phải trùng image của dịch vụ máy chủ thư trong deploy/compose/compose.yaml.
const mailpitImage = "axllent/mailpit:v1.35.1@sha256:1f1a10999bb1ff72519f4d2693b1e08d878dd90f3beeb6abb5ecf1889f960721"

// mailpit là một máy chủ thư thật đang chạy.
type mailpit struct {
	ca   *tlstest.CA // CA ký chứng chỉ của nó; Administrator nạp CA này.
	port uint32      // Cổng SMTP trên máy chạy test.
	api  string      // Gốc URL của API đọc thư.
}

// startMailpit chạy Mailpit với chế độ TLS mode ("--smtp-require-starttls" hay "--smtp-require-tls"), đòi đăng
// nhập bằng smtpUser và smtpPassword, khoá lại như dịch vụ trong Compose: gốc chỉ đọc, chỉ /tmp ghi được,
// không capability nào, chứng chỉ và tài khoản gắn từng tệp. Container tự xoá khi test xong.
func startMailpit(t *testing.T, mode string) *mailpit {
	t.Helper()
	ca := tlstest.NewCA(t, "Lab Mail CA")
	leaf := ca.Issue(t, "mail.lab", []string{"localhost"}) // Test nối qua cổng ánh xạ trên localhost.
	dir := t.TempDir()
	var binds []string
	for name, content := range map[string][]byte{
		"server.crt": leaf.CertPEM, "server.key": leaf.KeyPEM, "auth": []byte(smtpUser + ":" + smtpPassword + "\n"),
	} {
		path := filepath.Join(dir, name)
		require.NoError(t, os.WriteFile(path, content, 0o444)) // 0444: như chmod của scripts/lab-env.sh.
		require.NoError(t, os.Chmod(path, 0o444))              // umask của máy chạy test không được bớt quyền đọc.
		binds = append(binds, path+":/etc/mail-tls/"+name+":ro")
	}
	container, err := testcontainers.Run(t.Context(), mailpitImage,
		testcontainers.WithCmd("--smtp=[::]:587", "--smtp-tls-cert=/etc/mail-tls/server.crt",
			"--smtp-tls-key=/etc/mail-tls/server.key", "--smtp-auth-file=/etc/mail-tls/auth", "--disable-version-check", mode),
		testcontainers.WithHostConfigModifier(func(host *dockercontainer.HostConfig) {
			host.Binds = binds
			host.ReadonlyRootfs = true
			host.Tmpfs = map[string]string{"/tmp": ""} // Mailpit giữ cơ sở dữ liệu thư tạm ở đây.
			host.CapDrop = []string{"ALL"}
			host.SecurityOpt = []string{"no-new-privileges:true"}
		}),
		testcontainers.WithExposedPorts("587/tcp", "8025/tcp"),
		testcontainers.WithWaitStrategy(wait.ForHTTP("/readyz").WithPort("8025/tcp"), wait.ForListeningPort("587/tcp")),
	)
	testcontainers.CleanupContainer(t, container)
	require.NoError(t, err)
	exit, _, err := container.Exec(t.Context(), []string{"/mailpit", "readyz"}) // Lệnh healthcheck của Compose.
	require.NoError(t, err)
	require.Zero(t, exit)
	smtpPort, err := container.MappedPort(t.Context(), "587/tcp")
	require.NoError(t, err)
	apiPort, err := container.MappedPort(t.Context(), "8025/tcp")
	require.NoError(t, err)
	return &mailpit{ca: ca, port: uint32(smtpPort.Num()), api: "http://" + net.JoinHostPort("localhost", apiPort.Port())}
}

// read đọc một tài liệu JSON của API Mailpit vào out.
func (m *mailpit) read(t *testing.T, path string, out any) {
	t.Helper()
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, m.api+path, nil)
	require.NoError(t, err)
	response, err := http.DefaultClient.Do(request)
	require.NoError(t, err)
	defer func() { _ = response.Body.Close() }() // Chỉ đọc; lỗi đóng không đổi kết quả.
	body, err := io.ReadAll(response.Body)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, response.StatusCode, string(body))
	require.NoError(t, json.Unmarshal(body, out))
}

// mailpitService là Integration Service trỏ vào một Mailpit.
func mailpitService(t *testing.T, m *mailpit, mode integrationv1.SmtpTlsMode) (integrationv1.EmailAdminServiceClient, *integrationv1.SaveSmtpConfigRequest) {
	t.Helper()
	conn := newLab(t).conn(t, mtls.APIGateway, func(o *integrationservice.ServerOptions) { o.ConsoleOrigin = consoleOrigin })
	ca := string(m.ca.PEM)
	return integrationv1.NewEmailAdminServiceClient(conn), &integrationv1.SaveSmtpConfigRequest{
		Actor: actor(auth.RoleAdministrator), Host: "localhost", Port: m.port, TlsMode: mode, CaPem: &ca,
		Username: smtpUser, Password: []byte(smtpPassword), FromAddress: "edr-server@corp.test",
	}
}

// Compose và bài này phải cùng một image, nếu không bài này chứng minh cho một máy chủ khác.
func TestLabMailServerImageMatchesCompose(t *testing.T) {
	t.Parallel()
	compose, err := os.ReadFile("../../../deploy/compose/compose.yaml")
	require.NoError(t, err)
	require.Contains(t, string(compose), "image: "+mailpitImage)
}

// Chế độ STARTTLS bắt buộc: thư thử tới được hộp thư và đọc lại được qua API; sai mật khẩu bị từ chối; không
// STARTTLS thì máy chủ không nhận đăng nhập lẫn thư.
func TestLabMailServerRequiresSTARTTLSAndAuth(t *testing.T) {
	t.Parallel()
	m := startMailpit(t, "--smtp-require-starttls")
	email, request := mailpitService(t, m, integrationv1.SmtpTlsMode_SMTP_TLS_MODE_STARTTLS)
	saved, err := email.SaveSmtpConfig(t.Context(), request)
	require.NoError(t, err)

	out, err := email.TestSmtp(t.Context(), &integrationv1.TestSmtpRequest{Actor: actor(auth.RoleAdministrator), Recipient: "truc@corp.test"})
	require.NoError(t, err)
	require.Empty(t, out.GetErrorCode())
	require.True(t, out.GetAccepted())
	var list struct {
		Messages []struct {
			ID      string
			Subject string
			To      []struct{ Address string }
			From    struct{ Address string }
		} `json:"messages"`
	}
	m.read(t, "/api/v1/messages", &list)
	require.Len(t, list.Messages, 1)
	require.Equal(t, "truc@corp.test", list.Messages[0].To[0].Address)
	require.Equal(t, "edr-server@corp.test", list.Messages[0].From.Address)
	var message struct{ Text string }
	m.read(t, "/api/v1/message/"+list.Messages[0].ID, &message)
	require.Contains(t, message.Text, out.GetCode())

	// Không STARTTLS: cả AUTH lẫn MAIL đều bị trả 5xx, nên một máy khách đi tắt không gửi được gì.
	var dialer net.Dialer
	raw, err := dialer.DialContext(t.Context(), "tcp", net.JoinHostPort("localhost", strconv.Itoa(int(m.port))))
	require.NoError(t, err)
	plain := textproto.NewConn(raw)
	defer func() { _ = plain.Close() }()
	_, _, err = plain.ReadResponse(220)
	require.NoError(t, err)
	require.NoError(t, plain.PrintfLine("EHLO test.invalid"))
	_, extensions, err := plain.ReadResponse(250)
	require.NoError(t, err)
	require.Contains(t, extensions, "STARTTLS")
	for _, command := range []string{"AUTH PLAIN AHVzZXIAcGFzcw==", "MAIL FROM:<a@corp.test>"} {
		require.NoError(t, plain.PrintfLine("%s", command))
		code, _, err := plain.ReadResponse(0)
		require.NoError(t, err)
		require.GreaterOrEqual(t, code, 500, strings.Fields(command)[0])
	}

	// Sai mật khẩu.
	request.Version, request.Password = saved.GetVersion(), []byte("sai-mat-khau")
	_, err = email.SaveSmtpConfig(t.Context(), request)
	require.NoError(t, err)
	out, err = email.TestSmtp(t.Context(), &integrationv1.TestSmtpRequest{Actor: actor(auth.RoleAdministrator), Recipient: "truc@corp.test"})
	require.NoError(t, err)
	require.Equal(t, contract.CodeAuthFailed, out.GetErrorCode())
}

// Chế độ TLS ngay: thư thử tới được hộp thư.
func TestLabMailServerAcceptsImplicitTLS(t *testing.T) {
	t.Parallel()
	m := startMailpit(t, "--smtp-require-tls")
	email, request := mailpitService(t, m, integrationv1.SmtpTlsMode_SMTP_TLS_MODE_IMPLICIT)
	_, err := email.SaveSmtpConfig(t.Context(), request)
	require.NoError(t, err)
	out, err := email.TestSmtp(t.Context(), &integrationv1.TestSmtpRequest{Actor: actor(auth.RoleAdministrator), Recipient: "truc@corp.test"})
	require.NoError(t, err)
	require.Empty(t, out.GetErrorCode())
	require.True(t, out.GetAccepted())
	var list struct {
		Total int `json:"total"`
	}
	m.read(t, "/api/v1/messages", &list)
	require.Equal(t, 1, list.Total)
}
