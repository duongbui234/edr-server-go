import { execFile } from "node:child_process";
import { randomUUID } from "node:crypto";
import { readFileSync } from "node:fs";
import { promisify } from "node:util";
import { expect, test, type APIRequestContext, type Browser, type Page } from "@playwright/test";

// Các ca Web Console của nghiệm thu Phase 2 (ticket 14; kế hoạch "Nghiệm thu
// Phase 2", gạch "Web Console"). Chạy qua make lab-console trên project
// Compose tạm, sau phase1.spec.ts. Các ca dùng chung dữ liệu theo thứ tự nên
// chạy nối tiếp: một ca lỗi thì các ca sau bỏ qua thay vì báo lỗi dây chuyền.
test.describe.configure({ mode: "serial" });
// Ô "Từ giờ", "Đến giờ" dùng giờ trình duyệt; UTC để nhập thẳng mốc nửa đêm UTC.
test.use({ timezoneId: "UTC" });

const execute = promisify(execFile);
const env = process.env;
const project = env.EDR_PHASE1_COMPOSE_PROJECT;
const account = { username: env.EDR_CONSOLE_TEST_USERNAME!, password: env.EDR_CONSOLE_TEST_PASSWORD! };

// Cửa sổ giờ phát sinh của dải nghiệm thu (internal/agentsim/plan.go): 42–44
// ba giây cuối trước nửa đêm UTC 02/12/2026, 45–50 đúng nửa đêm.
const nine = { from: "2026-12-01T23:59:57", to: "2026-12-02T00:00:01" };
const nineQuery = "time_basis=event&from=2026-12-01T23:59:57.000Z&to=2026-12-02T00:00:01.000Z";
// Tên loại của 3002 và chín lớp Phase 2 (ticket 17) như cột "Loại" hiện.
const classNames = ["Xác thực", "Tạo tệp", "Nạp DLL", "Tạo tác vụ theo lịch", "Tiến trình", "Phát hiện",
  "Kết nối mạng", "Quét", "Khắc phục tệp", "Tạo dịch vụ Windows"];
// Sáu sự kiện 45–50: tiến trình, nạp DLL, mạng, tạo tệp, dịch vụ, tác vụ lịch.
const otherClasses = ["Tiến trình", "Nạp DLL", "Kết nối mạng", "Tạo tệp", "Tạo dịch vụ Windows", "Tạo tác vụ theo lịch"];

// Dữ liệu các ca sau dùng lại: Agent KT-05 của ca đầu (nhóm Kế toán P2) và
// Máy hai bản cài của ca thứ hai (nhóm Hai bản cài P2).
const shared = { kt05: "", kt05Event: "", twoGroup: "", twoMachine: "", firstInstall: "" };

// compose chỉ gọi project tạm do lab-console tạo. Biến bí mật truyền qua môi
// trường để lỗi của execFile không ghi chúng trong danh sách đối số.
async function compose(args: string[], variables: NodeJS.ProcessEnv = {}, timeout = 65_000) {
  const { EDR_PHASE1_COMPOSE_FILE: main, EDR_PHASE1_COMPOSE_OVERRIDE: override, EDR_PHASE1_COMPOSE_ENV: config } = env;
  if (!project || !main || !override || !config) throw new Error("Chạy test này qua make lab-console.");
  return execute("docker", ["compose", "-p", project, "--env-file", config, "-f", main, "-f", override, ...args], {
    env: { ...env, ...variables }, timeout,
  });
}

