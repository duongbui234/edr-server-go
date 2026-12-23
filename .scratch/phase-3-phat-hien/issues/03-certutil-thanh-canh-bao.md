# 03: `certutil -urlcache` trên KT-05 thành một cảnh báo

**What to build:** Agent giả lập gửi sự kiện `certutil -urlcache`. Trong vài giây, topic `alert` có đúng một bản tin và Alert Management lưu thành một cảnh báo. Luật `certutil` được tạo sẵn. Xem [spec Phase 3](../spec.md), nhu cầu 1–10, và [06.16](../../../docs/06-thiet-ke-chi-tiet/16-detection-engine-va-luat.md) mục 6, 8, 12, 13, 14 (bước 5, phần b).

**Blocked by:** [02 · Đọc kho sự kiện theo điều kiện của luật lọc](02-doc-kho-theo-dieu-kien-luat-loc.md)

**Status:** ready-for-agent

- [ ] Agent giả lập có fixture `certutil`. Ba sự kiện trong một lô cho một bản tin số lần 3.
- [ ] Phát lại cùng fixture: không có bản tin mới.
- [ ] Dừng Detection engine, gửi thêm sự kiện, chạy lại: đủ cảnh báo, đúng số lần.
- [ ] Sự kiện gửi bù của Máy mất mạng vẫn sinh cảnh báo. Lần ghi kho kéo dài 4 giây không làm sót sự kiện nào.
- [ ] Kết quả lúc 02:59 và 03:00 giờ Việt Nam thành hai cảnh báo.
- [ ] Kho, PostgreSQL hoặc Redpanda dừng rồi chạy lại: engine tự làm tiếp, không mất và không gửi lặp.
- [ ] Một luật hỏng không làm lỗi đường ghi sự kiện và không chặn luật khác. Câu truy vấn không dịch được tính là lỗi của luật.
- [ ] Phần đang bị chặn sau khôi phục không sinh cảnh báo cho tới khi được gỡ.
- [ ] Có đủ số đo ở mục 12 của LLD. Dòng `Hiện trạng` của luồng phát hiện trong 04.3 được cập nhật.
