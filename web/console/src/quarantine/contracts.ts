// Hợp đồng, câu chữ và các quyết định thuần của tệp cách ly, khôi phục và ngoại lệ tệp (LLD 9.4 mục 5, 6, 8.4 và 10).
//
// Tên tệp, đường dẫn và loại phát hiện do Agent gửi nên không tin được: chỉ hiện như chữ thường.
import { z } from "zod";
import { ApiError, apiErrorMessage } from "../api";
import { commandIDSchema, scanErrorMessage, stateLabels, type CommandState } from "../commands/contracts";
import type { GroupPolicy, GroupRef } from "../groups/contracts";
import { entryKey } from "../groups/list-policy";
import { refName } from "../groups/ref-name";
import { savedMoment } from "../groups/text";
import type { MachineDetail } from "../machines/contracts";

const time = z.iso.datetime({ offset: true });
const sha256 = z.string().regex(/^[0-9a-f]{64}$/);
// Lệnh khôi phục gần nhất của một mục; null khi chưa có, hoặc lệnh đã xoá theo hạn lưu.
const commandFields = {
  command_id: commandIDSchema.nullable(),
  command_state: z.enum(Object.keys(stateLabels) as [CommandState, ...CommandState[]]).nullable(),
};

const itemSchema = z.object({
  item_id: z.string().min(1), // Mã do Agent cấp, không phải lúc nào cũng là UUID.
  file_name: z.string(),
  path: z.string().nullable(), // Chỗ cũ. Bốn trường nullable này Agent bản cũ không gửi.
  sha256: sha256.nullable(),
  detection_type: z.string().nullable(), // Vì sao bị cách ly.
  size: z.number().nonnegative().nullable(), // Không dùng .int(), như số tệp ở lệnh quét.
  quarantined_at: time, // Theo đồng hồ của Máy.
  ...commandFields,
  gone: z.boolean(), // Tệp đã rời khu cách ly. Chỉ gặp khi hỏi đúng một mục.
});
export type QuarantineItem = z.infer<typeof itemSchema>;

// Phản hồi của GET /api/v1/quarantine.
export const quarantineSchema = z.object({
  items: z.array(itemSchema), // Mới cách ly trước.
  next_cursor: z.string().min(1).nullable(),
  inventory_at: time.nullable(), // Bản kê đủ gần nhất; null là chưa có.
  incomplete: z.boolean(), // Có mục bị bỏ từ bản kê gần nhất (LLD 9.4 mục 5.3).
  can_restore: z.boolean(), // Bản cài còn hoạt động và có hỗ trợ khôi phục.
});
export type QuarantinePage = z.infer<typeof quarantineSchema>;

const exceptionSchema = z.object({
  sha256,
  file_name: z.string(), // Của lần khôi phục gần nhất, như ba trường sau.
  path: z.string().nullable(),
  created_at: time,
  created_by_name: z.string(),
  ...commandFields,
});
export type FileException = z.infer<typeof exceptionSchema>;
// Phản hồi của GET /api/v1/file-exceptions: ngoại lệ còn hiệu lực, mới nhất trước.
export const exceptionsSchema = z.object({ items: z.array(exceptionSchema), next_cursor: z.string().min(1).nullable() });

// Phản hồi của POST /api/v1/quarantine/restore. existing: mục này đang có lệnh chưa kết thúc và server trả chính lệnh đó.
export const restoredSchema = z.object({ command_id: commandIDSchema, existing: z.boolean() });

// Dòng nói danh sách mới tới đâu.
export function inventoryText(inventoryAt: string | null, now: Date): string {
  if (!inventoryAt) return "Chưa có bản kê: có thể thiếu tệp cách ly từ trước.";
  const moment = savedMoment(inventoryAt, now);
  return `Bản kê gần nhất ${moment.includes(" ") ? moment : `${moment} hôm nay`}.`;
}

export const incompleteText = "Danh sách chưa đủ: Máy có quá 10.000 tệp cách ly hoặc Agent gửi thông tin sai dạng.";

// Những thông tin mà Agent không gửi cho một tệp, thường vì là bản cũ.
export function missingFields({ path, sha256, detection_type }: QuarantineItem): string[] {
  return [path === null && "chỗ cũ", sha256 === null && "SHA-256", detection_type === null && "lý do"].filter((name) => name !== false);
}

