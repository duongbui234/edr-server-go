# Spec: Phase 0 — Lab và hợp đồng giả lập

Status: ready-for-agent

Nguồn: [kế hoạch triển khai, Phase 0](../../docs/04-ke-hoach-trien-khai-backend-va-console.md) (việc 0.2–0.4); các quyết định Q1–Q26 chốt trong buổi grill ngày 08/12/2026; [06.1](../../docs/06-thiet-ke-chi-tiet/01-giao-tiep-agent-server.md); bài thử mẫu `lab/mtls`.

## Problem Statement

Người triển khai backend EDR Server mới có tài liệu (04.3, kế hoạch, LLD 06.1, 06.4, 9.1) và một bài lab mTLS chạy trong một tiến trình. Chưa có repo code, chưa có môi trường chạy được, chưa có hợp đồng protobuf được kiểm tra tự động, và chưa có agent nào để gửi dữ liệu thử. Không có ba thứ này thì không phase nào sau đó (danh tính agent, đường nhận sự kiện, phát hiện, console) có chỗ để chạy và kiểm thử. Agent Windows thật do đội khác làm và chưa sẵn sàng, nên backend phải tự có một agent giả lập đóng đúng vai client.

Người triển khai cũng cần nền móng đạt chuẩn enterprise ngay từ đầu: ranh giới container của 04.3 được giữ bằng công cụ, mỗi service sở hữu dữ liệu của mình, CI chặn thay đổi phá hợp đồng, và mọi service có cùng một nền tảng vận hành (cấu hình, log, metric, trace, health, tắt êm).

## Solution

Một repo code chạy được, gồm:

- Hai service backend đầu tiên theo 04.3: **Agent Gateway** và **Agent Management**, chạy thành hai tiến trình, nói chuyện qua gRPC nội bộ.
- Một môi trường lab dựng bằng một lệnh trên Compose, có đủ PostgreSQL, Redpanda, Vector, ClickHouse, có healthcheck, dữ liệu còn sau khi restart, không mở cổng quản trị kho dữ liệu ra ngoài.
- Hợp đồng protobuf giữa **agent** và Gateway (hợp đồng lab, theo 06.1 và bản nháp 06.11), và giữa Gateway và Agent Management (hợp đồng nội bộ), được lint và kiểm tra tương thích trong CI.
- Bắt tay mTLS trên một cổng với CA lab, thoả năm điều kiện của việc 0.2.
- Một **agent giả lập** giữ khoá, định danh và hàng đợi qua các lần restart, chạy lại được kịch bản máy KT-05 gửi ba lần đăng nhập sai.
- CI trên GitHub Actions và lệnh `make check` tương đương trên máy.

Phase 0 không làm đúng các cam kết dữ liệu của phase sau: Gateway trả `Ack` khi nhận được lô mà chưa ghi Redpanda (việc 2.1 làm đúng), Enroll lưu PostgreSQL ở mức đơn giản (việc 1.3 làm đủ).

## User Stories

### Môi trường lab

1. Là người triển khai backend, tôi muốn dựng toàn bộ lab bằng một lệnh trên máy sạch, để không phải cài tay từng thành phần.
2. Là người triển khai backend, tôi muốn mọi image được ghim phiên bản cụ thể, để lab dựng hôm nay và tháng sau giống nhau.
3. Là người triển khai backend, tôi muốn mỗi kho dữ liệu có healthcheck, để service chỉ khởi động khi kho đã sẵn sàng.
4. Là người triển khai backend, tôi muốn dữ liệu PostgreSQL, Redpanda và ClickHouse còn nguyên sau khi restart lab, để thử các ca lỗi có trạng thái.
5. Là người triển khai backend, tôi muốn xoá sạch lab bằng một lệnh, để làm lại từ đầu khi cần.
6. Là người kiểm tra bảo mật, tôi muốn kho dữ liệu không mở cổng quản trị ra mạng ngoài máy, theo điều kiện của việc 0.2.
7. Là người triển khai backend, tôi muốn chỉ cổng agent của Gateway được công bố ra ngoài mạng Compose, để bề mặt tấn công của lab giống bản triển khai thật.
8. Là người triển khai backend, tôi muốn mật khẩu và khoá nằm trong tệp cục bộ không commit, có tệp mẫu đi kèm, để không lộ bí mật lên Git.
9. Là người triển khai backend, tôi muốn một smoke test chạy sau khi dựng lab và báo rõ từng điều kiện đạt hay không, để biết lab dùng được.

