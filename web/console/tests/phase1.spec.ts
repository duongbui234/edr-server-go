import { execFile } from "node:child_process";
import { randomUUID } from "node:crypto";
import { promisify } from "node:util";
import { expect, test, type BrowserContext } from "@playwright/test";
import { openMachines } from "./navigation";
import { changesNetwork, networkSettled } from "./network";

const execute = promisify(execFile);
const env = process.env;
const project = env.EDR_PHASE1_COMPOSE_PROJECT;
const account = { username: env.EDR_CONSOLE_TEST_USERNAME, password: env.EDR_CONSOLE_TEST_PASSWORD };
const tokenPath = "/api/v1/enrollment-tokens";
const machinesPath = "/api/v1/machines";

// Chỉ gọi project tạm do lab-console tạo. Truyền token qua môi trường
// để lỗi của execFile không ghi bí mật trong danh sách đối số.
// Lệnh bật hoặc dừng container chỉ xong khi mạng của máy đã đứng yên.
async function compose(args: string[], variables: NodeJS.ProcessEnv = {}) {
  const { EDR_PHASE1_COMPOSE_FILE: main, EDR_PHASE1_COMPOSE_OVERRIDE: override, EDR_PHASE1_COMPOSE_ENV: config } = env;
  if (!project || !main || !override || !config) throw new Error("Chạy test này qua make lab-console.");
  try {
    return await execute("docker", ["compose", "-p", project, "--env-file", config, "-f", main, "-f", override, ...args], {
      env: { ...env, ...variables }, timeout: 65_000,
    });
  } finally {
    // Kể cả khi lệnh lỗi: container có thể đã kịp chạy rồi thoát.
    if (changesNetwork(args[0])) await networkSettled();
  }
}

// Tạo bản cài trong mạng Compose, dùng chung Machine GUID cho ca thay thế.
function enroll(file: string, machine: string, token: string) {
  return compose(["run", "--rm", "-T", "--no-deps", ...simArgs(file),
    "-e", "EDR_AGENT_SIM_MACHINE_GUID", "-e", "EDR_AGENT_SIM_ENROLL_TOKEN", "agent-sim", "enroll"], {
    EDR_AGENT_SIM_MACHINE_GUID: machine, EDR_AGENT_SIM_ENROLL_TOKEN: token,
  });
}

function simArgs(file: string) {
  return ["-e", `EDR_AGENT_SIM_STATE_FILE=/var/lib/edr-agent-sim/${file}.db`];
}

function session(file: string, name: string) {
  return compose(["run", "-d", "--name", name, "-T", "--no-deps", ...simArgs(file), "agent-sim", "session"]);
}

test("12. Nâng cấp hai lượt giữ Administrator, lịch sử và mã gỡ của cùng Agent", async ({ page }) => {
  const id = env.EDR_CONSOLE_UPGRADE_AGENT_ID;
  test.skip(!id, "Ca này chạy trên volume được chuẩn bị bởi make lab-upgrade.");
  await page.goto("/login");
  await page.getByLabel("Tên đăng nhập").fill(account.username!);
  await page.getByLabel("Mật khẩu", { exact: true }).fill(account.password!);
  await page.getByRole("button", { name: "Đăng nhập", exact: true }).click();
  await openMachines(page);
  await page.getByRole("button", { name: /KT-05 · ID Máy/ }).click();
  const panel = page.getByRole("dialog", { name: "KT-05", exact: true });
  await expect(panel.getByText(id!, { exact: true }).first()).toBeVisible();
  await expect(panel.locator("summary")).toHaveCount(1);
  await expect(panel.getByText("Có thể lấy mã gỡ.", { exact: true })).toBeVisible();
});

async function stop(name: string) {
  await execute("docker", ["stop", "--time", "5", name], { timeout: 15_000 });
  await execute("docker", ["rm", name], { timeout: 15_000 });
  await networkSettled();
}

// Dùng cookie thật của từng context, lấy CSRF từ đúng phiên rồi gửi Origin.
async function authHeaders(context: BrowserContext, origin: string) {
  const current = await context.request.get("/api/v1/auth/session");
  expect(current.status()).toBe(200);
  return { Origin: origin, "X-CSRF-Token": (await current.json()).csrf_token as string };
}

