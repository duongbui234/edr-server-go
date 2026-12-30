// Tệp cách ly, khôi phục và ngoại lệ tệp (LLD 9.4 mục 10) với API giả theo khuôn của mục 8.4: ngăn chi tiết Máy và chi tiết
// cảnh báo.
import { expect, test, type Locator, type Page } from "@playwright/test";
import type { AlertDetail } from "../src/alerts/contracts";
import type { GroupPolicy } from "../src/groups/contracts";
import type { CurrentMachine as Machine, MachineDetail } from "../src/machines/contracts";
import type { FileException, QuarantineItem, QuarantinePage } from "../src/quarantine/contracts";
import { emptyLists, groupNode, noAgentVersion, rootGroup, serveTree } from "./groups";

const now = "2026-12-29T06:05:00Z"; // 13:05 ở Việt Nam.
const accounting = "6f1d1c58-4b4e-4c7e-9a3e-5d1f0c2b7a11";
const machine: Machine = {
  machine_id: "5d2f8b34-7c1a-4e96-b0d3-6f4a9c8e2b17", identity_status: "verified", hostname: "KT-05", group_id: accounting,
  agent_id: "0b9e6c1e-52a0-4c58-8a53-0d3a8f6b1c05", agent_version: "1.4.0", connection: "online", lifecycle: "active", last_seen_at: now,
  policy_state: "failed", policy_slow: false, upgrade: null, content: null, protection: null,
};
const applied = { state: "applied" as const, slow: false, failure: null, detail: null, reported_at: now };
const detail: MachineDetail = {
  ...machine, os_version: "Windows 11 Pro", connection_ip: "10.20.30.40", session_opened_at: now,
  certificate: { serial_hex: "1a2b", not_before: "2026-12-01T00:00:00Z", not_after: "2030-12-25T00:00:00Z", revoked_at: null },
  uninstall_secret_status: "stored", supports_scan: true, last_scan: null, installations: [], policy: [
    { section: "scan_schedule", ...applied }, { section: "scan_exclusions", ...applied },
    { section: "app_blocks", ...applied, state: "failed", failure: "engine" }, { section: "file_exceptions", ...applied },
  ],
};
const sha256 = "5e88".repeat(16);
const commandID = "c1a7e0d2-3b54-4f1e-9c86-5a2b7d9e4f10";
const invoice: QuarantineItem = {
  item_id: "8f14e45f-ceea-467f-a0f4-5c3b7e1d2a90", file_name: "hoadon.dll", path: "C:\\KeToan\\bin\\hoadon.dll", sha256, detection_type: "LabTrojan",
  size: 48128, quarantined_at: "2026-12-29T05:30:00Z", command_id: null, command_state: null, gone: false,
};
const oldItem: QuarantineItem = { ...invoice, item_id: "cu-1", file_name: "<b>cu.exe</b>", path: null, sha256: null, detection_type: null, size: null };
const held = (change: Partial<QuarantinePage> = {}): QuarantinePage => ({
  items: [invoice], next_cursor: null, inventory_at: "2026-12-29T01:02:00Z", incomplete: false, can_restore: true, ...change,
});
const exception: FileException = {
  sha256, file_name: "hoadon.dll", path: invoice.path, created_at: now, created_by_name: "lan", command_id: commandID, command_state: "succeeded",
};
const root = { group_id: rootGroup.group_id, name: "Toàn tổ chức", outside_scope: false };
const policy = (change: Partial<GroupPolicy> = {}): GroupPolicy => ({
  version: 1, scan_schedule: { value: null, locked: false }, effective: { value: null, source: null, locked_by: null }, ...emptyLists, ...noAgentVersion,
  saved_at: null, saved_by_name: null, ...change,
});
const blocking = policy({ effective_blocks: { locked_by: null, entries: [{ kind: "sha256", value: sha256, note: "cấm", source: root }] },
  effective_exclusions: { locked_by: null, entries: [{ kind: "folder", value: "D:\\SaoLuu", note: "sao lưu", source: root }] } });

