package main

// gateway.go – Agent Gateway thu nhỏ: MỘT cổng TLS cho Enroll, phiên và tải gói
// (06.1 mục "Một cổng cho đăng ký, phiên và tải gói").
//
// Rút gọn so với thiết kế:
//   - không có PostgreSQL, Redpanda: token, mốc đã nhận, danh sách thu hồi nằm trong bộ nhớ;
//   - mỗi frame là một request HTTP/2 thay vì một gRPC stream dài;
//   - Gateway tự kiểm token và tự giữ CA. Thật: hai việc này ở Agent Management
//     (04.3 mục 9.2), Gateway chỉ chuyển yêu cầu sang.

import (
	"bytes"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"sync"
	"time"

	"google.golang.org/protobuf/proto" // mã hoá / giải mã protobuf (Marshal / Unmarshal)
)

// Gateway giữ toàn bộ trạng thái của cổng.
type Gateway struct {
	// ca: CA dùng để ký chứng chỉ khi agent Enroll (lab gộp CA vào Gateway).
	ca *CA
	// schema: descriptor của uplink.proto, để giải mã AgentFrame và dựng GatewayFrame.
	schema *Schema
	// URL: địa chỉ cổng, dạng "https://127.0.0.1:<cổng ngẫu nhiên>", cho agent gọi.
	URL string

	// mu khoá các map bên dưới: nhiều request chạy song song cùng sửa map thì hỏng dữ liệu.
	mu sync.Mutex
	// tokens: token đăng ký → số lượt còn dùng được (04.3 mục 9.2 bước 0).
	tokens map[string]int
	// revoked: số sê-ri (dạng chuỗi) của chứng chỉ đã thu hồi (04.3 mục 9.7).
	revoked map[string]bool
	// acked: agent_id → số bản ghi lớn nhất đã nhận (TELEMETRY). Thật: bảng agent_receive_cursor, tách theo luồng và queue_epoch.
	acked map[string]int64
	// pkg: nội dung "gói cài agent" giả, để thử tải gói có Range.
	pkg []byte
	// refused: lý do của những lần bắt tay TLS mà Gateway đã cắt; bước 5 đọc.
	refused refusals
}

