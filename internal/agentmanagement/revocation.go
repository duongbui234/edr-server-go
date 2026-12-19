package agentmanagement

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	amv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
)

// Giới hạn trang của ListRevokedCertificates (06.11, "Protobuf: Agent Gateway
// ↔ Agent Management").
const (
	// defaultRevokedPageSize: số dòng mỗi trang khi Gateway gửi page_size = 0.
	defaultRevokedPageSize = 1000
	// maxRevokedPageSize: trần page_size; Gateway xin nhiều hơn thì bị hạ về
	// mức này, để một trang không thành một tin nhắn quá lớn.
	maxRevokedPageSize = 1000
)

// RevokeSpec chọn chứng chỉ cần thu hồi: đúng một trong hai trường.
type RevokeSpec struct {
	// AgentID: thu hồi mọi chứng chỉ chưa thu hồi của agent này (M1 mỗi agent
	// có tối đa một chứng chỉ còn hiệu lực).
	AgentID uuid.UUID
	// SerialHex: thu hồi đúng chứng chỉ có số sê-ri này, viết theo
	// agentmanagementcontract.SerialHex.
	SerialHex string
}

// RevokedCertificate là một chứng chỉ vừa bị thu hồi.
type RevokedCertificate struct {
	// SerialHex: số sê-ri của chứng chỉ.
	SerialHex string
	// AgentID: agent sở hữu chứng chỉ.
	AgentID uuid.UUID
	// RevocationSeq: thứ tự thu hồi; Gateway thấy chứng chỉ này khi mốc của
	// nó còn nhỏ hơn số này.
	RevocationSeq int64
}

