package siem_test

import (
	"crypto/tls"
	"net/netip"
	"regexp"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	contract "github.com/duongbui234/edr-server-go/internal/contract/integrationservicecontract"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/outbound"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/outbound/tlstest"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/siem"
)

// allowAll cho nối tới loopback, nơi bộ nhận thử đứng.
type allowAll struct{}

func (allowAll) Check(netip.Addr) error { return nil }

// sentAt là giờ cố định ghi vào bản thử, có phần lẻ để thấy độ chính xác micro giây
// và múi giờ khác UTC để thấy giờ được đổi.
var sentAt = time.Date(2026, 12, 27, 16, 1, 2, 123456789, time.FixedZone("ICT", 7*3600))

// TestTestLineFollowsRFC5424 so từng byte dòng bản thử với mục 7.1 và 7.4 của LLD 06.22.
func TestTestLineFollowsRFC5424(t *testing.T) {
	t.Parallel()
	got := string(siem.TestMessage("EDR-TEST-7K3Q9F2M", "edr-server", sentAt))
	want := "<134>1 2026-12-27T09:01:02.123456Z edr-server edr-server - test - " +
		"CEF:0|EDR Server|EDR Server|1.0|edr-test|Bản thử kết nối|1|externalId=EDR-TEST-7K3Q9F2M msg=Gửi từ trang Tích hợp"
	require.Equal(t, want, got)
}

// TestFrameCountsBytesNotCharacters: độ dài của khung RFC 5425 tính bằng byte; dòng có
// tiếng Việt mà đếm theo ký tự thì SIEM cắt sai mọi dòng sau đó.
func TestFrameCountsBytesNotCharacters(t *testing.T) {
	t.Parallel()
	// "Gửi từ" có 6 ký tự nhưng 10 byte UTF-8: "ử" và "ừ" mỗi chữ 3 byte.
	require.Equal(t, "10 Gửi từ", string(siem.Frame([]byte("Gửi từ"))))
}

// TestNewTestCode: tám ký tự Crockford base32 (không có I, L, O, U) và không lặp.
func TestNewTestCode(t *testing.T) {
	t.Parallel()
	shape := regexp.MustCompile(`^EDR-TEST-[0-9ABCDEFGHJKMNPQRSTVWXYZ]{8}$`)
	seen := map[string]bool{}
	for range 200 {
		code := siem.NewTestCode()
		require.Regexp(t, shape, code)
		require.False(t, seen[code], "mã trùng: %s", code)
		seen[code] = true
	}
}

// send gửi một bản thử tới bộ nhận cư xử theo behavior và trả kết quả.
func send(t *testing.T, behavior tlstest.Behavior) (siem.Result, *tlstest.Receiver) {
	t.Helper()
	ca := tlstest.NewCA(t, "CA thử")
	leaf := ca.Issue(t, "siem", []string{"localhost"})
	receiver := tlstest.NewReceiver(t, &tls.Config{Certificates: []tls.Certificate{leaf.TLS}, MinVersion: tls.VersionTLS12}, behavior)
	sender := siem.Sender{
		Dialer:   outbound.NewDialer(allowAll{}),
		Hostname: "edr-server",
		// Hạn ngắn để ca "không đóng" không chờ 10 giây.
		WriteTimeout: 2 * time.Second,
		CloseTimeout: 500 * time.Millisecond,
	}
	target := outbound.Target{Host: "localhost", Port: receiver.Port, RootCAs: ca.Pool()}
	return sender.SendTest(t.Context(), target, "EDR-TEST-7K3Q9F2M", sentAt), receiver
}

// TestSendTestClosesCleanly: SIEM đóng theo thì báo đã ghi, không lỗi, và bộ nhận đã
// có đúng một khung.
func TestSendTestClosesCleanly(t *testing.T) {
	t.Parallel()
	result, receiver := send(t, tlstest.CloseCleanly)
	require.True(t, result.Written)
	require.Empty(t, result.ErrorCode)
	require.NoError(t, result.Err)
	frames := receiver.Frames()
	require.Len(t, frames, 1)
	require.Equal(t, string(siem.TestMessage("EDR-TEST-7K3Q9F2M", "edr-server", sentAt)), frames[0])
}

// TestSendTestSIEMNeverCloses: ghi được nhưng máy chủ không đóng theo thì vẫn là đã
// ghi, kèm mã để Console nói rõ.
func TestSendTestSIEMNeverCloses(t *testing.T) {
	t.Parallel()
	result, _ := send(t, tlstest.NeverClose)
	require.True(t, result.Written)
	require.Equal(t, contract.CodePeerNotClosing, result.ErrorCode)
}

// TestSendTestResetAfterCloseNotify: close_notify rồi RST là đứt, không được coi là
// SIEM đã nhận.
func TestSendTestResetAfterCloseNotify(t *testing.T) {
	t.Parallel()
	result, _ := send(t, tlstest.CloseThenReset)
	require.False(t, result.Written)
	require.Equal(t, contract.CodeConnectionLost, result.ErrorCode)
}

// TestSendTestReportsDialFailure: không nối được thì không ghi gì, giữ mã của bước nối.
func TestSendTestReportsDialFailure(t *testing.T) {
	t.Parallel()
	result, receiver := send(t, tlstest.DropAfterHandshake)
	require.False(t, result.Written)
	require.Equal(t, contract.CodeConnectionLost, result.ErrorCode)
	require.Error(t, result.Err)
	require.Empty(t, receiver.Frames())
}
