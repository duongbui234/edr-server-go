package detectionengine

import (
	"context"
	"encoding/xml"
	"errors"
	"io"
	"log/slog"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/detectionengine/ledger"
	"github.com/duongbui234/edr-server-go/internal/platform/config"
)

// setEnv đặt các biến bắt buộc của Config, để test chỉ khai biến nó quan tâm.
func setEnv(t *testing.T) {
	t.Helper()
	for _, name := range []string{"DATABASE_URL", "CLICKHOUSE_URL", "CLICKHOUSE_PASSWORD", "CLICKHOUSE_CA_FILE", "AGENT_MANAGEMENT_ADDR", "KAFKA_BROKERS"} {
		t.Setenv("EDR_DETECTION_ENGINE_"+name, "x")
	}
}

// TestConfigDefaultsMatchLLD kiểm giá trị mặc định đọc từ môi trường đúng bảng ở
// LLD 06.16 mục 12, và tự nó hợp lệ.
func TestConfigDefaultsMatchLLD(t *testing.T) {
	setEnv(t)
	var cfg Config
	require.NoError(t, config.Load(&cfg))
	limits, err := cfg.limits()
	require.NoError(t, err)
	require.Equal(t, ledger.Options{
		MaxSlice: 5 * time.Minute, AlertMatches: 1000, DailyMatches: 50000,
		GroupStart: 20 * time.Hour, // 03:00 giờ Việt Nam.
	}, limits)
	require.Equal(t, 5000, cfg.MaxMatches)
}

// TestConfigRejectsBadLimits kiểm mỗi giới hạn sai làm dịch vụ không khởi động,
// với lỗi nêu đúng tên biến.
func TestConfigRejectsBadLimits(t *testing.T) {
	good := Config{MaxSlice: time.Minute, MaxMatches: 1, AlertMatches: 1000, DailyMatches: 1, GroupStart: "00:00"}
	_, err := good.limits()
	require.NoError(t, err)
	for _, tt := range []struct {
		name     string
		change   func(*Config)
		variable string // Phần tên biến phải có trong lỗi.
	}{
		{"lát bằng 0", func(c *Config) { c.MaxSlice = 0 }, "MAX_SLICE"},
		{"lát quá 15 phút", func(c *Config) { c.MaxSlice = 15*time.Minute + time.Second }, "MAX_SLICE"},
		{"lát lẻ giây", func(c *Config) { c.MaxSlice = 1500 * time.Millisecond }, "MAX_SLICE"},
		{"trần mỗi lát bằng 0", func(c *Config) { c.MaxMatches = 0 }, "MAX_MATCHES"},
		{"trần mỗi lát âm", func(c *Config) { c.MaxMatches = -1 }, "MAX_MATCHES"},
		{"trần cảnh báo dưới hai lần ngưỡng đếm", func(c *Config) { c.AlertMatches = 999 }, "ALERT_MATCHES"},
		{"trần ngày bằng 0", func(c *Config) { c.DailyMatches = 0 }, "DAILY_MATCHES"},
		{"giờ gộp không phải giờ", func(c *Config) { c.GroupStart = "24:00" }, "GROUP_START"},
		{"giờ gộp thiếu số 0", func(c *Config) { c.GroupStart = "3:00" }, "GROUP_START"},
		{"giờ gộp có giây", func(c *Config) { c.GroupStart = "03:00:00" }, "GROUP_START"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := good
			tt.change(&cfg)
			_, err := cfg.limits()
			require.ErrorContains(t, err, "EDR_DETECTION_ENGINE_"+tt.variable)
			require.ErrorContains(t, Run(t.Context(), nil, cfg), tt.variable, "Run dừng trước khi mở kết nối nào")
		})
	}
	_, err = Config{}.limits()
	for _, name := range []string{"MAX_SLICE", "MAX_MATCHES", "ALERT_MATCHES", "DAILY_MATCHES", "GROUP_START"} {
		require.ErrorContains(t, err, name, "báo mọi biến sai trong một lần")
	}
}