// RevokeCertificates thu hồi chứng chỉ agent (06.11, "Lưu trữ", câu lệnh thu
// hồi): đặt revoked_at và thứ tự thu hồi theo thứ tự commit. Gateway thấy
// thu hồi ở lần hỏi danh sách kế tiếp
// (06.11, "Danh sách thu hồi ở Gateway").
//
// Dùng cho lệnh con "cert revoke" (Phase 0 chưa có console) và cho test.
//
// Tham số:
//   - ctx:  huỷ thì bỏ giữa chừng.
//   - db:   database của Agent Management.
//   - spec: chọn chứng chỉ theo agent_id hoặc số sê-ri.
//
// Trả các chứng chỉ vừa bị thu hồi; rỗng khi chứng chỉ đã thu hồi từ trước
// (chạy lại lệnh không cấp thứ tự mới). Lỗi khi spec không có hoặc có cả hai
// trường, số sê-ri sai dạng, không có chứng chỉ nào khớp, hay database lỗi.
func RevokeCertificates(ctx context.Context, db *sql.DB, spec RevokeSpec) ([]RevokedCertificate, error) {
	byAgent, bySerial := spec.AgentID != uuid.Nil, spec.SerialHex != ""
	if byAgent == bySerial {
		return nil, errors.New("chọn đúng một trong agent_id hoặc số sê-ri")
	}
	if bySerial && !agentmanagementcontract.ValidSerialHex(spec.SerialHex) {
		return nil, fmt.Errorf("số sê-ri %q không phải hex thường không số 0 đầu", spec.SerialHex)
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("mở giao dịch thu hồi: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	var agentID uuid.UUID
	// Khoá Agent trước chứng chỉ như OpenSession và duyệt thay thế.
	err = tx.QueryRowContext(ctx, `
		SELECT agent_id FROM agent
		WHERE agent_id = $1 OR agent_id = (SELECT agent_id FROM agent_certificate WHERE serial_hex = $2)
		FOR NO KEY UPDATE`, spec.AgentID, spec.SerialHex).Scan(&agentID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errors.New("không có chứng chỉ nào khớp")
	}
	if err != nil {
		return nil, fmt.Errorf("khoá Agent để thu hồi chứng chỉ: %w", err)
	}
	var now time.Time
	if err := tx.QueryRowContext(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
		return nil, fmt.Errorf("đọc giờ thu hồi: %w", err)
	}
	revoked, err := revokeAgentCertificates(ctx, tx, agentID, spec.SerialHex, now)
	if err != nil {
		return nil, err
	}
	if len(revoked) == 0 {
		// Đã thu hồi là kết quả hợp lệ. Agent không có chứng chỉ báo lỗi CLI.
		var exists bool
		if err := tx.QueryRowContext(ctx, `
			SELECT EXISTS (SELECT 1 FROM agent_certificate WHERE agent_id = $1 AND ($2 = '' OR serial_hex = $2))`,
			agentID, spec.SerialHex).Scan(&exists); err != nil {
			return nil, fmt.Errorf("tìm chứng chỉ: %w", err)
		}
		if !exists {
			return nil, errors.New("không có chứng chỉ nào khớp")
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit thu hồi: %w", err)
	}
	return revoked, nil
}

// revokeAgentCertificates thu hồi chứng chỉ chưa thu hồi của Agent đã được
// bên gọi khoá trong tx. serial rỗng chọn mọi chứng chỉ của Agent, now là
// giờ quyết định từ DB. Trả các chứng chỉ vừa đổi hoặc lỗi cần rollback.
// Giữ khoá chứng chỉ trước bộ đếm. Giao dịch sau chỉ cấp số sau giao dịch
// trước commit, nên Gateway có thể tiến after_seq qua từng trang.
func revokeAgentCertificates(ctx context.Context, tx *sql.Tx, agentID uuid.UUID, serial string, now time.Time) ([]RevokedCertificate, error) {
	rows, err := tx.QueryContext(ctx, `
		WITH locked AS MATERIALIZED (
			SELECT serial_hex FROM agent_certificate
			WHERE agent_id = $1 AND ($2 = '' OR serial_hex = $2) AND revoked_at IS NULL
			ORDER BY serial_hex FOR UPDATE
		), numbered AS (
			SELECT serial_hex, row_number() OVER (ORDER BY serial_hex) AS ordinal FROM locked
		), reserved AS (
			UPDATE certificate_revocation_clock SET last_seq = last_seq + (SELECT count(*) FROM locked)
			WHERE singleton AND EXISTS (SELECT 1 FROM locked)
			RETURNING last_seq - (SELECT count(*) FROM locked) AS base
		)
		UPDATE agent_certificate c SET revoked_at = $3, revocation_seq = reserved.base + numbered.ordinal
		FROM numbered CROSS JOIN reserved WHERE c.serial_hex = numbered.serial_hex
		RETURNING c.serial_hex, c.agent_id, c.revocation_seq`, agentID, serial, now)
	if err != nil {
		return nil, fmt.Errorf("thu hồi chứng chỉ: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var revoked []RevokedCertificate
	for rows.Next() {
		var r RevokedCertificate
		if err := rows.Scan(&r.SerialHex, &r.AgentID, &r.RevocationSeq); err != nil {
			return nil, fmt.Errorf("đọc chứng chỉ thu hồi: %w", err)
		}
		revoked = append(revoked, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("thu hồi chứng chỉ: %w", err)
	}
	return revoked, nil
}

// ListRevokedCertificates trả một trang danh sách chứng chỉ đã thu hồi, tăng
// dần theo revocation_seq, từ sau mốc after_seq (06.11, "Danh sách thu hồi ở
// Gateway"). Gateway gọi định kỳ để làm mới danh sách giữ trong bộ nhớ.
//
// Tham số:
//   - ctx: hạn chờ do Gateway đặt.
//   - req: after_seq (0 = từ đầu) và page_size (0 = mặc định 1000, tối đa 1000).
//
// Trả trang kết quả: last_seq là revocation_seq lớn nhất trong trang (bằng
// after_seq khi trang rỗng), has_more khi còn dòng sau trang này. Lỗi
// INVALID_ARGUMENT khi after_seq hay page_size âm; INTERNAL khi database lỗi.
func (s *service) ListRevokedCertificates(ctx context.Context, req *amv1.ListRevokedCertificatesRequest) (*amv1.ListRevokedCertificatesResponse, error) {
	if req.GetAfterSeq() < 0 || req.GetPageSize() < 0 {
		return nil, status.Error(codes.InvalidArgument, "after_seq và page_size không được âm")
	}
	pageSize := int(req.GetPageSize())
	switch {
	case pageSize == 0:
		pageSize = defaultRevokedPageSize
	case pageSize > maxRevokedPageSize:
		pageSize = maxRevokedPageSize
	}

	// Lấy thừa một dòng: có dòng đó thì còn trang sau (has_more).
	rows, err := s.db.QueryContext(ctx, `
SELECT serial_hex, revocation_seq
FROM agent_certificate
WHERE revocation_seq > $1
ORDER BY revocation_seq
LIMIT $2`, req.GetAfterSeq(), pageSize+1)
	if err != nil {
		s.opts.Log.ErrorContext(ctx, "đọc danh sách thu hồi", "err", err)
		return nil, status.Error(codes.Internal, "không đọc được danh sách thu hồi")
	}
	defer func() { _ = rows.Close() }()
	resp := &amv1.ListRevokedCertificatesResponse{LastSeq: req.GetAfterSeq()}
	for rows.Next() {
		c := &amv1.RevokedCertificate{}
		if err := rows.Scan(&c.SerialHex, &c.RevocationSeq); err != nil {
			s.opts.Log.ErrorContext(ctx, "đọc danh sách thu hồi", "err", err)
			return nil, status.Error(codes.Internal, "không đọc được danh sách thu hồi")
		}
		if len(resp.Certificates) == pageSize {
			resp.HasMore = true
			break
		}
		resp.Certificates = append(resp.Certificates, c)
		resp.LastSeq = c.RevocationSeq
	}
	if err := rows.Err(); err != nil {
		s.opts.Log.ErrorContext(ctx, "đọc danh sách thu hồi", "err", err)
		return nil, status.Error(codes.Internal, "không đọc được danh sách thu hồi")
	}
	return resp, nil
}
