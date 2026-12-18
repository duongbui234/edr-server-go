# Phase 0 — Lab và hợp đồng giả lập

## 1. Phase 0 đóng vai trò gì?

Phase 0 cho phép đội backend kiểm thử đường truyền từ Máy đến EDR Server ngay cả khi EDR Agent trên Windows chưa sẵn sàng. Với máy giả lập KT-05, bạn có thể quan sát Agent đăng ký, mở phiên, gửi ba bản ghi telemetry đăng nhập thất bại và nhận xác nhận `Ack`.

**Điểm dừng của Phase 0 là Gateway xác nhận đã nhận lô.** Gateway lưu mốc số thứ tự trong PostgreSQL. Nội dung lô chưa được ghi bền vào Redpanda. Nếu Agent xoá bản ghi sau `Ack`, backend có thể không còn dữ liệu để xử lý tiếp.

**Nếu chỉ có 20 phút**, đọc [phạm vi Phase 0](../../.scratch/phase-0-lab/spec.md), mở `TestKT05ReceivesAck` trong [session_test.go](../../test/integration/session_test.go), rồi đối chiếu với `RunKT05` trong [kt05.go](../../internal/agentsim/kt05.go). Mục 4 giải thích vì sao test đòi mốc 3 rồi 6. Nếu chưa quen chứng chỉ, bắt đầu từ bài lab ở mục 3.2.

### Phase 0 nằm ở đâu trong lộ trình?

| Phase | Câu hỏi cần trả lời | Kết quả mong đợi theo [kế hoạch mục 2](../04-ke-hoach-trien-khai-backend-va-console.md) |
| --- | --- | --- |
| **0. Lab và hợp đồng** | Agent và Server có nói chuyện được không? | Chạy lại được kịch bản đăng ký, mở phiên, gửi lô và nhận xác nhận. |
| 1. Quản trị Máy | Máy nào đang kết nối? | Quản lý danh tính, phiên và xem trạng thái trên trang Máy. |
| 2. Sự kiện | Có tìm lại được ba lần đăng nhập sai không? | Ghi bền, chuẩn hoá và truy vấn Sự kiện. |
| 3. Phát hiện | Khi nào SOC cần chú ý? | Áp dụng quy tắc, tạo và xử lý Cảnh báo trên Web Console. |
| 4. Policy và lệnh | Làm sao thay đổi hành vi Agent? | Giao Policy đích, gửi lệnh và theo dõi kết quả. |
| 5. Tích hợp | Cảnh báo được chuyển đi đâu? | Kết nối SIEM, email và TIP. |
| 6. Cập nhật và báo cáo | Làm sao theo dõi cả hệ thống? | Cập nhật Agent, xem dashboard và báo cáo. |
| 7. Bàn giao POC | Có vận hành và khôi phục được không? | Thử tải, thử lỗi, diễn tập khôi phục và nghiệm thu. |

## 2. Đã xây dựng những gì?

![Agent giả lập kết nối Gateway qua cổng 8443. Gateway gọi Agent Management qua gRPC. Hai service có database riêng.](00-kien-truc.svg)

Hai database trong hình dùng chung một PostgreSQL của lab. Mỗi service có database và tài khoản riêng. Muốn biết chứng chỉ có bị thu hồi hay chưa, Gateway gọi API nội bộ của Agent Management. Gateway không đọc bảng của Agent Management.

| Thành phần | Trách nhiệm | Trạng thái cần giữ |
| --- | --- | --- |
| Agent giả lập | Đóng vai EDR Agent trên Windows, tạo dữ liệu thử và gửi lại khi cần | SQLite giữ khoá riêng, chứng chỉ, danh tính và các bản ghi chờ xác nhận. |
| Agent Gateway | Nhận kết nối trên cổng 8443, chuyển Enroll, xử lý phiên và phục vụ gói | PostgreSQL giữ mốc nhận từng luồng. Danh sách thu hồi trong bộ nhớ được đồng bộ lại từ Agent Management. |
| Agent Management | Quản lý CA, kiểm tra token, cấp danh tính và quyết định cho mở phiên | PostgreSQL giữ thông tin đăng ký và thu hồi. Khoá ký CA nằm trong volume riêng của lab. |
| Redpanda, Vector, ClickHouse | Chuẩn bị cho việc chuyển, xử lý và lưu dữ liệu ở phase sau | Smoke test có kiểm tra hạ tầng. Lô KT-05 chưa đi qua ba thành phần này. |

### Chín ticket đã chia bài toán như thế nào?

