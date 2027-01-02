# 28: Dashboard: đối tượng nguy hại và tình hình xử lý

**What to build:** SOC Analyst thấy 10 đối tượng ở nhiều Máy nhất, cảnh báo theo mức độ và trạng thái, và cảnh báo Mới chờ lâu nhất. Xem [spec Phase 6](../spec.md), nhu cầu 65, 66, Q25.

**Blocked by:** [27 · Dashboard: tình trạng bảo vệ và cài đặt Agent](27-dashboard-bao-ve-va-cai-dat.md)

**Status:** ready-for-agent

- [ ] Chọn 24 giờ, 7 ngày, 30 ngày. Cảnh báo đã đánh dấu sai không tính vào đối tượng nguy hại.
- [ ] Bấm vào một đối tượng hay một số thì mở đúng các cảnh báo đó; trang Cảnh báo lọc được theo mọi thứ khối này đếm.
- [ ] 10.000 Máy, 1 triệu cảnh báo: p95 trong 2 giây.
- [ ] Dừng Alert Management: chỉ hai khối này báo lỗi.

**Thêm theo ticket 25, đã duyệt (tự duyệt, 02/01/2027).** Thiết kế ở [LLD 9.14](../../../docs/06-thiet-ke-chi-tiet/09-14-dashboard-va-so-lieu-theo-ngay.md) mục 6, 7, 9.2, 9.3, 13.

- [ ] Hai khối và trang Cảnh báo bung nhóm bằng bản chép cây nhóm ở Alert Management (`under_group_id`, mục 6.1), không hỏi Agent Management. Agent Management dừng thì vẫn lọc được. Chưa chép được lần nào thì 503 `GROUP_TREE_NOT_READY`. Ca 16.
- [ ] `EDR_ALERT_MANAGEMENT_AGENT_MANAGEMENT_ADDR` thành bắt buộc: để trống thì service không khởi động, lỗi nói đúng tên biến. Ca 32.
- [ ] `GET /alerts` và trang Cảnh báo lọc theo `object_type` (`hash`, `ip`, `account`) cùng `object`. Đây là tên trên đường dẫn; trong `.proto` là `observable_type_id` và giá trị đi kèm (mục 9.2).
- [ ] Xếp hạng đối tượng đọc tối đa 100.000 cảnh báo mới nhất. Nhiều hơn thì khối tự rút ngắn khoảng và ghi rõ "từ lúc nào". Bỏ tài khoản hệ thống và địa chỉ chỉ chính máy đó. Ca 17, 18.
- [ ] "Mới chờ lâu nhất" không theo khoảng đang chọn. Hai câu khác nhau, tuỳ có chọn nhóm hay không (mục 6.3). Ca 19, 29.
- [ ] Migration index `alert_new_oldest`, số kế tiếp của Alert Management, dựng `CONCURRENTLY` ở tệp riêng không có transaction.
- [ ] `SET LOCAL plan_cache_mode = force_custom_plan` trong `inSnapshot`, cho mọi giao dịch đọc cảnh báo.
- [ ] Đếm cho người bị giới hạn nhóm bằng hai vế cộng lại (mục 6.4), có bài so với cách đếm cũ. Ca 20.
- [ ] Liên kết từ bảng luôn ghi `status`, kể cả khi bấm vào số tổng. Ca 30.
- [ ] Bộ đếm hai chỗ và 503 `DASHBOARD_BUSY` như ticket 27, ở Alert Management, kèm hai số đo. Ca 23, phần về cảnh báo; quá 2 giây thì xem việc mở 5 và 6 của LLD.
- [ ] Alert Management nâng cấp trước API Gateway; `make lab-upgrade` kiểm thứ tự này.
- [ ] Khối Protobuf ở 06.19 mục 9.1, OpenAPI nháp, 06.23 mục 3.
