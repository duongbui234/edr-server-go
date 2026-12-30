package alertcontract

import (
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/twmb/franz-go/pkg/kgo"
)

// Loại cảnh báo hệ thống, trùng giá trị cột kind trong outbox của Agent
// Management (các loại agent.*; riêng hai loại về lớp bảo vệ nằm ở bảng agent_protection_alert), Identity & Access (khoá tài
// khoản) và Integration Service (các loại integration.*).
const (
	KindCloneSuspected = "agent.clone_suspected" // Hai máy cùng dùng danh tính của một Agent.
	KindAgentReplaced  = "agent.replaced"        // Bản cài mới thay bản cài cũ của cùng Máy.
	KindAgentEnrolled  = "agent.enrolled"        // Agent mới đăng ký.
	// Bốn loại của vòng đời Agent (LLD 9.7 mục 5.4).
	KindAgentUnenrolled             = "agent.unenrolled"               // Administrator huỷ đăng ký.
	KindAgentUninstalled            = "agent.uninstalled"              // Agent gỡ bằng mã server đã cấp, còn hạn.
	KindAgentUninstalledWithoutCode = "agent.uninstalled_without_code" // Gỡ bằng mã hết hạn, đã bị huỷ, hoặc server không biết.
	KindAgentUninstalledUnverified  = "agent.uninstalled_unverified"   // Không đối chiếu được mã vì database vừa khôi phục.
	// KindAgentProtectionOff: lớp bảo vệ của một Máy bị tắt hoặc lỗi quá 15 phút (LLD 9.4 mục 22.2).
	KindAgentProtectionOff = "agent.protection_off"
	// KindAgentProtectionOffMany: quá 20 Máy cùng mất lớp bảo vệ trong một giờ (LLD 9.4 mục 22.1). Một bản tin mang nhiều Máy.
	KindAgentProtectionOffMany = "agent.protection_off_many"
	KindAccountLocked          = "account_temporarily_locked" // Tài khoản quản trị nhập sai mật khẩu quá số lần.
	// Hai loại về kết nối SIEM của Integration Service (06.22 mục 8).
	KindSIEMUnreachable = "integration.siem_unreachable" // Không gửi được đều đặn quá 15 phút.
	KindSIEMBacklog     = "integration.siem_backlog"     // Bản tin chờ sắp bị topic xoá, hoặc đã bị xoá.
	// Hai loại về đường từ Alert Management sang Integration Service cho email (06.19 mục 21.3).
	KindIntegrationUnreachable = "integration.service_unreachable" // Đường gọi hỏng liền 15 phút.
	KindEmailRejected          = "integration.email_rejected"      // Có cảnh báo bị Integration Service từ chối hẳn.
	// Kết nối tới máy chủ email của Integration Service (06.22 mục 24).
	KindSMTPUnreachable = "integration.smtp_unreachable" // Gửi email hỏng quá 15 phút.
	// Đường từ Alert Management sang Agent Management để chép cây nhóm của quy tắc email (06.19 mục 21.3).
	KindGroupSyncFailed = "integration.group_sync_failed" // Đồng bộ hỏng liền 15 phút khi có quy tắc theo nhóm.
	// Một nguồn IoC của Integration Service (06.22 mục 40); connection là "ioc:<tên nguồn>".
	KindIocPullHeld = "integration.ioc_pull_held" // Lần kéo làm mất quá nhiều IoC, đang chờ Administrator.
	// KindIocSourceFailing: nguồn đang bật mà quá một ngày không kéo được, hay đã kéo được nhưng không cho IoC nào
	// (ticket 26 của Phase 5).
	KindIocSourceFailing = "integration.ioc_source_failing"
	// KindUpgradeHalted: Agent Management ngừng một phiên bản Agent vì nhiều Máy nâng cấp lỗi (06.21 mục 9.2). Không gắn Máy.
	KindUpgradeHalted = "agent.upgrade_halted"
	// Hai loại của việc phát hành bộ nhận diện (06.20 mục 30). Không gắn Máy.
	KindContentTrialHeld     = "content.trial_held"     // Bản đang thử bị giữ lại.
	KindContentImportOverdue = "content.import_overdue" // Quá 7 ngày chưa nhập bộ nhận diện mới.
)