| Ticket | Nội dung | Điều cần quan sát |
| --- | --- | --- |
| [01](../../.scratch/phase-0-lab/issues/01-agent-management-chay-trong-lab.md) | Khởi chạy Agent Management | Service có thể đang chạy nhưng chưa sẵn sàng nhận yêu cầu. |
| [02](../../.scratch/phase-0-lab/issues/02-du-kho-du-lieu-cua-lab.md) | Dựng kho dữ liệu | Kiểm tra network, volume, các cổng được công bố và dữ liệu sau restart. |
| [03](../../.scratch/phase-0-lab/issues/03-hop-dong-uplink-duoc-ci-bao-ve.md) | Bảo vệ hợp đồng uplink | CI phát hiện việc đổi số trường protobuf gây mất tương thích. |
| [04](../../.scratch/phase-0-lab/issues/04-lld-06-11-dang-ky-agent.md) | Thiết kế 06.11 | Theo dõi ai kiểm tra token, ai quyết định danh tính và ai ký chứng chỉ. |
| [05](../../.scratch/phase-0-lab/issues/05-agent-gia-lap-dang-ky-duoc.md) | Đăng ký Agent giả lập | Lần đầu cần token. Lần sau dùng lại danh tính đã lưu. |
| [06](../../.scratch/phase-0-lab/issues/06-agent-gia-lap-mo-phien-va-nhan-ack.md) | Mở phiên và nhận Ack | Theo lô ba bản ghi từ SQLite đến mốc nhận của Gateway. |
| [07](../../.scratch/phase-0-lab/issues/07-tai-goi-co-range-tren-cung-cong.md) | Tải gói qua cùng cổng | Yêu cầu Range cho phép tiếp tục từ phần còn thiếu. |
| [08](../../.scratch/phase-0-lab/issues/08-thu-hoi-chung-chi.md) | Thu hồi chứng chỉ | So sánh lúc từ chối phiên mới và lúc ngắt phiên đang mở. |
| [09](../../.scratch/phase-0-lab/issues/09-agent-gia-lap-chiu-duoc-restart.md) | Phục hồi sau restart | Phân biệt dừng tiến trình với mất toàn bộ tệp trạng thái. |

## 3. Thứ tự đọc từng tệp

Mỗi nhóm bắt đầu từ câu hỏi nghiệp vụ. Đọc theo số thứ tự, sau đó dùng câu hỏi cuối nhóm để kiểm tra xem bạn đã nối được các phần với nhau chưa.

### 3.1. Bài toán và kiến trúc

| Thứ tự | Tệp | Cách đọc |
| --- | --- | --- |
| 1 | [README.md](../../README.md) | Bắt đầu từ cách dựng lab và ba lệnh của Agent giả lập để biết đầu ra cần quan sát. |
| 2 | [GLOSSARY.md](../../GLOSSARY.md) | Phân biệt Máy với Agent, Telemetry với Sự kiện và Cảnh báo. |
| 3 | [04.1](../../docs/01-kien-truc-tong-the.html) | Tìm luồng từ Máy lên Server trong 04.1. Đọc để biết các khối logic trước khi xem công nghệ triển khai. |
| 4 | [04.3](../../docs/03-kien-truc-backend-ban-01-04.html) | Trong 04.3, tìm Agent Gateway và Agent Management, rồi đối chiếu các luồng ở mục 9 với chỉ tiêu mục 13. |
| 5 | [Kế hoạch](../../docs/04-ke-hoach-trien-khai-backend-va-console.md) | Đọc mục 1, bảng việc 0.1–0.4 và đoạn ranh giới với phase sau. Đánh dấu các yêu cầu còn ở mức đề xuất. |
| 6 | [spec.md](../../.scratch/phase-0-lab/spec.md) | Đọc Problem Statement và Solution để hiểu vì sao chọn một Agent giả lập và giới hạn của Ack. |
| 7 | [ADR 0001](../../docs/adr/0001-mot-go-module-ranh-gioi-container-do-linter-ep.md) | Xem vì sao dùng một Go module và cách linter ngăn các container gọi thẳng mã của nhau. |
| 8 | [ADR 0002](../../docs/adr/0002-database-va-role-rieng-cho-tung-service.md) | Đối chiếu quyền sở hữu database với hai mũi tên đi xuống ở mục 2. |
| 9 | [ADR 0003](../../docs/adr/0003-hop-dong-lab-trong-buf-module-rieng.md) | Tìm ranh giới giữa hợp đồng lab và hợp đồng nội bộ. Lưu ý phần còn chờ Techlead chốt với đội Agent. |

**Tự kiểm tra.** Bạn có thể vẽ lại đường đi của yêu cầu đăng ký và chỉ ra service nào được phép ký chứng chỉ không?

### 3.2. Bài lab mTLS một tiến trình

