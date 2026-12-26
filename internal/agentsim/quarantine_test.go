package agentsim

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	scanv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/scan/v1"
	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
)

// Tệp dùng trong phần lớn các ca: hoadon.dll của ví dụ ở LLD 9.4 mục 2, bộ quét coi là LabTrojan.
const (
	invoicePath = `C:\KeToan\bin\hoadon.dll`
	invoiceBody = detectionMarker + "LabTrojan\nhoá đơn"
)

// fileLab chạy fileGuard trên một tệp trạng thái thật, không cần phiên hay runner.
type fileLab struct {
	t     *testing.T
	path  string
	st    *State
	guard *fileGuard
}

// newFileLab mở tệp trạng thái ở path (tạo nếu chưa có) như Agent vừa khởi động: đã xử lý xong sổ cách ly dở.
func newFileLab(t *testing.T, path string, support FileSupport) *fileLab {
	t.Helper()
	st, err := OpenState(t.Context(), path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = st.Close() })
	skipSync(t, st)
	l := &fileLab{t: t, path: path, st: st, guard: newFileGuard(Config{Files: &support, Log: slog.New(slog.DiscardHandler)}, st, nil)}
	require.NoError(t, l.guard.recover(t.Context()))
	return l
}

// migratedState là nội dung một tệp trạng thái trống đã chạy đủ migration, dựng một lần cho cả gói: mở mới từ đầu là hơn
// mười giao dịch đẩy xuống đĩa, mà các bài ở đây cần hàng trăm tệp.
var migratedState = sync.OnceValues(func() ([]byte, error) {
	dir, err := os.MkdirTemp("", "agentsim-")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	path := filepath.Join(dir, "agent.db")
	st, err := OpenState(context.Background(), path)
	if err != nil {
		return nil, err
	}
	if err := st.Close(); err != nil { // Đóng thì tệp -wal được gộp vào tệp chính.
		return nil, err
	}
	return os.ReadFile(path) // #nosec G304 -- tệp vừa tạo ở trên.
})

// tempState trả đường dẫn một tệp trạng thái trống của riêng bài thử.
func tempState(t *testing.T) string {
	t.Helper()
	body, err := migratedState()
	require.NoError(t, err)
	path := filepath.Join(t.TempDir(), "agent.db")
	require.NoError(t, os.WriteFile(path, body, 0o600))
	return path
}

// skipSync bỏ việc đẩy từng commit xuống đĩa cho nhanh. Bài thử giả Agent bị giết, không giả mất điện: thứ đã commit vẫn
// đọc được từ bộ nhớ đệm của hệ điều hành.
func skipSync(t *testing.T, st *State) {
	t.Helper()
	_, err := st.db.ExecContext(t.Context(), `PRAGMA synchronous = OFF`)
	require.NoError(t, err)
}

// setSection áp một nội dung policy như server vừa gửi.
func setSection(t *testing.T, st *State, section uplinkv1.PolicySection, content []byte) {
	t.Helper()
	require.NoError(t, st.savePolicySection(t.Context(), sectionOf(section, content),
		func(context.Context, *sql.Tx) error { return nil }, func() error { return nil }))
}

// except đặt danh sách ngoại lệ tệp gồm đúng các nội dung contents.
func except(t *testing.T, st *State, contents ...string) {
	t.Helper()
	setSection(t, st, exceptionSection, encoded(t, &uplinkv1.FileExceptionsV1{Sha256: hashesOf(contents...)}))
}

// scan quét cả đĩa giả một lần.
func (l *fileLab) scan() DiskScan {
	l.t.Helper()
	got, err := l.guard.scan(l.t.Context(), func() {})
	require.NoError(l.t, err)
	return got
}

// quarantined đọc sổ cách ly.
func quarantined(t *testing.T, st *State) []QuarantinedFile {
	t.Helper()
	items, err := st.Quarantine(t.Context())
	require.NoError(t, err)
	return items
}

// scanItems đọc mọi bản ghi luồng SCAN đang chờ gửi, qua mọi lô.
func scanItems(t *testing.T, st *State) []*scanv1.ScanItemV1 {
	t.Helper()
	rows, err := st.db.QueryContext(t.Context(), `SELECT item FROM queue_record WHERE stream = ? ORDER BY seq`, int(uplinkv1.Stream_STREAM_SCAN))
	require.NoError(t, err)
	defer func() { require.NoError(t, rows.Close()) }()
	var out []*scanv1.ScanItemV1
	for rows.Next() {
		var raw []byte
		require.NoError(t, rows.Scan(&raw))
		item := &scanv1.ScanItemV1{}
		require.NoError(t, proto.Unmarshal(raw, item))
		out = append(out, item)
	}
	require.NoError(t, rows.Err())
	return out
}

