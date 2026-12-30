package detectionengine_test

// Kiểm nhận, xem trước và áp dụng gói luật trên PostgreSQL thật (06.16 mục 20 tới 22, các ca G4 tới G7 và G13 của mục
// 28). Phần này gọi thẳng ledger: luật đã đọc sẵn, không qua bộ đọc rules.json hay gRPC.

import (
	"context"
	"crypto/sha256"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/pressly/goose/v3"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"

	dev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/detectionenginecontract"
	"github.com/duongbui234/edr-server-go/internal/detectionengine"
	"github.com/duongbui234/edr-server-go/internal/detectionengine/ledger"
	"github.com/duongbui234/edr-server-go/internal/eventread"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
)

const (
	rulesKey   = "a1b2c3d4e5f60718" // Mã khoá ký gói luật đang được tin trong test.
	otherKey   = "0807060504030201" // Một khoá khác của bên phát hành.
	packName   = "windows-co-ban"   // Tên gói dùng ở mọi test.
	ruleFilter = `class_uid=1007`   // Câu truy vấn của luật lọc thử.
)

// pack là một gói luật thử cùng các luật của nó.
type pack struct {
	ref   ledger.PackageRef
	rules []ledger.PackageRule
}

// packRule dựng luật lọc key của gói packName. note đi vào mô tả, nên đổi note là đổi nội dung.
func packRule(key, note string) ledger.PackageRule {
	return ledger.PackageRule{
		ID: uuid.NewSHA1(uuid.NameSpaceOID, []byte(packName+"/"+key)), Key: key, Name: "Luật " + key,
		Content: ledger.RuleContent{Query: ruleFilter, Description: note, EverySeconds: 1, GroupSeconds: 86400, CooldownSeconds: 300, SeverityID: 4, RiskScore: 70, Attack: []string{"T1105"}},
	}
}

// newPack dựng phiên bản v của gói packName, ký bằng rulesKey. Mã nội dung tính từ các luật, nên hai gói khác luật thì
// khác mã.
func newPack(v [3]uint32, rules ...ledger.PackageRule) pack {
	content := sha256.Sum256(fmt.Appendf(nil, "%v %v", v, rules))
	return pack{ref: ledger.PackageRef{ID: uuid.New(), Name: packName, Version: v, Manifest: content[:], KeyIDs: []string{rulesKey}}, rules: rules}
}

// content trả nội dung của gói như PutRulePackage nhận. bad là số luật sai.
func (p pack) content(bad int) ledger.PackageContent {
	out := ledger.PackageContent{
		PackageRef: p.ref, Title: "Bộ luật Windows cơ bản", ReleasedAt: mark, ImportedBy: "quantri",
		RulesJSON: []byte(`{}`), RuleCount: len(p.rules), BadRules: bad, // Nội dung tệp không quan trọng: luật đã có sẵn trong p.
	}
	for i := range bad {
		out.Problems = append(out.Problems, ledger.PackageProblem{RuleKey: fmt.Sprintf("luat-%d", i), Code: "REQUIRED", Detail: "query"})
	}
	return out
}

// trust báo danh sách khoá đang tin như Update Service, không kèm gói nào.
func (l *lab) trust(t *testing.T, keys ...string) {
	t.Helper()
	_, err := l.SyncPackages(t.Context(), nil, keys)
	require.NoError(t, err)
}

// deliver giao nội dung một gói và đòi nó vào chờ xem trước.
func (l *lab) deliver(t *testing.T, p pack) {
	t.Helper()
	got, err := l.PutPackage(t.Context(), p.content(0))
	require.NoError(t, err)
	require.Equal(t, "pending", got.State)
}

// preview xem trước gói p.
func (l *lab) preview(t *testing.T, p pack) ledger.PackagePreview {
	t.Helper()
	file, err := l.PackageFile(t.Context(), p.ref.ID)
	require.NoError(t, err)
	got, err := l.PreviewPackage(t.Context(), file, p.rules)
	require.NoError(t, err)
	return got
}

// apply áp dụng gói p với mã xem trước token, trên ledger của lab. Đồng hồ kho đứng ở l.horizon.
func (l *lab) apply(ctx context.Context, p pack, token string) (ledger.PackageInfo, error) {
	return l.applyAt(ctx, p, token, func(context.Context) (eventread.Horizon, error) { return l.horizon, nil })
}

// applyAt là apply với đồng hồ kho do bên gọi đưa, dùng khi đồng hồ đó chạy tới trong lúc áp dụng.
//
// Tham số horizon là hàm ledger gọi để hỏi mốc an toàn của kho. Trả gói sau khi áp dụng, hoặc lỗi của ledger.
func (l *lab) applyAt(ctx context.Context, p pack, token string, horizon func(context.Context) (eventread.Horizon, error)) (ledger.PackageInfo, error) {
	file, err := l.PackageFile(ctx, p.ref.ID)
	if err != nil {
		return ledger.PackageInfo{}, err
	}
	rec := audit.New(detectionengine.Name, slog.New(slog.DiscardHandler), prometheus.NewRegistry())
	by := ledger.Author{UserID: uuid.New(), Request: uuid.New()}
	out, _, err := l.ApplyPackage(ctx, rec, by, "quantri", token, file, p.rules, horizon)
	return out, err
}

