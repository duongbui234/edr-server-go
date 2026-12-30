package updateservice

import (
	"slices"

	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
	contract "github.com/duongbui234/edr-server-go/internal/contract/updateservicecontract"
)

// goodSignatures trả các chữ ký số đúng với một khoá đang tin của đúng loại gói, mỗi khoá
// một chữ ký số. Một gói có thể mang chữ ký số hỏng cạnh chữ ký số tốt, và Verify chỉ nói
// khoá nào đã ký đúng, nên ở đây kiểm từng chữ ký số một.
func goodSignatures(header packagecontract.Header, keys packagecontract.TrustedKeys) []packagecontract.Signature {
	var good []packagecontract.Signature
	for _, signature := range header.Signatures {
		alone := packagecontract.Header{Manifest: header.Manifest, Signatures: []packagecontract.Signature{signature}}
		if _, err := alone.Verify(keys); err == nil && !hasKey(good, signature.KeyID) {
			good = append(good, signature)
		}
	}
	return good
}

// hasKey cho biết trong signatures có chữ ký số ghi mã khoá id không.
func hasKey(signatures []packagecontract.Signature, id packagecontract.KeyID) bool {
	return slices.ContainsFunc(signatures, func(s packagecontract.Signature) bool { return s.KeyID == id })
}

// mergeSignatures gộp chữ ký số khi nhập lại gói đang có trong kho (06.20 mục 6.3, "Thêm chữ
// ký số"). Nhờ vậy bên phát hành ký thêm gói cũ bằng khoá mới rồi nhập lại là đổi được khoá,
// và nhập lại tệp gốc không làm mất chữ ký số đã ký thêm.
//
// Tham số:
//   - stored: phần đầu của gói đang ở trong kho.
//   - sent:   phần đầu của gói vừa gửi lên, cùng manifest với stored.
//   - keys:   khoá đang tin.
//
// Trả phần đầu gồm mọi chữ ký số của stored, cộng các chữ ký số đã kiểm đúng của sent mà
// stored chưa có bản đúng: một chữ ký số hỏng trong sent không đè lên chữ ký số đang tốt.
// Vượt 4 thì bỏ chữ ký số của khoá không còn tin; vẫn vượt thì trả RejectError với
// ReasonSignatureLimit.
func mergeSignatures(stored, sent packagecontract.Header, keys packagecontract.TrustedKeys) (packagecontract.Header, error) {
	merged := packagecontract.Header{Manifest: stored.Manifest, Signatures: slices.Clone(stored.Signatures)}
	have := goodSignatures(stored, keys)
	for _, signature := range goodSignatures(sent, keys) {
		if hasKey(have, signature.KeyID) {
			continue
		}
		// Bản trong kho có thể mang chữ ký số hỏng của chính khoá này: thay nó.
		merged.Signatures = slices.DeleteFunc(merged.Signatures, func(s packagecontract.Signature) bool { return s.KeyID == signature.KeyID })
		merged.Signatures = append(merged.Signatures, signature)
	}
	if len(merged.Signatures) > packagecontract.MaxSignatures {
		merged.Signatures = goodSignatures(merged, keys)
	}
	if len(merged.Signatures) > packagecontract.MaxSignatures {
		return packagecontract.Header{}, refuse(contract.ReasonSignatureLimit, "gói đã đủ %d chữ ký số của các khoá đang tin", packagecontract.MaxSignatures)
	}
	return merged, nil
}

// sameSignatures cho biết hai phần đầu có đúng cùng các chữ ký số không, để khỏi ghi lại
// package.manifest khi không có gì đổi.
func sameSignatures(a, b packagecontract.Header) bool {
	return slices.EqualFunc(a.Signatures, b.Signatures, func(x, y packagecontract.Signature) bool {
		return x.KeyID == y.KeyID && slices.Equal(x.DER, y.DER)
	})
}
