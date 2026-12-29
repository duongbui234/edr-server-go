# 22: Xem trước rồi áp dụng gói luật

**What to build:** Administrator nhập gói `windows-co-ban`, xem luật nào sẽ thêm và luật nào vào Nháp vì hết chỗ, rồi mới bấm Áp dụng. Luật mới vào Chạy thử. Xem [spec Phase 6](../spec.md), nhu cầu 48, 49, 52, 53, ngưỡng Q35.

**Blocked by:** [04 · Nhập gói bằng tệp](04-nhap-goi-bang-tep.md), [21 · LLD gói luật](21-lld-goi-luat.md)

**Status:** ready-for-agent

- [ ] Gói có một luật sai thì cả gói bị từ chối, liệt kê từng luật sai kèm lý do.
- [ ] Gói 200 luật khi còn 50 chỗ: 50 luật Chạy thử, 150 luật Nháp, đúng như bản xem trước, xong trong 1 phút.
- [ ] Có người đổi luật sau khi xem trước thì phải xem lại mới áp dụng được.
- [ ] Áp dụng là tất cả hoặc không gì cả, kể cả khi Detection engine bị giết giữa chừng.
- [ ] Detection engine dừng lúc nhập thì gói chờ, chạy lại là hiện để xem trước. Khôi phục database của nó thì gói được giao lại.
- [ ] Khoá ký của gói đã bị gỡ thì không áp dụng được; luật đã áp dụng vẫn chạy và trang Luật ghi rõ.
- [ ] Bản mới bị từ chối thì bản đang áp dụng vẫn còn trong kho.
- [ ] Chỉ Administrator áp dụng được; có kiểm toán.
- [ ] Gỡ một gói rồi nhập lại ngay thì gói vẫn còn và được xem trước lại. Gói giả phiên bản rất cao đã bị khoá không làm gói thật bị coi là cũ.
