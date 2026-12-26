# 43: Đi lại giữa cảnh báo và IoC

**What to build:** Người trực mở cảnh báo và biết IoC này thuộc danh sách nào, mở được IoC đó và tắt nó ngay nếu là báo nhầm. Từ trang IoC cũng thấy IoC khớp lần gần nhất lúc nào. Xem [spec Phase 3](../spec.md), nhu cầu 79 và 81, và [06.17](../../../docs/06-thiet-ke-chi-tiet/17-ioc.md) mục 6, 7, 8.

**Blocked by:** [39 · Thu hồi, loại trừ IoC và xoá danh sách](39-thu-hoi-loai-tru-ioc.md), [40 · Sự kiện mới khớp IoC thành cảnh báo](40-su-kien-moi-khop-ioc-thanh-canh-bao.md)

**Status:** resolved

- [x] Chi tiết cảnh báo hiện loại, giá trị và tên các danh sách có IoC này lúc khớp, kể cả khi IoC đã bị xoá sau đó.
- [x] Từ cảnh báo mở được đúng IoC; IoC không còn thì trang nói rõ.
- [x] Nút **Thu hồi hoặc loại trừ** trên cảnh báo mở hộp thoại của ticket 39; Read-only không thấy nút. Sau đó Máy chạm lại IoC này thì không có cảnh báo mới; cảnh báo đã tạo giữ nguyên.
- [x] Trang IoC hiện lần khớp gần nhất, chỉ tính các Máy trong phạm vi nhóm của người xem.
- [x] Alert Management bản cũ nhận bản tin có trường mới mà không lỗi; bản tin của luật thường không đổi.

## Comments

**25/12/2026** Bằng chứng theo từng ô:

1. Migration `00005` của Alert Management chép loại, giá trị và tên danh sách từ `edr.ioc` vào hồ sơ; `TestAlertDetailNamesTheIndicator` (gộp tên của nhiều bản tin, trần 5, cảnh báo luật thường không có). Vì đọc từ hồ sơ nên còn nguyên khi IoC bị xoá. Cảnh báo IoC nhận trước migration này không có phần IoC.
2. **Mở IoC** dẫn tới `/ioc?value=…`; `GET /ioc/entries` thêm bộ lọc `value` khớp đúng. Playwright `ioc.spec.ts`: mở đúng IoC, và thông báo khi IoC không còn trong danh sách nào.
3. Playwright: người viết luật thu hồi ngay trên cảnh báo, Read-only không thấy nút. `TestRevokedIndicatorRaisesNoNewAlert` (đầu cuối): sau thu hồi, sự kiện mới không ra cảnh báo, cảnh báo cũ giữ nguyên; đã thử bỏ điều kiện `revoked_at IS NULL` thì bài thử đỏ.
4. `TestIocEntriesShowTheLastMatchWithinTheViewersGroups`: chỉ tính các nhóm trong phạm vi người xem. Giá trị là giờ phát sinh của sự kiện (đề xuất ở 06.17, xem dòng chốt bên dưới).
5. Trường `edr.ioc` là tuỳ chọn từ ticket 40: `TestDecodeIgnoresOptionalAndUnknownFields` (bên đọc bỏ qua trường lạ), bài mã hoá kiểm bản tin của luật thường không có `"ioc"`.

**25/12/2026** **Đã chốt** (người dùng, 25/12/2026) các đề xuất của ticket này: "lần khớp gần nhất" là giờ phát sinh, bộ lọc `value` (06.17), và cách gộp tên danh sách của nhiều bản tin (06.19 mục 6.4).
