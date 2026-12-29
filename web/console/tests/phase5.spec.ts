import { randomUUID } from "node:crypto";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { expect, test, type BrowserContext } from "@playwright/test";
import { auditRows, compose, labSQL, login, newUser, tabTo, writeHeaders } from "./lab";

// Ca Web Console của Phase 5 trên lab thật, chạy qua make lab-console, sau phase4.spec.ts. Ba ca, mỗi loại kết nối một:
// SIEM (phiếu 10, chỉ dùng bàn phím ở trang Tích hợp; Filebeat của lab đọc đúng dòng), email (phiếu 18), nguồn IoC và
// tệp STIX (phiếu 27).

const env = process.env;

// Tên luật có tiếng Việt, dấu gạch đứng, gạch chéo ngược và dấu bằng: bốn thứ CEF phải thoát. Tên luật không được
// xuống dòng (Detection engine từ chối); ca xuống dòng nằm ở make lab-siem, ở tên tệp.
const ruleName = "P5 | tải tệp \\ certutil = thử";

// Một sự kiện mà Filebeat đã đọc và tách, chỉ những trường ca này xem.
type SiemEvent = {
  cef?: {
    name: string; // Tên cảnh báo, phần đầu dòng CEF.
    severity: string; // Mức độ trên thang 0–10 của CEF.
    device: { event_class_id: string }; // ID luật.
    extensions: {
      externalId: string; // ID bản tin, hay mã EDR-TEST-… của bản thử.
      deviceCustomString1?: string; // AlertID.
      destinationHostName?: string; // Tên Máy.
    };
  };
};

// siemEvents trả các sự kiện bộ nhận SIEM của lab đã ghi ra tệp. Chưa có tệp nào thì rỗng; dòng đang ghi dở bị bỏ.
async function siemEvents() {
  const out = await compose(["exec", "-T", "siem-receiver", "bash", "-c", "cat /usr/share/filebeat/data/siem/events* 2>/dev/null || true"]);
  return out.split("\n").flatMap((line) => {
    try {
      return [JSON.parse(line) as SiemEvent];
    } catch {
      return [];
    }
  });
}

// linesOf trả các dòng SIEM đã nhận của cảnh báo có AlertID alertID.
async function linesOf(alertID: string) {
  return (await siemEvents()).filter((event) => event.cef?.extensions.deviceCustomString1 === alertID);
}

// Một dòng của GET /alerts, chỉ những trường các ca này lọc.
type ListedAlert = {
  alert_id: string;
  account_name: string; // Tài khoản bị khoá; rỗng với cảnh báo khác.
  entity_value: string; // Giá trị gộp; với cảnh báo IoC có cả bản cài lẫn giá trị đã khớp.
};

// alertOf chờ tới khi danh sách cảnh báo mới có đúng cảnh báo thoả match, rồi trả AlertID của nó. query là query của
// GET /alerts, ngoài status.
async function alertOf(context: BrowserContext, query: string, match: (alert: ListedAlert) => boolean, timeout: number) {
  let id = "";
  await expect(async () => {
    const list = await (await context.request.get(`/api/v1/alerts?status=new${query}`)).json();
    const found = (list.items as ListedAlert[]).filter(match);
    expect(found).toHaveLength(1);
    id = found[0].alert_id;
  }).toPass({ timeout });
  return id;
}

// pem đọc một tệp của bộ chứng chỉ lab-env.sh sinh cho bộ nhận SIEM.
function pem(name: string) {
  return readFileSync(join(env.EDR_STORE_TLS_DIR!, "..", "receiver-tls", name), "utf8");
}

