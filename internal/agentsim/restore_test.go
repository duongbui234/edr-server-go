package agentsim

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	scanv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/scan/v1"
	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
)

// Tên ngắn cho các lý do của lệnh khôi phục.
const (
	noReason         = uplinkv1.CommandResultReason_COMMAND_RESULT_REASON_UNSPECIFIED
	itemNotFound     = uplinkv1.CommandResultReason_COMMAND_RESULT_REASON_ITEM_NOT_FOUND
	pathOccupied     = uplinkv1.CommandResultReason_COMMAND_RESULT_REASON_PATH_OCCUPIED
	contentMismatch  = uplinkv1.CommandResultReason_COMMAND_RESULT_REASON_CONTENT_MISMATCH
	exceptionMissing = uplinkv1.CommandResultReason_COMMAND_RESULT_REASON_EXCEPTION_MISSING
	restoreStorage   = uplinkv1.CommandResultReason_COMMAND_RESULT_REASON_STORAGE
	pathChanged      = uplinkv1.CommandResultReason_COMMAND_RESULT_REASON_PATH_CHANGED
	expiredBefore    = uplinkv1.CommandResultReason_COMMAND_RESULT_REASON_EXPIRED_BEFORE_START
)

// newRestoreLab dựng commandLab có khu cách ly, đã mở phiên và đang giữ hoadon.dll. Trả mục đang giữ. Ngoại lệ của tệp
// đã được áp, như khi server gửi lệnh khôi phục.
func newRestoreLab(t *testing.T, scan Scanner) (*commandLab, QuarantinedFile) {
	t.Helper()
	l := &commandLab{t: t, path: tempState(t), woke: make(chan struct{}, 1), scan: scan, policy: &PolicySupport{}, files: &FileSupport{}}
	l.start()
	l.online(0)
	_, err := l.st.PutFile(t.Context(), DiskFile{Path: invoicePath, Content: []byte(invoiceBody), Owner: `KT05\ketoan01`, ACL: "D:P(A;;FA;;;SY)"})
	require.NoError(t, err)
	_, err = l.runner.files.scan(t.Context(), func() {})
	require.NoError(t, err)
	except(t, l.st, invoiceBody)
	items := quarantined(t, l.st)
	require.Len(t, items, 1)
	return l, items[0]
}

// restore giao lệnh khôi phục itemID với nội dung content, còn hạn một giờ, rồi chờ Agent làm xong. Trả mã lệnh.
func (l *commandLab) restore(itemID, content string) string {
	id := uuid.NewString()
	l.sendRestore(id, itemID, content, time.Hour)
	return id
}

// sendRestore giao lệnh khôi phục mã id, có thể là mã Agent đã có.
func (l *commandLab) sendRestore(id, itemID, content string, ttl time.Duration) {
	l.runner.accept(l.t.Context(), &uplinkv1.Command{
		CommandId: id, ExpiresAtUnixMs: time.Now().Add(ttl).UnixMilli(),
		Body: &uplinkv1.Command_Restore{Restore: &uplinkv1.RestoreCommand{ItemId: itemID, Sha256: digestOf([]byte(content))}},
	})
	synctest.Wait()
}

// outcomeOf trả trạng thái và lý do cuối cùng Agent báo cho lệnh id.
func (l *commandLab) outcomeOf(id string) (uplinkv1.CommandState, uplinkv1.CommandResultReason) {
	l.t.Helper()
	var last *uplinkv1.CommandResultItemV1
	for _, r := range l.results() {
		if r.GetCommandId() == id {
			last = r
		}
	}
	return last.GetState(), last.GetReason()
}

// tempFiles đếm các bản tạm còn sót trên đĩa giả.
func tempFiles(t *testing.T, st *State) int {
	t.Helper()
	n := 0
	for _, path := range diskPaths(t, st) {
		if strings.Contains(path, restoreTempMark) {
			n++
		}
	}
	return n
}

