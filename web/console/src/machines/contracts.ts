import { z } from "zod";
import { ApiError, apiErrorMessage } from "../api";
import { policyStateLabels, type GroupRef, type PolicyState } from "../groups/contracts";
import { listLabels } from "../groups/list-policy";

export const connectionLabels = {
  awaiting_first_session: "Chờ phiên đầu tiên",
  online: "Online",
  offline: "Offline",
} as const;

export const lifecycleLabels = {
  active: "Đang hoạt động",
  lost: "Mất liên lạc lâu",
  replaced: "Đã thay thế",
  unenrolled: "Đã huỷ đăng ký",
  uninstalled: "Đã gỡ",
} as const;

export const identityLabels = {
  verified: "Đã xác minh định danh Máy",
  legacy_missing_guid: "Thiếu thông tin định danh Máy",
  legacy_duplicate_guid: "Cần xác minh định danh Máy",
} as const;

// Hợp đồng đọc của 06.11 mục 4. Kết nối và vòng đời do Agent Management tính.
const time = z.iso.datetime({ offset: true });
const identity = z.enum(["verified", "legacy_missing_guid", "legacy_duplicate_guid"]);
const connection = z.enum(["awaiting_first_session", "online", "offline"]);
const lifecycle = z.enum(["active", "lost", "replaced", "unenrolled", "uninstalled"]);
// Khoảng thiếu công khai của 06.11. Chuỗi thập phân giữ chính xác số bản ghi int64.
const receiveGap = z.object({
  kind: z.literal([1, 2, 3]), // ReceiveGapKind của 06.1; nhãn ở receiveGapLabels.
  stream: z.literal([1, 2, 3, 4, 5]), // Stream của 06.1: luồng bị mất.
  recorded_at: time, // Lúc Agent Management ghi khoảng.
  // Lý do Agent khai báo (GapReason của 06.1), chỉ có ở kind 1; 1 là hàng đợi đầy.
  agent_reason: z.number().int().nullable(),
  // Số bản ghi mất đã biết, dạng chuỗi thập phân; null khi chưa biết (kind 2).
  record_count: z.string().regex(/^[1-9][0-9]*$/).nullable(),
});
// Phản hồi tuyến last-ingest (06.23 mục 3): giờ ghi kho gần nhất của một bản
// cài; null khi kho chưa có dòng nào còn hạn của bản cài đó.
export const lastIngestSchema = z.object({ last_ingest_at: time.nullable() });
const certificate = z.object({
  serial_hex: z.string(),
  not_before: time,
  not_after: time,
  revoked_at: time.nullable(),
});
// Trạng thái nâng cấp Agent (06.21 mục 5.2), theo thứ tự hiện ở ô lọc. Tên trùng contract.UpgradeStates của Agent Management.
export const upgradeStateLabels = {
  on_target: "Đã lên",
  waiting: "Đang chờ",
  downloading: "Đang tải",
  restarting: "Chờ khởi động lại",
  failed: "Lỗi",
  higher: "Cao hơn đích",
  unsupported: "Agent chưa hỗ trợ",
} as const;
export type UpgradeState = keyof typeof upgradeStateLabels;
const upgradeSchema = z.object({
  state: z.enum(Object.keys(upgradeStateLabels) as [UpgradeState, ...UpgradeState[]]),
  target: z.string(), // Phiên bản Agent đích của nhóm chứa Máy.
  reason: z.string().nullable(), // Mã lý do khi Lỗi; câu ở upgradeFailureText.
  detail: z.string().nullable(), // Lời của Agent. Chỉ hiện như chữ thường.
  blocked: z.string().nullable(), // Vì sao server chưa cho cài; câu ở upgradeBlockedText.
  changed_at: time.nullable(), // null là Agent chưa bắt đầu việc nào với đích này.
  retryable: z.boolean(), // Server sẽ nhận lần Thử lại; sai thì trang không có nút.
  downgrade_confirmed_at: time.nullable(), // Lần xác nhận hạ phiên bản mà Máy chưa nhận; chỉ có khi Cao hơn đích.
});
export type MachineUpgrade = z.infer<typeof upgradeSchema>;
// Tình trạng lớp bảo vệ: công cụ quét và phần chặn tệp độc (LLD 9.4 mục 21.3). state là lúc này; các trường còn lại nói về
// lần cuối Agent có báo (last_state), nên khác state khi server không còn tin lời đó.
const protectionSchema = z.object({
  state: z.enum(["on", "off", "error", "unknown"]),
  reason: z.string().nullable(), // Mã lý do của last_state; câu ở protectionReasonText.
  detail: z.string().nullable(), // Lời của Agent. Chỉ hiện như chữ thường.
  since: time.nullable(), // Lúc bắt đầu last_state.
  reported_at: time.nullable(), // Lần Agent báo gần nhất.
  last_state: z.enum(["on", "off", "error"]).nullable(), // null là Agent chưa từng báo.
});
export type MachineProtection = z.infer<typeof protectionSchema>;

