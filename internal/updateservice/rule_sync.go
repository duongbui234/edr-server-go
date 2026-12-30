package updateservice

// Vòng báo cho Detection engine (06.20 mục 8.3 và 8.4). Mỗi lượt gửi danh sách mọi gói luật trong kho cùng các
// mã khoá đang tin, ghi lại tình trạng từng gói để trang Gói cập nhật hiện, xoá các gói câu trả lời cho xoá
// (mục 7.2), rồi giao trọn nội dung những gói bên đó chưa có. Lượt nào cũng gửi lại toàn bộ, nên mất một lượt,
// Detection engine dừng, hay khôi phục database ở bên nào, cũng tự khớp lại ở lượt sau.
//
// Từ lúc Detection engine giữ nội dung, việc xem trước và áp dụng không cần Update Service nữa.

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	dev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"
	updatev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/updateservice/v1"
	rules "github.com/duongbui234/edr-server-go/internal/contract/detectionenginecontract"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
	contract "github.com/duongbui234/edr-server-go/internal/contract/updateservicecontract"
	"github.com/duongbui234/edr-server-go/internal/updateservice/store"
)

// receiverDetectionEngine là tên bên nhận trong bảng package_sync và nhãn của số đo.
const receiverDetectionEngine = "detection_engine"

// RuleSyncOptions là những thứ vòng báo cần ngoài kho và Detection engine.
type RuleSyncOptions struct {
	Log     *slog.Logger          // Log của tiến trình.
	Metrics prometheus.Registerer // Nơi đăng ký số đo tuổi của lần báo gần nhất.
	Now     func() time.Time      // Đồng hồ: tính "quá 5 phút".
}

// RuleSync là vòng báo gói luật. Dựng nó trước Importer, vì ImporterOptions.Changed gọi Wake của nó.
type RuleSync struct {
	packages *Packages                     // Danh sách gói, và nơi ghi câu trả lời.
	engine   dev1.RulePackageServiceClient // Detection engine.
	log      *slog.Logger                  // Log của tiến trình.
	now      func() time.Time              // Đồng hồ.
	wake     chan struct{}                 // Có gói vừa đổi. Đệm một phần tử: nhiều lần gọi gộp thành một lượt.
	age      *syncAge                      // Lần báo được gần nhất của tiến trình này.

	// refused là các lần nhập mà Detection engine trả INVALID_ARGUMENT. Gửi lại cũng vậy, nên không gửi nữa
	// tới khi dịch vụ khởi động lại: lúc đó có thể một trong hai bên đã lên bản khác. Chỉ Report đụng tới.
	refused map[uuid.UUID]bool
}

// NewRuleSync dựng vòng báo; bên gọi chạy Run trong một goroutine. engine là kết nối tới Detection engine; chưa
// nối được thì mỗi lượt báo tự lỗi và lượt sau thử lại.
func NewRuleSync(packages *Packages, engine dev1.RulePackageServiceClient, options RuleSyncOptions) *RuleSync {
	return &RuleSync{
		packages: packages,
		engine:   engine,
		log:      options.Log,
		now:      options.Now,
		wake:     make(chan struct{}, 1),
		age:      newSyncAge(options.Metrics, receiverDetectionEngine, options.Now),
		refused:  map[uuid.UUID]bool{},
	}
}

// Wake nhờ vòng báo chạy ngay. Không chờ. Đang có lượt chạy thì sau nó có thêm một lượt nữa, vì lượt đang chạy
// có thể đã đọc danh sách trước thay đổi này.
func (r *RuleSync) Wake() {
	select {
	case r.wake <- struct{}{}:
	default: // Đã có một tín hiệu đang chờ.
	}
}

// Overdue cho biết đã quá 5 phút chưa báo được, tính từ lần báo được gần nhất hoặc từ lúc dịch vụ khởi động.
// Lúc đó gói luật mới nhập chưa xem trước được, và khoá vừa gỡ chưa chặn được việc áp dụng.
func (r *RuleSync) Overdue() bool { return r.age.get() > overdueAfter }

