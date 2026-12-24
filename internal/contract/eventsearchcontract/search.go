// Package eventsearchcontract giữ tuyến, hành động và giới hạn chung của 06.23 mục 3.
package eventsearchcontract

import (
	"strings"
	"time"
)

const (
	// EventsPath: tuyến REST tra danh sách sự kiện (06.23 mục 3, "Phần bổ sung Phase 2"), API
	// Gateway phục vụ và chuyển sang Event Search qua ReadEvents.
	EventsPath = "/api/v1/events"
	// SearchPath: tuyến POST tìm sự kiện bằng câu truy vấn (LLD 9.9 mục 10), chuyển
	// sang Event Search qua SearchEvents. Hành động là EventsRead, có CSRF.
	SearchPath = EventsPath + "/search"
	// EventPath: tuyến REST đọc một sự kiện theo event_id (06.23 mục 3, "Phần bổ sung Phase 2").
	EventPath = EventsPath + "/{event_id}"
	// ProcessTreePath: GET cây tiến trình quanh một sự kiện (LLD 9.9 mục 9), tham số
	// event_time là giờ phát sinh của sự kiện đó.
	ProcessTreePath = EventPath + "/process-tree"
	// LastIngestPath: tuyến REST đọc giờ nhận gần nhất của một bản cài trên
	// một Máy (06.23 mục 3, "Phần bổ sung Phase 2"), cho trang Máy của Web Console.
	LastIngestPath = "/api/v1/machines/{machine_id}/installations/{agent_id}/last-ingest"
	// EventsRead: hành động phân quyền của ba tuyến sự kiện; Identity &
	// Access kiểm vai trò có hành động này trước khi API Gateway gọi Event
	// Search.
	EventsRead = "events.read"
	// CollectionPath: tuyến REST tình trạng thu thập theo chặng (06.23 mục 3,
	// "Phần bổ sung Phase 2"), chuyển sang Event Search qua ReadCollection.
	CollectionPath = "/api/v1/collection/status"
	// CollectionRead: hành động phân quyền của CollectionPath.
	CollectionRead = "collection.read"
	// CollectionNoData: trạng thái chặng khi thiếu số đo hợp lệ (Console hiện
	// "Chưa có số liệu").
	CollectionNoData = "no_data"
	// CollectionNormal: trạng thái chặng khi bản ghi chờ lâu nhất dưới 60 giây
	// và đích không lỗi (LLD 9.1 mục 5.2).
	CollectionNormal = "normal"
	// CollectionSlow: trạng thái chặng khi bản ghi chờ lâu nhất từ 60 giây,
	// hoặc đích vừa bắt đầu lỗi (LLD 9.1 mục 5.2).
	CollectionSlow = "slow"
	// CollectionDegraded: trạng thái chặng khi bản ghi chờ lâu nhất từ 300
	// giây, hoặc đích lỗi liên tục từ 60 giây (LLD 9.1 mục 5.2).
	CollectionDegraded = "degraded"

	// Domain: domain của ErrorInfo trong lỗi Event Search trả API Gateway;
	// API Gateway chỉ đổi reason của đúng domain này thành mã HTTP.
	Domain = "event-search.edr"
	// RangeLimitReason: reason khi khoảng thời gian vượt MaxRange
	// (INVALID_ARGUMENT, HTTP 400).
	RangeLimitReason = "EVENT_TIME_RANGE_LIMIT"
	// PageLimitReason: reason khi cỡ trang vượt MaxPage (INVALID_ARGUMENT,
	// HTTP 400).
	PageLimitReason = "EVENT_PAGE_LIMIT"
	// UserLimitReason: reason khi một người dùng đã có đủ lượt tra cứu đồng
	// thời (RESOURCE_EXHAUSTED, HTTP 429).
	UserLimitReason = "EVENT_USER_QUERY_LIMIT"
	// GlobalLimitReason: reason khi toàn lab đã có đủ lượt tra cứu đồng thời
	// (RESOURCE_EXHAUSTED, HTTP 429).
	GlobalLimitReason = "EVENT_GLOBAL_QUERY_LIMIT"
	// QueryInvalidReason: reason khi câu truy vấn của SearchEvents sai (INVALID_ARGUMENT,
	// HTTP 400). Mỗi chỗ sai đi kèm một detail QueryProblem.
	QueryInvalidReason = "EVENT_QUERY_INVALID"
	// TooManyGroupsReason: reason khi trường sau "stats count by" có hơn MaxGroupValues
	// giá trị khác nhau (INVALID_ARGUMENT, HTTP 400).
	TooManyGroupsReason = "EVENT_TOO_MANY_GROUPS"
	// TimeoutReason: reason khi truy vấn ClickHouse vượt QueryTimeout (HTTP
	// 503).
	TimeoutReason = "EVENT_QUERY_TIMEOUT"
	// EventNoProcessReason: reason khi sự kiện không gắn tiến trình nào nên không có cây
	// (INVALID_ARGUMENT, HTTP 400, LLD 9.9 mục 9.2).
	EventNoProcessReason = "EVENT_NO_PROCESS"

	// MaxRange: khoảng thời gian dài nhất của một lượt tra cứu (06.23: 30
	// ngày), để một truy vấn không quét cả kho.
	MaxRange = 30 * 24 * time.Hour
	// DefaultRange: khoảng mặc định khi yêu cầu không ghi from/to (24 giờ).
	DefaultRange = 24 * time.Hour
	// QueryTimeout: hạn của một truy vấn ClickHouse; quá hạn thì trả
	// TimeoutReason thay vì giữ kết nối.
	QueryTimeout = 30 * time.Second
	// ProcessTreeTimeLimit: thời gian dựng một cây tiến trình; hết giờ thì trả phần đã
	// dựng (LLD 9.9 mục 9.2).
	ProcessTreeTimeLimit = 15 * time.Second
	// DefaultPage: cỡ trang khi yêu cầu không ghi limit.
	DefaultPage = 50
	// MaxPage: cỡ trang lớn nhất; lớn hơn thì trả PageLimitReason.
	MaxPage = 200
	// MaxSearchBody: thân yêu cầu nhiều nhất của SearchPath. Trần chung 8 KiB của
	// API Gateway từ chối một câu 8.192 ký tự hợp lệ.
	MaxSearchBody = 64 << 10
	// MaxGroups là số nhóm lớn nhất mà một bảng đếm trả về (LLD 9.9 mục 6).
	MaxGroups = 1_000
	// MaxGroupValues là số giá trị khác nhau nhiều nhất của trường đếm; hơn thì trả
	// TooManyGroupsReason.
	MaxGroupValues = 20_000
	// MaxEventRefs: số sự kiện nhiều nhất của một lượt đọc theo ID (refs), bằng
	// số sự kiện mẫu của một cảnh báo và cỡ một trang "Xem tất cả" (06.19 mục 6.4).
	MaxEventRefs = 50
	// MaxUserQueries: số lượt tra cứu một người dùng được chạy cùng lúc trên
	// một instance Event Search (06.23 mục 3); lượt kế tiếp trả
	// UserLimitReason thay vì xếp hàng.
	MaxUserQueries = 2
	// MaxGlobalQueries: số lượt tra cứu cả lab được chạy cùng lúc trên một
	// instance Event Search (06.23 mục 3), để ClickHouse không nhận quá số
	// truy vấn nó chịu được; lượt kế tiếp trả GlobalLimitReason.
	MaxGlobalQueries = 8
)

// ValidEventID kiểm ID từ đường dẫn, cursor hoặc kho theo 06.4.
func ValidEventID(id string) bool {
	return len(id) == 64 && !strings.ContainsFunc(id, func(r rune) bool {
		return (r < '0' || r > '9') && (r < 'a' || r > 'f')
	})
}
