# 06.11 – Đăng ký agent

**HLD cha** 04.3 v0.7, mục 2, 9.2, 9.7, 10.1, 10.2, 11.2, 11.3 và 12.3  
**Phía agent** 04.2 v0.11, mục 7.3 (kết nối ①) và 16  
**Liên quan** [06.1 · Giao tiếp agent ↔ server](01-giao-tiep-agent-server.md), mục "Một cổng cho đăng ký, phiên và tải gói" và "Lỗi và hành vi reconnect"  
**Trạng thái** Bản nháp đầu, viết cho ticket 04 của [Phase 0](../../.scratch/phase-0-lab/spec.md). Ticket 05 đã code Enroll theo bản nháp này cho lab Phase 0, trước khi Techlead review (04.3 mục 18); chỗ nào Techlead đổi thì code đổi theo. Chỗ dẫn 04.3 ghi số mục; mọi lựa chọn khác ghi "Đề xuất của người viết, chưa chốt" tại chỗ.  
**Thay đổi 09/12/2026** Ticket 05 code theo bản nháp; đề xuất của người viết, chưa chốt. (1) Hai khối protobuf vào repo tại `proto/edr/lab/enroll/v1/enroll.proto` và `proto/edr/internal/agentmanagement/v1/agent_management.proto`, giữ nguyên tên, số trường và enum; `make proto-sync` báo đỏ khi lệch. `buf.yaml` thêm ngoại lệ `SERVICE_SUFFIX` cho `proto/edr/lab/enroll`. Sửa theo: việc mở 9. Chưa sửa theo: không còn chỗ nào. (2) Lược đồ của mục "Dữ liệu PostgreSQL" vào migration `00002_dang_ky_agent.sql` của Agent Management, chép nguyên văn. Chưa sửa theo: không còn chỗ nào. (3) Lỗi khuôn dạng không thuộc CSR hay token (`install_id` không phải UUID, thiếu yêu cầu) chưa có `reason`; bản code trả `INVALID_ARGUMENT` không kèm `ErrorInfo`. Sửa theo: việc mở 14. Chưa sửa theo: bảng "Mã lỗi và hành vi của agent". (4) Agent Management phục vụ thêm `grpc.health.v1` trên cổng gRPC nội bộ; `/readyz` của Gateway gọi nó cho tới khi có danh sách thu hồi (ticket 08). Sửa theo: mục "Protobuf: Agent Gateway ↔ Agent Management". Sửa theo thêm: mục "Danh sách thu hồi ở Gateway". Chưa sửa theo: không còn chỗ nào. (5) Gateway chỉ đổi lỗi hạ tầng của Agent Management (`UNAVAILABLE`, `DEADLINE_EXCEEDED`, `INTERNAL`, `UNKNOWN`, `UNIMPLEMENTED`…, không kèm `reason`) thành `SERVER_UNAVAILABLE`; lỗi khác chuyển nguyên cho agent, như hợp đồng nội bộ ghi. Sửa theo: không cần sửa chữ, code theo đúng câu "Gateway chuyển nguyên status cho agent". Sửa theo thêm: dòng `SERVER_UNAVAILABLE` của bảng "Mã lỗi và hành vi của agent". Chưa sửa theo: không còn chỗ nào. (6) Lệnh con `ca issue-gateway-cert` cấp chứng chỉ Gateway, giữ nguyên chứng chỉ có sẵn nếu do CA hiện tại ký và còn hạn trên 30 ngày (`--force` để cấp lại). Sửa theo: việc mở 13. Sửa theo thêm: mục "CA nội bộ và hồ sơ chứng chỉ". Chưa sửa theo: không còn chỗ nào. (7) `CERT_REVOKED` và `ListRevokedCertificates` dời sang ticket 08 (thu hồi chứng chỉ) của Phase 0. Sửa theo: bảng "Phạm vi Phase 0 và việc 1.3", bảng "Ca kiểm thử xuyên qua interface". Chưa sửa theo: không còn chỗ nào. (8) Ticket 06 code `OpenSession`: Agent Management kiểm agent có chứng chỉ mang đúng `certificate_serial_hex`, chứng chỉ chưa thu hồi, agent ở `active` hoặc `lost`; sai thì `PERMISSION_DENIED` kèm `UNENROLLED` hoặc `CERT_REVOKED`. Phase 0 chưa lưu phiên: `session_id` sinh mới mỗi lần, chưa thay phiên cũ, chưa phát hiện máy nhân bản (việc 2.1). Gateway gọi sau `Hello`, trước `HelloResult`; lỗi hạ tầng thành `SessionClosed` `SERVER_UNAVAILABLE`. Sửa theo: không cần sửa, khớp khối "Protobuf: Agent Gateway ↔ Agent Management". Chưa sửa theo: không còn chỗ nào. (9) Code thu hồi chứng chỉ của việc 0.2 (điều kiện 4): lệnh con `edr-agent-management cert revoke --agent-id <id>` hoặc `--serial <hex>`; `ListRevokedCertificates` trả trang mặc định và tối đa 1000 dòng. Gateway giữ danh sách trong bộ nhớ và làm mới như mục "Danh sách thu hồi ở Gateway"; Enroll tra thu hồi trước mọi kiểm tra khuôn dạng (bước 3). Agent giả lập nhận `CERT_REVOKED` thì ghi vào tệp trạng thái và các lần chạy sau dừng ngay, không nối lại. Cách viết `serial_hex` nằm trong `agentmanagementcontract.SerialHex`, Agent Management và Gateway dùng chung (ADR 0003). Sửa theo: mục "Lưu trữ" (câu lệnh thu hồi theo `agent_id` hoặc số sê-ri, có `RETURNING`); mục "Danh sách thu hồi ở Gateway" (tên biến cấu hình, độ trễ thường và độ trễ của dòng commit muộn, tuổi tối đa của danh sách và cách xử lý khi không biết danh sách, ghi là chưa chốt). Chưa sửa theo: không còn chỗ nào. Việc mở 3 và 12 vẫn mở.

**Thay đổi 19/12/2026** Đã chốt cho triển khai backend và Agent giả lập Phase 1 (người dùng, 19/12/2026). Sửa theo: [bổ sung Phase 1 đã duyệt](../../.scratch/phase-1-danh-tinh/ban-nhap-06-11-dang-ky-agent.md) quy định lấy lại kết quả đăng ký, duyệt bản cài mới, nhóm Máy, token và bí mật mã gỡ của lab theo 04.3 v0.8. Chưa sửa theo: 04.2 và hợp đồng dùng chung qua cổng 8443. Các khối Protobuf trong tài liệu này mô tả hợp đồng lab đang chạy ở Phase 0. Đọc phần bổ sung cho thiết kế Phase 1, kể cả khi hành vi Phase 0 trong tài liệu này khác với bản bổ sung.

**Thay đổi 19/12/2026** — **Sửa theo:** cập nhật hợp đồng lab cho trả lại kết quả Enroll, kiểm GUID và giữ trường bí mật mã gỡ rỗng theo bản bổ sung 06.11 mục 3, 5–6 đã duyệt. **Chưa sửa theo:** hợp đồng cổng 8443 của đội Agent, duyệt bản cài thay thế và chuyển bí mật qua phiên.

**Thay đổi 19/12/2026** Theo [bổ sung 06.1 đã chốt](../../.scratch/phase-1-danh-tinh/ban-nhap-06-1-phien-agent.md). Sửa theo: hợp đồng `OpenSession` nội bộ và xác thực bản cài của ticket 19. Chưa sửa theo: lưu phiên hiện hành, cập nhật tình trạng Máy và chuyển bí mật mã gỡ qua phiên.

**Thay đổi 19/12/2026** Theo xác nhận của người dùng sau code review Phase 1. Sửa theo: (1) mục "Trình tự Enroll" bước 3: trần theo IP bằng một nửa giới hạn tổng, trừ trước giới hạn tổng; (2) đoạn xác thực bản cài khi mở phiên: tối đa một cảnh báo `agent.clone_suspected` mỗi Agent mỗi giờ. Chưa sửa theo: 04.3 mục 9.2 bước 3 và bảng giới hạn chỉ ghi 60 lượt mỗi phút theo IP.

**Thay đổi 20/12/2026** Ticket 01 của [Phase 2](../../.scratch/phase-2-su-kien/spec.md) code theo [ADR 0010](../adr/0010-agent-management-so-huu-moc-nhan.md) và 06.1 mục "Thay đổi hợp đồng Phase 2 chờ duyệt"; tên trường, giá trị enum và mã lỗi là **đề xuất của người viết, chưa chốt** (06.1 việc mở 15). Sửa theo: khối "Protobuf: Agent Gateway ↔ Agent Management" thêm `OpenSessionRequest.queue_epoch` và `last_seen_ack`, `OpenSessionResponse.received`, hai RPC `ReserveUplink`, `CommitUplink` cùng các message và enum `UplinkErrorReason`; chỉ thêm trường và giá trị. Chưa sửa theo: `DeclareGap`, `GetUplinkHolds` và giá trị `QUEUE_EPOCH_RETIRED` (ticket 03 và 13 của Phase 2); mục "Ca kiểm thử xuyên qua interface" chưa có ca giữ chỗ và xác nhận, các ca này nằm ở 06.1.

**Thay đổi 20/12/2026** Ticket 03 của [Phase 2](../../.scratch/phase-2-su-kien/spec.md) code đối chiếu mốc khi mở phiên và từ chối hàng đợi đã nghỉ theo 06.1 mục “Mở phiên và đối chiếu mốc”. Tên trường, giá trị enum và giới hạn là **đề xuất của người viết, chưa chốt** (06.1 việc mở 15). (1) Khối “Protobuf: Agent Gateway ↔ Agent Management” thêm `OPEN_SESSION_ERROR_REASON_QUEUE_EPOCH_RETIRED = 4`, trả kèm `PERMISSION_DENIED` sau khi rollback; Gateway đổi thành `SessionClosed` `QUEUE_EPOCH_RETIRED` theo quy tắc cùng tên. `OpenSession` trả `INVALID_ARGUMENT` khi `last_seen_ack` có luồng không nhận, luồng trùng hoặc số âm. (2) Khối “Protobuf: quản trị Agent” thêm `MachineInstallation.receive_gaps`, message `ReceiveGap` và enum `ReceiveGapKind` (import `uplink.proto` cho `Stream` và `GapReason`): `GetMachine` trả tối đa 50 khoảng mới nhất của mỗi bản cài, theo LLD 9.1 mục 5.1 (khoảng mất hiện trên chi tiết máy). Con số 50 là đề xuất. Sửa theo: hai khối Protobuf vừa nêu. Dòng này giải quyết phần `QUEUE_EPOCH_RETIRED` trong “Chưa sửa theo” của dòng 20/12/2026 trước. Chưa sửa theo: `DeclareGap` (ticket 15 của Phase 2), `GetUplinkHolds` (ticket 13); API Gateway và Console chưa hiện `receive_gaps` (ticket 10 của Phase 2, 06.23).

**Thay đổi 20/12/2026** Ticket 09 của [Phase 2](../../.scratch/phase-2-su-kien/spec.md) bổ sung `GetUplinkHolds` vào hợp đồng quản trị; chỉ danh tính API Gateway được lấy ảnh chụp phạm vi chặn cho lượt đọc kho. Sửa theo: khối “Protobuf: quản trị Agent”. Chưa sửa theo: công cụ lập và thu hẹp phạm vi (ticket 13).

**Thay đổi 20/12/2026** Ticket 10 của [Phase 2](../../.scratch/phase-2-su-kien/spec.md). Sửa theo: `MachineInstallation` thêm lần thấy cuối theo phiên và lần nhận sự kiện cuối theo lô đã commit. [06.11 mục 4](../../.scratch/phase-1-danh-tinh/ban-nhap-06-11-dang-ky-agent.md) ghi các trường JSON gồm cả khoảng thiếu, giải quyết phần API Gateway và Console của ticket 03. Chưa sửa theo: `DeclareGap` thuộc ticket 15.

**Thay đổi 20/12/2026** Ticket 11 của [Phase 2](../../.scratch/phase-2-su-kien/spec.md). Sửa theo: hợp đồng quản trị Agent thêm `GetReceiveGapCounts` cho API Gateway, lấy số khoảng thiếu theo nhóm hiện tại của bản cài. Chưa sửa theo: số hàng đợi đo qua `Status` ở mốc 2B (ticket 16).

**Thay đổi 20/12/2026** Ticket 15 của [Phase 2](../../.scratch/phase-2-su-kien/spec.md) code khai báo khoảng đã bỏ theo 06.1 mục “Khai báo khoảng đã bỏ”. Tên message, trường và cách trả kết quả là **đề xuất của người viết, chưa chốt** (06.1 việc mở 15). Sửa theo: khối “Protobuf: Agent Gateway ↔ Agent Management” thêm RPC `DeclareGap`, `DeclareGapRequest` (danh tính Gateway, phiên, `queue_epoch` của Hello, `GapNotice` chép nguyên) và `DeclareGapResponse` (mốc mới, hoặc `expected_seq` khi khai báo sai, 0 khi luồng đã hết số); lỗi phiên dùng chung `UplinkErrorReason`. Dòng này giải quyết phần `DeclareGap` trong “Chưa sửa theo” của các dòng 20/12/2026 cho ticket 01, 03 và 10. Chưa sửa theo: không còn chỗ nào trong tài liệu này.

**Thay đổi 20/12/2026** Ticket 13 của [Phase 2](../../.scratch/phase-2-su-kien/spec.md) thêm `UPLINK_ERROR_REASON_RECEIVE_HELD = 7` vào `UplinkErrorReason`: `ReserveUplink`, `CommitUplink` hoặc `DeclareGap` giao một khoảng chặn sau khôi phục PostgreSQL (06.1 Q50 bước 2), đã rollback; Gateway trả `RETRY_LATER`. Tên và giá trị là **đề xuất của người viết, chưa chốt**. Sửa theo: khối Protobuf `UplinkErrorReason`; `proto/` đổi cùng. Chưa sửa theo: không có.

**Thay đổi 20/12/2026** Lượt sửa cuối Phase 2, theo code review toàn nhánh (review tài liệu, trục E). (1) Đóng các phần “Chưa sửa theo” mà dòng sau đã làm nhưng chưa nói rõ: dòng ticket 09 thêm `GetUplinkHolds`, giải quyết phần `GetUplinkHolds` của dòng ticket 01 và ticket 03. Lệnh `receive-hold restore|reconcile` của ticket 13 ([06.1](01-giao-tiep-agent-server.md) mục Q50 và dòng ticket 13 ở đó) giải quyết phần “công cụ lập và thu hẹp phạm vi (ticket 13)” của dòng ticket 09. (2) Khối “Protobuf: quản trị Agent” thêm chú thích cho `GetReceiveGapCounts`, ca lỗi của `GetUplinkHolds` (trần `MaxUplinkHolds` = 1024 khoảng mỗi ảnh chụp, **đề xuất của người viết, chưa chốt**, [06.1 việc mở 17](01-giao-tiep-agent-server.md)) và chú thích cấp message. Sửa theo: khối “Protobuf: quản trị Agent”. Chưa sửa theo: `ReceiveGapCount.kind` vẫn là `uint32` thay vì `ReceiveGapKind`; đổi kiểu là đổi hợp đồng giữa Agent Management, API Gateway và khối proto, để lại.

**Thay đổi 22/12/2026** Theo [06.16 mục 10](16-detection-engine-va-luat.md): danh tính `detection-engine` được gọi đúng một RPC là `GetUplinkHolds`. Tên, số trường và lỗi giữ nguyên. Sửa theo: chú thích của RPC và của yêu cầu trong khối Protobuf quản trị. Chưa sửa theo: không có.

**Thay đổi 24/12/2026** Ticket 17 của Phase 3 (người dùng, 24/12/2026: giao các ticket còn lại của đợt 3 và duyệt trước thay đổi LLD đi kèm). (1) Đường quản trị trả IP kết nối của Máy: `GetMachineResponse.connection_ip` và RPC `GetConnectionIps` cho API Gateway. Thiết kế ở [06.1](01-giao-tiep-agent-server.md) mục "Protobuf: trạng thái kết nối Agent". Sửa theo: mục "Protobuf: quản trị Agent".

**Thay đổi 24/12/2026** Ticket 33 của [Phase 3](../../.scratch/phase-3-phat-hien/spec.md), theo [LLD 9.9 mục 8](09-09-tra-cuu-nang-cao.md) (Đ5, người dùng, 24/12/2026): danh tính `event-search` được gọi đúng một RPC là `GetUplinkHolds`, bằng chứng chỉ client riêng. Tên, số trường và lỗi giữ nguyên. Sửa theo: chú thích của RPC trong khối Protobuf quản trị. Chưa sửa theo: không có.

**Thay đổi 25/12/2026** Theo vòng hỏi Phase 4 (người dùng, 25/12/2026). (1) Chốt một phần cách tính mã gỡ và nhóm Máy. Sửa theo: việc mở 7, 8. Chưa sửa theo: lược đồ và hợp đồng, viết ở LLD Đợt 2 và Đợt 4 của Phase 4.