// quarantineEvents là scanItems, chỉ lấy sự kiện cách ly, dạng "ISOLATE <mã mục>".
func quarantineEvents(t *testing.T, st *State) []string {
	t.Helper()
	var out []string
	for _, item := range scanItems(t, st) {
		if e := item.GetQuarantineEvent(); e != nil {
			require.Equal(t, scanv1.QuarantineEvent_OUTCOME_SUCCESS, e.GetOutcome())
			out = append(out, strings.TrimPrefix(e.GetAction().String(), "ACTION_")+" "+e.GetItemId())
		}
	}
	return out
}

// alerts đọc các cảnh báo tại máy đang chờ gửi.
func alerts(t *testing.T, st *State) []*uplinkv1.EndpointAlertV1 {
	t.Helper()
	batch, err := st.pending(t.Context(), uplinkv1.Stream_STREAM_ALERT, 1000, 1<<20)
	require.NoError(t, err)
	var out []*uplinkv1.EndpointAlertV1
	for _, raw := range batch.items {
		var item uplinkv1.AlertItemV1
		require.NoError(t, proto.Unmarshal(raw, &item))
		out = append(out, item.GetFinding())
	}
	return out
}

// copyState chép nguyên các tệp trạng thái, như ảnh đĩa đúng lúc Agent bị giết. Tệp khoá của việc gỡ có thể chưa có.
func copyState(t *testing.T, from, to string) {
	t.Helper()
	for _, suffix := range stateFileSuffixes {
		body, err := os.ReadFile(from + suffix) // #nosec G304 -- tệp của chính bài thử.
		if suffix == removalSuffix && errors.Is(err, os.ErrNotExist) {
			continue
		}
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(to+suffix, body, 0o600))
	}
}

// fullQueue làm hàng đợi của st đầy (true) hoặc có chỗ lại (false).
func fullQueue(t *testing.T, st *State, full bool) {
	t.Helper()
	delta := DefaultQueueLimitBytes
	if !full {
		delta = -delta
	}
	_, err := st.db.ExecContext(t.Context(), `UPDATE queue_usage SET payload_bytes = payload_bytes + ? WHERE id = 1`, delta)
	require.NoError(t, err)
}

// Cách ly một tệp: tệp rời đĩa, sổ có đủ thứ để trả lại, sự kiện mang bốn trường của Đợt 3, và cảnh báo dẫn được tới
// mục cách ly.
func TestScanQuarantinesAndReports(t *testing.T) {
	l := newFileLab(t, tempState(t), FileSupport{})
	_, err := l.st.PutFile(t.Context(), DiskFile{Path: invoicePath, Content: []byte("hoá đơn"), Detection: "LabTrojan", Owner: `KT05\ketoan01`, ACL: "D:P(A;;FA;;;SY)"})
	require.NoError(t, err)
	putFile(t, l.st, `C:\KeToan\bin\sach.dll`, "sạch")
	require.Equal(t, DiskScan{Used: true, Files: 2, Detections: 1}, l.scan())
	require.NotContains(t, diskPaths(t, l.st), invoicePath)

	items := quarantined(t, l.st)
	require.Len(t, items, 1)
	item := items[0]
	require.NoError(t, uuid.Validate(item.ItemID))
	require.Equal(t, QuarantinedFile{
		ItemID: item.ItemID, State: "held", Path: invoicePath, FileName: "hoadon.dll", SHA256: hashOf([]byte(invoiceBody)),
		Size: int64(len(invoiceBody)), DetectionType: "LabTrojan", Owner: `KT05\ketoan01`, ACL: "D:P(A;;FA;;;SY)",
		QuarantinedAt: item.QuarantinedAt, StoredSHA256: hashOf([]byte(invoiceBody)),
	}, item)

	events := scanItems(t, l.st)
	require.Len(t, events, 1)
	event := events[0].GetQuarantineEvent()
	require.NoError(t, uuid.Validate(event.GetOperationId()))
	require.True(t, proto.Equal(&scanv1.QuarantineEvent{
		ItemId: item.ItemID, FileName: "hoadon.dll", Action: scanv1.QuarantineEvent_ACTION_ISOLATE, Outcome: scanv1.QuarantineEvent_OUTCOME_SUCCESS,
		OperationId: event.GetOperationId(), Path: invoicePath, Sha256: item.SHA256, DetectionType: "LabTrojan", Size: &item.Size,
	}, event), "%v", event)
	findings := alerts(t, l.st)
	require.Len(t, findings, 1)
	require.Equal(t, item.ItemID, findings[0].GetQuarantineItemId())
	require.Equal(t, uplinkv1.EndpointAlertV1_ACTION_QUARANTINED, findings[0].GetAction())
	require.Equal(t, invoicePath, findings[0].GetFile().GetPath())
	require.Equal(t, item.SHA256, findings[0].GetFile().GetSha256())

	require.Equal(t, DiskScan{Used: true, Files: 1}, l.scan(), "lần sau không còn gì để báo")
}

