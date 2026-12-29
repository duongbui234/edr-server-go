package packagecontract

// Khuôn từng byte của tệp .edrpkg (LLD 06.20 mục 4.1): tách phần đầu, kiểm chữ
// ký số và ký.
//
//	thứ tự  phần                 cỡ
//	1       "EDRPKG1\n"          8 byte
//	2       độ dài manifest      4 byte, big-endian, 1 tới 262.144
//	3       manifest             theo số trên
//	4       số chữ ký số         1 byte, 1 tới 4
//	5       mỗi chữ ký số        mã khoá 8 byte, độ dài 2 byte big-endian (8 tới
//	                             80), chữ ký số ASN.1 DER
//	6       nội dung các tệp     nối liền theo thứ tự trong manifest
//
// Phần 1 tới 5 là "phần đầu". Trước khi một chữ ký số đúng, mã ở đây chỉ đọc các
// số độ dài của tệp lạ; manifest chỉ được giải mã sau đó.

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
)

const (
	// formatMagic mở đầu mọi tệp .edrpkg: nhận ra tệp và phiên bản định dạng. Đổi
	// khuôn thì đổi số 1, để bản cũ từ chối ngay thay vì đọc sai.
	formatMagic = "EDRPKG1\n"
	// signingContext đứng trước manifest trong dữ liệu được ký, để chữ ký số của
	// gói không dùng lại được cho loại dữ liệu khác ký bằng cùng khoá.
	signingContext = "EDR-PACKAGE-MANIFEST-V1\n"

	// MaxManifestBytes là độ dài tối đa của manifest. Chặn trước khi cấp bộ nhớ,
	// vì số này do tệp lạ khai và có thể tới 4 GiB.
	MaxManifestBytes = 262_144
	// MaxSignatures là số chữ ký số tối đa trong một gói (06.20 Đ1).
	MaxSignatures = 4

	// lengthSize: số byte của độ dài manifest. countSize: của số chữ ký số.
	// signatureLengthSize: của độ dài một chữ ký số.
	lengthSize          = 4
	countSize           = 1
	signatureLengthSize = 2
	// Chữ ký số P-256 dạng DER dài 8 tới 72 byte; trần 80 theo mục 4.1.
	minSignatureBytes = 8
	maxSignatureBytes = 80

	// MaxHeaderBytes là độ dài tối đa của phần đầu: 262.517 byte. Update Service
	// cộng số này vào MaxContentBytes để biết tệp nào quá cỡ ngay từ lúc mở lượt.
	MaxHeaderBytes = len(formatMagic) + lengthSize + MaxManifestBytes + countSize +
		MaxSignatures*(KeyIDSize+signatureLengthSize+maxSignatureBytes)
)

// Signature là một chữ ký số trong phần đầu của gói.
type Signature struct {
	// KeyID: mã khoá mà bên ký khai. Chỉ là gợi ý để chọn khoá đem thử, không
	// chứng minh điều gì khi chữ ký số chưa được kiểm.
	KeyID KeyID
	// DER: chữ ký số ECDSA dạng ASN.1 DER.
	DER []byte
}

// Header là phần đầu của một gói đã tách ra, chưa kiểm chữ ký số. Dựng bằng
// ReadHeader, ParseHeader hoặc NewHeader.
type Header struct {
	// Manifest: đúng các byte được ký. Giữ nguyên byte chứ không giữ message đã
	// giải mã: mã hoá lại có thể ra byte khác và chữ ký số sẽ sai.
	Manifest []byte
	// Signatures: 1 tới MaxSignatures chữ ký số; rỗng ở Header vừa dựng, chưa ký.
	Signatures []Signature
}

