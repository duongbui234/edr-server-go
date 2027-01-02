// Nâng cấp Agent trên trang Máy (06.21 mục 5.2, 15 và ca 34), với API giả theo khuôn của mục 12.4.
import { fileURLToPath } from "node:url";
import { expect, test, type Page } from "@playwright/test";
import type { CurrentMachine as Machine, MachineDetail, MachineUpgrade, UpgradeState } from "../src/machines/contracts";
import { emptyLists, groupNode, noAgentVersion, rootGroup, serveQuarantine, serveTree } from "./groups";

test.use({ timezoneId: "Asia/Ho_Chi_Minh" });

const created = "2026-12-30T01:00:00Z"; // 08:00 ở Việt Nam.
const accounting = groupNode("e0b8d3dd-70af-43d1-a947-2e649ff431fa", "Kế toán");
const machine = (n: number, upgrade: Partial<MachineUpgrade> | null, change: Partial<Machine> = {}): Machine => ({
  machine_id: `5d2f8b34-7c1a-4e96-b0d3-${String(n).padStart(12, "0")}`, agent_id: `0b9e6c1e-52a0-4c58-8a53-${String(n).padStart(12, "0")}`,
  identity_status: "verified", hostname: `KT-0${n}`, group_id: accounting.group_id, agent_version: "1.0.0", connection: "online", lifecycle: "active",
  last_seen_at: created, policy_state: "applied", policy_slow: false, protection: null,
  upgrade: upgrade && {
    state: "waiting", target: "1.1.0", reason: null, detail: null, blocked: null, changed_at: created, retryable: false, downgrade_confirmed_at: null, ...upgrade,
  },
  content: null,
  ...change,
});
const detail = (item: Machine): MachineDetail => ({
  ...item, os_version: "Windows 11 Pro", connection_ip: null, session_opened_at: created, certificate: null, uninstall_secret_status: "stored",
  supports_scan: true, last_scan: null, policy: [], installations: [],
});

// Mở Console với danh sách machines và vai trò role. server đổi được giữa chừng: machines null là 503; queries là phần lọc của mỗi
// lượt đọc danh sách; retry trả lời tuyến Thử lại và retried là các lần bấm đã tới server.
async function serve(page: Page, machines: Machine[] | null, role = "read_only") {
  const server = {
    machines, queries: [] as string[], retried: [] as { path: string; body: unknown }[],
    retry: async (): Promise<{ status: number; json?: object }> => ({ status: 204 }),
  };
  await page.route("**/api/v1/auth/session", (route) => route.fulfill({ json: {
    user_id: "aaf55c44-85fa-4e20-9ab0-69b04c48350a", username: "hoa", role, password_change_required: false, csrf_token: "a".repeat(43),
    idle_expires_at: "2027-01-01T00:00:00Z", absolute_expires_at: "2027-01-01T12:00:00Z",
  } }));
  await page.route("**/api/v1/auth/session/activity", (route) => route.fulfill({ status: 204 }));
  await page.route("**/api/v1/commands?*", (route) => route.fulfill({ json: { items: [], next_cursor: null } }));
  await page.route("**/api/v1/agent-groups/*/policy", (route) => route.fulfill({ json: {
    version: 0, scan_schedule: { value: null, locked: false }, effective: { value: null, source: null, locked_by: null }, ...emptyLists, ...noAgentVersion,
    saved_at: null, saved_by_name: null,
  } }));
  await serveQuarantine(page);
  await serveTree(page, [rootGroup, accounting]);
  await page.route(/\/api\/v1\/machines(?:\?|$)/, (route) => {
    server.queries.push(new URL(route.request().url()).search);
    return server.machines ? route.fulfill({ json: { items: server.machines, next_cursor: null } })
      : route.fulfill({ status: 503, json: { code: "TEMPORARILY_UNAVAILABLE" } });
  });
  await page.route(/\/api\/v1\/machines\/[0-9a-f-]{36}$/, (route) => {
    const found = server.machines?.find(({ machine_id }) => route.request().url().endsWith(machine_id));
    return found ? route.fulfill({ json: detail(found) }) : route.fulfill({ status: 503, json: { code: "TEMPORARILY_UNAVAILABLE" } });
  });
  await page.route("**/api/v1/machines/*/agents/*/retry-upgrade", async (route) => {
    const sent = route.request();
    expect(sent.method()).toBe("POST");
    expect(sent.headers()["x-csrf-token"]).toBe("a".repeat(43));
    server.retried.push({ path: new URL(sent.url()).pathname, body: sent.postDataJSON() });
    return route.fulfill(await server.retry());
  });
  return server;
}

