package integrationservice_test

// Khai nguồn TAXII và kéo thử (06.22 mục 36, 37, 39.7, 42): PostgreSQL thật, gRPC qua mTLS, server
// TAXII giả lập qua TLS.

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	integrationv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/integrationservice/v1"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	contract "github.com/duongbui234/edr-server-go/internal/contract/integrationservicecontract"
	"github.com/duongbui234/edr-server-go/internal/integrationservice"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/outbound/tlstest"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
	"github.com/duongbui234/edr-server-go/internal/platform/secretbox"
	"github.com/duongbui234/edr-server-go/internal/taxiisim"
)

// iocLab là một Integration Service trên kho riêng, cùng một server TAXII giả lập qua TLS.
type iocLab struct {
	*lab
	t       *testing.T
	sources integrationv1.IocSourceServiceClient   // RPC nguồn IoC.
	pages   integrationv1.IntegrationServiceClient // Thẻ tình trạng của trang Tích hợp.
	ca      *tlstest.CA                            // CA nội bộ của server TAXII.
	sim     *taxiisim.Server                       // Đổi nội dung và kiểu lỗi.
	url     string                                 // URL collection người dùng khai.
	// fault chặn yêu cầu trước server giả, cho lỗi mà kịch bản không tả được (đứt giữa trang, header lạ). Trả true
	// khi đã tự trả lời. nil: mọi yêu cầu tới server giả.
	fault atomic.Pointer[func(http.ResponseWriter, *http.Request) bool]
}

// newIOCLab dựng server TAXII giả với scenario rồi Integration Service. edits đi thẳng vào l.conn.
func newIOCLab(t *testing.T, scenario taxiisim.Scenario, edits ...func(*integrationservice.ServerOptions)) *iocLab {
	t.Helper()
	return newIOCLabOn(t, newLab(t), scenario, edits...)
}

// newIOCLabOn như newIOCLab, trên database của l, cho ca cần nguồn IoC chạy cạnh luồng SIEM và email.
func newIOCLabOn(t *testing.T, l *lab, scenario taxiisim.Scenario, edits ...func(*integrationservice.ServerOptions)) *iocLab {
	t.Helper()
	ca := tlstest.NewCA(t, "TAXII Lab CA")
	sim := taxiisim.New(scenario)
	conn := l.conn(t, mtls.APIGateway, edits...)
	s := &iocLab{
		lab: l, t: t, ca: ca, sim: sim,
		sources: integrationv1.NewIocSourceServiceClient(conn),
		pages:   integrationv1.NewIntegrationServiceClient(conn),
	}
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if fault := s.fault.Load(); fault != nil && (*fault)(w, r) {
			return
		}
		sim.ServeHTTP(w, r)
	})
	s.url = serveTAXII(t, handler, ca.Issue(t, "taxii", []string{"localhost"})) + taxiisim.CollectionPath
	return s
}

// serveTAXII mở handler qua TLS trên loopback với chứng chỉ leaf và trả gốc URL "https://localhost:…".
func serveTAXII(t *testing.T, handler http.Handler, leaf tlstest.Leaf) string {
	t.Helper()
	server := httptest.NewUnstartedServer(handler)
	server.TLS = serverTLS(leaf)
	server.Config.ErrorLog = log.New(io.Discard, "", 0) // Bắt tay hỏng là chủ ý của nhiều ca.
	server.StartTLS()
	t.Cleanup(server.Close)
	return "https://localhost:" + server.URL[strings.LastIndex(server.URL, ":")+1:]
}

// request là lời khai hợp lệ, không đăng nhập, tin CA của server giả.
func (s *iocLab) request() *integrationv1.SaveIocSourceRequest {
	ca := string(s.ca.PEM)
	return &integrationv1.SaveIocSourceRequest{
		Actor: actor(auth.RoleAdministrator), CaPem: &ca,
		Settings: &integrationv1.IocSourceSettings{
			Name: "CERT nội bộ", Url: s.url, AuthKind: integrationv1.IocAuthKind_IOC_AUTH_KIND_NONE,
			IntervalSeconds: 3600, ValidityDays: 90,
			SeveritySha256: 4, SeveritySha1: 4, SeverityMd5: 4, SeverityIp: 3, MaxIocs: 10000,
		},
	}
}

