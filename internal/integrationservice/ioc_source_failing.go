package integrationservice

// Cảnh báo hệ thống "Nguồn IoC đang hỏng" (LLD 06.22 mục 40, ticket 26). Vòng theo dõi quyết từ các mốc giờ mà vòng
// kéo đã ghi ở ioc_source_state; không gọi server TAXII hay Detection engine, nên nguồn treo cũng không làm nó đứng.
// Mọi giờ so sánh đều là giờ PostgreSQL, cùng đồng hồ đã ghi các mốc đó.

import (
	"context"
	"fmt"

	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
)

// iocFailing là điều kiện "nguồn đang hỏng" của một dòng, viết trên c (ioc_source) và s (ioc_source_state); chưa gồm
// điều kiện nguồn đang bật. Bốn nhánh, đúng một nhánh là đủ:
//
//  1. Hỏng liền 24 giờ: failing_since là lần hỏng đầu sau lần ổn gần nhất.
//  2. Quá 24 giờ cộng một chu kỳ không lượt nào giao được. Bắt cả nguồn không được kéo (vòng kéo kẹt), nên không có
//     lần hỏng nào được ghi.
//  3. Quá 48 giờ không lượt kéo toàn bộ nào giao được: kéo phần mới vẫn chạy nhưng việc gỡ IoC cũ đã đứng.
//  4. Đã giao được từ lần bật này mà danh sách không còn IoC nào còn hạn: kéo "ổn" nhưng không còn gì để canh.
//
// greatest bỏ qua NULL, nên nguồn chưa từng kéo được tính từ lúc bật; cũng nhờ enabled_at mà nguồn vừa bật lại sau một
// tháng không bị báo ngay. Nhánh 4 đòi last_ok_at không cũ hơn enabled_at: in_list của đợt bật trước không nói gì về
// đợt này.
//
// coalesce là bắt buộc: mốc còn NULL làm cả biểu thức thành NULL, NOT của NULL vẫn là NULL, và cờ đã bật sẽ không bao
// giờ được hạ.
const iocFailing = `coalesce(
	   s.failing_since <= clock_timestamp() - interval '24 hours'
	OR greatest(s.last_ok_at, s.enabled_at) <= clock_timestamp() - interval '24 hours' - make_interval(secs => c.interval_seconds)
	OR greatest(s.last_full_ok_at, s.enabled_at) <= clock_timestamp() - interval '48 hours'
	OR (s.last_ok_at >= s.enabled_at AND s.in_list = 0), false)`

// queueFailingSourceAlerts xếp một cảnh báo "nguồn đang hỏng" cho mỗi nguồn đang bật thoả iocFailing mà chưa được báo,
// và hạ cờ của nguồn đã khoẻ lại để đợt hỏng sau được báo lần nữa. Nguồn đang tắt không bao giờ bị báo.
//
// Ba câu lệnh tự commit, theo thứ tự; hỏng ở câu nào thì lượt sau (một phút) làm lại từ đầu, không mất gì vì cờ và cảnh
// báo nằm trong cùng một câu.
//
// Tham số ctx: huỷ khi service dừng. Trả lỗi khi kho không đọc hay ghi được.
func (s *Store) queueFailingSourceAlerts(ctx context.Context) error {
	// Đồng hồ PostgreSQL vừa bị chỉnh lùi thì mốc nằm ở tương lai; kéo về hiện tại, nếu không cảnh báo bị hoãn đúng
	// bằng khoảng lùi. CASE để mốc NULL vẫn là NULL.
	if _, err := s.db.ExecContext(ctx, `UPDATE ioc_source_state SET
			failing_since = CASE WHEN failing_since > clock_timestamp() THEN clock_timestamp() ELSE failing_since END,
			last_ok_at = CASE WHEN last_ok_at > clock_timestamp() THEN clock_timestamp() ELSE last_ok_at END,
			last_full_ok_at = CASE WHEN last_full_ok_at > clock_timestamp() THEN clock_timestamp() ELSE last_full_ok_at END,
			enabled_at = CASE WHEN enabled_at > clock_timestamp() THEN clock_timestamp() ELSE enabled_at END
		WHERE greatest(failing_since, last_ok_at, last_full_ok_at, enabled_at) > clock_timestamp()`); err != nil {
		return fmt.Errorf("kéo mốc của nguồn IoC về hiện tại: %w", err)
	}
	// Cờ chỉ hạ khi mọi nhánh đều sai: một lượt kéo giờ được giữa lúc kéo đêm vẫn hỏng không làm báo lại mỗi phút.
	if _, err := s.db.ExecContext(ctx, `UPDATE ioc_source_state AS s SET alerted_failing = false
		FROM ioc_source AS c
		WHERE c.source_id = s.source_id AND s.alerted_failing AND NOT (c.enabled AND `+iocFailing+`)`); err != nil {
		return fmt.Errorf("hạ cờ cảnh báo nguồn IoC đang hỏng: %w", err)
	}
	// FOR SHARE OF c: lời tắt hay xoá đang chạy thì bỏ qua nguồn đó, và lời vừa commit thì dòng mới được xét lại, nên
	// không có cảnh báo cho nguồn đã tắt. SKIP LOCKED: hai bản cùng chạy không đợi nhau và không xếp hai lần.
	// "ioc:<tên nguồn>" là giá trị thực thể của cảnh báo: hai nguồn hỏng là hai cảnh báo (mục 40).
	if _, err := s.db.ExecContext(ctx, `WITH target AS (
			SELECT s.source_id, c.name FROM ioc_source AS c JOIN ioc_source_state AS s USING (source_id)
			WHERE c.enabled AND NOT s.alerted_failing AND `+iocFailing+`
			FOR SHARE OF c SKIP LOCKED FOR UPDATE OF s SKIP LOCKED),
		flagged AS (
			UPDATE ioc_source_state AS s SET alerted_failing = true FROM target
			WHERE s.source_id = target.source_id
			RETURNING target.name)
		INSERT INTO alert_outbox (id, kind, connection, occurred_at)
		SELECT gen_random_uuid(), $1, 'ioc:' || name, clock_timestamp() FROM flagged`,
		alertcontract.KindIocSourceFailing); err != nil {
		return fmt.Errorf("xếp cảnh báo nguồn IoC đang hỏng: %w", err)
	}
	return nil
}
