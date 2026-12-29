package packagecontract

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/encoding/protowire"
)

// testKey sinh khoá ký P-256 từ một chữ, lần nào cũng ra cùng khoá. Bài fuzz cần
// điều này: các tiến trình con phải tin đúng khoá đã ký gói mẫu. Không ghi khoá
// nào vào repo.
func testKey(t testing.TB, seed string) *ecdsa.PrivateKey {
	t.Helper()
	scalar := sha256.Sum256([]byte("khoá thử của packagecontract: " + seed))
	key, err := ecdsa.ParseRawPrivateKey(elliptic.P256(), scalar[:])
	require.NoError(t, err)
	return key
}

// trust dựng danh sách khoá đang tin: mỗi loại một hay nhiều khoá.
func trust(t testing.TB, keys map[Kind][]*ecdsa.PrivateKey) TrustedKeys {
	t.Helper()
	trusted := TrustedKeys{byKind: make(map[Kind][]TrustedKey)}
	for kind, list := range keys {
		for _, key := range list {
			trusted.byKind[kind] = append(trusted.byKind[kind], TrustedKey{ID: keyID(t, key), Public: &key.PublicKey})
		}
	}
	return trusted
}

// keyID trả mã khoá của phần công khai của key.
func keyID(t testing.TB, key *ecdsa.PrivateKey) KeyID {
	t.Helper()
	id, err := KeyIDOf(&key.PublicKey)
	require.NoError(t, err)
	return id
}

// signedHeader dựng phần đầu của manifest rồi ký lần lượt bằng keys.
func signedHeader(t testing.TB, manifest Manifest, keys ...*ecdsa.PrivateKey) Header {
	t.Helper()
	header, err := NewHeader(manifest)
	require.NoError(t, err)
	for _, key := range keys {
		require.NoError(t, header.AddSignature(key))
	}
	return header
}

// encode ghi phần đầu thành byte.
func encode(t testing.TB, header Header) []byte {
	t.Helper()
	data, err := header.Encode()
	require.NoError(t, err)
	return data
}

// openWhole kiểm một tệp .edrpkg trọn vẹn như server: phần đầu, chữ ký số, luật
// của manifest, rồi nội dung.
func openWhole(data []byte, keys TrustedKeys) error {
	r := bytes.NewReader(data)
	header, err := ReadHeader(r)
	if err != nil {
		return err
	}
	pkg, err := header.Verify(keys)
	if err != nil {
		return err
	}
	return pkg.Manifest.CheckContent(r)
}

// openHeader kiểm một tệp package.manifest đứng riêng như Agent.
func openHeader(data []byte, keys TrustedKeys) error {
	header, err := ParseHeader(data)
	if err != nil {
		return err
	}
	_, err = header.Verify(keys)
	return err
}

// TestHeaderFollowsTheDocumentedLayout dựng phần đầu bằng tay theo bảng ở 06.20
// mục 4.1, không dùng Encode hay AddSignature, để giữ đúng khuôn mà Agent viết
// bằng ngôn ngữ khác sẽ đọc.
func TestHeaderFollowsTheDocumentedLayout(t *testing.T) {
	t.Parallel()
	key := testKey(t, "agent")
	unsigned, err := NewHeader(agentManifest(t))
	require.NoError(t, err)

	digest := sha256.Sum256(append([]byte("EDR-PACKAGE-MANIFEST-V1\n"), unsigned.Manifest...))
	der, err := ecdsa.SignASN1(rand.Reader, key, digest[:])
	require.NoError(t, err)
	id := keyID(t, key)

	data := []byte("EDRPKG1\n")
	data = binary.BigEndian.AppendUint32(data, uint32(len(unsigned.Manifest)))
	data = append(data, unsigned.Manifest...)
	data = append(data, 1)
	data = append(data, id[:]...)
	data = binary.BigEndian.AppendUint16(data, uint16(len(der)))
	data = append(data, der...)

	r := strings.NewReader(string(data) + agentContent)
	header, err := ReadHeader(r)
	require.NoError(t, err)
	require.Equal(t, len(agentContent), r.Len(), "luồng phải đứng đúng ở đầu nội dung")
	require.Equal(t, int64(len(data)), header.Size())
	require.Equal(t, data, encode(t, header))
	require.Equal(t, sha256.Sum256(unsigned.Manifest), header.ContentID())

	pkg, err := header.Verify(trust(t, map[Kind][]*ecdsa.PrivateKey{KindAgent: {key}}))
	require.NoError(t, err)
	require.Equal(t, agentManifest(t), pkg.Manifest)
	require.Equal(t, []KeyID{id}, pkg.KeyIDs)
	require.Equal(t, header, pkg.Header)
	require.NoError(t, pkg.Manifest.CheckContent(r))
}

