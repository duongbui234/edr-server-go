import { expect, test, type Page } from "@playwright/test";
import type { Command, CommandTarget } from "../src/commands/contracts";
import type { Machine, MachineDetail } from "../src/machines/contracts";

const created = "2026-12-25T07:35:10Z";
const group = { group_id: "6f1d1c58-4b4e-4c7e-9a3e-5d1f0c2b7a11", name: "Kế toán", created_at: created };
const machine: Machine = {
  machine_id: "5d2f8b34-7c1a-4e96-b0d3-6f4a9c8e2b17",
  identity_status: "verified",
  hostname: "KT-05",
  group_id: group.group_id,
  agent_id: "0b9e6c1e-52a0-4c58-8a53-0d3a8f6b1c05",
  agent_version: "1.4.0",
  connection: "online",
  lifecycle: "active",
  last_seen_at: created,
};
const certificate = { serial_hex: "1a2b", not_before: created, not_after: "2030-12-25T00:00:00Z", revoked_at: null };
const detail: MachineDetail = {
  ...machine, os_version: "Windows 11 Pro", connection_ip: "10.20.30.40", session_opened_at: created, certificate,
  uninstall_secret_status: "stored", supports_scan: true, last_scan: null, installations: [],
};
const command: Command = {
  command_id: "c1a7e0d2-3b54-4f1e-9c86-5a2b7d9e4f10",
  batch_id: "7f3a1c9e-6f0f-4b42-9f0e-2d1f3c5b7a90",
  scan_mode: "quick", state: "pending", agent_id: machine.agent_id, machine_id: machine.machine_id, hostname: "KT-05",
  created_by_name: "lan", created_at: created, expires_at: "2026-12-26T07:35:10Z",
  sent_at: null, received_at: null, started_at: null, finished_at: null, ended_at: null, last_activity_at: created,
  num_files: null, num_detections: null, reason: null, detail: null, cancel_reason: null, cancelled_by_name: null, alert_id: null,
};
const commandURL = `/commands/${command.command_id}`;
const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/;

type Reply = { status: number; json: unknown } | "mất mạng";
const target = (change: Partial<CommandTarget>): Reply => ({ status: 200, json: { batch_id: command.batch_id, targets: [{
  agent_id: machine.agent_id, hostname: "KT-05", result: "created", command_id: command.command_id, machine_id: machine.machine_id,
  ended_reason: null, ...change,
}] } });
const problem = (status: number, code: string): Reply => ({ status, json: { code, message: "Fixture", request_id: "fixture" } });

// Mở Console với vai trò role và một Máy KT-05. machineDetail là hồ sơ Máy trả về. Trả danh sách thân các yêu cầu
// quét đã nhận; replies là các câu trả lời lần lượt cho chúng.
async function open(page: Page, { role = "soc_analyst", machineDetail = detail, replies = [] as Reply[] } = {}) {
  const sent: Record<string, unknown>[] = [];
  await page.route("**/api/v1/auth/session", (route) => route.fulfill({ json: {
    user_id: "aaf55c44-85fa-4e20-9ab0-69b04c48350a", role, password_change_required: false, csrf_token: "a".repeat(43),
    idle_expires_at: "2027-01-01T00:00:00Z", absolute_expires_at: "2027-01-01T12:00:00Z",
  } }));
  await page.route("**/api/v1/auth/session/activity", (route) => route.fulfill({ status: 204 }));
  await page.route(/\/api\/v1\/machines(?:\?|$)/, (route) => route.fulfill({ json: { items: [machine], groups: [group], next_cursor: null } }));
  await page.route(`**/api/v1/machines/${machine.machine_id}`, (route) => route.fulfill({ json: machineDetail }));
  await page.route("**/api/v1/commands", (route) => {
    expect(route.request().method()).toBe("POST");
    expect(route.request().headers()["x-csrf-token"]).toBe("a".repeat(43));
    sent.push(route.request().postDataJSON());
    const reply = replies[sent.length - 1];
    return reply === "mất mạng" ? route.abort() : route.fulfill(reply);
  });
  return sent;
}

