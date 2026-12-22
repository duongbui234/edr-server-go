package main

// main.go – chạy lần lượt 8 bước của bài thử mTLS, in giải thích và kết quả kiểm.
// Chạy: go run .        (chứng chỉ được ghi ra ./out để xem bằng openssl)
//
// Trong file này, main đóng vai Admin (tạo token, thu hồi) và agent (sinh khoá,
// Enroll, gửi lô). Gateway và CA nằm ở gateway.go và ca.go.

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"google.golang.org/protobuf/encoding/protojson" // mã hoá protobuf thành JSON, để so kích thước
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/dynamicpb"
)

// failed đếm số kiểm tra không đạt. Khác 0 thì chương trình thoát mã 1,
// để script hay CI biết bài lab hỏng.
var failed int

// step in tiêu đề của một bước.
//
// Tham số:
//   - n:     số thứ tự bước.
//   - title: bước này làm gì.
//   - why:   vì sao bước này quan trọng, kèm mục tài liệu liên quan.
func step(n int, title, why string) {
	fmt.Printf("\n── Bước %d. %s\n   %s\n", n, title, why)
}

// expect in một dòng kết quả kiểm: ✔ nếu đạt, ✘ và tăng failed nếu không.
//
// Tham số:
//   - ok:  điều kiện mong đợi đã đúng chưa.
//   - msg: mô tả kết quả, in sau dấu ✔/✘.
func expect(ok bool, msg string) {
	mark := "✔"
	if !ok {
		mark = "✘"
		failed++
	}
	fmt.Printf("   %s %s\n", mark, msg)
}

