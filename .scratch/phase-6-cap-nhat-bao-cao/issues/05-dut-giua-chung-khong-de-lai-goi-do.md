# 05: Đứt giữa chừng không để lại gói dở

**What to build:** Mạng đứt, trình duyệt tắt, đĩa đầy hay Update Service bị giết giữa lúc nhập: Administrator chọn lại tệp là gửi tiếp, và kho không bao giờ có gói dở. Kho và database lệch nhau thì tự khớp lại. Xem [spec Phase 6](../spec.md), nhu cầu 1, 5, ca bắt buộc "Đứt giữa lúc tải lên; đĩa đầy; giết Update Service".

**Blocked by:** [04 · Nhập gói bằng tệp](04-nhap-goi-bang-tep.md)

**Status:** resolved

- [x] Gửi tiếp từ chỗ dừng sau khi mất mạng, và sau khi hết phiên rồi đăng nhập lại.
- [x] Lượt bỏ dở quá 2 giờ tự huỷ và trả lại chỗ trên đĩa.
- [x] Giết Update Service ở từng bước nhận, kiểm, đưa vào kho: xong đúng một gói, đúng một bản ghi kiểm toán.
- [x] Đĩa đầy thì báo rõ; dọn xong gửi tiếp được. Nhập không làm đĩa của các service khác cạn.
- [x] Mất tệp trong kho thì gói hiện "Thiếu tệp", nhập lại đúng tệp cũ là dùng được.
- [x] Khôi phục database của Update Service về trước lúc nhập và về trước lúc xoá: kho và database khớp lại, không mất gói nào còn tệp.
- [x] Chép bản sao lưu vào kho khi service đang chạy: không tệp nào bị xoá hay dời khi mới chép dở, đủ tệp thì gói trở lại.
- [x] Một thư mục lạ hoặc không đọc được trong kho không làm kẹt việc nhập gói cùng phiên bản.

**Kết quả (30/12/2026):** Nhập gói bị dừng ở bất cứ bước nào cũng không để lại gói dở, và kho với database tự khớp lại trong khoảng một phút. Soát kho ở `internal/updateservice/sweep.go` và `adopt.go`, thiết kế ở [06.20 mục 6.2, 7.1, 7.4](../../../docs/06-thiet-ke-chi-tiet/20-update-service.md). Không tuyến, thông điệp, bảng hay phần Console nào đổi. Các bài thử dưới đây ở `test/integration/updateservice`, chạy với PostgreSQL thật và thư mục thật.

- Gửi tiếp: mất mạng đã có bài thử trình duyệt của ticket 04; hết phiên là `TestUploadSurvivesALostSession`; dừng Identity & Access là `TestUploadWaitsForIdentityAccess`; dừng PostgreSQL và Redpanda là `TestUnfinishedUploadSurvivesStoppedStores`.
- Quá 2 giờ: `TestIdleUploadExpires`, theo đồng hồ tiêm vào.
- Giết ở từng bước: `TestKilledServiceFinishesTheJobAfterRestart` gửi `SIGKILL` cho một tiến trình thật trước từng thao tác ghi đĩa, trước từng câu sửa database và quanh từng commit, trong bảy tình huống. `TestLostCommitAnswerDoesNotRepeatTheJob` cắt kết nối trước và sau từng commit. `TestFileDamagedWhileTheServiceIsDown` làm hỏng tệp trong lúc dừng.
- Đĩa đầy: `TestFullDiskPausesTheUpload` chạy binary thật trên một `tmpfs` nhỏ.
- Mất tệp: `TestLostVolumeComesBack`, `TestUnreadableFileIsReplacedByReimport`.
- Khôi phục: `TestRestoredDatabaseMatchesTheStore` có bảy ca, mỗi ca chạy khi dịch vụ dừng và khi đang chạy; `TestRestoredVolumeMatchesTheDatabase`.
- Chép vào khi đang chạy: `TestOperatorCopiesAPackageFileByFile`, `TestSecondCopyOfAUsablePackageIsLeftUntilWhole`, `TestDirectoriesCopiedInByRoot`.
- Thư mục lạ: `TestUnknownDirectoryDoesNotBlockImport` có bảy loại; `TestOneBadPackageDoesNotStopTheSweep`.

Chưa chạy, vì lab trên máy này đang được dùng cho việc khác: ca 27 của 06.20 mục 15 (còn cần đường tải của ticket 37), và `scripts/lab-restore.sh` với `EDR_RESTORE_SERVICE=update-service`.
