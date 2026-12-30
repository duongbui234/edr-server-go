# 17: Nhóm thử nhận trước, ổn thì tự ra mọi Máy

**What to build:** Administrator chọn một nhóm thử. Bản mới tới nhóm đó trước; 4 giờ sau khi Máy đầu tiên nạp xong mà không có gì bất thường thì tự ra mọi Máy. Khi khẩn cấp thì phát hành ngay kèm lý do. Xem [spec Phase 6](../spec.md), nhu cầu 33–35, 38.

**Blocked by:** [16 · Phát hành bộ nhận diện mã độc](16-phat-hanh-bo-nhan-dien.md)

**Status:** ready-for-agent

- [x] Nhóm thử gồm cả nhóm con. Máy ngoài nhóm thử không nhận bản đang thử.
- [x] Giờ thử tính từ Máy đầu tiên nạp xong, theo đồng hồ database, chỉnh được 1–72 giờ.
- [x] Phát hành bản khác khi đang thử thì bản mới thay chỗ và tính giờ lại.
- [x] Phát hành ngay bắt buộc có lý do, lý do nằm trong kiểm toán.
- [x] Agent Management dừng qua lúc hết giờ thử: chạy lại thì chuyển đúng một lần.

**Thêm theo [06.20](../../../docs/06-thiet-ke-chi-tiet/20-update-service.md#phần-hai--phát-hành-bộ-nhận-diện), đã duyệt (tự duyệt, 30/12/2026).** Phần của ticket này ở mục 38.

- [x] Bản mới chỉ tự ra khi có ít nhất một Máy thử khoẻ, và số Máy chưa ổn dưới 2 hoặc không quá 20% (Q39, mục 26.4). Chưa ổn là một trong năm điều ở mục đó, viết trong một câu lệnh duy nhất.
- [x] Cả nhóm thử sập một lần rồi tự bật lại, hay chết 23 phút trước khi hết giờ thử, thì bản không ra (ca 129, 131). Bản tốt mà vài Máy mất điện thì vẫn tự ra, muộn hơn (ca 130).
- [x] Chưa đủ thì đứng chờ, trang nói đang chờ bao nhiêu Máy.
- [x] Agent Management, Redpanda hay Gateway dừng qua lúc hết giờ thử, hoặc Máy thử vừa nối lại mạng: Máy đã lỗi trong lúc đó thì bản không ra, dù tin tốt cũ tới trước tin báo lỗi (ca 139).
- [x] Máy thử hay rớt mạng không làm bản tốt bị kẹt (ca 84).
- [x] Gỡ, cài lại hay chuyển nhóm một Máy thử đang im lặng không làm bản này tự ra (ca 49, 117). Máy tốt duy nhất đã bị gỡ thì không còn là bằng chứng (ca 124).
- [x] Đồng hồ thử đứng lại lúc tạm dừng hay bị giữ, không tính quãng trước lần bấm, và tính lại từ đầu khi đồng hồ PostgreSQL nhảy. Tin cũ của một Máy đã chết, hay của lần thử trước, không làm nó chạy (ca 95, 125, 128).
- [x] Nhóm thử không được là nhóm gốc, và không xoá được khi đang dùng. Bản đã ra mọi Máy thì nhóm đó xoá được.
- [x] Phát hành ngay chính bản đang thử: mọi Máy nạp được, và lịch sử ghi đúng người và lý do của lần bấm đó (ca 99).
- [ ] Bấm nút dựa trên trang đã cũ thì bị từ chối, trang tải lại. Riêng Tạm dừng luôn bấm được. (Vế đầu đã có; nút Tạm dừng là ticket 19.)

## Để lại cho ticket sau

- **18:** làm theo các kết luận giữ lại của câu ở 06.20 mục 26.4 (lượt quét hiện chỉ làm theo `release`), ghi `content_trial_file` từ `agent.scan`, `quarantined_files`, hai bộ lọc chưa ổn ở danh sách Máy, câu "quá giờ này thì bị giữ lại", nhãn "nhóm thử" ở trang Nhóm, số Máy ở hộp Phát hành, số đo `content_held`, lời nhắc 7 ngày.
- **19:** Tạm dừng, Chạy tiếp (dời `clock_from` theo quãng đứng), quay lại, `command restored`. Bản đang thử mà Máy thử đã thấy một dấu lạ thì hiện chỉ đứng chờ, trang chưa nói vì sao.
- **35:** các tuyến `GET /content-rollout`, `/content-releases` và hai nút phát hành chưa có trong OpenAPI nháp.
- **36:** `lab-smoke` chưa có bước nhóm thử; nút Phát hành của Console trước ticket này gửi sai tuyến, nên nghiệm thu nên bấm thật qua trình duyệt.
