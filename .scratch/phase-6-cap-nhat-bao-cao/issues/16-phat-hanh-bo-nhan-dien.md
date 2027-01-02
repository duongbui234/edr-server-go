# 16: Phát hành bộ nhận diện mã độc

**What to build:** Administrator bấm Phát hành, mọi Máy lên bản mới và chỉ tải những tệp đã đổi. Ở ticket này chưa có nhóm thử nên Console nhắc là đang phát hành thẳng. Xem [spec Phase 6](../spec.md), nhu cầu 32, 37, 41, 43, ngưỡng Q35.

**Blocked by:** [10 · KT-05 tự lên phiên bản mới](10-kt-05-len-phien-ban-moi.md), [15 · LLD bộ nhận diện và tình trạng lớp bảo vệ](15-lld-bo-nhan-dien-va-lop-bao-ve.md)

**Status:** resolved

- [x] Nhập xong chưa Máy nào nhận; bấm Phát hành mới bắt đầu.
- [x] Bản 300 MB đổi 2 trong 100 tệp: Agent chỉ tải 2 tệp. 100 Agent lên bản mới trong 10 phút. **Đo 30/12/2026:** Agent thứ 100 nạp xong sau 300,5 giây kể từ lúc bấm Phát hành (giãn cách mặc định 5 phút); mỗi Agent tải 2 tệp, 6.000.000 byte.
- [x] Agent chỉ thay bản cũ khi đã đủ tệp và kiểm xong. Đứt giữa chừng thì vẫn dùng bản cũ.
- [x] Trang Máy ghi bản đang nạp, và lọc được Máy còn dùng bản cũ.
- [x] Bản đang phát hành và bản trước không xoá được. Bản không còn ai cần tự rời kho.