test("Phase 5 · SIEM: khai, gửi thử, bật, tắt, gửi lại bằng bàn phím, Read-only chỉ xem", async ({ page, context, browser, baseURL }) => {
  test.skip(!env.EDR_PHASE1_COMPOSE_PROJECT, "Cần lab Compose của make lab-console.");
  test.setTimeout(600_000);
  const origin = new URL(baseURL!).origin;

  await login(page, env.EDR_CONSOLE_TEST_USERNAME!, env.EDR_CONSOLE_TEST_PASSWORD!);
  const reader = await newUser(context, browser, baseURL!, "p5-chi-xem", "read_only");
  try {
    // Đăng nhập xong, Console đưa tiêu điểm về tiêu đề trang Cảnh báo (tải lại trang cũng vậy). Thanh điều hướng nằm
    // trước tiêu đề, nên đi lùi bằng Shift+Tab: đi tới thì phải qua hết trang Cảnh báo, trên lab là hơn 80 phần tử bấm
    // được, trước khi vòng về thanh điều hướng. Chờ tiêu đề nhận tiêu điểm để Shift+Tab xuất phát đúng chỗ.
    await expect(page.locator("#page-heading")).toBeFocused();
    await tabTo(page, page.getByRole("link", { name: "Tích hợp", exact: true }), "Shift+Tab");
    await page.keyboard.press("Enter");
    const card = page.getByRole("region", { name: "SIEM", exact: true });
    await expect(card.getByText("Chưa khai SIEM", { exact: true })).toBeVisible();

    // Khai đích là bộ nhận của lab, chỉ bằng bàn phím. Nhóm nút chọn: Tab tới nút đang chọn rồi bấm mũi tên.
    const form = page.getByRole("form", { name: "Cấu hình SIEM" });
    const field = (name: string) => form.getByRole("textbox", { name, exact: true });
    const save = form.getByRole("button", { name: "Lưu cấu hình" });
    const enabled = form.getByRole("switch", { name: "Bật gửi cảnh báo tới SIEM" });
    const type = async (name: string, text: string) => {
      await tabTo(page, field(name));
      await page.keyboard.insertText(text);
    };
    const press = async (button: ReturnType<typeof form.getByRole>) => {
      await tabTo(page, button);
      await page.keyboard.press("Enter");
    };
    // saved bấm Lưu và chờ câu báo; trang đưa focus về câu đó.
    const saved = async () => {
      await press(save);
      await expect(form.getByText("Đã lưu cấu hình.")).toBeVisible();
    };
    await type("Địa chỉ SIEM", "siem.lab");
    await expect(form.getByRole("spinbutton", { name: "Cổng" })).toHaveValue("6514");
    await expect(form.getByRole("combobox", { name: "Mức độ tối thiểu" })).toHaveValue("3");
    await tabTo(page, form.getByRole("radio", { name: "Dùng CA của hệ thống" }));
    await page.keyboard.press("ArrowDown");
    await expect(form.getByRole("radio", { name: "Dùng CA nội bộ" })).toBeChecked();
    await type("CA dạng PEM", pem("ca.crt"));
    await tabTo(page, form.getByRole("radio", { name: "Không dùng" }));
    await page.keyboard.press("ArrowDown");
    await expect(form.getByRole("radio", { name: "Nạp chứng chỉ và khoá" })).toBeChecked();
    await type("Chứng chỉ (PEM)", pem("edr-client.crt"));
    await type("Khoá riêng (PEM)", pem("edr-client.key"));
    await saved();
    await expect(card.getByText("Đang tắt", { exact: true })).toBeVisible();

    // Gửi bản thử: dùng cấu hình đã lưu, kể cả khi đang tắt.
    await press(form.getByRole("button", { name: "Gửi bản thử" }));
    const sent = form.getByText(/Đã gửi lên kết nối\. Tìm mã EDR-TEST-[0-9A-Z]{8} trên SIEM\./);
    await expect(sent).toBeVisible({ timeout: 60_000 });
    const code = (await sent.textContent())!.match(/EDR-TEST-[0-9A-Z]{8}/)![0];
    await expect.poll(async () => (await siemEvents()).filter((event) => event.cef?.extensions.externalId === code).length,
      { timeout: 60_000 }).toBe(1);

    // Bật.
    await tabTo(page, enabled);
    await page.keyboard.press("Space");
    await expect(enabled).toBeChecked();
    await saved();
    await expect(card.getByText("Đang gửi", { exact: true })).toBeVisible({ timeout: 90_000 });

    // Cảnh báo đi hết đường thật từ Agent giả lập, với tên luật có ký tự đặc biệt.
    const headers = await writeHeaders(context, origin);
    const created = await context.request.post("/api/v1/rules", { headers, data: {
      name: ruleName, description: "", query: 'class_uid=1007 process.cmd_line="*urlcache*"', every_seconds: 60,
      window_seconds: 0, alert_per_event: false, entity_fields: [], group_seconds: 86_400, cooldown_seconds: 300,
      severity_id: 4, risk_score: 70, attack: [],
    } });
    expect(created.status()).toBe(201);
    const rule = await created.json() as { rule_id: string; change_seq: number };
    const mode = await context.request.post(`/api/v1/rules/${rule.rule_id}/mode`, { headers,
      data: { change_seq: rule.change_seq, mode: "alert", confirm_untrialled: true } });
    expect(mode.status()).toBe(200);
    await compose(["exec", "-T", "agent-management", "/app/edr-agent-management", "group", "create", "--name", "p5-siem"]);
    const token = await compose(["exec", "-T", "agent-management", "/app/edr-agent-management",
      "token", "create", "--group", "p5-siem", "--max-uses", "1"]);
    const sim = (command: string, ...names: string[]) => compose(["run", "--rm", "-T", "--no-deps",
      "-e", "EDR_AGENT_SIM_STATE_FILE=/var/lib/edr-agent-sim/p5-siem.db", "-e", "EDR_AGENT_SIM_HOSTNAME=KT-51",
      ...names.flatMap((name) => ["-e", name]), "agent-sim", command], { EDR_AGENT_SIM_ENROLL_TOKEN: token });
    await sim("enroll", "EDR_AGENT_SIM_ENROLL_TOKEN");
    expect(await sim("certutil")).toContain("batches=1 acked=6");
    // Luật chạy mỗi 60 giây. Luật mẫu certutil cũng khớp các sự kiện này, nên lọc theo đúng luật của ca.
    const certutil = await alertOf(context, `&rule_id=${rule.rule_id}`, () => true, 200_000);
    await expect.poll(async () => (await linesOf(certutil)).length, { timeout: 60_000 }).toBeGreaterThan(0);
    const [line] = await linesOf(certutil);
    expect(line.cef!.name).toBe(ruleName);
    expect(line.cef!.severity).toBe("8"); // Cao.
    expect(line.cef!.device.event_class_id).toBe(rule.rule_id);
    expect(line.cef!.extensions.destinationHostName).toBe("KT-51");

    // Tắt: trang nói đang tắt, khoá phần gửi lại và mở một khoảng.
    await tabTo(page, enabled);
    await page.keyboard.press("Space");
    await expect(enabled).not.toBeChecked();
    await saved();
    await expect(card.getByText("Đang tắt", { exact: true })).toBeVisible();
    await expect(card.getByText("Bật SIEM để gửi lại.")).toBeVisible();
    const gaps = card.getByRole("list", { name: "Khoảng không được gửi" });
    const resendRange = card.getByRole("button", { name: "Gửi lại khoảng này" });
    await expect(resendRange).toBeDisabled();

    // Một cảnh báo phát lúc tắt: năm lần đăng nhập sai khoá tạm một tài khoản (mức Trung bình).
    const offFrom = Date.now();
    const locked = await context.request.post("/api/v1/users", { headers: await writeHeaders(context, origin),
      data: { username: "p5-khoa", role: "read_only", temporary_password: `tam-${randomUUID()}` } });
    expect(locked.status()).toBe(201);
    const stranger = await browser.newContext({ baseURL, ignoreHTTPSErrors: true });
    try {
      for (let attempt = 1; attempt <= 5; attempt++) {
        const denied = await stranger.request.post("/api/v1/auth/login", {
          headers: { Origin: origin }, data: { username: "p5-khoa", password: "sai-mat-khau" },
        });
        expect(denied.status(), `lần sai thứ ${attempt}`).toBe(401);
      }
    } finally {
      await stranger.close();
    }
    // Cảnh báo khoá tài khoản gộp theo user_id, nên tên đăng nhập ở account_name chứ không ở entity_value.
    const off = await alertOf(context, "", (alert) => alert.account_name === "p5-khoa", 90_000);

    // Bật lại: cảnh báo phát lúc tắt không tự gửi; trang nêu đúng khoảng và có nút gửi lại.
    await tabTo(page, enabled);
    await page.keyboard.press("Space");
    await saved();
    await expect(card.getByText("Đang gửi", { exact: true })).toBeVisible({ timeout: 90_000 });
    const gap = gaps.getByRole("listitem").filter({ hasText: /^Chưa gửi: từ .+ đến / });
    await expect(gap).toBeVisible({ timeout: 60_000 });
    expect(await linesOf(off)).toHaveLength(0);
    await press(gap.getByRole("button", { name: "Gửi lại" }));
    await expect(card.getByText("Đã tạo lần gửi lại.")).toBeVisible();
    await expect(card.getByText(/^Đã gửi lại xong khoảng .+: [1-9][0-9]* dòng đã lên kết nối\.$/)).toBeVisible({ timeout: 90_000 });
    await expect(gaps.getByRole("listitem").filter({ hasText: /^Đã gửi lại: / })).toBeVisible();
    await expect.poll(async () => (await linesOf(off)).length, { timeout: 60_000 }).toBe(1);

    // Gửi lại theo khoảng giờ. Ô ngày giờ của trình duyệt chia đoạn theo ngôn ngữ máy, nên điền bằng fill rồi bấm
    // nút bằng bàn phím. Giờ viết theo múi giờ của trình duyệt; "Đến" ở tương lai được server kẹp lại.
    const local = (at: number) => page.evaluate((ms) =>
      new Date(ms - new Date(ms).getTimezoneOffset() * 60_000).toISOString().slice(0, 16), at);
    await card.getByLabel("Từ", { exact: true }).fill(await local(offFrom - 120_000));
    await card.getByLabel("Đến", { exact: true }).fill(await local(Date.now() + 300_000));
    await press(resendRange);
    await expect(card.getByText("Đã tạo lần gửi lại.")).toBeVisible();
    await expect.poll(async () => (await linesOf(off)).length, { timeout: 90_000 }).toBe(2);
    const twice = await linesOf(off);
    expect(new Set(twice.map((event) => event.cef!.extensions.externalId)).size).toBe(1); // SIEM bỏ trùng theo ID này.
    await expect(card.getByText(/^Đã gửi lại xong khoảng /)).toBeVisible({ timeout: 60_000 });
    expect(await auditRows("action = 'integration.siem.resend' AND outcome = 'success'", "edr_integration_service")).toBe("2");

    // Read-only xem được tình trạng, không thấy cấu hình hay nút nào; gọi thẳng API thì bị từ chối và ghi kiểm toán.
    const readerPage = await reader.context.newPage();
    await login(readerPage, "p5-chi-xem", reader.password);
    await readerPage.goto("/integrations");
    const readerCard = readerPage.getByRole("region", { name: "SIEM", exact: true });
    await expect(readerCard.getByText("Đang gửi", { exact: true })).toBeVisible({ timeout: 60_000 });
    await expect(readerPage.getByRole("form")).toHaveCount(0);
    await expect(readerCard.getByRole("button")).toHaveCount(0);
    const readerHeaders = await writeHeaders(reader.context, origin);
    expect((await reader.context.request.get("/api/v1/integrations/siem")).status()).toBe(403);
    expect((await reader.context.request.put("/api/v1/integrations/siem", { headers: readerHeaders, data: {} })).status()).toBe(403);
    expect((await reader.context.request.post("/api/v1/integrations/siem/resends", { headers: readerHeaders, data: {} })).status()).toBe(403);
    expect(await auditRows(`event_type = 'access_denied' AND action = 'integrations.write' AND actor_id = '${reader.userID}' AND outcome = 'failure'`)).toBe("3");
    expect((await reader.context.request.post("/api/v1/auth/logout", { headers: readerHeaders })).status()).toBe(204);
  } finally {
    await reader.context.close();
    // IAM giữ tối đa 3 phiên mỗi tài khoản.
    expect((await context.request.post("/api/v1/auth/logout", { headers: await writeHeaders(context, origin) })).status()).toBe(204);
  }
});

