import { execFile } from "node:child_process";
import { randomUUID } from "node:crypto";
import { readFileSync } from "node:fs";
import { promisify } from "node:util";
import { expect, test, type Browser, type BrowserContext, type Locator, type Page } from "@playwright/test";
import { changesNetwork, networkSettled } from "./network";

// Các ca Web Console của Phase 3 trên lab thật. Chạy qua make lab-console, sau phase2.spec.ts.

const execute = promisify(execFile);
const env = process.env;

// compose chỉ gọi project tạm do lab-console tạo, như ở phase2.spec.ts. variables đi qua môi trường để token
// không hiện trong danh sách đối số khi lệnh lỗi.
async function compose(args: string[], variables: NodeJS.ProcessEnv = {}) {
  const { EDR_PHASE1_COMPOSE_PROJECT: project, EDR_PHASE1_COMPOSE_FILE: main, EDR_PHASE1_COMPOSE_OVERRIDE: override,
    EDR_PHASE1_COMPOSE_ENV: config } = env;
  if (!project || !main || !override || !config) throw new Error("Chạy test này qua make lab-console.");
  try {
    return (await execute("docker", ["compose", "-p", project, "--env-file", config, "-f", main, "-f", override, ...args], {
      env: { ...env, ...variables }, timeout: 65_000,
    })).stdout.trim();
  } finally {
    if (changesNetwork(args[0])) await networkSettled();
  }
}

