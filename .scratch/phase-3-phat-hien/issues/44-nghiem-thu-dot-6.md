# 44: Nghiệm thu Đợt 6 và đóng Phase 3

**What to build:** Đợt 6 chạy được trên lab từ đầu tới cuối, nâng cấp được từ Đợt 5, và có bản hướng dẫn đọc cho cả Phase 3. Xem [spec Phase 3](../spec.md), mục Testing Decisions, và [06.17](../../../docs/06-thiet-ke-chi-tiet/17-ioc.md) mục 10, 11, 13.

**Blocked by:** [38 · Nhập danh sách IoC từ tệp CSV](38-nhap-danh-sach-ioc.md), [39 · Thu hồi, loại trừ IoC và xoá danh sách](39-thu-hoi-loai-tru-ioc.md), [40 · Sự kiện mới khớp IoC thành cảnh báo](40-su-kien-moi-khop-ioc-thanh-canh-bao.md), [41 · Một IoC ồn không làm im các IoC khác](41-ioc-on-khong-lam-im-ioc-khac.md), [42 · Đối chiếu IoC mới với 7 ngày đã qua](42-doi-chieu-lui-7-ngay.md), [43 · Đi lại giữa cảnh báo và IoC](43-di-lai-giua-canh-bao-va-ioc.md)

**Status:** resolved

- [x] `make lab-smoke`: Agent giả lập chạy một tệp, sau đó nhập mã băm của tệp; có cảnh báo cho sự kiện cũ, rồi cho sự kiện mới.
- [x] `make lab-console` có ca nhập tệp đúng, nhập tệp sai, thu hồi, loại trừ và Read-only; nhập được chỉ bằng bàn phím.
- [x] `make lab-upgrade` nâng từ Đợt 5 theo thứ tự triển khai ở 06.17 mục 10; luật đang chạy không có khoảng trống mới.
- [x] Đã thử đường lùi ở 06.17 mục 10: tạm dừng luật "Đối chiếu IoC", lùi Detection engine, luật của SOC vẫn chạy.
- [x] 04.3 mục 9.10 và 9.11 cập nhật dòng `Hiện trạng` và sơ đồ nếu có khung nét đứt thành thật.
- [x] Code review cả đợt theo `CODING_STANDARDS.md`; điểm phát hiện được sửa hoặc ghi rõ lý do.
- [x] Có bản tóm tắt và hướng dẫn đọc Phase 3 theo `docs/agents/phase-guide.md`, liên kết từ `README.md`.
- [x] `make check` đạt.

## Comments

**25/12/2026** Bằng chứng theo từng ô, chạy ở máy:

1. `make lab-smoke` đạt trên project mới dựng: Agent giả lập chạy tệp bằng lệnh mới `run-file`, chưa nhập thì không có cảnh báo, nhập mã băm qua Console thì sự kiện cũ thành cảnh báo, một Máy khác chạy tệp thì có cảnh báo cho sự kiện mới.
2. `make lab-console` đạt 19/19. Ca 19 nhập tệp sai rồi tệp đúng chỉ bằng bàn phím, mở IoC từ cảnh báo, thu hồi, loại trừ và Read-only.
3. `scripts/lab-upgrade-phase3-dot5.sh` (mới, đã thêm vào `make lab-upgrade`) đạt 18 kiểm: nâng từ `20af3f8` theo thứ tự ở 06.17 mục 10, luật đang chạy không có khoảng trống mới, sự kiện ghi trước khi có cột `ioc_keys` vẫn được đối chiếu lùi. Bốn script nâng cấp cũ để CI chạy.
4. Cùng script: tạm dừng luật "Đối chiếu IoC", lùi Detection engine, luật `certutil` vẫn ra cảnh báo số lần 3, không có khoảng trống mới.
5. 04.3 v1.7: dòng `Hiện trạng` của các luồng Đợt 6.
6. Code review cả đợt (`20af3f8..HEAD`) theo `CODING_STANDARDS.md`. Không thấy vi phạm ở giới hạn tần suất, thử lại, consumer group, gộp cảnh báo, bí mật, kiểm cấu hình và ngân sách tắt máy. Hạn IoC so với `now()` của database là hạn của dữ liệu, không phải phép kiểm độ mới, nên không đổi. Đã sửa:
   - `q`, `value` và `list` không phải UTF-8 hay có ký tự NUL trả 503 thay vì 400 ([`ioc.go`](../../../internal/apigateway/ioc.go), có bài thử đỏ trước).
   - Migration `00005` của Alert Management quét cả bảng `alert` dưới khoá độc quyền để kiểm bốn ràng buộc mới; nay thêm bằng `NOT VALID` (dòng cũ đều NULL).
   - Chú thích sai về `NOT VALID` rồi `VALIDATE` trong migration `00006` của Detection engine.
7. [`docs/phase/03-phat-hien-canh-bao-va-dieu-tra.md`](../../../docs/phase/03-phat-hien-canh-bao-va-dieu-tra.md), bốn sơ đồ SVG đã xem trên nền sáng và tối, liên kết từ `README.md`.
8. `make check` đạt qua CI của PR #13, chạy cùng các bước: cả 16 job xanh trên `6a177c9` (nay là `ea1ba95`, cùng nội dung) (lint, test, console-check, secrets, lab-mtls, lab-smoke, lab-events, lab-upgrade, lab-console). Không chạy lại trọn bộ ở máy.

**Lỗi lộ ra khi nghiệm thu, đã sửa.** Lượt smoke đầu đỏ một kiểm của Phase 2, "ClickHouse trở lại: Ghi kho về Bình thường". Nguyên nhân: Vector xoá số đo nội bộ không đổi quá 300 giây, gồm bộ đếm `edr_kafka_source_delivery_failures_total` mà Tình trạng thu thập cần (ticket 21 của Phase 2). CI không thấy vì tới bước đó trước khi hết 300 giây. Hai cấu hình Vector nay giữ riêng bộ đếm này; `TestDeliveryFailureCountersSurviveIdleExpiry` đỏ trước khi sửa. Ghi ở LLD 9.1, dòng thay đổi 25/12/2026.
