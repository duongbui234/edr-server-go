package agentmanagement

// Bộ nhận diện mã độc mà từng Agent phải dùng (06.20 mục 23 và 28). contentTargetJoin là định nghĩa duy nhất của "Agent này
// phải nạp bản nào": gửi policy, cho phép nạp, ghi Status và mọi trang đều nối đúng nó, nên bốn nơi không hiểu khác nhau.
//
// Tên tắt trong các mảnh SQL ở đây có chữ c đứng đầu, vì chúng nối chung câu với phiên (s), chứng chỉ (c) và phiên bản Agent
// đích (v…).

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"google.golang.org/protobuf/proto"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
)

// contentTargetJoin nối sau bản cài a (cần group_id). Cho ra:
//   - ctr, cre, cpr: bản đang thử, đang phát hành và bản trước; NULL khi không có;
//   - ctg.group_id:  khác NULL khi Máy đang trong nhóm thử hoặc một nhóm con của nó;
//   - cpick:         lần phát hành server giao cho Máy này; NULL khi không có bản nào để giao;
//   - cc:            dòng danh mục của gói đó; NULL khi gói không còn trong kho đúng nội dung lúc bấm;
//   - cwant.content: ContentTargetV1 đã mã hoá, ghép từ hai mảnh dựng sẵn.
const contentTargetJoin = `
	LEFT JOIN content_release ctr ON ctr.stage = 'trial' -- Mỗi phép nối này ra tối đa một dòng (content_release_open).
	LEFT JOIN content_release cre ON cre.stage = 'released'
	LEFT JOIN content_release cpr ON cpr.stage = 'previous'
	LEFT JOIN (
		-- Nhóm thử và mọi nhóm con đang dùng, tính theo cây lúc này. Không có bản nào đang thử thì rỗng.
		WITH RECURSIVE csub AS (
			SELECT cg.group_id FROM content_release r JOIN agent_group cg ON cg.group_id = r.trial_group_id
			WHERE r.stage = 'trial' AND cg.deleted_at IS NULL
			UNION ALL
			SELECT cg.group_id FROM agent_group cg JOIN csub ON cg.parent_id = csub.group_id WHERE cg.deleted_at IS NULL
		) SELECT group_id FROM csub
	) ctg ON ctg.group_id = a.group_id
	LEFT JOIN content_release cpick ON cpick.release_id = CASE
		WHEN ctg.group_id IS NOT NULL AND ctr.held_at IS NULL AND ctr.paused_at IS NULL THEN ctr.release_id -- Máy thử nhận bản đang thử.
		WHEN cre.paused_at IS NULL THEN cre.release_id -- Mọi Máy khác nhận bản đang phát hành.
		ELSE cpr.release_id END -- Bản đang phát hành bị tạm dừng: Máy chưa có nó nhận bản trước.
	LEFT JOIN package_catalog cc ON cc.kind = 'content' AND cc.version = cpick.version AND cc.manifest_sha256 = cpick.manifest_sha256
	CROSS JOIN LATERAL (SELECT CASE
		WHEN cc.version IS NULL THEN ''::bytea -- Không có bản nào để nạp, hoặc gói không còn trong danh mục: Agent giữ nguyên bản đang chạy.
		ELSE cpick.content END || (SELECT withdrawals_content FROM content_rollout) AS content -- Lệnh rút thì luôn gửi, kể cả khi không có bản nào để giao.
	) AS cwant`