// install giao, xem trước rồi áp dụng gói p, và đòi mọi bước đều được.
func (l *lab) install(t *testing.T, p pack) ledger.PackagePreview {
	t.Helper()
	l.deliver(t, p)
	seen := l.preview(t, p)
	_, err := l.apply(t.Context(), p, seen.Token)
	require.NoError(t, err)
	return seen
}

// modes trả chế độ hiện tại của mọi luật của gói, theo mã luật.
func (l *lab) modes(t *testing.T) map[string]string {
	t.Helper()
	rows, err := l.admin.QueryContext(t.Context(), `SELECT package_key, mode FROM rule WHERE package_name = $1`, packName)
	require.NoError(t, err)
	defer func() { require.NoError(t, rows.Close()) }()
	out := map[string]string{}
	for rows.Next() {
		var key, mode string
		require.NoError(t, rows.Scan(&key, &mode))
		out[key] = mode
	}
	require.NoError(t, rows.Err())
	return out
}

// TestPackageFillsRemainingSlots là ca G4: 150 luật lọc đang chạy thì gói 200 luật lọc có 50 luật đầu Chạy thử và 150 luật
// Nháp, đúng như bản xem trước từng luật.
func TestPackageFillsRemainingSlots(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	l.trust(t, rulesKey)
	for range 150 {
		l.rule(t, spec{})
	}
	rules := make([]ledger.PackageRule, 200)
	for i := range rules {
		rules[i] = packRule(fmt.Sprintf("luat-%03d", i), "Bản đầu.")
	}
	p := newPack([3]uint32{3, 0, 0}, rules...)
	l.deliver(t, p)

	start := time.Now()
	seen := l.preview(t, p)
	previewed := time.Since(start)
	require.Len(t, seen.Changes, 200)
	require.Zero(t, seen.Unchanged)
	require.Empty(t, seen.Replaces)
	for i, c := range seen.Changes {
		want := "trial"
		if i >= 50 {
			want = "draft"
		}
		require.Equal(t, ledger.PackageChange{Kind: ledger.ChangeAdded, Key: rules[i].Key, ID: rules[i].ID, Name: rules[i].Name, After: want, NoSlot: i >= 50}, c)
	}
	require.Zero(t, l.number(t, `SELECT count(*) FROM rule WHERE package_name IS NOT NULL`), "xem trước không ghi gì")

	start = time.Now()
	info, err := l.apply(t.Context(), p, seen.Token)
	applied := time.Since(start)
	require.NoError(t, err)
	t.Logf("gói 200 luật: xem trước %v, áp dụng %v", previewed, applied)
	require.Less(t, applied, time.Minute)
	require.Equal(t, "applied", info.State)
	require.Equal(t, uint32(50), info.Running)
	require.Equal(t, "quantri", info.AppliedBy)

	got := l.modes(t)
	for _, c := range seen.Changes {
		require.Equal(t, c.After, got[c.Key], c.Key)
	}
	// Luật mới bắt đầu từ mốc an toàn lúc áp dụng, chung một mốc để vào cùng một lô quét.
	require.Equal(t, 50, l.number(t, `SELECT count(*) FROM scan_task s JOIN rule r USING (rule_id) WHERE r.package_name = $1 AND s.kind = 'live'
		AND s.state = 'active' AND s.scan_from = $2 AND r.trialled_at IS NOT NULL`, packName, l.horizon.Safe))
	require.Equal(t, 200, l.number(t, `SELECT count(*) FROM rule r JOIN rule_version v USING (rule_id, version) WHERE r.source = 'vendor' AND r.package_present
		AND r.package_version = '3.0.0' AND v.package_version = '3.0.0' AND v.description = 'Bản đầu.' AND v.attack = '{T1105}' AND v.severity_id = 4`))
	require.Zero(t, l.number(t, `SELECT count(*) FROM rule_package WHERE rules_json IS NOT NULL`), "áp dụng xong thì tệp rời database")
	require.Equal(t, []string{"rule_package.apply success"}, l.auditTrail(t))
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM audit_events WHERE event_type = 'rule_change' AND object_type = 'package' AND object_id = $1
		AND details->>'name' = $2 AND details->>'version' = '3.0.0' AND NOT details ? 'replaced_version' AND length(details->>'manifest_sha256') = 64
		AND (details->>'added')::int = 200 AND (details->>'changed')::int = 0 AND (details->>'dropped')::int = 0 AND (details->>'unchanged')::int = 0
		AND jsonb_array_length(details->'started') = 50 AND details->'paused' = '[]'`, p.ref.ID.String(), packName))
}

// TestPackageStatusFollowsFiveSteps là ca G5: năm bước ở 06.20 mục 8.3, theo đúng thứ tự.
func TestPackageStatusFollowsFiveSteps(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	// status hỏi tình trạng một gói như Update Service báo mỗi phút.
	status := func(p pack, keys ...string) ledger.PackageStatus {
		t.Helper()
		got, err := l.SyncPackages(t.Context(), []ledger.PackageRef{p.ref}, keys)
		require.NoError(t, err)
		require.Len(t, got, 1)
		require.Equal(t, p.ref.ID, got[0].ID)
		return got[0]
	}
	first := newPack([3]uint32{3, 9, 0}, packRule("a", "Bản đầu."))
	require.Equal(t, ledger.PackageNeeded, status(first, rulesKey).State, "bước 5: chưa có nội dung")
	l.deliver(t, first)
	require.Equal(t, "pending", status(first, rulesKey).State, "bước 3")
	again, err := l.PutPackage(t.Context(), first.content(0))
	require.NoError(t, err)
	require.Equal(t, "pending", again.State, "giao lại cho cùng kết quả")
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM rule_package`))

	bad := newPack([3]uint32{3, 9, 1}, packRule("a", "Bản hỏng."))
	got, err := l.PutPackage(t.Context(), bad.content(2))
	require.NoError(t, err)
	require.Equal(t, "rejected", got.State)
	got = status(bad, rulesKey)
	require.Equal(t, "rejected", got.State, "bước 3")
	require.Equal(t, uint32(2), got.ProblemCount)
	require.Equal(t, []ledger.PackageProblem{{RuleKey: "luat-0", Code: "REQUIRED", Detail: "query"}, {RuleKey: "luat-1", Code: "REQUIRED", Detail: "query"}}, got.Problems)
	require.Equal(t, "pending", status(first, rulesKey).State, "bản bị từ chối không đụng tới bản khác")

	// Bản bị từ chối mới hơn thay bản bị từ chối cũ hơn; bản cũ được báo là đã gỡ, không thì nó lại được giao tới.
	worse := newPack([3]uint32{3, 9, 2}, packRule("a", "Vẫn hỏng."))
	_, err = l.PutPackage(t.Context(), worse.content(1))
	require.NoError(t, err)
	require.Equal(t, ledger.PackageRemoved, status(bad, rulesKey).State, "bước 4")

	seen := l.preview(t, first)
	_, err = l.apply(t.Context(), first, seen.Token)
	require.NoError(t, err)
	require.Equal(t, "applied", status(first, rulesKey).State, "bước 1")

	// 3.10.0 lớn hơn 3.9.0 dù chữ "3.10" đứng trước "3.9".
	skipped := newPack([3]uint32{3, 9, 3}, packRule("a", "Bản chờ mãi không ai áp dụng."))
	l.deliver(t, skipped)
	require.Zero(t, l.number(t, `SELECT count(*) FROM rule_package WHERE version = '{3,9,2}'`), "bản mới tới thì bản bị từ chối cũ hơn đi")
	second := newPack([3]uint32{3, 10, 0}, packRule("a", "Bản sau."))
	seen = l.install(t, second)
	require.Equal(t, "3.9.0", seen.Replaces)
	require.Equal(t, []string{"3.9.3"}, seen.Drops)
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM rule_package`), "bản cũ và các bản nhỏ hơn đã đi")
	require.Equal(t, ledger.PackageRemoved, status(first, rulesKey).State, "bước 2: đã có bản mới hơn")
	late, err := l.PutPackage(t.Context(), first.content(0))
	require.NoError(t, err)
	require.Equal(t, ledger.PackageRemoved, late.State, "lần giao tới muộn không làm sống lại bản cũ")

	// Bản nhỏ hơn mà bản đang dùng không còn khoá nào được tin: bỏ qua bước 2, tới bước 4 hoặc 5.
	older := newPack([3]uint32{3, 9, 5}, packRule("a", "Bản khác."))
	require.Equal(t, ledger.PackageRemoved, status(older, rulesKey).State)
	require.Equal(t, ledger.PackageNeeded, status(older, otherKey).State)

	// Database Update Service lùi về một mã đã gỡ: gói đang dùng vẫn là đang dùng và nhận lại mã đó.
	restored := second
	restored.ref.ID = first.ref.ID
	require.Equal(t, "applied", status(restored, rulesKey).State, "bước 1 đứng trước bước 4")
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM rule_package WHERE package_id = $1`, first.ref.ID))
	// Lên bản mới sau đó vẫn được, dù mã cũ đã nằm sẵn trong bảng đã gỡ.
	l.install(t, newPack([3]uint32{3, 11, 0}, packRule("a", "Bản sau nữa.")))
}