| Thứ tự | Tệp | Cách đọc |
| --- | --- | --- |
| 10 | [README.md](../../lab/mtls/README.md) | Xem điều kiện chạy và những gì bài lab mô phỏng. Chạy `go run .` trong thư mục này. |
| 11 | [main.go](../../lab/mtls/main.go) | Đi theo tám bước của `main`. Phân biệt lúc chương trình đóng vai quản trị viên với lúc đóng vai Agent. |
| 12 | [ca.go](../../lab/mtls/ca.go) | Đọc `NewCA` → `IssueServer` → `SignAgentCSR`. So sánh chứng chỉ của Gateway với chứng chỉ của Agent. |
| 13 | [gateway.go](../../lab/mtls/gateway.go) | Theo `StartGateway`, `AddToken` và `Revoke`. Quan sát quyền truy cập thay đổi thế nào sau đăng ký và thu hồi. |
| 14 | [uplink.proto](../../lab/mtls/uplink.proto) | Xem hai phía gửi được loại thông điệp nào. Đây là bản sao hợp đồng dùng cho bài học. |
| 15 | [proto.go](../../lab/mtls/proto.go) | Xem `LoadSchema` và cách tạo thông điệp từ lược đồ. Khi sang backend, đối chiếu với mã Go sinh sẵn. |

**Sáu khái niệm cần nắm.** CA là bên ký chứng chỉ. Agent tự tạo cặp khoá, giữ khoá riêng và gửi khoá công khai trong yêu cầu cấp chứng chỉ (CSR). Chứng chỉ gắn danh tính với khoá công khai. Khi Enroll qua TLS, Agent kiểm tra chứng chỉ Gateway. Khi mở phiên mTLS, Gateway cũng kiểm tra chứng chỉ Agent. Vì sao Agent có thể đăng ký lần đầu mà chưa thể mở phiên?

### 3.3. Hợp đồng giữa các bên

| Thứ tự | Tệp | Cách đọc |
| --- | --- | --- |
| 16 | [11-dang-ky-agent.md](../../docs/06-thiet-ke-chi-tiet/11-dang-ky-agent.md) | Đọc 06.11 theo vòng đời token, CSR, chứng chỉ và các trường hợp Enroll bị từ chối. |
| 17 | [enroll.proto](../../proto/edr/lab/enroll/v1/enroll.proto) | Đối chiếu từng trường yêu cầu, phản hồi và mã lỗi với 06.11. |
| 18 | [01-giao-tiep-agent-server.md](../../docs/06-thiet-ke-chi-tiet/01-giao-tiep-agent-server.md) | Đọc 06.1 về mở lại phiên, thứ tự lô và điều kiện bỏ bản ghi khỏi hàng đợi. So sánh với mức bảo đảm hiện tại ở mục 4. |
| 19 | [uplink.proto](../../proto/edr/lab/uplink/v1/uplink.proto) | Đi từ `AgentSession.Connect` đến `AgentFrame` và `GatewayFrame`. Ghép Hello với HelloResult, UplinkBatch với Ack hoặc Reject. |
| 20 | [agent_management.proto](../../proto/edr/internal/agentmanagement/v1/agent_management.proto) | Tìm các lời gọi nội bộ để mở phiên và lấy danh sách thu hồi. Agent giả lập không gọi trực tiếp service này. |
| 21 | [enrollcontract.go](../../internal/contract/enrollcontract/enrollcontract.go) | Tìm tiền tố token và cách hai service cùng trả lỗi Enroll. |
| 22 | [uplinkcontract.go](../../internal/contract/uplinkcontract/uplinkcontract.go) | Đối chiếu độ dài `queue_epoch` và phiên bản payload bên gửi với bên nhận. |
| 23 | [agentmanagementcontract.go](../../internal/contract/agentmanagementcontract/agentmanagementcontract.go) | Xem quy ước biểu diễn số sê-ri chứng chỉ và lỗi mở phiên. |
| 24 | [packagecontract.go](../../internal/contract/packagecontract/packagecontract.go) | Tra đường dẫn và mã HTTP khi tải gói. Phần này dùng HTTPS trên cùng cổng với gRPC. |

**Tự kiểm tra.** Nếu sửa một trường protobuf, tệp nào là nguồn và tệp nào được sinh lại? Đọc [buf.gen.yaml](../../buf.gen.yaml) và [proto-sync.sh](../../scripts/proto-sync.sh) trước khi xem thư mục mã sinh.

### 3.4. Môi trường chạy và nền tảng Go

