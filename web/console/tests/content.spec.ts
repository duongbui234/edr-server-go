// Phát hành bộ nhận diện trên trang Gói cập nhật và bộ nhận diện của Máy trên trang Máy (06.20 mục 28 và 33), với API giả.
import { fileURLToPath } from "node:url";
import { expect, test, type Page } from "@playwright/test";
import type { CurrentMachine, MachineDetail } from "../src/machines/contracts";
import type { ContentRelease, ContentRollout } from "../src/packages/content-contracts";
import { emptyLists, groupNode, noAgentVersion, rootGroup, serveQuarantine, serveTree } from "./groups";

test.use({ timezoneId: "Asia/Ho_Chi_Minh" });

const at = "2026-12-30T01:00:00.000Z"; // 08:00 ở Việt Nam.
const accounting = groupNode("e0b8d3dd-70af-43d1-a947-2e649ff431fa", "Kế toán");

const stored = (version: string) => ({
  id: `8f14e45f-ceea-467f-a0f4-${version.replaceAll(".", "").padStart(12, "0")}`, kind: "content", name: "", title: "", version,
  min_server_version: "0.6.0", released_at: at, file_count: 100, total_bytes: 300 * 1024 ** 2, manifest_sha256: "ab".repeat(32),
  key_ids: ["0123456789abcdef"], imported_by_name: "quan-tri", imported_at: at, state: "available", rule_review: "", rule_problems: [],
  rule_problem_count: 0, uses: [] as string[], remove_error: "",
});
const store = {
  server_version: "0.6.0", free_bytes: 8 * 1024 ** 3, min_free_bytes: 1024 ** 3, packages: [stored("1.2.0"), stored("1.1.0"), stored("1.0.0")],
  trusted_keys: ["agent", "content", "rules"].map((kind) => ({ kind, key_ids: ["0123456789abcdef"], rejected_files: [] })), uploads: [],
  rules_synced_at: at, rules_overdue: false, catalog_synced_at: at, catalog_overdue: false,
};
const release = (version: string, change: Partial<ContentRelease> = {}): ContentRelease => ({
  release_id: `7c9e6679-7425-40de-944b-${version.replaceAll(".", "").padStart(12, "0")}`, version, origin: "release", stage: "released",
  available: true, started_at: at, started_by_name: "quan-tri", reason: null, trial_group: null, trial_hours: 0, held_at: null,
  paused_reason: null, paused_at: null, released_at: at, ended_reason: null, ended_at: null, ended_note: null, bad: false, machines: 1000, loaded: 940, failed: 2,
  clock_from: null, release_due_at: null, hold_due_at: null, held_reason: null, not_retrying: 0, quarantined_files: 0, unreviewed_lost: 0, silent: 0, waiting_for: null, unreviewed_failures: 0, unreviewed_files: 0,
  ...change,
});
const rollout = (change: Partial<ContentRollout> = {}): ContentRollout => ({
  revision: 7, trial: null, released: release("1.1.0"), previous: release("1.0.0", { stage: "previous", machines: 0, loaded: 0, failed: 0 }),
  trial_group: null, trial_hours: 4, trial_group_machines: 0, newest_version: null, newest_imported_at: null, import_overdue: false, ...change,
});

async function session(page: Page, role: string) {
  await page.route("**/api/v1/auth/session", (route) => route.fulfill({ json: {
    user_id: "aaf55c44-85fa-4e20-9ab0-69b04c48350a", username: "hoa", role, password_change_required: false, csrf_token: "a".repeat(43),
    idle_expires_at: "2027-01-01T00:00:00Z", absolute_expires_at: "2027-01-01T12:00:00Z",
  } }));
  await page.route("**/api/v1/auth/session/activity", (route) => route.fulfill({ status: 204 }));
}

