# 02: Dòng CEF có tên Máy và giá trị IoC

**What to build:** SOC Analyst xuất cảnh báo ra CEF và thấy số Máy, tối đa 10 tên Máy, cùng giá trị IoC đầy đủ. Hàm dựng CEF chuyển từ Alert Management sang gói dùng chung, để ticket 06 gửi SIEM bằng đúng hàm đó. Xem [spec Phase 5](../spec.md), nhu cầu 12–14, mục SIEM, điểm (a) và (b).

**Blocked by:** [01 · LLD Integration Service và gửi SIEM](01-lld-integration-service-va-siem.md)

**Status:** ready-for-agent

- [ ] Cảnh báo trên 3 Máy ra đủ 3 tên. Trên 15 Máy ra 10 tên, còn số Máy vẫn là 15.
- [ ] Cảnh báo IoC có giá trị IoC đầy đủ.
- [ ] Người giới hạn nhóm xuất tệp thì số Máy và tên Máy chỉ gồm Máy họ được xem.
- [ ] Tệp xuất vẫn có trạng thái xử lý và không có ID bản tin, vì mỗi dòng là cả cảnh báo. Hàm dùng chung dựng được cả dòng gửi SIEM, có ID bản tin và không có trạng thái (Q5, Q31).
- [ ] Dòng dài quá trần thì bỏ trường theo thứ tự LLD đã chốt. Không cắt giữa một ký tự, không làm hỏng trường còn lại.
- [ ] Tên luật có tiếng Việt, gạch đứng, dấu bằng, xuống dòng hay ký tự điều khiển không tạo thêm được trường hay dòng nào.
- [ ] Linter ranh giới container vẫn đạt và không có ngoại lệ mới.
- [ ] Đổi cùng mã: bộ mẫu CEF và README của nó, [06.19](../../../docs/06-thiet-ke-chi-tiet/19-alert-management.md) mục 7.