| Thứ tự | Tệp | Cách đọc |
| --- | --- | --- |
| 25 | [compose.yaml](../../deploy/compose/compose.yaml) | Lần theo phụ thuộc từ ca-init, ca-gateway-cert đến hai service. Tìm volume nào chứa khoá CA và cổng nào được công bố. |
| 26 | [service.Dockerfile](../../deploy/docker/service.Dockerfile) | Ghép từng target với binary trong cmd và service tương ứng trong Compose. |
| 27 | [Makefile](../../Makefile) | Theo các target lab-up, lab-smoke, test và check để phân biệt khởi động lab với kiểm thử. |
| 28 | [config.go](../../internal/platform/config/config.go) | Xem `Base` và `Load`. Cấu hình sai cần được phát hiện trước khi service mở cổng. |
| 29 | [logging.go](../../internal/platform/logging/logging.go) | Theo `New` và cách thêm thông tin trace vào log để nhận ra các dòng thuộc cùng yêu cầu. |
| 30 | [postgres.go](../../internal/platform/postgres/postgres.go) | Phân biệt `Open` để kết nối với `Migrate` để áp dụng các phiên bản lược đồ của từng service. |
| 31 | [health.go](../../internal/platform/health/health.go) | So sánh /healthz với /readyz. Tìm thời điểm `MarkReady` làm thay đổi phản hồi. |
| 32 | [tracing.go](../../internal/platform/tracing/tracing.go) | Xem `Setup` khi có hoặc thiếu địa chỉ thu trace và hàm dọn dẹp trả về. |
| 33 | [app.go](../../internal/platform/app/app.go) | Đọc `Main` → `Run`. Theo dõi cổng quản trị, /metrics, tín hiệu dừng và thời gian chờ các yêu cầu đang xử lý. |

**Tự kiểm tra.** Nếu tiến trình còn sống nhưng /readyz trả 503, bạn sẽ tìm lời gọi MarkReady ở đâu trong từng service?

### 3.5. Agent Management — từ tạo CA đến thu hồi chứng chỉ

| Thứ tự | Tệp | Cách đọc |
| --- | --- | --- |
| 34 | [edr-agent-management/main.go](../../cmd/edr-agent-management/main.go) | Tìm nhánh xử lý lệnh quản trị và nhánh chạy service lâu dài. |
| 35 | [agentmanagement.go](../../internal/agentmanagement/agentmanagement.go) | Theo `Run` để thấy lúc mở database, chạy migration, nạp CA và phục vụ gRPC. |
| 36 | [00001_khoi_tao.sql](../../internal/agentmanagement/migrations/00001_khoi_tao.sql) | Đọc trạng thái database ban đầu trước khi có nghiệp vụ đăng ký. |
| 37 | [00002_dang_ky_agent.sql](../../internal/agentmanagement/migrations/00002_dang_ky_agent.sql) | Ghép các bảng, khoá và ràng buộc với token, Agent và chứng chỉ được ghi khi Enroll. |
| 38 | [cli.go](../../internal/agentmanagement/cli.go) | Theo `Command` đến ca init, ca issue-gateway-cert, token create và cert revoke. |
| 39 | [ca.go](../../internal/agentmanagement/ca.go) | So sánh `InitCA`, `IssueServerCert` và `signAgentCert`. Tìm nơi ghi danh tính Agent vào chứng chỉ. |
| 40 | [token.go](../../internal/agentmanagement/token.go) | Theo `CreateToken` và `hashToken`. Phân biệt chuỗi quản trị viên nhận với giá trị lưu trong database. |
| 41 | [enroll.go](../../internal/agentmanagement/enroll.go) | Đọc `Enroll`, `parseAgentCSR` và `enrollTx`. Xem lúc kiểm tra CSR, giới hạn lượt dùng token và ghi danh tính trong giao dịch. |
| 42 | [session.go](../../internal/agentmanagement/session.go) | Tìm cách `OpenSession` đối chiếu danh tính và chứng chỉ với dữ liệu đã lưu trước khi cho mở phiên. |
| 43 | [revocation.go](../../internal/agentmanagement/revocation.go) | Phân biệt `RevokeCertificates` ghi quyết định thu hồi và `ListRevokedCertificates` cung cấp danh sách cho Gateway. |

**Tự kiểm tra.** Nếu hai yêu cầu đăng ký tranh lượt cuối của một token, điều gì ngăn cả hai cùng thành công? Tìm bằng chứng trong TestConcurrentEnrollsShareLastTokenUse ở nhóm 8.

### 3.6. Agent Gateway — từ cổng 8443 đến mốc nhận