// API giả của trang Gói cập nhật. server đổi được giữa chừng; posts là thân mỗi lần bấm; answers là câu trả lời cho các lần bấm kế
// tiếp, hết thì nhận và đưa bản được bấm lên.
async function servePackages(page: Page, role: string, change: Partial<ContentRollout> = {}) {
  const server = {
    rollout: rollout(change) as ContentRollout | null,
    history: [release("1.1.0"), release("1.0.0", { stage: "previous", machines: 0, loaded: 0, failed: 0 })],
    posts: [] as { path: string; body: object }[],
    answers: [] as { status: number; code: string }[],
  };
  await session(page, role);
  await page.route("**/api/v1/packages", (route) => route.fulfill({ json: store }));
  // Trang Gói cũng đọc tình hình nâng cấp Agent (06.21 mục 15); phần đó có bài riêng ở agent-upgrades.spec.ts.
  await page.route("**/api/v1/agent-versions", (route) => route.fulfill({ json: { versions: [] } }));
  await page.route("**/api/v1/content-rollout",(route) => server.rollout ? route.fulfill({ json: server.rollout })
    : route.fulfill({ status: 503, json: { code: "TEMPORARILY_UNAVAILABLE" } }));
  await page.route(/\/api\/v1\/content-releases(\?|$)/, (route) => route.fulfill({ json: { items: server.history, next_cursor: null } }));
  await page.route(/\/api\/v1\/content-rollout\/release(-now)?$/, async (route) => {
    const body = route.request().postDataJSON() as { version: string };
    server.posts.push({ path: new URL(route.request().url()).pathname, body });
    const answer = server.answers.shift();
    if (answer) {
      server.rollout = { ...server.rollout!, revision: server.rollout!.revision + 1 };
      return route.fulfill({ status: answer.status, json: { code: answer.code } });
    }
    server.rollout = { ...server.rollout!, revision: server.rollout!.revision + 1, released: release(body.version, { loaded: 0, failed: 0 }),
      previous: release("1.1.0", { stage: "previous", machines: 0, loaded: 0, failed: 0 }) };
    return route.fulfill({ json: server.rollout });
  });
  return server;
}

const section = (page: Page) => page.getByRole("region", { name: "Bộ nhận diện" });
const row = (page: Page, version: string) => section(page).getByRole("row").filter({ has: page.getByRole("cell", { name: version, exact: true }) });

test("Administrator thấy tình hình, trạng thái từng bản, và phát hành bản mới sau khi đọc câu nhắc", async ({ page }) => {
  const server = await servePackages(page, "administrator");
  await page.goto("/packages");
  await expect(section(page)).toContainText("Đang phát hành 1.1.0 từ 08:00 30/12. 940 trên 1.000 Máy đã nạp, 2 Máy lỗi.");
  await expect(section(page)).toContainText("Bản trước: 1.0.0.");
  await expect(section(page)).toContainText("Chưa chọn nhóm thử nên bản mới sẽ ra thẳng mọi Máy.");
  await expect(row(page, "1.1.0")).toContainText("Đang phát hành");
  await expect(row(page, "1.1.0")).toContainText("940/1.000");
  await expect(row(page, "1.0.0")).toContainText("Bản trước");
  await expect(row(page, "1.2.0")).toContainText("Trong kho");
  // Chỉ bản cao hơn bản đang phát hành có nút phát hành.
  await expect(section(page).getByRole("button", { name: /^Phát hành( ngay)? Bộ nhận diện/ })).toHaveCount(2);

  await page.getByRole("button", { name: "Phát hành Bộ nhận diện 1.2.0", exact: true }).click();
  const dialog = page.getByRole("dialog", { name: "Phát hành Bộ nhận diện 1.2.0?" });
  await expect(dialog).toContainText("Chưa chọn nhóm thử nên bản mới sẽ ra thẳng mọi Máy.");
  await dialog.getByRole("button", { name: "Phát hành", exact: true }).click();
  await expect(dialog).toHaveCount(0);
  await expect(section(page).getByRole("status")).toHaveText("Đã phát hành Bộ nhận diện 1.2.0 tới mọi Máy.");
  await expect(row(page, "1.2.0")).toContainText("Đang phát hành");
  expect(server.posts).toEqual([{ path: "/api/v1/content-rollout/release", body: { version: "1.2.0", revision: 7, confirm_bad: false } }]);
});

