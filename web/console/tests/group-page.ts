// API giả của trang Nhóm theo khuôn LLD 9.3 mục 23.3 và LLD 9.4 mục 8.4, dùng chung cho groups.spec.ts và
// policy-lists.spec.ts.
import { expect, type Page } from "@playwright/test";
import {
  rootGroupID, type GroupNode, type GroupPolicy, type GroupTree, type Impact, type PolicyVersion, type PolicyVersionDetail, type Setting,
} from "../src/groups/contracts";
import { emptyLists, noAgentVersion } from "./groups";

export const id = (n: number) => `6f1d1c58-4b4e-4c7e-9a3e-${String(n).padStart(12, "0")}`;
export const accounting = id(1), warehouse = id(2), people = id(3), oldStore = id(9);
export const now = "2026-12-28T07:40:00Z"; // 14:40 ở Việt Nam.
export const savedAt = "2026-12-28T07:32:25Z"; // 14:32.
export const digest = (letter: string) => letter.repeat(64);
export const lunch = { mode: "quick" as const, days: [1, 2, 3, 4, 5], time: "12:30" };
export const lunchText = "Quét nhanh, thứ Hai–thứ Sáu, 12:30";
export const sunday = { mode: "full" as const, days: [7], time: "02:00" };
export const inherit: Setting = { value: null, locked: false };
export const outside = { group_id: null, name: null, outside_scope: true };
export const ref = (group_id: string, name: string) => ({ group_id, name, outside_scope: false });
export const root = ref(rootGroupID, "Toàn tổ chức");

export const group = (group_id: string, name: string, parent_id: string | null, machines: number, policy: Partial<GroupNode["policy"]> = {}, has_own_policy = false): GroupNode => ({
  group_id, name, parent_id, revision: 1, created_at: "2026-12-25T07:35:10Z", machines, has_own_policy,
  policy: { applied: machines, pending: 0, slow: 0, failed: 0, unsupported: 0, ...policy }, upgrade: null,
});
export const deletedGroups = [{ group_id: oldStore, name: "Kho cũ", deleted_at: "2026-12-20T02:00:00Z" }];
// Cây của ví dụ ở LLD 9.3 mục 18.
export const exampleTree = (): GroupTree => ({ deleted: deletedGroups, groups: [
  group(rootGroupID, "Toàn tổ chức", null, 0),
  group(accounting, "Kế toán", rootGroupID, 38, { applied: 28, pending: 6, slow: 1, failed: 1, unsupported: 3 }, true),
  group(warehouse, "Kế toán kho", accounting, 4, { applied: 2, pending: 1, failed: 1 }),
  group(people, "Nhân sự", rootGroupID, 12),
] });

export const policy = (change: Partial<GroupPolicy> = {}): GroupPolicy => ({
  version: 0, scan_schedule: inherit, effective: { value: null, source: null, locked_by: null }, ...emptyLists, ...noAgentVersion,
  saved_at: null, saved_by_name: null, ...change,
});
export const inherited = policy({ effective: { value: lunch, source: ref(accounting, "Kế toán"), locked_by: null } });
export const own = (group_id: string, name: string, change: Partial<GroupPolicy> = {}) => policy({
  version: 3, scan_schedule: { value: lunch, locked: false }, effective: { value: lunch, source: ref(group_id, name), locked_by: null },
  saved_at: savedAt, saved_by_name: "hoa", ...change,
});

export type Reply = { status?: number; json: unknown } | "mất mạng";
export type Sent = { method: string; path: string; body: Record<string, unknown> };
export const problem = (status: number, code: string, details: Record<string, unknown> = {}): Reply => ({ status, json: { code, message: "Fixture", request_id: "fixture", ...details } });
export const unavailable = problem(503, "TEMPORARILY_UNAVAILABLE");
export const impact = (change: Partial<Impact> = {}): Impact => ({
  groups: 2, machines: 42, unsupported_machines: 3, losses: [], losses_digest: null, upgrade: null, ...change,
});
export const outcome = (version: number, change: Partial<Impact> = {}): Reply => ({ json: { version, impact: impact(change) } });

