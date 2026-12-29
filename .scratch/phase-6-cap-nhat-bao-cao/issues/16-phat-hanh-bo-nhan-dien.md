# 16: Phát hành bộ nhận diện mã độc

**What to build:** Administrator bấm Phát hành, mọi Máy lên bản mới và chỉ tải những tệp đã đổi. Ở ticket này chưa có nhóm thử nên Console nhắc là đang phát hành thẳng. Xem [spec Phase 6](../spec.md), nhu cầu 32, 37, 41, 43, ngưỡng Q35.

**Blocked by:** [10 · KT-05 tự lên phiên bản mới](10-kt-05-len-phien-ban-moi.md), [15 · LLD bộ nhận diện và tình trạng lớp bảo vệ](15-lld-bo-nhan-dien-va-lop-bao-ve.md)

**Status:** ready-for-agent

- [ ] Nhập xong chưa Máy nào nhận; bấm Phát hành mới bắt đầu.
- [ ] Bản 300 MB đổi 2 trong 100 tệp: Agent chỉ tải 2 tệp. 100 Agent lên bản mới trong 10 phút.
- [ ] Agent chỉ thay bản cũ khi đã đủ tệp và kiểm xong. Đứt giữa chừng thì vẫn dùng bản cũ.
- [ ] Trang Máy ghi bản đang nạp, và lọc được Máy còn dùng bản cũ.
- [ ] Bản đang phát hành và bản trước không xoá được. Bản không còn ai cần tự rời kho.
