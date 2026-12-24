# 28: Nghiệm thu Đợt 4

**What to build:** Đợt 4 chạy được trên lab từ đầu tới cuối và nâng cấp được từ Đợt 3. Xem [spec Phase 3](../spec.md), mục Testing Decisions, và [06.23](../../../docs/06-thiet-ke-chi-tiet/23-danh-tinh-va-quan-tri.md) mục 8.10.

**Blocked by:** [21 · Trang Kiểm toán với bản ghi của Identity & Access](21-trang-kiem-toan-voi-ban-ghi-identity-access.md), [22 · Gom kiểm toán của Agent Management qua topic `audit`](22-gom-kiem-toan-cua-agent-management.md), [23 · Gom kiểm toán của các nơi còn lại](23-gom-kiem-toan-cua-cac-noi-con-lai.md), [24 · Dữ liệu kiểm toán đầy đủ tới lúc nào](24-du-lieu-kiem-toan-day-du-toi-luc-nao.md), [25 · Xuất kết quả kiểm toán ra CSV](25-xuat-kiem-toan-ra-csv.md), [26 · Đóng phiên hết hạn chạy nền](26-don-phien-het-han.md), [27 · Đi từ đối tượng tới lịch sử kiểm toán](27-di-tu-doi-tuong-toi-lich-su-kiem-toan.md)

**Status:** ready-for-agent

- [ ] `make lab-console` có ca trang Kiểm toán: lọc, thao tác bị từ chối, xuất, người không phải Administrator.
- [ ] `make lab-upgrade` nâng từ Đợt 3: bản ghi cũ của sáu nơi có trên trang, mỗi ID một dòng.
- [ ] `make lab-smoke` kiểm quyền Redpanda trên topic `audit`.
- [ ] 04.3 mục 9.8 cập nhật dòng `Hiện trạng` và sơ đồ nếu có khung nét đứt thành thật.
- [ ] `make check` đạt.

## Comments

**24/12/2026** Chờ người dùng duyệt 06.23 mục 8. Duyệt xong đổi `Status` sang `ready-for-agent`.

**24/12/2026** **Đã chốt** (người dùng, 24/12/2026): duyệt 06.23 mục 8, bắt đầu viết mã.
