package detectionengine

import (
	"bytes"
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	dev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/detectionenginecontract"
)

// TestFileReaderAnswersBeforeTheCallerGivesUp: lượt chờ quá lâu nhận UNAVAILABLE khi vẫn còn thời gian trả lời, không thì
// người dùng chỉ thấy "hết hạn" và không biết server đang bận.
func TestFileReaderAnswersBeforeTheCallerGivesUp(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		reader := newFileReader()
		release, err := reader.take(t.Context())
		require.NoError(t, err)

		ctx, cancel := context.WithTimeout(t.Context(), contract.PreviewRulePackageTimeout)
		defer cancel()
		started := time.Now()
		_, err = reader.take(ctx)
		require.Equal(t, codes.Unavailable, status.Code(err))
		require.Equal(t, contract.PreviewRulePackageTimeout-readerReserve, time.Since(started))
		require.NoError(t, ctx.Err(), "vẫn còn hạn để trả lời")

		// Người dùng đóng trang thì thôi chờ ngay.
		gone, leave := context.WithCancel(t.Context())
		leave()
		_, err = reader.take(gone)
		require.Equal(t, codes.Canceled, status.Code(err))

		// Lượt trước xong thì lượt đang chờ được vào.
		waiting := make(chan error, 1)
		go func() {
			next, err := reader.take(t.Context())
			if err == nil {
				next()
			}
			waiting <- err
		}()
		synctest.Wait()
		require.Empty(t, waiting, "chưa ai nhả chỗ")
		release()
		require.NoError(t, <-waiting)
	})
}

// TestUserTurnsLimitOnePerUser: một người chỉ có một lượt; người khác, và chính người đó sau khi xong, vẫn được.
func TestUserTurnsLimitOnePerUser(t *testing.T) {
	t.Parallel()
	var turns userTurns
	done, ok := turns.start("an")
	require.True(t, ok)
	_, ok = turns.start("an")
	require.False(t, ok)
	other, ok := turns.start("binh")
	require.True(t, ok)
	other()
	done()
	require.Empty(t, turns.busy)
	_, ok = turns.start("an")
	require.True(t, ok)
}

// TestDeliveryRejectsMalformedRequests: mọi trường sai khuôn ở 06.16 mục 20 nhận INVALID_ARGUMENT trước khi đụng tới
// database hay chỗ đọc tệp. server trong test không có sổ khớp, nên lọt qua phép kiểm là panic.
func TestDeliveryRejectsMalformedRequests(t *testing.T) {
	t.Parallel()
	valid := func() *dev1.RulePackageRef {
		return &dev1.RulePackageRef{
			PackageId: uuid.NewString(), Name: "windows-co-ban", Version: "3.0.0", // Một gói đúng khuôn.
			ManifestSha256: bytes.Repeat([]byte{1}, 32), KeyIds: []string{"0123456789abcdef"},
		}
	}
	s := &server{}
	for name, spoil := range map[string]func(*dev1.RulePackageRef){
		"mã lần nhập không phải UUID": func(r *dev1.RulePackageRef) { r.PackageId = "x" },
		"mã lần nhập toàn số 0":       func(r *dev1.RulePackageRef) { r.PackageId = uuid.Nil.String() },
		"tên có chữ hoa":              func(r *dev1.RulePackageRef) { r.Name = "Windows" },
		"phiên bản hai số":            func(r *dev1.RulePackageRef) { r.Version = "3.0" },
		"phiên bản có số 0 thừa":      func(r *dev1.RulePackageRef) { r.Version = "3.00.0" },
		"mã nội dung 31 byte":         func(r *dev1.RulePackageRef) { r.ManifestSha256 = r.GetManifestSha256()[:31] },
		"không có mã khoá":            func(r *dev1.RulePackageRef) { r.KeyIds = nil },
		"năm mã khoá":                 func(r *dev1.RulePackageRef) { r.KeyIds = []string{"0123456789abcdef", "1", "2", "3", "4"} },
		"mã khoá viết hoa":            func(r *dev1.RulePackageRef) { r.KeyIds = []string{"0123456789ABCDEF"} },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ref := valid()
			spoil(ref)
			_, err := s.SyncRulePackages(t.Context(), &dev1.SyncRulePackagesRequest{Packages: []*dev1.RulePackageRef{valid(), ref}})
			require.Equal(t, codes.InvalidArgument, status.Code(err))
			_, err = s.PutRulePackage(t.Context(), &dev1.PutRulePackageRequest{Package: ref, Title: "Windows", ReleasedAt: timestamppb.Now(), RulesJson: []byte("{}")})
			require.Equal(t, codes.InvalidArgument, status.Code(err))
		})
	}

	sync := func(t *testing.T, keys []string, refs ...*dev1.RulePackageRef) {
		t.Helper()
		_, err := s.SyncRulePackages(t.Context(), &dev1.SyncRulePackagesRequest{Packages: refs, TrustedKeyIds: keys})
		require.Equal(t, codes.InvalidArgument, status.Code(err))
	}
	t.Run("khoá đang tin sai khuôn", func(t *testing.T) { sync(t, []string{"0123456789abcdef", ""}) })
	t.Run("trùng tên và phiên bản", func(t *testing.T) { sync(t, nil, valid(), valid()) })
	t.Run("trùng mã lần nhập", func(t *testing.T) {
		first, second := valid(), valid()
		second.PackageId, second.Version = first.GetPackageId(), "3.0.1"
		sync(t, nil, first, second)
	})
	t.Run("quá 200 gói", func(t *testing.T) { sync(t, nil, make([]*dev1.RulePackageRef, contract.MaxSyncPackages+1)...) })

	for name, req := range map[string]*dev1.PutRulePackageRequest{
		"thiếu gói":             {Title: "Windows", ReleasedAt: timestamppb.Now(), RulesJson: []byte("{}")},
		"thiếu tiêu đề":         {Package: valid(), ReleasedAt: timestamppb.Now(), RulesJson: []byte("{}")},
		"thiếu giờ phát hành":   {Package: valid(), Title: "Windows", RulesJson: []byte("{}")},
		"giờ phát hành vô lý":   {Package: valid(), Title: "Windows", ReleasedAt: &timestamppb.Timestamp{Nanos: -1}, RulesJson: []byte("{}")},
		"tệp rỗng":              {Package: valid(), Title: "Windows", ReleasedAt: timestamppb.Now()},
		"tệp quá 20 MiB 1 byte": {Package: valid(), Title: "Windows", ReleasedAt: timestamppb.Now(), RulesJson: make([]byte, contract.MaxRulesFile()+1)},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, err := s.PutRulePackage(t.Context(), req)
			require.Equal(t, codes.InvalidArgument, status.Code(err))
		})
	}
}
