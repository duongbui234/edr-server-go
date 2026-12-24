# 40: Sự kiện mới khớp IoC thành cảnh báo

**What to build:** Máy chạm tới một mã băm hoặc IP trong danh sách thì SOC thấy cảnh báo sau vài giây. Mỗi IoC, mỗi Máy, mỗi ngày một cảnh báo. Xem [spec Phase 3](../spec.md), nhu cầu 79, và [06.17](../../../docs/06-thiet-ke-chi-tiet/17-ioc.md) mục 4, 5.1–5.3, 6.

**Blocked by:** [29 · Cột tìm kiếm trong kho sự kiện](29-cot-tim-kiem-trong-kho.md), [38 · Nhập danh sách IoC từ tệp CSV](38-nhap-danh-sach-ioc.md)

**Status:** ready-for-agent

- [ ] Agent giả lập chạy một tệp có mã băm trong danh sách, và kết nối tới một IP trong danh sách: có hai cảnh báo nguồn IoC, mã băm mức Cao, IP mức Trung bình; tệp nhập ghi mức khác thì theo tệp.
- [ ] Khớp được mã băm ở cả năm chỗ của sự kiện, IP nguồn và IP đích, chữ hoa và chữ thường, IPv4 viết trong IPv6. Bản sao khác nhóm, dữ liệu bị chặn và hết hạn không tạo cảnh báo sai.
- [ ] Hai giá trị khác nhau trùng khoá rút gọn thì không tạo cảnh báo. Khoá tính ở kho và ở Go bằng nhau trên mọi loại giá trị.
- [ ] Danh sách có cả ba mã băm của một tệp: chỉ một cảnh báo.
- [ ] Sự kiện đã báo vì IoC A, sau đó khớp thêm IoC B thì vẫn có cảnh báo cho B. Phát lại sự kiện không tăng số lần.
- [ ] Danh sách đổi trong lúc đang quét: lát đó đọc lại bằng danh sách mới, không sự kiện nào lọt ở giữa.
- [ ] IoC hết hạn thì không tạo cảnh báo mới. Detection engine dừng 2 giờ rồi chạy lại vẫn báo đủ.
- [ ] Đối chiếu chạy ở làn riêng: 50.000 IoC không làm luật của SOC trễ quá 10 giây.
- [ ] Tìm mã băm hoặc IP ở trang Cảnh báo ra cảnh báo này. Trang Luật hiện luật "Đối chiếu IoC" kèm liên kết sang trang IoC, không cho nhân bản hay thử trên dữ liệu cũ.
- [ ] Luật đang tạm dừng thì trang IoC nói rõ là IoC chưa được đối chiếu.