// TestRunRejectsInsecureStore kiểm địa chỉ kho không phải https, hoặc mang mật
// khẩu, bị từ chối mà không chép mật khẩu vào lỗi.
func TestRunRejectsInsecureStore(t *testing.T) {
	for _, address := range []string{"http://clickhouse:8123", "https://edr_detection:bi-mat@clickhouse:8443", "clickhouse:8443", ""} {
		err := Run(t.Context(), nil, Config{
			MaxSlice: time.Minute, MaxMatches: 1, AlertMatches: 1000, DailyMatches: 1, GroupStart: "00:00",
			StoreConfig: StoreConfig{ClickHouseURL: address},
		})
		require.ErrorContains(t, err, "EDR_DETECTION_ENGINE_CLICKHOUSE_URL", address)
		require.NotContains(t, err.Error(), "bi-mat")
	}
}

// fakeManagement trả sẵn một phản hồi GetUplinkHolds. Các RPC khác không được gọi:
// interface nhúng là nil nên gọi tới sẽ panic.
type fakeManagement struct {
	am.AgentAdministrationServiceClient
	respond func(context.Context) (*am.GetUplinkHoldsResponse, error)
}

func (f fakeManagement) GetUplinkHolds(ctx context.Context, _ *am.GetUplinkHoldsRequest, _ ...grpc.CallOption) (*am.GetUplinkHoldsResponse, error) {
	return f.respond(ctx)
}

// TestFetchHolds kiểm ảnh chụp đủ thì dùng được, còn ảnh chụp thiếu dấu hoàn tất
// là lỗi: đọc kho với phạm vi thiếu sẽ báo động từ dữ liệu phải ẩn.
func TestFetchHolds(t *testing.T) {
	hold := &am.UplinkHold{AgentId: uuid.NewString(), Stream: uplinkv1.Stream_STREAM_TELEMETRY, FirstSeq: 44, LastSeq: 47}
	complete := true
	fetch := fetchHolds(fakeManagement{respond: func(context.Context) (*am.GetUplinkHoldsResponse, error) {
		return &am.GetUplinkHoldsResponse{Holds: []*am.UplinkHold{hold}, Complete: complete}, nil
	}}, time.Now)
	got, err := fetch(t.Context())
	require.NoError(t, err)
	require.False(t, got.Empty())
	complete = false
	_, err = fetch(t.Context())
	require.Error(t, err)
}

// TestFetchHoldsGivesUp kiểm Agent Management treo thì lời gọi tự dừng, sớm hơn
// nhiều so với 30 giây PostgreSQL cho một giao dịch im lặng.
func TestFetchHoldsGivesUp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fetch := fetchHolds(fakeManagement{respond: func(ctx context.Context) (*am.GetUplinkHoldsResponse, error) {
			<-ctx.Done()
			return nil, ctx.Err()
		}}, time.Now)
		start := time.Now()
		_, err := fetch(t.Context())
		require.ErrorIs(t, err, context.DeadlineExceeded)
		require.LessOrEqual(t, time.Since(start), 10*time.Second)
	})
}

// TestCooldownRunsEverySecond kiểm lượt đầu chạy ngay, các lượt sau cách nhau một
// giây, và vòng dừng khi dịch vụ dừng.
func TestCooldownRunsEverySecond(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, stop := context.WithCancel(t.Context())
		var runs atomic.Int64 // Hai goroutine cùng dùng.
		done := make(chan struct{})
		go func() {
			defer close(done)
			runCooldown(ctx, func(context.Context) (int, error) { runs.Add(1); return 0, nil }, slog.New(slog.NewTextHandler(io.Discard, nil)))
		}()
		synctest.Wait()
		require.EqualValues(t, 1, runs.Load(), "không chờ một giây mới chạy lượt đầu")
		time.Sleep(3 * time.Second)
		synctest.Wait()
		require.EqualValues(t, 4, runs.Load())
		stop()
		<-done // Vòng không dừng thì synctest báo bế tắc.
	})
}