// ReadHeader tách phần đầu từ một luồng byte, ví dụ phần 4 MiB đầu tiên của lượt
// tải lên hay một tệp .edrpkg đang mở.
//
// r: luồng bắt đầu từ byte đầu tiên của gói, là dữ liệu chưa tin. Chỉ các byte
// của phần đầu bị đọc, nên sau khi trả về, r đứng đúng ở nội dung tệp thứ nhất.
//
// Trả Header chưa kiểm chữ ký số. Lỗi là RejectError với ReasonFormat khi tệp
// không đúng khuôn hoặc hết giữa chừng; lỗi đọc khác của r được bọc và trả riêng.
func ReadHeader(r io.Reader) (Header, error) {
	magic, err := readPart(r, len(formatMagic), "dấu nhận dạng")
	if err != nil {
		return Header{}, err
	}
	if string(magic) != formatMagic {
		return Header{}, reject(ReasonFormat, "", "tệp không phải gói cập nhật EDR")
	}
	length, err := readPart(r, lengthSize, "độ dài manifest")
	if err != nil {
		return Header{}, err
	}
	// So khi còn là uint32, trước khi đổi sang int và trước khi cấp bộ nhớ.
	manifestSize := binary.BigEndian.Uint32(length)
	if manifestSize < 1 || manifestSize > MaxManifestBytes {
		return Header{}, reject(ReasonFormat, "", "manifest dài %d byte, phải từ 1 tới %d", manifestSize, MaxManifestBytes)
	}
	var header Header
	if header.Manifest, err = readPart(r, int(manifestSize), "manifest"); err != nil {
		return Header{}, err
	}
	count, err := readPart(r, countSize, "số chữ ký số")
	if err != nil {
		return Header{}, err
	}
	if count[0] < 1 || count[0] > MaxSignatures {
		return Header{}, reject(ReasonFormat, "", "gói ghi %d chữ ký số, phải từ 1 tới %d", count[0], MaxSignatures)
	}
	for range count[0] {
		signature, err := readSignature(r)
		if err != nil {
			return Header{}, err
		}
		header.Signatures = append(header.Signatures, signature)
	}
	return header, nil
}

// readSignature đọc một chữ ký số: mã khoá, độ dài, rồi các byte DER. Các byte
// DER chưa được phân tích ở đây; ecdsa.VerifyASN1 làm việc đó khi kiểm.
//
// r: luồng đang đứng ở đầu một chữ ký số. Trả lỗi như readPart, hoặc RejectError
// khi độ dài ngoài khoảng cho phép.
func readSignature(r io.Reader) (Signature, error) {
	prefix, err := readPart(r, KeyIDSize+signatureLengthSize, "mã khoá")
	if err != nil {
		return Signature{}, err
	}
	size := binary.BigEndian.Uint16(prefix[KeyIDSize:])
	if size < minSignatureBytes || size > maxSignatureBytes {
		return Signature{}, reject(ReasonFormat, "", "chữ ký số dài %d byte, phải từ %d tới %d", size, minSignatureBytes, maxSignatureBytes)
	}
	var signature Signature
	// copy dừng ở KeyIDSize byte vì đích là mảng cỡ đó.
	copy(signature.KeyID[:], prefix)
	if signature.DER, err = readPart(r, int(size), "chữ ký số"); err != nil {
		return Signature{}, err
	}
	return signature, nil
}

// readPart đọc đúng size byte.
//
// r: luồng đang đọc. size: số byte cần, đã được chặn trên bởi bên gọi. name: tên
// phần đang đọc, để lỗi nói tệp bị cắt ở đâu.
//
// Trả các byte; RejectError với ReasonFormat khi r hết sớm; lỗi khác (đĩa, mạng)
// được bọc và trả riêng để bên gọi thử lại.
func readPart(r io.Reader, size int, name string) ([]byte, error) {
	data := make([]byte, size)
	_, err := io.ReadFull(r, data)
	// EOF: hết trước byte đầu tiên của phần. ErrUnexpectedEOF: hết ở giữa phần.
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return nil, reject(ReasonFormat, "", "tệp bị cắt cụt ở phần %s", name)
	}
	if err != nil {
		return nil, fmt.Errorf("đọc %s của gói: %w", name, err)
	}
	return data, nil
}

// ParseHeader đọc một phần đầu đứng riêng, là nội dung tệp package.manifest mà
// Agent tải và kho gói lưu.
//
// data: toàn bộ nội dung tệp.
//
// Trả Header như ReadHeader. Khác ở chỗ thừa một byte ở cuối cũng bị từ chối với
// ReasonFormat: ở đây không có nội dung tệp nào theo sau, nên byte thừa chỉ có
// thể do tệp bị hỏng.
func ParseHeader(data []byte) (Header, error) {
	r := bytes.NewReader(data)
	header, err := ReadHeader(r)
	if err != nil {
		return Header{}, err
	}
	// Len của bytes.Reader là số byte chưa đọc.
	if r.Len() != 0 {
		return Header{}, reject(ReasonFormat, "", "thừa %d byte sau phần đầu của gói", r.Len())
	}
	return header, nil
}