// HealthRuleID là ID cố định của luật "Tình trạng phát hiện" (06.16 mục 8.3). Detection
// engine phát cảnh báo dưới ID này; Alert Management dựa vào nó để cho mọi tài khoản xem
// cảnh báo tình trạng (06.19 mục 6.1). Không được đổi: đổi thì cảnh báo đang gộp tách làm
// hai.
const HealthRuleID = "d6582ac4-34d3-48de-a001-b429bc0fdf1b"

// Rule_id cố định của các cảnh báo kết nối (06.19 mục 3.2 và 21.3, 06.22 mục 24). Không được đổi,
// cùng lý do với HealthRuleID.
const (
	siemUnreachableRuleID        = "7ecaae7f-df4a-43cb-a468-6777ddcd695b"
	siemBacklogRuleID            = "14ec2e9c-49ea-4e95-aea7-e3125c4e6a0a"
	integrationUnreachableRuleID = "29d83cfd-45b4-44b7-8714-05eff8381c5f"
	emailRejectedRuleID          = "63e32ed8-9702-4f03-b5d9-6b4b02fb84e4"
	smtpUnreachableRuleID        = "96b9bfe6-3519-4daf-b932-67735ae9d157"
	groupSyncFailedRuleID        = "e93559b6-d345-4e92-86d8-295be8501cc7"
	iocPullHeldRuleID            = "e9dfecf3-5680-4874-b00d-5572d16deb33"
	iocSourceFailingRuleID       = "7cb91f4e-b4ed-48e9-be10-e9efb18cb49a"
	upgradeHaltedRuleID          = "84a55279-5354-48c9-9d85-0069e43a70a1"
	contentTrialHeldRuleID       = "3c0f4b7e-8d6a-4f0b-9a51-2e7d5c1b9f43"
	contentImportOverdueRuleID   = "b91a6d25-47fe-4c3a-8f02-6d1e0a94c7b8"
)

// GlobalRuleIDs trả rule_id của những cảnh báo hệ thống không mang dữ liệu của Máy nào: tình
// trạng phát hiện, các loại về kết nối, và phiên bản Agent bị ngừng. Alert Management cho mọi tài khoản xem chúng,
// kể cả tài khoản giới hạn nhóm (06.19 mục 6.1). Mỗi lời gọi trả một slice mới.
func GlobalRuleIDs() []string {
	return []string{HealthRuleID, siemUnreachableRuleID, siemBacklogRuleID, integrationUnreachableRuleID,
		emailRejectedRuleID, smtpUnreachableRuleID, groupSyncFailedRuleID, iocPullHeldRuleID, iocSourceFailingRuleID,
		upgradeHaltedRuleID, contentTrialHeldRuleID, contentImportOverdueRuleID}
}

// ProtectionOffAction là phần "việc cần làm" trong mô tả của KindAgentProtectionOff (LLD 9.4 mục 22.2). Bên gửi nối thêm
// vào sau nó khi cần một câu riêng, rồi đặt cả đoạn vào SystemAlert.Action.
const ProtectionOffAction = "Mở trang Máy để xem lúc này ra sao. Có cảnh báo Can thiệp Agent của cùng Máy thì xem nó trước."

// protectionManyAction là phần "việc cần làm" trong mô tả của KindAgentProtectionOffMany (LLD 9.4 mục 22.2).
const protectionManyAction = "Nhiều Máy cùng lúc thường là do một bản cập nhật hoặc một thiết đặt chung. " +
	"Xem lý do ở vài Máy trong danh sách."

// systemRule là phần cố định của một loại cảnh báo hệ thống. Loại này không
// có dòng trong bảng luật của Detection engine, nhưng SOC vẫn lọc và mở nó như
// mọi luật khác, nên cũng cần ID, tên và mức độ.
type systemRule struct {
	id          uuid.UUID // ID cố định, là một phần của AlertID. Không được đổi: đổi thì cảnh báo đang gộp tách làm hai.
	title       string    // Tên hiện cho SOC.
	description string    // Giải thích việc gì đã xảy ra và cần xem gì.
	severity    int       // Mức độ OCSF.
	riskScore   int       // Điểm 0–100.
}

