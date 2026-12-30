import { randomUUID } from "node:crypto";
import { expect, test, type Page } from "@playwright/test";
import { auditRows, compose, docker, login, newUser, tabTo, writeHeaders } from "./lab";

// Các ca Web Console của Phase 4 trên lab thật. Chạy qua make lab-console, sau phase3.spec.ts.

const env = process.env;

// Bốn Máy của ca quét. commands là vai của Agent: "off" là Agent bản cũ, chưa biết nhận lệnh.
const machines = [
  { host: "KT-41", commands: "on" }, { host: "KT-42", commands: "on" }, { host: "KT-43", commands: "off" }, { host: "KT-44", commands: "on" },
];

// session chạy Agent giả lập của một Máy trong nền, đăng ký nếu chưa. lab-console dọn container này khi xong. commands
// là "off" thì Agent cũng không nhận policy.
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
    await expect(readerPage.getByRole("checkbox", { name: /^Chọn/ })).toHaveCount(0); // Không có Máy nào để đánh dấu.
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

const heading = (page: Page, name: string) => page.getByRole("heading", { name, level: 2 });
const groupTree = (page: Page) => page.getByRole("navigation", { name: "Cây nhóm" });
const schedule = (page: Page) => page.getByRole("region", { name: "Lịch quét" });
const saveButton = (page: Page) => page.getByRole("button", { name: "Lưu", exact: true });
const versions = (page: Page) => page.getByRole("list", { name: "Các phiên bản, mới nhất trước" }).getByRole("button", { name: /^Bản/ });
const dailyLunch = "Quét nhanh, hằng ngày, 12:30";

// createGroup tạo một nhóm con của nhóm đang mở, chỉ bằng bàn phím, và chờ trang mở nhóm mới.
async function createGroup(page: Page, name: string) {
  await tabTo(page, page.getByRole("button", { name: "Tạo nhóm con" }));
  await page.keyboard.press("Enter");
  await expect(page.getByRole("dialog").getByLabel("Tên nhóm")).toBeFocused();
  await page.keyboard.type(name);
  await page.keyboard.press("Enter");
  await expect(heading(page, name)).toBeFocused();
}

// openGroup mở nhóm name bằng link của nó trên cây.
async function openGroup(page: Page, name: string) {
  await groupTree(page).getByRole("link", { name, exact: true }).click();
  await expect(heading(page, name)).toBeFocused();
}

// confirmSave bấm Lưu, chờ hộp xác nhận nêu ảnh hưởng rồi lưu thật.
async function confirmSave(page: Page, name: string, impact: string | RegExp) {
  await saveButton(page).click();
  const dialog = page.getByRole("dialog", { name: `Lưu lịch quét của ${name}?` });
  await expect(dialog.getByRole("status")).toHaveText(impact);
  await dialog.getByRole("button", { name: "Lưu" }).click();
  await expect(dialog).toHaveCount(0);
}

