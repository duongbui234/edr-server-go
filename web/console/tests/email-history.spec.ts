import { fileURLToPath } from "node:url";
import { expect, test, type Page } from "@playwright/test";

const ruleID = "0d0b7a52-4a2f-4c5e-9a3b-1f6b5c7d8e90";
const deletedRuleID = "7c6a1f0e-2b9d-4a3e-8f11-5d4c3b2a1908";
const alertID = "ab".repeat(32);
const secondAlertID = "cd".repeat(32);

// Một quy tắc đang có, đúng hợp đồng của GET /api/v1/email-rules. Tên đã đổi sau khi các thư dưới được xếp.
const rule = {
  rule_id: ruleID, name: "Trực đêm (mới)", min_severity: 5, group_id: "", sources: ["rule"],
  recipients: ["truc@example.test"], digest_minutes: 5, enabled: true, revision: 3,
  updated_at: "2026-12-28T03:00:00Z", group_name: "", group_deleted: false,
};

// Một dòng đúng hợp đồng của POST /api/v1/email-history/search.
const entry = (change: object = {}) => ({
  entry_id: 7, created_at: "2026-12-28T02:00:00Z", rule_id: ruleID, rule_name: "Trực đêm", recipient: "truc@example.test",
  alert_count: 2, result: "sent", notice: false, error_code: "", finished_at: "2026-12-28T02:05:00Z", top_severity: 5, ...change,
});
const page1 = (entries: object[], token = "") => ({ entries, next_page_token: token, waiting_truncated: false });

// Một mục của dòng đang mở.
const alert = (change: object = {}) => ({
  alert_id: alertID, detection_name: "PowerShell mã hoá", severity_id: 5, hostnames: ["may-01"], closed: false,
  matched_at: "2026-12-28T01:59:00Z", unknown_attempts: 0, error_code: "", notice_group: "", ...change,
});

type Answer = { status?: number; json: object };

// API giả của một phiên. search trả lời lời tìm theo thân gửi lên, item trả lời lời mở một dòng theo URL; hai
// mảng giữ mọi lượt đã gọi.
async function mockAPI(page: Page, role = "administrator") {
  const server = {
    searches: [] as { recipient: string; rule_id: string; result: string; page_token: string }[],
    items: [] as string[],
    ruleReads: 0,
    search: (_: { recipient: string; rule_id: string; result: string; page_token: string }): Answer => ({ json: page1([entry()]) }),
    item: (_: URL): Answer => ({ json: { entry: entry(), alerts: [alert()], next_page_token: "", smtp_code: 0, attempts: 0 } }),
  };
  await page.route("**/api/v1/**", async (route) => {
    const request = route.request();
    const url = new URL(request.url());
    const path = url.pathname;
    if (path === "/api/v1/auth/session") {
      await route.fulfill({ json: {
        user_id: "aaf55c44-85fa-4e20-9ab0-69b04c48350a", role, password_change_required: false,
        csrf_token: "a".repeat(43), idle_expires_at: "2027-01-01T00:00:00Z", absolute_expires_at: "2027-01-01T12:00:00Z",
      } });
    } else if (path === "/api/v1/auth/session/activity") {
      await route.fulfill({ status: 204 });
    } else if (path === "/api/v1/integrations") {
      await route.fulfill({ json: {
        siem: {
          state: "not_configured", last_sent_at: null, last_error_code: "", last_error_at: null, down_since: null,
          pending_messages: 0, oldest_pending_at: null, updated_at: null, stale: false, gaps: [], resend: null,
        },
        smtp: null, ioc_sources: [],
      } });
    } else if (path === "/api/v1/integrations/ioc-sources") {
      await route.fulfill({ json: { sources: [] } });
    } else if (path === "/api/v1/integrations/siem") {
      await route.fulfill({ json: {
        version: 0, host: "", port: 0, min_severity: 0, enabled: false, ca: [], client_certificate: null, secret_readable: true,
      } });
    } else if (path === "/api/v1/email-rules") {
      server.ruleReads++;
      await route.fulfill({ json: {
        rules: [rule], max_rules: 100, pending_matches: 0, oldest_pending_at: null, group_synced_at: null,
        changes_pending: false, undelivered_matches: 0, unevaluated_alerts: 0,
      } });
    } else if (path === "/api/v1/email-history/search" && request.method() === "POST") {
      // Tuyến POST phải mang token chống CSRF, như mọi tuyến ghi.
      expect(request.headers()["x-csrf-token"]).toBe("a".repeat(43));
      const body = request.postDataJSON();
      server.searches.push(body);
      const answer = server.search(body);
      await route.fulfill({ status: answer.status ?? 200, json: answer.json });
    } else if (/^\/api\/v1\/email-history\/\d+$/.test(path)) {
      server.items.push(path + url.search);
      const answer = server.item(url);
      await route.fulfill({ status: answer.status ?? 200, json: answer.json });
    } else {
      await route.fulfill({ status: 404, json: { code: "NOT_FOUND" } });
    }
  });
  return server;
}