// basic và bearer đổi lời khai sang một cách đăng nhập kèm bí mật.
func basic(req *integrationv1.SaveIocSourceRequest, user, password string) *integrationv1.SaveIocSourceRequest {
	req.Settings.AuthKind, req.Settings.Username, req.Secret = integrationv1.IocAuthKind_IOC_AUTH_KIND_BASIC, user, []byte(password)
	return req
}

func bearer(req *integrationv1.SaveIocSourceRequest, token string) *integrationv1.SaveIocSourceRequest {
	req.Settings.AuthKind, req.Secret = integrationv1.IocAuthKind_IOC_AUTH_KIND_BEARER, []byte(token)
	return req
}

// save lưu và đòi thành công.
func (s *iocLab) save(req *integrationv1.SaveIocSourceRequest) *integrationv1.SaveIocSourceResponse {
	s.t.Helper()
	out, err := s.sources.SaveIocSource(s.t.Context(), req)
	require.NoError(s.t, err)
	return out
}

// edit dựng lời sửa của nguồn đã lưu, giữ bí mật và CA đang có.
func (s *iocLab) edit(saved *integrationv1.IocSourceConfig) *integrationv1.SaveIocSourceRequest {
	return &integrationv1.SaveIocSourceRequest{
		Actor: actor(auth.RoleAdministrator), SourceId: saved.GetSourceId(), Version: saved.GetVersion(),
		Settings: saved.GetSettings(),
	}
}

// pull bấm "Kéo thử" và đòi RPC trả lời được.
func (s *iocLab) pull(sourceID string) *integrationv1.TestIocSourceResponse {
	s.t.Helper()
	out, err := s.sources.TestIocSource(s.t.Context(), &integrationv1.TestIocSourceRequest{
		Actor: actor(auth.RoleAdministrator), SourceId: sourceID,
	})
	require.NoError(s.t, err)
	return out
}

// toggle bật hay tắt nguồn ở version.
func (s *iocLab) toggle(sourceID string, version uint64, enabled bool) (uint64, error) {
	out, err := s.sources.SetIocSourceEnabled(s.t.Context(), &integrationv1.SetIocSourceEnabledRequest{
		Actor: actor(auth.RoleAdministrator), SourceId: sourceID, Version: version, Enabled: enabled,
	})
	return out.GetVersion(), err
}

// status đọc tình trạng nguồn duy nhất như một tài khoản chỉ đọc.
func (s *iocLab) status() *integrationv1.IocSourceStatus {
	s.t.Helper()
	out, err := s.pages.GetOverview(s.t.Context(), &integrationv1.GetOverviewRequest{Actor: actor(auth.RoleReadOnly)})
	require.NoError(s.t, err)
	require.Len(s.t, out.GetIocSources(), 1)
	return out.GetIocSources()[0]
}

// skippedByCode đổi danh sách số bỏ qua thành bảng mã → số.
func skippedByCode(list []*integrationv1.IocSkipped) map[string]uint32 {
	out := map[string]uint32{}
	for _, item := range list {
		out[item.GetCode()] = item.GetCount()
	}
	return out
}

// refusedWith đòi lỗi gRPC đúng code và reason.
func refusedWith(t *testing.T, err error, code codes.Code, reason string) {
	t.Helper()
	require.Equal(t, code, status.Code(err), "%v", err)
	require.Equal(t, reason, rpcerr.Reason(err))
}