// Một thư mà máy chủ thư giả STARTTLS của lab đang giữ.
type Mail = { subject: string; to: string; text: string };

// mails trả mọi thư máy chủ thư giả đang giữ, mỗi thư kèm thân dạng chữ. API của Mailpit không mở ra ngoài mạng lab
// nên đọc ngay trong container của nó.
async function mails(): Promise<Mail[]> {
  const get = async <T>(path: string) => JSON.parse(await compose(["exec", "-T", "mail-receiver", "wget", "-qO-",
    `http://127.0.0.1:8025/api/v1/${path}`])) as T;
  const list = await get<{ messages: { ID: string; Subject: string; To: { Address: string }[] }[] }>("messages?limit=500");
  return Promise.all(list.messages.map(async (message) => ({
    subject: message.Subject, to: message.To[0].Address,
    text: (await get<{ Text: string }>(`message/${message.ID}`)).Text,
  })));
}

// secretFile đọc một tệp của bộ chứng chỉ và tài khoản lab-env.sh sinh cho máy chủ thư, bộ nhận SIEM hay server TAXII giả.
function secretFile(dir: "mail-tls" | "receiver-tls" | "taxii-tls", name: string) {
  return readFileSync(join(env.EDR_STORE_TLS_DIR!, "..", dir, name), "utf8");
}