// Mở Console với vai trò role. server là trạng thái của API giả, bài thử sửa trực tiếp được giữa chừng:
// - tree, policies, versions: thứ trả cho các lượt đọc. failing: đường dẫn đang lỗi, và câu trả lời thay thế.
// - write: trả lời một lượt ghi, kể cả dry_run. sent: các lượt ghi đã nhận. reads: đường dẫn các lượt đọc.
export async function open(page: Page, { role = "administrator", tree = exampleTree(), policies = {}, versions = [], details = {} }: {
  role?: string;
  tree?: GroupTree;
  policies?: Record<string, GroupPolicy>;
  versions?: PolicyVersion[];
  details?: Record<number, Partial<PolicyVersionDetail>>;
} = {}) {
  const server = {
    tree, versions, details,
    policies: { [rootGroupID]: policy(), [accounting]: own(accounting, "Kế toán"), [warehouse]: inherited, [people]: policy(), ...policies } as Record<string, GroupPolicy>,
    failing: new Map<string, Reply>(),
    write: (_: Sent): Reply => unavailable,
    sent: [] as Sent[],
    reads: [] as string[],
  };
  await page.route("**/api/v1/auth/session", (route) => route.fulfill({ json: {
    user_id: "aaf55c44-85fa-4e20-9ab0-69b04c48350a", username: "hoa", role, password_change_required: false, csrf_token: "a".repeat(43),
    idle_expires_at: "2027-01-01T00:00:00Z", absolute_expires_at: "2027-01-01T12:00:00Z",
  } }));
  await page.route("**/api/v1/auth/session/activity", (route) => route.fulfill({ status: 204 }));
  // Trang Nhóm đọc khoá nâng cấp ngay khi mở (06.21 mục 15). Bài cần khác thì đăng ký route của mình sau lời gọi này.
  await page.route("**/api/v1/agent-versions", (route) => route.fulfill({ json: { versions: [] } }));
  await page.route("**/api/v1/agent-groups**", (route) => route.fallback());
  await page.route(/\/api\/v1\/agent-groups/, (route) => {
    const request = route.request();
    const url = new URL(request.url());
    const path = url.pathname.replace("/api/v1/agent-groups", "");
    const answer = (reply: Reply) => reply === "mất mạng" ? route.abort()
      : route.fulfill(reply.json === null ? { status: 204 } : reply);
    if (request.method() !== "GET") {
      expect(request.headers()["x-csrf-token"]).toBe("a".repeat(43));
      const sent = { method: request.method(), path, body: request.postDataJSON() };
      server.sent.push(sent);
      return answer(server.write(sent));
    }
    server.reads.push(path + url.search);
    const failing = server.failing.get(path);
    if (failing) return answer(failing);
    if (path === "/tree") return answer({ json: server.tree });
    const [, groupID, , , version] = path.split("/");
    if (version) return answer({ json: {
      // Mặc định là phiên bản do bản cũ lưu: không nói gì về hai danh sách.
      scan_exclusions: null, app_blocks: null, previous_scan_exclusions: null, previous_app_blocks: null,
      agent_version: null, previous_agent_version: null,
      ...server.versions.find((item) => item.version === Number(version)), ...server.details[Number(version)],
    } });
    if (path.endsWith("/versions")) {
      const before = Number(url.searchParams.get("before_version") ?? Infinity), limit = Number(url.searchParams.get("limit"));
      const older = server.versions.filter((item) => item.version < before);
      return answer({ json: { items: older.slice(0, limit), has_more: older.length > limit } });
    }
    return answer({ json: server.policies[groupID!] });
  });
  return server;
}

export const tree = (page: Page) => page.getByRole("navigation", { name: "Cây nhóm" });
export const schedule = (page: Page) => page.getByRole("region", { name: "Lịch quét" });
export const history = (page: Page) => page.getByRole("region", { name: "Lịch sử" });
export const saveDialog = (page: Page, name = "Kế toán kho") => page.getByRole("dialog", { name: `Lưu lịch quét của ${name}?` });
export const row = (page: Page, name: string) => tree(page).getByRole("listitem").filter({ has: page.getByRole("link", { name, exact: true }) }).last();