// TestIOCSourceTestPullCountsWhatWouldBeAccepted: Basic, Bearer và không đăng nhập, qua CA riêng;
// kéo thử cho số nhận và số bỏ theo lý do qua nhiều trang, không bật gì.
func TestIOCSourceTestPullCountsWhatWouldBeAccepted(t *testing.T) {
	t.Parallel()
	for name, login := range map[string]struct {
		scenario func(*taxiisim.Scenario)
		request  func(*integrationv1.SaveIocSourceRequest)
		header   string
	}{
		"không đăng nhập": {func(*taxiisim.Scenario) {}, func(*integrationv1.SaveIocSourceRequest) {}, ""},
		"basic": {
			func(s *taxiisim.Scenario) { s.Username, s.Password = "edr", "mat-khau-rat-kin" },
			func(r *integrationv1.SaveIocSourceRequest) { basic(r, "edr", "mat-khau-rat-kin") },
			"Basic ",
		},
		"bearer": {
			func(s *taxiisim.Scenario) { s.Token = "token-rat-kin" },
			func(r *integrationv1.SaveIocSourceRequest) { bearer(r, "token-rat-kin") },
			"Bearer token-rat-kin",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			scenario := taxiisim.Sample(time.Now()) // 7 chỉ dấu, 3 mỗi trang.
			login.scenario(&scenario)
			s := newIOCLab(t, scenario)
			req := s.request()
			login.request(req)
			saved := s.save(req).GetSource()
			require.Equal(t, req.GetSettings().GetAuthKind() != integrationv1.IocAuthKind_IOC_AUTH_KIND_NONE, saved.GetHasSecret())
			require.True(t, saved.GetSecretReadable())
			require.Equal(t, integrationv1.IocSourceState_IOC_SOURCE_STATE_DECLARED, s.status().GetState())

			out := s.pull(saved.GetSourceId())
			require.Empty(t, out.GetErrorCode())
			require.EqualValues(t, 7, out.GetIndicators())
			require.EqualValues(t, 5, out.GetAccepted())
			require.Equal(t, map[string]uint32{"IP_INTERNAL": 1, "VALUE_TYPE_UNSUPPORTED": 1}, skippedByCode(out.GetSkipped()))
			require.False(t, out.GetPartial())
			require.Len(t, out.GetExamples(), 2)
			require.Equal(t, "indicator--00000000-0000-4000-8000-000000000006", out.GetExamples()[0].GetObjectId())

			requests := s.sim.Requests()
			require.Len(t, requests, 4) // Collection và ba trang.
			for _, request := range requests {
				require.True(t, strings.HasPrefix(request.Authorization, login.header), request.Authorization)
			}
			// Cửa sổ là số ngày hiệu lực cộng một giờ.
			added, err := time.Parse(time.RFC3339Nano, requests[1].Query.Get("added_after"))
			require.NoError(t, err)
			require.WithinDuration(t, time.Now().Add(-90*24*time.Hour-time.Hour), added, time.Minute)

			// Kéo thử không đưa IoC nào vào đâu: nguồn mới chỉ "đã kéo thử".
			now := s.status()
			require.Equal(t, integrationv1.IocSourceState_IOC_SOURCE_STATE_TESTED, now.GetState())
			require.Zero(t, now.GetAccepted())
		})
	}
}

// TestIOCSourceExpiredValuesAreNotAccepted: giá trị chỉ còn ở chỉ dấu đã hết hạn đếm dưới EXPIRED.
func TestIOCSourceExpiredValuesAreNotAccepted(t *testing.T) {
	t.Parallel()
	old, now := time.Now().Add(-48*time.Hour), time.Now()
	s := newIOCLab(t, taxiisim.Scenario{Objects: []json.RawMessage{
		taxiisim.Indicator(1, "[ipv4-addr:value = '203.0.113.7']", old),
		taxiisim.Indicator(2, "[ipv4-addr:value = '203.0.113.8']", old),
		taxiisim.Indicator(3, "[ipv4-addr:value = '203.0.113.8']", now), // Bản còn hạn của cùng giá trị.
		json.RawMessage(`7`), // Phần tử hỏng.
	}})
	req := s.request()
	req.Settings.ValidityDays = 1
	out := s.pull(s.save(req).GetSource().GetSourceId())
	require.Empty(t, out.GetErrorCode())
	require.EqualValues(t, 1, out.GetAccepted())
	require.EqualValues(t, 4, out.GetIndicators())
	require.Equal(t, map[string]uint32{"BAD_OBJECT": 1, "EXPIRED": 1}, skippedByCode(out.GetSkipped()))
}