// Khôi phục: tệp về đúng chỗ, đủ nội dung, chủ sở hữu và quyền; sự kiện mang mã lệnh; mục rời khu cách ly; lần quét sau
// để yên nhờ ngoại lệ. Không chờ lần quét đang chạy, và server gửi lại lệnh thì không làm lần hai.
func TestRestoreReturnsFile(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l, item := newRestoreLab(t, longScan(5))
		defer func() { l.stop() }()
		l.send(24 * time.Hour) // Lần quét năm giờ đang chạy.
		require.Len(t, l.scanned(), 1)
		require.NoError(t, l.st.RemovePath(t.Context(), `C:\KeToan`), "thư mục cha đã mất thì được tạo lại")
		id := l.restore(item.ItemID, invoiceBody)

		state, reason := l.outcomeOf(id)
		require.Equal(t, succeeded, state)
		require.Equal(t, noReason, reason)
		last := l.results()[len(l.results())-1]
		require.Nil(t, last.GetResult(), "không có số liệu quét")
		require.NotZero(t, last.GetStartedAtUnixMs())
		require.NotZero(t, last.GetFinishedAtUnixMs())

		entries, err := l.st.Disk(t.Context())
		require.NoError(t, err)
		require.Len(t, entries, 3)
		require.Equal(t, DiskEntry{
			Path: invoicePath, Kind: diskFile, Size: item.Size, SHA256: item.SHA256, Detection: "LabTrojan", Owner: `KT05\ketoan01`, ACL: "D:P(A;;FA;;;SY)",
		}, entries[2])
		require.Empty(t, quarantined(t, l.st))
		require.Equal(t, []string{"ISOLATE " + item.ItemID, "RESTORE " + item.ItemID}, quarantineEvents(t, l.st))
		events := scanItems(t, l.st)
		event := events[len(events)-1].GetQuarantineEvent()
		require.Equal(t, id, event.GetOperationId())
		require.Equal(t, scanv1.QuarantineEvent_ACTION_RESTORE, event.GetAction())
		require.Equal(t, invoicePath, event.GetPath())

		got, err := l.runner.files.scan(t.Context(), func() {})
		require.NoError(t, err)
		require.Zero(t, got.Detections)
		require.NoError(t, l.st.RemovePath(t.Context(), invoicePath))
		l.sendRestore(id, item.ItemID, invoiceBody, time.Hour)
		require.NotContains(t, diskPaths(t, l.st), invoicePath, "gửi lại cùng lệnh thì không trả tệp lần hai")

		except(t, l.st) // Gỡ ngoại lệ rồi quét lại: Agent cách ly (ticket 32).
		putFile(t, l.st, invoicePath, invoiceBody)
		got, err = l.runner.files.scan(t.Context(), func() {})
		require.NoError(t, err)
		require.EqualValues(t, 1, got.Detections)
	})
}

