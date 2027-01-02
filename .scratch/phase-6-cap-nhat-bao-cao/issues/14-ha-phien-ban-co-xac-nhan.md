# 14: Hạ phiên bản chỉ khi có xác nhận

**What to build:** Administrator đưa nhóm Kế toán từ 1.1 về 1.0 sau khi xác nhận. Không có xác nhận đó thì không Máy nào tự hạ, dù bị chuyển nhóm hay server khôi phục từ bản sao cũ. Xem [spec Phase 6](../spec.md), nhu cầu 28–30, và [06.21 mục 10](../../../docs/06-thiet-ke-chi-tiet/21-nang-cap-agent.md#10-hạ-phiên-bản-và-khôi-phục-database).

**Blocked by:** [10 · KT-05 tự lên phiên bản mới](10-kt-05-len-phien-ban-moi.md), [12 · Bản lỗi tự quay về bản cũ](12-ban-loi-tu-quay-ve.md), [13 · Server tự ngừng một phiên bản lỗi](13-tu-ngung-phien-ban-loi.md)

**Status:** resolved

- [x] Trang nói rõ đây là hạ phiên bản và số Máy bị ảnh hưởng trước khi cho xác nhận.
- [x] Xác nhận hạ một nhóm thì nhóm đó về 1.0, nhóm khác không đổi.
- [x] Chuyển Máy đang chạy 1.1 sang nhóm có đích 1.0: giữ 1.1, hiện "Cao hơn đích".
- [x] Khôi phục database về lúc đích còn là 1.0: không Máy nào hạ, kể cả sau khi mở khoá nâng cấp (ticket 13). Lệnh `command restored` xoá mọi dấu xác nhận hạ trong bản sao. Xác nhận hạ trong lúc khoá thì Máy hạ sau khi mở khoá.
- [x] Quay về một phiên bản policy cũ có đích thấp hơn thì không Máy nào hạ nếu lần quay về đó không kèm xác nhận.
- [x] Đồng hồ server sai chỉ được dẫn tới không hạ, không bao giờ dẫn tới tự hạ. Đồng hồ đúng lại rồi thì lần xác nhận kế tiếp có hiệu lực ngay, không bị vòng quét xoá mất.
- [x] Máy có đĩa bị trả về 1.1 sau mỗi lần bật thì hạ lại mỗi lần, không bị ghi Lỗi. Đã chấp nhận ở 06.21 mục 10.
- [x] Xác nhận gắn với đúng phiên bản được chọn, không dùng lại được cho lần sau. Nhóm đã có thêm Máy so với lúc xem thì server từ chối và trang hiện số mới, kể cả khi Máy đang chuyển hay đăng ký vào đúng lúc lưu; Máy sẵn trong nhóm vừa lên bản cao thì không bị từ chối.

**Kết quả (30/12/2026):** Administrator hạ phiên bản Agent của một nhóm bằng hộp xác nhận ở trang Nhóm, khi lưu đích, khi quay về một phiên bản policy cũ, hay bằng nút **Hạ các Máy này**. Phần server ở `internal/agentmanagement/upgrade_downgrade.go` và `upgrade_clock.go`; trang ở `web/console/src/groups/`. Không thêm migration.

Bài thử cho từng tiêu chí, theo thứ tự ở trên. Bài Go ở `test/integration/agent_upgrade_downgrade_test.go`, bài trang ở `web/console/tests/agent-version.spec.ts`.

1. Bài trang "đặt đích thấp hơn: hộp nói rõ đây là hạ phiên bản và số Máy…" và "Máy cao hơn đích của chính nhóm…".
2. `TestConfirmedDowngradeReachesOnlyThatBranch`.
3. `TestMachinesThatArriveLaterKeepTheirVersion`, gồm cả nhóm được dời và Máy đăng ký.
4. `TestRestoredDatabaseForgetsEveryDowngradeConfirmation`.
5. `TestRestoringAPolicyVersionDowngradesOnlyWithItsOwnConfirmation`.
6. `TestWrongServerClockOnlyEverPreventsADowngrade`.
7. `TestDowngradeRepeatsOnAMachineWhoseDiskIsRolledBack`.
8. `TestConfirmationIsRefusedWhenTheGroupHasGrown`, `TestArrivalsDuringAConfirmationKeepTheirVersion`, và bài trang "nhóm vừa thêm Máy lúc lưu…".

**Người viết tự chốt** (tự duyệt, 30/12/2026), đã ghi ở 06.21: xác nhận cần chính yêu cầu nêu phiên bản và không được ở dưới ổ khoá; một lần lưu vừa khoá vừa xác nhận thì dấu tới cả nhóm vừa mất đích riêng; lỗi của việc sửa mốc giờ không đếm lại 30 phút im lặng.

**Để lại cho [ticket 35](35-nang-cap-va-khoi-phuc.md):**

- Chưa dựng lab nào. Ca 29 và ca đầu của ca 31 ở 06.21 mục 18 ghi `lab-smoke` mà script chưa có bước hạ phiên bản (06.21 việc mở 7).
- Diễn tập lab còn ca 31, 31h, 31i và 31n, như ticket 13 đã ghi.
- Thứ tự nâng: Agent Management trước API Gateway và Web Console. Agent Management bản cũ bỏ qua hai trường xác nhận, nên lưu vẫn báo thành công mà không Máy nào hạ.
- Agent giả lập không chạy tiếp được sau khi cả tệp trạng thái bị trả về bản cũ: hàng đợi lùi theo nên server từ chối phiên ("vượt số đã cấp"). Diễn tập đĩa bị trả về thì chỉ trả thư mục `-upgrade`.
