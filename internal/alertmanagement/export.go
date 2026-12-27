package alertmanagement

// Dựng tệp xuất CEF và STIX 2.1 từ hồ sơ cảnh báo đã đọc (06.19 mục 7). Tệp này
// không chạm mạng hay database: cùng một đầu vào luôn ra cùng một tệp.

import (
	"bytes"
	"cmp"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
)

// exportRecord là một cảnh báo đã đọc đủ để xuất: phần Alert của danh sách, cộng
// vài thứ chỉ tệp xuất cần. Mọi phần gắn với Máy chỉ gồm những gì người xuất được
// xem, vì store đã lọc theo phạm vi trước khi đưa tới đây.
type exportRecord struct {
	Alert                                      // Các cột của cảnh báo, LatestHostname là tên Máy thấy gần nhất trong phạm vi.
	CreatedAt       time.Time                  // Giờ nhận bản tin đầu, theo đồng hồ PostgreSQL. STIX dùng làm "created".
	StatusChangedAt time.Time                  // Lần đổi trạng thái gần nhất, zero khi chưa ai đổi.
	Agents          []alertcontract.Agent      // Bản cài trong phạm vi, thấy gần nhất trước, mỗi bản cài một dòng.
	Observables     []alertcontract.Observable // Đối tượng của cả cảnh báo, thứ tự bất kỳ.
	Disposition     int                        // Kết quả xử lý của sự kiện mẫu muộn nhất trong phạm vi, 0 khi không có.
	IoC             string                     // Giá trị chỉ dấu đã khớp của cả cảnh báo (cột ioc_value), rỗng khi không phải cảnh báo IoC.
}

// buildCEF dựng tệp CEF, mỗi cảnh báo đúng một dòng kết thúc bằng xuống dòng, theo
// đúng thứ tự của records. Đây là bước dựng tệp của luồng xuất. Dòng do
// alertcontract.BuildCEF dựng, cùng hàm với phần gửi SIEM, nên việc thoát ký tự và
// trần cỡ dòng nằm ở đó (06.22 mục 7).
//
// Tham số records là hồ sơ đã lọc theo phạm vi. Trả nội dung tệp, không có lỗi:
// mọi đầu vào đều viết ra được.
func buildCEF(records []exportRecord) []byte {
	var out bytes.Buffer
	for _, r := range records {
		out.Write(alertcontract.BuildCEF(cefLine(r)))
		out.WriteByte('\n') // Ngăn hai dòng; bản thân dòng không bao giờ có ký tự này.
	}
	return out.Bytes()
}

// cefLine đổi hồ sơ của một cảnh báo sang dữ kiện của dòng CEF trong tệp xuất: số
// liệu của cả cảnh báo, có trạng thái, không có ID bản tin.
//
// Tham số r đã lọc theo phạm vi, nên số Máy và tên Máy trên dòng không lộ Máy mà
// người xuất không được xem.
func cefLine(r exportRecord) alertcontract.CEFLine {
	return alertcontract.CEFLine{
		AlertID:     r.ID,                           // Để tra ngược về cảnh báo.
		RuleID:      r.RuleID,                       // Loại sự kiện ở SIEM.
		Title:       r.Title,                        // Tên hiện cho người đọc.
		Severity:    int(r.Severity),                // Mức độ OCSF.
		Source:      alertcontract.Source(r.Source), // Ra cat; cũng quyết định có viết IoC không.
		FirstSeen:   r.FirstSeen,                    // Đầu khoảng của cả cảnh báo.
		LastSeen:    r.LastSeen,                     // Cuối khoảng của cả cảnh báo.
		Count:       r.EventCount,                   // Tổng số lần, không phải phần tăng thêm.
		Observables: r.Observables,                  // Địa chỉ, tài khoản, tệp của cả cảnh báo.
		// dhost là Máy thấy gần nhất trong phạm vi.
		LatestHostname: r.LatestHostname,
		// Lấy từ cột đếm của kho, không đếm Agents: Agents bị cắt ở maxExportMachines,
		// còn số Máy phải đủ.
		HostCount:   int(r.AgentCount),
		Agents:      r.Agents,      // Tên cho cs4, đã lọc theo phạm vi.
		IoC:         r.IoC,         // Giá trị chỉ dấu đầy đủ.
		Disposition: r.Disposition, // Kết quả xử lý tại máy.
		Status:      r.Status,      // Chỉ tệp xuất có trạng thái (Q5).
		Attacks:     r.Attacks,     // Kỹ thuật MITRE.
	}
}

