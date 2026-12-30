# 11: Cả nhóm cùng tải mà sự kiện vẫn về đều

**What to build:** 100 Agent cùng tải gói 100 MB trong lúc vẫn gửi sự kiện. Gateway giới hạn số lượt tải cùng lúc, Agent quá lượt thì thử lại sau. Xem [spec Phase 6](../spec.md), nhu cầu 20, 21, ngưỡng Q35, và [06.21 mục 11](../../../docs/06-thiet-ke-chi-tiet/21-nang-cap-agent.md#11-giới-hạn-lượt-tải-của-gateway).

**Blocked by:** [10 · KT-05 tự lên phiên bản mới](10-kt-05-len-phien-ban-moi.md)

**Status:** resolved

- [x] Mặc định 32 lượt cùng lúc, mỗi Agent một lượt cho mỗi loại gói. Quá giới hạn thì trả 503 kèm `Retry-After` ngẫu nhiên; Agent chờ đúng số đó rồi tải tiếp, không dội vào cùng một lúc.
- [x] Agent có đường truyền rất chậm không giữ lượt mãi: quá 5 phút thì bị cắt và phải xếp hàng lại, Agent khác không phải đợi.
- [x] 100 Agent, gói 100 MB, chờ ngẫu nhiên 1 phút: xong trong 10 phút.
- [x] `Ack` p95 không chậm hơn bài tải đều quá 20%, đo ở giới hạn 16, 32 và 64; ghi số vào LLD. Không đạt thì báo số thật cho người dùng quyết, không tự nới.
- [x] Agent đang giữ lượt mà mất kết nối thì lượt được trả lại.
- [x] Có số đo lượt tải đang chạy và lượt bị từ chối.

**Kết quả (30/12/2026):** Gateway cho tối đa 32 lượt tải gói cùng lúc, mỗi Agent một lượt cho mỗi loại gói. Mã ở `internal/agentgateway/download_limit.go`; bài đo là bài `download` của `scripts/lab-load.sh`, chạy khi gọi tên: `EDR_LOAD_TESTS=download make lab-load`. Số đo và điều kiện máy ở [06.21 mục 11](../../../docs/06-thiet-ke-chi-tiet/21-nang-cap-agent.md#11-giới-hạn-lượt-tải-của-gateway).

- Bảy lượt đầy đủ (trần 16 hai lượt, 32 ba lượt, 64 hai lượt): Agent cuối tải xong sau 84–92 giây, không mất hay trùng sự kiện nào.
- `Ack` p95 lúc cả nhóm tải bằng 0,09–1,06 lần lúc tải đều, tính từ lần gửi đầu của lô như Q33 định nghĩa.

**Chưa chứng minh được:** dấu tích ở dòng `Ack` là theo đúng định nghĩa của ngưỡng, nhưng số đo chưa đủ nhạy. Lúc tải đều đã có 10–17% số lô phải chờ một giây vì `RETRY_LATER`, nên p95 của nền là khoảng chờ này. Chỉ tính lần gửi được nhận thì sáu trong bảy lượt chậm hơn quá 20%, trên một máy dùng chung mà hai quãng không tải gì cũng lệch nhau tới 2,9 lần. Người dùng quyết có nhận kết quả này không (06.21 việc mở 1). **Đã nhận** (người dùng, 30/12/2026, Q46).

**Để lại cho [ticket 16](16-phat-hanh-bo-nhan-dien.md):** chỗ đếm nhận sẵn loại gói thứ hai. Tuyến `/pkg/content/` đã dùng chung trần với gói Agent và có chỗ riêng cho mỗi Agent, không phải sửa gì ở Gateway.

**Để lại cho [ticket 36](36-nghiem-thu-va-dong-phase-6.md):** đo lại ngưỡng này trên máy không chạy việc khác. Báo cáo của bài có sẵn cả hai cách tính `Ack` và tỉ lệ lô phải gửi lại.
