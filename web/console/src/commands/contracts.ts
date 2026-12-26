// Hợp đồng, nhãn và các quyết định thuần của lệnh gửi xuống Agent (LLD 9.3 mục 6.5 và 9; lệnh khôi phục ở LLD 9.4 mục 8.4
// và 10).
import { z } from "zod";
import { ApiError, apiErrorMessage } from "../api";
import { lowerFirst } from "../groups/ref-name";
import type { MachineDetail } from "../machines/contracts";

const time = z.iso.datetime({ offset: true });
// Số tệp và số phát hiện do Agent tự khai. Không dùng .int(): zod từ chối số nguyên quá lớn, và một Agent gửi
// số khổng lồ sẽ làm cả trang không đọc được.
const count = z.number().nonnegative();
// Kiểm cả mã lấy từ URL trước khi ghép vào đường dẫn API.
export const commandIDSchema = z.uuid();
const scanMode = z.enum(["quick", "full"]);
export type ScanMode = z.infer<typeof scanMode>;

// Nhãn mười trạng thái theo thứ tự vòng đời. Icon đi kèm nằm ở state.tsx.
export const stateLabels = {
  pending: "Chờ gửi",
  sent: "Đã gửi",
  received: "Đã nhận",
  running: "Đang chạy",
  succeeded: "Xong",
  failed: "Lỗi",
  interrupted: "Bị gián đoạn",
  expired: "Hết hạn",
  cancelled: "Đã huỷ",
  unknown: "Không rõ kết quả",
} as const;
export type CommandState = keyof typeof stateLabels;

// Một lệnh như API trả. Giá trị vắng là null.
export const commandSchema = z.object({
  command_id: commandIDSchema,
  batch_id: z.uuid(), // Đợt lệnh: các lệnh tạo trong một yêu cầu.
  kind: z.enum(["scan", "restore"]),
  scan_mode: scanMode.nullable(), // null với lệnh khôi phục.
  state: z.enum(Object.keys(stateLabels) as [CommandState, ...CommandState[]]),
  agent_id: z.uuid(), // Bản cài nhận lệnh.
  machine_id: z.uuid(),
  hostname: z.string().nullable(), // Tên Máy hiện tại; null khi chưa biết.
  group_id: z.uuid(), // Nhóm hiện tại của bản cài.
  created_by_name: z.string(), // Tên đăng nhập của người tạo.
  created_at: time,
  expires_at: time, // Quá giờ này thì server không gửi nữa.
  sent_at: time.nullable(), // Lần đầu gửi; null là chưa gửi lần nào.
  received_at: time.nullable(), // Tin đầu tiên của Agent về lệnh.
  started_at: time.nullable(), // Theo đồng hồ của Máy.
  finished_at: time.nullable(), // Theo đồng hồ của Máy.
  ended_at: time.nullable(), // null là lệnh chưa kết thúc.
  last_activity_at: time, // Tin cuối của Agent, hoặc lần gửi cuối khi chưa có tin.
  num_files: count.nullable(), // null là Agent không báo, khác với 0.
  num_detections: count.nullable(),
  reason: z.string().nullable(), // Mã lý do; câu ở reasonLabels và commandNotes.
  detail: z.string().nullable(), // Lời của Agent. Chỉ hiện như chữ thường.
  cancel_reason: z.string().nullable(),
  cancelled_by_name: z.string().nullable(), // null khi hệ thống tự huỷ.
  alert_id: z.string().nullable(), // Cảnh báo dẫn tới lệnh.
  restore: z.object({ // Tệp cần khôi phục; null với lệnh quét. Tên và đường dẫn do Agent gửi, chỉ hiện như chữ thường.
    item_id: z.string(),
    file_name: z.string(),
    path: z.string().nullable(), // Chỗ cũ; null khi Agent không gửi.
    sha256: z.string().nullable(),
  }).nullable(),
});
export type Command = z.infer<typeof commandSchema>;
export const commandListSchema = z.object({ items: z.array(commandSchema), next_cursor: z.string().nullable() });
export type CommandPage = z.infer<typeof commandListSchema>;