**Thay đổi 25/12/2026** Theo [LLD 9.3 mục 5.4](09-03-gui-xuong-agent.md#54-lấy-lệnh-và-huỷ-lệnh) đã duyệt (người dùng, 25/12/2026); chưa có mã. (1) Thu hồi chứng chỉ hoặc thay bản cài thì kết thúc luôn các lệnh chưa xong của bản cài đó. (2) `cert revoke` ghi kiểm toán cho từng lệnh bị huỷ. Sửa theo: mục "Dữ liệu PostgreSQL" (phần "Kết thúc lệnh khi thu hồi hoặc thay bản cài"). Chưa sửa theo: khối `agent_management.proto` và `agent_administration.proto`, đổi cùng mã ở ticket 03 và 04 của Phase 4.

**Thay đổi 25/12/2026** Theo [LLD 9.3 mục 20.2 và 22.4](09-03-gui-xuong-agent.md#202-khoá) đã duyệt (người dùng, 25/12/2026); chưa có mã. (1) Đăng ký, duyệt cài lại và tạo token tự kiểm nhóm đích còn dùng, vì khoá ngoại không chặn được nhóm đã xoá. Sửa theo: mục "Giao dịch đăng ký" bước 3, mục "Dữ liệu PostgreSQL" (phần "Kiểm nhóm đích khi đăng ký, duyệt và cấp token"). (2) Yêu cầu cài lại đang chờ duyệt không còn kẹt khi Máy chuyển nhóm; thêm mã `APPROVAL_GROUP_CHANGED`. Sửa theo: mục "Dữ liệu PostgreSQL" (phần "Yêu cầu chờ duyệt khi Máy chuyển nhóm"). (3) Lược đồ cây nhóm đã chốt. Sửa theo: việc mở 8. Dòng này giải quyết phần lược đồ nhóm trong "Chưa sửa theo" của dòng vòng hỏi Phase 4. Chưa sửa theo: khối `agent_management.proto` và `agent_administration.proto`, đổi cùng mã ở ticket 14, 16 và 18 của Phase 4; OpenAPI nháp; [bản bổ sung Phase 1](../../.scratch/phase-1-danh-tinh/ban-nhap-06-11-dang-ky-agent.md) mục 3 bước 5 còn ghi từ chối cũng so nhóm cũ, đọc phần mới ở đây thay cho câu đó.

**Thay đổi 26/12/2026** Ticket 21 (phần đăng ký) và 22 của Phase 4, đã có mã; không đổi quyết định nào đã duyệt. Hai điểm người viết chốt khi viết mã, chờ người dùng xem ở PR Đợt 2. (1) Nhóm của token được khoá ngay sau dòng token rồi mới đọc giờ, nên token của nhóm đã xoá luôn là `TOKEN_INVALID`, kể cả khi token cũng hết hạn hay hết lượt. Sửa theo: mục "Giao dịch đăng ký" bước 3. (2) Duyệt khi Máy vừa chuyển nhóm mà token cũng không dùng được thì báo thẳng lỗi token và đóng yêu cầu, vì xem lại nhóm rồi vẫn không duyệt được. Sửa theo: mục "Dữ liệu PostgreSQL" (phần "Yêu cầu chờ duyệt khi Máy chuyển nhóm"). Dòng này giải quyết "chưa có mã" và phần OpenAPI nháp của dòng 25/12/2026 ở trên. Chưa sửa theo: [bản bổ sung Phase 1](../../.scratch/phase-1-danh-tinh/ban-nhap-06-11-dang-ky-agent.md) mục 3 bước 5, như dòng đó đã nêu.

**Thay đổi 26/12/2026** Theo [LLD 9.7](09-07-vong-doi-agent.md) đã duyệt (người dùng, 26/12/2026). (1) Việc mở 7 đóng: khuôn mã gỡ. (2) Danh sách thu hồi có `agent_ended` để Gateway phân biệt bản cài đã kết thúc với chứng chỉ bị thu hồi khẩn cấp; `OpenSession` thêm `NOT_RECOGNIZED`. Sửa theo: việc mở 7, hai khối Protobuf, mục "Danh sách thu hồi ở Gateway", "Mã lỗi và hành vi của agent". (3) Huỷ đăng ký và gỡ cũng kết thúc lệnh của bản cài. Sửa theo: mục "Kết thúc lệnh khi thu hồi hoặc thay bản cài". Chưa sửa theo: không có.

**Thay đổi 27/12/2026** **Đã chốt** (người dùng, 27/12/2026), theo [LLD 9.3](09-03-gui-xuong-agent.md), giữ nguyên như mã đang chạy: hai điểm của dòng ticket 21 và 22 của Phase 4 ở trên, về token của nhóm đã xoá và về lỗi token khi Máy cũng vừa chuyển nhóm. Dòng này giải quyết phần "chờ người dùng xem ở PR Đợt 2" của dòng đó. Sửa theo: tài liệu này. Chưa sửa theo: không có thêm; bản bổ sung Phase 1 vẫn như dòng đó đã nêu.

**Thay đổi 30/12/2026** Ticket 10 của Phase 6, theo [06.21 mục 12.2 và 12.3](21-nang-cap-agent.md#122-gateway-với-agent-management-agent_managementproto) (tự duyệt, 30/12/2026). (1) `OpenSession` nhận `upgrade` và `reads_upgrade`, trả `accepts_upgrade_report`. (2) `Machine` có `upgrade`, `ListMachines` lọc được theo `upgrade_state`. Sửa theo: hai khối Protobuf. Chưa sửa theo: không.

**Thay đổi 30/12/2026** Ticket 16 của Phase 6, theo [06.20 mục 25.2](20-update-service.md#252-nội-bộ-agent-management) (tự duyệt, 30/12/2026); không đổi quyết định nào. (1) `OpenSessionResponse` có `accepts_content_load = 7`. (2) `Machine` có `content = 13` kiểu `MachineContent`, `ListMachinesRequest` có `content_state = 11`. Sửa theo: hai khối Protobuf. Các RPC phát hành bộ nhận diện ở tệp `agent_content.proto` riêng, khối của chúng nằm ở 06.20 mục 25.2. Chưa sửa theo: không.

**Thay đổi 30/12/2026** Ticket 20 của Phase 6, theo [LLD 9.4 mục 21.2](09-04-ket-qua-bao-ve-tai-may.md#212-nội-bộ-agent-management) (tự duyệt, 30/12/2026). `Machine` có `protection`, `ListMachines` lọc được theo `protection_state`. Sửa theo: khối "Protobuf: quản trị Agent". Chưa sửa theo: không.

**Thay đổi 02/01/2027** Theo [LLD 9.14](09-14-dashboard-va-so-lieu-theo-ngay.md) đã duyệt (tự duyệt, 02/01/2027). Nêu phần ticket 26 sẽ thêm vào hợp đồng quản trị. Sửa theo: đoạn trước khối "Protobuf: quản trị Agent". Chưa sửa theo: chính khối đó, ticket 26 sửa cùng tệp `.proto` vì `make proto-sync` so hai bên.

## Phạm vi và quyết định

Agent đăng ký **một lần** khi cài để nhận `agent_id` và chứng chỉ dùng cho mọi kết nối sau (04.3 mục 9.2). Tài liệu này đặc tả:

- hợp đồng protobuf của `Enroll` giữa agent và Agent Gateway;
- hợp đồng nội bộ giữa Agent Gateway và Agent Management: chuyển `Enroll`, lấy danh sách chứng chỉ đã thu hồi, mở phiên;
- dữ liệu PostgreSQL của Agent Management cho token, agent và chứng chỉ;
- hồ sơ chứng chỉ do CA nội bộ cấp và cách giữ khoá CA;
- mã lỗi và hành vi của agent với từng mã;
- phần nào làm ở Phase 0, phần nào làm ở việc 1.3 của kế hoạch.

Ngoài phạm vi: tạo token trên console và API (LLD của Admin console), nhóm máy dạng cây, huỷ đăng ký và mã gỡ (LLD luồng 9.7), thư viện kiểm toán chung (9.8, kế hoạch việc mở 1), cảnh báo "đăng ký mới" lên topic `alert` (kế hoạch việc mở 3).

Ranh giới container theo 04.3 mục 9.2 và 11.2, giữ nguyên:

| Việc | Agent Gateway | Agent Management |
| --- | --- | --- |
| Kết thúc TLS, nhận `Enroll` từ kết nối chưa có chứng chỉ | ✔ | |
| Giới hạn số lần theo IP, kiểm khuôn dạng | ✔ | |
| Chặn `Enroll` từ kết nối mang chứng chỉ đã thu hồi | ✔ | |
| Kiểm token, trừ lượt, tạo agent | | ✔ |
| Giữ khoá CA, ký chứng chỉ | | ✔ |
| Giữ danh sách thu hồi (nguồn sự thật) | Bản sao trong bộ nhớ | ✔ |

## Hợp đồng đăng ký

| Dữ liệu | Nguồn sự thật và quy tắc |
| --- | --- |
| Token đăng ký | 32 byte ngẫu nhiên, có nhóm đích, hạn, số lượt tối đa; server chỉ lưu hash (04.3 mục 9.2 bước 0). Không ghi token vào log (9.2, quy tắc). Đề xuất của người viết, chưa chốt: hash là SHA-256; token hiển thị cho Admin dạng `edrenr_` + base64url không đệm, tiền tố để công cụ quét bí mật (gitleaks) nhận ra token bị lộ trong mã hay log. |
| `install_id` | UUID agent sinh một lần lúc cài, giữ qua các lần thử lại. Gọi lại cùng `install_id` trả lại đúng kết quả cũ, không trừ thêm lượt, không tạo agent thứ hai (04.3 mục 10.2). Đề xuất của người viết, chưa chốt: chỉ áp khi agent của `install_id` chưa ở trạng thái kết thúc và cùng khoá công khai (việc mở 1). |
| Khoá riêng agent | ECDSA P-384, sinh tại máy, không rời máy (9.2 bước 1). Agent gửi CSR chứa khoá công khai, ký bằng khoá riêng. |
| `agent_id` | UUID do Agent Management sinh, ghi vào chứng chỉ ở dạng URI `urn:edr:agent:<uuid>` (9.2 bước 4). Mọi thông tin agent tự khai trong CSR (Subject, SAN) bị bỏ qua. Đăng ký lại sau huỷ, gỡ thì có `agent_id` mới (9.7). |
| Nhóm | Lấy từ token (9.2 bước 4). Agent không chọn nhóm. |
| Chứng chỉ agent | Do CA nội bộ ký, hạn 10 năm, M1 không gia hạn (9.7). Đề xuất của người viết, chưa chốt: số sê-ri 128 bit ngẫu nhiên. |
| Kết quả `Enroll` (`EnrollResponse`) | Đề xuất của người viết, chưa chốt: lưu bản tuần tự hoá protobuf cùng bản ghi agent, bỏ riêng bí mật mã gỡ ra cột mã hoá, để trả lại nguyên văn khi gọi lại (việc 1.3). |

### Protobuf: agent ↔ Agent Gateway

Đặt trong buf module của repo, package có chữ `lab` như 06.1 vì schema chung với agent do Techlead giữ (04.3 mục 12.3; kế hoạch việc mở 10). `Enroll` là RPC unary trên **cùng cổng** với `AgentSession/Connect` (06.1).

```proto
// Hợp đồng lab cho đăng ký agent: agent (hoặc agent giả lập) gọi Enroll trên
// cổng agent của Agent Gateway, qua TLS chỉ xác thực server.
//
// Nguồn: LLD 06.11 (docs/06-thiet-ke-chi-tiet/11-dang-ky-agent.md), mục
// "Protobuf: agent ↔ Agent Gateway". Tên, số trường và giá trị enum giữ đúng
// 06.11; đổi ở đây thì đổi ở 06.11 cùng lúc ("make proto-sync" báo đỏ khi lệch).
// Package có chữ "lab" vì schema chung với agent do Techlead giữ (ADR 0003).
//
// Ngoại lệ lint so với quy tắc STANDARD của buf (buf.yaml; 06.11 việc mở 9):
// service AgentEnrollment không có hậu tố "Service".
syntax = "proto3";

package edr.lab.enroll.v1;

// Thông tin máy và agent, do agent tự khai lúc đăng ký. Server chỉ dùng để
// hiển thị và để nhận ra máy cài lại; không dùng để quyết định quyền, vì
// agent khai gì cũng được.
message HostInfo {
  // GUID máy Windows (HKLM\SOFTWARE\Microsoft\Cryptography\MachineGuid).
  // Dùng để nhận ra máy cài lại và đánh dấu agent cũ "đã thay thế" (04.3
  // mục 9.2 bước 4). Thiếu thì máy cài lại hiện thành hai máy trên console.
  string machine_guid = 1;
  // Tên máy lúc đăng ký, để Admin nhận ra máy trên console. Có thể trùng
  // giữa các máy nên không phải định danh.
  string hostname = 2;
  // Tên và phiên bản hệ điều hành, ví dụ "Windows 10 Pro 22H2 19045.4170".
  // Để hiển thị và lọc máy theo hệ điều hành.
  string os_version = 3;
  // Phiên bản EDR Agent đang cài, dạng semver "1.0.0". Thiếu thì console
  // không biết máy nào cần nâng cấp cho tới khi agent gửi Hello.
  string agent_version = 4;
}

// Yêu cầu đăng ký, agent gửi một lần lúc cài (và gửi lại nguyên văn khi
// chưa nhận được kết quả).
message EnrollRequest {
  // Token đăng ký nguyên văn ("edrenr_…") Admin đưa vào bộ cài. Server chỉ
  // so hash. Thiếu hoặc sai thì không đăng ký được (TOKEN_INVALID).
  string token = 1;
  // CSR PKCS#10 dạng DER, khoá ECDSA P-384, ký bằng khoá riêng của agent.
  // Chữ ký chứng minh agent giữ khoá riêng; sai thì INVALID_CSR.
  bytes csr_der = 2;
  // UUID agent sinh một lần lúc cài. Khoá chống trùng khi gọi lại: thiếu
  // thì một lần gửi lại do mất mạng sẽ tạo agent thứ hai và mất thêm lượt.
  string install_id = 3;
  // Thông tin máy để hiển thị và nhận ra máy cài lại.
  HostInfo host = 4;
}

// Kết quả đăng ký; 04.3 mục 9.2 gọi là EnrollResult.
message EnrollResponse {
  // UUID của agent, trùng với URI trong chứng chỉ. Agent ghi vào log và
  // giao diện để Admin đối chiếu với console.
  string agent_id = 1;
  // Chứng chỉ agent dạng DER. Agent dùng cùng khoá riêng để mở mTLS; thiếu
  // thì agent không mở được phiên nào.
  bytes certificate_der = 2;
  // Chuỗi CA dạng DER, từ CA trung gian (nếu có) tới CA gốc. Agent đã có CA
  // gốc trong bộ cài; trường này để đổi CA về sau mà không cài lại.
  repeated bytes ca_chain_der = 3;
  // Giữ số trường để Agent cũ đọc được. Server luôn để trống theo ADR 0006;
  // bí mật mã gỡ chỉ được chuyển sau khi xác thực qua mTLS.
  bytes uninstall_secret = 4;
  // Danh sách địa chỉ gateway để agent thử lần lượt (04.3 mục 10.1).
  // Rỗng: agent dùng địa chỉ trong bộ cài.
  repeated string gateway_addresses = 5;
}

// Lý do lỗi của Enroll. Server trả lỗi bằng gRPC status kèm
// google.rpc.ErrorInfo{reason, domain: "enroll.edr"} theo Google AIP-193;
// reason là tên giá trị bỏ tiền tố ENROLL_ERROR_REASON_ (ví dụ
// "TOKEN_INVALID", đúng tên ở 04.3 mục 9.2). Agent rẽ nhánh theo reason,
// không theo thông điệp chữ, vì thông điệp có thể đổi giữa các bản.
enum EnrollErrorReason {
  // Giá trị mặc định của proto3, không bao giờ được gửi.
  ENROLL_ERROR_REASON_UNSPECIFIED = 0;
  // Không có token nào khớp hash, hoặc token đã bị Admin thu hồi.
  ENROLL_ERROR_REASON_TOKEN_INVALID = 1;
  // Token quá hạn.
  ENROLL_ERROR_REASON_TOKEN_EXPIRED = 2;
  // Token đã dùng hết lượt.
  ENROLL_ERROR_REASON_TOKEN_EXHAUSTED = 3;
  // CSR không đọc được, chữ ký sai, hoặc khoá không phải ECDSA P-384.
  ENROLL_ERROR_REASON_INVALID_CSR = 4;
  // Kết nối mang chứng chỉ agent đã thu hồi.
  ENROLL_ERROR_REASON_CERT_REVOKED = 5;
  // Vượt giới hạn số lần theo IP.
  ENROLL_ERROR_REASON_RATE_LIMITED = 6;
  // Agent Management không trả lời hoặc lỗi tạm thời. Cùng nghĩa với
  // SERVER_UNAVAILABLE của 06.1 (04.3 mục 10.2 ghi "06.1 cần thêm mã lỗi này").
  ENROLL_ERROR_REASON_SERVER_UNAVAILABLE = 7;
  // install_id đang thuộc một agent chưa kết thúc nhưng với khoá công khai
  // khác (việc mở 1).
  ENROLL_ERROR_REASON_INSTALL_ID_CONFLICT = 8;
  // Bản cài đụng GUID của Agent hiện hành, đợi theo RetryInfo.
  ENROLL_ERROR_REASON_APPROVAL_PENDING = 9;
  // Administrator đã từ chối đúng hồ sơ của lần cài.
  ENROLL_ERROR_REASON_APPROVAL_REJECTED = 10;
  // Hạn của hồ sơ đã qua. Agent báo cần lần đăng ký mới.
  ENROLL_ERROR_REASON_APPROVAL_EXPIRED = 11;
  // Agent mà hồ sơ định thay không còn hiện hành.
  ENROLL_ERROR_REASON_APPROVAL_STALE = 12;
  // Agent của kết quả cũ đã kết thúc vòng đời.
  ENROLL_ERROR_REASON_ENROLLMENT_AGENT_TERMINATED = 13;
  // Chứng chỉ cũ đã hết hạn, không còn dùng được cho mTLS.
  ENROLL_ERROR_REASON_ENROLLMENT_CERT_EXPIRED = 14;
  // Lần cài mới không gửi định danh Máy.
  ENROLL_ERROR_REASON_MACHINE_GUID_REQUIRED = 15;
  // Hồ sơ cũ trùng GUID phải được xác minh trước khi đăng ký.
  ENROLL_ERROR_REASON_MACHINE_IDENTITY_REVIEW_REQUIRED = 16;
}

// Đăng ký agent. Gọi được từ kết nối TLS chưa có chứng chỉ agent (06.1).
service AgentEnrollment {
  // Đăng ký một agent. Lỗi theo bảng "Mã lỗi và hành vi của agent".
  rpc Enroll(EnrollRequest) returns (EnrollResponse);
}
```

Không nén `EnrollRequest`, `EnrollResponse` (04.3 mục 9.2, quy tắc).

Đề xuất của người viết, chưa chốt: tên theo quy tắc STANDARD của `buf lint`, trừ tên service không có hậu tố `Service` (`AgentEnrollment`, như `AgentSession` của 06.1), vì đường dẫn RPC đã có trong spec Phase 0 và tài liệu phía agent; khi đưa proto này vào repo (ticket 05), `buf.yaml` thêm ngoại lệ `SERVICE_SUFFIX` cho thư mục `proto/edr/lab/enroll`, như ngoại lệ đã có cho `proto/edr/lab/uplink` (việc mở 9).

### Protobuf: Agent Gateway ↔ Agent Management

Hợp đồng giữa hai service backend, không phát cho đội agent. Có `buf lint` và `buf breaking` vì ở bản 1.0 hai service có thể chạy lệch phiên bản (04.3 mục 10). Tên theo quy tắc STANDARD của `buf lint`, không ngoại lệ. Đề xuất của người viết, chưa chốt: cả hợp đồng dưới đây.

```proto
// Hợp đồng nội bộ giữa Agent Gateway và Agent Management. Không phát cho đội
// agent; có lint và "buf breaking" vì ở bản 1.0 hai service có thể chạy lệch
// phiên bản.
//
// Nguồn: LLD 06.11, mục "Protobuf: Agent Gateway ↔ Agent Management". Đổi ở
// đây thì đổi ở 06.11 cùng lúc ("make proto-sync" báo đỏ khi lệch).
syntax = "proto3";

package edr.internal.agentmanagement.v1;

import "edr/lab/enroll/v1/enroll.proto";
import "edr/lab/uplink/v1/uplink.proto";
import "edr/internal/agentmanagement/v1/agent_presence.proto";
import "edr/internal/agentmanagement/v1/agent_downlink.proto";

// Yêu cầu Enroll Gateway chuyển cho Agent Management. Bọc yêu cầu của agent
// để thêm thông tin chỉ Gateway biết.
message EnrollRequest {
  // Yêu cầu nguyên văn của agent; Gateway không sửa, để Agent Management
  // kiểm đúng thứ agent đã gửi.
  edr.lab.enroll.v1.EnrollRequest request = 1;
  // IP của agent mà Gateway thấy (IP thật qua PROXY protocol khi có bộ
  // chia tải). Ghi kiểm toán; không dùng để quyết định quyền. Thiếu thì
  // kiểm toán không truy được đăng ký lạ đến từ đâu.
  string peer_ip = 2;
  // ID nội bộ do ClassifyEnrollment trả. Có ID thì Enroll chỉ xử lý hồ sơ
  // đã phân loại, kể cả khi trạng thái đổi trước lúc đọc lại.
  string pending_request_id = 3;
}

// Kết quả Agent Management trả cho Gateway.
message EnrollResponse {
  // Kết quả Gateway trả nguyên văn cho agent.
  edr.lab.enroll.v1.EnrollResponse response = 1;
}

// Agent Gateway gửi yêu cầu nguyên văn để tra lượt hỏi chờ duyệt.
message ClassifyEnrollmentRequest {
  // CSR, install_id và token được Agent Management kiểm với hồ sơ đã lưu.
  edr.lab.enroll.v1.EnrollRequest request = 1;
}

// Kết quả chỉ dùng cho hạn mức. Enroll kiểm lại trong giao dịch của hồ sơ.
message ClassifyEnrollmentResponse {
  // ID hồ sơ chờ còn hạn khớp đúng ba dữ kiện. Rỗng thì tính lượt theo IP.
  string pending_request_id = 1;
}

// Yêu cầu lấy các chứng chỉ bị thu hồi kể từ một mốc.
message ListRevokedCertificatesRequest {
  // Trả các chứng chỉ có revocation_seq > after_seq. 0 = nạp lại toàn bộ.
  // Gateway giữ mốc này để mỗi lần chỉ lấy phần mới.
  int64 after_seq = 1;
  // Số dòng tối đa mỗi trang; 0 = mặc định của server (1000). Giới hạn để
  // một lần nạp toàn bộ không thành một tin nhắn quá lớn.
  int32 page_size = 2;
}

// Một chứng chỉ đã thu hồi.
message RevokedCertificate {
  // Số sê-ri, hex thường không có số 0 đầu (dạng của big.Int.Text(16)).
  // Gateway so với số sê-ri của chứng chỉ kết nối; sai dạng thì so trượt
  // và chứng chỉ đã thu hồi vẫn vào được.
  string serial_hex = 1;
  // Thứ tự thu hồi, tăng dần trên toàn hệ thống; Gateway dùng làm mốc.
  int64 revocation_seq = 2;
  // Bản cài đã kết thúc (huỷ đăng ký, gỡ, bị thay): Gateway đóng phiên UNENROLLED thay cho CERT_REVOKED. Tính lúc đọc.
  bool agent_ended = 3;
}

// Một trang danh sách thu hồi.
message ListRevokedCertificatesResponse {
  // Các chứng chỉ trong trang, tăng dần theo revocation_seq.
  repeated RevokedCertificate certificates = 1;
  // revocation_seq lớn nhất trong trang này; gọi tiếp với after_seq = giá trị này.
  int64 last_seq = 2;
  // true nếu còn dòng chưa trả; Gateway gọi tiếp tới khi false.
  bool has_more = 3;
}

// Yêu cầu mở phiên, Gateway gửi khi agent có chứng chỉ gửi Hello.
message OpenSessionRequest {
  // agent_id lấy từ URI trong chứng chỉ đã xác thực, không từ nội dung agent
  // gửi lên, để agent không mạo danh được agent khác.
  string agent_id = 1;
  // Số sê-ri chứng chỉ của kết nối (hex, như RevokedCertificate.serial_hex).
  // Agent Management kiểm lại thu hồi, phòng Gateway chưa nạp kịp danh sách.
  string certificate_serial_hex = 2;
  // ID của tiến trình Gateway giữ phiên, đổi khi khởi động lại để phân
  // biệt các stream do hai tiến trình giữ (06.1).
  string gateway_instance_id = 3;
  // UUID bản cài từ Hello, đối chiếu với hồ sơ cấp phát.
  string install_id = 4;
  // GUID Máy từ Hello. Chỉ hồ sơ cũ được migration đánh dấu thiếu GUID
  // mới được miễn phép so GUID (06.1 và 06.11).
  string machine_guid = 5;
  // Phiên bản Agent từ Hello, dùng để hiển thị sau xác thực.
  string agent_version = 6;
  // Khả năng nhận bí mật mã gỡ mà Agent khai trên chính stream này.
  bool supports_uninstall_secret = 7;
  // Giờ UTC tính bằng mili giây khi Gateway nhận Hello hợp lệ.
  int64 hello_observed_at_unix_ms = 8;
  // queue_epoch của Hello: 16 byte Agent sinh khi tạo hàng đợi gửi (06.1).
  // Bắt buộc từ Phase 2: Agent Management đối chiếu với epoch đã lưu trong
  // cùng giao dịch mở phiên rồi mới trả mốc. Gateway cũ không gửi trường
  // này nhận INVALID_ARGUMENT, nên không mở được phiên sau nâng cấp (ADR 0010).
  bytes queue_epoch = 9;
  // Mốc từng luồng Agent báo trong Hello.last_seen_ack, chép nguyên văn.
  // Đầu vào của bảng đối chiếu mốc (06.1 "Mở phiên và đối chiếu mốc").
  repeated edr.lab.uplink.v1.Cursor last_seen_ack = 10;
  repeated edr.lab.uplink.v1.CommandKind supported_commands = 11; // Chép từ Hello; Agent Management bỏ trùng, cắt còn 32 rồi ghi đè khả năng đã lưu.
  // Tình trạng từng mục policy trong Hello, chép nguyên. Agent Management làm sạch rồi ghi đè (LLD 9.3 mục 21).
  repeated edr.lab.uplink.v1.PolicySectionStatus policy_sections = 12;
  // Chép từ Hello. Vắng là Gateway bản cũ: Agent Management giữ giá trị đang lưu. Có mặt và bằng 0 là Agent không biết kiểm
  // mã gỡ: ghi đè, để không cấp mã mà nó không hiểu (LLD 9.7 mục 8.2).
  optional uint32 uninstall_code_version = 13;
  edr.lab.uplink.v1.UpgradeStatus upgrade = 14; // Chép từ Hello.upgrade; vắng khi Agent không khai.
  // Gateway luôn đặt true: nó có chép Hello.upgrade, nên vắng upgrade nghĩa là Agent không khai. Gateway bản cũ để false
  // (06.21 mục 7.3).
  bool reads_upgrade = 15;
}

// Kết quả mở phiên.
message OpenSessionResponse {
  // ID phiên; phiên mới làm ID cũ mất hiệu lực (06.1).
  string session_id = 1;
  // Nhóm hiện tại của agent; Gateway gắn vào envelope (06.4). Thiếu thì
  // sự kiện không lọc được theo nhóm.
  string group_id = 2;
  // Mốc của cả năm luồng sau đối chiếu, theo thứ tự enum Stream. Agent
  // Management quyết định trong cùng giao dịch mở phiên (ADR 0010); Gateway
  // chép nguyên vào HelloResult.received.
  repeated edr.lab.uplink.v1.Cursor received = 3;
  bool commands_waiting = 4; // Có lệnh gửi được; Gateway gọi FetchCommands sau khi gửi HelloResult và bí mật mã gỡ nếu có.
  bool policy_waiting = 5; // Có policy cần gửi; Gateway gọi FetchPolicy sau khi gửi HelloResult và bí mật mã gỡ nếu có.
  bool accepts_upgrade_report = 6; // Gateway chép vào HelloResult. Bản cũ không có trường này nên Agent không nâng cấp.
  bool accepts_content_load = 7; // Gateway chép vào HelloResult. Bản cũ không có trường này nên Agent không đổi bộ nhận diện.
}

// Lý do lỗi của OpenSession, trong google.rpc.ErrorInfo{reason, domain:
// "agentmanagement.edr"}. Gateway đổi sang SessionClosed cùng tên của 06.1.
enum OpenSessionErrorReason {
  // Giá trị mặc định của proto3, không bao giờ được gửi.
  OPEN_SESSION_ERROR_REASON_UNSPECIFIED = 0;
  // Chứng chỉ của kết nối đã bị thu hồi.
  OPEN_SESSION_ERROR_REASON_CERT_REVOKED = 1;
  // Agent đã ở trạng thái kết thúc (huỷ đăng ký, gỡ, bị thay thế) mà chứng
  // chỉ chưa kịp vào danh sách thu hồi.
  OPEN_SESSION_ERROR_REASON_UNENROLLED = 2;
  // Chứng chỉ còn hiệu lực nhưng thông tin bản cài khác hồ sơ đã cấp.
  OPEN_SESSION_ERROR_REASON_DUPLICATE_SESSION = 3;
  // queue_epoch của Hello là hàng đợi đã nghỉ (06.1 "Mở phiên và đối chiếu
  // mốc"). Agent Management rollback: phiên đang mở, mốc, chỗ giữ và khoảng
  // mất giữ nguyên. Gateway đóng phiên QUEUE_EPOCH_RETIRED.
  OPEN_SESSION_ERROR_REASON_QUEUE_EPOCH_RETIRED = 4;
  // Server không có hồ sơ của Agent hoặc chứng chỉ, hoặc chứng chỉ ngoài thời hạn theo giờ server. Không phải bằng chứng
  // bản cài đã kết thúc, nên Gateway đóng phiên SERVER_UNAVAILABLE và hẹn 5 phút: Agent giữ danh tính (LLD 9.7 Đ10).
  OPEN_SESSION_ERROR_REASON_NOT_RECOGNIZED = 5;
}

// Gateway xin dữ liệu bí mật cho một stream mTLS đã được chấp nhận.
message GetUninstallSecretRequest {
  string gateway_instance_id = 1; // So với tiến trình sở hữu phiên.
  SessionRef session = 2; // Cặp lấy từ ngữ cảnh stream, không lấy từ frame Agent.
}

// Chỉ dùng nội bộ qua mTLS, hạn chế quyền gọi và ghi nhận kiểm toán cấp phát.
message GetUninstallSecretResponse {
  edr.lab.uplink.v1.UninstallSecretSession session = 1; // Trạng thái và phiên bản đã lưu.
  bytes secret = 2; // 32 byte chỉ với PENDING và sau khi ghi kiểm toán thành công.
}

// Gateway chuyển báo cáo nhận trên đúng stream mTLS đã mở.
message ReportUninstallSecretRequest {
  string gateway_instance_id = 1; // So với tiến trình sở hữu phiên.
  SessionRef session = 2; // Cặp đã xác thực của stream nhận báo cáo.
  edr.lab.uplink.v1.UninstallSecretReport report = 3; // Phiên bản và kết quả Agent khai.
}

// OK chỉ khi cập nhật đã commit hoặc báo cáo đúng đã được ghi trước đó.
message ReportUninstallSecretResponse {}

// Gateway xin giữ chỗ cho một lô đã qua kiểm khuôn dạng (06.1 "Trình tự
// ghi lô" bước 2). Agent, phiên và epoch lấy từ stream mTLS, không từ lô.
message ReserveUplinkRequest {
  // ID tiến trình Gateway; phải là chủ của phiên.
  string gateway_instance_id = 1;
  // Cặp Agent và phiên của stream đang nhận lô.
  SessionRef session = 2;
  // queue_epoch của Hello mở phiên này.
  bytes queue_epoch = 3;
  // Luồng của lô.
  edr.lab.uplink.v1.Stream stream = 4;
  // Số của phần tử đầu tiên trong lô, ≥ 1.
  int64 first_seq = 5;
  // Fingerprint 32 byte từng phần tử theo thứ tự; phần tử i mang số
  // first_seq + i. Số phần tử là count của lô.
  repeated bytes fingerprints = 6;
}

// Một khoảng số liên tiếp có cùng nhóm, tên Máy và giờ nhận lần đầu. Gateway
// ghi mỗi khoảng thành một envelope riêng (06.4 mục 2).
message UplinkRun {
  // Số đầu của khoảng.
  int64 first_seq = 1;
  // Số cuối của khoảng, tính cả số này.
  int64 last_seq = 2;
  // Nhóm của Agent lúc giữ chỗ lần đầu, quyết định ai được đọc sự kiện.
  string group_id = 3;
  // Tên Máy lúc giữ chỗ lần đầu đã cắt khoảng trắng; chuỗi rỗng là
  // "Chưa biết" (Q41).
  string hostname = 4;
  // Giờ nhận lần đầu, mili giây Unix UTC; hạn lưu tính từ giờ này.
  int64 received_at_unix_ms = 5;
}

// Các khoảng cần ghi bus, từ mốc + 1 tới số cuối của lô.
message UplinkReservation {
  // Theo thứ tự số tăng dần, nối tiếp nhau.
  repeated UplinkRun runs = 1;
}

// Kết quả giữ chỗ. Lỗi phiên trả qua status gRPC kèm UplinkErrorReason.
message ReserveUplinkResponse {
  // Đúng một kết quả.
  oneof result {
    // Số cuối của lô không vượt mốc: lô đã nhận trọn, Gateway trả Ack với
    // mốc này và không ghi bus.
    edr.lab.uplink.v1.Cursor received = 1;
    // Lô bắt đầu sau mốc + 1: Gateway trả Reject SEQ_GAP với số này.
    int64 expected_seq = 2;
    // Số nhỏ nhất đang giữ chỗ mà đổi nội dung: Gateway trả Reject
    // SEQ_CONFLICT cho cả lô, không ghi bus.
    int64 conflict_seq = 3;
    // Đã giữ chỗ phần chưa xác nhận: Gateway ghi bus theo từng khoảng.
    UplinkReservation reservation = 4;
  }
}

// Gateway xác nhận phần đã ghi bus đủ (06.1 "Trình tự ghi lô" bước 4).
message CommitUplinkRequest {
  // ID tiến trình Gateway; phải là chủ của phiên.
  string gateway_instance_id = 1;
  // Cặp Agent và phiên của stream đã giữ chỗ.
  SessionRef session = 2;
  // queue_epoch của Hello mở phiên này.
  bytes queue_epoch = 3;
  // Luồng của lô.
  edr.lab.uplink.v1.Stream stream = 4;
  // Số đầu của phần xác nhận; không vượt mốc + 1.
  int64 first_seq = 5;
  // Fingerprint từng số từ first_seq, so lại với phần đã giữ chỗ.
  repeated bytes fingerprints = 6;
}

// Mốc sau khi commit, Gateway gửi trong Ack.
message CommitUplinkResponse {
  // Mốc của luồng đã lưu bền.
  edr.lab.uplink.v1.Cursor received = 1;
}

// Gateway chuyển GapNotice của Agent (06.1 "Khai báo khoảng đã bỏ"). Agent,
// phiên và epoch lấy từ stream mTLS, không từ frame.
message DeclareGapRequest {
  // ID tiến trình Gateway; phải là chủ của phiên.
  string gateway_instance_id = 1;
  // Cặp Agent và phiên của stream nhận GapNotice.
  SessionRef session = 2;
  // queue_epoch của Hello mở phiên này; khoảng ghi vào hàng đợi này.
  bytes queue_epoch = 3;
  // GapNotice Agent gửi, chép nguyên văn. Agent Management kiểm luồng, hai
  // đầu khoảng, số lượng và lý do dưới khoá mốc.
  edr.lab.uplink.v1.GapNotice gap = 4;
}

// Kết quả khai báo khoảng. Lỗi phiên trả qua status gRPC kèm UplinkErrorReason.
message DeclareGapResponse {
  // Đúng một kết quả.
  oneof result {
    // Đã ghi khoảng loại 1, xoá chỗ giữ trong khoảng và dời mốc tới
    // last_seq trong cùng giao dịch: Gateway trả Ack với mốc này.
    edr.lab.uplink.v1.Cursor received = 1;
    // Khai báo sai (không bắt đầu ở mốc + 1, số cuối trước số đầu, số lượng
    // khác last_seq − first_seq + 1, lý do chưa hỗ trợ): Gateway trả Reject
    // INVALID_GAP với số server chờ; 0 khi luồng đã hết số (mốc MaxInt64).
    // Không đổi gì.
    int64 expected_seq = 2;
  }
}

// Lý do lỗi của ReserveUplink, CommitUplink và DeclareGap, trong google.rpc.ErrorInfo
// {reason, domain "agentmanagement.edr"}; reason bỏ tiền tố enum.
enum UplinkErrorReason {
  // Giá trị mặc định của proto3, không bao giờ được gửi.
  UPLINK_ERROR_REASON_UNSPECIFIED = 0;
  // PERMISSION_DENIED: phiên mới đã thay phiên này; Gateway đóng REPLACED.
  UPLINK_ERROR_REASON_REPLACED = 1;
  // PERMISSION_DENIED: phiên đã kết thúc vì lý do khác; Agent nối lại.
  UPLINK_ERROR_REASON_SESSION_CLOSED = 2;
  // PERMISSION_DENIED: chứng chỉ của phiên đã bị thu hồi.
  UPLINK_ERROR_REASON_CERT_REVOKED = 3;
  // PERMISSION_DENIED: Agent hoặc chứng chỉ đã hết hiệu lực.
  UPLINK_ERROR_REASON_UNENROLLED = 4;
  // PERMISSION_DENIED: phiên thuộc tiến trình Gateway khác.
  UPLINK_ERROR_REASON_FORBIDDEN = 5;
  // FAILED_PRECONDITION: phần xác nhận không khớp epoch, khoảng nối tiếp
  // hoặc fingerprint đã giữ chỗ; mốc giữ nguyên.
  UPLINK_ERROR_REASON_RESERVATION_MISMATCH = 6;
  // FAILED_PRECONDITION: phần chưa xác nhận giao một khoảng chặn sau khôi
  // phục PostgreSQL (06.1 Q50 bước 2); đã rollback, mốc và chỗ giữ giữ
  // nguyên. Gateway trả Reject RETRY_LATER kèm thời gian chờ, phiên vẫn mở.
  UPLINK_ERROR_REASON_RECEIVE_HELD = 7;
}

// Agent Management phục vụ Gateway. Chỉ Gateway gọi, qua mạng nội bộ.
service AgentManagementService {
  // Chuyển Enroll của agent. Lỗi trả như AgentEnrollment.Enroll; Gateway
  // chuyển nguyên status cho agent.
  rpc Enroll(EnrollRequest) returns (EnrollResponse);
  // Tra hồ sơ chờ còn hạn, không ghi dữ liệu hoặc tính nhịp hỏi.
  rpc ClassifyEnrollment(ClassifyEnrollmentRequest) returns (ClassifyEnrollmentResponse);
  // Lấy danh sách thu hồi theo trang, từ mốc after_seq.
  rpc ListRevokedCertificates(ListRevokedCertificatesRequest) returns (ListRevokedCertificatesResponse);
  // Mở phiên cho agent đã xác thực và trả mốc từng luồng. Lỗi:
  // PERMISSION_DENIED kèm OpenSessionErrorReason. Phần policy và lệnh trả
  // kèm do LLD luồng 9.3 bổ sung.
  rpc OpenSession(OpenSessionRequest) returns (OpenSessionResponse);
  // Kiểm từng cặp thuộc Gateway gọi qua mTLS, theo dữ liệu đã commit.
  rpc CheckSessions(CheckSessionsRequest) returns (CheckSessionsResponse);
  // Đọc trạng thái và chỉ trả bí mật cho phiên hỗ trợ đã kiểm toán.
  rpc GetUninstallSecret(GetUninstallSecretRequest) returns (GetUninstallSecretResponse);
  // Cập nhật xác nhận lưu hoặc báo mất của đúng phiên hỗ trợ.
  rpc ReportUninstallSecret(ReportUninstallSecretRequest) returns (ReportUninstallSecretResponse);
  // Giữ chỗ từng bản ghi chưa xác nhận, kiểm phiên hiện hành trong cùng giao
  // dịch (06.1 "Trình tự ghi lô" bước 2). Lỗi: UplinkErrorReason.
  rpc ReserveUplink(ReserveUplinkRequest) returns (ReserveUplinkResponse);
  // Dời mốc và giải phóng đúng phần đã xác nhận sau khi bus nhận đủ (bước
  // 4). Phiên cũ nhận REPLACED kể cả khi lô đã lên bus.
  rpc CommitUplink(CommitUplinkRequest) returns (CommitUplinkResponse);
  // Ghi khoảng Agent đã bỏ (loại 1), xoá chỗ giữ trong khoảng và dời mốc
  // trong cùng giao dịch kiểm phiên (06.1 "Khai báo khoảng đã bỏ"). Không
  // ghi bus. Lỗi: UplinkErrorReason như ReserveUplink.
  rpc DeclareGap(DeclareGapRequest) returns (DeclareGapResponse);
}
```

`OpenSession` đối chiếu Agent ID và số sê-ri từ chứng chỉ mTLS với hồ sơ cấp phát, thời hạn, thu hồi và vòng đời. Sau đó Agent Management so `install_id` và GUID từ `Hello`. Ngoại lệ thiếu GUID chỉ dành cho Máy được migration đánh dấu `legacy_missing_guid`, vẫn phải khớp `install_id`. `Hello` không cập nhật GUID trong hồ sơ.

Sai bản cài với chứng chỉ còn hợp lệ trả `DUPLICATE_SESSION` sau khi commit cảnh báo `agent.clone_suspected`. Mỗi Agent có tối đa một cảnh báo loại này trong một giờ: lần từ chối trong giờ đó vẫn trả `DUPLICATE_SESSION` nhưng không ghi thêm dòng outbox, để bản sao kết nối lại liên tục không làm ngập topic `alert`, còn SOC vẫn thấy cảnh báo lặp lại mỗi giờ khi bản sao còn chạy (người dùng chốt, 19/12/2026). Hai bản sao dùng cùng khoá riêng, chứng chỉ và toàn bộ thông tin định danh sẽ được xác thực như cùng một bản cài. Phần đối chiếu mốc và đẩy policy thuộc 06.1 và LLD luồng 9.3.

Đề xuất của người viết, chưa chốt: trên cùng cổng gRPC nội bộ, Agent Management phục vụ thêm dịch vụ health chuẩn `grpc.health.v1.Health`, không cần `.proto` riêng. `/readyz` của Gateway gọi `Check` và đòi `SERVING`; từ ticket 08 thêm điều kiện đã nạp danh sách thu hồi (mục "Danh sách thu hồi ở Gateway").

### Protobuf: quản trị Agent

API Gateway truyền quyền đã kiểm của người dùng qua mTLS. Agent Management đối chiếu phạm vi nhóm với dữ liệu quản lý.

Ticket 26 của Phase 6 thêm kết quả đánh giá vào `Machine` và ba bộ lọc vào `ListMachinesRequest`; số trường ở [LLD 9.14 mục 9.1](09-14-dashboard-va-so-lieu-theo-ngay.md#91-agent-management). Khối dưới là hợp đồng đang chạy.

```proto
// 06.11: API Gateway chuyển danh tính đã được Identity & Access kiểm qua mTLS.
syntax = "proto3";

package edr.internal.agentmanagement.v1;

import "google/protobuf/timestamp.proto";
import "edr/lab/uplink/v1/uplink.proto";

service AgentAdministrationService {
  // API Gateway, Detection engine và việc xuất tệp của Event Search lấy một ảnh chụp
  // đầy đủ cho mỗi lượt đọc kho.
  // Event Search dùng ảnh chụp này để ẩn sự kiện thuộc phạm vi bị chặn
  // sau khôi phục (06.1 mục Q50). Lỗi UNAVAILABLE khi đọc PostgreSQL lỗi
  // hoặc khi số khoảng vượt trần MaxUplinkHolds = 1024 (06.1 việc mở 17,
  // đề xuất chưa chốt): lượt đọc kho dừng thay vì trả sự kiện lẽ ra phải ẩn.
  rpc GetUplinkHolds(GetUplinkHoldsRequest) returns (GetUplinkHoldsResponse);
  rpc EmergencyRevokeCertificate(EmergencyRevokeCertificateRequest) returns (EmergencyRevokeCertificateResponse);
  // Hai đường đọc Máy dùng cùng quyền và trạng thái do Agent Management tính.
  rpc ListMachines(ListMachinesRequest) returns (ListMachinesResponse);
  rpc GetMachine(GetMachineRequest) returns (GetMachineResponse);
  // Chi tiết cảnh báo lấy IP kết nối của nhiều bản cài trong một lời gọi (06.1
  // "IP kết nối của Máy"). Cùng quyền đọc Máy. Bản cài ngoài phạm vi, không tồn
  // tại hoặc chưa có IP thì không có trong kết quả. Lỗi INVALID_ARGUMENT khi quá
  // 1000 ID hoặc ID sai dạng; UNAVAILABLE khi đọc PostgreSQL lỗi.
  rpc GetConnectionIps(GetConnectionIpsRequest) returns (GetConnectionIpsResponse);
  // Trang Tình trạng thu thập lấy số khoảng mất theo loại, chỉ trên bản cài
  // thuộc nhóm hiện tại trong phạm vi actor. Lỗi PERMISSION_DENIED khi actor
  // thiếu quyền đọc Máy; UNAVAILABLE khi đọc PostgreSQL lỗi.
  rpc GetReceiveGapCounts(GetReceiveGapCountsRequest) returns (GetReceiveGapCountsResponse);
  rpc ListAgentGroups(ListAgentGroupsRequest) returns (ListAgentGroupsResponse);
  rpc CreateAgentGroup(CreateAgentGroupRequest) returns (CreateAgentGroupResponse);
  rpc ListEnrollmentTokens(ListEnrollmentTokensRequest) returns (ListEnrollmentTokensResponse);
  rpc CreateEnrollmentToken(CreateEnrollmentTokenRequest) returns (CreateEnrollmentTokenResponse);
  rpc RevokeEnrollmentToken(RevokeEnrollmentTokenRequest) returns (RevokeEnrollmentTokenResponse);
  rpc ListEnrollmentRequests(ListEnrollmentRequestsRequest) returns (ListEnrollmentRequestsResponse);
  rpc GetEnrollmentRequest(GetEnrollmentRequestRequest) returns (GetEnrollmentRequestResponse);
  rpc ApproveEnrollmentRequest(ApproveEnrollmentRequestRequest) returns (ApproveEnrollmentRequestResponse);
  rpc RejectEnrollmentRequest(RejectEnrollmentRequestRequest) returns (RejectEnrollmentRequestResponse);
}

// Không có tham số: luôn lấy toàn bộ, vì Event Search lọc theo phạm vi
// của actor sau khi áp chặn, còn Detection engine đọc mọi nhóm.
message GetUplinkHoldsRequest {}

// Ảnh chụp mọi khoảng chặn của các luồng đi vào kho sự kiện.
message GetUplinkHoldsResponse {
  repeated UplinkHold holds = 1; // Toàn bộ phạm vi, không lọc theo nhóm.
  bool complete = 2; // Bắt buộc bật cả khi tập rỗng; thiếu thì dừng lượt đọc.
}

// Một khoảng số bị chặn của một luồng, theo khoá nguồn của sự kiện.
message UplinkHold {
  string agent_id = 1; // Bản cài, kể cả khi không còn tiến độ.
  edr.lab.uplink.v1.Stream stream = 2; // Luồng của khoá nguồn.
  bytes queue_epoch = 3; // 16 byte hoặc rỗng để chặn mọi epoch.
  int64 first_seq = 4; // Cận dưới tính cả số này.
  int64 last_seq = 5; // Cận trên tính cả số này.
}

message EmergencyRevokeCertificateRequest {
  AdminActor actor = 1; // Administrator và phạm vi đã qua Check.
  string machine_id = 2; // Máy từ đường dẫn quản trị.
  string agent_id = 3; // Bản cài sở hữu chứng chỉ đã xác nhận.
  string serial_hex = 4; // Số sê-ri chính xác của chứng chỉ cần thu hồi.
  string reason = 5; // Mã lý do quản trị trong 06.23.
}

// Cùng kết quả rỗng khi chứng chỉ đã thu hồi trong lần gọi trước.
message EmergencyRevokeCertificateResponse {}

// Phạm vi do Identity & Access cấp, toàn bộ hoặc danh sách ID nhóm.
message AdminActor {
  string user_id = 1;
  string role = 2;
  bool all_groups = 3;
  repeated string group_ids = 4;
  string ip = 5;
  string username = 6; // Tên đăng nhập, để bên nhận ghi lịch sử đọc được; không cấp quyền.
}

message AgentGroup {
  string group_id = 1;
  string name = 2;
  google.protobuf.Timestamp created_at = 3;
  // Nhóm phía trên gần nhất mà người xem được thấy; rỗng ở nhóm gốc và khi không thấy nhóm nào phía trên.
  string parent_id = 4;
  int32 revision = 5; // Tăng khi đổi tên hoặc dời; gửi lại khi sửa để phát hiện dữ liệu cũ.
  google.protobuf.Timestamp deleted_at = 6; // Có mặt khi nhóm đã xoá; tên giữ lại cho dữ liệu cũ.
}

// Dữ liệu của một Máy và Agent hiện hành, dùng ở bảng và ngăn chi tiết.
message Machine {
  string machine_id = 1; // Định danh ổn định qua các lần cài, độc lập với hostname và Agent ID.
  string identity_status = 2; // verified, legacy_missing_guid hoặc legacy_duplicate_guid.
  string hostname = 3; // Tên do bản cài khai báo, có thể trùng giữa các Máy.
  string group_id = 4; // Nhóm thực của Agent hiện hành hoặc bản cài gần nhất.
  string agent_id = 5; // Trống khi Máy chỉ còn lịch sử.
  string agent_version = 6; // Phiên bản do bản cài khai báo.
  string connection = 7; // awaiting_first_session, online, offline hoặc trống khi không còn Agent hiện hành.
  string lifecycle = 8; // Vòng đời của Agent hiện hành, hoặc của bản cài mới nhất khi chỉ còn lịch sử.
  google.protobuf.Timestamp last_seen_at = 9; // Vắng mặt trước phiên đầu tiên.
  string policy_state = 10; // Trạng thái áp dụng chung của Máy (LLD 9.3 mục 21); trống khi chỉ còn lịch sử.
  bool policy_slow = 11; // Đang chờ quá 5 phút khi đang online.
  MachineUpgrade upgrade = 12; // Vắng khi nhóm không có đích (06.21).
  MachineContent content = 13; // Vắng khi Máy chỉ còn lịch sử (06.20 mục 28).
  MachineProtection protection = 14; // Vắng khi Máy chỉ còn lịch sử (LLD 9.4 mục 21.2).
}

// Lớp bảo vệ của một Máy (LLD 9.4 mục 24).
message MachineProtection {
  string state = 1; // Lúc này: on, off, error, hoặc unknown khi Agent không báo. Máy đã mất kết nối thì là trạng thái cuối đã chắc: vừa nói tắt vài giây rồi mất kết nối vẫn là on.
  string reason = 2; // Của last_state: turned_off, service_stopped, engine, no_content, driver hoặc other; rỗng khi last_state là on.
  string detail = 3; // Lời của Agent, đã làm sạch.
  google.protobuf.Timestamp since = 4; // Giờ nhận Status đầu tiên mang last_state; Agent khởi động lại không làm nó tính lại. Vắng khi Agent chưa từng báo.
  google.protobuf.Timestamp reported_at = 5; // Giờ nhận Status gần nhất, để trang nói Agent ngừng báo từ lúc nào.
  string last_state = 6; // Lần cuối Agent có báo thì nói gì: on, off hoặc error; rỗng khi chưa từng báo. Khác state khi không còn tin được lời đó: đã ngừng báo, hoặc là lời vài giây trước khi tắt máy.
}

// Bộ nhận diện của một Máy.
message MachineContent {
  string version = 1; // Bản đang chạy theo Status gần nhất; rỗng khi chưa có hoặc chưa biết.
  string state = 2; // none, current, ahead, behind, withdrawn, failed, unsupported hoặc unknown (mục 28).
  string expected = 3; // Bản để so; rỗng khi chưa phát hành bản nào.
  string failure = 4; // Như ContentLoad.failure, của bản đang giao cho Máy; rỗng khi không lỗi.
  string detail = 5; // Lời của Agent, đã làm sạch.
  bool overdue = 6; // Quá 3 ngày chưa lên bản để so: Máy không đạt (Q24).
  bool in_trial = 7; // Máy đang được giao bản đang thử.
  google.protobuf.Timestamp reported_at = 8; // Giờ nhận Status gần nhất; vắng khi chưa có.
}

// Việc nâng cấp của một Máy.
message MachineUpgrade {
  string state = 1; // on_target, waiting, downloading, restarting, failed, higher hoặc unsupported.
  string target = 2; // Phiên bản đích.
  string reason = 3; // package_invalid, storage, install_failed, start_failed, silent hoặc other; rỗng khi không lỗi.
  string detail = 4; // Lời của Agent, đã làm sạch.
  string blocked = 5; // halted, package_missing hoặc restore_locked khi server chưa cho cài; rỗng khi không bị chặn.
  google.protobuf.Timestamp changed_at = 6; // Lần đổi trạng thái gần nhất; vắng khi Agent chưa bắt đầu.
  bool retryable = 7; // Có thể bấm Thử lại (06.21 mục 9.4).
  google.protobuf.Timestamp downgrade_confirmed_at = 8; // Lần xác nhận hạ của nhóm khi Máy vẫn là higher; vắng khi chưa ai xác nhận.
}

// Metadata công khai của chứng chỉ, không chứa nội dung chứng chỉ hay khoá.
message MachineCertificate {
  string serial_hex = 1; // Số sê-ri hex chuẩn hoá để tra cứu.
  google.protobuf.Timestamp not_before = 2; // Bắt đầu hiệu lực.
  google.protobuf.Timestamp not_after = 3; // Kết thúc hiệu lực.
  google.protobuf.Timestamp revoked_at = 4; // Vắng mặt khi chưa thu hồi.
}

// Bản cài chỉ xuất hiện nếu nhóm thực nằm trong phạm vi người gọi.
message MachineInstallation {
  string agent_id = 1; // Agent ID của lần cài.
  string install_id = 2; // Định danh bản cài do Agent tạo.
  string group_id = 3; // Nhóm của chính bản cài này.
  google.protobuf.Timestamp enrolled_at = 4; // Giờ cấp Agent ID, dùng để sắp lịch sử mới nhất trước.
  string agent_version = 5; // Phiên bản bản cài đã khai báo.
  string lifecycle = 6; // Vòng đời của bản cài này.
  string replaced_by = 7; // Trống nếu chưa thay hoặc bản cài thay thế nằm ngoài phạm vi.
  MachineCertificate certificate = 8; // Vắng mặt khi không có hồ sơ chứng chỉ.
  repeated ReceiveGap receive_gaps = 9; // Khoảng thiếu dữ liệu của bản cài, mới ghi trước, tối đa 50.
  google.protobuf.Timestamp last_seen_at = 10; // Lần thấy cuối qua phiên của bản cài, kể cả phiên đã đóng.
  google.protobuf.Timestamp last_event_received_at = 11; // Giờ nhận của sự kiện mới đã commit, vắng mặt nếu chưa nhận.
  AgentUnenrollment unenrollment = 12; // Vắng khi chưa huỷ đăng ký.
  InstallationUninstall uninstall = 13; // Lấy mã, cấp lại bí mật và tin gỡ của bản cài này.
}

// Một lần huỷ đăng ký.
message AgentUnenrollment {
  google.protobuf.Timestamp unenrolled_at = 1; // Giờ server huỷ.
  string unenrolled_by_name = 2; // Tên đăng nhập của người huỷ.
  string reason = 3; // Lý do người đó nhập, là văn bản thường.
}

// Hồ sơ một lần cấp mã gỡ. Không bao giờ chứa mã.
message UninstallCodeRecord {
  google.protobuf.Timestamp issued_at = 1; // Giờ cấp.
  google.protobuf.Timestamp expires_at = 2; // Giờ hết hạn ghi trong mã.
  string issued_by_name = 3; // Tên đăng nhập của người lấy mã.
  string reason = 4; // Lý do người đó nhập.
  // Xét theo thứ tự: superseded (Máy đã nhận bí mật mới, mã không còn đúng), voided (đã bấm Cấp lại sau lúc cấp mã
  // nhưng Máy chưa nhận bí mật mới), expired, usable.
  string status = 5;
  google.protobuf.Timestamp voided_at = 6; // Lần Cấp lại gần nhất đã huỷ mã này; vắng khi mã chưa bị huỷ.
}

// Bí mật mới đang chờ Agent nhận.
message SecretRotation {
  google.protobuf.Timestamp requested_at = 1; // Giờ yêu cầu.
  string requested_by_name = 2; // Tên đăng nhập của người yêu cầu.
  string reason = 3; // Lý do người đó nhập.
}

// Mọi điều về việc gỡ một bản cài.
message InstallationUninstall {
  string code_availability = 1; // available, unsupported, not_stored hoặc lost: lấy được mã không, và vì sao không.
  // Vắng khi không có lần cấp lại nào đang chờ, hoặc bản cài không nối về được nữa: Agent Management bản cũ thu hồi mà
  // không xoá dòng chờ, nên phần đọc phải tự xét vòng đời và chứng chỉ.
  SecretRotation rotation = 2;
  UninstallCodeRecord last_code = 3; // Lần cấp mã gần nhất; vắng khi chưa cấp.
  int32 usable_codes = 4; // Số lần cấp có status là usable, để hộp Cấp lại nói sẽ huỷ bao nhiêu mã.
  google.protobuf.Timestamp uninstalled_at = 5; // Giờ nhận tin gỡ; vắng khi chưa có xác nhận.
  string verdict = 6; // valid, expired, voided, unknown hoặc unverified (mục 5.3); rỗng khi chưa có tin gỡ.
  // Giờ khôi phục database gần nhất, chỉ có khi từ đó bản cài chưa có phiên nào kéo dài quá 10 phút, đủ để hai bên đối
  // chiếu: bí mật server đang giữ có thể cũ hơn bí mật trên Máy, và mã sẽ sai. Vắng với bản cài đăng ký sau lần khôi phục đó
  // hoặc đã bị thu hồi từ trước: bí mật của chúng không thể đã đổi.
  google.protobuf.Timestamp secret_doubtful_since = 7;
  int32 quarantined_files = 8; // Số tệp server biết đang nằm trong khu cách ly của bản cài.
  bool quarantine_incomplete = 9; // Danh sách tệp cách ly chưa đủ (LLD 9.4 mục 5), nên số trên có thể thiếu.
  // Giờ hết hạn ghi trong mã đã dùng để gỡ, theo tin gỡ. Vắng khi chưa có tin gỡ, hoặc tin không nói giờ dùng được.
  google.protobuf.Timestamp used_code_expires_at = 10;
  // Lần khôi phục database làm verdict thành unverified; vắng với kết luận khác. Khác secret_doubtful_since, giờ này không mất
  // khi Máy nối lại.
  google.protobuf.Timestamp unverified_restored_at = 11;
}

// Loại khoảng mất (bản ghi server không nhận được), cùng giá trị với cột kind của agent_receive_gap (06.1).
enum ReceiveGapKind {
  RECEIVE_GAP_KIND_UNSPECIFIED = 0; // Giá trị mặc định của proto3, không bao giờ được gửi.
  RECEIVE_GAP_KIND_AGENT_DROPPED = 1; // Agent khai báo đã bỏ bằng GapNotice: "Dữ liệu đã bị bỏ".
  RECEIVE_GAP_KIND_QUEUE_RECREATED = 2; // Agent đổi queue_epoch: "Tạo lại hàng đợi, số mất chưa biết".
  RECEIVE_GAP_KIND_SERVER_BEHIND = 3; // Mốc server thấp hơn mốc Agent báo: "Cần đối soát".
}

// Một khoảng mất đã ghi (06.1 bảng agent_receive_gap; LLD 9.1 mục 5.1).
message ReceiveGap {
  edr.lab.uplink.v1.Stream stream = 1; // Luồng có khoảng.
  ReceiveGapKind kind = 2; // Loại khoảng, quyết định cách hiển thị.
  bytes queue_epoch = 3; // Hàng đợi chứa khoảng; loại 2 là hàng đợi cũ.
  int64 first_seq = 4; // Số đầu, tính cả số này.
  int64 last_seq = 5; // Số cuối, tính cả số này; 0 khi chưa biết hàng đợi cũ dừng ở đâu (loại 2).
  int64 dropped_records = 6; // Số bản ghi Agent báo đã bỏ; 0 khi không biết.
  edr.lab.uplink.v1.GapReason agent_reason = 7; // Lý do Agent khai, chỉ có ở loại 1.
  string session_id = 8; // Phiên đã ghi khoảng, để đối chiếu với log phiên.
  google.protobuf.Timestamp recorded_at = 9; // Giờ server ghi khoảng, dùng để sắp.
}

message ListMachinesRequest {
  AdminActor actor = 1; // Danh tính và phạm vi từ Identity & Access.
  int32 limit = 2; // 1–100, mặc định 50 khi bằng 0.
  string cursor = 3; // Mốc phân trang của cùng bộ lọc.
  string q = 4; // Tìm hostname hoặc Machine ID.
  string group_id = 5; // Gồm mọi nhóm bên dưới trong phạm vi; trống để lọc theo toàn bộ nhóm được cấp.
  string connection = 6; // Trống để lấy mọi tình trạng kết nối.
  string lifecycle = 7; // Trống để lấy mọi Máy còn Agent hiện hành; ended là Máy chỉ còn bản cài đã huỷ hoặc đã gỡ.
  string policy_state = 8; // applied, pending, failed hoặc unsupported; trống là không lọc.
  bool policy_slow = 9; // true: chỉ Máy online quá 5 phút chưa áp policy mới.
  string upgrade_state = 10; // Lọc theo MachineUpgrade.state; rỗng là không lọc.
  string content_state = 11; // Lọc theo MachineContent.state; rỗng là không lọc.
  string protection_state = 12; // on, off, error, unknown, hoặc not_on (tắt hoặc lỗi); rỗng là không lọc.
}

message ListMachinesResponse {
  repeated Machine items = 1; // Một dòng cho mỗi Máy có Agent hiện hành.
  string next_cursor = 2; // Trống ở trang cuối.
  repeated AgentGroup groups = 3; // Các nhóm được cấp quyền dùng cho bộ lọc.
}

message GetMachineRequest {
  AdminActor actor = 1; // Danh tính và phạm vi từ Identity & Access.
  string machine_id = 2; // Định danh Máy từ đường dẫn.
}

message GetMachineResponse {
  Machine machine = 1; // Các trường chung với danh sách.
  string os_version = 2; // Hệ điều hành do bản cài khai báo.
  google.protobuf.Timestamp session_opened_at = 3; // Vắng mặt trước phiên đầu tiên.
  MachineCertificate certificate = 4; // Chứng chỉ của Agent hiện hành.
  string uninstall_secret_status = 5; // Trống khi chưa biết, chỉ trạng thái, không có giá trị bí mật.
  repeated MachineInstallation installations = 6; // Lịch sử được cấp quyền, mới nhất trước.
  string connection_ip = 7; // IP kết nối gần nhất của Agent hiện hành hoặc bản cài gần nhất; rỗng khi chưa biết.
  bool supports_scan = 8; // Phiên gần nhất của Agent hiện hành có khai nhận lệnh quét; không xét chứng chỉ.
  LastScan last_scan = 9; // Vắng khi chưa có báo cáo quét nào.
  repeated MachinePolicySection policy = 10; // Từng mục policy của Agent hiện hành.
}

// Tình trạng một mục policy trên bản cài hiện hành.
message MachinePolicySection {
  string section = 1; // scan_schedule.
  string state = 2; // applied, pending, failed hoặc unsupported (LLD 9.3 mục 21).
  bool slow = 3; // Đang chờ quá 5 phút khi đang online.
  string failure = 4; // invalid_content, storage, engine hoặc other; rỗng khi không lỗi.
  string detail = 5; // Lời giải thích của Agent, là văn bản thường.
  google.protobuf.Timestamp reported_at = 6; // Báo cáo gần nhất; vắng khi chưa có.
}

message GetConnectionIpsRequest {
  AdminActor actor = 1; // Danh tính và phạm vi từ Identity & Access.
  repeated string agent_ids = 2; // Các bản cài cần hỏi, tối đa 1000.
}

message GetConnectionIpsResponse {
  repeated ConnectionIp items = 1; // Chỉ bản cài trong phạm vi và đã có IP.
}

// IP nguồn mà Agent Gateway thấy ở lần kết nối gần nhất của một bản cài.
message ConnectionIp {
  string agent_id = 1; // Bản cài.
  string ip = 2; // IPv4 hoặc IPv6 dạng chữ, không kèm cổng.
}

// Dữ liệu quản trị an toàn để hiển thị và tra cứu.
message EnrollmentToken {
  string token_id = 1;
  string group_id = 2;
  google.protobuf.Timestamp created_at = 3;
  string created_by = 4;
  google.protobuf.Timestamp expires_at = 5;
  int32 max_uses = 6;
  int32 used_count = 7;
  google.protobuf.Timestamp revoked_at = 8;
  string status = 9;
}

message ListAgentGroupsRequest {
  AdminActor actor = 1;
  int32 limit = 2; // Từ 1 đến 100, mặc định 50 khi bằng 0.
  string cursor = 3;
}

message ListAgentGroupsResponse {
  repeated AgentGroup items = 1;
  string next_cursor = 2;
}

message CreateAgentGroupRequest {
  AdminActor actor = 1;
  string name = 2;
  string parent_id = 3; // Nhóm cha; rỗng là nhóm gốc.
}

message CreateAgentGroupResponse {
  AgentGroup group = 1;
}

message ListEnrollmentTokensRequest {
  AdminActor actor = 1;
  int32 limit = 2; // Từ 1 đến 100, mặc định 50 khi bằng 0.
  string cursor = 3;
  string group_id = 4; // Rỗng là mọi nhóm thuộc phạm vi.
  string status = 5; // Rỗng là mọi trạng thái.
}

message ListEnrollmentTokensResponse {
  repeated EnrollmentToken items = 1;
  string next_cursor = 2;
}

message CreateEnrollmentTokenRequest {
  AdminActor actor = 1;
  string group_id = 2;
  google.protobuf.Timestamp expires_at = 3;
  int32 max_uses = 4;
}

message CreateEnrollmentTokenResponse {
  EnrollmentToken token = 1;
  string enrollment_token = 2; // Bí mật, chỉ được trả tại đây sau commit.
}

message RevokeEnrollmentTokenRequest {
  AdminActor actor = 1;
  string token_id = 2;
}

message RevokeEnrollmentTokenResponse {
  EnrollmentToken token = 1;
}

// Chỉ chiếu thông tin hai bản cài cần đối chiếu, không chứa khoá hoặc token.
message PreviousEnrollmentInstallation {
  string agent_id = 1;
  string install_id = 2;
  string hostname = 3;
  string os_version = 4;
  string agent_version = 5;
  string lifecycle = 6;
  AgentGroup group = 7;
}

message IncomingEnrollmentInstallation {
  string install_id = 1;
  string hostname = 2;
  string os_version = 3;
  string agent_version = 4;
  AgentGroup group = 5;
  string token_id = 6; // ID quản trị, không phải bí mật token.
}

message EnrollmentRequest {
  string request_id = 1;
  string machine_id = 2;
  string status = 3;
  google.protobuf.Timestamp created_at = 4;
  google.protobuf.Timestamp expires_at = 5;
  google.protobuf.Timestamp decided_at = 6;
  string conflict_reason = 7;
  PreviousEnrollmentInstallation previous = 8;
  IncomingEnrollmentInstallation incoming = 9;
  string issued_agent_id = 10;
  string token_failure_reason = 11;
}

message ListEnrollmentRequestsRequest {
  AdminActor actor = 1;
  int32 limit = 2; // Mặc định 50, tối đa 100.
  string cursor = 3;
  string machine_id = 4; // Rỗng là mọi Máy trong phạm vi.
  string status = 5; // Rỗng dùng pending.
}

message ListEnrollmentRequestsResponse {
  repeated EnrollmentRequest items = 1;
  string next_cursor = 2;
}

message GetEnrollmentRequestRequest {
  AdminActor actor = 1;
  string request_id = 2;
}

message GetEnrollmentRequestResponse {
  EnrollmentRequest request = 1;
}

message ApproveEnrollmentRequestRequest {
  AdminActor actor = 1; // Administrator đã được IAM kiểm quyền.
  string request_id = 2; // Hồ sơ của bản cài mới.
  string expected_agent_id = 3; // Agent hiện hành vừa được đối chiếu.
}

message ApproveEnrollmentRequestResponse {
  EnrollmentRequest request = 1; // Quyết định đã commit và ID Agent được cấp.
}

message RejectEnrollmentRequestRequest {
  AdminActor actor = 1;
  string request_id = 2;
  string expected_agent_id = 3; // Agent cũ mà Administrator vừa đối chiếu.
}

message RejectEnrollmentRequestResponse {
  EnrollmentRequest request = 1;
}

// Lấy số khoảng mất từ bản cài thuộc nhóm thực tại lúc đọc.
message GetReceiveGapCountsRequest {
  AdminActor actor = 1; // API Gateway lấy danh tính và nhóm từ IAM Check.
}

// Số khoảng mất theo từng loại có ít nhất một khoảng trong phạm vi.
message GetReceiveGapCountsResponse {
  repeated ReceiveGapCount counts = 1; // Rỗng nếu không có khoảng trong phạm vi.
}

// Tổng của một loại khoảng mất.
message ReceiveGapCount {
  // Giá trị của ReceiveGapKind: 1 Agent khai báo, 2 đổi epoch, 3 mốc server
  // lùi. Giữ uint32 như mã hiện có; đổi sang enum là đổi hợp đồng.
  uint32 kind = 1;
  uint64 gaps = 2; // Số khoảng loại này.
  uint64 known_records = 3; // Số bản ghi trong các khoảng biết được độ dài.
  uint64 unknown_gaps = 4; // Số khoảng chưa biết số bản ghi.
}

// Lần quét gần nhất của Agent hiện hành.
message LastScan {
  google.protobuf.Timestamp finished_at = 1; // Giờ quét xong.
  uint64 num_files = 2; // Số tệp đã quét.
  uint64 num_detections = 3; // Số phát hiện.
  string source = 4; // unknown, command hoặc schedule.
  string command_id = 5; // Lệnh đã gây ra lần quét; rỗng ở nguồn khác.
}
```

## Mã lỗi và hành vi của agent

Đề xuất của người viết, chưa chốt: lỗi đi bằng gRPC status code và `google.rpc.ErrorInfo` (Google AIP-193). Status code cho thư viện gRPC và bộ chia tải biết loại lỗi; `reason` cho agent biết làm gì. Thời gian chờ gửi bằng `google.rpc.RetryInfo`, tương ứng `retry_after_ms` của 06.1 (việc mở 10). Tên mã và hành vi của agent theo 04.3 mục 9.2 bước 5; các mã thêm là đề xuất.

| `reason` | gRPC status | Ai phát hiện | Agent làm gì |
| --- | --- | --- | --- |
| `TOKEN_INVALID` | `PERMISSION_DENIED` | Agent Management | Dừng, chờ token mới. Không thử lại (04.3 mục 9.2 bước 5). |
| `TOKEN_EXPIRED` | `PERMISSION_DENIED` | Agent Management | Như trên. |
| `TOKEN_EXHAUSTED` | `FAILED_PRECONDITION` | Agent Management | Như trên. |
| `INVALID_CSR` | `INVALID_ARGUMENT` | Agent Management | Dừng, ghi lỗi cài đặt. Lỗi này là lỗi của agent, thử lại không khác. |
| `CERT_REVOKED` | `PERMISSION_DENIED` | Agent Gateway | Xử lý như nhận lệnh huỷ đăng ký (04.3 mục 9.7 bước 4). |
| `RATE_LIMITED` | `RESOURCE_EXHAUSTED` + `RetryInfo` | Agent Gateway | Thử lại sau thời gian trong `RetryInfo`, tăng dần (04.3 mục 9.2 bước 5). |
| `SERVER_UNAVAILABLE` | `UNAVAILABLE` + `RetryInfo` | Agent Gateway | Thử lại, thời gian chờ tăng dần, có nhiễu ngẫu nhiên, không ngắn hơn `RetryInfo` (như `SERVER_UNAVAILABLE` của 06.1). Gateway trả mã này khi Agent Management không trả lời trong hạn, hoặc trả lỗi hạ tầng không kèm `reason` (`UNAVAILABLE`, `DEADLINE_EXCEEDED`, `INTERNAL`, `UNKNOWN`, `UNIMPLEMENTED`…); lỗi khác chuyển nguyên. |
| `INSTALL_ID_CONFLICT` | `ALREADY_EXISTS` | Agent Management | Sinh `install_id` mới và khoá mới, rồi thử lại một lần (việc mở 1). |
| `APPROVAL_STALE` | `FAILED_PRECONDITION` | Agent Management | Bản cài cần thay đã đổi hoặc đã bị huỷ đăng ký. Tự sinh `install_id` và khoá mới rồi đăng ký lại bằng đúng token đó, một lần; lần thứ hai thì dừng ([LLD 9.7 mục 3.4](09-07-vong-doi-agent.md#34-cài-lại)). |

Lỗi `DEADLINE_EXCEEDED` hoặc mất kết nối khi chưa nhận kết quả: agent gửi lại **cùng** `install_id` và **cùng** CSR. Nhờ quy tắc chống trùng, lần gửi lại nhận đúng kết quả của lần trước nếu lần trước đã commit (việc 1.3).

## Trình tự Enroll

Bước và thành phần theo 04.3 mục 9.2; thời hạn chờ, giới hạn kích thước và vị trí bước kiểm CSR là đề xuất của người viết, chưa chốt.

| Bước | Thành phần | Việc |
| --- | --- | --- |
| 1 | Agent | Lúc cài: sinh `install_id`, sinh khoá riêng P-384, tạo CSR, lưu cả ba để gửi lại được. |
| 2 | Agent → Agent Gateway | TLS chỉ xác thực server, agent kiểm bằng CA trong bộ cài. Gọi `AgentEnrollment/Enroll`. |
| 3 | Agent Gateway | Kết nối mang chứng chỉ đã thu hồi → `CERT_REVOKED`. Kiểm giới hạn (việc 1.3) → `RATE_LIMITED`: trước khi phân loại, mỗi IP dùng tối đa một nửa giới hạn tổng của Gateway rồi mới trừ giới hạn tổng, áp cho mọi yêu cầu kể cả lượt hỏi hồ sơ chờ duyệt, để một IP gửi rác không làm cạn phần của mọi IP khác (người dùng chốt, 19/12/2026); sau khi phân loại, yêu cầu không khớp hồ sơ chờ còn chịu giới hạn 60 lượt mỗi phút theo IP (Q40). Kiểm khuôn dạng: token có tiền tố `edrenr_`, `install_id` là UUID, CSR không quá 4 KiB. Chuyển sang `AgentManagementService/Enroll` với thời hạn 5 giây; không ai trả lời → `SERVER_UNAVAILABLE`. |
| 4 | Agent Management | **Trước giao dịch**: đọc CSR, kiểm chữ ký, kiểm khoá là ECDSA P-384. Sai → `INVALID_CSR`, không đụng tới token (việc mở 11). |
| 5 | Agent Management, PostgreSQL | **Một giao dịch**, mục "Giao dịch đăng ký", gồm ghi kiểm toán (04.3 mục 9.2 bước 4). |
| 6 | Agent Management | Sau commit: ghi cảnh báo "đăng ký mới" lên topic `alert` (04.3 mục 9.2 bước 4; việc 1.3, kế hoạch việc mở 3). |
| 7 | Agent Gateway → Agent | Trả `EnrollResponse`, đóng kết nối. |
| 8 | Agent | Lưu chứng chỉ và bí mật mã gỡ (DPAPI, thư mục do Self Defense bảo vệ). Mở kết nối mTLS mới, gửi `Hello` (06.1). |

### Giao dịch đăng ký

Đề xuất của người viết, chưa chốt: trình tự và cách khoá dưới đây. Mức cô lập `READ COMMITTED`. Hai khoá, lấy theo thứ tự cố định để không deadlock:

- khoá theo `install_id` (`pg_advisory_xact_lock`), để hai lần gửi cùng `install_id` chạy lần lượt và lần sau thấy kết quả của lần trước;
- khoá dòng token (`SELECT … FOR UPDATE`), để hai lần đăng ký khác `install_id` cùng token không cùng dùng lượt cuối (04.3 mục 10.2: nhiều bản Agent Management chạy song song vẫn đúng).

Khoá `install_id` phải lấy **trước** khi kiểm token. Nếu chỉ khoá token, lần gửi lại chờ khoá token, rồi thấy lượt cuối đã bị chính lần trước dùng và trả `TOKEN_EXHAUSTED`; agent coi đó là lỗi cuối và dừng hẳn.

1. `SELECT pg_advisory_xact_lock(hashtextextended('edr.enroll:' || $install_id, 0))`. Khoá tự nhả khi giao dịch kết thúc. Hai `install_id` khác nhau trùng hash chỉ làm chúng chạy lần lượt, không sai kết quả.
2. Tìm agent chưa kết thúc (`lifecycle IN ('active', 'lost')`) theo `install_id` (việc 1.3):
   - cùng `public_key_sha256` → trả lại `enroll_response` đã lưu (gắn lại bí mật mã gỡ đã giải mã), commit, xong. Không kiểm token, vì token có thể đã hết lượt do chính lần trước;
   - khác khoá công khai → `INSTALL_ID_CONFLICT`.
   - Chỉ có agent đã kết thúc, hoặc không có → đăng ký mới, `agent_id` mới (04.3 mục 9.7).
3. Khoá token: `SELECT … FROM enrollment_token WHERE token_hash = $1 FOR UPDATE`. Ngay sau đó khoá và kiểm nhóm của token (mục "Kiểm nhóm đích khi đăng ký, duyệt và cấp token"), rồi mới đọc giờ database. Không có token, `revoked_at` khác NULL hoặc nhóm đã xoá → `TOKEN_INVALID`. Quá `expires_at` → `TOKEN_EXPIRED`. `used_count >= max_uses` → `TOKEN_EXHAUSTED`.
4. `used_count = used_count + 1`.
5. Sinh `agent_id`, số sê-ri; ký chứng chỉ bằng khoá CA (trong tiến trình, không gọi ra ngoài).
6. Ghi `agent` (gồm `enroll_response`) và `agent_certificate`.
7. Trùng `machine_guid` với một agent đang hoạt động khác → đánh dấu agent cũ `replaced` (việc 1.3; thu hồi chứng chỉ cũ theo LLD luồng 9.7).
8. Ghi kiểm toán "đăng ký mới" qua thư viện kiểm toán chung (04.3 mục 9.2 bước 4 và 9.8; việc 1.3, kế hoạch việc mở 1).
9. Commit.

Index duy nhất `agent_install_id_live` là lưới an toàn cuối: nếu có code bỏ qua bước 1, lần ghi thứ hai lỗi `unique_violation` thay vì tạo agent thứ hai.

Ký chứng chỉ nằm trong giao dịch nên giao dịch giữ khoá dòng token thêm khoảng 1 ms (ký ECDSA P-384). Chấp nhận được với tốc độ đăng ký thực tế; nếu đăng ký hàng loạt cùng một token làm nghẽn, chuyển ký ra trước giao dịch và bỏ chứng chỉ khi giao dịch lỗi.

## Dữ liệu PostgreSQL

Trong database `edr_agent_management`, chủ là role `agent_management` (ADR 0002). Migration bằng `goose`. Đề xuất của người viết, chưa chốt: cả lược đồ dưới đây.

```sql
-- Nhóm máy. Bản Phase 0 chỉ có tên; cây nhóm, nhãn, policy theo nhóm thêm ở
-- LLD nhóm và policy (luồng 9.3; việc mở 8).
CREATE TABLE agent_group (
  -- Định danh nhóm; token và agent trỏ tới đây. Không dùng tên làm khoá để
  -- đổi tên nhóm không phải sửa các bảng khác.
  group_id   uuid PRIMARY KEY,
  -- Tên hiển thị trên console, duy nhất để Admin không nhầm hai nhóm.
  name       text NOT NULL UNIQUE CHECK (length(name) BETWEEN 1 AND 200),
  created_at timestamptz NOT NULL DEFAULT now()
);

-- Token đăng ký. Chỉ lưu hash; token nguyên văn hiện một lần lúc tạo.
CREATE TABLE enrollment_token (
  -- Định danh token cho console và kiểm toán, không phải bí mật.
  token_id    uuid PRIMARY KEY,
  -- SHA-256 của 32 byte ngẫu nhiên. Token có entropy 256 bit nên không cần
  -- hàm băm chậm như bcrypt (chỉ cần cho mật khẩu người đặt). Lưu token
  -- nguyên văn thì ai đọc được database cũng đăng ký được agent giả.
  token_hash  bytea NOT NULL UNIQUE CHECK (length(token_hash) = 32),
  -- Nhóm agent sẽ vào khi đăng ký bằng token này.
  group_id    uuid NOT NULL REFERENCES agent_group,
  -- Số lần đăng ký tối đa. Giới hạn thiệt hại khi token bị lộ.
  max_uses    integer NOT NULL CHECK (max_uses > 0),
  -- Số lần đã dùng; tăng trong cùng giao dịch tạo agent.
  used_count  integer NOT NULL DEFAULT 0 CHECK (used_count >= 0),
  -- Sau thời điểm này token hết dùng được (TOKEN_EXPIRED).
  expires_at  timestamptz NOT NULL,
  created_at  timestamptz NOT NULL DEFAULT now(),
  -- Người tạo (tài khoản console); Phase 0 tạo bằng lệnh con, ghi "cli".
  created_by  text NOT NULL,
  -- Admin thu hồi token trước hạn; khác NULL thì TOKEN_INVALID.
  revoked_at  timestamptz,
  -- Chặn ở tầng database việc dùng quá số lượt, kể cả khi code sai.
  CHECK (used_count <= max_uses)
);

-- Trạng thái vòng đời của agent (04.3 mục 9.7, 11.3).
--   active:      đang hoạt động (online hoặc offline).
--   lost:        offline quá 30 ngày; nối lại thì về active.
--   unenrolled:  đã huỷ đăng ký (kết thúc).
--   uninstalled: đã gỡ bằng mã gỡ (kết thúc).
--   replaced:    máy cài lại, agent mới thay agent này (kết thúc).
CREATE TYPE agent_lifecycle AS ENUM
  ('active', 'lost', 'unenrolled', 'uninstalled', 'replaced');

CREATE TABLE agent (
  -- Định danh agent, ghi trong chứng chỉ (urn:edr:agent:<agent_id>).
  agent_id               uuid PRIMARY KEY,
  -- install_id agent gửi lúc đăng ký. Không UNIQUE trên cả bảng: máy đăng
  -- ký lại sau huỷ có thể gửi lại install_id cũ (index bên dưới).
  install_id             uuid NOT NULL,
  -- SHA-256 của SubjectPublicKeyInfo trong CSR; so khi gọi lại cùng
  -- install_id để người chỉ biết install_id không lấy được kết quả (việc mở 1).
  public_key_sha256      bytea NOT NULL CHECK (length(public_key_sha256) = 32),
  -- Nhóm hiện tại; lúc đăng ký lấy từ token.
  group_id               uuid NOT NULL REFERENCES agent_group,
  -- Token đã dùng để đăng ký, để truy agent nào vào bằng token bị lộ.
  enrolled_with_token_id uuid NOT NULL REFERENCES enrollment_token,
  -- Thông tin máy agent tự khai (HostInfo); chỉ để hiển thị và nhận ra máy
  -- cài lại.
  machine_guid           text NOT NULL,
  hostname               text NOT NULL,
  os_version             text NOT NULL,
  agent_version          text NOT NULL,
  -- Trạng thái vòng đời; trạng thái kết thúc thì chứng chỉ đã hoặc sắp bị thu hồi.
  lifecycle              agent_lifecycle NOT NULL DEFAULT 'active',
  -- Agent mới thay agent này (cài lại cùng máy); NULL nếu chưa bị thay.
  replaced_by            uuid REFERENCES agent,
  -- EnrollResponse đã trả, tuần tự hoá protobuf, với uninstall_secret để
  -- trống. Trả lại nguyên văn khi gọi lại cùng install_id; thiếu thì lần
  -- gửi lại nhận chuỗi CA hay danh sách gateway khác lần đầu.
  enroll_response        bytea NOT NULL,
  -- Bí mật mã gỡ đã mã hoá (việc mở 7). NULL ở Phase 0. Tách khỏi
  -- enroll_response để không lưu bí mật ở dạng rõ.
  uninstall_secret_enc   bytea,
  enrolled_at            timestamptz NOT NULL DEFAULT now(),
  -- Bị thay thế thì phải biết agent nào thay, và ngược lại.
  CHECK ((lifecycle = 'replaced') = (replaced_by IS NOT NULL))
);

-- Mỗi install_id tối đa một agent chưa kết thúc. Lưới an toàn cho khoá
-- install_id của giao dịch đăng ký.
CREATE UNIQUE INDEX agent_install_id_live
  ON agent (install_id) WHERE lifecycle IN ('active', 'lost');

-- Tìm agent đang hoạt động cùng máy khi đăng ký (bước 7).
CREATE INDEX agent_active_machine ON agent (machine_guid) WHERE lifecycle = 'active';

-- Thứ tự thu hồi, cấp khi một chứng chỉ bị thu hồi. Gateway đọc tăng dần.
CREATE SEQUENCE certificate_revocation_seq;

CREATE TABLE agent_certificate (
  -- Hex thường, không số 0 đầu, để so khớp với chuỗi Gateway tính từ chứng
  -- chỉ. Server cấp 128 bit ngẫu nhiên (tối đa 32 ký tự); CHECK cho tới 40
  -- ký tự = 20 byte, giới hạn của RFC 5280.
  serial_hex      text PRIMARY KEY CHECK (serial_hex ~ '^[1-9a-f][0-9a-f]{0,39}$'),
  -- Agent sở hữu chứng chỉ.
  agent_id        uuid NOT NULL REFERENCES agent,
  -- Hiệu lực của chứng chỉ, để console hiển thị và tìm chứng chỉ sắp hết hạn.
  not_before      timestamptz NOT NULL,
  not_after       timestamptz NOT NULL,
  -- Thời điểm thu hồi; khác NULL thì Gateway từ chối chứng chỉ này.
  revoked_at      timestamptz,
  -- Thứ tự thu hồi lấy từ certificate_revocation_seq; Gateway dùng làm mốc
  -- để chỉ nạp phần mới.
  revocation_seq  bigint UNIQUE,
  CHECK (not_before < not_after),
  -- Đã thu hồi thì phải có thứ tự thu hồi và ngược lại; thiếu thứ tự thì
  -- Gateway không bao giờ thấy chứng chỉ này bị thu hồi.
  CHECK ((revoked_at IS NULL) = (revocation_seq IS NULL))
);

-- Mỗi agent tối đa một chứng chỉ chưa thu hồi (M1 không gia hạn, 04.3 mục 9.7).
CREATE UNIQUE INDEX agent_certificate_one_valid
  ON agent_certificate (agent_id) WHERE revoked_at IS NULL;

-- Gateway nạp danh sách thu hồi tăng dần theo revocation_seq.
CREATE INDEX agent_certificate_revoked
  ON agent_certificate (revocation_seq) WHERE revocation_seq IS NOT NULL;
```

Thu hồi chứng chỉ theo `agent_id` hoặc theo số sê-ri (lệnh con `cert revoke`; chỉ một trong hai tham số có giá trị):

```sql
-- Đặt thời điểm và thứ tự thu hồi trong một câu lệnh. Điều kiện
-- revoked_at IS NULL làm lệnh chạy lại không cấp thứ tự mới.
-- $1 là agent_id (UUID rỗng khi thu hồi theo số sê-ri), $2 là serial_hex
-- (chuỗi rỗng khi thu hồi theo agent_id): vế không dùng không khớp dòng nào.
UPDATE agent_certificate
SET revoked_at = now(), revocation_seq = nextval('certificate_revocation_seq')
WHERE (agent_id = $1 OR serial_hex = $2) AND revoked_at IS NULL
RETURNING serial_hex, agent_id, revocation_seq;
```

Số thứ tự cấp bằng sequence nên có thể có lỗ (giao dịch rollback sau khi lấy số). Gateway đọc theo `> after_seq` nên lỗ không làm sót dòng. Một giao dịch lấy số nhỏ hơn nhưng commit muộn hơn có thể bị Gateway bỏ qua nếu Gateway đã đọc qua số lớn hơn; lần nạp lại toàn bộ định kỳ (`after_seq = 0`) bù chỗ này (việc mở 3).

### Kết thúc lệnh khi thu hồi hoặc thay bản cài

**Đã chốt** (người dùng, 25/12/2026, [LLD 9.3 mục 5.4](09-03-gui-xuong-agent.md#54-lấy-lệnh-và-huỷ-lệnh)).

Mỗi bản cài chỉ có một chứng chỉ còn hiệu lực. Thu hồi xong thì nó không nhận lệnh và không báo kết quả được nữa, nên mọi lệnh chưa xong của nó phải kết thúc trong cùng giao dịch, ngay sau câu thu hồi:

- Lệnh Chờ gửi thành Đã huỷ.
- Lệnh Đã gửi, Đã nhận hoặc Đang chạy thành Không rõ kết quả. Không gọi là đã huỷ, vì Agent có thể đã làm việc đó.

Cả hai kèm lý do `agent_replaced` khi thay bản cài, `certificate_revoked` khi thu hồi, `agent_unenrolled` khi huỷ đăng ký, `agent_uninstalled` khi Agent báo đã gỡ. Mỗi lệnh bị huỷ có một bản ghi kiểm toán `agent_command.cancel`. Các đường khác nhau khi kiểm toán không ghi được:

| Đường thu hồi | Người thực hiện trong bản ghi | Kiểm toán không ghi được |
| --- | --- | --- |
| Duyệt thay bản cài | Người duyệt | Huỷ cả giao dịch, như hiện nay |
| Thu hồi khẩn cấp | Người thu hồi | Vẫn thu hồi và kết thúc lệnh. Vòng phục hồi bằng chứng đang có ghi bù cả bản ghi của các lệnh |
| CLI `cert revoke` | `operator`, `cli:<uid>` | Vẫn thu hồi và kết thúc lệnh, rồi in cảnh báo kèm mã các lệnh ra stderr |
| Huỷ đăng ký | Administrator | Huỷ cả giao dịch |
| Áp tin gỡ | Chính Agent | Vẫn áp, đếm và ghi log (LLD 9.7 Đ12) |

`cert revoke` hiện chưa ghi kiểm toán nào và chạy được cả khi kiểm toán hỏng, nên phần kiểm toán thêm vào không được làm nó thất bại.

### Kiểm nhóm đích khi đăng ký, duyệt và cấp token

**Đã chốt** (người dùng, 25/12/2026, [LLD 9.3 mục 20.2](09-03-gui-xuong-agent.md#202-khoá)). Đã có mã từ ticket 22 của Phase 4.

Xoá nhóm chỉ ghi `deleted_at`, dòng nhóm vẫn còn, nên khoá ngoại không chặn được một Máy hay token đi vào nhóm vừa xoá. Vì vậy ba đường dưới đây tự đọc nhóm đích:

```sql
-- $1 là nhóm đích: nhóm của token khi đăng ký hoặc duyệt, nhóm được chọn khi cấp token.
-- Nhóm đang bị xoá thì câu này chờ. Bên xoá commit xong thì không có dòng nào.
SELECT 1 FROM agent_group WHERE group_id = $1 AND deleted_at IS NULL FOR KEY SHARE;
```

| Đường | Chạy câu này lúc nào | Không có dòng nào thì |
| --- | --- | --- |
| Đăng ký | Ngay sau khi khoá token | `TOKEN_INVALID`, không tạo Agent, không trừ lượt |
| Duyệt cài lại | Ngay sau khi khoá token | Token coi như không hợp lệ, xử lý như token không dùng được lúc duyệt |
| Cấp token | Trong giao dịch cấp | Nhóm không tồn tại, không cấp |

Đăng ký tới trước thì bên xoá chờ, rồi đếm thấy Máy mới và từ chối xoá. Bên xoá tới trước thì đăng ký bị từ chối. Hai thứ tự đều không để lại Máy nằm trong nhóm đã xoá.

### Yêu cầu chờ duyệt khi Máy chuyển nhóm

**Đã chốt** (người dùng, 25/12/2026, [LLD 9.3 mục 22.4](09-03-gui-xuong-agent.md#224-chuyển-máy)). Đã có mã từ ticket 22 của Phase 4.

Yêu cầu cài lại lưu nhóm của Máy lúc tạo. Trước đây duyệt và từ chối đều bị chặn khi nhóm đó khác nhóm hiện tại, nên chuyển Máy trong lúc chờ thì yêu cầu kẹt cả hai đường tới khi hết hạn 24 giờ. Ba quy tắc:

- **Phạm vi.** Danh sách, chi tiết, duyệt và từ chối kiểm **nhóm hiện tại của Máy** cùng nhóm của token. Nhóm của bản cài cũ trong câu trả lời cũng là nhóm hiện tại, để người chỉ có nhóm mới xử lý được yêu cầu mà không thấy tên nhóm cũ. Nhóm lưu trong yêu cầu chỉ dùng để phát hiện lệch.
- **Từ chối** không so nhóm nữa.
- **Duyệt** mà chỉ lệch nhóm thì cập nhật nhóm trong yêu cầu, commit, rồi trả 409 `APPROVAL_GROUP_CHANGED`. Token cũng không dùng được thì trả lỗi token như thường, không báo lệch nhóm. Trang báo Máy vừa được chuyển nhóm; người duyệt xem lại rồi bấm lần nữa là được. Không dùng lại `APPROVAL_STALE`, vì câu chữ của mã đó bảo người dùng cài lại từ đầu.

## CA nội bộ và hồ sơ chứng chỉ

Khoá CA nằm trong tệp ngoài image, quyền đọc hạn chế (04.3 mục 2, 11.3; bản 01/04). Khi chạy nhiều bản Agent Management (bản 1.0), cách chia khoá chốt theo 04.3 mục 10.2 "Khoá CA". Đề xuất của người viết, chưa chốt: ở lab, khoá nằm trên volume chỉ Agent Management mount, sinh bằng lệnh con `edr-agent-management ca init`; chứng chỉ CA (công khai) chép cho Agent Gateway và vào bộ cài. Chứng chỉ Gateway cấp bằng lệnh con `edr-agent-management ca issue-gateway-cert`, ghi thẳng vào volume của Gateway; Agent Management không giữ lại khoá Gateway.

Hạn chứng chỉ CA và chứng chỉ agent theo 04.3 mục 9.7. Đề xuất của người viết, chưa chốt: các trường còn lại của bảng, và hạn chứng chỉ Gateway (04.3 không quy định; việc mở 13).

| Trường X.509 | CA nội bộ | Chứng chỉ Agent Gateway | Chứng chỉ agent |
| --- | --- | --- | --- |
| Khoá | ECDSA P-384 | ECDSA P-384 | ECDSA P-384 (của agent) |
| Subject CN | `EDR Server Internal CA` | tên dịch vụ gateway | `agent_id` |
| SAN | — | DNS và IP của gateway | URI `urn:edr:agent:<agent_id>` |
| Hạn | 20 năm | 1 năm | 10 năm (đặt được trong cấu hình để thử chứng chỉ hết hạn) |
| `BasicConstraints` | `CA:TRUE, pathlen:0` | `CA:FALSE` | `CA:FALSE` |
| `KeyUsage` | `keyCertSign`, `cRLSign` | `digitalSignature` | `digitalSignature` |
| `ExtKeyUsage` | — | `serverAuth` | `clientAuth` |
| Số sê-ri | 128 bit ngẫu nhiên | 128 bit ngẫu nhiên | 128 bit ngẫu nhiên |

`pathlen:0` để CA nội bộ không ký được CA con. `NotBefore` lùi 1 giờ để máy lệch đồng hồ vẫn nhận chứng chỉ. Gateway chỉ tin chứng chỉ có `ExtKeyUsage = clientAuth` và URI đúng tiền tố; thiếu URI thì từ chối khi mở phiên.

## Danh sách thu hồi ở Gateway

Agent Management là nguồn sự thật. Mỗi bản Gateway giữ tập số sê-ri đã thu hồi trong bộ nhớ và mốc `last_seq` (04.3 mục 9.7 bước 8, 11.2):

- Khởi động: nạp toàn bộ (`after_seq = 0`, theo trang) trước khi nhận kết nối. Không nạp được thì `/readyz` trả 503.
- Khi có thông báo loại "thu hồi" trên topic `agent.downlink`: gọi `ListRevokedCertificates(after_seq = last_seq)`, đóng phiên của chứng chỉ vừa thu hồi nếu đang giữ: `UNENROLLED` khi `agent_ended`, `CERT_REVOKED` khi không.
- Định kỳ khoảng 5 phút: nạp lại toàn bộ, phòng mất thông báo.

**Phase 0** chưa đọc `agent.downlink`. **Đã đưa vào bản nháp, chưa chốt** (việc mở 12): Gateway gọi `ListRevokedCertificates(after_seq = last_seq)` định kỳ, chu kỳ cấu hình được (`EDR_AGENT_GATEWAY_REVOCATION_POLL_INTERVAL`, mặc định 10 giây), và nạp lại toàn bộ theo `EDR_AGENT_GATEWAY_REVOCATION_RELOAD_INTERVAL` (mặc định 5 phút). Độ trễ từ lúc thu hồi tới lúc Gateway từ chối chứng chỉ:

- Thường là một chu kỳ hỏi. Phiên đang mở nhận `SessionClosed` `CERT_REVOKED`, tải gói nhận `403`, Enroll qua kết nối mang chứng chỉ đó nhận `CERT_REVOKED`.
- Phiên mới bị từ chối ngay, vì Agent Management kiểm lại thu hồi trong `OpenSession`.
- Dòng lấy thứ tự nhỏ nhưng commit muộn (việc mở 3) chỉ được thấy ở lần nạp lại toàn bộ: chậm nhất là chu kỳ nạp lại (5 phút).

Gateway không biết danh sách hiện tại khi chưa nạp xong lần đầu, hoặc khi lần làm mới thành công gần nhất cũ hơn `EDR_AGENT_GATEWAY_REVOCATION_MAX_STALENESS` (mặc định 1 phút; Agent Management không trả lời). Khi đó `/readyz` của Gateway trả 503 (kiểm tra `revocation-list`), tải gói trả `503` kèm `Retry-After`, Enroll qua kết nối mang chứng chỉ trả `SERVER_UNAVAILABLE`: không cho qua một chứng chỉ có thể đã bị thu hồi. Phiên mới vẫn cần `OpenSession` ở Agent Management nên không mở được. Phiên đang mở thì giữ nguyên, vì Gateway không có thông tin mới để đóng nó; nó bị đóng ở lần làm mới thành công kế tiếp nếu chứng chỉ đã bị thu hồi. Hạn chờ mỗi lần gọi là `EDR_AGENT_GATEWAY_REVOCATION_CALL_TIMEOUT` (mặc định 5 giây).

## Phạm vi Phase 0 và việc 1.3

Theo spec Phase 0 (mục Out of Scope: "Enroll idempotent theo `install_id`, mã gỡ, giới hạn Enroll theo IP, nhóm máy: việc 1.3").

| Quy tắc | Phase 0 (ticket 05) | Việc 1.3 |
| --- | --- | --- |
| Kiểm token, hạn, số lượt; trừ lượt trong giao dịch | ✔ | |
| Kiểm CSR trước giao dịch, CSR hỏng không mất lượt | ✔ | |
| Chọn `agent_id`, ký chứng chỉ theo hồ sơ trên | ✔ | |
| Mã lỗi `TOKEN_*`, `INVALID_CSR`, `SERVER_UNAVAILABLE` (ticket 05); `CERT_REVOKED` và `ListRevokedCertificates` (ticket 08) | ✔ | |
| Tạo token bằng lệnh con `edr-agent-management token create` | ✔ | Thay bằng console và API |
| Gọi lại cùng `install_id` | Có cột, index `agent_install_id_live` và cột `enroll_response`. Lần gửi thứ hai bị index chặn và trả `INSTALL_ID_CONFLICT`; agent giả lập Phase 0 không gửi lại | Khoá `install_id`, trả lại kết quả cũ, so khoá công khai |
| Giới hạn theo IP, `RATE_LIMITED` | | ✔ |
| Bí mật mã gỡ | Trường rỗng, cột NULL | ✔ |
| Đánh dấu agent cũ "đã thay thế" theo `machine_guid` | | ✔ |
| Kiểm toán trong giao dịch, cảnh báo "đăng ký mới" sau commit | | ✔ (kế hoạch việc mở 1, 3) |
| `gateway_addresses` | Rỗng | ✔ |

## Ca kiểm thử xuyên qua interface

Test chạy ở seam chính của Phase 0: Agent Management và Agent Gateway thật, PostgreSQL thật, client của agent giả lập gọi vào cổng agent.

| Ca | Mong đợi | Từ |
| --- | --- | --- |
| Token hợp lệ, CSR hợp lệ | `EnrollResponse` có `agent_id`; chứng chỉ có URI `urn:edr:agent:<agent_id>`, `clientAuth`, hạn 10 năm; `used_count` tăng 1. | Phase 0 |
| CSR ghi Subject `CN=admin` và SAN tự đặt | Chứng chỉ không chứa giá trị agent tự khai. | Phase 0 |
| Token không tồn tại | `PERMISSION_DENIED`, reason `TOKEN_INVALID`. | Phase 0 |
| Token quá hạn | reason `TOKEN_EXPIRED`. | Phase 0 |
| Token dùng hết lượt | reason `TOKEN_EXHAUSTED`. | Phase 0 |
| Hai yêu cầu đồng thời, khác `install_id`, giành lượt cuối | Đúng một thành công, một `TOKEN_EXHAUSTED`; `used_count = max_uses`. | Phase 0 |
| CSR chữ ký sai; CSR khoá RSA; CSR khoá P-256 | reason `INVALID_CSR`; `used_count` không đổi. | Phase 0 |
| Kết nối không chứng chỉ gọi `AgentSession/Connect` | Bị từ chối (06.1). | Phase 0 |
| Kết nối mang chứng chỉ đã thu hồi gọi `Enroll` | reason `CERT_REVOKED`. | Phase 0 (ticket 08) |
| Agent Management dừng | Gateway trả `UNAVAILABLE`, reason `SERVER_UNAVAILABLE`, trong thời hạn chờ. | Phase 0 |
| `ListRevokedCertificates` theo trang | Trả đủ, tăng dần, `has_more` đúng; `after_seq` giữa chừng không sót dòng. | Phase 0 (ticket 08) |
| Gọi lại cùng `install_id`, cùng CSR | Cùng `agent_id`, `EnrollResponse` giống hệt từng byte; `used_count` không tăng. | Việc 1.3 |
| Hai lần gửi đồng thời cùng `install_id`, token còn đúng một lượt | Cả hai nhận cùng `agent_id`; không lần nào nhận `TOKEN_EXHAUSTED`; `used_count = 1`. | Việc 1.3 |
| Gọi lại cùng `install_id`, khoá khác | reason `INSTALL_ID_CONFLICT`. | Việc 1.3 |
| Agent đã huỷ đăng ký, đăng ký lại bằng token mới, cùng `install_id` | `agent_id` mới, chứng chỉ mới; agent cũ giữ trạng thái `unenrolled`. | Việc 1.3 |

## Đối chiếu với 04.3

| # | 04.3 | Nội dung | Trạng thái trong bản nháp |
| --- | --- | --- | --- |
| 1 | mục 9.2 bước 0 | Token 32 byte, chỉ lưu hash, có hạn, nhóm, số lượt | Theo đúng. Đề xuất của người viết, chưa chốt: SHA-256, tiền tố `edrenr_` để quét bí mật. |
| 2 | mục 9.2 bước 2 | `Enroll {token, CSR, install_id, machine_guid, hostname, hệ điều hành, phiên bản agent}` | Theo đúng; bốn trường máy gom vào `HostInfo`. |
| 3 | mục 9.2 bước 3 | Gateway giới hạn theo IP, không kiểm token, không giữ khoá CA | Theo đúng; Gateway chỉ kiểm khuôn dạng. Giới hạn theo IP làm ở việc 1.3. |
| 4 | mục 9.2 bước 4 | Một giao dịch: kiểm token, trừ lượt, tạo agent, ký, kiểm toán | Theo đúng, kể cả kiểm toán. Đề xuất của người viết, chưa chốt: kiểm CSR đưa ra trước giao dịch (việc mở 11). |
| 5 | mục 9.2 bước 5 | Mã `TOKEN_INVALID`, `TOKEN_EXPIRED`, `TOKEN_EXHAUSTED`, `RATE_LIMITED` | Theo đúng. Đề xuất của người viết, chưa chốt: thêm `INVALID_CSR`, `CERT_REVOKED`, `SERVER_UNAVAILABLE`, `INSTALL_ID_CONFLICT`. |
| 6 | mục 9.2 | "Giao thức chi tiết ở 06.1 mục 4.1" | 06.1 bản nháp trong thư mục này không có mục 4.1; giao thức Enroll đặt ở đây (việc mở 4). |
| 7 | mục 9.7 bước 8 | Gateway nạp danh sách thu hồi khi có thông báo và định kỳ khoảng 5 phút | Theo đúng. Phase 0 thay thông báo bằng hỏi định kỳ ngắn (việc mở 12). |
| 8 | mục 9.7, quy tắc | Đăng ký lại sau huỷ, gỡ → `agent_id` mới | Theo đúng; chống trùng chỉ áp cho agent chưa kết thúc. |
| 9 | mục 10.2 | Gọi lại cùng `install_id` trả kết quả cũ, không trừ lượt, không tạo agent thứ hai | Theo đúng (việc 1.3). Đề xuất của người viết, chưa chốt: thêm điều kiện cùng khoá công khai, khác kế hoạch việc mở 11 ("cùng CSR", việc mở 1). |
| 10 | mục 10.2 | "06.1 cần thêm mã lỗi này" (lỗi tạm thời) | `SERVER_UNAVAILABLE`, cùng nghĩa với mã của 06.1. |
| 11 | mục 9.2, quy tắc | `RenewCert` giữ chỗ trong `.proto` | Chưa thêm; việc mở 5. |

## Việc còn mở

Rà soát ngày 09/12/2026 theo 04.3 v0.7, 04.2 v0.11 và 06.1 bản nháp 07/12/2026. Số của từng dòng giữ cố định để dẫn, ví dụ "06.11 việc mở 2". Dòng đã giải quyết thì ghi **Đã chốt** kèm nguồn ngay trong dòng, không xoá dòng. Dòng đã đưa đề xuất vào bản nháp nhưng chưa được duyệt thì ghi **Đã đưa vào bản nháp, chưa chốt** và vẫn mở.

| # | Việc còn mở | Căn cứ | Ai | Khi nào |
| --- | --- | --- | --- | --- |
| 1 | **Gọi lại cùng `install_id` với khoá khác.** 04.3 mục 10.2 chỉ yêu cầu cùng `install_id` thì trả kết quả cũ. `EnrollResponse` có bí mật mã gỡ, nên chỉ kiểm `install_id` thì ai biết `install_id` cũng lấy được bí mật này. Kế hoạch việc mở 11 đề xuất so **cùng CSR**; bản nháp so **cùng khoá công khai** (SHA-256 của SubjectPublicKeyInfo). Chỉ người giữ khoá riêng mới ký được CSR có khoá đó, nên hai cách chặn như nhau; so khoá thì agent gửi lại được CSR tạo lại từ cùng khoá (ví dụ sau khi đổi tên máy). **Đã đưa vào bản nháp, chưa chốt**: mục "Giao dịch đăng ký" bước 2, mã `INSTALL_ID_CONFLICT`. Đề nghị Techlead đưa quy tắc vào 04.3. | 04.3, mục 9.2 và 10.2 · [kế hoạch việc mở 11](../04-ke-hoach-trien-khai-backend-va-console.md) | Techlead | Trước việc 1.3 |
| 2 | **Giới hạn Enroll theo IP.** Ngưỡng, cửa sổ, đếm chung giữa các bản Gateway hay riêng (04.3 mục 10.2 để LLD 1.0 chốt). Qua HTTP proxy, mọi máy sau proxy chung một IP (06.1). | 04.3, mục 9.2 bước 3 và 10.2 | Dev backend | Trước việc 1.3 |
| 3 | **Thứ tự thu hồi và giao dịch commit muộn.** Đọc theo `revocation_seq > after_seq` có thể bỏ qua một dòng lấy số nhỏ nhưng commit sau. **Đã đưa vào bản nháp, chưa chốt**: dựa vào nạp lại toàn bộ mỗi 5 phút. Phương án chặt hơn: cấp số trong một bảng đếm khoá dòng, hoặc Gateway đọc lùi một khoảng an toàn. | 04.3, mục 9.7 bước 8 | Dev backend | Trước ticket 08 |
| 4 | **Vị trí giao thức Enroll.** 04.3 mục 9.2 dẫn "06.1 mục 4.1"; 06.1 ghi mã lỗi Enroll thuộc 06.11. **Đã đưa vào bản nháp, chưa chốt**: giao thức đặt ở 06.11. Chốt nơi đặt khi đối chiếu với thư mục 06 chính thức. | 04.3, mục 9.2 · [06.1, việc mở 4](01-giao-tiep-agent-server.md) | Techlead | Khi đối chiếu 06 chính thức |
| 5 | **Giữ chỗ `RenewCert`.** 04.3 mục 9.2 ghi `.proto` giữ chỗ cho gia hạn. Chọn: thêm RPC trả `UNIMPLEMENTED` ngay, hoặc chỉ ghi chú và để `buf breaking` bảo vệ khi thêm sau. | 04.3, mục 9.2 và 9.7 | Techlead | Trước khi phát proto cho đội agent |
| 6 | **Tạo token và nhóm trước khi có console.** Phase 0 dùng lệnh con của Agent Management. Cần LLD cho API tạo, liệt kê, thu hồi token và quyền của Admin (9.8). | 04.3, mục 9.2 bước 0 và 9.8 | Dev backend | Phase 1 |
| 7 | **Bí mật mã gỡ.** `EnrollResponse.uninstall_secret` để trống ở Phase 0; cột `uninstall_secret_enc` NULL. Cần chốt: độ dài, khoá mã hoá cột và nơi giữ khoá, cách tính mã gỡ từ bí mật và số đếm (04.3 mục 9.7 bước 5–6). Viết trong LLD luồng 9.7. **Đã chốt một phần** (người dùng, 25/12/2026, Q7, Q23, Q25, Q30 Phase 4; [ADR 0016](../adr/0016-ma-go-tu-mang-gio-het-han.md)): mã tự mang giờ hết hạn, không dùng số đếm; hạn 24 giờ, chọn 1 giờ–7 ngày; vẫn cấp cho Agent đã kết thúc. Khoá mã hoá đã có từ Phase 1. Còn mở: cách mã hoá và độ dài mã, ở LLD Đợt 4 của Phase 4. **Đã chốt** (người dùng, 26/12/2026, [LLD 9.7 mục 4](09-07-vong-doi-agent.md#4-mã-gỡ)): mã 16 ký tự base32, 25 bit giờ hết hạn và 50 bit HMAC-SHA-256. | 04.3, mục 9.2 bước 4 và 9.7 | Dev backend, Techlead | Trước việc 1.3 |
| 8 | **Nhóm máy.** Bản nháp chỉ có bảng `agent_group` phẳng và nhóm lấy từ token. Cây nhóm, nhãn, chuyển máy sang nhóm khác sau khi đăng ký, và nhóm mặc định khi token bị xoá cần LLD nhóm và policy. **Đã chốt một phần** (người dùng, 25/12/2026, Q3, Q4, Q17 Phase 4): cây nhóm tối đa 5 tầng, chuyển được Máy sang nhóm khác, chỉ xoá được nhóm không còn Máy, nhóm con và token còn hiệu lực, nên không cần nhóm mặc định. Nhãn không làm ở Phase 4. Còn mở: lược đồ, ở LLD Đợt 2 của Phase 4. **Đã chốt** lược đồ và thao tác (người dùng, 25/12/2026, [LLD 9.3 mục 20](09-03-gui-xuong-agent.md#20-dữ-liệu-của-phần-policy), 22): migration `00025` thêm nhóm cha, nhóm gốc và dấu đã xoá vào `agent_group`. | 04.3, mục 11.3 | Dev backend | Phase 1 |
| 9 | **Ngoại lệ lint cho tên service phía agent.** `AgentSession` (06.1) và `AgentEnrollment` không có hậu tố `Service` mà quy tắc STANDARD của `buf lint` đòi. **Đã đưa vào bản nháp, chưa chốt**: giữ tên và bỏ quy tắc `SERVICE_SUFFIX` cho từng thư mục hợp đồng phía agent (`proto/edr/lab/uplink` và `proto/edr/lab/enroll`, đã có trong `buf.yaml`). Phương án khác: đổi tên cả hai trước khi phát proto cho đội agent. | [06.1, Protobuf tối thiểu cho lab](01-giao-tiep-agent-server.md) · [Spec Phase 0](../../.scratch/phase-0-lab/spec.md) | Techlead | Ticket 05 |
| 10 | **Thời gian chờ trong lỗi Enroll.** 06.1 gửi `retry_after_ms` trong frame của phiên; Enroll là RPC unary nên dùng `google.rpc.RetryInfo` trong status lỗi. **Đã đưa vào bản nháp, chưa chốt**: mục "Mã lỗi và hành vi của agent". Cần đội agent xác nhận đọc được `RetryInfo`. | [06.1, Lỗi và hành vi reconnect](01-giao-tiep-agent-server.md) | Techlead, đội agent | Trước khi phát proto cho đội agent |
| 11 | **Kiểm CSR trước giao dịch.** 04.3 mục 9.2 bước 4 ghi một giao dịch gồm cả ký. Kiểm CSR trước giao dịch để CSR hỏng không giữ khoá token và không mất lượt; ký vẫn trong giao dịch. **Đã đưa vào bản nháp, chưa chốt**: mục "Trình tự Enroll" bước 4. Đề nghị Techlead ghi rõ vào 04.3 mục 9.2. | 04.3, mục 9.2 bước 4 | Techlead | Trước ticket 05 |
| 12 | **Phase 0 hỏi danh sách thu hồi định kỳ thay cho thông báo trên `agent.downlink`.** Chỉ là cách làm tạm của Phase 0, không đổi luồng 04.3 mục 9.7 bước 8; Phase 0 chưa có bus. **Đã đưa vào bản nháp, chưa chốt**: mục "Danh sách thu hồi ở Gateway". Bỏ cách làm tạm khi Gateway đọc `agent.downlink`. | 04.3, mục 9.7 bước 8 và 11.2 | Dev backend | Khi có `agent.downlink` |
| 13 | **Hạn và cách thay chứng chỉ Agent Gateway.** 04.3 không quy định. **Đã đưa vào bản nháp, chưa chốt**: hạn 1 năm; ở lab, lệnh `ca issue-gateway-cert` cấp lại khi chứng chỉ còn dưới 30 ngày hoặc do CA khác ký. Cần quy trình thay chứng chỉ trước hạn mà không ngắt agent (agent chỉ ghim CA, nên đổi chứng chỉ gateway không cần cài lại agent). | 04.3, mục 9.7 và 11.2 · 04.2, mục 7.3 | Dev backend, vận hành | Trước bản 01/04 |
| 14 | **Lỗi khuôn dạng ngoài CSR và token.** `install_id` không phải UUID hay thiếu yêu cầu không ứng với `reason` nào của `EnrollErrorReason`. **Đã đưa vào bản nháp, chưa chốt**: trả `INVALID_ARGUMENT` không kèm `ErrorInfo`; agent coi như `INVALID_CSR` (lỗi của agent, dừng). Phương án khác: thêm `INVALID_REQUEST` vào enum, hoặc kèm `google.rpc.BadRequest` nêu trường sai. | [Google AIP-193](https://google.aip.dev/193) | Techlead, đội agent | Trước khi phát proto cho đội agent |