// systemRules theo bảng ở 06.19 mục 3.2. Tên, mức độ và điểm đã chốt (người
// dùng, 22/12/2026).
var systemRules = map[string]systemRule{
	KindCloneSuspected: {
		id:    uuid.MustParse("84fa1f64-31bf-42c3-94d2-557ab90bafa7"),
		title: "Nghi Agent bị nhân bản",
		description: "Một kết nối dùng chứng chỉ hợp lệ của Agent này nhưng mã cài đặt hoặc GUID của Máy khác với hồ sơ. " +
			"Có thể ổ đĩa của Máy đã được sao chép sang máy khác, hoặc chứng chỉ đã bị lấy cắp. Server đã từ chối kết nối đó.",
		severity: SeverityHigh, riskScore: 70,
	},
	KindAccountLocked: {
		id:    uuid.MustParse("95cc45e3-2ee4-4615-ab55-058b2a4f2654"),
		title: "Tài khoản quản trị bị khoá tạm",
		description: "Tài khoản nhập sai mật khẩu nhiều lần liên tiếp nên bị khoá tạm. " +
			"Hỏi chủ tài khoản. Nếu không phải họ nhập thì có người đang dò mật khẩu.",
		severity: SeverityMedium, riskScore: 40,
	},
	KindAgentReplaced: {
		id:    uuid.MustParse("0b161e30-34c1-404a-a85c-c566dba969d9"),
		title: "Agent bị thay bằng bản cài mới",
		description: "Quản trị viên đã duyệt cho một bản cài mới thay bản cài cũ của Máy này. " +
			"Chứng chỉ của bản cài cũ đã bị thu hồi.",
		severity: SeverityLow, riskScore: 20,
	},
	KindAgentEnrolled: {
		id:    uuid.MustParse("cc71fce9-c65c-4873-baef-3e39b5d8a31b"),
		title: "Agent mới đăng ký",
		description: "Có Agent mới đăng ký bằng token của nhóm. " +
			"Kiểm lại danh sách Máy nếu hôm nay không có đợt cài đặt nào.",
		severity: SeverityLow, riskScore: 10,
	},
	// Tên, mức độ và cách gộp của bốn loại dưới đã chốt (người dùng, 26/12/2026, LLD 9.7).
	KindAgentUnenrolled: {
		id:    uuid.MustParse("cb87146e-4eac-433e-9298-47c1fd406b5c"),
		title: "Agent đã bị huỷ đăng ký",
		description: "Quản trị viên đã huỷ đăng ký Agent của các Máy này. Server không nhận dữ liệu của chúng nữa. " +
			"Trang Máy ghi ai đã huỷ và lý do.",
		severity: SeverityLow, riskScore: 10,
	},
	KindAgentUninstalled: {
		id:    uuid.MustParse("193b13e7-a502-4d54-b0a3-f6f211a94d79"),
		title: "Agent đã gỡ bằng mã",
		description: "Agent của các Máy này báo đã gỡ bằng mã do server cấp, còn hạn. " +
			"Trang Máy ghi ai đã lấy mã và lý do.",
		severity: SeverityLow, riskScore: 10,
	},
	KindAgentUninstalledWithoutCode: {
		id:    uuid.MustParse("886f83e7-1a1f-4f3f-a7a2-e58f0d52c3fd"),
		title: "Agent bị gỡ mà không có mã còn hạn",
		description: "Agent báo đã gỡ bằng một mã đã hết hạn, đã bị huỷ, hoặc server chưa từng cấp. " +
			"Có thể ai đó dùng lại mã cũ sau khi lùi đồng hồ, hoặc đồng hồ của Máy chạy sai. " +
			"Trang Máy ghi là trường hợp nào. Hỏi người đang giữ Máy.",
		severity: SeverityHigh, riskScore: 70,
	},
	KindAgentUninstalledUnverified: {
		id:    uuid.MustParse("67637743-5f72-4202-b3a7-e5ac748a3f29"),
		title: "Agent đã gỡ, chưa đối chiếu được mã",
		description: "Agent báo đã gỡ, nhưng server không có hồ sơ của mã đã dùng. Database vừa được khôi phục nên hồ sơ có thể đã mất. " +
			"Tìm lần cấp mã của Máy này trong trang Kiểm toán.",
		severity: SeverityMedium, riskScore: 40,
	},
	// Tên, mức độ và điểm theo 06.22 mục 8 (spec Phase 5, bảng "Cảnh báo hệ thống"). Mô tả
	// không nêu địa chỉ SIEM: cảnh báo này ai cũng xem được, người cần xem mở trang Tích hợp.
	KindSIEMUnreachable: {
		id:    uuid.MustParse(siemUnreachableRuleID),
		title: "Không gửi được cảnh báo tới SIEM",
		description: "Quá 15 phút EDR không gửi được cảnh báo tới SIEM một cách đều đặn: không nối được, kết nối đứt liên tục, " +
			"máy chủ không đóng kết nối để xác nhận, hoặc luồng gửi bị kẹt. SIEM có thể đang thiếu cảnh báo; " +
			"bản tin chờ chỉ được giữ 7 ngày. Mở trang Tích hợp để xem lỗi.",
		severity: SeverityMedium, riskScore: 50,
	},
	KindSIEMBacklog: {
		id:    uuid.MustParse(siemBacklogRuleID),
		title: "Bản tin chờ gửi SIEM sắp mất hoặc đã mất",
		description: "Bản tin chờ gửi SIEM đã cũ quá 5 ngày nên sắp bị xoá khỏi hàng đợi (hạn 7 ngày), hoặc đã bị xoá " +
			"trước khi gửi được. Sửa kết nối SIEM ngay; mở trang Tích hợp để xem phần còn chờ và phần đã mất.",
		severity: SeverityHigh, riskScore: 70,
	},
	// Tên, mức độ và điểm theo bảng ở 06.19 mục 21.3. Mô tả không nêu người nhận hay địa chỉ:
	// cảnh báo này ai cũng xem được.
	KindIntegrationUnreachable: {
		id:    uuid.MustParse(integrationUnreachableRuleID),
		title: "Không liên lạc được Integration Service",
		description: "Quá 15 phút cảnh báo cần gửi email không chuyển được sang dịch vụ gửi, nên chưa có thư nào đi. " +
			"Cảnh báo vẫn chờ và được chuyển khi đường thông lại; quá 7 ngày thì bị bỏ. " +
			"Kiểm Integration Service và kết nối nội bộ.",
		severity: SeverityMedium, riskScore: 50,
	},
	KindGroupSyncFailed: {
		id:    uuid.MustParse(groupSyncFailedRuleID),
		title: "Không đồng bộ được cây nhóm cho quy tắc email",
		description: "Quá 15 phút Alert Management không chép được cây nhóm từ Agent Management, trong khi có quy tắc email theo nhóm " +
			"đang bật. Các quy tắc đó đang xét trên bản chép cũ: Máy ở nhóm mới tạo hoặc vừa dời có thể không được báo đúng " +
			"người. Kiểm Agent Management và kết nối nội bộ.",
		severity: SeverityMedium, riskScore: 50,
	},
	KindEmailRejected: {
		id:    uuid.MustParse(emailRejectedRuleID),
		title: "Có cảnh báo không chuyển đi gửi email được",
		description: "Dịch vụ gửi từ chối hẳn ít nhất một cảnh báo khớp quy tắc email: cảnh báo đó sẽ không có thư. " +
			"Trang Quy tắc email hiện số lượng; log của Alert Management ghi mã của từng cảnh báo bị từ chối.",
		severity: SeverityMedium, riskScore: 50,
	},
	// Theo bảng ở 06.22 mục 24. Mô tả không nêu địa chỉ máy chủ thư, cùng lý do với SIEM.
	KindSMTPUnreachable: {
		id:    uuid.MustParse(smtpUnreachableRuleID),
		title: "Không gửi được email",
		description: "Quá 15 phút EDR không gửi được email: không nối hay đăng nhập được vào máy chủ thư, máy chủ từ chối, " +
			"hoặc luồng gửi bị kẹt. Người trực có thể không nhận được email cảnh báo; thư chờ quá 24 giờ bị bỏ. " +
			"Mở trang Tích hợp để xem lỗi.",
		severity: SeverityMedium, riskScore: 50,
	},
	// Theo bảng ở 06.22 mục 40. Mô tả không nêu URL của nguồn, cùng lý do với SIEM.
	KindIocPullHeld: {
		id:    uuid.MustParse(iocPullHeldRuleID),
		title: "Nguồn IoC có bản kéo chờ xác nhận",
		description: "Lần kéo gần nhất của một nguồn IoC làm mất quá nửa danh sách, hoặc trả về rỗng. " +
			"Danh sách cũ vẫn được đối chiếu; phần mới của nguồn vẫn vào. Administrator mở trang Tích hợp, " +
			"xem sẽ bỏ bao nhiêu IoC rồi áp hoặc bỏ bản kéo đó.",
		severity: SeverityMedium, riskScore: 50,
	},
	// Theo bảng ở 06.22 mục 40. Một loại cho mọi kiểu hỏng nên mô tả nêu đủ các kiểu; không nêu URL của nguồn.
	KindIocSourceFailing: {
		id:    uuid.MustParse(iocSourceFailingRuleID),
		title: "Nguồn IoC đang hỏng",
		description: "Một nguồn IoC đang bật đã quá một ngày không kéo được trọn vẹn, hoặc kéo được nhưng danh sách của nó " +
			"không có IoC nào. IoC đã nhận vẫn được đối chiếu tới hạn rồi tự hết, nên phát hiện từ nguồn này đang thiếu dần. " +
			"Administrator mở trang Tích hợp để xem lỗi.",
		severity: SeverityMedium, riskScore: 50,
	},
	// Tên, mô tả, mức độ và điểm theo 06.21 mục 9.2. Mô tả không nêu Máy nào: cảnh báo này ai cũng xem được, người cần biết
	// Máy nào lỗi mở trang Gói cập nhật, nơi tên Máy theo phạm vi của người xem.
	KindUpgradeHalted: {
		id:    uuid.MustParse(upgradeHaltedRuleID),
		title: "Phiên bản Agent bị ngừng vì nhiều Máy lỗi",
		description: "Từ 5 Máy và hơn 20% số Máy đã thử bị lỗi trong 24 giờ, nên server không đưa phiên bản này xuống nữa. " +
			"Các Máy lỗi vẫn chạy bản cũ, trừ Máy không nối lại. " +
			"Mở trang Gói cập nhật để xem lý do của từng Máy rồi mới cho chạy tiếp.",
		severity: SeverityHigh, riskScore: 70,
	},
	// Theo bảng ở 06.20 mục 30. Mô tả không nêu Máy hay nhóm nào: cảnh báo này ai cũng xem được.
	KindContentTrialHeld: {
		id:    uuid.MustParse(contentTrialHeldRuleID),
		title: "Bộ nhận diện đang thử bị giữ lại",
		description: "Server không cho bộ nhận diện đang thử ra mọi Máy. Mở trang Gói cập nhật để xem lý do, " +
			"rồi Cho đi tiếp, Bỏ bản này, hoặc Phát hành ngay.",
		severity: SeverityMedium, riskScore: 50,
	},
	KindContentImportOverdue: {
		id:    uuid.MustParse(contentImportOverdueRuleID),
		title: "Quá 7 ngày chưa nhập bộ nhận diện mới",
		description: "Đã quá 7 ngày chưa có bộ nhận diện nào cao hơn bản mới nhất còn dùng được. " +
			"Máy đang được bảo vệ bằng bản cũ. Nhập bản mới ở trang Gói cập nhật.",
		severity: SeverityMedium, riskScore: 50,
	},
	// Tên, mức độ và điểm theo bảng ở LLD 9.4 mục 22.2 (Phase 6). Mô tả ở đây là phần việc cần làm; câu dữ kiện của từng lần
	// nằm ở SystemAlert.Facts và đứng trước nó.
	KindAgentProtectionOff: {
		id:          uuid.MustParse("af8c476e-8598-4cbe-820f-bc9f1a07c1ac"),
		title:       "Lớp bảo vệ bị tắt hoặc lỗi quá 15 phút",
		description: ProtectionOffAction,
		severity:    SeverityHigh, riskScore: 70,
	},
	KindAgentProtectionOffMany: {
		id:          uuid.MustParse("7ae2fa33-5eb5-4051-8d24-17dbb0463a67"),
		title:       "Nhiều Máy cùng mất lớp bảo vệ",
		description: protectionManyAction,
		severity:    SeverityHigh, riskScore: 70,
	},
}

