# 19: Tạm dừng và quay lại bản trước

**What to build:** Phát hiện bản mới nhận nhầm tệp, Administrator tạm dừng để Máy chưa nhận thì thôi, hoặc đưa mọi Máy về bản trước. Xem [spec Phase 6](../spec.md), nhu cầu 39, 40, điểm (d).

**Blocked by:** [17 · Nhóm thử nhận trước, ổn thì tự ra mọi Máy](17-nhom-thu-truoc.md)

**Status:** ready-for-agent

- [ ] Tạm dừng khi một nửa số Máy đã nhận: nửa còn lại không nhận, nửa đã nhận vẫn dùng.
- [ ] Quay lại bản trước: mọi Máy về bản đó, kể cả nhóm thử. Bản lỗi bị đánh dấu và không tự phát hành lại.
- [ ] Trang nói rõ tệp bị cách ly nhầm không tự trả về, kèm đường tới trang Cách ly.
- [ ] Khôi phục database về lúc bản phát hành còn cũ hơn: bộ nhận diện trên Máy không lùi theo.

**Thêm theo [06.20](../../../docs/06-thiet-ke-chi-tiet/20-update-service.md#phần-hai--phát-hành-bộ-nhận-diện), đã duyệt (tự duyệt, 30/12/2026).** Phần của ticket này ở mục 38.

- [ ] Tạm dừng bản đang phát hành: Máy chưa có nó nhận bản trước, nên Máy cài mới vẫn có bộ nhận diện.
- [ ] Bản mới ra mọi Máy lúc bản đang phát hành bị tạm dừng: từ đó không Máy nào được giao lại bản bị dừng, kể cả khi tạm dừng bản mới hay bấm Quay lại (mục 26.5).
- [ ] Nút Quay lại tắt kèm lý do khi không còn bản trước (mục 27.2).
- [ ] Quay lại khi bản thứ ba đang thử: bản đó thôi thử, không bị đánh dấu lỗi, và Máy thử đang chạy nó cũng về, kể cả Máy tắt suốt lúc đó tới khi bản khác đã ra.
- [ ] Máy tắt lúc quay lại thì khi nối lại cũng về. Máy không liên quan thì không lùi (mục 23.3, ca 112).
- [ ] Quay lại tới được cả Máy từng chết ba lần vì bản đích, Máy đầy đĩa và Máy mất mạng ngay sau khi nhận lệnh (ca 114, 127).
- [ ] Phát hành lại một bản đã rút: Máy đang chạy sẵn nó không phải nạp lại, Máy đã rời nạp lại được (ca 120).
- [ ] `command restored` giữ bản đang thử và tạm dừng bản đang phát hành, chờ Administrator xem (mục 27.3). Trang mở từ trước lúc khôi phục không bấm được nữa. Cho đi tiếp sau đó là thử lại đủ giờ (ca 102). Trang nhắc bấm Chạy tiếp bản đang tạm dừng. Quên lệnh thì bản đang thử vẫn bị giữ khi có Máy thử đã nhận quyết định mới hơn database (ca 126).
- [ ] `command restored` không xoá dòng nào của từng Máy: Máy đã chết lặng trước lúc sao lưu vẫn là chưa ổn (ca 132).
- [ ] Quên chạy lệnh sau khi nạp lại bản sao: Agent Management tự nhận ra lúc khởi động, làm đúng phần của lệnh dành cho bộ nhận diện, một lần (ca 135).
- [ ] Chạy tiếp không gỡ được việc bị giữ lại (ca 137).
- [ ] Máy tắt lúc một bản bị rút, bật lên thì lên thẳng bản sau: bản sau hỏng thì Máy không tự về bản đã rút (ca 103).
- [ ] Tạm dừng bản đang phát hành khi không có bản trước: trang nói rõ, Máy không bị tính là quá hạn, và tiêu chí không thành "chưa phát hành bản nào" (ca 107).
- [ ] Phát hành lại bản đã bị đánh dấu lỗi phải xác nhận thêm một lần.
- [ ] Tiêu chí thứ ba ở trên nói "trang Cách ly", nhưng Console không có trang này cho cả tổ chức. Đã chốt (tự duyệt, 30/12/2026): dẫn tới danh sách Máy có tệp bị cách ly trong lúc thử, và trang Sự kiện đã lọc (mục 33).
