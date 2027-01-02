# 26: Máy đạt, không đạt và chưa biết

**What to build:** Trang Máy cho biết mỗi Máy đạt hay không và vì tiêu chí nào, lọc được theo từng tiêu chí. Administrator chỉnh các mốc thời gian cho cả tổ chức. Xem [spec Phase 6](../spec.md), nhu cầu 57–59, bảng Q24.

**Blocked by:** [14 · Hạ phiên bản chỉ khi có xác nhận](14-ha-phien-ban-co-xac-nhan.md), [16 · Phát hành bộ nhận diện mã độc](16-phat-hanh-bo-nhan-dien.md), [20 · Biết lớp bảo vệ trên Máy có đang bật không](20-tinh-trang-lop-bao-ve.md), [25 · LLD dashboard, tiêu chí và số liệu theo ngày](25-lld-dashboard-va-so-lieu-theo-ngay.md)

**Status:** ready-for-agent

- [ ] Đủ sáu tiêu chí, mỗi tiêu chí có đạt, vi phạm, chưa biết.
- [ ] Tiêu chí không áp dụng thì tính là đạt: nhóm không đặt đích, chưa phát hành bộ nhận diện nào.
- [ ] Chỉ đếm Máy còn Agent hiện hành, trong phạm vi nhóm của người xem.
- [ ] Đổi mốc thời gian thì kết quả đổi theo ngay, có kiểm toán. Chỉ Administrator có phạm vi toàn bộ đổi được.
- [ ] Sau khi nâng cấp server, Agent cũ là "Chưa biết", không thành không đạt hàng loạt.

**Thêm theo ticket 15, đã duyệt (tự duyệt, 30/12/2026).**