// contentStateJoin nối sau contentTargetJoin (cần thêm a.agent_id, a.enrolled_at), là định nghĩa duy nhất của "bộ nhận diện của
// Máy này ra sao" (06.20 mục 28). Giờ là giờ PostgreSQL của chính câu đọc, vì mọi mốc đem so đều do PostgreSQL ghi. Cho ra:
//   - cs:            Status gần nhất của Máy;
//   - cref:          lần phát hành đem ra so; NULL khi chưa phát hành bản nào;
//   - cl:            lần nạp cref bị lỗi của Máy này; NULL khi không lỗi;
//   - clag:          có dòng khi bản và dấu Máy đang chạy còn một lệnh rút chưa làm theo;
//   - cstate.state:  một trong contract.ContentStates;
//   - clate.overdue: quá 3 ngày chưa lên bản để so.
const contentStateJoin = `
	LEFT JOIN agent_status_report cs ON cs.agent_id = a.agent_id
	LEFT JOIN agent_policy cap ON cap.agent_id = a.agent_id AND cap.section = 'content'
	-- Bản để so: bản đang phát hành; nó đang tạm dừng thì so với bản trước, vì server không cho Máy lên nó. Không có bản trước thì vẫn so với nó.
	LEFT JOIN content_release cref ON cref.release_id = CASE WHEN cre.paused_at IS NOT NULL AND cpr.release_id IS NOT NULL THEN cpr.release_id ELSE cre.release_id END
	LEFT JOIN content_load cl ON cl.release_id = cref.release_id AND cl.agent_id = a.agent_id AND cl.state = 'failed' -- Kể cả lỗi mang dấu trước: Máy đã chết vì bản này thì không thử lại chỉ vì có dấu mới.
	LEFT JOIN (
		-- Các cặp (bản, dấu) đang chạy mà còn một lệnh rút chưa làm theo. Phép nối này không phụ thuộc dòng ngoài nên chạy một lần cho
		-- cả câu; đặt EXISTS vào CASE bên dưới thì nó chạy lại cho từng Máy, và hàng nghìn lần phát hành làm mỗi câu đếm mất nhiều giây.
		WITH creleases AS MATERIALIZED ( -- Gộp theo mức rút: chỉ dấu mới nhất của mỗi mức quyết định kết quả.
			SELECT string_to_array(withdraw_above, '.')::int[] AS above, max(withdraw_mark) AS mark
			FROM content_release WHERE withdraw_mark IS NOT NULL GROUP BY 1
		), crunning AS MATERIALIZED ( -- Vài chục cặp khác nhau trên cả đội. Máy chưa có bộ nhận diện thì không có gì để rút.
			SELECT DISTINCT content_version, COALESCE(content_mark, 0) AS mark, string_to_array(content_version, '.')::int[] AS version
			FROM agent_status_report WHERE content_version <> ''
		)
		SELECT v.content_version, v.mark, true AS withdrawn FROM crunning v
		WHERE EXISTS (SELECT 1 FROM creleases r WHERE r.mark > v.mark AND (r.above IS NULL OR v.version > r.above))
	) clag ON clag.content_version = cs.content_version AND clag.mark = COALESCE(cs.content_mark, 0)
	CROSS JOIN LATERAL (SELECT CASE
		WHEN cref.release_id IS NULL THEN 'none'
		WHEN cs.content_version IS NULL THEN CASE WHEN cap.supported IS FALSE THEN 'unsupported' ELSE 'unknown' END
		WHEN cs.content_version = cref.version THEN 'current'
		-- Có lệnh rút mà Máy chưa làm theo. Xét trước 'failed': Máy ở bản xấu là chuyện gấp hơn chuyện nó từng nạp hỏng bản khác.
		WHEN clag.withdrawn THEN 'withdrawn'
		WHEN cl.agent_id IS NOT NULL THEN 'failed' -- Nạp bản này bị lỗi, vẫn dùng bản cũ.
		WHEN cs.content_version = '' OR string_to_array(cs.content_version, '.')::int[] < string_to_array(cref.version, '.')::int[] THEN 'behind'
		ELSE 'ahead' END AS state -- Cao hơn mà không ai bảo rời: đang thử, hoặc vừa rời nhóm thử.
		OFFSET 0 -- Rào: không có nó, PostgreSQL chép cả biểu thức vào mọi chỗ đọc cstate.state và tính lại từng chỗ.
	) AS cstate
	CROSS JOIN LATERAL (SELECT cstate.state IN ('behind', 'withdrawn', 'failed')
		AND cref.paused_at IS NULL -- Bản để so đang tạm dừng: server không cho Máy lên, nên không chê Máy.
		AND statement_timestamp() > GREATEST(cref.effective_from, a.enrolled_at) + interval '3 days' AS overdue) AS clate`

// contentMachineJoin là phần bộ nhận diện của danh sách và chi tiết Máy: bản được giao, trạng thái, và lỗi của đúng bản đang
// giao (cf).
const contentMachineJoin = contentTargetJoin + contentStateJoin + `
	LEFT JOIN content_load cf ON cf.release_id = cpick.release_id AND cf.agent_id = a.agent_id AND cf.state = 'failed'`

// machineContentColumns là bộ nhận diện của một Máy, theo thứ tự machineContentRow đọc; câu dùng nó phải nối
// contentMachineJoin. Lý do lỗi là của bản đang giao; Máy thử mà lỗi ở bản để so thì lấy lỗi đó, để trạng thái "Không nạp
// được bản mới" luôn có lý do đi kèm.
const machineContentColumns = `cstate.state, COALESCE(cs.content_version, ''), COALESCE(cref.version, ''),
	CASE WHEN cf.agent_id IS NOT NULL THEN cf.failure WHEN cstate.state = 'failed' THEN cl.failure END,
	CASE WHEN cf.agent_id IS NOT NULL THEN cf.detail WHEN cstate.state = 'failed' THEN cl.detail END,
	COALESCE(clate.overdue, false), COALESCE(cpick.release_id = ctr.release_id, false), cs.received_at`