const region = (page: Page) => page.getByRole("region", { name: "Danh sách Máy" });
const filter = (page: Page) => page.getByLabel("Nâng cấp", { exact: true });
const upgradeSection = (page: Page, hostname: string) => page.getByRole("dialog", { name: hostname }).locator("section")
  .filter({ has: page.getByRole("heading", { level: 3, name: "Nâng cấp Agent", exact: true }) });
const states: UpgradeState[] = ["on_target", "waiting", "downloading", "restarting", "failed", "higher", "unsupported"];

test("cột Nâng cấp: mỗi trạng thái có chữ và icon riêng, kèm lý do khi server chưa cho cài", async ({ page }) => {
  await serve(page, [
    ...states.map((state, index) => machine(index, { state })),
    machine(7, { blocked: "halted" }), machine(8, { state: "downloading", blocked: "package_missing" }), machine(9, null),
  ]);
  await page.goto("/machines");
  await expect(region(page).getByRole("columnheader", { name: "Nâng cấp" })).toBeVisible();
  const cells = region(page).locator("tbody tr").locator("td:nth-child(8)");
  await expect(cells).toHaveText([
    "Đã lên", "Đang chờ", "Đang tải", "Chờ khởi động lại", "Lỗi", "Cao hơn đích", "Agent chưa hỗ trợ",
    "Đang chờPhiên bản đang ngừng", "Đang tảiGói không còn trong kho", "", // Nhóm không có đích thì để trống.
  ]);
  const icons = await cells.locator("svg").evaluateAll((nodes) => nodes.map((node) => [node.innerHTML, node.getAttribute("aria-hidden")].join()));
  expect(new Set(icons).size).toBe(states.length);
  expect(icons.every((icon) => icon.endsWith("true"))).toBe(true);
});

test("lọc theo trạng thái nâng cấp bằng bàn phím: địa chỉ và API cùng bộ lọc; xem Máy đã kết thúc thì bỏ lọc", async ({ page }) => {
  const server = await serve(page, []);
  await page.goto(`/machines?group_id=${accounting.group_id}&upgrade_state=failed`); // Trang Nhóm dẫn sang bằng địa chỉ này.
  await expect(filter(page)).toHaveValue("failed");
  await expect(page.getByRole("status")).toHaveText("Không tìm thấy Máy phù hợp.");
  expect(server.queries).toEqual([`?group_id=${accounting.group_id}&upgrade_state=failed`]);
  expect(await filter(page).locator("option").allInnerTexts()).toEqual([
    "Tất cả trạng thái", "Đã lên", "Đang chờ", "Đang tải", "Chờ khởi động lại", "Lỗi", "Cao hơn đích", "Agent chưa hỗ trợ",
  ]);

  await filter(page).focus();
  await page.keyboard.press("ArrowDown");
  await expect.poll(() => server.queries.at(-1)).toBe(`?group_id=${accounting.group_id}&upgrade_state=higher`);
  await expect(page).toHaveURL(`/machines?group_id=${accounting.group_id}&upgrade_state=higher`);

  await page.getByLabel("Vòng đời Agent", { exact: true }).selectOption("ended");
  await expect(filter(page)).toBeDisabled();
  await expect.poll(() => server.queries.at(-1)).toBe(`?group_id=${accounting.group_id}&lifecycle=ended`);
  await page.getByRole("button", { name: "Xoá bộ lọc" }).click();
  await expect(page).toHaveURL("/machines");
  await expect(filter(page)).toHaveValue("");
});