// Kết quả của một bản cài trong yêu cầu tạo lệnh (LLD 9.3 mục 4.2).
const targetSchema = z.object({
  agent_id: z.uuid(),
  hostname: z.string().nullable(), // null khi ngoài phạm vi.
  result: z.enum(["created", "existing", "unsupported", "agent_ended", "out_of_scope"]),
  command_id: commandIDSchema.nullable(), // Có khi created hoặc existing.
  machine_id: z.uuid().nullable(), // Để mở trang Máy; null khi ngoài phạm vi.
  ended_reason: z.string().nullable(), // Có khi agent_ended.
});
export type CommandTarget = z.infer<typeof targetSchema>;
export const scanResponseSchema = z.object({ batch_id: z.uuid(), targets: z.array(targetSchema) });

// Trần số Máy một lần quét, khớp MaxCommandTargets của agentmanagementcontract; đổi phía backend thì sửa cả ở đây.
// Cũng là cỡ trang lớn nhất của danh sách lệnh (MaxAdminLimit), nên một đợt luôn nằm trọn trong một trang.
export const maxTargets = 100;
export const scanModeLabels = { quick: "Quét nhanh", full: "Quét toàn bộ" } as const;
// Các hạn hộp thoại mời chọn (LLD 9.3 mục 9), tính bằng giây.
export const ttlChoices = [
  { seconds: 3_600, label: "1 giờ" },
  { seconds: 86_400, label: "24 giờ" },
  { seconds: 259_200, label: "3 ngày" },
  { seconds: 604_800, label: "7 ngày" },
] as const;
export const defaultTTL = 86_400;

// Tên Máy dùng giữa câu. Tên trống hoặc chưa biết thì nói "Máy này".
export function machineName(hostname: string | null): string {
  return hostname?.trim() || "Máy này";
}

// Khoảng chờ tới lượt đọc lại kế tiếp, mili giây: 3 giây trong 2 phút đầu kể từ lúc mở trang, sau đó 30 giây như
// trang Máy. openedAt và now lấy cùng một đồng hồ của trình duyệt.
export function pollInterval(openedAt: number, now: number): number {
  return now - openedAt < 120_000 ? 3_000 : 30_000;
}

// Lệnh còn có thể đổi trạng thái mà không cần ai làm gì thêm; hết thì trang ngừng tự làm mới.
export function isOpen({ state }: Command): boolean {
  return state === "pending" || state === "sent" || state === "received" || state === "running";
}

// Lệnh làm việc gì, dùng làm tên của nó trong danh sách và liên kết: kiểu quét, hoặc tên tệp cần khôi phục.
export function commandTitle({ scan_mode, restore }: Command): string {
  if (restore) return `Khôi phục ${restore.file_name}`;
  return scan_mode ? scanModeLabels[scan_mode] : "Lệnh";
}

const reasonLabels: Readonly<Record<string, string>> = {
  unsupported: "Agent không hỗ trợ lệnh này",
  scan_engine: "Bộ quét gặp lỗi",
  agent_stopped: "Máy hoặc Agent dừng giữa lúc quét",
  expired_before_start: "Quá hạn trước khi chạy",
  other: "Agent không nêu lý do rõ ràng",
};

// Lý do của lệnh khôi phục (LLD 9.4 mục 7 và 8.1). Lý do không có ở đây thì dùng câu chung.
const restoreReasonLabels: Readonly<Record<string, string>> = {
  item_not_found: "Tệp không còn trong khu cách ly của Máy",
  path_occupied: "Chỗ cũ đã có tệp khác",
  content_mismatch: "Tệp đang giữ khác nội dung lúc ra lệnh nên không khôi phục",
  exception_missing: "Ngoại lệ tệp đã bị gỡ trước khi Máy kịp khôi phục",
  storage: "Máy không ghi được tệp về chỗ cũ, có thể vì đĩa đầy",
  path_changed: "Thư mục cũ nay dẫn tới chỗ khác nên không khôi phục. Kiểm tra Máy trước khi thử lại",
  agent_stopped: "Máy hoặc Agent dừng giữa chừng",
};

// Lý do Agent báo cho lệnh Lỗi hoặc Bị gián đoạn; null với trạng thái khác. Mã chưa biết (server mới hơn Console)
// hiện nguyên để không bị che mất.
export function commandReason({ kind, state, reason }: Command): string | null {
  if (!reason || (state !== "failed" && state !== "interrupted")) return null;
  return (kind === "restore" ? restoreReasonLabels[reason] : undefined) ?? reasonLabels[reason] ?? reason;
}

const number = new Intl.NumberFormat("vi-VN");

