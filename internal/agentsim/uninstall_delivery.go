package agentsim

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"errors"
	"math"

	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/uplinkcontract"
)

// reconcileUninstallSecret nhận metadata của phiên s qua mTLS. Khi có
// offer đúng phiên bản, lưu trước rồi mới báo STORED. Báo LOST chỉ khi đã
// xác định thiếu phiên bản server đã xác nhận. Lỗi đọc hoặc ghi trả lỗi
// và không gửi báo cáo suy đoán. Gateway đóng phiên trước khi nhận báo cáo
// thì trả lý do đóng (Session.send), để vòng gửi biết nối lại hay dừng.
func (s *Session) reconcileUninstallSecret(ctx context.Context) error {
	meta := s.Hello.GetUninstallSecretSession()
	if meta == nil || meta.GetState() == uplink.UninstallSecretState_UNINSTALL_SECRET_STATE_DEFERRED && meta.GetSecretVersion() == 0 {
		return nil
	}
	version := meta.GetSecretVersion()
	if version == 0 || version > math.MaxInt64 {
		return errors.New("cổng Agent trả phiên bản bí mật mã gỡ sai dạng")
	}
	report := &uplink.UninstallSecretReport{SecretVersion: version}
	switch meta.GetState() {
	case uplink.UninstallSecretState_UNINSTALL_SECRET_STATE_PENDING:
		expired := s.limitReply()
		frame, err := s.frames.wait(s.frames.offers)
		if expired() {
			err = ErrReplyTimeout
		}
		offer := frame.GetUninstallSecretOffer()
		defer clear(offer.GetSecret()) // Bí mật dạng rõ được xoá ở mọi nhánh thoát.
		if err != nil {
			return err
		}
		if offer.GetSecretVersion() != version || len(offer.GetSecret()) != uplinkcontract.UninstallSecretBytes {
			return errors.New("cổng Agent gửi offer mã gỡ sai dạng")
		}
		if err := s.st.saveUninstallSecret(ctx, int64(version), offer.GetSecret()); err != nil { // #nosec G115 -- Đã kiểm version.
			return err
		}
		report.Kind = uplink.UninstallSecretReportKind_UNINSTALL_SECRET_REPORT_KIND_STORED
	case uplink.UninstallSecretState_UNINSTALL_SECRET_STATE_ACKNOWLEDGED:
		var storedVersion sql.NullInt64
		if err := s.st.db.QueryRowContext(ctx, "SELECT uninstall_secret_version FROM identity WHERE id = 1").Scan(&storedVersion); err != nil {
			return errors.New("không đọc được trạng thái mã gỡ của Agent giả lập")
		}
		if storedVersion.Valid && storedVersion.Int64 == int64(version) { // #nosec G115 -- Đã kiểm version.
			return nil
		}
		report.Kind = uplink.UninstallSecretReportKind_UNINSTALL_SECRET_REPORT_KIND_LOST
	case uplink.UninstallSecretState_UNINSTALL_SECRET_STATE_LOST:
		return nil
	default:
		return errors.New("cổng Agent trả trạng thái mã gỡ sai dạng")
	}
	return s.send(&uplink.AgentFrame{Body: &uplink.AgentFrame_UninstallSecretReport{UninstallSecretReport: report}})
}

// saveUninstallSecret lưu value và version vừa kiểm từ offer vào SQLite
// của Agent s. ctx kiểm hạn chờ. Lưu lặp đúng bản là thành công; sai
// phiên bản, khác giá trị hay lỗi đĩa giữ nguyên dữ liệu trước đó.
func (s *State) saveUninstallSecret(ctx context.Context, version int64, value []byte) error {
	tx, err := s.db.BeginTx(ctx, nil)
	saveError := errors.New("không lưu được bí mật mã gỡ của Agent giả lập")
	if err != nil {
		return saveError
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `
		UPDATE identity SET uninstall_secret_version = ?, uninstall_secret = ?
		WHERE id = 1 AND uninstall_secret_version IS NULL`, version, value); err != nil {
		return saveError
	}
	var storedVersion int64
	var stored []byte
	if err := tx.QueryRowContext(ctx, `
		SELECT uninstall_secret_version, uninstall_secret FROM identity WHERE id = 1`).Scan(&storedVersion, &stored); err != nil {
		return saveError
	}
	defer clear(stored)
	if storedVersion != version || subtle.ConstantTimeCompare(stored, value) != 1 {
		return errors.New("offer mã gỡ khác dữ liệu đã lưu")
	}
	if err := tx.Commit(); err != nil {
		return saveError
	}
	return nil
}