type Reply = { status: number; json?: unknown } | "mất mạng";
const problem = (status: number, code: string): Reply => ({ status, json: { code, message: "Fixture", request_id: "fixture" } });
const unavailable = problem(503, "TEMPORARILY_UNAVAILABLE");
const ok = (json: unknown): Reply => ({ status: 200, json });

test.use({ timezoneId: "Asia/Ho_Chi_Minh" });

// Mở Console với vai trò role. server là trạng thái của API giả, bài thử sửa trực tiếp được giữa chừng:
// - quarantine, exceptions: trả lời lượt đọc theo query. write: trả lời lượt ghi. sent: các lượt ghi. reads: query các lượt đọc.
async function open(page: Page, role = "soc_analyst") {
  const server = {
    detail, policy: ok(policy()), machines: [machine],
    quarantine: (_: URLSearchParams): Reply => ok(held()),
    exceptions: (_: URLSearchParams): Reply => ok({ items: [exception], next_cursor: null }),
    write: (_: string): Reply => unavailable,
    sent: [] as { path: string; body: Record<string, unknown> }[],
    reads: [] as string[],
  };
  const answer = (route: Parameters<Parameters<Page["route"]>[1]>[0], reply: Reply) => reply === "mất mạng" ? route.abort() : route.fulfill(reply);
  await page.route("**/api/v1/auth/session", (route) => route.fulfill({ json: {
    user_id: "aaf55c44-85fa-4e20-9ab0-69b04c48350a", username: "lan", role, password_change_required: false, csrf_token: "a".repeat(43),
    idle_expires_at: "2027-01-01T00:00:00Z", absolute_expires_at: "2027-01-01T12:00:00Z",
  } }));
  await page.route("**/api/v1/auth/session/activity", (route) => route.fulfill({ status: 204 }));
  await serveTree(page, [rootGroup, groupNode(accounting, "Kế toán")]);
  await page.route(/\/api\/v1\/machines(?:\?|$)/, (route) => {
    server.reads.push("machines" + new URL(route.request().url()).search);
    return route.fulfill({ json: { items: server.machines, next_cursor: null } });
  });
  await page.route(`**/api/v1/machines/${machine.machine_id}`, (route) => route.fulfill({ json: server.detail }));
  await page.route("**/api/v1/agent-groups/*/policy", (route) => {
    expect(route.request().url()).toContain(accounting);
    return answer(route, server.policy);
  });
  await page.route(/\/api\/v1\/commands(?:\?|\/)/, (route) => route.fulfill({ json: { items: [], next_cursor: null } }));
  await page.route(/\/api\/v1\/(quarantine|file-exceptions)/, (route) => {
    const request = route.request();
    const url = new URL(request.url());
    const path = url.pathname.replace("/api/v1/", "");
    if (request.method() === "GET") {
      server.reads.push(path + url.search);
      return answer(route, path === "quarantine" ? server.quarantine(url.searchParams) : server.exceptions(url.searchParams));
    }
    expect(request.headers()["x-csrf-token"]).toBe("a".repeat(43));
    server.sent.push({ path, body: request.postDataJSON() });
    return answer(route, server.write(path));
  });
  return server;
}

const machineURL = `/machines?machine_id=${machine.machine_id}`;
const panel = (page: Page) => page.getByRole("dialog", { name: "KT-05" });
const quarantine = (page: Page) => panel(page).getByRole("group", { name: "Tệp cách ly" });
const exceptions = (page: Page) => panel(page).getByRole("group", { name: "Ngoại lệ tệp" });
const files = (page: Page) => quarantine(page).getByRole("list", { name: "Các tệp cách ly" }).getByRole("listitem");
const dialog = (page: Page) => page.getByRole("dialog", { name: "Khôi phục tệp" });
const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/;