// TestIOCSourceMustBeTestedBeforeEnabled: chưa kéo thử được thì không bật; đổi URL thì tắt và phải
// kéo thử lại.
func TestIOCSourceMustBeTestedBeforeEnabled(t *testing.T) {
	t.Parallel()
	scenario := taxiisim.Sample(time.Now())
	scenario.Username, scenario.Password = "edr", "dung"
	s := newIOCLab(t, scenario)
	saved := s.save(basic(s.request(), "edr", "sai")).GetSource()
	id := saved.GetSourceId()

	_, err := s.toggle(id, saved.GetVersion(), true)
	refusedWith(t, err, codes.FailedPrecondition, contract.ReasonIocSourceNotTested)
	require.Equal(t, contract.CodeTAXIIAuthFailed, s.pull(id).GetErrorCode())
	_, err = s.toggle(id, saved.GetVersion(), true)
	refusedWith(t, err, codes.FailedPrecondition, contract.ReasonIocSourceNotTested)
	require.Equal(t, integrationv1.IocSourceState_IOC_SOURCE_STATE_DECLARED, s.status().GetState())

	fixed := basic(s.edit(saved), "edr", "dung")
	saved = s.save(fixed).GetSource()
	require.Empty(t, s.pull(id).GetErrorCode())
	version, err := s.toggle(id, saved.GetVersion(), true)
	require.NoError(t, err)
	require.Greater(t, version, saved.GetVersion())
	require.Equal(t, integrationv1.IocSourceState_IOC_SOURCE_STATE_ENABLED, s.status().GetState())
	// Bấm lại khi đã bật: không đổi gì.
	again, err := s.toggle(id, version, true)
	require.NoError(t, err)
	require.Equal(t, version, again)

	version, err = s.toggle(id, version, false)
	require.NoError(t, err)
	require.Equal(t, integrationv1.IocSourceState_IOC_SOURCE_STATE_DISABLED, s.status().GetState())
	version, err = s.toggle(id, version, true) // Đã kéo thử URL này nên bật lại được ngay.
	require.NoError(t, err)

	moved := s.edit(&integrationv1.IocSourceConfig{SourceId: id, Version: version, Settings: saved.GetSettings()})
	moved.Settings.Url = strings.Replace(s.url, "91a7b528", "00000000", 1)
	out := s.save(moved)
	require.True(t, out.GetDisabledByChange())
	require.Equal(t, integrationv1.IocSourceState_IOC_SOURCE_STATE_DECLARED, s.status().GetState())
	_, err = s.toggle(id, out.GetSource().GetVersion(), true)
	refusedWith(t, err, codes.FailedPrecondition, contract.ReasonIocSourceNotTested)
}

// TestIOCSourceSaysWhyTheTestPullFailed: mỗi kiểu hỏng của server ra đúng mã, nguồn vẫn chưa kéo
// thử.
func TestIOCSourceSaysWhyTheTestPullFailed(t *testing.T) {
	t.Parallel()
	huge := json.RawMessage(`{"type":"indicator","pad":"` + strings.Repeat("a", 11<<20) + `"}`)
	for name, tt := range map[string]struct {
		scenario taxiisim.Scenario
		url      func(string) string
		want     string
	}{
		"sai mật khẩu":         {taxiisim.Scenario{Username: "a", Password: "b"}, nil, contract.CodeTAXIIAuthFailed},
		"không được đọc":       {taxiisim.Scenario{Status: http.StatusForbidden}, nil, contract.CodeTAXIIForbidden},
		"can_read false":       {taxiisim.Scenario{Unreadable: true}, nil, contract.CodeTAXIIForbidden},
		"không có collection":  {taxiisim.Scenario{}, func(u string) string { return u + "khac/" }, contract.CodeTAXIICollectionNotFound},
		"không phải TAXII 2.1": {taxiisim.Scenario{ContentType: "text/html"}, nil, contract.CodeTAXIINotSupported},
		"server lỗi":           {taxiisim.Scenario{Status: http.StatusInternalServerError}, nil, contract.CodeTAXIIServerError},
		"quá tải":              {taxiisim.Scenario{Status: http.StatusTooManyRequests}, nil, contract.CodeTAXIIRateLimited},
		"trang quá lớn":        {taxiisim.Scenario{Objects: []json.RawMessage{huge}}, nil, contract.CodeTAXIITooLarge},
		"server treo":          {taxiisim.Scenario{DelayMillis: 3000}, nil, contract.CodeTAXIITimeout},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newIOCLab(t, tt.scenario, func(o *integrationservice.ServerOptions) {
				if tt.scenario.DelayMillis > 0 { // Chỉ ca "server treo" rút hạn: ca khác cần đủ giờ khi máy bận.
					o.TestPullTimeout = time.Second
				}
			})
			req := s.request()
			if tt.url != nil {
				req.Settings.Url = tt.url(s.url)
			}
			saved := s.save(req).GetSource()
			out := s.pull(saved.GetSourceId())
			require.Equal(t, tt.want, out.GetErrorCode())
			require.Zero(t, out.GetAccepted())
			require.Equal(t, integrationv1.IocSourceState_IOC_SOURCE_STATE_DECLARED, s.status().GetState())
			last := s.audits(t)[len(s.audits(t))-1]
			require.Equal(t, contract.ActionIocSourceTest, last.Action)
			require.Equal(t, "failure", last.Outcome)
			require.Equal(t, strings.ToLower(tt.want), last.Reason)
		})
	}
}