func TestHeaderLimitsMatchTheDesign(t *testing.T) {
	t.Parallel()
	// Hai số này được ghi thẳng trong LLD và trong ràng buộc của database.
	require.Equal(t, 262_517, MaxHeaderBytes)
	require.EqualValues(t, 1_074_004_341, MaxContentBytes(KindContent)+int64(MaxHeaderBytes))
}

// TestHeaderHoldsTheLargestManifest: gói đủ 1.000 tệp với tên dài nhất vẫn nằm
// gọn dưới trần của phần đầu, nên trần đó không bao giờ chặn một gói đúng luật.
func TestHeaderHoldsTheLargestManifest(t *testing.T) {
	t.Parallel()
	manifest := agentManifest(t)
	manifest.Kind = KindContent
	manifest.Files = nil
	for i := range maxFiles {
		manifest.Files = append(manifest.Files, File{
			Name: fmt.Sprintf("%s%04d", strings.Repeat("a", 124), i),
			Size: MaxContentBytes(KindContent) / maxFiles,
		})
	}
	key := testKey(t, "content")
	data := encode(t, signedHeader(t, manifest, key))
	require.NoError(t, openHeader(data, trust(t, map[Kind][]*ecdsa.PrivateKey{KindContent: {key}})))
}

// TestEveryBitFlipInHeaderIsRejected là ca kiểm thử 1 của 06.20 mục 15.
func TestEveryBitFlipInHeaderIsRejected(t *testing.T) {
	t.Parallel()
	key := testKey(t, "agent")
	keys := trust(t, map[Kind][]*ecdsa.PrivateKey{KindAgent: {key}})
	header := encode(t, signedHeader(t, agentManifest(t), key))
	whole := append(slices.Clone(header), agentContent...)
	require.NoError(t, openHeader(header, keys))
	require.NoError(t, openWhole(whole, keys))
	for bit := range len(header) * 8 {
		for name, open := range map[string]func() error{
			"package.manifest": func() error {
				changed := slices.Clone(header)
				changed[bit/8] ^= 1 << (bit % 8)
				return openHeader(changed, keys)
			},
			".edrpkg": func() error {
				changed := slices.Clone(whole)
				changed[bit/8] ^= 1 << (bit % 8)
				return openWhole(changed, keys)
			},
		} {
			_, rejected := errors.AsType[*RejectError](open())
			require.True(t, rejected, "%s được nhận dù đã đổi bit %d", name, bit)
		}
	}
}

// TestEveryTruncationIsRejected cắt gói ở mọi độ dài (ca kiểm thử 1).
func TestEveryTruncationIsRejected(t *testing.T) {
	t.Parallel()
	first, second := testKey(t, "agent"), testKey(t, "agent mới")
	keys := trust(t, map[Kind][]*ecdsa.PrivateKey{KindAgent: {first, second}})
	header := encode(t, signedHeader(t, agentManifest(t), first, second))
	whole := append(slices.Clone(header), agentContent...)
	for size := range len(whole) {
		want := ReasonFormat
		if size >= len(header) {
			want = ReasonSizeMismatch // Phần đầu nguyên vẹn, chỉ thiếu nội dung.
		}
		rejected, ok := errors.AsType[*RejectError](openWhole(whole[:size], keys))
		require.True(t, ok, "gói cắt còn %d byte được nhận", size)
		require.Equal(t, want, rejected.Reason, "gói cắt còn %d byte", size)
	}
	requireRejected(t, openHeader(whole, keys), ReasonFormat, "")
}

