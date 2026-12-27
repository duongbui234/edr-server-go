# 26: Tắt, xoá nguồn và biết nguồn hỏng

**What to build:** Administrator ngừng dùng một nguồn theo một trong hai cách: tắt để IoC giữ tới hết hạn, hoặc xoá cùng danh sách của nó. Nguồn hỏng quá một ngày thì SOC Analyst được báo. Xem [spec Phase 5](../spec.md), nhu cầu 47, 48, mục Nguồn IoC và STIX, Cảnh báo hệ thống.

**Blocked by:** [22 · Bật nguồn, IoC tự về mỗi giờ](22-bat-nguon-ioc-tu-ve-moi-gio.md)

**Status:** ready-for-agent

- [ ] Tắt nguồn: không kéo nữa, IoC vẫn được đối chiếu tới hết hạn.
- [ ] Bật lại: kéo tiếp, không cần kéo thử lại nếu cấu hình không đổi.
- [ ] Xoá nguồn: danh sách và IoC của nó hết hiệu lực. Trang xác nhận nói rõ bao nhiêu IoC sẽ mất. Cảnh báo cũ vẫn xem được.
- [ ] Tắt hoặc xoá đúng lúc đang kéo: lần kéo đó không ghi thêm gì.
- [ ] Không kéo được quá 24 giờ thì có một cảnh báo hệ thống mức Trung bình cho nguồn đó. Hai nguồn hỏng là hai cảnh báo.
- [ ] Nguồn đang tắt thì không bị coi là hỏng.
- [ ] Chỉ Administrator tắt và xoá được, có kiểm toán.