// Bảng ưu tiên ở LLD 9.4 mục 3.2, mọi tổ hợp chặn, ngoại lệ, loại trừ. Loại trừ có tác dụng cả khi quét lẫn lúc tệp
// được mở (Đ3); chặn luôn thắng (Q28).
func TestFilePriority(t *testing.T) {
	const path = `C:\Tools\congcu.exe`
	body := detectionMarker + "LabTool\nx"
	sum := hashesOf(body)
	for _, blocked := range []string{"", "tệp", "mã băm"} {
		for _, excepted := range []bool{false, true} {
			for _, excluded := range []string{"", "thư mục", "tệp", "mã băm"} {
				t.Run(fmt.Sprintf("chặn=%s ngoại lệ=%t loại trừ=%s", blocked, excepted, excluded), func(t *testing.T) {
					t.Parallel()
					l := newFileLab(t, tempState(t), FileSupport{})
					putFile(t, l.st, path, body)
					switch blocked {
					case "tệp":
						setSection(t, l.st, blockSection, encoded(t, &uplinkv1.AppBlocksV1{Files: []string{path}}))
					case "mã băm":
						setSection(t, l.st, blockSection, encoded(t, &uplinkv1.AppBlocksV1{Sha256: sum}))
					}
					if excepted {
						except(t, l.st, body)
					}
					switch excluded {
					case "thư mục":
						setSection(t, l.st, exclusionSection, encoded(t, &uplinkv1.ScanExclusionsV1{Folders: []string{`C:\Tools`}}))
					case "tệp":
						setSection(t, l.st, exclusionSection, encoded(t, &uplinkv1.ScanExclusionsV1{Files: []string{path}}))
					case "mã băm":
						setSection(t, l.st, exclusionSection, encoded(t, &uplinkv1.ScanExclusionsV1{Sha256: sum}))
					}
					spared := excepted || excluded != ""

					ran, err := l.guard.access(t.Context(), path, true)
					require.NoError(t, err)
					opened, err := l.guard.access(t.Context(), path, false)
					require.NoError(t, err)
					switch {
					case blocked != "":
						require.Equal(t, AccessBlocked, ran.Result)
						if spared {
							require.Equal(t, AccessAllowed, opened.Result, "chặn chỉ cấm chạy, không cấm đọc")
						} else {
							require.Equal(t, AccessQuarantined, opened.Result)
						}
					case spared:
						require.Equal(t, AccessAllowed, ran.Result)
						require.Equal(t, AccessAllowed, opened.Result)
					default:
						require.Equal(t, AccessQuarantined, ran.Result)
						require.Equal(t, AccessNotFound, opened.Result)
					}
					got := l.scan()
					require.Zero(t, got.Detections, "đã cách ly hoặc được để yên")
					require.Equal(t, spared, slices.Contains(diskPaths(t, l.st), path))
					require.Equal(t, !spared, len(alerts(t, l.st)) == 1)
					// Loại trừ theo đường dẫn thì tệp không được đọc, nên không tính vào số tệp đã quét.
					wantFiles := uint32(1)
					if !spared || excluded == "thư mục" || excluded == "tệp" {
						wantFiles = 0
					}
					require.Equal(t, wantFiles, got.Files)
				})
			}
		}
	}
}

