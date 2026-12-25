package agentsim

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"

	"google.golang.org/protobuf/proto"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
)

// Tệp này giữ ba mục policy về tệp (LLD 9.4 mục 3): loại trừ quét, chặn ứng dụng, ngoại lệ tệp. Mỗi quyết định đọc
// danh sách từ đĩa ngay lúc đó, không ai giữ bản chụp: lần quét dài vài giờ mà dùng danh sách cũ thì cách ly lại đúng
// tệp vừa được khôi phục.

// prepareFileSection trả policySection.prepare của một mục về tệp: chỉ kiểm nội dung. Phần ghi chung của
// savePolicySection đã đủ, vì mọi nơi dùng đều đọc lại từ đĩa.
//
// Tham số:
//   - check: đọc và kiểm nội dung; lỗi thì mục báo INVALID_CONTENT.
func prepareFileSection[M any](check func([]byte) (M, error)) func([]byte) (func(context.Context, *sql.Tx) error, error) {
	return func(content []byte) (func(context.Context, *sql.Tx) error, error) {
		if _, err := check(content); err != nil {
			return nil, err
		}
		return func(context.Context, *sql.Tx) error { return nil }, nil
	}
}

// parseExclusions đọc nội dung mục SCAN_EXCLUSIONS. Trả lỗi khi không giải mã được, đường dẫn không ở dạng chuẩn,
// mã băm sai độ dài, hoặc danh sách không tăng dần.
func parseExclusions(content []byte) (*uplinkv1.ScanExclusionsV1, error) {
	var list uplinkv1.ScanExclusionsV1
	if err := proto.Unmarshal(content, &list); err != nil {
		return nil, fmt.Errorf("giải mã loại trừ quét: %w", err)
	}
	return &list, errors.Join(checkPaths(list.GetFolders()), checkPaths(list.GetFiles()), checkHashes(list.GetSha256()))
}

// parseBlocks đọc nội dung mục APP_BLOCKS. Lỗi như parseExclusions.
func parseBlocks(content []byte) (*uplinkv1.AppBlocksV1, error) {
	var list uplinkv1.AppBlocksV1
	if err := proto.Unmarshal(content, &list); err != nil {
		return nil, fmt.Errorf("giải mã chặn ứng dụng: %w", err)
	}
	return &list, errors.Join(checkPaths(list.GetFiles()), checkHashes(list.GetSha256()))
}

// parseExceptions đọc nội dung mục FILE_EXCEPTIONS. Lỗi như parseExclusions.
func parseExceptions(content []byte) (*uplinkv1.FileExceptionsV1, error) {
	var list uplinkv1.FileExceptionsV1
	if err := proto.Unmarshal(content, &list); err != nil {
		return nil, fmt.Errorf("giải mã ngoại lệ tệp: %w", err)
	}
	return &list, checkHashes(list.GetSha256())
}

// checkPaths kiểm danh sách đường dẫn đúng như hợp đồng hứa: tuyệt đối, ở dạng chuẩn, tăng dần theo byte, không trùng.
// Sai là bên gửi hỏng, và mục sai dạng thì nằm trong danh sách mà không bao giờ khớp, nên Agent từ chối cả bản.
func checkPaths(paths []string) error {
	for i, path := range paths {
		if clean, err := cleanDiskPath(path); err != nil || clean != path {
			return fmt.Errorf("đường dẫn %q không ở dạng chuẩn", path)
		}
		if i > 0 && path <= paths[i-1] {
			return fmt.Errorf("danh sách đường dẫn không tăng dần ở %q", path)
		}
	}
	return nil
}

// checkHashes kiểm danh sách SHA-256: mỗi mã 32 byte, tăng dần, không trùng.
func checkHashes(hashes [][]byte) error {
	for i, h := range hashes {
		if len(h) != 32 {
			return fmt.Errorf("mã SHA-256 thứ %d dài %d byte", i+1, len(h))
		}
		if i > 0 && bytes.Compare(h, hashes[i-1]) <= 0 {
			return fmt.Errorf("danh sách SHA-256 không tăng dần ở mã thứ %d", i+1)
		}
	}
	return nil
}

