# 14: Hạ phiên bản chỉ khi có xác nhận

**What to build:** Administrator đưa nhóm Kế toán từ 1.1 về 1.0 sau khi xác nhận. Không có xác nhận đó thì không Máy nào tự hạ, dù bị chuyển nhóm hay server khôi phục từ bản sao cũ. Xem [spec Phase 6](../spec.md), nhu cầu 28–30.

**Blocked by:** [10 · KT-05 tự lên phiên bản mới](10-kt-05-len-phien-ban-moi.md)

**Status:** ready-for-agent

- [ ] Trang nói rõ đây là hạ phiên bản và số Máy bị ảnh hưởng trước khi cho xác nhận.
- [ ] Xác nhận hạ một nhóm thì nhóm đó về 1.0, nhóm khác không đổi.
- [ ] Chuyển Máy đang chạy 1.1 sang nhóm có đích 1.0: giữ 1.1, hiện "Cao hơn đích".
- [ ] Khôi phục database về lúc đích còn là 1.0: không Máy nào hạ.
- [ ] Xác nhận gắn với đúng phiên bản được chọn, không dùng lại được cho lần sau.