### Dữ liệu theo service

10. Là Agent Management, tôi muốn có database và role PostgreSQL riêng, để chỉ tôi đọc ghi được token, **agent** và chứng chỉ.
11. Là Agent Gateway, tôi muốn có database và role riêng cho mốc đã nhận, để dữ liệu của tôi không lẫn với service khác.
12. Là người kiểm tra bảo mật, tôi muốn role của service này không đọc được database của service khác, theo kế hoạch mục 5.
13. Là người triển khai backend, tôi muốn mỗi service tự chạy migration có phiên bản khi khởi động trong lab, để schema luôn khớp với code.
14. Là người triển khai backend, tôi muốn migration chạy được trên database sạch và trên database đã có dữ liệu, theo kế hoạch mục 5.

### Nền tảng chung của service

15. Là người vận hành, tôi muốn mọi service đọc cấu hình từ biến môi trường và báo lỗi rõ khi thiếu biến bắt buộc, để cấu hình sai bị phát hiện ngay lúc khởi động.
16. Là người vận hành, tôi muốn log JSON có tên service, mức log và trace ID, để gom log và tìm theo một request.
17. Là người vận hành, tôi muốn mọi service có `/healthz` (còn sống) và `/readyz` (sẵn sàng nhận việc, đã kiểm phụ thuộc), để Compose và sau này Kubernetes biết khi nào chuyển traffic.
18. Là người vận hành, tôi muốn mọi service xuất metric Prometheus, để đo được tải và lỗi từ Phase 0.
19. Là người vận hành, tôi muốn trace OpenTelemetry bật được bằng cấu hình, để theo một lần gửi lô qua Gateway sang Agent Management.
20. Là người vận hành, tôi muốn service nhận tín hiệu dừng thì ngừng nhận kết nối mới, chờ việc đang làm xong trong một hạn, rồi thoát, để restart không làm hỏng dữ liệu.
21. Là người kiểm tra bảo mật, tôi muốn image của service chạy bằng user không phải root trên nền tối giản, để giảm bề mặt tấn công.
22. Là người triển khai backend, tôi muốn cổng quản trị (metric, health) tách khỏi cổng nghiệp vụ, để không lộ metric ra cổng agent.

### CA lab

23. Là người vận hành, tôi muốn tạo CA lab bằng một lệnh con của Agent Management, để không phải dùng công cụ ngoài.
24. Là người kiểm tra bảo mật, tôi muốn khoá riêng của CA chỉ nằm trong volume mà riêng Agent Management đọc được, theo 04.3 mục 2 ("tuyệt đối tránh" khoá CA trong mã nguồn hoặc image).
25. Là Agent Gateway, tôi muốn chỉ nhận chứng chỉ công khai của CA, để kiểm chứng chỉ **agent** mà không giữ khoá ký.
26. Là người kiểm tra bảo mật, tôi muốn CI quét và chặn mọi khoá riêng hay bí mật bị commit.

### Hợp đồng