// TestIOCSourceCertificateProblems: CA lạ, tên không khớp và chứng chỉ hết hạn cho mã TLS như SIEM.
func TestIOCSourceCertificateProblems(t *testing.T) {
	t.Parallel()
	s := newIOCLab(t, taxiisim.Sample(time.Now()))
	other := tlstest.NewCA(t, "CA khác")
	for name, tt := range map[string]struct {
		leaf tlstest.Leaf
		want string
	}{
		"CA lạ":          {other.Issue(t, "taxii", []string{"localhost"}), contract.CodeTLSUnknownCA},
		"tên không khớp": {s.ca.Issue(t, "taxii", []string{"khac.test"}), contract.CodeTLSHostnameMismatch},
		"hết hạn":        {s.ca.Issue(t, "taxii", []string{"localhost"}, tlstest.Expired()), contract.CodeTLSCertExpired},
	} {
		req := s.request()
		req.Settings.Name = name
		req.Settings.Url = serveTAXII(t, s.sim, tt.leaf) + taxiisim.CollectionPath
		require.Equal(t, tt.want, s.pull(s.save(req).GetSource().GetSourceId()).GetErrorCode(), name)
	}
}

// TestIOCSourceFollowsNoRedirect: phản hồi chuyển hướng là lỗi, và đích của nó không nhận yêu cầu
// nào (Đ41).
func TestIOCSourceFollowsNoRedirect(t *testing.T) {
	t.Parallel()
	var followed atomic.Int32
	s := newIOCLab(t, taxiisim.Scenario{})
	target := serveTAXII(t, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { followed.Add(1) }),
		s.ca.Issue(t, "noi-bo", []string{"localhost"}))
	s.sim.Set(taxiisim.Scenario{Status: http.StatusFound, Location: target + "/", Token: "t"})
	id := s.save(bearer(s.request(), "t")).GetSource().GetSourceId()
	require.Equal(t, contract.CodeTAXIIRedirect, s.pull(id).GetErrorCode())
	require.Zero(t, followed.Load())
}

// blockedAfter cho nối tới loopback tới khi block được bật: chính sách đổi sau khi nguồn đã lưu.
type blockedAfter struct{ block *atomic.Bool }

func (b blockedAfter) Check(netip.Addr) error {
	if b.block.Load() {
		return fmt.Errorf("địa chỉ bị chặn")
	}
	return nil
}

// TestIOCSourceBlockedAddress: đích trong dải bị chặn không lưu được; bị chặn sau đó thì kéo thử
// cho ADDRESS_BLOCKED và không kết nối nào được mở.
func TestIOCSourceBlockedAddress(t *testing.T) {
	t.Parallel()
	block := new(atomic.Bool)
	s := newIOCLab(t, taxiisim.Sample(time.Now()), func(o *integrationservice.ServerOptions) { o.Policy = blockedAfter{block} })
	saved := s.save(s.request()).GetSource()

	block.Store(true)
	require.Equal(t, contract.CodeAddressBlocked, s.pull(saved.GetSourceId()).GetErrorCode())
	require.Empty(t, s.sim.Requests())
	req := s.request()
	req.Settings.Name = "nguồn thứ hai"
	_, err := s.sources.SaveIocSource(t.Context(), req)
	require.Equal(t, map[string]string{"url": contract.FieldAddressBlocked}, refused(t, err))
}

// TestIOCSourceTestPullReadsOnlyTheFirstPages: nguồn nhiều trang hay phân trang vô tận chỉ bị đọc
// một số trang có hạn và được đánh dấu là đọc một phần.
func TestIOCSourceTestPullReadsOnlyTheFirstPages(t *testing.T) {
	t.Parallel()
	var objects []json.RawMessage
	for i := range 50 {
		objects = append(objects, taxiisim.Indicator(i+1, fmt.Sprintf("[ipv4-addr:value = '203.0.113.%d']", i+1), time.Now()))
	}
	s := newIOCLab(t, taxiisim.Scenario{Objects: objects, PageSize: 1})
	id := s.save(s.request()).GetSource().GetSourceId()
	out := s.pull(id)
	require.Empty(t, out.GetErrorCode())
	require.True(t, out.GetPartial())
	require.EqualValues(t, 10, out.GetAccepted())
	require.Len(t, s.sim.Requests(), 11) // Collection và mười trang.

	s.sim.Set(taxiisim.Scenario{Objects: objects[:2], Endless: true})
	out = s.pull(id)
	require.Empty(t, out.GetErrorCode())
	require.True(t, out.GetPartial())
	require.EqualValues(t, 2, out.GetAccepted())
	require.LessOrEqual(t, len(s.sim.Requests()), 6) // Dừng sau ba trang liền không có gì mới.
}

