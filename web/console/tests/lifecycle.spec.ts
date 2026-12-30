// Huỷ đăng ký, lấy mã gỡ và cấp lại bí mật (LLD 9.7 mục 10) với API giả theo khuôn của mục 8.4: trang Máy và ngăn chi tiết.
import { expect, test, type Locator, type Page } from "@playwright/test";
import { fileURLToPath } from "node:url";
import type { CurrentMachine, InstallationUninstall, Machine, MachineDetail, MachineInstallation } from "../src/machines/contracts";
import { groupNode, rootGroup, serveQuarantine, serveTree } from "./groups";

// Ví dụ xuyên suốt của LLD 9.7 mục 2: thứ Hai 04/01/2027, giờ Việt Nam.
const now = "2027-01-04T05:00:00Z"; // 12:00.
const accounting = "6f1d1c58-4b4e-4c7e-9a3e-5d1f0c2b7a11";
const machine: CurrentMachine = {
  machine_id: "5d2f8b34-7c1a-4e96-b0d3-6f4a9c8e2b17", identity_status: "verified", hostname: "KT-12", group_id: accounting,
  agent_id: "0b9e6c1e-52a0-4c58-8a53-0d3a8f6b1c05", agent_version: "1.4.0", connection: "online", lifecycle: "active", last_seen_at: now,
  policy_state: "applied", policy_slow: false, upgrade: null, content: null, protection: null,
};
const other: CurrentMachine = { ...machine, machine_id: "eb60f17c-dba4-458e-ac64-0c1161e679fb", agent_id: "552c71c8-f1ae-497d-9b1a-2d686d140fe5", hostname: "KT-05" };
const ended = (item: Machine, lifecycle: "unenrolled" | "uninstalled"): Machine => ({ ...item, agent_id: null, connection: null, policy_state: null, lifecycle });
const uninstall = (change: Partial<InstallationUninstall> = {}): InstallationUninstall => ({
  code_availability: "available", rotation: null, last_code: null, usable_codes: 0, uninstalled_at: null, verdict: null,
  secret_doubtful_since: null, quarantined_files: 0, quarantine_incomplete: false, used_code_expires_at: null, unverified_restored_at: null, ...change,
});
const certificate = { serial_hex: "1a2b", not_before: "2026-12-01T00:00:00Z", not_after: "2030-12-25T00:00:00Z", revoked_at: null };
const installation: MachineInstallation = {
  agent_id: machine.agent_id, install_id: "0351b21f-d691-4c13-b219-40690541a8a3", group_id: accounting, enrolled_at: "2027-01-01T01:00:00Z",
  agent_version: "1.4.0", lifecycle: "active", replaced_by: null, certificate, last_seen_at: now, last_event_received_at: null, receive_gaps: [],
  unenrollment: null, uninstall: uninstall(),
};
// Bản cài cũ, đã bị thay khi installation vào.
const replaced: MachineInstallation = {
  ...installation, agent_id: "e0229c98-4226-4c5a-91d8-2c36a2ba640b", install_id: "860dbc76-d3cc-4c2b-88f6-f3ad70cd570d", enrolled_at: "2026-12-20T01:00:00Z",
  lifecycle: "replaced", replaced_by: installation.agent_id, certificate: { ...certificate, serial_hex: "aabb", revoked_at: "2027-01-01T01:00:00Z" },
};
const code = { issued_at: "2027-01-04T02:00:00Z", expires_at: "2027-01-05T02:00:00Z", issued_by_name: "hoa", reason: "thanh lý, biên bản 12", status: "usable" as const, voided_at: null };
const unenrollment = { unenrolled_at: "2027-01-04T02:20:00Z", unenrolled_by_name: "hoa", reason: "chuyển phòng <b>Kinh doanh</b>" };
const detail = (change: Partial<MachineDetail> = {}): MachineDetail => ({
  ...machine, os_version: "Windows 11 Pro", connection_ip: "10.20.30.40", session_opened_at: now, certificate, uninstall_secret_status: "stored",
  supports_scan: true, last_scan: null, policy: [], installations: [installation], ...change,
});
// Chi tiết của Máy chỉ còn lịch sử.
const historyOnly = (item: MachineInstallation): MachineDetail => detail({
  agent_id: null, connection: null, policy_state: null, lifecycle: item.lifecycle, certificate: null, session_opened_at: null, supports_scan: false,
  uninstall_secret_status: null, installations: [item],
});
const unenrolled = { ...installation, lifecycle: "unenrolled" as const, unenrollment, certificate: { ...certificate, revoked_at: "2027-01-04T02:20:00Z" } };
const exampleCode = "10G7-0RD7-XVR3-5Z0Y"; // Ví dụ kiểm tay ở LLD 9.7 mục 4.2, không phải mã thật.

type Reply = { status: number; json?: unknown } | "mất mạng";
const problem = (status: number, code: string, more: object = {}): Reply => ({ status, json: { code, message: "Fixture", request_id: "fixture", ...more } });
const unavailable = problem(503, "TEMPORARILY_UNAVAILABLE");

test.use({ timezoneId: "Asia/Ho_Chi_Minh" });
test.beforeEach(({ page }) => page.setViewportSize({ width: 1440, height: 900 }));