// Trả hồ sơ của lệnh theo current() và đếm số lần đọc.
async function serveCommand(page: Page, current: () => Reply) {
  const reads = { count: 0 };
  await page.route(`**/api/v1${commandURL}`, (route) => {
    expect(route.request().method()).toBe("GET");
    reads.count++;
    const reply = current();
    return reply === "mất mạng" ? route.abort() : route.fulfill(reply);
  });
  return reads;
}
const found = (change: Partial<Command>): Reply => ({ status: 200, json: { ...command, ...change } });

const panel = (page: Page) => page.getByRole("dialog", { name: "KT-05" });
const scanDialog = (page: Page) => page.getByRole("dialog", { name: "Quét Máy" });

test("bấm Quét ngay bằng bàn phím, chọn kiểu quét và hạn rồi mở lệnh vừa tạo", async ({ page }) => {
  const sent = await open(page, { replies: [target({})] });
  await serveCommand(page, () => found({}));

  await page.goto(`/machines?machine_id=${machine.machine_id}`);
  const button = panel(page).getByRole("button", { name: "Quét ngay" });
  await button.focus();
  await page.keyboard.press("Enter");
  const dialog = scanDialog(page);
  await expect(dialog.getByRole("checkbox", { name: /KT-05/ })).toBeChecked();
  await expect(dialog.getByText("Đã chọn 1/100")).toBeVisible();
  await expect(dialog.getByRole("radio", { name: "Quét nhanh" })).toBeChecked();
  await expect(dialog.getByLabel("Hạn của lệnh")).toHaveValue("86400");
  expect(await dialog.getByLabel("Hạn của lệnh").locator("option").allInnerTexts()).toEqual(["1 giờ", "24 giờ", "3 ngày", "7 ngày"]);

  // Escape chỉ đóng hộp thoại, ngăn Máy vẫn mở và nút nhận lại tiêu điểm.
  await page.keyboard.press("Escape");
  await expect(dialog).toHaveCount(0);
  await expect(button).toBeFocused();
  await page.keyboard.press("Enter");

  await dialog.getByRole("radio", { name: "Quét nhanh" }).focus();
  await page.keyboard.press("ArrowDown");
  await expect(dialog.getByRole("radio", { name: "Quét toàn bộ" })).toBeChecked();
  await dialog.getByLabel("Hạn của lệnh").selectOption({ label: "7 ngày" });
  await dialog.getByRole("button", { name: "Quét", exact: true }).click();

  await expect(page).toHaveURL(commandURL);
  await expect(page.getByRole("heading", { name: "Chi tiết lệnh" })).toBeFocused();
  await expect(page.getByText(/đang có lệnh/)).toHaveCount(0);
  expect(sent).toEqual([{
    batch_id: expect.stringMatching(uuid), kind: "scan", agent_ids: [machine.agent_id], scan_mode: "full", expires_in_seconds: 604_800, alert_id: null,
  }]);
});

// LLD 9.3 mục 9: gửi lại đúng nội dung cũ giữ batch_id, đổi lựa chọn thì sinh ID mới.
test("gửi lại sau lỗi giữ nguyên mã đợt, đổi lựa chọn thì có mã mới", async ({ page }) => {
  const sent = await open(page, { replies: ["mất mạng", problem(503, "TEMPORARILY_UNAVAILABLE"), problem(503, "TEMPORARILY_UNAVAILABLE"), target({})] });
  await serveCommand(page, () => found({}));

  await page.goto(`/machines?machine_id=${machine.machine_id}`);
  await panel(page).getByRole("button", { name: "Quét ngay" }).click();
  const dialog = scanDialog(page);
  await dialog.getByRole("button", { name: "Quét", exact: true }).click();
  await expect(dialog.getByRole("alert")).toHaveText("Chưa biết lệnh đã được tạo hay chưa. Bấm Thử lại sẽ không tạo thêm lệnh.");
  await dialog.getByRole("button", { name: "Thử lại" }).click();
  await expect.poll(() => sent.length).toBe(2);
  await expect(dialog.getByRole("alert")).toBeVisible();

  await dialog.getByRole("radio", { name: "Quét toàn bộ" }).check();
  await expect(dialog.getByRole("alert")).toHaveCount(0);
  await dialog.getByRole("button", { name: "Quét", exact: true }).click();
  await expect.poll(() => sent.length).toBe(3);
  await dialog.getByLabel("Hạn của lệnh").selectOption({ label: "1 giờ" });
  await dialog.getByRole("button", { name: "Quét", exact: true }).click();
  await expect(page).toHaveURL(commandURL);

  const ids = sent.map((body) => body.batch_id);
  expect(ids[1]).toBe(ids[0]);
  expect(sent[1]).toEqual(sent[0]);
  expect(new Set(ids).size).toBe(3);

  // Mở lại hộp thoại là một yêu cầu mới.
  await page.goBack();
  await panel(page).getByRole("button", { name: "Quét ngay" }).click();
  await dialog.getByRole("button", { name: "Quét", exact: true }).click();
  await expect.poll(() => sent.length).toBe(5);
  expect(ids).not.toContain(sent[4].batch_id);
});