// Bộ nhận diện của một Máy so với bản đang phát hành (06.20 mục 28), theo thứ tự hiện ở ô lọc. Tên trùng contract.ContentStates
// của Agent Management.
export const contentStateLabels = {
  current: "Đang dùng bản đang phát hành",
  ahead: "Cao hơn bản đang phát hành",
  behind: "Bản cũ",
  withdrawn: "Đang dùng bản đã bị rút",
  failed: "Không nạp được bản mới",
  unsupported: "Agent chưa hỗ trợ",
  unknown: "Chưa biết",
  none: "Chưa phát hành bộ nhận diện nào",
} as const;
export type ContentState = keyof typeof contentStateLabels;
const contentSchema = z.object({
  version: z.string().nullable(), // Bản đang chạy theo lần Máy báo gần nhất; null khi chưa có hoặc chưa biết.
  state: z.enum(Object.keys(contentStateLabels) as [ContentState, ...ContentState[]]),
  expected: z.string().nullable(), // Bản đem ra so; null khi chưa phát hành bản nào.
  failure: z.string().nullable(), // Mã lý do không nạp được; câu ở contentFailureText.
  detail: z.string().nullable(), // Lời của Agent. Chỉ hiện như chữ thường.
  overdue: z.boolean(), // Quá hạn lên bản để so; dành cho trang tổng quan.
  in_trial: z.boolean(), // Máy đang được giao bản đang thử.
  reported_at: time.nullable(), // null là Máy chưa báo lần nào.
});
export type MachineContent = z.infer<typeof contentSchema>;
const policyState = z.enum(Object.keys(policyStateLabels) as [PolicyState, ...PolicyState[]]);
// Máy chỉ còn lịch sử (bộ lọc Đã kết thúc) thì agent_id, connection và policy_state là null; lifecycle là của bản cài mới nhất
// (LLD 9.7 mục 8.4).
const machineSchema = z.object({
  machine_id: z.uuid(),
  identity_status: identity,
  hostname: z.string(),
  group_id: z.uuid(),
  agent_id: z.uuid().nullable(),
  agent_version: z.string(),
  connection: connection.nullable(),
  lifecycle,
  last_seen_at: time.nullable(),
  policy_state: policyState.nullable(), // Trạng thái áp dụng policy (LLD 9.4 mục 4.3), của mục xấu nhất.
  policy_slow: z.boolean(), // Online quá 5 phút mà vẫn Đang chờ, do server tính bằng giờ của nó.
  upgrade: upgradeSchema.nullable().default(null), // null khi nhóm không có đích, Máy đã kết thúc hoặc server là bản cũ.
  protection: protectionSchema.nullable().default(null), // null khi Máy đã kết thúc hoặc server là bản cũ.
  content: contentSchema.nullable().default(null), // Bộ nhận diện; null khi Máy đã kết thúc hoặc server là bản cũ.
});

