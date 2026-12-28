import { fileURLToPath } from "node:url";
import { expect, test, type Page } from "@playwright/test";

// Mục "Nguồn IoC" của trang Tích hợp (ticket 21, 23 và 26 của Phase 5, 06.22 mục 42). API giả trả đúng khuôn của API Gateway
// (internal/apigateway/integrations_ioc.go).

const collection = "https://taxii.lab/api/collections/91a7b528-80eb-42ed-a74d-c6fbd5a26116/";
const sourceID = "aaf55c44-85fa-4e20-9ab0-69b04c48350a";

// Hai kết nối kia chưa khai: chúng không thuộc test này nhưng nằm cùng thân.
const siem = {
  state: "not_configured", last_sent_at: null, last_error_code: "", last_error_at: null, down_since: null,
  pending_messages: 0, oldest_pending_at: null, updated_at: null, stale: false, gaps: [], resend: null,
};

// Tình trạng của nguồn vừa khai; change ghi đè phần cần thử.
const status = (change: object = {}) => ({
  source_id: sourceID, name: "Nguồn thử", state: "declared", last_ok_at: null, last_attempt_at: null,
  last_error_code: "", last_error_at: null, failing_since: null, indicators: 0, accepted: 0, in_list: 0, dropped: 0,
  skipped: [], held: null, ...change,
});

// Bản kéo đang chờ xác nhận, đúng ví dụ của 06.22 mục 42; change ghi đè phần cần thử.
const pullID = "0d3c7a52-6f0e-4f55-9a1b-2a9c0c0e7b11";
const held = (change: object = {}) => ({
  pull_id: pullID, current: 1191, would_remove: 1188, since: "2026-12-28T19:00:00Z", ...change,
});

// Cấu hình đã lưu của nguồn đó.
const config = (change: object = {}) => ({
  source_id: sourceID, version: 1, name: "Nguồn thử", url: collection, auth_kind: "basic", username: "edr",
  interval_seconds: 3600, validity_days: 90, severity_sha256: 4, severity_sha1: 4, severity_md5: 4, severity_ip: 3,
  max_iocs: 20000, ca: [], has_secret: true, secret_readable: true, ...change,
});

// Trạng thái của API giả: sources là danh sách đang có; mọi thân nhận được ghi lại để test đối chiếu.
type Server = {
  statuses: ReturnType<typeof status>[];
  configs: ReturnType<typeof config>[];
  bodies: unknown[]; // Thân của POST, PUT, enable, disable, pull theo thứ tự.
  calls: string[]; // "METHOD đường dẫn" của mọi lượt gọi tới /integrations/ioc-sources.
  test: object; // Phản hồi của …/test.
  refusal: { status: number; body: object } | null; // Phản hồi cho lượt ghi kế tiếp.
  deleted: { removed_values: number; list_removal_pending: boolean }; // Phản hồi của DELETE.
};

