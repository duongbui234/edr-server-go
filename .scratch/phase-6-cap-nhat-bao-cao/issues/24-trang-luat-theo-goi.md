# 24: Trang Luật theo gói, nhân bản và gỡ gói

**What to build:** Trang Luật cho biết luật thuộc gói nào, phiên bản nào và lọc theo gói. SOC Analyst nhân bản một luật trong gói để sửa. Administrator gỡ cả gói bằng một thao tác. Xem [spec Phase 6](../spec.md), nhu cầu 54–56.

**Blocked by:** [07 · Xoá gói không dùng nữa](07-xoa-goi.md), [22 · Xem trước rồi áp dụng gói luật](22-xem-truoc-va-ap-dung-goi-luat.md)

**Status:** ready-for-agent

- [ ] Không sửa thẳng được luật trong gói; nhân bản ra luật của SOC, và lần nhập sau không đụng tới bản đó.
- [ ] SOC Analyst đổi được chế độ của luật trong gói; Read-only thì không.
- [ ] Gỡ gói thì mọi luật của nó Tạm dừng, và tệp gói tự rời kho của Update Service.
- [ ] Gỡ được cả gói đang chờ xem trước và gói bị từ chối.
- [ ] Gỡ một gói rồi nhập lại ngay thì gói vẫn còn và được xem trước lại.
