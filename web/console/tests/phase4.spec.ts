import { randomUUID } from "node:crypto";
import { expect, test, type Page } from "@playwright/test";
import { auditRows, compose, docker, login, newUser, tabTo, writeHeaders } from "./lab";

// Các ca Web Console của Phase 4 trên lab thật. Chạy qua make lab-console, sau phase3.spec.ts.

const env = process.env;

// Bốn Máy của ca quét. commands là vai của Agent: "off" là Agent bản cũ, chưa biết nhận lệnh.
const machines = [
  { host: "KT-41", commands: "on" }, { host: "KT-42", commands: "on" }, { host: "KT-43", commands: "off" }, { host: "KT-44", commands: "on" },
];

// session chạy Agent giả lập của một Máy trong nền, đăng ký nếu chưa. lab-console dọn container này khi xong.
function session({ host, commands }: (typeof machines)[number], token: string) {
  return compose(["run", "-d", "--no-deps", "--name", `${env.EDR_PHASE1_COMPOSE_PROJECT}-${host}`,
    "-e", `EDR_AGENT_SIM_STATE_FILE=/var/lib/edr-agent-sim/p4-${host}.db`, "-e", `EDR_AGENT_SIM_HOSTNAME=${host}`,
    "-e", `EDR_AGENT_SIM_COMMANDS=${commands}`, "-e", "EDR_AGENT_SIM_ENROLL_TOKEN", "agent-sim", "session"], { EDR_AGENT_SIM_ENROLL_TOKEN: token });
}

// stopSession tắt êm và gỡ Agent của Máy host; không có container đó thì thôi, để finally gọi được ở mọi lúc.
async function stopSession(host: string) {
  const name = `${env.EDR_PHASE1_COMPOSE_PROJECT}-${host}`;
  await docker(["stop", "--time", "20", name]).catch(() => {});
  await docker(["rm", "-f", name]).catch(() => {});
}

const panel = (page: Page, host: string) => page.getByRole("dialog", { name: host });
const scanDialog = (page: Page) => page.getByRole("dialog", { name: "Quét Máy" });
const machineList = (page: Page) => page.getByRole("region", { name: "Danh sách Máy" });

// openMachine mở ngăn chi tiết của Máy host từ trang Máy.
async function openMachine(page: Page, host: string) {
  await page.goto("/machines");
  await page.getByRole("searchbox", { name: "Tìm Máy" }).fill(host);
  await machineList(page).getByRole("button", { name: new RegExp(host) }).click();
  await expect(panel(page, host).getByRole("heading", { name: "Tổng quan" })).toBeVisible();
}

// expectDone chờ trang chi tiết lệnh tự làm mới tới Xong, với số liệu cố định của bộ quét giả.
async function expectDone(page: Page) {
  await expect(page.getByRole("status").filter({ hasText: "Xong" })).toBeVisible({ timeout: 30_000 });
  await expect(page.getByText("Số tệp đã quét", { exact: true }).locator("+ dd")).toHaveText("48.213");
}

