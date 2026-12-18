# Hợp đồng lab đặt trong package `edr.lab.*`, một buf module riêng, code sinh được commit

Status: proposed (09/12/2026). Đề xuất của người viết, chưa chốt: chờ Techlead duyệt cùng kế hoạch việc mở 10 và 06.1 việc mở 4, 8.

04.3 mục 3 và 12.3 ghi schema protobuf dùng chung với agent do Techlead giữ; schema đó chưa có. Backend cần hợp đồng ngay để dựng Agent Gateway và agent giả lập (kế hoạch việc 0.3, việc mở 10; 06.1 việc mở 4). Vì vậy hợp đồng giữa agent và Agent Gateway đặt trong package riêng có chữ **`lab`**: `edr.lab.uplink.v1` (phiên, chiều gửi lên, theo 06.1) và, từ ticket 05, `edr.lab.enroll.v1` (đăng ký, theo 06.11). Chữ `lab` nói rõ đây là đề xuất của backend, chưa phải schema chung. Khi Techlead chốt schema chung, nó vào package khác (không có `lab`) và Gateway chuyển sang, thay vì sửa ngầm package lab. Hợp đồng giữa các service backend (`edr.internal.*`) không phát cho đội agent, nên không mang chữ `lab`.

Mọi tệp `.proto` nằm trong **một buf module** ở `proto/`, cấu hình bằng `buf.yaml` ở gốc repo: lint theo bộ quy tắc STANDARD, `buf breaking` loại FILE so với nhánh `main`. Đội agent lấy tệp `.proto` từ thư mục này để sinh code C++; tệp không chứa tuỳ chọn riêng của Go, vì `go_package` do managed mode của `buf.gen.yaml` đặt.

Code Go sinh ra nằm ở `gen/` và **được commit**. `buf` và các plugin chạy tại máy qua `go tool`, phiên bản ghim trong `tools/go.mod`. CI sinh lại và báo đỏ nếu `gen/` khác.

## Considered Options

- **Đặt thẳng vào package chung (`edr.agent.v1`).** Gọn tên hơn, nhưng đội agent sẽ hiểu đó là schema đã chốt, và khi Techlead chốt khác thì phải phá tương thích một package đã phát.
- **Không commit code sinh, sinh lúc build.** Repo gọn hơn, nhưng mọi bước build (IDE, `go test`, Docker) phải có buf; ai đọc code trên GitHub không thấy kiểu Go. Commit kèm kiểm trong CI giữ được cả hai: build không cần buf, và code sinh không lệch proto.
- **Plugin từ xa của Buf Schema Registry.** Không phải cài gì, nhưng cần mạng và kết quả phụ thuộc dịch vụ ngoài; triển khai on-premise có mạng cách ly.
- **Cài `buf` vào `go.mod` chính (`go get -tool`).** Một tệp ít hơn, nhưng module backend kéo theo hàng trăm dependency của buf. Modfile riêng giữ `go.mod` chỉ chứa thứ service dùng.

## Consequences

- Sửa `.proto` thì chạy `make proto-generate` và commit cả `gen/`. `make proto` chạy lint, breaking so với `main`, bài tự kiểm breaking, kiểm code sinh và kiểm proto khớp 06.1, 06.11 và `lab/mtls/uplink.proto`. So với `main` báo đỏ khi ref không tồn tại, chỉ bỏ qua khi `main` chưa có `buf.yaml`.
- Tên theo quy tắc STANDARD, trừ ngoại lệ ghi trong `buf.yaml` cho tên đã có trong LLD; mỗi ngoại lệ chỉ áp cho thư mục của hợp đồng đó và có việc mở trong LLD tương ứng (06.1 việc mở 8; 06.11 việc mở 9 khi thêm Enroll).
- `buf` v1.74.0 cần Go ≥ 1.26.7. Ba chỗ ghim cùng một bản Go và phải nâng cùng lúc: dòng `toolchain go1.26.11` của `go.mod` và `tools/go.mod`, và image build `golang:1.26.11-bookworm` (kèm digest) trong Dockerfile. Chọn 1.26.11 vì là bản mới nhất có image Docker chính thức.
- Proto lab đổi thì 06.1 (hoặc 06.11) phải đổi cùng lúc; `make proto-sync` báo đỏ khi ba bản lệch nhau.
- Go cấm import đường dẫn chứa `internal/` từ ngoài thư mục cha của nó, nên code sinh của package `edr.internal.*` không đặt được ở `gen/edr/internal/…`. Mỗi package `edr.internal.*` có một dòng ghi đè `go_package` trong `buf.gen.yaml`, sinh vào `gen/edr/internalapi/…`; package protobuf giữ nguyên tên.
- Phần hợp đồng `.proto` không mô tả được (domain của lỗi trong `ErrorInfo`, tiền tố token) viết tay trong `internal/contract/<hợp đồng>contract`, ví dụ `internal/contract/enrollcontract` (đăng ký), `internal/contract/uplinkcontract` (phiên, chiều gửi lên), `internal/contract/packagecontract` (đường dẫn tải gói, vì tải gói là HTTP chứ không phải gRPC) và `internal/contract/agentmanagementcontract` (hợp đồng nội bộ Gateway ↔ Agent Management). Container nào trả hay đọc lỗi của hợp đồng đó đều dùng gói này thay vì tự khai báo lại; gói chỉ phụ thuộc `gen/` và `internal/platform/` (depguard).