// auditRows chạy câu đếm trên bảng kiểm toán bằng superuser của lab: nhật ký kiểm toán không có API đọc. Mặc
// định là database của Identity & Access; thay đổi luật nằm ở database của Detection engine.
function auditRows(where: string, database = "edr_identity_access") {
  const line = readFileSync(env.EDR_PHASE1_COMPOSE_ENV!, "utf8").split("\n").find((entry) => entry.startsWith("EDR_POSTGRES_PASSWORD="));
  return compose(["exec", "-T", "-e", "PGPASSWORD", "postgres", "psql", "-h", "127.0.0.1", "-U", "postgres",
    "-d", database, "-v", "ON_ERROR_STOP=1", "-tAc", `SELECT count(*) FROM audit_events WHERE ${where}`],
  { PGPASSWORD: line!.slice("EDR_POSTGRES_PASSWORD=".length).replace(/^['"]|['"]$/g, "") });
}

async function login(page: Page, username: string, password: string) {
  await page.goto("/login");
  await page.getByLabel("Tên đăng nhập").fill(username);
  await page.getByLabel("Mật khẩu", { exact: true }).fill(password);
  await page.getByRole("button", { name: "Đăng nhập", exact: true }).click();
  await expect(page).toHaveURL("/alerts"); // Đăng nhập xong Console mở trang Cảnh báo.
}

// Header cho lệnh ghi gọi thẳng API bằng cookie của context.
async function writeHeaders(context: BrowserContext, origin: string) {
  const session = await (await context.request.get("/api/v1/auth/session")).json();
  return { Origin: origin, "X-CSRF-Token": session.csrf_token as string };
}

// newUser để Administrator tạo tài khoản rồi đổi mật khẩu tạm như người dùng thật. Trả context còn trống của
// người đó, user_id và mật khẩu dùng được.
async function newUser(admin: BrowserContext, browser: Browser, baseURL: string, username: string, role: string) {
  const origin = new URL(baseURL).origin;
  const temporary = `tam-${randomUUID()}`, password = `moi-${randomUUID()}`;
  const created = await admin.request.post("/api/v1/users", { headers: await writeHeaders(admin, origin),
    data: { username, role, temporary_password: temporary } });
  expect(created.status()).toBe(201);
  const userID = (await created.json()).user_id as string;
  const context = await browser.newContext({ baseURL, ignoreHTTPSErrors: true });
  const first = await context.request.post("/api/v1/auth/login", { headers: { Origin: origin }, data: { username, password: temporary } });
  expect(first.status()).toBe(200);
  const changed = await context.request.post("/api/v1/auth/password/change", { headers: {
    Origin: origin, "X-CSRF-Token": (await first.json()).csrf_token,
  }, data: { current_password: temporary, new_password: password } });
  expect(changed.status()).toBe(204);
  return { context, userID, password };
}

// Cả đường của một cảnh báo hệ thống: Identity & Access ghi outbox, phát lên topic alert, Alert Management
// ghi thành cảnh báo, trang đọc qua API Gateway.
test("Phase 3 · Đăng nhập sai năm lần: trang Cảnh báo có “Tài khoản quản trị bị khoá tạm”", async ({ page, context, browser, baseURL }) => {
  test.skip(!process.env.EDR_PHASE1_COMPOSE_PROJECT, "Cần lab Compose của make lab-console.");
  test.setTimeout(120_000);
  const origin = new URL(baseURL!).origin;
  await page.goto("/login");
  await page.getByLabel("Tên đăng nhập").fill(process.env.EDR_CONSOLE_TEST_USERNAME!);
  await page.getByLabel("Mật khẩu", { exact: true }).fill(process.env.EDR_CONSOLE_TEST_PASSWORD!);
  await page.getByRole("button", { name: "Đăng nhập", exact: true }).click();
  await expect(page).toHaveURL("/alerts");
  const session = await (await context.request.get("/api/v1/auth/session")).json();
  const headers = { Origin: origin, "X-CSRF-Token": session.csrf_token as string };
  try {
    const created = await context.request.post("/api/v1/users", { headers, data: {
      username: "p3-khoa-tam", role: "read_only", temporary_password: `tam-${randomUUID()}`,
    } });
    expect(created.status()).toBe(201);
    // Người đoán mật khẩu không có phiên nào, nên dùng context riêng.
    const stranger = await browser.newContext({ baseURL, ignoreHTTPSErrors: true });
    try {
      for (let attempt = 1; attempt <= 5; attempt++) {
        const denied = await stranger.request.post("/api/v1/auth/login", {
          headers: { Origin: origin }, data: { username: "p3-khoa-tam", password: "sai-mat-khau" },
        });
        expect(denied.status(), `lần sai thứ ${attempt}`).toBe(401);
      }
    } finally {
      await stranger.close();
    }

    // Dòng của đúng tài khoản này: cột Thực thể hiện tên đăng nhập.
    const row = page.getByRole("region", { name: "Danh sách cảnh báo" }).getByRole("row").filter({ hasText: "p3-khoa-tam" });
    // Outbox và topic là bất đồng bộ nên bấm Làm mới tới khi cảnh báo tới.
    await expect(async () => {
      await page.getByRole("button", { name: "Làm mới" }).click();
      await expect(row).toHaveCount(1, { timeout: 2_000 });
    }).toPass({ timeout: 45_000 });
    await expect(row).toContainText("Tài khoản quản trị bị khoá tạm");
    await expect(row).toContainText("Trung bình");
    await expect(row).toContainText("Mới");

    await row.getByRole("link").press("Enter");
    await expect(page.getByRole("heading", { name: "Chi tiết cảnh báo" })).toBeVisible();
    await expect(page.getByRole("heading", { name: "Tài khoản quản trị bị khoá tạm" })).toBeVisible();
    await expect(page.getByText("Cảnh báo không gắn với Máy nào.")).toBeVisible();
  } finally {
    // IAM giữ tối đa 3 phiên mỗi tài khoản.
    expect((await context.request.post("/api/v1/auth/logout", { headers })).status()).toBe(204);
  }
});

// Nghiệm thu Đợt 1. Agent giả lập KT-05 chạy certutil -urlcache ba lần; cảnh báo đi hết đường thật (Gateway,
// Event normalize, Event sink, Detection engine, topic alert, Alert Management) rồi SOC Analyst nhận xử lý
// trên trang. Phát lại vẫn số lần 3 do make lab-smoke kiểm (luật certutil, ca 2).
test("Phase 3 · certutil ba lần thành một cảnh báo số lần 3, SOC Analyst đổi được trạng thái", async ({ page, context, browser, baseURL }) => {
  test.skip(!env.EDR_PHASE1_COMPOSE_PROJECT, "Cần lab Compose của make lab-console.");
  test.setTimeout(240_000);
  const origin = new URL(baseURL!).origin;

  await compose(["exec", "-T", "agent-management", "/app/edr-agent-management", "group", "create", "--name", "p3-certutil"]);
  const token = await compose(["exec", "-T", "agent-management", "/app/edr-agent-management",
    "token", "create", "--group", "p3-certutil", "--max-uses", "1"]);
  // Tệp trạng thái riêng để lệnh này là một bản cài mới, không dùng lại Agent của ca Phase 2.
  const sim = (command: string, ...names: string[]) => compose(["run", "--rm", "-T", "--no-deps",
    "-e", "EDR_AGENT_SIM_STATE_FILE=/var/lib/edr-agent-sim/p3-certutil.db", ...names.flatMap((name) => ["-e", name]),
    "agent-sim", command], { EDR_AGENT_SIM_ENROLL_TOKEN: token });
  await sim("enroll", "EDR_AGENT_SIM_ENROLL_TOKEN");
  expect(await sim("certutil")).toContain("batches=1 acked=6");

  await login(page, env.EDR_CONSOLE_TEST_USERNAME!, env.EDR_CONSOLE_TEST_PASSWORD!);
  const soc = await newUser(context, browser, baseURL!, "p3-soc", "soc_analyst");
  const reader = await newUser(context, browser, baseURL!, "p3-chi-xem", "read_only");
  try {
    const socPage = await soc.context.newPage();
    await login(socPage, "p3-soc", soc.password);
    const open = async (target: Page) => {
      await target.getByRole("link", { name: "Cảnh báo", exact: true }).click();
      const row = target.getByRole("region", { name: "Danh sách cảnh báo" }).getByRole("row")
        .filter({ hasText: "Tải tệp bằng certutil -urlcache" });
      await expect(async () => {
        await target.getByRole("button", { name: "Làm mới" }).click();
        await expect(row).toHaveCount(1, { timeout: 2_000 });
      }).toPass({ timeout: 90_000 });
      return row;
    };
    const row = await open(socPage);
    await expect(row).toContainText("3 lần");
    await expect(row).toContainText("KT-05");
    await expect(row).toContainText("Mới");

    // Administrator chọn cùng cảnh báo trước khi SOC Analyst đổi: phiên đổi sau phải được báo.
    const late = await open(page);
    await late.getByRole("checkbox").check();

    await row.getByRole("checkbox").check();
    const socForm = socPage.getByRole("form", { name: "Đổi trạng thái" });
    await socForm.getByRole("button", { name: "Đổi trạng thái" }).click();
    await expect(socPage.getByText("Đã chuyển 1 cảnh báo sang Đang xử lý.")).toBeVisible();
    await expect(row).toContainText("Đang xử lý");

    await page.getByRole("form", { name: "Đổi trạng thái" }).getByRole("button", { name: "Đổi trạng thái" }).click();
    await expect(page.getByRole("alert")).toContainText("Không cảnh báo nào được đổi.");
    await expect(page.getByRole("alert")).toContainText("p3-soc vừa chuyển sang Đang xử lý");
    await expect(late).toContainText("Vừa bị đổi");

    await row.getByRole("link").click();
    await expect(socPage.getByRole("region", { name: "Lịch sử trạng thái" })).toContainText("p3-soc");
    const alertID = new URL(socPage.url()).pathname.split("/").at(-1)!;

    // Administrator đi từ cảnh báo tới lịch sử của nó và thấy lượt đổi (06.23 mục 8.7). SOC Analyst không thấy
    // liên kết. Bản ghi của Alert Management đi qua topic audit nên tới kho gom chậm vài giây.
    await expect(socPage.getByRole("link", { name: "Lịch sử kiểm toán" })).toHaveCount(0);
    await page.goto(`/alerts/${alertID}`);
    await page.getByRole("link", { name: "Lịch sử kiểm toán" }).click();
    await expect(page).toHaveURL(new RegExp(`/audit\\?object_type=alert&object_id=${alertID}&from=`));
    await expect(async () => {
      await page.getByRole("button", { name: "Làm mới" }).click();
      await expect(page.getByRole("region", { name: "Bản ghi kiểm toán" }).getByRole("row")
        .filter({ hasText: "alert.set_status" }).filter({ hasText: "p3-soc" })).toHaveCount(1, { timeout: 2_000 });
    }).toPass({ timeout: 60_000 });

    // Từ cảnh báo mở được luật đã sinh ra nó, với đúng truy vấn đang chạy.
    await socPage.getByRole("link", { name: "Mở luật này" }).click();
    await expect(socPage.getByRole("heading", { name: "Chi tiết luật" })).toBeVisible();
    const record = socPage.getByRole("region", { name: "Tải tệp bằng certutil -urlcache" });
    await expect(record).toContainText('process.cmd_line="*certutil*"');
    await expect(record).toContainText("Bật cảnh báo");

    // Read-only gọi thẳng API: bị từ chối và Identity & Access ghi một dòng kiểm toán.
    await reader.context.request.post("/api/v1/auth/login", { headers: { Origin: origin },
      data: { username: "p3-chi-xem", password: reader.password } });
    const denied = await reader.context.request.post("/api/v1/alerts/status", { headers: await writeHeaders(reader.context, origin),
      data: { alerts: [{ alert_id: alertID, status_seq: 2 }], status: "resolved", reason: "" } });
    expect(denied.status()).toBe(403);
    expect(await auditRows(`event_type = 'access_denied' AND action = 'alerts.write' AND actor_id = '${reader.userID}' AND outcome = 'failure'`)).toBe("1");

    // Cùng phiên đó vẫn xem được trang Luật: Read-only xem mà không sửa.
    const readerPage = await reader.context.newPage();
    await readerPage.goto("/rules");
    const ruleRow = readerPage.getByRole("row", { name: /Tải tệp bằng certutil -urlcache/ });
    await expect(ruleRow).toContainText("Bật cảnh báo");
    await expect(ruleRow).not.toContainText("Đang lỗi");
  } finally {
    await soc.context.close();
    await reader.context.close();
    // IAM giữ tối đa 3 phiên mỗi tài khoản.
    expect((await context.request.post("/api/v1/auth/logout", { headers: await writeHeaders(context, origin) })).status()).toBe(204);
  }
});

// Soạn luật đi đúng đường Console → API Gateway → Detection engine. Luật ở Nháp nên không chạy, không đụng cảnh
// báo của ca khác.
test("Phase 3 · Nhân bản luật certutil, câu sai được gạch chân, sửa thành phiên bản 2 và không ghi đè nhau", async ({ page, context, browser, baseURL }) => {
  test.skip(!env.EDR_PHASE1_COMPOSE_PROJECT, "Cần lab Compose của make lab-console.");
  test.setTimeout(120_000);
  const origin = new URL(baseURL!).origin;
  await login(page, env.EDR_CONSOLE_TEST_USERNAME!, env.EDR_CONSOLE_TEST_PASSWORD!);
  const reader = await newUser(context, browser, baseURL!, "p3-doc-luat", "read_only");
  try {
    await page.getByRole("link", { name: "Luật", exact: true }).click();
    await page.getByRole("link", { name: "Tải tệp bằng certutil -urlcache", exact: true }).click();
    await page.getByRole("link", { name: "Nhân bản" }).click();
    const query = page.getByRole("textbox", { name: "Truy vấn" });
    await expect(query).toHaveValue(/urlcache/);
    // Chữ có dấu đứng trước chỗ sai: vị trí server trả tính bằng byte, trang phải gạch đúng chữ.
    await query.fill('class_uid=1007 process.cmd_line="*tải về*" đâu=1');
    await expect(page.locator("mark")).toHaveText("đâu", { timeout: 15_000 });
    await query.fill('class_uid=1007 process.cmd_line="*tải về*"');
    await expect(page.locator("mark")).toHaveCount(0);
    await page.getByRole("button", { name: "Lưu luật" }).click();

    await expect(page.getByRole("heading", { name: "Chi tiết luật" })).toBeVisible();
    await expect(page.getByRole("region", { name: "Tải tệp bằng certutil -urlcache (bản sao)" })).toContainText("Nháp");
    const ruleID = new URL(page.url()).pathname.split("/").at(-1)!;

    await page.getByRole("link", { name: "Sửa luật" }).click();
    await expect(query).toHaveValue(/tải về/);
    await query.fill('class_uid=1007 process.cmd_line="*urlcache*"');
    await page.getByRole("button", { name: "Lưu phiên bản mới" }).click();
    const versions = page.getByRole("group", { name: "Các phiên bản" }).getByRole("row");
    await expect(versions).toHaveCount(3); // Một hàng tiêu đề và hai phiên bản.
    await expect(versions.nth(1)).toContainText("*urlcache*");
    await expect(versions.nth(2)).toContainText("*tải về*");

    // Người còn giữ bản trước lần sửa (change_seq 1) bị báo xung đột, không ghi đè.
    const current = await (await context.request.get(`/api/v1/rules/${ruleID}`)).json();
    const fields = ["name", "description", "query", "every_seconds", "window_seconds", "alert_per_event", "entity_fields",
      "group_seconds", "cooldown_seconds", "severity_id", "risk_score", "attack"];
    const stale = await context.request.post(`/api/v1/rules/${ruleID}/versions`, {
      headers: await writeHeaders(context, origin),
      data: { ...Object.fromEntries(fields.map((field) => [field, current[field]])), change_seq: 1 },
    });
    expect(stale.status()).toBe(409);
    for (const where of ["action = 'rule.create' AND outcome = 'success'", "action = 'rule.update' AND outcome = 'success'",
      "action = 'rule.update' AND reason_code = 'rule_changed'"]) {
      expect(await auditRows(`${where} AND object_id = '${ruleID}'`, "edr_detection_engine"), where).toBe("1");
    }

    // Read-only gọi thẳng API tạo luật: bị từ chối và Identity & Access ghi một dòng kiểm toán.
    await reader.context.request.post("/api/v1/auth/login", { headers: { Origin: origin },
      data: { username: "p3-doc-luat", password: reader.password } });
    const denied = await reader.context.request.post("/api/v1/rules", { headers: await writeHeaders(reader.context, origin), data: {} });
    expect(denied.status()).toBe(403);
    expect(await auditRows(`event_type = 'access_denied' AND action = 'rules.write' AND actor_id = '${reader.userID}' AND outcome = 'failure'`)).toBe("1");
  } finally {
    await reader.context.close();
    // IAM giữ tối đa 3 phiên mỗi tài khoản.
    expect((await context.request.post("/api/v1/auth/logout", { headers: await writeHeaders(context, origin) })).status()).toBe(204);
  }
});

// Đổi chế độ đi đúng đường Console → API Gateway → Detection engine (ticket 10). Truy vấn khớp một tiến trình
// không Máy nào trong lab chạy, nên luật đang bật cũng không sinh cảnh báo cho ca khác.
test("Phase 3 · Luật mới chạy thử, tạm dừng, chạy lại; bật luật chưa chạy thử phải xác nhận", async ({ page, context, baseURL }) => {
  test.skip(!env.EDR_PHASE1_COMPOSE_PROJECT, "Cần lab Compose của make lab-console.");
  test.setTimeout(120_000);
  const origin = new URL(baseURL!).origin;
  await login(page, env.EDR_CONSOLE_TEST_USERNAME!, env.EDR_CONSOLE_TEST_PASSWORD!);
  try {
    const headers = await writeHeaders(context, origin);
    const create = async (name: string) => {
      const created = await context.request.post("/api/v1/rules", { headers, data: {
        name, description: "", query: 'class_uid=1007 process.name="khong-may-nao-chay.exe"', every_seconds: 60,
        window_seconds: 0, alert_per_event: false, entity_fields: [], group_seconds: 86_400, cooldown_seconds: 300,
        severity_id: 2, risk_score: 10, attack: [],
      } });
      expect(created.status()).toBe(201);
      return (await created.json()).rule_id as string;
    };
    const mode = page.locator("dt", { hasText: /^Chế độ$/ }).locator("+ dd");
    const actions = page.getByRole("group", { name: "Đổi chế độ" });
    const press = async (button: string, expected: string) => {
      await actions.getByRole("button", { name: button, exact: true }).click();
      await expect(mode).toHaveText(expected, { timeout: 15_000 });
    };

    const trialled = await create("p3 chạy thử");
    await page.goto(`/rules/${trialled}`);
    await press("Chạy thử", "Chạy thử");
    // Chạy lại để lại khoảng trống chờ quyết, và console hỏi ngay có quét bù không (ticket 12). Khoảng trống chỉ có
    // khi mốc an toàn của kho đã qua mốc lúc tạm dừng, mà một INSERT đang chạy giữ mốc an toàn lại. Vì vậy dừng rồi
    // chạy lại tới khi có đoạn, thay vì tin rằng một lần là đủ trên mọi máy.
    const offer = page.getByRole("dialog", { name: "Quét bù đoạn vừa tạm dừng?" });
    await expect(async () => {
      await press("Tạm dừng", "Tạm dừng");
      await page.waitForTimeout(2_000); // Mốc cắt tới giây chẵn: cho đoạn tạm dừng dài hơn một giây.
      await press("Chạy lại (Chạy thử)", "Chạy thử");
      await expect(offer).toBeVisible({ timeout: 5_000 });
    }).toPass({ timeout: 60_000 });
    await offer.getByRole("button", { name: "Để sau" }).click();
    await expect(page.getByRole("region", { name: "Khoảng trống phát hiện" }).getByRole("row", { name: /Tạm dừng/ }).first())
      .toContainText("Chờ quyết");
    await press("Bật cảnh báo", "Bật cảnh báo"); // Đã chạy thử nên không hỏi gì.
    await press("Tạm dừng", "Tạm dừng"); // Không để luật của ca này chạy tiếp.

    const untrialled = await create("p3 bật thẳng");
    await page.goto(`/rules/${untrialled}`);
    await actions.getByRole("button", { name: "Bật cảnh báo" }).click();
    const dialog = page.getByRole("dialog", { name: "Bật luật chưa chạy thử?" });
    await expect(dialog).toBeVisible({ timeout: 15_000 });
    await expect(mode).toHaveText("Nháp");
    await dialog.getByRole("button", { name: "Vẫn bật" }).click();
    await expect(mode).toHaveText("Bật cảnh báo", { timeout: 15_000 });
    await press("Tạm dừng", "Tạm dừng");

    const audit = (where: string) => auditRows(where, "edr_detection_engine");
    expect(await audit(`action = 'rule.enable' AND outcome = 'failure' AND reason_code = 'not_trialled' AND object_id = '${untrialled}'`)).toBe("1");
    expect(await audit(`action = 'rule.enable' AND outcome = 'success' AND details->>'confirmed_untrialled' = 'true' AND object_id = '${untrialled}'`)).toBe("1");
    expect(await audit(`action = 'rule.enable' AND outcome = 'success' AND details->>'confirmed_untrialled' IS NULL AND object_id = '${trialled}'`)).toBe("1");
  } finally {
    // IAM giữ tối đa 3 phiên mỗi tài khoản.
    expect((await context.request.post("/api/v1/auth/logout", { headers: await writeHeaders(context, origin) })).status()).toBe(204);
  }
});

// Thử luật trên dữ liệu cũ đi đúng đường Console → API Gateway → Detection engine → kho (ticket 11). Kho đã có
// sự kiện certutil của ca nghiệm thu ở trên; luật ở Nháp nên mọi kết quả chỉ có thể tới từ lượt thử.
test("Phase 3 · Thử luật nháp trên một ngày dữ liệu cũ, rồi bật không phải xác nhận", async ({ page, context, baseURL }) => {
  test.skip(!env.EDR_PHASE1_COMPOSE_PROJECT, "Cần lab Compose của make lab-console.");
  test.setTimeout(180_000);
  const origin = new URL(baseURL!).origin;
  await login(page, env.EDR_CONSOLE_TEST_USERNAME!, env.EDR_CONSOLE_TEST_PASSWORD!);
  try {
    const created = await context.request.post("/api/v1/rules", { headers: await writeHeaders(context, origin), data: {
      name: "p3 thử dữ liệu cũ", description: "", query: 'class_uid=1007 process.cmd_line="*urlcache*"',
      every_seconds: 60, window_seconds: 0, alert_per_event: false, entity_fields: [], group_seconds: 86_400,
      cooldown_seconds: 300, severity_id: 2, risk_score: 10, attack: [],
    } });
    expect(created.status()).toBe(201);
    const ruleID = (await created.json()).rule_id as string;

    await page.goto(`/rules/${ruleID}`);
    const preview = page.getByRole("region", { name: "Thử trên dữ liệu cũ" });
    await preview.getByRole("button", { name: "Bắt đầu thử" }).click();
    // Lượt một ngày gồm khoảng chục lát; hạn rộng để máy CI chậm vẫn kịp.
    await expect(preview.getByText("Đã xong", { exact: true })).toBeVisible({ timeout: 120_000 });
    await expect(preview.locator("dt", { hasText: /^Cảnh báo dự kiến$/ }).locator("+ dd")).toHaveText(/^[1-9]/);
    await expect(preview.getByRole("link", { name: "Mở sự kiện" }).first()).toBeVisible();

    const mode = page.locator("dt", { hasText: /^Chế độ$/ }).locator("+ dd");
    const actions = page.getByRole("group", { name: "Đổi chế độ" });
    await actions.getByRole("button", { name: "Bật cảnh báo" }).click();
    await expect(mode).toHaveText("Bật cảnh báo", { timeout: 15_000 }); // Đã thử nên không hỏi gì.
    await actions.getByRole("button", { name: "Tạm dừng" }).click(); // Không để luật của ca này chạy tiếp.
    await expect(mode).toHaveText("Tạm dừng", { timeout: 15_000 });

    for (const where of ["action = 'rule.preview' AND outcome = 'success'",
      "action = 'rule.enable' AND outcome = 'success' AND details->>'confirmed_untrialled' IS NULL"]) {
      expect(await auditRows(`${where} AND object_id = '${ruleID}'`, "edr_detection_engine"), where).toBe("1");
    }
  } finally {
    // IAM giữ tối đa 3 phiên mỗi tài khoản.
    expect((await context.request.post("/api/v1/auth/logout", { headers: await writeHeaders(context, origin) })).status()).toBe(204);
  }
});

// Nghiệm thu Đợt 4 (06.23 mục 8.10). SOC Analyst thử những việc không có quyền; Administrator lọc ra đúng các
// lượt đó kèm lý do, rồi xuất ra CSV. Người không phải Administrator không vào được trang và bị API từ chối.
test("Phase 3 · Trang Kiểm toán lọc được thao tác bị từ chối và xuất CSV; SOC Analyst không vào được", async ({ page, context, browser, baseURL }) => {
  test.skip(!env.EDR_PHASE1_COMPOSE_PROJECT, "Cần lab Compose của make lab-console.");
  test.setTimeout(180_000);
  const origin = new URL(baseURL!).origin;
  await login(page, env.EDR_CONSOLE_TEST_USERNAME!, env.EDR_CONSOLE_TEST_PASSWORD!);
  const soc = await newUser(context, browser, baseURL!, "p3-kiem-toan", "soc_analyst");
  try {
    const signedIn = await soc.context.request.post("/api/v1/auth/login", { headers: { Origin: origin },
      data: { username: "p3-kiem-toan", password: soc.password } });
    expect(signedIn.status()).toBe(200);
    // Ba việc chỉ Administrator được làm: tạo tài khoản, xem và xuất kiểm toán.
    const headers = await writeHeaders(soc.context, origin);
    const create = await soc.context.request.post("/api/v1/users", { headers,
      data: { username: "p3-khong-duoc", role: "read_only", temporary_password: `tam-${randomUUID()}` } });
    expect(create.status()).toBe(403);
    expect((await soc.context.request.get("/api/v1/audit")).status()).toBe(403);
    expect((await soc.context.request.post("/api/v1/audit/export", { headers, data: {} })).status()).toBe(403);
    const socPage = await soc.context.newPage();
    await socPage.goto("/audit");
    await expect(socPage.getByRole("alert")).toContainText("Bạn không có quyền truy cập trang này.");
    await expect(socPage.getByRole("link", { name: "Kiểm toán", exact: true })).toHaveCount(0);

    await page.getByRole("link", { name: "Kiểm toán", exact: true }).click();
    // Bốn service gửi mốc mỗi 10 giây, nên trang nói được dữ liệu đầy đủ tới lúc nào và không nơi nào trễ.
    await expect(async () => {
      await page.getByRole("button", { name: "Làm mới" }).click();
      await expect(page.getByText(/Đầy đủ tới: \d/)).toBeVisible({ timeout: 2_000 });
      await expect(page.getByText(/Đang trễ:|Chưa nhận mốc:/)).toHaveCount(0, { timeout: 1_000 });
    }).toPass({ timeout: 90_000 });

    const form = page.getByRole("form", { name: "Bộ lọc kiểm toán" });
    await form.getByLabel("Người thực hiện").fill("p3-kiem-toan");
    await form.getByLabel("Kết quả").selectOption("failure");
    await form.getByRole("button", { name: "Áp dụng" }).click();
    const records = page.getByRole("region", { name: "Bản ghi kiểm toán" }).getByRole("row");
    for (const action of ["users.create", "audit.read", "audit.export"]) {
      const row = records.filter({ hasText: action });
      await expect(row).toHaveCount(1);
      await expect(row).toContainText("forbidden");
      await expect(row).toContainText("p3-kiem-toan");
    }

    // Tệp chứa đúng những dòng khớp bộ lọc đang xem.
    const downloading = page.waitForEvent("download");
    await page.getByRole("button", { name: "Xuất CSV" }).click();
    const file = await downloading;
    expect(file.suggestedFilename()).toMatch(/^edr-audit-\d{8}-\d{6}\.csv$/);
    const lines = readFileSync(await file.path(), "utf8").replace(/^\uFEFF/, "").trimEnd().split("\r\n");
    expect(lines[0].split(",")).toContain("reason_code");
    expect(lines).toHaveLength(4); // Tiêu đề và ba lượt bị từ chối.
    expect(lines.slice(1).every((line) => line.includes("p3-kiem-toan") && line.includes("forbidden"))).toBe(true);

    // Lượt xuất cũng được ghi. Sửa thẳng các ô thay vì bấm "Đặt lại": form chép lại địa chỉ sau cú bấm, nên chữ
    // gõ ngay lúc đó bị xoá trên máy chậm.
    await form.getByLabel("Người thực hiện").fill("");
    await form.getByLabel("Hành động").fill("audit.export");
    await form.getByLabel("Kết quả").selectOption("success");
    await form.getByRole("button", { name: "Áp dụng" }).click();
    await expect(records.filter({ hasText: env.EDR_CONSOLE_TEST_USERNAME! }).first()).toContainText("audit.export");
  } finally {
    await soc.context.close();
    // IAM giữ tối đa 3 phiên mỗi tài khoản.
    expect((await context.request.post("/api/v1/auth/logout", { headers: await writeHeaders(context, origin) })).status()).toBe(204);
  }
});

// Sự kiện certutil của agent giả lập có giờ cố định (agentsim kt05Epoch), nên trang Sự kiện phải được đưa đúng
// khoảng giờ đó. Dữ liệu là của ca nghiệm thu Đợt 1 ở trên.
const certutilQuery = 'process.cmd_line="*urlcache*"';
const certutilRange = "from=2026-12-01T07%3A00%3A00.000Z&to=2026-12-01T09%3A00%3A00.000Z";
const certutilEvents = (query = certutilQuery) => `/events?q=${encodeURIComponent(query)}&${certutilRange}`;

// scopedToGroup giới hạn tài khoản vào một nhóm Máy bằng bảng fixture của IAM, như ở phase2.spec.ts: chưa có
// trang nào đặt phạm vi (06.23 việc mở 10).
async function scopedToGroup(userID: string, groupID: string) {
  const line = readFileSync(env.EDR_PHASE1_COMPOSE_ENV!, "utf8").split("\n").find((entry) => entry.startsWith("EDR_POSTGRES_PASSWORD="));
  await compose(["exec", "-T", "-e", "PGPASSWORD", "postgres", "psql", "-h", "127.0.0.1", "-U", "postgres",
    "-d", "edr_identity_access", "-v", "ON_ERROR_STOP=1", "-tAc",
    `INSERT INTO iam_user_group_scope (user_id, group_id) VALUES ('${userID}', '${groupID}')`],
  { PGPASSWORD: line!.slice("EDR_POSTGRES_PASSWORD=".length).replace(/^['"]|['"]$/g, "") });
}

// Nghiệm thu Đợt 5 (LLD 9.9 mục 13). SOC Analyst tìm, đếm, xem cây tiến trình, xuất tệp rồi lưu câu cho cả đội;
// Read-only chạy lại câu đó mà không lưu hay xuất được; người bị giới hạn nhóm Máy không thấy gì.
test("Phase 3 · Tra cứu nâng cao certutil: tìm, đếm, cây tiến trình, tệp xuất, truy vấn đã lưu và phạm vi", async ({ page, context, browser, baseURL }) => {
  test.skip(!env.EDR_PHASE1_COMPOSE_PROJECT, "Cần lab Compose của make lab-console.");
  test.setTimeout(240_000);
  const origin = new URL(baseURL!).origin;
  await login(page, env.EDR_CONSOLE_TEST_USERNAME!, env.EDR_CONSOLE_TEST_PASSWORD!);
  const soc = await newUser(context, browser, baseURL!, "p3-tra-cuu", "soc_analyst");
  const reader = await newUser(context, browser, baseURL!, "p3-tra-cuu-xem", "read_only");
  const limited = await newUser(context, browser, baseURL!, "p3-gioi-han", "soc_analyst");
  try {
    const socPage = await soc.context.newPage();
    await login(socPage, "p3-tra-cuu", soc.password);
    const results = (target: Page) => target.getByRole("region", { name: "Danh sách sự kiện" }).locator("tbody tr");

    // Đếm trước: bảng đếm và danh sách phải nói cùng một con số.
    await socPage.goto(certutilEvents(`${certutilQuery} | stats count by process.name`));
    await expect(socPage.getByText("3 sự kiện khớp, 1 nhóm.")).toBeVisible();
    await expect(socPage.getByRole("region", { name: "Bảng đếm" }).getByRole("row").filter({ hasText: "certutil.exe" })).toContainText("3");

    await socPage.goto(certutilEvents());
    await expect(results(socPage)).toHaveCount(3);
    const eventURL = await results(socPage).first().getByRole("link").getAttribute("href");

    // Cây: Agent giả lập gửi giờ tạo của cha nên mọi liên kết là chắc chắn; cha của explorer không được gửi.
    await results(socPage).first().getByRole("link").click();
    await socPage.getByRole("link", { name: "Cây tiến trình" }).click();
    const nodes = socPage.getByRole("tree", { name: "Cây tiến trình" }).getByRole("treeitem");
    await expect(nodes).toHaveCount(5);
    for (const [index, name] of [
      /^Không có sự kiện khởi chạy của PID 2800$/, /^explorer\.exe · PID 3120$/, /^WINWORD\.EXE · PID 3688$/,
      /^cmd\.exe · PID 4000$/, /^certutil\.exe · PID 41\d\d, đang xem$/,
    ].entries()) {
      await expect(nodes.nth(index)).toHaveAccessibleName(name);
    }

    // Xuất: tệp tải về có đúng ba sự kiện đang xem.
    await socPage.goto(certutilEvents());
    await expect(results(socPage)).toHaveCount(3);
    await socPage.getByRole("button", { name: "Xuất", exact: true }).click();
    const dialog = socPage.getByRole("dialog", { name: "Xuất kết quả ra tệp" });
    await dialog.getByRole("radio", { name: /JSON Lines/ }).check();
    await dialog.getByRole("button", { name: "Tạo tệp" }).click();
    const job = socPage.getByRole("group", { name: "Danh sách tệp xuất" }).getByRole("row").nth(1);
    await expect(job).toContainText("Xong", { timeout: 60_000 }); // Trang tự hỏi lại khi việc đang chạy.
    const downloading = socPage.waitForEvent("download");
    await job.getByRole("link", { name: /^Tải tệp/ }).click();
    const lines = readFileSync(await (await downloading).path(), "utf8").trimEnd().split("\n");
    expect(lines).toHaveLength(3);
    for (const line of lines) expect(JSON.parse(line).process.name).toBe("certutil.exe");

    // Lưu câu và chia sẻ cho cả đội.
    await socPage.goto(certutilEvents());
    await socPage.getByRole("button", { name: "Lưu", exact: true }).click();
    const saving = socPage.getByRole("dialog", { name: "Lưu truy vấn" });
    await saving.getByLabel("Tên").fill("p3 tải tệp bằng certutil");
    await saving.getByLabel("Chia sẻ cho cả đội").check();
    await saving.getByRole("button", { name: "Lưu" }).click();
    await expect(socPage.getByText("Đã lưu truy vấn “p3 tải tệp bằng certutil”.")).toBeVisible();

    // Read-only chạy câu được chia sẻ và xem cây, nhưng không lưu, không xuất.
    await reader.context.request.post("/api/v1/auth/login", { headers: { Origin: origin },
      data: { username: "p3-tra-cuu-xem", password: reader.password } });
    const readerPage = await reader.context.newPage();
    await readerPage.goto(certutilEvents());
    await expect(results(readerPage)).toHaveCount(3);
    for (const name of ["Lưu", "Xuất"]) await expect(readerPage.getByRole("button", { name, exact: true })).toHaveCount(0);
    await expect(readerPage.getByRole("link", { name: "Tệp xuất" })).toHaveCount(0);
    await readerPage.getByText("Truy vấn đã lưu", { exact: true }).click();
    await readerPage.getByRole("region", { name: "Của đội" }).getByRole("button", { name: "p3 tải tệp bằng certutil" }).click();
    await expect(readerPage.getByLabel("Truy vấn", { exact: true })).toHaveValue(certutilQuery);
    await readerPage.goto(eventURL!);
    await readerPage.getByRole("link", { name: "Cây tiến trình" }).click();
    await expect(readerPage.getByRole("treeitem")).toHaveCount(5);
    const refused = await reader.context.request.post("/api/v1/events/exports", {
      headers: await writeHeaders(reader.context, origin), data: { query: certutilQuery, format: "csv" } });
    expect(refused.status()).toBe(403);
    expect(await auditRows(`event_type = 'access_denied' AND action = 'events.export' AND actor_id = '${reader.userID}' AND outcome = 'failure'`)).toBe("1");

    // Người bị giới hạn vào một nhóm Máy không có certutil: không thấy gì, biết ID cũng không mở được.
    const group = await context.request.post("/api/v1/agent-groups", {
      headers: await writeHeaders(context, origin), data: { name: "p3-ngoai-pham-vi" } });
    expect(group.status()).toBe(201);
    await scopedToGroup(limited.userID, (await group.json()).group_id);
    await limited.context.request.post("/api/v1/auth/login", { headers: { Origin: origin },
      data: { username: "p3-gioi-han", password: limited.password } });
    const limitedPage = await limited.context.newPage();
    await limitedPage.goto(certutilEvents());
    await expect(limitedPage.getByText("Không có sự kiện phù hợp.")).toBeVisible();
    await limitedPage.goto(eventURL!);
    await expect(limitedPage.getByRole("alert")).toContainText("Không tìm thấy sự kiện.");
    const target = new URL(eventURL!, baseURL);
    const hidden = await limited.context.request.get(
      `/api/v1${target.pathname}/process-tree?event_time=${encodeURIComponent(target.searchParams.get("time")!)}`);
    expect(hidden.status()).toBe(404);

    for (const action of ["events.search", "events.process_tree", "events.export", "events.export_download", "saved_query.create"]) {
      expect(Number(await auditRows(`action = '${action}' AND actor_id = '${soc.userID}' AND outcome = 'success'`, "edr_event_search")), action)
        .toBeGreaterThan(0);
    }
  } finally {
    await soc.context.close();
    await reader.context.close();
    await limited.context.close();
    // IAM giữ tối đa 3 phiên mỗi tài khoản.
    expect((await context.request.post("/api/v1/auth/logout", { headers: await writeHeaders(context, origin) })).status()).toBe(204);
  }
});

// tabTo bấm Tab tới khi target nhận tiêu điểm, để bài thử chỉ dùng bàn phím mà không đếm cứng số lần Tab. Bấm 80
// lần vẫn không tới thì phần tử đó không dùng được bằng bàn phím.
async function tabTo(page: Page, target: Locator) {
  await expect(target).toBeEnabled(); // Nút đang khoá thì Tab nhảy qua.
  for (let presses = 0; presses < 80; presses++) {
    await page.keyboard.press("Tab");
    if (await target.evaluate((node) => node === document.activeElement)) return;
  }
  throw new Error(`Không Tab tới được ${target}`);
}

// Nghiệm thu Đợt 6 (LLD 06.17 mục 11, 13). Agent giả lập chạy một tệp; SOC Analyst nhập mã băm của tệp chỉ bằng
// bàn phím, đối chiếu lùi ra cảnh báo, đi từ cảnh báo tới IoC, thu hồi mã đó và loại trừ một IP; Read-only xem mà
// không đổi được gì. Đối chiếu sự kiện mới do make lab-smoke kiểm.
test("Phase 3 · IoC: nhập tệp bằng bàn phím, cảnh báo cho lần chạy cũ, thu hồi, loại trừ và Read-only", async ({ page, context, browser, baseURL }) => {
  test.skip(!env.EDR_PHASE1_COMPOSE_PROJECT, "Cần lab Compose của make lab-console.");
  test.setTimeout(240_000);
  const origin = new URL(baseURL!).origin;

  // Một bản cài riêng chạy tệp trước khi có IoC nào. Seed theo giờ để mã băm là mới ở mọi lần chạy.
  await compose(["exec", "-T", "agent-management", "/app/edr-agent-management", "group", "create", "--name", "p3-ioc"]);
  const token = await compose(["exec", "-T", "agent-management", "/app/edr-agent-management",
    "token", "create", "--group", "p3-ioc", "--max-uses", "1"]);
  const sim = (command: string, variables: NodeJS.ProcessEnv) => compose(["run", "--rm", "-T", "--no-deps",
    "-e", "EDR_AGENT_SIM_STATE_FILE=/var/lib/edr-agent-sim/p3-ioc.db", ...Object.keys(variables).flatMap((name) => ["-e", name]),
    "agent-sim", command], variables);
  await sim("enroll", { EDR_AGENT_SIM_ENROLL_TOKEN: token });
  const ran = await sim("run-file", { EDR_AGENT_SIM_SEED: String(Date.now()) });
  const hash = /sha256=([0-9a-f]{64}) batches=1 acked=1 /.exec(ran)?.[1];
  expect(hash, ran).toBeTruthy();
  const address = "203.0.113.50"; // Dải tài liệu (RFC 5737): không Máy nào chạm tới.

  await login(page, env.EDR_CONSOLE_TEST_USERNAME!, env.EDR_CONSOLE_TEST_PASSWORD!);
  const soc = await newUser(context, browser, baseURL!, "p3-ioc", "soc_analyst");
  const reader = await newUser(context, browser, baseURL!, "p3-ioc-xem", "read_only");
  try {
    const socPage = await soc.context.newPage();
    // Nghe sự kiện chọn tệp ngay từ khi mở trang. Playwright chỉ bảo Chromium báo về hộp chọn tệp khi có người nghe,
    // và waitForEvent không đợi lệnh đó có hiệu lực: phím Enter bấm liền sau có thể tới trước, khi ấy sự kiện không
    // bao giờ tới và ca này đứng chờ đến hết giờ.
    socPage.on("filechooser", () => {});
    await login(socPage, "p3-ioc", soc.password);
    await socPage.goto("/ioc");

    // chooseFile đưa tiêu điểm tới ô tệp bằng Tab, mở hộp chọn bằng Enter rồi trả tệp cho hộp đó.
    const chooseFile = async (content: string) => {
      await tabTo(socPage, socPage.getByLabel("Tệp CSV"));
      // Hạn riêng để nếu hộp không mở thì lỗi chỉ đúng dòng này, thay vì hết 4 phút của cả ca.
      const choosing = socPage.waitForEvent("filechooser", { timeout: 10_000 });
      await socPage.keyboard.press("Enter");
      await (await choosing).setFiles({ name: "p3-ioc.csv", mimeType: "text/csv", buffer: Buffer.from(content) });
    };
    const check = socPage.getByRole("button", { name: "Kiểm tệp" });
    const confirm = socPage.getByRole("button", { name: "Nhập", exact: true });

    // Tệp sai: IP nội bộ và một giá trị không phải mã băm. Không dòng nào được nhập.
    await tabTo(socPage, socPage.getByLabel("Tên danh sách mới"));
    await socPage.keyboard.type("p3-ioc");
    await chooseFile(`value\n10.0.0.8\nkhong-phai-ma-bam\n`);
    await tabTo(socPage, check);
    await socPage.keyboard.press("Enter");
    const problems = socPage.getByRole("region", { name: "Lỗi của tệp" });
    await expect(problems.getByRole("row", { name: /10\.0\.0\.8/ })).toContainText("Địa chỉ nội bộ");
    await expect(problems.getByRole("row", { name: /khong-phai-ma-bam/ })).toContainText("3");
    await expect(confirm).toHaveCount(0);

    // Tệp đúng: chọn lại, kiểm, rồi nhập.
    await socPage.getByLabel("Tên danh sách mới").focus();
    await chooseFile(`value,description\n${hash},update.bin của đợt thử\n${address},máy chủ điều khiển thử\n`);
    await tabTo(socPage, check);
    await socPage.keyboard.press("Enter");
    await expect(socPage.getByText("Thêm 2, giữ 0, bỏ 0.")).toBeVisible();
    await tabTo(socPage, confirm);
    await socPage.keyboard.press("Enter");
    await expect(socPage.getByRole("status").filter({ hasText: "Đã nhập danh sách “p3-ioc”" })).toBeVisible();

    // Đối chiếu lùi tìm ra lần chạy trước khi nhập, và trang tự cập nhật tiến độ.
    const list = socPage.getByRole("region", { name: "Các danh sách IoC" }).getByRole("row", { name: /p3-ioc/ });
    await expect(list).toContainText("Đã tìm hết 7 ngày qua", { timeout: 90_000 });
    await list.getByRole("link", { name: "Xem cảnh báo IoC" }).click();
    const row = socPage.getByRole("region", { name: "Danh sách cảnh báo" }).getByRole("row").filter({ hasText: hash! });
    await expect(async () => {
      await socPage.getByRole("button", { name: "Làm mới" }).click();
      await expect(row).toHaveCount(1, { timeout: 2_000 });
    }).toPass({ timeout: 90_000 });
    await row.getByRole("link").click();
    const matched = socPage.getByRole("region", { name: "IoC đã khớp" });
    await expect(matched).toContainText("p3-ioc");
    const alertPath = new URL(socPage.url()).pathname;

    // Từ cảnh báo tới đúng IoC, có giờ khớp gần nhất.
    await matched.getByRole("link", { name: "Mở IoC" }).click();
    const entries = socPage.getByRole("region", { name: "Các IoC" });
    await expect(entries.locator("tbody tr")).toHaveCount(1);
    await expect(entries.locator("tbody tr")).toContainText(hash!);
    await expect(entries.locator("tbody tr")).not.toContainText("Chưa thấy");

    // Báo nhầm: thu hồi ngay trên cảnh báo.
    await socPage.goto(alertPath);
    await matched.getByRole("button", { name: "Thu hồi hoặc loại trừ" }).click();
    const stopping = socPage.getByRole("dialog", { name: `Tắt IoC ${hash}?` });
    await stopping.getByRole("radio", { name: /^Thu hồi/ }).check();
    await stopping.getByLabel("Lý do").fill("tệp cập nhật hợp lệ");
    await stopping.getByRole("button", { name: "Thu hồi" }).click();
    await expect(socPage.getByRole("status").filter({ hasText: `Đã thu hồi ${hash} ở 1 danh sách.` })).toBeVisible();

    // Loại trừ IP từ bảng IoC.
    await socPage.goto("/ioc");
    await socPage.getByRole("button", { name: `Thu hồi hoặc loại trừ ${address} trong p3-ioc` }).click();
    const excluding = socPage.getByRole("dialog", { name: `Tắt IoC ${address}?` });
    await excluding.getByRole("radio", { name: /^Loại trừ/ }).check();
    await excluding.getByLabel("Lý do").fill("máy chủ của đội");
    await excluding.getByRole("button", { name: "Loại trừ" }).click();
    await expect(socPage.getByRole("status").filter({ hasText: `Đã loại trừ ${address}.` })).toBeVisible();
    await expect(socPage.getByRole("region", { name: "Các giá trị loại trừ" }).getByRole("row", { name: new RegExp(address) }))
      .toContainText("máy chủ của đội");
    await expect(entries.getByRole("row", { name: new RegExp(hash!) })).toContainText("tệp cập nhật hợp lệ");

    // Read-only xem cả ba phần và cảnh báo, không có nút đổi, gọi thẳng API thì bị từ chối và được ghi lại.
    await reader.context.request.post("/api/v1/auth/login", { headers: { Origin: origin },
      data: { username: "p3-ioc-xem", password: reader.password } });
    const readerPage = await reader.context.newPage();
    await readerPage.goto("/ioc");
    await expect(readerPage.getByRole("region", { name: "Các IoC" }).getByRole("row", { name: new RegExp(hash!) })).toBeVisible();
    await expect(readerPage.getByRole("region", { name: "Các giá trị loại trừ" })).toContainText(address);
    await expect(readerPage.getByRole("button", { name: "Kiểm tệp" })).toHaveCount(0);
    await expect(readerPage.getByRole("button", { name: /Thu hồi|Xoá|Bỏ loại trừ/ })).toHaveCount(0);
    await readerPage.goto(alertPath);
    await expect(readerPage.getByRole("region", { name: "IoC đã khớp" })).toContainText(hash!);
    await expect(readerPage.getByRole("button", { name: "Thu hồi hoặc loại trừ" })).toHaveCount(0);
    const denied = await reader.context.request.post("/api/v1/ioc/revoke", {
      headers: await writeHeaders(reader.context, origin), data: { value: hash, reason: "thử" } });
    expect(denied.status()).toBe(403);
    expect(await auditRows(`event_type = 'access_denied' AND action = 'ioc.write' AND actor_id = '${reader.userID}' AND outcome = 'failure'`)).toBe("1");
    for (const action of ["ioc.import", "ioc.revoke", "ioc.exclude"]) {
      expect(await auditRows(`action = '${action}' AND actor_id = '${soc.userID}' AND outcome = 'success'`, "edr_detection_engine"), action).toBe("1");
    }
  } finally {
    await soc.context.close();
    await reader.context.close();
    // IAM giữ tối đa 3 phiên mỗi tài khoản.
    expect((await context.request.post("/api/v1/auth/logout", { headers: await writeHeaders(context, origin) })).status()).toBe(204);
  }
});