27. Là người triển khai backend, tôi muốn hợp đồng **agent** ↔ Gateway viết bằng protobuf và sinh sẵn code Go, để không đặt và đọc trường bằng tên chuỗi như bài lab.
28. Là đội agent, tôi muốn lấy tệp `.proto` từ một module riêng, để tự sinh code C++.
29. Là Techlead, tôi muốn hợp đồng lab nằm trong package có chữ `lab`, để không ai nhầm nó là schema chính thức (kế hoạch việc mở 10 vẫn mở).
30. Là người triển khai backend, tôi muốn hợp đồng Gateway ↔ Agent Management nằm trong package `internal` riêng, để phân biệt hợp đồng giữa các service với hợp đồng phát cho đội agent.
31. Là người triển khai backend, tôi muốn CI báo đỏ khi một thay đổi protobuf phá tương thích với `main`, theo điều kiện của việc 0.3.
32. Là người triển khai backend, tôi muốn CI báo đỏ khi ai sửa `.proto` mà quên sinh lại code.
33. Là người triển khai backend, tôi muốn proto Phase 0 chỉ chứa phần đã có LLD (phiên và chiều gửi lên theo 06.1, Enroll theo 06.11), còn policy, lệnh, `Status` và kết quả lệnh thêm sau mà không phá tương thích, nhờ dải số đã chừa sẵn.
34. Là client phiên bản cũ, tôi muốn vẫn chạy được với server sau một thay đổi tương thích, theo điều kiện của việc 0.3.

### Đăng ký (Enroll)

35. Là người triển khai backend, tôi muốn bản nháp LLD 06.11 có trước khi code Enroll, theo 04.3 mục 18.
36. Là **agent** mới cài, tôi muốn gọi Enroll qua TLS chỉ xác thực server, gửi token và CSR, để nhận chứng chỉ riêng.
37. Là Agent Management, tôi muốn kiểm token và chữ ký CSR, rồi tự chọn `agent_id` và ghi vào chứng chỉ, để **agent** không tự khai được định danh.
38. Là Agent Gateway, tôi muốn chuyển Enroll sang Agent Management qua gRPC nội bộ, vì Gateway không kiểm token và không giữ khoá CA (04.3 mục 9.2).
39. Là **agent**, tôi muốn nhận mã lỗi riêng cho token không tồn tại, token hết lượt, CSR hỏng và chứng chỉ đã thu hồi, để biết xử lý tiếp thế nào.
40. Là người vận hành, tôi muốn token có số lượt dùng, để giới hạn số **máy** đăng ký bằng một token.

### Phiên mTLS trên một cổng

41. Là **agent** chưa có chứng chỉ, tôi muốn kết nối được vào cổng Gateway nhưng chỉ gọi được Enroll (việc 0.2, điều kiện 1).
42. Là **agent** đã có chứng chỉ do CA lab ký, tôi muốn mở được phiên `AgentSession/Connect`, và Gateway lấy `agent_id` từ chứng chỉ chứ không từ nội dung gửi lên (điều kiện 2).
43. Là Agent Gateway, tôi muốn từ chối ngay khi bắt tay mọi chứng chỉ không do CA lab ký (điều kiện 3).
44. Là **agent** có chứng chỉ đã bị thu hồi, tôi muốn vẫn qua được bắt tay nhưng nhận `SessionClosed` với lý do `CERT_REVOKED`, để xử lý như lệnh huỷ đăng ký (điều kiện 4, theo 06.1).
45. Là **agent**, tôi muốn tải gói bằng `GET /pkg/…` có `Range` trên cùng cổng và cùng chứng chỉ, để tải tiếp khi đứt (điều kiện 5).
46. Là **agent**, tôi muốn gửi `Hello` và nhận `HelloResult` có mốc đã nhận của từng luồng, theo 06.1.
47. Là **agent**, tôi muốn gửi lô **telemetry** có `first_seq` và `count`, và nhận `Ack` lũy kế hoặc `Reject` kèm mã, theo 06.1.
48. Là người triển khai backend, tôi muốn chỗ Gateway trả `Ack` mà chưa ghi Redpanda được đánh dấu rõ trong code là chưa đúng cam kết và trỏ tới việc 2.1, để không ai tưởng Phase 0 đã đủ.
49. Là người vận hành, tôi muốn danh sách chứng chỉ thu hồi được Gateway lấy từ Agent Management, vì Agent Management sở hữu danh tính **agent**.

### Agent giả lập

