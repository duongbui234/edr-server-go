package taxii

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// nested trả một đối tượng JSON lồng đúng depth tầng.
func nested(depth int) string {
	return `{"type":"indicator","id":"indicator--deep","x":` + strings.Repeat("[", depth-1) + strings.Repeat("]", depth-1) + `}`
}

// asStrings đổi các đoạn JSON thành chuỗi để so cho dễ đọc.
func asStrings(parts [][]byte) []string {
	out := []string{}
	for _, part := range parts {
		out = append(out, string(part))
	}
	return out
}

func TestParseEnvelopeReadsObjectsVerbatim(t *testing.T) {
	body := `{ "more" : true, "next":"trang-2",
	  "objects": [ {"type":"indicator","id":"a","pattern":"[x]"} ,
	               {"type":"identity","id":"b","list":[1,{"c":"]}"}]} ] }`
	page, err := parseEnvelope([]byte(body), maxDepth, 100_000)
	require.NoError(t, err)
	require.True(t, page.more)
	require.Equal(t, "trang-2", page.next)
	require.Equal(t, []string{
		`{"type":"indicator","id":"a","pattern":"[x]"}`,
		`{"type":"identity","id":"b","list":[1,{"c":"]}"}]}`,
	}, asStrings(page.objects))
	require.Zero(t, page.bad)
}

func TestParseEnvelopeAcceptsEmptyEnvelope(t *testing.T) {
	for name, body := range map[string]string{
		"không trường nào":  `{}`,
		"danh sách rỗng":    `{"objects":[],"more":false}`,
		"có trường lạ":      `{"spec_version":"2.1","extra":{"a":[1,2]},"objects":[]}`,
		"trường lạ rất sâu": `{"extra":` + strings.Repeat("[", 20000) + strings.Repeat("]", 20000) + `}`,
	} {
		t.Run(name, func(t *testing.T) {
			page, err := parseEnvelope([]byte(body), maxDepth, 100_000)
			require.NoError(t, err)
			require.False(t, page.more)
			require.Empty(t, page.next)
			require.Empty(t, page.objects)
		})
	}
}

func TestParseEnvelopeSetsAsideDeepAndNonObjects(t *testing.T) {
	good := `{"type":"indicator","id":"tot"}`
	body := `{"objects":[` + strings.Join([]string{nested(maxDepth), nested(maxDepth + 1), nested(20000), `7`, `"chữ"`, `[1]`, `null`, good}, ",") + `]}`
	page, err := parseEnvelope([]byte(body), maxDepth, 100_000)
	require.NoError(t, err) // Một đối tượng xấu không làm hỏng cả trang (06.22 mục 37.4).
	require.Equal(t, []string{nested(maxDepth), good}, asStrings(page.objects))
	require.Equal(t, 6, page.bad)
}

// Đối tượng bị bỏ vì lồng quá sâu vẫn phải cho biết id: lượt kéo toàn bộ coi nó là "còn thấy", nếu không bản tốt đang
// giữ trong bản chép bị xoá (06.22 mục 39.3).
func TestParseEnvelopeReportsTheIdOfDeepObjects(t *testing.T) {
	deep := strings.Repeat("[", maxDepth) + strings.Repeat("]", maxDepth)
	body := `{"objects":[` + strings.Join([]string{
		nested(maxDepth + 1),
		`{"x":` + deep + `,"type":"indicator","id":"indicator--sau"}`, // id đứng sau phần lồng sâu.
		`{"x":` + deep + `}`,        // Không có id.
		`{"id":7,"x":` + deep + `}`, // id sai kiểu.
		`[` + deep + `]`,            // Không phải đối tượng.
		`{"id":"indicator--nong"}`,  // Đủ nông: không vào danh sách này.
		`{"id":"` + strings.Repeat("a", 101) + `","x":` + deep + `}`, // Dài quá giới hạn của id.
	}, ",") + `]}`
	page, err := parseEnvelope([]byte(body), maxDepth, 100_000)
	require.NoError(t, err)
	require.Equal(t, []string{"indicator--deep", "indicator--sau"}, page.deepIDs)
	require.Equal(t, 6, page.bad)
}

func TestParseEnvelopeRejectsWhatIsNotAnEnvelope(t *testing.T) {
	for name, body := range map[string]string{
		"rỗng":                  ``,
		"không phải JSON":       `<html></html>`,
		"mảng":                  `[]`,
		"chuỗi":                 `"x"`,
		"objects không là mảng": `{"objects":{}}`,
		"more không là bool":    `{"more":"yes"}`,
		"next không là chuỗi":   `{"next":5}`,
		"cụt giữa đối tượng":    `{"objects":[{"a":1`,
		"cụt giữa mảng":         `{"objects":[{}`,
		"thiếu ngoặc cuối":      `{"objects":[]`,
		"chữ thừa phía sau":     `{} {}`,
		"thiếu dấu phẩy":        `{"objects":[{} {}]}`,
	} {
		t.Run(name, func(t *testing.T) {
			_, err := parseEnvelope([]byte(body), maxDepth, 100_000)
			require.Error(t, err)
		})
	}
}

// FuzzParseEnvelope: body do một máy chủ ngoài viết, nên đầu vào nào cũng không được làm
// bộ đọc hoảng, và thứ nó trả ra phải là JSON đúng khuôn, đủ nông để giải mã tiếp.
func FuzzParseEnvelope(f *testing.F) {
	f.Add([]byte(`{"more":true,"next":"n","objects":[{"type":"indicator","id":"a"}]}`))
	f.Add([]byte(`{"objects":[` + nested(40) + `,1,null]}`))
	f.Add([]byte(`{}`))
	f.Fuzz(func(t *testing.T, body []byte) {
		page, err := parseEnvelope(body, maxDepth, 100_000)
		if err != nil {
			return
		}
		for _, object := range page.objects {
			require.True(t, json.Valid(object), "%q", object)
			require.True(t, bytes.HasPrefix(object, []byte("{")), "%q", object)
			var decoded map[string]any
			require.NoError(t, json.Unmarshal(object, &decoded))
		}
	})
}
