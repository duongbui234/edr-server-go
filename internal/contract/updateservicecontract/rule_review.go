package updateservicecontract

import updatev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/updateservice/v1"

// Tình trạng của gói luật ở Detection engine (06.20 mục 8.3): tên ở REST, trùng chữ với cột
// package.rule_review.
const (
	ReviewWaiting  = "waiting"  // Chưa giao được cho Detection engine.
	ReviewPending  = "pending"  // Đã giao, chờ người xem trước.
	ReviewRejected = "rejected" // Có luật sai, không dùng được.
	ReviewApplied  = "applied"  // Đang dùng.
)

// reviewNames đổi giá trị của hợp đồng sang tên.
var reviewNames = map[updatev1.RulePackageReview]string{
	updatev1.RulePackageReview_RULE_PACKAGE_REVIEW_UNSPECIFIED: "", // Không phải gói luật.
	updatev1.RulePackageReview_RULE_PACKAGE_REVIEW_WAITING:     ReviewWaiting,
	updatev1.RulePackageReview_RULE_PACKAGE_REVIEW_PENDING:     ReviewPending,
	updatev1.RulePackageReview_RULE_PACKAGE_REVIEW_REJECTED:    ReviewRejected,
	updatev1.RulePackageReview_RULE_PACKAGE_REVIEW_APPLIED:     ReviewApplied,
}

// ReviewName đổi tình trạng gói luật sang tên ở REST và trong database; rỗng khi không phải gói luật. Trả false
// khi giá trị nằm ngoài enum, tức Update Service là bản mới hơn.
func ReviewName(review updatev1.RulePackageReview) (string, bool) {
	name, ok := reviewNames[review]
	return name, ok
}

// Review đổi tên trong database sang giá trị của hợp đồng. Tên rỗng hay lạ trả UNSPECIFIED.
func Review(name string) updatev1.RulePackageReview {
	for review, candidate := range reviewNames {
		if candidate == name {
			return review
		}
	}
	return updatev1.RulePackageReview_RULE_PACKAGE_REVIEW_UNSPECIFIED
}
