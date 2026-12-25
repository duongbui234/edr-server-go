// Hợp đồng của cây nhóm và policy (LLD 9.3 mục 23.3). Dùng chung cho trang Nhóm, ô chọn nhóm và trang Máy.
import { z } from "zod";

const time = z.iso.datetime({ offset: true });
const count = z.number().int().nonnegative();

// Nhóm gốc "Toàn tổ chức". ID cố định do migration của Agent Management tạo.
export const rootGroupID = "00000000-0000-4000-8000-000000000001";

// Lịch của một nhóm. "off" là không quét theo lịch, khác với null là kế thừa nhóm cha.
export const scheduleSchema = z.discriminatedUnion("mode", [
  z.object({ mode: z.literal("off") }),
  z.object({
    mode: z.enum(["quick", "full"]),
    days: z.array(z.number().int().min(1).max(7)).min(1), // 1 là thứ Hai … 7 là Chủ nhật, tăng dần.
    time: z.string().regex(/^([01]\d|2[0-3]):[0-5]\d$/), // Giờ địa phương của từng Máy.
  }),
]);
export type Schedule = z.infer<typeof scheduleSchema>;

// Phần của riêng một nhóm: value null là kế thừa; locked là nhóm bên dưới không đặt riêng được.
export const settingSchema = z.object({ value: scheduleSchema.nullable(), locked: z.boolean() });
export type Setting = z.infer<typeof settingSchema>;

// Số Máy nằm thẳng trong nhóm theo trạng thái áp dụng; slow đã nằm trong pending.
const policyCountsSchema = z.object({ applied: count, pending: count, slow: count, failed: count, unsupported: count });
export type PolicyCounts = z.infer<typeof policyCountsSchema>;

const groupNodeSchema = z.object({
  group_id: z.uuid(),
  name: z.string(),
  parent_id: z.uuid().nullable(), // Nhóm phía trên gần nhất người xem thấy được; null ở nhóm trên cùng.
  revision: z.number().int().positive(), // Gửi lại khi đổi tên, dời, xoá.
  created_at: time,
  machines: count, // Máy nằm thẳng trong nhóm, chưa tính nhóm con.
  policy: policyCountsSchema,
  has_own_policy: z.boolean(), // Có giá trị riêng hoặc đang khoá.
});
export type GroupNode = z.infer<typeof groupNodeSchema>;

const deletedGroupSchema = z.object({ group_id: z.uuid(), name: z.string(), deleted_at: time });
export type DeletedGroup = z.infer<typeof deletedGroupSchema>;

// Phản hồi của GET /api/v1/agent-groups/tree.
export const groupTreeSchema = z.object({ groups: z.array(groupNodeSchema), deleted: z.array(deletedGroupSchema) });
export type GroupTree = z.infer<typeof groupTreeSchema>;

// Dẫn tới một nhóm; ngoài phạm vi người xem thì không có ID và tên.
const groupRefSchema = z.object({ group_id: z.uuid().nullable(), name: z.string().nullable(), outside_scope: z.boolean() });
export type GroupRef = z.infer<typeof groupRefSchema>;

// Phản hồi của GET /api/v1/agent-groups/{group_id}/policy.
export const groupPolicySchema = z.object({
  version: count, // 0 là chưa từng đặt gì. Gửi lại ở expected_version khi lưu.
  scan_schedule: settingSchema, // Phần của riêng nhóm này.
  effective: z.object({ value: scheduleSchema.nullable(), source: groupRefSchema.nullable(), locked_by: groupRefSchema.nullable() }),
  saved_at: time.nullable(),
  saved_by_name: z.string().nullable(),
});
export type GroupPolicy = z.infer<typeof groupPolicySchema>;

// Ảnh hưởng của lưu, khoá, quay về và dời nhóm. losses_digest gửi lại nguyên ở confirmed_losses.
export const impactSchema = z.object({
  groups: count,
  machines: count,
  unsupported_machines: count,
  losses: z.array(z.object({ group_id: z.uuid(), name: z.string(), scan_schedule: settingSchema })),
  losses_digest: z.string().nullable(),
});
export type Impact = z.infer<typeof impactSchema>;

// Phản hồi của lưu và quay về; dry_run thì version là bản đang có.
export const savedPolicySchema = z.object({ version: count, impact: impactSchema });

const versionSchema = z.object({
  version: z.number().int().positive(),
  created_at: time,
  created_by_name: z.string(),
  origin: z.enum(["save", "restore", "parent_lock", "group_move", "group_delete"]),
  restored_from: z.number().int().positive().nullable(),
  cause: groupRefSchema.nullable(), // Nhóm đang khoá, khi origin là parent_lock hoặc group_move.
});
export type PolicyVersion = z.infer<typeof versionSchema>;
export const policyVersionsSchema = z.object({ items: z.array(versionSchema), has_more: z.boolean() });
export const policyVersionSchema = versionSchema.extend({
  scan_schedule: settingSchema,
  previous_scan_schedule: settingSchema.nullable(), // null khi không có bản trước hoặc đã xoá theo hạn.
});

// Nhãn bốn trạng thái áp dụng (LLD 9.3 mục 21), theo thứ tự hiện ở bộ lọc. Icon đi kèm ở policy-icons.ts.
export const policyStateLabels = {
  applied: "Đã áp dụng",
  pending: "Đang chờ",
  failed: "Lỗi",
  unsupported: "Agent chưa hỗ trợ",
} as const;
export type PolicyState = keyof typeof policyStateLabels;
