// Command edr-taxii-sim là server TAXII 2.1 giả lập của lab (internal/taxiisim): Integration
// Service kéo IoC từ nó như từ server tin tình báo của tổ chức. Không phải thành phần của EDR.
//
// Hai cách chạy:
//
//	edr-taxii-sim                      chạy server: TAXII qua TLS, và cổng điều khiển trên loopback
//	edr-taxii-sim set < kich-ban.json  thay kịch bản của server đang chạy (trong cùng container)
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/duongbui234/edr-server-go/internal/taxiisim"
)

const (
	maxScenario = 16 << 20         // Trần thân của một lần thay kịch bản.
	headerWait  = 10 * time.Second // Hạn đọc header, chặn client gửi nhỏ giọt.
)

// main đọc cờ rồi chạy server hoặc gửi kịch bản mới; lỗi thì thoát mã 1.
func main() {
	addr := flag.String("addr", ":443", "địa chỉ TAXII qua TLS")
	cert := flag.String("cert", "/etc/taxii-tls/server.crt", "chứng chỉ TLS của server")
	key := flag.String("key", "/etc/taxii-tls/server.key", "khoá riêng của chứng chỉ")
	control := flag.String("control", "127.0.0.1:8081", "cổng điều khiển, chỉ trên loopback")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var err error
	if flag.Arg(0) == "set" {
		err = set(ctx, *control, os.Stdin)
	} else {
		err = serve(ctx, *addr, *cert, *key, *control)
	}
	if err != nil {
		slog.Error("edr-taxii-sim", "err", err)
		os.Exit(1)
	}
}

// serve chạy cổng TAXII và cổng điều khiển tới khi ctx bị huỷ.
func serve(ctx context.Context, addr, cert, key, control string) error {
	sim := taxiisim.New(taxiisim.Sample(time.Now()))
	public := &http.Server{Addr: addr, Handler: sim, ReadHeaderTimeout: headerWait}
	admin := &http.Server{Addr: control, Handler: controlHandler(sim), ReadHeaderTimeout: headerWait}
	failed := make(chan error, 2) // Đủ chỗ cho cả hai, để không goroutine nào treo.
	go func() { failed <- public.ListenAndServeTLS(cert, key) }()
	go func() { failed <- admin.ListenAndServe() }()
	select {
	case err := <-failed:
		return fmt.Errorf("mở cổng: %w", err)
	case <-ctx.Done():
		_ = public.Close() // Server giả: cắt ngay, không có gì phải ghi nốt.
		_ = admin.Close()
		return nil
	}
}

// controlHandler nhận PUT /scenario mang một taxiisim.Scenario dạng JSON.
func controlHandler(sim *taxiisim.Server) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("PUT /scenario", func(w http.ResponseWriter, r *http.Request) {
		var scenario taxiisim.Scenario
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxScenario))
		decoder.DisallowUnknownFields() // Gõ sai tên trường thì báo, không âm thầm chạy server ngoan.
		if err := decoder.Decode(&scenario); err != nil {
			http.Error(w, "kịch bản không đọc được", http.StatusBadRequest)
			return
		}
		sim.Set(scenario)
		w.WriteHeader(http.StatusNoContent)
	})
	return mux
}

// set gửi kịch bản đọc từ input tới server đang chạy qua cổng điều khiển.
func set(ctx context.Context, control string, input io.Reader) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodPut, "http://"+control+"/scenario", input)
	if err != nil {
		return fmt.Errorf("dựng yêu cầu: %w", err)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return fmt.Errorf("gửi kịch bản: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusNoContent {
		return errors.New("server từ chối kịch bản: " + response.Status)
	}
	return nil
}