// SystemAlert là các dữ kiện mà Agent Management, Identity & Access, Integration Service hoặc
// Alert Management biết lúc ra quyết định. Bên gọi chỉ điền dữ kiện; tên, mức độ và cách gộp do
// Message lấy từ systemRules.
type SystemAlert struct {
	Kind         string    // Một trong các hằng Kind….
	OccurrenceID uuid.UUID // ID của dòng outbox. Gửi lại giữ nguyên.
	OccurredAt   time.Time // Giờ ra quyết định, lấy từ PostgreSQL của bên gửi.

	MachineID uuid.UUID // Máy liên quan. Bắt buộc với các loại về Agent.
	Agent     Agent     // Bản cài liên quan. Bắt buộc với các loại về Agent. Message tự điền LastSeen.

	UserID   uuid.UUID // Tài khoản bị khoá. Bắt buộc với KindAccountLocked.
	Username string    // Tên đăng nhập, để SOC không phải tra UUID. Bản tin của Identity & Access bản cũ không có.

	// Connection là tên kết nối hỏng ("siem", "integration-service", "smtp", "agent-management", "ioc:<tên nguồn>"). Bắt
	// buộc với các loại integration.*: mỗi kết nối là một thực thể, nên hai kết nối hỏng thành hai cảnh báo.
	Connection string

	// AgentVersion là phiên bản Agent bị ngừng, ba số. Bắt buộc với KindUpgradeHalted. Thực thể của cảnh báo ghép nó với
	// OccurredAt (lúc ngừng), để lần ngừng thứ hai trong cùng ngày không nhập vào cảnh báo SOC đã đóng.
	AgentVersion string

	// ContentVersion là phiên bản bộ nhận diện: bản bị giữ, hoặc bản mới nhất trong kho. Bắt buộc với hai loại content.*. Thực
	// thể của cảnh báo ghép nó với OccurredAt, nên hai lần giữ cùng một bản trong một ngày là hai cảnh báo.
	ContentVersion string
	// Facts là câu dữ kiện của lần này, đứng đầu mô tả; phần việc cần làm của loại cảnh báo đi sau. Rỗng thì mô tả chỉ có
	// phần cố định. Alert Management giữ mô tả của bản tin đầu tiên trong một cảnh báo. Không bao giờ chép lời Agent tự viết
	// vào đây: mô tả đi tiếp ra email và SIEM.
	Facts string
	// Action thay phần việc cần làm của luật khi lần này cần câu khác; rỗng là dùng câu của luật.
	Action string

	// Ba trường dưới chỉ dùng cho KindAgentProtectionOffMany, loại duy nhất mang nhiều Máy (LLD 9.4 mục 22.2).

	// Agents là mọi bản cài của bản tin, mỗi bản cài kèm nhóm, tên Máy và giờ đủ 15 phút của nó; tối đa MaxAgents. Danh sách
	// này quyết định ai được xem cảnh báo, nên thiếu một bản cài là một nhóm không thấy Máy của mình.
	Agents []Agent
	// BurstID là đợt mà các Máy này thuộc về, và là thực thể gộp: mọi bản tin của một đợt vào cùng một cảnh báo.
	BurstID uuid.UUID
	// GroupAt là giờ dùng để tính cửa sổ gộp, lấy bằng giờ mở đợt; để trống thì dùng OccurredAt. Không có nó thì một đợt mở
	// lúc 23:40 tách làm hai cảnh báo khi sang ngày mới.
	GroupAt time.Time
}

