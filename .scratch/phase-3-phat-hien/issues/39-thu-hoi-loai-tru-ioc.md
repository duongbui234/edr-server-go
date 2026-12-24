# 39: Thu hồi, loại trừ IoC và xoá danh sách

**What to build:** SOC Analyst tắt được một IoC báo nhầm: **thu hồi** khi bản này sai, **loại trừ** khi giá trị đó không bao giờ là dấu hiệu xấu với tổ chức. Xem [spec Phase 3](../spec.md), nhu cầu 81 và 82, và [06.17](../../../docs/06-thiet-ke-chi-tiet/17-ioc.md) mục 3.4, 7, 8, 9.

**Blocked by:** [38 · Nhập danh sách IoC từ tệp CSV](38-nhap-danh-sach-ioc.md)

**Status:** ready-for-agent

- [ ] Thu hồi có tác dụng ở mọi danh sách đang có giá trị đó, bắt buộc ghi lý do.
- [ ] Nhập lại tệp vẫn có giá trị đã thu hồi thì nó có hiệu lực lại, và kết quả kiểm nói trước có bao nhiêu.
- [ ] Giá trị bị loại trừ không có hiệu lực dù danh sách nào có nó, kể cả danh sách nhập sau. Bỏ loại trừ thì có hiệu lực lại.
- [ ] Xoá được cả danh sách, kèm lý do; giá trị còn ở danh sách khác vẫn có hiệu lực.
- [ ] Hộp thoại đặt thu hồi và loại trừ cạnh nhau, mỗi lựa chọn một câu giải thích.
- [ ] Tập IoC đang hiệu lực đúng sau từng bước của chuỗi nhập, thu hồi, nhập lại, loại trừ, bỏ loại trừ, xoá.
- [ ] IoC hết hạn quá 30 ngày được dọn; danh sách rỗng vẫn giữ.
- [ ] Mỗi thao tác có bản ghi kiểm toán kèm lý do; Read-only nhận 403.