test("KT-05 qua chi tiết Máy, Xem sự kiện và chi tiết OCSF", async ({ page, context }) => {
  test.skip(!project, "Cần lab Compose của make lab-console.");
  test.setTimeout(130_000);
  const group = "KT-05 Sự kiện";
  await compose(["exec", "-T", "agent-management", "/app/edr-agent-management", "group", "create", "--name", group]);
  const token = (await compose(["exec", "-T", "agent-management", "/app/edr-agent-management",
    "token", "create", "--group", group, "--max-uses", "1"])).stdout.trim();
  const guid = randomUUID();
  const result = await compose(["run", "--rm", "-T", "--no-deps", ...simArgs("event-kt05"),
    "-e", "EDR_AGENT_SIM_MACHINE_GUID", "-e", "EDR_AGENT_SIM_ENROLL_TOKEN", "agent-sim", "kt05"], {
    EDR_AGENT_SIM_MACHINE_GUID: guid, EDR_AGENT_SIM_ENROLL_TOKEN: token,
  });
  const id = result.stdout.match(/kt05 agent_id=([a-f0-9-]{36}) batches=\d+ acked=3 acked_seq=3/)?.[1];
  expect(id).toBeTruthy();

  await page.goto("/login");
  await page.getByLabel("Tên đăng nhập").fill(account.username!);
  await page.getByLabel("Mật khẩu", { exact: true }).fill(account.password!);
  await page.getByRole("button", { name: "Đăng nhập", exact: true }).click();
  await openMachines(page);
  const pageOfMachines = await context.request.get("/api/v1/machines?q=KT-05");
  expect(pageOfMachines.status()).toBe(200);
  const machineID = (await pageOfMachines.json()).items.find((item: { agent_id: string }) => item.agent_id === id).machine_id;
  const row = page.locator(`button[data-machine-id="${machineID}"]`);
  await row.click();
  const panel = page.getByRole("dialog", { name: "KT-05", exact: true });
  const clock = /\d{1,2}:\d{2}:\d{2}/;
  await expect(panel.getByText("Lần thấy cuối", { exact: true }).locator("+ dd")).toHaveText(clock);
  await expect(panel.getByText("Lần nhận sự kiện cuối", { exact: true }).locator("+ dd")).toHaveText(clock);

  // Agent đã nhận Ack trên bus. Chờ riêng mốc kho qua HTTPS để kiểm cả sink.
  await expect.poll(async () => {
    const response = await context.request.get(`/api/v1/machines/${machineID}/installations/${id}/last-ingest`);
    return response.ok() && (await response.json()).last_ingest_at !== null;
  }, { timeout: 30_000 }).toBe(true);
  await page.getByRole("button", { name: "Làm mới", exact: true }).first().click();
  await expect(panel.getByText("Lần ghi kho cuối", { exact: true }).locator("+ dd")).toHaveText(clock);
  await panel.locator("summary").filter({ hasText: id }).click();
  await panel.getByRole("link", { name: "Xem sự kiện" }).click();
  expect(new URL(page.url()).searchParams.get("agent_id")).toBe(id);
  // Fixture KT-05 dùng giờ phát sinh cố định. Giờ nhận mới đưa lô vào cửa sổ 24 giờ.
  await page.getByLabel("Mốc thời gian").selectOption("received");
  await page.getByRole("button", { name: "Tìm", exact: true }).click();
  const failures = page.getByRole("row").filter({ hasText: "Thất bại" });
  await expect(failures).toHaveCount(3);
  await expect(failures.first()).toContainText("KT-05");
  await failures.first().getByRole("link").click();
  await expect(page.getByRole("heading", { name: "Chi tiết sự kiện" })).toBeVisible();
  await page.reload();
  await expect(page.getByRole("region", { name: "JSON OCSF" })).toContainText('"windows_event_id": 4625');

  // Dừng kho của đúng project tạm rồi mở lại hồ sơ qua Console. Khởi động
  // lại kho để các bài Playwright khác của cùng project tiếp tục dùng được.
  await compose(["stop", "clickhouse"]);
  try {
    await page.goto("/machines");
    await row.click();
    await expect(panel.getByRole("alert")).toContainText("Chưa thể đọc lần ghi kho cuối", { timeout: 35_000 });
    await expect(panel.getByText("Tình trạng kết nối", { exact: true })).toBeVisible();
    await expect(panel.getByText("Lần nhận sự kiện cuối", { exact: true }).locator("+ dd")).toHaveText(clock);
  } finally {
    await compose(["start", "--wait", "--wait-timeout", "40", "clickhouse"]);
  }
});