// StartGateway dựng và chạy Gateway ở nền trên một cổng ngẫu nhiên của 127.0.0.1.
// Hàm trả về ngay; server chạy trong goroutine riêng tới khi chương trình kết thúc.
//
// Tham số:
//   - ca:     CA cấp chứng chỉ cho chính Gateway và cho agent. Đồng thời là
//     CA duy nhất Gateway tin khi kiểm chứng chỉ client.
//   - schema: descriptor protobuf từ LoadSchema.
//
// Trả về *Gateway, trong đó URL là địa chỉ để agent kết nối.
func StartGateway(ca *CA, schema *Schema) *Gateway {
	g := &Gateway{ca: ca, schema: schema,
		tokens: map[string]int{}, revoked: map[string]bool{}, acked: map[string]int64{}, refused: make(refusals, 8),
		// Gói giả khoảng 1 KiB: chuỗi lặp 64 lần, đủ để thử tải một đoạn giữa.
		pkg: bytes.Repeat([]byte("EDR-AGENT-PACKAGE "), 64)}

	tlsConf := &tls.Config{
		// Certificates: chứng chỉ + khoá riêng Gateway đưa ra khi bắt tay, để
		// agent kiểm "đây đúng là Gateway". Cấp cho IP 127.0.0.1 vì agent gọi IP đó.
		Certificates: []tls.Certificate{ca.IssueServer("127.0.0.1")},
		// ClientAuth: cách Gateway đối xử với chứng chỉ của client.
		// VerifyClientCertIfGiven = có chứng chỉ thì phải hợp lệ theo CA lab
		// (sai là cắt ngay khi bắt tay); không có cũng cho vào, để agent mới
		// gọi được Enroll. Đây là mấu chốt của "một cổng".
		// Nếu dùng RequireAndVerifyClientCert thì agent chưa có chứng chỉ
		// không Enroll được; nếu dùng NoClientCert thì không biết agent là ai.
		ClientAuth: tls.VerifyClientCertIfGiven,
		// ClientCAs: danh sách CA mà Gateway tin khi kiểm chứng chỉ client.
		// Chỉ có CA lab, nên chứng chỉ tự ký hay do CA khác ký đều bị từ chối.
		ClientCAs: ca.Pool,
		// MinVersion: chỉ chấp nhận TLS 1.3, bỏ các bản cũ có điểm yếu.
		MinVersion: tls.VersionTLS13,
		// NextProtos (ALPN): giao thức tầng trên bên trong TLS. "h2" = HTTP/2,
		// cùng nền với gRPC; "http/1.1" để công cụ như curl cũ vẫn gọi được.
		NextProtos: []string{"h2", "http/1.1"},
	}

	// mux định tuyến theo method + đường dẫn (cú pháp Go 1.22+).
	mux := http.NewServeMux()
	mux.HandleFunc("POST /enroll", g.handleEnroll) // đăng ký: không cần chứng chỉ
	mux.HandleFunc("POST /session", g.handleFrame) // gửi một AgentFrame: cần chứng chỉ
	// Tải gói: {version} và {file} là biến đường dẫn, đọc bằng r.PathValue.
	mux.HandleFunc("GET /pkg/agent/{version}/{file}", g.handlePkg)

	// Cổng 0 = để hệ điều hành chọn cổng trống, tránh trùng khi chạy nhiều Gateway.
	ln := must(net.Listen("tcp", "127.0.0.1:0"))
	srv := &http.Server{
		Handler:   mux,
		TLSConfig: tlsConf,
		// ReadHeaderTimeout: thời gian tối đa chờ client gửi xong header,
		// chống client mở kết nối rồi gửi nhỏ giọt để giữ tài nguyên server.
		ReadHeaderTimeout: 5 * time.Second,
		// ErrorLog: nơi server ghi lý do cắt bắt tay. Đưa vào refused cho bước 5
		// đọc lại; để in thẳng ra thì làm rối kết quả của lab.
		ErrorLog: g.refused.logger(),
	}
	// ServeTLS với certFile, keyFile rỗng: dùng chứng chỉ đã đặt trong TLSConfig.
	go srv.ServeTLS(ln, "", "")
	g.URL = "https://" + ln.Addr().String()
	return g
}

// AddToken tạo một token đăng ký (vai Admin). Thật: Admin tạo trên Web Console,
// token lưu ở Agent Management và đi kèm bộ cài.
//
// Tham số:
//   - tok:  chuỗi token, ví dụ "tok-ketoan-1".
//   - uses: số lần token được dùng để Enroll. Hết lượt thì Enroll trả TOKEN_EXHAUSTED.
func (g *Gateway) AddToken(tok string, uses int) { g.mu.Lock(); g.tokens[tok] = uses; g.mu.Unlock() }

// Revoke thu hồi một chứng chỉ agent (vai Admin huỷ đăng ký máy).
// Từ lần gọi sau, mọi request mang chứng chỉ này nhận CERT_REVOKED.
//
// Tham số:
//   - cert: chứng chỉ cần thu hồi. Chỉ dùng SerialNumber, vì số sê-ri xác
//     định duy nhất một chứng chỉ do CA này cấp.
func (g *Gateway) Revoke(cert *x509.Certificate) {
	g.mu.Lock()
	g.revoked[cert.SerialNumber.String()] = true
	g.mu.Unlock()
}

