package integrationservice

import (
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	integrationv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/integrationservice/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/integrationservicecontract"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/outbound/tlstest"
)

func TestNormalizeCollectionURL(t *testing.T) {
	for input, want := range map[string]string{
		"https://taxii.example/api/collections/9c1e/": "https://taxii.example/api/collections/9c1e/",
		"https://taxii.example/api/collections/9c1e":  "https://taxii.example/api/collections/9c1e/", // Thiếu "/" cuối thì thêm.
		"HTTPS://TAXII.Example:443/c/":                "https://taxii.example/c/",                    // Cổng mặc định bỏ, tên viết thường.
		"https://taxii.example:8443/C%2F1/":           "https://taxii.example:8443/C%2F1/",           // Đường dẫn giữ nguyên chữ hoa.
		"https://10.0.0.5:6100":                       "https://10.0.0.5:6100/",
		"https://[2001:DB8::1]:8443/c":                "https://[2001:db8::1]:8443/c/",
		"https://[2001:db8::1]/":                      "https://[2001:db8::1]/",
	} {
		got, code := normalizeCollectionURL(input)
		require.Empty(t, code, input)
		require.Equal(t, want, got, input)
	}
	for input, want := range map[string]string{
		"":                                            contract.FieldRequired,
		"http://taxii.example/c/":                     contract.FieldInvalid, // Bắt buộc TLS (Q28).
		"taxii.example/c/":                            contract.FieldInvalid,
		"https:///c/":                                 contract.FieldRequired, // Không có tên máy.
		"https://user:pass@taxii.example/c/":          contract.FieldInvalid,
		"https://taxii.example/c/?limit=1":            contract.FieldInvalid,
		"https://taxii.example/c/?":                   contract.FieldInvalid,
		"https://taxii.example/c/#":                   contract.FieldInvalid,
		"https://taxii.example/c d/":                  contract.FieldInvalid,
		"https://taxii.example/c\n/":                  contract.FieldInvalid,
		"https://taxii.example:0/c/":                  contract.FieldInvalid,
		"https://taxii.example:70000/c/":              contract.FieldInvalid,
		"https://[fe80::1%25eth0]/c/":                 contract.FieldInvalid,
		"https://1.2.3/c/":                            contract.FieldInvalid,
		"https://a/" + strings.Repeat("x", 2040) + "": contract.FieldInvalid,
	} {
		_, code := normalizeCollectionURL(input)
		require.Equal(t, want, code, "%.60q", input)
	}
}

// saveRequest là một lời khai hợp lệ với đăng nhập Bearer; test sửa vài trường rồi parse.
func saveRequest() *integrationv1.SaveIocSourceRequest {
	secret := "token-1"
	return &integrationv1.SaveIocSourceRequest{
		Settings: &integrationv1.IocSourceSettings{
			Name: "  CERT-A ", Url: "https://taxii.example/c", AuthKind: integrationv1.IocAuthKind_IOC_AUTH_KIND_BEARER,
			IntervalSeconds: 3600, ValidityDays: 90, SeveritySha256: 4, SeveritySha1: 4, SeverityMd5: 4, SeverityIp: 3,
			MaxIocs: 20000,
		},
		Secret: &secret,
	}
}