50. Là người triển khai backend, tôi muốn agent giả lập là một binary riêng, dùng đúng hợp đồng như **agent** thật, để thay **agent** Windows khi chưa có.
51. Là người triển khai backend, tôi muốn agent giả lập tự sinh khoá riêng, Enroll, lưu chứng chỉ và `agent_id`, rồi mở phiên mTLS.
52. Là người triển khai backend, tôi muốn agent giả lập giữ khoá, định danh và hàng đợi qua các lần restart (việc 0.4), để thử ca restart **agent**.
53. Là người triển khai backend, tôi muốn hàng đợi của agent giả lập có `queue_epoch` và số thứ tự theo từng bản ghi như 06.1, để các phase sau thử được gửi lại và khoảng thiếu.
54. Là người triển khai backend, tôi muốn chạy kịch bản KT-05 (ba lần đăng nhập sai) với seed cố định, để chạy lại cho cùng kết quả.
55. Là người triển khai backend, tôi muốn agent giả lập báo số lô đã gửi, số bản ghi đã nhận `Ack` và lỗi gặp phải, để đối chiếu với server.

### Repo, ranh giới và quy trình

56. Là người triển khai backend, tôi muốn một Go module duy nhất, mỗi container một lệnh chạy và một vùng code riêng, theo hướng dẫn chính thức của Go.
57. Là Techlead, tôi muốn linter báo đỏ khi code của container này import code bên trong của container khác, để ranh giới 04.3 được giữ bằng công cụ.
58. Là người triển khai backend, tôi muốn mọi thay đổi đi qua PR có CI xanh mới merge vào `main`, theo trunk-based development.
59. Là người triển khai backend, tôi muốn CI chạy lint, test có bật race detector, kiểm tra hợp đồng, build image và smoke test lab.
60. Là người triển khai backend, tôi muốn `make check` trên máy chạy đúng các bước của CI, để biết trước PR có xanh không.
61. Là người đọc code mới vào dự án, tôi muốn comment tiếng Việt giải thích từng hàm, tham số và field, theo luật trong AGENTS.md.
62. Là người đọc code mới vào dự án, tôi muốn ba ADR giải thích các quyết định khó đảo ngược: một Go module có ranh giới do linter ép; database và role riêng cho từng service trên một instance PostgreSQL; hợp đồng lab đặt riêng trong lúc chờ Techlead.
63. Là người đọc tài liệu, tôi muốn kế hoạch ghi rõ các điều chỉnh của Phase 0: hoãn Web Console sang Phase 1, ranh giới với việc 1.3 và 2.1, và việc 0.3 chỉ đáp ứng một phần.
64. Là agent AI làm việc trong repo, tôi muốn AGENTS.md mô tả repo đã có code, cách build, test và chạy lab.

## Implementation Decisions

### Kiến trúc và ranh giới

- Kiến trúc theo 04.3: microservices hướng sự kiện, bản 01/04 chạy một máy bằng Compose, mỗi service một bản. Phase 0 dựng Agent Gateway và Agent Management.
- Gateway và Agent Management là hai tiến trình, hai image. Gateway kết thúc mTLS, giữ kết nối sống, phục vụ tải gói. Agent Management giữ CA, kiểm token, chọn `agent_id`, ký chứng chỉ, giữ danh sách thu hồi.
- Gateway gọi Agent Management qua gRPC nội bộ, không mã hoá, trên mạng riêng của Compose không công bố ra ngoài (04.3 mục 5: mTLS nội bộ khi chạy cụm). Code có tuỳ chọn bật mTLS nội bộ bằng cấu hình.
- Một Go module cho toàn bộ backend. Mỗi container một lệnh chạy và một vùng code riêng. Một vùng nền tảng dùng chung cho mọi service. Một vùng chứa code sinh từ protobuf. Bài `lab/mtls` vẫn là module riêng, không đổi.
- Linter ép luật: code của một container chỉ import chính nó, vùng nền tảng và code sinh. Agent giả lập là công cụ test, cũng tuân luật này: nó chỉ dùng hợp đồng, không import code server.
- Binary và image tên `edr-agent-gateway`, `edr-agent-management`, `edr-agent-sim`. Tên service trong Compose là `agent-gateway`, `agent-management`.

### Dữ liệu