// peer phân loại kết nối theo chứng chỉ client mà TLS đã kiểm. Mọi handler
// gọi hàm này đầu tiên để biết agent là ai.
//
// Tham số:
//   - r: request HTTP. r.TLS chứa thông tin bắt tay; PeerCertificates là
//     chứng chỉ client gửi, và với VerifyClientCertIfGiven thì đã được kiểm
//     theo CA lab trước khi tới đây.
//
// Trả về:
//   - agentID: lấy từ chứng chỉ; rỗng nếu không có chứng chỉ.
//   - hasCert: client có gửi chứng chỉ không.
//   - revoked: chứng chỉ có trong danh sách thu hồi không.
func (g *Gateway) peer(r *http.Request) (agentID string, hasCert, revoked bool) {
	if len(r.TLS.PeerCertificates) == 0 {
		return "", false, false
	}
	// Phần tử 0 là chứng chỉ của chính agent (các phần tử sau, nếu có, là CA trung gian).
	c := r.TLS.PeerCertificates[0]
	g.mu.Lock()
	defer g.mu.Unlock()
	return AgentIDFromCert(c), true, g.revoked[c.SerialNumber.String()]
}

// enrollReq là thân JSON của POST /enroll.
type enrollReq struct {
	// Token: token đăng ký đi kèm bộ cài, chứng minh máy được phép đăng ký.
	Token string `json:"token"`
	// CSRPEM: đơn xin chứng chỉ dạng PEM, chứa khoá công khai của agent.
	CSRPEM string `json:"csr_pem"`
	// InstallID: mã lần cài, để server nhận ra agent gửi lại cùng một yêu cầu
	// (ví dụ mất mạng giữa chừng). Lab nhận nhưng chưa dùng.
	InstallID string `json:"install_id"`
}

// handleEnroll xử lý POST /enroll: kiểm token, ký CSR, trả agent_id và chứng chỉ.
// Đây là đường duy nhất không cần chứng chỉ client, vì agent đang xin chứng chỉ.
//
// Tham số (chuẩn của http.HandlerFunc):
//   - w: nơi ghi phản hồi.
//   - r: request; thân là JSON enrollReq.
//
// Phản hồi:
//   - 200 {"agent_id", "cert_pem"}: thành công.
//   - 403 CERT_REVOKED: kết nối mang chứng chỉ đã thu hồi, không cho đăng ký lại bằng nó.
//   - 400 INVALID_REQUEST: thân không phải JSON hợp lệ.
//   - 403 TOKEN_INVALID / TOKEN_EXHAUSTED: token không tồn tại / hết lượt.
//   - 400 INVALID_CSR: CSR hỏng hoặc chữ ký CSR sai.
func (g *Gateway) handleEnroll(w http.ResponseWriter, r *http.Request) {
	if _, hasCert, revoked := g.peer(r); hasCert && revoked {
		writeCode(w, http.StatusForbidden, "CERT_REVOKED")
		return
	}
	var req enrollReq
	// LimitReader: đọc tối đa 64 KiB, chống client gửi thân khổng lồ làm tràn bộ nhớ.
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&req); err != nil {
		writeCode(w, http.StatusBadRequest, "INVALID_REQUEST")
		return
	}

	// Kiểm và trừ lượt token trong cùng một lần khoá, để hai request song song
	// không cùng dùng lượt cuối cùng.
	g.mu.Lock()
	left, ok := g.tokens[req.Token]
	switch {
	case !ok:
		g.mu.Unlock()
		writeCode(w, http.StatusForbidden, "TOKEN_INVALID")
		return
	case left <= 0:
		g.mu.Unlock()
		writeCode(w, http.StatusForbidden, "TOKEN_EXHAUSTED")
		return
	}
	g.tokens[req.Token] = left - 1
	g.mu.Unlock()
	// Lab trừ lượt trước khi kiểm CSR cho đơn giản: CSR hỏng vẫn mất một lượt.
	// Thật nên kiểm CSR trước, hoặc trả lại lượt khi ký thất bại.

	// Server chọn agent_id, không lấy gì agent tự khai.
	agentID := newUUID()
	certPEM, err := g.ca.SignAgentCSR([]byte(req.CSRPEM), agentID)
	if err != nil {
		writeCode(w, http.StatusBadRequest, "INVALID_CSR")
		return
	}
	json.NewEncoder(w).Encode(map[string]string{"agent_id": agentID, "cert_pem": string(certPEM)})
}