test("Máy đang có lệnh thì mở lệnh đó và nói chưa tạo lệnh mới", async ({ page }) => {
  await open(page, { replies: [target({ result: "existing" })] });
  await serveCommand(page, () => found({ state: "running", scan_mode: "full" }));
  await page.goto(`/machines?machine_id=${machine.machine_id}`);
  await panel(page).getByRole("button", { name: "Quét ngay" }).click();
  await scanDialog(page).getByRole("button", { name: "Quét", exact: true }).click();
  await expect(page).toHaveURL(commandURL);
  await expect(page.getByText("KT-05 đang có lệnh quét toàn bộ chưa kết thúc, chưa tạo lệnh mới.")).toBeVisible();
});

test("Máy bị từ chối thì hộp thoại ở lại, nêu tên và lý do, không còn nút Quét", async ({ page }) => {
  const sent = await open(page, { replies: [target({ result: "out_of_scope", hostname: null, command_id: null, machine_id: null }),
    target({ result: "agent_ended", command_id: null, ended_reason: "replaced" }), problem(503, "TEMPORARILY_UNAVAILABLE")] });
  await page.goto(`/machines?machine_id=${machine.machine_id}`);
  const button = panel(page).getByRole("button", { name: "Quét ngay" });
  await button.click();
  const dialog = scanDialog(page);
  await dialog.getByRole("button", { name: "Quét", exact: true }).click();
  // Server không trả tên Máy ngoài phạm vi; tên lấy từ chỗ người dùng vừa bấm.
  await expect(dialog.getByRole("listitem")).toHaveText(/KT-05.*Không có Máy này, hoặc Máy ngoài phạm vi của bạn/);
  await expect(dialog.getByText("Chưa tạo lệnh nào.")).toBeVisible();
  await expect(dialog.getByRole("button", { name: "Quét", exact: true })).toHaveCount(0);
  await expect(dialog.getByRole("link")).toHaveCount(0);
  await dialog.getByRole("button", { name: "Đóng" }).click();
  await expect(dialog).toHaveCount(0);
  await expect(button).toBeFocused();

  // Bản cài bị thay sau lần đọc hồ sơ gần nhất, nên trang vẫn đang giữ bản cài cũ.
  await button.click();
  const replacement = "77b0c8c2-0f5e-4c0c-9b5d-3f0c5f0e8a21";
  await page.route(`**/api/v1/machines/${machine.machine_id}`, (route) => route.fulfill({ json: { ...detail, agent_id: replacement } }));
  await dialog.getByRole("button", { name: "Quét", exact: true }).click();
  await expect(dialog.getByRole("listitem")).toContainText("Bản cài này đã bị thay");
  await dialog.getByRole("link", { name: /quét bản cài hiện hành/ }).click();
  await expect(dialog).toHaveCount(0);
  await expect(page).toHaveURL(`/machines?machine_id=${machine.machine_id}`);
  // Hồ sơ được đọc lại ngay, không đợi nhịp 30 giây, nên lần quét này nhắm đúng bản cài mới.
  await expect(panel(page).getByText(replacement, { exact: true })).toBeVisible();
  await button.click();
  await dialog.getByRole("button", { name: "Quét", exact: true }).click();
  await expect.poll(() => sent.map((body) => body.agent_ids)).toEqual([[machine.agent_id], [machine.agent_id], [replacement]]);
});