func TestReadHeaderRejectsLengthsOutsideTheLimits(t *testing.T) {
	t.Parallel()
	// prefix ghép dấu nhận dạng với độ dài manifest khai báo.
	prefix := func(size uint32) []byte {
		return binary.BigEndian.AppendUint32([]byte("EDRPKG1\n"), size)
	}
	// afterManifest là phần đầu hợp lệ tới hết manifest một byte.
	afterManifest := append(prefix(1), 'm')
	// withSignature thêm số chữ ký số, một mã khoá, độ dài khai báo và size byte.
	withSignature := func(count byte, size int) []byte {
		data := append(slices.Clone(afterManifest), count)
		data = append(data, make([]byte, KeyIDSize)...)
		data = binary.BigEndian.AppendUint16(data, uint16(size))
		return append(data, make([]byte, size)...)
	}
	// withManifest là phần đầu đúng khuôn, chỉ khác độ dài manifest, nên bị từ chối
	// thì chỉ có thể vì độ dài đó.
	withManifest := func(size int) []byte {
		data := append(prefix(uint32(size)), make([]byte, size)...)
		return append(data, withSignature(1, 70)[len(afterManifest):]...)
	}
	tests := []struct {
		name string
		data []byte
		ok   bool
	}{
		{name: "other file type", data: []byte("PK\x03\x04 zip không phải gói")},
		{name: "newer format version", data: []byte("EDRPKG2\n\x00\x00\x00\x01m")},
		{name: "empty manifest", data: append(prefix(0), 1)},
		{name: "manifest one byte over", data: withManifest(MaxManifestBytes + 1)},
		{name: "longest manifest", data: withManifest(MaxManifestBytes), ok: true},
		// Khai 4 GiB mà không có byte nào: không được cấp bộ nhớ theo số này.
		{name: "manifest of 4 GiB", data: prefix(1<<32 - 1)},
		{name: "no signatures", data: append(slices.Clone(afterManifest), 0)},
		{name: "five signatures", data: withSignature(5, 70)},
		{name: "signature too short", data: withSignature(1, 7)},
		{name: "signature too long", data: withSignature(1, 81)},
		{name: "shortest signature", data: withSignature(1, 8), ok: true},
		{name: "longest signature", data: withSignature(1, 80), ok: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			header, err := ReadHeader(bytes.NewReader(tt.data))
			if tt.ok {
				require.NoError(t, err)
				require.Equal(t, tt.data, encode(t, header))
				return
			}
			requireRejected(t, err, ReasonFormat, "")
		})
	}
}

func TestReadHeaderReportsDiskErrorsSeparately(t *testing.T) {
	t.Parallel()
	diskError := errors.New("đĩa hỏng")
	_, err := ReadHeader(io.MultiReader(strings.NewReader("EDRPKG1\n\x00"), iotest.ErrReader(diskError)))
	require.ErrorIs(t, err, diskError)
	_, rejected := errors.AsType[*RejectError](err)
	require.False(t, rejected, "lỗi đĩa không được tính là gói hỏng")
}