- Một instance PostgreSQL. Mỗi service một database và một role chỉ có quyền trên database của mình. Script khởi tạo của lab tạo database và role.
- Migration bằng `goose`, SQL thuần, nhúng vào binary, mỗi service giữ migration của mình và tự chạy khi khởi động trong lab.
- Agent Management sở hữu: token đăng ký (số lượt còn lại), **agent** (`agent_id`, thời điểm đăng ký), chứng chỉ đã cấp (số sê-ri, `agent_id`, trạng thái thu hồi).
- Agent Gateway sở hữu mốc đã nhận theo 06.1 (`agent_receive_cursor`). Ở Phase 0, mốc chỉ dùng để trả `HelloResult` và `Ack`; giữ chỗ và cập nhật đúng trình tự ghi lô làm ở việc 2.1.
- Redpanda, Vector và ClickHouse được dựng và kiểm sức khoẻ, nhưng code Phase 0 chưa ghi vào. Vector chạy cấu hình tối thiểu chỉ để healthcheck.

### Hợp đồng

- Một buf module độc lập chứa mọi tệp `.proto`. Có lint, có `buf breaking` so với `main`. `buf` chạy như một tool của Go module.
- Code Go sinh ra được commit. CI sinh lại và báo đỏ nếu có khác biệt.
- Package `edr.lab.uplink.v1`: chép từ proto của 06.1 (Hello, HelloResult, UplinkBatch, GapNotice, Ack, Reject, SessionClosed, Heartbeat, AgentFrame, GatewayFrame, TelemetryBatchV1 và các kiểu đi kèm), service `AgentSession` với RPC stream hai chiều `Connect`. Giữ nguyên số trường và các dải `reserved` của 06.1.
- Enroll đặc tả trong bản nháp LLD 06.11, viết trước khi code Enroll: message yêu cầu (token, CSR, `install_id`) và kết quả (`agent_id`, chứng chỉ, chứng chỉ CA), RPC unary `AgentEnrollment/Enroll` trên cùng cổng, mã lỗi `TOKEN_INVALID`, `TOKEN_EXHAUSTED`, `INVALID_CSR`, `CERT_REVOKED`. Idempotent theo `install_id` (kế hoạch việc mở 11), mã gỡ và giới hạn theo IP ghi vào "Việc còn mở" của 06.11.
- Package `edr.internal.agentmanagement.v1`: hợp đồng Gateway ↔ Agent Management, gồm chuyển yêu cầu Enroll, lấy danh sách số sê-ri đã thu hồi, mở phiên. Cũng có lint và `buf breaking`, vì ở bản 1.0 hai service có thể chạy lệch phiên bản.
- Policy, lệnh, `Status` và kết quả lệnh không có trong proto Phase 0. Chúng được thêm theo LLD luồng 9.3, 9.5, 9.7 vào dải số đã chừa.

### Cổng agent

- Một listener TLS 1.3, `ClientAuth = VerifyClientCertIfGiven`, tin CA lab. Phân luồng theo request như 06.1 mục "Một cổng cho đăng ký, phiên và tải gói": không chứng chỉ thì chỉ Enroll; có chứng chỉ thì `AgentSession/Connect` (gRPC qua `ServeHTTP` trên HTTP/2) và `GET /pkg/…` (`http.ServeContent`, có `Range`).
- Chứng chỉ đã thu hồi qua được bắt tay; Gateway tra số sê-ri trong danh sách thu hồi giữ ở bộ nhớ, lấy từ Agent Management. `Connect` nhận `SessionClosed` `CERT_REVOKED`, `GET /pkg/…` nhận `403`, Enroll bị từ chối.
- `agent_id` chỉ lấy từ URI `urn:edr:agent:<id>` trong chứng chỉ đã xác thực.
- Phase 0: Gateway trả `Ack` sau khi giải mã và kiểm lô hợp lệ, không ghi Redpanda. Chỗ này có comment nói rõ cam kết thật ở việc 2.1.

### CA lab

