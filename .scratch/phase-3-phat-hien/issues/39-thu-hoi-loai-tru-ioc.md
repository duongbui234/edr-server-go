# 39: Thu hồi, loại trừ IoC và xoá danh sách

**What to build:** SOC Analyst tắt được một IoC báo nhầm: **thu hồi** khi bản này sai, **loại trừ** khi giá trị đó không bao giờ là dấu hiệu xấu với tổ chức. Xem [spec Phase 3](../spec.md), nhu cầu 81 và 82, và [06.17](../../../docs/06-thiet-ke-chi-tiet/17-ioc.md) mục 3.4, 7, 8, 9.

**Blocked by:** [38 · Nhập danh sách IoC từ tệp CSV](38-nhap-danh-sach-ioc.md)

**Status:** resolved

- [x] Thu hồi có tác dụng ở mọi danh sách đang có giá trị đó, bắt buộc ghi lý do.
- [x] Nhập lại tệp vẫn có giá trị đã thu hồi thì nó có hiệu lực lại, và kết quả kiểm nói trước có bao nhiêu.
- [x] Giá trị bị loại trừ không có hiệu lực dù danh sách nào có nó, kể cả danh sách nhập sau. Bỏ loại trừ thì có hiệu lực lại.
- [x] Xoá được cả danh sách, kèm lý do; giá trị còn ở danh sách khác vẫn có hiệu lực.
- [x] Hộp thoại đặt thu hồi và loại trừ cạnh nhau, mỗi lựa chọn một câu giải thích.
- [x] Tập IoC đang hiệu lực đúng sau từng bước của chuỗi nhập, thu hồi, nhập lại, loại trừ, bỏ loại trừ, xoá.
- [x] IoC hết hạn quá 30 ngày được dọn; danh sách rỗng vẫn giữ.
- [x] Mỗi thao tác có bản ghi kiểm toán kèm lý do; Read-only nhận 403.

## Comments

24/12/2026, xong. Bằng chứng: test tích hợp ở `test/integration/detectionengine/ioc_test.go` (thu hồi trên hai danh sách, loại trừ trước khi nhập, xoá danh sách, chuỗi sáu thao tác, quyền và lý do, lượt dọn), test của API Gateway và Identity & Access, `web/console/tests/ioc.spec.ts`. Đối chiếu với sự kiện chưa có: ticket 40.

25/12/2026, **đã chốt** (người dùng, 25/12/2026) cả bốn đề xuất của ticket này ở 06.17: lý do khi bỏ loại trừ, `IOC_NOT_FOUND` khi không còn gì để thu hồi, chia trang danh sách loại trừ, tên `AddIocExclusionResponse`.