func main() {
	// Thư mục out/ chứa chứng chỉ để người học mở bằng openssl. 0o755 = chủ được
	// ghi, mọi người được đọc và vào thư mục.
	os.MkdirAll("out", 0o755)
	schema := LoadSchema()

	// ── Giai đoạn chuẩn bị: CA, Gateway, token.
	step(1, "Dựng CA lab và Agent Gateway",
		"CA nội bộ ký chứng chỉ cho Gateway và cho agent. Gateway mở MỘT cổng TLS 1.3.")
	ca := NewCA("EDR Lab CA")
	writePEM("out/ca.pem", ca.Cert.Raw) // Raw = chứng chỉ dạng DER
	gw := StartGateway(ca, schema)
	gw.AddToken("tok-ketoan-1", 1) // vai Admin: token của nhóm Kế toán, dùng 1 lần
	expect(true, "Gateway chạy ở "+gw.URL+"; CA ghi ở out/ca.pem")

	// Agent tự sinh khoá riêng trên máy. Khoá này không bao giờ gửi đi;
	// chỉ khoá công khai đi lên server, nằm trong CSR.
	agentKey := must(ecdsa.GenerateKey(elliptic.P384(), rand.Reader))
	// noCert: client của agent mới cài, tin CA lab nhưng chưa có chứng chỉ riêng.
	noCert := client(ca.Pool, nil)

	// ── Giai đoạn đăng ký.
	step(2, "Kết nối KHÔNG có chứng chỉ chỉ được Enroll",
		"Agent mới cài chưa có chứng chỉ; cổng cho vào nhưng chỉ cho gọi Enroll (04.3 mục 9.2 bước 2).")
	st, code := postFrame(noCert, gw.URL, buildBatch(schema, 1, 3))
	expect(st == 401 && code == "NO_CLIENT_CERT", fmt.Sprintf("/session không chứng chỉ → %d %s", st, code))
	st, code = httpGet(noCert, gw.URL+"/pkg/agent/1.0.0/edr-agent.msi", "")
	expect(st == 401, fmt.Sprintf("/pkg không chứng chỉ → %d %s", st, code))

	step(3, "Enroll: gửi token và CSR qua TLS một chiều",
		"CSR chứa khoá CÔNG KHAI và được ký bằng khoá riêng. Server chọn agent_id và ghi vào chứng chỉ.")
	agentID, certPEM, code := enroll(noCert, gw.URL, "tok-ketoan-1", agentKey)
	expect(agentID != "", "nhận agent_id = "+agentID)
	// 0o644 = chủ đọc/ghi, người khác chỉ đọc. Chứng chỉ là công khai nên được.
	// (Khoá riêng thật thì phải 0o600 hoặc nằm trong kho khoá của hệ điều hành.)
	os.WriteFile("out/agent.pem", certPEM, 0o644)
	agentCert := parseCertPEM(certPEM)
	expect(AgentIDFromCert(agentCert) == agentID, "chứng chỉ ghi urn:edr:agent:"+agentID+" (xem: openssl x509 -in out/agent.pem -text -noout)")
	// Token chỉ có 1 lượt và đã dùng ở trên.
	_, _, code = enroll(noCert, gw.URL, "tok-ketoan-1", agentKey)
	expect(code == "TOKEN_EXHAUSTED", "dùng lại token đã hết lượt → "+code)
	_, _, code = enroll(noCert, gw.URL, "tok-doan", agentKey)
	expect(code == "TOKEN_INVALID", "token không tồn tại → "+code)

	// Ghép chứng chỉ vừa nhận với khoá riêng của agent thành tls.Certificate:
	//   - Certificate: chuỗi chứng chỉ gửi cho Gateway khi bắt tay.
	//   - PrivateKey:  khoá riêng để ký trong bắt tay, chứng minh agent giữ khoá.
	//   - Leaf:        chứng chỉ đã đọc sẵn, để Go khỏi phải đọc lại.
	tlsCert := tls.Certificate{Certificate: [][]byte{agentCert.Raw}, PrivateKey: agentKey, Leaf: agentCert}
	// agent: client mTLS, vừa kiểm Gateway vừa đưa chứng chỉ của mình.
	agent := client(ca.Pool, &tlsCert)

	// ── Giai đoạn hằng ngày.
	step(4, "Mở phiên mTLS và gửi một lô protobuf",
		"Hai bên cùng đưa chứng chỉ. Gateway lấy agent_id từ chứng chỉ, không từ nội dung lô.")
	frame := buildBatch(schema, 1, 3) // lô gồm bản ghi 1, 2, 3
	wire := must(proto.Marshal(frame))
	js := must(protojson.Marshal(frame))
	fmt.Printf("   · AgentFrame{batch} 3 sự kiện đăng nhập: %d byte protobuf, %d byte nếu là JSON\n", len(wire), len(js))
	fmt.Printf("   · 32 byte đầu trên dây: % x …\n", wire[:32])
	resp, hdr := postFrameResp(agent, gw.URL, frame, schema)
	expect(hdr.Get("X-Lab-Agent-Id-From-Cert") == agentID, "Gateway đọc agent_id từ chứng chỉ = "+hdr.Get("X-Lab-Agent-Id-From-Cert"))
	// Đọc resp.ack.received.acked_seq: phản hồi phải là Ack và mốc đã lên 3.
	expect(which(resp) == "ack" && get(get(resp, "ack").Message().Get(fieldOf(get(resp, "ack").Message(), "received")).Message(), "acked_seq").Int() == 3,
		"nhận GatewayFrame{ack}: mốc TELEMETRY = 3")
	// Bỏ qua bản ghi 4, gửi lô 5–6: server phải từ chối và báo đang chờ 4.
	resp, _ = postFrameResp(agent, gw.URL, buildBatch(schema, 5, 2), schema)
	expect(which(resp) == "reject" && get(get(resp, "reject").Message(), "expected_seq").Int() == 4,
		"gửi lô từ 5 khi mốc là 3 → Reject SEQ_GAP, expected_seq = 4")

	// ── Tấn công: giả agent, giả server.
	step(5, "Agent giả: chứng chỉ tự ký, không do CA lab cấp",
		"Kẻ tấn công tự tạo chứng chỉ ghi agent_id của máy khác. TLS từ chối ngay khi bắt tay.")
	fake := selfSignedClient(ca.Pool, agentID)
	_, err := fake.Post(gw.URL+"/session", "application/x-protobuf", bytes.NewReader(wire))
	// Điều cần chứng minh: request KHÔNG tới được handler. Nếu tới, Gateway trả
	// một phản hồi HTTP và err == nil. Ở TLS 1.3, client coi bắt tay là xong
	// trước khi Gateway kiểm chứng chỉ client; Gateway từ chối rồi đóng kết nối.
	// Tuỳ thời điểm, client thấy "tls: unknown certificate authority", "broken
	// pipe" hay một lỗi khác của kết nối đã đóng, nên câu lỗi của client không
	// nói chắc được lý do. Lý do lấy từ Gateway, bên ra quyết định.
	why := gw.refused.wait("unknown authority", 5*time.Second)
	rejected := err != nil && why != ""
	expect(rejected, "Gateway cắt kết nối khi bắt tay: "+why)

	step(6, "Server giả: agent chỉ tin CA lab",
		"Một máy khác giả làm Gateway bằng CA riêng. Agent không gửi dữ liệu cho nó.")
	evilCA := NewCA("Evil CA")
	evilGW := StartGateway(evilCA, schema)
	_, err = agent.Post(evilGW.URL+"/session", "application/x-protobuf", bytes.NewReader(wire))
	// "unknown authority": chứng chỉ server do CA agent không tin ký.
	expect(err != nil && strings.Contains(err.Error(), "unknown authority"), "agent từ chối server: "+short(err))

	step(7, "Tải gói có Range trên cùng cổng",
		"GET /pkg/… dùng chung cổng và chứng chỉ với phiên; đứt giữa chừng thì tải tiếp (04.3 mục 9.5 bước 7).")
	// bytes=100-199: xin byte thứ 100 tới 199, tức đúng 100 byte.
	st, body := httpGet(agent, gw.URL+"/pkg/agent/1.0.0/edr-agent.msi", "bytes=100-199")
	expect(st == 206 && len(body) == 100, fmt.Sprintf("Range: bytes=100-199 → %d, %d byte", st, len(body)))

	// ── Giai đoạn kết thúc.
	step(8, "Thu hồi chứng chỉ",
		"Admin huỷ đăng ký. Chứng chỉ vẫn qua bắt tay để agent nhận được mã CERT_REVOKED (06.1).")
	gw.Revoke(agentCert) // vai Admin
	// Đóng kết nối cũ đang mở sẵn, để request sau đi qua kết nối mới.
	agent.CloseIdleConnections()
	st, code = postFrame(agent, gw.URL, buildBatch(schema, 4, 1))
	expect(st == 403 && code == "CERT_REVOKED", fmt.Sprintf("/session → %d %s", st, code))
	st, _ = httpGet(agent, gw.URL+"/pkg/agent/1.0.0/edr-agent.msi", "")
	expect(st == 403, fmt.Sprintf("/pkg → %d", st))
	_, _, code = enrollWith(agent, gw.URL, "tok-ketoan-1", agentKey)
	expect(code == "CERT_REVOKED", "Enroll bằng kết nối mang chứng chỉ đã thu hồi → "+code)

	fmt.Println()
	if failed > 0 {
		fmt.Printf("%d kiểm tra KHÔNG đạt\n", failed)
		os.Exit(1)
	}
	fmt.Println("Mọi kiểm tra đều đạt.")
}