// Loại trừ và ngoại lệ được đọc ngay lúc quyết định: thêm giữa lần quét thì có tác dụng với tệp chưa quét tới. Tệp
// cùng nội dung ngoài đường dẫn loại trừ vẫn bị cách ly (ticket 27), và tệp trong thư mục loại trừ mà là liên kết trỏ ra
// ngoài thì xét theo tên thật.
func TestExclusionsApplyDuringScan(t *testing.T) {
	l := newFileLab(t, tempState(t), FileSupport{})
	for _, path := range []string{`C:\a\1.dll`, `C:\b\2.dll`, `C:\c\3.dll`} {
		putFile(t, l.st, path, invoiceBody)
	}
	require.NoError(t, l.st.LinkFolder(t.Context(), `C:\b\ngoai`, `C:\c`))
	first := true
	got, err := l.guard.scan(t.Context(), func() {
		if first {
			first = false
			return
		}
		setSection(t, l.st, exclusionSection, encoded(t, &uplinkv1.ScanExclusionsV1{Folders: []string{`C:\b`}}))
	})
	require.NoError(t, err)
	require.Equal(t, DiskScan{Used: true, Files: 2, Detections: 2}, got)
	require.Contains(t, diskPaths(t, l.st), `C:\b\2.dll`)

	putFile(t, l.st, `C:\c\4.dll`, invoiceBody)
	through, err := l.guard.access(t.Context(), `C:\b\ngoai\4.dll`, false)
	require.NoError(t, err)
	require.Equal(t, AccessQuarantined, through.Result, "liên kết trong thư mục loại trừ không che được tệp ở chỗ khác")
	require.Equal(t, `C:\c\4.dll`, through.RealPath)
	inside, err := l.guard.access(t.Context(), `C:\B\2.DLL`, false)
	require.NoError(t, err)
	require.Equal(t, AccessAllowed, inside.Result)
}

// Đĩa trống thì lần quét không có gì để báo; phần đĩa giả không được đổi số liệu cố định của lab.
func TestScanOfUnusedDisk(t *testing.T) {
	l := newFileLab(t, tempState(t), FileSupport{})
	require.Equal(t, DiskScan{}, l.scan())
	require.Empty(t, scanItems(t, l.st))
}

