# Cùng đọc Agent Management từ lúc bật service đến khi tắt

Bạn mở [main.go dòng 23](../../cmd/edr-agent-management/main.go#L23) bên trái nhé. Mình sẽ cùng bạn theo dõi Máy KT-05. Ban đầu Máy mới cài Agent, chưa có chứng chỉ. Sau đăng ký, Agent gửi được ba bản ghi. Cuối buổi, quản trị viên thu hồi chứng chỉ. Trong PostgreSQL, dòng Agent vẫn ghi `active`. Thế mà lần kết nối tiếp theo bị từ chối. Vì sao?

Nếu bạn vừa học [lab mTLS](../../lab/mtls/01-doc-luong-mtls.md), có một thói quen cần đổi. Trong lab, main tự tạo mọi thứ rồi tự gọi lần lượt tám bước. Bây giờ [main của Agent Management](../../cmd/edr-agent-management/main.go#L23) chỉ dài 18 dòng. Đọc đến cuối file bạn vẫn chưa thấy chỗ nào gọi Enroll. Mình sẽ chỉ đúng dòng nhận cuộc gọi đó.

## 1. Phân biệt ba chương trình và ba cách chạy main

| Mình đang đứng ở đâu? | Việc bên này làm | Dữ liệu bên này giữ |
| --- | --- | --- |
| Agent giả lập trên KT-05 | Tạo khoá, xin chứng chỉ, mở phiên, gửi telemetry | SQLite giữ danh tính, khoá riêng và hàng đợi. |
| Agent Gateway | Nhận kết nối Agent ở cổng 8443, kiểm tra chứng chỉ, chuyển yêu cầu và giữ phiên | Database riêng giữ mốc đã nhận. Bộ nhớ giữ bản sao danh sách thu hồi. |
| Agent Management | Quyết định cấp danh tính, kiểm tra quyền mở phiên và ghi nhận thu hồi | PostgreSQL giữ nhóm, token dạng băm, Agent và thông tin chứng chỉ. Khoá CA ở volume riêng. |

Mình dùng cổng mặc định của Compose trong bài. Mở [Dockerfile dòng 75–77](../../deploy/docker/service.Dockerfile#L75) sẽ thấy chương trình được khởi động là `/app/edr-agent-management`. Cùng file thực thi đó, mỗi lần gọi tạo ra **một tiến trình mới**.

| Lệnh ví dụ | main đi đâu? | Bao giờ kết thúc? |
| --- | --- | --- |
| `edr-agent-management ca init` hoặc `ca issue-gateway-cert` | Nhánh lệnh quản trị trong [cli.go](cli.go#L44) | Sau khi chuẩn bị CA hoặc chứng chỉ Gateway. |
| `edr-agent-management token create` hoặc `cert revoke` | Cũng qua [Command](cli.go#L44), nhưng làm việc với PostgreSQL | Sau khi ghi và in kết quả. Service đang chạy vẫn tiếp tục phục vụ. |
| `edr-agent-management healthcheck` | [app.Main](../platform/app/app.go#L81) chọn nhánh kiểm tra | Sau khi hỏi cổng quản trị của tiến trình service. |
| `edr-agent-management` không kèm lệnh | [app.Main](../platform/app/app.go#L97) khởi động service | Khi nhận tín hiệu dừng hoặc gặp lỗi khiến service kết thúc. |

### 1.1. Đọc câu if đầu tiên trong Go

Ở [main.go dòng 24](../../cmd/edr-agent-management/main.go#L24), hãy nhìn phần trước và sau dấu chấm phẩy trong câu lệnh Go.

```go
if args := os.Args[1:]; agentmanagement.IsCommand(args) {
```

Giả sử bạn chạy `edr-agent-management token create --group lab`. `os.Args` là danh sách chuỗi bắt đầu bằng tên chương trình. `[1:]` lấy từ vị trí 1 đến hết. Vậy `args` lần này gồm `"token", "create", "--group", "lab"`. Go tạo biến bằng `:=` rồi mới xét điều kiện. Phạm vi của biến nằm trong câu if.

**Sang [cli.go dòng 24](cli.go#L24).** `IsCommand(args []string) bool` nhận danh sách chuỗi rồi trả đúng hoặc sai. Nó xem danh sách có phần tử không, sau đó xem từ đầu có phải ca, token hoặc cert không. Toán tử `&&` sẽ bỏ qua vế sau nếu vế trước sai. Thế nên khi chạy không có tham số, Go không cố đọc `args[0]` của một danh sách rỗng.

**Về [main.go dòng 26–33](../../cmd/edr-agent-management/main.go#L26).** Nếu đúng, ta tạo `ctx, stop` bằng `signal.NotifyContext`. Bạn tạm hiểu `ctx` là cách báo cho công việc đang chạy biết lúc nào nên dừng. Ctrl+C hoặc SIGTERM sẽ huỷ context này. `stop()` giải phóng việc theo dõi tín hiệu khi dùng xong.

[Dòng 27](../../cmd/edr-agent-management/main.go#L27) truyền ba giá trị vào [Command dòng 44](cli.go#L44).

| Bên gọi đưa gì vào? | Bên nhận gọi nó là gì? | Ý nghĩa |
| --- | --- | --- |
| `ctx` | `ctx context.Context` | Chuyển tín hiệu huỷ xuống thao tác database của token và thu hồi. |
| `args` | `args []string` | Hai từ đầu chọn lệnh. `args[2:]` chỉ giữ các tuỳ chọn còn lại. |
| `os.Stdout` | `stdout io.Writer` | Nơi ghi kết quả. Interface này chỉ yêu cầu đối tượng biết nhận dữ liệu để ghi. |

Nếu thiếu từ thứ hai hoặc lệnh con không được hỗ trợ, Command trả lỗi. Về main, lỗi được in ra stderr, chương trình thoát mã 1. Thành công thì dòng 33 `return` kết thúc tiến trình. Lưu ý, từ đầu tiên hoàn toàn lạ sẽ không được IsCommand nhận ra và đi tiếp vào app.Main.

## 2. Lúc dựng lab, ai tạo CA và chứng chỉ cho Gateway?

Đọc [Compose dòng 179](../../deploy/compose/compose.yaml#L179). Việc đầu tiên của nhánh chứng chỉ là chạy `ca init`. PostgreSQL có thể khởi động đồng thời. Sau ca-init, có hai nhánh có thể chạy song song. [ca-gateway-cert](../../deploy/compose/compose.yaml#L195) xin chứng chỉ cho Gateway. [agent-management](../../deploy/compose/compose.yaml#L215) đợi thêm PostgreSQL khoẻ rồi chạy service. [Gateway](../../deploy/compose/compose.yaml#L266) đợi chứng chỉ, PostgreSQL và Agent Management sẵn sàng.

### 2.1. Tiến trình ca-init

[Command dòng 50](cli.go#L50) gọi [caInitCommand dòng 70](cli.go#L70). `args` lúc này còn `--public-out` và đường dẫn đích. `fl.String` trả con trỏ tới nơi giữ giá trị tuỳ chọn. Sau `fl.Parse(args)`, ta đọc giá trị bằng `*publicOut`. [caDirFromEnv](cli.go#L295) lấy thư mục CA từ `EDR_AGENT_MANAGEMENT_CA_DIR`. Trong Compose nó là `/var/lib/edr/ca`. Thiếu biến thì hàm trả lỗi.

Dừng ở [cli.go dòng 80](cli.go#L80) rồi sang [InitCA dòng 71](ca.go#L71). Đọc thành lời nhé. “Cho tôi thư mục `dir string` và thời điểm `now time.Time`. Tôi trả CA đã dùng được dưới dạng `*CA`, hoặc báo lỗi.”

| [fileExists](ca.go#L326) thấy gì? | [InitCA](ca.go#L80) làm gì? |
| --- | --- |
| Đủ ca.key và ca.crt | Gọi LoadCA để dùng lại. Nhờ vậy chạy lại lab vẫn giữ CA cũ. |
| Chỉ còn một tệp | Dừng và báo CA tạo dở. Tự ý thay CA có thể khiến các chứng chỉ đã phát không còn được tin. |
| Chưa có cả hai | Tạo cặp khoá ECDSA P-384 và chứng chỉ gốc tự ký. |

Ở [ca.go dòng 96–118](ca.go#L96), `template` mô tả chứng chỉ. `SerialNumber` do [newSerial](ca.go#L287) sinh ngẫu nhiên và phải dương. `Subject` cho biết tên CA. `NotBefore` lùi một giờ để chịu được chênh lệch đồng hồ, `NotAfter` cộng 20 × 365 ngày. `IsCA` và `BasicConstraintsValid` đánh dấu đây là CA. `MaxPathLenZero` cùng `MaxPathLen: 0` không cho phép thêm CA trung gian dưới gốc này. `KeyUsage` cho phép ký chứng chỉ và danh sách thu hồi.

Hãy để ý `x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)`. Hai vị trí template giống nhau vì chủ thể và bên cấp đều là CA. Vị trí thứ tư là khoá công khai ghi vào chứng chỉ. Vị trí cuối là khoá riêng dùng để ký. Mình sẽ quay lại hai vị trí này khi cấp chứng chỉ cho KT-05.

[Dòng 122–139](ca.go#L122) mã hoá khoá theo PKCS#8. [pemBlock](ca.go#L303) bọc dữ liệu nhị phân thành văn bản PEM. [writeFileAtomic](ca.go#L346) nhận đường dẫn, nội dung và quyền tệp. Nó ghi tệp tạm cùng thư mục, đồng bộ, đóng rồi đổi tên. Từng tệp được thay nguyên vẹn, nhưng hai tệp vẫn được ghi lần lượt. Bây giờ bạn thấy vì sao phải kiểm tra tình huống chỉ còn một tệp rồi đấy.

[LoadCA dòng 149](ca.go#L149) gọi [readPEM](ca.go#L312) để đọc đúng loại khối, phân tích chứng chỉ và khoá. `key, ok := parsed.(*ecdsa.PrivateKey)` hỏi “giá trị vừa đọc có đúng kiểu khoá ECDSA không?”. Nếu kiểu sai hoặc khoá công khai không khớp với chứng chỉ, hàm báo lỗi. Thành công thì trả `&CA{cert: cert, key: key}, nil`.

**Về [cli.go dòng 81](cli.go#L81).** Biến ca nhận kết quả. Tuỳ chọn public-out cho phép chép [CertPEM](ca.go#L179) ra volume công khai. Chỉ có chứng chỉ đi qua đó. Sau khi in kết quả, caInitCommand trả về Command, rồi về [main dòng 28](../../cmd/edr-agent-management/main.go#L28) và kết thúc.

### 2.2. Tiến trình ca-gateway-cert

Lần này [Command dòng 52](cli.go#L52) chọn [issueGatewayCertCommand dòng 103](cli.go#L103). [splitList](cli.go#L307) tách chuỗi DNS hoặc IP theo dấu phẩy, bỏ khoảng trắng. IP sai hoặc thiếu thư mục đầu ra sẽ gây lỗi. LoadCA đọc lại cặp tệp do tiến trình trước để trên volume.

Ở [dòng 136](cli.go#L136), nếu không yêu cầu cấp lại, [gatewayCertStillGood](cli.go#L165) thử xác minh chứng chỉ với CA này, mục đích server và thời điểm sau 30 ngày. Đạt thì giữ nguyên. Nếu cần cấp mới, dòng 140 gọi [IssueServerCert](ca.go#L194).

- Receiver `c *CA` là CA đã nạp. `dnsNames []string` nhận agent-gateway và localhost. `ips []net.IP` nhận 127.0.0.1. `validity time.Duration` mặc định là 365 ngày. Phải có ít nhất một DNS hoặc IP.
- Gateway được tạo cặp khoá riêng. Chứng chỉ ghi DNS, IP và mục đích ServerAuth. Ở [dòng 232](ca.go#L232), khoá công khai thuộc Gateway, còn `c.key` ký chứng chỉ thuộc CA.
- Quay về [cli.go dòng 140–155](cli.go#L140), hai kết quả `certPEM`, `keyPEM` được ghi thành tls.crt và tls.key nếu không có lỗi. Gateway chỉ cần khoá của chính nó cùng chứng chỉ CA công khai. Nó không được gắn volume khoá CA.

## 3. Bây giờ mới đến tiến trình chạy lâu dài

### 3.1. Vì sao main.go dòng 38 chưa chạy ngay?

Mở lại [main.go dòng 36–39](../../cmd/edr-agent-management/main.go#L36). Lần này không có tham số nên IsCommand trả false.

```go
var cfg agentmanagement.Config
app.Main("agent-management", &cfg, func(ctx context.Context, rt *app.Runtime) error {
    return agentmanagement.Run(ctx, rt, cfg)
})
```

Đọc chậm đoạn này nhé. `var cfg` tạo một biến kiểu [agentmanagement.Config](agentmanagement.go#L34), các trường đang có giá trị ban đầu như chuỗi rỗng, thời lượng 0. Dấu `&` lấy địa chỉ để hàm bên kia điền vào chính biến cfg. Đối số thứ ba là một **hàm chưa được gọi**. Ta đưa hàm cho app.Main để khung chạy gọi lại khi đã chuẩn bị xong. Cách dùng này gọi là callback.

| Tham số của [app.Main](../platform/app/app.go#L81) | Giá trị truyền vào | Công việc |
| --- | --- | --- |
| `name string` | `"agent-management"` | Gắn tên service vào log và trace. |
| `cfg app.Config` | `&cfg` | Interface yêu cầu phương thức Shared. Config nhúng [config.Base](../platform/config/config.go#L52) nên có sẵn phương thức đó. |
| `run app.RunFunc` | Hàm viết ngay trong main | Nhận context và môi trường chạy, dùng thêm cfg từ hàm bên ngoài. Kiểu hàm được khai báo ở [app.go dòng 66](../platform/app/app.go#L66). |

Hàm giữ liên hệ với biến cfg ở bên ngoài được gọi là **closure**. Khi callback được gọi, nó đọc cfg đã được điền. Đừng hình dung nó chụp lại một bản cfg rỗng ở dòng 37.

### 3.2. Sang khung dùng chung app.Main rồi app.Run

[app.Main dòng 82](../platform/app/app.go#L82) kiểm tra có đang chạy `healthcheck` hay không. Nếu có, tiến trình chỉ đọc cấu hình chung, dùng [localAddr](../platform/app/app.go#L249) chuyển địa chỉ lắng nghe thành địa chỉ gọi được rồi [Probe](../platform/app/app.go#L222) hỏi GET /readyz với hạn 3 giây. HTTP 200 thì thoát 0, lỗi thì thoát 1. Tiến trình này không chạy thêm một server.

Với service chính, [dòng 97–98](../platform/app/app.go#L97) tạo context nhận tín hiệu dừng rồi gọi [app.Run dòng 128](../platform/app/app.go#L128). Ba đối số cũ được chuyển tiếp cùng `ctx`.

1. [config.Load](../platform/config/config.go#L62) nhận con trỏ cfg. Các chữ nằm giữa dấu huyền sau mỗi trường struct gọi là tag, giúp thư viện biết đọc biến môi trường nào. Thiếu cấu hình bắt buộc thì [dòng 130](../platform/app/app.go#L130) trả lỗi trước khi mở cổng.
2. [Dòng 132–144](../platform/app/app.go#L132) lấy cấu hình chung, gọi [logging.New](../platform/logging/logging.go#L22) để ghi log, [tracing.Setup](../platform/tracing/tracing.go#L32) để theo dấu yêu cầu và tạo nơi tập hợp số liệu Prometheus. Setup trả cả hàm dọn dẹp dùng lúc tắt. Nếu không cấu hình nơi gửi trace, hàm ấy chỉ trả nil.
3. `rt := &Runtime{...}` gom logger, bộ kiểm tra sức khoẻ và số liệu. [Dòng 148–176](../platform/app/app.go#L148) mở cổng HTTP quản trị trong một goroutine. Goroutine là một công việc Go có thể chạy đồng thời với phần còn lại. Lúc này /healthz có thể đã trả 200, còn /readyz trả 503 vì service vẫn đang chuẩn bị.
4. **Đến [dòng 181](../platform/app/app.go#L181) mới thực sự gọi callback.** Cụm `runDone <- run(ctx, rt)` có nghĩa là chạy hàm, đợi lấy kết quả rồi gửi kết quả vào kênh runDone. Kênh có một ô đệm để goroutine gửi xong được cả khi bên chờ đã hết hạn.

**Quay về [main.go dòng 38](../../cmd/edr-agent-management/main.go#L38)** trong goroutine vừa được tạo. Giờ `agentmanagement.Run(ctx, rt, cfg)` thật sự được gọi. Trong lúc đó app.Run bên ngoài đang chờ ở [select dòng 184](../platform/app/app.go#L184).

### 3.3. Sang agentmanagement.Run, từng điều kiện để báo sẵn sàng

[agentmanagement.go dòng 77](agentmanagement.go#L77) nhận `ctx context.Context` để biết khi nào cần dừng, `rt *app.Runtime` để dùng log và báo sẵn sàng, `cfg Config` là giá trị cấu hình đã đọc. Nó trả một `error`. Khi chạy ổn, hàm này sẽ chờ rất lâu mới trả về.

| [Trường cấu hình](agentmanagement.go#L34) | Dữ liệu từ đâu? | Vai trò |
| --- | --- | --- |
| `DatabaseURL` | `EDR_AGENT_MANAGEMENT_DATABASE_URL` | Bắt buộc. Compose trỏ vào database edr_agent_management với role agent_management. |
| `CADir` | `EDR_AGENT_MANAGEMENT_CA_DIR` | Bắt buộc. Service đọc CA đã có trên volume chỉ đọc. |
| `GRPCAddr` | `EDR_AGENT_MANAGEMENT_GRPC_ADDR` | Mặc định :8080, Gateway gọi trong mạng nội bộ. |
| `AgentCertTTL` | `EDR_AGENT_MANAGEMENT_AGENT_CERT_TTL` | Mặc định 87600 giờ, dùng khi ký chứng chỉ Agent. |
| `Base` | [Cấu hình chung](../platform/config/config.go#L24) | Có địa chỉ quản trị mặc định :9090, mức log và thời hạn dừng mặc định 15 giây. |

**Dòng 78 gọi [postgres.Open](../platform/postgres/postgres.go#L27).** Tham số dsn nhận cfg.DatabaseURL. `sql.Open` tạo một đối tượng quản lý nhiều kết nối gọi là pool. Ở đây tối đa 10 kết nối mở, giữ tối đa 5 kết nối rảnh, giới hạn tuổi kết nối 30 phút. PingContext thử liên lạc thật trong vòng 5 giây. Ping lỗi thì đóng pool và trả lỗi.

**Về [dòng 79–86](agentmanagement.go#L79).** `db` có kiểu `*sql.DB`. Câu lệnh `defer func() { ... }()` hẹn chạy khi hàm Run thoát. Vì thế lúc này pool vẫn mở. Nếu một bước sau đó thất bại, hàm vẫn đóng pool và ghi cảnh báo nếu đóng lỗi.

**Dòng 87 gọi [Migrate](agentmanagement.go#L54).** Chỉ thị [go:embed](agentmanagement.go#L29) nhúng các file SQL vào chương trình lúc build. `fs.Sub` chọn thư mục migrations. [postgres.Migrate](../platform/postgres/postgres.go#L62) nhận ctx, db và tập file, rồi gọi goose để áp dụng các phiên bản chưa chạy. [00001](migrations/00001_khoi_tao.sql) đánh dấu điểm bắt đầu. [00002](migrations/00002_dang_ky_agent.sql#L12) tạo các bảng ta sắp dùng. Nếu lỗi, quay về dòng 88 và kết thúc khởi động.

**Dòng 90 gọi [LoadCA](ca.go#L149).** Vẫn là hàm ta vừa học. Nếu không có khoá khớp với chứng chỉ, service báo lỗi ở [dòng 92](agentmanagement.go#L92). Nó không tự tạo CA thay thế.

**Dòng 96 mở cổng.** `lc.Listen(ctx, "tcp", cfg.GRPCAddr)` nhận context, loại mạng và địa chỉ. `ln` là đối tượng chờ kết nối tới. Cổng bận thì trả lỗi. Có cổng rồi, ai sẽ xử lý yêu cầu?

### 3.4. Ba phương thức gRPC được nối vào service như thế nào?

[Dòng 100](agentmanagement.go#L100) gọi [NewGRPCServer trong enroll.go dòng 50](enroll.go#L50). Ba đối số là pool db, CA đã nạp và `ServerOptions` chứa thời hạn cấp chứng chỉ cùng logger. Ở dòng 52, `&service{db: db, ca: ca, opts: opts}` tạo đối tượng giữ các tài nguyên này. Chữ `db` bên trái dấu hai chấm là tên trường, bên phải là biến đang truyền vào.

Hãy nhớ đối tượng trên. Lát nữa khi gặp `func (s *service) Enroll(...)`, chữ s chính là đối tượng này. Phần đứng trước tên phương thức gọi là **receiver**. Nhờ s mà hàm có thể dùng s.db, s.ca và s.opts dù bên gọi gRPC không truyền database hay khoá CA.

[RegisterAgentManagementServiceServer](../../gen/edr/internalapi/agentmanagement/v1/agent_management_grpc.pb.go#L134) đăng ký đối tượng với gRPC theo [hợp đồng nội bộ](../../proto/edr/internal/agentmanagement/v1/agent_management.proto#L99). Có ba lời gọi nghiệp vụ. Enroll, OpenSession và ListRevokedCertificates chạy khi có yêu cầu tương ứng. [Dòng 55–58](enroll.go#L55) còn đăng ký kiểm tra sức khoẻ gRPC và trả server về.

**Về [agentmanagement.go dòng 101–108](agentmanagement.go#L101).** Bạn sẽ gặp một đoạn gần giống app.Run.

```go
serveErr := make(chan error, 1)
go func() { serveErr <- srv.Serve(ln) }()

rt.Health.Add("postgres", db.PingContext)
rt.Health.MarkReady()
```

- `srv.Serve(ln)` chạy trong goroutine riêng. Nó tiếp nhận kết nối và để gRPC gọi các phương thức đã đăng ký. Khi Serve kết thúc, kênh serveErr mới nhận kết quả.
- `db.PingContext` không có dấu ngoặc gọi hàm. Ta đưa phép kiểm tra cho [Health.Add](../platform/health/health.go#L70) để dùng về sau. [MarkReady](../platform/health/health.go#L79) đánh dấu khởi động xong. Mỗi lượt [/readyz](../platform/health/health.go#L113) còn kiểm tra PostgreSQL và có thể trả 503 nếu phụ thuộc lỗi. Trạng thái gRPC health được đặt SERVING riêng ở trên.
- [select dòng 108](agentmanagement.go#L108) chờ Serve kết thúc hoặc context bị huỷ. Đừng đọc tiếp stopGRPC ngay. Hãy để Run đứng đây trong suốt các mục 4–7. Các yêu cầu của KT-05 vẫn được xử lý ở goroutine khác.

## 4. Quản trị viên tạo token cho KT-05

Hãy tưởng tượng service vẫn chạy ở cửa sổ thứ nhất. Bạn mở cửa sổ thứ hai và chạy `edr-agent-management token create --group lab --max-uses 1` trong môi trường đã có cấu hình database. Lệnh Compose đầy đủ ở [README dòng 29](../../README.md#L29).

**Quay lại main từ đầu, lần này trong tiến trình khác.** [Command dòng 54](cli.go#L54) chuyển cho [tokenCreateCommand dòng 194](cli.go#L194) context, các tuỳ chọn sau hai từ đầu và nơi ghi kết quả. Hàm [openDatabaseFromEnv](cli.go#L275) mở pool riêng, chạy Migrate như bước 3. Nếu migration lỗi, nó đóng pool rồi trả lỗi. Tiến trình này và service chia sẻ dữ liệu qua PostgreSQL dù không hề dùng chung biến Go.

Ở [cli.go dòng 207](cli.go#L207), ta truyền vào [CreateToken](token.go#L51) một `TokenSpec`. Đây là cách gom các tham số có liên quan vào một struct.

| Trường | Giá trị ví dụ | Lấy từ đâu và để làm gì? |
| --- | --- | --- |
| `Group` | `lab` | Giá trị của --group. Agent đăng ký thành công được gán vào nhóm này. |
| `MaxUses` | 1 | Giá trị của --max-uses. Chỉ cho phép một lần đăng ký thành công. |
| `TTL` | 24 giờ | Mặc định của --ttl. Đây là thời hạn token, khác thời hạn chứng chỉ Agent. |
| `CreatedBy` | `cli` | Lệnh quản trị điền nguồn tạo token. |

Đọc chữ ký `CreateToken(ctx context.Context, db *sql.DB, spec TokenSpec) (string, error)`. “Cho tôi context, pool và quy định sử dụng. Tôi trả chuỗi token cùng lỗi nếu có.” Nhóm hoặc người tạo trống, hay số lượt không dương đều bị từ chối.

1. [Dòng 55–59](token.go#L55) sinh 32 byte ngẫu nhiên rồi băm bằng SHA-256. Mình gọi giá trị gốc là T, giá trị băm là H. Database chỉ cần H để sau này đối chiếu.
2. [Dòng 61–75](token.go#L61) mở giao dịch. Giao dịch giúp ghi nhiều thay đổi thành một lần xác nhận chung. Nếu tên nhóm đã có, câu SQL dùng lại nhóm đó. `RETURNING group_id` trả mã nhóm. `Scan(&groupID)` nhận địa chỉ biến để ghi kết quả vào.
3. [Dòng 82–89](token.go#L82) ghi một dòng [enrollment_token](migrations/00002_dang_ky_agent.sql#L22) gồm H, nhóm, số lượt, hạn và người tạo. Lúc này used_count mặc định 0. PostgreSQL tính thời điểm hết hạn theo đồng hồ của nó. Commit thành công mới trả token.
4. [Dòng 92](token.go#L92) ghép [tiền tố edrenr_](../contract/enrollcontract/enrollcontract.go#L26) với T đã mã hoá base64url. Base64 chỉ là cách biểu diễn byte bằng chữ. Đừng đưa chuỗi token thật vào log hoặc bài giảng.

Về [cli.go dòng 208–212](cli.go#L208), token được ghi ra stdout. Nếu bạn thấy `token=$(...)` trong README, đó là shell giữ đầu ra vào một biến để chuyển cho Agent. Tiến trình CLI đóng pool rồi kết thúc. Nếu việc in lỗi sau khi Commit, dòng token vẫn đã được ghi trong database.

## 5. KT-05 đăng ký, lúc này mới đi vào Enroll

### 5.1. Đi từ Agent sang Gateway rồi tới Management

**Phía Agent.** Trong [EnsureEnrolled dòng 83](../agentsim/enroll.go#L83), st là nơi giữ trạng thái SQLite, cfg chứa thông tin Gateway, CA và token. Nếu chưa cài, [install](../agentsim/enroll.go#L161) tạo khoá và lưu trạng thái lần cài. Mình gọi mã lần cài đó là I. Nếu đã có chứng chỉ và chưa ghi nhận thu hồi, [dòng 107](../agentsim/enroll.go#L107) trả danh tính cũ, cờ false và lỗi nil. Trường hợp này không gọi server xin chứng chỉ lần nữa.

Với máy vừa cài, [dòng 113](../agentsim/enroll.go#L113) tạo CSR, tức yêu cầu cấp chứng chỉ có khoá công khai cùng chữ ký của Agent. Agent giữ khoá riêng. [Dòng 128](../agentsim/enroll.go#L128) gửi token, CSR dạng nhị phân DER, I và thông tin Máy. Đánh dấu dòng 139 để lát nữa quay lại. Bây giờ Agent đang đợi kết quả gRPC.

**Phía Gateway.** Chuyển sang [enrollProxy.Enroll dòng 278](../agentgateway/server.go#L278). Nếu kết nối có chứng chỉ, Gateway kiểm tra tình trạng thu hồi. Agent mới có thể gọi Enroll khi chưa có chứng chỉ riêng. Gateway kiểm tiền tố token, kích thước CSR từ 1 đến 4096 byte và định dạng UUID của I.

Ở [dòng 306](../agentgateway/server.go#L306), Gateway gọi `p.am.Enroll(callCtx, &amv1.EnrollRequest{Request: req, PeerIp: peerIP(ctx)})`. Bạn tách nó thành ba ý.

- `p.am` là client gRPC của Gateway để gọi Agent Management. `callCtx` có hạn chờ mặc định 5 giây.
- `Request` mang nguyên nội dung Agent gửi. `PeerIp` bổ sung địa chỉ mà Gateway quan sát được. Đó là lý do khi sang Management ta phải mở lớp ngoài.
- Đường Agent đến Gateway dùng TLS. Đường [gRPC nội bộ trong lab](../agentgateway/agentgateway.go#L271) dùng mạng nội bộ và cấu hình không bật TLS cho chặng này.

**Tại sao tìm định nghĩa Enroll lại nhảy vào gen?** [Client sinh sẵn dòng 59](../../gen/edr/internalapi/agentmanagement/v1/agent_management_grpc.pb.go#L59) gửi RPC qua mạng. Phía nhận có [handler sinh sẵn dòng 145](../../gen/edr/internalapi/agentmanagement/v1/agent_management_grpc.pb.go#L145) giải mã yêu cầu rồi gọi phương thức trên đối tượng đã đăng ký ở bước 3.4. Từ đó bạn nhảy tới [enroll.go dòng 94](enroll.go#L94). Cả Agent và Gateway lúc này đều đang đợi phía sau trả lời.

### 5.2. Management kiểm tra gì trước khi chạm vào token trong database?

```go
func (s *service) Enroll(ctx context.Context, req *amv1.EnrollRequest) (*amv1.EnrollResponse, error)
```

`s` là đối tượng giữ db, ca và opts. `ctx` là context của lần gọi này, nhận hạn chờ từ phía Gateway. Nó khác với context quản lý vòng đời toàn service. `req` là yêu cầu nội bộ. Hàm trả con trỏ đến phản hồi nội bộ nếu thành công, hoặc lỗi gRPC nếu thất bại.

1. [Dòng 95–102](enroll.go#L95) dùng `req.GetRequest()` lấy yêu cầu gốc vào r và đọc I thành UUID. Thiếu yêu cầu hoặc I sai thì trả InvalidArgument.
2. Dừng ở [dòng 106](enroll.go#L106) rồi sang [parseAgentCSR dòng 283](enroll.go#L283). Hàm nhận `der []byte`, giải mã CSR, kiểm chữ ký rồi thử lấy `pub, ok := csr.PublicKey.(*ecdsa.PublicKey)`. Nếu kiểu sai hoặc đường cong khác P-384, hàm trả lỗi. Trong biểu thức `!ok || pub.Curve != elliptic.P384()`, khi vế đầu đúng thì Go bỏ qua vế sau. Không cần đọc Curve từ một con trỏ không hợp lệ.
3. **Về [dòng 107–115](enroll.go#L107)** với khoá công khai pub. Lỗi thì trả INVALID_CSR. Thành công thì đổi khoá sang dạng chuẩn rồi tính SHA-256 để nhận diện khoá. Tên tự khai trong CSR không được dùng để quyết định danh tính.
4. [Dòng 117](enroll.go#L117) chuyển sang [hashToken](token.go#L103). Nó bỏ tiền tố, giải mã base64url, kiểm đúng 32 byte rồi băm T. Về dòng 118, ok bằng false thì trả TOKEN_INVALID. Nếu ok là true ta mới biết token đúng **định dạng**. Để biết token có tồn tại, còn hạn và còn lượt, ta phải hỏi PostgreSQL.
5. [Dòng 122–128](enroll.go#L122) gom thông tin Máy, I, khoá công khai, giá trị băm khoá công khai và H của token vào [checkedEnroll](enroll.go#L145). Có hai giá trị băm khác nhau nhé. Một cái để ghi nhận khoá của Agent, cái kia để tìm token. Biểu thức `pubHash[:]` tạo một lát cắt byte từ mảng 32 byte.

### 5.3. Sang enrollTx, phần giữ cho dữ liệu nhất quán

[enrollTx dòng 169](enroll.go#L169) nhận receiver s, context của RPC và `in checkedEnroll` vừa tạo. Ba kết quả là phản hồi dành cho Agent, mã Agent để ghi log và lỗi. Khi thất bại, hai kết quả đầu thường là nil và uuid.Nil.

**Mở giao dịch ở [dòng 172–177](enroll.go#L172).** `s.db.BeginTx(ctx, nil)` dùng tuỳ chọn giao dịch mặc định. Từ đây mọi câu SQL cần chung giao dịch đều gọi qua tx. `defer func() { _ = tx.Rollback() }()` để sẵn đường lui khi hàm thoát. Nếu đã Commit thành công, Rollback không thể xoá dữ liệu vừa xác nhận. Dấu gạch dưới bỏ qua kết quả của lần dọn dẹp đó.

**Khoá dòng token ở [dòng 187–191](enroll.go#L187).** Bạn thử đọc câu SQL bằng lời. “Tìm token có giá trị băm H, lấy mã token, mã nhóm, giới hạn, số lượt đã dùng và hai cờ thu hồi, quá hạn. Khoá dòng đó cho tới khi giao dịch xong.” `$1` nhận in.tokenHash. Sáu địa chỉ sau Scan tương ứng sáu cột theo thứ tự.

Giả sử KT-05 và KT-06 cùng cầm token chỉ còn một lượt. KT-05 lấy khoá dòng trước. KT-06 phải đợi. Nếu KT-05 Commit thành công, KT-06 tiếp tục với used_count bằng 1. Nếu KT-05 Rollback, lượt vẫn còn. [Bài test hai yêu cầu tranh lượt cuối](../../test/integration/enroll_test.go#L222) kiểm tra đúng tình huống này.

| [Điều kiện xét từ trên xuống](enroll.go#L192) | Kết quả | Có đi đến ký chứng chỉ không? |
| --- | --- | --- |
| Không có dòng hoặc token đã bị thu hồi | TOKEN_INVALID | Không |
| Lỗi truy vấn khác | Lỗi nội bộ | Không |
| expires_at đã tới hoặc đã qua | TOKEN_EXPIRED | Không |
| used_count ≥ max_uses | TOKEN_EXHAUSTED | Không |
| Còn hạn, chưa thu hồi, số lượt là 0/1 | [Dòng 205](enroll.go#L205) tăng used_count lên 1 trong giao dịch | Có |

**Quay về câu hỏi lúc học lab.** Trong lab mTLS nhỏ, trừ lượt trước khi kiểm CSR có thể làm mất lượt khi CSR sai. Backend kiểm CSR trước khi mở giao dịch. Ngoài ra nếu lỗi sau khi tăng used_count nhưng trước khi Commit, cả thay đổi này cũng được hoàn tác.

**Sinh danh tính rồi gọi CA.** [Dòng 211–223](enroll.go#L211) tạo UUID mới cho Agent, mình gọi là A. Tiếp đó newSerial sinh số sê-ri S của chứng chỉ. Thời gian được lấy tới giây để mốc hiệu lực trong chứng chỉ và database khớp nhau.

Dừng ở dòng 223, sang [ca.go dòng 255](ca.go#L255). Đây là lần thứ ba gặp CreateCertificate.

| Giá trị từ enrollTx | Tham số của signAgentCert | Dùng để làm gì? |
| --- | --- | --- |
| `s.ca` | `c *CA` | Receiver giữ chứng chỉ và khoá ký CA. |
| `in.pub` | `pub *ecdsa.PublicKey` | Khoá công khai lấy từ CSR đã kiểm tra. |
| `agentID.String()` | `agentID string` | Ghi A vào tên và URI `urn:edr:agent:A`. A là ký hiệu rút gọn cho UUID thật. |
| `serial` | `serial *big.Int` | Số sê-ri S dùng khi kiểm tra và thu hồi. |
| `now` | `now time.Time` | Mốc tính hiệu lực, bắt đầu lùi một giờ. |
| `s.opts.AgentCertTTL` | `validity time.Duration` | Tính lúc hết hạn của chứng chỉ client. |

Ở [ca.go dòng 275](ca.go#L275), vị trí thứ tư nhận pub của KT-05, vị trí cuối nhận c.key của CA. Mục đích chứng chỉ là ClientAuth. Tạo URI hoặc ký lỗi thì trả lỗi cho giao dịch. Thành công thì dòng 279 trả byte DER. Khoá riêng của Agent vẫn ở KT-05.

**Quay lại [enroll.go dòng 224](enroll.go#L224).** certDER nhận kết quả. Phản hồi có A, chứng chỉ DER và chuỗi chứng chỉ CA. [Dòng 237](enroll.go#L237) chuyển phản hồi protobuf thành byte để lưu. Tới đây đã ký xong mà **chưa gửi gì về Agent**.

| Thao tác tiếp theo | Cột bạn nên theo dõi | Nếu lỗi |
| --- | --- | --- |
| [INSERT agent](enroll.go#L244) | [agent](migrations/00002_dang_ky_agent.sql#L55) giữ A, I, băm khoá, nhóm, token_id, dữ liệu Máy và phản hồi. Trạng thái mặc định active. | Trùng [install_id đang active hoặc lost](migrations/00002_dang_ky_agent.sql#L92) thì trả INSTALL_ID_CONFLICT nếu đã tới nhánh này. |
| [INSERT agent_certificate](enroll.go#L261) | [agent_certificate](migrations/00002_dang_ky_agent.sql#L101) gắn S dạng hex với A, thời gian hiệu lực, ban đầu chưa thu hồi. | Trả lỗi và hoàn tác giao dịch, kể cả dòng agent và lượt token. |
| [Commit](enroll.go#L270) | Xác nhận cùng lúc lượt token, Agent và chứng chỉ. | Nếu Commit báo lỗi, hàm không trả thành công cho Agent. |

### 5.4. Chiều về của Enroll

| Quay về đâu? | Biến nhận và việc xảy ra |
| --- | --- |
| [enroll.go dòng 273](enroll.go#L273) → [dòng 129](enroll.go#L129) | `resp, agentID, err` nhận phản hồi, A và nil. Lỗi nghiệp vụ đã là gRPC status được chuyển tiếp. Lỗi nội bộ được ghi log và trả thông báo chung. |
| [enroll.go dòng 138–139](enroll.go#L138) | Management ghi log agent_id, install_id và peer_ip rồi bọc phản hồi gửi Gateway. |
| [Gateway dòng 307](../agentgateway/server.go#L307) | Gateway lấy `resp.GetResponse()` trả về Agent. Lỗi nghiệp vụ giữ nguyên lý do, lỗi hạ tầng được đổi thành SERVER_UNAVAILABLE để Agent biết có thể thử lại. |
| [Agent dòng 139–149](../agentsim/enroll.go#L139) | [checkEnrollResponse](../agentsim/enroll.go#L189) kiểm CA, khoá công khai và URI, sau đó lưu A cùng chứng chỉ vào SQLite. Hàm trả danh tính, true và nil. |

Có một khoảng thời gian rất đáng nhớ. PostgreSQL có thể đã Commit xong nhưng Agent mất mạng trước khi lưu chứng chỉ. Phase 0 chưa bảo đảm gửi lại cùng install_id sẽ lấy được cùng phản hồi. Nếu token một lượt đã hết, nhánh TOKEN_EXHAUSTED còn chạy trước nhánh kiểm trùng install_id. Việc chạy lại lệnh enroll và thấy `reused` chỉ chứng minh Agent đọc được danh tính cục bộ mà nó đã lưu thành công.

## 6. Mở phiên mTLS, tại sao cần hỏi Management thêm lần nữa?

Bạn thử nghĩ thế này. Lúc cấp chứng chỉ, CA xác nhận khoá công khai này thuộc Agent A. Ngày mai quản trị viên thu hồi chứng chỉ đó. Các byte trong chứng chỉ đã nằm trên KT-05 đâu có tự thay đổi. Vậy khi Agent quay lại, ai biết quyết định mới nhất?

### 6.1. Ba nơi cùng có tên OpenSession

| Đường đi lúc mở phiên | Trách nhiệm |
| --- | --- |
| [Agent gọi OpenSession](../agentsim/kt05.go#L116) → [agentsim/session.go dòng 90](../agentsim/session.go#L90) | Nhận ctx, cấu hình kết nối, danh tính và SQLite. Mở stream Connect qua mTLS, gửi [Hello](../agentsim/session.go#L114) rồi chờ phản hồi ở dòng 124. |
| [Gateway nhận Connect](../agentgateway/session.go#L95) → [openSession dòng 256](../agentgateway/session.go#L256) | Lấy A từ chứng chỉ TLS đã xác minh. Gửi A, S và mã Gateway tới Management. Tham số leaf là chứng chỉ Agent, log dùng để ghi nguyên nhân từ chối. |
| [Management nhận OpenSession](session.go#L35) | Nhận ctx của RPC và yêu cầu nội bộ, hỏi PostgreSQL xem cặp A và S có được mở phiên ngay lúc này không. |

Trước khi gọi Management, [Gateway dòng 130–148](../agentgateway/session.go#L130) kiểm tra frame đầu là Hello, install_id có dạng UUID và queue_epoch có đúng độ dài. Giá trị install_id do client khai không được dùng thay A. Nếu danh sách cục bộ đã có S bị thu hồi thì Gateway từ chối ngay. Nếu chưa thấy S, Gateway vẫn hỏi Management. Đây là điểm mấu chốt của ví dụ đầu bài.

### 6.2. Đi qua câu JOIN bằng giá trị cụ thể

Dừng phía Gateway ở [dòng 259](../agentgateway/session.go#L259). Sang [session.go dòng 35](session.go#L35) bên Management. Receiver s vẫn là đối tượng ở mục 3.4. Hàm đọc A thành UUID trước, sai định dạng thì trả InvalidArgument. Bây giờ mở [dòng 49–53](session.go#L49).

```sql
SELECT a.lifecycle IN ('active', 'lost'), a.group_id, c.revoked_at IS NOT NULL
FROM agent a
JOIN agent_certificate c ON c.agent_id = a.agent_id AND c.serial_hex = $2
WHERE a.agent_id = $1
```

`a` là tên ngắn của bảng agent. `c` là tên ngắn của agent_certificate. Thay `$1` bằng A và `$2` bằng S trong đầu. Truy vấn tìm đúng Agent A, rồi chỉ ghép với chứng chỉ S thuộc về chính A. Lấy mã Agent này ghép với số sê-ri của Agent khác thì không có dòng khớp.

`Scan(&live, &groupID, &revoked)` ghi ba kết quả theo thứ tự. Với KT-05 vừa đăng ký, `live = true`, groupID là mã nhóm lab và `revoked = false`. Ở đây live nghĩa là trạng thái vòng đời thuộc active hoặc lost. Nó không nói Máy đang online.

| [Nhánh kiểm tra](session.go#L54) | Kết quả |
| --- | --- |
| Không có cặp A và S | UNENROLLED |
| Lỗi truy vấn khác | Ghi log, trả Internal |
| revoked bằng true | CERT_REVOKED, kể cả khi live vẫn đúng |
| live bằng false | UNENROLLED |
| Qua hết | Tạo UUID phiên mới rồi trả SessionId và GroupId. Nếu không tạo được UUID, trả Internal. |

**Chiều về.** [Management dòng 73](session.go#L73) trả về [Gateway dòng 265](../agentgateway/session.go#L265). Nếu từ chối, Gateway đổi lý do sang mã đóng phiên tương ứng, lỗi hạ tầng thành SERVER_UNAVAILABLE. Nếu thành công, [Connect dòng 152–167](../agentgateway/session.go#L152) dùng mã phiên để ghi log, lấy mốc từ database riêng rồi gửi HelloResult chứa thời gian server, chu kỳ heartbeat và các mốc nhận. Nếu đọc mốc thất bại thì phiên vẫn có thể bị đóng dù Management đã duyệt.

Về [Agent dòng 127–142](../agentsim/session.go#L127). Agent đọc HelloResult, áp dụng các mốc, bắt đầu heartbeat rồi trả đối tượng phiên về [kt05.go dòng 117](../agentsim/kt05.go#L117). Dòng 121 gọi Flush để gửi lô. [Gateway dòng 191](../agentgateway/session.go#L191) xử lý lô và trả Ack. **Đến đây Management không nhận ba bản ghi đăng nhập.** Nó cũng chưa lưu phiên vào bảng nào trong Phase 0. Mã phiên được sinh mới cho mỗi lần mở thành công.

## 7. Thu hồi chứng chỉ, lần theo hai đường khác nhau

### 7.1. Một tiến trình CLI ghi quyết định vào PostgreSQL

Giả sử quản trị viên chạy `cert revoke --agent-id` với UUID A của KT-05. [Command dòng 56](cli.go#L56) chuyển tới [certRevokeCommand dòng 228](cli.go#L228). Hàm đọc cờ, chuyển chuỗi agent-id thành UUID rồi mở database. [Dòng 249](cli.go#L249) gọi [RevokeCertificates](revocation.go#L63) với ctx, db và `spec RevokeSpec`.

Đọc thử điều kiện `if byAgent == bySerial`. Hai biến đều là bool. Nếu cả hai false thì chưa chọn tiêu chí nào. Nếu cả hai true thì chọn thừa. Vì vậy chỉ trường hợp một đúng, một sai mới được đi tiếp. Nếu dùng số sê-ri thì nó phải là chuỗi hex chữ thường, không có số 0 thừa ở đầu.

Ở [revocation.go dòng 74–78](revocation.go#L74), PostgreSQL cập nhật các chứng chỉ khớp và có `revoked_at IS NULL`. Mỗi chứng chỉ vừa bị thu hồi được ghi thời điểm và một số thứ tự `revocation_seq`. `RETURNING` đưa chính những dòng vừa đổi về cho Go. Hàm duyệt rows, đọc từng dòng vào struct rồi append vào danh sách. Lỗi truy vấn, đọc dòng hay duyệt kết quả đều được trả về.

**Về [cli.go dòng 250](cli.go#L250).** Có kết quả thì in số sê-ri, A và số thứ tự thu hồi. Nếu không cập nhật dòng nào, [hàm còn kiểm tra sự tồn tại](revocation.go#L100). Không tìm thấy gì thì báo lỗi. Tìm thấy nhưng đã thu hồi thì trả danh sách rỗng, không lỗi, CLI in `already revoked`. Lệnh chạy lần hai không tạo thêm số thứ tự thu hồi.

### 7.2. Phiên mới bị chặn khi nào?

Quay lại đúng câu JOIN ở mục 6.2. Hai hàng dữ liệu dưới đây là kết quả mình quan sát với PostgreSQL tạm. Mình rút gọn UUID thành A, số sê-ri thành S cho dễ đọc.

| Thời điểm | Agent | lifecycle | Chứng chỉ | revoked_at có giá trị? | revocation_seq |
| --- | --- | --- | --- | --- | --- |
| Sau đăng ký | A | active | S | Không | NULL |
| Sau cert revoke | A | active | S | Có | 1 |

Vậy lúc này `live = true` nhưng `revoked = true`. [session.go dòng 61](session.go#L61) từ chối ngay. **Lệnh thu hồi thay đổi chứng chỉ. Cột lifecycle của Agent vẫn giữ nguyên.** Đây là đáp án cho câu hỏi đầu bài.

Ngay cả khi Gateway chưa tải danh sách mới, lần OpenSession kế tiếp sau khi cập nhật đã hoàn tất vẫn đọc được quyết định từ PostgreSQL. Trong lần chạy minh hoạ, log của Gateway ghi chính Agent Management đã từ chối phiên đó.

### 7.3. Phiên đang mở nhận tin từ đâu?

Mình cần lùi lại thời điểm Gateway khởi động. Từ [agentgateway.go dòng 197–216](../agentgateway/agentgateway.go#L197), một goroutine đã chạy [RevocationList.Run](../agentgateway/revocation.go#L118). Nó nạp danh sách lần đầu rồi hỏi định kỳ. Vòng này có thể gọi Management ngay cả khi chưa có Agent nào đăng ký.

1. [refresh dòng 172](../agentgateway/revocation.go#L172) dùng mốc lần trước để hỏi phần mới. Khi nạp toàn bộ, nó bắt đầu từ 0. [Mặc định](../agentgateway/agentgateway.go#L73) hỏi mỗi 10 giây, nạp toàn bộ mỗi 5 phút. Nếu mất kết nối, đó là lịch thử chứ không bảo đảm thời điểm nhận được dữ liệu.
2. Dừng Gateway ở [dòng 182](../agentgateway/revocation.go#L182). Sang [Management dòng 123](revocation.go#L123). `ListRevokedCertificates(ctx, req)` nhận context và hai giá trị chính. AfterSeq là mốc Gateway đã đọc, PageSize là số dòng tối đa muốn lấy. Số âm bị trả InvalidArgument. PageSize bằng 0 dùng 1000, lớn hơn 1000 bị giới hạn về 1000.
3. [Truy vấn dòng 136](revocation.go#L136) lấy các dòng có số thứ tự lớn hơn mốc, sắp tăng dần, đọc thêm một dòng để biết còn trang sau. Ví dụ đang có 11, 12, 13, Gateway xin 2 dòng sau 10. Server trả 11 và 12, LastSeq bằng 12, HasMore bằng true. Lần sau hỏi sau 12 sẽ lấy được 13. Lỗi đọc database trả Internal.
4. **Về [Gateway dòng 183–194](../agentgateway/revocation.go#L183).** Gateway gom các sê-ri, hỏi tiếp tới hết trang. [Dòng 196–223](../agentgateway/revocation.go#L196) cập nhật danh sách trong bộ nhớ và đóng các kênh thông báo đang theo dõi S.
5. [Connect dòng 173](../agentgateway/session.go#L173) đã gọi [watch](../agentgateway/revocation.go#L256) khi phiên mở. Kênh đóng làm nhánh [case <-revoked](../agentgateway/session.go#L236) chạy. [Vòng nhận frame](../agentgateway/session.go#L177) kết thúc phiên. Phía Agent, [rememberRevocation](../agentsim/revoked.go#L41) lưu dấu thu hồi vào SQLite để lần sau [EnsureEnrolled](../agentsim/enroll.go#L104) có thể dừng ngay.

Đừng nhầm hai con số. `acked_seq = 3` là mốc ba bản ghi telemetry do Gateway giữ. `revocation_seq = 1` là thứ tự thu hồi trong database Management vừa tạo cho lần thử. Hai số thuộc hai luồng dữ liệu khác nhau.

## 8. Khi tắt service, chúng ta quay lại hai câu select đã để chờ

Hãy quay về mục 3.4. Từ lúc KT-05 đăng ký tới giờ, [app.Run dòng 184](../platform/app/app.go#L184) và [agentmanagement.Run dòng 108](agentmanagement.go#L108) cùng đợi. Khi hệ điều hành gửi SIGTERM hoặc bạn bấm Ctrl+C, context tạo ở [app.Main dòng 97](../platform/app/app.go#L97) bị huỷ. Cả hai goroutine đều có thể được đánh thức. Không nên suy ra goroutine nào chắc chắn chạy trước.

| Chỗ đang đợi | Khi nhận tín hiệu |
| --- | --- |
| [app.Run](../platform/app/app.go#L187) | Trong nhánh ctx.Done, đánh dấu đang tắt để /readyz trả 503 rồi đợi runDone, mặc định tối đa 15 giây. Nếu runDone đã tới trước, select có thể nhận kết quả trực tiếp. |
| [agentmanagement.Run](agentmanagement.go#L112) | Ra khỏi select và gọi stopGRPC với server cùng hạn chờ. [DrainTimeout](../platform/config/config.go#L47) lấy hai phần ba của 15 giây, tức 10 giây theo mặc định. |

Đọc [stopGRPC dòng 129](agentmanagement.go#L129). `done := make(chan struct{})` tạo kênh chỉ dùng để báo xong. Một goroutine gọi GracefulStop để ngừng nhận lời gọi mới, chờ lời gọi đang xử lý xong rồi đóng done. Nếu hết thời gian trước khi done đóng, Stop buộc server dừng.

**Lần theo đường về cuối cùng.**

1. [agentmanagement.go dòng 115](agentmanagement.go#L115) lấy kết quả Serve từ serveErr. Khi dừng bình thường, hàm trả nil. Nếu Serve tự kết thúc bất thường trước tín hiệu, nhánh dòng 109 trả lỗi.
2. Trước khi thoát Run, [defer dòng 82](agentmanagement.go#L82) đóng pool PostgreSQL. Kết quả đi qua [callback dòng 38](../../cmd/edr-agent-management/main.go#L38), vào [runDone](../platform/app/app.go#L181).
3. [app.Run dòng 198](../platform/app/app.go#L198) tạo context dọn dẹp mới với hạn riêng 5 giây vì context cũ đã huỷ. Nó đóng HTTP quản trị, gửi nốt trace và gộp lỗi nếu có. Nếu service không trả lời kịp hạn ở bước trước, khung ghi nhận lỗi quá hạn.
4. [app.Main dòng 99](../platform/app/app.go#L99) gọi stop để ngừng theo dõi tín hiệu. Có lỗi thì in lỗi và thoát 1. Thành công thì quay về cuối [main.go](../../cmd/edr-agent-management/main.go#L40) và tiến trình kết thúc.

PostgreSQL và các tệp CA trên volume vẫn còn khi chỉ dừng service. Bộ nhớ của tiến trình thì mất. Bây giờ bạn thấy lý do InitCA biết dùng lại hai tệp cũ, còn Migrate biết bỏ qua phiên bản đã chạy rồi đấy.

## 9. Tự chạy và kiểm tra từng đoạn

### Những gì đã quan sát trong lần chạy minh hoạ

Mình build ba chương trình Go từ mã trong repo, chạy cổng loopback tạm với hai database trên PostgreSQL 16 tạm, CA và SQLite riêng. Mình dùng tên nhóm lab và token một lượt. Lần thử này không dùng dữ liệu trong Compose của bạn. Đây là kết quả đã rút gọn, các chữ A và S thay cho giá trị sinh ngẫu nhiên.

| Thao tác | Kết quả đã quan sát |
| --- | --- |
| Chạy ca init hai lần, cấp chứng chỉ Gateway, khởi động hai service | Hai lần báo cùng ngày hết hạn CA. Hai healthcheck đạt. |
| Tạo token rồi chạy enroll hai lần với cùng SQLite | `enrolled` rồi `reused` với cùng A. PostgreSQL ghi used_count = 1, max_uses = 1. |
| Chạy kt05 | `batches=1 acked=3 acked_seq=3`. |
| Thu hồi theo A hai lần | Lần đầu nhận S với revocation_seq = 1. Lần hai in `already revoked`. |
| Chạy kt05 lần nữa | Agent gửi 0 lô, nhận CLOSE_REASON_CERT_REVOKED, thoát 1 đúng dự kiến của ca lỗi. |
| Gửi SIGTERM cho hai service | Cả hai in “service đã dừng” và thoát 0. |

### Ba cách đọc lại bằng test

Từ gốc repo, cần Go theo [go.mod](../../go.mod) và Docker cho test tích hợp. Các lệnh dưới đây dùng môi trường test riêng. Không cần thu hồi chứng chỉ của Agent bạn đang dùng trong Compose.

```sh
go test -count=1 -v ./internal/platform/app ./internal/platform/health
go test -count=1 -v ./test/integration -run 'TestAgentEnrollsWithValidToken|TestEnrollRejectsInvalidCSRWithoutUsingToken|TestConcurrentEnrollsShareLastTokenUse'
go test -count=1 -v ./test/integration -run 'TestKT05ReceivesAck|TestRevokedCertificateCannotOpenSession|TestRevocationClosesOpenSession|TestListRevokedCertificatesPages'
```

Mình đã chạy trọn ba gói test trên và chúng đều đạt. [Bộ test tích hợp](../../test/integration/lab_test.go#L268) dựng gRPC server trong tiến trình test. Nếu đặt breakpoint ở main.go rồi chạy test tích hợp, chương trình sẽ không dừng ở đó. Để học main và tín hiệu dừng, hãy debug binary với cấu hình riêng hoặc xem [test app.Run](../platform/app/app_test.go#L70). Để học Enroll, debug [TestAgentEnrollsWithValidToken](../../test/integration/enroll_test.go#L41) và dùng các điểm dừng sau.

| Điểm dừng gợi ý | Biến nên xem | Thử đoán trước khi chạy tiếp |
| --- | --- | --- |
| [main.go 37](../../cmd/edr-agent-management/main.go#L37) rồi [38](../../cmd/edr-agent-management/main.go#L38) khi chạy service | cfg.GRPCAddr | Tại sao cùng biến cfg mà lần sau mới có giá trị mặc định? |
| [enroll.go 107](enroll.go#L107) | err, installID | Nếu CSR sai thì chương trình có đến BeginTx không? |
| [enroll.go 192](enroll.go#L192) | maxUses, usedCount, expired, revoked | Với 1 lượt đã dùng trên tối đa 1 lượt, nhánh nào chạy? |
| [enroll.go 270](enroll.go#L270) | agentID, serial | Đã ký chứng chỉ rồi, vì sao Agent vẫn đang đợi? |
| [session.go 54](session.go#L54) | live, revoked, groupID | Cặp true và true dẫn tới mã nào? |
| [revocation.go 154](revocation.go#L154) | pageSize, resp.LastSeq, resp.HasMore | Vì sao cần đọc thêm một dòng? |
| [agentmanagement.go 114](agentmanagement.go#L114) khi dừng service | ctx.Err(), cfg.ShutdownTimeout | Khi nào defer đóng database thực sự chạy? |

Điểm dừng là gợi ý để bạn tự quan sát. Thời gian dừng trong debugger có thể làm quá hạn RPC. Khi đi qua gRPC, đặt điểm dừng ở hai phía rồi dùng Continue để đến handler. Tránh in token, URL chứa mật khẩu hoặc khoá riêng vào log.

**Tự kể lại bài học.** Hãy chỉ ra ai tạo I, ai cấp A, ai giữ S và ai trả Ack. Sau đó thử giải thích vì sao một lần chạy lại lệnh enroll có thể không hề gọi Management, còn một phiên mới vẫn bị từ chối ngay sau khi thu hồi. Nếu trả lời được bằng các dòng code ở mục 5–7 thì bạn đã nối được vòng đời service với vòng đời một Agent.
