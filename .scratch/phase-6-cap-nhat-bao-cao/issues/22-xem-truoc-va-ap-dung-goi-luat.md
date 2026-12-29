# 22: Xem trước rồi áp dụng gói luật

**What to build:** Administrator nhập gói `windows-co-ban`, xem luật nào sẽ thêm và luật nào vào Nháp vì hết chỗ, rồi mới bấm Áp dụng. Luật mới vào Chạy thử. Xem [spec Phase 6](../spec.md), nhu cầu 48, 49, 52, 53, ngưỡng Q35.

**Blocked by:** [04 · Nhập gói bằng tệp](04-nhap-goi-bang-tep.md), [21 · LLD gói luật](21-lld-goi-luat.md)

**Status:** ready-for-agent

Thiết kế: [06.16](../../../docs/06-thiet-ke-chi-tiet/16-detection-engine-va-luat.md) mục 18–22, 24–27. Ca kiểm thử của ticket này: các dòng ghi 22 ở mục 28.

- [ ] Gói có một luật sai thì cả gói bị từ chối, liệt kê từng luật sai kèm lý do.
- [ ] Gói 200 luật khi còn 50 chỗ: 50 luật Chạy thử, 150 luật Nháp, đúng như bản xem trước, xong trong 1 phút.
- [ ] Có người đổi luật sau khi xem trước thì phải xem lại mới áp dụng được.
- [ ] Áp dụng là tất cả hoặc không gì cả, kể cả khi Detection engine bị giết giữa chừng.
- [ ] Detection engine dừng lúc nhập thì gói chờ, chạy lại là hiện để xem trước. Khôi phục database của nó thì gói được giao lại.
- [ ] Chỉ Administrator áp dụng được; có kiểm toán.
- [ ] Hàm tính bản xem trước viết đủ mười ba dòng của bảng ở mục 21.2, để ticket 23 chỉ kiểm thêm.
- [ ] Khoá ký cuối cùng bị gỡ thì gói đang chờ không áp dụng được nữa.
- [ ] Trong lúc áp dụng gói lớn, luật khác không ngừng quét quá 2 giây.
- [ ] Tệp có giá trị `null`, trường viết hai lần hay hơn 2.000 luật bị từ chối kèm đúng mã lỗi.