test("tình hình đổi giữa chừng thì tải lại rồi bấm; bản từng bị đánh dấu lỗi phải xác nhận thêm", async ({ page }) => {
  const server = await servePackages(page, "administrator");
  server.history.unshift(release("1.2.0", { stage: "ended", bad: true, ended_reason: "dropped", ended_at: at, ended_note: "bắt nhầm phần mềm kế toán" }));
  server.answers = [{ status: 409, code: "ROLLOUT_CHANGED" }, { status: 409, code: "RELEASE_MARKED_BAD" }];
  await page.goto("/packages");
  await expect(row(page, "1.2.0")).toContainText("Đã đánh dấu lỗi");
  await page.getByRole("button", { name: "Phát hành Bộ nhận diện 1.2.0", exact: true }).click();
  const dialog = page.getByRole("dialog", { name: "Phát hành Bộ nhận diện 1.2.0?" });

  await dialog.getByRole("button", { name: "Phát hành", exact: true }).click();
  await expect(dialog.getByRole("alert")).toHaveText("Tình hình vừa đổi, xem lại rồi bấm.");
  await dialog.getByRole("button", { name: "Phát hành", exact: true }).click();
  await expect(dialog.getByRole("alert")).toHaveText("1.2.0 từng bị đánh dấu lỗi lúc 08:00 30/12: bắt nhầm phần mềm kế toán. Vẫn phát hành?");
  await dialog.getByRole("button", { name: "Vẫn phát hành" }).click();
  await expect(dialog).toHaveCount(0);
  expect(server.posts.map(({ body }) => body)).toEqual([
    { version: "1.2.0", revision: 7, confirm_bad: false },
    { version: "1.2.0", revision: 8, confirm_bad: false }, // Lần bấm sau mang tình hình vừa tải lại.
    { version: "1.2.0", revision: 9, confirm_bad: true },
  ]);
});

test("Administrator chọn nhóm thử; trang cũ bị từ chối thì tải lại rồi bấm, và nút phát hành nói bản sẽ vào đâu", async ({ page }) => {
  const server = await servePackages(page, "administrator");
  await serveTree(page, [rootGroup, accounting]);
  const saved: object[] = [];
  await page.route("**/api/v1/content-rollout/trial", (route) => {
    const body = route.request().postDataJSON() as { group_id: string; hours: number };
    saved.push(body);
    if (saved.length === 1) {
      server.rollout = { ...server.rollout!, revision: 8 };
      return route.fulfill({ status: 409, json: { code: "ROLLOUT_CHANGED" } });
    }
    server.rollout = { ...server.rollout!, revision: 9, trial_group: { group_id: body.group_id, name: "Kế toán" }, trial_hours: body.hours,
      trial_group_machines: 10 };
    return route.fulfill({ json: server.rollout });
  });
  await page.goto("/packages");
  await page.getByRole("button", { name: "Chọn nhóm thử" }).click();
  const dialog = page.getByRole("dialog", { name: "Nhóm thử bộ nhận diện" });
  const select = dialog.getByLabel("Nhóm thử");
  await expect(select.locator("option")).toHaveText(["Không thử, ra thẳng mọi Máy", /Kế toán/]); // Không có nhóm gốc.
  await select.selectOption(accounting.group_id);
  await dialog.getByLabel("Số giờ thử").fill("73");
  await dialog.getByRole("button", { name: "Lưu" }).click();
  await expect(dialog).toContainText("Nhiều nhất 72 giờ.");
  expect(saved).toEqual([]);
  await dialog.getByLabel("Số giờ thử").fill("24");
  await dialog.getByRole("button", { name: "Lưu" }).click();
  await expect(dialog.getByRole("alert")).toHaveText("Tình hình vừa đổi, xem lại rồi bấm.");
  await dialog.getByRole("button", { name: "Lưu" }).click();
  await expect(dialog).toHaveCount(0);
  expect(saved).toEqual([{ group_id: accounting.group_id, hours: 24, revision: 7 }, { group_id: accounting.group_id, hours: 24, revision: 8 }]);
  await expect(section(page)).toContainText("Nhóm thử cho lần phát hành kế tiếp: Kế toán, 24 giờ.");
  await page.getByRole("button", { name: "Phát hành Bộ nhận diện 1.2.0", exact: true }).click();
  await expect(page.getByRole("dialog", { name: "Phát hành Bộ nhận diện 1.2.0?" }))
    .toContainText("Bản này vào nhóm thử Kế toán, 10 Máy. Ổn thì tự ra mọi Máy sau 24 giờ, tính từ lúc Máy đầu tiên nạp xong.");
});