// NewHeader dựng phần đầu chưa ký từ một manifest.
//
// manifest: thông tin gói đã có đủ cỡ và mã băm của từng tệp.
//
// Trả Header để AddSignature ký; RejectError khi manifest sai luật ở mục 4.2,
// nên bên phát hành thấy lỗi ở máy mình chứ không phải lúc nhập vào server.
func NewHeader(manifest Manifest) (Header, error) {
	data, err := manifest.encode()
	if err != nil {
		return Header{}, err
	}
	// Các trần ở mục 4.2 giữ manifest dưới mức này; kiểm lại để một trần nới sau
	// này không âm thầm ký ra gói mà server không đọc được.
	if len(data) > MaxManifestBytes {
		return Header{}, reject(ReasonManifest, "", "manifest dài %d byte, tối đa %d", len(data), MaxManifestBytes)
	}
	return Header{Manifest: data}, nil
}

// signingDigest trả mã băm SHA-256 được ký: signingContext nối với đúng các byte
// của manifest.
func (h Header) signingDigest() []byte {
	hash := sha256.New()
	// Write của hash.Hash không bao giờ trả lỗi.
	_, _ = io.WriteString(hash, signingContext)
	_, _ = hash.Write(h.Manifest)
	return hash.Sum(nil)
}

// ContentID trả mã nội dung của gói: SHA-256 của manifest. Hai gói cùng mã là
// cùng một nội dung, dù ký bằng khoá khác nhau (06.20 mục 4.1).
func (h Header) ContentID() [sha256.Size]byte {
	return sha256.Sum256(h.Manifest)
}

// Size trả số byte của phần đầu khi ghi ra, cũng là vị trí của tệp thứ nhất trong
// .edrpkg. Cỡ đúng của cả tệp là Size cộng Manifest.ContentSize.
func (h Header) Size() int64 {
	size := len(formatMagic) + lengthSize + len(h.Manifest) + countSize
	for _, signature := range h.Signatures {
		size += KeyIDSize + signatureLengthSize + len(signature.DER)
	}
	return int64(size)
}

// Encode ghi phần đầu thành các byte của mục 4.1. ReadHeader rồi Encode luôn trả
// lại đúng các byte đã đọc.
//
// Trả các byte; lỗi khi chưa có chữ ký số nào, quá MaxSignatures, hoặc một độ dài
// ngoài khoảng cho phép, tức là khi ReadHeader sẽ không đọc lại được.
func (h Header) Encode() ([]byte, error) {
	if len(h.Manifest) < 1 || len(h.Manifest) > MaxManifestBytes {
		return nil, fmt.Errorf("manifest dài %d byte, phải từ 1 tới %d", len(h.Manifest), MaxManifestBytes)
	}
	if len(h.Signatures) < 1 || len(h.Signatures) > MaxSignatures {
		return nil, fmt.Errorf("gói có %d chữ ký số, phải từ 1 tới %d", len(h.Signatures), MaxSignatures)
	}
	out := make([]byte, 0, h.Size())
	out = append(out, formatMagic...)
	out = binary.BigEndian.AppendUint32(out, uint32(len(h.Manifest))) // #nosec G115 -- đã chặn ở MaxManifestBytes
	out = append(out, h.Manifest...)
	out = append(out, byte(len(h.Signatures))) // #nosec G115 -- đã chặn ở MaxSignatures
	for _, signature := range h.Signatures {
		if len(signature.DER) < minSignatureBytes || len(signature.DER) > maxSignatureBytes {
			return nil, fmt.Errorf("chữ ký số của khoá %s dài %d byte, phải từ %d tới %d", signature.KeyID, len(signature.DER), minSignatureBytes, maxSignatureBytes)
		}
		out = append(out, signature.KeyID[:]...)
		out = binary.BigEndian.AppendUint16(out, uint16(len(signature.DER))) // #nosec G115 -- đã chặn ở maxSignatureBytes
		out = append(out, signature.DER...)
	}
	return out, nil
}

// AddSignature ký manifest và thêm chữ ký số vào cuối danh sách. Manifest không
// đổi, nên gói giữ nguyên mã nội dung và không phải đóng lại khi đổi khoá.
//
// key: khoá bí mật P-256 của bên phát hành. Chỉ công cụ ký và test có khoá này;
// server không bao giờ gọi hàm này (ADR 0018).
//
// Trả lỗi khi khoá không phải P-256, khoá này đã ký gói, đã đủ MaxSignatures,
// hoặc thư viện không ký được. Có lỗi thì Header giữ nguyên.
func (h *Header) AddSignature(key *ecdsa.PrivateKey) error {
	if key.Curve != elliptic.P256() {
		return errors.New("khoá ký phải là ECDSA P-256")
	}
	id, err := KeyIDOf(&key.PublicKey)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(h.Signatures, func(s Signature) bool { return s.KeyID == id }) {
		return fmt.Errorf("gói đã có chữ ký số của khoá %s", id)
	}
	if len(h.Signatures) >= MaxSignatures {
		return fmt.Errorf("gói đã đủ %d chữ ký số", MaxSignatures)
	}
	// SignASN1 trộn số ngẫu nhiên với khoá và dữ liệu, nên nguồn ngẫu nhiên kém
	// cũng không làm lộ khoá (ADR 0021).
	der, err := ecdsa.SignASN1(rand.Reader, key, h.signingDigest())
	if err != nil {
		return fmt.Errorf("ký manifest: %w", err)
	}
	h.Signatures = append(h.Signatures, Signature{KeyID: id, DER: der})
	return nil
}

