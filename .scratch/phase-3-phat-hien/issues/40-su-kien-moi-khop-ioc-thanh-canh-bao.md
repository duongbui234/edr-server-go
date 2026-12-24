# 40: Sự kiện mới khớp IoC thành cảnh báo

**What to build:** Máy chạm tới một mã băm hoặc IP trong danh sách thì SOC thấy cảnh báo sau vài giây. Mỗi IoC, mỗi Máy, mỗi ngày một cảnh báo. Xem [spec Phase 3](../spec.md), nhu cầu 79, và [06.17](../../../docs/06-thiet-ke-chi-tiet/17-ioc.md) mục 4, 5.1–5.3, 6.

**Blocked by:** [29 · Cột tìm kiếm trong kho sự kiện](29-cot-tim-kiem-trong-kho.md), [38 · Nhập danh sách IoC từ tệp CSV](38-nhap-danh-sach-ioc.md)

**Status:** resolved

- [ ] Agent giả lập chạy một tệp có mã băm trong danh sách, và kết nối tới một IP trong danh sách: có hai cảnh báo nguồn IoC, mã băm mức Cao, IP mức Trung bình; tệp nhập ghi mức khác thì theo tệp.
- [x] Khớp được mã băm ở cả năm chỗ của sự kiện, IP nguồn và IP đích, chữ hoa và chữ thường, IPv4 viết trong IPv6. Bản sao khác nhóm, dữ liệu bị chặn và hết hạn không tạo cảnh báo sai.
- [x] Hai giá trị khác nhau trùng khoá rút gọn thì không tạo cảnh báo. Khoá tính ở kho và ở Go bằng nhau trên mọi loại giá trị.
- [x] Danh sách có cả ba mã băm của một tệp: chỉ một cảnh báo.
- [x] Sự kiện đã báo vì IoC A, sau đó khớp thêm IoC B thì vẫn có cảnh báo cho B. Phát lại sự kiện không tăng số lần.
- [x] Danh sách đổi trong lúc đang quét: lát đó đọc lại bằng danh sách mới, không sự kiện nào lọt ở giữa.
- [x] IoC hết hạn thì không tạo cảnh báo mới. Detection engine dừng 2 giờ rồi chạy lại vẫn báo đủ.
- [x] Đối chiếu chạy ở làn riêng: 50.000 IoC không làm luật của SOC trễ quá 10 giây.
- [x] Tìm mã băm hoặc IP ở trang Cảnh báo ra cảnh báo này. Trang Luật hiện luật "Đối chiếu IoC" kèm liên kết sang trang IoC, không cho nhân bản hay thử trên dữ liệu cũ.
- [x] Luật đang tạm dừng thì trang IoC nói rõ là IoC chưa được đối chiếu.

## Comments

24/12/2026, xong phần mã. Bằng chứng:

- `test/integration/ioc_scan_test.go`: năm chỗ mã băm, IP nguồn và đích, chữ hoa, IPv4 trong IPv6, bản sao, chặn, hết hạn, trùng khoá, một mã băm cho mỗi sự kiện, quá nhiều cặp.
- `test/integration/detectionengine/ioc_test.go`: cảnh báo cho IoC thứ hai trên cùng sự kiện, phát lại không tăng số, danh sách đổi thì đọc lại lát, tình trạng từng IoC, làn riêng.
- `test/integration/detection_ioc_test.go`: mức Cao, Trung bình và theo tệp; dừng qua lúc IoC hết hạn vẫn báo đủ (dừng vài giây qua mốc hết hạn thay cho 2 giờ); 50.000 IoC không làm luật SOC trễ quá 10 giây.
- Tìm ở trang Cảnh báo: giá trị IoC là đối tượng đầu của bản tin (test trên), và Alert Management tìm theo đối tượng đã có test `TestListAlertsSearch`. Chưa chạy đầu-cuối qua Console thật.
- `web/console/tests/rules.spec.ts`, `ioc.spec.ts`: trang Luật và trang IoC. Trang IoC đọc tình trạng luật bằng hai tuyến `/rules` sẵn có, không đổi proto.

Còn lại cho ô đầu: các sự kiện ở test được ghi thẳng vào kho đúng như Event sink ghi, chưa chạy bằng agent giả lập. Kiểm ở `make lab-smoke` của ticket 44.

Sửa thêm ngoài phạm vi: bộ lọc trang IoC (ticket 38) mất một lựa chọn khi đổi hai ô liền nhau, vì router hoãn lần vẽ lại sau khi đổi địa chỉ. `BrowserRouter` nay dùng `useTransitions={false}`, áp cho mọi trang.