// Cảnh báo qua email (phiếu 18 Phase 5): khai máy chủ thư và gửi thử, tạo rồi sửa quy tắc, cảnh báo thật tới hộp
// thư, liên kết trong thư mở đúng cảnh báo cả khi chưa đăng nhập, lịch sử gửi, và quyền của ba vai trò.
test("Phase 5 · Email: máy chủ thư, quy tắc, liên kết trong thư, lịch sử và quyền ba vai trò", async ({ page, context, browser, baseURL }) => {
  test.skip(!env.EDR_PHASE1_COMPOSE_PROJECT, "Cần lab Compose của make lab-console.");
  test.setTimeout(600_000);
  const origin = new URL(baseURL!).origin;
  const emailRule = "P5 email Nghiêm trọng", detectionRule = "P5 email đăng nhập sai";
  const [username, ...rest] = secretFile("mail-tls", "auth").trim().split(":");
  const password = rest.join(":");

  await login(page, env.EDR_CONSOLE_TEST_USERNAME!, env.EDR_CONSOLE_TEST_PASSWORD!);
  const reader = await newUser(context, browser, baseURL!, "p5-mail-xem", "read_only");
  const soc = await newUser(context, browser, baseURL!, "p5-mail-truc", "soc_analyst");
  try {
    await page.getByRole("link", { name: "Tích hợp", exact: true }).click();
    const card = page.getByRole("region", { name: "Email", exact: true });
    await expect(card.getByText("Chưa khai máy chủ email", { exact: true })).toBeVisible();

    const form = page.getByRole("form", { name: "Cấu hình email" });
    const testForm = page.getByRole("form", { name: "Gửi thư thử" });
    const field = (name: string) => form.getByRole("textbox", { name, exact: true });
    // save bấm Lưu và chờ đúng câu trả lời của lượt này: câu báo "đã lưu" của lượt trước còn trên trang.
    const save = async () => {
      const response = page.waitForResponse((r) => r.url().endsWith("/integrations/smtp") && r.request().method() === "PUT");
      await form.getByRole("button", { name: "Lưu cấu hình" }).click();
      expect((await response).status()).toBe(200);
      await expect(form.getByText("Đã lưu cấu hình email.")).toBeVisible();
    };
    // send gửi thư thử bằng cấu hình đã lưu và trả thân trả về.
    const send = async () => {
      const response = page.waitForResponse((r) => r.url().endsWith("/integrations/smtp/test"), { timeout: 60_000 });
      await testForm.getByRole("button", { name: "Gửi thử", exact: true }).click();
      return (await (await response).json()) as { accepted: boolean; code: string; error_code: string };
    };

    await field("Địa chỉ máy chủ").fill("mail.lab");
    await form.getByRole("radio", { name: "STARTTLS bắt buộc (thường cổng 587)" }).check();
    await expect(form.getByRole("spinbutton", { name: "Cổng" })).toHaveValue("587");
    await form.getByRole("radio", { name: "Dùng CA nội bộ" }).check();
    await field("CA dạng PEM").fill(secretFile("mail-tls", "ca.crt"));
    await field("Tên đăng nhập").fill(username);
    await form.getByLabel("Mật khẩu", { exact: true }).fill(password);
    await field("Địa chỉ gửi").fill("edr-server@example.test");
    await form.getByRole("switch", { name: "Bật gửi email" }).check();
    await save();

    await testForm.getByRole("textbox", { name: "Gửi thử tới" }).fill("thu@example.test");
    const first = await send();
    expect(first.accepted).toBe(true);
    await expect(testForm.getByText(`Máy chủ đã nhận thư mã ${first.code}, kiểm hộp thư.`)).toBeVisible();
    await expect.poll(async () => (await mails()).filter((mail) => mail.subject === `[EDR] Thư thử ${first.code}`).length,
      { timeout: 30_000 }).toBe(1);

    // Sai tên máy, sai CA, địa chỉ bị chặn: trang nêu đúng lý do. Đổi đích thì phải nhập lại mật khẩu.
    const refused = async (reason: string) => {
      await form.getByLabel("Mật khẩu", { exact: true }).fill(password);
      await save();
      expect((await send()).accepted).toBe(false);
      await expect(testForm.getByText(reason)).toBeVisible();
    };
    await field("Địa chỉ máy chủ").fill("mail-receiver");
    await refused("Chứng chỉ của máy chủ không khớp tên máy đã khai");
    await field("Địa chỉ máy chủ").fill("mail.lab");
    await form.getByRole("radio", { name: "Thay bằng CA khác" }).check();
    await field("CA dạng PEM").fill(secretFile("receiver-tls", "ca.crt"));
    await refused("Chứng chỉ của máy chủ không do CA đã khai ký");
    await field("Địa chỉ máy chủ").fill("postgres");
    await refused("Địa chỉ bị chặn");
    await field("Địa chỉ máy chủ").fill("mail.lab");
    await form.getByRole("radio", { name: "Thay bằng CA khác" }).check();
    await field("CA dạng PEM").fill(secretFile("mail-tls", "ca.crt"));
    await form.getByLabel("Mật khẩu", { exact: true }).fill(password);
    await save();
    expect((await send()).accepted).toBe(true);

    // Mật khẩu đã lưu không quay về trình duyệt.
    expect(await (await context.request.get("/api/v1/integrations/smtp")).text()).not.toContain(password);
    await expect(form.getByLabel("Mật khẩu", { exact: true })).toHaveValue("");

    // Tạo quy tắc rồi sửa nó.
    await page.getByRole("link", { name: "Quy tắc email", exact: true }).click();
    await expect(page.locator("#page-heading")).toHaveText("Quy tắc email");
    await page.getByRole("button", { name: "Thêm quy tắc" }).click();
    const dialog = page.getByRole("dialog");
    await dialog.getByRole("textbox", { name: "Tên quy tắc" }).fill(emailRule);
    await expect(dialog.getByRole("combobox", { name: "Mức độ tối thiểu" })).toHaveValue("5");
    for (const source of ["IoC", "Lớp bảo vệ trên máy", "Hệ thống"]) {
      await dialog.getByRole("checkbox", { name: source, exact: true }).uncheck();
    }
    await dialog.getByRole("textbox", { name: "Người nhận" }).fill("soc@example.test");
    await dialog.getByRole("button", { name: "Lưu quy tắc" }).click();
    await expect(page.getByText(`Đã lưu quy tắc ${emailRule}.`)).toBeVisible();
    await page.getByRole("button", { name: `Sửa ${emailRule}` }).click();
    await dialog.getByRole("textbox", { name: "Người nhận" }).fill("soc@example.test\ntruc@example.test");
    await dialog.getByRole("button", { name: "Lưu quy tắc" }).click();
    await expect(dialog).toHaveCount(0);
    const row = page.getByRole("row").filter({ has: page.getByRole("rowheader", { name: emailRule }) });
    await expect(row.getByRole("cell", { name: "2", exact: true })).toBeVisible();
    await expect(row.getByRole("cell", { name: "Đang bật", exact: true })).toBeVisible();

    // Cảnh báo Nghiêm trọng đi hết đường thật từ Agent giả lập tới hộp thư.
    const headers = await writeHeaders(context, origin);
    const created = await context.request.post("/api/v1/rules", { headers, data: {
      name: detectionRule, description: "", query: "class_uid=3002 status_id=2", every_seconds: 60,
      window_seconds: 0, alert_per_event: false, entity_fields: [], group_seconds: 86_400, cooldown_seconds: 300,
      severity_id: 5, risk_score: 90, attack: [],
    } });
    expect(created.status()).toBe(201);
    const rule = await created.json() as { rule_id: string; change_seq: number };
    const mode = await context.request.post(`/api/v1/rules/${rule.rule_id}/mode`, { headers,
      data: { change_seq: rule.change_seq, mode: "alert", confirm_untrialled: true } });
    expect(mode.status()).toBe(200);
    await compose(["exec", "-T", "agent-management", "/app/edr-agent-management", "group", "create", "--name", "p5-mail"]);
    const token = await compose(["exec", "-T", "agent-management", "/app/edr-agent-management",
      "token", "create", "--group", "p5-mail", "--max-uses", "1"]);
    const sim = (command: string, ...names: string[]) => compose(["run", "--rm", "-T", "--no-deps",
      "-e", "EDR_AGENT_SIM_STATE_FILE=/var/lib/edr-agent-sim/p5-mail.db", "-e", "EDR_AGENT_SIM_HOSTNAME=KT-52",
      ...names.flatMap((name) => ["-e", name]), "agent-sim", command], { EDR_AGENT_SIM_ENROLL_TOKEN: token });
    await sim("enroll", "EDR_AGENT_SIM_ENROLL_TOKEN");
    expect(await sim("kt05")).toContain("batches=1 acked=3");
    const alertID = await alertOf(context, `&rule_id=${rule.rule_id}`, () => true, 200_000);

    let link = "";
    await expect(async () => {
      const found = (await mails()).filter((mail) => mail.text.includes(`/alerts/${alertID}`));
      expect(found.map((mail) => mail.to).sort()).toEqual(["soc@example.test", "truc@example.test"]);
      link = found[0].text.match(new RegExp(`https://[^\\s/]+/alerts/${alertID}`))![0];
      // Ba sự kiện mang tài khoản KT05\… và địa chỉ nguồn trong dải tài liệu; không thứ nào được vào thư.
      for (const mail of found) expect(mail.text).not.toMatch(/192\.0\.2\.|198\.51\.100\.|KT05\\|ketoan01|administrator/);
    }).toPass({ timeout: 90_000 });
    expect(new URL(link).origin).toBe(origin);

    // Đang đăng nhập: liên kết mở thẳng cảnh báo đó.
    await page.goto(link);
    await expect(page.getByRole("heading", { name: detectionRule })).toBeVisible();

    // Chưa đăng nhập: context của người trực chưa có phiên (đổi mật khẩu tạm đã đóng phiên). Mở liên kết thì tới
    // trang đăng nhập, đăng nhập xong tới đúng cảnh báo chứ không tới danh sách.
    const socPage = await soc.context.newPage();
    await socPage.goto(link);
    await expect(socPage).toHaveURL("/login");
    await socPage.getByLabel("Tên đăng nhập").fill("p5-mail-truc");
    await socPage.getByLabel("Mật khẩu", { exact: true }).fill(soc.password);
    await socPage.getByRole("button", { name: "Đăng nhập", exact: true }).click();
    await expect(socPage).toHaveURL(`/alerts/${alertID}`);
    await expect(socPage.getByRole("heading", { name: detectionRule })).toBeVisible();

    // Lịch sử gửi: hai thư đã gửi, lọc theo người nhận, mở chi tiết thấy đúng cảnh báo.
    await page.goto("/email-history");
    const entries = page.getByRole("row").filter({ hasText: emailRule });
    await expect(entries).toHaveCount(2);
    for (const recipient of ["soc@example.test", "truc@example.test"]) {
      await expect(entries.filter({ hasText: recipient })).toContainText("Đã gửi");
    }
    const filter = page.getByRole("form", { name: "Lọc lịch sử email" });
    await filter.getByRole("textbox", { name: "Người nhận" }).fill("truc@example.test");
    await filter.getByRole("button", { name: "Tìm" }).click();
    await expect(entries).toHaveCount(1);
    await entries.getByRole("button", { name: /^Chi tiết/ }).click();
    await expect(page.getByRole("list", { name: "Nội dung thư" }).getByRole("link", { name: detectionRule }))
      .toHaveAttribute("href", `/alerts/${alertID}`);

    // Thẻ Email nói đang gửi được sau khi thư đã đi.
    await page.goto("/integrations");
    await expect(card.getByText("Đang gửi được", { exact: true })).toBeVisible({ timeout: 90_000 });

    // Read-only và SOC Analyst: chỉ xem tình trạng ở thẻ Email; không trang, không nút, không tuyến nào về quy tắc,
    // máy chủ thư hay lịch sử. Gọi thẳng API thì bị từ chối và ghi kiểm toán.
    const emailRules = await (await context.request.get("/api/v1/email-rules")).json() as { rules: { rule_id: string; revision: number }[] };
    const [saved] = emailRules.rules;
    const readerPage = await reader.context.newPage();
    await login(readerPage, "p5-mail-xem", reader.password);
    for (const [account, otherPage] of [[reader, readerPage], [soc, socPage]] as const) {
      await otherPage.goto("/integrations");
      await expect(otherPage.getByRole("region", { name: "Email", exact: true }).getByText("Đang gửi được", { exact: true }))
        .toBeVisible({ timeout: 60_000 });
      await expect(otherPage.getByRole("form")).toHaveCount(0);
      await expect(otherPage.getByRole("link", { name: "Quy tắc email" })).toHaveCount(0);
      await expect(otherPage.getByRole("link", { name: "Lịch sử email" })).toHaveCount(0);
      for (const path of ["/email-rules", "/email-history"]) {
        await otherPage.goto(path);
        await expect(otherPage.getByText("Bạn không có quyền truy cập trang này.")).toBeVisible();
      }
      expect(await (await account.context.request.get("/api/v1/integrations")).text()).not.toContain("@example.test");
      const write = await writeHeaders(account.context, origin);
      const api = account.context.request;
      const answers = [
        await api.get("/api/v1/integrations/smtp"),
        await api.put("/api/v1/integrations/smtp", { headers: write, data: {} }),
        await api.post("/api/v1/integrations/smtp/test", { headers: write, data: {} }),
        await api.get("/api/v1/email-rules"),
        await api.post("/api/v1/email-rules", { headers: write, data: {} }),
        await api.put(`/api/v1/email-rules/${saved.rule_id}`, { headers: write, data: {} }),
        await api.delete(`/api/v1/email-rules/${saved.rule_id}?revision=${saved.revision}`, { headers: write }),
        await api.post("/api/v1/email-history/search", { headers: write, data: {} }),
        await api.get("/api/v1/email-history/1"),
        await api.get("/api/v1/email-history/rule-health"),
      ];
      expect(answers.map((answer) => answer.status())).toEqual(Array(answers.length).fill(403));
      expect(await auditRows(`event_type = 'access_denied' AND actor_id = '${account.userID}' AND outcome = 'failure'`))
        .toBe(String(answers.length));
      expect((await api.post("/api/v1/auth/logout", { headers: write })).status()).toBe(204);
    }
    // Quy tắc còn nguyên sau mọi lần thử của hai vai trò kia.
    expect(await (await context.request.get("/api/v1/email-rules")).json()).toMatchObject({ rules: [saved] });
  } finally {
    await reader.context.close();
    await soc.context.close();
    expect((await context.request.post("/api/v1/auth/logout", { headers: await writeHeaders(context, origin) })).status()).toBe(204);
  }
});