// Message dựng bản tin cho một cảnh báo hệ thống, dùng cho cả bên gửi mới lẫn
// việc đọc khuôn Phase 1. Hai đường ra cùng AlertID, trừ KindAgentEnrolled:
// khuôn cũ không ghi nhóm nên phải gộp theo Máy thay vì theo nhóm.
//
// Trả lỗi khi Kind lạ hoặc thiếu ID bắt buộc của loại đó.
func (a SystemAlert) Message() (Message, error) {
	rule, ok := systemRules[a.Kind]
	if !ok {
		return Message{}, errors.New("loại cảnh báo hệ thống lạ") // Không chép Kind vào lỗi: nó có thể tới từ một bản ghi hỏng.
	}
	description := rule.description
	if a.Action != "" {
		description = a.Action
	}
	if a.Facts != "" {
		description = a.Facts + " " + description
	}
	m := Message{
		OccurrenceID: a.OccurrenceID,
		Source:       SourceSystem,
		RuleID:       rule.id,
		RuleVersion:  1, // Nội dung các luật này nằm trong mã. Sửa tên hay mô tả thì tăng số này, nếu không cảnh báo đang gộp giữ lời cũ.
		Title:        rule.title,
		Description:  description,
		Severity:     rule.severity,
		RiskScore:    rule.riskScore,
		Count:        1, // Mỗi dòng outbox là một lần xảy ra.
		FirstSeen:    a.OccurredAt,
		LastSeen:     a.OccurredAt,
		CreatedAt:    a.OccurredAt, // Không lấy giờ hiện tại, để lần gửi lại giống hệt lần đầu.
	}

	var entity string // Giá trị của trường gộp; một phần của AlertID.
	switch a.Kind {
	case KindSIEMUnreachable, KindSIEMBacklog, KindIntegrationUnreachable, KindEmailRejected, KindSMTPUnreachable, KindGroupSyncFailed,
		KindIocPullHeld, KindIocSourceFailing:
		if a.Connection == "" {
			return Message{}, fmt.Errorf("cảnh báo %s thiếu connection", a.Kind)
		}
		m.EntityFields, entity = []string{"edr.integration"}, a.Connection // Không có Máy nào liên quan.
	case KindUpgradeHalted:
		if a.AgentVersion == "" {
			return Message{}, fmt.Errorf("cảnh báo %s thiếu agent_version", a.Kind)
		}
		// Giờ UTC tới phút là đủ để hai lần ngừng trong một ngày thành hai thực thể: giữa chúng phải có một lần Administrator
		// bấm cho chạy tiếp và ít nhất năm Máy lỗi mới.
		m.EntityFields, entity = []string{"edr.agent_version"}, a.AgentVersion+" (ngừng "+a.OccurredAt.UTC().Format("2006-01-02 15:04 UTC")+")"
	case KindContentTrialHeld, KindContentImportOverdue:
		if a.ContentVersion == "" {
			return Message{}, fmt.Errorf("cảnh báo %s thiếu content_version", a.Kind)
		}
		// Tới giây: giữa hai lần giữ một bản phải có người bấm Cho đi tiếp rồi một lượt quét, có thể trong cùng một phút.
		m.EntityFields, entity = []string{"edr.content_release"}, a.ContentVersion+" ("+a.OccurredAt.UTC().Format("2006-01-02 15:04:05 UTC")+")"
	case KindAccountLocked:
		if a.UserID == uuid.Nil {
			return Message{}, errors.New("cảnh báo khoá tài khoản thiếu user_id")
		}
		m.EntityFields, entity = []string{"user.uid"}, a.UserID.String()
		if a.Username != "" {
			m.Observables = []Observable{{Name: "user.name", Type: ObservableUser, Value: a.Username}}
		}
	case KindAgentProtectionOffMany:
		if a.BurstID == uuid.Nil || len(a.Agents) == 0 {
			return Message{}, fmt.Errorf("cảnh báo %s thiếu burst_id hoặc danh sách Máy", a.Kind)
		}
		m.Agents = a.Agents // Encode kiểm số lượng và gộp bản cài trùng.
		m.EntityFields, entity = []string{"edr.protection_burst"}, a.BurstID.String()
	default:
		if a.MachineID == uuid.Nil || a.Agent.ID == uuid.Nil {
			return Message{}, fmt.Errorf("cảnh báo %s thiếu machine_id hoặc agent_id", a.Kind)
		}
		agent := a.Agent
		agent.LastSeen = a.OccurredAt
		m.Agents = []Agent{agent}
		switch {
		case a.Kind == KindCloneSuspected:
			m.EntityFields, entity = []string{"edr.agent_id"}, a.Agent.ID.String()
		case groupedByAgentGroup(a.Kind) && a.Agent.GroupID != uuid.Nil:
			// Cài mới hoặc thanh lý hàng trăm Máy trong một ngày chỉ nên thành
			// một dòng, nếu không các dòng này che mất cảnh báo thật.
			m.EntityFields, entity = []string{"edr.group_id"}, a.Agent.GroupID.String()
		default:
			// Mỗi Máy một dòng: KindAgentReplaced và hai loại gỡ cần xem lại. Cũng
			// là KindAgentEnrolled khuôn cũ, vốn không ghi nhóm.
			m.EntityFields, entity = []string{"edr.machine_id"}, a.MachineID.String()
		}
	}
	m.EntityValue = entity
	grouped := a.OccurredAt // Giờ quyết định cửa sổ gộp.
	if !a.GroupAt.IsZero() {
		grouped = a.GroupAt
	}
	m.AlertID = NewAlertID(rule.id, WindowStart(grouped, DefaultGroupStart, DefaultGroupLength), m.EntityValue)
	return m, nil
}