// Mở Console với vai trò role. server là trạng thái của API giả, bài thử sửa trực tiếp được giữa chừng:
// - list: trả lời GET /machines theo query. detail: chi tiết Máy. pending: các yêu cầu cài lại đang chờ.
// - write: trả lời lượt ghi. sent: các lượt ghi. reads: query các lượt đọc danh sách. details: số lượt đọc chi tiết.
async function open(page: Page, role = "administrator") {
  const server = {
    detail: detail(),
    list: (query: URLSearchParams): Machine[] => query.get("lifecycle") === "ended" ? [] : [machine, other],
    pending: { status: 200, json: { items: [] as unknown[], next_cursor: null } } as Reply,
    write: (_: string): Reply => unavailable,
    sent: [] as { path: string; body: unknown }[],
    reads: [] as string[],
    details: 0,
  };
  const answer = (route: Parameters<Parameters<Page["route"]>[1]>[0], reply: Reply) => reply === "mất mạng" ? route.abort() : route.fulfill(reply);
  await page.route("**/api/v1/auth/session", (route) => route.fulfill({ json: {
    user_id: "aaf55c44-85fa-4e20-9ab0-69b04c48350a", username: "hoa", role, password_change_required: false, csrf_token: "a".repeat(43),
    idle_expires_at: "2027-01-04T05:30:00Z", absolute_expires_at: "2027-01-04T17:00:00Z",
  } }));
  await page.route("**/api/v1/auth/session/activity", (route) => route.fulfill({ status: 204 }));
  await serveTree(page, [rootGroup, groupNode(accounting, "Kế toán")]);
  await serveQuarantine(page);
  await page.route("**/api/v1/agent-groups/*/policy", (route) => route.fulfill({ status: 503, json: { code: "TEMPORARILY_UNAVAILABLE" } }));
  await page.route(/\/api\/v1\/commands(?:\?|$)/, (route) => route.fulfill({ json: { items: [], next_cursor: null } }));
  await page.route("**/api/v1/machines/*/installations/*/last-ingest", (route) => route.fulfill({ json: { last_ingest_at: null } }));
  await page.route(/\/api\/v1\/enrollment-requests(?:\?|$)/, (route) => {
    expect(new URL(route.request().url()).search).toBe(`?machine_id=${machine.machine_id}`);
    return answer(route, server.pending);
  });
  await page.route(/\/api\/v1\/machines(?:\?|$)/, (route) => {
    const { search, searchParams } = new URL(route.request().url());
    server.reads.push(search);
    return route.fulfill({ json: { items: server.list(searchParams), next_cursor: null } });
  });
  await page.route(`**/api/v1/machines/${machine.machine_id}`, (route) => {
    server.details++;
    return route.fulfill({ json: server.detail });
  });
  await page.route(/\/api\/v1\/machines\/[^/]+\/agents\//, (route) => {
    const request = route.request();
    expect(request.method()).toBe("POST");
    expect(request.headers()["x-csrf-token"]).toBe("a".repeat(43));
    const path = new URL(request.url()).pathname.replace(`/api/v1/machines/${machine.machine_id}/agents/`, "");
    server.sent.push({ path, body: request.postDataJSON() });
    return answer(route, server.write(path));
  });
  return server;
}

const row = (page: Page, hostname = "KT-12") => page.getByRole("button", { name: `${hostname} · ID Máy` });
const panel = (page: Page) => page.getByRole("dialog", { name: "KT-12", exact: true });
// Mục Huỷ đăng ký và gỡ của ngăn chi tiết, không phải phần cùng tên trong lịch sử bản cài.
const section = (page: Page) => panel(page).locator("section").filter({ has: page.getByRole("heading", { level: 3, name: "Huỷ đăng ký và gỡ" }) });
const button = (scope: Locator, name: string) => scope.getByRole("button", { name, exact: true });
const unenrollDialog = (page: Page) => page.getByRole("dialog", { name: "Huỷ đăng ký KT-12?" });
const issueDialog = (page: Page) => page.getByRole("dialog", { name: "Lấy mã gỡ cho KT-12" });
const rotateDialog = (page: Page) => page.getByRole("dialog", { name: "Cấp lại bí mật mã gỡ của KT-12?" });
const stays = "Việc này không gỡ phần mềm khỏi Máy: chưa ai gỡ thì nó vẫn còn đó, và khi gỡ xong Máy không báo về được.";

