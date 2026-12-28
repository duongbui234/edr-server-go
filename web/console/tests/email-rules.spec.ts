import { fileURLToPath } from "node:url";
import { expect, test, type Page, type Request } from "@playwright/test";
import { deletedGroup, groupNode, rootGroup } from "./groups";

// Một quy tắc đúng hợp đồng của GET /api/v1/email-rules.
const rule = {
  rule_id: "0d0b7a52-4a2f-4c5e-9a3b-1f6b5c7d8e90", name: "Trực đêm", min_severity: 5, group_id: "",
  sources: ["rule", "ioc", "endpoint", "system"], recipients: ["truc@example.test", "doi@example.test"],
  digest_minutes: 5, enabled: true, revision: 3, updated_at: "2026-12-28T03:00:00Z", group_name: "", group_deleted: false,
};

// Cây nhóm của ô "Nhóm" trong hộp quy tắc.
const finance = groupNode("5b6f0c1a-3d2e-4f70-9a8b-1c2d3e4f5a6b", "Kế toán");
const tree = { groups: [rootGroup, finance], deleted: [deletedGroup] };

const listBody = (change: object = {}) => ({
  rules: [] as object[], max_rules: 100, pending_matches: 0, oldest_pending_at: null, group_synced_at: null,
  changes_pending: false, undelivered_matches: 0, unevaluated_alerts: 0, ...change,
});

type Answer = { status: number; json?: object };

// API giả của một phiên. list là thân GET hiện tại; write trả lời POST, PUT, DELETE; writes giữ mọi lượt ghi.
async function mockAPI(page: Page, role = "administrator", smtp?: string) {
  const server = {
    list: listBody(),
    reads: 0,
    writes: [] as { method: string; path: string; body: unknown }[],
    write: (_: Request): Answer => ({ status: 201, json: rule }),
    // Thân GET /api/v1/email-history/rule-health.
    health: { status: 200, json: { rules: [] as object[] } } as Answer,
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
    } else if (path === "/api/v1/agent-groups/tree") {
      await route.fulfill({ json: tree });
    } else if (path === "/api/v1/integrations") {
      await route.fulfill({ json: {
        siem: {
          state: "not_configured", last_sent_at: null, last_error_code: "", last_error_at: null, down_since: null,
          pending_messages: 0, oldest_pending_at: null, updated_at: null, stale: false, gaps: [], resend: null,
        },
        smtp: smtp ? { state: smtp } : null, // API Gateway luôn gửi khoá này; thiếu nó thì trang Tích hợp từ chối cả phản hồi.
        ioc_sources: [], // Như trên.
      } });
    } else if (path === "/api/v1/integrations/ioc-sources") {
      await route.fulfill({ json: { sources: [] } });
    } else if (path === "/api/v1/integrations/siem") {
      await route.fulfill({ json: {
        version: 0, host: "", port: 0, min_severity: 0, enabled: false, ca: [], client_certificate: null, secret_readable: true,
      } });
    } else if (path === "/api/v1/email-history/rule-health") {
      await route.fulfill(server.health);
    } else if (path.startsWith("/api/v1/email-rules") && request.method() === "GET") {
      server.reads++;
      await route.fulfill({ json: server.list });
    } else if (path.startsWith("/api/v1/email-rules")) {
      server.writes.push({ method: request.method(), path: path + url.search, body: request.postDataJSON() });
      await route.fulfill(server.write(request));
    } else {
      await route.fulfill({ status: 404, json: { code: "NOT_FOUND" } });
    }
  });
  return server;
}

const dialog = (page: Page) => page.getByRole("dialog");
const table = (page: Page) => page.getByRole("table", { name: "Danh sách quy tắc email" });

