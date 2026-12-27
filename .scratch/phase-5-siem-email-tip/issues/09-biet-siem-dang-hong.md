# 09: Biết SIEM đang hỏng

**What to build:** SIEM ngừng quá 15 phút thì SOC Analyst thấy một cảnh báo hệ thống. Mở trang Tích hợp, người dùng Read-only cũng biết nó hỏng từ lúc nào, vì sao và còn bao nhiêu bản tin chờ. Xem [spec Phase 5](../spec.md), nhu cầu 20, 21, mục Cảnh báo hệ thống.

**Blocked by:** [07 · SIEM hỏng rồi chạy lại thì không sót](07-siem-hong-roi-chay-lai-khong-sot.md)

**Status:** ready-for-agent

- [x] Trang Tích hợp có trạng thái, giờ gửi được gần nhất, lỗi gần nhất, số bản tin chờ và bản tin chờ cũ nhất. Cả ba vai trò xem được.
- [x] Hỏng dưới 15 phút thì không có cảnh báo. Quá 15 phút thì có đúng một cảnh báo mức Trung bình. Bản tin chờ cũ quá 5 ngày thì có cảnh báo mức Cao.
- [x] SIEM đang tắt thì không bị coi là hỏng.
- [x] SIEM chập chờn không sinh một loạt cảnh báo.
- [x] Cảnh báo đi qua outbox, cùng giao dịch với lần đổi trạng thái. Giết Integration Service ở giữa thì không mất và không thành hai cảnh báo.
- [x] Mọi tài khoản thấy cảnh báo này, kể cả tài khoản giới hạn nhóm.
- [x] Các mốc thời gian được thử bằng đồng hồ tiêm vào, không chờ thật.
- [x] SIEM không đóng theo yêu cầu cũng bị coi là hỏng. Bản tin chờ đã bị topic xoá thì có cảnh báo mức Cao (06.22 mục 8).
- [x] Lần gửi lại đã huỷ hay đã hỏng không làm sinh hay làm mất cảnh báo tồn (06.22 mục 8).
- [x] Đổi cùng mã: bảng cảnh báo hệ thống ở [06.19](../../../docs/06-thiet-ke-chi-tiet/19-alert-management.md) mục 3.2.

**Kết quả (28/12/2026):** Đã viết vòng theo dõi (`siem/watch.go`), vòng đưa cảnh báo hệ thống lên topic (`siem/publish.go`), hai loại cảnh báo trong `alertcontract`, xem chung cho tài khoản giới hạn nhóm ở Alert Management, `down_since` và `stale` từ gRPC tới trang Tích hợp. Migration `00001` của Integration Service được sửa tại chỗ (thêm `siem_status.fault`) vì chưa có trên `main`; database đã chạy bản cũ phải tạo lại. Khác LLD bản trước ở bảy điểm, ghi ở dòng thay đổi ticket 09 của [06.22](../../../docs/06-thiet-ke-chi-tiet/22-integration-service.md). Topic bị tạo lại trong lúc SIEM tắt không sinh cảnh báo (06.22 mục 8: SIEM tắt thì không xét). Các ô đã tick kiểm bằng test tích hợp `test/integration/integrationservice` và `test/integration/alertmanagement` (PostgreSQL, Redpanda và máy chủ TLS chạy trong test, mốc giờ do đồng hồ test đẩy; ca giết dùng SIGKILL lên một tiến trình gửi riêng, không phải container) và test vitest, Playwright của Console với API giả. **Chưa chạy `lab-smoke`:** phần mới của nó (dừng bộ nhận, trang nói hỏng, cảnh báo hệ thống đi qua ACL Redpanda thật tới Alert Management, số chờ về 0) mới kiểm `bash -n`; CI chạy.

**SIEM hỏng mà không có cảnh báo** (06.22 việc mở 6–9): Integration Service hay PostgreSQL của nó ngừng; hỏng từng đợt dưới 15 phút xen giữa các lần khoẻ đủ 5 phút; SIEM nhận, đóng sạch rồi bỏ dòng; SIEM chậm nhưng còn tiến, trước mốc 5 ngày.