// Lệnh Agent đã nhận nhưng đang chờ một lần quét theo lịch, vì mỗi lúc Máy chỉ chạy một lần quét (LLD 9.3 mục 23.1).
const waitsForSchedule = ({ state, reason }: Command) => state === "received" && reason === "waiting_scan";
// Server chỉ gửi lệnh khôi phục sau khi Agent báo đã nhận danh sách ngoại lệ có tệp đó (LLD 9.4 mục 6.1), nên lệnh còn Chờ
// gửi luôn là đang chờ việc này, kể cả khi Máy đang tắt.
const waitsForException = ({ kind, state }: Command) => kind === "restore" && state === "pending";
// Lệnh đang chờ gì; rỗng khi nhãn trạng thái đã nói đủ.
const waitingText = (command: Command) => waitsForSchedule(command) ? "Đang chờ lần quét theo lịch chạy xong"
  : waitsForException(command) ? "Đang chờ Máy nhận ngoại lệ tệp" : "";

// Kết quả của lệnh gọn trong một dòng, cho các danh sách. Rỗng khi trạng thái đã nói đủ.
export function commandOutcome(command: Command): string {
  if (command.state !== "succeeded") return waitingText(command) || (commandReason(command) ?? "");
  if (command.kind === "restore") return "Tệp đã về chỗ cũ";
  const count = (value: number | null) => value === null ? "không rõ số" : number.format(value);
  return `${count(command.num_files)} tệp, ${count(command.num_detections)} phát hiện`;
}

// Số lệnh ở từng trạng thái, theo thứ tự vòng đời; bỏ trạng thái không có lệnh nào.
export function countStates(commands: Command[]): [CommandState, number][] {
  return (Object.keys(stateLabels) as CommandState[])
    .map((state): [CommandState, number] => [state, commands.filter((command) => command.state === state).length])
    .filter(([, count]) => count > 0);
}

const restored = "Lệnh bị đóng khi khôi phục database.";
const lateResult = "Kết quả tới sau vẫn được ghi vào lệnh này.";

// Các câu giải thích đi kèm nhãn trạng thái (LLD 9.3 mục 9, LLD 9.4 mục 10). Rỗng khi nhãn đã đủ rõ.
export function commandNotes(command: Command): string[] {
  const notes = stateNotes(command);
  if (command.kind !== "restore") return notes;
  switch (command.state) {
    case "expired":
    case "cancelled":
      return [...notes, restoreLeftover(command)];
    // Bản cài còn đó thì ngoại lệ được giữ (Đ7): người trực phải biết tệp vẫn được phép dù chưa chắc đã về.
    case "unknown":
      return [`Chưa biết tệp đã về chỗ cũ hay chưa.${notes.includes(lateResult) ? " Ngoại lệ tệp còn tới khi có người gỡ." : ""}`, ...notes];
    default:
      return notes;
  }
}

// Tệp ở đâu khi lệnh khôi phục bị đóng lúc còn Chờ gửi. Bình thường Agent chưa hề nhận lệnh. Hai lý do đầu dưới đây thì server
// không biết: Agent có thể đã làm lệnh sau lúc sao lưu, hoặc khu cách ly đã mất theo bản cài cũ. Huỷ đăng ký thì Agent vẫn giữ
// khu cách ly, còn gỡ thì xoá nó.
function restoreLeftover({ cancel_reason }: Command): string {
  if (cancel_reason === "database_restored") return "Chưa biết tệp đang ở đâu: Agent có thể đã khôi phục nó sau lúc sao lưu.";
  if (cancel_reason === "agent_replaced") return "Chưa biết tệp đang ở đâu: bản cài giữ nó không còn.";
  if (cancel_reason === "agent_uninstalled") return "Tệp đã bị xoá cùng khu cách ly khi gỡ Agent."; // LLD 9.7 Đ9.
  return "Tệp vẫn nằm trong khu cách ly.";
}