// Run báo ngay, mỗi 60 giây, và mỗi khi có người gọi Wake, tới khi ctx bị huỷ.
//
// importer là phần giữ kho: mỗi lượt nhờ goroutine Importer.Run soát kho, nên Importer.Run phải đang chạy.
func (r *RuleSync) Run(ctx context.Context, importer *Importer) {
	ticker := time.NewTicker(syncInterval)
	defer ticker.Stop()
	for {
		if err := r.Report(ctx, importer); err != nil && ctx.Err() == nil {
			r.log.WarnContext(ctx, "chưa báo được danh sách gói luật cho Detection engine, sẽ báo lại", "after", syncInterval, "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-r.wake:
		case <-ticker.C:
		}
	}
}

// Report là một lượt báo: soát kho, gửi danh sách, ghi tình trạng từng gói, xoá các gói được xoá, rồi giao các
// gói còn thiếu nội dung. Run gọi hàm này; test gọi thẳng khi không chạy Run, để biết chắc một lượt đã xong. Hai
// lượt không được chạy cùng lúc.
//
// Trả lỗi khi danh sách chưa tới được Detection engine, chưa ghi được câu trả lời, hoặc ctx bị huỷ. Một gói
// không giao hay không xoá được không phải là lỗi của lượt: nó chỉ được ghi log, và các gói sau vẫn được làm.
func (r *RuleSync) Report(ctx context.Context, importer *Importer) error {
	// Soát trước khi đọc danh sách, để không báo gói đã mất tệp là dùng được, và không bỏ sót gói còn tệp mà
	// database vừa khôi phục không biết.
	if err := importer.Sweep(ctx); err != nil {
		return fmt.Errorf("soát kho trước khi báo: %w", err)
	}
	trusted := importer.TrustedRuleKeys() // Cùng một danh sách để gửi đi và để xét gói nào có bản mới hơn.
	// Tình trạng trong kho đọc trước lời gọi: câu trả lời chỉ được dùng cho gói đã "Đang xoá" từ trước lúc hỏi.
	rows, err := r.packages.ruleRows(ctx, trusted)
	if err != nil {
		return err
	}
	answers, err := r.sync(ctx, rows, trusted)
	if err != nil {
		return fmt.Errorf("gửi danh sách %d gói luật: %w", len(rows), err)
	}
	needed, err := r.record(ctx, rows, answers)
	if err != nil {
		return err
	}
	r.age.reset()
	// Xoá trước khi giao: giao 20 MiB cho vài gói mất hàng chục giây, còn người bấm Xoá đang chờ.
	if err := r.removePackages(ctx, importer, rows, answers); err != nil {
		return err
	}
	for _, row := range needed {
		if err := r.deliver(ctx, importer, row); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			r.log.WarnContext(ctx, "chưa giao được gói luật cho Detection engine, sẽ giao lại", "package_id", row.ID, "name", row.Name,
				"version", row.Version, "after", syncInterval, "err", err)
		}
	}
	return nil
}

// sync gọi SyncRulePackages với mọi gói rows và danh sách khoá trusted. Danh sách khoá rỗng vẫn được gửi: nó
// nghĩa là không khoá nào còn được tin, và Detection engine phải chặn mọi gói đang chờ.
//
// Trả tình trạng theo package_id; lỗi gRPC khi không nhận được câu trả lời trong hạn.
func (r *RuleSync) sync(ctx context.Context, rows []ruleRow, trusted []string) (map[string]*dev1.RulePackageStatus, error) {
	req := &dev1.SyncRulePackagesRequest{TrustedKeyIds: trusted}
	for _, row := range rows {
		req.Packages = append(req.Packages, row.ref())
	}
	call, cancel := context.WithTimeout(ctx, rules.SyncRulePackagesTimeout)
	defer cancel()
	// WaitForReady: Detection engine vừa khởi động lại thì chờ nối xong trong hạn, thay vì lỗi ngay rồi để
	// người nhập gói chờ thêm một phút. Trần nhận mặc định 4 MiB của gRPC không đủ khi nhiều gói cùng bị từ chối.
	answer, err := r.engine.SyncRulePackages(call, req, grpc.WaitForReady(true), grpc.MaxCallRecvMsgSize(rules.MaxRulePackageReply))
	if err != nil {
		return nil, err
	}
	out := make(map[string]*dev1.RulePackageStatus, len(rows))
	for _, s := range answer.GetStatuses() {
		out[s.GetPackageId()] = s
	}
	return out, nil
}

