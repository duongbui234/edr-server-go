# 06 – Thiết kế chi tiết EDR Server

[HLD cha 04.3 v0.7](../03-kien-truc-backend-ban-01-04.html) quy định ranh giới container, topic, luồng và phạm vi M1. Bộ tài liệu dưới đây triển khai các đầu việc 0.3 và 2.1–2.4 trong [kế hoạch backend và Web Console](../04-ke-hoach-trien-khai-backend-va-console.md). Đây là bản nháp thiết kế đầu tiên để review. Mã, trường, ngưỡng và mẫu cấu hình dùng cho lab được ghi rõ tại nơi định nghĩa.

## Nền tảng

| Tài liệu | Nội dung trong bản nháp |
| --- | --- |
| [06.1 · Giao tiếp agent ↔ server](01-giao-tiep-agent-server.md) | Hợp đồng uplink cho lab, danh tính mTLS, framing, số thứ tự, `Ack`, bảng tiến độ PostgreSQL và reconnect. |
| [06.4 · Lược đồ sự kiện](04-luoc-do-su-kien.md) | Envelope trên bus, OCSF và trường `edr`, định danh sự kiện, schema ClickHouse và hợp đồng đọc. |
| [06.11 · Đăng ký agent](11-dang-ky-agent.md) | Hợp đồng `Enroll` và hợp đồng nội bộ Gateway ↔ Agent Management, token, bảng agent và chứng chỉ, hồ sơ chứng chỉ của CA nội bộ, mã lỗi, phạm vi Phase 0. |

## Tính năng

| Tài liệu | Nội dung trong bản nháp |
| --- | --- |
| [LLD luồng 9.1 · Xử lý sự kiện](09-01-xu-ly-su-kien.md) | Luồng hoàn chỉnh từ phiên agent đã xác thực đến kho sự kiện, module Go, Vector/VRL, lỗi, quan sát, cài đặt và hợp đồng với console. Mã 06.x của luồng 9.1 cần đối chiếu với danh mục 06 của dự án. |

04.3 còn dẫn **06.16** cho engine và luật, **06.17** cho IoC, **06.19** cho Alert Management và console cảnh báo, **06.20** cho chữ ký Kaspersky, **06.21** cho nâng cấp agent và **06.23** cho Identity & Access. Dùng tiếp các mã này khi viết từng luồng. Mã của những tài liệu còn lại lấy từ danh mục 06 khi có bản gốc.

Dev viết LLD và nêu các quyết định còn mở. Techlead duyệt trước khi bắt đầu triển khai. Nếu một lựa chọn đòi hỏi đổi trách nhiệm container, topic hoặc luồng đã quy định, ghi đề xuất thay đổi HLD để duyệt trước khi cập nhật LLD. Bằng chứng từ agent giả lập và bằng chứng tích hợp agent thật được lưu với môi trường tương ứng. [04.3, mục 17–18](../03-kien-truc-backend-ban-01-04.html)

## Kiểm tra bản nháp

- Biên dịch hai mẫu Protobuf thành descriptor. Thử DDL PostgreSQL 16 với cập nhật mốc hợp lệ, khoảng thiếu và dữ liệu giữ chỗ không đầy đủ.
- Chạy DDL và materialized view trên ClickHouse 26.3 với hai dòng vật lý có cùng ID. Thử mẫu giải mã VRL trên Vector 0.54.0 với envelope hợp lệ và byte protobuf lỗi.
- Kiểm tra pipeline từ simulator qua Redpanda, Vector và ClickHouse, gồm ca offset bị nhảy khi sink từ chối bản ghi, thuộc bước hiện thực và kiểm thử luồng 9.1.
- 06.11: `make proto-sync` so hai khối Protobuf với `proto/` của repo; DDL chạy qua migration của Agent Management trong test integration (`make test`).
