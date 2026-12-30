# 20: Biết lớp bảo vệ trên Máy có đang bật không

**What to build:** Trang Máy ghi lớp bảo vệ đang bật, bị tắt hay lỗi kèm lý do. Tắt quá 15 phút thì SOC có cảnh báo; sự cố tắt hàng loạt chỉ thành một cảnh báo. Xem [spec Phase 6](../spec.md), nhu cầu 44–47, điểm (f).

**Blocked by:** [15 · LLD bộ nhận diện và tình trạng lớp bảo vệ](15-lld-bo-nhan-dien-va-lop-bao-ve.md)

**Status:** resolved

- [x] Agent cũ không báo thì hiện "Chưa biết", không hiện là đang bật.
- [x] Tắt 14 phút không có cảnh báo; 16 phút có một cảnh báo mức Cao. Bật rồi tắt lại không sinh cảnh báo dồn dập.
- [x] 21 Máy tắt trong một giờ: một cảnh báo chung.
- [x] Quan hệ với cảnh báo can thiệp đang có đúng như LLD đã chốt.
- [x] Lọc được trang Máy theo tình trạng này.

**Thêm theo [LLD 9.4](../../../docs/06-thiet-ke-chi-tiet/09-04-ket-qua-bao-ve-tai-may.md#phần-hai--tình-trạng-lớp-bảo-vệ), đã duyệt (tự duyệt, 30/12/2026).** Thứ tự làm ở mục 28. Bốn chỗ do người dùng quyết định (30/12/2026): Đ14, Đ15, Đ17 (Q40–Q42) và con số 4 giờ của Đ19 (Q43). Bước 4 đợi [ticket 16](16-phat-hanh-bo-nhan-dien.md).

- [x] 15 phút là tổng thời gian lớp bảo vệ không chạy, theo giờ của server. Bật liền đủ 5 phút mới tính lại từ đầu (mục 20, Đ15, Q42).
- [x] Agent khởi động lại mỗi 14 phút vẫn ra cảnh báo; khởi động lại mỗi ngày trong lúc vẫn tắt thì không có cảnh báo mới. `Status` không có trường này chỉ đổi trang sang "Chưa biết" (mục 19).
- [x] Phiên vẫn sống mà `Status` cách nhau hơn 3 phút: vẫn được cộng và vẫn cảnh báo (mục 20).
- [x] Máy đang nối mà quá 3 phút không có `Status`: cột, bộ lọc và ngăn chi tiết đều ghi "Chưa biết" (mục 24).
- [x] **Tắt máy bình thường và khởi động lại không sinh cảnh báo nào**, kể cả khi Agent làm sai và gửi `OFF` vài giây trước khi mất kết nối. Trang vẫn ghi trạng thái trước đó (mục 20, 24, Đ21).
- [x] `agent-sim` lúc dừng thì giữ trạng thái trước đó, nhiều nhất 5 phút; có cờ để làm sai luật này. Ngủ thì xử như dừng, thức dậy xử như khởi động: Máy đang bật, ngủ cả đêm và tự thức vài lần thì không có cảnh báo (mục 21.1, Đ22).
- [x] Lớp bảo vệ tắt suốt mà Máy chỉ nối vài giây mỗi 14 phút: vẫn có cảnh báo (mục 20).
- [x] **Tin "bị tắt" cũ gửi lại sau khi mất kết nối không sinh cảnh báo** khi lớp bảo vệ đã bật lại trong lúc đó, với 1 và 25 Máy, đứt ở bất kỳ bước nào giữa hàng đợi của Agent và Ack. Vẫn tắt thật thì có cảnh báo trong 2 phút sau khi nối lại (mục 20, ca 48).
- [x] `Status` giữ chỗ ở phiên cũ mà lên bus ở phiên mới không làm một tin lẻ thành "đã chắc" (mục 20, ca 49).
- [x] `agent-sim` giữ nhiều nhất một `Status` chưa được Ack; nối lại thì gửi nốt nó rồi gửi ngay một `Status` mới (mục 21.1).
- [x] Máy đã nói đang tắt được khoảng 1 phút rồi im lặng: cảnh báo khi đủ 15 phút tính cả lúc im lặng, dù tin cuối cùng không có trường này. Agent Management, Redpanda dừng hay đồng hồ nhảy thì không báo giả (mục 20.1, Đ14, Q40).
- [x] 21 Máy tắt cùng lúc: đúng một cảnh báo chung, không cảnh báo riêng nào. 21 Máy rải trong một giờ: các Máy đầu có cảnh báo riêng, tới Máy thứ 21 thì mở một cảnh báo chung có đủ 21 Máy, cảnh báo riêng đã gửi thì giữ (mục 22.1, Đ17, Q41). Đúng như vậy khi tin tồn được đọc bù sau một giờ.
- [x] Đợt chung đã nguội không nhận thêm Máy lẻ: Máy tắt sau đó có cảnh báo riêng. Đợt chung chỉ nhận Máy trong một giờ kể từ lúc mở. Máy được chép vào đợt vẫn đếm theo giờ của chính nó (mục 22.1, Đ18, ca 50).
- [x] Cảnh báo riêng được gửi ngay, kể cả khi một cảnh báo chung còn đang đợi 90 giây (mục 22.4).
- [x] 200 Máy cùng tắt: bản tin đầu tiên và email có đủ 200 Máy. Bị giết rồi gửi lại không tăng số lần (mục 22.4).
- [x] Chưa phát hành bộ nhận diện nào thì `NO_CONTENT` không sinh cảnh báo. Máy đã từng bật rồi mất bộ nhận diện thì có, ở phút 15 (mục 20).
- [x] Bước 4: đã phát hành mà Máy nối mạng đủ 4 giờ vẫn chưa có bộ nhận diện thì có cảnh báo (mục 18.3, 20, Đ19, Q43).
- [x] Cảnh báo ghi trạng thái, lý do và số phút, không chép lời của Agent. Máy đã im lặng thì không nêu số phút (mục 22.2). Trang Cảnh báo có nhãn cho `edr.protection_burst`.
- [x] `command restored` quên các đợt chưa cảnh báo của bản sao, trong cùng giao dịch với các việc đang có của lệnh (mục 20, ca 53).
- [x] Một `Status` có phần bảo vệ sai dạng vẫn cập nhật được tên Máy và số đo hàng đợi (mục 21.3).
- [x] Không gộp với cảnh báo can thiệp; hai cảnh báo dẫn tới nhau qua trang Máy (mục 22.3).
- [x] Tài khoản chỉ có một nhóm thấy cảnh báo chung khi có Máy của nhóm mình trong đó, và chỉ thấy tên các Máy ấy.
- [x] `agent-sim` không để `Status` xếp sau telemetry: nối lại với hàng đợi một giờ thì `Status` vẫn tới trong vài giây, rồi mỗi phút một lần (mục 21.1).
- [x] 10.000 Máy, một kết nối: ngày thường áp kịp 167 `Status` mỗi giây; phút mọi Máy cùng đủ 15 phút thì đọc xong trong 2 phút (mục 26).

**Kết quả (30/12/2026).** Agent giả lập báo lớp bảo vệ trong `Status`; trang Máy có cột, bộ lọc và ngăn chi tiết; Agent Management cộng 15 phút theo giờ server, quét Máy im lặng, gửi cảnh báo riêng hoặc chung; Alert Management và Console hiện cảnh báo chung. Bước 4, làm sau khi gộp [ticket 16](16-phat-hanh-bo-nhan-dien.md): Máy chưa từng có bộ nhận diện, trong lúc server có bản để giao cho nó, nối đủ 4 giờ thì có cảnh báo.

Bài thử theo nhóm tiêu chí:

| Phần | Bài thử |
| --- | --- |
| Hợp đồng, làm sạch, trang, bộ lọc (ca 1, 14, 15, 24, 30, 47) | `test/integration/protection_state_test.go`, `internal/apigateway/machines_test.go`, `web/console/tests/protection.spec.ts`, `web/console/src/machines/protection-text.test.ts` |
| Luật lúc dừng, ngủ, nhịp `Status` của `agent-sim` (ca 25, 36, 52) | `internal/agentsim/protection_layer_test.go` |
| Cộng dồn, vòng quét, cảnh báo riêng, khôi phục (ca 2–4, 6, 11, 18–23, 32–35, 37–39, 43, 45, 48, 49, 52–54) | `test/integration/protection_alert_test.go`, `internal/agentmanagement/protection_alert_test.go` |
| Đợt chung và gửi theo lô (ca 7–9, 26–28, 31, 40–42, 46, 50, 51, phần 21 Máy của ca 19, phần 25 Máy của ca 48) | `test/integration/protection_burst_test.go`, `test/integration/alertmanagement/protection_burst_test.go`, `internal/contract/alertcontract/system_test.go`, `web/console/src/alerts/contracts.test.ts` |
| Máy chưa từng có bộ nhận diện (ca 29 phần 4 giờ, ca 44) | `TestProtectionRaisesMachinesThatNeverGetContent`; câu "việc cần làm" ở `TestProtectionTextStatesWhatWasSeen` |
| Quan hệ với cảnh báo can thiệp (mục 22.3, Đ16) | Không gộp và cùng hiện khi lọc theo Máy: `TestProtectionAlertStaysApartFromTamperAlert`. Liên kết "Cảnh báo của Máy này" ở trang Máy: `web/console/tests/machines.spec.ts` |
| Tải (ca 17) | `TestProtectionBurstLoad`, chỉ chạy khi `EDR_LOAD_TESTS=protection` |

Ca 5 (đồng hồ của Máy lùi một ngày) không có bài riêng: Agent Management không đọc giờ của Máy ở phần này, mọi phép cộng dùng giờ nhận của server. Ca 34 chạy ở cỡ nhỏ (8 và 4 Máy) thay cho 1.000 và 3.000. “Email có đủ 200 Máy” kiểm ở dòng khớp quy tắc email (`TestProtectionBurstEmailCountsEveryMachineOfTheFirstMessage`), chưa gửi thư thật.

**Số đo ca 17**, đo lại sau khi gộp ticket 16 (một kết nối, PostgreSQL thật trong testcontainers, không bật `-race`, `GOMAXPROCS=5`, máy đang chạy việc khác, tải trung bình 11–28 trên 20 lõi):

| Đo | Kết quả | Ngưỡng ở mục 26 |
| --- | --- | --- |
| 10.000 `Status` ngày thường | 43,7 giây, 229 mỗi giây | ít nhất 167 mỗi giây |
| Phút mọi Máy cùng đủ 15 phút | 43,3 giây, 231 mỗi giây | đọc xong trong 2 phút |
| Kết quả của phút đó | đúng một đợt, 10 bản tin, gửi hết trong 0,6 giây | đúng một cảnh báo chung |

Cả hai ngưỡng đạt. Lượt đo trước lúc gộp, khi máy tải nặng hơn (18–99), được 220 mỗi giây và 1 phút 29,5 giây. Số ngày thường thấp hơn nhiều số 670–1.290 ở mục 29 của LLD (đo bằng SQL thẳng, máy ít tải hơn). Bài này gửi `Status` chỉ có phần lớp bảo vệ, không có phần bộ nhận diện.

**Chỗ bài thử chưa phủ.**

- Chưa bài nào đi trọn đường thật "can thiệp rồi tắt": sự kiện `TamperEvent` qua Detection engine và `Status` qua Agent Management cho cùng một Máy. `TestProtectionAlertStaysApartFromTamperAlert` dựng bản tin can thiệp ở đầu vào của Alert Management. Đường thật nằm trong `scripts/lab-smoke.sh`.
- Trang chi tiết cảnh báo không có liên kết thẳng sang trang Máy; từ cảnh báo, người trực mở trang Máy rồi tìm theo tên. Chiều ngược lại có liên kết. LLD không đòi liên kết thẳng.
- Các bước lớp bảo vệ trong `scripts/lab-smoke.sh` (trang Máy, cảnh báo riêng, ca 10 "can thiệp rồi tắt", một đợt chung, tắt máy bình thường, `Status` trước hàng đợi dài) đã viết và qua `bash -n`, **chưa chạy lần nào**; job lab của CI trên PR chạy lần đầu. Lab chưa có bước cho mốc 4 giờ.
- Chưa viết: ba biến thể còn lại của ca 10 (can thiệp bị chặn, tắt không có can thiệp, luật can thiệp đang tạm dừng), phần `lab-upgrade` của ca 1, phần `lab-console` của ca 16, phần `lab-restore` của ca 11 và 53, ca 13 trên lab.
- `agent-sim` không tự báo `NO_CONTENT` khi nó chưa có bộ nhận diện; muốn thử trên lab thì chạy lệnh `protection-set` với `EDR_AGENT_SIM_PROTECTION=error` và `EDR_AGENT_SIM_PROTECTION_REASON=no_content`.

**Để lại cho [ticket 35](35-nang-cap-va-khoi-phuc.md):** ba bảng `agent_protection`, `agent_protection_burst`, `agent_protection_alert` (migration `00031`) vào bài nâng cấp và khôi phục. goose ở đây không cho chạy tệp số nhỏ hơn sau tệp số lớn hơn: database lab nào đã lên 31 mà chưa có `00030` của ticket 16 (chạy nhánh ticket 20 trước lúc gộp) phải `make lab-clean`.