// TestIOCSourceTestPullRefusesWhatEveryRealPullWould: phần đọc được đã quá trần giá trị thì kéo thử không đạt, vì mọi
// lượt kéo thật đều hỏng ở đó. Cho đạt thì nguồn bật được rồi không bao giờ nạp được gì (06.22 mục 37.4, 39.7).
func TestIOCSourceTestPullRefusesWhatEveryRealPullWould(t *testing.T) {
	t.Parallel()
	at := time.Now() // Một giờ modified cho cả hai bản: cùng id và modified thì hai mẫu được gộp.
	// pattern dựng một mẫu 600 IP nối bằng OR, bắt đầu từ 11.<second>.0.1.
	pattern := func(second int) string {
		comparisons := make([]string, 600)
		for i := range comparisons {
			comparisons[i] = fmt.Sprintf("ipv4-addr:value = '11.%d.%d.%d'", second, i/250, i%250+1)
		}
		return "[" + strings.Join(comparisons, " OR ") + "]"
	}
	// Gộp lại là 1.200 giá trị, quá trần 1.000 của một đối tượng.
	s := newIOCLab(t, taxiisim.Scenario{Objects: []json.RawMessage{
		taxiisim.Indicator(1, pattern(0), at), taxiisim.Indicator(1, pattern(10), at),
	}})
	saved := s.save(s.request()).GetSource()

	out := s.pull(saved.GetSourceId())
	require.Equal(t, contract.CodeTAXIITooLarge, out.GetErrorCode())
	require.Zero(t, out.GetAccepted())
	_, err := s.toggle(saved.GetSourceId(), saved.GetVersion(), true)
	require.Error(t, err, "chưa kéo thử đạt thì chưa bật được")
}

// TestIOCSourceTestPullRefusesAnOversizedLaterPage: trang sau vượt trần byte của một trang cũng là lỗi mà mọi lượt kéo
// thật đều gặp, nên trang đầu đọc được không đủ cho kéo thử đạt.
func TestIOCSourceTestPullRefusesAnOversizedLaterPage(t *testing.T) {
	t.Parallel()
	s := newIOCLab(t, taxiisim.Scenario{PageSize: 1, Objects: []json.RawMessage{
		taxiisim.Indicator(1, "[ipv4-addr:value = '203.0.113.1']", time.Now()),
		taxiisim.Indicator(2, "[ipv4-addr:value = '203.0.113.2']", time.Now()),
	}})
	huge := func(w http.ResponseWriter, r *http.Request) bool {
		if r.URL.Query().Get("next") == "" {
			return false // Trang đầu do server giả trả.
		}
		w.Header().Set("Content-Type", "application/taxii+json;version=2.1")
		_, _ = w.Write(bytes.Repeat([]byte(" "), 11<<20)) // Quá trần 10 MiB một trang; client đóng kết nối giữa chừng.
		return true
	}
	s.fault.Store(&huge)
	id := s.save(s.request()).GetSource().GetSourceId()

	out := s.pull(id)
	require.Equal(t, contract.CodeTAXIITooLarge, out.GetErrorCode())
	require.Zero(t, out.GetAccepted())
}

