# 04: Nhập gói bằng tệp

**What to build:** Administrator chọn một tệp gói, thấy tiến độ, và vài giây sau gói nằm trong kho. Gói không đúng thì bị từ chối kèm lý do ngay sau phần đầu tiên. Xem [spec Phase 6](../spec.md), nhu cầu 1–6, 8, 13, 14, mục Gói và chữ ký số.

**Blocked by:** [02 · Công cụ đóng gói và ký](02-cong-cu-ky-goi.md), [03 · Trang Gói cập nhật](03-trang-goi-cap-nhat.md)

**Status:** resolved

- [x] Trước khi gửi hết tệp đã thấy loại gói, phiên bản, giờ phát hành, cỡ. Huỷ được giữa chừng.
- [x] Gói bị sửa, ký bằng khoá lạ, sai loại, sai cỡ, cần server mới hơn: mỗi ca một lý do riêng trên Console, có kiểm toán, kho không đổi.
- [x] Nhập lại đúng gói đang có thì báo đã có và không sinh bản thứ hai.
- [x] Cùng số phiên bản mà nội dung khác thì bị từ chối, kể cả khi bản cũ đã xoá.
- [x] Quá số gói cho phép của một loại thì được nhắc xoá bớt.
- [x] API Gateway không giữ trọn tệp trong bộ nhớ và không ghi ra đĩa. Có số đo bộ nhớ khi nhập gói 1 GB.
- [x] SOC Analyst, Read-only và Administrator bị giới hạn nhóm gọi thẳng API thì bị từ chối, có kiểm toán.

**Kết quả (30/12/2026):** Administrator nhập được gói bằng tệp trên trang Gói cập nhật; gói sai bị từ chối kèm lý do và có kiểm toán. Mã ở `internal/updateservice` (migration `00002_luot_tai_len.sql`), `internal/apigateway/package_uploads.go` và `web/console/src/packages`; gói thử của lab đóng bằng service `package-tool`.

- `make check-fast` đạt. `make console-check` đạt (432 ca Vitest, 386 ca Playwright). `go test -race` của `test/integration/updateservice` và `test/integration/identityaccess` đạt, cùng unit test của `internal/apigateway`, `internal/updateservice`, `internal/identityaccess` và `internal/contract` với `-race`.
- Hai ca Phase 6 của `web/console/tests/phase6.spec.ts` đạt trên lab `edr-t04` dựng sạch (chỉ API Gateway, Identity & Access, Update Service và phụ thuộc): kho trống, gói tốt, gói sai khoá, mất mạng rồi gửi tiếp, xem bằng Read-only. Chưa chạy trọn `make lab-console`, `make lab-smoke` hay CI cho bản này.
- Xem trước và huỷ: `packages.spec.ts` (server giả) và test tích hợp huỷ ở Update Service.
- Từ chối gói: `TestRejectedPackageLeavesTheStoreAlone` kiểm mã lý do, một bản ghi kiểm toán và kho giữ nguyên. Sửa tệp ra `PACKAGE_HASH_MISMATCH`; khoá lạ ra `PACKAGE_SIGNATURE`, và sửa manifest cũng ra mã này vì server không phân biệt được hai việc đó.
- Phiên bản dùng lại sau khi xoá: kiểm bằng cách giả việc xoá trong database của test; tuyến xoá thật ở ticket 07.
- Quá số gói: Console nhắc xoá bớt, nhưng nút xoá tới ticket 07 mới có; việc gỡ gói luật trên trang Luật thuộc ticket sau.
- Bộ nhớ khi nhập gói 1.073.741.997 byte trên lab (gửi 6,3 giây, kiểm 0,8 giây): API Gateway RSS 21,5 MiB, đỉnh 68,0 MiB, `io.stat` trống trước và sau (không ghi đĩa); Update Service RSS 27,6 MiB, đỉnh 90,0 MiB, ghi 1.073.774.592 byte vào kho. `memory.peak` của cgroup Update Service là 1.100 MiB vì tính cả page cache của tệp vừa ghi.
- Ca SOC Analyst, Read-only và Administrator bị giới hạn nhóm: `TestOnlyFullScopeAdministratorImports`, gồm cả CSRF sai.

Để lại cho ticket khác: hạn 2 giờ, soát kho và thử giết tiến trình (05), Agent tải gói từ kho (37), gỡ khoá (06), xoá gói và báo Agent Management (07), giao gói luật (22).