// Nghiệm thu Đợt 2 (LLD 9.3 mục 29): cây nhóm và lịch quét từ trang Nhóm tới Agent thật của lab rồi về trang Máy.
test("Phase 4 · Nhóm: lịch kế thừa, khoá, quay về, chuyển Máy, hai người cùng sửa và Read-only", async ({ page, context, browser, baseURL }) => {
  test.skip(!env.EDR_PHASE1_COMPOSE_PROJECT, "Cần lab Compose của make lab-console.");
  test.setTimeout(300_000);
  const origin = new URL(baseURL!).origin;
  const agents = [{ host: "KT-51", commands: "on" }, { host: "KT-52", commands: "off" }];
  const accounting = "P4 Kế toán", warehouse = "P4 Kế toán kho", people = "P4 Nhân sự";

  await login(page, env.EDR_CONSOLE_TEST_USERNAME!, env.EDR_CONSOLE_TEST_PASSWORD!);
  const second = await newUser(context, browser, baseURL!, "p4-quan-tri", "administrator");
  const reader = await newUser(context, browser, baseURL!, "p4-nhom-xem", "read_only");
  try {
    // Thanh điều hướng có thêm mục Nhóm mà vẫn một dòng ở màn 1280px.
    await page.setViewportSize({ width: 1280, height: 800 });
    const navigation = page.getByRole("navigation", { name: "Điều hướng chính" });
    await navigation.getByRole("link", { name: "Nhóm" }).click();
    const tops = await navigation.getByRole("link").evaluateAll((links) => links.map((link) => Math.round(link.getBoundingClientRect().top)));
    expect(new Set(tops).size, `mục điều hướng nằm ở các dòng ${tops}`).toBe(1);

    // Hai nhóm lồng nhau dưới nhóm gốc, tạo bằng bàn phím; một nhóm cạnh đó để chuyển Máy sang.
    await expect(heading(page, "Toàn tổ chức")).toBeVisible();
    await createGroup(page, people);
    await openGroup(page, "Toàn tổ chức");
    await createGroup(page, accounting);
    const accountingURL = page.url();
    await createGroup(page, warehouse);
    await expect(page.getByRole("navigation", { name: "Nhóm phía trên" }).getByRole("link")).toHaveText(["Toàn tổ chức", accounting]);
    const token = await compose(["exec", "-T", "agent-management", "/app/edr-agent-management",
      "token", "create", "--group", warehouse, "--max-uses", String(agents.length)]);
    for (const agent of agents) await session(agent, token);
    await expect(async () => {
      await page.reload();
      await expect(groupTree(page).getByRole("link", { name: `2 Máy ở ${accounting}, gồm nhóm con` })).toBeVisible({ timeout: 2_000 });
    }).toPass({ timeout: 60_000 });

    // Lịch đặt ở nhóm cha tới được Máy của nhóm con; Agent bản cũ hiện là chưa hỗ trợ.
    await openGroup(page, accounting);
    await tabTo(page, page.getByRole("radio", { name: "Kế thừa nhóm cha" }));
    for (let press = 0; press < 2; press++) await page.keyboard.press("ArrowDown"); // Qua "Không quét theo lịch".
    await expect(page.getByRole("radio", { name: "Đặt lịch riêng" })).toBeChecked();
    for (const name of ["Thứ Bảy", "Chủ nhật"]) await page.getByRole("checkbox", { name }).check();
    await page.getByLabel("Giờ quét").fill("12:30");
    await confirmSave(page, accounting, "2 nhóm, 2 Máy sẽ đổi lịch. 1 Máy có Agent chưa hỗ trợ nên không đổi.");
    await expect(versions(page)).toHaveText([/^Bản 1 \(đang dùng\)/]);
    await openGroup(page, warehouse);
    await expect(schedule(page)).toContainText(`${dailyLunch}, theo giờ của từng Máy. Kế thừa từ ${accounting}.`);
    await groupTree(page).getByRole("link", { name: `2 Máy ở ${accounting}, gồm nhóm con` }).click();
    const rows = machineList(page).getByRole("row");
    await expect(async () => {
      await page.getByRole("button", { name: "Làm mới" }).click();
      await expect(rows.filter({ hasText: "KT-51" })).toContainText("Đã áp dụng", { timeout: 2_000 });
    }).toPass({ timeout: 60_000 });
    await expect(rows.filter({ hasText: "KT-52" })).toContainText("Agent chưa hỗ trợ");

    // Nhóm con đặt lịch riêng, rồi mất nó khi nhóm cha khoá; hộp xác nhận nêu tên nhóm sẽ mất.
    await page.goto(accountingURL);
    await openGroup(page, warehouse);
    await page.getByRole("radio", { name: "Không quét theo lịch" }).check();
    await confirmSave(page, warehouse, /^1 nhóm, 2 Máy sẽ đổi lịch\./);
    await openGroup(page, accounting);
    await page.getByRole("checkbox", { name: "Khoá cho các nhóm bên dưới" }).check();
    await saveButton(page).click();
    const lock = page.getByRole("dialog", { name: `Lưu lịch quét của ${accounting}?` });
    await expect(lock.getByRole("list", { name: "Nhóm mất giá trị riêng" }).getByRole("listitem")).toHaveText([new RegExp(`${warehouse} sẽ mất lịch riêng`)]);
    await lock.getByRole("button", { name: "Lưu" }).click();
    await expect(schedule(page)).toContainText("Nhóm này đang khoá lịch quét cho các nhóm bên dưới.");
    await openGroup(page, warehouse);
    await expect(page.getByRole("radio", { name: "Đặt lịch riêng" })).toBeDisabled();

    // Quay về bản có lịch riêng thì bị từ chối khi còn khoá, và được khi nhóm cha đã mở khoá.
    const back = async () => {
      await versions(page).filter({ hasText: /^Bản 1/ }).click();
      await page.getByRole("button", { name: "Quay về bản này" }).click();
    };
    await back();
    await expect(page.getByRole("region", { name: "Lịch sử" }).getByRole("alert")).toHaveText("Nhóm phía trên đang khoá lịch quét. Chưa quay về bản nào.");
    await openGroup(page, accounting);
    await page.getByRole("checkbox", { name: "Khoá cho các nhóm bên dưới" }).uncheck();
    await confirmSave(page, accounting, "Không nhóm nào đổi lịch.");
    await openGroup(page, warehouse);
    await back();
    const restore = page.getByRole("dialog", { name: "Quay về bản 1?" });
    await restore.getByRole("button", { name: "Quay về" }).click();
    await expect(restore).toHaveCount(0);
    await expect(schedule(page)).toContainText("Không quét theo lịch. Đặt riêng cho nhóm này.");
    await expect(versions(page)).toHaveText([/^Bản 3 \(đang dùng\)/, /^Bản 2/, /^Bản 1/]);

    // Hai người cùng sửa: người lưu sau được báo có bản mới hơn và giữ phần đang nhập.
    const other = await second.context.newPage();
    await login(other, "p4-quan-tri", second.password);
    await other.goto(accountingURL);
    await other.getByLabel("Giờ quét").fill("11:15");
    await openGroup(page, accounting);
    await page.getByLabel("Giờ quét").fill("13:45");
    await confirmSave(page, accounting, /sẽ đổi lịch/);
    await saveButton(other).click();
    await expect(schedule(other).getByRole("alert")).toContainText(/vừa lưu phiên bản 4/);
    await expect(other.getByLabel("Giờ quét")).toHaveValue("11:15");
    await other.getByRole("button", { name: "Xem bản mới" }).click();
    await expect(other.getByLabel("Giờ quét")).toHaveValue("13:45");

    // Chuyển Máy sang nhóm khác: Agent về lịch của nhóm mới, cây đếm lại.
    await page.goto("/machines");
    await page.getByRole("searchbox", { name: "Tìm Máy" }).fill("KT-51");
    await expect(rows.filter({ hasText: "KT-51" })).toBeVisible();
    await page.getByRole("checkbox", { name: /^Chọn KT-51/ }).check();
    await page.getByRole("region", { name: "Máy đã chọn" }).getByRole("button", { name: "Chuyển nhóm" }).click();
    const move = page.getByRole("dialog", { name: "Chuyển nhóm" });
    await move.getByLabel("Nhóm đích").selectOption({ label: await move.getByRole("option", { name: people }).innerText() });
    await expect(move).toContainText("Chưa đặt lịch. Máy sẽ không quét theo lịch.");
    await move.getByRole("button", { name: "Chuyển", exact: true }).click();
    await expect(move.getByRole("status")).toHaveText(`Đã chuyển 1 Máy sang nhóm ${people}.`);
    await move.getByRole("button", { name: "Đóng" }).click();
    await expect(async () => {
      await page.getByRole("button", { name: "Làm mới" }).click();
      await expect(rows.filter({ hasText: "KT-51" })).toContainText("Đã áp dụng", { timeout: 2_000 });
    }).toPass({ timeout: 60_000 });
    await expect(rows.filter({ hasText: "KT-51" })).toContainText(people);

    // Read-only xem được cây, lịch và lịch sử, không có nút sửa; gọi thẳng API thì bị từ chối và được ghi lại.
    const readerPage = await reader.context.newPage();
    await login(readerPage, "p4-nhom-xem", reader.password);
    await readerPage.goto(accountingURL);
    await expect(schedule(readerPage)).toContainText("Quét nhanh, hằng ngày, 13:45, theo giờ của từng Máy.");
    await expect(versions(readerPage)).toHaveCount(4);
    await expect(readerPage.getByRole("button", { name: /Tạo nhóm|Đổi tên|Dời|Xoá|Lưu/ })).toHaveCount(0);
    await expect(readerPage.getByRole("main").getByRole("form")).toHaveCount(0);
    const groupID = new URL(accountingURL).pathname.split("/").at(-1)!;
    const headers = await writeHeaders(reader.context, origin);
    const denied = await reader.context.request.put(`/api/v1/agent-groups/${groupID}/policy`, { headers,
      data: { expected_version: 4, scan_schedule: { value: null, locked: false }, dry_run: false, confirmed_losses: null } });
    expect(denied.status()).toBe(403);
    expect((await reader.context.request.post("/api/v1/agent-groups", { headers, data: { name: "p4-khong-duoc" } })).status()).toBe(403);
    expect(await auditRows(`event_type = 'access_denied' AND action IN ('policies.write', 'groups.write') AND actor_id = '${reader.userID}' AND outcome = 'failure'`)).toBe("2");
    // Nhóm con mất lịch riêng một lần, và mỗi lần lưu thật có đúng một dòng.
    expect(await auditRows(`action = 'agent_policy.save' AND object_id = '${groupID}' AND outcome = 'success'`, "edr_agent_management")).toBe("4");
    expect(await auditRows(`action = 'agent_policy.clear' AND outcome = 'success' AND details->>'locked_by' = '${groupID}'`, "edr_agent_management")).toBe("1");
  } finally {
    for (const { host } of agents) await stopSession(host);
    await second.context.close();
    await reader.context.close();
    expect((await context.request.post("/api/v1/auth/logout", { headers: await writeHeaders(context, origin) })).status()).toBe(204);
  }
});