// Ca "Hàng đợi đầy" của 06.1 chạy thật qua Agent giả lập, Agent Gateway và
// Agent Management (ticket 15 Phase 2): trần 64 KiB, mốc 41, Agent bỏ
// 42–1000, khai báo bằng GapNotice rồi gửi tiếp từ 1001. Chi tiết Máy hiện
// khoảng "Dữ liệu đã bị bỏ" với luồng, giờ và 959 bản ghi.
test("Hàng đợi đầy: chi tiết Máy hiện dữ liệu đã bị bỏ 42–1000", async ({ page, context, baseURL }) => {
  test.skip(!project, "Cần lab Compose của make lab-console.");
  test.setTimeout(130_000);
  const group = "Hàng đợi đầy";
  const hostname = "KT-15";
  await compose(["exec", "-T", "agent-management", "/app/edr-agent-management", "group", "create", "--name", group]);
  const token = (await compose(["exec", "-T", "agent-management", "/app/edr-agent-management",
    "token", "create", "--group", group, "--max-uses", "1"])).stdout.trim();
  const result = await compose(["run", "--rm", "-T", "--no-deps", ...simArgs("queue-full"),
    "-e", "EDR_AGENT_SIM_MACHINE_GUID", "-e", "EDR_AGENT_SIM_ENROLL_TOKEN", "-e", "EDR_AGENT_SIM_HOSTNAME",
    "-e", "EDR_AGENT_SIM_QUEUE_LIMIT_BYTES", "agent-sim", "queue-full"], {
    EDR_AGENT_SIM_MACHINE_GUID: randomUUID(), EDR_AGENT_SIM_ENROLL_TOKEN: token,
    EDR_AGENT_SIM_HOSTNAME: hostname, EDR_AGENT_SIM_QUEUE_LIMIT_BYTES: "65536",
  });
  const match = result.stdout.match(
    /queue-full agent_id=([a-f0-9-]{36}) gap_first=42 gap_last=1000 dropped=959 level=critical batches=\d+ acked=\d+ acked_seq=(\d+)/);
  expect(match, result.stdout).toBeTruthy();
  const [, id, ackedSeq] = match!;
  expect(Number(ackedSeq), "server nhận tiếp từ 1001").toBeGreaterThan(1000);

  await page.goto("/login");
  await page.getByLabel("Tên đăng nhập").fill(account.username!);
  await page.getByLabel("Mật khẩu", { exact: true }).fill(account.password!);
  await page.getByRole("button", { name: "Đăng nhập", exact: true }).click();
  await openMachines(page);
  // IAM giữ tối đa 3 phiên mỗi tài khoản: đăng xuất ở cuối để các ca sau
  // của cùng project còn đăng nhập được.
  try {
    const pageOfMachines = await context.request.get(`/api/v1/machines?q=${hostname}`);
    expect(pageOfMachines.status()).toBe(200);
    const machineID = (await pageOfMachines.json()).items.find((item: { agent_id: string }) => item.agent_id === id).machine_id;
    await page.locator(`button[data-machine-id="${machineID}"]`).click();
    const panel = page.getByRole("dialog", { name: hostname, exact: true });
    const dropped = panel.getByRole("listitem").filter({ hasText: "Dữ liệu đã bị bỏ" });
    await expect(dropped).toHaveCount(1);
    await expect(dropped).toContainText(/\d{1,2}:\d{2}:\d{2}.* · Telemetry/);
    await expect(dropped).toContainText("Hàng đợi đầy. Số bản ghi đã bỏ 959.");
    // Lô từ 1001 đặt lần nhận sự kiện cuối; khai báo khoảng thì không (test tích hợp kiểm phần đó).
    await expect(panel.getByText("Lần nhận sự kiện cuối", { exact: true }).locator("+ dd")).toHaveText(/\d{1,2}:\d{2}:\d{2}/);
  } finally {
    const logout = await context.request.post("/api/v1/auth/logout", { headers: await authHeaders(context, new URL(baseURL!).origin) });
    expect(logout.status()).toBe(204);
  }
});

