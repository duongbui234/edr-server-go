# Phase 1 — Danh tính, phiên và quản trị cơ bản

## 1. Phase này đóng vai trò gì?

[Phase 0](00-lab-va-hop-dong-gia-lap.md) cho máy KT-05 lấy chứng chỉ, mở phiên mTLS và nhận `Ack` cho lô giả lập. Phase 1 đưa danh tính của bản cài đó lên Web Console. Administrator đăng nhập, tạo nhóm Máy và token, theo dõi kết nối, duyệt cài lại và thu hồi chứng chỉ. Người dùng đọc được Máy theo quyền, còn Agent có phiên và danh tính riêng.

Ví dụ xuyên suốt là một máy KT-05 trong nhóm **Kế toán** có một bản cài EDR Agent đang hoạt động. Ghi lại bốn giá trị khi đọc code. **ID Máy** định danh Máy trong Console. **Agent ID** do Agent Management cấp cho từng Agent. **Install ID** do bản cài lưu trên máy. **ID phiên** đổi khi bản cài kết nối lại. Một lần cài lại được duyệt giữ ID Máy và tạo Agent ID mới. Một lần nối lại thông thường giữ cả ID Máy lẫn Agent ID. [Thuật ngữ EDR Server](../../GLOSSARY.md)

Phạm vi gồm việc 1.1–1.5 và các quyết định Q1–Q47 đã duyệt ngày 19/12/2026 cho backend, Web Console và Agent giả lập. Thiết kế nháp của repo gồm 06.23 về danh tính, 06.11 về cấp phát và quản trị Agent, 06.1 về phiên và chiều gửi lên. [Kế hoạch Phase 1](../04-ke-hoach-trien-khai-backend-va-console.md#phase-1--danh-tính-agent-phiên-và-quản-trị-cơ-bản) · [Spec Phase 1](../../.scratch/phase-1-danh-tinh/spec.md) · 04.3

**Nếu chỉ có 20 phút**, xem sơ đồ ở mục 2 rồi mở [kịch bản KT-05](../../web/console/tests/phase1.spec.ts). Đọc các bước 03, 06 và 08 cùng bảng sau. Mỗi lần quay lại trang **Máy**, tìm theo ID Máy, mở **Danh tính** và **Lịch sử bản cài**. So sánh với [giao dịch đăng ký](../../internal/agentmanagement/enroll.go) và [giao dịch mở phiên](../../internal/agentmanagement/session_state.go).

| Mốc quan sát trên KT-05 | ID Máy | Install ID | Agent ID | ID phiên | Lượt đã dùng |
| --- | --- | --- | --- | --- | --- |
| Đăng ký lần đầu hoặc lấy lại phản hồi bị mất | M | I1 | A1 | Chưa có | Token 1 dùng 1 lượt |
| Mở phiên lần đầu | M | I1 | A1 | S1 | Giữ nguyên |
| Nối lại sau mất mạng | M | I1 | A1 | S2 | Giữ nguyên |
| Cài lại cùng GUID, chờ duyệt | M | I2 đang chờ | A1 còn hiệu lực | S2 nếu còn kết nối | Token 2 dùng 0 lượt |
| Duyệt, nhận chứng chỉ rồi mở phiên mới | M | I2 | A2 | S3 | Token 2 dùng 1 lượt |

M, I1, A1 và S1 là ký hiệu để theo dõi ví dụ. **ID phiên** ở đây thuộc kết nối Agent. Xem cột `session_id` của bảng `agent_session` để phân biệt hai lần kết nối của cùng A1. Cookie đăng nhập Console thuộc phiên của người dùng và có hạn riêng.

## 2. Những thành phần tham gia

!Kiến trúc Phase 1 với hai điểm vào HTTPS, gRPC mTLS nội bộ, ba database PostgreSQL riêng và Redpanda.

| Việc | Kết quả cần quan sát | Điểm giữ trạng thái |
| --- | --- | --- |
| 1.1 Phiên người dùng và kiểm toán | Login trả cookie HTTPS, các API kiểm quyền trước khi thực hiện, bấm làm mới gửi tín hiệu hoạt động. Các thao tác nhạy cảm có bằng chứng kiểm toán. | Identity & Access giữ người dùng, phiên và cấu hình bảo mật. Dịch vụ thực hiện thao tác ghi kiểm toán trong database của mình. |
| 1.2 Nhóm Máy và token | Administrator tạo **Kế toán**, cấp token một lượt, xem hạn và mức sử dụng, thu hồi token theo ID. | Agent Management giữ nhóm, metadata token và hash. Giá trị token chỉ hiện trong phản hồi tạo. |
| 1.3 Đăng ký và cài lại | Bản cài đầu nhận chứng chỉ, bản cài mới cùng GUID chờ duyệt. Ngăn chi tiết giữ lịch sử của Máy. | Agent Management giữ hồ sơ cấp phát, yêu cầu chờ duyệt và trạng thái bí mật mã gỡ. |
| 1.4 Phiên và kết nối lại | Máy chuyển từ chờ phiên đầu sang online và offline. Bản cài nối lại giữ Agent ID. Hai Gateway đối soát đúng từng phiên. | Agent Management giữ lịch sử phiên và áp dụng quan sát từ Redpanda. Agent Gateway giữ mốc nhận theo luồng. |
| 1.5 Proxy HTTP | Agent nối trực tiếp hoặc qua HTTP CONNECT, kiểm TLS và gửi bù sau khi proxy hoạt động trở lại. | SQLite của Agent giả lập giữ định danh bản cài, khoá, chứng chỉ, `queue_epoch` và hàng đợi. |

API Gateway nghe cổng **443** trong lab. Image phục vụ cả bản build React/Vite và REST cùng origin. API Gateway gọi Identity & Access rồi Agent Management qua mTLS. Agent Gateway nghe cổng **8443**, nhận Enroll qua TLS xác thực server, nhận phiên và tải gói qua mTLS. Agent Gateway xác thực với Agent Management bằng chứng chỉ nội bộ riêng. Khoá Agent CA và khoá Internal CA thuộc hai miền sử dụng. PostgreSQL có role migration và runtime riêng cho từng dịch vụ. [ADR 0004](../adr/0004-api-gateway-bang-go.md) · [ADR 0007](../adr/0007-mtls-noi-bo-cho-danh-tinh-va-quan-tri.md) · [ADR 0008](../adr/0008-tach-ca-agent-va-ca-noi-bo.md) · [ADR 0009](../adr/0009-tach-role-migration-va-runtime.md)

### 2.1. Hai mươi bảy ticket

| Nhóm công việc | Ticket |
| --- | --- |
| Kiến trúc và hợp đồng | [01 · Sửa kiến trúc 04.3](../../.scratch/phase-1-danh-tinh/issues/01-de-xuat-cap-nhat-kien-truc-04-3.md), [02 · Danh tính và quản trị](../../.scratch/phase-1-danh-tinh/issues/02-lld-06-23-danh-tinh-va-quan-tri.md), [03 · Đăng ký Agent](../../.scratch/phase-1-danh-tinh/issues/03-lld-06-11-dang-ky-agent.md), [04 · Phiên Agent](../../.scratch/phase-1-danh-tinh/issues/04-lld-06-1-phien-agent.md) |
| Nền tảng | [05 · Quyền PostgreSQL và nâng cấp](../../.scratch/phase-1-danh-tinh/issues/05-tach-quyen-postgresql-va-nang-cap-du-lieu.md), [06 · mTLS nội bộ](../../.scratch/phase-1-danh-tinh/issues/06-mtls-noi-bo.md), [07 · Khởi tạo Administrator và kiểm toán](../../.scratch/phase-1-danh-tinh/issues/07-khoi-tao-administrator-va-kiem-toan.md) |
| Phiên Web Console | [08 · Đăng nhập và đăng xuất](../../.scratch/phase-1-danh-tinh/issues/08-dang-nhap-va-dang-xuat-console.md), [09 · Tạo người dùng và đổi mật khẩu](../../.scratch/phase-1-danh-tinh/issues/09-tao-nguoi-dung-va-doi-mat-khau.md), [10 · Quản lý tài khoản và thu hồi phiên](../../.scratch/phase-1-danh-tinh/issues/10-quan-ly-tai-khoan-va-thu-hoi-phien.md), [11 · Khoá tạm và cảnh báo](../../.scratch/phase-1-danh-tinh/issues/11-khoa-tam-va-gui-canh-bao.md), [12 · Cấu hình và khôi phục quản trị](../../.scratch/phase-1-danh-tinh/issues/12-cau-hinh-bao-mat-va-khoi-phuc-quan-tri.md) |
| Cấp phát và quản trị Máy | [13 · Nhóm Máy và token](../../.scratch/phase-1-danh-tinh/issues/13-quan-ly-nhom-may-va-token.md), [14 · Gửi lại đăng ký](../../.scratch/phase-1-danh-tinh/issues/14-dang-ky-lai-khi-mat-phan-hoi.md), [15 · Danh sách và chi tiết Máy](../../.scratch/phase-1-danh-tinh/issues/15-danh-sach-va-chi-tiet-may.md), [16 · Xung đột đăng ký](../../.scratch/phase-1-danh-tinh/issues/16-phat-hien-xung-dot-dang-ky.md), [17 · Duyệt thay thế](../../.scratch/phase-1-danh-tinh/issues/17-duyet-thay-the-agent.md), [18 · Giới hạn tần suất đăng ký](../../.scratch/phase-1-danh-tinh/issues/18-gioi-han-tan-suat-dang-ky.md) |
| Phiên và tương thích | [19 · Danh tính bản cài](../../.scratch/phase-1-danh-tinh/issues/19-xac-thuc-ban-cai-va-phat-hien-nhan-ban.md), [20 · Kết nối Máy](../../.scratch/phase-1-danh-tinh/issues/20-hien-thi-may-online-va-offline.md), [21 · Mất liên lạc và quan sát muộn](../../.scratch/phase-1-danh-tinh/issues/21-mat-lien-lac-va-ban-tin-den-muon.md), [22 · Hai Agent Gateway](../../.scratch/phase-1-danh-tinh/issues/22-thay-phien-giua-hai-agent-gateway.md), [23 · Cấp và xác nhận bí mật mã gỡ](../../.scratch/phase-1-danh-tinh/issues/23-cap-va-xac-nhan-bi-mat-ma-go.md), [24 · Thu hồi khẩn cấp](../../.scratch/phase-1-danh-tinh/issues/24-thu-hoi-chung-chi-khan-cap.md), [25 · Làm mới và hết phiên Console](../../.scratch/phase-1-danh-tinh/issues/25-tu-lam-moi-trang-may-va-het-phien.md) |
| Đường kết nối và nghiệm thu | [26 · HTTP proxy](../../.scratch/phase-1-danh-tinh/issues/26-agent-qua-http-proxy.md), [27 · Nghiệm thu Phase 1](../../.scratch/phase-1-danh-tinh/issues/27-nghiem-thu-phase-1.md) |

## 3. Thứ tự đọc từng tệp

Mở mã theo số thứ tự. Ở mỗi ranh giới, tìm bên gửi, dữ liệu đã kiểm và nơi commit trước khi đi tiếp. Phần 4 ghép các lời gọi lại theo thứ tự thực thi. Nếu đang tìm nguyên nhân của một lỗi cụ thể, chọn điểm bắt đầu trong bảng dưới.

| Hiện tượng | Bắt đầu ở bước | Điều cần tìm |
| --- | --- | --- |
| Đăng nhập được nhưng không tạo được token | 17–18, 25, 78 | `Check` đã xác nhận phiên, quyền và CSRF chưa? |
| Mất phản hồi sau khi dùng lượt token cuối | 42–47, 79 | Agent đã lưu khoá nào? Server có tìm được kết quả cũ trước khi xét lượt mới không? |
| KT-05 hiển thị Offline sau khi nối lại | 54–61, 83–85 | Giờ quan sát và ID phiên thuộc kết nối nào? |
| Đã nhận `Ack` nhưng chưa có mã gỡ | 62–64, 86 | Agent có báo hỗ trợ không? Server đã nhận xác nhận lưu chưa? |
| Proxy hoạt động lại nhưng còn bản ghi chờ gửi | 67–71, 88 | Mốc trong `HelloResult` ứng với hàng đợi nào? |

### 3.1. Phạm vi, hợp đồng và lab

1. [Kế hoạch Phase 1](../04-ke-hoach-trien-khai-backend-va-console.md) đọc việc 1.1–1.5 và bảng Q47 để biết kết quả quan sát từ Console.
2. [06.23](../06-thiet-ke-chi-tiet/23-danh-tinh-va-quan-tri.md) đọc bảng quyền, phiên, phục hồi Administrator và bằng chứng dự phòng.
3. [06.11](../06-thiet-ke-chi-tiet/11-dang-ky-agent.md) đọc đăng ký lần đầu, gửi lại, thứ tự kiểm token và quyết định thay thế.
4. [06.1](../06-thiet-ke-chi-tiet/01-giao-tiep-agent-server.md) đọc Hello, nhịp heartbeat, xác nhận mã gỡ và đối soát giữa Gateway.
5. [Docker Compose](../../deploy/compose/compose.yaml) đọc mạng, cổng, bước cấp CA, migration và thứ tự các container sẵn sàng.
6. [Dockerfile](../../deploy/docker/service.Dockerfile) đọc tầng `console` và đích `edr-api-gateway` để thấy bản build tĩnh đi vào image.
7. [Cấp quyền PostgreSQL](../../deploy/compose/postgres/provision.sh) xem cách truyền tên database và hai role của từng dịch vụ cho psql.
8. [Quyền trên volume cũ](../../deploy/compose/postgres/service.sql) tìm `REASSIGN OWNED` và `NOLOGIN` để thấy cách chuyển chủ sở hữu và khoá role cũ.
9. [Cấp chứng chỉ Internal CA](../../internal/agentmanagement/internal_ca.go) đọc quy tắc giữ chứng chỉ hợp lệ còn ít nhất 30 ngày và cấp lại khi cần.
10. [Chứng chỉ dịch vụ](../../internal/platform/mtls/mtls.go) đọc `ClientTLS`, `ServerTLS` và `verifyPeer` để biết hai đầu kết nối xác minh nhau thế nào.
11. [Quyền gọi RPC](../../internal/platform/mtls/rpc.go) đọc `RPCPolicy.authorize` để biết dịch vụ đã xác thực được gọi phương thức nào.

### 3.2. Phiên người dùng và Web Console

12. [OpenAPI của 06.23](../../.scratch/phase-1-danh-tinh/06-23-openapi.yaml) tìm `/auth/session`, `/auth/session/activity` và mã HTTP.
13. [Protobuf Identity & Access](../../proto/edr/internal/identityaccess/v1/auth.proto) tìm `Login`, `Check`, `SessionRequest` và `CheckedIdentity`.
14. [Khởi tạo Administrator](../../internal/identityaccess/bootstrap.go) đọc `InitAdmin` và giao dịch tạo tài khoản đầu tiên.
15. [Mật khẩu](../../internal/identityaccess/password.go) đọc cách tạo và kiểm tra hash Argon2id.
16. [Đăng nhập](../../internal/identityaccess/login.go) bắt đầu từ `Login`, tìm `recordWrongPassword` và `issueSession`.
17. [Quyết định phiên](../../internal/identityaccess/server.go) đọc `Check`, rồi theo `authorize` đến hết hạn, quyền tuyến và CSRF.
18. [Quyền theo tuyến](../../internal/identityaccess/routes.go) đối chiếu ba vai trò và các thao tác dành riêng cho Administrator.
19. [Quản trị người dùng](../../internal/identityaccess/users.go) đọc `ChangeOwnPassword`, `adminOperation` và `keepsAdministrator`.
20. [Cấu hình bảo mật](../../internal/identityaccess/policy.go) đọc kiểm tra phiên bản cấu hình, hạn phiên và dải IP Administrator.
21. [Khôi phục Administrator](../../internal/identityaccess/recovery.go) đọc `RecoverAdmin`, điều kiện phục hồi và thu hồi phiên cũ.
22. [Lệnh khôi phục tại máy chủ](../../scripts/admin-recover.sh) đọc cách lấy danh tính người vận hành từ sudo và gọi Identity & Access.
23. [Kiểm toán dùng chung](../../internal/platform/audit/audit.go) đọc `Recorder.Write` để thấy vì sao có thể hoàn tác nghiệp vụ và audit bằng cùng giao dịch.
24. [Cảnh báo khoá tạm](../../internal/identityaccess/outbox.go) đọc vòng gửi bản ghi chờ qua Redpanda và cập nhật mốc sau xác nhận.
25. [API Gateway](../../internal/apigateway/http.go) đọc `NewHandler` và `protected`, từ TLS, cookie, đường gọi `Check` đến khi chuyển tiếp yêu cầu.
26. [Màn đăng nhập](../../web/console/src/pages/login.tsx) theo `LoginPage` từ biểu mẫu đến `login` của phiên Console.
27. [Điểm vào Web Console](../../web/console/src/app.tsx) đọc khai báo tuyến và các bước bảo vệ màn quản trị.
28. [Phiên phía trình duyệt](../../web/console/src/auth/auth-provider.tsx) đọc `AuthProvider`, cách giữ CSRF trong bộ nhớ và phản ứng với 401.
29. [Trang Người dùng](../../web/console/src/pages/users.tsx) đọc `UsersPage` để tìm tài khoản đích khi đổi vai trò hoặc thu hồi phiên.
30. [Đổi mật khẩu](../../web/console/src/pages/change-password.tsx) đọc `ChangePasswordPage` khi tài khoản buộc đổi mật khẩu.
31. [Cấu hình trên Console](../../web/console/src/pages/security-policy.tsx) đọc `SecurityPolicyPage` và đối chiếu hạn phiên gửi lên với cấu hình đã lưu.
32. [Trang Máy](../../web/console/src/pages/machines.tsx) đọc `MachineList` theo một giá trị `machine_id`, từ hàng được chọn đến yêu cầu tải lại.
33. [Ngăn chi tiết](../../web/console/src/machines/detail.tsx) đọc `MachinePanel`, dùng cùng ID Máy để đối chiếu phản hồi và xem năm phần chi tiết.
34. [Nhãn trên Console](../../web/console/src/machines/contracts.ts) đối chiếu `connectionLabels` và `lifecycleLabels` với giá trị gốc của API. Từ Đợt 4 của Phase 4, câu chữ về mã gỡ nằm ở [lifecycle.ts](../../web/console/src/machines/lifecycle.ts).

### 3.3. Đăng ký Agent và quản trị Máy

35. [Trang Token đăng ký](../../web/console/src/pages/enrollment-tokens.tsx) đọc cách phản hồi cấp phát mở hộp thoại bí mật một lần.
36. [Tuyến quản trị của API Gateway](../../internal/apigateway/agent_administration.go) đọc `adminProtected` và `adminActor` để biết danh tính đến từ đâu.
37. [RPC quản trị Máy](../../proto/edr/internal/agentmanagement/v1/agent_administration.proto) tìm `AdminActor`, nhóm, token, yêu cầu cài lại, Máy và thu hồi.
38. [Kiểm quyền quản trị](../../internal/agentmanagement/administration.go) đọc `authorizeAdmin` và `adminScope.contains` để kiểm vai trò và nhóm của người gọi.
39. [Nhóm Máy](../../internal/agentmanagement/groups.go) theo `CreateAgentGroup` đến `createGroup` để tìm ID nhóm mà token sẽ dùng.
40. [Cấp token](../../internal/agentmanagement/admin_tokens.go) đọc `CreateEnrollmentToken` và `RevokeEnrollmentToken` để phân biệt giá trị token với metadata.
41. [Proto Enroll](../../proto/edr/lab/enroll/v1/enroll.proto) đọc CSR, HostInfo và số trường `uninstall_secret` được giữ để tương thích.
42. [Bản cài giả lập](../../internal/agentsim/enroll.go) đọc `EnsureEnrolled` và `enrollWithRetry`. Xem tệp trạng thái được lưu trước lần Enroll đầu.
43. [Cổng Agent](../../internal/agentgateway/server.go) đọc `enrollProxy.Enroll`, cách lấy IP kết nối và gọi phân loại.
44. [Giới hạn Enroll](../../internal/agentgateway/enrollment_rate.go) đọc hai ngân sách theo cửa sổ trượt và thời gian thử lại.
45. [Cấp phát trong Agent Management](../../internal/agentmanagement/enroll.go) đọc `Enroll`, đường gửi lại theo bản cài và giao dịch cấp mới.
46. [Lược đồ Máy](../../internal/agentmanagement/migrations/00004_may_va_ket_qua_dang_ky.sql) đọc cách giữ từng bản cài cũ, đánh dấu GUID thiếu hoặc trùng và thêm bảng chờ cảnh báo.
47. [Yêu cầu chờ duyệt](../../internal/agentmanagement/enrollment_pending.go) đọc `ClassifyEnrollment` và nhánh hỏi lại hồ sơ chính xác.
48. [Danh sách chờ xác nhận](../../web/console/src/machines/enrollment-requests.tsx) xem `EnrollmentRequests` gửi `expected_agent_id` của Agent nào khi duyệt.
49. [Đọc và từ chối yêu cầu](../../internal/agentmanagement/admin_enrollment.go) theo `RejectEnrollmentRequest` đến `lockAdminEnrollment` để kiểm hồ sơ và quyền truy cập.
50. [Duyệt thay thế](../../internal/agentmanagement/admin_approval.go) đọc `ApproveEnrollmentRequest`, các bước kiểm lại dưới khoá và thứ tự cập nhật Agent.
51. [Danh sách và chi tiết Máy](../../internal/agentmanagement/machines.go) đọc `ListMachines`, `GetMachine` và phép chiếu trạng thái chung.
52. [Cảnh báo Agent chờ gửi](../../internal/agentmanagement/alert_outbox.go) đọc cách xác nhận từ broker quyết định thời điểm đánh dấu đã gửi.

### 3.4. Phiên Agent, bí mật mã gỡ và thu hồi

53. [Protobuf uplink](../../proto/edr/lab/uplink/v1/uplink.proto) đọc `Hello`, `HelloResult`, `Heartbeat`, khung mã gỡ và `SessionClosed`.
54. [Nhận phiên](../../internal/agentgateway/session.go) đọc `Connect`, trích Agent ID và sê-ri từ mTLS, rồi chuyển kết quả mở phiên cho Agent.
55. [Đối chiếu bản cài](../../internal/agentmanagement/session.go) đọc `OpenSession` với một chứng chỉ đúng và hai giá trị `install_id`, `machine_guid` khác nhau.
56. [Ghi phiên](../../internal/agentmanagement/session_state.go) đọc `persistSession` để thấy phiên cũ mất cờ `is_current` và giờ thấy cuối được giữ qua lần nối lại.
57. [Ghi quan sát phiên](../../internal/agentgateway/status.go) đọc bản tin nối, ngắt và bản gộp định kỳ cùng giờ Gateway quan sát.
58. [Áp dụng quan sát](../../internal/agentmanagement/status_consumer.go) đọc `applyObservation` để thấy tin cũ, tin sai phiên, tin khi offline và tin sau thu hồi đi vào nhánh nào.
59. [Báo thay đổi phiên](../../internal/agentmanagement/downlink.go) đọc `publishAgentDownlink` để biết thông tin nào Gateway còn phải hỏi lại.
60. [Đối soát Gateway](../../internal/agentmanagement/check_sessions.go) đọc `CheckSessions` và điều kiện giữ đúng cặp Agent ID và ID phiên.
61. [Danh sách phiên phía Gateway](../../internal/agentgateway/session_checks.go) đọc nhận tin `agent.downlink` và đối soát lại theo lô.
62. [Cấp bí mật qua phiên](../../internal/agentmanagement/uninstall_delivery.go) đọc `GetUninstallSecret` và `ReportUninstallSecret`. Tìm kiểm tra người sở hữu phiên và audit trước khi trả giá trị.
63. [Chuyển bí mật qua Gateway](../../internal/agentgateway/uninstall_delivery.go) theo `negotiateUninstallSecret` và `forwardUninstallReport` ở hai chiều của phiên.
64. [Lưu bí mật phía Agent](../../internal/agentsim/uninstall_delivery.go) đọc `saveUninstallSecret` và lúc gửi xác nhận đã ghi.
65. [Xác nhận thu hồi trên Console](../../web/console/src/machines/emergency-revocation.tsx) xem `EmergencyRevocation` ghép ID Máy, Agent ID và sê-ri được chọn.
66. [Thu hồi khẩn cấp](../../internal/agentmanagement/emergency_revocation.go) đọc `revokeWithEvidence` và worker phục hồi bằng chứng giữ cùng ID kiểm toán.
67. [Đường HTTP CONNECT](../../internal/agentsim/proxy.go) đọc cách tạo đường hầm rồi tiếp tục xác minh TLS của Agent Gateway.
68. [Kịch bản gửi lô](../../internal/agentsim/kt05.go) đọc `RunKT05` để thấy khi nào ba bản ghi được xếp hàng nếu mở phiên thất bại.
69. [Hàng đợi SQLite](../../internal/agentsim/queue.go) đọc `Enqueue`, `pending` và `ack` để xác định phần dữ liệu còn phải gửi.
70. [Phiên phía Agent](../../internal/agentsim/session.go) theo `OpenSession` và `Flush` từ mốc của Gateway tới lô kế tiếp.
71. [Lệnh giữ phiên](../../internal/agentsim/cli.go) đọc `runSessionCommand` để biết vì sao chạy `session` gửi bù mà không tạo thêm bản ghi.
72. [Tải tiếp gói](../../internal/agentsim/package.go) đọc `PackageClient` và `DownloadPackage` để tìm cấu hình proxy và vị trí bắt đầu của yêu cầu Range.

### 3.5. Đọc bằng chứng và cách chạy

73. [Kiểm thử mTLS nội bộ](../../test/integration/internal_mtls_test.go) đọc các danh tính được phép gọi RPC của từng dịch vụ.
74. [Kiểm thử phiên Console](../../test/integration/identityaccess/console_auth_test.go) đọc cookie, vòng đời phiên và nhánh thất bại qua HTTPS.
75. [Tài khoản và chính sách](../../test/integration/identityaccess/account_test.go) xem `TestLoginLockoutHTTPS` kiểm khoá tạm và `TestSecurityPolicyHTTPS` kiểm thay đổi cấu hình.
76. [Administrator cuối cùng](../../test/integration/identityaccess/user_admin_test.go) đọc `TestLastAdministratorHTTPS` khi hai yêu cầu quản trị cạnh tranh.
77. [Khôi phục quản trị](../../test/integration/identityaccess/recovery_test.go) xem `TestRecoverAdmin` kiểm tác động tới tài khoản và phiên đã cấp.
78. [Quyền cấp token](../../test/integration/enrollment_token_https_test.go) xem `TestEnrollmentTokenHTTPS` lần theo cookie và CSRF đến giao dịch tạo token.
79. [Kiểm thử phát lại Enroll](../../test/integration/enroll_phase1_test.go) đọc tranh lượt, audit lỗi và nâng cấp GUID từ lược đồ cũ.
80. [Kiểm thử outbox](../../test/integration/enroll_outbox_test.go) đọc điểm dừng sau ACK từ broker và lần gửi lại cùng ID.
81. [Kiểm thử duyệt thay thế](../../test/integration/enrollment_approval_test.go) đọc duyệt đồng thời và kiểm lại quyền hay điều kiện đã đổi.
82. [Kiểm thử giới hạn đăng ký](../../test/integration/enrollment_rate_test.go) đọc yêu cầu thứ 61, hai ngân sách và hai Gateway hỏi cùng hồ sơ.
83. [Kiểm thử trạng thái phiên](../../test/integration/agent_presence_test.go) đọc nối, heartbeat, ngắt và tin sai chủ phiên qua Kafka thật.
84. [Kiểm thử mất liên lạc](../../test/integration/presence_timeout_test.go) đọc đồng hồ điều khiển và bản quan sát đến muộn.
85. [Kiểm thử hai Gateway](../../test/integration/session_replacement_test.go) đọc điều kiện cho REPLACED và đối soát dự phòng.
86. [Kiểm thử bí mật mã gỡ](../../test/integration/uninstall_secret_test.go) đọc ngắt giữa chừng, xác nhận lưu, báo mất và lỗi audit.
87. [Kiểm thử thu hồi khẩn cấp](../../test/integration/emergency_revocation_test.go) đọc `TestEmergencyRevocationAuditEvidence` để thấy cách phục hồi từ bằng chứng dự phòng bằng cùng ID.
88. [Kiểm thử proxy](../../test/integration/http_proxy_test.go) đọc cắt đường hầm và kiểm chứng mốc trước và sau khi nối lại.
89. [Kiểm thử ngăn Máy](../../web/console/tests/machines.spec.ts) đọc kịch bản hai Máy trùng hostname, thời gian giả lập và thao tác bàn phím.
90. [Playwright dùng lab thật](../../web/console/tests/phase1.spec.ts) đọc các bước dựng trạng thái KT-05 trên Compose và chờ phản hồi HTTPS.
91. [Lab Console](../../scripts/lab-console.sh) xem cách tách mạng `proxy-client` và cách chọn các ca Playwright trên HTTPS thật.
92. [Nâng cấp lab](../../scripts/lab-upgrade.sh) đọc cách lấy bản Phase 0, giữ volume qua hai lần dựng Phase 1 và đối chiếu dữ liệu.
93. [Lệnh kiểm tra](../../Makefile) đọc `check`, `console-check`, `lab-console` và `lab-upgrade`.
94. [CI](../../.github/workflows/ci.yml) đối chiếu lệnh của CI với các đích Makefile.

### 3.6. Đọc thêm theo nhánh lỗi

95. [Khuôn dạng Enroll](../../test/integration/enroll_format_test.go) bị Gateway chặn trước khi gọi Agent Management. Xem `TestEnrollFormatRejectedAtGateway`.
96. [Xung đột khi Agent offline hoặc mất liên lạc lâu](../../test/integration/enrollment_conflict_presence_test.go). Xem `TestEnrollmentConflictWhenOfflineOrLost`.
97. [Từ chối yêu cầu cài lại qua HTTPS](../../test/integration/enrollment_reject_https_test.go). Xem `checkEnrollmentRejectHTTPS`.
98. [Phiên bản, Gateway và sê-ri được ghi cho phiên](../../test/integration/session_identity_test.go), cùng ca GUID nhân bản không rỗng. Xem `TestCloneWithOtherGUIDKeepsConnectionState`.
99. [Gửi HelloResult lỗi kết thúc đúng phiên](../../test/integration/hello_result_failure_test.go). Xem `TestHelloResultSendFailureEndsSession`.
100. [Bí mật mã gỡ không lộ trong audit và log](../../test/integration/uninstall_secret_leak_test.go). Xem `TestUninstallSecretNeverLeaksToAuditOrLogs`.
101. [Cả audit lẫn bằng chứng dự phòng đều lỗi](../../test/integration/emergency_evidence_failure_test.go): log và metric báo sự cố. Xem `TestEmergencyRevocationEvidenceFailureReported`.
102. [Agent giả lập giữ bản cài qua các lần chạy và dừng khi bị từ chối, hết hạn hoặc lỗi thời](../../internal/agentsim/enroll_approval_test.go). Xem `TestEnrollStopsOnFinalApprovalOutcome`.

## 4. Theo dấu máy KT-05

### 4.1. Đăng nhập rồi tạo nhóm Kế toán

![Trình duyệt đăng nhập qua API Gateway. Identity & Access ghi phiên, sau đó kiểm phiên và quyền cho thao tác quản trị.](01-dang-nhap.svg)

`LoginPage` gửi tên và mật khẩu tới `POST /api/v1/auth/login` qua HTTPS. [Handler của API Gateway](../../internal/apigateway/http.go) chuyển yêu cầu qua mTLS tới [`AuthServer.Login`](../../internal/identityaccess/login.go). Identity & Access lấy tài khoản và cấu hình, kiểm mật khẩu, dải IP theo quyền, rồi lưu phiên và audit trước khi trả kết quả. Khi Gateway trả `Set-Cookie`, trình duyệt giữ cookie `__Host-edr_session` có `Secure`, `HttpOnly` và `SameSite=Strict`. [AuthProvider](../../web/console/src/auth/auth-provider.tsx) giữ CSRF của phiên trong bộ nhớ.

Lần bấm tạo nhóm gọi `protected` ở Gateway, chuyển cookie, IP, origin và thông tin tuyến sang `Check`. API Gateway lấy ID người dùng, vai trò, IP và phạm vi nhóm từ `CheckedIdentity`, tạo `AdminActor` rồi gọi `CreateAgentGroup`. Nhờ vậy người gửi không thể tự chọn vai trò bằng dữ liệu trong biểu mẫu. Trong [bảng quyền](../../internal/identityaccess/routes.go), cả Administrator, SOC Analyst và Read-only đều được xem Máy và đổi mật khẩu của mình. Chỉ Administrator được tạo token. Vì vậy, yêu cầu tạo token của Read-only nhận 403 dù CSRF hợp lệ. Nếu `Check` lỗi, Gateway trả 503 và dừng trước RPC nghiệp vụ. Nếu phiên hết, 401 đưa Console về đăng nhập. GET nền không kéo dài hạn idle, còn nút **Làm mới** trong trang Máy gửi tín hiệu hoạt động khi bấm thật. [Kiểm thử HTTPS quản trị](../../test/integration/enrollment_token_https_test.go) · [Kiểm thử giao diện](../../web/console/tests/machines.spec.ts)

**Khi nào người dùng phải đăng nhập lại?** Mặc định lab kết thúc phiên sau 30 phút không hoạt động hoặc sau 12 giờ kể từ lúc đăng nhập, tuỳ hạn nào đến trước. Trang **Máy** tự tải mỗi 30 giây khi tab hiển thị. Bấm **Làm mới** gửi thêm `POST /api/v1/auth/session/activity`. [`RecordActivity`](../../internal/identityaccess/server.go) kiểm lại phiên trước khi dời hạn không hoạt động. Ca 10 rút ngắn hạn này xuống 2 giây rồi chờ lần tải nền nhận 401. KT-05 vẫn giữ phiên mTLS khi trình duyệt quay về màn đăng nhập.

**Nếu nhập sai mật khẩu liên tiếp**, lần sai thứ năm theo cấu hình mặc định khiến [`recordWrongPassword`](../../internal/identityaccess/login.go) khoá tài khoản 15 phút, kết thúc các phiên còn mở và ghi cảnh báo vào bảng chờ gửi (outbox) trong cùng giao dịch. [Tiến trình gửi cảnh báo](../../internal/identityaccess/outbox.go) chuyển bản ghi đã commit lên topic `alert`. [`TestLoginLockoutHTTPS`](../../test/integration/identityaccess/account_test.go) kiểm đường này. Ba lần đăng nhập sai do lệnh `kt05` tạo là dữ liệu giả lập trên Máy, không làm tăng bộ đếm sai mật khẩu của Console.

### 4.2. Cấp một lượt token rồi đăng ký lần đầu

![KT-05 gửi CSR có chữ ký và token qua Agent Gateway. Agent Management ghi danh tính một lần rồi trả lại cùng kết quả khi mất phản hồi.](01-dang-ky.svg)

Administrator tạo nhóm **Kế toán** và cấp token `max_uses=1`. Console chỉ nhận giá trị token trong phản hồi tạo. Agent Management lưu hash và metadata của token, gồm số lượt đã dùng ban đầu bằng 0. Tạo token cho nhóm chưa có hoặc nhập hạn quá khứ bị từ chối. [Mã cấp token](../../internal/agentmanagement/admin_tokens.go)

Agent giả lập lưu khoá riêng, Install ID và GUID trước khi gửi. `Enroll` mang token, CSR và HostInfo qua TLS. CSR là yêu cầu cấp chứng chỉ đã ký bằng khoá riêng của bản cài. Agent Gateway áp dụng giới hạn theo IP kết nối thật, kiểm khuôn dạng và phân loại yêu cầu trước khi chuyển tiếp. Agent Management kiểm chữ ký CSR và GUID, khoá dữ liệu liên quan, cập nhật lượt thành 1, cấp chứng chỉ và ghi kết quả, audit, cảnh báo chờ gửi trong cùng giao dịch. Sau commit, Agent nhận Agent ID và chứng chỉ. Nếu phản hồi mất, `enrollTx` tìm kết quả cũ qua `retryEnrolledAgent` trước khi xét cấp mới. Với cùng Install ID, khoá công khai và token gốc, `readEnrolledAgent` trả lại chứng chỉ còn hiệu lực của bản cài hiện hành, kể cả khi token đã hết lượt, hết hạn hoặc bị thu hồi sau giao dịch. Đổi khoá nhưng giữ Install ID sẽ nhận `INSTALL_ID_CONFLICT`. Sai token hoặc chứng chỉ đã thu hồi cũng bị từ chối. [Mã Enroll](../../internal/agentmanagement/enroll.go) · [Kiểm thử Enroll](../../test/integration/enroll_phase1_test.go) · [Kiểm thử outbox](../../test/integration/enroll_outbox_test.go)

Mở **Máy**, lọc **Kế toán** và chọn KT-05 theo ID Máy. Hàng và ngăn cùng ghi **Chờ phiên đầu tiên**, lần thấy cuối chưa có. Hai máy trùng hostname mà khác GUID vẫn có hai ID Máy. Trang giữ bộ lọc và vị trí cuộn khi đóng ngăn bằng Escape. [Bảng và ngăn chi tiết](../../web/console/tests/machines.spec.ts)

### 4.3. Mở phiên, ngắt và nối lại

![Gateway mở phiên mTLS, ghi quan sát lên Redpanda. Agent Management chỉ áp dụng quan sát khớp phiên hiện hành.](01-phien.svg)

Agent trình chứng chỉ và gửi `Hello`. [`Connect`](../../internal/agentgateway/session.go) lấy Agent ID và sê-ri từ chứng chỉ đã xác thực, ghép thông tin bản cài và gọi [`OpenSession`](../../internal/agentmanagement/session.go). Nếu danh tính khớp, [`persistSession`](../../internal/agentmanagement/session_state.go) kết thúc phiên cũ, lưu ID phiên mới, Gateway sở hữu và giờ thấy cuối từ `Hello` hợp lệ. Gateway ghi nhận sự kiện mở phiên, gọi `CheckSessions` để chắc chắn phiên này vẫn hiện hành rồi đọc mốc nhận. Nếu gửi `HelloResult` thất bại, Gateway [vẫn báo ngắt đúng ID phiên](../../test/integration/hello_result_failure_test.go). Khi thành công, Gateway trả `HelloResult` với nhịp heartbeat mặc định 60 giây và mốc đã nhận theo luồng. Nếu chứng chỉ hợp lệ nhưng Install ID hoặc GUID sai, phiên bị từ chối với `DUPLICATE_SESSION`, ghi cảnh báo nghi nhân bản (tối đa một cảnh báo mỗi Agent mỗi giờ) và giữ phiên hợp lệ. Riêng hồ sơ Phase 0 thiếu GUID vẫn phải khớp Install ID. Server không tự ghi GUID từ `Hello` vào hồ sơ cũ. [Kiểm thử danh tính bản cài](../../test/integration/ticket19_disposable_test.go)

Gateway phát kết nối, ngắt và bản gộp lên `agent.status`. Consumer chỉ nhận quan sát khớp Agent ID, ID phiên, Gateway sở hữu và chứng chỉ hợp lệ. Lần tải thành công tiếp theo hiện **Online** với đúng Agent ID và giờ quan sát. Ngắt có tin hợp lệ chuyển **Offline** khi tin được áp dụng. Nếu Gateway dừng đột ngột, dùng ngưỡng 180 giây kể từ lần thấy cuối. Nếu phiên chỉ quá hạn im lặng, một bản gộp đến muộn có thể đưa Máy online lại khi giờ quan sát mới hơn lần thấy cuối, cách hiện tại dưới 180 giây và vẫn thuộc đúng phiên mở. Ví dụ thấy lúc 09:00:00, offline lúc 09:03:00, tin đến lúc 09:03:10 mang giờ quan sát 09:02:50 thì giờ thấy cuối là 09:02:50. Tin đã cũ, phiên đã ngắt, bị thay hoặc chứng chỉ bị thu hồi không làm Máy online lại. **Mất liên lạc lâu** là vòng đời Agent, mặc định sau 30 ngày offline. Kết nối hợp lệ trở lại đưa Agent về đang hoạt động. [Kiểm thử quan sát](../../test/integration/agent_presence_test.go) · [Kiểm thử 180 giây](../../test/integration/presence_timeout_test.go)

Nối lại qua Gateway khác giữ Agent ID, sinh ID phiên mới. Thông báo `agent.downlink` mang Agent ID và loại thay đổi. Gateway dùng `CheckSessions` để kiểm đúng ID phiên đang giữ và đối soát theo lô mỗi 60 giây khi không thấy thông báo. Phiên cũ nhận `REPLACED`; kết quả về muộn cho phiên cũ không làm phiên mới ngắt. [Kiểm thử hai Gateway](../../test/integration/session_replacement_test.go)

### 4.4. Duyệt cài lại trên cùng Máy

![Bản cài mới cùng GUID tạo hồ sơ chờ xác nhận. Administrator duyệt, cấp Agent mới và thu hồi chứng chỉ cũ trong cùng giao dịch.](01-cai-lai.svg)

Bản cài mới có Install ID và khoá riêng khác, cùng GUID máy KT-05. Sau khi kiểm token và CSR, Agent Management tạo một yêu cầu `APPROVAL_PENDING` gắn với Agent hiện hành. Chứng chỉ cũ còn dùng được và token mới vẫn có số lượt đã dùng bằng 0. Agent hỏi lại theo `RetryInfo`; lab mặc định 10 giây trong phút đầu, 30 giây từ phút 1 đến trước phút 5, sau đó 60 giây, thêm độ lệch nhỏ ở Agent. Hạn chờ mặc định 24 giờ giữ từ lần tạo. Gateway vẫn kiểm ngân sách tổng; chỉ lượt hỏi khớp hồ sơ mới được xét riêng khỏi ngân sách đăng ký mới theo IP. [Kiểm thử chờ duyệt](../../test/integration/enrollment_pending_test.go) · [Kiểm thử giới hạn](../../test/integration/enrollment_rate_test.go)

Administrator chọn **Máy** rồi **Chờ xác nhận**, đối chiếu Agent cũ, bản cài mới và hai nhóm rồi xác nhận thay thế. Agent Management khoá dữ liệu và kiểm lại đúng Agent cần thay, hạn hồ sơ, nhóm và token. Nếu hợp lệ, commit Agent mới, tăng đúng một lượt token, giữ ID Máy, đánh dấu Agent cũ **Đã thay thế**, thu hồi chứng chỉ cũ và ghi audit cùng cảnh báo chờ gửi. Lần hỏi tiếp lấy chứng chỉ của đúng Agent mới. Một yêu cầu đã lỗi thời, bị từ chối hoặc hết hạn không cấp chứng chỉ. Nếu người khác đã thay Agent trong lúc ngăn xác nhận còn mở, `expected_agent_id` không còn khớp. API trả 409 `APPROVAL_STALE` để người duyệt kiểm tra lại Máy. [Mã duyệt](../../internal/agentmanagement/admin_approval.go) · [Kiểm thử tranh chấp](../../test/integration/enrollment_approval_test.go)

### 4.5. Cấp bí mật mã gỡ cho Agent có hỗ trợ

![Hello báo khả năng mã gỡ. Agent Management trả bí mật cho phiên hợp lệ sau khi ghi audit. Agent lưu trước khi xác nhận.](01-ma-go.svg)

`EnrollResponse` giữ trường tương thích và để trống bí mật mã gỡ. Agent cũ không báo khả năng vẫn mở phiên, gửi lô và nhận `Ack`. Console ghi "Agent bản này chưa gỡ được bằng mã, hãy nâng cấp Agent". Khi nâng cấp Agent và giữ tệp trạng thái của chính bản cài, lần `Hello` có hỗ trợ cho phép Gateway gọi `GetUninstallSecret` theo phiên vừa xác thực. Agent Management kiểm cặp phiên, chứng chỉ và quyền của Gateway, ghi audit rồi mới cho gửi bí mật. Nếu không ghi được audit, Gateway trả trạng thái `DEFERRED` trong `HelloResult`. [`TestUninstallSecretAuditFailureDefersDelivery`](../../test/integration/uninstall_secret_test.go) kiểm rằng phiên vẫn nhận `Ack` đến mốc 3. Khi kiểm toán hoạt động lại, lần mở phiên sau mới nhận bí mật. [ADR 0006](../adr/0006-cap-bi-mat-ma-go-qua-mtls.md) · [Mã phía Agent Management](../../internal/agentmanagement/uninstall_delivery.go)

Agent lưu giá trị rồi báo đã lưu. Nếu mất kết nối trước khi server ghi nhận, phiên hợp lệ sau nhận lại cùng bí mật và xác nhận lại. Trong ngăn Máy, câu "Agent chưa xác nhận đã lưu bí mật" chuyển thành "Có thể lấy mã gỡ." khi server ghi nhận phản hồi. Nếu Agent báo mất sau xác nhận, Console hiện "Cần xử lý" và Administrator cấp lại bí mật ([Phase 4](04-policy-lenh-va-vong-doi-agent.md), Đợt 4). Xác nhận đã lưu và ACK telemetry là hai tín hiệu riêng. [Mã phía Agent](../../internal/agentsim/uninstall_delivery.go) · [Kiểm thử qua mTLS](../../test/integration/uninstall_secret_test.go)

### 4.6. Thu hồi khẩn cấp và kiểm toán

![Administrator chọn chứng chỉ. Một giao dịch giữ quyết định thu hồi cùng audit hoặc bằng chứng dự phòng. Nếu cả hai đường ghi lỗi, giao dịch hoàn tác.](01-thu-hoi.svg)

Từ mục **Danh tính**, Administrator chọn số sê-ri chứng chỉ và xác nhận lý do. Identity & Access kiểm phiên và CSRF. Agent Management kiểm quan hệ Máy, Agent và chứng chỉ dưới khoá rồi ghi tình trạng thu hồi. Đường bình thường ghi audit cùng giao dịch. Nếu ghi audit lỗi, service quay về savepoint và thử lưu bằng chứng dự phòng gồm người thao tác, IP, thời điểm, đối tượng, lý do và kết quả. Khi cả hai đường ghi lỗi, giao dịch thu hồi hoàn tác. Worker phục hồi dùng cùng ID audit và ghi dấu phục hồi trong một giao dịch, nên chạy lại không nhân đôi bằng chứng. Ngoại lệ này dành cho thu hồi khẩn cấp. [Mã thu hồi](../../internal/agentmanagement/emergency_revocation.go) · [Kiểm thử bằng chứng và phục hồi](../../test/integration/emergency_revocation_test.go)

Khi mở lại phiên, Agent Management chặn chứng chỉ đã thu hồi. Gateway cập nhật danh sách thu hồi để kết thúc phiên liên quan và chặn tải gói. Lịch sử bản cài và chứng chỉ vẫn đọc được trong ngăn Máy. Ca duyệt thay thế ghi audit cùng giao dịch và hoàn tác nếu audit thất bại. [Kiểm thử thu hồi](../../test/integration/revocation_test.go) · [Kiểm thử duyệt thay thế](../../test/integration/enrollment_approval_test.go)

### 4.7. Proxy ngắt sau khi Gateway xác nhận bản ghi 3

![Agent xếp bản ghi 4–6 vào SQLite khi proxy bị ngắt. Sau khi nối lại qua CONNECT, Gateway trả mốc 3 và Agent gửi bù đến mốc 6.](01-proxy.svg)

Ca 11 dùng **một bản cài riêng** trong mạng `proxy-client`. [Lab Console](../../scripts/lab-console.sh) chỉ cho proxy tham gia cả mạng này và mạng có Agent Gateway. Bỏ `EDR_AGENT_SIM_PROXY_URL` thì đăng ký thất bại. Khi có cấu hình, [`dialHTTPConnect`](../../internal/agentsim/proxy.go) chờ proxy trả HTTP 200 cho `CONNECT agent-gateway:8443`. Sau đó Agent mới kiểm CA và tên Gateway khi bắt tay TLS. Đăng ký dùng TLS, mở phiên và tải gói dùng thêm chứng chỉ Agent.

1. Chạy `kt05` qua proxy. [`RunKT05`](../../internal/agentsim/kt05.go) lấy danh tính, xếp ba bản ghi vào SQLite rồi mới mở phiên. Gateway xác nhận đến 3. Kết quả là `acked=3 acked_seq=3`.
2. Dừng proxy rồi chạy `kt05` lần hai. Agent đã xếp 4–6 trước khi mở phiên thất bại. Lệnh báo lỗi, hàng đợi còn nguyên và Gateway vẫn giữ mốc 3.
3. Bật lại proxy và chạy [`session`](../../internal/agentsim/cli.go) với cùng tệp SQLite. Agent giữ Agent ID và `queue_epoch`. [`Flush`](../../internal/agentsim/session.go) gửi phần tồn 4–6. Kết quả `acked=3 acked_seq=6` nghĩa là lần này có ba bản ghi được xác nhận và mốc cộng dồn đã tới 6. Chạy `kt05` ở bước này sẽ tạo thêm ba bản ghi.

[Ca 11 trên Console](../../web/console/tests/phase1.spec.ts) kiểm nhật ký CONNECT, trạng thái **Online** và câu "Có thể lấy mã gỡ.". [`TestAgentThroughHTTPConnect`](../../test/integration/http_proxy_test.go) kiểm thêm mốc trong PostgreSQL, từ chối sai CA hoặc tên Gateway, lỗi khi proxy tắt dù có đường trực tiếp, và tải tiếp gói bị ngắt bằng Range. Cả hai ca dùng proxy lab.

### 4.8. Nâng cấp từ Phase 0 mà vẫn giữ bản cài

![Ca 12 giữ volume khi nâng cấp backend hai lượt. Agent cũ nhận Ack 6, Agent nâng cấp dùng lại danh tính và nhận Ack 9.](01-nang-cap.svg)

Đọc [`snapshot` và vòng lặp hai lượt](../../scripts/lab-upgrade.sh) trước [ca 12 trên trình duyệt](../../web/console/tests/phase1.spec.ts). Ca này có dữ liệu riêng, độc lập với ca proxy.

- **Trước nâng cấp**, Agent Phase 0 dùng một lượt token và gửi 1–3. Script ghi lại dấu kiểm tra dữ liệu nhóm, token, Agent, chứng chỉ và mốc nhận rồi dừng project, giữ volume.
- **Hai lần dựng backend Phase 1** đều phải giữ các giá trị trên. Script kiểm role migration sở hữu database và các đối tượng cũ, role cũ bị khoá đăng nhập. Lượt đầu tạo Administrator. Lượt hai phải đọc lại đúng tài khoản đó.
- **Nâng cấp Agent sau cùng** để tách hai phép thử. Binary cũ dùng chứng chỉ cũ gửi 4–6 tới backend mới, chưa xác nhận bí mật mã gỡ. Binary mới mở cùng SQLite, in `reused agent_id=…`, gửi 7–9 và xác nhận đã lưu bí mật. Token vẫn chỉ dùng một lượt. Trên Console, mở đúng Agent ID và kiểm **Lịch sử bản cài** cùng **Huỷ đăng ký và gỡ** (trước Đợt 4 của Phase 4 mục này tên là **Trạng thái mã gỡ**).

## 5. Chạy thử và đối chiếu

### 5.1. Chạy tay trên lab mới

Để chạy tay, cần `make`, Docker có Compose v2, trình duyệt và hai cổng trống 8443, 443. Chạy từ gốc repo trong cùng cửa sổ Bash. Lệnh dưới tạo project riêng để không dùng nhầm volume của lab đang làm việc. Nếu cổng đã có dịch vụ khác sử dụng, có thể chạy hai bài thử dùng cổng riêng ở mục 5.2. [Hướng dẫn lab](../../README.md)

```sh
export COMPOSE_PROJECT_NAME="edr-doc-phase1-$$"
make lab-up
scripts/compose.sh exec identity-access /app/edr-identity-access admin init --username admin
```

Nhập mật khẩu tối thiểu 12 ký tự khi lệnh hỏi. Chỉ khởi tạo lần đầu. Mở <https://localhost>, đăng nhập, tạo nhóm **Kế toán** và cấp một lượt token qua màn **Token đăng ký**. Chứng chỉ HTTPS của Console trong lab tự ký. Trong Bash, đọc token từ clipboard qua lời nhắc rồi truyền cho Agent. [Cấu hình mẫu](../../deploy/compose/.env.example)

```bash
read -rs -p 'Token đăng ký: ' EDR_AGENT_SIM_ENROLL_TOKEN
printf '\n'
export EDR_AGENT_SIM_ENROLL_TOKEN
scripts/compose.sh run --rm -e EDR_AGENT_SIM_ENROLL_TOKEN agent-sim enroll
unset EDR_AGENT_SIM_ENROLL_TOKEN
```

Lệnh in `enrolled agent_id=…`. Console hiện **Chờ phiên đầu tiên** trước khi mở phiên. Chạy lần lượt hai lệnh sau trên cùng volume. Dừng `session` bằng Ctrl+C trước khi chạy `kt05`. `session` giữ phiên để xem online rồi offline khi dừng tiến trình. `kt05` gửi ba bản ghi và kết thúc khi nhận ACK. Nếu dùng hàng đợi mới thì mốc là `acked_seq=3`. Nếu dùng lại hàng đợi đã đạt 3 thì lần tiếp theo bắt đầu ở 4 và kết thúc ở 6. [Lệnh Agent giả lập](../../internal/agentsim/cli.go) · [Kịch bản KT-05](../../internal/agentsim/kt05.go)

```sh
scripts/compose.sh run --rm agent-sim session
scripts/compose.sh run --rm agent-sim kt05
```

Khi học xong, kiểm tra `echo "$COMPOSE_PROJECT_NAME"` vẫn in tên project tạm. Trong cùng cửa sổ, chạy `make lab-down` để dừng và giữ volume hoặc `make lab-clean` để xoá cả dữ liệu thử. Sau đó chạy `unset COMPOSE_PROJECT_NAME`.

### 5.2. Bộ kiểm thử có thể chạy lại

Cần Go theo [go.mod](../../go.mod) cho kiểm thử Go, Node 24 và npm cho Console. Hai script lab tự cài Chromium qua Playwright và dọn project tạm khi kết thúc. Ca 05 đợi đủ 180 giây sau khi dừng đột ngột Agent Gateway để kiểm ngưỡng Offline. Bài nâng cấp dùng `git archive`, cần có commit Phase 0 `daa08ce` trong lịch sử Git cục bộ. Có thể chạy riêng 12 ca Q47 khi lab chính đang chiếm cổng 443 bằng hai cổng trống khác.

```sh
EDR_CONSOLE_LAB_PORT=24443 make lab-console
EDR_CONSOLE_UPGRADE_PORT=25443 make lab-upgrade
```

| Ca Q47 | Đọc ở mục | Dấu hiệu cần đối chiếu |
| --- | --- | --- |
| 01–03 | 4.1–4.2 | Đăng nhập, tạo nhóm và token, chọn đúng Máy đang chờ phiên đầu. |
| 04–06 | 4.3 | Mở phiên, ngắt hoặc mất Gateway, nối lại giữ Agent ID và lượt token. |
| 07–08 | 4.4 | Trước duyệt token mới còn nguyên. Sau duyệt có một Máy, hai bản cài. |
| 09–10 | 4.1 | Read-only nhận 403 khi tạo token. Phiên hết hạn nhận 401 khi tải nền. |
| 11 | 4.5 và 4.7 | Chỉ nối qua proxy, xác nhận lưu bí mật và gửi bù đến mốc 6. |
| 12 | 4.8 | Agent cũ và mới lần lượt nhận mốc 6 và 9 trên cùng danh tính. |

Trong [kịch bản Playwright](../../web/console/tests/phase1.spec.ts), ca 11 chạy trước ca 10 để kiểm phiên Agent vẫn hoạt động sau khi phiên Console hết hạn. Thu hồi khẩn cấp ở mục 4.6 có [kiểm thử tích hợp riêng](../../test/integration/emergency_revocation_test.go).

| Lệnh | Kiểm điều gì | Kết quả mong đợi |
| --- | --- | --- |
| `make proto` | Tên và tương thích protobuf, mã sinh, mẫu hợp đồng trong LLD và lab mTLS | Kiểm tên, số trường và các bản sao đều qua. |
| `make console-check` | Build Console, Vitest và Playwright với API mô phỏng | Kiểm phân quyền UI, biểu mẫu, lọc, thứ tự phản hồi, Escape, nhịp làm mới và hết phiên. |
| `make lab-console` | HTTPS thật trên image API Gateway, Agent giả lập và dịch vụ Compose | Kiểm kịch bản KT-05 trên gói Console phục vụ cục bộ. Dùng project Compose tạm và mặc định `127.0.0.1:443`. |
| `make lab-upgrade` | Dựng dữ liệu Phase 0 rồi nâng cấp hai lần | Giữ danh tính KT-05, chứng chỉ, nhóm, số lượt đã dùng và mốc nhận. Kiểm Admin đã khởi tạo qua lần nâng cấp tiếp theo. |
| `go test -race -count=1 -v ./test/integration -run '^TestAgentThroughHTTPConnect$'` | Hai đường trực tiếp và HTTP CONNECT qua TLS/mTLS, proxy dừng rồi chạy lại | Giữ danh tính và nhận ACK cho phần 4–6 sau mốc 3. Tải tiếp gói bằng Range, đối chiếu SHA-256. |
| `make test` | Go test với bộ phát hiện truy cập đồng thời và dịch vụ thật cho ca tích hợp | Quan sát cả đường thành công và ca lỗi trong các tệp ở mục 3.5. |
| `make check` | Toàn bộ CI, gồm cả `lab-smoke` | Smoke dựng lại lab, ghi dữ liệu thử và khởi động lại dịch vụ. Chỉ chạy khi đã chọn đúng project và cổng trống. |

**Kết quả nghiệm thu do [ticket 27](../../.scratch/phase-1-danh-tinh/issues/27-nghiem-thu-phase-1.md) ghi ngày 19/12/2026.** Máy Linux có Docker 29.10, Go theo `go.mod`, PostgreSQL 16.16 và Redpanda do testcontainers dựng, Chromium do Playwright cài. Tất cả lệnh dưới đây chạy trên cùng cây mã.

| Lệnh | Kết quả |
| --- | --- |
| `make proto`, `make lint`, `make secrets` | Đạt. Lint báo 0 lỗi. |
| `go test -race -count=1 ./...` | Đạt, gồm mọi ca tích hợp với PostgreSQL và Redpanda thật: hai Gateway, tranh lượt và duyệt đồng thời, lỗi kiểm toán, outbox, mTLS, quyền PostgreSQL. |
| `make console-check` | Vitest 7 ca, Playwright với API giả lập 22 ca. |
| `make lab-console` | 2 ca trên image đóng gói qua HTTPS: đăng nhập qua Gateway và kịch bản KT-05 gồm ca 1–11. |
| `make lab-upgrade` | Nâng cấp hai lượt từ dữ liệu Phase 0, chạy ca 12. |
| `make lab-smoke` | 77 mục đạt. |

Chưa kiểm: CI trên GitHub, chạy `scripts/admin-recover.sh` bằng sudo thật, và EDR Agent Windows. Từng tiêu chí và test chứng minh nằm trong phần Comments của [ticket 13–26](../../.scratch/phase-1-danh-tinh/issues/) và [tracker nghiệm thu](../../.scratch/phase-1-danh-tinh/issues/27-nghiem-thu-phase-1.md).

## 6. Phần nào chuyển sang phase sau?

- Việc 2.1 quyết định ACK sau khi dữ liệu telemetry được ghi bền. Trong Phase 1, ACK KT-05 chứng minh Gateway nhận lô hợp lệ và giữ mốc, Agent gửi bù theo mốc. Chưa có bằng chứng truy vấn đủ bản ghi trong kho phân tích.
- Việc 3.2 nhận cảnh báo có khóa ID lần phát sinh để tránh đếm trùng khi outbox gửi lại. Việc 3.5 bổ sung mô hình đọc, tìm, xuất, và quyền đọc hoặc xoá kiểm toán. Phase 1 đã ghi bằng chứng và kiểm quyền thêm bản ghi của runtime. [ADR 0005](../adr/0005-outbox-cho-canh-bao-quan-tri-va-dang-ky.md) · [ADR 0009](../adr/0009-tach-role-migration-va-runtime.md)
- Việc 4.3 xử lý khởi tạo lại bí mật mã gỡ sau khi Agent báo mất. Phân quyền tuỳ biến theo nhóm, MFA, LDAP và dashboard ở ngoài Phase 1.
- Compose thông thường có một Agent Gateway và Kafka nội bộ trong mạng `data` với client không xác thực. Bài thử hai Gateway kiểm đóng phiên, còn triển khai cần quyền Kafka theo dịch vụ. R9 vẫn chờ chọn giao thức và đo tải nhiều Máy qua một IP proxy. Chưa nghiệm thu bằng EDR Agent Windows hoặc chốt schema với đội Agent. [Spec Phase 1](../../.scratch/phase-1-danh-tinh/spec.md#out-of-scope) · [06.1 mục việc còn mở](../06-thiet-ke-chi-tiet/01-giao-tiep-agent-server.md)

## 7. Tự kiểm tra

1. Phiên Web Console và phiên Agent bắt đầu, gia hạn và hết theo những tín hiệu nào?
2. Tại sao API Gateway chuyển IP, định danh và phạm vi nhóm từ kết quả `Check`?
3. Giải thích chênh lệch giữa ID Máy, Install ID, Agent ID và ID phiên khi gặp một lần gửi lại Enroll, một lần nối lại và một lần cài lại.
4. Nếu mất phản hồi Enroll khi lượt cuối đã commit, lần gọi sau lấy lại được kết quả dưới những điều kiện nào?
5. Một quyết định duyệt cần khoá và kiểm lại dữ liệu nào? Nếu audit hỏng, token và Agent cũ còn ở trạng thái nào?
6. Giờ thấy cuối là 09:02:50, bản gộp đến lúc 09:03:10. Kể các điều kiện để quan sát được áp dụng.
7. Gateway A hỏi về phiên A rồi chuyển sang phiên B. Gateway dùng thông tin nào để một kết quả cũ chỉ tác động tới A?
8. Agent mất kết nối sau khi ghi bí mật SQLite nhưng chưa gửi xác nhận. Khi nối lại, Agent và server đã lưu những gì?
9. Khi audit ghi lỗi lúc thu hồi khẩn cấp, savepoint và bằng chứng dự phòng giữ giao dịch nhất quán như thế nào?
10. Tắt proxy sau ACK mốc 3 rồi bật lại. Số thứ tự đầu của phần gửi bù là bao nhiêu, và kết quả này chứng minh điều gì về dữ liệu đã ghi?
