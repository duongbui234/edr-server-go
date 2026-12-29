// Package packagecontract giữ phần hợp đồng của gói cập nhật mà .proto không mô
// tả được. Server, agent giả lập và công cụ ký cùng dùng một mã ở đây, nên
// không bên nào tự khai báo lại (ADR 0003):
//
//   - Tải gói (agent ↔ Agent Gateway, LLD 06.1, "Một cổng cho đăng ký, phiên và
//     tải gói"): đường dẫn của một gói và ý nghĩa của các mã trả, vì tải gói là
//     HTTP chứ không phải gRPC. Nằm ở tệp này.
//   - Tệp .edrpkg (06.20 mục 4): cách tách phần đầu, kiểm chữ ký số và ký ở
//     format.go; luật của manifest ở manifest.go; lý do từ chối ở reject.go; số
//     phiên bản ở version.go.
//   - Khoá công khai đang tin (06.20 mục 5): keys.go.
package packagecontract

import (
	"net/http"
	"net/url"
)

// AgentPathPrefix là tiền tố đường dẫn của gói cài và gói cập nhật agent:
// "/pkg/agent/<version>/<file>". Đoạn "agent" để chỗ cho loại gói khác
// (gói luật, gói ML…) sau này dưới /pkg/.
const AgentPathPrefix = "/pkg/agent/"

// AgentServePattern là mẫu đường dẫn Gateway đăng ký với http.ServeMux.
// ServeMux nhận cả HEAD cho mẫu GET.
const AgentServePattern = "GET " + AgentPathPrefix + "{version}/{file}"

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
	// làm mới được danh sách thu hồi); kèm header Retry-After (giây). Agent
	// chờ rồi thử lại, tải tiếp từ phần đã có.
	StatusBusy = http.StatusServiceUnavailable
)

// Ref chỉ một gói agent: phiên bản và tên tệp trong phiên bản đó.
type Ref struct {
	// Version: phiên bản gói, ví dụ "1.0.0"; là một đoạn đường dẫn.
	Version string
	// File: tên tệp, ví dụ "edr-agent.msi"; là một đoạn đường dẫn.
	File string
}

// URLPath dựng đường dẫn của gói trên cổng agent.
//
// Trả "/pkg/agent/<version>/<file>", từng đoạn được mã hoá URL, để một ký tự
// như "/" trong tên không đổi nghĩa đường dẫn.
func (r Ref) URLPath() string {
	return AgentPathPrefix + url.PathEscape(r.Version) + "/" + url.PathEscape(r.File)
}