| Thứ tự | Tệp | Cách đọc |
| --- | --- | --- |
| 44 | [edr-agent-gateway/main.go](../../cmd/edr-agent-gateway/main.go) | Xem cách chuyển cấu hình và hàm chạy Gateway cho nền tảng chung. |
| 45 | [agentgateway.go](../../internal/agentgateway/agentgateway.go) | Theo `Run` và `DialAgentManagement` để tìm các phụ thuộc cần có trước khi sẵn sàng. |
| 46 | [server.go](../../internal/agentgateway/server.go) | Đọc `NewServer`, `routeRequests`, `checkCert` và `enrollProxy.Enroll`. Theo hai nhánh gRPC và HTTP trên cùng cổng. |
| 47 | [session.go](../../internal/agentgateway/session.go) | Bắt đầu từ `Connect`. Tách phần xác định danh tính, mở phiên, chờ frame và xử lý từng lô. |
| 48 | [cursor.go](../../internal/agentgateway/cursor.go) | Đọc `open` để hiểu mốc khi kết nối lại, rồi `advance` để phân biệt lô lặp, lô chồng và khoảng thiếu. |
| 49 | [00001_moc_da_nhan.sql](../../internal/agentgateway/migrations/00001_moc_da_nhan.sql) | Đối chiếu khoá của dòng mốc với Agent, luồng và thế hệ hàng đợi. Tìm dữ liệu nào không được lưu tại đây. |
| 50 | [packages.go](../../internal/agentgateway/packages.go) | Theo `ServeHTTP` từ kiểm tra chứng chỉ và đường dẫn đến trả nội dung gói hoặc một phần tệp. |
| 51 | [revocation.go](../../internal/agentgateway/revocation.go) | Theo `Run`, `refresh` và `watch` để hiểu cách phiên đang mở biết chứng chỉ vừa bị thu hồi. |

**Tự kiểm tra.** Khi Gateway nhận một lô, hàm nào kiểm tra cấu trúc, hàm nào cập nhật mốc và hàm nào gửi phản hồi? Đối chiếu với mục 4.3.

### 3.7. Agent giả lập — từ lệnh kt05 đến hàng đợi SQLite

| Thứ tự | Tệp | Cách đọc |
| --- | --- | --- |
| 52 | [edr-agent-sim/main.go](../../cmd/edr-agent-sim/main.go) | Tìm điểm vào của client Go đóng vai EDR Agent. |
| 53 | [cli.go](../../internal/agentsim/cli.go) | Theo `Main` đến `runKT05Command`. So sánh với lệnh chỉ đăng ký hoặc chỉ tải gói. |
| 54 | [state.go](../../internal/agentsim/state.go) | Xem `OpenState`, `saveInstall` và `saveEnrollment` để phân biệt dữ liệu có trước và sau Enroll. |
| 55 | [enroll.go](../../internal/agentsim/enroll.go) | Đọc `EnsureEnrolled` theo hai nhánh có sẵn danh tính và đăng ký lần đầu. |
| 56 | [kt05.go](../../internal/agentsim/kt05.go) | Đọc `RunKT05` trước, rồi `KT05Records`. Cùng seed tạo cùng dữ liệu thử, số thứ tự gửi do hàng đợi cấp. |
| 57 | [queue.go](../../internal/agentsim/queue.go) | Theo `Enqueue` → `pending` → `ack` và tìm lúc bản ghi được xoá khỏi SQLite. |
| 58 | [session.go](../../internal/agentsim/session.go) | Xem `OpenSession` áp dụng mốc trong HelloResult trước `Flush`. Tìm nơi Agent chờ phản hồi từng lô và duy trì heartbeat. |
| 59 | [package.go](../../internal/agentsim/package.go) | Theo `DownloadPackage` khi trên đĩa đã có một phần tệp. Tìm điều kiện tiếp tục hoặc tải lại. |
| 60 | [revoked.go](../../internal/agentsim/revoked.go) | Xem `rememberRevocation` lưu trạng thái để lần chạy sau dừng ngay khi đã biết chứng chỉ bị thu hồi. |

**Tự kiểm tra.** Dừng tiến trình rồi chạy lại khác gì xoá tệp SQLite? So sánh danh tính, số thứ tự và nhu cầu dùng token.

### 3.8. Kiểm thử tích hợp và CI