test("tệp cách ly hiện đủ thông tin, giờ bản kê, thiếu gì thì nói; tải thêm bằng cursor", async ({ page }) => {
  await page.clock.setFixedTime(new Date(now));
  const server = await open(page);
  const restored = { ...invoice, item_id: "b", file_name: "bao-cao.exe", command_id: commandID, command_state: "failed" as const };
  server.quarantine = (query) => ok(query.has("cursor") ? held({ items: [oldItem] }) : held({ items: [invoice, restored], next_cursor: "trang-2", incomplete: true }));
  await page.goto(machineURL);
  await expect(quarantine(page)).toContainText("Bản kê gần nhất 08:02 hôm nay.");
  await expect(quarantine(page)).toContainText("Danh sách chưa đủ: Máy có quá 10.000 tệp cách ly hoặc Agent gửi thông tin sai dạng.");
  await expect(files(page).nth(0)).toContainText(/hoadon\.dll.*Chỗ cũ: C:\\KeToan\\bin\\hoadon\.dll.*Lý do: LabTrojan.*Cách ly lúc: .*12:30:00.*SHA-256: 5e88/s);
  await expect(files(page).nth(0)).not.toContainText("Agent không gửi");
  await expect(files(page).nth(1)).toContainText("Lỗi");
  await expect(files(page).nth(1).getByRole("link", { name: "Lần khôi phục gần nhất của bao-cao.exe" })).toHaveAttribute("href", `/commands/${commandID}`);

  const more = quarantine(page).getByRole("button", { name: "Tải thêm tệp cách ly" });
  await more.focus();
  await page.keyboard.press("Enter");
  await expect(files(page)).toHaveCount(3);
  await expect(more).toHaveCount(0);
  await expect(quarantine(page)).toBeFocused();
  // Agent bản cũ: vẫn hiện, nói thiếu gì, và nút tắt kèm lý do. Tên tệp chỉ là chữ.
  await expect(files(page).nth(2)).toContainText("<b>cu.exe</b>");
  await expect(files(page).nth(2)).toContainText("Agent không gửi: chỗ cũ, SHA-256, lý do.");
  const button = files(page).nth(2).getByRole("button", { name: "Khôi phục <b>cu.exe</b>" });
  await expect(button).toBeDisabled();
  await expect(button).toHaveAccessibleDescription("Tệp không có mã SHA-256 nên không khôi phục được.");
  expect(server.reads.filter((path) => path.startsWith("quarantine"))).toEqual([`quarantine?agent_id=${machine.agent_id}`, `quarantine?agent_id=${machine.agent_id}&cursor=trang-2`]);
});

test("chưa có bản kê, khu cách ly trống, và Agent chưa hỗ trợ khôi phục", async ({ page }) => {
  const server = await open(page);
  server.quarantine = () => ok(held({ items: [], inventory_at: null }));
  server.exceptions = () => ok({ items: [], next_cursor: null });
  await page.goto(machineURL);
  await expect(quarantine(page)).toContainText("Chưa có bản kê: có thể thiếu tệp cách ly từ trước.");
  await expect(quarantine(page)).toContainText("Không có tệp nào đang bị cách ly.");
  await expect(exceptions(page)).toContainText("Không có tệp nào được phép riêng trên Máy này.");
  server.quarantine = () => ok(held({ can_restore: false }));
  await page.reload();
  await expect(files(page).getByRole("button")).toHaveAccessibleDescription("Agent chưa hỗ trợ khôi phục tệp.");
  server.detail = { ...detail, certificate: { ...detail.certificate!, revoked_at: now } };
  await page.reload();
  await expect(files(page).getByRole("button")).toHaveAccessibleDescription("Bản cài đã kết thúc: chứng chỉ của Agent đã bị thu hồi.");
});

test("Read-only thấy tệp cách ly và ngoại lệ, không có nút Khôi phục hay Gỡ", async ({ page }) => {
  await open(page, "read_only");
  await page.goto(machineURL);
  await expect(files(page)).toHaveCount(1);
  await expect(exceptions(page)).toContainText("lan khôi phục lúc");
  await expect(quarantine(page).getByRole("button")).toHaveCount(0);
  await expect(exceptions(page).getByRole("button")).toHaveCount(0);
});