// Mọi lý do Lỗi của lệnh khôi phục: tệp vẫn nguyên trong khu cách ly, không bản tạm nào còn sót, không có sự kiện khôi
// phục, và thứ đang ở chỗ cũ không bị đụng (mục 7 bước 6–8).
func TestRestoreFailures(t *testing.T) {
	for _, tt := range []struct {
		name   string
		before func(t *testing.T, l *commandLab, item QuarantinedFile)
		itemID string // Rỗng là đúng mục đang giữ.
		body   string // Nội dung mà lệnh cho phép; rỗng là đúng nội dung đang giữ.
		reason uplinkv1.CommandResultReason
	}{
		{name: "mục lạ", itemID: uuid.NewString(), reason: itemNotFound},
		{name: "khu cách ly đã mất tệp", reason: itemNotFound, before: func(t *testing.T, l *commandLab, _ QuarantinedFile) {
			_, err := l.st.db.ExecContext(t.Context(), `DELETE FROM quarantine_file`)
			require.NoError(t, err)
		}},
		{name: "mã băm khác", body: "tệp khác", reason: contentMismatch},
		{name: "bản đang giữ đã bị sửa", reason: contentMismatch, before: func(t *testing.T, l *commandLab, _ QuarantinedFile) {
			_, err := l.st.db.ExecContext(t.Context(), `UPDATE quarantine_file SET content = 'x'`)
			require.NoError(t, err)
		}},
		{name: "ngoại lệ vừa bị gỡ", reason: exceptionMissing, before: func(t *testing.T, l *commandLab, _ QuarantinedFile) { except(t, l.st, "tệp khác") }},
		{name: "loại trừ không thay được ngoại lệ", reason: exceptionMissing, before: func(t *testing.T, l *commandLab, _ QuarantinedFile) {
			except(t, l.st)
			setSection(t, l.st, exclusionSection, encoded(t, &uplinkv1.ScanExclusionsV1{Sha256: hashesOf(invoiceBody)}))
		}},
		{name: "chỗ cũ có tệp khác", reason: pathOccupied, before: func(t *testing.T, l *commandLab, _ QuarantinedFile) {
			putFile(t, l.st, invoicePath, "bản cài lại")
		}},
		{name: "chỗ cũ có thư mục", reason: pathOccupied, before: func(t *testing.T, l *commandLab, _ QuarantinedFile) {
			putFile(t, l.st, invoicePath+`\con`, "x")
		}},
		{name: "thư mục cha nay là tệp", reason: pathOccupied, before: func(t *testing.T, l *commandLab, _ QuarantinedFile) {
			require.NoError(t, l.st.RemovePath(t.Context(), `C:\KeToan`))
			putFile(t, l.st, `C:\KeToan`, "x")
		}},
		{name: "đĩa đầy", reason: restoreStorage, before: func(_ *testing.T, l *commandLab, _ QuarantinedFile) {
			l.files.DiskFull = func() bool { return true }
		}},
		{name: "thư mục cũ là liên kết", reason: pathChanged, before: func(t *testing.T, l *commandLab, _ QuarantinedFile) {
			require.NoError(t, l.st.LinkFolder(t.Context(), `C:\KeToan\bin`, `C:\Windows\System32`))
		}},
		{name: "thư mục ông là liên kết", reason: pathChanged, before: func(t *testing.T, l *commandLab, _ QuarantinedFile) {
			require.NoError(t, l.st.LinkFolder(t.Context(), `C:\KeToan`, `C:\Windows`))
			putFile(t, l.st, `C:\Windows\bin\co.dll`, "x")
		}},
		{name: "liên kết hỏng", reason: pathChanged, before: func(t *testing.T, l *commandLab, _ QuarantinedFile) {
			require.NoError(t, l.st.LinkFolder(t.Context(), `C:\KeToan\bin`, `C:\Khong\co`))
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				l, item := newRestoreLab(t, nil)
				defer func() { l.stop() }()
				putFile(t, l.st, `C:\Windows\System32\kernel32.dll`, "hệ thống")
				if tt.before != nil {
					tt.before(t, l, item)
				}
				before, held := diskPaths(t, l.st), quarantined(t, l.st)
				itemID, body := item.ItemID, invoiceBody
				if tt.itemID != "" {
					itemID = tt.itemID
				}
				if tt.body != "" {
					body = tt.body
				}
				id := l.restore(itemID, body)
				state, reason := l.outcomeOf(id)
				require.Equal(t, failed, state)
				require.Equal(t, tt.reason, reason)
				require.NotEmpty(t, l.results()[len(l.results())-1].GetDetail())
				require.Equal(t, before, diskPaths(t, l.st), "không ghi gì lên đĩa")
				require.Equal(t, held, quarantined(t, l.st))
				require.Equal(t, []string{"ISOLATE " + item.ItemID}, quarantineEvents(t, l.st))
			})
		})
	}
}

// Lệnh hết hạn trước khi Agent kịp bắt đầu thì không trả tệp. Chưa mở phiên nào thì chưa biết giờ server nên chờ.
func TestRestoreExpiresBeforeStart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l, item := newRestoreLab(t, nil)
		defer func() { l.stop() }()
		l.stop()
		l.start()
		id := l.restore(item.ItemID, invoiceBody)
		state, _ := l.outcomeOf(id)
		require.Equal(t, received, state)
		l.after(time.Hour + commandExpirySkew + time.Second)
		l.online(0)
		state, reason := l.outcomeOf(id)
		require.Equal(t, interrupted, state)
		require.Equal(t, expiredBefore, reason)
		require.Len(t, quarantined(t, l.st), 1)
	})
}

