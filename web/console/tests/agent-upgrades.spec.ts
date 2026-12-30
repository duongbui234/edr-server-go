// Ngừng, Máy lỗi và khoá sau khôi phục trên trang Gói cập nhật và trang Nhóm (06.21 mục 15), với API giả theo khuôn mục 12.4.
import { fileURLToPath } from "node:url";
import { expect, test, type Page, type Route } from "@playwright/test";
import { accounting, open as openGroups, outcome, own, ref, root } from "./group-page";

test.use({ timezoneId: "Asia/Ho_Chi_Minh" });

const now = "2026-12-30T08:00:00Z"; // 15:00 ở Việt Nam.
const haltID = "7a2e0c11-0b1d-4a53-8d0f-2f6f8f1c9b22";
const lockID = "0b6f9d55-7c1e-4e0b-9f0a-6a2f3b1d8c11";
const digest = "ab".repeat(32);
const machine = (n: number) => `6f1d1c58-4b4e-4c7e-9a3e-${String(n).padStart(12, "0")}`;

const counts = (on_target: number, waiting: number, failed: number) => ({
  on_target, waiting, downloading: 0, restarting: 0, failed, higher: 0, unsupported: 0,
});
const summary = (version: string, change: object = {}) => ({
  version, available: true, groups: 0, counts: null as object | null, recent_failed: 0, recent_tried: 0, halt: null as object | null,
  resumed_at: null, resumed_by_name: null, ...change,
});
const halt = { halt_id: haltID, halted_at: "2026-12-29T16:40:00Z", failed: 9, tried: 40 }; // 23:40 29/12 ở Việt Nam.
const halted = summary("1.2.0", { groups: 2, counts: counts(3, 28, 9), recent_failed: 9, recent_tried: 40, halt });
const removed = summary("1.0.9", { available: false, groups: 1, counts: counts(0, 1, 5), recent_failed: 5, recent_tried: 5, halt: { ...halt, failed: 5, tried: 5 } });

const failure = (n: number, change: object = {}) => ({
  machine_id: machine(n), agent_id: machine(100 + n), hostname: `PC-${n}`, group: ref(accounting, "Kế toán"), from_version: "1.1.0",
  reason: "start_failed", detail: "thoát mã 3", failed_at: "2026-12-29T16:30:00Z", retryable: true, ...change,
});
const failures = { items: [failure(1), failure(2, { reason: "silent", detail: null, from_version: null, retryable: false })], next_cursor: null, outside_scope: 3 };

const target = (version: string, change: object = {}) => ({
  version, groups: [root], upgrade: 38, downgrade: 2, unseen: 4, failed: 9, blocked: "halted" as string | null, ...change,
});
const lock = (change: object = {}) => ({ lock_id: lockID, locked_at: "2026-12-30T07:05:00Z", targets: [target("1.2.0")], targets_digest: digest, ...change });

const stored = (version: string) => ({
  id: machine(900) + version, kind: "agent", name: "", title: "", version, min_server_version: "0.6.0", released_at: "2026-12-01T02:00:00.000Z",
  file_count: 2, total_bytes: 48 * 1024 ** 2, manifest_sha256: "ab".repeat(32), key_ids: ["0123456789abcdef"], imported_by_name: "quan-tri",
  imported_at: "2026-12-30T02:00:00.000Z", state: "available", rule_review: "", rule_problems: [], rule_problem_count: 0, uses: ["target"], remove_error: "",
});
const store = {
  server_version: "0.6.0", free_bytes: 8 * 1024 ** 3, min_free_bytes: 1024 ** 3,
  trusted_keys: ["agent", "content", "rules"].map((kind) => ({ kind, key_ids: ["0123456789abcdef"], rejected_files: [] })),
  packages: [stored("1.2.0"), stored("1.1.0")], uploads: [], rules_synced_at: now, rules_overdue: false, catalog_synced_at: now, catalog_overdue: false,
};

