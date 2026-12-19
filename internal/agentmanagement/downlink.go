package agentmanagement

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/protobuf/proto"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/agentpresencecontract"
)

// publishAgentDownlink gửi gợi ý sau commit. agentID là khoá Kafka và kind
// cho biết thay đổi cần đối chiếu. Hàng đầy, mất broker hoặc RPC của bên gọi
// kết thúc không đổi quyết định đã commit. Gateway có vòng kiểm định kỳ.
func publishAgentDownlink(ctx context.Context, producer *kgo.Client, log *slog.Logger, agentID uuid.UUID, kind am.AgentDownlinkKind) {
	if producer == nil {
		return
	}
	key := agentID.String()
	value, err := proto.Marshal(&am.AgentDownlink{AgentId: key, Kind: kind})
	if err != nil {
		log.WarnContext(ctx, "không mã hoá được thông báo Agent", "kind", kind.String())
		return
	}
	publishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	producer.TryProduce(publishCtx, &kgo.Record{Topic: agentpresencecontract.DownlinkTopic, Key: []byte(key), Value: value}, func(_ *kgo.Record, err error) {
		defer cancel()
		if err != nil {
			log.WarnContext(publishCtx, "không phát được thông báo Agent", "kind", kind.String(), "err", err)
		}
	})
}
