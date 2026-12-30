package agentmanagement

import (
	"database/sql"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
)

// Ca 33 của LLD 9.4: mô tả của cảnh báo riêng đúng trạng thái, lý do và số phút; Máy im lặng thì không nêu số phút nào.
// protectionText không nhận lời của Agent, nên không chữ nào của detail tới được mô tả.
func TestProtectionTextStatesWhatWasSeen(t *testing.T) {
	t.Parallel()
	minutes := func(n int64) sql.NullInt64 { return sql.NullInt64{Int64: n * 60_000, Valid: true} }
	for _, tt := range []struct {
		name, state, reason string
		lasted              sql.NullInt64
		facts, action       string
	}{
		{"bị tắt đủ 15 phút", protectionOff, "turned_off", minutes(15),
			"Bị tắt: tắt trong phần cài đặt. Đã 15 phút không được bảo vệ.", ""},
		{"số phút làm tròn xuống", protectionError, "driver", sql.NullInt64{Int64: 19*60_000 + 59_999, Valid: true},
			"Lỗi: driver không nạp được. Đã 19 phút không được bảo vệ.", ""},
		{"thiếu bộ nhận diện đủ 4 giờ", protectionError, "no_content", minutes(240),
			"Lỗi: chưa có bộ nhận diện nào dùng được. Đã 4 giờ không được bảo vệ.", protectionNoContentAction},
		{"có bộ nhận diện rồi mất, đủ 15 phút", protectionError, "no_content", minutes(15),
			"Lỗi: chưa có bộ nhận diện nào dùng được. Đã 15 phút không được bảo vệ.", protectionNoContentAction},
		{"từ hai giờ thì theo giờ", protectionError, "engine", minutes(125),
			"Lỗi: công cụ quét báo lỗi. Đã 2 giờ không được bảo vệ.", ""},
		{"ngay dưới hai giờ vẫn theo phút", protectionOff, "service_stopped", minutes(119),
			"Bị tắt: dịch vụ quét dừng. Đã 119 phút không được bảo vệ.", ""},
		{"Máy im lặng thì không nêu phút", protectionOff, "turned_off", sql.NullInt64{},
			"Bị tắt: tắt trong phần cài đặt. Agent báo vậy rồi mất liên lạc.",
			alertcontract.ProtectionOffAction + " Hỏi người đang giữ Máy."},
		{"lý do lạ trong bảng đọc như không rõ", protectionError, "moi_hon_server", minutes(15),
			"Lỗi: không rõ lý do. Đã 15 phút không được bảo vệ.", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			facts, action := protectionText(tt.state, tt.reason, tt.lasted)
			require.Equal(t, tt.facts, facts)
			require.Equal(t, tt.action, action)
		})
	}
}

// Ca 33 của LLD 9.4, phần cảnh báo chung: số Máy đếm theo Máy, nhóm theo trạng thái và lý do, đông nhất đứng trước, và
// không chữ nào lấy từ lời của Agent (protectionRow không mang cột detail).
func TestProtectionManyTextCountsMachines(t *testing.T) {
	t.Parallel()
	rows := func(n int, state, reason string) []protectionRow {
		out := make([]protectionRow, n)
		for i := range out {
			out[i] = protectionRow{machineID: uuid.New(), state: state, reason: reason}
		}
		return out
	}
	batch := append(rows(2, protectionOff, "turned_off"), rows(28, protectionError, "driver")...)
	require.Equal(t, "Bản tin đầu có 30 Máy: 28 lỗi vì driver không nạp được, 2 bị tắt trong phần cài đặt.", protectionManyText(batch))

	// Một Máy có hai dòng thì tính một lần, theo dòng sau cùng.
	twice := rows(1, protectionError, "engine")
	twice = append(twice, protectionRow{machineID: twice[0].machineID, state: protectionOff, reason: "service_stopped"})
	require.Equal(t, "Bản tin đầu có 1 Máy: 1 bị tắt vì dịch vụ quét dừng.", protectionManyText(twice))

	// Bằng số thì theo chữ; lý do chưa rõ, hoặc do bản mới hơn ghi, không đi sau chữ "vì".
	mixed := append(rows(1, protectionOff, "other"), rows(1, protectionError, "ly_do_moi")...)
	require.Equal(t, "Bản tin đầu có 2 Máy: 1 bị tắt không rõ lý do, 1 lỗi không rõ lý do.", protectionManyText(mixed))
}