type Reply = { status?: number; json?: object };
// server là trạng thái của API giả; bài thử sửa trực tiếp giữa chừng. sent là các lượt ghi đã nhận.
async function mockPackages(page: Page, role = "administrator") {
  const server = {
    versions: [halted, summary("1.1.0", { groups: 1, counts: counts(17, 3, 0) }), removed],
    lock: undefined as object | undefined,
    store: { status: 200, json: store as object },
    failures: failures as object,
    write: (_: { path: string; body: Record<string, unknown> }): Reply => ({ status: 204 }),
    sent: [] as { path: string; body: Record<string, unknown> }[],
  };
  await page.clock.setFixedTime(new Date(now));
  await page.route("**/api/v1/**", async (route: Route) => {
    const request = route.request();
    const path = new URL(request.url()).pathname.replace("/api/v1", "");
    if (path === "/auth/session") return route.fulfill({ json: {
      user_id: machine(7), username: "lan", role, password_change_required: false, csrf_token: "a".repeat(43),
      idle_expires_at: "2027-01-01T00:00:00Z", absolute_expires_at: "2027-01-01T12:00:00Z",
    } });
    if (path === "/auth/session/activity") return route.fulfill({ status: 204 });
    if (request.method() === "POST") {
      expect(request.headers()["x-csrf-token"]).toBe("a".repeat(43));
      const sent = { path, body: request.postDataJSON() };
      server.sent.push(sent);
      const reply = server.write(sent);
      return route.fulfill(reply.json ? { status: reply.status ?? 200, json: reply.json } : { status: reply.status ?? 204 });
    }
    if (path === "/packages") return route.fulfill(server.store);
    if (path === "/agent-versions") return route.fulfill({ json: { versions: server.versions, ...(server.lock ? { lock: server.lock } : {}) } });
    if (/^\/agent-versions\/[^/]+\/failures$/.test(path)) return route.fulfill({ json: server.failures });
    return route.fulfill({ status: 404, json: { code: "NOT_FOUND" } });
  });
  return server;
}

const agentSection = (page: Page) => page.getByRole("region", { name: "Gói Agent" });
const lockBanner = (page: Page) => page.getByRole("region", { name: "Nâng cấp Agent đang khoá" });
const unlockDialog = (page: Page) => page.getByRole("dialog", { name: "Mở khoá nâng cấp Agent?" });

test("bảng Gói Agent thêm số Đã lên, Lỗi và nhãn Đang ngừng; bản không còn gói vẫn có dòng", async ({ page }) => {
  await mockPackages(page, "read_only");
  await page.goto("/packages");
  const rows = agentSection(page).getByRole("row");
  await expect(rows.nth(1)).toContainText(/1\.2\.0.*Dùng được.*Đang ngừng.*Phiên bản đích\s*3\s*9/);
  await expect(rows.nth(2)).toContainText(/1\.1\.0.*Phiên bản đích\s*17\s*0/);
  await expect(rows.nth(3)).toContainText(/1\.0\.9.*không còn trong kho.*Đang ngừng.*0\s*5/);
  await expect(lockBanner(page)).toHaveCount(0);

  // Người chỉ đọc xem được Máy lỗi nhưng không có nút ghi nào.
  await page.getByRole("button", { name: "Xem nâng cấp 1.0.9" }).click();
  const dialog = page.getByRole("dialog", { name: "Gói Agent 1.0.9" });
  await expect(dialog).toContainText("Server đã ngừng 1.0.9 lúc 23:40 29/12: 5 trên 5 Máy lỗi trong 24 giờ.");
  await expect(dialog.getByRole("row")).toHaveCount(3);
  await expect(dialog.getByRole("button", { name: "Cho chạy tiếp" })).toHaveCount(0);
  await expect(dialog.getByRole("button", { name: /^Thử lại/ })).toHaveCount(0);
});