// TestIOCSourceMovedNeedsTheSecretAgain: đổi máy chủ, cổng, CA, tài khoản hay cách đăng nhập mà
// không nhập lại bí mật thì bị từ chối (Đ42); đổi đường dẫn thì bí mật giữ nguyên.
func TestIOCSourceMovedNeedsTheSecretAgain(t *testing.T) {
	t.Parallel()
	s := newIOCLab(t, taxiisim.Scenario{})
	saved := s.save(basic(s.request(), "edr", "mat-khau")).GetSource()
	for name, move := range map[string]func(*integrationv1.SaveIocSourceRequest){
		"máy chủ":   func(r *integrationv1.SaveIocSourceRequest) { r.Settings.Url = "https://khac.test/c/" },
		"cổng":      func(r *integrationv1.SaveIocSourceRequest) { r.Settings.Url = "https://localhost:1/c/" },
		"tài khoản": func(r *integrationv1.SaveIocSourceRequest) { r.Settings.Username = "khac" },
		"cách đăng nhập": func(r *integrationv1.SaveIocSourceRequest) {
			r.Settings.AuthKind, r.Settings.Username = integrationv1.IocAuthKind_IOC_AUTH_KIND_BEARER, ""
		},
		"CA": func(r *integrationv1.SaveIocSourceRequest) { r.CaPem = new(string) },
	} {
		req := s.edit(proto.CloneOf(saved))
		move(req)
		_, err := s.sources.SaveIocSource(t.Context(), req)
		require.Equal(t, map[string]string{"secret": contract.CodeSecretRequired}, refused(t, err), name)
	}
	path := s.edit(proto.CloneOf(saved))
	path.Settings.Url = s.url + "khac/"
	require.True(t, s.save(path).GetSource().GetSecretReadable())
}

// TestIOCSourceSecretNeverLeaves: mật khẩu không nằm trong log, database, kiểm toán hay phản hồi;
// mất tệp khoá thì nguồn đòi nhập lại.
func TestIOCSourceSecretNeverLeaves(t *testing.T) {
	t.Parallel()
	const secret = "mat-khau-khong-duoc-lo-ra"
	s := newIOCLab(t, taxiisim.Scenario{Username: "edr", Password: "khac"})
	saved := s.save(basic(s.request(), "edr", secret))
	rejected := s.pull(saved.GetSource().GetSourceId())
	require.Equal(t, contract.CodeTAXIIAuthFailed, rejected.GetErrorCode())
	invalid := basic(s.request(), "edr", secret)
	invalid.Settings.Name = ""
	_, saveErr := s.sources.SaveIocSource(t.Context(), invalid)
	require.Error(t, saveErr)
	listed, err := s.sources.ListIocSources(t.Context(), &integrationv1.ListIocSourcesRequest{Actor: actor(auth.RoleAdministrator)})
	require.NoError(t, err)

	require.NoError(t, os.Remove(filepath.Join(s.keyDir, "v1")))
	unreadable := s.pull(saved.GetSource().GetSourceId())
	require.Equal(t, contract.CodeSecretRequired, unreadable.GetErrorCode())
	require.Equal(t, contract.CodeSecretRequired, s.status().GetLastErrorCode())

	for name, where := range map[string]string{
		"log": s.logs.String(), "database": s.dump(t), "lỗi": saveErr.Error(),
		"phản hồi": saved.String() + rejected.String() + listed.String() + unreadable.String() + s.status().String(),
	} {
		require.NotContains(t, where, secret, name)
		// Dạng nằm trong header Authorization cũng là bí mật: base64 đọc ngược được ngay.
		require.NotContains(t, where, base64.StdEncoding.EncodeToString([]byte("edr:"+secret)), name)
	}
	// Nhật ký kiểm toán không mang URL đầy đủ.
	for _, row := range s.audits(t) {
		data, err := json.Marshal(row.Details)
		require.NoError(t, err)
		require.NotContains(t, string(data), "/api/collections/")
	}

	require.NoError(t, secretbox.Init(s.keyDir, "v1"))
	again := basic(s.edit(saved.GetSource()), "edr", "khac")
	require.True(t, s.save(again).GetSource().GetSecretReadable())
	require.Empty(t, s.pull(saved.GetSource().GetSourceId()).GetErrorCode())
}

