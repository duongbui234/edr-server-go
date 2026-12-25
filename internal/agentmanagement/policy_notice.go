package agentmanagement

import (
	"database/sql"
	"log/slog"

	"github.com/google/uuid"
	"github.com/twmb/franz-go/pkg/kgo"
)

// policyNotices báo Agent Gateway rằng policy đích của một số nhóm đã đổi (LLD 9.3 mục 19 bước 2). Bên sửa
// policy gọi sau commit và không chờ: người dùng nhận trả lời ngay, còn thông báo mất thì lần đối chiếu 60
// giây bù.
type policyNotices struct {
	db       *sql.DB      // Tìm Agent đang online của các nhóm.
	producer *kgo.Client  // Topic agent.downlink; nil thì không phát gì.
	log      *slog.Logger // Lỗi tìm Agent hoặc lỗi phát.
}

// groupsChanged báo policy đích của các nhóm ids đã đổi. An toàn khi n là nil hoặc ids rỗng; không bao
// giờ chờ database hay Redpanda.
func (n *policyNotices) groupsChanged(ids []uuid.UUID) {
	if n == nil || n.producer == nil || len(ids) == 0 {
		return
	}
}

// agentsMoved báo các Agent ids vừa sang nhóm khác nên policy đích của chúng có thể đã đổi. An toàn khi n là nil hoặc
// ids rỗng; không bao giờ chờ database hay Redpanda. Phần phát thông báo làm cùng groupsChanged ở ticket 16.
func (n *policyNotices) agentsMoved(ids []uuid.UUID) {
	if n == nil || n.producer == nil || len(ids) == 0 {
		return
	}
}
