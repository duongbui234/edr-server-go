// Hợp đồng của cây nhóm và policy (LLD 9.3 mục 23.3, LLD 9.4 mục 8.4). Dùng chung cho trang Nhóm, ô chọn nhóm và trang Máy.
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

// Số Máy của một nhóm theo trạng thái nâng cấp (06.21 mục 5.2). API Gateway dựng ở internal/apigateway/agent_versions.go.
export const upgradeCountsSchema = z.object({
  on_target: count, // Đã lên.
  waiting: count, // Đang chờ.
  downloading: count, // Đang tải.
  restarting: count, // Chờ khởi động lại.
  failed: count, // Lỗi.
  higher: count, // Đang chạy bản cao hơn đích.
  unsupported: count, // Agent chưa hỗ trợ.
});
export type UpgradeCounts = z.infer<typeof upgradeCountsSchema>;

const groupNodeSchema = z.object({
  group_id: z.uuid(),
  name: z.string(),
  parent_id: z.uuid().nullable(), // Nhóm phía trên gần nhất người xem thấy được; null ở nhóm trên cùng.
  revision: z.number().int().positive(), // Gửi lại khi đổi tên, dời, xoá.
  created_at: time,
  machines: count, // Máy nằm thẳng trong nhóm, chưa tính nhóm con.
  policy: policyCountsSchema,
  has_own_policy: z.boolean(), // Có lịch riêng, danh sách riêng, đích riêng hoặc đang khoá một mục.
  upgrade: upgradeCountsSchema.nullable(), // Máy nằm thẳng trong nhóm; null khi nhóm không có đích hoặc không có Máy.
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

// Hai mục policy dạng danh sách, theo thứ tự hiện trên trang. Khác lịch quét: danh sách của nhóm con cộng thêm vào danh sách
// của nhóm cha thay vì ghi đè.
export const listSections = ["scan_exclusions", "app_blocks"] as const;
export type ListSection = typeof listSections[number];

const entryKind = z.enum(["folder", "file", "sha256"]); // Chặn ứng dụng không nhận folder.
export type EntryKind = z.infer<typeof entryKind>;
const entrySchema = z.object({
  kind: entryKind,
  value: z.string(), // Đường dẫn đã chuẩn hoá, hoặc 64 ký tự hex thường.
  note: z.string(), // Vì sao có mục này.
});
export type PolicyEntry = z.infer<typeof entrySchema>;

// Phần của riêng một nhóm ở một danh sách; locked là nhóm bên dưới không thêm được.
export const listSettingSchema = z.object({ entries: z.array(entrySchema), locked: z.boolean() });
export type ListSetting = z.infer<typeof listSettingSchema>;

// Danh sách đang có hiệu lực, đã cộng dồn từ nhóm gốc xuống. note là null khi nguồn ngoài phạm vi người xem.
const effectiveListSchema = z.object({
  entries: z.array(entrySchema.extend({ note: z.string().nullable(), source: groupRefSchema })),
  locked_by: groupRefSchema.nullable(),
});
export type EffectiveEntry = z.infer<typeof effectiveListSchema>["entries"][number];

// Phiên bản Agent đích của riêng một nhóm (06.21 mục 4.1). "keep" là giữ nguyên bản đang chạy, khác với "inherit" là theo
// nhóm cha; version chỉ có khi mode là "version".
export const agentVersionSettingSchema = z.object({
  mode: z.enum(["inherit", "keep", "version"]),
  version: z.string().nullable(), // Ba số, ví dụ "1.1.0".
  locked: z.boolean(), // Nhóm bên dưới không đặt riêng được.
});
export type AgentVersionSetting = z.infer<typeof agentVersionSettingSchema>;

// Lần ngừng đang mở của một phiên bản Agent (06.21 mục 9.2).
export const agentVersionHaltSchema = z.object({
  halt_id: z.uuid(), // Gửi lại khi cho chạy tiếp.
  halted_at: time, // Lúc ngừng.
  failed: count, // Số Máy lỗi lúc ngừng.
  tried: count, // Số Máy đã có kết quả lúc ngừng.
});

// Đích đang có hiệu lực ở một nhóm.
const effectiveAgentVersionSchema = z.object({
  version: z.string().nullable(), // null là không có đích: chưa nhóm nào đặt, hoặc đang đặt giữ nguyên.
  source: groupRefSchema.nullable(), // Nhóm đã đặt; null khi chưa nhóm nào đặt.
  locked_by: groupRefSchema.nullable(), // Nhóm đang khoá; null khi không khoá.
  available: z.boolean(), // Gói còn trong kho; false thì Máy chưa nhận được đích.
  halted: z.boolean(), // Server đang ngừng phiên bản này.
});
export type EffectiveAgentVersion = z.infer<typeof effectiveAgentVersionSchema>;

// Việc sẽ xảy ra với một phiên bản đích nếu mở khoá lúc này (06.21 mục 10.1).
const unlockTargetSchema = z.object({
  version: z.string(), // Đích đang ghi.
  groups: z.array(groupRefSchema), // Các nhóm tự đặt phiên bản này.
  upgrade: count, // Máy sẽ nâng cấp.
  downgrade: count, // Máy sẽ hạ, theo một xác nhận có sau lần khôi phục.
  unseen: count, // Máy chưa nối lại từ lúc khoá, chưa biết đang chạy bản nào.
  failed: count, // Máy đang lỗi ở phiên bản này.
  blocked: z.string().nullable(), // "halted" hoặc "package_missing": mở khoá rồi phiên bản này vẫn chưa đi.
});
export type UnlockTarget = z.infer<typeof unlockTargetSchema>;

// Khoá mọi việc nâng cấp Agent sau khi khôi phục database. Hai trường cuối chỉ có khi người xem mở được khoá, nên trang
// dựa vào chúng để hiện nút, không tự đoán phạm vi.
export const upgradeLockSchema = z.object({
  lock_id: z.uuid(), // Gửi lại khi mở.
  locked_at: time, // Lúc chạy command restored.
  targets: z.array(unlockTargetSchema).optional(), // Rỗng khi không nhóm nào có đích.
  targets_digest: z.string().regex(/^[0-9a-f]{64}$/).optional(), // Gửi lại khi mở, để không mở bộ đích chưa ai xem.
});
export type UpgradeLock = z.infer<typeof upgradeLockSchema>;

// Phản hồi của GET /api/v1/agent-versions: phiên bản chọn được và phiên bản đang ngừng, cao nhất trước, và khoá nếu đang khoá.
export const agentVersionsSchema = z.object({
  versions: z.array(z.object({
    version: z.string(),
    available: z.boolean(), // Còn trong kho, tức chọn làm đích được.
    halt: agentVersionHaltSchema.nullable(), // null khi không đang ngừng.
  })),
  lock: upgradeLockSchema.optional(), // Chỉ có khi đang khoá.
});
export type AgentVersion = z.infer<typeof agentVersionsSchema>["versions"][number];

// Phản hồi của GET /api/v1/agent-groups/{group_id}/policy.
export const groupPolicySchema = z.object({
  version: count, // 0 là chưa từng đặt gì. Gửi lại ở expected_version khi lưu.
  scan_schedule: settingSchema, // Phần của riêng nhóm này.
  effective: z.object({ value: scheduleSchema.nullable(), source: groupRefSchema.nullable(), locked_by: groupRefSchema.nullable() }),
  scan_exclusions: listSettingSchema, // Hai danh sách của riêng nhóm này.
  app_blocks: listSettingSchema,
  effective_exclusions: effectiveListSchema, // Hai danh sách Máy trong nhóm phải theo.
  effective_blocks: effectiveListSchema,
  lists_over_limit: z.boolean(), // Nhóm vượt trần nên Máy còn dùng danh sách cũ (LLD 9.4 mục 4.4).
  saved_at: time.nullable(),
  saved_by_name: z.string().nullable(),
  // Phiên bản Agent đích: phần của riêng nhóm, rồi phần đang có hiệu lực. null khi Agent Management bản cũ không trả.
  agent_version: agentVersionSettingSchema.nullable(),
  effective_agent_version: effectiveAgentVersionSchema.nullable(),
});
export type GroupPolicy = z.infer<typeof groupPolicySchema>;

// Số Máy bị ảnh hưởng khi đổi đích (06.21 mục 6.2).
const upgradeImpactSchema = z.object({
  upgrade: count, // Sẽ nâng cấp.
  downgrade: count, // Đang chạy bản cao hơn đích.
  on_target: count, // Đã ở đích.
  unsupported: count, // Chưa ở đích và Agent chưa hỗ trợ.
  download_bytes: z.number().nonnegative(), // Lượng tải ước tính.
  machines: count, // Tổng số Máy của các nhóm nhận đích.
});
export type UpgradeImpact = z.infer<typeof upgradeImpactSchema>;

// Ảnh hưởng của lưu, khoá, quay về và dời nhóm. losses_digest gửi lại nguyên ở confirmed_losses.
export const impactSchema = z.object({
  groups: count,
  machines: count,
  unsupported_machines: count,
  losses: z.array(z.object({
    group_id: z.uuid(),
    name: z.string(),
    scan_schedule: settingSchema.nullable(), // null khi nhóm không mất lịch.
    lists: z.array(z.object({ section: z.enum(listSections), entries: count, locked: z.boolean() })), // Chỉ có danh sách sẽ mất, và chỉ nêu số mục.
    agent_version: agentVersionSettingSchema.nullable(), // Phiên bản Agent đích sẽ mất; null khi không mất mục này.
  })),
  losses_digest: z.string().nullable(),
  upgrade: upgradeImpactSchema.nullable(), // null khi thao tác không đụng phiên bản Agent đích.
});
export type Impact = z.infer<typeof impactSchema>;
export type PolicyLoss = Impact["losses"][number];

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
  // null khi phiên bản do Agent Management bản cũ lưu: nó không nói gì về danh sách (LLD 9.4 mục 4.4).
  scan_exclusions: listSettingSchema.nullable(),
  app_blocks: listSettingSchema.nullable(),
  // Của phiên bản gần nhất trước đó CÓ danh sách; null khi không có bản nào như vậy.
  previous_scan_exclusions: listSettingSchema.nullable(),
  previous_app_blocks: listSettingSchema.nullable(),
  // null khi phiên bản do Agent Management bản cũ lưu: quay về nó giữ nguyên đích đang đặt (06.21 mục 6.3).
  agent_version: agentVersionSettingSchema.nullable(),
  previous_agent_version: agentVersionSettingSchema.nullable(), // Của phiên bản gần nhất trước đó có mục này.
});
export type PolicyVersionDetail = z.infer<typeof policyVersionSchema>;

// Nhãn bốn trạng thái áp dụng (LLD 9.3 mục 21), theo thứ tự hiện ở bộ lọc. Icon đi kèm ở policy-icons.ts.
export const policyStateLabels = {
  applied: "Đã áp dụng",
  pending: "Đang chờ",
  failed: "Lỗi",
  unsupported: "Agent chưa hỗ trợ",
} as const;
export type PolicyState = keyof typeof policyStateLabels;