// Tình trạng một mục policy trên Agent hiện hành.
const policySectionSchema = z.object({
  section: z.string(), // Bốn mục ở LLD 9.4 mục 4.3; tên hiện ở policySectionLabels.
  state: policyState,
  slow: z.boolean(),
  failure: z.string().nullable(), // Mã lý do khi Lỗi; câu ở policyFailureText.
  detail: z.string().nullable(), // Lời của Agent. Chỉ hiện như chữ thường.
  reported_at: time.nullable(), // null là Agent chưa báo lần nào.
});
export type MachinePolicySection = z.infer<typeof policySectionSchema>;

// Phản hồi còn có groups, nhưng Console lấy tên nhóm từ cây nhóm.
export const machineListSchema = z.object({
  items: z.array(machineSchema),
  next_cursor: z.string().min(1).nullable(),
});

// Một lần huỷ đăng ký (LLD 9.7 mục 8.3). Lý do ở ba khuôn dưới do Administrator nhập, chỉ hiện như chữ thường.
const unenrollmentSchema = z.object({ unenrolled_at: time, unenrolled_by_name: z.string(), reason: z.string() });
// Mọi điều về việc gỡ một bản cài. Không có trường nào chứa mã gỡ.
const uninstallSchema = z.object({
  code_availability: z.enum(["available", "unsupported", "not_stored", "lost"]), // Lấy được mã không, và vì sao không.
  // Bí mật mới đang chờ Agent nhận; null khi không có.
  rotation: z.object({ requested_at: time, requested_by_name: z.string(), reason: z.string() }).nullable(),
  last_code: z.object({ // Lần cấp mã gần nhất.
    issued_at: time,
    expires_at: time,
    issued_by_name: z.string(),
    reason: z.string(),
    // superseded: Máy đã nhận bí mật mới. voided: đã bấm Cấp lại mà Máy chưa nhận. Server xét theo đúng thứ tự này, nên mã
    // voided có thể đã quá hạn.
    status: z.enum(["superseded", "voided", "expired", "usable"]),
    voided_at: time.nullable(), // Lần Cấp lại đã huỷ mã.
  }).nullable(),
  usable_codes: z.number().int().nonnegative(), // Số mã sẽ bị huỷ khi bấm Cấp lại.
  uninstalled_at: time.nullable(), // null là chưa có xác nhận; server không bao giờ tự suy ra là đã gỡ.
  verdict: z.enum(["valid", "expired", "voided", "unknown", "unverified"]).nullable(), // Kết luận về mã đã dùng (LLD 9.7 mục 5.3).
  secret_doubtful_since: time.nullable(), // Giờ khôi phục database mà Máy chưa nối lại từ đó.
  quarantined_files: z.number().int().nonnegative(), // Số tệp cách ly sẽ mất khi gỡ.
  quarantine_incomplete: z.boolean(), // Số trên có thể thiếu.
  used_code_expires_at: time.nullable(), // Giờ hết hạn của mã đã dùng để gỡ, không phải của mã cấp gần nhất.
  unverified_restored_at: time.nullable(), // Lần khôi phục database làm verdict thành unverified.
});
export type InstallationUninstall = z.infer<typeof uninstallSchema>;

export const machineDetailSchema = machineSchema.extend({
  lifecycle: lifecycle.nullable(), // null khi API Gateway hoặc Agent Management là bản cũ và Máy chỉ còn lịch sử.
  policy: z.array(policySectionSchema), // Rỗng khi không có Agent hiện hành.
  os_version: z.string(),
  // IP mà Gateway thấy ở đường nối gần nhất của bản cài hiện hành; null khi chưa biết.
  connection_ip: z.string().nullable(),
  session_opened_at: time.nullable(),
  certificate: certificate.nullable(),
  uninstall_secret_status: z.enum(["unsupported", "pending_confirmation", "stored", "needs_attention"]).nullable(),
  supports_scan: z.boolean(), // Agent hiện hành khai nhận lệnh quét ở phiên gần nhất; không xét chứng chỉ.
  // Lần quét gần nhất của Agent hiện hành; null khi chưa có báo cáo nào.
  last_scan: z.object({
    finished_at: time,
    num_files: z.number().int().nonnegative(),
    num_detections: z.number().int().nonnegative(),
    source: z.enum(["unknown", "command", "schedule"]), // Agent bản cũ không báo nguồn nên là unknown.
    command_id: z.uuid().nullable(),
  }).nullable(),
  installations: z.array(z.object({
    agent_id: z.uuid(),
    install_id: z.uuid(),
    group_id: z.uuid(),
    enrolled_at: time,
    agent_version: z.string(),
    lifecycle,
    replaced_by: z.uuid().nullable(),
    certificate: certificate.nullable(),
    last_seen_at: time.nullable().default(null),
    last_event_received_at: time.nullable().default(null),
    receive_gaps: z.array(receiveGap).default([]),
    unenrollment: unenrollmentSchema.nullable().default(null), // null khi chưa huỷ đăng ký.
    uninstall: uninstallSchema.nullable().default(null), // null khi server là bản cũ, chưa gửi phần này.
  })),
});