test("khôi phục bằng bàn phím: nói tệp sẽ được phép, vẫn bị chặn ở nhóm nào, chọn hạn rồi mở lệnh", async ({ page }) => {
  const server = await open(page);
  server.policy = ok(blocking);
  server.write = () => ok({ command_id: commandID, existing: false });
  await page.goto(machineURL);
  const button = files(page).getByRole("button", { name: "Khôi phục hoadon.dll" });
  await button.focus();
  await page.keyboard.press("Enter");
  await expect(dialog(page)).toContainText("hoadon.dll sẽ về C:\\KeToan\\bin và được phép trên KT-05 từ nay, kể cả khi bộ quét coi nó là mã độc. Máy khác không bị ảnh hưởng.");
  await expect(dialog(page).getByRole("status")).toHaveText("Tệp vẫn không chạy được vì đang bị chặn ở nhóm Toàn tổ chức.");
  const ttl = dialog(page).getByLabel("Hạn của lệnh");
  await expect(ttl).toHaveValue("86400");
  await expect(ttl).toHaveAccessibleDescription(/Quá hạn thì tệp ở lại khu cách ly/);
  expect(await ttl.locator("option").allInnerTexts()).toEqual(["1 giờ", "24 giờ", "3 ngày", "7 ngày"]);
  await page.keyboard.press("Escape");
  await expect(dialog(page)).toHaveCount(0);
  await expect(button).toBeFocused();
  expect(server.sent).toEqual([]);
  await page.keyboard.press("Enter");
  await ttl.focus();
  await page.keyboard.press("ArrowDown");
  await dialog(page).getByRole("button", { name: "Khôi phục" }).focus();
  await page.keyboard.press("Enter");
  await expect(page).toHaveURL(`/commands/${commandID}`);
  expect(server.sent).toEqual([{ path: "quarantine/restore", body: {
    batch_id: expect.stringMatching(uuid), agent_id: machine.agent_id, item_id: invoice.item_id, expires_in_seconds: 259_200, alert_id: null,
  } }]);
  // Mở từ trang Máy thì đã biết nhóm và mục, không phải hỏi thêm.
  expect(server.reads.filter((path) => path.includes("item_id") || path.includes("q="))).toEqual([]);
});

test("gửi lại sau lỗi giữ mã đợt, đổi hạn thì mã mới; bị từ chối thì nói lý do và thôi mời gửi", async ({ page }) => {
  const server = await open(page);
  const replies: Reply[] = ["mất mạng", unavailable, unavailable, problem(409, "FILE_EXCEPTION_LIMIT")];
  server.write = () => replies.shift()!;
  await page.goto(machineURL);
  await files(page).getByRole("button", { name: "Khôi phục hoadon.dll" }).click();
  await dialog(page).getByRole("button", { name: "Khôi phục" }).click();
  await expect(dialog(page).getByRole("alert")).toHaveText("Chưa biết lệnh đã được tạo hay chưa. Bấm Thử lại sẽ không tạo thêm lệnh.");
  const send = async (name: string, count: number) => {
    await dialog(page).getByRole("button", { name }).click();
    await expect.poll(() => server.sent.length).toBe(count);
  };
  await send("Thử lại", 2);
  await expect(dialog(page).getByRole("alert")).toBeVisible();
  await dialog(page).getByLabel("Hạn của lệnh").selectOption({ label: "7 ngày" });
  await expect(dialog(page).getByRole("alert")).toHaveCount(0);
  await send("Khôi phục", 3);
  await send("Thử lại", 4);
  await expect(dialog(page).getByRole("alert")).toHaveText("Máy này đã có 1.000 ngoại lệ tệp. Gỡ bớt ngoại lệ không còn cần rồi khôi phục lại.");
  await expect(dialog(page).getByRole("button", { name: /Thử lại|Khôi phục/ })).toHaveCount(0);
  await dialog(page).getByRole("button", { name: "Đóng" }).click();
  const ids = server.sent.map(({ body }) => body.batch_id);
  expect([ids[1] === ids[0], ids[2] === ids[1], ids[3] === ids[2]]).toEqual([true, false, true]);
});

