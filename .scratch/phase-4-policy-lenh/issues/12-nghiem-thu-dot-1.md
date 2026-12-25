# 12: Nghiệm thu Đợt 1

**What to build:** Đợt 1 chạy được trên lab từ đầu tới cuối và nâng cấp được từ Phase 3. Xem [spec Phase 4](../spec.md), mục Testing Decisions và ngưỡng Q32. Thiết kế: [LLD 9.3](../../../docs/06-thiet-ke-chi-tiet/09-03-gui-xuong-agent.md) mục 11, 12, và bước 11 ở mục 14.

**Blocked by:** [07 · Huỷ lệnh chưa gửi](07-huy-lenh-chua-gui.md), [10 · Quét từ cảnh báo](10-quet-tu-canh-bao.md), [11 · Khôi phục database không chạy lại lệnh cũ](11-khoi-phuc-database-khong-chay-lai-lenh.md)

**Status:** resolved

- [x] `make lab-smoke` có ca quét KT-05 từ lúc bấm tới lúc có kết quả.
- [x] Từ lúc bấm tới khi Agent đang online nhận lệnh: p95 không quá 5 giây, có số đo. Mất thông báo: không quá 90 giây.
- [x] `make lab-console` có ca quét từ trang Máy, từ cảnh báo, nhiều Máy, huỷ lệnh và Read-only.
- [x] `make lab-upgrade` nâng từ cuối Phase 3 theo thứ tự ở LLD, có Agent bản cũ vẫn gửi sự kiện. Đã thử đường lùi.
- [x] 04.3 mục 9.3 và 9.4 cập nhật dòng `Hiện trạng`, và sơ đồ nếu có khung nét đứt thành thật. Các chỗ còn ghi "chưa có mã" hay "chưa tạo" cho phần lệnh ở 04.3, 06.1, 06.4, 06.11, 06.23, OpenAPI nháp, LLD 9.3 và [danh mục LLD](../../../docs/06-thiet-ke-chi-tiet/README.md) được sửa theo mã.
- [x] Code review cả đợt theo `CODING_STANDARDS.md`; điểm phát hiện được sửa hoặc ghi lý do.
- [x] `make check` đạt.

## Kết quả nghiệm thu, 25/12/2026

Chạy từng bước của `make check` riêng trên máy của người dùng, không chạy một lệnh `make check` liền. Bước nào cũng đạt ở lượt cuối.

| Bước | Kết quả |
| --- | --- |
| `proto`, `lint`, test đơn vị (`make check-fast`), `ci-scope-selftest`, `vector-bin-check`, `secrets`, `lab-mtls` | Đạt |
| `test` | Chia năm phần. Lượt đầu một bài hỏng: `TestFetchCommandsRefusesOtherSessions` còn đòi lệnh ở Chờ gửi sau khi thu hồi, trái ticket 07. Sửa bài thử, chạy lại cả phần đó thì đạt |
| `console-check` | Đạt; lượt đầu một bài của ticket 10 đọc danh sách quá sớm, đã sửa và lặp bốn lần |
| `lab-smoke` | Đạt, có ca quét KT-05 từ lúc bấm tới lúc có kết quả, cảnh báo từ phát hiện, sự kiện quét có nguồn và mã lệnh |
| `lab-events` | 204 kiểm tra đạt. 200/200 lệnh tới Agent trong 5 giây. Mất thông báo: ba lần đo, nhận sau tối đa 22, 18 và 18 giây |
| `lab-upgrade` | Sáu bài đạt; bài mới nâng từ cuối Phase 3 có Agent bản cũ, bản sao chưa có bảng lệnh và đường lùi |
| `lab-console` | 20 ca đạt khi trình duyệt chạy trong container có mạng riêng. Hai lượt chạy thường mỗi lượt đỏ hai ca, khác nhau giữa hai lượt, vì các project khác trên máy liên tục bật container làm Chromium huỷ yêu cầu (`net::ERR_NETWORK_CHANGED`) |

**Review cả đợt** (hai agent, theo `CODING_STANDARDS.md` và theo LLD 9.3). Đã sửa, kèm bài thử: Redpanda mất kết nối bị coi là topic yên; kết quả lệnh xếp sau telemetry dồn; ảnh chụp báo lại bị mất khi hàng đợi đầy; huỷ lệnh hệ thống vừa tự huỷ bị từ chối; khôi phục có thể ghi dở; hạn chứng chỉ so bằng hai đồng hồ; bài thử chờ bằng `time.Sleep`; và các ca còn thiếu ở mục 12 của LLD.

Để lại, chưa sửa:

1. Vòng đọc Kafka của Alert Management và của kho gom kiểm toán (Phase 3) cũng coi lỗi vào group là topic yên. Ở đó hậu quả chỉ là thiếu dòng log, không kết luận sai trạng thái nào. Ba vòng đọc gần giống nhau, nên gộp về `internal/platform` khi sửa.
2. Form của hộp thoại Quét dùng `useState` thay cho react-hook-form như quy ước, vì mỗi lần đổi lựa chọn phải sinh mã đợt mới.
3. Hộp thoại cũ ở trang IoC, trang Luật và thu hồi khẩn cấp có thể bị trình duyệt đóng khi bấm Escape nhiều lần lúc đang gửi. `ModalDialog` mới đã xử lý chỗ này nhưng ba nơi đó chưa dùng.