test("ngăn chi tiết: bản đang chạy, đích, giờ đổi, lý do lỗi và lời Agent là chữ thường", async ({ page }) => {
  const injected = "<img src=x onerror=alert(1)>\nThiếu 200 MB";
  await serve(page, [
    machine(1, { state: "failed", reason: "storage", detail: injected, retryable: true }),
    machine(2, { state: "unsupported", changed_at: null }),
    machine(3, { state: "higher", target: "0.9.0", changed_at: null, downgrade_confirmed_at: created }),
    machine(4, { state: "waiting", blocked: "halted", changed_at: null }),
    machine(5, null),
  ]);
  await page.clock.setFixedTime(new Date("2026-12-30T02:00:00Z"));
  await page.goto("/machines");
  const openMachine = async (hostname: string) => {
    await region(page).getByRole("button", { name: new RegExp(`^${hostname}`) }).focus();
    await page.keyboard.press("Enter"); // Mở được bằng bàn phím.
    return upgradeSection(page, hostname);
  };

  const failed = await openMachine("KT-01");
  await expect(failed.locator("dd")).toHaveText(["1.0.0", "1.1.0", "Lỗi", /08:00:00 30\/12\/26/]);
  await expect(failed).toContainText("Lý do: Máy hết chỗ hoặc không ghi được đĩa.");
  await expect(failed.getByText("Thiếu 200 MB")).toContainText("<img src=x onerror=alert(1)>");
  await expect(failed.locator("img")).toHaveCount(0);

  await expect(await openMachine("KT-02")).toContainText("Cần cài tay bản mới một lần.");
  await expect(await openMachine("KT-03")).toContainText("Hạ phiên bản đã xác nhận lúc 08:00 30/12, chưa áp dụng cho Máy này.");
  await expect((await openMachine("KT-04")).locator("dd")).toHaveText(["1.0.0", "1.1.0", "Đang chờPhiên bản đang ngừng", "Chưa có"]);
  await expect(await openMachine("KT-05")).toContainText("Máy không có phiên bản Agent đích nên giữ bản đang chạy.");
});

const retryButton = (page: Page, hostname: string) => upgradeSection(page, hostname).getByRole("button", { name: "Thử lại nâng cấp lên 1.1.0" });
const failedMachine = machine(7, { state: "failed", reason: "start_failed", retryable: true });

test("Thử lại bằng bàn phím: gửi đúng Máy và phiên bản, khoá nút tới khi trang biết Máy đã về Đang chờ", async ({ page }) => {
  const server = await serve(page, [failedMachine], "administrator");
  let answer = () => {};
  const answered = new Promise<void>((resolve) => { answer = resolve; });
  server.retry = async () => {
    await answered;
    server.machines = [machine(7, { state: "waiting" })];
    return { status: 204 };
  };
  await page.goto(`/machines?machine_id=${failedMachine.machine_id}`);
  await expect(upgradeSection(page, "KT-07")).toContainText("Lý do: Bản mới không chạy được, đã quay về bản cũ.");
  await retryButton(page, "KT-07").focus();
  await page.keyboard.press("Enter");
  await expect(upgradeSection(page, "KT-07").getByRole("button", { name: "Đang gửi…" })).toBeDisabled();
  answer();
  const done = upgradeSection(page, "KT-07").getByRole("status");
  await expect(done).toHaveText("Đã cho Máy thử lại 1.1.0. Máy tải lại khi online.");
  await expect(done).toBeFocused();
  await expect(retryButton(page, "KT-07")).toHaveCount(0);
  await expect(upgradeSection(page, "KT-07").locator("dd").nth(2)).toHaveText("Đang chờ");
  await expect(region(page).getByRole("cell", { name: "Đang chờ" })).toBeVisible(); // Danh sách cũng đọc lại.
  expect(server.retried).toEqual([{ path: `/api/v1/machines/${failedMachine.machine_id}/agents/${failedMachine.agent_id}/retry-upgrade`, body: { version: "1.1.0" } }]);
});

