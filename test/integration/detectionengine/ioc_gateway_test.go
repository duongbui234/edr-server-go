package detectionengine_test

// Tệp STIX lớn nhất đi trọn đường: cổng HTTPS của API Gateway, gRPC mTLS tới Detection
// engine, rồi PostgreSQL (LLD 06.17 mục 19).

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"

	dev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"
	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	"github.com/duongbui234/edr-server-go/internal/apigateway"
	contract "github.com/duongbui234/edr-server-go/internal/contract/detectionenginecontract"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

// allowIocWrite giả Identity & Access: phiên nào cũng là một SOC Analyst được ghi IoC.
type allowIocWrite struct {
	iam.IdentityAccessServiceClient
}

// Check trả danh tính đã kiểm cho hành động ioc.write.
func (allowIocWrite) Check(_ context.Context, in *iam.CheckRequest, _ ...grpc.CallOption) (*iam.CheckResponse, error) {
	return &iam.CheckResponse{Decision: iam.CheckDecision_CHECK_DECISION_ALLOWED, Identity: &iam.CheckedIdentity{
		UserId: uuid.NewString(), Role: auth.RoleSOCAnalyst, Ip: in.GetSession().GetIp(), Action: contract.IocWrite, AllGroups: true,
	}}, nil
}

// Tệp gần 16 MiB mang 10.000 IoC nhập được qua HTTPS mà không quá hạn gọi nào.
//
// Test này cố ý không gọi t.Parallel(): hạn 20 giây của cổng là hạn thật của sản phẩm, test
// không nới được. Chạy chung lúc với các test khác dưới -race trên máy CI 4 nhân, lượt nhập
// từng vượt hạn và trả 503; chạy riêng thì chỉ vài giây.
func TestLargestStixFileImportsThroughTheGateway(t *testing.T) {
	l, api := iocLab(t)
	conn, err := apigateway.DialDetectionEngine(api.address, api.load(t, mtls.APIGateway))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, conn.Close()) })
	dist := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dist, "index.html"), []byte("<!doctype html>"), 0o600))
	handler, err := apigateway.NewHandler(allowIocWrite{}, nil, "https://console.test", dist,
		apigateway.WithDetectionEngine(dev1.NewDetectionEngineServiceClient(conn)))
	require.NoError(t, err)
	server := httptest.NewTLSServer(handler)
	t.Cleanup(server.Close)

	// 10.000 chỉ dấu, mỗi cái một địa chỉ và một mô tả dài, gần kín 16 MiB.
	name := strings.Repeat("m", 1_400)
	objects := make([]string, 10_000)
	for i := range objects {
		objects[i] = stixIndicator(i, fmt.Sprintf("[ipv4-addr:value = '11.0.%d.%d']", i>>8, i&255), `"name":"`+name+`"`)
	}
	content := stixBundle(objects...)
	require.Greater(t, len(content), 15<<20)
	require.LessOrEqual(t, len(content), contract.MaxStixFile)
	content = append(content, []byte(strings.Repeat(" ", contract.MaxStixFile-len(content)))...)

	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost,
		server.URL+contract.IocImportsPath+"?list=L%E1%BB%9Bn&file=tin.json&revision=0&dry_run=false&format=stix", strings.NewReader(string(content)))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	resp, err := server.Client().Do(req)
	require.NoError(t, err)
	defer func() { require.NoError(t, resp.Body.Close()) }()

	var body struct {
		Committed bool `json:"committed"`
		Summary   struct {
			Added int `json:"added"`
		} `json:"summary"`
	}
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
	require.True(t, body.Committed)
	require.Equal(t, 10_000, body.Summary.Added)
	require.Equal(t, 10_000, l.number(t, `SELECT count(*) FROM ioc_entry`))
}