// stixNamespace là không gian UUIDv5 riêng của EDR Server cho các đối tượng STIX
// không phải đối tượng quan sát. Đổi giá trị này là mọi ID đổi theo, và nền tảng
// đã nạp tệp cũ sẽ có hai bản của cùng một cảnh báo.
var stixNamespace = uuid.MustParse("3f55f3d7-5e08-497f-a2d7-16b6ccb86d75")

// scoNamespace là không gian STIX 2.1 quy định cho ID của đối tượng quan sát
// (SCO), để mọi công cụ tính ra cùng ID cho cùng một địa chỉ, tệp hay tài khoản.
var scoNamespace = uuid.MustParse("00abedb4-aa42-466c-9c01-fed23315a9b7")

const (
	// stixFixedTime là "created" và "modified" của những đối tượng không bao giờ đổi
	// nội dung (indicator, attack-pattern, relationship). STIX coi cùng ID, cùng
	// "modified" là cùng một nội dung, nên mốc này không được tính theo giờ xuất.
	stixFixedTime = "2026-01-01T00:00:00.000Z"
	// stixMaxCount là trần của "count" và "number_observed" trong STIX 2.1.
	stixMaxCount = 999_999_999
)

// stixSeverity là nhãn mức độ của sighting, theo severity_id của OCSF.
var stixSeverity = map[uint32]string{2: "low", 3: "medium", 4: "high", 5: "critical"}

// stixObject là một đối tượng STIX. Dùng map để encoding/json viết khoá theo một
// thứ tự cố định, nên xuất hai lần ra cùng một tệp.
type stixObject map[string]any

// stixBundle gom đối tượng của một lần xuất, mỗi ID một lần, theo thứ tự thêm.
type stixBundle struct {
	objects []stixObject    // Nội dung "objects" của bundle.
	seen    map[string]bool // ID đã có: nhiều cảnh báo cùng luật, cùng Máy dùng chung một đối tượng.
}

// add thêm object nếu ID của nó chưa có. Trả ID đó để bên gọi tham chiếu.
func (b *stixBundle) add(object stixObject) string {
	id := object["id"].(string)
	if !b.seen[id] {
		b.seen[id] = true
		b.objects = append(b.objects, object)
	}
	return id
}

// stixID trả ID dạng "<loại>--<UUIDv5>" tính từ name, ổn định giữa các lần xuất.
// Tham số kind là loại đối tượng STIX, name là khoá phân biệt trong loại đó.
func stixID(kind, name string) string {
	return kind + "--" + uuid.NewSHA1(stixNamespace, []byte(kind+":"+name)).String()
}

// stixTime đổi giờ về dạng STIX yêu cầu: UTC, tới mili giây.
func stixTime(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000Z") }

// stixMachine là một Máy của where_sighted_refs, gộp từ mọi cảnh báo có nó.
type stixMachine struct {
	name     string    // Tên Máy theo cảnh báo nhận bản tin muộn nhất.
	modified time.Time // Giờ nhận bản tin muộn nhất đó.
}

// buildSTIX dựng một bundle STIX 2.1 cho cả lần xuất (06.19 mục 7): mỗi cảnh báo
// một sighting của indicator ứng với luật và phiên bản; kèm kỹ thuật MITRE, Máy đã
// thấy và đối tượng quan sát được. Đây là bước dựng tệp của luồng xuất.
//
// Tham số records là hồ sơ đã lọc theo phạm vi. Trả nội dung JSON; lỗi chỉ khi
// không mã hoá được JSON.
func buildSTIX(records []exportRecord) ([]byte, error) {
	bundle := &stixBundle{seen: map[string]bool{}}

	// Gộp Máy trước: cùng một identity phải mang cùng nội dung dù nhiều cảnh báo
	// thấy nó với tên khác nhau.
	machines := map[uuid.UUID]stixMachine{}
	for _, r := range records {
		for _, a := range r.Agents {
			if old, seen := machines[a.ID]; !seen || r.LastReceived.After(old.modified) {
				machines[a.ID] = stixMachine{name: cmp.Or(a.Hostname, a.ID.String()), modified: r.LastReceived}
			}
		}
	}

	var ids []string // ID cảnh báo, để tính ID của bundle.
	for _, r := range records {
		ids = append(ids, r.ID.String())
		if err := addSighting(bundle, r, machines); err != nil {
			return nil, err
		}
	}
	slices.Sort(ids) // Cùng tập cảnh báo ra cùng ID bundle, dù chọn theo thứ tự nào.

	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false) // Giữ <, > và & nguyên dạng, tệp không dành để chèn vào HTML.
	if err := encoder.Encode(map[string]any{
		"type": "bundle", "id": stixID("bundle", strings.Join(ids, ",")), "objects": bundle.objects,
	}); err != nil {
		return nil, fmt.Errorf("mã hoá bundle STIX: %w", err)
	}
	return out.Bytes(), nil
}