test("Thử lại bị từ chối: nói vì sao, đọc lại trang, và lỗi mạng thì bấm lại được", async ({ page }) => {
  const server = await serve(page, [failedMachine], "administrator");
  server.retry = async () => ({ status: 503, json: { code: "TEMPORARILY_UNAVAILABLE" } });
  await page.goto(`/machines?machine_id=${failedMachine.machine_id}`);
  await retryButton(page, "KT-07").click();
  const alert = upgradeSection(page, "KT-07").getByRole("alert");
  await expect(alert).toHaveText("Chưa biết đã ghi lần thử lại hay chưa. Bấm lại vẫn an toàn.");
  await expect(alert.locator("xpath=..")).toBeFocused();

  server.retry = async () => {
    server.machines = [machine(7, { state: "waiting" })]; // Người khác đã bấm trước.
    return { status: 409, json: { code: "UPGRADE_NOT_FAILED" } };
  };
  await retryButton(page, "KT-07").click();
  await expect(alert).toContainText("Máy không còn lỗi ở phiên bản này");
  await expect(retryButton(page, "KT-07")).toHaveCount(0);
  expect(server.retried).toHaveLength(2);
});

test("nút Thử lại chỉ có khi server nhận và người xem là Administrator; đang ngừng thì nói chỉ Máy này tải lại", async ({ page }) => {
  const halted = machine(8, { blocked: "halted", retryable: true });
  const server = await serve(page, [machine(7, { state: "failed", reason: "storage" }), halted], "administrator");
  await page.goto(`/machines?machine_id=${server.machines![0]!.machine_id}`);
  await expect(upgradeSection(page, "KT-07")).toContainText("Lý do:");
  await expect(retryButton(page, "KT-07")).toHaveCount(0); // Gói không còn, nên thử lại cũng không có gì để tải.
  await page.goto(`/machines?machine_id=${halted.machine_id}`);
  await expect(upgradeSection(page, "KT-08")).toContainText("Server đang ngừng phiên bản này. Bấm Thử lại thì chỉ Máy này tải lại.");
  await expect(retryButton(page, "KT-08")).toBeEnabled();
});

for (const role of ["soc_analyst", "read_only"]) {
  test(`vai trò ${role} đọc được lý do lỗi mà không có nút Thử lại`, async ({ page }) => {
    await serve(page, [failedMachine], role);
    await page.goto(`/machines?machine_id=${failedMachine.machine_id}`);
    await expect(upgradeSection(page, "KT-07")).toContainText("Lý do: Bản mới không chạy được");
    await expect(upgradeSection(page, "KT-07").getByRole("button")).toHaveCount(0);
  });
}

test("danh sách lỗi tải thì thử lại được, chưa có Máy thì nói trống", async ({ page }) => {
  const server = await serve(page, null);
  await page.goto("/machines");
  await expect(region(page).getByRole("alert")).toBeVisible();
  server.machines = [machine(1, { state: "restarting" })];
  await region(page).getByRole("button", { name: "Thử lại danh sách" }).click();
  await expect(region(page).getByRole("cell", { name: "Chờ khởi động lại" })).toBeVisible();
  server.machines = [];
  await page.getByRole("button", { name: "Làm mới", exact: true }).click();
  await expect(region(page).getByText("Chưa có dữ liệu Máy")).toBeVisible();
});

for (const colorScheme of ["light", "dark"] as const) {
  test(`cột, bộ lọc và mục Nâng cấp đạt axe trên màn hình hẹp, nền ${colorScheme}`, async ({ page }) => {
    await page.emulateMedia({ colorScheme });
    await page.setViewportSize({ width: 390, height: 844 });
    const machines = states.map((state, index) => machine(index, { state, blocked: state === "waiting" ? "halted" : null, reason: state === "failed" ? "other" : null, retryable: state === "failed" }));
    await serve(page, machines, "administrator");
    await page.goto(`/machines?machine_id=${machines[4]!.machine_id}`);
    await expect(retryButton(page, "KT-04")).toBeVisible();
    await page.addScriptTag({ path: fileURLToPath(import.meta.resolve("axe-core/axe.min.js")) });
    const violations = await page.evaluate(async () => {
      const { axe } = window as unknown as { axe: { run: (context: string, options: object) => Promise<{ violations: { id: string; nodes: { html: string }[] }[] }> } };
      const result = await axe.run("#main-content", { runOnly: ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa"] });
      return result.violations.map(({ id, nodes }) => ({ id, html: nodes.map(({ html }) => html) }));
    });
    expect(violations).toEqual([]);
  });
}