**Thêm theo [06.20](../../../docs/06-thiet-ke-chi-tiet/20-update-service.md#phần-hai--phát-hành-bộ-nhận-diện), đã duyệt (tự duyệt, 30/12/2026).** Phần của ticket này ở mục 38.

- [x] Agent tải xong thì hỏi server ngay trước khi thay; không được trả lời thì giữ bản đang chạy (mục 24.4, 26.1).
- [x] Phía Agent là ba bảng: sổ (mục 24.1), thứ tự ưu tiên (mục 24.2), định nghĩa lần chết (mục 24.4). Thứ tự ưu tiên là một hàm thuần, test đi hết các dòng bằng dữ liệu (mục 24.5). Năm điều ở mục 20.4 luôn đúng.
- [x] Windows, Agent hay công cụ quét chết đột ngột ba lần trước khi bản mới chạy yên đủ 8 giờ cộng dồn thì Máy tự về bản cũ và báo lỗi (ca 63, 83, 121). Tắt mở bình thường bao nhiêu lần, ở lúc nào, cũng không tính (ca 115, 119), kể cả khi Windows tắt công cụ quét trước Agent (ca 134). Máy chết quá sớm để tự báo: sau ba quãng chạy server ghi lỗi.
- [x] Gói đã hỏng trên một Máy chỉ được thử lại khi Máy đó không còn bản nào dùng được, 24 giờ một lần (ca 116, 138).
- [x] Công cụ quét nạp quá 10 phút chưa xong: Agent khởi động lại nó với bản cũ và báo lỗi. Không tính lúc Máy ngủ (ca 133).
- [x] Mỗi `Status` mang số lần chết của bản đang chạy, từ tin đầu tiên sau khi bật lại (mục 25.1).
- [x] Đĩa hết sạch chỗ thì Agent vẫn ghi được sổ và rời được bản đã rút (ca 136).
- [x] Mọi nội dung kèm tối đa 16 lệnh rút. Agent chép vào sổ và dùng một phép so để biết phải rời, được về, được nạp bản nào (mục 23.3). Phải rời thì về bản trước trên đĩa ngay, không cần mạng (ca 127, thử bằng nội dung dựng sẵn). Còn lần lỗi chưa báo được thì chưa xin nạp gì thêm.
- [x] Nội dung đổi giữa lúc nạp thì nạp xong là xét lại ngay (ca 123).
- [x] Agent chết giữa lúc nạp thì chạy bản cũ và xin phép lại, không tải lại; đã đổi xong thì chạy tiếp bản mới (ca 104).
- [x] Máy đã chết ba lần vì một bản mà còn bản khác dùng được thì không thử lại bản đó, dù có dấu mới (ca 106).
- [x] Đăng ký lại với cùng server thì Agent giữ nguyên sổ (ca 108). Một lần nạp hỏng không chặn nâng cấp Agent (ca 110).
- [x] Các đường phát hành chạy đúng câu lệnh và thứ tự ở bảng của mục 26.5; dấu trong nội dung luôn bằng cột `mark` (ca 99, 111).
- [x] Agent cũ hiện "Agent chưa hỗ trợ" ngay từ phiên đầu, không phải "Chưa biết" (mục 25.4).
- [x] Trang Máy lọc được theo tám trạng thái ở mục 28, không chỉ "bản cũ".
- [x] Phát hành đua với xoá gói: đúng một bên thắng.
- [x] Bản đang phát hành thành bản trước khi có bản mới; bản trước nữa tự rời kho sau một giờ.
- [x] Hợp đồng ghi rõ Agent phải gửi `Status` mỗi phút, kèm số tệp đã cách ly từ lúc nạp bản đang chạy và dấu lớn nhất từng thấy. Số quá lớn không chặn bên đọc (ca 109).

**Kết quả (30/12/2026):** Administrator bấm Phát hành hay Phát hành ngay thì bản mới tới mọi Máy; Agent giả lập tải phần đã đổi, xin phép, nạp, tự về bản cũ khi cần và báo trong `Status`; trang Gói cập nhật và trang Máy hiện kết quả. Phần server ở `internal/agentmanagement/content_*.go`, `internal/agentgateway/content_load.go`, `internal/apigateway/content_rollout.go`; phần Agent ở `internal/agentsim/content*.go`; Console ở `web/console/src/packages/content-*.tsx` và `web/console/src/machines/content.tsx`; thiết kế ở [06.20 mục 20 tới 40](../../../docs/06-thiet-ke-chi-tiet/20-update-service.md#phần-hai--phát-hành-bộ-nhận-diện), những chỗ làm khác ghi ở dòng Thay đổi của ticket này. Bài thử đầu-cuối ở `test/integration/content_agent_test.go`: PostgreSQL, Redpanda và Agent Gateway thật.

**Gộp với ticket 11 và 12 (30/12/2026):** bộ nhận diện nối vào bên canh lần chạy thử của ticket 12. Mốc chờ trước khi khởi động lại để nâng cấp Agent đổi từ "nạp đủ 1 phút" thành "chạy yên đủ thời gian chạy thử" (10 phút), vì mốc cũ để bộ nhận diện chết sau hai phút làm bản Agent mới bị ghi là hỏng ([06.20 mục 24.4](../../../docs/06-thiet-ke-chi-tiet/20-update-service.md#244-xin-phép-thay-và-tự-về-bản-cũ)). Hai luật chạy cùng nhau thử ở `internal/agentsim/content_trial_test.go` và `TestSessionCommandUpgradesWhileRunningContent` (ca 140).

**Gộp với ticket 13 (30/12/2026):** tự ngừng và khoá sau khôi phục của ticket 13 chỉ cho phiên bản Agent. Phần của `command restored` dành cho bộ nhận diện ([06.20 mục 27.3](../../../docs/06-thiet-ke-chi-tiet/20-update-service.md): giữ bản đang thử, tạm dừng bản đang phát hành, Agent Management tự nhận ra lúc khởi động) chưa có mã; theo mục 38 đó là việc của ticket 19.

**Để lại cho ticket sau:**

- Ticket 17: chưa RPC nào chọn được nhóm thử, bài thử đặt `content_rollout.trial_group_id` bằng SQL. Đường phát hành có nhóm thử đã viết theo mục 26.5 ở server. `MachineContent` chỉ có cờ `in_trial`, không có số phiên bản đang thử. Đồng hồ thử, lượt quét, `waiting_for`, `silent` chưa có.
- Ticket 18: giữ lại, Cho đi tiếp, Bỏ, cảnh báo, `quarantined_files`. Lệnh rút đã đi từ server xuống và Agent đã làm theo, nhưng chưa việc nào sinh ra nó.
- Ticket 19: Tạm dừng, Chạy tiếp, Quay lại, `command restored` cho phần này (`content_rollout.database_ref` đã có trong migration).
- Đo "100 Agent trong 10 phút": **đã đo** 30/12/2026, xem mục "Đo" dưới đây.
- Một bên đọc `Status` bận khoảng 65% ở 10.000 Máy ([06.20 mục 39 việc 11](../../../docs/06-thiet-ke-chi-tiet/20-update-service.md#39-việc-còn-mở)).

**Chưa chạy trên lab:** bước "Phát hành bộ nhận diện mã độc" của `scripts/lab-smoke.sh` đã viết và qua `bash -n` nhưng chưa chạy lần nào; job lab của CI trên PR chạy lần đầu.

**Đo 30/12/2026** (`EDR_LOAD_TESTS=content make lab-load`, commit `7045e7b0`; 100 Agent × 2 sự kiện/giây; gói 100 tệp × 3.000.000 byte, đổi 2 tệp; đường ra cổng Agent bóp 1 Gbit/s; giãn cách 5 phút là mặc định sản phẩm, lab thường đặt 5 giây):

| Số đo | Kết quả |
| --- | --- |
| Bấm Phát hành tới Agent thứ 100 nạp xong | 300,5 giây (p50 157,8; p95 296,3); server thấy 100/100 sau 301,5 giây |
| Byte nội dung mỗi Agent tải | 6.000.000 (2 tệp), chưa kể `package.manifest`; cả 100 Agent 600.000.000 |
| Gateway trả 503 vì trần 32 lượt | 0 lần; số lượt cùng lúc cao nhất lấy mẫu được (2 giây một lần) là 1 |
| `Ack` p95 từ lần gửi đầu, trước khi bấm / lúc phát hành | 1.088 ms / 1.104 ms |
| `Ack` p99 từ lần gửi đầu, trước khi bấm / lúc phát hành | 1.198 ms / 2.616 ms |
| Lô phải gửi lại, trước khi bấm / lúc phát hành | 12,7% / 14,4% |
| Sự kiện mất | 0 trên 216.000 |

- Thời gian gần như toàn bộ là giãn cách 5 phút. 100 Agent tải rải ra nên không tới gần trần 32 lượt; bài này không cho biết hành vi khi giãn cách ngắn.
- `Ack` p95 khoảng 1 giây đã có từ trước khi bấm: hơn một phần mười số lô phải gửi lại (theo bài tải gói, lý do thường là Gateway đang xử lý đủ 64 lô). p99 lúc phát hành cao hơn gấp đôi nền; chưa tìm nguyên nhân.
- Máy đo dùng chung với các lab khác: 20 CPU, tải 1 phút trung bình 7,7, lớn nhất 25,3 (gồm cả bài thử).
- Bài không đo: 100 Máy giả chung một đĩa nên tệp của bản cũ được đặt sẵn bằng hard link, không tải qua mạng, và 98 tệp không đổi được hard link thay vì chép. Thời gian mỗi Máy chép gần 300 MB trên đĩa của nó không nằm trong số đo.