// Nghiệm thu Đợt 1: từ lúc bấm trên trang tới lúc có kết quả đi hết đường thật (API Gateway, Agent Management, Redpanda,
// Agent Gateway, Agent giả lập và đường về).
test("Phase 4 · Quét từ trang Máy, nhiều Máy, từ cảnh báo, huỷ lệnh và Read-only", async ({ page, context, browser, baseURL }) => {
  test.skip(!env.EDR_PHASE1_COMPOSE_PROJECT, "Cần lab Compose của make lab-console.");
  test.setTimeout(300_000);
  const origin = new URL(baseURL!).origin;

  await compose(["exec", "-T", "agent-management", "/app/edr-agent-management", "group", "create", "--name", "p4-quet"]);
  const token = await compose(["exec", "-T", "agent-management", "/app/edr-agent-management",
    "token", "create", "--group", "p4-quet", "--max-uses", String(machines.length)]);
  for (const machine of machines) await session(machine, token);

  await login(page, env.EDR_CONSOLE_TEST_USERNAME!, env.EDR_CONSOLE_TEST_PASSWORD!);
  const soc = await newUser(context, browser, baseURL!, "p4-soc", "soc_analyst");
  const reader = await newUser(context, browser, baseURL!, "p4-chi-xem", "read_only");
  try {
    const socPage = await soc.context.newPage();
    await login(socPage, "p4-soc", soc.password);
    await socPage.goto("/machines");
    await socPage.getByRole("searchbox", { name: "Tìm Máy" }).fill("KT-4");
    await expect(async () => {
      await socPage.getByRole("button", { name: "Làm mới" }).click();
      await expect(machineList(socPage).getByRole("cell", { name: "Online", exact: true })).toHaveCount(4, { timeout: 2_000 });
    }).toPass({ timeout: 60_000 });

    // Một Máy, chỉ dùng bàn phím từ nút Quét ngay.
    await openMachine(socPage, "KT-41");
    await tabTo(socPage, panel(socPage, "KT-41").getByRole("button", { name: "Quét ngay" }));
    await socPage.keyboard.press("Enter");
    await tabTo(socPage, scanDialog(socPage).getByRole("button", { name: "Quét", exact: true }));
    await socPage.keyboard.press("Enter");
    await expect(socPage).toHaveURL(/\/commands\/[0-9a-f-]{36}$/);
    await expectDone(socPage);
    await socPage.getByRole("link", { name: "KT-41" }).click();
    const history = panel(socPage, "KT-41").getByRole("list", { name: "Lịch sử lệnh" }).getByRole("listitem");
    await expect(history).toHaveCount(1);
    await expect(history).toContainText("48.213 tệp, 1 phát hiện");
    // Báo cáo quét đi luồng khác với kết quả lệnh nên có thể tới sau.
    await expect(async () => {
      await socPage.getByRole("button", { name: "Làm mới" }).first().click();
      await expect(panel(socPage, "KT-41").getByRole("link", { name: "Mở lệnh quét này" })).toBeVisible({ timeout: 2_000 });
    }).toPass({ timeout: 30_000 });

    // Agent bản cũ: nút tắt kèm lý do.
    await openMachine(socPage, "KT-43");
    await expect(panel(socPage, "KT-43").getByRole("button", { name: "Quét ngay" })).toBeDisabled();
    await expect(panel(socPage, "KT-43")).toContainText("Agent chưa hỗ trợ nhận lệnh.");

    // Máy vừa tắt: lệnh chờ.
    await stopSession("KT-44");
    await openMachine(socPage, "KT-44");
    await panel(socPage, "KT-44").getByRole("button", { name: "Quét ngay" }).click();
    await scanDialog(socPage).getByRole("button", { name: "Quét", exact: true }).click();
    await expect(socPage.getByRole("status").filter({ hasText: "Chờ gửi" })).toBeVisible();
    const waiting = new URL(socPage.url()).pathname;

    // Nhiều Máy: hai Máy có lệnh mới, một Agent bản cũ, một Máy đã có lệnh. Hộp thoại ở lại và nêu từng Máy.
    await socPage.goto("/machines");
    await socPage.getByRole("searchbox", { name: "Tìm Máy" }).fill("KT-4");
    await expect(machineList(socPage).getByRole("checkbox", { name: /^Chọn KT-4/ })).toHaveCount(4);
    await socPage.getByRole("checkbox", { name: "Chọn mọi Máy đang hiện" }).check();
    await socPage.getByRole("region", { name: "Máy đã chọn" }).getByRole("button", { name: "Quét ngay" }).click();
    await expect(scanDialog(socPage)).toContainText("Đã chọn 4/100");
    await scanDialog(socPage).getByRole("button", { name: "Quét", exact: true }).click();
    await expect(scanDialog(socPage).getByRole("status")).toHaveText("Đã tạo lệnh cho 2 Máy.");
    const refused = scanDialog(socPage).getByRole("listitem");
    await expect(refused).toHaveCount(2);
    await expect(refused.filter({ hasText: "KT-43" })).toContainText("Agent chưa hỗ trợ nhận lệnh");
    await expect(refused.filter({ hasText: "KT-44" }).getByRole("link")).toHaveAttribute("href", waiting);
    await scanDialog(socPage).getByRole("link", { name: "Xem các lệnh đã tạo" }).click();
    await expect(socPage.getByRole("list", { name: "Số lệnh theo trạng thái" }).getByRole("listitem")).toHaveText(["Xong 2"], { timeout: 30_000 });

    // Lọc "Của tôi" và Chờ gửi, mở lệnh đang chờ rồi huỷ.
    await socPage.goto("/commands");
    await socPage.getByRole("checkbox", { name: "Chờ gửi" }).check();
    await socPage.getByRole("button", { name: "Của tôi" }).click();
    await expect(socPage).toHaveURL("/commands?states=pending&created_by_name=p4-soc");
    const commands = socPage.getByRole("region", { name: "Danh sách lệnh" });
    await expect(commands.locator("tbody tr")).toHaveCount(1);
    await commands.getByRole("link", { name: /KT-44/ }).click();
    await socPage.getByRole("button", { name: "Huỷ lệnh" }).click();
    await socPage.getByRole("dialog").getByRole("button", { name: "Huỷ lệnh" }).click();
    await expect(socPage.getByRole("status").filter({ hasText: "Đã huỷ" })).toContainText("p4-soc đã huỷ lệnh này.");

    // Phát hiện của lần quét thành cảnh báo; quét lại Máy đó ngay từ cảnh báo, rồi mở ngược về cảnh báo.
    await socPage.goto("/alerts?q=KT-41");
    const alerts = socPage.getByRole("region", { name: "Danh sách cảnh báo" }).getByRole("row").filter({ hasText: "Cảnh báo tại máy" });
    await expect(async () => {
      await socPage.getByRole("button", { name: "Làm mới" }).click();
      await expect(alerts.first()).toBeVisible({ timeout: 2_000 });
    }).toPass({ timeout: 90_000 });
    await alerts.first().getByRole("link").click();
    await expect(socPage.getByRole("heading", { name: "Chi tiết cảnh báo" })).toBeVisible();
    const alertPath = new URL(socPage.url()).pathname;
    await socPage.getByRole("button", { name: "Quét ngay" }).click();
    await expect(scanDialog(socPage).getByRole("checkbox", { name: /KT-41/ })).toBeChecked();
    await scanDialog(socPage).getByRole("button", { name: "Quét", exact: true }).click();
    await expectDone(socPage);
    await expect(socPage.getByRole("link", { name: "Mở cảnh báo" })).toHaveAttribute("href", alertPath);

    // Read-only xem được lệnh, không có nút nào để ra lệnh; gọi thẳng API thì bị từ chối và được ghi lại.
    await reader.context.request.post("/api/v1/auth/login", { headers: { Origin: origin },
      data: { username: "p4-chi-xem", password: reader.password } });
    const readerPage = await reader.context.newPage();
    await openMachine(readerPage, "KT-41");
    await expect(panel(readerPage, "KT-41").getByRole("list", { name: "Lịch sử lệnh" }).getByRole("listitem")).toHaveCount(3);
    await expect(readerPage.getByRole("button", { name: "Quét ngay" })).toHaveCount(0);
    await expect(readerPage.getByRole("checkbox")).toHaveCount(0);
    await readerPage.goto(alertPath);
    await expect(readerPage.getByRole("group", { name: "Bảng các bản cài" })).toBeVisible();
    await expect(readerPage.getByRole("button", { name: "Quét ngay" })).toHaveCount(0);
    await readerPage.goto(waiting);
    await expect(readerPage.getByRole("status").filter({ hasText: "Đã huỷ" })).toBeVisible();
    const record = await (await reader.context.request.get(`/api/v1${waiting}`)).json();
    const denied = await reader.context.request.post("/api/v1/commands", { headers: await writeHeaders(reader.context, origin), data: {
      batch_id: randomUUID(), kind: "scan", agent_ids: [record.agent_id], scan_mode: "quick", expires_in_seconds: 3600, alert_id: null } });
    expect(denied.status()).toBe(403);
    expect((await reader.context.request.post(`/api/v1${waiting}/cancel`, { headers: await writeHeaders(reader.context, origin) })).status()).toBe(403);
    expect(await auditRows(`event_type = 'access_denied' AND action = 'commands.write' AND actor_id = '${reader.userID}' AND outcome = 'failure'`)).toBe("2");
    // Năm lệnh đã tạo và một lần huỷ của SOC Analyst, mỗi việc một dòng.
    expect(await auditRows(`action = 'agent_command.create' AND actor_id = '${soc.userID}' AND outcome = 'success'`, "edr_agent_management")).toBe("5");
    expect(await auditRows(`action = 'agent_command.cancel' AND actor_id = '${soc.userID}' AND outcome = 'success'`, "edr_agent_management")).toBe("1");
  } finally {
    for (const { host } of machines) await stopSession(host);
    await soc.context.close();
    await reader.context.close();
    // IAM giữ tối đa 3 phiên mỗi tài khoản.
    expect((await context.request.post("/api/v1/auth/logout", { headers: await writeHeaders(context, origin) })).status()).toBe(204);
  }
});