// Dựng API giả cho một phiên của role.
async function mockAPI(page: Page, role: string, initial: Partial<Server> = {}) {
  const server: Server = {
    statuses: [], configs: [], bodies: [], calls: [], refusal: null,
    deleted: { removed_values: 1191, list_removal_pending: false },
    test: {
      error_code: "", indicators: 7, accepted: 5, partial: false,
      skipped: [{ code: "IP_INTERNAL", count: 1 }, { code: "VALUE_TYPE_UNSUPPORTED", count: 1 }],
      examples: [{ object_id: "indicator--00000000-0000-4000-8000-000000000006", code: "IP_INTERNAL" }],
    },
    ...initial,
  };
  await page.route("**/api/v1/**", async (route) => {
    const request = route.request();
    const path = new URL(request.url()).pathname.replace("/api/v1", "");
    const method = request.method();
    if (path === "/auth/session") {
      await route.fulfill({ json: {
        user_id: "bbf55c44-85fa-4e20-9ab0-69b04c48350a", role, password_change_required: false,
        csrf_token: "a".repeat(43), idle_expires_at: "2027-01-01T00:00:00Z", absolute_expires_at: "2027-01-01T12:00:00Z",
      } });
      return;
    }
    if (path === "/auth/session/activity") {
      await route.fulfill({ status: 204 });
      return;
    }
    if (path === "/integrations") {
      await route.fulfill({ json: { siem, smtp: null, ioc_sources: server.statuses } });
      return;
    }
    if (!path.startsWith("/integrations/ioc-sources")) {
      await route.fulfill({ status: 404, json: { code: "NOT_FOUND" } });
      return;
    }
    // DELETE mang version trên query, nên ghi cả query để test đối chiếu.
    server.calls.push(`${method} ${path}${new URL(request.url()).search}`);
    if (method === "GET") {
      await route.fulfill({ json: { sources: server.configs } });
      return;
    }
    if (server.refusal) {
      const { status: code, body } = server.refusal;
      server.refusal = null;
      await route.fulfill({ status: code, json: body });
      return;
    }
    if (method === "DELETE") {
      await new Promise((done) => setTimeout(done, 200)); // Đủ lâu để lượt bấm thứ hai tới khi lượt đầu còn đang chạy.
      server.statuses = [];
      server.configs = [];
      await route.fulfill({ json: server.deleted });
      return;
    }
    if (path.endsWith("/test")) {
      server.statuses = server.statuses.map((item) => ({ ...item, state: "tested" }));
      await route.fulfill({ json: server.test });
      return;
    }
    const body = request.postDataJSON();
    server.bodies.push(body);
    if (path.endsWith("/pull")) {
      await new Promise((done) => setTimeout(done, 200)); // Đủ lâu để lượt bấm thứ hai tới khi lượt đầu còn đang chạy.
      server.statuses = server.statuses.map((item) => ({ ...item, held: null }));
      await route.fulfill({ json: { removed_values: body.accept ? body.would_remove : 0 } });
      return;
    }
    if (path.endsWith("/enable") || path.endsWith("/disable")) {
      server.statuses = server.statuses.map((item) => ({ ...item, state: path.endsWith("/enable") ? "enabled" : "disabled" }));
      server.configs = server.configs.map((item) => ({ ...item, version: item.version + 1 }));
      await route.fulfill({ json: { version: server.configs[0].version } });
      return;
    }
    const moved = method === "PUT" && server.configs[0].url !== body.url;
    const version = method === "PUT" ? server.configs[0].version + 1 : 1;
    server.configs = [config({ name: body.name, url: body.url, auth_kind: body.auth_kind, version })];
    server.statuses = [status({ name: body.name, state: moved ? "declared" : server.statuses[0]?.state ?? "declared" })];
    await route.fulfill({
      status: method === "POST" ? 201 : 200,
      json: { source_id: sourceID, version, disabled_by_change: moved },
    });
  });
  return server;
}

const section = (page: Page) => page.getByRole("region", { name: "Nguồn IoC" });
const item = (page: Page, name = "Nguồn thử") => section(page).getByRole("listitem", { name });