// Agent bị giết ở từng bước cách ly, với tệp thường, tệp bị khoá nên chưa có mã băm, và tệp đổi nội dung ngay trước khi
// bị chuyển; hàng đợi trống hoặc đầy. Mở lại thì luôn còn đúng một bản của tệp, ở chỗ cũ hoặc trong khu cách ly, mã
// trong sổ khớp bản đang giữ, và mỗi mục có đúng một sự kiện.
func TestIsolateSurvivesKillAtEveryStep(t *testing.T) {
	const changedBody = invoiceBody + " đã sửa"
	for _, tt := range []struct {
		name    string
		locked  bool
		change  FileStep // Bước mà chương trình khác ghi thêm vào tệp; rỗng thì không.
		full    bool     // Hàng đợi đầy suốt lúc cách ly.
		content string   // Nội dung cuối cùng của tệp.
	}{
		{name: "tệp thường", content: invoiceBody},
		{name: "tệp bị khoá", locked: true, content: invoiceBody},
		{name: "đổi nội dung trước khi chép", change: IsolateRecorded, content: changedBody},
		{name: "đổi nội dung khi đang chép", change: IsolateCopying, content: changedBody},
		{name: "đổi nội dung sau khi chép", change: IsolateCopied, content: changedBody},
		{name: "bị khoá và đổi nội dung", locked: true, change: IsolateCopied, content: changedBody},
		{name: "hàng đợi đầy", full: true, content: invoiceBody},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			path, dir := tempState(t), t.TempDir()
			var (
				l     *fileLab
				steps []FileStep // Mỗi mốc một lần, kể cả khi phải chép lại tệp.
			)
			l = newFileLab(t, path, FileSupport{Step: func(step FileStep) {
				if slices.Contains(steps, step) {
					return
				}
				if step == tt.change {
					_, err := l.st.PutFile(t.Context(), DiskFile{Path: invoicePath, Content: []byte(changedBody), Owner: "chủ", Locked: tt.locked})
					require.NoError(t, err)
				}
				copyState(t, path, filepath.Join(dir, string(step)))
				steps = append(steps, step)
			}})
			_, err := l.st.PutFile(t.Context(), DiskFile{Path: invoicePath, Content: []byte(invoiceBody), Owner: "chủ", Locked: tt.locked})
			require.NoError(t, err)
			if tt.full {
				fullQueue(t, l.st, true)
			}
			require.EqualValues(t, 1, l.scan().Detections)
			require.Equal(t, []FileStep{IsolateRecorded, IsolateCopying, IsolateCopied, IsolateMoved, IsolateHeld}, steps)

			check := func(t *testing.T, after *fileLab) {
				t.Helper()
				entries, err := after.st.Disk(t.Context())
				require.NoError(t, err)
				items := quarantined(t, after.st)
				onDisk := slices.ContainsFunc(entries, func(e DiskEntry) bool { return e.Path == invoicePath })
				require.Equal(t, 1, len(items)+map[bool]int{true: 1}[onDisk], "đúng một bản của tệp")
				if onDisk {
					return
				}
				require.Equal(t, "held", items[0].State)
				require.Equal(t, invoicePath, items[0].Path)
				require.Equal(t, "chủ", items[0].Owner)
				require.Equal(t, hashOf([]byte(tt.content)), items[0].SHA256, "mã trong sổ là mã của nội dung cuối")
				require.Equal(t, items[0].SHA256, items[0].StoredSHA256)
				if tt.full {
					require.Empty(t, scanItems(t, after.st), "hàng đợi đầy thì còn nợ sự kiện")
					fullQueue(t, after.st, false)
					require.NoError(t, after.st.queueOwedRecords(t.Context()))
				}
				require.Equal(t, []string{"ISOLATE " + items[0].ItemID}, quarantineEvents(t, after.st))
				require.Len(t, alerts(t, after.st), 1)
			}
			// restored khôi phục mục vừa giữ bằng mã băm trong sổ: mã sai thì tệp nằm lại khu cách ly mãi mãi.
			restored := func(t *testing.T, after *fileLab) {
				t.Helper()
				item := quarantined(t, after.st)[0]
				except(t, after.st, tt.content)
				require.NoError(t, after.st.acceptCommand(t.Context(), &uplinkv1.Command{CommandId: "K1",
					Body: &uplinkv1.Command_Restore{Restore: &uplinkv1.RestoreCommand{ItemId: item.ItemID, Sha256: digestOf([]byte(tt.content))}}}))
				list, err := after.st.unfinishedCommands(t.Context())
				require.NoError(t, err)
				require.NoError(t, after.guard.restore(t.Context(), list[0], false, func() commandRecord {
					list[0].state = succeeded
					return list[0]
				}))
				entries, err := after.st.Disk(t.Context())
				require.NoError(t, err)
				require.Equal(t, hashOf([]byte(tt.content)), entries[len(entries)-1].SHA256)
				require.Empty(t, quarantined(t, after.st))
			}
			for _, step := range steps {
				t.Run("chết ở "+string(step), func(t *testing.T) {
					after := newFileLab(t, filepath.Join(dir, string(step)), FileSupport{})
					check(t, after)
					after.scan() // Chỗ cũ còn tệp thì lần kiểm sau cách ly lại.
					require.Len(t, quarantined(t, after.st), 1)
				})
			}
			check(t, l)
			restored(t, l)
		})
	}
}

// Ngoại lệ có trước lúc cách ly mà tệp đang bị khoá nên chưa biết mã: tới khi chép xong mới thấy tệp được phép, và tệp
// ở nguyên chỗ cũ.
func TestLockedFileWithExceptionStays(t *testing.T) {
	l := newFileLab(t, tempState(t), FileSupport{})
	_, err := l.st.PutFile(t.Context(), DiskFile{Path: invoicePath, Content: []byte(invoiceBody), Locked: true})
	require.NoError(t, err)
	except(t, l.st, invoiceBody)
	require.Zero(t, l.scan().Detections)
	require.Contains(t, diskPaths(t, l.st), invoicePath)
	require.Empty(t, quarantined(t, l.st))
	require.Empty(t, alerts(t, l.st))
}