func TestParseIocDraft(t *testing.T) {
	draft, violations := parseIocDraft(saveRequest())
	require.Empty(t, violations)
	require.Equal(t, "CERT-A", draft.settings.Name) // Như tên danh sách IoC ở Detection engine.
	require.Equal(t, "https://taxii.example/c/", draft.settings.URL)
	require.Equal(t, contract.IocAuthBearer, draft.settings.AuthKind)
	require.Equal(t, []byte("token-1"), draft.secret)
	require.Nil(t, draft.ca)

	ca := string(tlstest.NewCA(t, "CA nguồn").PEM)
	for name, tc := range map[string]struct {
		edit  func(*integrationv1.SaveIocSourceRequest)
		field string
		code  string
	}{
		"thiếu tên":            {func(r *integrationv1.SaveIocSourceRequest) { r.Settings.Name = "   " }, "name", contract.FieldRequired},
		"tên dài":              {func(r *integrationv1.SaveIocSourceRequest) { r.Settings.Name = strings.Repeat("ă", 101) }, "name", contract.FieldTooLarge},
		"tên có xuống dòng":    {func(r *integrationv1.SaveIocSourceRequest) { r.Settings.Name = "a\nb" }, "name", contract.FieldInvalid},
		"url http":             {func(r *integrationv1.SaveIocSourceRequest) { r.Settings.Url = "http://x.example/" }, "url", contract.FieldInvalid},
		"thiếu kiểu đăng nhập": {func(r *integrationv1.SaveIocSourceRequest) { r.Settings.AuthKind = 0 }, "auth_kind", contract.FieldRequired},
		"basic thiếu tên": {func(r *integrationv1.SaveIocSourceRequest) {
			r.Settings.AuthKind = integrationv1.IocAuthKind_IOC_AUTH_KIND_BASIC
		}, "username", contract.FieldRequired},
		"tên basic có hai chấm": {func(r *integrationv1.SaveIocSourceRequest) {
			r.Settings.AuthKind, r.Settings.Username = integrationv1.IocAuthKind_IOC_AUTH_KIND_BASIC, "a:b"
		}, "username", contract.FieldInvalid},
		"bearer kèm tên": {func(r *integrationv1.SaveIocSourceRequest) { r.Settings.Username = "a" }, "username", contract.FieldInvalid},
		"không đăng nhập mà gửi bí mật": {func(r *integrationv1.SaveIocSourceRequest) {
			r.Settings.AuthKind = integrationv1.IocAuthKind_IOC_AUTH_KIND_NONE
		}, "secret", contract.FieldInvalid},
		"bí mật rỗng":       {func(r *integrationv1.SaveIocSourceRequest) { r.Secret = new(string) }, "secret", contract.FieldRequired},
		"token có dấu cách": {func(r *integrationv1.SaveIocSourceRequest) { s := "a b"; r.Secret = &s }, "secret", contract.FieldInvalid},
		"bí mật quá dài": {func(r *integrationv1.SaveIocSourceRequest) {
			s := strings.Repeat("a", contract.MaxIocSourceSecret+1)
			r.Secret = &s
		}, "secret", contract.FieldTooLarge},
		"CA không phải chứng chỉ": {func(r *integrationv1.SaveIocSourceRequest) { s := "abc"; r.CaPem = &s }, "ca_pem", contract.FieldNotCertificate},
		"chu kỳ ngắn":             {func(r *integrationv1.SaveIocSourceRequest) { r.Settings.IntervalSeconds = 899 }, "interval_seconds", contract.FieldOutOfRange},
		"chu kỳ dài":              {func(r *integrationv1.SaveIocSourceRequest) { r.Settings.IntervalSeconds = 86401 }, "interval_seconds", contract.FieldOutOfRange},
		"hạn 0 ngày":              {func(r *integrationv1.SaveIocSourceRequest) { r.Settings.ValidityDays = 0 }, "validity_days", contract.FieldOutOfRange},
		"mức sha256":              {func(r *integrationv1.SaveIocSourceRequest) { r.Settings.SeveritySha256 = 1 }, "severity_sha256", contract.FieldOutOfRange},
		"mức sha1":                {func(r *integrationv1.SaveIocSourceRequest) { r.Settings.SeveritySha1 = 6 }, "severity_sha1", contract.FieldOutOfRange},
		"mức md5":                 {func(r *integrationv1.SaveIocSourceRequest) { r.Settings.SeverityMd5 = 0 }, "severity_md5", contract.FieldOutOfRange},
		"mức ip":                  {func(r *integrationv1.SaveIocSourceRequest) { r.Settings.SeverityIp = 9 }, "severity_ip", contract.FieldOutOfRange},
		"trần 40001":              {func(r *integrationv1.SaveIocSourceRequest) { r.Settings.MaxIocs = 40001 }, "max_iocs", contract.FieldOutOfRange},
	} {
		t.Run(name, func(t *testing.T) {
			req := saveRequest()
			tc.edit(req)
			_, violations := parseIocDraft(req)
			require.Equal(t, tc.code, violations[tc.field], "%v", violations)
		})
	}
	req := saveRequest()
	req.CaPem = &ca
	draft, violations = parseIocDraft(req)
	require.Empty(t, violations)
	require.Contains(t, *draft.ca, "BEGIN CERTIFICATE")
}

// sealed ghi lại thứ đã mã hoá để test xem bí mật có bị mã hoá lại và gắn vào đích nào.
func sealed(next iocSource, plain []byte) ([]byte, string) {
	return append([]byte(string(iocSecretAAD(next))+"|"), plain...), "v1"
}

