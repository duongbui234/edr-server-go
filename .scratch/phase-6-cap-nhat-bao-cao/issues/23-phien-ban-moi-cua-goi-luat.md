# 23: Phiên bản mới của gói giữ nguyên cách luật đang chạy

**What to build:** Nhập phiên bản 3.1.0 có thêm, đổi và bỏ luật trong lúc sự kiện vẫn về. Luật đang bật vẫn bật, luật bị bỏ thì Tạm dừng. Xem [spec Phase 6](../spec.md), nhu cầu 50, 51, mục Gói luật.

**Blocked by:** [06 · Gỡ khoá bị lộ](06-go-khoa-bi-lo.md), [07 · Xoá gói không dùng nữa](07-xoa-goi.md), [22 · Xem trước rồi áp dụng gói luật](22-xem-truoc-va-ap-dung-goi-luat.md)

**Status:** ready-for-agent

Thiết kế: [06.16](../../../docs/06-thiet-ke-chi-tiet/16-detection-engine-va-luat.md) mục 21–22, 24.2, 25. Ca kiểm thử của ticket này: các dòng ghi 23 ở mục 28.

- [ ] Luật có từ bản trước lên phiên bản mới và giữ chế độ, kể cả khi SOC đã Tạm dừng nó.
- [ ] Luật bị bỏ khỏi gói thì Tạm dừng, vẫn mở được cảnh báo cũ của nó.
- [ ] Không có khoảng thời gian nào sự kiện không được luật đang bật xét tới.
- [ ] Luật đang chạy lên phiên bản mới cùng loại thì không bị trần chặn.
- [ ] Nhập phiên bản cũ hơn bị từ chối.
- [ ] Khoá ký của gói đã bị gỡ thì không áp dụng được; luật đã áp dụng vẫn chạy và trang Luật ghi rõ.
- [ ] Bản mới bị từ chối thì bản đang áp dụng vẫn còn trong kho.
- [ ] Gói giả phiên bản rất cao đã bị khoá không làm gói thật bị coi là cũ.
- [ ] Luật đang chạy đổi loại mà hết chỗ thì Tạm dừng, có nêu tên trong bản xem trước, và về chế độ cũ ở lần áp dụng có chỗ.
- [ ] Luật bị bỏ rồi trở lại thì vào Chạy thử, đoạn đã nghỉ ghi là đã bỏ qua. Luật SOC tạm dừng thì vẫn Tạm dừng.
- [ ] Trang Luật ghi luật thuộc gói nào, phiên bản nào, và vì sao gói tạm dừng nó.