const table = (page: Page) => page.getByRole("table", { name: "Lịch sử email" });
const rows = (page: Page) => table(page).locator("tbody > tr");

test("Administrator mở trang từ Tích hợp và thấy mỗi thư cùng kết quả, lý do", async ({ page }) => {
  const server = await mockAPI(page);
  server.search = () => ({ json: page1([
    entry({ entry_id: 12, result: "waiting", finished_at: null, error_code: "RELAY_DENIED" }),
    entry({ entry_id: 11, result: "failed", error_code: "EXPIRED", recipient: "doi@example.test" }),
    entry({ entry_id: 10, result: "possibly_duplicate" }),
    entry({ entry_id: 9, result: "removed", error_code: "RECIPIENT_REMOVED", rule_id: deletedRuleID, rule_name: "Kho cũ" }),
    entry({ entry_id: 8, notice: true, alert_count: 0, top_severity: 0 }),
  ]) });
  await page.goto("/integrations");
  await page.getByRole("link", { name: "Lịch sử email", exact: true }).click();
  await expect(page).toHaveURL("/email-history");
  await expect(page.getByRole("heading", { name: "Lịch sử email", level: 1 })).toBeFocused();

  await expect(rows(page)).toHaveCount(5);
  await expect(rows(page).nth(0)).toContainText("Xếp lúc");
  await expect(rows(page).nth(0)).toContainText("Đang chờ");
  await expect(rows(page).nth(0)).toContainText("Máy chủ không cho chuyển tiếp thư này");
  await expect(rows(page).nth(1)).toContainText("Không gửi được");
  await expect(rows(page).nth(1)).toContainText("Chờ quá 24 giờ mà chưa gửi được");
  await expect(rows(page).nth(1)).toContainText("doi@example.test");
  await expect(rows(page).nth(2)).toContainText("Đã gửi, có thể trùng");
  await expect(rows(page).nth(2)).toContainText("Nghiêm trọng");
  await expect(rows(page).nth(3)).toContainText("Đã gỡ người nhận");
  await expect(rows(page).nth(3)).toContainText("Kho cũ"); // Quy tắc đã xoá vẫn đọc được tên.
  await expect(rows(page).nth(4)).toContainText("Báo nhóm không còn");
  await expect(page.getByRole("status").filter({ hasText: "Đang hiện 5 email" })).toBeVisible();
  // Ô chọn quy tắc dùng tên hiện tại, và gọi quy tắc đã xoá bằng tên trong lịch sử.
  await expect(page.getByLabel("Quy tắc", { exact: true }).locator("option"))
    .toHaveText(["Mọi quy tắc", "Trực đêm (mới)", "Kho cũ (đã xoá)"]);
  expect(server.searches.at(-1)).toEqual({ recipient: "", rule_id: "", result: "", page_token: "" });
});

