package eventsearchcontract

import "time"

// Truy vấn đã lưu (LLD 9.9 mục 7 và 10).
const (
	// SavedQueriesPath: GET trả truy vấn của mình và truy vấn được chia sẻ (hành động
	// EventsRead); POST lưu mới (SavedQueriesWrite).
	SavedQueriesPath = "/api/v1/saved-queries"
	// SavedQueryPath: PUT sửa, DELETE xoá một truy vấn (SavedQueriesWrite), kèm số bản
	// người gọi đang thấy.
	SavedQueryPath = SavedQueriesPath + "/{query_id}"
	// SavedQueriesWrite: hành động phân quyền của các tuyến ghi. Chỉ Administrator và SOC
	// Analyst có; Read-only chỉ xem và chạy truy vấn chia sẻ.
	SavedQueriesWrite = "saved_queries.write"

	// MaxSavedQueries là số truy vấn mỗi người lưu được.
	MaxSavedQueries = 100
	// MaxSavedQueryName là số ký tự tối đa của tên.
	MaxSavedQueryName = 100
	// MinSavedRange, MaxSavedRange giới hạn khoảng giờ tính lùi từ lúc chạy.
	MinSavedRange = time.Minute
	MaxSavedRange = MaxRange

	// SavedQueryChangedReason: số bản gửi kèm đã cũ; người khác vừa sửa.
	SavedQueryChangedReason = "SAVED_QUERY_CHANGED"
	// SavedQueryNameReason: người lưu đã có truy vấn cùng tên.
	SavedQueryNameReason = "SAVED_QUERY_NAME_TAKEN"
	// SavedQueryLimitReason: người lưu đã đủ MaxSavedQueries truy vấn.
	SavedQueryLimitReason = "SAVED_QUERY_LIMIT"
)
