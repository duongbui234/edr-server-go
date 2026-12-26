# Phase 4 — Policy, lệnh và vòng đời Agent

## 1. Phase này đóng vai trò gì?

Sau [Phase 3](03-phat-hien-canh-bao-va-dieu-tra.md), SOC Analyst thấy cảnh báo trên KT-05 trong vài giây nhưng không làm gì được với Máy đó từ Console. Phase 4 thêm **đường gửi xuống**: từ server tới Agent. Trên đường đó có hai thứ đi, là **lệnh** (làm một việc, một lần) và **policy** (cách Agent phải chạy từ nay). Phase cũng khép lại vòng đời của một bản cài: ngừng quản lý, gỡ phần mềm, cài lại.

Không có container mới. Gần như mọi thứ nằm trong Agent Management, và Agent Gateway chỉ chuyển.

| Đợt | Người dùng làm được gì | Đi qua |
| --- | --- | --- |
| 1 | Quét một hoặc nhiều Máy từ trang Máy hay từ cảnh báo, theo dõi tới khi có kết quả | Lệnh, topic `agent.cmdresult`, trang **Lệnh** |
| 2 | Xếp Máy vào cây nhóm, đặt lịch quét cho cả nhóm, biết Máy nào chưa áp | Policy, trang **Nhóm** |
| 3 | Loại trừ quét, chặn ứng dụng, xem và trả lại tệp bị cách ly nhầm | Policy, lệnh, topic `agent.scan` |
| 4 | Huỷ đăng ký một Agent, gỡ phần mềm bằng mã kể cả khi Máy không có mạng, biết Máy đã gỡ hay chưa | Vòng đời, mã gỡ |

Bốn điều khó, và mỗi điều có một câu trả lời lặp lại nhiều lần trong mã:

| Điều khó | Câu trả lời |
| --- | --- |
| Mất mạng giữa chừng thì server không biết Agent đã nhận hay chưa | Gửi lại **cùng mã lệnh**; Agent ghi mã xuống đĩa trước khi làm, nên nhận lại chỉ báo lại kết quả |
| Thông báo trên bus có thể mất | Thông báo chỉ là gợi ý. Gateway hỏi lại Agent Management mỗi 60 giây, và Agent Management luôn trả lời theo dữ liệu đã commit |
| Hai bên phải thống nhất đang dùng bản nào | So **chuỗi băm của nội dung** với policy, so **số phiên bản đang dùng** với bí mật mã gỡ; không bên nào đoán |
| Khôi phục database làm server quên việc đã xảy ra | Agent báo lại điều nó đang giữ; phần server không tự biết được thì trang nói rõ, và người vận hành làm lại theo trang Kiểm toán |

Khi đọc mã, ghi lại năm thứ. **Policy đích** là policy một Máy phải chạy, server tính sẵn cho từng nhóm. **Chờ gửi** và **Đã gửi** khác nhau ở chỗ lệnh đã rời Agent Management hay chưa; chỉ Chờ gửi mới huỷ được. **Không rõ kết quả** nghĩa là server không biết, không phải là hỏng. **Bản kê cách ly** là ảnh chụp Agent gửi mỗi ngày để sửa danh sách. **Mã gỡ** tự mang giờ hết hạn, Agent kiểm mà không cần mạng. [Thuật ngữ EDR Server](../../GLOSSARY.md)