const listSection = (page: Page, name: "Loại trừ quét" | "Chặn ứng dụng") => page.getByRole("region", { name });

// addEntry thêm một mục vào danh sách name của nhóm đang mở; chưa lưu.
async function addEntry(page: Page, name: "Loại trừ quét" | "Chặn ứng dụng", kind: "Thư mục" | "Tệp" | "SHA-256", value: string, note: string) {
  const form = listSection(page, name).getByRole("form", { name: `Thêm mục ${name.toLowerCase()}` });
  const label = { "Thư mục": "Đường dẫn thư mục", "Tệp": "Đường dẫn tệp", "SHA-256": "Mã SHA-256 của tệp" }[kind];
  await form.getByLabel("Loại").selectOption({ label: kind });
  await form.getByLabel(label).fill(value);
  await form.getByLabel("Ghi chú").fill(note);
  await form.getByRole("button", { name: "Thêm vào danh sách" }).click();
}

// saveList bấm lưu danh sách name rồi xác nhận trong hộp thoại.
async function saveList(page: Page, name: "Loại trừ quét" | "Chặn ứng dụng", group: string) {
  const lower = name.toLowerCase();
  await listSection(page, name).getByRole("button", { name: `Lưu ${lower}` }).click();
  const dialog = page.getByRole("dialog", { name: `Lưu ${lower} của ${group}?` });
  await dialog.getByRole("button", { name: "Lưu", exact: true }).click();
  await expect(dialog).toHaveCount(0);
}

