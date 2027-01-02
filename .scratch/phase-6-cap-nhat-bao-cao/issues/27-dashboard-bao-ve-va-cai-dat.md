# 27: Dashboard: tình trạng bảo vệ và cài đặt Agent

**What to build:** Mở Dashboard là thấy bao nhiêu Máy đạt, không đạt, chưa biết, Agent đang ở phiên bản nào và nâng cấp tới đâu. Bấm vào số nào thì mở đúng danh sách của số đó. Xem [spec Phase 6](../spec.md), nhu cầu 57, 58, 62–64, 67.

**Blocked by:** [26 · Máy đạt, không đạt và chưa biết](26-may-dat-khong-dat-chua-biet.md)

**Status:** ready-for-agent

- [ ] Lọc theo nhóm Máy; mỗi khối ghi giờ của số liệu; tự làm mới mỗi phút.
- [ ] Số dòng của danh sách mở ra bằng đúng con số vừa bấm khi dữ liệu đứng yên.
- [ ] Dừng Agent Management: chỉ khối của nó báo lỗi, trang vẫn dùng được.
- [ ] Người bị giới hạn nhóm chỉ thấy số của nhóm mình.
- [ ] Đăng nhập xong vẫn vào trang Cảnh báo.
- [ ] Tự làm mới không kéo dài phiên của người đã bỏ máy.

**Thêm theo ticket 25, đã duyệt (tự duyệt, 02/01/2027).** Thiết kế ở [LLD 9.14](../../../docs/06-thiet-ke-chi-tiet/09-14-dashboard-va-so-lieu-theo-ngay.md) mục 4, 7, 9.3, 11, 12, 13.

- [ ] `GetMachineSummary` đếm cả hai khối bằng một câu, trên đúng chuỗi phép nối của ticket 26. Mỗi con số mở danh sách theo bảng ở mục 7. Ca 8, 9, 31.
- [ ] Mỗi tiến trình chạy tối đa hai câu đếm dashboard cùng lúc, 20 yêu cầu chờ, mỗi người nhiều nhất bốn. Quá thì 503 `DASHBOARD_BUSY`; trang tự thử lại một lần sau 5 tới 10 giây. Ca 22: việc nhận tin của Agent không chậm đi.
- [ ] Hai số đo `edr_agent_management_dashboard_query_seconds` và `edr_agent_management_dashboard_rejected_total`.
- [ ] 10.000 Máy: p95 dưới 2 giây, riêng câu đếm Máy dưới 1 giây. Ca 23, phần về Máy.
- [ ] Nhóm ngoài phạm vi thì 403, có kiểm toán, và trang thôi tự hỏi lại.
- [ ] Ca 24 và 25 ở mục 14. OpenAPI nháp và 06.23 mục 3 cho tuyến của ticket này.