test("Administrator mở trang từ Tích hợp, tạo quy tắc và thấy lỗi ngay tại ô địa chỉ", async ({ page }) => {
  const server = await mockAPI(page);
  await page.goto("/integrations");
  await page.getByRole("link", { name: "Quy tắc email", exact: true }).click();
  await expect(page).toHaveURL("/email-rules");
  await expect(page.getByRole("heading", { name: "Quy tắc email", level: 1 })).toBeFocused();
  await expect(table(page)).toContainText("Chưa có quy tắc nào. Cảnh báo chỉ hiện trên Console.");

  await page.getByRole("button", { name: "Thêm quy tắc" }).click();
  await expect(dialog(page)).toBeVisible();
  await dialog(page).getByLabel("Tên quy tắc").fill("Trực đêm");
  const recipients = dialog(page).getByLabel("Người nhận");
  await recipients.fill("truc@example.test\n\nsai-dia-chi");
  await dialog(page).getByRole("button", { name: "Lưu quy tắc" }).click();
  await expect(dialog(page).getByText("Dòng 3 không phải địa chỉ email hợp lệ.")).toBeVisible();
  await expect(recipients).toHaveAttribute("aria-invalid", "true");
  await expect(recipients).toHaveAccessibleDescription(/Dòng 3/);

  await recipients.fill(Array.from({ length: 21 }, (_, i) => `n${i}@example.test`).join("\n"));
  await dialog(page).getByRole("button", { name: "Lưu quy tắc" }).click();
  await expect(dialog(page).getByText("Tối đa 20 địa chỉ; dòng 21 là địa chỉ thứ 21.")).toBeVisible();
  expect(server.writes).toEqual([]);

  // Lỗi do API báo cũng hiện đúng ô và đúng dòng.
  await recipients.fill("truc@example.test\ndoi@example.test");
  server.write = () => ({ status: 400, json: { code: "VALIDATION_FAILED", fields: { "recipients.1": "INVALID" } } });
  await dialog(page).getByRole("button", { name: "Lưu quy tắc" }).click();
  await expect(dialog(page).getByText("Dòng 2 không phải địa chỉ email hợp lệ.")).toBeVisible();

  server.write = () => ({ status: 409, json: { code: "EMAIL_RULE_NAME" } });
  await dialog(page).getByRole("button", { name: "Lưu quy tắc" }).click();
  await expect(dialog(page).getByText("Đã có quy tắc cùng tên.")).toBeVisible();

  server.write = () => ({ status: 201, json: rule });
  server.list = listBody({ rules: [rule] });
  await dialog(page).getByRole("button", { name: "Lưu quy tắc" }).click();
  await expect(dialog(page)).toHaveCount(0);
  await expect(page.getByRole("status").filter({ hasText: "Đã lưu quy tắc Trực đêm." })).toBeVisible();
  await expect(page.getByRole("button", { name: "Thêm quy tắc" })).toBeFocused();
  await expect(table(page).getByRole("row", { name: /Trực đêm/ })).toContainText("Nghiêm trọng");
  await expect(table(page).getByRole("row", { name: /Trực đêm/ })).toContainText("Mọi nhóm");
  await expect(table(page).getByRole("row", { name: /Trực đêm/ })).toContainText("Mọi nguồn");
  expect(server.writes.at(-1)).toEqual({ method: "POST", path: "/api/v1/email-rules", body: {
    name: "Trực đêm", min_severity: 5, group_id: "", sources: ["rule", "ioc", "endpoint", "system"],
    recipients: ["truc@example.test", "doi@example.test"], digest_minutes: 5, enabled: true,
  } });
});

test("sửa gặp bản đã cũ thì báo và tải lại; tắt và xoá nói rõ email đã xếp vẫn đi", async ({ page }) => {
  const server = await mockAPI(page);
  server.list = listBody({ rules: [rule], changes_pending: true });
  await page.goto("/email-rules");

  await page.getByRole("button", { name: "Sửa Trực đêm" }).click();
  await expect(dialog(page).getByLabel("Người nhận")).toHaveValue("truc@example.test\ndoi@example.test");
  await expect(dialog(page)).toContainText("Gỡ người nhận chưa có hiệu lực");
  server.write = () => ({ status: 409, json: { code: "VERSION_CONFLICT" } });
  const reads = server.reads;
  await dialog(page).getByRole("button", { name: "Lưu quy tắc" }).click();
  await expect(dialog(page)).toHaveCount(0);
  await expect(page.getByRole("alert")).toContainText("Quy tắc đã được người khác lưu.");
  await expect.poll(() => server.reads).toBeGreaterThan(reads);
  expect(server.writes.at(-1)?.body).toMatchObject({ revision: 3, enabled: true });

  await page.getByRole("button", { name: "Tắt Trực đêm" }).click();
  await expect(dialog(page)).toContainText("Email đã xếp trước lúc này vẫn được gửi tới người nhận hiện tại.");
  await expect(dialog(page)).toContainText("Gỡ người nhận chưa có hiệu lực cho tới khi đường sang bên gửi email thông.");
  server.write = () => ({ status: 200, json: { ...rule, enabled: false, revision: 4 } });
  server.list = listBody({ rules: [{ ...rule, enabled: false, revision: 4 }] });
  await dialog(page).getByRole("button", { name: "Tắt quy tắc" }).click();
  await expect(table(page).getByRole("row", { name: /Trực đêm/ })).toContainText("Đã tắt");
  expect(server.writes.at(-1)).toMatchObject({ method: "PUT", body: { enabled: false, revision: 3, recipients: rule.recipients } });

  await page.getByRole("button", { name: "Bật Trực đêm" }).click();
  await expect.poll(() => server.writes.at(-1)?.body).toMatchObject({ enabled: true, revision: 4 });

  await page.getByRole("button", { name: "Xoá Trực đêm" }).click();
  server.write = () => ({ status: 204 });
  server.list = listBody();
  await dialog(page).getByRole("button", { name: "Xoá quy tắc" }).click();
  await expect(table(page)).toContainText("Chưa có quy tắc nào.");
  await expect(page.getByRole("heading", { name: "Quy tắc email", level: 1 })).toBeFocused();
  expect(server.writes.at(-1)).toMatchObject({ method: "DELETE", path: `/api/v1/email-rules/${rule.rule_id}?revision=4` });
});

