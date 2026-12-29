# 19: Tạm dừng và quay lại bản trước

**What to build:** Phát hiện bản mới nhận nhầm tệp, Administrator tạm dừng để Máy chưa nhận thì thôi, hoặc đưa mọi Máy về bản trước. Xem [spec Phase 6](../spec.md), nhu cầu 39, 40, điểm (d).

**Blocked by:** [17 · Nhóm thử nhận trước, ổn thì tự ra mọi Máy](17-nhom-thu-truoc.md)

**Status:** ready-for-agent

- [ ] Tạm dừng khi một nửa số Máy đã nhận: nửa còn lại không nhận, nửa đã nhận vẫn dùng.
- [ ] Quay lại bản trước: mọi Máy về bản đó, kể cả nhóm thử. Bản lỗi bị đánh dấu và không tự phát hành lại.
- [ ] Trang nói rõ tệp bị cách ly nhầm không tự trả về, kèm đường tới trang Cách ly.
- [ ] Khôi phục database về lúc bản phát hành còn cũ hơn: bộ nhận diện trên Máy không lùi theo.