// TestRemovingLastKeyBlocksPendingPackage là phần khoá của ca G5: danh sách khoá rỗng vẫn được lưu, và gói đang chờ không
// áp dụng được nữa cho tới khi nó được ký bằng một khoá còn tin.
func TestRemovingLastKeyBlocksPendingPackage(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	l.trust(t, rulesKey)
	p := newPack([3]uint32{3, 0, 0}, packRule("a", "Bản đầu."))
	l.deliver(t, p)
	seen := l.preview(t, p)
	require.Equal(t, ledger.BlockNone, seen.Package.Blocked)

	_, err := l.SyncPackages(t.Context(), nil, nil) // Kho không gói, không khoá: cả hai danh sách tới dưới dạng nil.
	require.NoError(t, err)
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM rule_package_trust WHERE key_ids = '{}'`))
	_, err = l.apply(t.Context(), p, seen.Token)
	require.ErrorIs(t, err, ledger.ErrPackageKeyRemoved)
	require.Equal(t, ledger.BlockKeyRemoved, l.preview(t, p).Package.Blocked, "vẫn xem được, và nói rõ vì sao bị chặn")
	require.Empty(t, l.modes(t))

	// Bên phát hành ký thêm khoá khác rồi gói được nhập lại: cùng nội dung, mã lần nhập và danh sách khoá mới.
	p.ref.ID, p.ref.KeyIDs = uuid.New(), []string{rulesKey, otherKey}
	got, err := l.SyncPackages(t.Context(), []ledger.PackageRef{p.ref}, []string{otherKey})
	require.NoError(t, err)
	require.Equal(t, "pending", got[0].State)
	_, err = l.apply(t.Context(), p, seen.Token) // Không luật nào đổi nên bản xem trước cũ vẫn đúng.
	require.NoError(t, err)
	require.Equal(t, map[string]string{"a": "trial"}, l.modes(t))
}

// TestPreviewGoesStaleWhenRulesChange là ca G6: mọi thay đổi trên luật có câu truy vấn hay trên các bản cùng tên làm bản
// xem trước thành cũ; danh sách IoC đổi thì không.
func TestPreviewGoesStaleWhenRulesChange(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]func(t *testing.T, l *lab, api *rulesAPI, soc uuid.UUID){
		"tạo luật": func(t *testing.T, _ *lab, api *rulesAPI, _ uuid.UUID) { api.draft(t, filterRule()) },
		"sửa luật": func(t *testing.T, l *lab, _ *rulesAPI, soc uuid.UUID) {
			rec := audit.New(detectionengine.Name, slog.New(slog.DiscardHandler), prometheus.NewRegistry())
			_, err := l.AddVersion(t.Context(), rec, ledger.Author{UserID: uuid.New()}, soc, 1, "Tên mới", packRule("x", "").Content)
			require.NoError(t, err)
		},
		"đổi chế độ": func(t *testing.T, _ *lab, api *rulesAPI, _ uuid.UUID) {
			_, err := api.setMode(t, analyst(), api.only(t), dev1.RuleMode_RULE_MODE_PAUSED)
			require.NoError(t, err)
		},
		"áp dụng gói khác": func(t *testing.T, l *lab, _ *rulesAPI, _ uuid.UUID) {
			other := newPack([3]uint32{1, 0, 0}, packRule("khac", ""))
			other.ref.Name = "linux-co-ban"
			l.install(t, other)
		},
		"bản nhỏ hơn vừa tới": func(t *testing.T, l *lab, _ *rulesAPI, _ uuid.UUID) {
			l.deliver(t, newPack([3]uint32{2, 9, 0}, packRule("a", "Bản nhỏ hơn.")))
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			l := newLab(t, limits)
			l.trust(t, rulesKey)
			soc := l.rule(t, spec{})
			api := serveRules(t, l)
			p := newPack([3]uint32{3, 0, 0}, packRule("a", "Bản đầu."))
			l.deliver(t, p)
			seen := l.preview(t, p)

			change(t, l, api, soc)

			_, err := l.apply(t.Context(), p, seen.Token)
			require.ErrorIs(t, err, ledger.ErrPreviewStale)
			require.Empty(t, l.modes(t), "không luật nào của gói được thêm")
			again := l.preview(t, p)
			require.NotEqual(t, seen.Token, again.Token)
			_, err = l.apply(t.Context(), p, again.Token)
			require.NoError(t, err, "xem lại rồi thì áp dụng được")
		})
	}
	t.Run("danh sách IoC đổi", func(t *testing.T) {
		t.Parallel()
		l := newLab(t, limits)
		l.trust(t, rulesKey)
		l.exec(t, `INSERT INTO rule (rule_id, source, name, mode, version) VALUES ($1, 'system', 'Đối chiếu IoC', 'alert', 1)`, ledger.IocRuleID)
		l.exec(t, `INSERT INTO rule_version (rule_id, version, language, query, every_seconds, window_seconds, group_by, group_seconds,
			cooldown_seconds, severity_id, risk_score, description, created_by) VALUES ($1, 1, 'ioc', '', 1, 0, 'event', 86400, 300, 3, 40, '', 'system')`, ledger.IocRuleID)
		p := newPack([3]uint32{3, 0, 0}, packRule("a", "Bản đầu."))
		l.deliver(t, p)
		seen := l.preview(t, p)
		l.exec(t, `UPDATE rule SET change_seq = change_seq + 1 WHERE rule_id = $1`, ledger.IocRuleID) // Mỗi lần danh sách IoC đổi.
		_, err := l.apply(t.Context(), p, seen.Token)
		require.NoError(t, err)
	})
}

// TestKilledApplyChangesNothing là ca G7: phiên PostgreSQL bị cắt sau khi mọi luật đã ghi, trước commit.
func TestKilledApplyChangesNothing(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	l.trust(t, rulesKey)
	old := newPack([3]uint32{3, 0, 0}, packRule("giu", "Bản đầu."), packRule("bo", "Bản đầu."), packRule("doi", "Bản đầu."))
	l.install(t, old)
	next := newPack([3]uint32{3, 1, 0}, packRule("giu", "Bản đầu."), packRule("doi", "Bản sau."), packRule("moi", "Bản sau."))
	l.deliver(t, next)
	seen := l.preview(t, next)
	// state chụp mọi bảng mà việc áp dụng ghi.
	state := func() string {
		var out string
		require.NoError(t, l.admin.QueryRowContext(t.Context(), `SELECT concat_ws(E'\n',
			(SELECT string_agg(r::text, E'\n' ORDER BY rule_id) FROM rule r), (SELECT string_agg(v::text, E'\n' ORDER BY rule_id, version) FROM rule_version v),
			(SELECT string_agg(s::text, E'\n' ORDER BY task_id) FROM scan_task s), (SELECT string_agg(p::text, E'\n' ORDER BY package_id) FROM rule_package p),
			(SELECT string_agg(g::text, E'\n' ORDER BY package_id) FROM rule_package_removed g), (SELECT count(*) FROM audit_events))`).Scan(&out))
		return out
	}
	before := state()

	// Dòng kiểm toán là câu ghi cuối cùng trước commit. Trigger bắt nó đứng chờ một khoá mà test đang giữ, nên lúc phiên bị
	// cắt thì mọi luật đã ghi xong.
	const gate = 7401
	l.exec(t, `CREATE FUNCTION stop_here() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN PERFORM pg_advisory_xact_lock(7401); RETURN NEW; END $$`)
	l.exec(t, `CREATE TRIGGER stop_here BEFORE INSERT ON audit_events FOR EACH ROW EXECUTE FUNCTION stop_here()`)
	release := l.lock(t, `SELECT pg_advisory_xact_lock($1)`, gate)
	failed := make(chan error, 1)
	go func() {
		_, err := l.apply(context.WithoutCancel(t.Context()), next, seen.Token)
		failed <- err
	}()
	l.waiting(t, 1)
	require.Equal(t, 1, l.number(t, `SELECT count(pg_terminate_backend(pid)) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`))
	require.Error(t, <-failed)
	release(0)
	l.exec(t, `DROP TRIGGER stop_here ON audit_events`)
	require.Equal(t, before, state(), "không luật nào đổi và gói vẫn chờ")

	_, err := l.apply(t.Context(), next, seen.Token)
	require.NoError(t, err, "áp dụng lại được bằng đúng bản xem trước cũ")
	require.Equal(t, map[string]string{"giu": "trial", "doi": "trial", "moi": "trial", "bo": "paused"}, l.modes(t))
	_, err = l.apply(t.Context(), next, seen.Token)
	require.ErrorIs(t, err, ledger.ErrPackageChanged, "bấm lại sau khi đã áp dụng")
}

// TestUpgradeKeepsRunningRulesScanning kiểm việc ghi của các dòng còn lại ở mục 21.2: luật không đổi không bị đụng, luật đổi
// nội dung giữ mốc, luật bị bỏ đứng yên rồi trở lại với đoạn đã nghỉ được bỏ qua.
func TestUpgradeKeepsRunningRulesScanning(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	l.trust(t, rulesKey)
	started := mark.Add(time.Hour)
	l.safeAt(started)
	l.install(t, newPack([3]uint32{3, 0, 0}, packRule("giu", "Bản đầu."), packRule("bo", "Bản đầu."), packRule("doi", "Bản đầu.")))
	id := func(key string) uuid.UUID { return packRule(key, "").ID }
	seq := func(key string) int { return l.number(t, `SELECT change_seq FROM rule WHERE rule_id = $1`, id(key)) }
	kept, changed := seq("giu"), seq("doi")

	dropped := started.Add(time.Hour)
	l.safeAt(dropped)
	seen := l.install(t, newPack([3]uint32{3, 1, 0}, packRule("giu", "Bản đầu."), packRule("doi", "Bản sau.")))
	require.Equal(t, "3.0.0", seen.Replaces)
	require.Equal(t, uint32(1), seen.Unchanged)
	require.Equal(t, []ledger.PackageChange{
		{Kind: ledger.ChangeChanged, Key: "doi", ID: id("doi"), Name: "Luật doi", Before: "trial", After: "trial"},
		{Kind: ledger.ChangeDropped, Key: "bo", ID: id("bo"), Name: "Luật bo", Before: "trial", After: "paused"},
	}, seen.Changes)
	require.Equal(t, kept, seq("giu"), "lượt đang quét của luật không đổi vẫn ghi được")
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM rule_version WHERE rule_id = $1`, id("giu")))
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM rule WHERE rule_id = $1 AND package_version = '3.1.0'`, id("giu")))
	require.Equal(t, changed+1, seq("doi"), "lượt đang quét bằng nội dung cũ không ghi được")
	require.Equal(t, started, l.live(t, id("doi")).From, "mốc đứng yên nên không hở đoạn nào")
	require.Empty(t, l.tasks(t, id("doi"), "gap"))
	require.Equal(t, "stopped", l.live(t, id("bo")).State)
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM rule WHERE rule_id = $1 AND NOT package_present AND package_pause = 'left'
		AND package_pause_seq = change_seq AND resume_mode = 'trial' AND package_version = '3.0.0'`, id("bo")))

	back := dropped.Add(time.Hour)
	l.safeAt(back)
	seen = l.install(t, newPack([3]uint32{3, 2, 0}, packRule("giu", "Bản đầu."), packRule("doi", "Bản sau."), packRule("bo", "Bản đầu.")))
	require.Equal(t, []ledger.PackageChange{
		{Kind: ledger.ChangeAdded, Key: "bo", ID: id("bo"), Name: "Luật bo", Before: "paused", After: "trial", Remembered: "trial", RestSkipped: true},
	}, seen.Changes)
	require.Equal(t, back, l.live(t, id("bo")).From)
	gaps := l.tasks(t, id("bo"), "gap")
	require.Len(t, gaps, 1)
	require.Equal(t, "skipped paused", gaps[0].State+" "+gaps[0].Reason, "đoạn nằm ngoài gói ghi là đã bỏ qua")
	require.Equal(t, []time.Time{started, back}, []time.Time{gaps[0].From, gaps[0].To})
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM scan_task WHERE rule_id = $1 AND state = 'skipped' AND finished_at IS NOT NULL`, id("bo")), "thiếu giờ xong thì lượt dọn không bao giờ xoá dòng này")
}

// TestApplyNeedsStoreOnlyToStartRules: ClickHouse dừng thì áp dụng gói có luật bắt đầu chạy bị từ chối trọn vẹn; gói chỉ
// đổi nội dung vẫn áp dụng được (06.16 mục 26).
func TestApplyNeedsStoreOnlyToStartRules(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	l.trust(t, rulesKey)
	applyDown := func(p pack, token string) error {
		file, err := l.PackageFile(t.Context(), p.ref.ID)
		require.NoError(t, err)
		rec := audit.New(detectionengine.Name, slog.New(slog.DiscardHandler), prometheus.NewRegistry())
		_, _, err = l.ApplyPackage(t.Context(), rec, ledger.Author{UserID: uuid.New()}, "quantri", token, file, p.rules,
			func(context.Context) (eventread.Horizon, error) { return eventread.Horizon{}, context.DeadlineExceeded })
		return err
	}
	first := newPack([3]uint32{3, 0, 0}, packRule("a", "Bản đầu."))
	l.deliver(t, first)
	seen := l.preview(t, first)
	require.ErrorIs(t, applyDown(first, seen.Token), ledger.ErrHorizonUnknown)
	require.Empty(t, l.modes(t))
	_, err := l.apply(t.Context(), first, seen.Token)
	require.NoError(t, err)

	second := newPack([3]uint32{3, 1, 0}, packRule("a", "Bản sau."))
	l.deliver(t, second)
	require.NoError(t, applyDown(second, l.preview(t, second).Token))
}

// TestApplyDoesNotHoldUpOtherRules là ca G14: gói 2.000 luật áp dụng xong dưới 30 giây, lần đầu cũng như lần đổi cả 2.000
// luật, rồi gỡ xong dưới 30 giây; trong cả ba việc, luật khác không ngừng quét quá 2 giây. Một luật SOC vẫn nhận việc và
// ghi kết quả liên tục trong lúc đó; từ việc thứ hai nó nằm chung mốc với các luật đang chạy của gói, tức chung lô với
// những luật đang bị đổi.
func TestApplyDoesNotHoldUpOtherRules(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	l.trust(t, rulesKey)
	l.rule(t, spec{})
	pack2000 := func(v [3]uint32, note string) pack {
		rules := make([]ledger.PackageRule, 2000)
		for i := range rules {
			rules[i] = packRule(fmt.Sprintf("luat-%04d", i), note+strings.Repeat(" mô tả", 250)) // Khoảng 1.500 ký tự mỗi luật.
		}
		return newPack(v, rules...)
	}
	// Một đồng hồ kho giả duy nhất, chỉ đi tới, cho cả vòng quét lẫn goroutine áp dụng, sống qua cả ba việc. Kho thật chỉ
	// có một đồng hồ: cho hai bên hai mốc lệch nhau thì ledger thấy đồng hồ kho bị lùi, và đó là lỗi nó phải báo.
	var passed atomic.Int64 // Số giây sự kiện mới đã tới kho giả.
	storeClock := func() eventread.Horizon {
		h := l.horizon // Trong test này không ai ghi l.horizon, nên hai goroutine cùng đọc được.
		h.Safe = h.Safe.Add(time.Duration(passed.Load()) * time.Second)
		return h
	}
	// meanwhile chạy work ở một goroutine, còn luật SOC quét liên tục cho tới khi work xong; rồi đòi work xong trong hạn và
	// luật SOC không bị ngừng lâu. what là tên việc, để đọc log.
	meanwhile := func(what string, work func() error) {
		done := make(chan error, 1)
		start := time.Now()
		go func() { done <- work() }()
		var (
			slowest time.Duration // Quãng lâu nhất luật SOC không ghi được lượt nào trong lúc work chạy.
			last    = start       // Lúc lượt gần nhất ghi xong; đầu tiên tính từ lúc bắt đầu work.
			scans   int
			took    time.Duration // Thời gian của work; khác 0 là work đã xong.
		)
		for took == 0 {
			select {
			case err := <-done:
				require.NoError(t, err, what)
				took = time.Since(start)
			default:
				passed.Add(1) // Mỗi lượt có một giây sự kiện mới để xét.
				l.due(t)      // Giờ hẹn về quá khứ, để đo thời gian chờ khoá chứ không đo chu kỳ một giây.
				lot, err := l.Claim(t.Context(), ledger.Filters)
				require.NoError(t, err)
				if lot == nil {
					continue // Lượt trước vừa trả việc xong hoặc dòng đang bị khoá: thử lại ngay.
				}
				// Commit bị từ chối vì change_seq đổi vẫn là một lượt không phải chờ; ở đây chỉ đo thời gian.
				slice, err := lot.Slice(storeClock())
				require.NoError(t, err)
				if err := l.Commit(t.Context(), lot, l.seq(t), slice, eventread.Result{}); err != nil {
					require.ErrorIs(t, err, ledger.ErrHoldsChanged)
				}
				// Đo từ lượt trước, không chỉ đo lượt này: lúc dòng bị khoá thì Claim không trả việc, và quãng đó mới là lúc
				// luật ngừng.
				slowest, last, scans = max(slowest, time.Since(last)), time.Now(), scans+1
			}
		}
		slowest = max(slowest, time.Since(last)) // Quãng cuối, từ lượt gần nhất tới lúc work xong.
		t.Logf("%s: %v; %d lượt quét song song, quãng ngừng lâu nhất %v", what, took, scans, slowest)
		require.NotZero(t, scans, what)
		require.Less(t, slowest, 2*time.Second, what)
		require.Less(t, took, 30*time.Second, what) // API Gateway chờ RPC áp dụng 45 giây, RPC gỡ 15 giây.
	}
	// together dồn mọi việc quét đang chạy về chung một mốc, để luật SOC vào cùng lô với luật của gói.
	together := func() {
		l.exec(t, `UPDATE scan_task SET scan_from = (SELECT max(scan_from) FROM scan_task WHERE kind = 'live') WHERE kind = 'live'`)
	}

	var used pack // Gói đang dùng sau vòng lặp: bản đem gỡ.
	for _, p := range []pack{pack2000([3]uint32{3, 0, 0}, "Bản đầu."), pack2000([3]uint32{3, 1, 0}, "Bản sau.")} {
		together()
		l.deliver(t, p)
		seen := l.preview(t, p)
		meanwhile(fmt.Sprintf("áp dụng gói %v 2.000 luật", p.ref.Version), func() error {
			_, err := l.applyAt(context.WithoutCancel(t.Context()), p, seen.Token,
				func(context.Context) (eventread.Horizon, error) { return storeClock(), nil })
			return err
		})
		used = p
	}

	together()
	rec := audit.New(detectionengine.Name, slog.New(slog.DiscardHandler), prometheus.NewRegistry())
	var removed ledger.RemovedPackage
	meanwhile("gỡ gói 2.000 luật", func() error {
		var err error
		removed, err = l.RemovePackage(context.WithoutCancel(t.Context()), rec, ledger.Author{UserID: uuid.New(), Request: uuid.New()},
			used.ref.ID, contract.RulePackageApplied)
		return err
	})
	require.Positive(t, removed.Paused, "gói đang dùng có luật đang chạy để tạm dừng")
	require.Zero(t, l.number(t, `SELECT count(*) FROM rule WHERE package_present`))
}

// TestPackageMigrationRoundTrip là ca G13: lùi migration rồi nâng lại khi luật của gói đang chạy.
func TestPackageMigrationRoundTrip(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	l.trust(t, rulesKey)
	first := newPack([3]uint32{3, 0, 0}, packRule("giu", "Bản đầu."), packRule("bo", "Bản đầu."))
	l.install(t, first)
	_, err := l.runtime.ExecContext(t.Context(), `DELETE FROM rule_package_removed`)
	require.ErrorContains(t, err, "permission denied", "quên một lần gỡ thì gói đã gỡ quay lại")
	_, err = l.runtime.ExecContext(t.Context(), `UPDATE rule_package_removed SET removed_at = now()`)
	require.ErrorContains(t, err, "permission denied")

	var database string
	require.NoError(t, l.admin.QueryRowContext(t.Context(), `SELECT current_database()`).Scan(&database))
	owner, err := postgres.Open(t.Context(), dsnFor(database, "detection_engine_migration"))
	require.NoError(t, err)
	defer func() { require.NoError(t, owner.Close()) }()
	migrations, err := goose.NewProvider(goose.DialectPostgres, owner, os.DirFS("../../../internal/detectionengine/migrations"))
	require.NoError(t, err)
	_, err = migrations.DownTo(t.Context(), 7) // Lược đồ ngay trước gói luật.
	require.NoError(t, err)
	require.Equal(t, 2, l.number(t, `SELECT count(*) FROM rule WHERE source = 'vendor' AND mode = 'trial'`), "luật vẫn chạy trên lược đồ cũ")
	_, err = migrations.Up(t.Context())
	require.NoError(t, err)
	l.trust(t, rulesKey)

	// Áp dụng lại đúng bản cũ: nhận ra luật cũ theo ID, không tạo luật trùng và không đổi gì.
	first.ref.ID = uuid.New()
	seen := l.install(t, first)
	require.Equal(t, []string{"trial", "trial"}, []string{seen.Changes[0].Before, seen.Changes[0].After})
	require.Equal(t, 2, l.number(t, `SELECT count(*) FROM rule WHERE package_present`))
	require.Equal(t, 2, l.number(t, `SELECT count(*) FROM rule_version WHERE rule_id IN (SELECT rule_id FROM rule WHERE package_present)`))
	l.install(t, newPack([3]uint32{3, 1, 0}, packRule("giu", "Bản đầu.")))
	require.Equal(t, map[string]string{"giu": "trial", "bo": "paused"}, l.modes(t))
}

// TestHiddenDraftsReturnOnNextApply: luật Nháp mà người vận hành giấu khi lùi bản (06.16 mục 27) tự hiện lại, không bị thêm
// trùng.
func TestHiddenDraftsReturnOnNextApply(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	l.trust(t, rulesKey)
	for range 200 {
		l.rule(t, spec{}) // Hết chỗ, để luật của gói vào Nháp.
	}
	l.install(t, newPack([3]uint32{3, 0, 0}, packRule("a", "Bản đầu."), packRule("b", "Bản đầu.")))
	require.Equal(t, map[string]string{"a": "draft", "b": "draft"}, l.modes(t))
	l.exec(t, `UPDATE rule SET deleted_at = now() WHERE package_name IS NOT NULL AND mode = 'draft'`)
	l.install(t, newPack([3]uint32{3, 1, 0}, packRule("a", "Bản đầu.")))
	require.Zero(t, l.number(t, `SELECT count(*) FROM rule WHERE package_name IS NOT NULL AND deleted_at IS NOT NULL`))
}

// TestPackagesListOrder: danh sách theo tên rồi phiên bản mới trước, so theo số.
func TestPackagesListOrder(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	l.trust(t, rulesKey)
	for _, v := range [][3]uint32{{3, 9, 0}, {3, 10, 0}, {2, 0, 0}} {
		l.deliver(t, newPack(v, packRule("a", "")))
	}
	other := newPack([3]uint32{1, 0, 0}, packRule("b", ""))
	other.ref.Name = "linux-co-ban"
	l.deliver(t, other)
	got, err := l.Packages(t.Context())
	require.NoError(t, err)
	var order []string
	for _, p := range got {
		order = append(order, p.Name+" "+p.Version)
	}
	require.Equal(t, []string{"linux-co-ban 1.0.0", "windows-co-ban 3.10.0", "windows-co-ban 3.9.0", "windows-co-ban 2.0.0"}, order)
	require.True(t, slices.IsSortedFunc(got, func(a, b ledger.PackageInfo) int { return strings.Compare(a.Name, b.Name) }))
	require.True(t, got[0].AppliedAt.IsZero())
	require.Equal(t, "quantri", got[0].ImportedBy)
}