test("quy tắc đặt được cho một nhóm; nhóm không chọn được thì báo ngay tại ô", async ({ page }) => {
  const server = await mockAPI(page);
  await page.goto("/email-rules");
  await page.getByRole("button", { name: "Thêm quy tắc" }).click();
  await dialog(page).getByLabel("Tên quy tắc").fill("Kế toán");
  await dialog(page).getByLabel("Người nhận").fill("ketoan@example.test");
  const group = dialog(page).getByLabel("Nhóm", { exact: true });
  await expect(group).toHaveValue(""); // Mặc định là mọi nhóm.
  await expect(group).toHaveAccessibleDescription(/gồm cả nhóm con/);
  await group.selectOption(finance.group_id);

  server.write = () => ({ status: 409, json: { code: "GROUP_UNKNOWN" } });
  await dialog(page).getByRole("button", { name: "Lưu quy tắc" }).click();
  await expect(group).toHaveAttribute("aria-invalid", "true");
  await expect(group).toHaveAccessibleDescription(/Chưa chọn được nhóm này/);
  await expect(group).toBeFocused();

  const saved = { ...rule, name: "Kế toán", group_id: finance.group_id, group_name: "Kế toán" };
  server.write = () => ({ status: 201, json: saved });
  // Cây nhóm cũ hơn một phút so với lúc đọc danh sách thì trang nói, vì quy tắc theo nhóm đang xét trên cây đó.
  server.list = listBody({ rules: [saved], group_synced_at: "2020-01-01T00:00:00Z" });
  await dialog(page).getByRole("button", { name: "Lưu quy tắc" }).click();
  await expect(dialog(page)).toHaveCount(0);
  expect(server.writes.at(-1)?.body).toMatchObject({ name: "Kế toán", group_id: finance.group_id });
  await expect(table(page).getByRole("row", { name: /Kế toán/ })).toContainText("Kế toán");
  await expect(page.getByRole("status", { name: "Tình trạng gửi email" })).toContainText("Cây nhóm cập nhật lúc");

  await page.getByRole("button", { name: "Sửa Kế toán" }).click();
  await expect(dialog(page).getByLabel("Nhóm", { exact: true })).toHaveValue(finance.group_id);
});

test("sửa quy tắc có nhóm đã xoá vẫn giữ và gọi tên nhóm đó, đổi được sang mọi nhóm", async ({ page }) => {
  const server = await mockAPI(page);
  const orphan = { ...rule, group_id: deletedGroup.group_id, group_name: deletedGroup.name, group_deleted: true };
  server.list = listBody({ rules: [orphan], group_synced_at: new Date().toISOString() });
  server.write = () => ({ status: 200, json: { ...rule, revision: 4 } });
  await page.goto("/email-rules");
  await page.getByRole("button", { name: "Sửa Trực đêm" }).click();
  const group = dialog(page).getByLabel("Nhóm", { exact: true });
  await expect(group).toHaveValue(deletedGroup.group_id);
  await expect(group.locator("option:checked")).toHaveText("Kho cũ (đã xoá)");
  await group.selectOption("");
  await dialog(page).getByRole("button", { name: "Lưu quy tắc" }).click();
  await expect(dialog(page)).toHaveCount(0);
  expect(server.writes.at(-1)?.body).toMatchObject({ group_id: "", revision: 3 });
});

