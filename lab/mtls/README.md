# Bài thử mTLS và protobuf cho EDR Server

Mới học Go? Mở [bài giảng theo từng lời gọi từ main đến hết tám bước](01-doc-luong-mtls.md) cạnh mã nguồn để theo dõi tham số, kết quả trả về và lúc chuyển giữa Agent với Gateway.

Bài thử nhỏ để hiểu cách agent và Agent Gateway tin nhau, trước khi viết Enroll và phiên thật ở việc 1.3, 1.4 của [kế hoạch](../../docs/04-ke-hoach-trien-khai-backend-va-console.md). Đây cũng là điều kiện "bắt tay mTLS mẫu" của việc 0.2.

`uplink.proto` chép nguyên khối proto của [06.1](../../docs/06-thiet-ke-chi-tiet/01-giao-tiep-agent-server.md). Khi 06.1 đổi proto, chép lại rồi chạy `go run .` để kiểm. `make proto-sync` ở gốc repo báo đỏ khi tệp này lệch với 06.1 và `proto/`.

## Chạy

```bash
go run .
```

Cần Go 1.25.0 trở lên theo [go.mod](go.mod). Lần đầu Go tải `protocompile` và `google.golang.org/protobuf`. Chứng chỉ được ghi ra `out/`. Xem bằng lệnh sau.

```bash
openssl x509 -in out/agent.pem -text -noout
```

## Các bước và điều cần quan sát

| Bước | Điều xảy ra | Tài liệu |
| --- | --- | --- |
| 1 | Tạo CA lab, cấp chứng chỉ cho Gateway, mở một cổng TLS 1.3 với `VerifyClientCertIfGiven`. | 04.3 mục 7, 9.2; 06.1 "Một cổng" |
| 2 | Kết nối không chứng chỉ gọi `/session`, `/pkg` bị trả `401`. | 04.3 mục 9.2 bước 2 |
| 3 | Agent sinh khoá riêng, gửi CSR và token. Server chọn `agent_id`, ghi vào chứng chỉ (`urn:edr:agent:…`). Token hết lượt hoặc sai bị từ chối. | 04.3 mục 9.2 bước 1–5 |
| 4 | Agent mở phiên bằng chứng chỉ, gửi `AgentFrame{batch}` protobuf. Gateway lấy `agent_id` từ chứng chỉ, trả `Ack`; lô nhảy số nhận `SEQ_GAP`. | 04.3 mục 9.3; 06.1 |
| 5 | Kẻ giả tự ký chứng chỉ mang `agent_id` của máy thật: bị chặn ngay khi bắt tay. | 04.3 mục 11.2 |
| 6 | Server giả dùng CA khác: agent từ chối, không gửi dữ liệu. | — |
| 7 | Tải gói `GET /pkg/…` có `Range` trên cùng cổng: nhận `206`. | 04.3 mục 9.5 bước 7 |
| 8 | Thu hồi chứng chỉ: kết nối vẫn qua bắt tay nhưng mọi request nhận `CERT_REVOKED`. | 04.3 mục 9.7 bước 4; 06.1 |

## Những điều bài thử cho thấy

- **Khoá riêng không rời máy.** CSR chỉ mang khoá công khai. Ai lấy được chứng chỉ mà không có khoá riêng thì cũng không bắt tay được.
- **Danh tính do server quyết.** Agent ghi `toi-tu-dat-ten` trong CSR, nhưng chứng chỉ mang `agent_id` do server chọn. Proto của 06.1 cũng không có trường `agent_id`.
- **Client Go tự bỏ chứng chỉ "lạ".** Ở bước 5, nếu không ép gửi, client Go thấy chứng chỉ không do CA mà server yêu cầu ký và kết nối như máy chưa đăng ký (`401`). Bài thử ép gửi như kẻ tấn công sẽ làm, và Gateway cắt kết nối với lý do `certificate signed by unknown authority`. Phía client có thể chỉ thấy kết nối bị đóng.
- **Vì sao không chặn chứng chỉ đã thu hồi khi bắt tay.** Khi bắt tay thất bại, agent chỉ thấy lỗi TLS chung, không biết mình bị thu hồi để tự huỷ đăng ký. Cho qua bắt tay rồi trả `CERT_REVOKED` thì agent biết rõ lý do.
- **Protobuf gọn hơn JSON.** Ba sự kiện đăng nhập: khoảng 140 byte protobuf so với khoảng 270 byte JSON.

## Rút gọn so với thiết kế

- Mỗi frame là một request HTTP/2, không phải gRPC stream hai chiều.
- Token, mốc, danh sách thu hồi nằm trong bộ nhớ, không có PostgreSQL, Redpanda.
- `Ack` trả ngay, không qua giữ chỗ, ghi broker và xác nhận mốc như 06.1.
- Thu hồi trả `403` với mã JSON thay vì `GatewayFrame{session_closed}`.
- Proto nạp lúc chạy bằng `dynamicpb`; sản phẩm sinh code Go từ `.proto`.

## Bài tập thêm

1. Đổi `ClientAuth` thành `tls.RequireAndVerifyClientCert` rồi chạy lại: bước nào hỏng, vì sao Enroll cần `VerifyClientCertIfGiven`?
2. Bỏ `ExtKeyUsageClientAuth` khỏi chứng chỉ agent trong `ca.go`: Go có chấp nhận làm chứng chỉ client không?
3. Chuyển `/session` sang gRPC stream thật, dùng `grpc.Server.ServeHTTP` trên cùng `http.Server` (06.1 "Một cổng").
4. Chạy qua một HTTP proxy (`CONNECT`) như việc 1.5: Gateway thấy IP nào?
