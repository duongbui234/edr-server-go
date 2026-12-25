package agentmanagement

import (
	"database/sql"
	"log/slog"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
)

// quarantineService hiện thực AgentQuarantineService (LLD 9.4 mục 8.3): xem tệp cách ly, khôi phục, xem và gỡ
// ngoại lệ tệp. Chỉ API Gateway gọi được (bảng RPCPolicy); ở đây kiểm lại người dùng.
type quarantineService struct {
	am.UnimplementedAgentQuarantineServiceServer
	db        *sql.DB          // Pool role runtime.
	audit     *audit.Recorder  // Ghi kiểm toán cùng giao dịch với lệnh và ngoại lệ.
	downlink  *kgo.Client      // Phát gợi ý sau commit; nil thì chỉ còn lần đối chiếu 60 giây.
	log       *slog.Logger     // Chi tiết lỗi kho, vì phản hồi gRPC chỉ mang câu chung.
	metrics   *CommandMetrics  // Đếm lệnh kết thúc; nil thì không đếm.
	now       func() time.Time // Đồng hồ Agent Management, đồng hồ duy nhất để xét hạn của lệnh.
	lostAfter time.Duration    // Tham số của phép tính online dùng chung với trang Máy.
}