- Agent Management có lệnh con khởi tạo CA, ghi khoá và chứng chỉ CA vào volume chỉ Agent Management mount. Chứng chỉ CA (công khai) được phát cho Gateway và agent giả lập.
- Hạn chứng chỉ theo 04.3 mục 9.7: CA 20 năm, chứng chỉ **agent** 10 năm. Chứng chỉ Gateway do CA lab cấp cho tên dịch vụ trong lab.
- Thư mục khoá nằm trong `.gitignore`. CI quét bí mật bằng `gitleaks`.

### Nền tảng chung

- Cấu hình qua biến môi trường (12-factor), thiếu biến bắt buộc thì không khởi động.
- Log JSON bằng `log/slog`, có tên service và trace ID khi có.
- Cổng quản trị riêng cho `/healthz`, `/readyz`, `/metrics`. `/readyz` chạy các kiểm tra phụ thuộc mà service đăng ký (ví dụ ping PostgreSQL, gọi được Agent Management).
- Metric Prometheus trên registry riêng của service, có metric Go và tiến trình.
- Trace OpenTelemetry, xuất qua OTLP khi có cấu hình endpoint; không cấu hình thì tắt.
- Tắt êm: nhận SIGTERM hoặc SIGINT thì huỷ context, chờ các thành phần dừng trong một hạn cấu hình được, rồi thoát với mã khác 0 nếu có lỗi.
- Gói nền tảng đặt tên tránh từ **telemetry** (thuật ngữ nghiệp vụ trong GLOSSARY.md); phần trace gọi là tracing.
- Image build nhiều tầng, tầng chạy là distroless static, user nonroot.

### Agent giả lập

- Binary riêng, lưu trạng thái bằng SQLite qua `modernc.org/sqlite` (không cần cgo), mỗi **máy** giả lập một tệp.
- Trạng thái lưu: khoá riêng, chứng chỉ, `agent_id`, `queue_epoch`, hàng đợi bản ghi với số thứ tự theo từng bản ghi, mốc đã nhận `Ack`.
- Kịch bản KT-05: Enroll bằng token lab, mở phiên, gửi lô ba bản ghi `AuthenticationV1` đăng nhập thất bại (event 4625), nhận `Ack`. Seed cố định cho dữ liệu sinh ra.
- Đợt này chỉ chế độ một **máy**. Chế độ nhiều máy và các kịch bản lỗi (ngắt mạng, bỏ phản hồi, gửi lặp, đảo thứ tự, tải) để sau.

### CI và quy trình

- GitHub Actions từ PR đầu: `golangci-lint` (có depguard), `go test -race`, `buf lint`, `buf breaking`, kiểm tra code sinh, `gitleaks`, build image từng service, smoke test lab trên Compose. Thêm một job chạy `lab/mtls`.
- `make check` chạy cùng các bước trên máy.
- Trunk-based: mỗi PR một nhánh, CI xanh mới merge, squash merge. Repo private gói Free không ép được branch protection, nên đây là quy ước.
- Commit message không có dòng `Co-Authored-By`.

### Thứ tự giao

1. Khung: Go module, nền tảng chung, hai service chỉ chạy nền tảng, Compose, CI, ba ADR, cập nhật AGENTS.md, README và kế hoạch (Q3, Q10).
2. Hợp đồng: buf module, proto uplink chuyển từ 06.1, code sinh, cập nhật kế hoạch (Q25).
3. LLD 06.11 bản nháp.
4. mTLS: CA lab, Enroll, một cổng, phiên, tải gói, thu hồi, hợp đồng nội bộ.
5. Agent giả lập.

## Testing Decisions

### Test tốt là gì

- Test gọi vào hệ thống từ seam và chỉ kiểm hành vi nhìn thấy từ bên ngoài: mã lỗi, frame trả về, mã HTTP, dữ liệu đã lưu trong PostgreSQL, trạng thái agent giả lập sau restart. Test không gọi hàm nội bộ và không kiểm chi tiết cài đặt, để đổi cách cài đặt không làm hỏng test.
- Dùng PostgreSQL thật (testcontainers-go), không mock database.
- Mỗi test tự dựng CA, token và dữ liệu của riêng nó, chạy độc lập và song song được.
- Tên test dùng thuật ngữ của GLOSSARY.md và của 06.1.

### Seam chính: cổng agent của Agent Gateway

