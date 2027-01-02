import type { Page } from "@playwright/test";
import { rootGroupID, type GroupNode, type GroupPolicy, type GroupTree } from "../src/groups/contracts";

// Cây nhóm giả của GET /api/v1/agent-groups/tree, dùng chung cho các spec. Khuôn JSON ở LLD 9.3 mục 23.3.

// groupNode dựng một nhóm. parent_id mặc định là nhóm gốc.
export const groupNode = (group_id: string, name: string, parent_id: string | null = rootGroupID): GroupNode => ({
  group_id, name, parent_id, revision: 1, created_at: "2026-12-25T07:35:10Z", machines: 0,
  policy: { applied: 0, pending: 0, slow: 0, failed: 0, unsupported: 0 }, has_own_policy: false, upgrade: null,
});
export const rootGroup = groupNode(rootGroupID, "Toàn tổ chức", null);
export const deletedGroup = { group_id: "7a2e0c11-0b1d-4a53-8d0f-2f6f8f1c9b22", name: "Kho cũ", deleted_at: "2026-12-20T02:00:00Z" };

// Phần hai danh sách của GET /agent-groups/{group_id}/policy khi chưa nhóm nào thêm mục (LLD 9.4 mục 8.4).
export const emptyLists: Pick<GroupPolicy, "scan_exclusions" | "app_blocks" | "effective_exclusions" | "effective_blocks" | "lists_over_limit"> = {
  scan_exclusions: { entries: [], locked: false }, app_blocks: { entries: [], locked: false },
  effective_exclusions: { entries: [], locked_by: null }, effective_blocks: { entries: [], locked_by: null }, lists_over_limit: false,
};

// Phần phiên bản Agent đích của policy khi chưa nhóm nào đặt (06.21 mục 12.4).
export const noAgentVersion: Pick<GroupPolicy, "agent_version" | "effective_agent_version"> = {
  agent_version: { mode: "inherit", version: null, locked: false },
  effective_agent_version: { version: null, source: null, locked_by: null, available: false, halted: false },
};

// serveTree trả cây cho mọi lượt đọc. Đổi tree của kết quả để đổi câu trả lời kế tiếp; null là 503. reads đếm số lượt.
export async function serveTree(page: Page, groups: GroupNode[], deleted: GroupTree["deleted"] = []) {
  const state: { tree: GroupTree | null; reads: number } = { tree: { groups, deleted }, reads: 0 };
  await page.route("**/api/v1/agent-groups/tree", (route) => {
    state.reads++;
    return state.tree ? route.fulfill({ json: state.tree }) : route.fulfill({ status: 503, json: { code: "TEMPORARILY_UNAVAILABLE" } });
  });
  return state;
}

// serveQuarantine trả danh sách tệp cách ly và ngoại lệ tệp trống cho ngăn chi tiết Máy; quarantine.spec.ts kiểm hai phần đó.
export async function serveQuarantine(page: Page) {
  await page.route("**/api/v1/quarantine?*", (route) => route.fulfill({ json: {
    items: [], next_cursor: null, inventory_at: null, incomplete: false, can_restore: true,
  } }));
  await page.route("**/api/v1/file-exceptions?*", (route) => route.fulfill({ json: { items: [], next_cursor: null } }));
}
