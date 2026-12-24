# 27: Đi từ đối tượng tới lịch sử kiểm toán

**What to build:** Từ cảnh báo, luật, Máy hoặc tài khoản, Administrator bấm một lần là thấy lịch sử thao tác trên đối tượng đó. Xem việc 3.5 của [kế hoạch](../../../docs/04-ke-hoach-trien-khai-backend-va-console.md) và [06.23](../../../docs/06-thiet-ke-chi-tiet/23-danh-tinh-va-quan-tri.md) mục 8.7.

**Blocked by:** [23 · Gom kiểm toán của các nơi còn lại](23-gom-kiem-toan-cua-cac-noi-con-lai.md)

**Status:** resolved

- [x] Liên kết **Lịch sử kiểm toán** ở trang chi tiết cảnh báo, luật, Máy và dòng người dùng, lọc theo đối tượng và 365 ngày.
- [x] SOC Analyst và Read-only không thấy liên kết.
- [x] Đổi trạng thái một cảnh báo rồi bấm liên kết thấy lượt đổi.

## Comments

**24/12/2026** Chờ người dùng duyệt 06.23 mục 8. Duyệt xong đổi `Status` sang `ready-for-agent`.

**24/12/2026** **Đã chốt** (người dùng, 24/12/2026): duyệt 06.23 mục 8, bắt đầu viết mã.

**24/12/2026** Đã làm xong. `web/console/src/audit/history-link.tsx`, đặt ở bốn chỗ; Máy lọc theo Agent ID của bản cài hiện hành. Bằng chứng:

- Playwright (bản build): Administrator thấy liên kết với đúng `object_type`, `object_id`, `from` lùi 365 ngày ở cả bốn chỗ; SOC Analyst, Read-only không thấy. 107 ca đạt.
- `make lab-console` (16 ca đạt): SOC Analyst đổi trạng thái cảnh báo certutil, Administrator bấm liên kết từ cảnh báo đó thấy `alert.set_status` của `p3-soc`.
