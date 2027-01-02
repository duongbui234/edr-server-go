package updateservice

// Luật nhận gói của kho (06.20 mục 6.3): gói đã đúng chữ ký số và đúng manifest, nhưng kho
// có nhận hay không còn tuỳ kho đang có gì. Xét hai lần: khi có phần đầu tiên, để người dùng
// biết sớm, và trong giao dịch cuối, vì kho có thể đã đổi trong lúc gửi.

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
	contract "github.com/duongbui234/edr-server-go/internal/contract/updateservicecontract"
)

// Số gói tối đa trong kho, tính cả gói không dùng được (Đ8, Đ9, Q17). Trang Gói cập nhật ghi
// cùng các số này ở web/console/src/packages/contracts.ts.
const (
	maxAgentPackages   = 10 // Gói Agent.
	maxContentPackages = 5  // Bộ nhận diện: mỗi bản tới 1 GiB.
	maxRuleNames       = 20 // Tên gói luật.
	maxRuleVersions    = 5  // Phiên bản của một tên gói luật.
)

// verdict là kết quả của bảng ở mục 6.3 khi gói được nhận.
type verdict struct {
	// Stored: gói đang sống có cùng nội dung; nil khi kho chưa có. Đưa gói mới vào kho thì
	// dòng này thành removed.
	Stored *livePackage
	// Recheck: chỉ băm lại tệp đang ở trong kho rồi thêm chữ ký số mới, không thay thư mục và
	// không cần gửi phần còn lại. Chỉ có ở lần xét khi nhận phần đầu tiên.
	Recheck bool
}

// decide xét bảng ở mục 6.3 từ trên xuống, dòng đầu tiên khớp là kết quả.
//
// Tham số:
//   - tx:      giao dịch của bên gọi. Lần xét cuối phải đang giữ khoá kho.
//   - keys:    khoá đang tin, để bỏ qua bản gói luật mà mọi khoá ký đã gỡ.
//   - p:       gói đã kiểm chữ ký số.
//   - final:   lần xét cuối; khoá luôn dòng của gói đang có vì sắp thay nó.
//
// Trả verdict khi được nhận; *packagecontract.RejectError mang mã từ chối khi không; lỗi
// khác là lỗi PostgreSQL.
func decide(ctx context.Context, tx *sql.Tx, keys packagecontract.TrustedKeys, p packagecontract.Package, final bool) (verdict, error) {
	m := p.Manifest
	id := p.Header.ContentID()
	version := m.Version.String()
	live, err := findLive(ctx, tx, m.Kind, m.Name, version, final)
	if err != nil {
		return verdict{}, err
	}
	if live != nil && bytes.Equal(live.ManifestSHA256, id[:]) {
		if live.State == stateRemoving {
			return verdict{}, refuse(contract.ReasonRemoving, "phiên bản %s đang được xoá", version)
		}
		// Gói luật luôn được nhận lại trọn vẹn: mỗi lần nhập phải là một lần nhập mới, nếu
		// không lượt dọn của lần gỡ trước xoá luôn gói vừa nhập.
		//
		// Gói Agent hay bộ nhận diện đang dùng được thì kiểm lại tại chỗ, kể cả khi phần đầu tiên
		// đã là cả tệp: thay thư mục làm Agent nhận 404 trong vài mili giây giữa hai lần đổi tên,
		// mà ký thêm gói đang dùng bằng khoá mới thì không được làm Agent mất gói (mục 7.3).
		recheck := m.Kind != packagecontract.KindRules && live.State == stateAvailable && !final
		return verdict{Stored: live, Recheck: recheck}, nil
	}
	var reused bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM package
		WHERE kind = $1 AND name = $2 AND version = $3 AND manifest_sha256 <> $4)`,
		m.Kind, m.Name, version, id[:]).Scan(&reused); err != nil {
		return verdict{}, fmt.Errorf("tìm phiên bản đã dùng: %w", err)
	}
	if reused {
		return verdict{}, refuse(contract.ReasonVersionReused, "phiên bản %s đã dùng cho một nội dung khác", version)
	}
	if m.Kind == packagecontract.KindRules {
		if err := checkNewer(ctx, tx, keys, m); err != nil {
			return verdict{}, err
		}
	}
	return verdict{}, checkLimit(ctx, tx, m)
}

// checkNewer từ chối gói luật cũ hơn bản lớn nhất từng nhập của cùng tên, tính cả bản đã xoá.
//
// Bản mà mọi khoá ký đã gỡ thì bỏ qua: gói giả ký bằng khoá lộ có thể mang số 999999.0.0, và
// tính cả nó thì tên gói đó không bao giờ nhập được bản mới nữa.
func checkNewer(ctx context.Context, tx *sql.Tx, keys packagecontract.TrustedKeys, m packagecontract.Manifest) error {
	var newest string
	err := tx.QueryRowContext(ctx, `SELECT version FROM package
		WHERE kind = 'rules' AND name = $1 AND key_ids && $2::text[]
		ORDER BY string_to_array(version, '.')::int[] DESC LIMIT 1`, m.Name, keyIDs(keys, m.Kind)).Scan(&newest)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("tìm phiên bản lớn nhất của gói luật: %w", err)
	}
	largest, err := packagecontract.ParseVersion(newest)
	if err != nil { // CHECK của bảng giữ đúng khuôn, nên chỉ tới đây khi bảng bị sửa tay.
		return fmt.Errorf("phiên bản trong bảng package: %w", err)
	}
	if m.Version.Compare(largest) < 0 {
		return refuse(contract.ReasonNotNewer, "kho đã từng nhập phiên bản %s", newest)
	}
	return nil
}

// checkLimit từ chối khi kho đã đủ số gói của loại này. Gói thiếu tệp hay bị khoá cũng tính,
// vì chúng vẫn chiếm chỗ và vẫn chờ người xử lý.
func checkLimit(ctx context.Context, tx *sql.Tx, m packagecontract.Manifest) error {
	var total, names, versions int // Số gói cùng loại, số tên khác tên này, số phiên bản của tên này.
	if err := tx.QueryRowContext(ctx, `
		SELECT count(*), count(DISTINCT name) FILTER (WHERE name <> $2), count(*) FILTER (WHERE name = $2)
		FROM package WHERE kind = $1 AND state <> 'removed'`, m.Kind, m.Name).Scan(&total, &names, &versions); err != nil {
		return fmt.Errorf("đếm gói trong kho: %w", err)
	}
	switch {
	case m.Kind == packagecontract.KindAgent && total >= maxAgentPackages,
		m.Kind == packagecontract.KindContent && total >= maxContentPackages:
		return refuse(contract.ReasonLimit, "kho đã có %d gói loại %s", total, m.Kind)
	case m.Kind == packagecontract.KindRules && versions >= maxRuleVersions:
		return refuse(contract.ReasonLimit, "gói luật %s đã có %d phiên bản", m.Name, versions)
	case m.Kind == packagecontract.KindRules && versions == 0 && names >= maxRuleNames:
		return refuse(contract.ReasonLimit, "kho đã có %d tên gói luật", names)
	}
	return nil
}

// refuse dựng lỗi từ chối gói với mã của Update Service. Lời giải thích chỉ vào log.
func refuse(reason packagecontract.Reason, format string, args ...any) error {
	return &packagecontract.RejectError{Reason: reason, Message: fmt.Sprintf(format, args...)}
}