test("khai nguồn, kéo thử, bật rồi tắt", async ({ page }) => {
  const server = await mockAPI(page, "administrator");
  await page.goto("/integrations");
  await expect(section(page).getByText("Chưa có nguồn IoC.")).toBeVisible();

  await section(page).getByRole("button", { name: "Thêm nguồn" }).press("Enter");
  const form = page.getByRole("form", { name: "Nguồn IoC mới" });
  // Mở form thì focus vào ô đầu tiên.
  await expect(form.getByLabel("Tên nguồn")).toBeFocused();
  await form.getByLabel("Tên nguồn").fill("Nguồn thử");
  await form.getByLabel("URL collection TAXII 2.1").fill(collection);
  await form.getByRole("radio", { name: "Tài khoản và mật khẩu" }).check();
  await form.getByLabel("Tên đăng nhập").fill("edr");
  await form.getByLabel("Mật khẩu", { exact: true }).fill("lab-only-secret");
  await form.getByRole("button", { name: "Lưu nguồn" }).click();

  await expect(section(page).getByText("Đã thêm nguồn. Hãy kéo thử rồi bật.")).toBeVisible();
  expect(server.bodies[0]).toEqual({
    name: "Nguồn thử", url: collection, auth_kind: "basic", username: "edr", secret: "lab-only-secret", ca_pem: "",
    interval_seconds: 3600, validity_days: 90, severity_sha256: 4, severity_sha1: 4, severity_md5: 4, severity_ip: 3,
    max_iocs: 20000,
  });
  await expect(page.getByRole("form", { name: "Nguồn IoC mới" })).toHaveCount(0);

  // Chưa kéo thử thì chưa bật được.
  await expect(item(page).getByRole("status").first()).toHaveText("Chưa kéo thử");
  await expect(item(page).getByRole("button", { name: "Bật" })).toBeDisabled();
  await item(page).getByRole("button", { name: "Kéo thử" }).click();
  await expect(item(page).getByText("Đọc được 7 chỉ dấu, sẽ nhận 5 giá trị.")).toBeVisible();
  await item(page).getByText("Ví dụ chỉ dấu bị bỏ").click();
  await expect(item(page).getByText("indicator--00000000-0000-4000-8000-000000000006")).toBeVisible();

  await item(page).getByRole("button", { name: "Bật" }).click();
  await expect(item(page).getByRole("status").first()).toHaveText("Đang bật");
  await item(page).getByRole("button", { name: "Tắt" }).click();
  await expect(item(page).getByRole("status").first()).toHaveText("Đang tắt");
  // Mỗi lượt đổi gửi đúng bản đang thấy.
  expect(server.bodies.slice(1)).toEqual([{ version: 1 }, { version: 2 }]);
});

test("kéo thử hỏng và lời từ chối thành câu", async ({ page }) => {
  const server = await mockAPI(page, "administrator", {
    statuses: [status()], configs: [config()],
    test: { error_code: "TAXII_AUTH_FAILED", indicators: 0, accepted: 0, partial: false, skipped: [], examples: [] },
  });
  await page.goto("/integrations");
  await item(page).getByRole("button", { name: "Kéo thử" }).click();
  await expect(item(page).getByRole("alert")).toHaveText("Sai tài khoản hoặc token");

  server.refusal = { status: 409, body: { code: "IOC_SOURCE_BUSY" } };
  await item(page).getByRole("button", { name: "Kéo thử" }).click();
  await expect(item(page).getByRole("alert")).toHaveText("Nguồn đang bận. Hãy thử lại sau ít phút.");
});

test("sửa nguồn: giữ bí mật, lỗi hiện đúng ô, đổi URL thì báo nguồn sẽ tắt", async ({ page }) => {
  const server = await mockAPI(page, "administrator", { statuses: [status({ state: "enabled" })], configs: [config()] });
  await page.goto("/integrations");
  const edit = item(page).getByRole("button", { name: "Sửa" });
  await edit.click();
  const form = page.getByRole("form", { name: "Sửa nguồn Nguồn thử" });
  await expect(form.getByLabel("Mật khẩu", { exact: true })).toHaveValue("");
  await expect(form.getByText("Đã lưu. Để trống để giữ", { exact: false })).toBeVisible();
  // Huỷ trả focus về nút đã mở form.
  await form.getByRole("button", { name: "Huỷ" }).click();
  await expect(edit).toBeFocused();

  await edit.click();
  // Form đưa focus vào ô đầu tiên chậm một nhịp (setFocus của react-hook-form dùng setTimeout): gõ trước lúc đó thì
  // chữ có thể rơi vào ô tên.
  await expect(form.getByLabel("Tên nguồn")).toBeFocused();
  await form.getByLabel("URL collection TAXII 2.1").fill("https://khac.lab/api/collections/1/");
  await expect(form.getByText("Nguồn sẽ tắt; IoC đang có vẫn dùng tới hạn.", { exact: false })).toBeVisible();

  server.refusal = { status: 422, body: { code: "VALIDATION_FAILED", fields: { secret: "SECRET_REQUIRED" } } };
  await form.getByRole("button", { name: "Lưu nguồn" }).click();
  const secret = form.getByLabel("Mật khẩu", { exact: true });
  await expect(secret).toHaveAttribute("aria-invalid", "true");
  await expect(secret).toBeFocused();

  await secret.fill("lab-only-secret-2");
  await form.getByRole("button", { name: "Lưu nguồn" }).click();
  await expect(section(page).getByText("Đã lưu nguồn. Nguồn đã tắt vì đổi URL: kéo thử rồi bật lại.")).toBeVisible();
  expect(server.bodies.at(-1)).toMatchObject({ version: 1, secret: "lab-only-secret-2" });
  expect(server.bodies.at(-1)).not.toHaveProperty("ca_pem", expect.stringContaining("BEGIN"));
});