test("Phát hành ngay bắt buộc ghi lý do, làm được bằng bàn phím", async ({ page }) => {
  const server = await servePackages(page, "administrator");
  await page.goto("/packages");
  const button = page.getByRole("button", { name: "Phát hành ngay Bộ nhận diện 1.2.0" });
  await button.focus();
  await page.keyboard.press("Enter");
  const dialog = page.getByRole("dialog", { name: "Phát hành ngay Bộ nhận diện 1.2.0?" });
  await expect(dialog).toContainText("Bản này chưa qua nhóm thử. Phát hành ngay đưa nó tới mọi Máy.");
  await dialog.getByRole("button", { name: "Phát hành ngay" }).click();
  await expect(dialog.getByLabel("Lý do")).toHaveAttribute("aria-invalid", "true");
  await expect(dialog).toContainText("Ghi lý do ít nhất 10 ký tự.");
  expect(server.posts).toEqual([]);

  await dialog.getByLabel("Lý do").fill("  sửa gấp lỗi bắt nhầm  ");
  await dialog.getByLabel("Lý do").press("Enter");
  await expect(dialog).toHaveCount(0);
  expect(server.posts).toEqual([{ path: "/api/v1/content-rollout/release-now",
    body: { version: "1.2.0", revision: 7, confirm_bad: false, reason: "sửa gấp lỗi bắt nhầm" } }]);
});

test("Read only thấy số và lịch sử, lọc Máy của một lần phát hành, không thấy nút phát hành", async ({ page }) => {
  await servePackages(page, "read_only");
  const queries: string[] = [];
  await page.route(/\/api\/v1\/content-releases\/[0-9a-f-]{36}\/machines/, (route) => {
    const query = new URL(route.request().url()).search;
    queries.push(query);
    const failed = { machine_id: "5d2f8b34-7c1a-4e96-b0d3-000000000001", hostname: "KT-01", group: { group_id: accounting.group_id, name: "Kế toán" },
      state: "failed", failure: "storage", detail: "<b>đĩa C đầy</b>", changed_at: at, gone: false, crashes: 1,
      quarantined_files: 0, unsure_reason: null, reported_at: null };
    const loaded = { ...failed, machine_id: "5d2f8b34-7c1a-4e96-b0d3-000000000002", hostname: "KT-02", state: "loaded", failure: null,
      detail: null, gone: true, crashes: 0 };
    return route.fulfill({ json: { items: query ? [failed] : [failed, loaded], next_cursor: null, outside_scope: 3 } });
  });
  await page.goto("/packages");
  await expect(section(page)).toContainText("940 trên 1.000 Máy đã nạp, 2 Máy lỗi.");
  await expect(section(page).getByRole("button", { name: /^Phát hành/ })).toHaveCount(0);
  await expect(section(page).getByRole("button", { name: /^Lịch sử/ })).toHaveCount(2);

  await page.getByRole("button", { name: "Lịch sử phát hành Bộ nhận diện 1.1.0" }).click();
  const dialog = page.getByRole("dialog", { name: "Lịch sử phát hành Bộ nhận diện 1.1.0" });
  await dialog.getByRole("button", { name: "Xem Máy của lần Phát hành lúc 08:00 30/12" }).click();
  const machines = dialog.getByRole("group", { name: "Máy của lần phát hành" });
  await expect(machines).toContainText("Máy hết chỗ hoặc không ghi được đĩa");
  await expect(machines).toContainText("Agent giải thích: <b>đĩa C đầy</b>"); // Lời của Agent hiện như chữ thường.
  await expect(machines).toContainText("Chết đột ngột 1 lần khi chạy bản này");
  await expect(machines).toContainText("Bản cài này đã gỡ, đã cài lại hoặc đã rời nhóm thử");
  await expect(dialog).toContainText("Và 3 Máy ngoài phạm vi của bạn.");
  await dialog.getByLabel("Lọc Máy").selectOption("failed");
  await expect(machines.getByRole("row")).toHaveCount(2);
  expect(queries).toEqual(["", "?state=failed"]);
});

