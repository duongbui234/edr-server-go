package packagecontract

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// ServerVersion là số phiên bản của EDR Server đang chạy (06.20 mục 4.4). Gói có
// min_server_version lớn hơn số này thì bị từ chối. Số giữa tăng khi xong một
// phase, số cuối tăng khi phát hành bản sửa.
//
// Hằng nằm trong mã vì image được dựng thẳng từ mã nguồn, không có bước nào
// truyền số phiên bản vào. Đổi số ở đây là đổi cho mọi binary của repo.
const ServerVersion = "0.6.0"

// maxVersionNumber là trần của từng số trong một phiên bản: sáu chữ số, đủ cho
// bộ nhận diện đánh số theo ngày như 2026.112.1.
const maxVersionNumber = 999_999

// Version là phiên bản dạng ba số, ví dụ 1.1.0 hay 2026.112.1 (06.20 mục 4.2).
// Dùng chung cho phiên bản của gói và phiên bản của EDR Server. So bằng ==
// được, và Compare so theo số chứ không theo chữ: 1.10.0 mới hơn 1.9.0.
type Version [3]uint32

// ParseVersion đọc một phiên bản dạng chữ.
//
// text: chữ đọc từ manifest đã kiểm chữ ký số, hoặc từ tham số dòng lệnh của
// công cụ ký.
//
// Trả phiên bản; lỗi khi không phải đúng ba số cách nhau bằng dấu chấm, một số
// lớn hơn 999.999, hoặc có số 0 thừa ở đầu. Cấm số 0 thừa để mỗi phiên bản chỉ
// có một cách viết: nó là tên thư mục trong kho và là khoá trong database, nên
// "1.01.0" và "1.1.0" không được là hai gói khác nhau.
func ParseVersion(text string) (Version, error) {
	parts := strings.Split(text, ".")
	if len(parts) != len(Version{}) {
		return Version{}, fmt.Errorf("phiên bản %q phải là ba số cách nhau bằng dấu chấm", text)
	}
	var version Version
	for i, part := range parts {
		// ParseUint nhận base 10 và không nhận dấu "+", "-" hay khoảng trắng.
		number, err := strconv.ParseUint(part, 10, 32)
		if err != nil || number > maxVersionNumber {
			return Version{}, fmt.Errorf("phiên bản %q: %q không phải số từ 0 tới %d", text, part, maxVersionNumber)
		}
		if len(part) > 1 && part[0] == '0' {
			return Version{}, fmt.Errorf("phiên bản %q: %q có số 0 thừa ở đầu", text, part)
		}
		version[i] = uint32(number)
	}
	return version, nil
}

// String trả dạng chữ duy nhất của phiên bản, ParseVersion đọc lại được.
func (v Version) String() string {
	return fmt.Sprintf("%d.%d.%d", v[0], v[1], v[2])
}

// Compare so hai phiên bản theo thứ tự số, từ trái sang.
//
// other: phiên bản đem so.
//
// Trả số âm khi v cũ hơn other, 0 khi bằng, số dương khi v mới hơn.
func (v Version) Compare(other Version) int {
	return slices.Compare(v[:], other[:])
}