| Thứ tự | Tệp | Cách đọc |
| --- | --- | --- |
| 61 | [lab_test.go](../../test/integration/lab_test.go) | Theo `startLab` để biết hai service nào chạy trong tiến trình Go và khi nào cần PostgreSQL thật qua Docker. |
| 62 | [enroll_test.go](../../test/integration/enroll_test.go) | So sánh token hợp lệ, hết hạn, hết lượt, CSR sai và hai yêu cầu tranh lượt cuối. |
| 63 | [mtls_test.go](../../test/integration/mtls_test.go) | Tìm năm điều kiện của việc 0.2 trong `TestTask02MTLSConditions` và đối chiếu với mục 5. |
| 64 | [session_test.go](../../test/integration/session_test.go) | Đọc `TestKT05ReceivesAck` rồi `TestBatchAfterGapIsRejected`. Quan sát cả phản hồi và mốc đã ghi. |
| 65 | [package_test.go](../../test/integration/package_test.go) | So sánh tải một đoạn, tiếp tục khi gián đoạn và tải lại khi gói thay đổi. |
| 66 | [revocation_test.go](../../test/integration/revocation_test.go) | So sánh phiên đang mở, phiên mới và trường hợp danh sách thu hồi quá cũ. |
| 67 | [restart_test.go](../../test/integration/restart_test.go) | Đọc `TestAgentSimResendsOnlyUnackedRecordsAfterRestart` rồi `TestDeletedStateFileIsNewInstall` để kiểm tra câu hỏi nhóm 7. |
| 68 | [lab-smoke.sh](../../scripts/lab-smoke.sh) | Tìm các kiểm tra cần container thực như cổng công bố, volume, quyền database và khởi động lại. |
| 69 | [ci.yml](../../.github/workflows/ci.yml) | Đối chiếu từng bước CI với Makefile để chọn lệnh chạy lại khi có lỗi. |

**Tự kiểm tra.** Bài test nào chứng minh Gateway lưu mốc 3? Vì sao vẫn cần smoke test để biết cổng nào được mở ra ngoài?

## 4. Theo dấu máy KT-05

Mở hàm `RunKT05` trong [kt05.go](../../internal/agentsim/kt05.go) và theo từng lời gọi.

### 4.1. Lần đầu chạy, Agent lấy danh tính ở đâu?

![Agent gửi CSR và token qua Gateway. Agent Management cấp danh tính, Agent lưu chứng chỉ vào SQLite.](00-dang-ky.svg)

Trong [EnsureEnrolled](../../internal/agentsim/enroll.go), tìm nhánh đọc lại danh tính đã có. Nếu đây là lần đầu, Agent cần token do quản trị viên tạo. Khoá riêng của Agent ở lại trên Máy. [Gateway](../../internal/agentgateway/server.go) cho phép gọi Enroll khi chưa có chứng chỉ client. [Agent Management](../../internal/agentmanagement/enroll.go) quyết định danh tính ghi vào chứng chỉ, kể cả khi CSR tự khai tên khác.

**Thử đọc nhánh lỗi.** Nếu CSR không hợp lệ, yêu cầu thất bại và token vẫn còn lượt dùng. Xem cách [TestEnrollRejectsInvalidCSRWithoutUsingToken](../../test/integration/enroll_test.go) kiểm tra điều đó bằng yêu cầu tiếp theo.

### 4.2. Vì sao xếp hàng trước khi mở phiên?

`KT05Records` tạo ba bản ghi mô phỏng đăng nhập qua mạng thất bại trên Windows (mã 4625). [Enqueue](../../internal/agentsim/queue.go) ghi chúng vào SQLite. Nếu mạng mất ngay lúc này, tiến trình sau vẫn đọc được ba bản ghi chờ gửi.

![Gateway xác thực Agent, gọi OpenSession rồi trả mốc nhận và chu kỳ heartbeat trong HelloResult.](00-mo-phien.svg)

Đọc song song hai hàm cùng tên. [OpenSession phía Agent](../../internal/agentsim/session.go) mở kết nối và gửi Hello. [OpenSession phía Agent Management](../../internal/agentmanagement/session.go) kiểm tra thông tin chứng chỉ do Gateway chuyển đến. Ở giữa, [Connect](../../internal/agentgateway/session.go) dùng `agentIDFromChains` để lấy danh tính từ chứng chỉ đã xác thực. Giá trị `install_id` trong Hello không thể thay đổi danh tính đó.

Sau HelloResult, Agent có thể gửi nhiều lô và heartbeat trên cùng phiên gRPC hai chiều. Heartbeat giúp duy trì phiên khi chưa có lô mới. Chỉ Ack hoặc mốc nhận khi mở lại phiên mới cho Agent biết đã nhận đến đâu.

### 4.3. Một lô đi từ SQLite đến Ack như thế nào?

![Agent gửi bản ghi 1–3. Gateway kiểm tra lô, lưu mốc 3 và trả Ack trước khi Agent xoá bản ghi đã xác nhận.](00-gui-lo.svg)