// TestCooldownSurvivesErrors kiểm PostgreSQL lỗi hay treo thì vòng vẫn chạy tiếp,
// với nhịp chậm hơn, và mỗi lượt lỗi chỉ có một dòng log.
func TestCooldownSurvivesErrors(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, stop := context.WithCancel(t.Context())
		defer stop()
		var out strings.Builder
		var runs atomic.Int64 // Hai goroutine cùng dùng.
		done := make(chan struct{})
		go func() {
			defer close(done)
			runCooldown(ctx, func(ctx context.Context) (int, error) {
				switch runs.Add(1) {
				case 1:
					return 3, errors.New("mất kết nối")
				case 2:
					<-ctx.Done() // Treo: chỉ hạn của lượt mới gỡ được.
					return 0, ctx.Err()
				}
				return 0, nil
			}, slog.New(slog.NewTextHandler(&out, nil)))
		}()
		time.Sleep(cooldownRetry - time.Second)
		synctest.Wait()
		require.EqualValues(t, 1, runs.Load(), "lỗi xong thì chờ lâu hơn một giây")
		time.Sleep(time.Second + cooldownTimeout + cooldownRetry)
		synctest.Wait()
		require.EqualValues(t, 3, runs.Load(), "lượt treo tự dừng rồi có lượt sau")
		stop()
		<-done // Từ đây không ai ghi log nữa.
		require.Equal(t, 2, strings.Count(out.String(), "chuyển cảnh báo hết cooldown"))
	})
}

// TestCooldownStopsQuietly kiểm dịch vụ dừng giữa một lượt thì không ghi lỗi: đó
// là tắt máy bình thường.
func TestCooldownStopsQuietly(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, stop := context.WithCancel(t.Context())
		var out strings.Builder
		done := make(chan struct{})
		go func() {
			defer close(done)
			runCooldown(ctx, func(ctx context.Context) (int, error) {
				<-ctx.Done()
				return 0, ctx.Err()
			}, slog.New(slog.NewTextHandler(&out, nil)))
		}()
		synctest.Wait()
		stop()
		<-done
		require.Empty(t, out.String())
	})
}

// TestClockWatch kiểm vòng canh đồng hồ: lượt đầu chạy ngay, các lượt sau cách nhau
// một giây, lỗi thì chờ tăng dần, lùi mốc thì có một dòng cảnh báo, và dịch vụ dừng
// giữa một lượt thì không ghi lỗi.
func TestClockWatch(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, stop := context.WithCancel(t.Context())
		defer stop()
		var out strings.Builder
		var runs atomic.Int64 // Hai goroutine cùng dùng.
		done := make(chan struct{})
		go func() {
			defer close(done)
			runClockWatch(ctx, func(ctx context.Context) (time.Time, bool, error) {
				switch runs.Add(1) {
				case 1:
					return time.Time{}, true, nil // Đồng hồ kho vừa lùi.
				case 2, 3:
					return time.Time{}, false, errors.New("kho dừng")
				case 5:
					<-ctx.Done() // Dịch vụ dừng giữa lượt này.
					return time.Time{}, false, ctx.Err()
				}
				return time.Time{}, false, nil
			}, slog.New(slog.NewTextHandler(&out, nil)))
		}()
		synctest.Wait()
		require.EqualValues(t, 1, runs.Load(), "lượt đầu chạy ngay khi dịch vụ lên")
		time.Sleep(clockWatchInterval)
		synctest.Wait()
		require.EqualValues(t, 2, runs.Load())
		// Thời gian chờ sau lỗi có phần ngẫu nhiên, nên chỉ kiểm rằng vòng vẫn đi tiếp:
		// sau 10 giây thì hai lượt lỗi đã qua và lượt thứ năm đang đứng chờ tín hiệu dừng.
		time.Sleep(10 * time.Second)
		synctest.Wait()
		require.EqualValues(t, 5, runs.Load())
		stop()
		<-done // Vòng không dừng thì synctest báo bế tắc.
		require.Equal(t, 1, strings.Count(out.String(), clockBackMessage))
		require.Equal(t, 2, strings.Count(out.String(), "chưa so được mốc"))
		require.NotContains(t, out.String(), "context canceled")
	})
}