// addSighting thêm mọi đối tượng của một cảnh báo vào bundle, sighting đứng cuối
// vì nó tham chiếu các đối tượng còn lại.
//
// Tham số: bundle đang dựng, r là cảnh báo, machines là Máy đã gộp của cả lần xuất.
// Trả lỗi khi không tính được ID của một đối tượng quan sát.
func addSighting(bundle *stixBundle, r exportRecord, machines map[uuid.UUID]stixMachine) error {
	rule := r.RuleID.String() + ":" + strconv.FormatUint(uint64(r.RuleVersion), 10)
	// Indicator chỉ ghi ID và phiên bản luật: truy vấn của luật không được rời hệ
	// thống, vì kẻ tấn công đọc được sẽ biết cách né.
	indicator := bundle.add(stixObject{
		// type, spec_version và id là ba trường mọi đối tượng STIX 2.1 phải có. ID tính
		// từ luật và phiên bản nên xuất lại cho cùng đối tượng, bên nhận không bị trùng.
		"type": "indicator", "spec_version": "2.1", "id": stixID("indicator", rule),
		// Giờ cố định: luật không có mốc riêng ở đây, lấy giờ xuất thì hai lần xuất khác nhau.
		"created": stixFixedTime, "modified": stixFixedTime, "valid_from": stixFixedTime,
		"name":         fmt.Sprintf("Luật EDR %s phiên bản %d", r.RuleID, r.RuleVersion),   // Để người đọc nhận ra luật.
		"pattern":      fmt.Sprintf("rule_id=%s rule_version=%d", r.RuleID, r.RuleVersion), // Indicator bắt buộc có pattern; chỉ ghi mã luật.
		"pattern_type": "edr-rule",                                                         // Loại riêng, để công cụ khác không chạy chuỗi trên như một mẫu STIX.
	})
	for _, code := range r.Attacks {
		technique := bundle.add(stixObject{
			// ID tính từ mã kỹ thuật nên mọi cảnh báo dùng chung một đối tượng.
			"type": "attack-pattern", "spec_version": "2.1", "id": stixID("attack-pattern", code),
			"created": stixFixedTime, "modified": stixFixedTime, "name": code,
			// Cách STIX nối tới MITRE ATT&CK; thiếu thì mã chỉ là một cái tên.
			"external_references": []stixObject{{"source_name": "mitre-attack", "external_id": code}},
		})
		bundle.add(stixObject{
			"type": "relationship", "spec_version": "2.1", "id": stixID("relationship", rule+":"+code),
			"created": stixFixedTime, "modified": stixFixedTime,
			// Luật "chỉ ra" kỹ thuật; thiếu quan hệ thì bên nhận không biết hai đối tượng liên quan.
			"relationship_type": "indicates", "source_ref": indicator, "target_ref": technique,
		})
	}

	// "modified" là lần muộn hơn giữa bản tin cuối và lần đổi trạng thái cuối, và
	// không bao giờ trước "created".
	modified := slices.MaxFunc([]time.Time{r.CreatedAt, r.LastReceived, r.StatusChangedAt}, time.Time.Compare)
	sighting := stixObject{
		// Một cảnh báo là một sighting, ID tính từ ID cảnh báo.
		"type": "sighting", "spec_version": "2.1", "id": stixID("sighting", r.ID.String()),
		"created": stixTime(r.CreatedAt), "modified": stixTime(modified), // Bên nhận giữ bản có modified muộn hơn.
		"first_seen": stixTime(r.FirstSeen), "last_seen": stixTime(r.LastSeen), // Khoảng giờ phát sinh, theo đồng hồ của Máy.
		"count":               min(r.EventCount, stixMaxCount),                                           // Số lần xuất hiện, cắt ở trần của STIX.
		"sighting_of_ref":     indicator,                                                                 // Thấy cái gì: luật đã khớp. Trường bắt buộc.
		"description":         r.Title,                                                                   // Tên cảnh báo cho người đọc.
		"labels":              []string{"severity:" + stixSeverity[r.Severity], "status:" + r.Status},    // STIX không có trường mức độ và trạng thái.
		"external_references": []stixObject{{"source_name": "EDR Server", "external_id": r.ID.String()}}, // Để tra ngược về cảnh báo.
	}

	var sightedOn []string
	for _, a := range r.Agents {
		machine := machines[a.ID]
		modified := stixTime(machine.modified)
		if modified < stixFixedTime { // Chuỗi cùng một khuôn nên so được như chữ.
			modified = stixFixedTime
		}
		sightedOn = append(sightedOn, bundle.add(stixObject{
			// Mỗi bản cài một identity, ID tính từ ID bản cài nên đổi tên Máy không sinh đối tượng mới.
			"type": "identity", "spec_version": "2.1", "id": stixID("identity", a.ID.String()),
			"created": stixFixedTime, "modified": modified,
			"name": machine.name, "identity_class": "system", // "system": một máy, không phải người hay tổ chức.
		}))
	}
	if len(sightedOn) > 0 { // STIX không cho mảng rỗng.
		sighting["where_sighted_refs"] = sightedOn
	}

	observed, err := addObservables(bundle, r.Observables)
	if err != nil {
		return err
	}
	if len(observed) > 0 { // observed-data phải trỏ tới ít nhất một đối tượng.
		sighting["observed_data_refs"] = []string{bundle.add(stixObject{
			// Gom đối tượng quan sát của cảnh báo này.
			"type": "observed-data", "spec_version": "2.1", "id": stixID("observed-data", r.ID.String()),
			"created": stixTime(r.CreatedAt), "modified": stixTime(modified),
			"first_observed": stixTime(r.FirstSeen), "last_observed": stixTime(r.LastSeen), // Hai trường bắt buộc.
			"number_observed": max(1, min(r.EventCount, stixMaxCount)), // STIX bắt từ 1.
			"object_refs":     observed,                                // Địa chỉ, tài khoản, tệp đã thấy.
		})}
	}
	bundle.add(sighting)
	return nil
}