// Tệp ở chỗ cũ bị thay bằng một tệp khác trong lúc bản cách ly là bản duy nhất của tệp xấu: Agent chết rồi mở lại vẫn
// giữ bản đó, và không đụng tệp mới.
func TestRecoverNeverDropsTheOnlyCopy(t *testing.T) {
	for _, tt := range []struct {
		name  string
		again string // Nội dung người khác đặt vào chỗ cũ ngay sau khi tệp rời đi.
	}{
		{"bản cài lại sạch", "bản cài lại, sạch"},
		{"chính mã độc đó được thả lại", invoiceBody},
	} {
		t.Run(tt.name, func(t *testing.T) {
			path := tempState(t)
			copied := filepath.Join(t.TempDir(), "copied")
			l := newFileLab(t, path, FileSupport{})
			l.guard.support.Step = func(step FileStep) {
				if step == IsolateMoved {
					putFile(t, l.st, invoicePath, tt.again)
					copyState(t, path, copied)
				}
			}
			putFile(t, l.st, invoicePath, invoiceBody)
			l.scan()

			after := newFileLab(t, copied, FileSupport{})
			require.Contains(t, diskPaths(t, after.st), invoicePath)
			items := quarantined(t, after.st)
			require.Len(t, items, 1)
			require.Equal(t, hashOf([]byte(invoiceBody)), items[0].StoredSHA256)
			require.Len(t, quarantineEvents(t, after.st), 1)
		})
	}
}

// Ghi đĩa lỗi nhiều lần trong khi Agent vẫn chạy: mỗi lần quét lại không thêm một mục cho cùng một tệp, và mục dở được
// làm tiếp ngay khi ghi được, không chờ khởi động lại.
func TestFailedMoveIsFinishedWhileRunning(t *testing.T) {
	for _, tt := range []struct {
		name string
		at   string // Lần ghi bị lỗi, phần đầu của câu CREATE TRIGGER.
	}{
		{"chép vào khu cách ly", `BEFORE INSERT ON quarantine_file`},
		{"xoá tệp ở chỗ cũ", `BEFORE DELETE ON disk_node`},
		{"ghi Đang giữ", `BEFORE UPDATE OF state ON quarantine_item WHEN NEW.state = 2`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				l := &commandLab{t: t, path: tempState(t), woke: make(chan struct{}, 1), policy: &PolicySupport{}, files: &FileSupport{}}
				l.start()
				defer func() { l.stop() }()
				putFile(t, l.st, invoicePath, invoiceBody)
				_, err := l.st.db.ExecContext(t.Context(), `CREATE TRIGGER disk_full `+tt.at+` BEGIN SELECT RAISE(ABORT, 'đĩa đầy'); END`)
				require.NoError(t, err)
				for i := range 3 { // Các lần sau có lỗi hay không là tuỳ tệp còn ở chỗ cũ không.
					if _, err := l.runner.files.scan(t.Context(), func() {}); i == 0 {
						require.ErrorContains(t, err, "đĩa đầy")
					}
					l.after(commandTick)
				}
				require.LessOrEqual(t, len(quarantined(t, l.st)), 1)
				require.Empty(t, scanItems(t, l.st))

				_, err = l.st.db.ExecContext(t.Context(), `DROP TRIGGER disk_full`)
				require.NoError(t, err)
				l.after(commandTick)
				_, err = l.runner.files.scan(t.Context(), func() {})
				require.NoError(t, err)
				items := quarantined(t, l.st)
				require.Len(t, items, 1)
				require.Equal(t, "held", items[0].State)
				require.Equal(t, []string{"ISOLATE " + items[0].ItemID}, quarantineEvents(t, l.st))
				require.Len(t, alerts(t, l.st), 1)
				require.NotContains(t, diskPaths(t, l.st), invoicePath)
			})
		})
	}
}

// Thư mục được loại trừ sau khi bộ quét đã xét đường dẫn, ngay trước khi ghi sổ: tệp ở nguyên chỗ cũ.
func TestExclusionAppliedJustBeforeIsolating(t *testing.T) {
	l := newFileLab(t, tempState(t), FileSupport{})
	putFile(t, l.st, invoicePath, invoiceBody)
	node, err := nodeAt(t.Context(), l.st.db, invoicePath)
	require.NoError(t, err)
	setSection(t, l.st, exclusionSection, encoded(t, &uplinkv1.ScanExclusionsV1{Folders: []string{`C:\KeToan`}}))
	itemID, detected, err := l.guard.isolate(t.Context(), node.id, "LabTrojan")
	require.NoError(t, err)
	require.False(t, detected)
	require.Empty(t, itemID)
	require.Contains(t, diskPaths(t, l.st), invoicePath)
	require.Empty(t, quarantined(t, l.st))
}