// sectionContent đọc nội dung đang dùng của một mục, rỗng khi chưa áp bản nào. Trả lỗi khi đọc tệp lỗi.
func sectionContent(ctx context.Context, q sqlReader, section uplinkv1.PolicySection) ([]byte, error) {
	var content []byte
	err := q.QueryRowContext(ctx, `SELECT content FROM policy_section WHERE section = ?`, int32(section)).Scan(&content)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("đọc policy đang dùng: %w", err)
	}
	return content, nil
}

// using đọc và giải mã bản đang dùng của một mục bằng parse. Bản trên đĩa đã qua parse lúc áp, nên lỗi ở đây là lỗi
// đọc tệp.
func using[M any](ctx context.Context, q sqlReader, section uplinkv1.PolicySection, parse func([]byte) (M, error)) (M, error) {
	content, err := sectionContent(ctx, q, section)
	if err != nil {
		var none M
		return none, err
	}
	return parse(content)
}

// excludedPath cho biết tệp có tên thật real có được loại trừ theo đường dẫn không. Xét trước khi đọc tệp (mục 3.2).
// Trả lỗi khi đọc tệp trạng thái lỗi.
func excludedPath(ctx context.Context, q sqlReader, real string) (bool, error) {
	list, err := using(ctx, q, uplinkv1.PolicySection_POLICY_SECTION_SCAN_EXCLUSIONS, parseExclusions)
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(list.GetFiles(), func(entry string) bool { return sameFile(entry, real) }) ||
		slices.ContainsFunc(list.GetFolders(), func(entry string) bool { return inFolder(entry, real) }), nil
}

// allowedHash cho biết nội dung có mã sum có được để yên không: có ngoại lệ trên Máy này, hoặc bị loại trừ theo
// SHA-256. Xét ngay trước khi cách ly (mục 3.2).
//
// Tham số:
//   - sum: mã hex; rỗng khi chưa tính được, lúc đó không khớp gì.
//
// Trả lỗi khi đọc tệp trạng thái lỗi.
func allowedHash(ctx context.Context, q sqlReader, sum string) (bool, error) {
	excepted, err := exceptedHash(ctx, q, sum)
	if err != nil || excepted {
		return excepted, err
	}
	list, err := using(ctx, q, uplinkv1.PolicySection_POLICY_SECTION_SCAN_EXCLUSIONS, parseExclusions)
	return containsHash(list.GetSha256(), sum), err
}

// exceptedHash cho biết mã sum (hex) có trong danh sách ngoại lệ tệp đang dùng không. Lệnh khôi phục chỉ xét danh sách
// này, không xét loại trừ. Trả lỗi khi đọc tệp trạng thái lỗi.
func exceptedHash(ctx context.Context, q sqlReader, sum string) (bool, error) {
	list, err := using(ctx, q, uplinkv1.PolicySection_POLICY_SECTION_FILE_EXCEPTIONS, parseExceptions)
	return containsHash(list.GetSha256(), sum), err
}

// containsHash cho biết list có mã sum (hex) không.
func containsHash(list [][]byte, sum string) bool {
	return slices.ContainsFunc(list, func(h []byte) bool { return hex.EncodeToString(h) == sum })
}

// simAgentFolder là nơi cài EDR Agent trên đĩa giả. Tệp trong đó không bao giờ bị chặn (Đ4).
const simAgentFolder = `C:\Program Files\EDR Agent`

// simSystemFolder là thư mục hệ thống của Windows trên đĩa giả. Chỉ đúng ổ C: người dùng thường tự tạo được
// `D:\Windows\System32`, nên nhận mọi ổ thì họ có chỗ để chạy chương trình bị cấm.
const simSystemFolder = `C:\Windows\System32`