// TestIOCSourceOnlyAdministratorAndAudited: vai trò khác không khai, xem cấu hình, thử hay bật được;
// mỗi việc của Administrator có một bản ghi kiểm toán.
func TestIOCSourceOnlyAdministratorAndAudited(t *testing.T) {
	t.Parallel()
	s := newIOCLab(t, taxiisim.Sample(time.Now()))
	for _, role := range []string{auth.RoleReadOnly, auth.RoleSOCAnalyst} {
		who := actor(role)
		req := s.request()
		req.Actor = who
		_, saveErr := s.sources.SaveIocSource(t.Context(), req)
		_, listErr := s.sources.ListIocSources(t.Context(), &integrationv1.ListIocSourcesRequest{Actor: who})
		_, testErr := s.sources.TestIocSource(t.Context(), &integrationv1.TestIocSourceRequest{Actor: who})
		_, toggleErr := s.sources.SetIocSourceEnabled(t.Context(), &integrationv1.SetIocSourceEnabledRequest{Actor: who})
		for _, err := range []error{saveErr, listErr, testErr, toggleErr} {
			require.Equal(t, codes.PermissionDenied, status.Code(err), role)
		}
	}
	require.Empty(t, s.audits(t))

	saved := s.save(s.request()).GetSource()
	s.pull(saved.GetSourceId())
	version, err := s.toggle(saved.GetSourceId(), saved.GetVersion(), true)
	require.NoError(t, err)
	version, err = s.toggle(saved.GetSourceId(), version, false)
	require.NoError(t, err)
	edit := s.edit(&integrationv1.IocSourceConfig{SourceId: saved.GetSourceId(), Version: version, Settings: saved.GetSettings()})
	edit.Settings.IntervalSeconds = 7200
	s.save(edit)

	rows := s.audits(t)
	var actions []string
	for _, row := range rows {
		actions = append(actions, row.Action)
		require.Equal(t, "success", row.Outcome, row.Action)
		require.Equal(t, "localhost", row.Details["host"], row.Action)
	}
	require.Equal(t, []string{
		contract.ActionIocSourceCreate, contract.ActionIocSourceTest, contract.ActionIocSourceEnable,
		contract.ActionIocSourceDisable, contract.ActionIocSourceUpdate,
	}, actions)
	require.Equal(t, []any{"interval_seconds"}, rows[4].Details["changed"])
}

// TestIOCSourceLimitsAndConflicts: trần 20 nguồn, tên trùng, version cũ và ID lạ.
func TestIOCSourceLimitsAndConflicts(t *testing.T) {
	t.Parallel()
	s := newIOCLab(t, taxiisim.Scenario{})
	first := s.save(s.request()).GetSource()
	_, err := s.sources.SaveIocSource(t.Context(), s.request())
	refusedWith(t, err, codes.AlreadyExists, contract.ReasonIocSourceNameTaken)

	stale := s.edit(proto.CloneOf(first))
	stale.Version = first.GetVersion() + 1
	_, err = s.sources.SaveIocSource(t.Context(), stale)
	refusedWith(t, err, codes.Aborted, contract.ReasonVersionConflict)

	_, err = s.sources.TestIocSource(t.Context(), &integrationv1.TestIocSourceRequest{
		Actor: actor(auth.RoleAdministrator), SourceId: "khong-phai-uuid",
	})
	refusedWith(t, err, codes.NotFound, contract.ReasonIocSourceNotFound)

	for i := 1; i < contract.MaxIocSources; i++ {
		req := s.request()
		req.Settings.Name = fmt.Sprintf("nguồn %02d", i)
		s.save(req)
	}
	req := s.request()
	req.Settings.Name = "nguồn thứ 21"
	_, err = s.sources.SaveIocSource(t.Context(), req)
	refusedWith(t, err, codes.FailedPrecondition, contract.ReasonIocSourceLimit)
}

// TestIOCSourceRunsOnePullPerSource: trong lúc một lần kéo thử đang chạy, lần thứ hai của cùng
// nguồn bị từ chối; xong rồi thì thử lại được.
func TestIOCSourceRunsOnePullPerSource(t *testing.T) {
	t.Parallel()
	release := make(chan struct{})
	var once atomic.Bool
	s := newIOCLab(t, taxiisim.Scenario{})
	slow := serveTAXII(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if once.CompareAndSwap(false, true) {
			select {
			case <-release:
			case <-r.Context().Done():
			}
		}
		s.sim.ServeHTTP(w, r)
	}), s.ca.Issue(t, "taxii", []string{"localhost"}))
	req := s.request()
	req.Settings.Url = slow + taxiisim.CollectionPath
	id := s.save(req).GetSource().GetSourceId()

	done := make(chan error, 1)
	go func() {
		_, err := s.sources.TestIocSource(context.Background(), &integrationv1.TestIocSourceRequest{
			Actor: actor(auth.RoleAdministrator), SourceId: id,
		})
		done <- err
	}()
	require.Eventually(t, once.Load, 5*time.Second, 10*time.Millisecond)
	_, err := s.sources.TestIocSource(t.Context(), &integrationv1.TestIocSourceRequest{
		Actor: actor(auth.RoleAdministrator), SourceId: id,
	})
	refusedWith(t, err, codes.Aborted, contract.ReasonIocSourceBusy)
	close(release)
	require.NoError(t, <-done)
	require.Empty(t, s.pull(id).GetErrorCode())
}