// record ghi tình trạng của mọi gói trong rows theo answers, cùng giờ báo được, trong một giao dịch. Gói không có
// câu trả lời, hay có câu trả lời mà bản này chưa làm gì theo, thì giữ nguyên dòng.
//
// Trả các gói phải giao nội dung: bên kia hỏi, tệp trong kho dùng được, và chưa từng bị trả INVALID_ARGUMENT.
// Trả lỗi của PostgreSQL.
//
// Không đi qua Importer.inStoreLock: các cột này không đổi danh sách gói, nên không cần thêm một lượt báo.
func (r *RuleSync) record(ctx context.Context, rows []ruleRow, answers map[string]*dev1.RulePackageStatus) ([]ruleRow, error) {
	known := make(map[uuid.UUID]bool, len(rows)) // Phần của refused còn nằm trong kho.
	var needed []ruleRow
	err := r.packages.inTx(ctx, func(tx *sql.Tx) error {
		for _, row := range rows {
			known[row.ID] = r.refused[row.ID]
			review, ok := reviewOf(answers[row.ID.String()])
			if !ok {
				continue
			}
			if review.State == contract.ReviewWaiting {
				switch {
				case r.refused[row.ID]:
					review = refusedReview()
				case row.State == stateAvailable:
					needed = append(needed, row)
				}
			}
			if err := saveReview(ctx, tx, row.ID, review); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE package_sync SET synced_at = $2 WHERE receiver = $1`, receiverDetectionEngine, r.now()); err != nil {
			return fmt.Errorf("ghi giờ báo: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	for id := range r.refused {
		if !known[id] {
			delete(r.refused, id) // Gói đã xoá; mã lần nhập không bao giờ dùng lại.
		}
	}
	return needed, nil
}

// deliver giao trọn nội dung gói row rồi ghi kết quả kiểm. Không giao dịch nào đang mở trong lúc gọi.
//
// Trả nil khi xong, khi tệp trong kho hỏng và gói vừa thành missing, và khi Detection engine không nhận gói này
// (đã ghi log và ghi vào dòng). Trả lỗi khi chưa có kết quả và lượt sau phải làm lại.
func (r *RuleSync) deliver(ctx context.Context, importer *Importer, row ruleRow) error {
	content, err := importer.rulesFile(ctx, row.livePackage)
	if err != nil || content == nil {
		return err
	}
	req := &dev1.PutRulePackageRequest{
		Package:    row.ref(),                       // Danh tính của gói và các khoá đã ký nó.
		Title:      row.Title,                       // Tên cho người đọc, hiện ở thẻ Gói luật.
		ReleasedAt: timestamppb.New(row.ReleasedAt), // Giờ phát hành trong manifest.
		RulesJson:  content,                         // Đúng các byte vừa băm.
	}
	if row.ImportedBy.Valid { // Gói nhận lại từ kho thì không có người nhập, cả hai trường để rỗng.
		req.ImportedBy, req.ImportedByName = row.ImportedBy.UUID.String(), row.ImportedByName
	}
	call, cancel := context.WithTimeout(ctx, rules.PutRulePackageTimeout)
	defer cancel()
	answer, err := r.engine.PutRulePackage(call, req)
	if status.Code(err) == codes.InvalidArgument {
		r.log.ErrorContext(ctx, "Detection engine không nhận gói luật; không gửi lại tới khi dịch vụ khởi động lại", "package_id", row.ID,
			"name", row.Name, "version", row.Version, "err", err)
		r.refused[row.ID] = true
		return saveReview(ctx, r.packages.db, row.ID, refusedReview())
	}
	if err != nil {
		return err
	}
	review, ok := reviewOf(answer.GetStatus())
	if !ok {
		return nil // Vừa bị thay ở bên kia; lượt sau hỏi lại.
	}
	return saveReview(ctx, r.packages.db, row.ID, review)
}

// removePackages làm việc xoá mà câu trả lời của lượt này cho phép (06.20 mục 7.2 và 8.4): bắt đầu tự xoá gói đã
// bị thay, và làm nốt gói đang "Đang xoá". rows là danh sách đã gửi đi, answers là câu trả lời theo package_id.
//
// Một gói chưa xoá được, vì đĩa hay PostgreSQL, thì chỉ ghi log: nó đứng ở "Đang xoá" hay ở nguyên, và lượt sau
// làm lại. Trả lỗi chỉ khi ctx bị huỷ.
func (r *RuleSync) removePackages(ctx context.Context, importer *Importer, rows []ruleRow, answers map[string]*dev1.RulePackageStatus) error {
	for _, row := range rows {
		state := answers[row.ID.String()].GetState() // Không có câu trả lời thì là UNSPECIFIED.
		refused, decided := removalVerdict(row, state)
		if !decided {
			continue
		}
		err := r.removePackage(ctx, importer, row, removal{ID: row.ID, Refused: refused})
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			r.log.WarnContext(ctx, "chưa xoá được gói luật, sẽ làm lại", "package_id", row.ID, "name", row.Name, "version", row.Version,
				"after", syncInterval, "err", err)
		}
	}
	return nil
}

// removePackage thực hiện kết luận result cho gói row. Gói chưa ở "Đang xoá" thì đây là hệ thống tự xoá: ghi
// removing trước, để dù chết ngay sau đó thì lượt sau vẫn làm nốt. Trả lỗi của PostgreSQL hoặc lỗi dời thư mục.
func (r *RuleSync) removePackage(ctx context.Context, importer *Importer, row ruleRow, result removal) error {
	if row.State != stateRemoving { // Chỉ tới đây với kết luận "được xoá".
		started := false
		err := importer.inStoreLock(ctx, func(tx *sql.Tx) error {
			live, err := lockLive(ctx, tx, row.ID)
			// Gói đã xoá, được nhập lại (mã lần nhập mới), hay có người bấm Xoá trong lúc chờ câu trả lời. Với ca
			// bấm Xoá thì câu trả lời này có trước lúc bấm nên không tính; lượt sau xét.
			if err != nil || live == nil || live.State == stateRemoving {
				return err
			}
			started = true
			r.log.InfoContext(ctx, "gói luật đã bị thay, bị gỡ, hoặc bị từ chối mà đã có bản mới hơn; tự xoá khỏi kho", "package_id", row.ID,
				"name", row.Name, "version", row.Version)
			// remover rỗng ngoài mã yêu cầu: người làm là hệ thống. Cột remove_request_id bắt buộc nên cấp mã mới.
			return startRemoval(ctx, tx, live.ID, remover{Request: uuid.New()})
		})
		if err != nil || !started {
			return err
		}
	}
	return importer.settleRemoval(ctx, result)
}

// removalVerdict cho biết câu trả lời state nói gì về việc xoá gói row (bảng ở mục 7.2, và đoạn cuối mục 8.4).
//
// Trả decided false khi lượt này không xoá cũng không trả gói về. decided true với refused rỗng là được xoá;
// refused khác rỗng là gói đang "Đang xoá" phải trở về với mã đó.
func removalVerdict(row ruleRow, state dev1.RulePackageState) (refused string, decided bool) {
	removing := row.State == stateRemoving // Có người bấm Xoá, hoặc lượt trước hệ thống tự xoá chưa xong.
	switch state {
	case dev1.RulePackageState_RULE_PACKAGE_STATE_REMOVED: // Đã gỡ, hoặc bản mới hơn đã thay.
		return "", true
	case dev1.RulePackageState_RULE_PACKAGE_STATE_NEEDED: // Bên kia không giữ nội dung: xoá được, nhưng không tự xoá.
		return "", removing
	case dev1.RulePackageState_RULE_PACKAGE_STATE_REJECTED:
		// Gói bị từ chối mà kho đã có bản mới hơn thì không ai dùng được nữa. Người bấm Xoá thì không đi đường này:
		// gói bên kia đang giữ chỉ gỡ được ở trang Luật.
		if row.Superseded && (!removing || row.SystemRemoval) {
			return "", true
		}
		return contract.ReasonRemoveUnsupported, removing
	case dev1.RulePackageState_RULE_PACKAGE_STATE_PENDING_REVIEW, dev1.RulePackageState_RULE_PACKAGE_STATE_APPLIED:
		return contract.ReasonRemoveUnsupported, removing
	}
	return "", false // Không có câu trả lời, hay giá trị của bản Detection engine mới hơn: chờ.
}

// ruleRow là một gói luật chưa xoá, lúc lượt báo đọc danh sách.
type ruleRow struct {
	livePackage
	Title          string        // Tên cho người đọc.
	ReleasedAt     time.Time     // Giờ phát hành trong manifest.
	ImportedBy     uuid.NullUUID // Người nhập; NULL khi nhận lại từ kho.
	ImportedByName string        // Tên người đó lúc nhập.
	Superseded     bool          // Kho có phiên bản mới hơn của cùng tên mà khoá ký còn được tin.
	SystemRemoval  bool          // removed_by rỗng. Chỉ có nghĩa khi State là removing: hệ thống tự xoá.
}

// ref là danh tính của gói trong hợp đồng với Detection engine.
func (r ruleRow) ref() *dev1.RulePackageRef {
	return &dev1.RulePackageRef{
		PackageId:      r.ID.String(),    // Lần nhập này.
		Name:           r.Name,           // Cùng version và mã nội dung định danh gói.
		Version:        r.Version,        // Ba số.
		ManifestSha256: r.ManifestSHA256, // Mã nội dung.
		KeyIds:         r.KeyIDs,         // Để bên kia chặn áp dụng khi không khoá nào còn được tin.
	}
}

// ruleRows trả mọi gói luật chưa xoá, kể cả gói thiếu tệp, bị khoá hay đang xoá: bên kia vẫn phải biết mã lần nhập
// và mã khoá mới nhất của chúng. trusted là các mã khoá gói luật đang tin, để tính Superseded. Trả lỗi của
// PostgreSQL.
func (p *Packages) ruleRows(ctx context.Context, trusted []string) ([]ruleRow, error) {
	// Phiên bản được so theo ba số, không theo chữ, như checkNewer. Không khoá nào đang tin thì $1 là NULL và
	// không gói nào được tính là có bản mới hơn.
	rows, err := p.db.QueryContext(ctx, `
		SELECT `+liveColumns+`, title, released_at, imported_by, imported_by_name, removed_by IS NULL,
		  EXISTS (SELECT 1 FROM package n WHERE n.kind = 'rules' AND n.state <> 'removed' AND n.name = p.name
		    AND n.key_ids && $1::text[] AND string_to_array(n.version, '.')::int[] > string_to_array(p.version, '.')::int[])
		FROM package p WHERE kind = 'rules' AND state <> 'removed'
		ORDER BY imported_at, package_id`, trusted)
	if err != nil {
		return nil, fmt.Errorf("đọc danh sách gói luật để báo: %w", err)
	}
	defer func() { _ = rows.Close() }() // Lỗi đọc đã có rows.Err bên dưới.
	var out []ruleRow
	for rows.Next() {
		var row ruleRow
		var err error
		row.livePackage, err = scanLive(func(live ...any) error {
			return rows.Scan(append(live, &row.Title, &row.ReleasedAt, &row.ImportedBy, &row.ImportedByName, &row.SystemRemoval, &row.Superseded)...)
		})
		if err != nil {
			return nil, fmt.Errorf("đọc một gói luật để báo: %w", err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("đọc danh sách gói luật để báo: %w", err)
	}
	return out, nil
}

// ruleReview là tình trạng của một gói luật ở Detection engine: ba cột rule_* của bảng package.
type ruleReview struct {
	State    string       // Một trong contract.Review*.
	Problems ruleProblems // Các luật sai, đã được bên kia cắt ở 100 dòng và 32 KiB.
	Count    uint32       // Tổng số luật sai trước khi cắt.
}

// ruleProblem là một luật sai, cũng là một phần tử của cột rule_problems.
type ruleProblem struct {
	RuleKey string `json:"rule_key"` // Mã luật trong gói; rỗng là cả gói.
	Code    string `json:"code"`     // Mã lỗi ổn định, Console đổi thành câu.
	Detail  string `json:"detail"`   // Chi tiết, tối đa 200 ký tự.
}

// ruleProblems là cột rule_problems, kiểu jsonb.
type ruleProblems []ruleProblem

// Scan nhận JSON từ driver, dạng chữ hoặc byte; NULL thành danh sách rỗng. Trả lỗi khi cột sai khuôn.
func (p *ruleProblems) Scan(src any) error {
	switch raw := src.(type) {
	case nil:
		*p = nil
		return nil
	case []byte:
		return json.Unmarshal(raw, (*[]ruleProblem)(p))
	case string:
		return json.Unmarshal([]byte(raw), (*[]ruleProblem)(p))
	default:
		return fmt.Errorf("danh sách luật sai từ PostgreSQL có kiểu %T", src)
	}
}

// message đổi sang thông điệp của trang Gói cập nhật.
func (p ruleProblems) message() []*updatev1.RulePackageProblem {
	var out []*updatev1.RulePackageProblem
	for _, problem := range p {
		out = append(out, &updatev1.RulePackageProblem{RuleKey: problem.RuleKey, Code: problem.Code, Detail: problem.Detail})
	}
	return out
}

// reviewOf đổi câu trả lời của Detection engine sang tình trạng để ghi (bảng ở mục 8.3).
//
// Trả false khi không có gì để ghi: không có câu trả lời, giá trị lạ, hoặc REMOVED. Gói REMOVED rời kho
// (removePackages), nên không còn tình trạng nào để hiện.
func reviewOf(answer *dev1.RulePackageStatus) (ruleReview, bool) {
	out := ruleReview{}
	switch answer.GetState() {
	case dev1.RulePackageState_RULE_PACKAGE_STATE_NEEDED:
		out.State = contract.ReviewWaiting
	case dev1.RulePackageState_RULE_PACKAGE_STATE_PENDING_REVIEW:
		out.State = contract.ReviewPending
	case dev1.RulePackageState_RULE_PACKAGE_STATE_REJECTED:
		out.State, out.Count = contract.ReviewRejected, answer.GetProblemCount()
		for _, problem := range answer.GetProblems() {
			out.Problems = append(out.Problems, ruleProblem{RuleKey: problem.GetRuleKey(), Code: problem.GetCode(), Detail: problem.GetDetail()})
		}
	case dev1.RulePackageState_RULE_PACKAGE_STATE_APPLIED:
		out.State = contract.ReviewApplied
	default:
		return ruleReview{}, false
	}
	return out, true
}

// refusedReview là tình trạng của gói mà Detection engine trả INVALID_ARGUMENT: vẫn đang chờ, kèm một lỗi của cả gói
// để trang nói rằng chờ thêm cũng không được.
func refusedReview() ruleReview {
	return ruleReview{State: contract.ReviewWaiting, Problems: ruleProblems{{Code: rules.RulePackageInvalidReason}}, Count: 1}
}

// execer là *sql.DB hoặc *sql.Tx.
type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// saveReview ghi tình trạng của gói id, chỉ khi có đổi. Gói đã xoá trong lúc chờ câu trả lời thì không ghi gì. Trả
// lỗi của PostgreSQL.
func saveReview(ctx context.Context, db execer, id uuid.UUID, review ruleReview) error {
	var problems any // NULL khi không có luật sai nào.
	if len(review.Problems) > 0 {
		data, err := json.Marshal(review.Problems)
		if err != nil {
			return fmt.Errorf("đổi danh sách luật sai sang JSON: %w", err)
		}
		problems = string(data)
	}
	if _, err := db.ExecContext(ctx, `
		UPDATE package SET rule_review = $2, rule_problems = $3::jsonb, rule_problem_count = $4
		WHERE package_id = $1 AND state <> 'removed'
		  AND (rule_review, rule_problems, rule_problem_count) IS DISTINCT FROM ($2, $3::jsonb, $4::integer)`,
		id, review.State, problems, review.Count); err != nil {
		return fmt.Errorf("ghi tình trạng của gói luật: %w", err)
	}
	return nil
}

// rulesFile đọc rules.json của gói luật live và băm lại nó, trước khi giao cho Detection engine. Không Agent nào kiểm
// lại gói luật phía sau, nên đây là lần kiểm cuối cùng. Không giữ khoá kho và không mở giao dịch nào trong lúc băm.
//
// Trả đúng các byte vừa băm. Trả nil mà không lỗi khi nội dung sai: tệp hỏng đã vào .trash và gói thành missing. Trả
// lỗi khi chưa kết luận được: đĩa lỗi, gói vừa bị dời đi, PostgreSQL không trả lời, hoặc ctx bị huỷ.
func (i *Importer) rulesFile(ctx context.Context, live livePackage) ([]byte, error) {
	header, err := i.files.Header(live.home())
	if err != nil {
		return nil, err
	}
	if id := header.ContentID(); !bytes.Equal(id[:], live.ManifestSHA256) {
		return nil, errors.New("package.manifest trong kho là của nội dung khác, chờ lượt soát kế tiếp")
	}
	// Không cần kiểm lại chữ ký số: manifest này trùng từng byte với bản đã kiểm lúc nhập.
	m, err := header.UnverifiedManifest()
	if err != nil {
		return nil, err
	}
	content, err := i.files.Read(ctx, live.home(), m.Files[0]) // Gói luật có đúng một tệp, manifest đã được kiểm điều đó.
	rejected, bad := errors.AsType[*packagecontract.RejectError](err)
	if !bad {
		return content, err
	}
	i.log.WarnContext(ctx, "tệp luật trong kho đã bị sửa, không giao cho Detection engine", "package_id", live.ID, "file", rejected.Detail, "err", err)
	return nil, i.dropDamaged(ctx, live.ID, rejected.Detail)
}

// dropDamaged dời tệp hỏng file của gói id khỏi kho và ghi gói thành missing, để người dùng nhập lại. Phải dời đi vì
// lượt soát chỉ nhìn cỡ và sẽ tính gói thành dùng được trở lại.
//
// Gói đã đổi tình trạng từ lúc băm thì không làm gì. Trả *store.Error hoặc lỗi của PostgreSQL.
func (i *Importer) dropDamaged(ctx context.Context, id uuid.UUID, file string) error {
	trash := store.Trash(uuid.New()) // Chỗ cất tệp hỏng, xoá hẳn sau commit.
	err := i.inStoreLock(ctx, func(tx *sql.Tx) error {
		live, err := lockLive(ctx, tx, id)
		if err != nil || live == nil || live.State != stateAvailable {
			return err
		}
		if err := i.moveDamaged(live.home(), file, trash); err != nil {
			return err
		}
		return i.markMissing(ctx, tx, *live, uuid.New(), file, i.now())
	})
	if err != nil {
		return err
	}
	i.discard(ctx, trash)
	return nil
}