test("phiên bản đang ngừng: xem Máy lỗi, Thử lại một Máy rồi cho chạy tiếp", async ({ page }) => {
  const server = await mockPackages(page);
  await page.goto("/packages");
  await page.getByRole("button", { name: "Xem chi tiết Gói Agent 1.2.0" }).click();
  const dialog = page.getByRole("dialog", { name: "Gói Agent 1.2.0" });
  await expect(dialog).toContainText("Server đã ngừng 1.2.0 lúc 23:40 29/12: 9 trên 40 Máy lỗi trong 24 giờ.");
  await expect(dialog).toContainText("Đích của 2 nhóm. 3/40 Máy đã lên, 9 Máy lỗi.");
  const rows = dialog.getByRole("group", { name: "Máy lỗi ở 1.2.0" }).getByRole("row");
  await expect(rows.nth(1)).toContainText(/PC-1.*Kế toán.*1\.1\.0.*Bản mới không chạy được, đã quay về bản cũ.*thoát mã 3/);
  await expect(rows.nth(2)).toContainText(/PC-2.*Chưa biết.*Quá 30 phút mà không nối lại sau khi khởi động lại.*—/);
  await expect(rows.nth(2).getByRole("button")).toHaveCount(0); // Không thử lại được.
  await expect(dialog).toContainText("và 3 Máy ngoài phạm vi của bạn.");

  await dialog.getByRole("button", { name: "Thử lại nâng cấp PC-1 lên 1.2.0" }).click();
  await expect(dialog.getByRole("status").filter({ hasText: "Đã cho PC-1 thử lại 1.2.0." })).toBeVisible();
  expect(server.sent).toEqual([{ path: `/machines/${machine(1)}/agents/${machine(101)}/retry-upgrade`, body: { version: "1.2.0" } }]);

  await dialog.getByRole("button", { name: "Cho chạy tiếp" }).click();
  const confirm = page.getByRole("dialog", { name: "Cho 1.2.0 chạy tiếp?" });
  await expect(confirm).toContainText("Máy chưa nâng sẽ tiếp tục. 9 Máy đã lỗi không tự thử lại.");
  server.write = () => {
    server.versions = [summary("1.2.0", { groups: 2, counts: counts(3, 28, 9), resumed_at: now, resumed_by_name: "lan" })];
    return { status: 204 };
  };
  await confirm.getByRole("button", { name: "Cho chạy tiếp" }).click();
  await expect(confirm).toHaveCount(0);
  await expect(dialog).toContainText("Đã cho 1.2.0 chạy tiếp.");
  await expect(dialog).toContainText("lan đã cho chạy tiếp lúc 15:00 30/12.");
  await expect(dialog.getByRole("button", { name: "Cho chạy tiếp" })).toHaveCount(0);
  expect(server.sent.at(-1)).toEqual({ path: "/agent-versions/1.2.0/resume", body: { halt_id: haltID } });
});

test("cho chạy tiếp một lần ngừng đã cũ thì hộp nói vì sao và trang đọc lại", async ({ page }) => {
  const server = await mockPackages(page);
  server.failures = { items: [], next_cursor: null, outside_scope: 0 };
  server.write = () => {
    server.versions = [summary("1.2.0")];
    return { status: 409, json: { code: "VERSION_NOT_HALTED" } };
  };
  await page.goto("/packages");
  await page.getByRole("button", { name: "Xem chi tiết Gói Agent 1.2.0" }).click();
  const dialog = page.getByRole("dialog", { name: "Gói Agent 1.2.0" });
  await expect(dialog).toContainText("Chưa Máy nào lỗi ở bản này.");
  await dialog.getByRole("button", { name: "Cho chạy tiếp" }).click();
  await page.getByRole("dialog", { name: "Cho 1.2.0 chạy tiếp?" }).getByRole("button", { name: "Cho chạy tiếp" }).click();
  // Đọc lại thấy không còn ngừng: dải cảnh báo và hộp xác nhận cùng đi.
  await expect(page.getByRole("dialog", { name: "Cho 1.2.0 chạy tiếp?" })).toHaveCount(0);
  await expect(dialog.getByRole("button", { name: "Cho chạy tiếp" })).toHaveCount(0);
});