// Trình duyệt chỉ cho trang chặn Escape khi vừa có thao tác khác của người dùng, nên bấm vài lần là nó tự đóng hộp.
test("bấm Escape nhiều lần lúc đang gửi thì hộp thoại vẫn ở lại để báo kết quả", async ({ page }) => {
  await open(page);
  let answer = () => {};
  const held = new Promise<void>((resolve) => { answer = resolve; });
  await page.route("**/api/v1/commands", async (route) => {
    await held;
    await route.fulfill(problem(503, "TEMPORARILY_UNAVAILABLE") as Exclude<Reply, string>);
  });
  await page.goto(`/machines?machine_id=${machine.machine_id}`);
  const button = panel(page).getByRole("button", { name: "Quét ngay" });
  await button.click();
  const dialog = scanDialog(page);
  await dialog.getByRole("button", { name: "Quét", exact: true }).click();
  await expect(dialog.getByRole("button", { name: "Đang gửi…" })).toBeVisible();
  for (let press = 0; press < 4; press++) {
    await page.keyboard.press("Escape");
    await expect(dialog).toBeVisible();
  }
  answer();
  await expect(dialog.getByRole("alert")).toHaveText("Chưa biết lệnh đã được tạo hay chưa. Bấm Thử lại sẽ không tạo thêm lệnh.");
  await expect(dialog.getByRole("button", { name: "Thử lại" })).toBeEnabled();

  // Gửi xong rồi thì Escape đóng hộp như thường, và nút mở lại được.
  await page.keyboard.press("Escape");
  await expect(dialog).toHaveCount(0);
  await expect(button).toBeFocused();
  await button.click();
  await expect(dialog.getByRole("button", { name: "Quét", exact: true })).toBeEnabled();
});

// Hộp thoại giữ mã đợt: mất hộp giữa chừng thì lần gửi sau là một yêu cầu khác, có thể tạo thêm lệnh.
for (const [name, items, reloaded] of [
  ["Máy rời danh sách", [], detail],
  ["hồ sơ tải lại không còn Agent hiện hành", [machine], { ...detail, agent_id: null, connection: null, lifecycle: null, certificate: null, supports_scan: false }],
] as [string, Machine[], MachineDetail][]) {
  test(`hộp thoại Quét đang mở không mất khi ${name}`, async ({ page }) => {
    await page.clock.install({ time: new Date(created) });
    const sent = await open(page, { replies: [problem(503, "TEMPORARILY_UNAVAILABLE"), problem(503, "TEMPORARILY_UNAVAILABLE")] });
    await page.goto("/machines");
    await page.getByRole("button", { name: /KT-05/ }).click();
    await panel(page).getByRole("button", { name: "Quét ngay" }).click();
    const dialog = scanDialog(page);
    await dialog.getByRole("button", { name: "Quét", exact: true }).click();
    await expect(dialog.getByRole("alert")).toBeVisible();

    await page.route(/\/api\/v1\/machines(?:\?|$)/, (route) => route.fulfill({ json: { items, groups: [group], next_cursor: null } }));
    await page.route(`**/api/v1/machines/${machine.machine_id}`, (route) => route.fulfill({ json: reloaded }));
    await page.clock.runFor(30_000);
    await expect(page.getByText(items.length ? "Máy chưa có Agent hiện hành." : "Máy đã rời kết quả hiện tại.")).toBeAttached();
    await expect(dialog.getByRole("alert")).toBeVisible();
    await dialog.getByRole("button", { name: "Thử lại" }).click();
    await expect.poll(() => sent.length).toBe(2);
    expect(sent[1]).toEqual(sent[0]);

    // Nút đã mở hộp không còn nhận tiêu điểm được, nên tiêu điểm về bảng thay vì rơi về đầu trang.
    // Đang gửi thì Escape cố ý không đóng hộp, và nút Thử lại có thể chưa kịp tắt lúc đó: bấm lại tới khi đóng được.
    await expect(async () => {
      await page.keyboard.press("Escape");
      await expect(dialog).toHaveCount(0, { timeout: 500 });
    }).toPass();
    await expect(page.getByRole("region", { name: "Danh sách Máy" })).toBeFocused();
  });
}

