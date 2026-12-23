# 17: IP kết nối của Máy trong chi tiết cảnh báo

**What to build:** SOC Analyst thấy IP mà Máy dùng để nối tới server. Xem [spec Phase 3](../spec.md), nhu cầu 59, [06.19](../../../docs/06-thiet-ke-chi-tiet/19-alert-management.md) mục 6.4 và việc mở 9. **PR này sửa thiết kế [06.1](../../../docs/06-thiet-ke-chi-tiet/01-giao-tiep-agent-server.md) nên chờ người dùng duyệt, không tự merge.**

**Blocked by:** [04 · Trang Cảnh báo: danh sách và chi tiết](04-trang-canh-bao-danh-sach-va-chi-tiet.md)

**Status:** resolved

- [x] 06.1 mô tả IP lấy ở đâu, đi qua hợp đồng nào và thứ tự nâng cấp, trước khi có mã.
- [x] IP do Agent Gateway ghi từ kết nối, không lấy từ dữ liệu Agent tự khai.
- [x] Chi tiết cảnh báo và chi tiết Máy ghi rõ đây là "IP kết nối", vì sau NAT nó là IP của NAT.
- [x] Agent Management nhận được bản tin trạng thái cũ chưa có trường này.

## Comments

**24/12/2026** Đã làm xong. Người dùng duyệt trước thay đổi LLD nên nhánh được merge vào `phase3/dot-3`, không chờ duyệt riêng.

| Tiêu chí | Bằng chứng |
| --- | --- |
| 06.1 mô tả nguồn, hợp đồng và thứ tự nâng cấp | [06.1](../../../docs/06-thiet-ke-chi-tiet/01-giao-tiep-agent-server.md) đoạn "IP kết nối của Máy" |
| IP do Gateway lấy từ kết nối | `TestConnectionIPComesFromGatewayConnection`: Agent không gửi trường IP nào, giá trị đọc được là địa chỉ nguồn của kết nối |
| Ghi rõ "IP kết nối" | `tests/alerts.spec.ts`, `tests/machines.spec.ts`: nhãn, ghi chú NAT, "Chưa biết", "Chưa đọc được" |
| Nhận bản tin trạng thái cũ | Trường mới là `string` của proto3: bản tin cũ cho chuỗi rỗng và IP đang lưu giữ nguyên, cùng bài test trên |

Chốt lúc làm, **đề xuất của người viết, chưa chốt:** IP lưu ở `agent.connection_ip`, Alert Management không lưu; API Gateway hỏi `GetConnectionIps` với hạn 2 giây. Nên IP trong chi tiết cảnh báo là IP của đường nối gần nhất, không phải lúc sự kiện xảy ra.