test("Update Service dừng thì tình hình nâng cấp và khoá vẫn hiện", async ({ page }) => {
  const server = await mockPackages(page);
  server.store = { status: 503, json: { code: "TEMPORARILY_UNAVAILABLE" } };
  server.lock = lock();
  await page.goto("/packages");
  await expect(page.getByText("Trang Gói cập nhật tạm thời không dùng được.")).toBeVisible();
  await expect(lockBanner(page)).toBeVisible();
  const rows = page.getByRole("region", { name: "Nâng cấp Agent", exact: true }).getByRole("row");
  await expect(rows.nth(1)).toContainText(/1\.2\.0.*3.*9.*Đang ngừng/);
  await expect(rows.nth(3)).toContainText(/1\.0\.9.*Đang ngừng.*không còn trong kho/);
  await page.getByRole("button", { name: "Xem nâng cấp 1.2.0" }).click();
  await expect(page.getByRole("dialog", { name: "Gói Agent 1.2.0" })).toContainText("Server đã ngừng 1.2.0");
});

test("đang khoá: xem từng đích rồi mở; đích vừa đổi thì hộp tải lại và phải bấm lần nữa", async ({ page }) => {
  const server = await mockPackages(page);
  server.lock = lock();
  await page.goto("/packages");
  await expect(lockBanner(page)).toContainText("Mọi việc nâng cấp Agent đang khoá từ 14:05 30/12, vì database vừa được khôi phục từ bản sao. "
    + "Không Máy nào đổi phiên bản cho tới khi Administrator mở khoá.");
  await lockBanner(page).getByRole("button", { name: "Xem lại và mở khoá" }).click();
  const dialog = unlockDialog(page);
  await expect(dialog).toContainText("Đích, nhóm của Máy và các lần ngừng bên dưới là của bản sao. "
    + "Thay đổi sau lúc sao lưu đã mất; tra lại ở trang Kiểm toán.");
  await expect(dialog.getByRole("row").nth(1)).toContainText(/1\.2\.0.*Toàn tổ chức.*38.*2.*4.*9.*Đang ngừng/);
  await expect(dialog).toContainText("Đợi các Máy này nối lại rồi xem, số sẽ đúng hơn.");

  server.write = () => {
    server.lock = lock({ targets_digest: "cd".repeat(32), targets: [target("1.1.0", { unseen: 0, blocked: "package_missing" })] });
    return { status: 409, json: { code: "UPGRADE_TARGETS_CHANGED" } };
  };
  await dialog.getByRole("button", { name: "Mở khoá" }).click();
  await expect(dialog.getByRole("alert")).toHaveText("Đích vừa được đổi, xem lại trước khi mở.");
  await expect(dialog.getByRole("row").nth(1)).toContainText(/1\.1\.0.*Gói không còn trong kho/);
  await expect(dialog).not.toContainText("Đợi các Máy này nối lại");

  server.write = () => {
    server.lock = undefined;
    return { status: 204 };
  };
  await dialog.getByRole("button", { name: "Mở khoá" }).click();
  await expect(dialog).toHaveCount(0);
  await expect(lockBanner(page)).toHaveCount(0);
  await expect(page.getByText("Đã mở khoá việc nâng cấp Agent.")).toBeVisible();
  await expect(page.getByRole("heading", { name: "Gói cập nhật", level: 1 })).toBeFocused();
  expect(server.sent).toEqual([
    { path: "/agent-upgrades/unlock", body: { lock_id: lockID, targets_digest: digest } },
    { path: "/agent-upgrades/unlock", body: { lock_id: lockID, targets_digest: "cd".repeat(32) } },
  ]);
});

test("khoá đã được mở ở nơi khác thì hộp nói vậy; chưa nhóm nào có đích thì nói mở khoá không đổi gì", async ({ page }) => {
  const server = await mockPackages(page);
  server.lock = lock({ targets: [] });
  await page.goto("/packages");
  await lockBanner(page).getByRole("button", { name: "Xem lại và mở khoá" }).click();
  const dialog = unlockDialog(page);
  await expect(dialog).toContainText("Chưa nhóm nào có phiên bản đích. Mở khoá không làm Máy nào đổi phiên bản.");
  server.write = () => {
    server.lock = undefined;
    return { status: 409, json: { code: "UPGRADES_NOT_LOCKED" } };
  };
  await dialog.getByRole("button", { name: "Mở khoá" }).click();
  await expect(dialog.getByRole("alert")).toHaveText("Khoá này đã được mở, hoặc database vừa được khôi phục thêm lần nữa.");
  await expect(dialog.getByRole("button", { name: "Mở khoá" })).toHaveCount(0);
  await dialog.getByRole("button", { name: "Đóng" }).click();
  await expect(dialog).toHaveCount(0);
});