// ---- phía agent ----

// client tạo HTTP client của agent, nói chuyện với Gateway qua TLS 1.3.
//
// Tham số:
//   - roots: danh sách CA agent tin (RootCAs). Gateway phải đưa chứng chỉ do
//     một CA trong danh sách này ký, nếu không agent cắt kết nối.
//   - cert:  chứng chỉ + khoá riêng của agent. nil = agent chưa đăng ký, kết
//     nối TLS một chiều (chỉ agent kiểm Gateway). Khác nil = mTLS.
func client(roots *x509.CertPool, cert *tls.Certificate) *http.Client {
	conf := &tls.Config{
		// RootCAs: CA dùng để kiểm chứng chỉ của SERVER (khác ClientCAs ở Gateway).
		RootCAs: roots,
		// Chỉ dùng TLS 1.3, khớp với Gateway.
		MinVersion: tls.VersionTLS13,
	}
	if cert != nil {
		// Certificates: chứng chỉ client đưa ra khi Gateway yêu cầu.
		conf.Certificates = []tls.Certificate{*cert}
	}
	return &http.Client{
		// Timeout: tổng thời gian tối đa một request, để lab không treo nếu lỗi.
		Timeout: 5 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: conf,
			// Dùng HTTP/2 dù đã đặt TLSClientConfig tuỳ chỉnh (Go mặc định
			// tắt HTTP/2 trong trường hợp này).
			ForceAttemptHTTP2: true,
		},
	}
}