// Nghiệm thu Đợt 3 (LLD 9.4 mục 13): từ hai danh sách của nhóm tới tệp bị cách ly, khôi phục từ cảnh báo và gỡ ngoại lệ,
// trên Agent giả lập có đĩa giả.
test("Phase 4 · Loại trừ, chặn ứng dụng, khôi phục từ cảnh báo, gỡ ngoại lệ và Read-only", async ({ page, context, browser, baseURL }) => {
  test.skip(!env.EDR_PHASE1_COMPOSE_PROJECT, "Cần lab Compose của make lab-console.");
  test.setTimeout(300_000);
  const origin = new URL(baseURL!).origin;
  const host = "KT-61", group = "P4 Tệp", dll = "C:\\KeToan\\bin\\hoadon.dll", tool = "C:\\CongCu\\psexec.exe";
  // sim chạy một lệnh trên đĩa giả của Máy và trả các dòng JSON nó in ra.
  const sim = async (command: string, variables: Record<string, string> = {}) => (await compose(["run", "--rm", "-T", "--no-deps",
    "-e", `EDR_AGENT_SIM_STATE_FILE=/var/lib/edr-agent-sim/p4-${host}.db`,
    ...Object.entries(variables).flatMap(([name, value]) => ["-e", `EDR_AGENT_SIM_${name}=${value}`]), "agent-sim", command]))
    .split("\n").filter(Boolean).map((line) => JSON.parse(line));

  await login(page, env.EDR_CONSOLE_TEST_USERNAME!, env.EDR_CONSOLE_TEST_PASSWORD!);
  const soc = await newUser(context, browser, baseURL!, "p4-tep-soc", "soc_analyst");
  const reader = await newUser(context, browser, baseURL!, "p4-tep-xem", "read_only");
  try {
    await page.goto("/groups");
    await expect(heading(page, "Toàn tổ chức")).toBeVisible();
    await createGroup(page, group);
    const groupURL = page.url();

    // Mục sai định dạng ở cả hai danh sách: server từ chối, trang chỉ đúng dòng và cách sửa, policy đứng yên.
    for (const [section, kind, value, fix] of [
      ["Loại trừ quét", "Thư mục", "D:\\", "Không nhận cả ổ đĩa. Ghi một thư mục cụ thể, như D:\\SaoLuu."],
      ["Chặn ứng dụng", "Tệp", "psexec.exe", "Ghi đường dẫn đầy đủ, như C:\\CongCu\\psexec.exe, hoặc chặn bằng SHA-256."],
    ] as const) {
      await addEntry(page, section, kind, value, "sai định dạng");
      await listSection(page, section).getByRole("button", { name: `Lưu ${section.toLowerCase()}` }).click();
      const wrong = listSection(page, section).getByRole("group", { name: `${section} của nhóm này` }).locator("tbody tr");
      await expect(wrong).toContainText(fix);
      await expect(page.getByRole("dialog")).toHaveCount(0);
      await wrong.getByRole("button", { name: `Xoá ${value}` }).click();
    }

    await session({ host, commands: "on" }, await compose(["exec", "-T", "agent-management", "/app/edr-agent-management",
      "token", "create", "--group", group, "--max-uses", "1"]));
    await expect(async () => {
      const files = [await sim("disk-put", { FILE_PATH: dll, FILE_CONTENT: `hoa don ${host}`, FILE_DETECTION: "LabTrojan" }),
        await sim("disk-put", { FILE_PATH: tool, FILE_CONTENT: "psexec" })];
      expect(files.flat()).toHaveLength(2);
    }).toPass({ timeout: 60_000 }); // Máy vừa đăng ký có thể chưa tạo xong tệp trạng thái.
    await addEntry(page, "Chặn ứng dụng", "Tệp", `"${tool}"`, "cấm công cụ quản trị từ xa"); // Dán từ Windows có dấu nháy.
    await saveList(page, "Chặn ứng dụng", group);
    await addEntry(page, "Loại trừ quét", "Thư mục", "D:\\SaoLuu", "sao lưu đêm");
    await saveList(page, "Loại trừ quét", group);
    await expect(listSection(page, "Loại trừ quét")).toContainText("2/500 mục đang có hiệu lực, tính chung hai danh sách.");
    await expect(async () => expect((await sim("run-program", { FILE_PATH: tool }))[0]).toMatchObject({ result: "blocked" })).toPass({ timeout: 60_000 });

    // Quét từ trang Máy: tệp bị cách ly, và cảnh báo của nó mở được hộp khôi phục.
    const socPage = await soc.context.newPage();
    await login(socPage, "p4-tep-soc", soc.password);
    await openMachine(socPage, host);
    await panel(socPage, host).getByRole("button", { name: "Quét ngay" }).click();
    await scanDialog(socPage).getByRole("button", { name: "Quét", exact: true }).click();
    await expect(socPage.getByRole("status").filter({ hasText: "Xong" })).toBeVisible({ timeout: 30_000 });
    await openMachine(socPage, host);
    const files = panel(socPage, host).getByRole("group", { name: "Tệp cách ly" });
    await expect(async () => {
      await socPage.getByRole("button", { name: "Làm mới" }).first().click();
      await expect(files.getByRole("listitem")).toContainText(["hoadon.dll"], { timeout: 2_000 });
    }).toPass({ timeout: 60_000 });
    await expect(files).toContainText("LabTrojan");
    await expect(files).toContainText("Bản kê gần nhất");

    await socPage.goto(`/alerts?q=${host}`);
    const alerts = socPage.getByRole("region", { name: "Danh sách cảnh báo" }).getByRole("row").filter({ hasText: "Cảnh báo tại máy" });
    await expect(async () => {
      await socPage.getByRole("button", { name: "Làm mới" }).click();
      await expect(alerts.first()).toBeVisible({ timeout: 2_000 });
    }).toPass({ timeout: 90_000 });
    await alerts.first().getByRole("link").click();
    await expect(socPage.getByRole("heading", { name: "Chi tiết cảnh báo" })).toBeVisible();
    const alertPath = new URL(socPage.url()).pathname;
    const restore = socPage.getByRole("button", { name: new RegExp(`^Khôi phục tệp của ${host}`) });
    await tabTo(socPage, restore);
    await socPage.keyboard.press("Enter");
    const dialog = socPage.getByRole("dialog", { name: "Khôi phục tệp" });
    await expect(dialog).toContainText(`hoadon.dll sẽ về C:\\KeToan\\bin và được phép trên ${host} từ nay`);
    await dialog.getByRole("button", { name: "Khôi phục", exact: true }).click();
    await expect(socPage).toHaveURL(/\/commands\/[0-9a-f-]{36}$/);
    await expect(socPage.getByRole("status").filter({ hasText: "Xong" })).toBeVisible({ timeout: 60_000 });
    await expect(socPage.getByRole("main")).toContainText("hoadon.dll");
    expect((await sim("disk-list")).flat().map((entry: { path: string }) => entry.path)).toContain(dll);

    // Read-only xem đủ, không khôi phục và không gỡ được; gọi thẳng API thì bị từ chối và được ghi lại.
    const readerPage = await reader.context.newPage();
    await login(readerPage, "p4-tep-xem", reader.password);
    await openMachine(readerPage, host);
    const seen = panel(readerPage, host).getByRole("group", { name: "Ngoại lệ tệp" });
    await expect(seen.getByRole("listitem")).toContainText(["hoadon.dll"]);
    await expect(seen).toContainText("p4-tep-soc khôi phục lúc");
    await expect(readerPage.getByRole("button", { name: /^(Gỡ|Khôi phục)/ })).toHaveCount(0);
    await readerPage.goto(alertPath);
    await expect(readerPage.getByRole("group", { name: "Bảng các bản cài" })).toBeVisible();
    await expect(readerPage.getByRole("button", { name: /^Khôi phục/ })).toHaveCount(0);
    await readerPage.goto(groupURL);
    await expect(listSection(readerPage, "Chặn ứng dụng")).toContainText(tool);
    await expect(readerPage.getByRole("main").getByRole("form")).toHaveCount(0);
    const machine = (await (await reader.context.request.get(`/api/v1/machines?q=${host}`)).json()).items[0];
    const exception = (await (await reader.context.request.get(`/api/v1/file-exceptions?agent_id=${machine.agent_id}`)).json()).items[0];
    const denied = await reader.context.request.post("/api/v1/file-exceptions/remove", { headers: await writeHeaders(reader.context, origin),
      data: { agent_id: machine.agent_id, sha256: exception.sha256 } });
    expect(denied.status()).toBe(403);
    expect(await auditRows(`event_type = 'access_denied' AND action = 'quarantine.write' AND actor_id = '${reader.userID}' AND outcome = 'failure'`)).toBe("1");

    // Gỡ ngoại lệ rồi quét lại: Agent cách ly tệp lần nữa.
    await openMachine(socPage, host);
    const exceptions = panel(socPage, host).getByRole("group", { name: "Ngoại lệ tệp" });
    await exceptions.getByRole("button", { name: "Gỡ ngoại lệ của hoadon.dll" }).click();
    await socPage.getByRole("dialog", { name: "Gỡ ngoại lệ của hoadon.dll?" }).getByRole("button", { name: "Gỡ ngoại lệ" }).click();
    await expect(exceptions.getByRole("listitem")).toHaveCount(0);
    await expect(async () => {
      const using = (await sim("policy-lists"))[0].file_exceptions;
      expect(JSON.stringify(using)).not.toContain(exception.sha256);
    }).toPass({ timeout: 60_000 });
    await panel(socPage, host).getByRole("button", { name: "Quét ngay" }).click();
    await scanDialog(socPage).getByRole("button", { name: "Quét", exact: true }).click();
    await expect(socPage.getByRole("status").filter({ hasText: "Xong" })).toBeVisible({ timeout: 30_000 });
    await openMachine(socPage, host);
    await expect(async () => {
      await socPage.getByRole("button", { name: "Làm mới" }).first().click();
      await expect(files.getByRole("listitem")).toContainText(["hoadon.dll"], { timeout: 2_000 });
    }).toPass({ timeout: 60_000 });
    for (const action of ["quarantine.restore", "file_exception.remove"]) {
      expect(await auditRows(`action = '${action}' AND actor_id = '${soc.userID}' AND outcome = 'success'`, "edr_agent_management")).toBe("1");
    }
  } finally {
    await stopSession(host);
    await soc.context.close();
    await reader.context.close();
    expect((await context.request.post("/api/v1/auth/logout", { headers: await writeHeaders(context, origin) })).status()).toBe(204);
  }
});

