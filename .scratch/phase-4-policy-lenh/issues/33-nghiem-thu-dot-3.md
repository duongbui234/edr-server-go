# 33: Nghiệm thu Đợt 3

**What to build:** Đợt 3 chạy được trên lab từ đầu tới cuối và nâng cấp được từ Đợt 2. Xem [spec Phase 4](../spec.md), mục Testing Decisions.

**Blocked by:** [30 · Bản kê tự sửa danh sách tệp cách ly](30-ban-ke-tu-sua-danh-sach.md), [32 · Xem và gỡ ngoại lệ tệp](32-xem-va-go-ngoai-le-tep.md)

**Status:** resolved

- [x] `make lab-smoke` có ca cách ly, khôi phục và quét lại.
- [x] `make lab-console` có ca loại trừ sai định dạng, chặn ứng dụng, khôi phục từ cảnh báo, gỡ ngoại lệ và Read-only.
- [x] `make lab-upgrade` nâng từ Đợt 2: lịch quét đang có không đổi, Agent bản cũ vẫn gửi được sự kiện cách ly. Đã thử đường lùi.
- [x] Khôi phục database về trước khi tạo ngoại lệ: danh sách và ngoại lệ về đúng theo LLD.
- [x] 04.3 mục 9.4 cập nhật dòng `Hiện trạng`, và sơ đồ nếu có khung nét đứt thành thật.
- [x] Code review cả đợt theo `CODING_STANDARDS.md`; điểm phát hiện được sửa hoặc ghi lý do.
- [x] `make check` đạt.

## Kết quả nghiệm thu, 26/12/2026

Mọi bước của `make check` đạt trên CI của PR #22, commit `6900ab1` (16/16 việc). Trên máy của người dùng chạy riêng từng bước:

| Bước | Kết quả |
| --- | --- |
| `make check-fast` | Đạt |
| Bài tích hợp về cách ly, khôi phục, lần quét, danh sách nhóm, danh sách Máy | Đạt, phần cách ly và quét chạy với `-race` |
| Console | 281 bài Vitest, và 112 bài trình duyệt của bốn trang có sửa. Hai bài mới đỏ ở lượt đầu vì tìm nhầm ô, sửa bài rồi đạt |
| `lab-smoke` | Đạt, có ca hai danh sách, cách ly, khôi phục, quét lại, chương trình bị chặn, và khôi phục database với `cancel`. Lượt đầu đỏ hai ca đếm khoảng chặn: script coi cả lab chỉ có một khoảng, nay Máy có tệp khôi phục cũng có khoảng của nó |
| `lab-console` | Lượt đủ: 15 ca đạt, một ca Phase 2 đỏ kéo theo 6 ca không chạy, vì ca đó so loại sự kiện với một danh sách viết cứng còn thiếu "Bản kê cách ly". Sửa bài thử, chạy lại cả nhóm Phase 2: 7/7 |
| `lab-upgrade-phase4-dot3.sh` | Đạt ở lượt hai. Lượt đầu dừng vì script đăng nhập lần thứ tư, quá trần ba phiên của một tài khoản. Nâng từ cuối Đợt 2, lùi cả server, lên lại, nạp bản sao chụp ở Đợt 2 |
| `lab-load`, bài `policy`, danh sách 500 mục | Đạt, số đo ở việc mở 4 của [LLD 9.4](../../../docs/06-thiet-ke-chi-tiet/09-04-ket-qua-bao-ve-tai-may.md#16-việc-còn-mở) |

**Review cả đợt** (ba agent: Agent Management và Agent Gateway; API Gateway, Event Search, Vector và Console; Agent giả lập và script lab), theo `CODING_STANDARDS.md` và LLD 9.4. Đã sửa, đáng kể nhất:

- **Nặng, ở Agent giả lập:** ghi đĩa lỗi lúc Agent đang chạy thì tệp đã chuyển đi mà server không được báo, hoặc mỗi lần quét lại thêm một mục cho cùng một tệp. Agent thật cũng phải theo quy tắc mới ở LLD 9.4 mục 7.
- Trang Máy có thể chậm từ 0,1 lên vài giây khi có 10.000 Máy và 1.000 nhóm, vì PostgreSQL đổi sang kế hoạch dùng chung từ lần gọi thứ sáu.
- Một Agent gửi dồn làm danh sách cách ly của Máy khác đứng hàng chục giây. Sửa bằng hai trần ở LLD 9.4 mục 5.4 (Đ12). **Đã chốt** (người dùng, 26/12/2026).
- Console làm mất chữ đang gõ khi người khác đổi đúng mục đang sửa.
- Tên tệp có ký tự đổi hướng chữ hiện sai phần mở rộng trong hộp khôi phục.

Để lại, chưa sửa:

1. Trang cảnh báo chỉ biết tên Máy, không biết Machine ID, nên liên kết sang tệp cách ly tìm Máy theo tên. Máy vừa đổi tên thì liên kết chỉ tới trang Máy.
2. Lệnh khôi phục ở Chờ gửi luôn ghi "Đang chờ Máy nhận ngoại lệ tệp", kể cả khi Máy đang tắt.
3. Chưa có bài thử riêng cho ca Agent Gateway, Event normalize, ClickHouse, Identity & Access lần lượt dừng đúng lúc đang khôi phục tệp.