// addObservables thêm đối tượng quan sát được (địa chỉ, tài khoản, tệp) vào bundle
// và trả ID của chúng, không lặp. Đối tượng không có khuôn STIX tương ứng (đường
// dẫn, mức toàn vẹn của tiến trình) và giá trị sai dạng thì bỏ qua, để tệp luôn
// đúng schema.
//
// Tham số: observables theo thứ tự bất kỳ. Trả lỗi khi không mã hoá được JSON.
func addObservables(bundle *stixBundle, observables []alertcontract.Observable) ([]string, error) {
	sorted := slices.SortedFunc(slices.Values(observables), func(a, b alertcontract.Observable) int {
		return cmp.Or(cmp.Compare(a.Type, b.Type), cmp.Compare(a.Name, b.Name), cmp.Compare(a.Value, b.Value))
	})
	var refs []string
	for _, o := range sorted {
		kind, properties := stixCyberObservable(o)
		if kind == "" {
			continue
		}
		// ID của SCO tính từ JSON chuẩn hoá (RFC 8785) của đúng các thuộc tính nhận
		// diện. Mỗi loại ở đây chỉ có một thuộc tính nên JSON thường đã là chuẩn.
		var canonical bytes.Buffer
		encoder := json.NewEncoder(&canonical)
		encoder.SetEscapeHTML(false)
		if err := encoder.Encode(properties); err != nil {
			return nil, fmt.Errorf("mã hoá đối tượng STIX: %w", err)
		}
		id := kind + "--" + uuid.NewSHA1(scoNamespace, bytes.TrimSuffix(canonical.Bytes(), []byte("\n"))).String()
		object := stixObject{"type": kind, "spec_version": "2.1", "id": id}
		maps.Copy(object, properties)
		bundle.add(object)
		if !slices.Contains(refs, id) { // Cùng địa chỉ ở cả nguồn lẫn đích chỉ tham chiếu một lần.
			refs = append(refs, id)
		}
	}
	return refs, nil
}

// stixCyberObservable đổi một đối tượng của cảnh báo sang loại và thuộc tính nhận
// diện của STIX. Trả loại rỗng khi không có khuôn tương ứng.
func stixCyberObservable(o alertcontract.Observable) (string, stixObject) {
	switch {
	case o.Type == alertcontract.ObservableIP:
		address, err := netip.ParseAddr(o.Value)
		if err != nil {
			return "", nil
		}
		if address.Is4() {
			return "ipv4-addr", stixObject{"value": address.String()}
		}
		return "ipv6-addr", stixObject{"value": address.String()}
	case o.Type == alertcontract.ObservableUser:
		return "user-account", stixObject{"account_login": o.Value}
	case o.Type == alertcontract.ObservableFileName:
		return "file", stixObject{"name": o.Value}
	case o.Type == alertcontract.ObservableHash && o.Name == "file.hash.sha256":
		if raw, err := hex.DecodeString(o.Value); err != nil || len(raw) != 32 {
			return "", nil
		}
		return "file", stixObject{"hashes": stixObject{"SHA-256": o.Value}}
	}
	return "", nil
}