// TestVerifyChoosesByTrustedKeyAndKind là ca kiểm thử 2 của 06.20 mục 15.
func TestVerifyChoosesByTrustedKeyAndKind(t *testing.T) {
	t.Parallel()
	oldKey, newKey := testKey(t, "agent"), testKey(t, "agent mới")
	contentKey, stranger := testKey(t, "content"), testKey(t, "người lạ")
	keys := trust(t, map[Kind][]*ecdsa.PrivateKey{KindAgent: {newKey}, KindContent: {contentKey}})

	// corrupt làm hỏng chữ ký số thứ i mà vẫn giữ mã khoá và khuôn.
	corrupt := func(header Header, i int) Header {
		header.Signatures = slices.Clone(header.Signatures)
		der := slices.Clone(header.Signatures[i].DER)
		der[len(der)-1] ^= 1
		header.Signatures[i].DER = der
		return header
	}
	// relabel giữ chữ ký số nhưng khai mã khoá khác.
	relabel := func(header Header, id KeyID) Header {
		header.Signatures = []Signature{{KeyID: id, DER: header.Signatures[0].DER}}
		return header
	}
	agent := agentManifest(t)
	duplicated := signedHeader(t, agent, newKey)
	duplicated.Signatures = append(duplicated.Signatures, duplicated.Signatures[0])

	tests := []struct {
		name   string
		header Header
		reason Reason            // Rỗng nghĩa là được nhận.
		signer *ecdsa.PrivateKey // Khoá duy nhất phải có trong KeyIDs khi được nhận.
	}{
		{name: "trusted key", header: signedHeader(t, agent, newKey), signer: newKey},
		{name: "two signatures, only the second trusted", header: signedHeader(t, agent, oldKey, newKey), signer: newKey},
		{name: "two signatures, only the first trusted", header: signedHeader(t, agent, newKey, oldKey), signer: newKey},
		{name: "broken signature of an unknown key", header: corrupt(signedHeader(t, agent, oldKey, newKey), 0), signer: newKey},
		{name: "same signature twice", header: duplicated, signer: newKey},
		{name: "also signed by a key of another kind", header: signedHeader(t, agent, contentKey, newKey), signer: newKey},
		{name: "unknown key", header: signedHeader(t, agent, stranger), reason: ReasonSignature},
		{name: "removed key", header: signedHeader(t, agent, oldKey), reason: ReasonSignature},
		{name: "broken signature of a trusted key", header: corrupt(signedHeader(t, agent, oldKey, newKey), 1), reason: ReasonSignature},
		{name: "unknown key claiming a trusted key id", header: relabel(signedHeader(t, agent, stranger), keyID(t, newKey)), reason: ReasonSignature},
		{name: "key of another kind", header: signedHeader(t, agent, contentKey), reason: ReasonWrongKey},
		{name: "key of another kind and an unknown key", header: signedHeader(t, agent, contentKey, stranger), reason: ReasonWrongKey},
		{name: "not signed", header: signedHeader(t, agent), reason: ReasonSignature},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			pkg, err := tt.header.Verify(keys)
			if tt.reason != "" {
				requireRejected(t, err, tt.reason, "")
				return
			}
			require.NoError(t, err)
			require.Equal(t, []KeyID{keyID(t, tt.signer)}, pkg.KeyIDs)
			require.Equal(t, agent, pkg.Manifest)
		})
	}
}

// TestVerifyReadsManifestOnlyAfterTheSignature: manifest hỏng của người lạ bị từ
// chối vì chữ ký số, không phải vì nội dung; cùng manifest đó do khoá đang tin ký
// thì mới bị từ chối vì nội dung.
func TestVerifyReadsManifestOnlyAfterTheSignature(t *testing.T) {
	t.Parallel()
	trusted, stranger := testKey(t, "agent"), testKey(t, "người lạ")
	keys := trust(t, map[Kind][]*ecdsa.PrivateKey{KindAgent: {trusted}})
	good, err := NewHeader(agentManifest(t))
	require.NoError(t, err)
	// kindOnly: manifest chỉ có trường kind, giá trị tuỳ ý.
	kindOnly := func(kind uint64) []byte {
		return protowire.AppendVarint(protowire.AppendTag(nil, 1, protowire.VarintType), kind)
	}
	// Trường số 100 chưa có trong update_package.proto: công cụ ký bản mới hơn.
	newer := protowire.AppendString(protowire.AppendTag(slices.Clone(good.Manifest), 100, protowire.BytesType), "sau này")
	tests := []struct {
		name     string
		manifest []byte
		reason   Reason // Rỗng nghĩa là được nhận khi khoá đang tin ký.
		detail   string
	}{
		{name: "not protobuf", manifest: []byte{0xff}, reason: ReasonManifest},
		{name: "kind unspecified", manifest: kindOnly(0), reason: ReasonWrongKey},
		{name: "kind from the future", manifest: kindOnly(9), reason: ReasonWrongKey},
		{name: "missing version", manifest: kindOnly(1), reason: ReasonManifest, detail: "version"},
		{name: "unknown field", manifest: newer},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			byStranger := Header{Manifest: tt.manifest}
			require.NoError(t, byStranger.AddSignature(stranger))
			_, err := byStranger.Verify(keys)
			requireRejected(t, err, ReasonSignature, "")

			byTrusted := Header{Manifest: tt.manifest}
			require.NoError(t, byTrusted.AddSignature(trusted))
			_, err = byTrusted.Verify(keys)
			if tt.reason == "" {
				require.NoError(t, err)
				return
			}
			requireRejected(t, err, tt.reason, tt.detail)
		})
	}
}