// machineContentRow nhận một dòng machineContentColumns.
type machineContentRow struct {
	state, version, expected string         // version rỗng khi Máy chưa có bộ nhận diện hoặc chưa báo.
	failure, detail          sql.NullString // NULL khi không lỗi.
	overdue, inTrial         bool
	reported                 sql.NullTime // NULL khi chưa có Status nào.
}

// fields trả đích quét, đúng thứ tự machineContentColumns.
func (r *machineContentRow) fields() []any {
	return []any{&r.state, &r.version, &r.expected, &r.failure, &r.detail, &r.overdue, &r.inTrial, &r.reported}
}

// proto trả bộ nhận diện của Máy theo hợp đồng quản trị.
func (r *machineContentRow) proto() *am.MachineContent {
	return &am.MachineContent{
		Version:    r.version,        // Bản Máy báo đang chạy.
		State:      r.state,          // Một trong contract.ContentStates.
		Expected:   r.expected,       // Bản đem ra so.
		Failure:    r.failure.String, // contract.ContentFailure*.
		Detail:     r.detail.String,  // Lời của Agent, đã làm sạch lúc ghi.
		Overdue:    r.overdue,
		InTrial:    r.inTrial,
		ReportedAt: machineTimestamp(r.reported),
	}
}

// contentFragment mã hoá phần riêng của một lần phát hành trong ContentTargetV1 (cột content của content_release).
//
// Tham số:
//   - version:  phiên bản ba số.
//   - manifest: mã nội dung của gói, 32 byte; Agent đối chiếu với gói tải về.
//   - mark:     dấu của quyết định; phải ghi cùng số này vào cột mark, vì Agent xin nạp bằng dấu trong mảnh và server so nó
//     với cột (06.20 mục 26.5).
//   - jitter:   khoảng chờ ngẫu nhiên trước khi tải; 0 là tải ngay.
//
// Trả lỗi mã hoá.
func contentFragment(version string, manifest []byte, mark int64, jitter time.Duration) ([]byte, error) {
	return marshalContent(&uplink.ContentTargetV1{
		Version:        version,
		ManifestSha256: manifest,
		Mark:           mark,
		JitterSeconds:  uint32(jitter / time.Second), // #nosec G115 -- cấu hình đã chặn trong khoảng 0 tới 24 giờ.
	})
}

// marshalContent mã hoá một mảnh của ContentTargetV1. Hai mảnh nối lại đọc ra như một message mã hoá một lần: mỗi trường nằm
// trọn trong một mảnh, và Protobuf cho phép nối các trường khác số của cùng một message. Trả lỗi mã hoá.
func marshalContent(part *uplink.ContentTargetV1) ([]byte, error) {
	out, err := proto.MarshalOptions{Deterministic: true}.Marshal(part)
	if err != nil {
		return nil, fmt.Errorf("mã hoá nội dung bộ nhận diện: %w", err)
	}
	return out, nil
}