// labSecret đọc một biến của .env tạm mà lab-console sinh (mật khẩu superuser
// PostgreSQL, tài khoản quản trị ClickHouse). Chỉ dùng cho bước dựng tình huống.
function labSecret(name: string): string {
  const line = readFileSync(env.EDR_PHASE1_COMPOSE_ENV!, "utf8").split("\n").find((entry) => entry.startsWith(`${name}=`));
  if (!line) throw new Error(`.env của lab thiếu ${name}`);
  return line.slice(name.length + 1).replace(/^['"]|['"]$/g, "");
}

// psql chạy câu SQL bằng superuser của lab: chỉ cho những thay đổi sản phẩm
// chưa có API (fixture phạm vi nhóm, gây lỗi ghi kiểm toán).
async function psql(database: string, sql: string) {
  return (await compose(["exec", "-T", "-e", "PGPASSWORD", "postgres", "psql", "-h", "127.0.0.1", "-U", "postgres",
    "-d", database, "-v", "ON_ERROR_STOP=1", "-tAc", sql], { PGPASSWORD: labSecret("EDR_POSTGRES_PASSWORD") })).stdout.trim();
}

// clickhouse đọc kho bằng tài khoản quản trị của lab.
async function clickhouse(sql: string) {
  return (await compose(["exec", "-T", "-e", "CLICKHOUSE_PASSWORD", "clickhouse", "clickhouse-client", "--host", "127.0.0.1",
    "--user", labSecret("EDR_CLICKHOUSE_USER"), "-q", sql], { CLICKHOUSE_PASSWORD: labSecret("EDR_CLICKHOUSE_PASSWORD") })).stdout.trim();
}

// group tạo nhóm Máy và token đăng ký dùng $uses lượt, trả token.
async function group(name: string, uses: number) {
  await compose(["exec", "-T", "agent-management", "/app/edr-agent-management", "group", "create", "--name", name]);
  return (await compose(["exec", "-T", "agent-management", "/app/edr-agent-management",
    "token", "create", "--group", name, "--max-uses", String(uses)])).stdout.trim();
}

// sim chạy agent giả lập với tệp trạng thái riêng trong volume của lab.
function sim(file: string, command: string, variables: Record<string, string>) {
  const names = Object.keys(variables).flatMap((name) => ["-e", name]);
  return compose(["run", "--rm", "-T", "--no-deps", "-e", `EDR_AGENT_SIM_STATE_FILE=/var/lib/edr-agent-sim/${file}.db`,
    ...names, "agent-sim", command], variables);
}

// plan chạy một bước dải nghiệm thu: xếp tới số until, drop thì bỏ Ack của lô đầu.
async function plan(file: string, until: number, variables: Record<string, string>, drop = false) {
  const { stdout } = await sim(file, "kt05-plan", {
    ...variables, EDR_AGENT_SIM_PLAN_UNTIL: String(until), ...(drop ? { EDR_AGENT_SIM_DROP_ACK: "true" } : {}),
  });
  return stdout.trim();
}

async function login(page: Page, username = account.username, password = account.password) {
  await page.goto("/login");
  await page.getByLabel("Tên đăng nhập").fill(username);
  await page.getByLabel("Mật khẩu", { exact: true }).fill(password);
  // Chờ đúng phản hồi đăng nhập: trượt thì thông báo có mã HTTP và mã lỗi API.
  // Chỉ nhìn địa chỉ trang thì bị từ chối, máy chủ chậm và mất phiên ngay sau
  // khi đăng nhập trông giống hệt nhau.
  const answered = page.waitForResponse((r) => new URL(r.url()).pathname === "/api/v1/auth/login", { timeout: 30_000 });
  await page.getByRole("button", { name: "Đăng nhập", exact: true }).click();
  const response = await answered;
  // Chỉ lấy thân phản hồi khi lỗi: thân của lần thành công có mã CSRF.
  const reason = response.ok() ? "" : await response.text();
  expect(response.status(), `Đăng nhập ${username}: ${reason}`).toBe(200);
  await expect(page, `Đăng nhập ${username} trả 200 nhưng trang không chuyển tới Máy`).toHaveURL("/machines");
}

// Dùng cookie thật của context, lấy CSRF từ đúng phiên rồi gửi Origin.
async function authHeaders(request: APIRequestContext, origin: string) {
  const current = await request.get("/api/v1/auth/session");
  expect(current.status()).toBe(200);
  return { Origin: origin, "X-CSRF-Token": (await current.json()).csrf_token as string };
}

// IAM giữ tối đa 3 phiên mỗi tài khoản: mọi ca đăng xuất ở cuối.
async function logout(request: APIRequestContext, origin: string) {
  const response = await request.post("/api/v1/auth/logout", { headers: await authHeaders(request, origin) });
  expect(response.status()).toBe(204);
}

// account tạo tài khoản qua API của Administrator rồi đổi mật khẩu tạm như
// người dùng thật. Trả user_id và mật khẩu mới.
async function newAccount(admin: APIRequestContext, browser: Browser, baseURL: string, username: string, role: string) {
  const origin = new URL(baseURL).origin;
  const temporary = `tam-${randomUUID()}`, password = `moi-${randomUUID()}`;
  const created = await admin.post("/api/v1/users", { headers: await authHeaders(admin, origin), data: {
    username, role, temporary_password: temporary,
  } });
  expect(created.status()).toBe(201);
  const userID = (await created.json()).user_id as string;
  const context = await browser.newContext({ baseURL, ignoreHTTPSErrors: true });
  try {
    const first = await context.request.post("/api/v1/auth/login", { headers: { Origin: origin }, data: { username, password: temporary } });
    expect(first.status()).toBe(200);
    const changed = await context.request.post("/api/v1/auth/password/change", { headers: {
      Origin: origin, "X-CSRF-Token": (await first.json()).csrf_token,
    }, data: { current_password: temporary, new_password: password } });
    expect(changed.status()).toBe(204);
  } finally {
    await context.close();
  }
  return { userID, password };
}

// machineOf tìm Machine ID của Agent qua API Máy (tên có thể trùng giữa các ca).
async function machineOf(request: APIRequestContext, hostname: string, agentID: string) {
  const list = await request.get(`/api/v1/machines?q=${encodeURIComponent(hostname)}`);
  expect(list.status()).toBe(200);
  return ((await list.json()).items as { agent_id: string; machine_id: string }[]).find((item) => item.agent_id === agentID)!.machine_id;
}

// pagedIDs đi hết các trang của danh sách sự kiện với cỡ trang limit.
async function pagedIDs(request: APIRequestContext, query: string, limit: number) {
  const pages: string[][] = [];
  let cursor = "";
  do {
    const response = await request.get(`/api/v1/events?${query}&limit=${limit}${cursor ? `&cursor=${cursor}` : ""}`);
    expect(response.status()).toBe(200);
    const page = await response.json();
    pages.push(page.items.map((item: { event_id: string }) => item.event_id));
    cursor = page.next_cursor ?? "";
  } while (cursor);
  return pages;
}

// rewind lùi group Event normalize về đầu topic nguồn bằng job dlq-rewind.
// Group phải rỗng; consumer vừa dừng có thể chưa rời group nên thử lại.
async function rewindNormalize() {
  await expect.poll(async () => compose(["run", "--rm", "-T", "dlq-rewind", "rewind", "--group", "edr-event-normalize",
    "--source", "agent.events.raw:0:0"]).then(({ stdout }) => stdout, () => ""), { timeout: 60_000, intervals: [3_000] })
    .toMatch(/^rewound .* group=edr-event-normalize /);
}

const eventRows = (page: Page) => page.getByRole("region", { name: "Danh sách sự kiện" }).locator("tbody tr");

// search bấm "Tra cứu" và chờ trang hiện xong kết quả của chính lần bấm này.
// Bấm lại cùng bộ lọc chỉ xoá bảng cũ ở nhịp render sau (resetQueries), nên
// đọc bảng ngay sau click có thể gặp bảng trước đó; vì dữ liệu phát lại giống
// hệt, kiểm tra trên bảng cũ vẫn đạt mà không chứng minh gì. Hàm chờ phản hồi
// GET danh sách rồi chờ hết trạng thái đang tải; trả mã HTTP để vòng thăm dò
// tự quyết thử lại khi kho chưa sẵn sàng.
async function search(page: Page) {
  const response = page.waitForResponse((answer) =>
    new URL(answer.url()).pathname === "/api/v1/events" && answer.request().method() === "GET");
  await page.getByRole("button", { name: "Tra cứu" }).click();
  const status = (await response).status();
  await expect(page.getByText("Đang tải sự kiện…")).toHaveCount(0);
  return status;
}

test("Phase 2 · KT-05 1–50 mất Ack, phát lại qua nửa đêm UTC và phân trang trùng giờ", async ({ page, context, baseURL }) => {
  test.skip(!project, "Cần lab Compose của make lab-console.");
  test.setTimeout(300_000);
  const origin = new URL(baseURL!).origin;
  const token = await group("Kế toán P2", 1);
  const variables = { EDR_AGENT_SIM_ENROLL_TOKEN: token, EDR_AGENT_SIM_HOSTNAME: "KT-05" };
  const first = await plan("p2-kt05", 41, variables);
  expect(first).toMatch(/received=0 batches=1 acked=41 acked_seq=41 ack_dropped=0$/);
  expect(await plan("p2-kt05", 44, variables, true)).toMatch(/received=41 batches=1 acked=0 acked_seq=41 ack_dropped=44$/);
  // Mất Ack sau khi server lưu mốc 44: HelloResult báo 44, Agent chỉ gửi 45–50.
  expect(await plan("p2-kt05", 50, variables)).toMatch(/received=44 batches=1 acked=6 acked_seq=50 ack_dropped=0$/);
  const agentID = first.match(/agent_id=([0-9a-f-]{36})/)![1];
  shared.kt05 = agentID;

  await login(page);
  try {
    const machineID = await machineOf(context.request, "KT-05", agentID);
    // Đường 1: mở trang Sự kiện từ thanh điều hướng rồi chọn Máy và bản cài.
    await page.getByRole("link", { name: "Sự kiện", exact: true }).click();
    await expect(page).toHaveURL("/events");
    // Địa chỉ đổi trước khi React vẽ trang mới, còn allTextContents đọc một lần
    // rồi trả ngay: đọc thẳng có thể gặp trang Máy cũ và nhận danh sách rỗng.
    const classes = page.getByLabel("Loại sự kiện").locator("option");
    await expect.poll(async () => (await classes.allTextContents()).slice(1).sort()).toEqual([...classNames].sort());
    await page.getByRole("searchbox", { name: "Tìm Máy" }).fill(machineID);
    await expect(page.getByLabel("Máy", { exact: true }).locator(`option[value="${machineID}"]`)).toHaveCount(1);
    await page.getByLabel("Máy", { exact: true }).selectOption(machineID);
    await expect(page.getByLabel("Bản cài")).toHaveValue(agentID);
    await page.getByLabel("Mốc thời gian").selectOption("event");
    await page.getByLabel("Từ giờ").fill(nine.from);
    await page.getByLabel("Đến giờ").fill(nine.to);
    await search(page);
    // Chờ kho có đủ: Ack chỉ chứng minh bus, sink ghi bất đồng bộ.
    await expect.poll(async () => {
      await search(page);
      return eventRows(page).count();
    }, { timeout: 60_000, intervals: [2_000] }).toBe(9);
    await expect(eventRows(page).filter({ hasText: "Thất bại" })).toHaveCount(3);
    await expect(eventRows(page).filter({ hasText: "Xác thực" })).toHaveCount(3);
    for (const name of otherClasses) {
      await expect(eventRows(page).filter({ hasText: name }), name).toHaveCount(1);
    }
    const shown = (await page.getByRole("region", { name: "Danh sách sự kiện" }).locator("tbody code").allTextContents()).sort();
    shared.kt05Event = shown[0];

    // Phân trang hai sự kiện một trang: sáu sự kiện trùng giờ nửa đêm vẫn đủ
    // chín ID, không lặp, cùng thứ tự với trang lớn.
    const query = `agent_id=${agentID}&${nineQuery}`;
    const pages = await pagedIDs(context.request, query, 2);
    expect(pages.map((ids) => ids.length)).toEqual([2, 2, 2, 2, 1]);
    expect(pages.flat()).toEqual((await pagedIDs(context.request, query, 200)).flat());
    expect([...new Set(pages.flat())].sort()).toEqual(shown);

    // Phát lại qua nửa đêm UTC: lùi offset Event normalize để cả dải được
    // chuẩn hoá và ghi kho lần nữa. Bảng giữ chín dòng, cùng ID và giờ nhận.
    const receivedBefore = await eventRows(page).locator("td:nth-child(5)").allTextContents();
    const rowsBefore = Number(await clickhouse(`SELECT count() FROM edr.events WHERE agent_id = '${agentID}'`));
    await compose(["stop", "event-normalize"]);
    try {
      await rewindNormalize();
    } finally {
      await compose(["start", "event-normalize"]);
    }
    await expect.poll(async () => Number(await clickhouse(`SELECT count() FROM edr.events WHERE agent_id = '${agentID}'`)),
      { timeout: 120_000, intervals: [2_000] }).toBeGreaterThanOrEqual(rowsBefore + 50);
    expect(await search(page)).toBe(200);
    await expect(eventRows(page)).toHaveCount(9);
    expect(await eventRows(page).locator("td:nth-child(5)").allTextContents()).toEqual(receivedBefore);
    expect((await page.getByRole("region", { name: "Danh sách sự kiện" }).locator("tbody code").allTextContents()).sort()).toEqual(shown);
  } finally {
    await logout(context.request, origin);
  }
});

test("Phase 2 · Mở Sự kiện từ chi tiết Máy, đổi bản cài và khoảng mất", async ({ page, context, baseURL }) => {
  test.skip(!project, "Cần lab Compose của make lab-console.");
  test.setTimeout(240_000);
  const origin = new URL(baseURL!).origin;
  const token = await group("Hai bản cài P2", 2);
  const guid = randomUUID();
  const variables = { EDR_AGENT_SIM_ENROLL_TOKEN: token, EDR_AGENT_SIM_HOSTNAME: "KT-07", EDR_AGENT_SIM_MACHINE_GUID: guid };
  const first = await plan("p2-install-1", 4, variables);
  expect(first).toMatch(/acked_seq=4 /);
  const firstAgent = first.match(/agent_id=([0-9a-f-]{36})/)![1];

  await login(page);
  try {
    const machineID = await machineOf(context.request, "KT-07", firstAgent);
    // Cài lại cùng GUID: chờ Administrator duyệt thay thế qua API rồi gửi.
    const enroll = sim("p2-install-2", "enroll", variables);
    void enroll.catch(() => undefined);
    let requestID = "";
    await expect.poll(async () => {
      const pending = await context.request.get(`/api/v1/enrollment-requests?machine_id=${machineID}`);
      requestID = (await pending.json()).items?.[0]?.request_id ?? "";
      return requestID;
    }, { timeout: 30_000 }).not.toBe("");
    const approved = await context.request.post(`/api/v1/enrollment-requests/${requestID}/approve`, {
      headers: await authHeaders(context.request, origin), data: { expected_agent_id: firstAgent },
    });
    expect(approved.status()).toBe(200);
    const secondAgent = (await enroll).stdout.trim().split("agent_id=")[1];
    expect(secondAgent).toMatch(/^[0-9a-f-]{36}$/);
    expect(await plan("p2-install-2", 2, variables)).toMatch(/acked_seq=2 /);
    // Tạo lại hàng đợi của bản cài mới: server ghi khoảng loại 2.
    await sim("p2-install-2", "new-queue", variables);
    expect(await plan("p2-install-2", 1, variables)).toMatch(/acked_seq=1 /);
    shared.twoMachine = machineID;
    shared.firstInstall = firstAgent;
    shared.twoGroup = (await (await context.request.get(`/api/v1/machines/${machineID}`)).json()).installations
      .find((item: { agent_id: string }) => item.agent_id === firstAgent).group_id;

    // Đường 2: từ chi tiết Máy, khoảng mất hiện ở bản cài hiện hành.
    await page.getByRole("searchbox", { name: "Tìm Máy" }).fill(machineID);
    await page.locator(`button[data-machine-id="${machineID}"]`).click();
    const panel = page.getByRole("dialog", { name: "KT-07", exact: true });
    // Khi tạo lại hàng đợi, server ghi khoảng loại 2 cho cả năm luồng của hàng đợi cũ
    // (Telemetry, Trạng thái Agent, …); ca này chỉ cần đúng một khoảng trên luồng Telemetry.
    const gap = panel.getByRole("listitem")
      .filter({ hasText: "Tạo lại hàng đợi, số mất chưa biết" })
      .filter({ hasText: /· Telemetry$/ });
    await expect(gap).toHaveCount(1);
    await expect(gap).toContainText(/\d{1,2}:\d{2}:\d{2}.* · Telemetry/);
    // Mỗi bản cài trong lịch sử có liên kết riêng; mở đúng dòng của bản cài đầu.
    const history = panel.locator("details").filter({ has: page.locator("summary", { hasText: firstAgent }) });
    await history.locator("summary").click();
    await history.getByRole("link", { name: "Xem sự kiện" }).click();
    expect(new URL(page.url()).searchParams.get("agent_id")).toBe(firstAgent);
    await page.getByLabel("Mốc thời gian").selectOption("received");
    await expect.poll(async () => {
      await search(page);
      return eventRows(page).count();
    }, { timeout: 60_000, intervals: [2_000] }).toBe(4);
    await expect(eventRows(page).first()).toContainText("KT-07");

    // Đổi bản cài trong bộ lọc: danh sách chỉ còn sự kiện của bản cài mới.
    await page.getByLabel("Bản cài").selectOption(secondAgent);
    await expect.poll(async () => {
      await search(page);
      return eventRows(page).count();
    }, { timeout: 60_000, intervals: [2_000] }).toBe(3);
    expect(new URL(page.url()).searchParams.get("agent_id")).toBe(secondAgent);
  } finally {
    await logout(context.request, origin);
  }
});

test("Phase 2 · Prometheus dừng: Chưa có số liệu, vẫn gửi và tra cứu sự kiện mới", async ({ page, context, baseURL }) => {
  test.skip(!project, "Cần lab Compose của make lab-console.");
  test.setTimeout(180_000);
  const origin = new URL(baseURL!).origin;
  const token = await group("Prometheus P2", 1);
  await login(page);
  await compose(["stop", "prometheus"]);
  try {
    await page.getByRole("link", { name: "Tình trạng thu thập", exact: true }).click();
    for (const stage of ["Agent", "Chuẩn hoá", "Ghi kho", "DLQ"]) {
      await expect(page.getByRole("region", { name: stage, exact: true }), stage).toContainText("Chưa có số liệu");
    }
    const sent = await plan("p2-prometheus", 3, { EDR_AGENT_SIM_ENROLL_TOKEN: token, EDR_AGENT_SIM_HOSTNAME: "KT-PROM" });
    expect(sent).toMatch(/acked_seq=3 /);
    const agentID = sent.match(/agent_id=([0-9a-f-]{36})/)![1];
    await page.goto(`/events?agent_id=${agentID}&time_basis=received`);
    await expect.poll(async () => {
      await search(page);
      return eventRows(page).count();
    }, { timeout: 60_000, intervals: [2_000] }).toBe(3);
  } finally {
    await compose(["start", "prometheus"]);
    await logout(context.request, origin);
  }
});

test("Phase 2 · Ba vai trò qua giao diện và gọi trực tiếp", async ({ page, context, browser, baseURL }) => {
  test.skip(!project, "Cần lab Compose của make lab-console.");
  test.setTimeout(180_000);
  const origin = new URL(baseURL!).origin;
  await login(page);
  const events = `/api/v1/events?agent_id=${shared.kt05}&${nineQuery}`;
  try {
    // Administrator: thấy mục quản trị, gọi được API quản trị.
    await expect(page.getByRole("link", { name: "Người dùng", exact: true })).toBeVisible();
    await expect(page.getByRole("link", { name: "Token đăng ký", exact: true })).toBeVisible();
    expect((await context.request.get("/api/v1/users")).status()).toBe(200);
    expect((await (await context.request.get(events)).json()).items).toHaveLength(9);
    for (const [role, label] of [["soc_analyst", "SOC Analyst"], ["read_only", "Read-only"]] as const) {
      const username = `p2-${role.replace("_", "-")}`;
      const { password } = await newAccount(context.request, browser, baseURL!, username, role);
      const other = await browser.newContext({ baseURL, ignoreHTTPSErrors: true, timezoneId: "UTC" });
      const view = await other.newPage();
      try {
        await login(view, username, password);
        await expect(view.getByRole("button", { name: `Tài khoản · ${label}` })).toBeVisible();
        for (const link of ["Máy", "Sự kiện", "Tình trạng thu thập"]) {
          await expect(view.getByRole("link", { name: link, exact: true }), `${label}: ${link}`).toBeVisible();
        }
        for (const link of ["Người dùng", "Token đăng ký"]) {
          await expect(view.getByRole("link", { name: link, exact: true }), `${label}: ${link}`).toHaveCount(0);
        }
        // Chờ đúng phản hồi danh sách của trang: trượt thì thông báo có mã HTTP
        // và mã lỗi API, phân biệt lỗi quyền, quá lượt đọc hay kho chậm.
        const listed = view.waitForResponse((r) => r.url().includes("/api/v1/events?") && r.request().method() === "GET", { timeout: 30_000 });
        await view.goto(`/events?agent_id=${shared.kt05}&from=${encodeURIComponent("2026-12-01T23:59:57.000Z")}&to=${encodeURIComponent("2026-12-02T00:00:01.000Z")}`);
        const response = await listed;
        expect(response.status(), `${label}: ${await response.text()}`).toBe(200);
        await expect(eventRows(view)).toHaveCount(9);
        // Gọi thẳng API như công cụ ngoài trình duyệt: quyền do IAM quyết định.
        const headers = await authHeaders(other.request, origin);
        expect((await other.request.get(events)).status()).toBe(200);
        const detail = await other.request.get(`/api/v1/events/${shared.kt05Event}`);
        expect(detail.status()).toBe(200);
        // Nhu cầu 47: không vai trò nào đọc được protobuf gốc hay nội dung DLQ.
        // JSON chi tiết đã chiếu bỏ payload của envelope (06.4 mục 5), và không
        // có tuyến nào trả byte gốc.
        expect(JSON.stringify(await detail.json()), `${label}: chi tiết không có payload`).not.toContain('"payload"');
        expect((await other.request.get(`/api/v1/events/${shared.kt05Event}/raw`)).status(), `${label}: không có tuyến byte gốc`).toBe(404);
        expect((await other.request.get("/api/v1/collection/status")).status()).toBe(200);
        for (const path of ["/api/v1/users", "/api/v1/enrollment-tokens", "/api/v1/enrollment-requests", "/api/v1/security-policy"]) {
          const denied = await other.request.get(path);
          expect(denied.status(), `${label}: GET ${path}`).toBe(403);
          expect((await denied.json()).code).toBe("FORBIDDEN");
        }
        const write = await other.request.post("/api/v1/agent-groups", { headers: { ...headers, "X-User-Role": "administrator" }, data: { name: "Không được tạo" } });
        expect(write.status(), `${label}: POST /api/v1/agent-groups`).toBe(403);
        await logout(other.request, origin);
      } finally {
        await other.close();
      }
    }
  } finally {
    await logout(context.request, origin);
  }
});

test("Phase 2 · Lỗi ghi kiểm toán: danh sách và chi tiết không trả dữ liệu", async ({ page, context, baseURL }) => {
  test.skip(!project, "Cần lab Compose của make lab-console.");
  test.setTimeout(120_000);
  const origin = new URL(baseURL!).origin;
  const listURL = `/events?agent_id=${shared.kt05}&from=${encodeURIComponent("2026-12-01T23:59:57.000Z")}&to=${encodeURIComponent("2026-12-02T00:00:01.000Z")}`;
  await login(page);
  // Event Search ghi kiểm toán trước khi trả dữ liệu (Q17). Thu quyền INSERT
  // của role runtime trên bảng kiểm toán là cách gây lỗi ghi không cần sửa code.
  await psql("edr_event_search", "REVOKE INSERT ON audit_events FROM event_search_runtime");
  try {
    expect((await context.request.get(`/api/v1/events?agent_id=${shared.kt05}&${nineQuery}`)).status()).toBe(503);
    expect((await context.request.get(`/api/v1/events/${shared.kt05Event}`)).status()).toBe(503);
    await page.goto(listURL);
    await expect(page.getByRole("alert")).toBeVisible();
    await expect(page.getByRole("region", { name: "Danh sách sự kiện" })).toHaveCount(0);
    await page.goto(`/events/${shared.kt05Event}`);
    await expect(page.getByRole("alert")).toBeVisible();
    await expect(page.getByRole("region", { name: "JSON OCSF" })).toHaveCount(0);
  } finally {
    await psql("edr_event_search", "GRANT INSERT ON audit_events TO event_search_runtime");
  }
  try {
    await page.goto(listURL);
    await expect(eventRows(page)).toHaveCount(9);
  } finally {
    await logout(context.request, origin);
  }
});

test("Phase 2 · Fixture giới hạn nhóm: danh sách và ID ngoài phạm vi", async ({ page, context, browser, baseURL }) => {
  test.skip(!project, "Cần lab Compose của make lab-console.");
  test.setTimeout(120_000);
  const origin = new URL(baseURL!).origin;
  await login(page);
  const { userID, password } = await newAccount(context.request, browser, baseURL!, "p2-scoped", "read_only");
  await logout(context.request, origin);
  // Mặc định M1 cấp toàn bộ nhóm; fixture chỉ cho xem nhóm Hai bản cài P2.
  await psql("edr_identity_access", `INSERT INTO iam_user_group_scope (user_id, group_id) VALUES ('${userID}', '${shared.twoGroup}')`);
  await login(page, "p2-scoped", password);
  try {
    // Danh sách Máy chỉ còn Máy trong nhóm được cấp.
    const machines = (await (await context.request.get("/api/v1/machines")).json()).items as { machine_id: string }[];
    expect(machines.map((item) => item.machine_id)).toEqual([shared.twoMachine]);
    await expect(page.locator(`button[data-machine-id="${shared.twoMachine}"]`)).toHaveCount(1);
    await expect(page.locator("button[data-machine-id]")).toHaveCount(1);
    // Sự kiện của nhóm khác: danh sách rỗng, mở thẳng theo ID nhận 404.
    expect((await (await context.request.get(`/api/v1/events?agent_id=${shared.kt05}&${nineQuery}`)).json()).items).toEqual([]);
    await page.goto(`/events?agent_id=${shared.kt05}&from=${encodeURIComponent("2026-12-01T23:59:57.000Z")}&to=${encodeURIComponent("2026-12-02T00:00:01.000Z")}`);
    await expect(page.getByText("Không có sự kiện phù hợp.")).toBeVisible();
    const outside = await context.request.get(`/api/v1/events/${shared.kt05Event}`);
    expect(outside.status()).toBe(404);
    expect((await outside.json()).code).toBe("NOT_FOUND");
    await page.goto(`/events/${shared.kt05Event}`);
    await expect(page.getByRole("alert")).toContainText("Không tìm thấy sự kiện.");
    // Trong phạm vi: thấy đủ sự kiện của bản cài đầu.
    await page.goto(`/events?agent_id=${shared.firstInstall}&time_basis=received`);
    await expect(eventRows(page)).toHaveCount(4);
    // Q28: tài khoản giới hạn nhóm chỉ nhận chặng Agent và khoảng mất của nhóm
    // mình; số chung của bus, kho và DLQ bị bỏ khỏi phản hồi.
    const collection = await context.request.get("/api/v1/collection/status");
    expect(collection.status()).toBe(200);
    const stages = await collection.json();
    expect(Object.keys(stages), JSON.stringify(stages)).toContain("agent");
    for (const global of ["normalize", "storage", "dlq"]) {
      expect(stages, `phạm vi nhóm không nhận chặng ${global}`).not.toHaveProperty(global);
    }
  } finally {
    await logout(context.request, origin);
  }
});

// Mốc 2B (ticket 20): Agent giả lập gửi một cảnh báo tại máy trên luồng ALERT
// và ba bản ghi lịch sử bảo vệ trên luồng SCAN (internal/agentsim/protection.go:
// báo cáo quét S1, cách ly Q1, can thiệp T1), cùng giờ phát sinh 01:00:00 UTC
// 02/12/2026. Console hiện đủ bốn dòng với tên loại, lọc theo loại Quét và mở
// chi tiết OCSF của báo cáo quét qua HTTPS.
test("Phase 2 · Mốc 2B: cảnh báo tại máy và lịch sử bảo vệ trên Console", async ({ page, context, baseURL }) => {
  test.skip(!project, "Cần lab Compose của make lab-console.");
  test.setTimeout(180_000);
  const origin = new URL(baseURL!).origin;
  const token = await group("Bảo vệ P2", 1);
  const sent = (await sim("p2-protection", "protection", { EDR_AGENT_SIM_ENROLL_TOKEN: token, EDR_AGENT_SIM_HOSTNAME: "KT-PROT" })).stdout.trim();
  expect(sent).toMatch(/alert_acked=1 scan_acked=3$/);
  const agentID = sent.match(/agent_id=([0-9a-f-]{36})/)![1];
  await login(page);
  try {
    // Cửa sổ giờ phát sinh hai phút quanh 01:00 UTC, ngoài dải nghiệm thu 1–50.
    await page.goto(`/events?agent_id=${agentID}&from=${encodeURIComponent("2026-12-02T00:59:00.000Z")}&to=${encodeURIComponent("2026-12-02T01:01:00.000Z")}`);
    // Ack chỉ chứng minh bus; Event normalize và Event sink ghi kho bất đồng bộ.
    await expect.poll(async () => {
      await search(page);
      return eventRows(page).count();
    }, { timeout: 60_000, intervals: [2_000] }).toBe(4);
    // Cảnh báo tại máy và can thiệp cùng loại 2004 "Phát hiện".
    await expect(eventRows(page).filter({ hasText: "Phát hiện" })).toHaveCount(2);
    await expect(eventRows(page).filter({ hasText: "Quét" })).toHaveCount(1);
    await expect(eventRows(page).filter({ hasText: "Khắc phục tệp" })).toHaveCount(1);
    await page.getByLabel("Loại sự kiện").selectOption({ label: "Quét" });
    await search(page);
    await expect(eventRows(page)).toHaveCount(1);
    await eventRows(page).getByRole("link").click();
    await expect(page.getByRole("heading", { name: "Chi tiết sự kiện" })).toBeVisible();
    // JSON OCSF đã chiếu giữ mã lần quét và số tệp đã quét.
    const ocsf = page.getByRole("region", { name: "JSON OCSF" });
    await expect(ocsf).toContainText('"uid": "S1"');
    await expect(ocsf).toContainText('"num_files": 12');
  } finally {
    await logout(context.request, origin);
  }
});