test("người khác lưu trước: mở lại form thì thấy bản mới", async ({ page }) => {
  const server = await mockAPI(page, "administrator", { statuses: [status({ state: "enabled" })], configs: [config()] });
  await page.goto("/integrations");
  const edit = item(page).getByRole("button", { name: "Sửa" });
  await edit.click();
  const form = page.getByRole("form", { name: "Sửa nguồn Nguồn thử" });
  await expect(form.getByLabel("Tên đăng nhập")).not.toHaveValue("nguoi-khac");

  // Administrator thứ hai lưu trong lúc form này đang mở.
  server.configs = [config({ username: "nguoi-khac", version: 2 })];
  server.refusal = { status: 409, body: { code: "INTEGRATION_VERSION_CONFLICT" } };
  await form.getByRole("button", { name: "Lưu nguồn" }).click();
  await expect(form.getByText("Nguồn đã được người khác lưu.", { exact: false })).toBeVisible();

  // Làm đúng như câu báo: đóng rồi mở lại. Form phải dựng từ bản 2, lượt lưu sau gửi đúng phiên bản đó.
  await form.getByRole("button", { name: "Huỷ" }).click();
  await edit.click();
  await expect(form.getByLabel("Tên đăng nhập")).toHaveValue("nguoi-khac");
});

const heldSentence = /Chờ xác nhận từ lúc .+: bản kéo sẽ làm mất 1\.188 trong 1\.191 IoC\. Danh sách cũ vẫn được dùng\./;

test("bản kéo chờ xác nhận: Administrator áp, bấm hai lần chỉ gửi một lượt", async ({ page }) => {
  const server = await mockAPI(page, "administrator", {
    statuses: [status({ state: "enabled", held: held() })], configs: [config()],
  });
  await page.goto("/integrations");
  await expect(item(page).getByText(heldSentence)).toBeVisible();
  await expect(item(page).locator("time[datetime='2026-12-28T19:00:00Z']")).toBeVisible();
  const apply = item(page).getByRole("button", { name: "Áp bản kéo" });
  // Trình đọc màn hình nghe được nút này áp cái gì.
  await expect(apply).toHaveAccessibleDescription(heldSentence);

  // Áp là gỡ IoC nên phải hỏi lại; Huỷ không gửi gì và trả tiêu điểm về nút.
  await apply.click();
  const dialog = page.getByRole("dialog", { name: "Áp bản kéo của nguồn Nguồn thử?" });
  await expect(dialog).toHaveAccessibleDescription(/Gỡ 1\.188 trong 1\.191 IoC/);
  await expect(dialog.getByRole("button", { name: "Huỷ" })).toBeFocused();
  await dialog.getByRole("button", { name: "Huỷ" }).click();
  await expect(apply).toBeFocused();
  expect(server.bodies).toEqual([]);

  await apply.click();
  await dialog.getByRole("button", { name: "Gỡ 1.188 IoC" }).dblclick();
  const notice = section(page).getByText("Đã áp bản kéo của nguồn Nguồn thử: gỡ 1.188 IoC.");
  await expect(notice).toBeVisible();
  await expect(notice.locator("..")).toBeFocused(); // Khối chờ biến mất nên focus về câu báo.
  await expect(item(page).getByText(heldSentence)).toHaveCount(0);
  await expect(apply).toHaveCount(0);
  expect(server.bodies).toEqual([{ pull_id: pullID, would_remove: 1188, accept: true }]);
  expect(server.calls.filter((call) => call.startsWith("POST"))).toEqual([`POST /integrations/ioc-sources/${sourceID}/pull`]);
});