// indicatorTime là giờ tạo của mọi chỉ dấu trong tệp: hôm qua, theo dạng STIX có micro giây. Ghi cứng một ngày thì sau
// 90 ngày chỉ dấu hết hạn sống và ca IoC hỏng.
const indicatorTime = new Date(Date.now() - 86_400_000).toISOString().replace("Z", "000Z");

// indicator dựng một chỉ dấu STIX 2.1 tối thiểu. number chọn ID; pattern là mẫu STIX.
function indicator(number: number, pattern: string) {
  const at = indicatorTime;
  return {
    type: "indicator", spec_version: "2.1", id: `indicator--00000000-0000-4000-8000-${String(number).padStart(12, "0")}`,
    created: at, modified: at, valid_from: at, pattern_type: "stix", pattern, name: `Chỉ dấu ${number}`,
  };
}

// Nguồn IoC (phiếu 27 Phase 5): người trực nhập tệp STIX; Administrator khai nguồn TAXII, kéo thử, bật, xác nhận bản kéo
// làm mất quá nửa, tắt rồi xoá; hai vai trò kia chỉ xem tình trạng. Server TAXII, đối chiếu và cảnh báo đều là thật.
test("Phase 5 · IoC: tệp STIX, vòng đời một nguồn TAXII và quyền ba vai trò", async ({ page, context, browser, baseURL }) => {
  test.skip(!env.EDR_PHASE1_COMPOSE_PROJECT, "Cần lab Compose của make lab-console.");
  test.setTimeout(600_000);
  const origin = new URL(baseURL!).origin;
  const sourceName = "P5 nguồn TAXII", password = `taxii-${randomUUID()}`;

  // Hai Máy, mỗi Máy đã chạy một tệp trước khi có IoC nào: tệp đầu do tệp STIX mang tới, tệp sau do nguồn TAXII.
  await compose(["exec", "-T", "agent-management", "/app/edr-agent-management", "group", "create", "--name", "p5-ioc"]);
  const token = await compose(["exec", "-T", "agent-management", "/app/edr-agent-management",
    "token", "create", "--group", "p5-ioc", "--max-uses", "2"]);
  const ranFile = async (host: string, seed: number) => {
    const out = await compose(["run", "--rm", "-T", "--no-deps", "-e", `EDR_AGENT_SIM_STATE_FILE=/var/lib/edr-agent-sim/${host}.db`,
      "-e", `EDR_AGENT_SIM_HOSTNAME=${host}`, "-e", `EDR_AGENT_SIM_SEED=${seed}`, "-e", "EDR_AGENT_SIM_ENROLL_TOKEN",
      "agent-sim", "run-file"], { EDR_AGENT_SIM_ENROLL_TOKEN: token });
    const hash = /sha256=([0-9a-f]{64}) batches=1 acked=1 /.exec(out)?.[1];
    expect(hash, out).toBeTruthy();
    return hash!;
  };
  const seed = Date.now(); // Mã băm mới ở mọi lần chạy.
  const fileHash = await ranFile("KT-53", seed);
  const feedHash = await ranFile("KT-54", seed + 1);
  // publish thay nội dung server TAXII giả lập, đòi đăng nhập Basic. Kịch bản đi qua stdin nên mật khẩu không nằm trên
  // dòng lệnh.
  const publish = (patterns: string[]) => compose(["exec", "-T", "taxii-server", "/app/edr-taxii-sim", "set"], {}, JSON.stringify({
    page_size: 2, username: "edr", password, objects: patterns.map((pattern, index) => indicator(index + 1, pattern)),
  }));
  const feedFile = `[file:hashes.'SHA-256' = '${feedHash}']`;
  const feedIPs = [1, 2, 3, 4].map((last) => `[ipv4-addr:value = '203.0.113.${last}']`);

  await login(page, env.EDR_CONSOLE_TEST_USERNAME!, env.EDR_CONSOLE_TEST_PASSWORD!);
  const reader = await newUser(context, browser, baseURL!, "p5-ioc-xem", "read_only");
  const soc = await newUser(context, browser, baseURL!, "p5-ioc-truc", "soc_analyst");
  try {
    // Người trực nhập tệp STIX: thấy số nhận và số bỏ trước khi bấm Nhập; IP kèm cổng bị bỏ chứ không nhập phần IP.
    const socPage = await soc.context.newPage();
    await login(socPage, "p5-ioc-truc", soc.password);
    await socPage.goto("/ioc");
    await socPage.getByLabel("Tên danh sách mới").fill("P5 tệp STIX");
    await socPage.getByLabel("Tệp CSV hoặc STIX").setInputFiles({ name: "chien-dich.json", mimeType: "application/json",
      buffer: Buffer.from(JSON.stringify({ type: "bundle", id: `bundle--${randomUUID()}`, objects: [
        indicator(1, `[file:hashes.'SHA-256' = '${fileHash}']`),
        indicator(2, "[ipv4-addr:value = '203.0.113.90' AND network-traffic:dst_port = 443]"),
        indicator(3, "[ipv4-addr:value = '10.0.0.9']"),
      ] })) });
    await socPage.getByRole("button", { name: "Kiểm tệp" }).click();
    await expect(socPage.getByText("Nhận 1 giá trị từ 3 chỉ dấu.")).toBeVisible();
    await expect(socPage.getByText("Bỏ 1 chỉ dấu: 1 có thêm điều kiện.")).toBeVisible();
    await expect(socPage.getByText("Bỏ 1 giá trị: 1 là IP nội bộ.")).toBeVisible();
    await socPage.getByRole("button", { name: "Nhập", exact: true }).click();
    await expect(socPage.getByRole("status").filter({ hasText: "Đã nhập danh sách “P5 tệp STIX”" })).toBeVisible();
    const lists = socPage.getByRole("region", { name: "Các danh sách IoC" });
    await expect(lists.getByRole("row", { name: /P5 tệp STIX/ })).toContainText("chien-dich.json");
    await alertOf(context, "&source=ioc", (alert) => alert.entity_value.includes(fileHash), 120_000);

    // Administrator khai nguồn với CA sai: trang nêu đúng lý do, và chưa kéo thử được thì chưa bật được.
    await publish([feedFile, ...feedIPs, "[domain-name:value = 'xau.example.test']"]);
    await page.getByRole("link", { name: "Tích hợp", exact: true }).click();
    const section = page.getByRole("region", { name: "Nguồn IoC" });
    const source = section.getByRole("listitem", { name: sourceName });
    await expect(section.getByText("Chưa có nguồn IoC.")).toBeVisible();
    await section.getByRole("button", { name: "Thêm nguồn" }).click();
    const form = page.getByRole("form", { name: "Nguồn IoC mới" });
    await expect(form.getByLabel("Tên nguồn")).toBeFocused();
    await form.getByLabel("Tên nguồn").fill(sourceName);
    await form.getByLabel("URL collection TAXII 2.1").fill("https://taxii.lab/api/collections/91a7b528-80eb-42ed-a74d-c6fbd5a26116/");
    await form.getByRole("radio", { name: "Tài khoản và mật khẩu" }).check();
    await form.getByLabel("Tên đăng nhập").fill("edr");
    await form.getByLabel("Mật khẩu", { exact: true }).fill(password);
    await form.getByRole("radio", { name: "Dùng CA nội bộ" }).check();
    await form.getByRole("textbox", { name: "CA dạng PEM" }).fill(secretFile("receiver-tls", "ca.crt"));
    await form.getByRole("button", { name: "Lưu nguồn" }).click();
    await expect(section.getByText("Đã thêm nguồn. Hãy kéo thử rồi bật.")).toBeVisible();
    await source.getByRole("button", { name: "Kéo thử" }).click();
    await expect(source.getByRole("alert")).toHaveText("Chứng chỉ của máy chủ không do CA đã khai ký", { timeout: 60_000 });
    await expect(source.getByRole("button", { name: "Bật" })).toBeDisabled();

    // Sửa CA rồi kéo thử: thấy số sẽ nhận và lý do của phần bị bỏ.
    await source.getByRole("button", { name: "Sửa" }).click();
    const edit = page.getByRole("form", { name: `Sửa nguồn ${sourceName}` });
    await expect(edit.getByLabel("Tên nguồn")).toBeFocused();
    await edit.getByRole("radio", { name: "Thay bằng CA khác" }).check();
    await edit.getByRole("textbox", { name: "CA dạng PEM" }).fill(secretFile("taxii-tls", "ca.crt"));
    await edit.getByLabel("Mật khẩu", { exact: true }).fill(password);
    await edit.getByRole("button", { name: "Lưu nguồn" }).click();
    await expect(edit).toHaveCount(0);
    await source.getByRole("button", { name: "Kéo thử" }).click();
    await expect(source.getByText("Đọc được 6 chỉ dấu, sẽ nhận 5 giá trị.")).toBeVisible({ timeout: 60_000 });

    // count đọc một số đếm của nguồn; reloaded tải lại trang tới khi điều cần xem hiện ra, vì trang tự hỏi mỗi 30 giây.
    const count = (label: string) => source.getByText(label, { exact: true }).locator("+ dd");
    const reloaded = (seen: () => Promise<void>) => expect(async () => {
      await page.reload();
      await seen();
    }).toPass({ timeout: 120_000 });
    await source.getByRole("button", { name: "Bật" }).click();
    await expect(source.getByRole("status").first()).toHaveText("Đang bật");
    await reloaded(() => expect(count("Trong danh sách")).toHaveText("5", { timeout: 3_000 }));

    // Tệp KT-54 đã chạy trước khi nguồn có mã băm: đối chiếu lùi ra cảnh báo mang tên nguồn.
    const alertID = await alertOf(context, "&source=ioc", (alert) => alert.entity_value.includes(feedHash), 120_000);
    await socPage.goto(`/alerts/${alertID}`);
    await expect(socPage.getByRole("region", { name: "IoC đã khớp" })).toContainText(sourceName);

    // Nguồn chỉ còn một chỉ dấu: kéo đêm chờ xác nhận, danh sách cũ còn nguyên. Đưa giờ kéo đêm về bây giờ.
    await publish([feedFile]);
    await labSQL("edr_integration_service", "UPDATE ioc_source_state SET next_full_at = clock_timestamp()");
    const waiting = /Chờ xác nhận từ lúc .+: bản kéo sẽ làm mất 4 trong 5 IoC\. Danh sách cũ vẫn được dùng\./;
    await reloaded(() => expect(source.getByText(waiting)).toBeVisible({ timeout: 3_000 }));
    await expect(count("Trong danh sách")).toHaveText("5");

    // Người trực và Read-only thấy cùng tình trạng, không có nút nào ở mục này; gọi thẳng API thì bị từ chối và ghi kiểm
    // toán. Read-only cũng không nhập được tệp STIX.
    const configs = await (await context.request.get("/api/v1/integrations/ioc-sources")).json() as
      { sources: { source_id: string; version: number }[] };
    const [saved] = configs.sources;
    const held = (await (await context.request.get("/api/v1/integrations")).json()).ioc_sources[0].held as
      { pull_id: string; would_remove: number };
    expect(JSON.stringify(configs)).not.toContain(password);
    const readerPage = await reader.context.newPage();
    await login(readerPage, "p5-ioc-xem", reader.password);
    for (const [account, otherPage] of [[reader, readerPage], [soc, socPage]] as const) {
      await otherPage.goto("/integrations");
      const other = otherPage.getByRole("region", { name: "Nguồn IoC" });
      await expect(other.getByRole("listitem", { name: sourceName }).getByText(waiting)).toBeVisible();
      await expect(other.getByRole("button")).toHaveCount(0);
      const headers = await writeHeaders(account.context, origin);
      const api = account.context.request;
      const base = "/api/v1/integrations/ioc-sources", one = `${base}/${saved.source_id}`;
      const answers = [
        await api.get(base),
        await api.post(base, { headers, data: {} }),
        await api.put(one, { headers, data: {} }),
        await api.post(`${one}/test`, { headers }),
        await api.post(`${one}/enable`, { headers, data: { version: saved.version } }),
        await api.post(`${one}/disable`, { headers, data: { version: saved.version } }),
        await api.post(`${one}/pull`, { headers, data: { ...held, accept: true } }),
        await api.delete(`${one}?version=${saved.version}`, { headers }),
      ];
      expect(answers.map((answer) => answer.status())).toEqual(Array(answers.length).fill(403));
      expect(await auditRows(`event_type = 'access_denied' AND action = 'integrations.write' AND actor_id = '${account.userID}' AND outcome = 'failure'`))
        .toBe(String(answers.length));
    }
    const upload = await reader.context.request.post("/api/v1/ioc/imports?list=P5%20cam&file=a.json&format=stix&revision=0&dry_run=false", {
      headers: { ...await writeHeaders(reader.context, origin), "Content-Type": "application/json" }, data: { type: "bundle", objects: [] },
    });
    expect(upload.status()).toBe(403);
    expect(await auditRows(`event_type = 'access_denied' AND action = 'ioc.write' AND actor_id = '${reader.userID}' AND outcome = 'failure'`)).toBe("1");

    // Áp bản kéo, tắt, rồi xoá nguồn: mỗi bước gỡ IoC đều nói trước con số.
    await source.getByRole("button", { name: "Áp bản kéo" }).click();
    await page.getByRole("dialog", { name: `Áp bản kéo của nguồn ${sourceName}?` }).getByRole("button", { name: "Gỡ 4 IoC" }).click();
    await expect(section.getByText(`Đã áp bản kéo của nguồn ${sourceName}: gỡ 4 IoC.`)).toBeVisible();
    await expect(count("Trong danh sách")).toHaveText("1");
    await source.getByRole("button", { name: "Tắt" }).click();
    await expect(source.getByRole("status").first()).toHaveText("Đang tắt");
    await source.getByRole("button", { name: "Xoá" }).click();
    await page.getByRole("dialog", { name: `Xoá nguồn ${sourceName}?` }).getByRole("button", { name: "Xoá nguồn" }).click();
    await expect(section.getByText(`Đã xoá nguồn ${sourceName}: gỡ 1 IoC.`)).toBeVisible();
    await expect(section.getByText("Chưa có nguồn IoC.")).toBeVisible();

    // Danh sách của nguồn mất, danh sách từ tệp và cảnh báo cũ còn nguyên.
    await socPage.goto("/ioc");
    await expect(lists.getByRole("row", { name: /P5 tệp STIX/ })).toBeVisible();
    await expect(lists.getByRole("row", { name: new RegExp(sourceName) })).toHaveCount(0);
    await socPage.goto(`/alerts/${alertID}`);
    await expect(socPage.getByRole("region", { name: "IoC đã khớp" })).toContainText(feedHash);
    for (const action of ["create", "update", "enable", "pull_accept", "disable", "delete"]) {
      expect(await auditRows(`action = 'ioc_source.${action}' AND outcome = 'success'`, "edr_integration_service"), action).toBe("1");
    }
  } finally {
    await reader.context.close();
    await soc.context.close();
    expect((await context.request.post("/api/v1/auth/logout", { headers: await writeHeaders(context, origin) })).status()).toBe(204);
  }
});
