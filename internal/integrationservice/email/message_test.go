package email_test

import (
	"bytes"
	"encoding/base64"
	"io"
	"mime"
	"net/mail"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/duongbui234/edr-server-go/internal/integrationservice/email"
)

// Chỉ một địa chỉ ASCII trần được nhận, và lưu chữ thường.
func TestParseAddress(t *testing.T) {
	long := strings.Repeat("a", 64) + "@" + strings.Repeat(strings.Repeat("b", 60)+".", 3) + "test"
	accepted := map[string]string{
		"truc@corp.test":      "truc@corp.test",
		"Truc.SOC@Corp.Test":  "truc.soc@corp.test",
		"a+b_c-d@mail.corp.x": "a+b_c-d@mail.corp.x",
		long:                  long,
	}
	for input, want := range accepted {
		got, ok := email.ParseAddress(input)
		require.True(t, ok, "bị từ chối: %q", input)
		require.Equal(t, want, got)
	}
	rejected := []string{
		"", "truc", "@corp.test", "truc@", " truc@corp.test", "truc@corp.test ",
		"Trực <truc@corp.test>", "<truc@corp.test>", `"a b"@corp.test`, "a@corp.test, b@corp.test",
		"truc@corp.test\r\nBcc: ke@xau.test", "truc@corp.test\n", "trực@corp.test", "truc@côngty.test",
		strings.Repeat("a", 64) + "@" + strings.Repeat(strings.Repeat("b", 63)+".", 3) + "test", // Dài hơn 254.
	}
	for _, input := range rejected {
		_, ok := email.ParseAddress(input)
		require.False(t, ok, "được nhận: %q", input)
	}
}

// Tên EHLO và Message-ID là tên máy của Web Console; IP viết thành address literal.
func TestLocalName(t *testing.T) {
	cases := map[string]string{
		"https://edr.example.com":      "edr.example.com",
		"https://edr.example.com:8443": "edr.example.com",
		"https://192.0.2.10:8443":      "[192.0.2.10]",
		"https://[2001:db8::1]":        "[IPv6:2001:db8::1]",
		"":                             "localhost",
		"không phải URL":               "localhost",
		"https://bad host":             "localhost",
	}
	for origin, want := range cases {
		require.Equal(t, want, email.LocalName(origin), "origin %q", origin)
	}
}

// Thư ra đúng các tiêu đề của mục 23, thân base64 UTF-8, mọi dòng kết thúc CRLF và không
// tiêu đề nào chèn thêm được.
func TestMessageBytes(t *testing.T) {
	at := time.Date(2026, 12, 28, 22, 40, 0, 0, time.FixedZone("+07", 7*3600))
	subject := `[EDR] Quy tắc "Kho kế toán" có một chủ đề rất dài để phải gấp dòng` + "\r\nBcc: ke@xau.test"
	raw := email.Message{
		From:    "edr@corp.test",
		To:      "truc@corp.test",
		Subject: subject,
		Body:    "Dòng một: tiếng Việt\nDòng hai\n.\n",
		ID:      email.MessageID("a", "b"),
		Host:    "edr.example.com",
		Date:    at,
	}.Bytes()

	require.Zero(t, bytes.Count(bytes.ReplaceAll(raw, []byte("\r\n"), nil), []byte("\n")), "có LF trần")
	for line := range bytes.SplitSeq(raw, []byte("\r\n")) {
		require.LessOrEqual(t, len(line), 998, "dòng quá dài")
	}
	parsed, err := mail.ReadMessage(bytes.NewReader(raw))
	require.NoError(t, err)
	require.Equal(t, "EDR Server <edr@corp.test>", parsed.Header.Get("From"))
	require.Equal(t, "truc@corp.test", parsed.Header.Get("To"))
	require.Empty(t, parsed.Header.Get("Bcc"), "chèn được tiêu đề")
	decoded, err := new(mime.WordDecoder).DecodeHeader(parsed.Header.Get("Subject"))
	require.NoError(t, err)
	require.Equal(t, subject, decoded)
	date, err := parsed.Header.Date()
	require.NoError(t, err)
	require.True(t, date.Equal(at))
	require.Equal(t, "<"+email.MessageID("a", "b")+"@edr.example.com>", parsed.Header.Get("Message-ID"))
	require.Equal(t, "auto-generated", parsed.Header.Get("Auto-Submitted"))
	require.Equal(t, "text/plain; charset=utf-8", parsed.Header.Get("Content-Type"))
	require.Equal(t, "base64", parsed.Header.Get("Content-Transfer-Encoding"))
	body, err := io.ReadAll(base64.NewDecoder(base64.StdEncoding, parsed.Body))
	require.NoError(t, err)
	require.Equal(t, "Dòng một: tiếng Việt\r\nDòng hai\r\n.\r\n", string(body))
}

// Phần trái của Message-ID dài 32 ký tự hex và đổi khi ranh giới giữa các phần đổi.
func TestMessageID(t *testing.T) {
	require.Len(t, email.MessageID("a", "b"), 32)
	require.Equal(t, email.MessageID("a", "b"), email.MessageID("a", "b"))
	require.NotEqual(t, email.MessageID("ab", "c"), email.MessageID("a", "bc"))
}

// Thư thử ghi mã trong chủ đề và thân, và không mang dữ liệu cảnh báo.
func TestTrialMessage(t *testing.T) {
	at := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)
	m := email.TrialMessage("edr@corp.test", "truc@corp.test", "EDR-TEST-7K3Q9F2M", "edr.example.com", at)
	require.Equal(t, "[EDR] Thư thử EDR-TEST-7K3Q9F2M", m.Subject)
	require.Contains(t, m.Body, "EDR-TEST-7K3Q9F2M")
	require.Equal(t, "truc@corp.test", m.To)
	require.Equal(t, "edr@corp.test", m.From)
	require.NotEmpty(t, m.ID)
	require.Equal(t, at, m.Date)
}
