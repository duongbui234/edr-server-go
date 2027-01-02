// Hợp đồng của phần nâng cấp Agent trên trang Gói cập nhật (06.21 mục 12.4, 15). API Gateway dựng thân ở
// internal/apigateway/agent_versions.go và agent_upgrades.go; đổi bên nào phải đổi bên kia.
import { z } from "zod";
import { ApiError, apiErrorMessage } from "../api";
import { agentVersionHaltSchema, upgradeCountsSchema, upgradeLockSchema, type UnlockTarget } from "../groups/contracts";
import { shortMoment } from "../machines/contracts";

const time = z.iso.datetime({ offset: true });
const count = z.number().int().nonnegative();
const number = new Intl.NumberFormat("vi-VN");

// Một phiên bản Agent kèm tình hình nâng cấp. Số nhóm và số Máy chỉ trong phạm vi người xem; bộ đếm tự ngừng là của cả server.
const versionUpgradeSchema = z.object({
  version: z.string(),
  available: z.boolean(), // Còn trong kho.
  groups: count, // Số nhóm đang lấy làm đích.
  counts: upgradeCountsSchema.nullable(), // Máy có đích là phiên bản này; null khi không Máy nào.
  recent_failed: count, // Máy lỗi trong 24 giờ.
  recent_tried: count, // Máy đã có kết quả trong 24 giờ.
  halt: agentVersionHaltSchema.nullable(), // null khi không đang ngừng.
  resumed_at: time.nullable(), // Lần cho chạy tiếp gần nhất.
  resumed_by_name: z.string().nullable(),
});
export type VersionUpgrade = z.infer<typeof versionUpgradeSchema>;

// Phản hồi của GET /api/v1/agent-versions, đọc cho trang Gói cập nhật.
export const agentUpgradesSchema = z.object({
  versions: z.array(versionUpgradeSchema),
  lock: upgradeLockSchema.optional(),
});
export type AgentUpgrades = z.infer<typeof agentUpgradesSchema>;

// Một Máy đang lỗi ở một phiên bản.
const versionFailureSchema = z.object({
  machine_id: z.uuid(),
  agent_id: z.uuid(), // Cần khi Thử lại.
  hostname: z.string(),
  group: z.object({ group_id: z.uuid().nullable(), name: z.string().nullable(), outside_scope: z.boolean() }).nullable(),
  from_version: z.string().nullable(), // null khi không biết bản đang chạy lúc bắt đầu.
  reason: z.string(), // Mã lý do; câu ở upgradeFailureText.
  detail: z.string().nullable(), // Lời của Agent. Chỉ hiện như chữ thường.
  failed_at: time,
  retryable: z.boolean(), // Server sẽ nhận lần Thử lại.
});
export type VersionFailure = z.infer<typeof versionFailureSchema>;

// Phản hồi của GET /api/v1/agent-versions/{version}/failures.
export const versionFailuresSchema = z.object({
  items: z.array(versionFailureSchema), // Mới nhất trước.
  next_cursor: z.string().nullable(),
  outside_scope: count, // Máy lỗi ngoài phạm vi người xem: chỉ có số.
});

// Câu báo một phiên bản đang ngừng, như "Server đã ngừng 1.1.0 lúc 23:40 29/12: 9 trên 40 Máy lỗi trong 24 giờ."
export function haltText(version: string, { halted_at, failed, tried }: { halted_at: string; failed: number; tried: number }, now: Date): string {
  return `Server đã ngừng ${version} lúc ${shortMoment(halted_at, now)}: ${number.format(failed)} trên ${number.format(tried)} Máy lỗi trong 24 giờ.`;
}

// Câu trong hộp xác nhận cho chạy tiếp. failed là số Máy đang lỗi ở phiên bản này.
export function resumeText(failed: number): string {
  return failed > 0 ? `Máy chưa nâng sẽ tiếp tục. ${number.format(failed)} Máy đã lỗi không tự thử lại.` : "Máy chưa nâng sẽ tiếp tục.";
}

// Dòng cuối của danh sách Máy lỗi khi còn Máy ngoài phạm vi.
export const outsideScopeText = (machines: number) => `và ${number.format(machines)} Máy ngoài phạm vi của bạn`;

// Câu mở đầu dải cảnh báo khi đang khoá sau khôi phục.
export function lockText(lockedAt: string, now: Date): string {
  return `Mọi việc nâng cấp Agent đang khoá từ ${shortMoment(lockedAt, now)}, vì database vừa được khôi phục từ bản sao. `
    + "Không Máy nào đổi phiên bản cho tới khi Administrator mở khoá.";
}

// Vướng mắc của một đích ngoài khoá, cho hộp mở khoá; rỗng khi không có.
export function unlockBlockedText({ blocked }: Pick<UnlockTarget, "blocked">): string {
  if (blocked === "halted") return "Đang ngừng";
  if (blocked === "package_missing") return "Gói không còn trong kho";
  return blocked ?? "";
}

// Vì sao lần bấm Cho chạy tiếp không được. Máy chủ lỗi hay mạng đứt thì không biết đã ghi hay chưa; bấm lại không hỏng gì,
// vì lần ngừng đã chạy tiếp thì server từ chối.
export function resumeErrorText(error: unknown): string {
  if (!(error instanceof ApiError) || error.status >= 500) return "Chưa biết đã cho chạy tiếp hay chưa. Bấm lại vẫn an toàn.";
  if (error.code === "VERSION_NOT_HALTED") return "Phiên bản này không còn đang ngừng ở lần đang xem.";
  return apiErrorMessage(error);
}

// Vì sao lần bấm Mở khoá không được.
export function unlockErrorText(error: unknown): string {
  if (!(error instanceof ApiError) || error.status >= 500) return "Chưa biết đã mở khoá hay chưa.";
  if (error.code === "UPGRADE_TARGETS_CHANGED") return "Đích vừa được đổi, xem lại trước khi mở.";
  if (error.code === "UPGRADES_NOT_LOCKED") return "Khoá này đã được mở, hoặc database vừa được khôi phục thêm lần nữa.";
  return apiErrorMessage(error);
}