test("tìm theo người nhận, lọc theo quy tắc và kết quả chỉ bằng bàn phím", async ({ page }) => {
  const server = await mockAPI(page);
  await page.goto("/email-history");
  await expect(rows(page)).toHaveCount(1);

  const recipient = page.getByLabel("Người nhận");
  const before = server.searches.length;
  await recipient.fill("truc");
  await recipient.press("Enter");
  await expect(recipient).toHaveAttribute("aria-invalid", "true");
  await expect(recipient).toHaveAccessibleDescription("Nhập đầy đủ một địa chỉ email.");
  expect(server.searches).toHaveLength(before); // Chưa gửi lời tìm sai khuôn.

  await recipient.fill(" Truc@Example.test ");
  await page.getByLabel("Quy tắc", { exact: true }).selectOption(ruleID);
  await page.getByLabel("Kết quả").selectOption("failed");
  server.search = () => ({ json: page1([]) });
  await recipient.press("Enter");
  await expect(page.getByRole("region", { name: "Danh sách email" })).toContainText("Không có email nào khớp bộ lọc.");
  await expect.poll(() => server.searches.at(-1))
    .toEqual({ recipient: "Truc@Example.test", rule_id: ruleID, result: "failed", page_token: "" });
  expect(page.url()).not.toContain("example.test"); // Địa chỉ không nằm trên URL.

  // Server từ chối địa chỉ thì báo ngay tại ô.
  server.search = () => ({ status: 422, json: { code: "VALIDATION_FAILED", fields: { recipient: "INVALID" } } });
  await recipient.fill("x@example.test");
  await recipient.press("Enter");
  await expect(recipient).toHaveAccessibleDescription("Nhập đầy đủ một địa chỉ email.");
  await expect(recipient).toBeFocused();

  server.search = () => ({ json: page1([entry()]) });
  await page.getByRole("button", { name: "Xoá lọc" }).press("Enter");
  await expect(rows(page)).toHaveCount(1);
  await expect(recipient).toHaveValue("");
  await expect(page.getByLabel("Kết quả")).toHaveValue("");
});

test("mở một dòng bằng bàn phím thấy các cảnh báo có liên kết và tải thêm được", async ({ page }) => {
  const server = await mockAPI(page);
  const failed = entry({ result: "failed", error_code: "RECIPIENT_REJECTED" });
  server.search = () => ({ json: page1([failed, entry({ entry_id: 6, recipient: "doi@example.test" })]) });
  server.item = (url) => url.pathname.endsWith("/6") ? { status: 404, json: { code: "NOT_FOUND" } } : ({ json: url.searchParams.has("page_token")
    ? { entry: failed, alerts: [alert({ alert_id: secondAlertID, detection_name: "Tệp mã độc", closed: true,
      unknown_attempts: 1 })], next_page_token: "", smtp_code: 550, attempts: 0 }
    : { entry: failed, alerts: [alert()], next_page_token: "41", smtp_code: 550, attempts: 0 } });
  await page.goto("/email-history");

  const open = page.getByRole("button", { name: /Chi tiết email tới truc@example\.test, quy tắc Trực đêm/ });
  await expect(open).toHaveAttribute("aria-expanded", "false");
  await open.press("Enter");
  await expect(open).toHaveAttribute("aria-expanded", "true");
  await expect(table(page)).toContainText("Lý do: Máy chủ từ chối người nhận (mã máy chủ thư 550)");
  await expect(page.getByRole("link", { name: "PowerShell mã hoá" })).toHaveAttribute("href", `/alerts/${alertID}`);
  await expect(page.getByRole("list", { name: "Nội dung thư" })).toContainText("may-01");

  await page.getByRole("button", { name: "Tải thêm cảnh báo" }).press("Enter");
  await expect(page.getByRole("link", { name: "Tệp mã độc" })).toHaveAttribute("href", `/alerts/${secondAlertID}`);
  await expect(page.getByRole("list", { name: "Nội dung thư" })).toContainText("đã đóng · 1 lượt không rõ máy chủ thư đã nhận chưa");
  await expect(page.getByRole("button", { name: "Tải thêm cảnh báo" })).toHaveCount(0);
  expect([...new Set(server.items)]).toEqual(["/api/v1/email-history/7", "/api/v1/email-history/7?page_token=41"]);

  await open.press("Enter");
  await expect(open).toHaveAttribute("aria-expanded", "false");
  await expect(page.getByRole("link", { name: "Tệp mã độc" })).toHaveCount(0);

  // Dòng đã bị dọn từ lúc liệt kê.
  await page.getByRole("button", { name: /Chi tiết email tới doi@example\.test/ }).press("Enter");
  await expect(page.getByRole("alert")).toContainText("Không còn email này trong lịch sử.");
});