// Agent bị giết ở từng bước khôi phục, có và không phải tạo lại thư mục, hàng đợi trống hoặc đầy, ngoại lệ còn hoặc vừa bị
// gỡ. Mở lại thì làm tiếp mà không cần phiên: tệp ở đúng một chỗ, tệp đã trả không hiện lại trong bản kê, kết quả cuối là
// Xong. Ngoại lệ bị gỡ khi tệp chưa về thì báo Lỗi và tệp vẫn trong khu cách ly (mục 7 bước 10).
func TestRestoreSurvivesKillAtEveryStep(t *testing.T) {
	all := []FileStep{RestoreStarted, RestoreFolder, RestoreFolder, RestoreOpened, RestoreCopying, RestoreCopied, RestoreRenamed, RestoreSaved}
	arrived := []FileStep{RestoreRenamed, RestoreSaved} // Tệp đã về chỗ cũ.
	for _, tt := range []struct {
		name     string
		full     bool // Hàng đợi đầy từ trước lúc khôi phục.
		excepted bool // Ngoại lệ còn khi Agent mở lại.
	}{
		{name: "thường", excepted: true},
		{name: "hàng đợi đầy", full: true, excepted: true},
		{name: "ngoại lệ vừa bị gỡ"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			var (
				steps []FileStep
				id    string
				item  QuarantinedFile
			)
			name := func(i int) string { return filepath.Join(dir, string(rune('a'+i))) }
			synctest.Test(t, func(t *testing.T) {
				var l *commandLab
				l, item = newRestoreLab(t, nil)
				defer func() { l.stop() }()
				require.NoError(t, l.st.RemovePath(t.Context(), `C:\KeToan`))
				if tt.full {
					l.fillQueue(DefaultQueueLimitBytes)
				}
				l.files.Step = func(step FileStep) {
					copyState(t, l.path, name(len(steps)))
					steps = append(steps, step)
				}
				id = l.restore(item.ItemID, invoiceBody)
			})
			require.Equal(t, all, steps)
			for i, step := range steps {
				t.Run("chết ở "+string(step), func(t *testing.T) {
					synctest.Test(t, func(t *testing.T) {
						if !tt.excepted {
							st, err := OpenState(t.Context(), name(i))
							require.NoError(t, err)
							except(t, st)
							require.NoError(t, st.Close())
						}
						l := &commandLab{t: t, path: name(i), woke: make(chan struct{}, 1), policy: &PolicySupport{}, files: &FileSupport{}}
						l.start()
						defer func() { l.stop() }()
						if tt.full {
							require.Empty(t, l.results())
							l.fillQueue(-DefaultQueueLimitBytes)
							l.after(commandTick)
						}
						require.Zero(t, tempFiles(t, l.st), "bản tạm dở đã được xoá")
						state, reason := l.outcomeOf(id)
						if !tt.excepted && !slices.Contains(arrived, step) {
							require.Equal(t, failed, state)
							require.Equal(t, exceptionMissing, reason)
							require.NotContains(t, diskPaths(t, l.st), invoicePath)
							require.Len(t, quarantined(t, l.st), 1)
							return
						}
						require.Equal(t, succeeded, state)
						require.Contains(t, diskPaths(t, l.st), invoicePath)
						require.Empty(t, quarantined(t, l.st))
						require.Equal(t, []string{"ISOLATE " + item.ItemID, "RESTORE " + item.ItemID}, quarantineEvents(t, l.st))
						entries, err := l.st.Disk(t.Context())
						require.NoError(t, err)
						require.Equal(t, `KT05\ketoan01`, entries[2].Owner)
						require.Equal(t, item.SHA256, entries[2].SHA256)

						l.runner.opened(&uplinkv1.HelloResult{ServerTimeUnixMs: time.Now().UnixMilli(), AcceptsQuarantineInventory: true})
						synctest.Wait()
						require.Empty(t, requireInventory(t, inventories(t, l.st)), "tệp đã trả không hiện lại")
					})
				})
			}
		})
	}
}