// handleFrame xử lý POST /session: nhận một AgentFrame (protobuf), trả một
// GatewayFrame. Lab chỉ hỗ trợ frame loại batch (một lô telemetry).
//
// Tham số (chuẩn của http.HandlerFunc):
//   - w: nơi ghi phản hồi.
//   - r: request; thân là AgentFrame đã mã hoá protobuf.
//
// Phản hồi:
//   - 401 NO_CLIENT_CERT: không có chứng chỉ, chỉ được Enroll.
//   - 403 CERT_REVOKED: chứng chỉ đã thu hồi.
//   - 400 INVALID_BATCH: không giải mã được, không phải batch, hoặc count
//     không khớp số sự kiện trong payload.
//   - 200 GatewayFrame{ack}: lô nối tiếp hoặc trùng mốc; ack mang mốc mới.
//   - 200 GatewayFrame{reject SEQ_GAP}: lô bắt đầu sau mốc+1, tức có khoảng thiếu.
func (g *Gateway) handleFrame(w http.ResponseWriter, r *http.Request) {
	agentID, hasCert, revoked := g.peer(r)
	if !hasCert {
		writeCode(w, http.StatusUnauthorized, "NO_CLIENT_CERT") // chỉ được Enroll
		return
	}
	if revoked {
		// Thiết kế thật (06.1): GatewayFrame{session_closed{reason: CERT_REVOKED}}.
		// Lab trả JSON cho dễ in ra.
		writeCode(w, http.StatusForbidden, "CERT_REVOKED")
		return
	}
	// 06.1: một lô tối đa 256 KiB. Đọc quá giới hạn thì bị cắt và giải mã sẽ lỗi.
	body, _ := io.ReadAll(io.LimitReader(r.Body, 256<<10))
	frame := g.schema.New("AgentFrame")
	if err := proto.Unmarshal(body, frame); err != nil || which(frame) != "batch" {
		writeCode(w, http.StatusBadRequest, "INVALID_BATCH")
		return
	}
	// Đọc phần đầu của lô (UplinkBatch trong 06.1).
	batch := get(frame, "batch").Message()
	stream := get(batch, "stream").Enum()      // luồng: TELEMETRY, ALERT…
	first := get(batch, "first_seq").Int()     // số thứ tự bản ghi đầu tiên trong lô
	count := int64(get(batch, "count").Uint()) // số bản ghi trong lô

	// payload là TelemetryBatchV1 đã mã hoá thành bytes, lồng trong UplinkBatch.
	// Tách lớp như vậy để Gateway có thể chuyển payload đi nguyên vẹn mà không
	// cần hiểu nội dung. Lab giải mã để kiểm count có khớp số sự kiện không.
	payload := g.schema.New("TelemetryBatchV1")
	if err := proto.Unmarshal(get(batch, "payload").Bytes(), payload); err != nil ||
		int64(get(payload, "events").List().Len()) != count {
		writeCode(w, http.StatusBadRequest, "INVALID_BATCH")
		return
	}

	out := g.schema.New("GatewayFrame")
	g.mu.Lock()
	// acked: số thứ tự lớn nhất đã nhận của agent này. Agent mới thì là 0.
	acked := g.acked[agentID]
	switch {
	case first > acked+1:
		// Lô bắt đầu sau mốc+1: các bản ghi acked+1 … first-1 chưa tới.
		// Không nhận lô này, báo agent gửi lại từ expected_seq.
		rej := g.schema.New("Reject")
		set(rej, "stream", protoreflectEnum(stream)) // lô của luồng nào
		set(rej, "first_seq", vI64(first))           // lô nào bị từ chối
		set(rej, "code", vEnum(2))                   // 2 = REJECT_CODE_SEQ_GAP
		set(rej, "expected_seq", vI64(acked+1))      // số thứ tự server đang chờ
		set(out, "reject", vMsg(rej))
	default:
		// Lô nối tiếp mốc, hoặc trùng một phần/toàn bộ với phần đã nhận
		// (agent gửi lại sau khi mất Ack). Chỉ tiến mốc khi có bản ghi mới;
		// phần trùng bỏ qua, nên gửi lại không tạo dữ liệu trùng.
		if last := first + count - 1; last > acked {
			// Thật: ghi Redpanda xong, commit mốc vào PostgreSQL rồi mới tới đây,
			// để Ack chỉ trả khi dữ liệu đã an toàn.
			acked = last
			g.acked[agentID] = acked
		}
		cur := g.schema.New("Cursor")
		set(cur, "stream", protoreflectEnum(stream))
		set(cur, "acked_seq", vI64(acked)) // agent xoá khỏi hàng đợi mọi bản ghi ≤ mốc này
		ack := g.schema.New("Ack")
		set(ack, "received", vMsg(cur))
		set(out, "ack", vMsg(ack))
	}
	g.mu.Unlock()

	// Header chỉ để bài lab in ra: server biết agent là ai nhờ chứng chỉ.
	// Sản phẩm thật không có header này.
	w.Header().Set("X-Lab-Agent-Id-From-Cert", agentID)
	w.Header().Set("Content-Type", "application/x-protobuf")
	w.Write(must(proto.Marshal(out)))
}