// Chạy axe trên một phần trang và đòi không có lỗi nào ở các mức WCAG 2.1 A và AA.
async function expectAccessible(page: Page, selector: string) {
  await page.addScriptTag({ path: fileURLToPath(import.meta.resolve("axe-core/axe.min.js")) });
  const violations = await page.evaluate(async (target) => {
    const { axe } = window as unknown as { axe: { run: (context: string, options: object) => Promise<{ violations: { id: string; nodes: { html: string }[] }[] }> } };
    const result = await axe.run(target, { runOnly: ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa"] });
    return result.violations.map(({ id, nodes }) => `${id}: ${nodes.map(({ html }) => html).join(" ")}`);
  }, selector);
  expect(violations).toEqual([]);
}

test("huỷ đăng ký bằng bàn phím: nói trước điều gì xảy ra, dòng rời danh sách còn ngăn vẫn mở với kết quả", async ({ page }) => {
  await page.clock.setFixedTime(new Date(now));
  const server = await open(page);
  let done = false;
  server.list = (query) => query.get("lifecycle") === "ended" ? [ended(machine, "unenrolled")] : done ? [other] : [machine, other];
  server.write = () => {
    done = true;
    server.detail = historyOnly(unenrolled);
    return { status: 200, json: { unenrolled_at: unenrollment.unenrolled_at, unenrolled_by: "hoa", reason: unenrollment.reason, existing: false, closed_requests: 1 } };
  };
  await page.goto("/machines");
  await page.getByRole("checkbox", { name: `Chọn KT-12` }).check();
  await row(page).click();
  await expect(section(page)).toContainText("Có thể lấy mã gỡ.");
  const trigger = button(section(page), "Huỷ đăng ký");
  await trigger.focus();
  await page.keyboard.press("Enter");
  const dialog = unenrollDialog(page);
  const reason = dialog.getByLabel("Lý do");
  await expect(reason).toBeFocused();
  await expect(dialog).toHaveAccessibleDescription("KT-12 sẽ thôi gửi dữ liệu và không nhận lệnh, policy nữa. Dữ liệu cũ vẫn tra được. "
    + "Việc này không gỡ phần mềm khỏi Máy. Nếu định gỡ, hãy lấy mã gỡ và gỡ trước: sau khi huỷ, Máy không báo về được là đã gỡ.");
  await expect(dialog).not.toContainText("đang chờ duyệt");
  await expect(dialog).not.toContainText("hiện chưa gỡ được bằng mã");

  await page.keyboard.press("Escape"); // Chỉ đóng hộp, không đóng ngăn.
  await expect(dialog).toHaveCount(0);
  await expect(trigger).toBeFocused();
  await expect(panel(page)).toBeVisible();

  await page.keyboard.press("Enter");
  await page.keyboard.press("Enter"); // Gửi khi chưa ghi lý do.
  await expect(reason).toHaveAccessibleDescription("Hãy ghi lý do.");
  await expect(reason).toBeFocused();
  expect(server.sent).toEqual([]);
  await page.keyboard.type("  chuyển phòng Kinh doanh ");
  await page.keyboard.press("Enter");

  await expect(dialog).toHaveCount(0);
  expect(server.sent).toEqual([{ path: `${machine.agent_id}/unenroll`, body: { reason: "chuyển phòng Kinh doanh" } }]);
  const notice = section(page).getByRole("status");
  await expect(notice).toHaveText("Đã huỷ đăng ký KT-12. Đã đóng 1 yêu cầu cài lại.");
  await expect(notice).toBeFocused();
  await expect(row(page)).toHaveCount(0);
  await expect(row(page, "KT-05")).toBeVisible();
  await expect(page.getByText(/Máy đã rời kết quả hiện tại\./)).toHaveCount(0);
  await expect(page.getByRole("region", { name: "Máy đã chọn" })).toHaveCount(0); // Máy đã huỷ thôi được đánh dấu.
  // Lý do do người dùng nhập chỉ là chữ.
  await expect(section(page)).toContainText(`Đã huỷ đăng ký ở server lúc 09:20 04/01 bởi hoa: chuyển phòng <b>Kinh doanh</b>. ${stays}`);
  await expect(button(section(page), "Huỷ đăng ký")).toHaveCount(0);
  await expect(button(section(page), "Lấy mã gỡ")).toBeEnabled();

  await panel(page).getByRole("button", { name: "Đóng chi tiết Máy" }).click();
  await expect(panel(page)).toHaveCount(0);
  await page.getByLabel("Vòng đời Agent").selectOption("Đã kết thúc");
  await expect(row(page)).toBeVisible();
});

test("hộp Huỷ đăng ký cảnh báo yêu cầu cài lại đang chờ và mở được yêu cầu đó", async ({ page }) => {
  const server = await open(page);
  server.detail = detail({ installations: [{ ...installation, uninstall: uninstall({ code_availability: "unsupported" }) }] });
  const side = (install_id: string) => ({ install_id, hostname: "KT-12", os_version: "Windows 11 Pro", agent_version: "1.4.0", group: { group_id: accounting, name: "Kế toán" } });
  server.pending = { status: 200, json: { next_cursor: null, items: [{
    request_id: "8f09f9c2-1c46-4ec5-adb6-170787d73dff", machine_id: machine.machine_id, status: "pending", created_at: now, expires_at: "2027-01-05T05:00:00Z",
    decided_at: null, conflict_reason: "MACHINE_GUID_CONFLICT", previous: { ...side(installation.install_id), agent_id: machine.agent_id, lifecycle: "active" },
    incoming: { ...side("9f1e2d3c-4b5a-4c7d-8e9f-0a1b2c3d4e5f"), token_id: "1c2d3e4f-5a6b-4c7d-8e9f-0a1b2c3d4e5f" }, issued_agent_id: null, token_failure_reason: null,
  }] } };
  await page.goto("/machines");
  await row(page).click();
  await expect(section(page)).toContainText("Agent bản này chưa gỡ được bằng mã, hãy nâng cấp Agent.");
  const issue = button(section(page), "Lấy mã gỡ");
  await expect(issue).toBeDisabled();
  await expect(issue).toHaveAccessibleDescription("Agent bản này chưa gỡ được bằng mã, hãy nâng cấp Agent.");
  await expect(button(section(page), "Cấp lại bí mật")).toHaveCount(0);

  await button(section(page), "Huỷ đăng ký").click();
  const dialog = unenrollDialog(page);
  await expect(dialog.getByRole("status")).toHaveText("Có một bản cài đang chờ duyệt trên Máy này. Huỷ xong nó có thể tự vào thẳng mà không cần ai duyệt, "
    + "nếu token của nó còn dùng được. Nếu không nhận ra nó, hãy từ chối yêu cầu trước.");
  await expect(dialog).toContainText("KT-12 hiện chưa gỡ được bằng mã, vì Agent bản này chưa biết kiểm mã. Huỷ xong thì muốn gỡ phải đăng ký lại Máy bằng token.");
  await dialog.getByRole("button", { name: "Xem yêu cầu cài lại" }).click();
  await expect(dialog).toHaveCount(0);
  await expect(page.getByRole("heading", { name: "Yêu cầu của Máy đang chọn" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Từ chối" })).toBeVisible();

  // Không đọc được yêu cầu thì nói là chưa biết, và vẫn cho huỷ.
  server.pending = unavailable;
  await page.getByRole("button", { name: "Danh sách Máy" }).click();
  await button(section(page), "Huỷ đăng ký").click();
  await expect(dialog.getByRole("status")).toContainText("Chưa đọc được yêu cầu cài lại của Máy này, nên chưa biết có bản cài nào đang chờ duyệt.");
  await expect(button(dialog, "Huỷ đăng ký")).toBeEnabled();
});

test("lỗi máy chủ và lỗi từ chối đều giữ chữ đã gõ; chỉ lỗi máy chủ mới mời bấm lại", async ({ page }) => {
  await page.clock.setFixedTime(new Date(now));
  const server = await open(page);
  await page.goto("/machines");
  await row(page).click();
  const cases = [
    { name: "Huỷ đăng ký", dialog: unenrollDialog(page), submit: "Huỷ đăng ký", unknown: "Chưa biết đã huỷ đăng ký hay chưa. Bấm Thử lại vẫn an toàn.",
      refused: problem(409, "AGENT_ENDED", { ended_reason: "uninstalled" }), refusal: "Agent đã gỡ, nên không cần huỷ đăng ký nữa." },
    { name: "Lấy mã gỡ", dialog: issueDialog(page), submit: "Lấy mã", unknown: "Chưa nhận được mã. Bấm Thử lại sẽ cấp một mã mới.",
      refused: problem(409, "UNINSTALL_SECRET_LOST"), refusal: "Agent đã báo mất bí mật, nên chưa lấy được mã gỡ." },
    { name: "Cấp lại bí mật", dialog: rotateDialog(page), submit: "Cấp lại bí mật", unknown: "Chưa biết bí mật đã được cấp lại hay chưa. Bấm Thử lại vẫn an toàn.",
      refused: problem(409, "AGENT_ENDED", { ended_reason: "certificate_revoked" }), refusal: "Chứng chỉ của Agent đã bị thu hồi, nên bí mật mới không tới được Máy." },
  ];
  for (const { name, dialog, submit, unknown, refused, refusal } of cases) {
    await test.step(name, async () => {
      server.sent = [];
      const replies: Reply[] = [unavailable, "mất mạng", refused];
      server.write = () => replies.shift()!;
      await button(section(page), name).click();
      const reason = dialog.getByLabel("Lý do");
      await reason.fill("biên bản 12");
      await button(dialog, submit).click();
      const alert = dialog.getByRole("alert");
      await expect(alert).toHaveText(unknown);
      await expect(alert.locator("..")).toBeFocused();
      await expect(reason).toHaveValue("biên bản 12");
      await button(dialog, "Thử lại").click();
      await expect.poll(() => server.sent.length).toBe(2);
      await expect(alert).toHaveText(unknown);
      const before = server.details;
      await button(dialog, "Thử lại").click();
      await expect(alert).toHaveText(refusal);
      await expect(reason).toHaveValue("biên bản 12");
      await expect(button(dialog, "Thử lại")).toHaveCount(0);
      expect(server.sent.map(({ body }) => (body as { reason: string }).reason)).toEqual(["biên bản 12", "biên bản 12", "biên bản 12"]);
      await expect.poll(() => server.details).toBeGreaterThan(before); // Bị từ chối nghĩa là trang đang hiện đã cũ.
      await button(dialog, "Đóng").click();
      await expect(dialog).toHaveCount(0);
      await expect(button(section(page), name)).toBeFocused();
    });
  }
});

test("mã gỡ hiện đúng một lần: chép được, đóng hộp hoặc tải lại trang là không còn ở đâu", async ({ page, context }) => {
  await context.grantPermissions(["clipboard-read", "clipboard-write"]);
  await page.clock.setFixedTime(new Date(now));
  const server = await open(page);
  server.detail = detail({ installations: [{ ...installation, uninstall: uninstall({
    quarantined_files: 3, quarantine_incomplete: true, secret_doubtful_since: "2027-01-03T07:00:00Z",
    rotation: { requested_at: "2027-01-04T03:00:00Z", requested_by_name: "minh", reason: "nghi lộ" },
  }) }] });
  server.write = () => {
    server.detail = detail({ installations: [{ ...installation, uninstall: uninstall({ last_code: code, usable_codes: 1 }) }] });
    return { status: 201, json: { code: exampleCode, issued_at: code.issued_at, expires_at: code.expires_at } };
  };
  const address = `/machines?machine_id=${machine.machine_id}`;
  await page.goto(address);
  await button(section(page), "Lấy mã gỡ").click();
  const dialog = issueDialog(page);
  await expect(dialog).toContainText("KT-12 đang giữ ít nhất 3 tệp cách ly. Gỡ Agent sẽ xoá chúng.");
  await expect(dialog).toContainText("Database được khôi phục lúc 14:00 03/01 và KT-12 chưa nối lại từ đó. Nếu bí mật của Máy đã được cấp lại sau bản sao lưu thì mã này sẽ không đúng.");
  await expect(dialog).toContainText("KT-12 đang chờ nhận bí mật mới. Mã này hết dùng được khi Máy nhận xong.");
  const ttl = dialog.getByLabel("Hạn của mã");
  await expect(ttl).toHaveValue("86400");
  expect(await ttl.locator("option").allInnerTexts()).toEqual(["1 giờ", "4 giờ", "24 giờ", "3 ngày", "7 ngày"]);
  await ttl.selectOption("4 giờ");
  await dialog.getByLabel("Lý do").fill("thanh lý, biên bản 12");
  await button(dialog, "Lấy mã").click();

  const result = dialog.getByRole("group", { name: "Mã gỡ của KT-12" });
  await expect(result).toBeFocused();
  await expect(result.getByText(exampleCode, { exact: true })).toBeVisible();
  await expect(result).toContainText("Chỉ dùng được trên KT-12, tới 09:00 05/01 theo giờ của Máy.");
  await expect(result).toContainText("Đóng hộp này là không xem lại được mã.");
  await expect(dialog.getByRole("textbox")).toHaveCount(0);
  expect(server.sent).toEqual([{ path: `${machine.agent_id}/uninstall-codes`, body: { reason: "thanh lý, biên bản 12", expires_in_seconds: 14_400 } }]);
  await button(dialog, "Chép mã").click();
  await expect(dialog.getByRole("status")).toHaveText("Đã chép mã.");
  expect(await page.evaluate(() => navigator.clipboard.readText())).toBe(exampleCode);

  // Tìm mã ở mọi nơi trình duyệt có thể giữ lại: trang, địa chỉ, lịch sử, cookie, các kho.
  const traces = () => page.evaluate(async () => JSON.stringify([
    document.documentElement.outerHTML, location.href, window.history.state, document.cookie, { ...localStorage }, { ...sessionStorage },
    await indexedDB.databases(), await caches.keys(),
  ]));
  expect(await traces()).toContain(exampleCode); // Phép tìm này thấy được mã khi mã đang hiện.
  await button(dialog, "Đóng").click();
  await expect(dialog).toHaveCount(0);
  await expect(button(section(page), "Lấy mã gỡ")).toBeFocused();
  await expect(section(page)).toContainText("Đã cấp mã gỡ lúc 09:00 04/01, dùng tới 09:00 05/01, chưa có xác nhận đã gỡ.");
  await expect(section(page)).toContainText("Người lấy mã: hoa. Lý do: thanh lý, biên bản 12.");
  expect(await traces()).not.toContain(exampleCode);
  await expect(page).toHaveURL(address);

  // Mở lại hộp là một biểu mẫu trống, không phải mã cũ.
  await button(section(page), "Lấy mã gỡ").click();
  await expect(dialog.getByLabel("Lý do")).toHaveValue("");
  await expect(dialog).not.toContainText(exampleCode);
  await dialog.getByLabel("Lý do").fill("lần hai");
  await button(dialog, "Lấy mã").click();
  await expect(result).toContainText(exampleCode);
  await page.reload();
  await expect(section(page)).toContainText("Đã cấp mã gỡ lúc");
  expect(await traces()).not.toContain(exampleCode);
  expect(server.sent).toHaveLength(2); // Tải lại trang không tự lấy mã.
});

test("trình duyệt không cho chép thì nói cách khác, mã vẫn còn đó", async ({ page }) => {
  const server = await open(page);
  server.write = () => ({ status: 201, json: { code: exampleCode, issued_at: code.issued_at, expires_at: code.expires_at } });
  await page.addInitScript(() => Object.defineProperty(navigator, "clipboard", { value: { writeText: () => Promise.reject(new Error("cấm")) } }));
  await page.goto("/machines");
  await row(page).click();
  await button(section(page), "Lấy mã gỡ").click();
  await issueDialog(page).getByLabel("Lý do").fill("x");
  await page.keyboard.press("Enter");
  await button(issueDialog(page), "Chép mã").click();
  await expect(issueDialog(page).getByRole("status")).toHaveText("Trình duyệt không cho chép. Hãy chọn mã rồi chép tay.");
  await expect(issueDialog(page)).toContainText(exampleCode);
});

test("cấp lại bí mật: nói bao nhiêu mã bị huỷ, chỉ báo đang chờ, rồi tự thấy khi Agent nhận xong", async ({ page }) => {
  await page.clock.install({ time: new Date(now) });
  const server = await open(page);
  const voided = { ...code, status: "voided" as const, voided_at: "2027-01-04T05:00:00Z" };
  const waiting = { requested_at: "2027-01-04T05:00:00Z", requested_by_name: "hoa", reason: "nghi lộ" };
  const show = (item: InstallationUninstall) => { server.detail = detail({ installations: [{ ...installation, uninstall: item }] }); };
  show(uninstall({ last_code: code, usable_codes: 2 }));
  server.write = () => {
    show(uninstall({ last_code: voided, rotation: waiting }));
    return { status: 202, json: { requested_at: waiting.requested_at, requested_by: "hoa", existing: false } };
  };
  await page.goto("/machines");
  await row(page).click();
  await button(section(page), "Cấp lại bí mật").click();
  const dialog = rotateDialog(page);
  await expect(dialog).toContainText("2 mã còn hạn của KT-12 bị huỷ. Tới khi Máy nhận bí mật mới, chúng vẫn có thể gỡ được Máy, và SOC sẽ có cảnh báo mức Cao.");
  await dialog.getByLabel("Lý do").fill("nghi lộ");
  await button(dialog, "Cấp lại bí mật").click();
  await expect(section(page).getByRole("status")).toHaveText("Đã yêu cầu cấp lại bí mật mã gỡ của KT-12.");
  expect(server.sent).toEqual([{ path: `${machine.agent_id}/uninstall-secret/rotate`, body: { reason: "nghi lộ" } }]);
  await expect(section(page)).toContainText("Đang chờ Agent nhận bí mật mới từ 12:00 04/01. Trong lúc chờ, mã gỡ vẫn theo bí mật cũ.");
  await expect(section(page)).toContainText("Mã đã bị huỷ lúc 12:00 04/01, nhưng vẫn gỡ được Máy cho tới khi Máy nhận bí mật mới.");
  await expect(button(section(page), "Lấy mã gỡ")).toBeEnabled(); // Vẫn lấy được mã theo bí mật cũ (Đ6).

  show(uninstall({ last_code: { ...voided, status: "superseded" } }));
  await page.clock.runFor(3_500); // Đang chờ thì hỏi lại sau 3 giây, không phải 30 giây.
  await expect(section(page)).toContainText("Mã không dùng được nữa: Máy đã nhận bí mật mới, trừ khi Máy mất kết nối đúng lúc đổi.");
  await expect(section(page)).not.toContainText("Đang chờ Agent nhận bí mật mới từ");
});

test("bộ lọc Đã kết thúc: Máy chỉ còn lịch sử vẫn mở được ngăn và lấy được mã gỡ", async ({ page }) => {
  await page.clock.setFixedTime(new Date(now));
  const server = await open(page);
  const gone = ended({ ...other, hostname: "KT-09" }, "uninstalled");
  server.list = (query) => query.get("lifecycle") === "ended" ? [ended(machine, "unenrolled"), gone] : [other];
  server.detail = historyOnly(unenrolled);
  await page.goto("/machines");
  await expect(row(page, "KT-05")).toBeVisible();
  await expect(row(page)).toHaveCount(0); // Mặc định chỉ có Máy đang quản lý (Đ5).
  await page.getByLabel("Kết nối").selectOption("Offline");
  await page.getByLabel("Policy", { exact: true }).selectOption("Lỗi");
  await page.getByLabel("Vòng đời Agent").selectOption("Đã kết thúc");
  await expect(row(page)).toBeVisible();
  // Máy đã kết thúc không còn kết nối và policy, nên hai bộ lọc đó được bỏ thay vì cho ra danh sách trống.
  expect(server.reads.at(-1)).toBe("?lifecycle=ended");
  for (const name of ["Kết nối", "Policy"]) {
    await expect(page.getByLabel(name, { exact: true })).toBeDisabled();
    await expect(page.getByLabel(name, { exact: true })).toHaveValue("");
  }
  const line = page.getByRole("row").filter({ has: row(page) });
  await expect(line).toContainText("Đã huỷ đăng ký");
  await expect(line.getByRole("cell").nth(3)).toHaveText("Không còn");
  await expect(line.getByRole("cell").nth(4)).toHaveText("Không còn");
  await expect(page.getByRole("row").filter({ has: row(page, "KT-09") })).toContainText("Đã gỡ");
  await expect(line.getByRole("checkbox")).toBeDisabled();
  await expect(page.getByRole("checkbox", { name: "Chọn mọi Máy đang hiện" })).toBeDisabled();

  await row(page).click();
  await expect(panel(page)).toContainText("Không còn Agent hiện hành");
  await expect(panel(page)).toContainText("Server không theo dõi khu cách ly của Máy này nữa.");
  await expect(section(page)).toContainText("Nói về bản cài gần nhất, đăng ký lúc");
  await expect(section(page)).toContainText(`bởi hoa: chuyển phòng <b>Kinh doanh</b>. ${stays}`);
  await expect(section(page).getByRole("button")).toHaveText(["Lấy mã gỡ"]);
  server.write = () => ({ status: 201, json: { code: exampleCode, issued_at: code.issued_at, expires_at: code.expires_at } });
  await button(section(page), "Lấy mã gỡ").click();
  await issueDialog(page).getByLabel("Lý do").fill("thanh lý");
  await page.keyboard.press("Enter");
  await expect(issueDialog(page)).toContainText(exampleCode);
  expect(server.sent).toEqual([{ path: `${machine.agent_id}/uninstall-codes`, body: { reason: "thanh lý", expires_in_seconds: 86_400 } }]);
  await button(issueDialog(page), "Đóng").click();

  await page.getByLabel("Vòng đời Agent").selectOption("Đang quản lý");
  await expect(page.getByLabel("Kết nối")).toBeEnabled();
  await expect(row(page, "KT-05")).toBeVisible();
});

test("lịch sử bản cài có cùng phần này cho từng bản cài cũ, lấy mã đúng bản cài đó", async ({ page }) => {
  await page.clock.setFixedTime(new Date(now));
  const server = await open(page);
  const lost: MachineInstallation = { ...replaced, agent_id: "1d2c3b4a-5e6f-4a7b-8c9d-0e1f2a3b4c5d", uninstall: uninstall({ code_availability: "lost" }) };
  server.detail = detail({ installations: [installation, replaced, lost] });
  await page.goto("/machines");
  await row(page).click();
  const entry = (agentID: string) => panel(page).locator("details").filter({ hasText: agentID }).filter({ has: page.locator("summary", { hasText: agentID }) });
  await entry(replaced.agent_id).locator("summary").click();
  await expect(entry(replaced.agent_id)).toContainText(`Đã bị thay bằng bản cài mới lúc 08:00 01/01. ${stays}`);
  await expect(entry(replaced.agent_id)).toContainText("Có thể lấy mã gỡ.");
  await entry(replaced.agent_id).getByRole("button", { name: `Lấy mã gỡ của bản cài ${replaced.agent_id}` }).click();
  await issueDialog(page).getByLabel("Lý do").fill("gỡ bản cũ");
  await page.keyboard.press("Enter");
  await expect.poll(() => server.sent).toEqual([{ path: `${replaced.agent_id}/uninstall-codes`, body: { reason: "gỡ bản cũ", expires_in_seconds: 86_400 } }]);
  await button(issueDialog(page), "Thôi").click();

  await entry(lost.agent_id).locator("summary").click();
  const old = entry(lost.agent_id).getByRole("button");
  await expect(old).toHaveText([/^Lấy mã gỡ/]); // Không huỷ đăng ký, không cấp lại bí mật được cho bản cài đã kết thúc.
  await expect(old).toBeDisabled();
  await expect(old).toHaveAccessibleDescription("Không gỡ được bằng mã: Agent đã báo mất bí mật. Hãy lấy mã của bản cài mới.");
  // Bản cài hiện hành đã có mục riêng, nên dòng lịch sử của nó không lặp lại nút.
  await entry(installation.agent_id).locator("summary").click();
  await expect(entry(installation.agent_id).getByRole("button")).toHaveCount(0);
});

test("chứng chỉ đã bị thu hồi thì vẫn huỷ đăng ký được, không cấp lại được bí mật và nói vì sao", async ({ page }) => {
  await page.clock.setFixedTime(new Date(now));
  const server = await open(page);
  const revoked = { ...certificate, revoked_at: "2027-01-04T01:00:00Z" };
  server.detail = detail({ certificate: revoked, installations: [{ ...installation, certificate: revoked, uninstall: uninstall({ code_availability: "lost" }) }] });
  await page.goto("/machines");
  await row(page).click();
  await expect(section(page)).toContainText(`Chứng chỉ đã bị thu hồi lúc 08:00 04/01. ${stays}`);
  await expect(section(page)).toContainText("Không gỡ được bằng mã: Agent đã báo mất bí mật. Đăng ký lại Máy bằng token rồi lấy mã của bản cài mới.");
  await expect(section(page)).toContainText("Không cấp lại được bí mật: chứng chỉ của Agent đã bị thu hồi, nên bí mật mới không tới được Máy.");
  await expect(section(page).getByRole("button")).toHaveText(["Lấy mã gỡ", "Huỷ đăng ký"]);
  await expect(button(section(page), "Lấy mã gỡ")).toBeDisabled();
});

for (const role of ["soc_analyst", "read_only"]) {
  test(`${role} thấy ai huỷ, ai lấy mã và vì sao, nhưng không có nút nào`, async ({ page }) => {
    await page.clock.setFixedTime(new Date(now));
    const server = await open(page, role);
    const rotation = { requested_at: "2027-01-04T03:00:00Z", requested_by_name: "minh", reason: "nghi lộ" };
    server.detail = detail({ installations: [
      { ...installation, uninstall: uninstall({ last_code: { ...code, status: "voided", voided_at: rotation.requested_at }, rotation }) },
      { ...replaced, unenrollment, lifecycle: "uninstalled", replaced_by: null, uninstall: uninstall({ uninstalled_at: "2027-01-04T02:12:00Z", verdict: "expired", used_code_expires_at: "2027-01-03T02:00:00Z", last_code: code }) },
    ] });
    await page.goto("/machines");
    await row(page).click();
    for (const text of [
      "Đã cấp mã gỡ lúc 09:00 04/01, dùng tới 09:00 05/01, chưa có xác nhận đã gỡ.", "Người lấy mã: hoa. Lý do: thanh lý, biên bản 12.",
      "Đang chờ Agent nhận bí mật mới từ 10:00 04/01.", "Người cấp lại: minh. Lý do: nghi lộ.",
    ]) await expect(section(page)).toContainText(text);
    await expect(section(page).getByRole("button")).toHaveCount(0);
    const old = panel(page).locator("details").filter({ has: page.locator("summary", { hasText: replaced.agent_id }) });
    await old.locator("summary").click();
    await expect(old).toContainText("Đã gỡ lúc 09:12 04/01 bằng mã đã hết hạn từ 09:00 03/01.");
    await expect(old).toContainText("Đã huỷ đăng ký ở server lúc 09:20 04/01 bởi hoa: chuyển phòng <b>Kinh doanh</b>.");
    await expect(old).toContainText("Đã cấp mã gỡ lúc 09:00 04/01, dùng tới 09:00 05/01.");
    await expect(old.getByRole("button")).toHaveCount(0);
  });
}

test("ngăn đóng trong lúc hộp còn mở thì kết quả vẫn có chỗ hiện", async ({ page }) => {
  await page.clock.install({ time: new Date(now) });
  const server = await open(page);
  await page.goto("/machines");
  await row(page).click();
  await button(section(page), "Huỷ đăng ký").click();
  await unenrollDialog(page).getByLabel("Lý do").fill("thanh lý");
  server.list = () => [other]; // Người khác vừa huỷ đăng ký Máy này.
  await page.clock.runFor(30_500);
  await expect(panel(page)).toHaveCount(0);
  await expect(unenrollDialog(page).getByLabel("Lý do")).toHaveValue("thanh lý");
  server.write = () => ({ status: 200, json: { unenrolled_at: unenrollment.unenrolled_at, unenrolled_by: "minh", reason: "x", existing: true, closed_requests: 0 } });
  await button(unenrollDialog(page), "Huỷ đăng ký").click();
  await expect(page.getByText("KT-12 đã được minh huỷ đăng ký từ trước, lúc 09:20 04/01.")).toBeFocused();
});

for (const colorScheme of ["light", "dark"] as const) {
  test(`ngăn, ba hộp thoại và mã gỡ đạt axe trên màn hình hẹp, nền ${colorScheme}`, async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await page.emulateMedia({ colorScheme, reducedMotion: "reduce" });
    await page.clock.setFixedTime(new Date(now));
    const server = await open(page);
    server.detail = detail({ installations: [{ ...installation, uninstall: uninstall({ last_code: code, usable_codes: 1, quarantined_files: 3 }) }, replaced] });
    server.write = () => unavailable;
    await page.goto("/machines");
    await row(page).click();
    await expect(section(page)).toContainText("Đã cấp mã gỡ lúc");
    await panel(page).locator("summary").filter({ hasText: replaced.agent_id }).click();
    await expectAccessible(page, "#machine-detail");
    for (const [name, dialog, submit] of [["Huỷ đăng ký", unenrollDialog(page), "Huỷ đăng ký"], ["Cấp lại bí mật", rotateDialog(page), "Cấp lại bí mật"], ["Lấy mã gỡ", issueDialog(page), "Lấy mã"]] as const) {
      await button(section(page), name).click();
      await expect(dialog).toBeVisible();
      await expectAccessible(page, "dialog:modal:not(#machine-detail)");
      await button(dialog, submit).click(); // Lỗi của ô lý do.
      await expect(dialog.getByLabel("Lý do")).toHaveAttribute("aria-invalid", "true");
      await expectAccessible(page, "dialog:modal:not(#machine-detail)");
      await dialog.getByLabel("Lý do").fill("x");
      await button(dialog, submit).click();
      await expect(dialog.getByRole("alert")).toBeVisible();
      await expectAccessible(page, "dialog:modal:not(#machine-detail)");
      if (name !== "Lấy mã gỡ") await page.keyboard.press("Escape");
    }
    server.write = () => ({ status: 201, json: { code: exampleCode, issued_at: code.issued_at, expires_at: code.expires_at } });
    await button(issueDialog(page), "Thử lại").click();
    await expect(issueDialog(page)).toContainText(exampleCode);
    await expectAccessible(page, "dialog:modal:not(#machine-detail)");
    // Mã phải đọc được trọn trên màn hình hẹp, không bị cắt hay phải cuộn ngang.
    expect(await issueDialog(page).evaluate((element) => element.scrollWidth <= element.clientWidth)).toBe(true);
    expect(await page.getByText(exampleCode, { exact: true }).evaluate((element) => element.scrollWidth <= element.clientWidth)).toBe(true);
  });
}

test("bấm hai lần thật nhanh chỉ gửi một yêu cầu", async ({ page }) => {
  const server = await open(page);
  server.write = () => ({ status: 201, json: { code: exampleCode, issued_at: code.issued_at, expires_at: code.expires_at } });
  await page.goto("/machines");
  await row(page).click();
  await button(section(page), "Lấy mã gỡ").click();
  await issueDialog(page).getByLabel("Lý do").fill("thanh lý");
  // Hai lần bấm trong cùng một lượt xử lý của trình duyệt, trước khi nút kịp khoá.
  await button(issueDialog(page), "Lấy mã").evaluate((submit: HTMLButtonElement) => { submit.click(); submit.click(); });
  await expect(issueDialog(page)).toContainText(exampleCode);
  expect(server.sent).toHaveLength(1);
});

test("mã lấy trong lúc Máy chờ bí mật mới: hộp nói mã có thể hết dùng được sớm hơn", async ({ page }) => {
  const server = await open(page);
  server.detail = detail({ installations: [{ ...installation, uninstall: uninstall({ rotation: { requested_at: now, requested_by_name: "hoa", reason: "nghi lộ" } }) }] });
  server.write = () => ({ status: 201, json: { code: exampleCode, issued_at: code.issued_at, expires_at: code.expires_at } });
  await page.goto("/machines");
  await row(page).click();
  await button(section(page), "Lấy mã gỡ").click();
  await issueDialog(page).getByLabel("Lý do").fill("thanh lý");
  await button(issueDialog(page), "Lấy mã").click();
  await expect(issueDialog(page)).toContainText("Mã hết dùng được sớm hơn nếu Máy nhận xong bí mật mới trước giờ đó.");
});

test("Máy gỡ xong lúc đang mở ngăn và đang được đánh dấu: trang chỉ chỗ tìm nó, và thôi đánh dấu", async ({ page }) => {
  await page.clock.setFixedTime(new Date(now));
  const server = await open(page);
  let gone = false;
  server.list = (query) => query.get("lifecycle") === "ended" ? gone ? [ended(machine, "uninstalled")] : [] : gone ? [other] : [machine, other];
  await page.goto("/machines");
  await page.getByRole("checkbox", { name: "Chọn KT-12" }).check();
  await row(page).click();
  await expect(panel(page)).toBeVisible();
  gone = true;
  await page.getByRole("button", { name: "Làm mới" }).click();
  await expect(panel(page)).toHaveCount(0);
  await expect(page.getByText('Máy vừa gỡ hoặc vừa bị huỷ đăng ký nằm ở bộ lọc "Đã kết thúc".')).toBeVisible();
  await expect(page.getByRole("region", { name: "Máy đã chọn" })).toBeVisible(); // Danh sách này không nói Máy đã đi đâu.
  await page.getByLabel("Vòng đời Agent").selectOption("Đã kết thúc");
  await expect(row(page)).toBeVisible();
  await expect(page.getByRole("region", { name: "Máy đã chọn" })).toHaveCount(0);
});

test("Tải thêm khi Máy cuối trang vừa rời danh sách thì đọc lại từ đầu", async ({ page }) => {
  const server = await open(page);
  const cursors: (string | null)[] = [];
  await page.route(/\/api\/v1\/machines(?:\?|$)/, (route) => {
    const cursor = new URL(route.request().url()).searchParams.get("cursor");
    cursors.push(cursor);
    if (cursor) return route.fulfill({ status: 400, json: { code: "INVALID_REQUEST", message: "Fixture", request_id: "fixture" } });
    return route.fulfill({ json: { items: cursors.length > 1 ? [other] : [machine], next_cursor: cursors.length > 1 ? null : "moc-cu" } });
  });
  await page.goto("/machines");
  await expect(row(page)).toBeVisible();
  cursors.splice(0, cursors.length, null);
  await page.getByRole("button", { name: "Tải thêm" }).click();
  await expect(row(page, "KT-05")).toBeVisible();
  await expect(row(page)).toHaveCount(0);
  await expect(page.getByText("Danh sách vừa đổi nên đã tải lại từ đầu.")).toBeVisible();
  await expect(page.getByRole("alert")).toHaveCount(0);
  expect(cursors).toEqual([null, "moc-cu", null]);
  expect(server.sent).toEqual([]);
});

test("bản cài đang chờ vào thẳng ngay sau lần huỷ: lời báo vẫn còn, và không hiện lại khi quay về từ Chờ xác nhận", async ({ page }) => {
  await page.clock.setFixedTime(new Date(now));
  const server = await open(page);
  const next: MachineInstallation = { ...installation, agent_id: "7b1f0c52-3f8e-4a43-9d57-2f6f0a9b1c11", enrolled_at: "2027-01-04T04:59:00Z" };
  server.write = () => {
    server.detail = detail({ agent_id: next.agent_id, installations: [next, unenrolled] });
    return { status: 200, json: { unenrolled_at: unenrollment.unenrolled_at, unenrolled_by: "hoa", reason: unenrollment.reason, existing: false, closed_requests: 1 } };
  };
  await page.goto("/machines");
  await row(page).click();
  await button(section(page), "Huỷ đăng ký").click();
  await unenrollDialog(page).getByLabel("Lý do").fill("chuyển phòng");
  await button(unenrollDialog(page), "Huỷ đăng ký").click();
  const notice = section(page).getByText("Đã huỷ đăng ký KT-12. Đã đóng 1 yêu cầu cài lại.");
  await expect(notice).toBeVisible();
  await expect(notice).toBeFocused();
  await expect(section(page)).toContainText("Có thể lấy mã gỡ."); // Phần dưới nói về bản cài mới.
  await page.route(/\/api\/v1\/enrollment-requests(?:\?|$)/, (route) => route.fulfill({ json: { items: [], next_cursor: null } })); // Mục này đọc của mọi Máy.
  await page.getByRole("button", { name: "Chờ xác nhận" }).click();
  await page.getByRole("button", { name: "Danh sách Máy" }).click();
  await expect(section(page)).toBeVisible();
  await expect(notice).toHaveCount(0);
});
