# 24: Dữ liệu kiểm toán đầy đủ tới lúc nào

**What to build:** Trang Kiểm toán cho biết dữ liệu đầy đủ tới lúc nào và nơi nào đang trễ, để Administrator không hiểu "chưa tới" là "không có". Xem [spec Phase 3](../spec.md), nhu cầu 68, và [06.23](../../../docs/06-thiet-ke-chi-tiet/23-danh-tinh-va-quan-tri.md) mục 8.5.

**Blocked by:** [23 · Gom kiểm toán của các nơi còn lại](23-gom-kiem-toan-cua-cac-noi-con-lai.md)

**Status:** ready-for-agent

- [ ] Bốn service gửi bản tin `watermark` mỗi 10 giây; Identity & Access giữ mốc ở `audit_source`.
- [ ] Một giao dịch ghi còn mở giữ `complete_until` không vượt giờ nó bắt đầu.
- [ ] Nơi im quá 60 giây hoặc mốc tụt quá 60 giây hiện đang trễ; thử bằng đồng hồ tiêm vào. Nơi chưa gửi mốc nào hiện "chưa nhận".
- [ ] Trang hiện dòng **Đầy đủ tới** và ghi rõ bản ghi của công cụ DLQ tới sau mỗi lần chạy lệnh.

## Comments

**24/12/2026** Chờ người dùng duyệt 06.23 mục 8. Duyệt xong đổi `Status` sang `ready-for-agent`.

**24/12/2026** **Đã chốt** (người dùng, 24/12/2026): duyệt 06.23 mục 8, bắt đầu viết mã.