- [ ] Tiêu chí bộ nhận diện dùng đúng câu ở [06.20](../../../docs/06-thiet-ke-chi-tiet/20-update-service.md#phần-hai--phát-hành-bộ-nhận-diện) mục 28, với hạn là mốc Administrator chỉnh và đếm theo [LLD 9.14 mục 3.5](../../../docs/06-thiet-ke-chi-tiet/09-14-dashboard-va-so-lieu-theo-ngay.md#35-máy-nợ-gì-từ-lúc-nào). Bản đang phát hành bị tạm dừng thì so với bản trước, và hạn đứng lại; không có bản trước thì không Máy nào vi phạm vì quá hạn.
- [ ] Tiêu chí lớp bảo vệ theo bảng ở [LLD 9.4](../../../docs/06-thiet-ke-chi-tiet/09-04-ket-qua-bao-ve-tai-may.md#phần-hai--tình-trạng-lớp-bảo-vệ) mục 24, câu chấm ở [LLD 9.14 mục 3.4](../../../docs/06-thiet-ke-chi-tiet/09-14-dashboard-va-so-lieu-theo-ngay.md#34-sáu-tiêu-chí): vi phạm ngay khi Agent báo tắt hoặc lỗi, không đợi 15 phút. Máy tắt nguồn bình thường thì giữ trạng thái trước đó, nên sáng hôm sau không có cả tổ chức "không được bảo vệ".
- [ ] Đọc lớp bảo vệ bằng phép nối ở mục 24 của LLD đó, không đọc thẳng cột `state`: Máy đang nối mà quá 3 phút không báo là "Chưa biết", dù tin cuối nói "đang bật".
- [ ] Chưa phát hành bộ nhận diện nào (`content.state = 'none'`) thì Máy báo thiếu bộ nhận diện vẫn đạt tiêu chí lớp bảo vệ. Sau lần phát hành đầu tiên thì là vi phạm.

**Thêm theo ticket 25, đã duyệt (tự duyệt, 02/01/2027).** Thiết kế ở [LLD 9.14](../../../docs/06-thiet-ke-chi-tiet/09-14-dashboard-va-so-lieu-theo-ngay.md) mục 3, 7, 8, 9.1, 10, 13. Cột "Đối chứng" ở mục 14 là lỗi cố ý đưa vào để chắc rằng bài bắt được; mỗi ca có đối chứng thì chạy cả đối chứng.

Chấm điểm:

- [ ] Một chuỗi phép nối duy nhất (mục 3.2), ghép từ các hằng đang có, `policyDutyJoin` (mục 3.4) và `owedJoin` (mục 3.5). Trang Máy, và sau này dashboard, đều dùng nó.
- [ ] Sửa lỗi đang có ở dòng `failed` của `contentStateJoin` trong `content_target.go` (mục 3.3): chỉ là `failed` khi Máy chạy bản **thấp hơn** bản để so. Nhãn "Không nạp được bản mới" trên trang Máy hôm nay sai vì lỗi này. Ca 55.
- [ ] Bỏ `clate` khỏi `contentStateJoin`. `MachineContent.overdue` lấy từ tiêu chí bộ nhận diện, nên cột và tiêu chí luôn khớp. Ca 7.
- [ ] Sửa các chỗ còn nói "3 ngày từ `effective_from`": chú thích ở `content_target.go`, `content_operate.go` (`ResumeContentRelease`), `internal/apigateway/machines.go`, `web/console/src/machines/contracts.ts`. Cột `effective_from` và mọi chỗ ghi nó giữ nguyên.
- [ ] Bài tích hợp đang dời `effective_from` để thử `overdue` (`content_operate_test.go`, `content_load_test.go`) chuyển sang dời mốc trong `agent_behind`.

Ghi mốc (mục 3.5 tới 3.7):

- [ ] Một migration, số kế tiếp của Agent Management: hai bảng `agent_behind` và `compliance_threshold`, kèm quyền cho role runtime. Có `lock_timeout`, có `Down`.
- [ ] Vòng quét mỗi phút, theo lô 200 Máy, mỗi lô một giao dịch `READ COMMITTED`; Máy đang bị khoá thì bỏ qua. Hai đồng hồ lệch quá 2 phút thì vẫn quét nhưng chỉ xoá mốc.
- [ ] Cuối `OpenSession`, `ReportPolicy` và `applyStatus` chạy câu 4 rồi câu 3, trong giao dịch đang giữ khoá Agent. Chuyển nhóm không chạy câu nào.
- [ ] `command restored` chạy câu 5 trong giao dịch của nó.
- [ ] Ba số đo `behind_swept_timestamp_seconds`, `behind_sweep_seconds`, `behind_future_agents` (mục 13). Repo chưa có luật cảnh báo Prometheus nào, nên chỉ cần số đo; ngưỡng cần chú ý ghi ở bảng đó.
- [ ] Ca 5, 6, 33 tới 46, 48, 50 tới 59. Ca 49 là bài mô phỏng ngẫu nhiên và **bắt buộc**: kịch bản viết tay chỉ phủ tình huống người viết đã nghĩ tới. Bài phải có đợt thử, nạp hỏng và Thử lại.

Trang Máy (mục 7):

- [ ] Cột **Đánh giá**, và ngăn chi tiết ghi từng tiêu chí với lý do và từ lúc nào.
- [ ] Bộ lọc `compliance`, `rule`, `agent_version`, và `upgrade_state=none`. `rule` không kèm `compliance` thì 400.
- [ ] Chọn 51 Máy của trang trước, đánh giá sau, khi bộ lọc không cần đánh giá. `SET LOCAL jit = off` ở cả hai câu. Ca 8 (phần trang Máy), 27.
- [ ] Gateway so lại từng Máy với bộ lọc đã gửi; Agent Management bản cũ bỏ qua bộ lọc thì trả 503, không trả mọi Máy. Ca 26.

Mốc đánh giá (mục 8):

- [ ] `GET` và `PUT /compliance-thresholds`, trang **Mốc đánh giá Máy**. Hai người cùng sửa thì người sau nhận 409 và thấy mốc mới. Ca 21.
- [ ] Hành động `compliance_thresholds.write` chỉ cho Administrator có phạm vi toàn bộ; kiểm toán `compliance_thresholds.update` ghi mốc cũ và mới, cả khi bị từ chối.

Hợp đồng và tài liệu đi cùng mã (mục 9.1, 15):

- [ ] Tệp mới `machine_compliance.proto`: ticket này tạo tệp với hai RPC về mốc đánh giá; RPC đếm Máy thuộc ticket 27, RPC xu hướng thuộc ticket 29. Khối ở LLD 9.14 mục 9.1 khi đó chia theo phần đã có mã, và `scripts/proto-sync.sh` thêm dòng so khối đó. Trường mới của `agent_administration.proto` chép vào khối của 06.11, 06.20 mục 25.2 và 06.21 mục 12.3. RPC mới vào danh sách danh tính được phép, chỉ cho API Gateway.
- [ ] OpenAPI nháp, 06.23 mục 3 (bỏ nhãn "chưa có mã" ở tuyến của ticket này) và dòng Hiện trạng của 04.3 mục 9.14.
- [ ] Ca 1 tới 4 và 28 ở mục 14 cho sáu tiêu chí.
