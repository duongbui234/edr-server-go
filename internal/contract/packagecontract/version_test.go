package packagecontract

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseVersionAcceptsThreeNumbersAndKeepsText(t *testing.T) {
	t.Parallel()
	for _, text := range []string{"0.0.0", "1.1.0", "2026.112.1", "999999.999999.999999", ServerVersion} {
		version, err := ParseVersion(text)
		require.NoError(t, err, text)
		// Đọc rồi in phải ra đúng chữ cũ: chữ này là tên thư mục trong kho.
		require.Equal(t, text, version.String())
	}
}

func TestParseVersionRejectsAnyOtherSpelling(t *testing.T) {
	t.Parallel()
	tests := []struct{ name, text string }{
		{name: "empty", text: ""},
		{name: "two numbers", text: "1.1"},
		{name: "four numbers", text: "1.1.0.0"},
		{name: "empty number", text: "1..0"},
		{name: "leading zero", text: "1.01.0"},
		{name: "double zero", text: "1.00.0"},
		{name: "over six digits", text: "1.1000000.0"},
		{name: "over uint32", text: "1.1.99999999999"},
		{name: "negative", text: "1.-1.0"},
		{name: "plus sign", text: "1.+1.0"},
		{name: "prefix v", text: "v1.1.0"},
		{name: "suffix", text: "1.1.0-rc1"},
		{name: "trailing newline", text: "1.1.0\n"},
		{name: "leading space", text: " 1.1.0"},
		{name: "hex", text: "1.0x1.0"},
		{name: "underscore", text: "1.1_0.0"},
		{name: "non ASCII digit", text: "1.١.0"},
		{name: "path", text: "../1.1.0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := ParseVersion(tt.text)
			require.Error(t, err)
		})
	}
}

func TestVersionComparesByNumberNotText(t *testing.T) {
	t.Parallel()
	require.Positive(t, Version{1, 10, 0}.Compare(Version{1, 9, 9}))
	require.Negative(t, Version{0, 6, 0}.Compare(Version{0, 6, 1}))
	require.Positive(t, Version{2, 0, 0}.Compare(Version{1, 999_999, 999_999}))
	require.Zero(t, Version{1, 1, 0}.Compare(Version{1, 1, 0}))
}