test("không đọc được danh sách chặn ứng dụng thì nói chưa biết và vẫn khôi phục được", async ({ page }) => {
  const server = await open(page);
  server.policy = unavailable;
  await page.goto(machineURL);
  await files(page).getByRole("button", { name: "Khôi phục hoadon.dll" }).click();
  await expect(dialog(page).getByRole("status")).toHaveText("Chưa đọc được danh sách chặn ứng dụng của Máy này, nên chưa biết tệp có đang bị chặn hay không.");
  await expect(dialog(page).getByRole("button", { name: "Khôi phục" })).toBeEnabled();
});

test("gỡ ngoại lệ có hỏi lại; lỗi máy chủ thì thử lại; 404 thì không khẳng định ngoại lệ đã mất", async ({ page }) => {
  const server = await open(page);
  const other = { ...exception, sha256: "0".repeat(64), file_name: "bao-cao.exe", command_state: "unknown" as const };
  let items = [exception, other];
  server.exceptions = () => ok({ items, next_cursor: null });
  const replies: Reply[] = [unavailable, { status: 204 }, problem(404, "NOT_FOUND")];
  server.write = () => replies.shift()!;
  await page.goto(machineURL);
  const rows = exceptions(page).getByRole("list", { name: "Các ngoại lệ tệp" }).getByRole("listitem");
  await expect(rows.nth(0)).toContainText(/hoadon\.dll.*SHA-256: 5e88.*lan khôi phục lúc/s);
  await expect(rows.nth(0)).not.toContainText("Chưa biết");
  await expect(rows.nth(1)).toContainText("Chưa biết tệp đã về chỗ cũ hay chưa.");

  const remove = rows.nth(0).getByRole("button", { name: "Gỡ ngoại lệ của hoadon.dll" });
  await remove.focus();
  await page.keyboard.press("Enter");
  const confirm = page.getByRole("dialog", { name: "Gỡ ngoại lệ của hoadon.dll?" });
  await expect(confirm).toContainText("Lệnh khôi phục đang chờ gửi của tệp này cũng bị huỷ.");
  await page.keyboard.press("Escape"); // Chỉ đóng hộp, ngăn Máy vẫn mở.
  await expect(confirm).toHaveCount(0);
  await expect(remove).toBeFocused();
  await page.keyboard.press("Enter");
  await confirm.getByRole("button", { name: "Gỡ ngoại lệ" }).click();
  await expect(confirm.getByRole("alert")).toHaveText("Chưa biết ngoại lệ đã được gỡ hay chưa. Bấm Thử lại vẫn an toàn.");
  items = [other];
  await confirm.getByRole("button", { name: "Thử lại" }).click();
  await expect(exceptions(page).getByText("Đã gỡ ngoại lệ của hoadon.dll.")).toBeFocused();
  await expect(rows).toHaveCount(1);
  items = [];
  await rows.getByRole("button", { name: "Gỡ ngoại lệ của bao-cao.exe" }).click();
  await page.getByRole("dialog", { name: "Gỡ ngoại lệ của bao-cao.exe?" }).getByRole("button", { name: "Gỡ ngoại lệ" }).click();
  await expect(exceptions(page).getByText("Không gỡ được ngoại lệ của bao-cao.exe: ngoại lệ không còn, hoặc Máy nằm ngoài phạm vi của bạn."))
    .toBeFocused();
  await expect(exceptions(page)).toContainText("Không có tệp nào được phép riêng trên Máy này.");
  expect(server.sent.map(({ path, body }) => [path, body])).toEqual([exception, exception, other].map(({ sha256 }) =>
    ["file-exceptions/remove", { agent_id: machine.agent_id, sha256 }]));
});