test("bản kéo chờ xác nhận: Administrator bỏ, danh sách giữ nguyên", async ({ page }) => {
  const server = await mockAPI(page, "administrator", {
    statuses: [status({ state: "enabled", held: held() })], configs: [config()],
  });
  await page.goto("/integrations");
  await item(page).getByRole("button", { name: "Bỏ", exact: true }).click();
  await expect(section(page).getByText("Đã bỏ bản kéo của nguồn Nguồn thử. Danh sách giữ nguyên.")).toBeVisible();
  await expect(item(page).getByText(heldSentence)).toHaveCount(0);
  expect(server.bodies).toEqual([{ pull_id: pullID, would_remove: 1188, accept: false }]);
});

test("bản kéo chờ đã đổi: hiện số mới, bấm lại mới áp đúng số đó", async ({ page }) => {
  const server = await mockAPI(page, "administrator", {
    statuses: [status({ state: "enabled", held: held() })], configs: [config()],
  });
  await page.goto("/integrations");
  await expect(item(page).getByText(heldSentence)).toBeVisible();

  // Kéo đêm kế đổi số trong lúc trang đang mở.
  server.statuses = [status({ state: "enabled", held: held({ would_remove: 1190 }) })];
  server.refusal = { status: 409, body: { code: "IOC_PULL_CHANGED" } };
  await item(page).getByRole("button", { name: "Áp bản kéo" }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Gỡ 1.188 IoC" }).click();
  await expect(item(page).getByRole("alert")).toHaveText(
    "Bản kéo đang chờ đã đổi. Hãy xem lại tình trạng nguồn trước khi bấm lại.");
  await expect(item(page).getByText("sẽ làm mất 1.190 trong 1.191 IoC", { exact: false })).toBeVisible();

  await item(page).getByRole("button", { name: "Áp bản kéo" }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Gỡ 1.190 IoC" }).click();
  await expect(section(page).getByText("Đã áp bản kéo của nguồn Nguồn thử: gỡ 1.190 IoC.")).toBeVisible();
  await expect(item(page).getByRole("alert")).toHaveCount(0);
  expect(server.bodies).toEqual([{ pull_id: pullID, would_remove: 1190, accept: true }]);
});

// Xoá là gỡ IoC nên phải hỏi lại, nêu số IoC sẽ mất (ticket 26 của Phase 5).
test("xoá nguồn: hỏi lại với số IoC sẽ mất, bấm hai lần chỉ gửi một lượt", async ({ page }) => {
  const server = await mockAPI(page, "administrator", {
    statuses: [status({ state: "enabled", in_list: 1191 })], configs: [config({ version: 3 })],
  });
  await page.goto("/integrations");
  const open = item(page).getByRole("button", { name: "Xoá" });
  await open.click();
  const dialog = page.getByRole("dialog", { name: "Xoá nguồn Nguồn thử?" });
  await expect(dialog).toHaveAccessibleDescription(/^1\.191 IoC .*không còn được đối chiếu.*Cảnh báo đã tạo vẫn còn\.$/);
  // Huỷ không gửi gì và trả tiêu điểm về nút.
  await expect(dialog.getByRole("button", { name: "Huỷ" })).toBeFocused();
  await dialog.getByRole("button", { name: "Huỷ" }).click();
  await expect(open).toBeFocused();
  expect(server.calls.filter((call) => call.startsWith("DELETE"))).toEqual([]);

  await open.click();
  await dialog.getByRole("button", { name: "Xoá nguồn" }).dblclick();
  const notice = section(page).getByText("Đã xoá nguồn Nguồn thử: gỡ 1.191 IoC.");
  await expect(notice).toBeVisible();
  await expect(notice.locator("..")).toBeFocused(); // Nguồn biến mất nên focus về câu báo.
  await expect(section(page).getByText("Chưa có nguồn IoC.")).toBeVisible();
  await expect(dialog).toHaveCount(0);
  expect(server.calls.filter((call) => call.startsWith("DELETE"))).toEqual([
    `DELETE /integrations/ioc-sources/${sourceID}?version=3`,
  ]);
});

test("xoá nguồn lúc bộ phát hiện chưa trả lời: báo danh sách sẽ được gỡ sau", async ({ page }) => {
  await mockAPI(page, "administrator", {
    statuses: [status({ state: "disabled", in_list: 5 })], configs: [config()],
    deleted: { removed_values: 0, list_removal_pending: true },
  });
  await page.goto("/integrations");
  await item(page).getByRole("button", { name: "Xoá" }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Xoá nguồn" }).click();
  await expect(section(page).getByText(
    "Đã xoá nguồn Nguồn thử. Danh sách IoC sẽ được gỡ khi bộ phát hiện trả lời.")).toBeVisible();
});

test("xoá nguồn bị từ chối: nguồn còn nguyên, lượt sau gửi đúng bản mới", async ({ page }) => {
  const server = await mockAPI(page, "administrator", {
    statuses: [status({ state: "enabled" })], configs: [config()],
  });
  await page.goto("/integrations");
  await item(page).getByRole("button", { name: "Xoá" }).click();

  // Administrator thứ hai lưu trong lúc hộp đang mở.
  server.configs = [config({ version: 2 })];
  server.refusal = { status: 409, body: { code: "INTEGRATION_VERSION_CONFLICT" } };
  await page.getByRole("dialog").getByRole("button", { name: "Xoá nguồn" }).click();
  await expect(item(page).getByRole("alert")).toHaveText(
    "Nguồn đã được người khác lưu. Đã tải lại bản mới, hãy làm lại.");
  await expect(page.getByRole("dialog")).toHaveCount(0);

  await item(page).getByRole("button", { name: "Xoá" }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Xoá nguồn" }).click();
  await expect(section(page).getByText("Đã xoá nguồn Nguồn thử", { exact: false })).toBeVisible();
  expect(server.calls.filter((call) => call.startsWith("DELETE")).at(-1)).toBe(
    `DELETE /integrations/ioc-sources/${sourceID}?version=2`);
});

// Số bỏ vì trần nằm ở đúng nguồn, và Administrator sửa được trần của từng nguồn (ticket 25 của Phase 5).
test("số bỏ vì trần hiện ở đúng nguồn, sửa được trần", async ({ page }) => {
  const other = "bbf55c44-85fa-4e20-9ab0-69b04c48350b";
  const server = await mockAPI(page, "administrator", {
    statuses: [
      status({ state: "enabled", accepted: 37000, in_list: 20000, dropped: 17000 }),
      status({ source_id: other, name: "Nguồn nhỏ", state: "enabled", accepted: 1000, in_list: 1000 }),
    ],
    configs: [config()],
  });
  await page.goto("/integrations");
  const count = (name: string, label: string) => item(page, name).getByText(label, { exact: true }).locator("+ dd");
  await expect(count("Nguồn thử", "Trong danh sách")).toHaveText("20.000");
  await expect(count("Nguồn thử", "Bỏ vì trần")).toHaveText("17.000");
  await expect(count("Nguồn nhỏ", "Bỏ vì trần")).toHaveText("0");

  await item(page).getByRole("button", { name: "Sửa" }).click();
  const form = page.getByRole("form", { name: "Sửa nguồn Nguồn thử" });
  await expect(form.getByLabel("Số IoC tối đa")).toHaveValue("20000");
  await form.getByLabel("Số IoC tối đa").fill("5000");
  await form.getByRole("button", { name: "Lưu nguồn" }).click();
  await expect(section(page).getByText("Đã lưu nguồn.", { exact: false })).toBeVisible();
  expect(server.bodies.at(-1)).toMatchObject({ version: 1, max_iocs: 5000 });
});

// Hai vai trò không quản trị thấy tình trạng và số đếm, không có nút và không gọi tuyến cấu hình.
for (const role of ["soc_analyst", "read_only"]) {
  test(`${role} xem tình trạng nguồn mà không sửa được`, async ({ page }) => {
    const server = await mockAPI(page, role, { statuses: [status({
      state: "enabled", last_ok_at: "2026-12-28T03:04:06Z", accepted: 5, last_error_code: "TAXII_SERVER_ERROR",
      last_error_at: "2026-12-28T04:00:00Z", failing_since: "2026-12-28T04:00:00Z",
      skipped: [{ code: "EXPIRED", count: 2 }], held: held(),
    })] });
    await page.goto("/integrations");
    await expect(item(page).getByRole("status")).toHaveText("Đang bật");
    await expect(item(page).getByText("Máy chủ báo lỗi")).toBeVisible();
    await expect(item(page).getByText("đã hết hạn", { exact: false })).toBeVisible();
    await expect(item(page).getByText(heldSentence)).toBeVisible();
    await expect(section(page).getByRole("button")).toHaveCount(0);
    expect(server.calls).toEqual([]);
  });
}

for (const colorScheme of ["light", "dark"] as const) {
  test(`form nguồn IoC đạt axe trên màn hình hẹp, nền ${colorScheme}`, async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await page.emulateMedia({ colorScheme, reducedMotion: "reduce" });
    await mockAPI(page, "administrator", {
      statuses: [status({
        state: "enabled", last_ok_at: "2026-12-28T03:04:06Z", accepted: 5, last_error_code: "DNS_FAILED", held: held(),
      })],
      configs: [config({ ca: [{ subject: "CN=EDR Lab TAXII CA", not_after: "2027-12-28T00:00:00Z" }] })],
    });
    await page.goto("/integrations");
    await item(page).getByRole("button", { name: "Kéo thử" }).click();
    await item(page).getByText("Ví dụ chỉ dấu bị bỏ").click();
    await section(page).getByRole("button", { name: "Thêm nguồn" }).click();
    const form = page.getByRole("form", { name: "Nguồn IoC mới" });
    await form.getByRole("radio", { name: "Token" }).check();
    await form.getByRole("radio", { name: "Dùng CA nội bộ" }).check();
    await form.getByRole("button", { name: "Lưu nguồn" }).click(); // Lỗi của các ô còn trống.
    await expect(form.getByLabel("Tên nguồn")).toHaveAttribute("aria-invalid", "true");
    await page.addScriptTag({ path: fileURLToPath(import.meta.resolve("axe-core/axe.min.js")) });
    const scan = () => page.evaluate(async () => {
      const { axe } = window as unknown as { axe: { run: (context: string, options: object) => Promise<{ violations: { id: string; nodes: { html: string }[] }[] }> } };
      const result = await axe.run("#main-content", { runOnly: ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa"] });
      return result.violations.map(({ id, nodes }) => `${id}: ${nodes.map(({ html }) => html).join(" ")}`);
    });
    expect(await scan()).toEqual([]);
    // Không có gì tràn ngang trên màn hình 390 px.
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);

    // Hộp hỏi lại trước khi xoá cũng phải đạt. Mở sau cùng: mở hộp thì trang phía sau không bấm được nữa.
    await item(page).getByRole("button", { name: "Xoá" }).click();
    await expect(page.getByRole("dialog")).toBeVisible();
    expect(await scan()).toEqual([]);
  });
}