// selfSignedClient dựng client của kẻ tấn công: mang chứng chỉ ghi agent_id
// của máy khác, nhưng do một "CA" tự tạo ký, không phải CA lab. Dùng ở bước 5.
//
// Tham số:
//   - labRoots: CA lab. Kẻ tấn công vẫn tin Gateway thật; chỉ chứng chỉ của nó là giả.
//   - claimID:  agent_id kẻ tấn công muốn mạo danh.
func selfSignedClient(labRoots *x509.CertPool, claimID string) *http.Client {
	ca := NewCA("tu-ky") // một "CA" không ai tin
	key := must(ecdsa.GenerateKey(elliptic.P384(), rand.Reader))
	// Tạo CSR rồi tự ký bằng CA giả, giống hệt quy trình thật, chỉ khác người ký.
	csr := must(x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{Subject: pkix.Name{CommonName: claimID}}, key))
	certPEM := must(ca.SignAgentCSR(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: csr}), claimID))
	c := parseCertPEM(certPEM)
	cert := &tls.Certificate{Certificate: [][]byte{c.Raw}, PrivateKey: key}
	cl := client(labRoots, nil)
	// Client Go thường tự bỏ chứng chỉ không do CA mà server yêu cầu ký, và
	// kết nối như máy chưa đăng ký (sẽ nhận 401, không thấy lỗi TLS).
	// Kẻ tấn công thì ép gửi chứng chỉ giả: GetClientCertificate được gọi khi
	// Gateway yêu cầu chứng chỉ, và luôn trả chứng chỉ giả.
	cl.Transport.(*http.Transport).TLSClientConfig.GetClientCertificate =
		func(*tls.CertificateRequestInfo) (*tls.Certificate, error) { return cert, nil }
	return cl
}

// enroll là tên gọi ngắn của enrollWith, dùng ở bước 3 cho dễ đọc.
func enroll(c *http.Client, base, token string, key *ecdsa.PrivateKey) (string, []byte, string) {
	return enrollWith(c, base, token, key)
}

// enrollWith làm phần việc của agent khi đăng ký: tạo CSR từ khoá riêng, gửi
// kèm token lên POST /enroll.
//
// Tham số:
//   - c:     client dùng để gọi. Thường là client chưa có chứng chỉ; bước 8
//     cố tình dùng client mang chứng chỉ đã thu hồi.
//   - base:  URL Gateway.
//   - token: token đăng ký trong bộ cài.
//   - key:   khoá riêng của agent. Dùng để ký CSR; bản thân khoá không gửi đi.
//
// Trả về (agent_id, chứng chỉ PEM, mã lỗi). Thành công thì mã lỗi rỗng; thất
// bại thì hai giá trị đầu rỗng. Không kết nối được thì mã là "CONN_ERROR".
func enrollWith(c *http.Client, base, token string, key *ecdsa.PrivateKey) (string, []byte, string) {
	// CSR mang khoá công khai (suy ra từ key) và chữ ký bằng key.
	// Cố tình ghi CommonName tự đặt để thấy server bỏ qua nó và dùng agent_id của server.
	csr := must(x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{Subject: pkix.Name{CommonName: "toi-tu-dat-ten"}}, key))
	req, _ := json.Marshal(enrollReq{
		Token:     token,
		InstallID: "install-kt05", // mã lần cài cố định cho máy KT-05 của lab
		CSRPEM:    string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: csr})),
	})
	resp, err := c.Post(base+"/enroll", "application/json", bytes.NewReader(req))
	if err != nil {
		return "", nil, "CONN_ERROR"
	}
	defer resp.Body.Close()
	// Phản hồi là JSON: thành công có agent_id và cert_pem, lỗi có code.
	var out map[string]string
	json.NewDecoder(resp.Body).Decode(&out)
	return out["agent_id"], []byte(out["cert_pem"]), out["code"]
}