// Dung sai khi so hạn chứng chỉ (giờ server) với đồng hồ của trình duyệt, như nút Quét ngay.
const expirySkewMs = 5 * 60_000;

// Vì sao chưa khôi phục được một tệp; null là được. Chỉ để không mời bấm việc chắc chắn bị từ chối, server mới là nơi quyết
// định.
//
// - canRestore:  can_restore của server. Một cờ này gộp hai lý do: bản cài đã kết thúc và Agent chưa hỗ trợ.
// - certificate: chứng chỉ của bản cài, để tách hai lý do đó; null khi nơi gọi không biết.
// - now:         đồng hồ của trình duyệt, mili giây.
export function restoreBlock(item: Pick<QuarantineItem, "sha256">, canRestore: boolean, certificate: MachineDetail["certificate"], now: number): string | null {
  if (!canRestore) {
    if (!certificate) return "Bản cài đã kết thúc, hoặc Agent chưa hỗ trợ khôi phục tệp";
    if (certificate.revoked_at) return "Bản cài đã kết thúc: chứng chỉ của Agent đã bị thu hồi";
    if (Date.parse(certificate.not_after) <= now - expirySkewMs) return "Bản cài đã kết thúc: chứng chỉ của Agent đã hết hạn";
    return "Agent chưa hỗ trợ khôi phục tệp";
  }
  return item.sha256 ? null : "Tệp không có mã SHA-256 nên không khôi phục được";
}

// Thư mục chứa tệp ở chỗ cũ; null khi không biết hoặc đường dẫn không có thư mục nào.
export function folderOf(path: string | null): string | null {
  const end = path?.lastIndexOf("\\") ?? -1;
  if (!path || end < 0) return null;
  return /^[A-Za-z]:$/.test(path.slice(0, end)) ? path.slice(0, end + 1) : path.slice(0, end);
}

// Nhóm đang chặn tệp này trên Máy; null khi không bị chặn. Ngoại lệ tệp không vượt được chặn ứng dụng (Q28), nên hộp khôi
// phục phải nói trước.
export function blockedIn(policy: Pick<GroupPolicy, "effective_blocks">, { sha256, path }: Pick<QuarantineItem, "sha256" | "path">): GroupRef | null {
  const keys = [sha256 && entryKey({ kind: "sha256", value: sha256 }), path && entryKey({ kind: "file", value: path })];
  return policy.effective_blocks.entries.find((entry) => keys.includes(entryKey(entry)))?.source ?? null;
}
export function blockedText(source: GroupRef): string {
  return `Tệp vẫn không chạy được vì đang bị chặn ở ${source.outside_scope ? "" : "nhóm "}${refName(source)}.`;
}

// Thân của POST /quarantine/restore. batchID là khoá chống tạo trùng, alertID là cảnh báo dẫn tới lần khôi phục.
export function restoreRequestBody(batchID: string, agentID: string, itemID: string, ttlSeconds: number, alertID: string | null) {
  return { batch_id: batchID, agent_id: agentID, item_id: itemID, expires_in_seconds: ttlSeconds, alert_id: alertID };
}

const restoreRefusals: Readonly<Record<string, string>> = {
  NOT_FOUND: "Tệp không còn trong khu cách ly, hoặc Máy nằm ngoài phạm vi của bạn.",
  AGENT_ENDED: "Bản cài này đã kết thúc nên không nhận lệnh được nữa.",
  AGENT_UNSUPPORTED: "Agent chưa hỗ trợ khôi phục tệp.",
  RESTORE_NO_HASH: "Tệp không có mã SHA-256 nên không khôi phục được.",
  FILE_EXCEPTION_LIMIT: "Máy này đã có 1.000 ngoại lệ tệp. Gỡ bớt ngoại lệ không còn cần rồi khôi phục lại.",
};

// Lời nhắn khi yêu cầu khôi phục không xong. Lỗi không rõ kết cục và lỗi dùng lại mã đợt nói như hộp thoại Quét.
export function restoreErrorMessage(error: unknown): string {
  return error instanceof ApiError && restoreRefusals[error.code] || scanErrorMessage(error);
}

// Lời nhắn khi gỡ ngoại lệ không xong.
export function removeErrorMessage(error: unknown): string {
  if (!(error instanceof ApiError) || error.status >= 500) return "Chưa biết ngoại lệ đã được gỡ hay chưa. Bấm Thử lại vẫn an toàn.";
  return apiErrorMessage(error);
}
