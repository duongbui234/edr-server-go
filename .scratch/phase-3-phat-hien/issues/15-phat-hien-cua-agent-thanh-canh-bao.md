# 15: Phát hiện của Agent thành cảnh báo

**What to build:** Mọi phát hiện và can thiệp mà Agent báo lên đều nằm trên trang Cảnh báo, kèm việc Agent đã làm. Xem [spec Phase 3](../spec.md), nhu cầu 53–56, và [06.16](../../../docs/06-thiet-ke-chi-tiet/16-detection-engine-va-luat.md) mục 3.4.

**Blocked by:** [03 · `certutil -urlcache` trên KT-05 thành một cảnh báo](03-certutil-thanh-canh-bao.md), [04 · Trang Cảnh báo: danh sách và chi tiết](04-trang-canh-bao-danh-sach-va-chi-tiet.md)

**Status:** ready-for-agent

- [ ] 1.000 tệp cùng loại trên một Máy thành một cảnh báo số lần 1.000.
- [ ] Chi tiết hiện Agent đã chặn, cách ly, xoá hay chỉ ghi nhận; chưa biết thì ghi là chưa biết.
- [ ] Mức độ lấy từ sự kiện và đổi về bốn mức của cảnh báo.
- [ ] Can thiệp vào Agent là cảnh báo mức Cao, gộp theo loại can thiệp.
- [ ] Ba luật mẫu có trong lab. Giới hạn của kịch bản `mscfile` ghi ngay trong mô tả luật.