// buildBatch dựng AgentFrame{batch} gồm count lần đăng nhập thất bại của máy
// KT-05 (Windows event 4625), như một lô telemetry thật.
//
// Tham số:
//   - s:     schema để tạo message.
//   - first: số thứ tự của bản ghi đầu tiên trong lô (first_seq). Bản ghi thứ
//     i trong lô có số thứ tự first + i.
//   - count: số bản ghi trong lô.
func buildBatch(s *Schema, first int64, count int) *dynamicpb.Message {
	// Lớp trong: TelemetryBatchV1 chứa danh sách sự kiện.
	pay := s.New("TelemetryBatchV1")
	// Mutable lấy danh sách "events" để thêm phần tử (tạo mới nếu chưa có).
	list := pay.Mutable(pay.Descriptor().Fields().ByName("events")).List()
	for i := 0; i < count; i++ {
		a := s.New("AuthenticationV1")
		set(a, "operation", vEnum(1))          // 1 = LOGON: hành động đăng nhập
		set(a, "outcome", vEnum(2))            // 2 = FAILURE: thất bại
		set(a, "account", vStr("ketoan01"))    // tài khoản bị thử đăng nhập
		set(a, "source_ip", vStr("10.0.5.23")) // máy gửi yêu cầu đăng nhập
		set(a, "windows_event_id", vU32(4625)) // mã sự kiện Windows "đăng nhập thất bại"
		set(a, "logon_type", vStr("3"))        // 3 = đăng nhập qua mạng
		it := s.New("TelemetryItemV1")
		// Thời điểm xảy ra, mili giây từ 1970. Cộng i để mỗi sự kiện khác nhau.
		set(it, "event_time_unix_ms", vI64(time.Now().UnixMilli()+int64(i)))
		set(it, "authentication", vMsg(a)) // loại sự kiện (oneof trong TelemetryItemV1)
		list.Append(protoreflect.ValueOfMessage(it))
	}

	// Lớp ngoài: UplinkBatch là phần đầu Gateway đọc để quyết định nhận hay từ chối.
	b := s.New("UplinkBatch")
	set(b, "stream", vEnum(1))                          // 1 = STREAM_TELEMETRY
	set(b, "first_seq", vI64(first))                    // số thứ tự bản ghi đầu
	set(b, "count", vU32(uint32(count)))                // phải khớp số sự kiện trong payload
	set(b, "payload_version", vU32(1))                  // payload theo định dạng V1
	set(b, "payload", vBytes(must(proto.Marshal(pay)))) // lớp trong, mã hoá thành bytes

	// Bọc vào AgentFrame, frame duy nhất agent gửi lên.
	f := s.New("AgentFrame")
	set(f, "batch", vMsg(b))
	return f
}

// postFrame gửi một AgentFrame và đọc phản hồi lỗi dạng JSON.
// Dùng khi mong đợi bị từ chối (401, 403).
//
// Tham số:
//   - c:    client của agent.
//   - base: URL Gateway.
//   - f:    frame cần gửi.
//
// Trả về (mã HTTP, mã lỗi trong JSON). Không kết nối được thì (0, "CONN_ERROR: …").
func postFrame(c *http.Client, base string, f *dynamicpb.Message) (int, string) {
	resp, err := c.Post(base+"/session", "application/x-protobuf", bytes.NewReader(must(proto.Marshal(f))))
	if err != nil {
		return 0, "CONN_ERROR: " + short(err)
	}
	defer resp.Body.Close()
	var out map[string]string
	json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out["code"]
}

// postFrameResp gửi một AgentFrame và giải mã phản hồi thành GatewayFrame.
// Dùng khi mong đợi được xử lý (ack hoặc reject).
//
// Tham số:
//   - c:    client của agent.
//   - base: URL Gateway.
//   - f:    frame cần gửi.
//   - s:    schema để tạo GatewayFrame rỗng rồi giải mã vào.
//
// Trả về GatewayFrame và header phản hồi. Lỗi kết nối thì in lỗi và trả frame
// rỗng, để các kiểm tra phía sau báo ✘ thay vì làm dừng chương trình.
func postFrameResp(c *http.Client, base string, f *dynamicpb.Message, s *Schema) (*dynamicpb.Message, http.Header) {
	out := s.New("GatewayFrame")
	resp, err := c.Post(base+"/session", "application/x-protobuf", bytes.NewReader(must(proto.Marshal(f))))
	if err != nil {
		fmt.Println("   lỗi kết nối:", err)
		return out, http.Header{}
	}
	defer resp.Body.Close()
	proto.Unmarshal(must(io.ReadAll(resp.Body)), out)
	return out, resp.Header
}

