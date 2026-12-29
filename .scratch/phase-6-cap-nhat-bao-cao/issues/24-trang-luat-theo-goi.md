# 24: Trang Luật theo gói, nhân bản và gỡ gói

**What to build:** Trang Luật cho biết luật thuộc gói nào, phiên bản nào và lọc theo gói. SOC Analyst nhân bản một luật trong gói để sửa. Administrator gỡ cả gói bằng một thao tác. Xem [spec Phase 6](../spec.md), nhu cầu 54–56.

**Blocked by:** [07 · Xoá gói không dùng nữa](07-xoa-goi.md), [22 · Xem trước rồi áp dụng gói luật](22-xem-truoc-va-ap-dung-goi-luat.md)

**Status:** ready-for-agent

Thiết kế: [06.16](../../../docs/06-thiet-ke-chi-tiet/16-detection-engine-va-luat.md) mục 23, 24.2, 24.3, 25. Ca kiểm thử của ticket này: các dòng ghi 24 ở mục 28.

- [ ] Không sửa thẳng được luật trong gói; nhân bản ra luật của SOC, và lần nhập sau không đụng tới bản đó.
- [ ] SOC Analyst đổi được chế độ của luật trong gói; Read-only thì không.
- [ ] Gỡ gói thì mọi luật của nó Tạm dừng, và tệp gói tự rời kho của Update Service.
- [ ] Gỡ được cả gói đang chờ xem trước và gói bị từ chối.
- [ ] Gỡ một gói rồi nhập lại ngay thì gói vẫn còn và được xem trước lại.
- [ ] Trang Luật phân trang, tìm theo tên. Mở được với 10.000 luật, mỗi trang dưới 2 giây.
- [ ] Luật Nháp không còn trong gói mặc định không liệt kê; trang ghi số lượng và có nút hiện ra.