// Phần giải thích giống nhau ở mọi loại lệnh.
function stateNotes(command: Command): string[] {
  const { state, reason, cancel_reason, cancelled_by_name } = command;
  switch (state) {
    case "pending":
    case "received":
      return waitingText(command) ? [`${waitingText(command)}.`] : [];
    case "unknown":
      // Bốn lý do đầu nghĩa là Agent không báo được nữa, nên không hứa có kết quả tới sau.
      if (reason === "certificate_revoked") return ["Agent đã bị thu hồi, không báo kết quả được nữa."];
      if (reason === "agent_replaced") return ["Agent đã bị thay, không báo kết quả được nữa."];
      if (reason === "agent_unenrolled") return ["Agent đã bị huỷ đăng ký, không báo kết quả được nữa."];
      if (reason === "agent_uninstalled") return ["Agent đã được gỡ, không báo kết quả được nữa."];
      return reason === "database_restored" ? [restored, lateResult] : [lateResult];
    case "cancelled":
      if (cancel_reason === "agent_replaced") return ["Lệnh tự huỷ vì Agent đã bị thay."];
      if (cancel_reason === "certificate_revoked") return ["Lệnh tự huỷ vì Agent đã bị thu hồi."];
      if (cancel_reason === "agent_unenrolled") return ["Lệnh tự huỷ vì Agent đã bị huỷ đăng ký."];
      if (cancel_reason === "agent_uninstalled") return ["Lệnh tự huỷ vì Agent đã được gỡ."];
      if (cancel_reason === "database_restored") return [restored];
      return cancelled_by_name ? [`${cancelled_by_name} đã huỷ lệnh này.`] : [];
    case "succeeded":
    case "failed":
    case "interrupted":
      return cancel_reason ? ["Đã huỷ, nhưng sau đó Agent báo kết quả."] : [];
    default:
      return [];
  }
}

// Câu ở đầu trang chi tiết khi bấm quét hoặc khôi phục mà Máy đang có lệnh: người dùng được đưa tới lệnh đó.
export function existingNotice(command: Command): string {
  return `${machineName(command.hostname)} đang có lệnh ${lowerFirst(commandTitle(command))} chưa kết thúc, chưa tạo lệnh mới.`;
}

// Lời nhắn khi không đọc được một lệnh. Lỗi máy chủ mở đầu bằng "Chưa đọc được lệnh" để không ai hiểu nhầm là lệnh
// không có. 404 gồm cả lệnh ngoài phạm vi và lệnh đã quá hạn lưu.
export function commandErrorMessage(error: unknown): string {
  if (error instanceof ApiError && error.status === 404) return "Không tìm thấy lệnh.";
  if (error instanceof ApiError && error.status < 500) return apiErrorMessage(error);
  return `Chưa đọc được lệnh. ${apiErrorMessage(error)}`;
}

// Lời nhắn khi không đọc được danh sách lệnh.
export function commandListErrorMessage(error: unknown): string {
  if (error instanceof ApiError && error.status === 400) return "Bộ lọc hoặc địa chỉ trang không hợp lệ. Hãy đặt lại bộ lọc.";
  if (error instanceof ApiError && error.status === 403) return "Bạn không có quyền xem các lệnh này.";
  return commandErrorMessage(error);
}

// Địa chỉ trang Lệnh lọc theo một đợt.
export const batchPath = (batchID: string) => `/commands?${new URLSearchParams({ batch_id: batchID })}`;

// Nội dung người dùng chọn ở hộp thoại Quét.
export type ScanChoice = { agentIDs: string[]; mode: ScanMode; ttlSeconds: number };

// Vì sao chưa gửi được với count Máy đang chọn; null là gửi được. Áp cho mọi nơi mở hộp thoại (LLD 9.3 mục 9).
export function selectionProblem(count: number): string | null {
  if (count > maxTargets) return `Mỗi lần quét tối đa ${maxTargets} Máy. Hãy bỏ bớt.`;
  return count === 0 ? "Chọn ít nhất một Máy." : null;
}

// Thân của POST /commands. alertID là cảnh báo dẫn tới lần quét, null khi mở từ trang Máy.
export function scanRequestBody(batchID: string, { agentIDs, mode, ttlSeconds }: ScanChoice, alertID: string | null) {
  return { batch_id: batchID, kind: "scan", agent_ids: agentIDs, scan_mode: mode, expires_in_seconds: ttlSeconds, alert_id: alertID };
}