// Qua mốc 1024px, ngăn Máy đổi giữa cột bên và lớp phủ. Thu nhỏ cửa sổ hay phóng to trang đều đi qua mốc này.
test("đổi bề rộng khi hộp thoại Quét đang mở thì hộp vẫn ở trên ngăn Máy", async ({ page }) => {
  const sent = await open(page, { replies: [problem(503, "TEMPORARILY_UNAVAILABLE")] });
  await page.setViewportSize({ width: 1300, height: 800 });
  await page.goto(`/machines?machine_id=${machine.machine_id}`);
  const button = panel(page).getByRole("button", { name: "Quét ngay" });
  await button.click();
  const dialog = scanDialog(page);
  const mode = dialog.getByRole("radio", { name: "Quét toàn bộ" });
  await mode.check();
  for (const width of [900, 1300, 900]) {
    await page.setViewportSize({ width, height: 800 });
    await expect(panel(page)).toHaveCSS("position", width < 1024 ? "fixed" : "static");
    await expect(mode).toBeFocused();
  }
  // Bấm được nghĩa là không có gì che nút.
  await dialog.getByRole("button", { name: "Quét", exact: true }).click();
  await expect(dialog.getByRole("alert")).toBeVisible();
  expect(sent[0]).toMatchObject({ scan_mode: "full" });
  await dialog.getByRole("button", { name: "Huỷ" }).click();
  await expect(dialog).toHaveCount(0);
  await expect(button).toBeFocused();
});

test("không chọn Máy nào thì không gửi được", async ({ page }) => {
  await open(page);
  await page.goto(`/machines?machine_id=${machine.machine_id}`);
  await panel(page).getByRole("button", { name: "Quét ngay" }).click();
  const dialog = scanDialog(page);
  await dialog.getByRole("checkbox", { name: /KT-05/ }).uncheck();
  await expect(dialog.getByText("Đã chọn 0/100")).toBeVisible();
  await expect(dialog.getByText("Chọn ít nhất một Máy.")).toBeVisible();
  await expect(dialog.getByRole("button", { name: "Quét", exact: true })).toBeDisabled();
});

test("nút Quét ngay tắt kèm lý do; Read-only không thấy nút", async ({ page }) => {
  await open(page, { machineDetail: { ...detail, supports_scan: false } });
  await page.goto(`/machines?machine_id=${machine.machine_id}`);
  const button = panel(page).getByRole("button", { name: "Quét ngay" });
  await expect(button).toBeDisabled();
  await expect(button).toHaveAccessibleDescription("Agent chưa hỗ trợ nhận lệnh.");

  const readOnly = await page.context().newPage();
  await open(readOnly, { role: "read_only" });
  await readOnly.goto(`/machines?machine_id=${machine.machine_id}`);
  await expect(panel(readOnly).getByText("Windows 11 Pro")).toBeVisible();
  await expect(panel(readOnly).getByRole("button", { name: "Quét ngay" })).toHaveCount(0);
});