| Điểm dừng khi đọc mã | Dữ liệu cần quan sát |
| --- | --- |
| [Flush](../../internal/agentsim/session.go) | Lấy bản ghi đang chờ, gửi một lô và chờ phản hồi rồi mới gửi lô tiếp. |
| [handleBatch và checkBatch](../../internal/agentgateway/session.go) | Kiểm tra luồng, số thứ tự, phiên bản, khả năng giải mã và số phần tử. Tính số cuối bằng `first_seq + count - 1`. |
| [advance](../../internal/agentgateway/cursor.go) | Đối chiếu với mốc của Agent trên luồng này. `queue_epoch` giúp nhận ra hàng đợi đã đổi thế hệ. |
| [Connect](../../internal/agentgateway/session.go) | Gửi phản hồi do handleBatch tạo. Nếu thiếu số thứ tự, trả Reject kèm số đang chờ. |
| [ack](../../internal/agentsim/queue.go) | Áp dụng mốc luỹ kế để bỏ các bản ghi đã xác nhận. |

Trong [TestKT05ReceivesAck](../../test/integration/session_test.go), lần đầu `Acked=3` và `AckedSeq=3`. Lần hai Agent dùng lại danh tính, tạo thêm ba bản ghi số 4–6. Lúc này **Acked vẫn là 3, AckedSeq là 6**. Một giá trị đếm số bản ghi được xác nhận trong lần gửi, giá trị kia chỉ mốc tích luỹ.

### 4.4. Nếu mất Ack, có phải gửi lại cả lô?

Giả sử SQLite vẫn giữ bản ghi 1–3 vì Agent chưa thấy Ack. Khi kết nối lại, Agent áp dụng `HelloResult.received` trước khi gọi Flush.

- Nếu Gateway chưa ghi mốc và trả 0, ba bản ghi vẫn nằm trong hàng đợi để gửi lại.
- Nếu Gateway đã ghi mốc 3 nhưng phản hồi bị mất, Agent bỏ bản ghi 1–3 theo mốc đó. Đây cũng là lý do mốc nhận chưa đủ để bảo đảm lưu bền nội dung trong Phase 0.

Thử dự đoán kết quả của [advance](../../internal/agentgateway/cursor.go) khi **mỗi ví dụ đều bắt đầu từ mốc 3**, cùng Agent, luồng và thế hệ hàng đợi.

| Lô gửi tới | Phản hồi | Giải thích |
| --- | --- | --- |
| 1–3 | Ack 3 | Lô lặp hoàn toàn, giữ nguyên mốc. |
| 4–6 | Ack 6 | Lô nối tiếp, không thiếu bản ghi. |
| 3–5 | Ack 5 | Lô chồng lên mốc cũ nhưng chứa cả 4 và 5. |
| 5–7 | Reject SEQ_GAP, expected_seq = 4 | Thiếu số 4, mốc vẫn là 3. |

### 4.5. Tải gói và thu hồi chứng chỉ

Khi tải gói, [Agent giả lập](../../internal/agentsim/package.go) gửi HTTPS GET đến `/pkg/agent/{version}/{file}` trên cổng 8443. Nếu đã có một phần tệp, Agent có thể yêu cầu dải byte còn thiếu bằng Range. [Kiểm thử tải gói](../../test/integration/package_test.go) cho thấy vì sao phải tải lại khi nội dung gói đã thay đổi.

Nếu chứng chỉ đã bị thu hồi, Agent Management từ chối mở phiên mới. Agent nhận `CERT_REVOKED`. Với phiên đang mở, [Gateway](../../internal/agentgateway/revocation.go) cần cập nhật danh sách thu hồi trước khi ngắt phiên.

## 5. Chạy thử và đối chiếu

Cần Go theo [go.mod](../../go.mod), Docker đang chạy với Compose v2 và Make. Chạy từng lệnh từ gốc repo.

| Lệnh | Kết quả mong đợi |
| --- | --- |
| `make lab-mtls` | Bài lab một tiến trình hoàn tất các ca bắt tay mẫu. |
| `go test -v ./test/integration -run '^TestKT05ReceivesAck$'` | Test đạt khi hai lần chạy giữ cùng danh tính, mốc lần lượt là 3 và 6. |
| `go test -v ./test/integration -run '^TestTask02MTLSConditions$'` | Test đạt khi đủ năm điều kiện về đăng ký, xác thực, từ chối CA lạ, thu hồi và tải gói. |
| `make lab-smoke` | Compose dựng được lab, kiểm tra các service, kho dữ liệu và kịch bản Agent giả lập. |
| `go test -count=1 ./test/integration` | Chạy lại toàn bộ ca tích hợp, gồm restart, tải gói, mất kết nối và thu hồi. |
| `make proto` | Kiểm tra tương thích với main, mã sinh và sự đồng bộ với LLD, lab. |
| `make check` | Chạy các bước CI, gồm kiểm tra hợp đồng, lint, test, quét bí mật, build image và smoke test. |