Phạm vi là việc 4.1–4.4 và Q1–Q33 của [kế hoạch](../04-ke-hoach-trien-khai-backend-va-console.md#phase-4--policy-lệnh-và-vòng-đời-máy), thống nhất ngày 25/12/2026. Thiết kế nguồn: [LLD 9.3](../06-thiet-ke-chi-tiet/09-03-gui-xuong-agent.md) cho lệnh, nhóm và policy; [LLD 9.4](../06-thiet-ke-chi-tiet/09-04-ket-qua-bao-ve-tai-may.md) cho loại trừ, chặn và tệp cách ly; [LLD 9.7](../06-thiet-ke-chi-tiet/09-07-vong-doi-agent.md) cho vòng đời và mã gỡ. [Spec Phase 4](../../.scratch/phase-4-policy-lenh/spec.md)

**Nếu chỉ có 20 phút**, xem hai sơ đồ ở mục 2 và 4.1, rồi mở bốn hàm theo thứ tự: [`takeCommands`](../../internal/agentmanagement/command_fetch.go), [`State.acceptCommand`](../../internal/agentsim/command_ledger.go), [`groupTree.plan`](../../internal/agentmanagement/policy_plan.go), [`uninstallcodecontract.New`](../../internal/contract/uninstallcodecontract/uninstallcodecontract.go). Bảng dưới theo một lệnh quét KT-05.

| Mốc quan sát | PostgreSQL của Agent Management | Bus | Agent | Trang Máy |
| --- | --- | --- | --- | --- |
| Vừa bấm Quét | Lệnh **Chờ gửi**, một dòng kiểm toán | Một gợi ý trên `agent.downlink` | Chưa biết gì | Chờ gửi, còn huỷ được |
| Gateway lấy lệnh | **Đã gửi** | Không | Chưa chắc đã nhận | Đã gửi, hết huỷ được |
| Agent nhận | Đã gửi | Không | Mã lệnh nằm trong sổ trên đĩa | Đã gửi |
| Agent báo đang chạy | **Đang chạy** | Bản tin trên `agent.cmdresult` | Đang quét | Đang chạy |
| Mất mạng, nối lại | Đang chạy | Không | Nhận lại cùng mã thì chỉ báo lại trạng thái | Đang chạy |
| Agent quét xong | **Xong**, số tệp và số phát hiện | Bản tin cuối | Giữ kết quả tới khi có `Ack` | Xong, 48.210 tệp |

## 2. Những thành phần tham gia

![Kiến trúc Phase 4: API Gateway gọi Agent Management; thông báo xuống đi qua agent.downlink tới Agent Gateway, Gateway hỏi lại nội dung rồi đẩy xuống Agent; kết quả về qua agent.cmdresult và agent.scan.](04-kien-truc.svg)

| Thành phần | Thêm gì ở Phase 4 | Giữ trạng thái gì |
| --- | --- | --- |
| Agent Management | Cây nhóm, policy, lệnh, tệp cách ly, ngoại lệ tệp, vòng đời, mã gỡ. Hai consumer: `agent.cmdresult` và `agent.scan` | Tất cả, trong PostgreSQL của nó (migration [`00024`](../../internal/agentmanagement/migrations/00024_lenh.sql)–[`00027`](../../internal/agentmanagement/migrations/00027_vong_doi_va_ma_go.sql)) |
| Agent Gateway | Đánh thức đúng phiên khi có thông báo, lấy nội dung, đẩy xuống; giới hạn tần suất của từng Agent | Không giữ gì của lệnh hay policy |
| API Gateway, Identity & Access | Tuyến và quyền mới; kiểm phạm vi nhóm trước khi gọi | Không |
| Vector, ClickHouse | Nguồn của lần quét, bản kê, lần chạy bị chặn, tin gỡ | Lịch sử sự kiện, như Phase 2 |
| Alert Management | Bốn cảnh báo về huỷ đăng ký và gỡ | Như Phase 3 |
| Agent giả lập | Luôn nghe trong khi gửi; sổ lệnh, policy, khu cách ly, bí mật trong tệp SQLite | Đóng vai EDR Agent; quy tắc của nó là hợp đồng cho Agent thật |

Hai quyết định định hình phase này. Huỷ đăng ký là **quyết định của server**, không phải một lệnh chờ Agent trả lời ([ADR 0015](../adr/0015-huy-dang-ky-co-hieu-luc-ngay-o-server.md)). Mã gỡ **tự mang giờ hết hạn** và được bảo vệ bằng bí mật riêng của từng Agent, nên dùng được khi Máy không có mạng ([ADR 0016](../adr/0016-ma-go-tu-mang-gio-het-han.md)).

### 2.1. Bốn mươi ticket

| Đợt | Ticket |
| --- | --- |
| 1 | [01 · LLD đường gửi xuống và lệnh](../../.scratch/phase-4-policy-lenh/issues/01-lld-duong-gui-xuong-va-lenh.md), [02 · Agent giả lập luôn nghe trong khi vẫn gửi](../../.scratch/phase-4-policy-lenh/issues/02-agent-gia-lap-luon-nghe.md), [03 · Bấm quét trên trang Máy, Agent nhận lệnh](../../.scratch/phase-4-policy-lenh/issues/03-bam-quet-agent-nhan-lenh.md), [04 · Kết quả quét hiện trên Console](../../.scratch/phase-4-policy-lenh/issues/04-ket-qua-quet-tren-console.md), [05 · Đúng một lần quét khi có sự cố](../../.scratch/phase-4-policy-lenh/issues/05-dung-mot-lan-quet-khi-co-su-co.md), [06 · Máy đang tắt, lệnh hết hạn và Không rõ kết quả](../../.scratch/phase-4-policy-lenh/issues/06-may-tat-het-han-khong-ro-ket-qua.md), [07 · Huỷ lệnh chưa gửi](../../.scratch/phase-4-policy-lenh/issues/07-huy-lenh-chua-gui.md), [08 · Trang Lệnh](../../.scratch/phase-4-policy-lenh/issues/08-trang-lenh.md), [09 · Quét tới 100 Máy một lần](../../.scratch/phase-4-policy-lenh/issues/09-quet-nhieu-may.md), [10 · Quét từ cảnh báo](../../.scratch/phase-4-policy-lenh/issues/10-quet-tu-canh-bao.md), [11 · Khôi phục database không chạy lại lệnh cũ](../../.scratch/phase-4-policy-lenh/issues/11-khoi-phuc-database-khong-chay-lai-lenh.md), [12 · Nghiệm thu Đợt 1](../../.scratch/phase-4-policy-lenh/issues/12-nghiem-thu-dot-1.md) |
| 2 | [13 · LLD nhóm và policy](../../.scratch/phase-4-policy-lenh/issues/13-lld-nhom-va-policy.md), [14 · Cây nhóm](../../.scratch/phase-4-policy-lenh/issues/14-cay-nhom.md), [15 · Đặt lịch quét cho một nhóm](../../.scratch/phase-4-policy-lenh/issues/15-dat-lich-quet-cho-nhom.md), [16 · Lịch quét tới Agent, trang Máy cho biết đã áp chưa](../../.scratch/phase-4-policy-lenh/issues/16-lich-toi-agent-va-trang-thai-ap-dung.md), [17 · Agent quét theo lịch](../../.scratch/phase-4-policy-lenh/issues/17-agent-quet-theo-lich.md), [18 · Tìm Máy chậm hoặc lỗi áp policy](../../.scratch/phase-4-policy-lenh/issues/18-tim-may-cham-hoac-loi-ap-policy.md), [19 · Lịch sử policy và quay về bản cũ](../../.scratch/phase-4-policy-lenh/issues/19-lich-su-policy-va-quay-ve.md), [20 · Khoá một mục ở nhóm cha](../../.scratch/phase-4-policy-lenh/issues/20-khoa-muc-o-nhom-cha.md), [21 · Dời và xoá nhóm](../../.scratch/phase-4-policy-lenh/issues/21-doi-va-xoa-nhom.md), [22 · Chuyển Máy sang nhóm khác](../../.scratch/phase-4-policy-lenh/issues/22-chuyen-may-sang-nhom-khac.md), [23 · Lọc nhóm cha gồm cả nhóm con](../../.scratch/phase-4-policy-lenh/issues/23-loc-nhom-cha-gom-nhom-con.md), [24 · Thử tải 100 Agent đổi policy](../../.scratch/phase-4-policy-lenh/issues/24-thu-tai-100-agent-doi-policy.md), [25 · Nghiệm thu Đợt 2](../../.scratch/phase-4-policy-lenh/issues/25-nghiem-thu-dot-2.md) |
| 3 | [26 · LLD loại trừ quét, chặn ứng dụng và tệp cách ly](../../.scratch/phase-4-policy-lenh/issues/26-lld-loai-tru-chan-ung-dung-cach-ly.md), [27 · Loại trừ quét cho nhóm](../../.scratch/phase-4-policy-lenh/issues/27-loai-tru-quet-cho-nhom.md), [28 · Chặn ứng dụng cho nhóm](../../.scratch/phase-4-policy-lenh/issues/28-chan-ung-dung-cho-nhom.md), [29 · Xem tệp cách ly trên trang Máy](../../.scratch/phase-4-policy-lenh/issues/29-xem-tep-cach-ly.md), [30 · Bản kê tự sửa danh sách tệp cách ly](../../.scratch/phase-4-policy-lenh/issues/30-ban-ke-tu-sua-danh-sach.md), [31 · Khôi phục tệp bị cách ly nhầm](../../.scratch/phase-4-policy-lenh/issues/31-khoi-phuc-tep-bi-cach-ly-nham.md), [32 · Xem và gỡ ngoại lệ tệp](../../.scratch/phase-4-policy-lenh/issues/32-xem-va-go-ngoai-le-tep.md), [33 · Nghiệm thu Đợt 3](../../.scratch/phase-4-policy-lenh/issues/33-nghiem-thu-dot-3.md) |
| 4 | [34 · LLD huỷ đăng ký và mã gỡ](../../.scratch/phase-4-policy-lenh/issues/34-lld-huy-dang-ky-va-ma-go.md), [35 · Huỷ đăng ký trong một bước](../../.scratch/phase-4-policy-lenh/issues/35-huy-dang-ky-trong-mot-buoc.md), [36 · Cài lại trên Máy đã huỷ đăng ký](../../.scratch/phase-4-policy-lenh/issues/36-cai-lai-tren-may-da-huy-dang-ky.md), [37 · Lấy mã gỡ, gỡ khi không có mạng](../../.scratch/phase-4-policy-lenh/issues/37-lay-ma-go-va-go-khi-khong-co-mang.md), [38 · Biết Máy đã gỡ hay chưa](../../.scratch/phase-4-policy-lenh/issues/38-biet-may-da-go-hay-chua.md), [39 · Cấp lại bí mật mã gỡ](../../.scratch/phase-4-policy-lenh/issues/39-cap-lai-bi-mat-ma-go.md), [40 · Nghiệm thu Đợt 4 và đóng Phase 4](../../.scratch/phase-4-policy-lenh/issues/40-nghiem-thu-dot-4-va-dong-phase-4.md) |

## 3. Thứ tự đọc từng tệp

Mở mã theo số thứ tự. Ở mỗi ranh giới, hỏi ba câu: ai giữ trạng thái, ghi gì trong cùng một giao dịch, và làm lại lần hai thì kết quả có khác không. Nếu đang tìm nguyên nhân của một hiện tượng, bắt đầu từ bảng dưới.

| Hiện tượng | Bắt đầu ở bước | Điều cần tìm |
| --- | --- | --- |
| Lệnh đứng ở Chờ gửi dù Máy online | 9–11 | Agent có khai loại lệnh không? Lệnh khôi phục còn chờ Agent áp danh sách ngoại lệ? |
| Lệnh thành Không rõ kết quả | 12–13 | Agent im lặng 24 giờ, hay bản cài bị thu hồi, thay, huỷ, gỡ? Cột lý do nói trường hợp nào |
| Máy hiện Đang chờ hoặc Lỗi sau khi đổi policy | 17–21 | Chuỗi băm Agent báo so với policy đích; lỗi của từng mục ở trang Máy |
| Tệp trong khu cách ly mà trang không thấy | 25–26 | Giờ bản kê gần nhất, dấu "danh sách chưa đủ", số đo mục bị bỏ |
| Mã gỡ bị Agent từ chối | 31–34 | Giờ của Máy; bí mật đã được cấp lại chưa; database vừa khôi phục? |
| Máy đã gỡ mà vẫn hiện Đang hoạt động | 35–36 | Máy có mạng lúc gỡ không? Không có tin gỡ thì server không tự suy ra |

### 3.1. Phạm vi, thiết kế và hợp đồng

1. [Kế hoạch Phase 4](../04-ke-hoach-trien-khai-backend-va-console.md#phase-4--policy-lệnh-và-vòng-đời-máy) đọc bảng Q1–Q33, bốn ngưỡng của Q32 và bảng bốn đợt.
2. [Spec Phase 4](../../.scratch/phase-4-policy-lenh/spec.md) đọc Implementation Decisions, bảng Ca bắt buộc và Out of Scope.
3. [04.3 mục 9.3, 9.4, 9.7](../03-kien-truc-backend.md) đọc từng dòng `Hiện trạng` và các bước.
4. [`uplink.proto`](../../proto/edr/lab/uplink/v1/uplink.proto) đọc `Hello` (Agent khai khả năng), `GatewayFrame` và `Command`, `PolicyUpdate`: server chỉ gửi loại tin Agent đã khai.
5. [`agent_downlink.proto`](../../proto/edr/internal/agentmanagement/v1/agent_downlink.proto) đọc `AgentDownlinkKind` và `SessionCheck`: thông báo không mang nội dung, và mỗi loại có một cờ "đang chờ" để bù khi mất.

### 3.2. Đợt 1: một lệnh

6. [`commands.go` trong `agentmanagementcontract`](../../internal/contract/agentmanagementcontract/commands.go) đọc mười trạng thái và các lý do.
7. [Migration 00024](../../internal/agentmanagement/migrations/00024_lenh.sql) đọc các `CHECK` và index duy nhất: tối đa một lệnh quét chưa kết thúc cho mỗi bản cài.
8. [`command_create.go`](../../internal/agentmanagement/command_create.go) đọc `CreateScanCommands`, `claimBatch` (gửi lại cùng yêu cầu nhận lại câu trả lời cũ) và `assessTargets` (mỗi Máy một kết quả).
9. [`command_fetch.go`](../../internal/agentmanagement/command_fetch.go) đọc `takeCommands`: chỗ duy nhất lệnh rời Chờ gửi, và điều kiện "gửi được" dùng chung với `CheckSessions`.
10. [`session_checks.go`](../../internal/agentgateway/session_checks.go) đọc `Run`, `reconcile`, `check`; [`command_delivery.go`](../../internal/agentgateway/command_delivery.go) đọc `wakeAgent`, `deliverCommands`: thông báo và vòng 60 giây cùng đánh thức một phiên.
11. Agent: [`command_ledger.go`](../../internal/agentsim/command_ledger.go) đọc `acceptCommand` (ghi đĩa rồi mới nhận) và `queueSnapshot`; [`command_runner.go`](../../internal/agentsim/command_runner.go) đọc `accept`, `start`, `interruptRunning`.
12. [`command_result.go`](../../internal/agentmanagement/command_result.go) đọc `apply`, `store`; [`command_snapshot.go`](../../internal/agentmanagement/command_snapshot.go) đọc cách một ảnh chụp trạng thái tới muộn hay tới ngược thứ tự được gộp vào.
13. [`command_sweep.go`](../../internal/agentmanagement/command_sweep.go) đọc `Sweep`, `steady`: hết hạn và im lặng, và vì sao lúc server vừa khởi động thì chưa kết luận gì.
14. Console: [`scan-dialog.tsx`](../../web/console/src/commands/scan-dialog.tsx), [`commands/contracts.ts`](../../web/console/src/commands/contracts.ts) (câu chữ của từng trạng thái).

### 3.3. Đợt 2: cây nhóm và policy

15. [Migration 00025](../../internal/agentmanagement/migrations/00025_nhom_va_policy.sql) đọc nhóm gốc, bảng phiên bản và bảng policy đích.
16. [`group_tree.go`](../../internal/agentmanagement/group_tree.go) đọc `editGroupTree`, `lockGroupTree`: mọi thay đổi cây xếp hàng sau một khoá; [`group_write.go`](../../internal/agentmanagement/group_write.go) đọc `MoveAgentGroup`, `DeleteAgentGroup`.
17. [`policy_plan.go`](../../internal/agentmanagement/policy_plan.go) đọc `plan`, `impact`, `write`: tính trước ai bị ảnh hưởng, rồi ghi đúng phần đã tính.
18. [`group_policy.go`](../../internal/agentmanagement/group_policy.go) đọc `SaveGroupPolicy`, `changePolicy`: số phiên bản đang xem đã cũ thì từ chối.
19. [`policy_notice.go`](../../internal/agentmanagement/policy_notice.go) đọc `groupsChanged`, `deliver`; [`policy_delivery.go`](../../internal/agentmanagement/policy_delivery.go) đọc `FetchPolicy`, `ReportPolicy`; [`policy_state.go`](../../internal/agentmanagement/policy_state.go) đọc bốn trạng thái áp dụng.
20. Agent: [`policy.go`](../../internal/agentsim/policy.go) đọc `handle`, `apply` (mỗi mục độc lập); [`schedule.go`](../../internal/agentsim/schedule.go) đọc `latestDue`, `machineTime`: giờ quét theo giờ server đổi sang múi giờ của Máy.
21. [`machine_move.go`](../../internal/agentmanagement/machine_move.go) đọc `MoveMachines`; [`group_filter.go`](../../internal/agentmanagement/group_filter.go) đọc `ResolveGroupFilter`: lọc nhóm cha chỉ gồm nhóm con mà người xem được cấp.
22. Console: [`use-section-editor.tsx`](../../web/console/src/groups/use-section-editor.tsx), [`impact-dialog.tsx`](../../web/console/src/groups/impact-dialog.tsx), [`tree-view.tsx`](../../web/console/src/groups/tree-view.tsx).

### 3.4. Đợt 3: hai danh sách và tệp cách ly

23. [`policy_entry.go`](../../internal/agentmanagement/policy_entry.go) đọc `normalizePath`, `isProtectedFile`; [`policy_list.go`](../../internal/agentmanagement/policy_list.go) đọc `listMerger`, `overLimit`: danh sách cộng dồn từ nhóm cha và trần 500 mục.
24. Agent: [`file_policy.go`](../../internal/agentsim/file_policy.go) và [`app_block.go`](../../internal/agentsim/app_block.go) đọc thứ tự xét chặn, ngoại lệ, loại trừ.
25. [`last_scan.go`](../../internal/agentmanagement/last_scan.go) đọc `apply`, `store`; [`quarantine_store.go`](../../internal/agentmanagement/quarantine_store.go) đọc `applyEvent`, `applyInventory`: mỗi tệp giữ tin mới nhất theo vị trí, mỗi phần bản kê sửa đúng khoảng mã của nó.
26. Agent: [`quarantine.go`](../../internal/agentsim/quarantine.go) đọc `isolate`, `recover` (ghi sổ trước khi đụng tới tệp); [`inventory.go`](../../internal/agentsim/inventory.go) đọc `splitInventory`.
27. [`quarantine_restore.go`](../../internal/agentmanagement/quarantine_restore.go) đọc `restore`; [`quarantine_exception.go`](../../internal/agentmanagement/quarantine_exception.go) đọc `rebuildExceptions`, `RemoveFileException`; [`quarantine_sweep.go`](../../internal/agentmanagement/quarantine_sweep.go) đọc `settle`: lệnh hỏng thì ngoại lệ được gỡ.
28. Agent: [`restore.go`](../../internal/agentsim/restore.go) đọc `openFolders`, `writeBack`: kiểm từng tầng thư mục để không bị dẫn sang chỗ khác.
29. Console: [`policy-list.tsx`](../../web/console/src/groups/policy-list.tsx), [`restore-dialog.tsx`](../../web/console/src/quarantine/restore-dialog.tsx), [`exceptions.tsx`](../../web/console/src/quarantine/exceptions.tsx).

### 3.5. Đợt 4: huỷ đăng ký và mã gỡ

30. [Migration 00027](../../internal/agentmanagement/migrations/00027_vong_doi_va_ma_go.sql) đọc năm bảng mới, và để ý không bảng nào giữ mã gỡ; [`lifecycle.go`](../../internal/contract/agentmanagementcontract/lifecycle.go) đọc các hằng thời gian và `CleanLifecycleReason`.
31. [`uninstallcodecontract.go`](../../internal/contract/uninstallcodecontract/uninstallcodecontract.go) đọc `New`, `Parse`, `Matches`: khuôn mã dùng chung cho hai bên, giờ hết hạn nằm ngay trong mã.
32. [`uninstall_code.go`](../../internal/agentmanagement/uninstall_code.go) đọc `IssueUninstallCode`, `issueCode`, `computeCode`: server ghi hồ sơ và kiểm toán xong mới trả mã; `codeAvailability` nói vì sao chưa lấy được mã.
33. Agent: [`uninstall_code.go`](../../internal/agentsim/uninstall_code.go) đọc `Authorize`, `matchCode`, `countCodeAttempt`, `lockLeft`: ghi lần thử xuống đĩa trước khi so, nên rút điện không xoá được số lần sai.
34. Cấp lại bí mật: `RotateUninstallSecret`, `startRotation` ở [`uninstall_code.go`](../../internal/agentmanagement/uninstall_code.go); `offerSecret`, `ReportUninstallSecret`, `assess` ở [`uninstall_delivery.go`](../../internal/agentmanagement/uninstall_delivery.go); `deliverUninstallSecret` ở [Agent Gateway](../../internal/agentgateway/uninstall_delivery.go); `secretDesk` ở [Agent](../../internal/agentsim/uninstall_delivery.go) và `droppedSecrets` ở [`uninstall_secret.go`](../../internal/agentsim/uninstall_secret.go). Agent chỉ bỏ bí mật cũ khi đang giữ đúng cái server nói là hiện tại.
35. Agent: [`uninstall.go`](../../internal/agentsim/uninstall.go) đọc `Remove`, `queueEvent`, `sendEvent`, `erase`: báo trước, xoá sau, và làm tiếp được nếu bị ngắt.
36. [`uninstall_report.go`](../../internal/agentmanagement/uninstall_report.go) đọc `recordUninstall`, `judgeUninstallCode` (năm kết luận), `auditUninstall`: kiểm toán hỏng thì vẫn áp, vì Agent đã gỡ rồi.
37. [`lifecycle_unenroll.go`](../../internal/agentmanagement/lifecycle_unenroll.go) đọc `unenroll`: một giao dịch đổi vòng đời, thu hồi chứng chỉ, kết thúc lệnh, đóng yêu cầu cài lại. Rồi [`session.go`](../../internal/agentmanagement/session.go) đọc nhánh `switch` của `OpenSession`, và [`revocation.go`](../../internal/agentgateway/revocation.go) đọc `closeReason`: chỉ nói `UNENROLLED` khi có bằng chứng.
38. Agent: [`ended.go`](../../internal/agentsim/ended.go) đọc `rememberEnd`, `endInstallation`: xoá khoá và hàng đợi, giữ bí mật mã gỡ; [`enroll.go`](../../internal/agentsim/enroll.go) đọc `Reenroll`: danh tính cũ chỉ mất khi đã có chứng chỉ mới.
39. Console: [`lifecycle.ts`](../../web/console/src/machines/lifecycle.ts) (câu chữ của từng tình trạng), [`lifecycle-dialogs.tsx`](../../web/console/src/machines/lifecycle-dialogs.tsx) (mã chỉ nằm trong state của hộp).

### 3.6. Bài kiểm thử

40. Lệnh: [`command_recovery_test.go`](../../test/integration/command_recovery_test.go) và [`command_restore_test.go`](../../test/integration/command_restore_test.go) dừng từng dịch vụ và khôi phục database; [`command_test.go`](../../internal/agentsim/command_test.go) kiểm phía Agent.
41. Nhóm và policy: [`group_tree_test.go`](../../test/integration/group_tree_test.go), [`group_policy_test.go`](../../test/integration/group_policy_test.go), [`policy_delivery_test.go`](../../test/integration/policy_delivery_test.go); [`schedule_test.go`](../../internal/agentsim/schedule_test.go) kiểm giờ quét.
42. Tệp cách ly: [`quarantine_scan_test.go`](../../test/integration/quarantine_scan_test.go), [`quarantine_restore_test.go`](../../test/integration/quarantine_restore_test.go), [`restore_test.go`](../../internal/agentsim/restore_test.go).
43. Huỷ đăng ký: [`unenroll_test.go`](../../test/integration/unenroll_test.go) đọc `TestUnenrollConcurrently`, `TestUnenrollNeedsAudit`; [`reinstall_test.go`](../../test/integration/reinstall_test.go) đọc `TestUnenrollRacesEnrollment`; [`session_ended_test.go`](../../test/integration/session_ended_test.go) chứng minh lùi đồng hồ hay mất hồ sơ không làm Agent xoá danh tính.
44. Mã gỡ: [`uninstall_report_test.go`](../../test/integration/uninstall_report_test.go) đọc `TestUninstallReportVerdicts`, `TestUninstallReportWithoutAudit`; [`uninstall_rotation_test.go`](../../test/integration/uninstall_rotation_test.go) đọc `TestUninstallSecretStaysSharedUnderLoss` (mất tin ngẫu nhiên); [`uninstall_leak_test.go`](../../test/integration/uninstall_leak_test.go) tìm bí mật và mã ở mọi nơi chúng không được có mặt.
45. Agent lúc gỡ: [`uninstall_test.go`](../../internal/agentsim/uninstall_test.go) đọc `TestUninstallResumesAfterACrash`, `TestUninstallWaitsAtMostThirtySeconds`; [`uninstall_code_test.go`](../../internal/agentsim/uninstall_code_test.go) đọc `TestFiveWrongCodesLockForFifteenMinutes`.
46. [`phase4.spec.ts`](../../web/console/tests/phase4.spec.ts) là bốn hành trình trên trình duyệt thật, mỗi đợt một hành trình.

## 4. Theo dấu kịch bản

### 4.1. Quét KT-05 từ lúc bấm tới lúc có kết quả

![Luồng lệnh quét: SOC tạo lệnh; Agent Management ghi lệnh và kiểm toán rồi báo; Agent Gateway lấy lệnh, đẩy xuống; Agent ghi sổ rồi mới quét; kết quả về qua agent.cmdresult.](04-lenh.svg)

| Bước | Lời gọi | Vào | Ra | Nhánh lỗi |
| --- | --- | --- | --- | --- |
| 1–2 | API Gateway → [`CreateScanCommands`](../../internal/agentmanagement/command_create.go) | Tối đa 100 bản cài, hạn, mã đợt | Mỗi bản cài một kết quả; lệnh và kiểm toán cùng giao dịch | Kiểm toán hỏng: không tạo lệnh nào. Gửi lại cùng mã đợt: trả lại câu trả lời cũ |
| 3–4 | [`publishAgentDownlink`](../../internal/agentmanagement/downlink.go) | Mã bản cài và loại thay đổi | Gateway đang giữ phiên được đánh thức | Mất thông báo: vòng 60 giây thấy cờ `commands_waiting` |
| 5–6 | [`FetchCommands`](../../internal/agentmanagement/command_fetch.go) | Cặp bản cài và phiên | Tối đa 20 lệnh, đổi sang Đã gửi | Mất câu trả lời: lệnh vẫn ở Đã gửi, lần sau gửi lại cùng mã |
| 7–8 | Agent: [`acceptCommand`](../../internal/agentsim/command_ledger.go) | Frame `Command` | Một dòng trong sổ lệnh trên đĩa | Mã đã có trong sổ: chỉ báo lại trạng thái, không quét lần hai |
| 9–10 | Agent → Agent Gateway → `agent.cmdresult` | Ảnh chụp trạng thái | `Ack` sau khi ghi bus | Mất `Ack`: gửi lại cùng số thứ tự. Quá 600 bản ghi mỗi phút: hẹn lại |
| 11–12 | [`commandResults.apply`](../../internal/agentmanagement/command_result.go) | Bản tin | Xong, số tệp, số phát hiện | PostgreSQL dừng: chờ, không bỏ tin. Tới ngược thứ tự: trạng thái cuối vẫn thắng |

### 4.2. Đổi lịch quét của một nhóm

![Luồng policy: Administrator xem trước ảnh hưởng rồi lưu; Agent Management ghi phiên bản và policy đích trong một giao dịch; Gateway lấy phần lệch; Agent áp rồi báo chuỗi băm.](04-policy.svg)

1. Trang **Nhóm** gửi thay đổi với `dry_run`. [`plan`](../../internal/agentmanagement/policy_plan.go) tính policy đích mới của mọi nhóm bên dưới và trả số nhóm, số Máy sẽ đổi.
2. Lưu thật mang số phiên bản đang xem và dấu của phần xem trước. Ai đó vừa lưu trước thì nhận `POLICY_VERSION_CONFLICT`; số nhóm bị ảnh hưởng vừa đổi thì nhận `POLICY_IMPACT_CHANGED`.
3. Một giao dịch ghi phiên bản, policy đích của từng nhóm và kiểm toán. Policy đích của một Máy là của nhóm chứa nó, nên chuyển Máy không phải tính lại gì.
4. Gateway chỉ xin những mục mà Agent đang dùng khác. Agent ghi xuống đĩa rồi mới báo chuỗi băm; mục nào hỏng thì giữ bản cũ của riêng mục đó.
5. Trạng thái **Đã áp dụng** là phép so hai chuỗi băm, không phải một dấu ai đó ghi lại. Khôi phục database về bản cũ thì hai chuỗi lệch nhau và server gửi lại.

### 4.3. Trả lại một tệp bị cách ly nhầm

![Luồng khôi phục tệp: lệnh và ngoại lệ ghi cùng giao dịch; Agent áp danh sách ngoại lệ trước rồi mới nhận lệnh khôi phục; lần quét sau tệp còn nguyên.](04-khoi-phuc-tep.svg)

Phần khó là **thứ tự**. Trả tệp về trước khi Agent biết tệp được phép thì bộ quét cách ly lại ngay. Vì vậy lệnh khôi phục chỉ gửi được khi chuỗi băm danh sách ngoại lệ Agent báo trùng với danh sách mới nhất của server. Lệnh hỏng, hết hạn hoặc bị huỷ thì một vòng quét gỡ ngoại lệ trong 30 giây.

### 4.4. Gỡ Agent trên một Máy đem thanh lý

![Luồng gỡ bằng mã: Administrator lấy mã; người ở Máy gõ mã; Agent tự kiểm, báo server rồi gỡ; Agent Management đối chiếu mã và sinh cảnh báo.](04-go-agent.svg)

| Bước | Việc | Nhánh lỗi |
| --- | --- | --- |
| 1–3 | Mã tính từ bí mật riêng của bản cài và giờ hết hạn. Server lưu giờ, người, lý do; không lưu mã | Agent chưa từng xác nhận đã lưu bí mật: không cấp mã, trang nói vì sao |
| 5–6 | Agent so phần xác thực, rồi so hạn với giờ của Máy | Sai 5 lần: khoá 15 phút, khởi động lại không xoá được |
| 7 | Tin gỡ mang giờ hết hạn của mã, chờ tối đa 30 giây | Không có mạng: vẫn gỡ. Trang ghi "chưa có xác nhận đã gỡ" mãi, không tự suy ra |
| 8 | Server tìm đúng mã đó trong hồ sơ | Hết hạn, đã bị huỷ, hoặc không có hồ sơ: cảnh báo mức Cao |

Đổi bí mật khi nghi lộ là chỗ hai bên dễ lệch nhau nhất. Bảng năm dòng ở [LLD 9.7 mục 6.1](../06-thiet-ke-chi-tiet/09-07-vong-doi-agent.md#61-hai-bí-mật-cùng-lúc) cho thấy vì sao mất mạng ở bước nào thì mã server đưa ra vẫn dùng được.

## 5. Chạy thử và đối chiếu

### 5.1. Chạy tay trên lab mới

Cần `make`, Docker có Compose v2, trình duyệt và hai cổng trống 8443, 443. Chạy từ gốc repo trong cùng cửa sổ Bash. Lệnh dưới dùng project riêng để không chạm vào volume của lab đang làm việc; mọi lab dùng chung dải mạng `ingress`, nên dừng lab khác trước. [Hướng dẫn lab](../../README.md)

```sh
export COMPOSE_PROJECT_NAME="edr-doc-phase4-$$"
make lab-up
scripts/compose.sh exec identity-access /app/edr-identity-access admin init --username admin
```

Lệnh cuối hỏi mật khẩu cho tài khoản `admin`: gõ tối thiểu 12 ký tự, chữ gõ không hiện ra. Dán riêng khối trên, nếu không dòng lệnh kế tiếp có thể bị nhận làm mật khẩu. Sau đó tạo nhóm, đặt một tệp bị coi là mã độc lên đĩa giả của KT-05, rồi cho Agent giữ phiên trong nền:

```sh
scripts/compose.sh exec -T agent-management /app/edr-agent-management group create --name "Kế toán"
token=$(scripts/compose.sh exec -T agent-management /app/edr-agent-management token create --group "Kế toán" --max-uses 1)
scripts/compose.sh run --rm -e EDR_AGENT_SIM_ENROLL_TOKEN="$token" agent-sim enroll
scripts/compose.sh run --rm -e EDR_AGENT_SIM_FILE_PATH='C:\KeToan\hoadon.dll' -e EDR_AGENT_SIM_FILE_CONTENT=hoadon \
  -e EDR_AGENT_SIM_FILE_DETECTION=LabTrojan agent-sim disk-put
scripts/compose.sh run -d --name "$COMPOSE_PROJECT_NAME-kt05" agent-sim session
```

Mở <https://localhost> (chứng chỉ lab tự ký nên trình duyệt cảnh báo) và đăng nhập. Làm lần lượt:

1. Trang **Máy**, mở KT-05, bấm **Quét ngay**. Trang chi tiết lệnh tự chuyển tới **Xong**. Quay lại KT-05: mục **Tệp cách ly** có `hoadon.dll`.
2. Bấm **Khôi phục** tệp đó, rồi quét lại: tệp không bị cách ly nữa, và mục **Ngoại lệ tệp** nói ai đã khôi phục.
3. Trang **Nhóm**, chọn Kế toán, đặt lịch quét. Trang Máy chuyển sang **Đã áp dụng** trong vài giây.
4. Ở KT-05, bấm **Lấy mã gỡ**, ghi lý do, chép mã. Đóng hộp rồi tải lại trang: không còn thấy mã.
5. Gõ mã ở "Máy". Lệnh dưới đọc mã từ bàn phím mà không in câu hỏi: màn hình đứng yên thì gõ mã rồi Enter. Agent đang chạy nền tự nhường cho nó:

```sh
scripts/compose.sh run --rm agent-sim uninstall
```

Kết quả là `uninstalled agent_id=… report=acked`, có thể là `report=session-ended` khi server xử lý xong trước. KT-05 rời danh sách Máy, vì mặc định chỉ có Máy đang quản lý. Chọn **Đã kết thúc** ở ô Vòng đời Agent rồi mở nó: mục **Huỷ đăng ký và gỡ** ghi "Đã gỡ lúc… bằng mã server đã cấp". Trang **Cảnh báo** có một dòng mức Thấp. Muốn thử gõ sai thì gõ vài mã bất kỳ trước; mỗi lần chạy lại lệnh khi đang khoá thì khoá lại đủ 15 phút.

Khi học xong, kiểm `echo "$COMPOSE_PROJECT_NAME"` vẫn in tên project tạm, rồi chạy `docker rm -f "$COMPOSE_PROJECT_NAME-kt05"`, `make lab-clean` và `unset COMPOSE_PROJECT_NAME token`.

### 5.2. Bộ kiểm thử có thể chạy lại

Cần Go theo [go.mod](../../go.mod), Node 24 và npm cho Console, Docker cho kiểm thử tích hợp và lab. Chỉ một lab chạy được tại một thời điểm.

| Lệnh | Kiểm điều gì ở Phase 4 | Kết quả mong đợi |
| --- | --- | --- |
| `make test` | Unit, hợp đồng và tích hợp, gồm các tệp ở mục 3.6 | Mọi gói `ok` |
| `make lab-smoke` | Quét theo lệnh và theo lịch, cách ly và khôi phục tệp, huỷ đăng ký, gỡ bằng mã, cấp lại bí mật; khôi phục database khi đang có đủ các thứ đó; tìm bí mật và mã trong log, bus, database | Mọi kiểm in ✔. Ghi dữ liệu thử vào project đang chọn |
| `make lab-console` | Playwright trên image thật, gồm bốn ca Phase 4 trong [`phase4.spec.ts`](../../web/console/tests/phase4.spec.ts) | Đủ ba vai trò, gồm Read-only bị từ chối và mã chỉ hiện một lần |
| `make lab-upgrade` | Nâng cấp từ cuối [Phase 3](../../scripts/lab-upgrade-phase4-dot1.sh), [Đợt 1](../../scripts/lab-upgrade-phase4-dot2.sh), [Đợt 2](../../scripts/lab-upgrade-phase4-dot3.sh), [Đợt 3](../../scripts/lab-upgrade-phase4-dot4.sh) lên bản hiện tại, kèm đường lùi | Agent bản cũ gửi được sự kiện sau từng bước; không Máy nào đổi nhóm |
| `make lab-events`, `scripts/lab-load.sh policy` | Bốn ngưỡng Q32 của [kế hoạch](../04-ke-hoach-trien-khai-backend-va-console.md#quyết-định-của-phase-4) | Số đo ở [ticket 40](../../.scratch/phase-4-policy-lenh/issues/40-nghiem-thu-dot-4-va-dong-phase-4.md) |
| `make check` | Toàn bộ CI | Chạy theo thứ tự của đích `check` trong Makefile |

**Giới hạn của bằng chứng.** Lab dùng Agent giả lập, chưa có EDR Agent Windows thật: nơi cất bí mật trên Máy, bộ gỡ của Windows và việc xoá khu cách ly thật chưa được thử. Kết quả từng lượt nghiệm thu nằm trong Comments của [ticket 12](../../.scratch/phase-4-policy-lenh/issues/12-nghiem-thu-dot-1.md), [ticket 25](../../.scratch/phase-4-policy-lenh/issues/25-nghiem-thu-dot-2.md), [ticket 33](../../.scratch/phase-4-policy-lenh/issues/33-nghiem-thu-dot-3.md) và [ticket 40](../../.scratch/phase-4-policy-lenh/issues/40-nghiem-thu-dot-4-va-dong-phase-4.md).

## 6. Phần nào chuyển sang phase sau?

- Phiên bản Agent đích, tải gói, cập nhật chữ ký mã độc: Phase 6. Mục policy mới thêm được mà không đổi khung.
- Gửi cảnh báo qua email và SIEM: Phase 5.
- Nằm ngoài phạm vi: cô lập máy, diệt tiến trình, cách ly một tệp từ xa, quét theo đường dẫn, dừng một lần quét đang chạy, bước nháp và phê duyệt cho policy.
- Chưa gán được phạm vi nhóm cho người dùng trên Console; mọi tài khoản đang thấy mọi nhóm.
- **Chưa có EDR Agent Windows thật.** Quy tắc phía Agent ở LLD 9.3 mục 7 và 24, LLD 9.4 mục 7, LLD 9.7 mục 3.3, 4.3, 5.1 mới được Agent giả lập kiểm qua hợp đồng công khai. Chỗ cần đối chiếu lại đầu tiên: ghi mã lệnh xuống đĩa trước khi chạy, tên thật của tệp, và nơi cất bí mật mã gỡ.

## 7. Tự kiểm tra

Trả lời được mà không mở lại tài liệu thì đã nắm phase này.

1. Gateway chết ngay sau khi lấy lệnh, trước khi đẩy xuống. Lệnh đang ở trạng thái nào, và ai gửi lại?
2. Vì sao huỷ được lệnh Chờ gửi mà không huỷ được lệnh Đã gửi, dù Máy đang tắt?
3. Agent báo Xong sau khi server đã ghi Không rõ kết quả. Trang hiện gì?
4. Database lùi về sáng nay. Vì sao Agent đang giữ policy mới hơn vẫn về đúng policy của bản sao, dù server không nhớ bản mới?
5. Nhóm Kế toán loại trừ `D:\SaoLuu`, nhóm con thêm `D:\Tam`. Máy ở nhóm con bỏ qua thư mục nào? Nhóm cha khoá mục đó thì sao?
6. Lệnh khôi phục đứng ở Chờ gửi dù Máy online. Kiểm chỗ nào trước?
7. Có người lùi đồng hồ Máy để dùng một mã gỡ đã hết hạn. Cái gì phát hiện, và khi nào thì không phát hiện được?
8. Vừa bấm Cấp lại bí mật thì Máy mất mạng một tuần. Trong tuần đó lấy mã gỡ có dùng được không? Vì sao?
9. Huỷ đăng ký KT-12 rồi mới gỡ phần mềm. Vì sao Console không bao giờ ghi Đã gỡ?