test("trang lệnh hỏi lại 3 giây trong 2 phút đầu, rồi 30 giây, và ngừng khi lệnh xong", async ({ page }) => {
  await page.clock.install({ time: new Date(created) });
  await open(page, { role: "read_only" });
  let current: Partial<Command> = {};
  const reads = await serveCommand(page, () => found(current));

  await page.goto(commandURL);
  const status = page.getByRole("status");
  await expect(status).toContainText("Chờ gửi");
  await expect(page.getByText("Tin cuối của Agent")).toHaveCount(0);
  await expect(page.getByText("Lần gửi gần nhất")).toHaveCount(0);
  expect(reads.count).toBe(1);

  current = { state: "sent", sent_at: created };
  await page.clock.runFor(3_000);
  await expect(status).toContainText("Đã gửi");
  await expect(page.getByText("Lần gửi gần nhất", { exact: true })).toBeVisible();
  expect(reads.count).toBe(2);

  current = { ...current, state: "received", received_at: created };
  await page.clock.runFor(3_000);
  await expect(status).toContainText("Đã nhận");
  await expect(page.getByText("Tin cuối của Agent", { exact: true })).toBeVisible();

  // Tab ẩn thì không hỏi; tab hiện lại thì hỏi ngay một lần.
  const beforeHidden = reads.count;
  await page.evaluate(() => {
    Object.defineProperty(document, "visibilityState", { configurable: true, value: "hidden" });
    document.dispatchEvent(new Event("visibilitychange", { bubbles: true }));
  });
  await page.clock.fastForward(120_000);
  expect(reads.count).toBe(beforeHidden);
  current = { ...current, state: "running", started_at: created };
  await page.evaluate(() => {
    Reflect.deleteProperty(document, "visibilityState");
    document.dispatchEvent(new Event("visibilitychange", { bubbles: true }));
  });
  await expect(status).toContainText("Đang chạy");

  // Đã quá 2 phút kể từ lúc mở trang: nhịp còn 30 giây.
  const slow = reads.count;
  await page.clock.runFor(27_000);
  expect(reads.count).toBe(slow);
  current = { ...current, state: "succeeded", finished_at: "2026-12-25T07:41:52Z", ended_at: "2026-12-25T07:41:52Z", num_files: 48213, num_detections: 1 };
  await page.clock.runFor(3_000);
  await expect(status).toContainText("Xong");
  await expect(page.getByText("Số tệp đã quét", { exact: true }).locator("+ dd")).toHaveText("48.213");
  await expect(page.getByText("Số phát hiện", { exact: true }).locator("+ dd")).toHaveText("1");
  const done = reads.count;
  await page.clock.fastForward(600_000);
  expect(reads.count).toBe(done);
  await expect(page.getByRole("link", { name: "KT-05" })).toHaveAttribute("href", `/machines?machine_id=${machine.machine_id}`);
});

test("không tìm thấy lệnh thì ngừng hỏi, để không sinh thêm dòng kiểm toán", async ({ page }) => {
  await page.clock.install({ time: new Date(created) });
  await open(page, { role: "read_only" });
  let reply = found({ state: "running" });
  const reads = await serveCommand(page, () => reply);
  await page.goto(commandURL);
  await expect(page.getByRole("status")).toContainText("Đang chạy");

  reply = problem(404, "NOT_FOUND");
  await page.clock.runFor(3_000);
  await expect(page.getByRole("alert")).toHaveText("Không tìm thấy lệnh.");
  await expect(page.getByText("Đang chạy")).toHaveCount(0);
  const stopped = reads.count;
  await page.clock.fastForward(600_000);
  await page.evaluate(() => document.dispatchEvent(new Event("visibilitychange", { bubbles: true })));
  expect(reads.count).toBe(stopped);
});

test("máy chủ lỗi thì giữ dữ liệu đã đọc và cho thử lại", async ({ page }) => {
  await page.clock.install({ time: new Date(created) });
  await open(page);
  let reply = problem(503, "TEMPORARILY_UNAVAILABLE");
  await serveCommand(page, () => reply);
  await page.goto(commandURL);
  await expect(page.getByRole("alert")).toContainText("Chưa đọc được lệnh.");
  reply = found({ state: "running" });
  await page.getByRole("button", { name: "Thử lại" }).click();
  await expect(page.getByRole("status")).toContainText("Đang chạy");
  await expect(page.getByRole("alert")).toHaveCount(0);

  reply = problem(503, "TEMPORARILY_UNAVAILABLE");
  await page.clock.runFor(3_000);
  await expect(page.getByRole("alert")).toContainText("Chưa đọc được lệnh.");
  await expect(page.getByRole("status")).toContainText("Đang chạy");
  await expect(page.getByRole("button", { name: "Thử lại" })).toBeVisible();
});

