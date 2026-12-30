// Lớp bảo vệ trên trang Máy (LLD 9.4 mục 24): cột, bộ lọc và khối ở ngăn chi tiết, với API giả.
import { expect, test, type Page } from "@playwright/test";
import type { CurrentMachine as Machine, MachineDetail, MachineProtection } from "../src/machines/contracts";
import { emptyLists, groupNode, noAgentVersion, rootGroup, serveQuarantine, serveTree } from "./groups";

test.use({ timezoneId: "Asia/Ho_Chi_Minh" });

const accounting = groupNode("e0b8d3dd-70af-43d1-a947-2e649ff431fa", "Kế toán");
const lastSeen = "2027-01-14T03:12:00Z"; // 10:12 ở Việt Nam.
const machine = (n: number, protection: Partial<MachineProtection> | null, change: Partial<Machine> = {}): Machine => ({
  machine_id: `5d2f8b34-7c1a-4e96-b0d3-${String(n).padStart(12, "0")}`, agent_id: `0b9e6c1e-52a0-4c58-8a53-${String(n).padStart(12, "0")}`,
  identity_status: "verified", hostname: `KT-0${n}`, group_id: accounting.group_id, agent_version: "1.0.0", connection: "online", lifecycle: "active",
  last_seen_at: lastSeen, policy_state: "applied", policy_slow: false, upgrade: null, content: null,
  protection: protection && {
    state: "on", reason: null, detail: null, since: "2027-01-14T02:12:00Z", reported_at: lastSeen, last_state: "on", ...protection,
  },
  ...change,
});
const detail = (item: Machine): MachineDetail => ({
  ...item, os_version: "Windows 11 Pro", connection_ip: null, session_opened_at: lastSeen, certificate: null, uninstall_secret_status: "stored",
  supports_scan: true, last_scan: null, policy: [], installations: [],
});

// serve mở Console với danh sách machines; queries là phần lọc của mỗi lượt đọc danh sách.
async function serve(page: Page, machines: Machine[]) {
  const server = { queries: [] as string[] };
  await page.route("**/api/v1/auth/session", (route) => route.fulfill({ json: {
    user_id: "aaf55c44-85fa-4e20-9ab0-69b04c48350a", username: "hoa", role: "read_only", password_change_required: false, csrf_token: "a".repeat(43),
    idle_expires_at: "2028-01-01T00:00:00Z", absolute_expires_at: "2028-01-01T12:00:00Z",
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
    return route.fulfill({ json: { items: machines, next_cursor: null } });
  });
  await page.route(/\/api\/v1\/machines\/[0-9a-f-]{36}$/, (route) => {
    const found = machines.find(({ machine_id }) => route.request().url().endsWith(machine_id));
    return found ? route.fulfill({ json: detail(found) }) : route.fulfill({ status: 503, json: { code: "TEMPORARILY_UNAVAILABLE" } });
  });
  return server;
}

const region = (page: Page) => page.getByRole("region", { name: "Danh sách Máy" });
const section = (page: Page, hostname: string) => page.getByRole("dialog", { name: hostname }).locator("section")
  .filter({ has: page.getByRole("heading", { level: 3, name: "Lớp bảo vệ", exact: true }) });

test("cột Lớp bảo vệ: mỗi trạng thái có chữ và icon riêng; lọc Tắt hoặc lỗi bằng bàn phím", async ({ page }) => {
  const server = await serve(page, [
    machine(1, {}), machine(2, { state: "off", last_state: "off", reason: "turned_off" }),
    machine(3, { state: "error", last_state: "error", reason: "driver" }),
    machine(4, { state: "unknown", last_state: null, since: null, reported_at: null }),
  ]);
  await page.goto("/machines");
  await expect(region(page).getByRole("columnheader", { name: "Lớp bảo vệ" })).toBeVisible();
  const cells = region(page).locator("tbody tr").locator("td:nth-child(4)");
  await expect(cells).toHaveText(["Đang bật", "Bị tắt", "Lỗi", "Chưa biết"]);
  const icons = await cells.locator("svg").evaluateAll((nodes) => nodes.map((node) => [node.innerHTML, node.getAttribute("aria-hidden")].join()));
  expect(new Set(icons).size).toBe(4);
  expect(icons.every((icon) => icon.endsWith("true"))).toBe(true);

  const filter = page.getByLabel("Lớp bảo vệ", { exact: true });
  expect(await filter.locator("option").allInnerTexts()).toEqual(["Tất cả trạng thái", "Đang bật", "Bị tắt", "Lỗi", "Tắt hoặc lỗi", "Chưa biết"]);
  await filter.focus();
  await page.keyboard.press("ArrowDown");
  await expect.poll(() => server.queries.at(-1)).toBe("?protection_state=on");
  await filter.selectOption("not_on");
  await expect(page).toHaveURL("/machines?protection_state=not_on");
  await page.getByLabel("Vòng đời Agent", { exact: true }).selectOption("ended");
  await expect(filter).toBeDisabled();
});

test("ngăn chi tiết: tắt máy bình thường thì vẫn đang bật, kèm lời Agent là chữ thường", async ({ page }) => {
  const injected = "<img src=x onerror=alert(1)>";
  await serve(page, [
    machine(1, { last_state: "off", reason: "service_stopped", detail: injected }, { connection: "offline" }),
    machine(2, { state: "error", last_state: "error", reason: "driver", detail: "Driver bị gỡ lúc 14:00" }),
  ]);
  await page.clock.setFixedTime(new Date("2027-01-14T05:00:00Z"));
  await page.goto("/machines");
  const openMachine = async (hostname: string) => {
    await region(page).getByRole("button", { name: new RegExp(`^${hostname}`) }).focus();
    await page.keyboard.press("Enter");
    return section(page, hostname);
  };
  const shutdown = await openMachine("KT-01");
  await expect(shutdown).toContainText(
    "Trước khi mất kết nối lúc 10:12 14/01: đang bật. Vài giây cuối Agent báo dịch vụ quét dừng, thường là do tắt máy");
  await expect(shutdown.getByText(injected)).toBeVisible();
  await expect(shutdown.locator("img")).toHaveCount(0);

  await expect(await openMachine("KT-02")).toContainText("Lỗi từ 09:12 14/01: driver không nạp được");
});