// Chương trình khác ghi vào tệp mỗi lần Agent vừa chép xong: Agent thôi sau vài lần, tệp ở nguyên chỗ cũ với nội dung mới
// nhất, và cảnh báo nói đã phát hiện chứ không nói đã cách ly.
func TestFileWrittenWithoutPauseIsOnlyReported(t *testing.T) {
	writes := 0
	var l *fileLab
	l = newFileLab(t, tempState(t), FileSupport{Step: func(step FileStep) {
		if step == IsolateCopied {
			writes++
			putFile(t, l.st, invoicePath, fmt.Sprintf("%s%d", invoiceBody, writes))
		}
	}})
	putFile(t, l.st, invoicePath, invoiceBody)
	require.EqualValues(t, 1, l.scan().Detections)
	require.Equal(t, moveAttempts, writes)
	entries, err := l.st.Disk(t.Context())
	require.NoError(t, err)
	require.Equal(t, hashOf(fmt.Appendf(nil, "%s%d", invoiceBody, writes)), entries[2].SHA256)
	require.Empty(t, quarantined(t, l.st))
	require.Empty(t, scanItems(t, l.st))
	findings := alerts(t, l.st)
	require.Len(t, findings, 1)
	require.Equal(t, uplinkv1.EndpointAlertV1_ACTION_DETECTED, findings[0].GetAction())
	require.Empty(t, findings[0].GetQuarantineItemId())
}

// Người dùng xoá tệp đúng lúc nó đang được cách ly. Chưa chép xong thì không còn gì để giữ; đã chép xong thì khu cách ly
// có bản duy nhất, phải giữ.
func TestFileDeletedWhileBeingIsolated(t *testing.T) {
	for step, want := range map[FileStep]int{IsolateRecorded: 0, IsolateCopying: 0, IsolateCopied: 1} {
		t.Run(string(step), func(t *testing.T) {
			var l *fileLab
			l = newFileLab(t, tempState(t), FileSupport{Step: func(at FileStep) {
				if at == step {
					require.NoError(t, l.st.RemovePath(t.Context(), invoicePath))
				}
			}})
			putFile(t, l.st, invoicePath, invoiceBody)
			require.EqualValues(t, want, l.scan().Detections)
			require.Len(t, quarantined(t, l.st), want)
			require.Len(t, quarantineEvents(t, l.st), want)
			require.Len(t, alerts(t, l.st), want)
		})
	}
}

// Agent chết khi mới chép được một nửa, rồi người dùng thay tệp ở chỗ cũ: nửa bản chép không phải là tệp, nên bị bỏ thay
// vì hiện lên server như một tệp đang giữ.
func TestRecoverDropsHalfCopy(t *testing.T) {
	path := tempState(t)
	half := filepath.Join(t.TempDir(), "half")
	l := newFileLab(t, path, FileSupport{Step: func(step FileStep) {
		if step == IsolateCopying {
			copyState(t, path, half)
		}
	}})
	putFile(t, l.st, invoicePath, invoiceBody)
	l.scan()

	st, err := OpenState(t.Context(), half)
	require.NoError(t, err)
	require.NoError(t, st.RemovePath(t.Context(), invoicePath))
	putFile(t, st, invoicePath, "bản cài lại")
	require.NoError(t, st.Close())
	after := newFileLab(t, half, FileSupport{})
	require.Empty(t, quarantined(t, after.st))
	require.Empty(t, scanItems(t, after.st))
	require.Contains(t, diskPaths(t, after.st), invoicePath)
}

// Tên tệp Windows không đổi được sang UTF-8: bản gửi lên thay bằng U+FFFD để Gateway không từ chối cả lô, còn sổ của
// Agent giữ đúng tên để khôi phục (mục 7 bước 4).
func TestNamesSentAreValidUTF8(t *testing.T) {
	l := newFileLab(t, tempState(t), FileSupport{})
	bad := "C:\\KeToan\\h\xffa.dll"
	putFile(t, l.st, bad, invoiceBody)
	l.scan()
	require.Equal(t, bad, quarantined(t, l.st)[0].Path)
	require.Equal(t, "h\ufffda.dll", scanItems(t, l.st)[0].GetQuarantineEvent().GetFileName())
	require.Equal(t, "C:\\KeToan\\h\ufffda.dll", alerts(t, l.st)[0].GetFile().GetPath())
}