// Package là một gói đã kiểm chữ ký số và mọi luật của manifest mà không cần
// đồng hồ hay phiên bản server. Chỉ Header.Verify tạo ra nó. Nội dung các tệp thì
// chưa được kiểm; việc đó là của CheckContent.
type Package struct {
	// Header: phần đầu nguyên vẹn, để ghi ra package.manifest.
	Header Header
	// Manifest: thông tin gói, dùng được.
	Manifest Manifest
	// KeyIDs: các khoá đang tin, đúng loại gói, đã ký đúng; không trùng, theo thứ
	// tự trong phần đầu. Luôn có ít nhất một.
	KeyIDs []KeyID
}

// Verify kiểm chữ ký số trước, rồi mới đọc manifest (06.20 mục 4.1). Update
// Service gọi khi nhận phần đầu tiên và khi soát kho; Agent giả lập gọi sau khi
// tải package.manifest; "edr-package verify" gọi ở máy của bên phát hành.
//
// keys: khoá công khai đang tin, tách theo loại gói. Chữ ký số có mã khoá không
// nằm trong đây, hoặc sai, thì bị bỏ qua; chỉ cần một chữ ký số đúng (Đ1).
//
// Trả Package. Lỗi luôn là RejectError:
//   - ReasonSignature: không chữ ký số nào đúng với khoá đang tin.
//   - ReasonWrongKey: có chữ ký số đúng, nhưng khoá thuộc loại gói khác. Nhờ vậy
//     khoá của gói luật không ký được gói Agent (ADR 0018).
//   - ReasonManifest, ReasonTooLarge: manifest sai luật ở mục 4.2.
//
// Chưa xét giờ phát hành ở tương lai và phiên bản server; nơi nhập gói gọi thêm
// CheckReleaseTime và CheckServerVersion.
func (h Header) Verify(keys TrustedKeys) (Package, error) {
	digest := h.signingDigest()
	// signers: mã khoá của các chữ ký số đúng, tách theo loại gói của khoá.
	signers := make(map[Kind][]KeyID)
	for _, signature := range h.Signatures {
		for _, kind := range Kinds() {
			public, ok := keys.Find(kind, signature.KeyID)
			if !ok || slices.Contains(signers[kind], signature.KeyID) {
				continue
			}
			if ecdsa.VerifyASN1(public, digest, signature.DER) {
				signers[kind] = append(signers[kind], signature.KeyID)
			}
		}
	}
	if len(signers) == 0 {
		return Package{}, reject(ReasonSignature, "", "không khoá nào đang tin đã ký gói này")
	}
	// Từ đây manifest do một khoá đang tin ký nên mới được giải mã.
	message, err := unmarshalManifest(h.Manifest)
	if err != nil {
		return Package{}, err
	}
	// Xét loại trước mọi luật khác: khoá sai loại không có quyền nói gì về gói này.
	// Loại lạ hay UNSPECIFIED cho Kind rỗng, không khoá nào thuộc loại đó.
	keyIDs := signers[kindFromProto(message.GetKind())]
	if len(keyIDs) == 0 {
		return Package{}, reject(ReasonWrongKey, "", "gói ghi loại %s nhưng khoá đã ký thuộc loại gói khác", message.GetKind())
	}
	manifest, err := manifestFromProto(message)
	if err != nil {
		return Package{}, err
	}
	return Package{Header: h, Manifest: manifest, KeyIDs: keyIDs}, nil
}

// UnverifiedManifest đọc manifest mà KHÔNG kiểm chữ ký số. Chỉ dành cho công cụ
// ký: "inspect" cho người xem, và "sign" vốn chưa có khoá công khai để kiểm.
// Server và Agent phải dùng Verify.
//
// Trả Manifest đã qua các luật ở mục 4.2, nên in ra màn hình là an toàn;
// RejectError khi manifest hỏng hoặc sai luật.
func (h Header) UnverifiedManifest() (Manifest, error) {
	message, err := unmarshalManifest(h.Manifest)
	if err != nil {
		return Manifest{}, err
	}
	return manifestFromProto(message)
}
