// Mã và tên dùng chung cho danh sách và bộ lọc Sự kiện (06.4 mục 3).
export const phase2EventClasses: Readonly<Record<number, string>> = {
  1001: "Tạo tệp",
  1005: "Nạp DLL",
  1006: "Tạo tác vụ theo lịch",
  1007: "Tiến trình",
  // Detection Finding: cả cảnh báo tại máy (ALERT) và can thiệp Agent (SCAN); hợp đồng đọc chưa có
  // luồng để tách hai mục lọc (06.4 việc mở 13).
  2004: "Phát hiện",
  4001: "Kết nối mạng",
  5001: "Bản kê cách ly", // Device Inventory Info; kho chỉ giữ số đếm, danh sách ở trang Máy (LLD 9.4 mục 8.2).
  6002: "Vòng đời Agent", // Application Lifecycle; hiện chỉ có tin Agent tự gỡ (LLD 9.7 mục 8.5).
  6007: "Quét",
  // File Remediation Activity gồm cách ly, khôi phục và xoá tệp (06.4 mục 3), nên dùng tên chung.
  7002: "Khắc phục tệp",
  201004: "Tạo dịch vụ Windows",
};