test("mã lệnh sai dạng trên địa chỉ không gọi API", async ({ page }) => {
  await open(page);
  const calls: string[] = [];
  page.on("request", (request) => { if (request.url().includes("/api/v1/commands")) calls.push(request.url()); });
  await page.goto("/commands/c1");
  await expect(page.getByRole("alert")).toHaveText("Mã lệnh không hợp lệ.");
  expect(calls).toEqual([]);
});

// Lời của Agent chỉ là văn bản: không thành HTML hay liên kết (LLD 9.3 mục 8).
test("lệnh lỗi hiện lý do và nguyên văn lời của Agent", async ({ page }) => {
  await open(page);
  await serveCommand(page, () => found({
    state: "failed", sent_at: created, received_at: created, finished_at: created, ended_at: created, reason: "scan_engine",
    detail: '<a href="https://evil.test">mở</a>', alert_id: "9d1c4e0b7a52f36c8e4410d9b7c25a6f03e18b94d7c6a5120f3e9b8d7c6a5e41",
  }));
  await page.goto(commandURL);
  await expect(page.getByRole("status")).toContainText("Lỗi");
  await expect(page.getByText("Bộ quét gặp lỗi")).toBeVisible();
  await expect(page.getByText("Dừng lúc", { exact: true })).toBeVisible();
  await expect(page.getByText("Số tệp đã quét", { exact: true })).toHaveCount(0);
  await expect(page.getByText('<a href="https://evil.test">mở</a>')).toBeVisible();
  await expect(page.getByRole("link", { name: "mở", exact: true })).toHaveCount(0);
  await expect(page.getByRole("link", { name: "Mở cảnh báo" })).toHaveAttribute("href",
    "/alerts/9d1c4e0b7a52f36c8e4410d9b7c25a6f03e18b94d7c6a5120f3e9b8d7c6a5e41");
});

// Mốc kết thúc của lệnh không có kết quả là giờ server ghi, vì Agent không báo gì.
test("lệnh hết hạn hiện giờ server ghi kết thúc", async ({ page }) => {
  await open(page);
  await serveCommand(page, () => found({ state: "expired", ended_at: "2026-12-26T07:35:10Z" }));
  await page.goto(commandURL);
  await expect(page.getByRole("status")).toContainText("Hết hạn");
  await expect(page.getByText("Server ghi kết thúc", { exact: true }).locator("+ dd")).toHaveText(
    new Intl.DateTimeFormat("vi-VN", { dateStyle: "short", timeStyle: "medium" }).format(new Date("2026-12-26T07:35:10Z")));
});

// Mỗi trạng thái có icon riêng bên cạnh chữ, để không phân biệt chỉ bằng màu.
test("mười trạng thái có chữ và icon khác nhau", async ({ page }) => {
  await open(page);
  let state: Command["state"] = "pending";
  await serveCommand(page, () => found({ state }));
  const icons = new Set<string>();
  for (const [next, label] of [["pending", "Chờ gửi"], ["sent", "Đã gửi"], ["received", "Đã nhận"], ["running", "Đang chạy"],
    ["succeeded", "Xong"], ["failed", "Lỗi"], ["interrupted", "Bị gián đoạn"], ["expired", "Hết hạn"], ["cancelled", "Đã huỷ"],
    ["unknown", "Không rõ kết quả"]] as const) {
    state = next;
    await page.goto(commandURL);
    const badge = page.getByRole("status").getByText(label, { exact: true });
    await expect(badge).toBeVisible();
    icons.add(await badge.locator("svg").innerHTML());
  }
  expect(icons.size).toBe(10);
});

// Nhận các yêu cầu huỷ và lần lượt trả replies.
async function serveCancel(page: Page, replies: Reply[]) {
  const calls = { count: 0 };
  await page.route(`**/api/v1${commandURL}/cancel`, (route) => {
    expect(route.request().method()).toBe("POST");
    expect(route.request().headers()["x-csrf-token"]).toBe("a".repeat(43));
    const reply = replies[calls.count++];
    return reply === "mất mạng" ? route.abort() : route.fulfill(reply);
  });
  return calls;
}
const cancelButton = (page: Page) => page.getByRole("button", { name: "Huỷ lệnh" });
const cancelDialog = (page: Page) => page.getByRole("dialog", { name: "Huỷ lệnh quét KT-05?" });

