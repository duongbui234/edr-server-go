package detectionengine

// Phần của ImportIocList không cần sổ: chọn cách đọc tệp và giữ mỗi lúc một tệp STIX. Phần
// ghi vào sổ kiểm ở test tích hợp, với PostgreSQL thật.

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	dev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/detectionenginecontract"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
)

// checkRequest dựng một lượt kiểm tệp của SOC Analyst. Lượt kiểm không ghi kiểm toán nên
// không cần sổ.
func checkRequest(format dev1.IocFileFormat, content []byte) *dev1.ImportIocListRequest {
	return &dev1.ImportIocListRequest{
		Actor:    &am.AdminActor{UserId: uuid.NewString(), Username: "soc", Role: auth.RoleSOCAnalyst, Ip: "203.0.113.1"},
		ListName: "Chiến dịch X", // Tên danh sách người nhập đặt.
		FileName: "x.json",       // Chỉ để ghi lại.
		DryRun:   true,           // Chỉ kiểm.
		Format:   format,         // Cách đọc content.
		Content:  content,        // Nguyên tệp.
	}
}

// Tệp STIX không dùng được trả phản hồi mang một lỗi của cả tệp, và nhả chỗ đọc cho lượt sau.
func TestImportIocListReportsStixFileErrors(t *testing.T) {
	s := &server{now: func() time.Time { return iocNow }}
	req := checkRequest(dev1.IocFileFormat_IOC_FILE_FORMAT_STIX, []byte("value\n203.0.113.9\n"))

	for range 2 { // Lượt hai qua được nghĩa là lượt một đã nhả chỗ.
		res, err := s.ImportIocList(t.Context(), req)

		require.NoError(t, err)
		require.False(t, res.GetCommitted())
		require.Nil(t, res.GetSummary())
		require.EqualValues(t, 1, res.GetErrorCount())
		require.Len(t, res.GetErrors(), 1)
		require.Equal(t, "STIX_NOT_JSON", res.GetErrors()[0].GetCode())
		require.Zero(t, res.GetErrors()[0].GetLine())
	}
}

// Mỗi bản Detection engine đọc một tệp STIX một lúc (Đ49). Tệp CSV không bị ảnh hưởng.
func TestImportIocListReadsOneStixFileAtATime(t *testing.T) {
	s := &server{now: func() time.Time { return iocNow }}
	s.stixReading.Store(true) // Một lượt khác đang đọc.

	_, err := s.ImportIocList(t.Context(), checkRequest(dev1.IocFileFormat_IOC_FILE_FORMAT_STIX, stixBundle()))

	require.Equal(t, codes.ResourceExhausted, status.Code(err))
	require.Len(t, status.Convert(err).Details(), 1)
	info, ok := status.Convert(err).Details()[0].(*errdetails.ErrorInfo)
	require.True(t, ok)
	require.Equal(t, contract.IocImportBusyReason, info.GetReason())

	res, err := s.ImportIocList(t.Context(), checkRequest(dev1.IocFileFormat_IOC_FILE_FORMAT_UNSPECIFIED, []byte("value\nsai\n")))
	require.NoError(t, err)
	require.Equal(t, "VALUE_UNKNOWN", res.GetErrors()[0].GetCode())
}

// Định dạng server không biết thì từ chối, không đoán là CSV.
func TestImportIocListRefusesUnknownFormat(t *testing.T) {
	s := &server{now: func() time.Time { return iocNow }}

	_, err := s.ImportIocList(t.Context(), checkRequest(dev1.IocFileFormat(7), []byte("value\n203.0.113.9\n")))

	require.Equal(t, codes.InvalidArgument, status.Code(err))
}