// groupedByAgentGroup báo loại cảnh báo mức Thấp về Agent, gộp theo nhóm mỗi ngày thay vì theo Máy.
func groupedByAgentGroup(kind string) bool {
	return kind == KindAgentEnrolled || kind == KindAgentUnenrolled || kind == KindAgentUninstalled
}

// Record dựng bản ghi Kafka khuôn hiện tại cho cảnh báo hệ thống, để Agent Management,
// Identity & Access và Integration Service gửi từ outbox của mình. Cùng một SystemAlert
// luôn cho cùng key và value, nên gửi lại không sinh cảnh báo mới.
//
// Lỗi luôn là *UnsendableError: Kind lạ, thiếu ID bắt buộc của loại đó (xem
// Message), hoặc không mã hoá được. Bên gửi điền từ các cột NOT NULL nên lỗi
// chỉ xảy ra khi bản mã ghi dòng outbox mới hơn bản đang gửi.
func (a SystemAlert) Record() (*kgo.Record, error) {
	m, err := a.Message()
	if err != nil {
		return nil, &UnsendableError{OccurrenceID: a.OccurrenceID, Err: err}
	}
	value, err := Encode(m)
	if err != nil {
		return nil, &UnsendableError{OccurrenceID: a.OccurrenceID, Err: err}
	}
	return NewRecord(m.AlertID, value), nil
}

// UnsendableError là lỗi vĩnh viễn của một dòng outbox không dựng được thành bản
// tin: đọc lại bao nhiêu lần cũng vậy. Vòng gửi phải bỏ qua dòng đó, nếu không
// dòng cũ nhất chặn mọi cảnh báo sau nó (CODING_STANDARDS.md, "Thử lại và
// consumer").
type UnsendableError struct {
	OccurrenceID uuid.UUID // Khoá của dòng outbox, để bên gửi loại đúng dòng và người vận hành tìm được nó.
	Err          error     // Vì sao không dựng được, để ghi log.
}

// Error trả mô tả lỗi kèm ID của dòng.
func (e *UnsendableError) Error() string {
	return fmt.Sprintf("dựng bản tin cảnh báo %s: %v", e.OccurrenceID, e.Err)
}

// Unwrap trả lỗi gốc, để errors.Is và errors.As đi tiếp được.
func (e *UnsendableError) Unwrap() error { return e.Err }
