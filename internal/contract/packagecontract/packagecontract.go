// Package packagecontract giữ phần hợp đồng của gói cập nhật mà .proto không mô
// tả được. Server, agent giả lập và công cụ ký cùng dùng một mã ở đây, nên
// không bên nào tự khai báo lại (ADR 0003):
//
//   - Tải gói (agent ↔ Agent Gateway, LLD 06.1, "Một cổng cho đăng ký, phiên và
//     tải gói"; 06.20 mục 9.6): đường dẫn của một gói và ý nghĩa của các mã trả,
//     vì tải gói là HTTP chứ không phải gRPC. Nằm ở tệp này.
//   - Chỗ của một gói trong kho (Update Service ghi, Agent Gateway đọc, 06.20 mục
//     3): StoreDir, cũng ở tệp này.
//   - Tệp .edrpkg (06.20 mục 4): cách tách phần đầu, kiểm chữ ký số và ký ở
//     format.go; luật của manifest ở manifest.go; lý do từ chối ở reject.go; số
//     phiên bản ở version.go.
//   - Khoá công khai đang tin (06.20 mục 5): keys.go.
package packagecontract

import (
	"net/http"
	"net/url"
	"path"
)

// servePrefix là phần đầu chung của mọi đường dẫn tải gói trên cổng agent. Đoạn
// ngay sau nó là loại gói.
const servePrefix = "/pkg/"

// ServedKinds trả các loại gói mà Agent tải được, mỗi loại một tuyến trên cổng
// agent. Không có KindRules: gói luật chỉ dùng ở server (06.20 mục 9.6). Mỗi lần
// gọi trả một slice mới.
func ServedKinds() []Kind {
	return []Kind{KindAgent, KindContent}
}

// ServePattern trả mẫu đường dẫn mà Gateway đăng ký với http.ServeMux cho một
// loại gói: "GET /pkg/<kind>/{version}/{file}". ServeMux nhận cả HEAD cho mẫu GET.
//
// kind: một loại trong ServedKinds.
func ServePattern(kind Kind) string {
	return http.MethodGet + " " + servePrefix + string(kind) + "/{version}/{file}"
}

// Mã trả của tải gói ngoài các mã của http.ServeContent (200, 206, 416) và
// 404 cho gói không có (06.1, "Một cổng cho đăng ký, phiên và tải gói").
const (
	// StatusNoAgentCertificate: kết nối không có chứng chỉ agent đã xác
	// minh; chỉ được gọi Enroll.
	StatusNoAgentCertificate = http.StatusUnauthorized
	// StatusCertRevoked: chứng chỉ agent đã bị thu hồi. Agent dừng, không
	// thử lại: xử lý như lệnh huỷ đăng ký (04.3 mục 9.7 bước 4).
	StatusCertRevoked = http.StatusForbidden
	// StatusBusy: Gateway tạm thời không phục vụ được (chưa nạp hoặc không
	// làm mới được danh sách thu hồi), hoặc đã đủ lượt tải cùng lúc (06.21 mục
	// 11); kèm header Retry-After (giây). Agent chờ đúng số đó rồi thử lại, tải
	// tiếp từ phần đã có.
	StatusBusy = http.StatusServiceUnavailable
)

// Ref chỉ một tệp Agent tải được: loại gói, phiên bản và tên tệp.
type Ref struct {
	// Kind: loại gói, một trong ServedKinds; là đoạn sau "/pkg/".
	Kind Kind
	// Version: phiên bản gói, ví dụ 1.1.0; là một đoạn đường dẫn.
	Version Version
	// File: tên tệp trong gói, ví dụ "edr-agent.msi", hoặc ManifestFileName để
	// lấy phần đầu có chữ ký số; là một đoạn đường dẫn.
	File string
}

// URLPath dựng đường dẫn của tệp trên cổng agent, đúng khuôn của ServePattern.
//
// Trả "/pkg/<kind>/<version>/<file>". Tên tệp được mã hoá URL để một ký tự như
// "/" trong tên không đổi nghĩa đường dẫn; loại và phiên bản vốn chỉ có chữ
// thường, chữ số và dấu chấm.
func (r Ref) URLPath() string {
	return servePrefix + string(r.Kind) + "/" + r.Version.String() + "/" + url.PathEscape(r.File)
}

// StoreDir trả thư mục của một gói dùng được, tính từ gốc kho package-store
// (06.20 mục 3): "agent/1.1.0", "content/2026.112.1" hay
// "rules/windows-co-ban/3.0.0". Trong đó có ManifestFileName và từng tệp của gói.
// Update Service ghi, Agent Gateway đọc, nên cả hai lấy đường dẫn ở đây.
//
// kind: loại gói. name: tên gói luật (Manifest.Name); rỗng ở hai loại kia.
// version: dạng chữ của phiên bản (Version.String). Là chuỗi vì Update Service giữ
// phiên bản ở dạng chữ trong database.
//
// Hàm chỉ nối chuỗi, không kiểm: "../x" ở name hay version cho ra đường dẫn ở chỗ
// khác. Tham số vì vậy phải lấy từ một manifest đã qua Header.Verify, từ dòng database
// do manifest đó sinh ra, hoặc từ giá trị của ParseVersion.
func StoreDir(kind Kind, name, version string) string {
	// path.Join bỏ đoạn rỗng, nên name rỗng không để lại "//".
	return path.Join(string(kind), name, version)
}