test("Máy rời kết quả lọc trong lúc hỏi gỡ ngoại lệ: hộp ở lại, gỡ xong vẫn có lời báo", async ({ page }) => {
  await page.clock.install({ time: new Date(now) });
  const server = await open(page);
  server.write = () => ({ status: 204 });
  await page.goto("/machines");
  await page.getByRole("button", { name: "KT-05" }).click();
  await exceptions(page).getByRole("button", { name: "Gỡ ngoại lệ của hoadon.dll" }).click();
  server.machines = [];
  await page.clock.runFor(30_000);
  await expect(panel(page)).toHaveCount(0);
  const confirm = page.getByRole("dialog", { name: "Gỡ ngoại lệ của hoadon.dll?" });
  await confirm.getByRole("button", { name: "Gỡ ngoại lệ" }).click();
  await expect(confirm).toHaveCount(0);
  await expect(page.getByText("Đã gỡ ngoại lệ của hoadon.dll.")).toBeFocused();
  expect(server.sent).toHaveLength(1);
});

test("đọc lỗi thì giữ dữ liệu đã tải và có nút thử lại riêng; Policy nêu bốn mục và số mục có hiệu lực", async ({ page }) => {
  const server = await open(page, "read_only");
  server.policy = ok(blocking);
  await page.goto(machineURL);
  await expect(files(page)).toHaveCount(1);
  const section = panel(page).locator("section").filter({ has: page.getByRole("heading", { name: "Policy", exact: true }) });
  await expect(section.getByRole("heading", { level: 4 })).toHaveText(["Lịch quét", "Loại trừ quét", "Chặn ứng dụng", "Ngoại lệ tệp"]);
  await expect(section.getByRole("definition").filter({ hasText: "1 mục có hiệu lực" })).toHaveCount(2);
  await expect(section).toContainText("Lý do: Bộ quét trên Máy từ chối policy. Agent vẫn dùng bản trước đó.");

  server.quarantine = () => unavailable;
  server.exceptions = () => unavailable;
  await page.getByRole("button", { name: "Làm mới" }).click();
  await expect(quarantine(page).getByRole("alert")).toContainText("Chưa đọc được tệp cách ly.");
  await expect(exceptions(page).getByRole("alert")).toContainText("Chưa đọc được ngoại lệ tệp.");
  await expect(files(page)).toHaveCount(1);
  server.quarantine = () => ok(held());
  await quarantine(page).getByRole("button", { name: "Thử lại tệp cách ly" }).click();
  await expect(quarantine(page).getByRole("alert")).toHaveCount(0);
  await expect(quarantine(page)).toBeFocused();
  // Bị từ chối thì bỏ dữ liệu cũ: Máy vừa ra khỏi phạm vi.
  server.quarantine = () => problem(404, "NOT_FOUND");
  await page.getByRole("button", { name: "Làm mới" }).click();
  await expect(files(page)).toHaveCount(0);
});

test("tên và đường dẫn dài không làm ngăn Máy hay hộp thoại tràn ngang ở màn hẹp", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 800 });
  const server = await open(page);
  const long = { ...invoice, file_name: `${"ten_tep_dai_".repeat(20)}.dll`, path: `C:\\${"thu_muc_".repeat(60)}\\a.dll` };
  server.quarantine = () => ok(held({ items: [long] }));
  server.exceptions = () => ok({ items: [{ ...exception, file_name: long.file_name, path: long.path }], next_cursor: null });
  await page.goto(machineURL);
  const fits = (scope: Locator) => scope.evaluate((node) => node.scrollWidth <= node.clientWidth);
  await expect(files(page)).toHaveCount(1);
  expect(await fits(panel(page))).toBe(true);
  await files(page).getByRole("button").click();
  expect(await fits(dialog(page))).toBe(true);
  await page.keyboard.press("Escape");
  await exceptions(page).getByRole("button").click();
  expect(await fits(page.getByRole("dialog", { name: /^Gỡ ngoại lệ/ }))).toBe(true);
});

const alertID = "9d1c4e0b7a52f36c8e4410d9b7c25a6f03e18b94d7c6a5120f3e9b8d7c6a5e41";
const sample = { event_id: "e".repeat(64), agent_id: machine.agent_id, time: "2026-12-29T05:30:00.000Z", expires_at: "2027-03-29T05:30:00.000Z", disposition_id: 3 };
const eventItem = { event_id: sample.event_id, agent_id: machine.agent_id, hostname: "KT-05", class_uid: 2004, status_id: 1, ocsf_version: "1.4.0",
  time: sample.time, received_at: sample.time, ingest_time: sample.time };