test("banner nói khi email chưa đi được và khi nhóm của quy tắc đã xoá", async ({ page }) => {
  const server = await mockAPI(page, "administrator", "disabled");
  server.list = listBody({
    rules: [{ ...rule, group_id: "7c6a1f0e-2b9d-4a3e-8f11-5d4c3b2a1908", group_name: "Kho", group_deleted: true }],
    pending_matches: 4, oldest_pending_at: "2020-01-01T00:00:00Z", undelivered_matches: 2, unevaluated_alerts: 1,
  });
  await page.goto("/email-rules");
  const banners = page.getByRole("status", { name: "Tình trạng gửi email" });
  await expect(banners).toContainText("Máy chủ email đang tắt. Email đang chờ và bị bỏ sau 24 giờ.");
  await expect(banners).toContainText("4 cảnh báo đã khớp đang chờ chuyển đi gửi");
  await expect(banners).toContainText("2 cảnh báo đã khớp không chuyển đi gửi được.");
  await expect(banners).toContainText("1 cảnh báo chưa xét được quy tắc.");
  await expect(table(page)).toContainText("Nhóm đã xoá, quy tắc không còn khớp cảnh báo mới");
});

test("mỗi quy tắc hiện tình trạng gửi 24 giờ qua, đọc không được thì ghi không rõ", async ({ page }) => {
  const server = await mockAPI(page);
  const quiet = { ...rule, rule_id: finance.group_id, name: "Yên ổn" };
  server.list = listBody({ rules: [rule, quiet] });
  server.health = { status: 200, json: { rules: [
    { rule_id: rule.rule_id, waiting: 1, failed_24h: 2, rejected_recipients_24h: 1, last_sent_at: null },
  ] } };
  await page.goto("/email-rules");
  await expect(table(page).getByRole("row", { name: /Trực đêm/ })).toContainText("2 email không gửi được1 địa chỉ bị từ chối");
  await expect(table(page).getByRole("row", { name: /Yên ổn/ })).toContainText("Không có lỗi");

  server.health = { status: 503, json: { code: "UNAVAILABLE" } };
  await page.reload();
  await expect(table(page).getByRole("row", { name: /Trực đêm/ })).toContainText("không rõ");

  await page.getByRole("link", { name: "Lịch sử email" }).click();
  await expect(page).toHaveURL("/email-history");
});

for (const role of ["soc_analyst", "read_only"]) {
  test(`${role} không thấy lối vào và không mở được trang Quy tắc email`, async ({ page }) => {
    const server = await mockAPI(page, role);
    await page.goto("/integrations");
    await expect(page.getByRole("region", { name: "SIEM" })).toBeVisible();
    await expect(page.getByRole("link", { name: "Quy tắc email" })).toHaveCount(0);
    await page.goto("/email-rules");
    await expect(page.getByRole("alert")).toHaveText("Bạn không có quyền truy cập trang này.");
    expect(server.reads).toBe(0);
  });
}

for (const colorScheme of ["light", "dark"] as const) {
  test(`trang và hộp Quy tắc email đạt axe trên màn hình hẹp, nền ${colorScheme}`, async ({ page }) => {
    await page.emulateMedia({ colorScheme });
    await page.setViewportSize({ width: 390, height: 844 });
    const server = await mockAPI(page, "administrator", "not_configured");
    server.list = listBody({ rules: [rule] });
    await page.goto("/email-rules");
    await expect(table(page)).toBeVisible();
    await page.addScriptTag({ path: fileURLToPath(import.meta.resolve("axe-core/axe.min.js")) });
    const violations = () => page.evaluate(async () => {
      const { axe } = window as unknown as { axe: { run: (context: string, options: object) => Promise<{ violations: { id: string; nodes: { html: string }[] }[] }> } };
      const result = await axe.run("#main-content", { runOnly: ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa"] });
      return result.violations.map(({ id, nodes }) => `${id}: ${nodes.map(({ html }) => html).join(" ")}`);
    });
    expect(await violations()).toEqual([]);
    await page.getByRole("button", { name: "Sửa Trực đêm" }).click();
    await expect(dialog(page)).toBeVisible();
    expect(await violations()).toEqual([]);
  });
}