func TestAddSignatureKeepsContentAndRefusesDuplicates(t *testing.T) {
	t.Parallel()
	header := signedHeader(t, agentManifest(t), testKey(t, "0"))
	before := header.ContentID()
	require.ErrorContains(t, header.AddSignature(testKey(t, "0")), "đã có chữ ký số")
	for i := 1; i < MaxSignatures; i++ {
		require.NoError(t, header.AddSignature(testKey(t, fmt.Sprint(i))))
	}
	require.ErrorContains(t, header.AddSignature(testKey(t, "thừa")), "đủ 4 chữ ký số")
	require.Len(t, header.Signatures, MaxSignatures)
	require.Equal(t, before, header.ContentID())

	p384, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	require.NoError(t, err)
	require.ErrorContains(t, header.AddSignature(p384), "P-256")
}

func TestEncodeRefusesHeadersThatCannotBeReadBack(t *testing.T) {
	t.Parallel()
	good := Signature{DER: make([]byte, 70)}
	for name, header := range map[string]Header{
		"no manifest":         {Signatures: []Signature{good}},
		"manifest too long":   {Manifest: make([]byte, MaxManifestBytes+1), Signatures: []Signature{good}},
		"not signed":          {Manifest: []byte("m")},
		"too many signatures": {Manifest: []byte("m"), Signatures: slices.Repeat([]Signature{good}, 5)},
		"signature too long":  {Manifest: []byte("m"), Signatures: []Signature{{DER: make([]byte, 81)}}},
	} {
		_, err := header.Encode()
		require.Error(t, err, name)
	}
}

// FuzzReadHeader đưa tệp bất kỳ vào bộ đọc. Không có khoá bí mật thì không ai
// dựng được chữ ký số mới, nên gói nào qua Verify phải mang đúng manifest mẫu.
func FuzzReadHeader(f *testing.F) {
	key, other := testKey(f, "agent"), testKey(f, "người lạ")
	keys := trust(f, map[Kind][]*ecdsa.PrivateKey{KindAgent: {key}})
	header := signedHeader(f, agentManifest(f), key)
	single := encode(f, header)
	f.Add(single)
	f.Add(append(slices.Clone(single), agentContent...))
	f.Add(encode(f, signedHeader(f, agentManifest(f), other, key)))
	f.Add(encode(f, signedHeader(f, rulesManifest(f), key)))
	f.Add([]byte("EDRPKG1\n\xff\xff\xff\xff"))
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, data []byte) {
		got, err := ReadHeader(bytes.NewReader(data))
		if err != nil {
			_, ok := errors.AsType[*RejectError](err)
			require.True(t, ok, "mọi lỗi phải là RejectError: %v", err)
			return
		}
		// Ghi lại phải ra đúng đoạn đầu đã đọc, không hơn không kém.
		require.LessOrEqual(t, got.Size(), int64(len(data)))
		require.Equal(t, data[:got.Size()], encode(t, got))
		pkg, err := got.Verify(keys)
		if err != nil {
			_, ok := errors.AsType[*RejectError](err)
			require.True(t, ok, "mọi lỗi phải là RejectError: %v", err)
			return
		}
		require.Equal(t, header.Manifest, pkg.Header.Manifest)
	})
}
