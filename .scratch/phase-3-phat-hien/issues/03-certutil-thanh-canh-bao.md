# 03: `certutil -urlcache` trên KT-05 thành một cảnh báo

**What to build:** Agent giả lập gửi sự kiện `certutil -urlcache`. Trong vài giây, topic `alert` có đúng một bản tin và Alert Management lưu thành một cảnh báo. Luật `certutil` được tạo sẵn. Xem [spec Phase 3](../spec.md), nhu cầu 1–10, và [06.16](../../../docs/06-thiet-ke-chi-tiet/16-detection-engine-va-luat.md) mục 6, 8, 12, 13, 14 (bước 5, phần b).

**Blocked by:** [02 · Đọc kho sự kiện theo điều kiện của luật lọc](02-doc-kho-theo-dieu-kien-luat-loc.md)

**Status:** resolved

- [x] Agent giả lập có fixture `certutil`. Ba sự kiện trong một lô cho một bản tin số lần 3.
- [x] Phát lại cùng fixture: không có bản tin mới.
- [x] Dừng Detection engine, gửi thêm sự kiện, chạy lại: đủ cảnh báo, đúng số lần.
- [x] Sự kiện gửi bù của Máy mất mạng vẫn sinh cảnh báo. Lần ghi kho kéo dài 4 giây không làm sót sự kiện nào.
- [x] Kết quả lúc 02:59 và 03:00 giờ Việt Nam thành hai cảnh báo.
- [x] Kho, PostgreSQL hoặc Redpanda dừng rồi chạy lại: engine tự làm tiếp, không mất và không gửi lặp.
- [x] Một luật hỏng không làm lỗi đường ghi sự kiện và không chặn luật khác. Câu truy vấn không dịch được tính là lỗi của luật.
- [x] Phần đang bị chặn sau khôi phục không sinh cảnh báo cho tới khi được gỡ.
- [x] Có đủ số đo ở mục 12 của LLD (trừ `edr_detection_compact_reads_total`, xem giới hạn bên dưới). Dòng `Hiện trạng` của luồng phát hiện trong 04.3 được cập nhật.

## Comments

**23/12/2026.** Luật lọc chạy trọn từ kho sự kiện tới topic `alert` và hồ sơ cảnh báo; job `detection-engine-seed` tạo luật `certutil`. Mọi tiêu chí có bài kiểm trên ClickHouse, PostgreSQL và Redpanda thật, đạt với `-race`:

| Tiêu chí | Bài kiểm |
| --- | --- |
| 1, 2, 3 | Fixture: `TestCertutilRecordsAreOneFixedDownload`; từ lô thô tới topic: `TestCertutilOnKT05BecomesOneAlert`; outbox: `TestPublish…`, `TestTwoInstancesNeverPublishTheSameMessage` |
| 4 | `TestEngineMissesNoEventThatArrivesLate` |
| 5 | `TestEngineStartsNewAlertAtThreeInTheMorning` |
| 6 | `TestEngineRecoversWhenAStoreComesBack`, `TestPublishKeepsOccurrenceIDWhenStoppedAfterAck` |
| 7 | `TestBrokenRuleOnlyStopsItself`, `TestErrorKinds` |
| 8 | `TestEngineIgnoresHeldRecordsUntilReleased` |
| 9 | `TestCertutilOnKT05BecomesOneAlert` (tên số đo), `TestStateMetrics`, `TestCountersFollowTheLedger`; 04.3 mục 9.10 |

Làm hỏng có chủ đích ba chỗ (đọc quá mốc an toàn, bỏ phạm vi chặn, không coi câu không dịch được là lỗi của luật) thì đúng ba bài tương ứng báo đỏ.

**CI đã xác nhận** (23/12/2026, PR #7 xanh ở commit `ae0dc02`): ca 1–3 của 06.16 mục 13 trong `make lab-smoke`, gồm Alert Management lưu một cảnh báo số lần 3, quyền Redpanda của `detection-engine`, job seed trong Compose và số đo trên Prometheus. Đã kiểm trước phần làm được: `bash -n`, ShellCheck, `docker compose config`, và chạy `provision.sh` trên một Redpanda riêng để thử quyền ghi và quyền đọc.

**Giới hạn:**

- Phần vừa được gỡ chặn mới thành một khoảng trống `released`; tự quét khoảng trống đó thuộc ticket 12.
- `edr_detection_compact_reads_total` chưa có, vì đọc gọn thuộc ticket 13.
- Việc dọn dẹp mỗi giờ của 06.16 mục 5 chưa có ticket nào nhận: 06.16 việc mở 13.