// httpGet gửi GET, có thể kèm header Range.
//
// Tham số:
//   - c:   client.
//   - url: địa chỉ đầy đủ.
//   - rng: giá trị header Range, ví dụ "bytes=100-199"; rỗng = tải cả file.
//
// Trả về (mã HTTP, thân phản hồi). Không kết nối được thì (0, "CONN_ERROR").
func httpGet(c *http.Client, url, rng string) (int, string) {
	req, _ := http.NewRequest("GET", url, nil)
	if rng != "" {
		req.Header.Set("Range", rng)
	}
	resp, err := c.Do(req)
	if err != nil {
		return 0, "CONN_ERROR"
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

// ---- tiện ích ----

// fieldOf tra descriptor của một trường theo tên.
//
// Tham số:
//   - m:    message chứa trường.
//   - name: tên trường trong .proto.
func fieldOf(m protoreflect.Message, name string) protoreflect.FieldDescriptor {
	return m.Descriptor().Fields().ByName(protoreflect.Name(name))
}

// protoreflectEnum bọc một giá trị enum vừa đọc được (đã là EnumNumber) để
// gán lại vào message khác. Khác vEnum ở kiểu tham số đầu vào.
//
// Tham số:
//   - n: số của giá trị enum, ví dụ stream đọc từ lô.
func protoreflectEnum(n protoreflect.EnumNumber) protoreflect.Value {
	return protoreflect.ValueOfEnum(n)
}

// parseCertPEM đọc một chứng chỉ PEM thành struct x509.Certificate.
// Dừng chương trình nếu dữ liệu hỏng.
//
// Tham số:
//   - b: chứng chỉ dạng PEM ("-----BEGIN CERTIFICATE-----…").
func parseCertPEM(b []byte) *x509.Certificate {
	blk, _ := pem.Decode(b)
	return must(x509.ParseCertificate(blk.Bytes))
}

// writePEM ghi chứng chỉ ra file PEM để xem bằng openssl.
//
// Tham số:
//   - path: đường dẫn file.
//   - der:  chứng chỉ dạng DER (nhị phân).
func writePEM(path string, der []byte) {
	os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o644)
}

// short rút gọn thông báo lỗi để in ra một dòng. Với lỗi TLS, cắt bỏ phần
// đầu (địa chỉ, tên hàm) và giữ từ chữ "tls" trở đi.
//
// Tham số:
//   - err: lỗi cần rút gọn; nil thì trả "<không lỗi>".
func short(err error) string {
	if err == nil {
		return "<không lỗi>"
	}
	s := err.Error()
	if i := strings.LastIndex(s, ": "); i > 0 && strings.Contains(s, "tls") {
		return s[strings.Index(s, "tls"):]
	}
	return s
}

// refusals chứa các dòng log lỗi bắt tay TLS của một Gateway, mỗi phần tử một dòng.
type refusals chan string

// logger trả logger cho ErrorLog của http.Server, ghi mỗi dòng vào r.
func (r refusals) logger() *log.Logger { return log.New(r, "", 0) }

// Write nhận một dòng log (log.Logger gọi đúng một lần cho mỗi dòng). Hàng chờ
// đầy thì bỏ dòng: chờ chỗ trống sẽ làm đứng goroutine đang phục vụ kết nối.
// Luôn báo đã ghi đủ, không có lỗi.
func (r refusals) Write(line []byte) (int, error) {
	select {
	case r <- string(line):
	default:
	}
	return len(line), nil
}

// wait chờ tối đa limit tới khi có dòng chứa want, và trả phần từ "tls:" của
// dòng đó. Trả chuỗi rỗng khi hết hạn: Gateway chưa từng từ chối vì lý do này.
// Phải chờ vì Gateway ghi log ở goroutine khác, có thể sau khi client thấy lỗi.
func (r refusals) wait(want string, limit time.Duration) string {
	deadline := time.After(limit)
	for {
		select {
		case line := <-r:
			if strings.Contains(line, want) {
				return strings.TrimSpace(line[max(strings.Index(line, "tls:"), 0):])
			}
		case <-deadline:
			return ""
		}
	}
}
