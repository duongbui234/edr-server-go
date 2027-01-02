# Một Go module cho toàn bộ backend, ranh giới container do linter ép

Status: accepted (08/12/2026)

Backend EDR Server là microservices hướng sự kiện (04.3 mục 8): mỗi container của 04.3 chạy thành một binary và một image riêng, gọi nhau qua gRPC. Toàn bộ code Go vẫn nằm trong **một repo, một Go module**, theo hướng dẫn chính thức của Go cho dự án server ([go.dev/doc/modules/layout](https://go.dev/doc/modules/layout)): mỗi binary ở `cmd/<tên>`, code của mỗi container ở `internal/<container>/`, phần dùng chung ở `internal/platform/`, code sinh từ protobuf ở `gen/`. Ranh giới giữa các container do `depguard` trong `golangci-lint` ép: code của một container chỉ import chính nó, `internal/platform` và `gen`; muốn dùng container khác thì gọi qua hợp đồng gRPC. CI báo đỏ khi vi phạm.

## Considered Options

- **Mỗi service một Go module (nối bằng `go.work`) hoặc một repo.** Hợp khi các phần có người dùng ngoài và lịch phát hành riêng (cách Kubernetes tách `client-go`). Backend không có người dùng Go bên ngoài: đội agent viết C++ và chỉ cần tệp `.proto`, nên hợp đồng tách thành buf module riêng thay vì tách Go module. Nhiều module chỉ thêm việc đồng bộ phiên bản thư viện giữa các service.
- **Một module, không ép ranh giới.** Go chỉ chặn code ngoài repo import `internal/`; trong repo, `internal/agentgateway` vẫn gọi thẳng được `internal/agentmanagement`, phá ranh giới 04.3 (Gateway không giữ khoá CA, không kiểm token) mà không ai thấy.

## Consequences

- Thêm container mới phải thêm rule depguard cho `internal/<container>` và `cmd/<binary>` của nó (hướng dẫn trong `.golangci.yml`). Các rule cũ tự cấm container mới vì cấm theo tiền tố `internal/`.
- Phase 3 thêm hai container: Detection engine (`internal/detectionengine`, [06.16](../06-thiet-ke-chi-tiet/16-detection-engine-va-luat.md)) và Alert Management (`internal/alertmanagement`, [06.19](../06-thiet-ke-chi-tiet/19-alert-management.md)). Alert Management chỉ import `internal/contract`, `internal/platform` và mã sinh từ proto. Hai bên trao đổi qua topic `alert` với hợp đồng `internal/contract/alertcontract`.
- Phase 5 thêm Integration Service (`internal/integrationservice`, [06.22](../06-thiet-ke-chi-tiet/22-integration-service.md)), cùng luật như Alert Management.
- Phase 6 thêm Update Service (`internal/updateservice`, [06.20](../06-thiet-ke-chi-tiet/20-update-service.md)), cùng luật như Alert Management.
- Phase 6 thêm công cụ ký gói của bên phát hành (`cmd/edr-package`, `internal/packagetool`, [06.20 mục 4.5](../06-thiet-ke-chi-tiet/20-update-service.md)). Đây không phải container và không chạy trên server; nó chỉ import `internal/contract/packagecontract` và mã sinh từ proto.
- Agent giả lập là công cụ test nhưng cũng tuân luật này: nó chỉ dùng hợp đồng, không import code server, để đóng đúng vai client bên ngoài.

## Thư viện chỉ đọc dùng chung (người dùng, 22/12/2026)

Từ Phase 3, Event Search và Detection engine cùng đọc kho sự kiện và cùng dịch ngôn ngữ pipe ([06.16 mục 9](../06-thiet-ke-chi-tiet/16-detection-engine-va-luat.md)). Hai phần này nằm ở `internal/eventread` (đọc kho theo hợp đồng [06.4 mục 5](../06-thiet-ke-chi-tiet/04-luoc-do-su-kien.md)) và `internal/pipe` (phân tích, dịch truy vấn). Đây là **thư viện**, không phải container: không có binary, không giữ dữ liệu, không ghi kho.

- Chỉ Event Search và Detection engine được import hai thư viện này; `depguard` có dòng cho phép riêng cho từng bên. Hai thư viện không import code của container nào.
- Không gọi qua gRPC như giữa hai container, vì mỗi giây một lượt quét của Detection engine sẽ phải đi vòng qua Event Search, và Event Search dừng thì phát hiện dừng theo.
- Không chép quy tắc đọc sang hai nơi. Sửa một bên mà quên bên kia thì dữ liệu đang bị chặn sau khôi phục có thể lộ ra hoặc sinh cảnh báo.

## Thư viện đọc và chuẩn hoá IoC (tự duyệt, 28/12/2026)

Từ Phase 5, Detection engine (nhập tệp) và Integration Service (nguồn TAXII) phải đọc cùng một chỉ dấu theo cùng một quy tắc ([06.17 mục 18.1](../06-thiet-ke-chi-tiet/17-ioc.md), Đ39). Quy tắc nằm ở `internal/iocread`: thư viện thuần, không có binary, không giữ dữ liệu, không gọi mạng, không import gói nào khác của repo. Chỉ hai container trên được import; `depguard` có dòng cho phép riêng cho từng bên. Chép quy tắc sang hai nơi thì "kéo thử" nói khác "nạp thật".