// Hộp thoại làm gì khi có kết quả (LLD 9.3 mục 9):
// - command: một Máy, đã tạo hoặc đang có lệnh, nên mở thẳng lệnh đó.
// - batch: nhiều Máy và Máy nào cũng được tạo lệnh, nên sang trang Lệnh lọc theo đợt.
// - report: còn lại, hộp thoại ở lại và nêu từng Máy.
export type ScanOutcome = { kind: "command"; commandID: string; existing: boolean } | { kind: "batch" } | { kind: "report" };
export function scanOutcome(targets: CommandTarget[]): ScanOutcome {
  const [only] = targets;
  if (targets.length === 1 && only.command_id) {
    return { kind: "command", commandID: only.command_id, existing: only.result === "existing" };
  }
  return targets.length > 1 && targets.every(({ result }) => result === "created") ? { kind: "batch" } : { kind: "report" };
}

const unsupported = "Agent chưa hỗ trợ nhận lệnh";
const revoked = "Chứng chỉ của Agent đã bị thu hồi";
const expired = "Chứng chỉ của Agent đã hết hạn";
// Vì sao một bản cài không còn nhận được gì từ server, theo ended_reason của API. Hộp Huỷ đăng ký và hộp Cấp lại bí mật dùng chung.
export const endedLabels: Readonly<Record<string, string>> = {
  replaced: "Bản cài này đã bị thay",
  unenrolled: "Agent đã huỷ đăng ký",
  uninstalled: "Agent đã gỡ",
  certificate_revoked: revoked,
  certificate_expired: expired,
};

// Vì sao một Máy không có lệnh mới; null khi đã tạo.
export function targetRefusal({ result, ended_reason }: CommandTarget): string | null {
  switch (result) {
    case "created": return null;
    case "existing": return "Đang có lệnh quét chưa kết thúc, chưa tạo lệnh mới";
    case "unsupported": return unsupported;
    case "agent_ended": return endedLabels[ended_reason ?? ""] ?? "Agent không nhận lệnh được nữa";
    // Server cố ý không nói rõ là trường hợp nào.
    case "out_of_scope": return "Không có Máy này, hoặc Máy ngoài phạm vi của bạn";
  }
}

// Lời nhắn khi gửi yêu cầu quét không xong. Mất mạng hoặc 5xx thì server có thể đã tạo lệnh; gửi lại cùng batch_id
// không tạo thêm (LLD 9.3 mục 10.1), và người dùng cần biết điều đó để dám bấm Thử lại.
export function scanErrorMessage(error: unknown): string {
  if (!(error instanceof ApiError) || error.status >= 500) {
    return "Chưa biết lệnh đã được tạo hay chưa. Bấm Thử lại sẽ không tạo thêm lệnh.";
  }
  if (error.code === "COMMAND_TOO_MANY_TARGETS") return `Mỗi lần quét tối đa ${maxTargets} Máy. Chưa tạo lệnh nào.`;
  if (error.code === "COMMAND_BATCH_CONFLICT") return "Yêu cầu này đã được gửi với nội dung khác. Hãy đóng hộp thoại rồi mở lại.";
  return apiErrorMessage(error);
}

// Dung sai khi so hạn chứng chỉ (giờ server) với đồng hồ của trình duyệt. Thiếu nó thì máy người xem chạy nhanh vài
// phút sẽ tắt nút dù server còn nhận lệnh. Chứng chỉ vừa hết hạn mà nút còn bật thì vô hại: server trả lời từ chối.
const expirySkewMs = 5 * 60_000;

// Vì sao nút Quét ngay của một Máy bị tắt; null là bấm được. Chỉ để không mời bấm việc chắc chắn bị từ chối, server
// mới là nơi quyết định. Xét chứng chỉ trước khả năng của Agent, cùng thứ tự với server (LLD 9.3 mục 4.2).
// now là đồng hồ của trình duyệt, mili giây.
export function scanBlock({ agent_id, supports_scan, certificate }: Pick<MachineDetail, "agent_id" | "supports_scan" | "certificate">, now: number): string | null {
  if (!agent_id) return "Máy không còn Agent hiện hành";
  if (certificate?.revoked_at) return revoked;
  if (certificate && Date.parse(certificate.not_after) <= now - expirySkewMs) return expired;
  return supports_scan ? null : unsupported;
}

// Câu báo khi server từ chối huỷ vì lệnh đã đi quá Chờ gửi; null với lỗi khác, là lỗi còn thử lại được.
export function cancelRefusal(code: string): string | null {
  if (code === "COMMAND_ALREADY_SENT") return "Lệnh đã được gửi tới Agent nên không huỷ được nữa.";
  if (code === "COMMAND_ENDED") return "Lệnh đã kết thúc trước khi huỷ.";
  return null;
}