// Mở chi tiết một cảnh báo có một tệp bị cách ly. itemID là mã mục Agent gửi, null với Agent bản cũ.
async function openAlert(page: Page, itemID: string | null, role?: string) {
  const server = await open(page, role);
  const alert: AlertDetail = {
    alert_id: alertID, source: "endpoint", rule_id: "0190f3c2-7a11-7c55-9d0e-2b6f0c1d4e5f", rule_version: 1, title: "Cảnh báo tại máy", attack: [], severity_id: 4,
    risk_score: 70, entity_fields: ["edr.agent_id"], entity_value: machine.agent_id, event_count: 1, partial: false, first_seen_at: sample.time,
    last_seen_at: sample.time, last_received_at: sample.time, status: "new", status_seq: 1, events_after_close: null, still_active: false, account_name: "",
    agent_count: 1, latest_hostname: "KT-05", description: "", agents_outside_scope: false, observables: [], events: [sample], pulses: [], history: [], ioc: null,
    agents: [{ agent_id: machine.agent_id, group_id: accounting, hostname: "KT-05", last_seen_at: sample.time, connection_ip: "" }],
  };
  await page.route(`**/api/v1/alerts/${alertID}`, (route) => route.fulfill({ json: alert }));
  await page.route(`**/api/v1/alerts/${alertID}/events`, (route) => route.fulfill({ json: { items: [{ ...sample, state: "readable", event: eventItem, quarantine_item_id: itemID }] } }));
  await page.goto(`/alerts/${alertID}`);
  return { server, events: page.getByRole("region", { name: "Sự kiện mẫu" }) };
}

test("khôi phục từ cảnh báo: hỏi đúng mục, xét chặn theo nhóm hiện tại của Máy, ghi lại cảnh báo", async ({ page }) => {
  const { server, events } = await openAlert(page, invoice.item_id);
  server.policy = ok(blocking);
  server.write = () => ok({ command_id: commandID, existing: true });
  await events.getByRole("button", { name: /^Khôi phục tệp của KT-05/ }).click();
  await expect(dialog(page)).toContainText("được phép trên KT-05");
  // Phần này hiện ra sau dòng chờ: câu người dùng sắp đồng ý phải được đọc lên.
  await expect(dialog(page).getByText(/hoadon\.dll sẽ về/)).toBeFocused();
  await expect(dialog(page)).toHaveAccessibleDescription(/được phép trên KT-05 từ nay/);
  await expect(dialog(page).getByRole("status")).toHaveText("Tệp vẫn không chạy được vì đang bị chặn ở nhóm Toàn tổ chức.");
  await dialog(page).getByRole("button", { name: "Khôi phục" }).click();
  await expect(page).toHaveURL(`/commands/${commandID}`);
  expect(server.sent[0]!.body).toMatchObject({ item_id: invoice.item_id, alert_id: alertID });
  expect(server.reads).toContain(`quarantine?agent_id=${machine.agent_id}&item_id=${invoice.item_id}`);
});