// neverBlocked là các tệp trong simSystemFolder mà Windows cần để khởi động (mục 3.2). Chặn nhầm một tệp thì Máy
// không lên được và không còn Agent nào để nhận policy sửa lại.
var neverBlocked = []string{"smss.exe", "csrss.exe", "wininit.exe", "winlogon.exe", "services.exe", "lsass.exe",
	"svchost.exe", "LogonUI.exe", "userinit.exe", "dwm.exe", "fontdrvhost.exe"}

// protectedImage cho biết tệp có tên thật real có thuộc nhóm không bao giờ bị chặn không.
func protectedImage(real string) bool {
	return inFolder(simAgentFolder, real) ||
		slices.ContainsFunc(neverBlocked, func(name string) bool { return sameFile(simSystemFolder+`\`+name, real) })
}

// Hai giá trị của AppBlockMatchV1.kind.
const (
	blockByFile   = "file"
	blockBySHA256 = "sha256"
)

// blockingEntry tìm mục policy cấm chạy tệp image (mục 7 bước 11, 12): so đường dẫn thật trước, rồi SHA-256.
//
// Không xét phần mở rộng: Windows tạo được tiến trình từ tệp .com hay .scr, nên chỉ nhìn .exe thì đổi tên là lách được.
//
// Trả nil khi được chạy, gồm cả tệp không bao giờ chặn, và tệp bị khoá nên không đọc được để tính mã. attempts của kết quả chưa điền. Lỗi khi đọc tệp trạng thái lỗi.
func blockingEntry(ctx context.Context, q sqlReader, image diskNode) (*uplinkv1.AppBlockMatchV1, error) {
	if protectedImage(image.path) {
		return nil, nil
	}
	list, err := using(ctx, q, uplinkv1.PolicySection_POLICY_SECTION_APP_BLOCKS, parseBlocks)
	if err != nil {
		return nil, err
	}
	if i := slices.IndexFunc(list.GetFiles(), func(entry string) bool { return sameFile(entry, image.path) }); i >= 0 {
		return &uplinkv1.AppBlockMatchV1{Kind: blockByFile, Value: list.GetFiles()[i]}, nil
	}
	if sum := image.hash(); containsHash(list.GetSha256(), sum) {
		return &uplinkv1.AppBlockMatchV1{Kind: blockBySHA256, Value: sum}, nil
	}
	return nil, nil
}

// PolicyFailures là vai lỗi của từng mục (EDR_AGENT_SIM_POLICY_FAIL): mục nào có tên thì mọi lần áp báo lý do đó và
// giữ bản cũ, mục khác áp bình thường.
type PolicyFailures map[uplinkv1.PolicySection]uplinkv1.PolicyFailure

// UnmarshalText đọc dạng "app_blocks:engine,file_exceptions:storage". Tên mục và lý do giống tên server lưu. Trả lỗi
// khi có tên lạ, để gõ sai không âm thầm thành Agent bình thường.
func (f *PolicyFailures) UnmarshalText(text []byte) error {
	out := PolicyFailures{}
	for pair := range strings.SplitSeq(string(text), ",") {
		name, reason, _ := strings.Cut(pair, ":")
		section, known := uplinkv1.PolicySection_value["POLICY_SECTION_"+strings.ToUpper(name)]
		failure, valid := uplinkv1.PolicyFailure_value["POLICY_FAILURE_"+strings.ToUpper(reason)]
		if !known || section == 0 || !valid || failure == 0 {
			return fmt.Errorf("vai lỗi %q sai, viết như app_blocks:engine; lý do là storage, engine hoặc invalid_content", pair)
		}
		out[uplinkv1.PolicySection(section)] = uplinkv1.PolicyFailure(failure)
	}
	*f = out
	return nil
}

// apply đặt các vai lỗi vào support. Mục không có tên thì theo vai chung support đang có.
func (f PolicyFailures) apply(support *PolicySupport) {
	if len(f) == 0 {
		return
	}
	general := support.Fail
	support.Fail = func(section uplinkv1.PolicySection) uplinkv1.PolicyFailure {
		if reason, named := f[section]; named || general == nil {
			return reason // UNSPECIFIED, tức áp bình thường, khi mục không có tên và không có vai chung.
		}
		return general(section)
	}
}