// handlePkg xử lý GET /pkg/agent/{version}/{file}: cho agent tải gói cài/cập nhật.
// Dùng chung cổng và chứng chỉ với phiên, nên chỉ agent đã đăng ký tải được.
//
// Tham số (chuẩn của http.HandlerFunc):
//   - w: nơi ghi phản hồi.
//   - r: request; có thể kèm header Range để tải một đoạn.
//
// Phản hồi: 401 NO_CLIENT_CERT, 403 CERT_REVOKED, 200 cả gói, hoặc 206 một đoạn.
func (g *Gateway) handlePkg(w http.ResponseWriter, r *http.Request) {
	_, hasCert, revoked := g.peer(r)
	switch {
	case !hasCert:
		writeCode(w, http.StatusUnauthorized, "NO_CLIENT_CERT")
		return
	case revoked:
		writeCode(w, http.StatusForbidden, "CERT_REVOKED")
		return
	}
	// ServeContent tự xử lý header Range: trả 206 và đúng đoạn byte được hỏi,
	// nhờ đó agent tải tiếp từ chỗ đứt thay vì tải lại từ đầu (04.3 mục 9.5 bước 7).
	// Tham số: tên file (để đoán Content-Type), thời điểm sửa (cố định cho lab),
	// và nguồn dữ liệu có thể nhảy tới vị trí bất kỳ (bytes.Reader).
	http.ServeContent(w, r, r.PathValue("file"), time.Unix(0, 0), bytes.NewReader(g.pkg))
}

// writeCode trả lỗi dạng JSON {"code": "..."}.
//
// Tham số:
//   - w:      nơi ghi phản hồi.
//   - status: mã HTTP (401, 403, 400…).
//   - code:   mã lỗi máy đọc được, ví dụ "CERT_REVOKED". Agent rẽ nhánh theo mã này.
func writeCode(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/json")
	// WriteHeader phải gọi sau khi đặt header và trước khi ghi thân.
	w.WriteHeader(status)
	fmt.Fprintf(w, `{"code":%q}`, code)
}

// newUUID sinh UUID phiên bản 4 (ngẫu nhiên) làm agent_id,
// dạng "xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx".
func newUUID() string {
	b := make([]byte, 16)
	rand.Read(b)
	// Byte 6: 4 bit cao = 0100, đánh dấu UUID phiên bản 4.
	b[6] = b[6]&0x0f | 0x40
	// Byte 8: 2 bit cao = 10, đánh dấu biến thể RFC 4122.
	b[8] = b[8]&0x3f | 0x80
	h := hex.EncodeToString(b)
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}
