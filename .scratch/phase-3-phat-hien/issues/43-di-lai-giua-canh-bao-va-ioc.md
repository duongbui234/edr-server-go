# 43: Đi lại giữa cảnh báo và IoC

**What to build:** Người trực mở cảnh báo và biết IoC này thuộc danh sách nào, mở được IoC đó và tắt nó ngay nếu là báo nhầm. Từ trang IoC cũng thấy IoC khớp lần gần nhất lúc nào. Xem [spec Phase 3](../spec.md), nhu cầu 79 và 81, và [06.17](../../../docs/06-thiet-ke-chi-tiet/17-ioc.md) mục 6, 7, 8.

**Blocked by:** [39 · Thu hồi, loại trừ IoC và xoá danh sách](39-thu-hoi-loai-tru-ioc.md), [40 · Sự kiện mới khớp IoC thành cảnh báo](40-su-kien-moi-khop-ioc-thanh-canh-bao.md)

**Status:** ready-for-agent

- [ ] Chi tiết cảnh báo hiện loại, giá trị và tên các danh sách có IoC này lúc khớp, kể cả khi IoC đã bị xoá sau đó.
- [ ] Từ cảnh báo mở được đúng IoC; IoC không còn thì trang nói rõ.
- [ ] Nút **Thu hồi hoặc loại trừ** trên cảnh báo mở hộp thoại của ticket 39; Read-only không thấy nút. Sau đó Máy chạm lại IoC này thì không có cảnh báo mới; cảnh báo đã tạo giữ nguyên.
- [ ] Trang IoC hiện lần khớp gần nhất, chỉ tính các Máy trong phạm vi nhóm của người xem.
- [ ] Alert Management bản cũ nhận bản tin có trường mới mà không lỗi; bản tin của luật thường không đổi.