test("từ cảnh báo: tệp chưa thấy trong danh sách thì không nói là đã mất, đọc lại thì thấy; tệp đã rời thì nói đã rời", async ({ page }) => {
  await page.clock.setFixedTime(new Date(now));
  const { server, events } = await openAlert(page, invoice.item_id);
  server.quarantine = () => ok(held({ items: [], incomplete: true }));
  const button = events.getByRole("button", { name: /^Khôi phục tệp/ });
  await button.focus();
  await page.keyboard.press("Enter");
  await expect(dialog(page)).toContainText("Chưa thấy tệp này trong danh sách cách ly của KT-05.");
  await expect(dialog(page)).toContainText("Đợi một chút rồi đọc lại."); // Sự kiện mới 35 phút.
  await expect(dialog(page)).toContainText("Bản kê gần nhất 08:02 hôm nay.");
  await expect(dialog(page)).toContainText("Danh sách chưa đủ");
  await expect(dialog(page)).not.toContainText("đã rời");
  await expect(dialog(page).getByRole("button", { name: "Khôi phục" })).toHaveCount(0);

  server.quarantine = () => unavailable;
  await dialog(page).getByRole("button", { name: "Đọc lại" }).click();
  await expect(dialog(page).getByRole("alert")).toContainText("Chưa đọc được danh sách cách ly.");
  server.quarantine = () => ok(held());
  await dialog(page).getByRole("button", { name: "Đọc lại" }).click();
  await expect(dialog(page).getByRole("button", { name: "Khôi phục" })).toBeEnabled();
  await page.keyboard.press("Escape");
  await expect(button).toBeFocused();

  server.quarantine = () => ok(held({ items: [{ ...invoice, gone: true }] }));
  await button.click();
  await expect(dialog(page)).toContainText("Tệp hoadon.dll đã rời khu cách ly của KT-05: đã được khôi phục hoặc đã bị xoá.");
  await expect(dialog(page)).not.toContainText("Chưa thấy");
  await dialog(page).getByRole("button", { name: "Đóng" }).click();
  server.quarantine = () => ok(held({ can_restore: false }));
  await button.click();
  await expect(dialog(page)).toContainText("Bản cài đã kết thúc, hoặc Agent chưa hỗ trợ khôi phục tệp.");
  await expect(dialog(page).getByRole("button", { name: "Khôi phục" })).toHaveCount(0);
});

test("từ cảnh báo cũ: chưa thấy tệp thì không khuyên đợi", async ({ page }) => {
  await page.clock.setFixedTime(new Date("2027-02-07T06:05:00Z")); // 40 ngày sau sự kiện.
  const { server, events } = await openAlert(page, invoice.item_id);
  server.quarantine = () => ok(held({ items: [] }));
  await events.getByRole("button", { name: /^Khôi phục tệp/ }).click();
  await expect(dialog(page)).toContainText("Tệp có thể đã được khôi phục hoặc bị xoá: danh sách chỉ nhớ tệp đã rời trong 30 ngày.");
  await expect(dialog(page)).not.toContainText("Đợi một chút");
});

test("Agent bản cũ không gửi mã mục, không đọc được sự kiện, hoặc người xem là Read-only: thay nút bằng liên kết sang tệp cách ly của Máy", async ({ page }) => {
  const { server, events } = await openAlert(page, null);
  await expect(events.getByRole("link", { name: "Xem tệp cách ly của KT-05" })).toHaveAttribute("href", machineURL);
  await expect(events.getByRole("button", { name: /Khôi phục/ })).toHaveCount(0);
  expect(server.reads).toContain("machines?q=KT-05&limit=100");
  // Bản cài đã bị thay nên không còn Máy nào dùng nó.
  server.machines = [{ ...machine, agent_id: "77b0c8c2-0f5e-4c0c-9b5d-3f0c5f0e8a21" }];
  await page.reload();
  await expect(events.getByRole("link", { name: "Mở trang Máy để xem tệp cách ly của KT-05" })).toHaveAttribute("href", "/machines");

  // Event Search dừng thì không biết mã mục: không có nút, nhưng vẫn có đường sang trang Máy để khôi phục (LLD 9.4 mục 11).
  server.machines = [machine];
  await page.route(`**/api/v1/alerts/${alertID}/events`, (route) => route.fulfill({ status: 503, json: { code: "TEMPORARILY_UNAVAILABLE" } }));
  await page.reload();
  await expect(events.getByRole("alert")).toBeVisible();
  await expect(events.getByRole("link", { name: "Xem tệp cách ly của KT-05" })).toHaveAttribute("href", machineURL);
  await expect(events.getByRole("button", { name: /Khôi phục/ })).toHaveCount(0);

  const reader = await page.context().newPage();
  const { events: readerEvents } = await openAlert(reader, invoice.item_id, "read_only");
  await expect(readerEvents.getByRole("link", { name: "Xem tệp cách ly của KT-05" })).toBeVisible();
  await expect(readerEvents.getByRole("button", { name: /Khôi phục/ })).toHaveCount(0);
});