test("không đọc được tình hình thì nói và cho thử lại, bảng gói vẫn dùng được; màn hẹp không vỡ, không lỗi trợ năng", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  const server = await servePackages(page, "administrator");
  server.rollout = null;
  await page.goto("/packages");
  await expect(section(page).getByRole("alert")).toContainText("Chưa đọc được tình hình phát hành bộ nhận diện.");
  await expect(row(page, "1.2.0")).toBeVisible();
  server.rollout = rollout();
  await page.getByRole("button", { name: "Thử lại tình hình phát hành" }).click();
  await expect(section(page)).toContainText("Đang phát hành 1.1.0");
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  await page.addScriptTag({ path: fileURLToPath(import.meta.resolve("axe-core/axe.min.js")) });
  const violations = await page.evaluate(async () => {
    const { axe } = window as unknown as { axe: { run: (context: string, options: object) => Promise<{ violations: { id: string; nodes: { html: string }[] }[] }> } };
    const result = await axe.run("#main-content", { runOnly: ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa"] });
    return result.violations.map(({ id, nodes }) => `${id}: ${nodes.map(({ html }) => html).join(" ")}`);
  });
  expect(violations).toEqual([]);
});

test("trang Máy: cột Bộ nhận diện, lọc theo trạng thái và mục trong ngăn chi tiết", async ({ page }) => {
  const machine = (n: number, content: CurrentMachine["content"]): CurrentMachine => ({
    machine_id: `5d2f8b34-7c1a-4e96-b0d3-${String(n).padStart(12, "0")}`, agent_id: `0b9e6c1e-52a0-4c58-8a53-${String(n).padStart(12, "0")}`,
    identity_status: "verified", hostname: `KT-0${n}`, group_id: accounting.group_id, agent_version: "1.0.0", connection: "online",
    lifecycle: "active", last_seen_at: at, policy_state: "applied", policy_slow: false, upgrade: null, content, protection: null,
  });
  const content = (change: Partial<NonNullable<CurrentMachine["content"]>>): NonNullable<CurrentMachine["content"]> => ({
    version: "1.1.0", state: "current", expected: "1.1.0", failure: null, detail: null, overdue: false, in_trial: false, reported_at: at, ...change,
  });
  const machines = [
    machine(1, content({})),
    machine(2, content({ version: "1.0.0", state: "failed", failure: "engine", detail: "tệp mẫu bị từ chối" })),
    machine(3, content({ version: null, state: "unsupported", reported_at: null })),
  ];
  const queries: string[] = [];
  await session(page, "read_only");
  await page.route("**/api/v1/commands?*", (route) => route.fulfill({ json: { items: [], next_cursor: null } }));
  await page.route("**/api/v1/agent-groups/*/policy", (route) => route.fulfill({ json: {
    version: 0, scan_schedule: { value: null, locked: false }, effective: { value: null, source: null, locked_by: null }, ...emptyLists, ...noAgentVersion,
    saved_at: null, saved_by_name: null,
  } }));
  await serveQuarantine(page);
  await serveTree(page, [rootGroup, accounting]);
  await page.route(/\/api\/v1\/machines(?:\?|$)/, (route) => {
    queries.push(new URL(route.request().url()).search);
    return route.fulfill({ json: { items: machines, next_cursor: null } });
  });
  await page.route(/\/api\/v1\/machines\/[0-9a-f-]{36}$/, (route) => {
    const found = machines.find(({ machine_id }) => route.request().url().endsWith(machine_id))!;
    const detail: MachineDetail = { ...found, os_version: "Windows 11 Pro", connection_ip: null, session_opened_at: at, certificate: null,
      uninstall_secret_status: "stored", supports_scan: true, last_scan: null, policy: [], installations: [] };
    return route.fulfill({ json: detail });
  });
  await page.goto("/machines?content_state=failed"); // Địa chỉ mang bộ lọc, để trang khác dẫn sang được.
  const region = page.getByRole("region", { name: "Danh sách Máy" });
  await expect(page.getByLabel("Bộ nhận diện", { exact: true })).toHaveValue("failed");
  await expect(region.locator("tbody tr").locator("td:nth-child(9)")).toHaveText([
    "1.1.0Đang dùng bản đang phát hành", "1.0.0Không nạp được bản mới", "Agent chưa hỗ trợ",
  ]);
  expect(queries).toEqual(["?content_state=failed"]);
  expect(await page.getByLabel("Bộ nhận diện", { exact: true }).locator("option").allInnerTexts()).toEqual([
    "Tất cả trạng thái", "Đang dùng bản đang phát hành", "Cao hơn bản đang phát hành", "Bản cũ", "Đang dùng bản đã bị rút",
    "Không nạp được bản mới", "Agent chưa hỗ trợ", "Chưa biết", "Chưa phát hành bộ nhận diện nào",
  ]);

  await region.getByRole("button", { name: "KT-02" }).click();
  const panel = page.getByRole("dialog", { name: "KT-02" }).locator("section")
    .filter({ has: page.getByRole("heading", { level: 3, name: "Bộ nhận diện", exact: true }) });
  await expect(panel).toContainText("Bản đang chạy1.0.0");
  await expect(panel).toContainText("Bản để so1.1.0");
  await expect(panel).toContainText("Lý do: Công cụ quét không nhận bộ nhận diện này, hoặc nạp quá 10 phút chưa xong; Máy vẫn dùng bản cũ.");
  await expect(panel).toContainText("tệp mẫu bị từ chối");
});

// Bản đang thử bị giữ lại: 1 Máy lỗi, 11 tệp bị cách ly, 9 Máy đã gỡ, 2 Máy không thử lại.
const heldTrial = (change: Partial<ContentRelease> = {}) => release("1.2.0", {
  stage: "trial", trial_group: { group_id: accounting.group_id, name: "Kế toán" }, trial_hours: 4, released_at: null, machines: 10, loaded: 8,
  failed: 2, not_retrying: 2, held_at: at, held_reason: "load_failed", unreviewed_failures: 1, unreviewed_files: 11, unreviewed_lost: 9,
  quarantined_files: 11, ...change,
});

// Trả lời hai nút của bản bị giữ, đúng đường của API Gateway (internal/identityaccess/routes.go). answers như ở servePackages.
async function serveDecisions(page: Page, server: Awaited<ReturnType<typeof servePackages>>, after: () => Partial<ContentRollout>) {
  await page.route(/\/api\/v1\/content-releases\/[0-9a-f-]{36}\/(continue|drop)$/, (route) => {
    server.posts.push({ path: new URL(route.request().url()).pathname, body: route.request().postDataJSON() as object });
    const answer = server.answers.shift();
    if (answer) {
      server.rollout = { ...server.rollout!, ...after() };
      return route.fulfill({ status: answer.status, json: { code: answer.code } });
    }
    server.rollout = { ...server.rollout!, revision: server.rollout!.revision + 1,
      trial: route.request().url().endsWith("/drop") ? null : heldTrial({ held_at: null, held_reason: null }) };
    return route.fulfill({ json: server.rollout });
  });
}

const banner = (page: Page) => page.getByRole("region", { name: "1.2.0 đang bị giữ lại" });
const trialPath = `/api/v1/content-releases/${heldTrial().release_id}`;

test("bản bị giữ: dải cảnh báo nói lý do; Cho đi tiếp nói cái gì được cho qua, tình hình xấu đi thì phải xem lại", async ({ page }) => {
  const server = await servePackages(page, "administrator", { trial: heldTrial() });
  await serveDecisions(page, server, () => ({ trial: heldTrial({ unreviewed_failures: 6 }) }));
  server.answers = [{ status: 409, code: "ROLLOUT_CHANGED" }];
  await page.goto("/packages");
  await expect(banner(page)).toContainText("Lý do: 1 Máy thử không nạp được bản này. Không Máy nào ngoài nhóm thử nhận bản này.");
  await expect(banner(page)).toContainText("9 Máy đã bị gỡ, cài lại hoặc rời nhóm thử khi chưa ổn.");
  await banner(page).getByRole("button", { name: "Cho đi tiếp" }).click();
  const dialog = page.getByRole("dialog", { name: "Cho 1.2.0 đi tiếp?" });
  await expect(dialog).toContainText("1 Máy lỗi và 11 tệp bị cách ly sẽ được cho qua. Các Máy thử còn lại chạy tiếp.");
  await expect(dialog).toContainText("Có thể chính bản này làm hỏng chúng. Bấm tiếp là bỏ qua 9 Máy đó.");
  await expect(dialog).toContainText("2 Máy đã chết hoặc không trả lời ba lần vì bản này: chúng không thử lại");
  await expect(dialog).not.toContainText("Không còn Máy thử nào chạy bản này");

  await dialog.getByRole("button", { name: "Cho đi tiếp" }).click();
  await expect(dialog.getByRole("alert")).toHaveText("Vừa có thêm 5 Máy lỗi. Xem lại rồi bấm.");
  await expect(dialog).toContainText("6 Máy lỗi và 11 tệp bị cách ly sẽ được cho qua.");
  await dialog.getByRole("button", { name: "Cho đi tiếp" }).click();
  await expect(dialog).toHaveCount(0);
  await expect(banner(page)).toHaveCount(0);
  expect(server.posts).toEqual([
    { path: `${trialPath}/continue`, body: { revision: 7, failures_seen: 1, files_seen: 11, lost_seen: 9 } },
    { path: `${trialPath}/continue`, body: { revision: 7, failures_seen: 6, files_seen: 11, lost_seen: 9 } },
  ]);
});

test("Bỏ bản này nói Máy thử về đâu và gửi lời để lại; Phát hành ngay nói vì sao bản đang bị giữ", async ({ page }) => {
  const server = await servePackages(page, "administrator", { trial: heldTrial({ held_reason: "quarantine" }) });
  await serveDecisions(page, server, () => ({}));
  await page.goto("/packages");
  await banner(page).getByRole("button", { name: "Phát hành ngay", exact: true }).click();
  const now = page.getByRole("dialog", { name: "Phát hành ngay Bộ nhận diện 1.2.0?" });
  await expect(now).toContainText("Bản này đang bị giữ lại vì 11 tệp bị cách ly trên Máy thử trong lúc thử.");
  await now.getByRole("button", { name: "Thôi" }).click();

  await banner(page).getByRole("button", { name: "Bỏ bản này" }).click();
  const dialog = page.getByRole("dialog", { name: "Bỏ bản 1.2.0?" });
  await expect(dialog).toContainText("8 Máy thử đang dùng bản này sẽ rời nó, về bản trước còn trên đĩa của từng Máy hoặc 1.1.0.");
  await dialog.getByLabel("Lời để lại (không bắt buộc)").fill("  bắt nhầm phần mềm kế toán ");
  await dialog.getByRole("button", { name: "Bỏ bản này" }).click();
  await expect(dialog).toHaveCount(0);
  await expect(section(page).getByRole("status")).toHaveText("Đã bỏ bản 1.2.0.");
  expect(server.posts).toEqual([{ path: `${trialPath}/drop`, body: { revision: 7, reason: "bắt nhầm phần mềm kế toán" } }]);
});

test("Read only thấy bản bị giữ không có nút, mở được đúng loại Máy; màn hẹp không lỗi trợ năng", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  const server = await servePackages(page, "read_only", { trial: heldTrial({ held_reason: "silent", silent: 9 }) });
  server.history.unshift(heldTrial({ held_reason: "silent", silent: 9 }));
  const queries: string[] = [];
  await page.route(/\/api\/v1\/content-releases\/[0-9a-f-]{36}\/machines/, (route) => {
    queries.push(new URL(route.request().url()).search);
    const lost = { machine_id: "5d2f8b34-7c1a-4e96-b0d3-000000000001", hostname: "KT-01", group: null, state: "silent", failure: null,
      detail: null, changed_at: at, gone: true, crashes: 0, quarantined_files: 3, unsure_reason: "silent", reported_at: at };
    return route.fulfill({ json: { items: [lost], next_cursor: null, outside_scope: 0 } });
  });
  await page.goto("/packages");
  await expect(banner(page)).toContainText("9 trên 10 Máy thử chưa ổn");
  await expect(banner(page).getByRole("button", { name: /Cho đi tiếp|Bỏ bản này|Phát hành ngay/ })).toHaveCount(0);

  await banner(page).getByRole("button", { name: "Xem Máy đã gỡ hoặc rời nhóm" }).click();
  const dialog = page.getByRole("dialog", { name: "Lịch sử phát hành Bộ nhận diện 1.2.0" });
  await expect(dialog.getByLabel("Lọc Máy")).toHaveValue("lost");
  const machines = dialog.getByRole("group", { name: "Máy của lần phát hành" });
  await expect(machines).toContainText("Không báo về từ 08:00 30/12");
  await expect(machines).toContainText("3 tệp bị cách ly");
  expect(queries).toEqual(["?state=lost"]);
  await dialog.getByRole("button", { name: "Đóng" }).click();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  await page.addScriptTag({ path: fileURLToPath(import.meta.resolve("axe-core/axe.min.js")) });
  const violations = await page.evaluate(async () => {
    const { axe } = window as unknown as { axe: { run: (context: string, options: object) => Promise<{ violations: { id: string; nodes: { html: string }[] }[] }> } };
    const result = await axe.run("#main-content", { runOnly: ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa"] });
    return result.violations.map(({ id, nodes }) => `${id}: ${nodes.map(({ html }) => html).join(" ")}`);
  });
  expect(violations).toEqual([]);
});

// Ba đường của Tạm dừng, Chạy tiếp, Quay lại (internal/apigateway/content_rollout.go), đổi tình hình như server.
async function serveOperate(page: Page, server: Awaited<ReturnType<typeof servePackages>>) {
  await page.route(/\/api\/v1\/content-releases\/[0-9a-f-]{36}\/(pause|resume|return)$/, async (route) => {
    const path = new URL(route.request().url()).pathname;
    server.posts.push({ path, body: route.request().postDataJSON() as object });
    const answer = server.answers.shift();
    const before = server.rollout!;
    if (answer) {
      server.rollout = { ...before, revision: before.revision + 1 };
      return route.fulfill({ status: answer.status, json: { code: answer.code } });
    }
    const released = before.released!;
    server.rollout = { ...before, revision: before.revision + 1,
      ...(path.endsWith("/pause") && { released: { ...released, paused_at: at, paused_reason: "manual" } }),
      ...(path.endsWith("/resume") && { released: { ...released, paused_at: null, paused_reason: null } }),
      ...(path.endsWith("/return") && { released: release("1.0.0", { origin: "return" }), previous: null }) };
    return route.fulfill({ json: server.rollout });
  });
}

const releasedID = release("1.1.0").release_id;

test("Administrator tạm dừng rồi chạy tiếp bản đang phát hành", async ({ page }) => {
  const server = await servePackages(page, "administrator");
  await serveOperate(page, server);
  await page.goto("/packages");
  await page.getByRole("button", { name: "Tạm dừng 1.1.0" }).click();
  await expect(section(page)).toContainText("1.1.0 đang tạm dừng: 60 Máy chưa nhận được giao 1.0.0.");
  await expect(row(page, "1.1.0")).toContainText("Đang phát hành, đang tạm dừng");
  await page.getByRole("button", { name: "Chạy tiếp 1.1.0" }).click();
  await expect(page.getByRole("button", { name: "Tạm dừng 1.1.0" })).toBeVisible();
  expect(server.posts).toEqual([
    { path: `/api/v1/content-releases/${releasedID}/pause`, body: {} },
    { path: `/api/v1/content-releases/${releasedID}/resume`, body: { revision: 8 } },
  ]);
});

test("Quay lại bản trước nói rõ tệp cách ly không tự về, bắt ghi lý do, rồi hết bản trước thì nút tắt kèm lý do", async ({ page }) => {
  const server = await servePackages(page, "administrator");
  await serveOperate(page, server);
  server.answers = [{ status: 409, code: "ROLLOUT_CHANGED" }];
  await page.goto("/packages");
  await page.getByRole("button", { name: "Quay lại bản trước" }).click();
  const dialog = page.getByRole("dialog", { name: "Quay lại bản trước?" });
  await expect(dialog).toContainText("Mọi Máy về 1.0.0. Tệp đã bị cách ly nhầm không tự trở về: mở từng Máy để khôi phục.");
  await expect(dialog.getByRole("button", { name: "Máy có tệp bị cách ly trong lúc thử" })).toBeVisible();
  await expect(dialog.getByRole("link", { name: "Sự kiện khắc phục tệp từ lúc bản này ra mọi Máy" }))
    .toHaveAttribute("href", "/events?class_uid=7002&from=2026-12-30T01%3A00%3A00.000Z");
  await dialog.getByRole("button", { name: "Quay lại", exact: true }).click();
  await expect(dialog.getByLabel("Lý do")).toHaveAttribute("aria-invalid", "true");
  expect(server.posts).toEqual([]);

  await dialog.getByLabel("Lý do").fill("bắt nhầm phần mềm kế toán");
  await dialog.getByRole("button", { name: "Quay lại", exact: true }).click();
  await expect(dialog.getByRole("alert")).toHaveText("Tình hình vừa đổi, xem lại rồi bấm.");
  await dialog.getByRole("button", { name: "Quay lại", exact: true }).click();
  await expect(dialog).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Quay lại bản trước" })).toBeDisabled();
  await expect(page.getByRole("button", { name: "Quay lại bản trước" }))
    .toHaveAccessibleDescription("Chưa có bản trước. Muốn chặn Máy chưa nhận thì bấm Tạm dừng.");
  expect(server.posts).toEqual([7, 8].map((revision) => (
    { path: `/api/v1/content-releases/${releasedID}/return`, body: { revision, reason: "bắt nhầm phần mềm kế toán" } })));
});

test("Read only không thấy ba nút của bản đã ra", async ({ page }) => {
  await servePackages(page, "read_only");
  await page.goto("/packages");
  await expect(section(page)).toContainText("Đang phát hành 1.1.0");
  await expect(section(page).getByRole("button", { name: /^(Tạm dừng|Chạy tiếp|Quay lại)/ })).toHaveCount(0);
});