test("KT-05 qua Console đóng gói, IAM, Agent Gateway và Agent Management", async ({ page, context, browser, baseURL }) => {
  test.skip(!project, "Cần lab Compose của make lab-console.");
  test.setTimeout(410_000);
  page.setDefaultTimeout(10_000);
  const origin = new URL(baseURL!).origin;
  const machine = randomUUID();
  const original = `${project}-original`;
  const replacement = `${project}-replacement`;
  const table = page.getByRole("table", { name: "Danh sách Máy" });
  const region = page.getByRole("region", { name: "Danh sách Máy" });
  const panel = page.getByRole("dialog", { name: "KT-05", exact: true });
  const button = page.locator("button[data-machine-id]");
  const row = table.getByRole("row").filter({ has: button });
  const refresh = page.getByRole("button", { name: "Làm mới", exact: true }).first();
  let group = "", agentID = "", oldToken = "", replacementToken = "", machineID = "";

  await test.step("01. Administrator đăng nhập và mở bảng Máy toàn chiều rộng", async () => {
    await page.clock.install();
    await page.goto("/login");
    await page.getByLabel("Tên đăng nhập").fill(account.username!);
    await page.getByLabel("Mật khẩu", { exact: true }).fill(account.password!);
    await page.getByRole("button", { name: "Đăng nhập", exact: true }).click();
    await openMachines(page);
    await expect(table).toBeVisible();
    await expect(page.getByRole("dialog")).toHaveCount(0);
  });

  await test.step("02. Tạo nhóm Kế toán và token một lượt. Tải lại chỉ còn metadata", async () => {
    await page.getByRole("link", { name: "Token đăng ký" }).click();
    await page.getByRole("button", { name: "Tạo nhóm" }).click();
    await page.getByRole("dialog").getByLabel("Tên nhóm").fill("Kế toán");
    const createGroup = page.waitForResponse((r) => r.url().endsWith("/agent-groups") && r.request().method() === "POST", { timeout: 10_000 });
    await page.getByRole("dialog").getByRole("button", { name: "Tạo nhóm" }).click();
    const created = await createGroup;
    expect(created.status(), (await created.json()).code).toBe(201);
    group = (await created.json()).group_id;
    await page.getByRole("button", { name: "Cấp token" }).click();
    await page.getByRole("dialog").getByLabel("Nhóm Máy").selectOption(group);
    await page.getByRole("dialog").getByRole("button", { name: "Cấp token" }).click();
    const secret = page.getByRole("dialog").getByLabel("Token đăng ký", { exact: true });
    await expect(secret).not.toHaveValue("");
    oldToken = await secret.inputValue();
    await page.reload();
    await expect(page.getByRole("cell", { name: "0 / 1" })).toBeVisible();
    await expect(secret).toHaveCount(0);
    const list = await context.request.get(tokenPath);
    expect((await list.text()).includes(oldToken)).toBe(false);
  });

  await test.step("03. Cài KT-05, lọc nhóm và mở ngăn Máy ở hai kích thước sáng tối", async () => {
    const result = await enroll("original", machine, oldToken);
    agentID = result.stdout.trim().split("agent_id=")[1];
    expect(agentID).toMatch(/^[0-9a-f-]{36}$/);
    await page.getByRole("link", { name: "Máy", exact: true }).click();
    await page.getByLabel("Nhóm", { exact: true }).selectOption(group);
    await page.getByRole("searchbox", { name: "Tìm Máy" }).fill("KT-05");
    await expect(button).toHaveCount(1);
    machineID = (await button.getAttribute("data-machine-id"))!;
    for (const [width, height] of [[1366, 768], [1920, 1080], [420, 760]] as const) {
      for (const colorScheme of ["light", "dark"] as const) {
        await page.setViewportSize({ width, height });
        await page.emulateMedia({ colorScheme });
        const fullWidth = await region.evaluate((element) => element.clientWidth);
        await button.focus();
        await button.press("Enter");
        await expect(panel).toBeVisible();
        await expect(button).toHaveAttribute("aria-expanded", "true");
        await expect(panel.getByText("Chờ phiên đầu tiên", { exact: true })).toBeVisible();
        await expect(panel.getByText("Lần thấy cuối", { exact: true }).locator("+ dd")).toHaveText("Chưa có");
        if (width >= 1024) expect(await region.evaluate((element) => element.clientWidth)).toBeLessThan(fullWidth);
        await page.keyboard.press("Escape");
        await expect(panel).toHaveCount(0);
        await expect(button).toBeFocused();
        await expect(page.getByLabel("Nhóm", { exact: true })).toHaveValue(group);
        await expect(page.getByRole("searchbox", { name: "Tìm Máy" })).toHaveValue("KT-05");
      }
    }
    await page.setViewportSize({ width: 1366, height: 768 });
    await button.click();
  });

  // Đọc trạng thái đã commit qua cùng API mà Console dùng, rồi làm mới UI.
  async function state(expected: string, label: string, timeout = 15_000) {
    await expect.poll(async () => {
      const data = await context.request.get(`${machinesPath}/${machineID}`);
      return data.ok() ? (await data.json()).connection : data.status();
    }, { timeout, intervals: [250, 500, 1_000, 3_000] }).toBe(expected);
    await refresh.click();
    await expect(row).toContainText(label);
    await expect(panel.getByText(label, { exact: true })).toBeVisible();
  }

  await test.step("04. Phiên mTLS còn chạy làm cùng Máy chuyển Online ở bảng và ngăn", async () => {
    await session("original", original);
    await state("online", "Online");
    await expect(panel.getByText(agentID, { exact: true }).first()).toBeVisible();
    await expect(panel.getByText("Lần thấy cuối", { exact: true }).locator("+ dd")).not.toHaveText("Chưa có");
    // Ca 4 của ticket 27: bảng và ngăn đang mở cùng báo Online ở hai kích
    // thước màn hình và hai nền. Ngăn giữ nguyên khi đổi kích thước hay nền.
    for (const [width, height] of [[1366, 768], [1920, 1080]] as const) {
      for (const colorScheme of ["light", "dark"] as const) {
        await page.setViewportSize({ width, height });
        await page.emulateMedia({ colorScheme });
        await expect(row).toContainText("Online");
        await expect(panel.getByText("Online", { exact: true })).toBeVisible();
        await expect(panel.getByText(agentID, { exact: true }).first()).toBeVisible();
      }
    }
    await page.setViewportSize({ width: 1366, height: 768 });
    await page.emulateMedia({ colorScheme: "light" });
  });

  await test.step("05. Ngắt hợp lệ và mất Gateway không có bản tin ngắt", async () => {
    await stop(original);
    await state("offline", "Offline");
    // Ticket 20: ngắt phiên Agent không kết thúc phiên Console của người dùng.
    expect((await context.request.get("/api/v1/auth/session")).status()).toBe(200);
    await session("original", original);
    await state("online", "Online");
    await compose(["kill", "--signal", "SIGKILL", "agent-gateway"]);
    // Đợi qua ngưỡng 180 giây của backend thật. Lần GET tự tải không gia hạn IAM.
    await expect.poll(async () => {
      const data = await context.request.get(`${machinesPath}/${machineID}`);
      return (await data.json()).connection;
    }, { timeout: 15_000 }).toBe("online");
    await state("offline", "Offline", 197_000);
    await stop(original);
    await compose(["up", "-d", "--wait", "--wait-timeout", "60", "agent-gateway"]);
  });

  await test.step("06. Nối lại giữ Agent ID và lượt token", async () => {
    await session("original", original);
    await state("online", "Online");
    await expect(panel.getByText(agentID, { exact: true }).first()).toBeVisible();
    const current = await context.request.get(`${tokenPath}?group_id=${group}`);
    expect((await current.json()).items).toMatchObject([{ used_count: 1 }]);
    // Ticket 20: một phiên Console khác đăng nhập rồi đăng xuất không ngắt phiên
    // Agent. Context riêng giữ cookie riêng nên phiên của page vẫn dùng tiếp.
    const other = await browser.newContext({ baseURL, ignoreHTTPSErrors: true });
    try {
      const login = await other.request.post("/api/v1/auth/login", { headers: { Origin: origin }, data: account });
      expect(login.status()).toBe(200);
      const logout = await other.request.post("/api/v1/auth/logout", { headers: {
        Origin: origin, "X-CSRF-Token": (await login.json()).csrf_token,
      } });
      expect(logout.status()).toBe(204);
    } finally {
      await other.close();
    }
    expect((await execute("docker", ["inspect", "--format", "{{.State.Running}}", original])).stdout.trim()).toBe("true");
    await state("online", "Online");
  });

  let enrollNew: ReturnType<typeof enroll>;
  let nextID: string;
  await test.step("07. Cài lại cùng GUID, một hồ sơ chờ duyệt và token chưa bị dùng", async () => {
    const issued = await context.request.post(tokenPath, { headers: await authHeaders(context, origin), data: {
      group_id: group, expires_at: new Date(Date.now() + 3_600_000).toISOString(), max_uses: 1,
    } });
    expect(issued.status()).toBe(201);
    const data = await issued.json();
    replacementToken = data.enrollment_token;
    enrollNew = enroll("replacement", machine, replacementToken);
    void enrollNew.catch(() => undefined);
    await expect.poll(async () => {
      const pending = await context.request.get(`/api/v1/enrollment-requests?machine_id=${machineID}`);
      return (await pending.json()).items?.length;
    }, { timeout: 15_000 }).toBe(1);
    const list = await context.request.get(`${tokenPath}?group_id=${group}`);
    expect((await list.json()).items.find((item: { token_id: string }) => item.token_id === data.token.token_id)).toMatchObject({ used_count: 0 });
    await state("online", "Online");
  });

  await test.step("08. Duyệt thay thế, Agent mới nhận kết quả, bản cài cũ bị huỷ đăng ký", async () => {
    await panel.getByRole("button", { name: "Xem yêu cầu cài lại" }).click();
    await page.getByRole("button", { name: "Duyệt thay thế", exact: true }).click();
    await page.getByRole("button", { name: "Xác nhận thay thế" }).click();
    nextID = (await enrollNew).stdout.trim().split("agent_id=")[1];
    expect(nextID).toMatch(/^[0-9a-f-]{36}$/);
    expect(nextID).not.toBe(agentID);
    await expect(page.getByLabel("Nhóm", { exact: true })).toHaveValue(group);
    await expect(button).toHaveCount(1);
    await expect(panel.locator("summary")).toHaveCount(2);
    await expect(panel.locator("summary").filter({ hasText: agentID })).toContainText("Đã thay thế");
    await expect.poll(async () => (await execute("docker", ["inspect", "--format", "{{.State.Running}}", original])).stdout.trim()).toBe("false");
    // Bản cài bị thay thế đã kết thúc hẳn, nên Gateway đóng phiên bằng UNENROLLED
    // và Agent giả lập báo "đã bị huỷ đăng ký" (LLD 9.7 mục 3.3). CERT_REVOKED chỉ
    // còn dành cho bản cài bị thu hồi khẩn cấp. So cả câu lỗi để khi hỏng thấy ngay
    // Agent đã nói gì.
    const reopen = await compose(["run", "--rm", "-T", "--no-deps", ...simArgs("original"), "agent-sim", "kt05"])
      .then(({ stdout }) => `lệnh chạy được: ${stdout}`, ({ stderr }: { stderr: string }) => stderr);
    expect(reopen).toContain("agent đã bị huỷ đăng ký ở server");
    await session("replacement", replacement);
    await state("online", "Online");
    await expect(panel.getByText(nextID, { exact: true }).first()).toBeVisible();

    // Ticket 15: tải lại trang Máy trên lab thật, tìm lại theo ID Máy rồi mở
    // từng bản cài theo Agent ID. Lựa chọn không nằm trong URL nên ngăn đóng
    // sau khi tải lại, còn dữ liệu đọc lại từ Agent Management.
    await page.reload();
    await expect(panel).toHaveCount(0);
    await page.getByRole("searchbox", { name: "Tìm Máy" }).fill(machineID);
    await expect(button).toHaveAttribute("data-machine-id", machineID);
    await button.click();
    for (const [id, lifecycle] of [[agentID, "Đã thay thế"], [nextID, "Đang hoạt động"]] as const) {
      const installation = panel.locator("details").filter({ has: page.locator("summary", { hasText: id }) });
      await installation.locator("summary").click();
      await expect(installation.locator("summary")).toContainText(lifecycle);
      await expect(installation.getByText("ID bản cài", { exact: true })).toBeVisible();
    }
    await page.getByRole("searchbox", { name: "Tìm Máy" }).fill("KT-05");
  });

  await test.step("09. Read-only có CSRF gọi API cấp token nhận 403 và không đổi danh sách", async () => {
    const headers = await authHeaders(context, origin);
    const username = "fixture-read-only", temporary = "console-temporary-test-password", password = "console-replaced-test-password";
    const created = await context.request.post("/api/v1/users", { headers, data: {
      username, role: "read_only", temporary_password: temporary,
    } });
    expect(created.status()).toBe(201);
    const viewer = await browser.newContext({ baseURL, ignoreHTTPSErrors: true });
    try {
      const login = await viewer.request.post("/api/v1/auth/login", { headers: { Origin: origin }, data: { username, password: temporary } });
      expect(login.status()).toBe(200);
      const changed = await viewer.request.post("/api/v1/auth/password/change", { headers: {
        Origin: origin, "X-CSRF-Token": (await login.json()).csrf_token,
      }, data: { current_password: temporary, new_password: password } });
      expect(changed.status()).toBe(204);
      expect((await viewer.request.post("/api/v1/auth/login", { headers: { Origin: origin }, data: { username, password } })).status()).toBe(200);
      const before = await (await context.request.get(`${tokenPath}?group_id=${group}`)).json();
      const denied = await viewer.request.post(tokenPath, { headers: {
        ...(await authHeaders(viewer, origin)), "X-User-Role": "administrator",
      }, data: { group_id: group, expires_at: new Date(Date.now() + 3_600_000).toISOString(), max_uses: 1 } });
      expect(denied.status()).toBe(403);
      expect((await denied.json()).code).toBe("FORBIDDEN");
      expect(await (await context.request.get(`${tokenPath}?group_id=${group}`)).json()).toEqual(before);
    } finally {
      await viewer.close();
    }
  });

  await test.step("11. Agent chỉ qua CONNECT, lưu bí mật và gửi bù bản ghi 4 đến 6", async () => {
    const issued = await context.request.post(tokenPath, { headers: await authHeaders(context, origin), data: {
      group_id: group, expires_at: new Date(Date.now() + 3_600_000).toISOString(), max_uses: 1,
    } });
    expect(issued.status()).toBe(201);
    const { enrollment_token } = await issued.json();
    function throughProxy(command: string, extra: string[] = []) {
      return compose(["run", "--rm", "-T", "--no-deps", ...simArgs("proxy"),
        "-e", "EDR_AGENT_SIM_ENROLL_TOKEN", ...extra, "agent-sim-proxy", command], {
        EDR_AGENT_SIM_ENROLL_TOKEN: enrollment_token,
      });
    }
    await compose(["up", "-d", "console-connect-proxy"]);
    // Máy giả lập của ca này chỉ ở mạng proxy-client, khác mạng Gateway.
    expect(await throughProxy("enroll", ["-e", "EDR_AGENT_SIM_PROXY_URL="]).then(() => true, () => false)).toBe(false);
    const first = await throughProxy("kt05");
    const id = first.stdout.trim().match(/agent_id=([0-9a-f-]{36})/)?.[1];
    expect(id).toBeTruthy();
    expect(first.stdout).toContain("acked=3 acked_seq=3");

    await compose(["stop", "console-connect-proxy"]);
    // Hạn gửi ngắn hơn hạn 65 giây của compose: lệnh tự thoát khi proxy tắt.
    // Với hạn 2 phút mặc định, container còn chạy sau khi compose bị dừng,
    // nối lại khi proxy bật và thay phiên của lệnh session bên dưới.
    expect(await throughProxy("kt05", ["-e", "EDR_AGENT_SIM_DELIVER_TIMEOUT=20s"]).then(() => true, () => false)).toBe(false);
    await compose(["up", "-d", "console-connect-proxy"]);
    const name = `${project}-proxy-session`;
    await compose(["run", "-d", "--name", name, "-T", "--no-deps", ...simArgs("proxy"), "agent-sim-proxy", "session"]);
    await expect.poll(async () => (await execute("docker", ["logs", name])).stdout).toContain(`agent_id=${id} acked=3 acked_seq=6`);
    expect((await compose(["logs", "--no-color", "console-connect-proxy"])).stdout).toContain("CONNECT agent-gateway:8443");
    const list = await context.request.get(`${machinesPath}?group_id=${group}`);
    machineID = (await list.json()).items.find((item: { agent_id: string }) => item.agent_id === id).machine_id;
    await page.keyboard.press("Escape");
    await page.getByRole("searchbox", { name: "Tìm Máy" }).fill(machineID);
    await expect(button).toHaveAttribute("data-machine-id", machineID);
    await button.click();
    await state("online", "Online");
    await expect(panel.getByText("Có thể lấy mã gỡ.", { exact: true })).toBeVisible();
  });

  await test.step("10. Tải nền qua HTTPS không giữ phiên Console", async () => {
    const policyResponse = await context.request.get("/api/v1/security-policy");
    expect(policyResponse.status()).toBe(200);
    const policy = await policyResponse.json();
    const updated = await context.request.put("/api/v1/security-policy", {
      headers: await authHeaders(context, origin), data: { ...policy, idle_timeout_seconds: 2 },
    });
    expect(updated.status()).toBe(200);
    const unauthenticated = page.waitForResponse((r) => r.url().includes(machinesPath) && r.status() === 401, { timeout: 35_000 });
    // IAM dùng giờ thật. Đồng hồ trình duyệt chỉ điều khiển nhịp tải 30 giây.
    await new Promise((resolve) => setTimeout(resolve, 3_000));
    await page.clock.fastForward(31_000);
    await unauthenticated;
    await expect(page).toHaveURL("/login");
    await expect(page.getByText("Phiên đã hết hạn. Vui lòng đăng nhập lại.")).toBeVisible();

    // Ticket 25: tải nền rồi hết phiên Console không làm gián đoạn phiên Agent.
    // Container phiên qua proxy vẫn chạy, và một phiên Console mới (idle 2 giây
    // nên gọi ngay sau đăng nhập) vẫn thấy Máy đó Online.
    expect((await execute("docker", ["inspect", "--format", "{{.State.Running}}", `${project}-proxy-session`])).stdout.trim()).toBe("true");
    const fresh = await browser.newContext({ baseURL, ignoreHTTPSErrors: true });
    try {
      const login = await fresh.request.post("/api/v1/auth/login", { headers: { Origin: origin }, data: account });
      expect(login.status()).toBe(200);
      const detail = await fresh.request.get(`${machinesPath}/${machineID}`);
      expect(detail.status()).toBe(200);
      expect((await detail.json()).connection).toBe("online");
      // Trả cấu hình bảo mật về như trước bước này (ticket 14 Phase 2): các ca
      // Phase 2 chạy sau trên cùng project cần hạn idle bình thường. Ghi ngay
      // sau khi đăng nhập, trước khi phiên 2 giây hết hạn.
      const restored = await fresh.request.put("/api/v1/security-policy", {
        headers: { Origin: origin, "X-CSRF-Token": (await login.json()).csrf_token },
        data: { ...policy, version: (await updated.json()).version },
      });
      expect(restored.status()).toBe(200);
    } finally {
      await fresh.close();
    }
  });
});