// lifecycleSection là mục Huỷ đăng ký và gỡ của ngăn chi tiết, không phải phần cùng tên trong lịch sử bản cài.
const lifecycleSection = (page: Page, host: string) => panel(page, host).locator("section")
  .filter({ has: page.getByRole("heading", { level: 3, name: "Huỷ đăng ký và gỡ" }) });
// Lấy hộp thoại vừa mở, ghi lý do rồi bấm nút submit của nó.
async function confirmWithReason(page: Page, dialogName: string, reason: string, submit: string) {
  const dialog = page.getByRole("dialog", { name: dialogName });
  await dialog.getByLabel("Lý do").fill(reason);
  await dialog.getByRole("button", { name: submit, exact: true }).click();
  return dialog;
}
// issueCode lấy một mã gỡ trên trang rồi đóng hộp, và trả mã người dùng đọc được.
async function issueCode(page: Page, host: string, reason: string) {
  await lifecycleSection(page, host).getByRole("button", { name: "Lấy mã gỡ", exact: true }).click();
  const dialog = await confirmWithReason(page, `Lấy mã gỡ cho ${host}`, reason, "Lấy mã");
  const shown = dialog.getByRole("group", { name: `Mã gỡ của ${host}` });
  await expect(shown).toContainText("Đóng hộp này là không xem lại được mã.");
  const code = (await shown.getByText(/^[0-9A-Z]{4}(-[0-9A-Z]{4}){3}$/).textContent())!;
  await dialog.getByRole("button", { name: "Đóng", exact: true }).click();
  await expect(dialog).toHaveCount(0);
  return code;
}
// typeCode gõ mã gỡ ở Máy host và trả câu trả lời của Agent; mã bị từ chối cũng là một câu trả lời, dù lệnh thoát mã 1.
const typeCode = (host: string, code: string) => compose(["run", "--rm", "-T", "--no-deps",
  "-e", `EDR_AGENT_SIM_STATE_FILE=/var/lib/edr-agent-sim/p4-${host}.db`, "-e", "EDR_AGENT_SIM_UNINSTALL_CODE", "agent-sim", "uninstall"],
{ EDR_AGENT_SIM_UNINSTALL_CODE: code }).catch((error: { stdout?: string }) => String(error.stdout ?? "").trim());
// installState đọc tình trạng bản cài trên đĩa của Máy host: còn khoá không, đang giữ các bí mật phiên bản nào.
const installState = async (host: string) => JSON.parse(await compose(["run", "--rm", "-T", "--no-deps",
  "-e", `EDR_AGENT_SIM_STATE_FILE=/var/lib/edr-agent-sim/p4-${host}.db`, "agent-sim", "install-state"]));