export type Machine = z.infer<typeof machineSchema>;
// Máy còn Agent hiện hành. Ba trường này cùng có hoặc cùng là null.
export type CurrentMachine = Machine & { [K in "agent_id" | "connection" | "policy_state"]: NonNullable<Machine[K]> };
export const hasCurrentAgent = (machine: Machine): machine is CurrentMachine => machine.agent_id !== null;
export type MachineDetail = z.infer<typeof machineDetailSchema>;
// Một bản cài trong lịch sử của Máy, kèm mốc nhận và các khoảng mất của nó.
export type MachineInstallation = MachineDetail["installations"][number];

const dateFormat = new Intl.DateTimeFormat("vi-VN", { dateStyle: "short", timeStyle: "medium" });

// Hiển thị giờ API theo múi giờ trình duyệt và giữ nhãn riêng cho mốc chưa có.
export function machineTime(value: string | null): string {
  return value ? dateFormat.format(new Date(value)) : "Chưa có";
}

const twoDigits = (value: number) => String(value).padStart(2, "0");

// Giờ viết gọn để đặt giữa câu, như "09:00 04/01", theo múi giờ của trình duyệt. Thêm năm khi khác năm của now: lần cấp mã và
// lần gỡ phải đọc được sau nhiều năm.
export function shortMoment(value: string, now: Date): string {
  const at = new Date(value);
  const year = at.getFullYear() === now.getFullYear() ? "" : `/${at.getFullYear()}`;
  return `${twoDigits(at.getHours())}:${twoDigits(at.getMinutes())} ${twoDigits(at.getDate())}/${twoDigits(at.getMonth() + 1)}${year}`;
}

// Tên Máy để hiển thị. hostname là tên Agent gửi trong Status (06.1 khối StatusV1); Agent Management
// lưu tên trống hoặc toàn khoảng trắng thành chuỗi rỗng. Trả "Chưa biết" cho trường hợp đó, để danh
// sách và tiêu đề ngăn chi tiết không hiện một dòng trống; còn lại trả nguyên tên.
export function machineHostname(hostname: string): string {
  return hostname.trim() || "Chưa biết";
}

// Nhãn ba loại khoảng thiếu (trường kind của receive_gaps), theo đúng cụm từ của spec câu chuyện 18.
// Trang Máy và trang Tình trạng thu thập dùng chung để cùng một loại không mang hai tên.
// 1: Agent khai báo đã bỏ bản ghi. 2: Agent tạo lại hàng đợi, không biết mất bao nhiêu.
// 3: mốc nhận phía server lùi, dữ liệu có thể vẫn còn trong kho nên cần đối soát.
export const receiveGapLabels: Readonly<Record<1 | 2 | 3, string>> = {
  1: "Dữ liệu đã bị bỏ",
  2: "Tạo lại hàng đợi, số mất chưa biết",
  3: "Cần đối soát vì dữ liệu có thể còn trong kho",
};

// Nguồn của lần quét gần nhất (LLD 9.3 mục 9).
export const scanSourceLabels = {
  unknown: "Agent không báo nguồn",
  command: "Lệnh từ Console",
  schedule: "Theo lịch",
} as const;