**Năm điều kiện của việc 0.2** trong [mtls_test.go](../../test/integration/mtls_test.go) giúp bạn phân biệt lỗi bắt tay với lỗi khi gọi dịch vụ.

1. Agent chưa có chứng chỉ chỉ gọi được Enroll.
2. Chứng chỉ do CA lab ký cho phép mở phiên và là nguồn xác định `agent_id`.
3. Chứng chỉ do CA khác ký bị từ chối ngay khi bắt tay.
4. Chứng chỉ đã thu hồi dẫn đến `CERT_REVOKED`.
5. Agent tải được một phần gói bằng Range trên cùng cổng.

Các mốc 3 và 6 áp dụng cho bài test bắt đầu với tệp trạng thái mới. Để tự chạy từng lệnh Agent trên Compose, xem [Bắt đầu nhanh](../../README.md). Dùng `make lab-down` để dừng lab và giữ dữ liệu.

## 6. Phần nào chuyển sang phase sau?

Theo [kế hoạch](../04-ke-hoach-trien-khai-backend-va-console.md), việc 0.1 còn cần đối chiếu bản đồ yêu cầu với bằng chứng nghiệm thu. Bản hướng dẫn này tập trung vào phạm vi 0.2–0.4 của spec. Hợp đồng lab mới bao phủ đăng ký, phiên và chiều gửi lên. Kịch bản một Máy chưa chứng minh được khả năng chịu tải nhiều Máy.

- **Phase 1** hoàn thiện đăng ký lại theo `install_id`, mã gỡ và quản trị Máy. Việc chuyển khung Web Console sang Phase 1 vẫn là đề xuất ở việc mở 15.
- **Phase 2** ghi bền lô vào Redpanda trước khi trả `Ack`, chuẩn hoá và lưu Sự kiện. Phase 0 mới dựng Redpanda, Vector và ClickHouse cho luồng này.
- **Phase 3** bổ sung phát hiện và hiển thị Cảnh báo cho SOC. Ba bản ghi KT-05 hiện chưa tạo Cảnh báo.

## 7. Tự kiểm tra

1. Nếu hai Agent khai cùng `install_id` trong `Hello`, Gateway dựa vào đâu để phân biệt?
2. Vì sao Agent cần hàng đợi SQLite khi Gateway đã lưu mốc trong PostgreSQL?
3. Nếu Gateway nhận lô nhưng Agent mất kết nối trước khi nhận `Ack`, mỗi bên còn giữ thông tin gì?
4. Vì sao test KT-05 đạt vẫn chưa chứng minh SOC có thể truy vấn ba lần đăng nhập thất bại?
5. Vì sao khoá ký CA chỉ cần có ở Agent Management? Gateway cần gì để kiểm tra chứng chỉ?
6. Vì sao một kết nối TLS thành công vẫn có thể bị từ chối khi gọi Connect?
7. Heartbeat và Ack cho biết hai điều gì khác nhau?
8. Với mốc 6, Gateway nhận lô 8–10 thì số nào phải gửi tiếp?
9. Vì sao phiên đang mở có thể bị ngắt muộn hơn thời điểm thu hồi chứng chỉ?
10. Nếu xoá tệp SQLite thay vì khởi động lại tiến trình, Agent còn dùng được danh tính cũ không?

## 8. Gợi ý học trong bảy buổi

| Buổi | Đọc | Việc tự làm sau khi đọc |
| --- | --- | --- |
| 1 | Mục 1, 2 và 3.1 | Vẽ lại ba chương trình và ghi bên cạnh mỗi chương trình dữ liệu nó giữ. |
| 2 | Mục 3.2 | Chạy lab mTLS và chỉ ra bước đầu tiên Agent có chứng chỉ. |
| 3 | Mục 3.3 | Ghép từng thông điệp ở mục 4 với định nghĩa protobuf và nơi nhận. |
| 4 | Mục 3.4 | Theo một service từ Makefile tới khi báo sẵn sàng. |
| 5 | Mục 3.5 và 4.1 | Giải thích lần đăng ký đầu, lần dùng lại danh tính và trường hợp token hết lượt. |
| 6 | Mục 3.6–3.7 và 4.2–4.5 | Vẽ lại luồng KT-05, sau đó giả sử mất Ack ở hai thời điểm khác nhau. |
| 7 | Mục 3.8 và 5–7 | Chạy kiểm thử, giải thích từng mốc và chỉ ra bằng chứng còn thiếu để kết luận Sự kiện đã được lưu. |