// afterAgentLeaves chờ check đúng trên trang Máy, sau một thao tác làm Agent tự dừng.
//
// Agent dừng thì container và card mạng của nó biến mất, và Chromium huỷ mọi yêu cầu đang chạy (network.ts). Bài thử không biết
// trước lúc đó, nên lượt đọc lại ngay sau thao tác có thể bị huỷ: trang báo mất kết nối và giữ dữ liệu cũ tới nhịp 30 giây kế tiếp.
// Hàm bấm Làm mới như người dùng, nhưng chỉ khi trang đang báo mất kết nối. Trang quên đọc lại thì không có lời báo đó, và ca vẫn
// đỏ vì hạn 20 giây ngắn hơn nhịp 30 giây.
async function afterAgentLeaves(page: Page, check: () => Promise<void>) {
  await expect(async () => {
    if (await page.getByText("Chưa thể kết nối với EDR Server. Vui lòng thử lại.").first().isVisible()) {
      await page.getByRole("button", { name: "Làm mới", exact: true }).click();
    }
    await check();
  }).toPass({ timeout: 20_000 });
}

// Nghiệm thu Đợt 4 (LLD 9.7 mục 13): ba thao tác vòng đời đi hết đường thật, từ trang tới Agent giả lập và về.
test("Phase 4 · Huỷ đăng ký, mã gỡ hiện một lần, cấp lại bí mật và quyền của ba vai trò", async ({ page, context, browser, baseURL }) => {
  test.skip(!env.EDR_PHASE1_COMPOSE_PROJECT, "Cần lab Compose của make lab-console.");
  test.setTimeout(300_000);
  const origin = new URL(baseURL!).origin;
  const leaving = "KT-71", scrapped = "KT-72", group = "p4-vongdoi";

  await compose(["exec", "-T", "agent-management", "/app/edr-agent-management", "group", "create", "--name", group]);
  const token = await compose(["exec", "-T", "agent-management", "/app/edr-agent-management", "token", "create", "--group", group, "--max-uses", "2"]);
  for (const host of [leaving, scrapped]) await session({ host, commands: "on" }, token);

  await login(page, env.EDR_CONSOLE_TEST_USERNAME!, env.EDR_CONSOLE_TEST_PASSWORD!);
  const soc = await newUser(context, browser, baseURL!, "p4-vongdoi-soc", "soc_analyst");
  const reader = await newUser(context, browser, baseURL!, "p4-vongdoi-xem", "read_only");
  try {
    // Agent xác nhận đã lưu bí mật thì mới lấy được mã.
    await expect(async () => {
      await openMachine(page, scrapped);
      await expect(lifecycleSection(page, scrapped)).toContainText("Có thể lấy mã gỡ.", { timeout: 2_000 });
    }).toPass({ timeout: 90_000 });

    // Mã chỉ hiện một lần: đóng hộp hay tải lại trang đều không thấy, và trình duyệt không giữ nó ở đâu.
    const first = await issueCode(page, scrapped, "đem thanh lý");
    await expect(lifecycleSection(page, scrapped)).toContainText("chưa có xác nhận đã gỡ");
    await expect(lifecycleSection(page, scrapped)).toContainText("Lý do: đem thanh lý.");
    expect(await page.content()).not.toContain(first);
    await page.reload();
    await openMachine(page, scrapped);
    await expect(lifecycleSection(page, scrapped)).toContainText("Đã cấp mã gỡ lúc");
    expect(await page.content()).not.toContain(first);
    expect(await page.evaluate(() => JSON.stringify([{ ...localStorage }, { ...sessionStorage }, location.href]))).not.toContain(first);

    // Cấp lại bí mật: trang tự đổi khi Agent đã nhận, và mã cũ không gỡ được nữa.
    await lifecycleSection(page, scrapped).getByRole("button", { name: "Cấp lại bí mật", exact: true }).click();
    await expect(page.getByRole("dialog", { name: `Cấp lại bí mật mã gỡ của ${scrapped}?` })).toContainText(`1 mã còn hạn của ${scrapped} bị huỷ.`);
    await confirmWithReason(page, `Cấp lại bí mật mã gỡ của ${scrapped}?`, "lộ mã", "Cấp lại bí mật");
    await expect(lifecycleSection(page, scrapped)).toContainText("Mã không dùng được nữa: Máy đã nhận bí mật mới", { timeout: 90_000 });
    // Server biết trước Agent một chút. Gõ mã cũ khi Agent còn giữ bí mật cũ thì mã đó vẫn gỡ được Máy.
    await expect(async () => expect((await installState(scrapped)).secret_versions).toHaveLength(1)).toPass({ timeout: 60_000 });
    expect(await typeCode(scrapped, first)).toBe("Mã không đúng cho Máy này");

    // SOC Analyst và Read-only đọc đủ chữ, không có nút nào; gọi thẳng ba tuyến đó, hay tuyến thử lại việc nâng cấp (06.21 mục
    // 13), thì bị từ chối và được ghi lại.
    const machine = (await (await context.request.get(`/api/v1/machines?q=${scrapped}`)).json()).items[0];
    const target = `/api/v1/machines/${machine.machine_id}/agents/${machine.agent_id}`;
    for (const [username, user] of [["p4-vongdoi-soc", soc], ["p4-vongdoi-xem", reader]] as const) {
      const view = await user.context.newPage();
      await login(view, username, user.password);
      await openMachine(view, scrapped);
      await expect(lifecycleSection(view, scrapped)).toContainText("Lý do: đem thanh lý.");
      await expect(lifecycleSection(view, scrapped).getByRole("button")).toHaveCount(0);
      const headers = await writeHeaders(user.context, origin);
      for (const [route, action, data] of [
        ["unenroll", "agents.unenroll", { reason: "thử" }],
        ["uninstall-codes", "uninstall_codes.write", { reason: "thử", expires_in_seconds: 3_600 }],
        ["uninstall-secret/rotate", "uninstall_codes.write", { reason: "thử" }],
        ["retry-upgrade", "agents.retry_upgrade", { version: "1.1.0" }],
      ] as const) {
        // Hai tuyến dùng chung một quyền, nên đếm phần tăng thêm chứ không chỉ xem đã có dòng nào chưa.
        const refusals = () => auditRows(`event_type = 'access_denied' AND action = '${action}' AND actor_id = '${user.userID}' AND outcome = 'failure'`);
        const before = Number(await refusals());
        const denied = await user.context.request.post(`${target}/${route}`, { headers, data });
        expect(denied.status()).toBe(403);
        expect(Number(await refusals())).toBe(before + 1);
      }
    }

    // Mã theo bí mật mới gỡ được Máy; trang nói gỡ bằng đúng mã đã cấp.
    const second = await issueCode(page, scrapped, "đem thanh lý, lần hai");
    expect(second).not.toBe(first);
    expect(await typeCode(scrapped, second)).toMatch(new RegExp(`^uninstalled agent_id=${machine.agent_id} report=(acked|session-ended)$`));
    await expect(async () => {
      await page.goto(`/machines?machine_id=${machine.machine_id}`);
      await expect(lifecycleSection(page, scrapped)).toContainText(/Đã gỡ lúc .+ bằng mã server đã cấp\./, { timeout: 2_000 });
    }).toPass({ timeout: 60_000 });

    // Huỷ đăng ký: dòng rời danh sách, ngăn vẫn mở với kết quả, và Agent dừng hẳn.
    await openMachine(page, leaving);
    await expect(panel(page, leaving).getByText("Online", { exact: true })).toBeVisible();
    const left = (await (await context.request.get(`/api/v1/machines?q=${leaving}`)).json()).items[0].agent_id as string;
    await lifecycleSection(page, leaving).getByRole("button", { name: "Huỷ đăng ký", exact: true }).click();
    await expect(page.getByRole("dialog", { name: `Huỷ đăng ký ${leaving}?` })).toContainText("Việc này không gỡ phần mềm khỏi Máy.");
    await confirmWithReason(page, `Huỷ đăng ký ${leaving}?`, "chuyển phòng Kinh doanh", "Huỷ đăng ký");
    await afterAgentLeaves(page, async () => {
      await expect(lifecycleSection(page, leaving)).toContainText(/Đã huỷ đăng ký ở server lúc .+: chuyển phòng Kinh doanh\./, { timeout: 2_000 });
      await expect(machineList(page).getByRole("button", { name: new RegExp(leaving) })).toHaveCount(0, { timeout: 2_000 });
    });
    await expect(async () => {
      expect(await docker(["inspect", "-f", "{{.State.Status}}", `${env.EDR_PHASE1_COMPOSE_PROJECT}-${leaving}`])).toBe("exited");
    }).toPass({ timeout: 60_000 });
    expect(await installState(leaving)).toMatchObject({ state: "unenrolled", agent_id: left, has_key: false, queued_records: 0 });

    // Bộ lọc Đã kết thúc có cả hai Máy, và mỗi thao tác có đúng một dòng kiểm toán.
    await page.goto("/machines");
    await page.getByLabel("Vòng đời Agent").selectOption({ label: "Đã kết thúc" });
    for (const host of [leaving, scrapped]) await expect(machineList(page).getByRole("button", { name: new RegExp(host) })).toBeVisible();
    for (const [action, agentID, count] of [["agent.unenroll", left, "1"], ["agent.uninstall_code.issue", machine.agent_id, "2"],
      ["agent.uninstall_secret.rotate", machine.agent_id, "1"], ["agent.uninstall", machine.agent_id, "1"]]) {
      expect(await auditRows(`action = '${action}' AND object_id = '${agentID}' AND outcome = 'success'`, "edr_agent_management")).toBe(count);
    }
  } finally {
    for (const host of [leaving, scrapped]) await stopSession(host);
    await soc.context.close();
    await reader.context.close();
    expect((await context.request.post("/api/v1/auth/logout", { headers: await writeHeaders(context, origin) })).status()).toBe(204);
  }
});
