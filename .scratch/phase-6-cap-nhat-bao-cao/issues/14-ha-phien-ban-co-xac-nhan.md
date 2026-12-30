# 14: Hạ phiên bản chỉ khi có xác nhận

**What to build:** Administrator đưa nhóm Kế toán từ 1.1 về 1.0 sau khi xác nhận. Không có xác nhận đó thì không Máy nào tự hạ, dù bị chuyển nhóm hay server khôi phục từ bản sao cũ. Xem [spec Phase 6](../spec.md), nhu cầu 28–30, và [06.21 mục 10](../../../docs/06-thiet-ke-chi-tiet/21-nang-cap-agent.md#10-hạ-phiên-bản-và-khôi-phục-database).

**Blocked by:** [10 · KT-05 tự lên phiên bản mới](10-kt-05-len-phien-ban-moi.md), [12 · Bản lỗi tự quay về bản cũ](12-ban-loi-tu-quay-ve.md), [13 · Server tự ngừng một phiên bản lỗi](13-tu-ngung-phien-ban-loi.md)

**Status:** ready-for-agent

- [ ] Trang nói rõ đây là hạ phiên bản và số Máy bị ảnh hưởng trước khi cho xác nhận.
- [ ] Xác nhận hạ một nhóm thì nhóm đó về 1.0, nhóm khác không đổi.
- [ ] Chuyển Máy đang chạy 1.1 sang nhóm có đích 1.0: giữ 1.1, hiện "Cao hơn đích".
- [ ] Khôi phục database về lúc đích còn là 1.0: không Máy nào hạ, kể cả sau khi mở khoá nâng cấp (ticket 13). Lệnh `command restored` xoá mọi dấu xác nhận hạ trong bản sao. Xác nhận hạ trong lúc khoá thì Máy hạ sau khi mở khoá.
- [ ] Quay về một phiên bản policy cũ có đích thấp hơn thì không Máy nào hạ nếu lần quay về đó không kèm xác nhận.
- [ ] Đồng hồ server sai chỉ được dẫn tới không hạ, không bao giờ dẫn tới tự hạ. Đồng hồ đúng lại rồi thì lần xác nhận kế tiếp có hiệu lực ngay, không bị vòng quét xoá mất.
- [ ] Máy có đĩa bị trả về 1.1 sau mỗi lần bật thì hạ lại mỗi lần, không bị ghi Lỗi. Đã chấp nhận ở 06.21 mục 10.
- [ ] Xác nhận gắn với đúng phiên bản được chọn, không dùng lại được cho lần sau. Nhóm đã có thêm Máy so với lúc xem thì server từ chối và trang hiện số mới, kể cả khi Máy đang chuyển hay đăng ký vào đúng lúc lưu; Máy sẵn trong nhóm vừa lên bản cao thì không bị từ chối.
