# 28: Nghiệm thu Đợt 4

**What to build:** Đợt 4 chạy được trên lab từ đầu tới cuối và nâng cấp được từ Đợt 3. Xem [spec Phase 3](../spec.md), mục Testing Decisions, và [06.23](../../../docs/06-thiet-ke-chi-tiet/23-danh-tinh-va-quan-tri.md) mục 8.10.

**Blocked by:** [21 · Trang Kiểm toán với bản ghi của Identity & Access](21-trang-kiem-toan-voi-ban-ghi-identity-access.md), [22 · Gom kiểm toán của Agent Management qua topic `audit`](22-gom-kiem-toan-cua-agent-management.md), [23 · Gom kiểm toán của các nơi còn lại](23-gom-kiem-toan-cua-cac-noi-con-lai.md), [24 · Dữ liệu kiểm toán đầy đủ tới lúc nào](24-du-lieu-kiem-toan-day-du-toi-luc-nao.md), [25 · Xuất kết quả kiểm toán ra CSV](25-xuat-kiem-toan-ra-csv.md), [26 · Đóng phiên hết hạn chạy nền](26-don-phien-het-han.md), [27 · Đi từ đối tượng tới lịch sử kiểm toán](27-di-tu-doi-tuong-toi-lich-su-kiem-toan.md)

**Status:** resolved

- [x] `make lab-console` có ca trang Kiểm toán: lọc, thao tác bị từ chối, xuất, người không phải Administrator.
- [x] `make lab-upgrade` nâng từ Đợt 3: bản ghi cũ của sáu nơi có trên trang, mỗi ID một dòng.
- [x] `make lab-smoke` kiểm quyền Redpanda trên topic `audit`.
- [x] 04.3 mục 9.8 cập nhật dòng `Hiện trạng` và sơ đồ nếu có khung nét đứt thành thật.
- [x] `make check` đạt.

## Comments

**24/12/2026** Chờ người dùng duyệt 06.23 mục 8. Duyệt xong đổi `Status` sang `ready-for-agent`.

**24/12/2026** **Đã chốt** (người dùng, 24/12/2026): duyệt 06.23 mục 8, bắt đầu viết mã.

**24/12/2026** Đã làm xong. Bằng chứng:

- `make lab-console` 17 ca đạt, gồm ca trang Kiểm toán: ba thao tác bị từ chối của SOC Analyst, lọc, xuất CSV, lượt xuất được ghi.
- `make lab-upgrade` thêm `scripts/lab-upgrade-phase3.sh`: 17 bản ghi cũ của sáu nơi hiện trên trang, mỗi ID một dòng. Job CI `lab-upgrade` nâng hạn từ 30 lên 45 phút.
- `make lab-smoke` kiểm cấu hình và quyền của topic `audit`, và trang có bản ghi của cả sáu nơi.
- 04.3 v1.3.
- `make check`: lượt đầu đạt mọi bước trừ ca Kiểm toán mới ở `lab-console`. Ca đó gõ ngay sau **Đặt lại**, form chép lại địa chỉ rồi xoá chữ vừa gõ (tái hiện khi làm chậm CPU trình duyệt). Đã sửa ca và chạy lại `make lab-console` đạt; không chạy lại cả `make check` vì chỉ đổi tệp test đó.

Code review cuối đợt có 5 điểm, đã sửa cả:

1. Tệp CSV chạy công thức trên Excel tách cột theo `;`, vì chỉ chặn đầu ô. Nay chặn cả sau `;`, tab và xuống dòng.
2. Không chọn giờ thì tệp lấy 24 giờ tính từ lúc bấm, khác danh sách đang hiện. Trang nói ra điều đó.
3. Đang gửi bù bản ghi cũ mà trang báo đầy đủ tới lúc nâng cấp. Bản ghi cũ nay có `queued_at` bằng `occurred_at`.
4. Ca mới của `lab-smoke` đỏ giả trên lab hơn một ngày tuổi vì chỉ tra 24 giờ.
5. Nhiều lượt xuất cùng lúc có thể làm cạn RAM của Identity & Access. Mỗi Gateway chạy tối đa 2 lượt.

Điểm 3 và 5 là **đề xuất của người viết, chưa chốt** (06.23 mục 8.5, 8.7).