// TestCleanupRunsHourly kiểm việc dọn: lượt đầu chạy ngay, sau đó mỗi giờ; lượt lỗi
// được thử lại sớm hơn với đúng một dòng log; lượt có dọn thì ghi số dòng; lượt treo tự
// dừng; và dịch vụ dừng giữa một lượt thì không ghi lỗi.
func TestCleanupRunsHourly(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, stop := context.WithCancel(t.Context())
		defer stop()
		var out strings.Builder
		var runs atomic.Int64 // Hai goroutine cùng dùng.
		done := make(chan struct{})
		go func() {
			defer close(done)
			runCleanup(ctx, func(ctx context.Context) (ledger.Swept, error) {
				switch runs.Add(1) {
				case 1:
					return ledger.Swept{Matches: 7}, nil
				case 2:
					return ledger.Swept{}, errors.New("mất kết nối")
				case 3, 5:
					<-ctx.Done() // Lượt 3 chờ tới hạn của lượt, lượt 5 chờ tới lúc dịch vụ dừng.
					return ledger.Swept{}, ctx.Err()
				}
				return ledger.Swept{}, nil
			}, slog.New(slog.NewTextHandler(&out, nil)))
		}()
		synctest.Wait()
		require.EqualValues(t, 1, runs.Load(), "lượt đầu chạy ngay khi dịch vụ lên")
		time.Sleep(cleanupInterval)
		synctest.Wait()
		require.EqualValues(t, 2, runs.Load())
		time.Sleep(cleanupRetry)
		synctest.Wait()
		require.EqualValues(t, 3, runs.Load(), "lỗi thì không chờ cả giờ")
		time.Sleep(cleanupTimeout + cleanupRetry)
		synctest.Wait()
		require.EqualValues(t, 4, runs.Load(), "lượt treo tự dừng rồi có lượt sau")
		time.Sleep(cleanupInterval)
		synctest.Wait()
		require.EqualValues(t, 5, runs.Load())
		stop()
		<-done // Vòng không dừng thì synctest báo bế tắc.
		require.Equal(t, 1, strings.Count(out.String(), "đã dọn dữ liệu cũ"), "lượt không dọn gì thì không ghi log")
		require.Contains(t, out.String(), "matches=7")
		require.Equal(t, 2, strings.Count(out.String(), "chưa dọn xong dữ liệu cũ"))
		require.NotContains(t, out.String(), "context canceled")
	})
}

// TestStoreQuotaCoversTwoEngines: trần truy vấn đồng thời của tài khoản edr_detection phải
// đủ cho hai bản Detection engine chạy song song. Thiếu thì kho từ chối lượt quét (mã 202)
// và việc phát hiện trễ.
func TestStoreQuotaCoversTwoEngines(t *testing.T) {
	data, err := os.ReadFile("../../deploy/clickhouse/users.d/edr-users.xml")
	require.NoError(t, err)
	var config struct {
		Limit int `xml:"profiles>edr_detection>max_concurrent_queries_for_user"` // Trần của profile Detection engine dùng.
	}
	require.NoError(t, xml.Unmarshal(data, &config))

	// Mỗi bản: mỗi goroutine quét chạy một câu, cộng một câu hỏi mốc an toàn (Store.Horizon
	// chỉ cho một câu chạy một lúc).
	perEngine := filterLanes + countLanes + historyLanes + indicatorLanes + 1
	require.GreaterOrEqual(t, config.Limit, 2*perEngine+2) // Dư hai: lệnh seed và một câu bị bỏ dở.
}

// TestForwardRulesWaitForStore kiểm kho chưa lên lúc khởi động không làm mất hai luật
// đi kèm: engine thử lại, lượt treo tự dừng, và tạo được rồi thì thôi.
func TestForwardRulesWaitForStore(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var out strings.Builder
		var runs atomic.Int64
		done := make(chan struct{})
		go func() {
			defer close(done)
			runForwardRules(t.Context(), func(ctx context.Context) (int, error) {
				switch runs.Add(1) {
				case 1:
					return 0, errors.New("kho chưa lên")
				case 2:
					<-ctx.Done() // Kho nhận lời gọi rồi không trả lời.
					return 0, ctx.Err()
				}
				return 2, nil
			}, slog.New(slog.NewTextHandler(&out, nil)))
		}()
		<-done // Vòng không tự dừng thì synctest báo bế tắc.
		require.EqualValues(t, 3, runs.Load())
		require.Equal(t, 2, strings.Count(out.String(), "chưa tạo được luật chuyển thẳng"))
		require.Contains(t, out.String(), "count=2")
	})
}

// TestForwardRulesStopWithService kiểm dịch vụ dừng trong lúc kho chưa lên thì vòng
// thoát ngay, không ghi lỗi huỷ.
func TestForwardRulesStopWithService(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, stop := context.WithCancel(t.Context())
		var out strings.Builder
		done := make(chan struct{})
		go func() {
			defer close(done)
			runForwardRules(ctx, func(ctx context.Context) (int, error) {
				<-ctx.Done()
				return 0, ctx.Err()
			}, slog.New(slog.NewTextHandler(&out, nil)))
		}()
		synctest.Wait()
		stop()
		<-done
		require.Empty(t, out.String())
	})
}