test("huỷ lệnh đang chờ gửi bằng bàn phím, có hỏi lại", async ({ page }) => {
  await open(page);
  await serveCommand(page, () => found({}));
  const cancelled = { state: "cancelled", ended_at: "2026-12-25T07:36:00Z", cancel_reason: "user", cancelled_by_name: "lan" } as const;
  const calls = await serveCancel(page, [{ status: 200, json: { ...command, ...cancelled } }]);
  await page.goto(commandURL);
  await cancelButton(page).focus();
  await page.keyboard.press("Enter");
  await expect(cancelDialog(page)).toContainText("Máy sẽ không quét theo lệnh này nữa.");
  await page.keyboard.press("Escape");
  await expect(cancelDialog(page)).toHaveCount(0);
  await expect(cancelButton(page)).toBeFocused();
  expect(calls.count).toBe(0);

  await page.keyboard.press("Enter");
  await cancelDialog(page).getByRole("button", { name: "Huỷ lệnh" }).focus();
  await page.keyboard.press("Enter");
  await expect(page.getByRole("status")).toContainText("Đã huỷ");
  await expect(cancelDialog(page)).toHaveCount(0);
  await expect(cancelButton(page)).toHaveCount(0);
  await expect(page.getByRole("heading", { name: "Chi tiết lệnh" })).toBeFocused();
  expect(calls.count).toBe(1);
});

test("huỷ không kịp thì nói lệnh đã gửi đi và hiện trạng thái mới", async ({ page }) => {
  await open(page);
  let current = found({});
  await serveCommand(page, () => current);
  await serveCancel(page, [problem(409, "COMMAND_ALREADY_SENT")]);
  await page.goto(commandURL);
  await cancelButton(page).click();
  current = found({ state: "running", sent_at: created, received_at: created, started_at: created });
  await cancelDialog(page).getByRole("button", { name: "Huỷ lệnh" }).click();
  await expect(page.getByRole("alert")).toHaveText("Lệnh đã được gửi tới Agent nên không huỷ được nữa.");
  await expect(page.getByRole("status")).toContainText("Đang chạy");
  await expect(cancelButton(page)).toHaveCount(0);
  await expect(page.getByRole("heading", { name: "Chi tiết lệnh" })).toBeFocused();
});

test("huỷ gặp lỗi máy chủ thì hộp ở lại để thử lại", async ({ page }) => {
  await open(page);
  await serveCommand(page, () => found({}));
  const calls = await serveCancel(page, [problem(503, "TEMPORARILY_UNAVAILABLE"), { status: 200, json: { ...command, state: "cancelled", ended_at: created, cancel_reason: "user", cancelled_by_name: "lan" } }]);
  await page.goto(commandURL);
  await cancelButton(page).click();
  await cancelDialog(page).getByRole("button", { name: "Huỷ lệnh" }).click();
  await expect(cancelDialog(page).getByRole("alert")).toBeVisible();
  await cancelDialog(page).getByRole("button", { name: "Huỷ lệnh" }).click();
  await expect(page.getByRole("status")).toContainText("Đã huỷ");
  expect(calls.count).toBe(2);
});

test("nút Huỷ lệnh chỉ có khi lệnh chờ gửi, và Read-only không thấy", async ({ page }) => {
  await open(page);
  await serveCommand(page, () => found({ state: "sent", sent_at: created }));
  await page.goto(commandURL);
  await expect(page.getByRole("status")).toContainText("Đã gửi");
  await expect(cancelButton(page)).toHaveCount(0);

  await page.unrouteAll();
  await open(page, { role: "read_only" });
  await serveCommand(page, () => found({}));
  await page.goto(commandURL);
  await expect(page.getByRole("status")).toContainText("Chờ gửi");
  await expect(cancelButton(page)).toHaveCount(0);
});