// Nhân viên tráo thư mục thành liên kết ngay giữa lúc Agent đang khôi phục, ở từng bước trước khi tệp mang tên cũ, kể cả
// thư mục Agent vừa tạo lại. Không tệp nào của Agent rơi vào đích của liên kết (mục 7 bước 7).
func TestRestoreRefusesSwappedFolder(t *testing.T) {
	const target = `C:\Windows\System32`
	for _, tt := range []struct {
		name    string
		missing bool     // Thư mục cũ đã mất nên Agent phải tạo lại.
		at      FileStep // Bước bị tráo.
		folder  string   // Thư mục bị tráo.
	}{
		{"trước khi chép", false, RestoreStarted, `C:\KeToan\bin`},
		{"vừa mở thư mục", false, RestoreOpened, `C:\KeToan\bin`},
		{"đang chép", false, RestoreCopying, `C:\KeToan\bin`},
		{"đang chép, tráo thư mục ông", false, RestoreCopying, `C:\KeToan`},
		{"trước khi đổi tên", false, RestoreCopied, `C:\KeToan\bin`},
		{"thư mục vừa tạo lại", true, RestoreFolder, `C:\KeToan`},
		{"thư mục vừa tạo lại, đang chép", true, RestoreCopying, `C:\KeToan\bin`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				l, item := newRestoreLab(t, nil)
				defer func() { l.stop() }()
				putFile(t, l.st, target+`\kernel32.dll`, "hệ thống")
				putFile(t, l.st, target+`\bin\co.dll`, "x")
				if tt.missing {
					require.NoError(t, l.st.RemovePath(t.Context(), `C:\KeToan`))
				}
				swapped := false
				l.files.Step = func(step FileStep) {
					if step == tt.at && !swapped {
						swapped = true
						require.NoError(t, l.st.LinkFolder(t.Context(), tt.folder, target))
					}
				}
				id := l.restore(item.ItemID, invoiceBody)
				require.True(t, swapped)
				state, reason := l.outcomeOf(id)
				require.Equal(t, failed, state)
				require.Equal(t, pathChanged, reason)
				require.Len(t, quarantined(t, l.st), 1)
				var system []string
				for _, path := range diskPaths(t, l.st) {
					if strings.HasPrefix(path, target+`\`) {
						system = append(system, path)
					}
				}
				require.Equal(t, []string{target + `\bin folder`, target + `\bin\co.dll`, target + `\kernel32.dll`}, system)
				require.Zero(t, tempFiles(t, l.st))
			})
		})
	}
}

// Tệp đã về chỗ cũ mà sổ chưa ghi được (đĩa của Agent đầy): lệnh vẫn là Đang chạy, thử lại mỗi phút, rồi Xong đúng một
// lần.
func TestRestoreWaitsForLedger(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l, item := newRestoreLab(t, nil)
		defer func() { l.stop() }()
		_, err := l.st.db.ExecContext(t.Context(), `
			CREATE TRIGGER disk_full BEFORE UPDATE OF state ON quarantine_item WHEN NEW.state = 3 BEGIN SELECT RAISE(ABORT, 'đĩa đầy'); END`)
		require.NoError(t, err)
		id := l.restore(item.ItemID, invoiceBody)
		l.after(5 * commandTick)
		state, _ := l.outcomeOf(id)
		require.Equal(t, running, state)
		require.Contains(t, diskPaths(t, l.st), invoicePath)
		_, err = l.st.db.ExecContext(t.Context(), `DROP TRIGGER disk_full`)
		require.NoError(t, err)
		l.after(commandTick)
		state, _ = l.outcomeOf(id)
		require.Equal(t, succeeded, state)
		require.Empty(t, quarantined(t, l.st))
		require.Equal(t, []string{"ISOLATE " + item.ItemID, "RESTORE " + item.ItemID}, quarantineEvents(t, l.st))
	})
}

// Có người đặt sẵn một thư mục đúng tên bản tạm: lệnh thành Lỗi thay vì thử lại mãi, thư mục đó và tệp đang giữ còn nguyên.
func TestRestoreTempNameTaken(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l, item := newRestoreLab(t, nil)
		defer func() { l.stop() }()
		id := uuid.NewString()
		taken := invoicePath + restoreTempMark + id + `\ghi-chu.txt`
		putFile(t, l.st, taken, "của người khác")
		l.sendRestore(id, item.ItemID, invoiceBody, time.Hour)
		state, reason := l.outcomeOf(id)
		require.Equal(t, failed, state)
		require.Equal(t, pathOccupied, reason)
		require.Contains(t, diskPaths(t, l.st), taken)
		require.Equal(t, []QuarantinedFile{item}, quarantined(t, l.st))
	})
}

// Tệp nằm ngay ở gốc ổ đĩa: không có thư mục nào để kiểm, vẫn khôi phục được.
func TestRestoreToDriveRoot(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l, _ := newRestoreLab(t, nil)
		defer func() { l.stop() }()
		except(t, l.st)
		putFile(t, l.st, `C:\goc.exe`, invoiceBody)
		access, err := l.runner.files.access(t.Context(), `C:\goc.exe`, false)
		require.NoError(t, err)
		except(t, l.st, invoiceBody)
		state, _ := l.outcomeOf(l.restore(access.ItemID, invoiceBody))
		require.Equal(t, succeeded, state)
		require.Contains(t, diskPaths(t, l.st), `C:\goc.exe`)
	})
}

// Agent Đợt 2 không khai lệnh khôi phục; server gửi nhầm thì lệnh thành Lỗi chứ không treo.
func TestRestoreUnsupportedByOldAgent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newCommandLab(t, nil)
		defer func() { l.stop() }()
		l.online(0)
		id := l.restore(uuid.NewString(), invoiceBody)
		state, reason := l.outcomeOf(id)
		require.Equal(t, failed, state)
		require.Equal(t, uplinkv1.CommandResultReason_COMMAND_RESULT_REASON_UNSUPPORTED, reason)
	})
	require.Equal(t, []uplinkv1.CommandKind{uplinkv1.CommandKind_COMMAND_KIND_SCAN}, Config{Commands: &CommandSupport{}}.supportedCommands())
	require.Equal(t, []uplinkv1.CommandKind{uplinkv1.CommandKind_COMMAND_KIND_SCAN, uplinkv1.CommandKind_COMMAND_KIND_RESTORE},
		Config{Commands: &CommandSupport{}, Files: &FileSupport{}}.supportedCommands())
	require.Empty(t, Config{}.supportedCommands())
}