// withdrawalsFragment đọc các lệnh rút còn phải gửi cho mọi Máy và mã hoá chúng thành mảnh ContentTargetV1.withdrawals (06.20
// mục 23.3). Mỗi lệnh nghĩa là: mọi bản cao hơn above_version mà Máy dùng theo dấu cũ hơn mark thì phải rời. Chỉ nút Bỏ và nút
// Quay lại sinh lệnh rút, nên hôm nay danh sách rỗng; câu này đã chạy ở mọi lần phát hành để thêm hai nút đó không phải sửa ở đây.
//
// tx đang giữ khoá content_rollout và đã ghi xong các dòng content_release. Trả mảnh, rỗng khi không có lệnh nào; hoặc lỗi
// database.
func withdrawalsFragment(ctx context.Context, tx *sql.Tx) ([]byte, error) {
	rows, err := tx.QueryContext(ctx, `
		WITH w AS (
			SELECT COALESCE(withdraw_above, '') AS above_version, max(withdraw_mark) AS mark
			FROM content_release WHERE withdraw_mark IS NOT NULL GROUP BY 1
		)
		SELECT above_version, mark FROM (
			SELECT *, string_to_array(above_version, '.')::int[] AS above_key, -- So từng số, không so chữ. '' thành mảng rỗng, thấp hơn mọi phiên bản.
			       min(string_to_array(above_version, '.')::int[]) OVER (ORDER BY mark DESC ROWS BETWEEN UNBOUNDED PRECEDING AND 1 PRECEDING) AS newer
			FROM w
		) x
		WHERE newer IS NULL OR above_key < newer -- Một lệnh mới hơn rút từ thấp hơn đã nói hết ý lệnh này.
		ORDER BY mark DESC LIMIT $1 -- Máy tắt qua hơn mười sáu lệnh còn hiệu lực mới thiếu lệnh cũ nhất.`, contract.MaxWithdrawals)
	if err != nil {
		return nil, fmt.Errorf("đọc các lệnh rút: %w", err)
	}
	defer func() { _ = rows.Close() }()
	target := &uplink.ContentTargetV1{}
	for rows.Next() {
		order := &uplink.ContentWithdrawal{}
		if err := rows.Scan(&order.AboveVersion, &order.Mark); err != nil {
			return nil, fmt.Errorf("đọc một lệnh rút: %w", err)
		}
		target.Withdrawals = append(target.Withdrawals, order)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("duyệt các lệnh rút: %w", err)
	}
	return marshalContent(target)
}

// packageUsesNow là PackageUses mặc định: phiên bản Agent đang là đích của một nhóm, và bộ nhận diện đang thử, đang phát hành
// hay đang giữ để quay lại. Trả lỗi database.
func packageUsesNow(ctx context.Context, tx *sql.Tx) (map[PackageKey]PackageUsage, error) {
	uses, err := targetPackageUses(ctx, tx)
	if err != nil {
		return nil, err
	}
	return uses, contentPackageUses(ctx, tx, uses)
}

// contentPackageUses thêm vào uses câu trả lời cho mọi bộ nhận diện (06.20 mục 29): bản đang có lần phát hành chưa kết thúc thì
// không xoá được; bản từng phát hành mà nay không ai cần thì Update Service được tự xoá sau một giờ.
//
// Danh sách phiên bản lấy từ package_catalog: SyncPackages vừa thay bảng đó bằng đúng danh sách Update Service gửi. Trả lỗi
// database.
func contentPackageUses(ctx context.Context, tx *sql.Tx, uses map[PackageKey]PackageUsage) error {
	rows, err := tx.QueryContext(ctx, `
		SELECT v.version, COALESCE(last.stage, ''),
		       COALESCE(last.stage = 'ended' AND (last.ended_reason <> 'stopped' -- Chưa phát hành lần nào, hay mới bị dừng giữa chừng: còn dùng được,
		         OR string_to_array(v.version, '.')::int[] < (SELECT string_to_array(r.version, '.')::int[] FROM content_release r WHERE r.stage = 'released')), false) -- trừ khi đã thấp hơn bản đang phát hành.
		FROM (SELECT version FROM package_catalog WHERE kind = 'content' UNION SELECT version FROM content_release WHERE stage <> 'ended') v
		LEFT JOIN LATERAL ( -- Lần phát hành gần nhất. Một phiên bản có tối đa một dòng chưa kết thúc, và dòng đó luôn là dòng gần nhất.
			SELECT r.stage, r.ended_reason FROM content_release r WHERE r.version = v.version ORDER BY r.stage = 'ended', r.mark DESC LIMIT 1
		) last ON true`)
	if err != nil {
		return fmt.Errorf("đọc bộ nhận diện đang được dùng: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		key := PackageKey{Kind: packagecontract.KindContent}
		var stage string
		var usage PackageUsage
		if err := rows.Scan(&key.Version, &stage, &usage.Superseded); err != nil {
			return fmt.Errorf("đọc một bộ nhận diện đang được dùng: %w", err)
		}
		switch stage {
		case contract.ContentStageTrial: // Kể cả đang bị giữ lại.
			usage.Uses = []am.CatalogPackageUse{am.CatalogPackageUse_CATALOG_PACKAGE_USE_TRIAL}
		case contract.ContentStageReleased:
			usage.Uses = []am.CatalogPackageUse{am.CatalogPackageUse_CATALOG_PACKAGE_USE_RELEASED}
		case contract.ContentStagePrevious:
			usage.Uses = []am.CatalogPackageUse{am.CatalogPackageUse_CATALOG_PACKAGE_USE_PREVIOUS}
		}
		uses[key] = usage
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("duyệt bộ nhận diện đang được dùng: %w", err)
	}
	return nil
}
