# Một Go module cho toàn bộ backend, ranh giới container do linter ép

Status: accepted (08/12/2026)

Backend EDR Server là microservices hướng sự kiện (04.3 mục 8): mỗi container của 04.3 chạy thành một binary và một image riêng, gọi nhau qua gRPC. Toàn bộ code Go vẫn nằm trong **một repo, một Go module**, theo hướng dẫn chính thức của Go cho dự án server ([go.dev/doc/modules/layout](https://go.dev/doc/modules/layout)): mỗi binary ở `cmd/<tên>`, code của mỗi container ở `internal/<container>/`, phần dùng chung ở `internal/platform/`, code sinh từ protobuf ở `gen/`. Ranh giới giữa các container do `depguard` trong `golangci-lint` ép: code của một container chỉ import chính nó, `internal/platform` và `gen`; muốn dùng container khác thì gọi qua hợp đồng gRPC. CI báo đỏ khi vi phạm.

## Considered Options

- **Mỗi service một Go module (nối bằng `go.work`) hoặc một repo.** Hợp khi các phần có người dùng ngoài và lịch phát hành riêng (cách Kubernetes tách `client-go`). Backend không có người dùng Go bên ngoài: đội agent viết C++ và chỉ cần tệp `.proto`, nên hợp đồng tách thành buf module riêng thay vì tách Go module. Nhiều module chỉ thêm việc đồng bộ phiên bản thư viện giữa các service.
- **Một module, không ép ranh giới.** Go chỉ chặn code ngoài repo import `internal/`; trong repo, `internal/agentgateway` vẫn gọi thẳng được `internal/agentmanagement`, phá ranh giới 04.3 (Gateway không giữ khoá CA, không kiểm token) mà không ai thấy.

## Consequences

- Thêm container mới phải thêm rule depguard cho `internal/<container>` và `cmd/<binary>` của nó (hướng dẫn trong `.golangci.yml`). Các rule cũ tự cấm container mới vì cấm theo tiền tố `internal/`.
- Agent giả lập là công cụ test nhưng cũng tuân luật này: nó chỉ dùng hợp đồng, không import code server, để đóng đúng vai client bên ngoài.