Test integration khởi động Agent Management và Agent Gateway thật trong tiến trình test, với PostgreSQL thật, rồi dùng client của agent giả lập gọi vào cổng agent. Seam này phủ:

- năm điều kiện mTLS của việc 0.2;
- Enroll thành công và từng mã lỗi;
- `Hello` → `HelloResult`, gửi lô → `Ack`, lô hỏng → `Reject`;
- chứng chỉ bị thu hồi giữa chừng → `SessionClosed` `CERT_REVOKED`;
- agent giả lập restart vẫn giữ định danh và hàng đợi, gửi tiếp đúng số thứ tự.

### Seam phụ 1: lab chạy bằng Compose

Smoke test chạy sau khi dựng lab, trong CI và trên máy:

- mọi container khoẻ, `/readyz` của từng service trả OK;
- dữ liệu còn sau khi restart;
- không cổng quản trị kho dữ liệu nào lắng nghe ngoài mạng Compose;
- role của service này không đọc được database của service khác;
- agent giả lập chạy kịch bản KT-05 tới khi nhận `Ack`.

### Seam phụ 2: hợp đồng

`buf lint` và `buf breaking` trong CI, theo điều kiện của việc 0.3. Không viết test Go riêng cho hợp đồng.

### Nền tảng chung

Chỉ unit test chỗ có logic riêng: đọc cấu hình và báo thiếu biến, tổng hợp kết quả `/readyz`, trình tự tắt êm. Phần còn lại được hai seam trên phủ.

### Prior art

- `lab/mtls/main.go`: tám bước kiểm mTLS, Enroll, thu hồi và `Range`. Seam chính dựng lại các bước này thành test thật.
- 06.1 mục "Ca kiểm thử xuyên qua interface": danh sách ca cho phiên và chiều gửi lên.
- Kế hoạch mục 4: bộ case chạy lại từ đầu đến cuối, phần lớn dùng ở các phase sau.

## Out of Scope

- Việc 0.1 (bản đồ yêu cầu): làm sau, cùng kế hoạch việc mở 13.
- Web Console: hoãn sang đầu Phase 1, khi có API trang **Máy**.
- Ghi lô lên Redpanda trước khi `Ack`, giữ chỗ mốc trong PostgreSQL, envelope, `event_id`: việc 2.1.
- Enroll idempotent theo `install_id`, mã gỡ, giới hạn Enroll theo IP, nhóm máy: việc 1.3 và LLD 06.11 bản đầy đủ.
- `GapNotice`, đối chiếu `queue_epoch` khi mở phiên, đóng phiên trùng: có trong proto, xử lý ở Phase 2.
- Policy, lệnh, `Status`, kết quả lệnh, gói cập nhật thật: Phase 4 và 6.
- Chuẩn hoá Vector, bảng ClickHouse: Phase 2.
- Agent giả lập nhiều máy, kịch bản lỗi và kịch bản tải: sau đợt đầu của việc 0.4.
- mTLS nội bộ giữa các service, chạy cụm, bộ chia tải: bản 1.0.
- Đối chiếu với schema chính thức của Techlead: kế hoạch việc mở 10.

## Further Notes

- Hợp đồng lab có thể khác schema chính thức của Techlead. Khi có bản chính thức, đối chiếu và đề xuất các điểm của 06.1 (`first_seq`, `queue_epoch`, `GapNotice`).
- grpc-go ghi `Server.ServeHTTP` là API thử nghiệm. Rủi ro R9 đo số kết nối và độ trễ `Ack` trên đường này; nếu không đạt, tách cổng là thay đổi HLD (06.1).
- GLOSSARY.md chưa có thuật ngữ cho **agent giả lập** và **hợp đồng lab**. Đây là công cụ và quy ước phát triển, không phải thuật ngữ nghiệp vụ, nên không thêm.
- Nhánh `phase0/pr1-skeleton` đã được tạo trước spec này, chỉ có `go.mod` và `go.sum` chưa commit. `go.mod` đang yêu cầu Go 1.26 do thư viện phụ thuộc; image build dùng `golang:1.26`.