test("người không mở được khoá chỉ thấy lời nhắn", async ({ page }) => {
  const server = await mockPackages(page, "soc_analyst");
  server.lock = { lock_id: lockID, locked_at: "2026-12-30T07:05:00Z" };
  await page.goto("/packages");
  await expect(lockBanner(page)).toContainText("Cần Administrator có phạm vi toàn bộ.");
  await expect(lockBanner(page).getByRole("button")).toHaveCount(0);
});

test("trang Nhóm báo đang khoá và nói đích lưu lúc này có hiệu lực sau khi mở", async ({ page }) => {
  const server = await openGroups(page, { policies: { [accounting]: own(accounting, "Kế toán", {
    agent_version: { mode: "inherit", version: null, locked: false },
    effective_agent_version: { version: "1.0.0", source: root, locked_by: null, available: true, halted: false },
  }) } });
  await page.clock.setFixedTime(new Date(now));
  await page.route("**/api/v1/agent-versions", (route) => route.fulfill({ json: {
    versions: [{ version: "1.1.0", available: true, halt: null }, { version: "1.0.0", available: true, halt: null }], lock: lock(),
  } }));
  server.write = (sent) => outcome(sent.body.dry_run ? 3 : 4, { upgrade: { upgrade: 19, downgrade: 0, on_target: 0, unsupported: 0, download_bytes: 0, machines: 19 } });
  await page.goto("/groups/" + accounting);
  await expect(lockBanner(page)).toContainText("Mọi việc nâng cấp Agent đang khoá từ 14:05 30/12");
  await expect(lockBanner(page).getByRole("button", { name: "Xem lại và mở khoá" })).toBeVisible();

  const section = page.getByRole("region", { name: "Phiên bản Agent đích" });
  await section.getByRole("radio", { name: "Đặt phiên bản" }).check();
  await section.getByRole("combobox", { name: "Phiên bản" }).selectOption("1.1.0");
  await section.getByRole("button", { name: "Lưu phiên bản Agent đích" }).click();
  await expect(page.getByRole("dialog", { name: "Lưu phiên bản Agent đích của Kế toán?" }))
    .toContainText("Việc nâng cấp Agent đang khoá sau khi khôi phục database. Có hiệu lực sau khi mở khoá.");
});

for (const colorScheme of ["light", "dark"] as const) {
  test(`dải khoá, hộp mở khoá và chi tiết đang ngừng đạt axe trên màn hình hẹp, nền ${colorScheme}`, async ({ page }) => {
    await page.emulateMedia({ colorScheme });
    await page.setViewportSize({ width: 390, height: 844 });
    const server = await mockPackages(page);
    server.lock = lock();
    await page.goto("/packages");
    await expect(lockBanner(page)).toBeVisible();
    await page.addScriptTag({ path: fileURLToPath(import.meta.resolve("axe-core/axe.min.js")) });
    const violations = async (context: string) => page.evaluate(async (selector) => {
      const { axe } = window as unknown as { axe: { run: (context: string, options: object) => Promise<{ violations: { id: string; nodes: { html: string }[] }[] }> } };
      const result = await axe.run(selector, { runOnly: ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa"] });
      return result.violations.map(({ id, nodes }) => `${id}: ${nodes.map((node) => node.html).join(" ")}`);
    }, context);
    expect(await violations("#main-content")).toEqual([]);
    await lockBanner(page).getByRole("button", { name: "Xem lại và mở khoá" }).click();
    await expect(unlockDialog(page).getByRole("row").nth(1)).toBeVisible();
    expect(await violations("dialog[open]")).toEqual([]);
    await page.keyboard.press("Escape");
    await page.getByRole("button", { name: "Xem chi tiết Gói Agent 1.2.0" }).click();
    await expect(page.getByRole("dialog").getByRole("group", { name: "Máy lỗi ở 1.2.0" })).toBeVisible();
    expect(await violations("dialog[open]")).toEqual([]);
  });
}