// Tên các mục policy.
export const policySectionLabels: Readonly<Record<string, string>> = {
  scan_schedule: "Lịch quét", ...listLabels, file_exceptions: "Ngoại lệ tệp", // Mục cuối thuộc riêng bản cài, không nằm trong policy của nhóm.
};

const policyFailures: Readonly<Record<string, string>> = {
  invalid_content: "Agent không hiểu nội dung policy",
  storage: "Agent không ghi được policy xuống đĩa",
  engine: "Bộ quét trên Máy từ chối policy",
  other: "Agent không nêu lý do rõ ràng",
};

// Lý do Agent không áp được một mục. Mã chưa biết (server mới hơn Console) hiện nguyên để không bị che mất.
export function policyFailureText(code: string): string {
  return policyFailures[code] ?? code;
}

const upgradeFailures: Readonly<Record<string, string>> = {
  package_invalid: "Gói không qua được kiểm tra trên Máy",
  storage: "Máy hết chỗ hoặc không ghi được đĩa",
  install_failed: "Không cài được bản mới; bản cũ vẫn chạy",
  start_failed: "Bản mới không chạy được, đã quay về bản cũ",
  silent: "Quá 30 phút mà không nối lại sau khi khởi động lại",
  other: "Máy không giữ được bản vừa cài, hoặc Agent báo một lỗi mà server chưa biết",
};

// Lý do Máy không lên được phiên bản đích (06.21 mục 15). Mã chưa biết hiện nguyên như policyFailureText.
export function upgradeFailureText(code: string): string {
  return upgradeFailures[code] ?? code;
}

const upgradeBlocks: Readonly<Record<string, string>> = {
  halted: "Phiên bản đang ngừng",
  package_missing: "Gói không còn trong kho",
  restore_locked: "Đang khoá sau khi khôi phục database",
};

// Vì sao Máy đang chờ hay đang tải mà server chưa cho cài (06.21 mục 5.2). Mã chưa biết hiện nguyên.
export function upgradeBlockedText(code: string): string {
  return upgradeBlocks[code] ?? code;
}

// Vì sao Thử lại không được (06.21 mục 12.4). Nút chỉ hiện khi bấm được, nên các mã này nghĩa là trang vừa cũ đi; trang tự đọc
// lại chi tiết Máy sau đó.
const retryRefusals: Readonly<Record<string, string>> = {
  UPGRADE_NOT_FAILED: "Máy không còn lỗi ở phiên bản này: có người vừa bấm Thử lại, hoặc phiên bản đích vừa đổi.",
  AGENT_VERSION_UNAVAILABLE: "Gói của phiên bản này không còn trong kho. Nhập lại gói hoặc chọn phiên bản khác cho nhóm.",
  NOT_FOUND: "Không tìm thấy bản cài này nữa, hoặc Máy đã sang nhóm ngoài phạm vi của bạn.",
};

// Đổi lỗi của lần Thử lại thành câu cho người dùng. Không biết server đã ghi hay chưa thì nói bấm lại vẫn an toàn.
export function upgradeRetryError(error: unknown): string {
  if (!(error instanceof ApiError) || error.status >= 500) return "Chưa biết đã ghi lần thử lại hay chưa. Bấm lại vẫn an toàn.";
  return retryRefusals[error.code] ?? apiErrorMessage(error);
}

// Nhóm đã đặt lịch đang có hiệu lực. Nhóm ngoài phạm vi thì không có tên để hiện (Đ13).
export function policySourceText(source: GroupRef | null): string {
  if (source === null) return "Chưa nhóm nào đặt";
  return source.outside_scope ? "Một nhóm phía trên ngoài phạm vi của bạn" : source.name ?? source.group_id ?? "Chưa biết";
}

// Máy sắp đổi trạng thái policy mà không cần ai làm gì thêm, nên trang nên hỏi lại dày. Máy đang tắt thì không.
export function awaitsPolicy({ connection, policy }: Pick<MachineDetail, "connection" | "policy">): boolean {
  return connection === "online" && policy.some(({ state }) => state === "pending");
}
