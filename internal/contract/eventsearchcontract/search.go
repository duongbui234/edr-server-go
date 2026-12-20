// Package eventsearchcontract giữ tuyến, hành động và giới hạn chung của 06.23 mục 3.
package eventsearchcontract

import (
	"strings"
	"time"
)

const (
	EventsPath       = "/api/v1/events"
	EventPath        = EventsPath + "/{event_id}"
	LastIngestPath   = "/api/v1/machines/{machine_id}/installations/{agent_id}/last-ingest"
	EventsRead       = "events.read"
	CollectionPath   = "/api/v1/collection/status"
	CollectionRead   = "collection.read"
	CollectionNoData = "no_data" // Thiếu số đo hợp lệ cho chặng.

	Domain      = "event-search.edr" // Nguồn lý do lỗi nội bộ cho API Gateway.
	RangeLimit  = "EVENT_TIME_RANGE_LIMIT"
	PageLimit   = "EVENT_PAGE_LIMIT"
	UserLimit   = "EVENT_USER_QUERY_LIMIT"
	GlobalLimit = "EVENT_GLOBAL_QUERY_LIMIT"
	Timeout     = "EVENT_QUERY_TIMEOUT"

	MaxRange     = 30 * 24 * time.Hour
	DefaultRange = 24 * time.Hour
	QueryTimeout = 30 * time.Second
	DefaultPage  = 50
	MaxPage      = 200
)

// ValidEventID kiểm ID từ đường dẫn, cursor hoặc kho theo 06.4.
func ValidEventID(id string) bool {
	return len(id) == 64 && !strings.ContainsFunc(id, func(r rune) bool {
		return (r < '0' || r > '9') && (r < 'a' || r > 'f')
	})
}
