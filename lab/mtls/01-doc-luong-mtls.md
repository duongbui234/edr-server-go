# Cùng đọc bài lab mTLS từ dòng đầu tiên của main đến khi chương trình kết thúc

Bạn mở [main.go dòng 61](main.go#L61) bên trái, để bài này bên phải nhé. Mỗi lần mình bảo “sang file khác”, cứ giữ nguyên chỗ đang đọc trong `main`. Khi hàm bên kia trả kết quả, ta sẽ quay lại đây. Nếu trình soạn thảo chỉ mở đầu file, dùng chức năng đi tới dòng với số ghi trong liên kết.

Mình muốn bạn để ý một chuyện hơi lạ. Cùng một Gateway, cùng đường dẫn `/session`, cùng lô gồm ba bản ghi mà lần đầu bị từ chối, lần sau lại được nhận. Đến cuối, Agent còn giữ nguyên chứng chỉ mà lại bị từ chối. **Giữa ba lần ấy, thứ gì đã thay đổi và nó thay đổi ở dòng nào?**

## Trước khi chạy, mình đang đứng ở đâu?

Từ gốc repo, vào thư mục lab rồi chạy hai dòng sau. [go.mod](go.mod#L3) của lab khai báo Go 1.25.0. Mỗi lần chạy tạo CA, chứng chỉ, mã Agent và cổng mới. Hai tệp chứng chỉ công khai trong `out/` sẽ được ghi lại.

```sh
cd lab/mtls
go run .
```

Dấu chấm là package ở thư mục hiện tại. Cả bốn file Go đều ghi `package main`. Go biên dịch chúng cùng nhau. Trong package này, hàm ở file này có thể gọi thẳng hàm ở file kia. Chẳng hạn `main.go` gọi `LoadSchema()` dù bạn chỉ tìm thấy định nghĩa trong `proto.go`. Nếu chỉ đưa `main.go` cho `go run`, bạn bỏ sót các định nghĩa đó.

| File đang mở | Mình đang đóng vai ai? | Khi nào nên chuyển sang đây? |
| --- | --- | --- |
| [main.go](main.go#L61) | Người điều khiển bài thử, lúc là quản trị viên, lúc là Agent | Mỗi khi bắt đầu một bước hoặc cần biết kết quả được kiểm tra ở đâu. |
| [gateway.go](gateway.go#L30) | Gateway nhận yêu cầu | Khi mở cổng hoặc khi Agent vừa gửi HTTP. |
| [ca.go](ca.go#L33) | CA, bên cấp và ký chứng chỉ | Khi tạo CA, cấp chứng chỉ Gateway, ký chứng chỉ Agent hoặc đọc danh tính. |
| [proto.go](proto.go#L34) | Người giúp cả hai bên tạo, điền và đọc thông điệp | Khi gặp `s.New`, `set`, `get`, `which`. |
| [uplink.proto](uplink.proto#L102) | Bản mô tả thông điệp | Khi muốn tra một trường có kiểu gì hoặc số enum có ý nghĩa gì. File này không có hàm Go để chạy. |

Trong lab, tất cả nằm trong một tiến trình. Có hai cách chuyển chỗ đọc rất khác nhau.

- **Gọi hàm Go.** Gặp `ca := NewCA(...)`, ta sang đọc NewCA. Khi thấy `return`, ta quay về và đặt kết quả vào `ca`. Có thể hình dung bạn đánh dấu trang trước khi mở sang trang khác.
- **Gửi HTTP.** Gặp `c.Post(...)`, phía Agent gửi yêu cầu và chờ phản hồi. Gateway có luồng xử lý riêng. Ta chuyển mắt sang hàm xử lý đúng đường dẫn để xem bên kia làm gì. Khi Gateway ghi phản hồi, ta quay lại phía Agent đọc `resp`. Hai bên trao đổi qua kết nối thật trên máy bạn.

### Làm quen với ba hàm nhỏ trước đã

Trong [main.go dòng 35–59](main.go#L35), `var failed int` tạo một biến số nguyên có giá trị ban đầu là 0. Mình sẽ dùng nó ở cuối bài.

- `step(n int, title, why string)` in số bước, tiêu đề và lý do. Cách viết `title, why string` nghĩa là cả hai đều có kiểu chuỗi. Gọi `step` chỉ in chữ. Việc thật nằm ở các dòng kế tiếp.
- `expect(ok bool, msg string)` nhận kết quả đúng/sai và câu cần in. Nếu `ok` là `false`, nó tăng `failed` lên 1 rồi cho chương trình tiếp tục. Nếu ta **muốn** Gateway từ chối và Gateway từ chối đúng, bạn sẽ thấy dấu ✔.
- [must trong ca.go dòng 251](ca.go#L251) xử lý cặp kết quả `(giá trị, lỗi)`. Khi `err == nil`, hàm trả giá trị. Nếu có lỗi, `panic(err)` làm lần chạy này dừng vì lab không có chỗ phục hồi. Ký hiệu `[T any]` nghĩa là kiểu của giá trị có thể thay đổi theo lần gọi. Nhận khoá thì trả khoá, nhận dãy byte thì trả dãy byte.

## 0. Vào main, sao chưa thấy bước 1 đã sang proto.go?

**Đi từ [main.go dòng 64–65](main.go#L64) sang [proto.go dòng 34](proto.go#L34).**

```go
os.MkdirAll("out", 0o755)
schema := LoadSchema()
```

Dòng đầu tạo thư mục để lát nữa ghi chứng chỉ. `0o755` là quyền của thư mục. Lab bỏ qua lỗi của lệnh này. Dòng tiếp theo tạo biến mới bằng `:=`. Go tự suy ra kiểu của biến từ kết quả bên phải.

Đọc chữ ký `func LoadSchema() *Schema` thành tiếng nhé. “Hàm LoadSchema không cần mình đưa gì vào, chạy xong trả về một con trỏ tới Schema.” Con trỏ giúp các hàm tìm đến cùng một đối tượng. Bạn chưa cần học hết phần bộ nhớ để đọc tiếp.

1. [Dòng 22–23](proto.go#L22) có `//go:embed uplink.proto`. Khi biên dịch Go, nội dung file được đưa vào biến `uplinkProto`.
2. Khi chương trình chạy, `SourceAccessorFromMap` cho trình dịch protobuf biết muốn đọc tên `uplink.proto` thì lấy chuỗi nào. Đó là lý do hàm không cần nhận đường dẫn.
3. `c.Compile(context.Background(), "uplink.proto")` nhận ngữ cảnh gốc cho công việc này và tên cần dịch. Nó trả danh sách kết quả cùng lỗi. `must` giữ lại danh sách nếu thành công.
4. `return &Schema{fd: files[0]}` lấy phần tử đầu tiên, đưa bản mô tả vào trường `fd` và trả địa chỉ của cấu trúc vừa tạo. `&` ở đây là lấy địa chỉ, còn `*Schema` trong chữ ký là kiểu con trỏ.

**Quay về [main.go dòng 65](main.go#L65).** Bây giờ `schema` giúp ta tra xem một AgentFrame có thể chứa gì. Chưa có kết nối, chưa có bản ghi nào được gửi. Dòng tiếp theo thực sự chạy là 68.

## 1. Dựng CA, khởi động Gateway, chuẩn bị Agent

### 1.1. main gọi NewCA rồi nhận lại cái gì?

Ở [main.go dòng 70](main.go#L70), đọc `ca := NewCA("EDR Lab CA")`. Khi sang [ca.go dòng 57](ca.go#L57), chuỗi vừa truyền vào được gọi là `name`. Tên này để người đọc nhận ra CA. Chỉ đặt trùng tên chưa khiến một CA khác được tin.

Dừng ở dòng 60. Đọc câu lệnh lồng nhau từ trong ra ngoài.

```go
key := must(ecdsa.GenerateKey(elliptic.P384(), rand.Reader))
```

`elliptic.P384()` chọn đường cong dùng cho thuật toán chữ ký ECDSA. `rand.Reader` cung cấp dữ liệu ngẫu nhiên để tạo khoá. `GenerateKey` trả khoá riêng có kèm phần công khai và một lỗi. Vì hai giá trị ấy khớp với hai tham số của `must`, Go cho phép viết gộp như trên. Nếu tách ra để đọc thì tương đương với hai dòng dưới đây.

```go
value, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
key := must(value, err)
```

Giờ nhìn [ca.go dòng 64–91](ca.go#L64). `tmpl` là nội dung dự định ghi lên chứng chỉ. Khi thấy một khối dài như thế này, bạn chia các trường thành nhóm cho dễ nhớ.

| Trường | Câu hỏi nó trả lời trong lab |
| --- | --- |
| `SerialNumber` | Chứng chỉ nào? [randSerial](ca.go#L239) tạo số ngẫu nhiên. Đến bước 8 ta dùng số sê-ri để thu hồi đúng chứng chỉ. |
| `Subject.CommonName` | Chứng chỉ mang tên ai? Ở đây là giá trị của `name`. |
| `NotBefore`, `NotAfter` | Hiệu lực từ lúc nào đến lúc nào? Lab lùi lúc bắt đầu một giờ, đặt hạn CA sau 20 năm. |
| `IsCA`, `BasicConstraintsValid` | Đây có phải CA không và có ghi ràng buộc đó vào chứng chỉ không? |
| `KeyUsage` | Khoá được phép ký chứng chỉ và danh sách thu hồi. Lab thực tế ghi thu hồi vào một map trong bộ nhớ. |

Bây giờ tới [dòng 99](ca.go#L99). Đây là dòng đáng đọc chậm vì ta sẽ gặp lại nó ba lần với các giá trị khác nhau.

```go
der := must(x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key))
```

| Vị trí | Ý nghĩa | Lần này truyền gì? |
| --- | --- | --- |
| 1 | Nguồn ngẫu nhiên cho thao tác ký | `rand.Reader` |
| 2 | Muốn cấp chứng chỉ có nội dung gì? | `tmpl` |
| 3 | Ai cấp chứng chỉ này? | Cũng là `tmpl` vì CA đang tự ký. |
| 4 | Ghi khoá công khai của ai vào chứng chỉ? | `&key.PublicKey` của CA |
| 5 | Dùng khoá riêng nào để ký? | `key` của CA |

`der` là chứng chỉ ở dạng byte nhị phân. `ParseCertificate` đọc các byte đó thành cấu trúc Go để truy cập từng trường. `NewCertPool` tạo một tập chứng chỉ trống, `pool.AddCert(cert)` đưa CA vừa tạo vào tập. Hai bên trong lab được cấu hình tin CA này qua `Pool`.

**Quay lại [main.go dòng 71](main.go#L71).** `ca` bây giờ có `Cert` để chia sẻ, `key` để CA ký và `Pool` để cấu hình tin cậy. [writePEM](main.go#L416) nhận đường dẫn và các byte DER của chứng chỉ công khai, bọc chúng thành văn bản PEM rồi ghi vào `out/ca.pem`. Khoá riêng của CA vẫn ở trong bộ nhớ.

### 1.2. main gọi Gateway, Gateway lại gọi CA

Ở [main.go dòng 72](main.go#L72), bạn đặt một dấu nhớ tại `gw := StartGateway(ca, schema)`. Mình cần quay lại đây để gán `gw`.

Sang [gateway.go dòng 61](gateway.go#L61). Tham số `ca *CA` trỏ đến CA vừa tạo. `schema *Schema` trỏ đến bản mô tả đã nạp ở bước 0. Hàm trả `*Gateway`. Trong hàm, biến này có tên `g`.

Đọc [Gateway struct](gateway.go#L30) một lượt. `struct` gom nhiều trường liên quan thành một kiểu. `g.tokens` tra số lượt còn lại theo token. `g.revoked` tra tình trạng thu hồi theo số sê-ri. `g.acked` tra mốc nhận theo mã Agent. Ba bảng tra này là `map`. Ban đầu chúng đều trống. `g.pkg` chứa một dãy byte giả làm gói tải về.

**Khoan quay lại main.** Ở [gateway.go dòng 70](gateway.go#L70), ta thấy `ca.IssueServer("127.0.0.1")`. Đánh dấu thêm chỗ này rồi mở [ca.go dòng 120](ca.go#L120).

```go
func (c *CA) IssueServer(ip string) tls.Certificate
```

Bạn đọc thành lời thế này. “Nhờ CA đang có cấp cho mình một chứng chỉ server dùng ở địa chỉ IP này.”

- `(c *CA)` đứng trước tên hàm, gọi là **receiver**. Trong thân phương thức, `c` chính là đối tượng mà bên gọi viết là `ca`. Tên cục bộ thay đổi, ta vẫn đang dùng cùng CA.
- `ip string` nhận chuỗi `"127.0.0.1"`. Địa chỉ này được ghi vào phần SAN của chứng chỉ để Agent kiểm tra đúng địa chỉ đang gọi.
- `tls.Certificate` là kết quả dùng khi mở cổng TLS. Nó giữ chuỗi chứng chỉ cùng khoá riêng tương ứng để Gateway ký khi bắt tay.

[Dòng 122](ca.go#L122) tạo **một cặp khoá mới cho Gateway**. Biến cũng tên `key` giống trong NewCA, nhưng phạm vi của nó thuộc hàm IssueServer. Đừng nhầm `key` với `c.key` ở [dòng 147](ca.go#L147). Khoá công khai của Gateway được ghi lên chứng chỉ, còn khoá riêng CA ký chứng chỉ đó. Chứng chỉ có mục đích `ServerAuth` và thời hạn một năm trong lab.

**Quay về [gateway.go dòng 70](gateway.go#L70).** Giá trị vừa trả về nằm trong danh sách `Certificates`. Giờ ta mới đọc tiếp cấu hình.

| Trường | Cách hiểu khi đang đóng vai Gateway |
| --- | --- |
| `Certificates` | Tôi dùng chứng chỉ nào để Agent kiểm tra tôi? Khoá riêng đi kèm chỉ dùng tại chỗ. |
| `ClientAuth: tls.VerifyClientCertIfGiven` | Nếu Agent đưa chứng chỉ thì kiểm tra nó. Nếu Agent chưa có, vẫn cho bắt tay để có thể xin cấp lần đầu. |
| `ClientCAs: ca.Pool` | Khi Agent trình chứng chỉ, tôi tin CA nào để kiểm tra? |
| `MinVersion` | Hai phía trong lab yêu cầu tối thiểu TLS 1.3. |
| `NextProtos` | Hai bên có thể thoả thuận dùng HTTP/2 hoặc HTTP/1.1 bên trong kết nối TLS. |

Ở [dòng 89–93](gateway.go#L89), `mux` làm nhiệm vụ định tuyến. Bạn nhìn kỹ `g.handleEnroll` ở dòng 90 nhé. Sau cái tên ấy **không có dấu ngoặc gọi hàm**. Ta đang đưa cho mux một hàm để gọi sau này. Lúc này chưa có ai đăng ký cả.

| Khi nhận yêu cầu | Hàm mà thư viện HTTP sẽ gọi |
| --- | --- |
| `POST /enroll` | [g.handleEnroll](gateway.go#L180) |
| `POST /session` | [g.handleFrame](gateway.go#L235) |
| `GET /pkg/agent/{version}/{file}` | [g.handlePkg](gateway.go#L318) |

Ở [dòng 96–110](gateway.go#L96), `net.Listen("tcp", "127.0.0.1:0")` mở cổng trên máy của bạn. Số 0 nhờ hệ điều hành chọn cổng trống. `Handler` trỏ tới mux, `TLSConfig` là cấu hình vừa đọc. `ReadHeaderTimeout` giới hạn thời gian chờ đọc header. [refusals](main.go#L437) giữ lại log lỗi bắt tay thay vì in ra, để những ca cố tình làm bắt tay thất bại không lấn át kết quả bài học và để bước 5 đọc lại lý do.

```go
go srv.ServeTLS(ln, "", "")
g.URL = "https://" + ln.Addr().String()
return g
```

Đây là lúc chương trình có thêm một **goroutine**, tức một phần công việc Go có thể chạy đồng thời với phần đang đọc. `ln` là nơi lắng nghe kết nối. Hai chuỗi rỗng là đường dẫn file chứng chỉ và khoá, để trống vì chúng đã nằm trong TLSConfig. Nhờ từ khoá `go`, main không phải chờ server dừng mới làm tiếp. Lúc hàm trả về, cổng đã được mở, còn goroutine phục vụ yêu cầu được Go lập lịch chạy.

**Bây giờ mới về [main.go dòng 73](main.go#L73).** `gw` trỏ tới Gateway mà ban nãy ta gọi là `g`. Thử nhớ lại hai lần quay về nhé. IssueServer trả chứng chỉ cho StartGateway. StartGateway trả Gateway cho main.

### 1.3. Tạo token rồi chuyển vai từ Admin sang Agent

[gw.AddToken("tok-ketoan-1", 1)](gateway.go#L119) dùng `gw` làm receiver, nhận `tok` là tên token và `uses` là số lượt. Hàm khoá `g.mu`, gán `g.tokens[tok] = uses`, rồi mở khoá. Khoá đồng bộ `sync.Mutex` giúp các goroutine tránh cùng sửa dữ liệu một lúc. Nó khác với khoá mật mã dùng để ký.

Quay lại [main.go dòng 78–80](main.go#L78). Bây giờ chúng ta đóng vai Agent. `agentKey` là cặp khoá thứ ba, độc lập với khoá CA và Gateway. Lúc này Agent có khoá riêng nhưng **chưa có chứng chỉ**.

Sang [client ở main.go dòng 190](main.go#L190) với lời gọi `noCert := client(ca.Pool, nil)`.

- `roots` nhận `ca.Pool`. Agent dùng nó làm `RootCAs` để kiểm tra chứng chỉ Gateway. Hãy so với `ClientCAs` phía Gateway. Hai bên dùng cùng CA lab nhưng kiểm tra hai đối tượng khác nhau.
- `cert` có kiểu `*tls.Certificate`. Truyền `nil` nghĩa là chưa có chứng chỉ client, nên bỏ qua nhánh `if cert != nil`.
- `Transport` quy định cách mở và dùng kết nối. `ForceAttemptHTTP2` yêu cầu thử HTTP/2 dù đã tuỳ chỉnh TLS. `Timeout` cho phép tối đa 5 giây cho một yêu cầu, kể cả đọc phản hồi.

**Về dòng 80.** Hàm trả về `*http.Client` được đặt tên `noCert`. Tạo client mới chỉ chuẩn bị cách kết nối. Đến khi gọi Post hoặc Do thì mới phát sinh yêu cầu.

## 2. Chưa có chứng chỉ, sao Agent vẫn gọi được Gateway?

Ở [main.go dòng 85](main.go#L85), bạn thấy một câu lệnh khá dài.

```go
st, code := postFrame(noCert, gw.URL, buildBatch(schema, 1, 3))
```

Mình tách riêng lời gọi bên trong để bạn nhìn thứ tự thực hiện. Hai dòng sau diễn đạt cùng công việc, bạn không cần sửa file.

```go
frame := buildBatch(schema, 1, 3)
st, code := postFrame(noCert, gw.URL, frame)
```

### 2.1. Sang buildBatch, lúc này vẫn là Agent

Mở [main.go dòng 282](main.go#L282). `s` nhận `schema`. `first` nhận số thứ tự đầu tiên là 1, kiểu `int64`. `count` nhận số lượng là 3, kiểu `int`. Hai con số này có vai trò khác nhau. Lát nữa truyền `5, 2` thì lô chỉ có số 5 và 6.

Hàm này dựng dữ liệu từ trong ra ngoài. Bạn cứ tưởng tượng mình đang điền một biểu mẫu có nhiều dòng.

1. Ở dòng 284, `s.New("TelemetryBatchV1")` gọi [proto.go dòng 54](proto.go#L54). Phương thức tra kiểu theo tên trong `s.fd` rồi trả một thông điệp rỗng. Quay về dòng 286, `Mutable(...).List()` lấy danh sách `events` có thể thêm phần tử.
2. Vòng `for i := 0; i < count; i++` lặp với `i` bằng 0, 1, 2. Mỗi lần tạo một [AuthenticationV1](uplink.proto#L141) mô phỏng tài khoản `ketoan01` đăng nhập qua mạng thất bại, mã Windows 4625. Các bản ghi này được tạo bằng Go, bạn không cần đăng nhập sai trên máy thật.
3. Thử dừng ở `set(a, "account", vStr("ketoan01"))`. [vStr](proto.go#L116) bọc chuỗi Go thành giá trị mà protobuf hiểu. [set](proto.go#L71) nhận thông điệp muốn sửa, tên trường và giá trị. Nó sửa trực tiếp `a` nên không cần viết `a = set(...)`. Tương tự, `vEnum` bọc lựa chọn có tên, `vI64` bọc số nguyên có dấu, `vU32` bọc số nguyên không dấu, `vBytes` bọc dãy byte, `vMsg` bọc thông điệp con.
4. Trở lại [dòng 295–299](main.go#L295). Mỗi lần lặp tạo `TelemetryItemV1`, thêm thời điểm, đặt phần `authentication` rồi nối vào danh sách. Hết vòng lặp ta có ba phần tử.
5. [Dòng 303–308](main.go#L303) tạo [UplinkBatch](uplink.proto#L41). Phần đầu cho biết luồng telemetry, bắt đầu từ số 1, có 3 bản ghi, định dạng phiên bản 1. `proto.Marshal(pay)` biến danh sách bên trong thành dãy byte đặt ở trường `payload`.
6. [Dòng 311–313](main.go#L311) gắn lô vào trường `batch` của [AgentFrame](uplink.proto#L102) và trả về `f`. Từ khoá `oneof` trong proto cho biết tại một thời điểm phần thân chỉ chọn một loại, ở đây là batch.

**Quay về dòng 85.** Mình mới tạo xong tham số thứ ba. Chưa gửi đi đâu hết.

### 2.2. Sang postFrame rồi chuyển sang góc nhìn Gateway

Ở [main.go dòng 325](main.go#L325), `c` là client `noCert`, `base` là địa chỉ `gw.URL`, `f` là frame vừa tạo. Dòng 326 làm ba việc.

- `proto.Marshal(f)` mã hoá cả frame thành byte. Lúc nãy Marshal phần payload, lần này Marshal lớp ngoài.
- `bytes.NewReader(...)` cho HTTP một nguồn có thể đọc các byte đó.
- `c.Post` nhận URL đầy đủ, kiểu nội dung `application/x-protobuf` và nguồn dữ liệu. Agent gửi yêu cầu rồi chờ phản hồi.

**Dừng phía Agent tại dòng 326.** Đừng bấm theo thư viện HTTP ngay. Nhớ bảng định tuyến ở [gateway.go dòng 91](gateway.go#L91) chứ? Đây là POST /session, nên ta chuyển sang [handleFrame dòng 235](gateway.go#L235).

Trong lúc mở kết nối, Agent kiểm chứng chỉ Gateway bằng CA đã tin và địa chỉ đang gọi. Gateway yêu cầu chứng chỉ client, nhưng cho phép client chưa có chứng chỉ đi tiếp. Lúc này thư viện HTTP mới có thể chuyển yêu cầu tới handler.

```go
func (g *Gateway) handleFrame(w http.ResponseWriter, r *http.Request)
```

`g` là Gateway đang phục vụ. `r` là yêu cầu tới, gồm đường dẫn, header, nội dung và thông tin TLS. `w` cho phép handler ghi câu trả lời về phía Agent. Thư viện HTTP cung cấp hai giá trị này. Hàm không khai báo kết quả trả về vì phản hồi đi qua `w`.

[Dòng 236](gateway.go#L236) gọi [g.peer(r) ở dòng 145](gateway.go#L145). Vì `r.TLS.PeerCertificates` có độ dài 0, dòng 147 trả ngay ba giá trị. Thử thay chúng vào đầu handleFrame.

| Biến nhận | Giá trị | Ý nghĩa |
| --- | --- | --- |
| `agentID` | `""` | Chưa xác định được Agent. |
| `hasCert` | `false` | Client chưa trình chứng chỉ. |
| `revoked` | `false` | Chưa có chứng chỉ để tra thu hồi. |

Quay lại [dòng 237](gateway.go#L237). Dấu `!` là phủ định, nên `!hasCert` bằng true. [writeCode](gateway.go#L341) lấy `w`, mã HTTP 401 và chuỗi `NO_CLIENT_CERT`. Nó đặt kiểu nội dung JSON, ghi mã trạng thái rồi ghi thân phản hồi. Dòng 239 kết thúc handler ngay. **Gateway chưa hề mở lô ra xem.** Bản ghi số 1–3 chưa làm thay đổi mốc nhận.

**Quay về phía Agent ở [main.go dòng 327](main.go#L327).** Nhận được HTTP 401 nghĩa là lần gọi HTTP đã có phản hồi. Trong trường hợp này `err` bằng nil. Nếu kết nối thất bại, hàm đi vào nhánh lỗi và trả mã 0 kèm thông báo kết nối.

`defer resp.Body.Close()` hẹn đóng thân phản hồi khi postFrame sắp kết thúc. Nhờ vậy dòng 332 vẫn còn đọc được JSON. `Decode(&out)` nhận địa chỉ biến để ghi dữ liệu vào đó. Hàm trả `resp.StatusCode` và `out["code"]`.

**Về [main.go dòng 86](main.go#L86).** Giờ `st = 401`, `code = "NO_CLIENT_CERT"`. Cả hai vế của `&&` đều đúng, nên expect in ✔.

### 2.3. Thử tải gói khi chưa có chứng chỉ

[Dòng 87](main.go#L87) dùng `st, code = ...` vì cả hai biến đã được tạo ở dòng 85. [httpGet](main.go#L367) nhận client, URL đầy đủ và chuỗi Range rỗng. Nó tạo GET bằng `http.NewRequest`, bỏ qua phần đặt Range rồi gọi `c.Do(req)`.

Sang [handlePkg](gateway.go#L318). Vẫn là `g.peer(r)`, vẫn thiếu chứng chỉ nên trả 401. Quay lại [dòng 377–378](main.go#L377), httpGet trả mã HTTP và **toàn bộ thân dưới dạng chuỗi**. Dù biến nhận vẫn tên `code`, lần này giá trị là `{"code":"NO_CLIENT_CERT"}`. Đó là lý do hai dòng trên màn hình in hơi khác nhau.

## 3. Đăng ký lần đầu, từ một token đến chứng chỉ mang danh tính

Đây là đoạn bạn nên tự bấm qua từng liên kết một lần. Mình sẽ đi chậm cả chiều gửi và chiều về.

### 3.1. Agent làm đơn xin cấp chứng chỉ

Bắt đầu ở [main.go dòng 92](main.go#L92).

```go
agentID, certPEM, code := enroll(noCert, gw.URL, "tok-ketoan-1", agentKey)
```

Vì `agentID` và `certPEM` là biến mới trong cùng khối, Go cho dùng `:=` dù `code` đã tồn tại. [enroll dòng 238](main.go#L238) gọi ngay [enrollWith dòng 254](main.go#L254) với nguyên bốn tham số và trả nguyên ba kết quả.

| Giá trị bên gọi | Tên trong enrollWith | Hàm dùng nó vào việc gì? |
| --- | --- | --- |
| `noCert` | `c *http.Client` | Gọi HTTPS bằng client đã biết CA, chưa có chứng chỉ riêng. |
| `gw.URL` | `base string` | Ghép với `/enroll`. |
| `"tok-ketoan-1"` | `token string` | Chứng minh yêu cầu có quyền dùng một lượt đăng ký. |
| `agentKey` | `key *ecdsa.PrivateKey` | Ký yêu cầu cấp chứng chỉ ngay tại phía Agent. |

[Dòng 257](main.go#L257) gọi `x509.CreateCertificateRequest` với nguồn ngẫu nhiên, mẫu yêu cầu và khoá Agent. CSR là đơn xin cấp chứng chỉ. Nó chứa khoá công khai cùng chữ ký tạo bằng khoá riêng. Mẫu cố tình ghi `CommonName: "toi-tu-dat-ten"`. Lát nữa kiểm tra xem CA có chấp nhận tên đó không nhé.

Từ dòng 258 đến 262, `json.Marshal` chuyển [enrollReq](gateway.go#L157) thành JSON. Bạn thử tìm trường chứa khoá riêng xem. Chỉ có `token`, `install_id` và `csr_pem`. Khoá riêng đã được dùng để ký ở dòng trước và vẫn nằm phía Agent. `install-kt05` là mã lần cài cố định, lab chưa dùng nó để nhận diện yêu cầu gửi lại.

### 3.2. Gateway nhận đơn, kiểm tra quyền đăng ký

**Dừng Agent tại [dòng 263](main.go#L263)** khi gọi `c.Post`. Đường dẫn lần này là POST /enroll. Sang [gateway.go dòng 180](gateway.go#L180).

- `if _, hasCert, revoked := g.peer(r); hasCert && revoked` có hai phần. Go gọi peer trước rồi mới kiểm điều kiện. Dấu `_` bỏ qua kết quả đầu vì ở đây chỉ cần hai cờ. Agent chưa có chứng chỉ nên điều kiện sai, handler đi tiếp.
- `io.LimitReader(r.Body, 64<<10)` cho bộ đọc JSON đọc tối đa 65.536 byte. Nếu giải mã thất bại, Gateway trả 400 `INVALID_REQUEST`.
- [Dòng 194–207](gateway.go#L194) khoá map, tra `left, ok := g.tokens[req.Token]`. `left` là số lượt, `ok` cho biết có tồn tại khoá đó hay không. Cặp này phân biệt token chưa từng tồn tại với token có thật nhưng còn đúng 0 lượt.
- Lần đầu ta được `left = 1`, `ok = true`. Gateway ghi lại 0 trước khi mở khoá. Một yêu cầu khác phải đợi cho đến sau khi lượt cuối đã bị trừ.

**Chi tiết riêng của lab.** Nếu CSR hỏng ở bước kế tiếp, lượt này vẫn mất. Trong backend Phase 0, [bài kiểm thử CSR sai](../../test/integration/enroll_test.go) kiểm tra hành vi khác. Khi đọc code, bạn nhớ xem mình đang ở thư mục lab hay backend.

[Dòng 212](gateway.go#L212) gọi [newUUID](gateway.go#L350). Hàm không nhận tham số, tạo 16 byte ngẫu nhiên, đặt các bit phiên bản và biến thể UUID rồi trả chuỗi có dấu gạch ngang. Mình gọi tắt giá trị đó là **A** để theo dõi từ đây đến hết bài.

### 3.3. Gateway gọi CA, còn Agent vẫn đang đợi ở dòng 263

Ở [gateway.go dòng 213](gateway.go#L213) ta gặp `g.ca.SignAgentCSR([]byte(req.CSRPEM), agentID)`. Sang [ca.go dòng 169](ca.go#L169).

`c` là CA của Gateway. `csrPEM` là nội dung CSR chuyển từ chuỗi thành dãy byte. `agentID` là A vừa sinh. Hàm trả `([]byte, error)`, nghĩa là chứng chỉ dưới dạng byte và lỗi nếu có.

1. `pem.Decode` tháo lớp văn bản. Nếu không đọc được hoặc sai loại `CERTIFICATE REQUEST`, hàm trả lỗi.
2. `x509.ParseCertificateRequest` đọc phần nhị phân. `csr.CheckSignature()` kiểm tra chữ ký trên CSR bằng khoá công khai trong đó. Bước này cho biết CSR được ký bằng khoá tương ứng. Quyền đăng ký lại do token quyết định.
3. [Dòng 189–206](ca.go#L189) lập mẫu mới với tên A và URI `urn:edr:agent:A`. Không dòng nào lấy `csr.Subject` làm danh tính. Lab đặt hạn 10 năm và mục đích `ClientAuth` cho chứng chỉ Agent.
4. [Dòng 211](ca.go#L211) gọi CreateCertificate. Nhớ hai vị trí cuối chứ? `csr.PublicKey` là khoá công khai của Agent được ghi vào chứng chỉ. `c.key` là khoá riêng CA dùng để ký.
5. [Dòng 216](ca.go#L216) bọc chứng chỉ vào PEM và trả `certPEM, nil`. Nếu bất kỳ bước kiểm tra hoặc ký nào thất bại, Gateway có nhánh trả 400 `INVALID_CSR`.

### 3.4. Chiều về, mình quay lại đâu trước?

| Thứ tự | Quay về | Kết quả đang được chuyển đi |
| --- | --- | --- |
| 1 | [gateway.go dòng 213–218](gateway.go#L213) | Gateway nhận chứng chỉ và lỗi nil. Handler ghi JSON chứa `agent_id` cùng `cert_pem` vào `w`. |
| 2 | [main.go dòng 263–271](main.go#L263) | Agent nhận `resp`, đọc JSON rồi trả ba giá trị. Nếu không kết nối được, mã lỗi là `CONN_ERROR`. |
| 3 | [main.go dòng 239](main.go#L239) | enroll chuyển nguyên ba kết quả về nơi gọi. |
| 4 | [main.go dòng 92–93](main.go#L92) | `agentID` nhận A, `certPEM` nhận chứng chỉ, `code` nhận chuỗi rỗng vì phản hồi thành công không có khoá code. |

Ở [dòng 96–98](main.go#L96), lab ghi chứng chỉ công khai ra đĩa. [parseCertPEM](main.go#L406) đổi PEM thành cấu trúc Go. [AgentIDFromCert](ca.go#L227) duyệt từng URI, tìm tiền tố `urn:edr:agent:`, bỏ tiền tố rồi trả phần A. Nếu không tìm được, kết quả là chuỗi rỗng. Hàm này chỉ đọc thông tin. Việc kiểm tra độ tin cậy của một chứng chỉ nhận qua mạng được TLS thực hiện riêng.

Bạn có thể tự mở chứng chỉ vừa ghi trong thư mục lab.

```sh
openssl x509 -in out/agent.pem -noout -subject -issuer -ext subjectAltName
```

Đối chiếu tên chủ thể, bên cấp EDR Lab CA và phần cuối URI với mã Agent in ở bước 3. Tên tự khai ban đầu đã biến mất.

[Dòng 100–103](main.go#L100) thử đăng ký thêm hai lần. `_, _, code = enroll(...)` bỏ qua hai kết quả đầu. Token cũ tồn tại nhưng đã hết lượt nên trả `TOKEN_EXHAUSTED`. Token `tok-doan` không có trong map nên trả `TOKEN_INVALID`.

### 3.5. Dòng nào làm Agent sẵn sàng cho mTLS?

Ở [main.go dòng 109–111](main.go#L109), Agent ghép ba phần thành một `tls.Certificate`.

| Trường | Giá trị | Dùng khi nào? |
| --- | --- | --- |
| `Certificate` | `[][]byte{agentCert.Raw}` | Danh sách chứa một chứng chỉ dạng DER để trình cho Gateway. Một `[]byte` là dãy byte, thêm một cặp ngoặc vuông là danh sách các dãy byte. |
| `PrivateKey` | `agentKey` | Ký trong quá trình bắt tay để chứng minh Agent có khoá riêng khớp với chứng chỉ. |
| `Leaf` | `agentCert` | Bản đã phân tích của chứng chỉ Agent để thư viện có thể dùng lại. |

So sánh hai lời gọi cách nhau 31 dòng.

```go
noCert := client(ca.Pool, nil)
agent := client(ca.Pool, &tlsCert)
```

Cùng hàm [client](main.go#L190), cùng CA để kiểm tra Gateway. Lần thứ hai truyền địa chỉ `tlsCert`, nên nhánh ở dòng 197 chạy và điền `conf.Certificates`. **Ta vừa tạo client mới.** Client cũ `noCert` vẫn y như lúc đầu. Đến lần gửi kế tiếp, client mới sẽ dùng chứng chỉ này khi mở kết nối.

## 4. Cùng lô 1–3, tại sao lần này Gateway nhận?

### 4.1. Bắt tay mTLS nằm ở dòng nào?

Quay lại [main.go dòng 116](main.go#L116). `buildBatch(schema, 1, 3)` dựng lại lô có cùng số thứ tự với bước 2. Thời gian được lấy lại khi dựng nên hai lô có thể khác nhau ở mức byte. Hai dòng sau mã hoá cùng frame sang protobuf và JSON để so kích thước. `wire[:32]` lấy 32 byte đầu. Đây là byte protobuf **trước khi TLS mã hoá đường truyền**. Biến `js` chỉ dùng để so kích thước.

[Dòng 121](main.go#L121) gọi [postFrameResp dòng 347](main.go#L347). Lần này `c` là client `agent`, `base` vẫn là URL Gateway, `f` là frame và `s` là schema dùng để tạo GatewayFrame rỗng nhận kết quả. Bước 2 ta chờ một lỗi JSON, giờ ta chờ một thông điệp protobuf nên dùng hai hàm đọc phản hồi khác nhau.

Bạn có thể tìm mãi mà không gặp lệnh `Handshake()` trong main. Ở [dòng 349](main.go#L349), lần POST đầu tiên của client này khiến thư viện HTTP mở kết nối HTTPS. Thư viện TLS đảm nhiệm phần bắt tay. Mình đọc ở mức cần thiết cho bài lab nhé.

1. Client và Gateway thoả thuận các tham số kết nối. Gateway yêu cầu client trình chứng chỉ nếu có.
2. Gateway trình chứng chỉ và chứng minh nó giữ khoá riêng tương ứng. Agent kiểm tra chuỗi tin cậy, thời hạn, mục đích sử dụng và địa chỉ `127.0.0.1`.
3. Lần này Agent có chứng chỉ và dùng khoá riêng của mình để ký dữ liệu bắt tay. Gateway kiểm chứng chỉ theo CA lab và kiểm chữ ký. Sao chép mỗi tệp `agent.pem` sẽ thiếu khoá để thực hiện bước ký này.
4. Khi kết nối đã được xác thực, Gateway có thể xử lý HTTP. Một kết nối có thể phục vụ nhiều yêu cầu, nên đừng mặc định mỗi lần gọi Post lại bắt tay mới.

Cả hai bên đều kiểm tra danh tính đối phương. Chữ **m** trong mTLS là *mutual*, tức xác thực lẫn nhau. Token đã hoàn thành việc của nó ở bước đăng ký. Dòng 349 không gửi token.

### 4.2. Sang Gateway, lần này peer trả gì?

Mở lại [gateway.go dòng 235](gateway.go#L235). Cùng hàm handleFrame đã trả 401 ở bước 2. Bấm sang [peer dòng 145](gateway.go#L145). Lần này danh sách chứng chỉ có phần tử, nên ta đi qua dòng 147, lấy chứng chỉ Agent ở vị trí 0 và tra số sê-ri trong map thu hồi.

`defer g.mu.Unlock()` hẹn mở khoá khi peer sắp trả về. [AgentIDFromCert](ca.go#L227) trả A. Số sê-ri chưa có trong map nên giá trị bool mặc định là false. Kết quả là **A, true, false**. Quay lại dòng 236, cả hai nhánh trả lỗi đều được bỏ qua. Cuối cùng Gateway mới đọc thân yêu cầu.

- [Dòng 248–253](gateway.go#L248) đọc tối đa 256 KiB. `proto.Unmarshal(body, frame)` giải mã vào frame rỗng. [which](proto.go#L95) xem trường nào trong `oneof body` đang được chọn. Nếu dữ liệu không đọc được hoặc phần thân không phải batch, Gateway trả 400 `INVALID_BATCH`.
- [Dòng 255–258](gateway.go#L255) dùng [get](proto.go#L83) để đọc trường theo tên rồi lấy đúng kiểu bằng `.Message()`, `.Enum()`, `.Int()` hoặc `.Uint()`. Kết quả của ta là luồng TELEMETRY, `first = 1`, `count = 3`. Go chuyển count thành int64 để tính cùng kiểu với first.
- [Dòng 263–268](gateway.go#L263) giải mã tiếp phần payload thành TelemetryBatchV1. Nếu đầu lô nói có 3 mà danh sách chỉ có 2, Gateway trả 400 `INVALID_BATCH`.

### 4.3. Tự tính Ack trước khi nhìn màn hình

Đến [gateway.go dòng 273](gateway.go#L273), thử đọc `acked := g.acked[agentID]`. Với Agent A vừa đăng ký, map chưa có khoá A. Go trả giá trị mặc định của int64 là 0. Ở đây ta chỉ cần mốc nên code không lấy thêm biến `ok` như lúc kiểm token.

| Câu hỏi của Gateway | Thay số của lô đầu |
| --- | --- |
| Mình đã nhận tới đâu? | `acked = 0` |
| Lô có nhảy qua số đang chờ không? | `first > acked + 1` trở thành `1 > 1`, sai. |
| Bản ghi cuối mang số mấy? | `last = first + count - 1 = 1 + 3 - 1 = 3`. Trừ 1 vì bản ghi đầu đã được tính. |
| Có tiến thêm không? | `3 > 0` đúng. Ghi `g.acked[A] = 3`. |

Ở [dòng 294–299](gateway.go#L294), Gateway tạo Cursor chứa luồng và mốc 3, đặt Cursor vào Ack, rồi đặt Ack vào GatewayFrame. [protoreflectEnum](main.go#L397) bọc lại giá trị enum vừa đọc từ lô để gán cho trường stream. Dù hàm tiện ích ở main.go, ta vẫn đang xử lý yêu cầu bên Gateway.

[Dòng 305–307](gateway.go#L305) ghi header `X-Lab-Agent-Id-From-Cert` dành riêng cho bài thử, đặt kiểu nội dung rồi ghi protobuf vào `w`.

**Quay về [main.go dòng 350–356](main.go#L350).** Nếu lỗi kết nối, hàm in lỗi và trả frame cùng header rỗng. Nếu nhận phản hồi, nó đọc các byte, giải mã vào `out`, trả `out` cùng header. Đến [dòng 121–125](main.go#L121), `resp` là GatewayFrame đã giải mã, `hdr` là header. Tên `resp` ở đây khác kiểu với `resp` bên trong postFrameResp, nơi nó là phản hồi HTTP.

Dòng 124 nhìn dài thật. Bạn đọc nó như bốn câu hỏi nhỏ. [fieldOf](main.go#L388) chỉ giúp tra mô tả một trường theo tên. Viết tách ra cho dễ đọc, ta có thể dùng [get](proto.go#L83) cho cả ba tầng.

```go
if which(resp) == "ack" {
    ack := get(resp, "ack").Message()
    received := get(ack, "received").Message()
    seq := get(received, "acked_seq").Int()
    fmt.Println(seq)
}
```

Đầu tiên xem có đúng loại Ack không. Nếu đúng thì mở Ack, mở tiếp received, đọc acked_seq. Kết quả là 3. Trong code gốc, toán tử `&&` chỉ kiểm vế bên phải nếu vế bên trái đã đúng. Vì vậy khi nhận Reject nó không cố đọc như một Ack.

### 4.4. Cố tình bỏ qua số 4

[Dòng 127](main.go#L127) gửi `buildBatch(schema, 5, 2)`. Agent vẫn có chứng chỉ hợp lệ. Lần này Gateway đọc được cả lô, nhưng thấy `5 > 3 + 1` là đúng. [Dòng 275–283](gateway.go#L275) tạo Reject với mã [SEQ_GAP](uplink.proto#L69), ghi `expected_seq = 4` và giữ nguyên mốc 3.

Quay lại [dòng 128](main.go#L128). Code kiểm tra loại phản hồi là reject và số đang chờ là 4. Dòng chữ in ra nhắc SEQ_GAP, còn chính biểu thức expect chưa so trường code. Cả Ack và Reject ở đây đều đi qua HTTP 200. Muốn biết lô được chấp nhận hay chưa, Agent cần mở nội dung phản hồi.

**Thử tự tính.** Nếu thay bằng lô 3–5 khi mốc đang là 3, bản ghi 3 đã gặp rồi nhưng 4 và 5 nối tiếp, nên mốc lên 5. Nếu gửi lại toàn bộ 1–3 khi mốc là 3 thì mốc vẫn là 3. Lab chỉ lưu số trong RAM. Nó không lưu bền nội dung telemetry và cũng không có hàng đợi SQLite để xoá bản ghi.

## 5. Agent khác tự nhận nó cũng là A thì sao?

[main.go dòng 134](main.go#L134) gọi [selfSignedClient dòng 219](main.go#L219). `labRoots` là CA mà client dùng để kiểm tra Gateway thật. `claimID` nhận đúng mã A vừa được cấp. Hàm dựng một client thử nghiệm mang chứng chỉ có cùng tên A nhưng do một CA khác ký.

Chú ý sự khác nhau giữa bước 2 và bước 5. Nếu client không gửi chứng chỉ, Gateway cho kết nối đi tiếp và trả 401 ở hàm HTTP. Ca kiểm thử này dùng `GetClientCertificate` để bảo đảm thư viện thực sự trình chứng chỉ thử nghiệm. Gateway không tin bên ký nên kết nối bị từ chối ở TLS, trước khi handleFrame được gọi.

Quay lại [dòng 135–144](main.go#L135). `_, err := fake.Post(...)` chỉ giữ lỗi. Có thể thấy lỗi TLS hoặc kết nối bị đóng tuỳ thời điểm, nên câu lỗi ở client không cho biết chắc lý do. Bài lab hỏi Gateway: `gw.refused.wait(...)` lấy dòng log mà server ghi khi cắt bắt tay, và luôn là `certificate signed by unknown authority`. Tên A có giống đến đâu cũng không thay thế được chữ ký của CA mà Gateway tin.

## 6. Đổi chiều, nếu Gateway do một CA khác cấp chứng chỉ?

Ở [main.go dòng 148–152](main.go#L148), ta dùng lại hai hàm đã học. `NewCA("Evil CA")` trả CA khác. `StartGateway(evilCA, schema)` tạo Gateway thử nghiệm thứ hai trên cổng ngẫu nhiên khác. Ba đường dẫn của Gateway chính vẫn chung một cổng.

Lần này client là `agent` thật, địa chỉ đích là `evilGW.URL`. Trong `agent`, RootCAs vẫn chỉ chứa CA ban đầu. Agent dừng khi xác minh chứng chỉ server và thấy lỗi `unknown authority`. Yêu cầu HTTP chứa lô không đến handler của Gateway thử nghiệm.

Dừng một nhịp rồi hỏi ngược lại nhé. Bước 5 ai không tin ai? Gateway không tin chứng chỉ client. Còn bước 6? Agent không tin chứng chỉ server. Đó là hai chiều xác thực mà mình vừa nói ở bước 4.

## 7. Tải 100 byte có cần mở thêm cổng không?

[main.go dòng 157](main.go#L157) gọi lại [httpGet](main.go#L367). Lần này client là `agent`, URL trỏ về Gateway ban đầu, `rng` nhận `"bytes=100-199"`. Vì chuỗi có nội dung, dòng 370 đặt header Range.

Đổi sang [gateway.go dòng 318](gateway.go#L318). `g.peer` báo có chứng chỉ và chưa bị thu hồi nên handler đi tới [http.ServeContent dòng 332](gateway.go#L332). Đọc các tham số từ trái qua phải.

| Tham số được truyền | Vai trò |
| --- | --- |
| `w` | Nơi ghi mã trạng thái, header và byte trả về. |
| `r` | Yêu cầu GET có Range để thư viện biết đoạn cần trả. |
| `r.PathValue("file")` | Tên lấy từ URL, ở đây là `edr-agent.msi`. |
| `time.Unix(0, 0)` | Giá trị thời gian sửa đổi cố định của lab. |
| `bytes.NewReader(g.pkg)` | Nguồn dữ liệu có thể nhảy tới vị trí cần đọc. Đây là gói giả trong RAM. |

**Về [dòng 158](main.go#L158)** qua httpGet. Mã 206 nghĩa là phản hồi một phần. Đếm cả byte ở vị trí 100 lẫn 199, ta có `199 - 100 + 1 = 100` byte. Bài này chứng minh tải được một đoạn. Nó chưa mô phỏng toàn bộ quá trình cài hoặc cập nhật Agent.

## 8. Thu hồi rồi, sao chứng chỉ vẫn bắt tay được?

[main.go dòng 163](main.go#L163) chuyển vai sang quản trị viên. `gw.Revoke(agentCert)` là lời gọi trực tiếp trong Go. Sang [gateway.go dòng 127](gateway.go#L127), `g` là Gateway ban đầu, `cert` là chứng chỉ Agent. Hàm ghi `true` vào `g.revoked` với khoá là số sê-ri dạng chuỗi, rồi trả quyền điều khiển về main. Chứng chỉ và khoá đang nằm trong client không bị sửa.

[Dòng 165](main.go#L165) gọi `agent.CloseIdleConnections()` để đóng các kết nối đang rảnh. Lần tiếp theo phải mở lại kết nối. Chữ ký CA trên chứng chỉ vẫn hợp lệ. Trong lab, danh sách thu hồi nằm ở Gateway và được tra trong [peer](gateway.go#L145) khi xử lý HTTP. Lần này peer trả **A, true, true**.

| Dòng trong main | Phía Gateway xử lý thế nào? | Dòng kiểm tra kết quả |
| --- | --- | --- |
| [166](main.go#L166) gửi lô số 4 | [handleFrame](gateway.go#L241) chặn trước khi đọc batch. Dù 4 đúng là số đang chờ, mốc vẫn là 3. | 167 kiểm 403 và `CERT_REVOKED`. |
| [168](main.go#L168) tải gói | [handlePkg](gateway.go#L324) dừng trước ServeContent. | 169 kiểm 403. |
| [170](main.go#L170) thử Enroll | [handleEnroll](gateway.go#L181) kiểm thu hồi trước khi kiểm token. Client lần này mang chứng chỉ đã thu hồi. | 171 kiểm `CERT_REVOKED`, dù token cũng đã hết lượt. |

Việc cho bắt tay rồi trả lỗi cụ thể là lựa chọn của bài lab để Agent biết lý do. Bạn thử so với bước 5, nơi chứng chỉ do CA không được tin ký. Ở đó ta không nhận được phản hồi HTTP để đọc mã lỗi.

## 9. main kết thúc, mình đã học được gì?

Quay về [main.go dòng 173–179](main.go#L173). Nhớ biến failed lúc đầu không? Nếu có bất kỳ expect nào không đạt, main in số lỗi và gọi `os.Exit(1)`. Nếu failed vẫn bằng 0, màn hình in “Mọi kiểm tra đều đạt.” rồi main kết thúc. Các goroutine của Gateway cũng kết thúc theo tiến trình. Các map trong RAM mất đi. Hai tệp chứng chỉ đã ghi vẫn còn trên đĩa.

Giờ mình trả lời câu hỏi đầu bài chỉ bằng ba lần đi qua cùng một dòng [g.peer(r)](gateway.go#L236).

| Lúc gọi /session | agentID | hasCert | revoked | Điều xảy ra |
| --- | --- | --- | --- | --- |
| Bước 2, dùng noCert | Rỗng | false | false | 401, dừng trước khi đọc lô. |
| Bước 4, dùng agent | A | true | false | Đọc được lô. Nhận 1–3, từ chối 5–6 vì thiếu 4. |
| Bước 8, sau Revoke | A | true | true | 403, dừng trước khi đọc lô. |

### Tự chạy lại như đang ngồi cạnh người hướng dẫn

Bạn đặt điểm dừng bằng cách bấm vào lề cạnh số dòng trong trình gỡ lỗi Go. Mỗi lượt chỉ tập trung vào một câu hỏi. Khi đang đứng ở `c.Post`, cứ cho chương trình chạy tiếp tới điểm dừng bên Gateway. Nếu bấm đi vào từng hàm thư viện HTTP, bạn sẽ đi qua rất nhiều mã chưa cần học.

| Lượt | Điểm dừng | Bạn thử tự nói trước khi đi tiếp |
| --- | --- | --- |
| 1 | [main.go 72](main.go#L72), [gateway.go 70](gateway.go#L70), [ca.go 147](ca.go#L147), [main.go 73](main.go#L73) | Bây giờ ai đang tạo chứng chỉ cho ai? Biến key của hàm này thuộc về bên nào? |
| 2 | [main.go 263](main.go#L263), [gateway.go 196](gateway.go#L196), [ca.go 211](ca.go#L211), [main.go 93](main.go#L93) | Token còn mấy lượt? Ai sinh A? Vì sao bên CA chỉ cần khoá công khai Agent? |
| 3 | [gateway.go 237](gateway.go#L237), [gateway.go 274](gateway.go#L274), [main.go 124](main.go#L124), [main.go 167](main.go#L167) | Dự đoán hasCert, revoked và acked. Lần nào chương trình sẽ không đi tới dòng 274? |

Nếu đang đọc backend của Phase 0 song song, nhớ đặt lại bối cảnh. Trong lab, Gateway tự giữ CA, kiểm token và lưu mốc trong RAM. Mỗi frame là một yêu cầu HTTP riêng. Dù [uplink.proto](uplink.proto#L125) có định nghĩa Connect, bài này không mở gRPC stream, không gửi Hello và không dùng PostgreSQL. Khi muốn xem phần đã tách thành hai service, hãy chuyển sang [hướng dẫn Phase 0](../../docs/phase/00-lab-va-hop-dong-gia-lap.md).