test("Tải thêm đi tiếp theo mã trang, Làm mới đọc lại từ đầu", async ({ page }) => {
  const server = await mockAPI(page);
  server.search = ({ page_token }) => ({ json: page_token === ""
    ? page1([entry({ entry_id: 3 })], "trang-2")
    : page1([entry({ entry_id: 2, recipient: "doi@example.test" })]) });
  await page.goto("/email-history");
  await expect(rows(page)).toHaveCount(1);
  await page.getByRole("button", { name: "Tải thêm" }).press("Enter");
  await expect(rows(page)).toHaveCount(2);
  const tokens = () => server.searches.map((body) => body.page_token);
  expect([...new Set(tokens())]).toEqual(["", "trang-2"]);
  await expect(page.getByRole("button", { name: "Tải thêm" })).toHaveCount(0);
  await expect(page.getByRole("region", { name: "Danh sách email" })).toBeFocused();

  const before = server.searches.length;
  await page.getByRole("button", { name: "Làm mới" }).click();
  await expect.poll(() => server.searches.length).toBeGreaterThan(before);
  expect(tokens().slice(before)).toEqual([""]); // Chỉ đọc lại trang đầu.
  await expect(rows(page)).toHaveCount(1);
});

test("chưa có email, lỗi rồi thử lại, và còn thư đang chờ chưa hiện", async ({ page }) => {
  const server = await mockAPI(page);
  server.search = () => ({ status: 503, json: { code: "UNAVAILABLE" } });
  await page.goto("/email-history");
  await expect(page.getByRole("alert")).toHaveText("Không lấy được lịch sử email.");
  expect(server.ruleReads).toBe(0);
  server.search = () => ({ json: page1([]) });
  await page.getByRole("button", { name: "Thử lại" }).press("Enter");
  await expect(page.getByRole("region", { name: "Danh sách email" })).toContainText("Chưa có email nào trong 30 ngày");
  await expect(page.getByRole("region", { name: "Danh sách email" })).toBeFocused();

  server.search = () => ({ json: { ...page1([entry({ result: "waiting", finished_at: null })]), waiting_truncated: true } });
  await page.getByRole("button", { name: "Làm mới" }).click();
  await expect(page.getByText("Còn email đang chờ chưa hiện.")).toBeVisible();
});

test("Administrator bị giới hạn nhóm không xem được lịch sử", async ({ page }) => {
  const server = await mockAPI(page);
  server.search = () => ({ status: 403, json: { code: "FORBIDDEN" } });
  await page.goto("/email-history");
  await expect(page.getByRole("alert")).toHaveText("Lịch sử email chỉ dành cho Administrator được quản mọi nhóm Máy.");
  await expect(page.getByRole("table")).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Làm mới" })).toHaveCount(0);
  expect(server.ruleReads).toBe(0);
});

for (const role of ["soc_analyst", "read_only"]) {
  test(`${role} không thấy lối vào và không mở được trang Lịch sử email`, async ({ page }) => {
    const server = await mockAPI(page, role);
    await page.goto("/integrations");
    await expect(page.getByRole("region", { name: "SIEM" })).toBeVisible();
    await expect(page.getByRole("link", { name: "Lịch sử email" })).toHaveCount(0);
    await page.goto("/email-history");
    await expect(page.getByRole("alert")).toHaveText("Bạn không có quyền truy cập trang này.");
    expect(server.searches).toEqual([]);
  });
}

for (const colorScheme of ["light", "dark"] as const) {
  test(`trang Lịch sử email đạt axe trên màn hình hẹp, nền ${colorScheme}`, async ({ page }) => {
    await page.emulateMedia({ colorScheme });
    await page.setViewportSize({ width: 390, height: 844 });
    const server = await mockAPI(page);
    server.search = () => ({ json: page1([entry({ result: "failed", error_code: "EXPIRED" })], "trang-2") });
    await page.goto("/email-history");
    await page.getByRole("button", { name: /Chi tiết email tới/ }).click();
    await expect(page.getByRole("list", { name: "Nội dung thư" })).toBeVisible();
    await page.addScriptTag({ path: fileURLToPath(import.meta.resolve("axe-core/axe.min.js")) });
    const violations = await page.evaluate(async () => {
      const { axe } = window as unknown as { axe: { run: (context: string, options: object) => Promise<{ violations: { id: string; nodes: { html: string }[] }[] }> } };
      const result = await axe.run("#main-content", { runOnly: ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa"] });
      return result.violations.map(({ id, nodes }) => `${id}: ${nodes.map(({ html }) => html).join(" ")}`);
    });
    expect(violations).toEqual([]);
  });
}
