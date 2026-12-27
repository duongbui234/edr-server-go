package siem

// Những gì luồng gửi cần từ kho bền. Gói integrationservice cài đặt bằng PostgreSQL, để
// mọi câu SQL của dịch vụ nằm ở một gói; vòng gửi ở gói này chỉ biết các việc dưới đây.

import (
	"context"
	"time"

	"github.com/duongbui234/edr-server-go/internal/integrationservice/outbound"
)

// Store giữ khoá "chỉ một bản gửi tại một thời điểm" (06.22 mục 6.2).
type Store interface {
	// Acquire thử lấy khoá gửi, không chờ. held=false: bản khác đang giữ, chưa có phiên.
	// Lỗi khi không hỏi được kho.
	Acquire(ctx context.Context) (session Session, held bool, err error)
	// Resends là phần kho của việc gửi lại bằng tay. Nó đi trên kết nối riêng, không chung
	// phiên giữ khoá, vì chạy song song với luồng chính; chỉ được dùng khi đang giữ khoá.
	Resends() ResendStore
	// Health là phần kho của vòng theo dõi (mục 8), chạy cả khi chưa giữ khoá.
	Health() HealthStore
	// Alerts là alert_outbox, đưa lên topic cả khi chưa giữ khoá.
	Alerts() AlertQueue
}

// Session là quyền làm việc khi đang giữ khoá gửi. Mọi câu của phiên đi trên đúng kết
// nối đang giữ khoá, nên mất kết nối là mất cả khoá lẫn quyền ghi: hai bản không bao
// giờ cùng dời được vị trí.
type Session interface {
	// Unlinked ghi "chưa có kết nối", không phải do lỗi: lúc vừa giành khoá (mục 6.1) và
	// lúc bỏ đích cũ. Mốc hỏng và mã lỗi giữ nguyên.
	Unlinked(ctx context.Context, at time.Time) error
	// Load đọc cấu hình, lần bật hay tắt còn chờ áp và vị trí của luồng.
	Load(ctx context.Context) (State, error)
	// Apply áp lần bật hoặc lần tắt còn chờ, trong một giao dịch. Lần tắt ghi khoảng chưa
	// gửi (mục 6.1) theo stop; lần bật đóng khoảng đang mở ở chỗ bắt đầu của nó.
	Apply(ctx context.Context, at time.Time, stop Stop) error
	// Window đọc tóm tắt các dòng còn giữ, để biết phải gửi lại từ đâu.
	Window(ctx context.Context) (Window, error)
	// Confirm ghi một lần đóng sạch (mục 6.3), trong một giao dịch: xác nhận mọi dòng nằm
	// hẳn trước next (partition → offset đã ghi tới), bỏ dòng vừa đã xác nhận vừa ghi
	// trước at-keep, và ghi giờ đóng sạch.
	Confirm(ctx context.Context, at time.Time, next map[int32]int64, keep time.Duration) error
	// Reset đặt lại vị trí khi kho không còn khớp topic (mục 6.2): vị trí, dòng chờ, khoảng
	// đã mất và cảnh báo hệ thống, trong một giao dịch.
	Reset(ctx context.Context, at time.Time, reset Reset) error
	// Commit ghi nhận một lô đã xử lý xong và dời vị trí. moved=false: vị trí trong kho
	// khác giá trị luồng đang giữ (kho vừa được khôi phục), không có gì được ghi.
	Commit(ctx context.Context, batch Batch) (moved bool, err error)
	// Connected ghi "đang nối được".
	Connected(ctx context.Context, at time.Time) error
	// Disconnected ghi "mất kết nối" hoặc "nối không được" kèm mã ở mục 4.3; code rỗng
	// thì giữ mã lỗi cũ.
	Disconnected(ctx context.Context, at time.Time, code string) error
	// Heartbeat ghi rằng luồng còn chạy, để Console biết số liệu không cũ.
	Heartbeat(ctx context.Context, at time.Time) error
	// Close nhả khoá gửi. Gọi đúng một lần.
	Close()
}

// Window là phần đã ghi lên kết nối mà kho còn giữ của luồng chính.
type Window struct {
	Partitions map[int32]Sent // partition → tóm tắt các dòng; không có khoá là không còn dòng.
	LastSentAt time.Time      // Lần gần nhất ghi được một dòng; zero khi chưa lần nào.
}

// Sent tóm tắt các dòng còn giữ của một partition.
type Sent struct {
	Oldest        int64     // Offset nhỏ nhất phải gửi lại khi mở phiên mới.
	Unconfirmed   int64     // Offset nhỏ nhất chưa được SIEM xác nhận; -1 khi đã xác nhận hết.
	UnconfirmedAt time.Time // Giờ trên topic của bản ghi ở Unconfirmed; zero khi là -1.
}

// State là ảnh chụp những gì quyết định luồng gửi làm gì tiếp.
type State struct {
	Enabled bool // Công tắc Bật của cấu hình đã lưu.
	// Active: luồng đã áp một lần bật và chưa làm việc tắt của nó.
	Active bool
	// Pending: có lần bật hoặc lần tắt mà luồng chưa áp; phải gọi Apply trước khi gửi.
	Pending     bool
	MinSeverity int // Dưới mức này không gửi.
	// Destination đổi khi host, cổng, CA, chứng chỉ hay khoá phía EDR đổi: kết nối đang mở
	// không còn đúng đích.
	Destination string
	TopicID     [16]byte        // ID topic mà các vị trí dưới đây thuộc về.
	Positions   map[int32]int64 // partition → offset đầu tiên chưa xử lý.
	// Target dựng đích nối, mở khoá riêng đã lưu. Chỉ gọi ngay trước khi nối. Lỗi là
	// *outbound.Error mang mã ở mục 4.3.
	Target func() (outbound.Target, error)
}

// Stop là những gì chỉ luồng gửi biết về lần dừng, để kho ghi khoảng chưa gửi.
type Stop struct {
	// Clean: kết nối vừa đóng sạch và mọi dòng phải gửi lại đã được gửi lại trên nó, nên
	// khoảng chỉ tính dòng chưa được xác nhận. false thì tính mọi dòng còn giữ, gồm cả dòng
	// của 5 phút trước lúc đứt.
	Clean bool
	// Since là giờ trên topic của bản đầu tiên chưa đọc tới lúc tắt; zero khi không có bản
	// nào hay không đọc được. Chỉ để hiện.
	Since time.Time
	// Starts là offset của bản cũ nhất còn trên topic, theo partition, hỏi ngay trước khi áp;
	// nil khi không hỏi được. Chỉ dùng khi phần của khoảng chưa gửi đã mất (topic tạo lại hay
	// mất đuôi): khoảng thay thế bắt đầu từ đây, để còn gửi lại được.
	Starts map[int32]int64
}

// Batch là một đoạn liên tiếp của một partition đã xử lý xong: dòng cần gửi đã ghi lên
// kết nối, bản không cần gửi đã bỏ qua.
type Batch struct {
	Partition int32
	Held      int64     // Vị trí trong kho lúc đọc lô; chỉ dời khi kho còn đúng giá trị này.
	From      int64     // Offset bản ghi đầu của lô; nhỏ hơn Held khi đang gửi lại.
	Next      int64     // Offset ngay sau bản ghi cuối đã xử lý.
	FirstAt   time.Time // Giờ trên topic của bản ghi ở From.
	Written   int       // Số dòng đã ghi lên kết nối; 0 thì không có gì để gửi lại.
	At        time.Time // Giờ ghi.
}