// TestIocDraftApply: đổi URL thì tắt và phải kéo thử lại; đổi đích hay cách đăng nhập thì
// phải nhập lại bí mật; đổi thứ khác thì giữ (Đ42).
func TestIocDraftApply(t *testing.T) {
	apply := func(t *testing.T, current *iocSource, edit func(*integrationv1.SaveIocSourceRequest)) (iocSource, []string, error) {
		t.Helper()
		req := saveRequest()
		edit(req)
		draft, violations := parseIocDraft(req)
		require.Empty(t, violations)
		draft.id = uuid.MustParse("11111111-1111-4111-8111-111111111111")
		return draft.apply(current, sealed)
	}
	keep := func(r *integrationv1.SaveIocSourceRequest) { r.Secret = nil }
	first, changed, err := apply(t, nil, func(*integrationv1.SaveIocSourceRequest) {})
	require.NoError(t, err)
	require.Equal(t, 1, first.ContentVersion)
	require.False(t, first.Enabled)
	require.Contains(t, changed, "secret")
	require.Equal(t, "edr:integration:ioc-source:11111111-1111-4111-8111-111111111111:bearer:taxii.example:443:"+
		"e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855:|token-1", string(first.Sealed)) // SHA-256 của CA rỗng.

	enabled := first
	enabled.Enabled, enabled.TestedVersion.Int64, enabled.TestedVersion.Valid = true, 1, true

	next, changed, err := apply(t, &enabled, func(r *integrationv1.SaveIocSourceRequest) { keep(r); r.Settings.MaxIocs = 100 })
	require.NoError(t, err)
	require.Equal(t, []string{"max_iocs"}, changed)
	require.True(t, next.Enabled)
	require.Equal(t, 1, next.ContentVersion)
	require.Equal(t, enabled.Sealed, next.Sealed)

	next, _, err = apply(t, &enabled, func(r *integrationv1.SaveIocSourceRequest) { s := "token-2"; r.Secret = &s })
	require.NoError(t, err)
	require.True(t, next.Enabled) // Đổi token không đòi kéo thử lại.
	require.Contains(t, string(next.Sealed), "token-2")

	next, _, err = apply(t, &enabled, func(r *integrationv1.SaveIocSourceRequest) { keep(r); r.Settings.Url = "https://taxii.example/khac/" })
	require.NoError(t, err) // Cùng máy chủ: giữ bí mật, nhưng nguồn tắt.
	require.False(t, next.Enabled)
	require.Equal(t, 2, next.ContentVersion)
	require.Equal(t, int64(1), next.TestedVersion.Int64)

	ca := string(tlstest.NewCA(t, "CA khác").PEM)
	for name, edit := range map[string]func(*integrationv1.SaveIocSourceRequest){
		"máy chủ": func(r *integrationv1.SaveIocSourceRequest) { r.Settings.Url = "https://ke-xau.example/c/" },
		"cổng":    func(r *integrationv1.SaveIocSourceRequest) { r.Settings.Url = "https://taxii.example:8443/c/" },
		"CA":      func(r *integrationv1.SaveIocSourceRequest) { r.CaPem = &ca },
		"kiểu": func(r *integrationv1.SaveIocSourceRequest) {
			r.Settings.AuthKind, r.Settings.Username = integrationv1.IocAuthKind_IOC_AUTH_KIND_BASIC, "a"
		},
	} {
		t.Run("đổi "+name+" mà giữ bí mật", func(t *testing.T) {
			_, _, err := apply(t, &enabled, func(r *integrationv1.SaveIocSourceRequest) { keep(r); edit(r) })
			require.ErrorIs(t, err, errSecretRequired)
		})
	}

	none := func(r *integrationv1.SaveIocSourceRequest) {
		keep(r)
		r.Settings.AuthKind = integrationv1.IocAuthKind_IOC_AUTH_KIND_NONE
		r.Settings.Url = "https://ke-xau.example/c/"
	}
	next, _, err = apply(t, &enabled, none)
	require.NoError(t, err) // Bỏ đăng nhập thì không còn bí mật nào để đi theo.
	require.Nil(t, next.Sealed)
	require.Empty(t, next.KeyVersion)

	_, _, err = apply(t, &next, func(r *integrationv1.SaveIocSourceRequest) { keep(r); r.Settings.Url = "https://ke-xau.example/c/" })
	require.ErrorIs(t, err, errSecretRequired) // Từ không đăng nhập sang Bearer thì phải nhập.
	_, _, err = apply(t, nil, keep)
	require.ErrorIs(t, err, errSecretRequired) // Khai mới mà không có bí mật.
}
