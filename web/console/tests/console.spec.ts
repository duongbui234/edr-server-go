import { expect, test, type Page } from "@playwright/test";

const account = { username: "fixture-admin", password: "test-admin-password" };
const token = "a".repeat(43);
const refreshedToken = "b".repeat(43);
const cookie = "__Host-edr_session=fixture; Path=/; Secure; HttpOnly; SameSite=Strict";
const clearCookie = `${cookie}; Max-Age=0`;
const emptyMachines = { items: [], next_cursor: null };
const emptyTree = { groups: [], deleted: [] }; // Cây nhóm: trang Máy và Cảnh báo đọc để lấy tên nhóm.
const emptyAlerts = { items: [], next_cursor: null };
const stillActiveNone = { still_active: 0, tallies: [] }; // Số ở đầu trang Cảnh báo, trang mở ngay sau đăng nhập.

function session(csrf_token: string, password_change_required = false) {
  return {
    user_id: "d658c5eb-2fa6-4c6b-b308-567338fa18d4",
    role: "administrator",
    password_change_required,
    csrf_token,
    idle_expires_at: "2027-01-01T00:00:00Z",
    absolute_expires_at: "2027-01-01T12:00:00Z",
  };
}

function problem(code: string, fields?: Record<string, string>) {
  return { code, message: "Chi tiết nội bộ của fixture", request_id: "d6bc1934-1fd5-40d0-ae10-d694006fcd4f", fields };
}

async function fillLogin(page: Page, password = account.password) {
  await page.getByLabel("Tên đăng nhập").fill(account.username);
  await page.getByLabel("Mật khẩu", { exact: true }).fill(password);
  await page.getByRole("button", { name: "Đăng nhập", exact: true }).click();
}

async function openAccount(page: Page) {
  await page.getByRole("button", { name: "Tài khoản · Administrator" }).click();
}

test("đăng nhập, khôi phục phiên với CSRF mới và đăng xuất", async ({ page, context }) => {
  let loggedIn = false;
  await page.route("**/api/v1/**", async (route) => {
    const request = route.request();
    const path = new URL(request.url()).pathname;
    if (path.endsWith("/session")) {
      return loggedIn
        ? route.fulfill({ json: session(refreshedToken) })
        : route.fulfill({ status: 401, json: problem("SESSION_INVALID") });
    }
    if (path.endsWith("/login")) {
      expect(request.method()).toBe("POST");
      expect(request.headers()["x-csrf-token"]).toBeUndefined();
      if (request.postDataJSON().password !== account.password) {
        return route.fulfill({ status: 401, json: problem("LOGIN_DENIED") });
      }
      expect(request.postDataJSON()).toEqual(account);
      loggedIn = true;
      return route.fulfill({ json: session(token), headers: { "set-cookie": cookie } });
    }
    if (path === "/api/v1/machines") return route.fulfill({ json: emptyMachines });
    if (path === "/api/v1/agent-groups/tree") return route.fulfill({ json: emptyTree });
    if (path === "/api/v1/alerts") return route.fulfill({ json: emptyAlerts });
    if (path === "/api/v1/alerts/summary") return route.fulfill({ json: stillActiveNone });
    expect(path).toBe("/api/v1/auth/logout");
    expect(request.method()).toBe("POST");
    expect(request.headers()["x-csrf-token"]).toBe(refreshedToken);
    loggedIn = false;
    return route.fulfill({ status: 204, headers: { "set-cookie": clearCookie } });
  });

  await page.goto("/machines");
  await expect(page).toHaveURL("/login");
  await page.getByRole("button", { name: "Đăng nhập", exact: true }).click();
  await expect(page.getByText("Nhập tên đăng nhập.")).toBeVisible();
  await expect(page.getByLabel("Tên đăng nhập")).toBeFocused();
  await fillLogin(page, "wrong");
  await expect(page.getByRole("alert")).toContainText("Đăng nhập không thành công");
  await expect(page.getByRole("alert")).not.toContainText("Chi tiết nội bộ");
  await fillLogin(page);
  await expect(page).toHaveURL("/machines"); // Trang đang xin lúc chưa có phiên.
  await expect(page.getByRole("heading", { name: "Máy", exact: true })).toBeFocused();
  await page.getByRole("link", { name: "Cảnh báo", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Cảnh báo", exact: true })).toBeFocused();
  await page.getByRole("link", { name: "Máy", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Máy", exact: true })).toBeFocused();
  await expect(page.getByRole("table", { name: "Danh sách Máy" })).toBeVisible();
  expect(await context.cookies()).toEqual(expect.arrayContaining([
    expect.objectContaining({ name: "__Host-edr_session", httpOnly: true, secure: true, sameSite: "Strict" }),
  ]));
  await page.reload();
  await expect(page.getByRole("heading", { name: "Máy", exact: true })).toBeVisible();
  expect(await page.evaluate(() => Object.keys(localStorage))).toEqual([]);
  expect(await page.evaluate(() => Object.keys(sessionStorage))).toEqual([]);

  await openAccount(page);
  await page.getByRole("menuitem", { name: "Đăng xuất" }).click();
  await expect(page).toHaveURL("/login");
  expect(await context.cookies()).toHaveLength(0);
  await page.goto("/machines");
  await expect(page).toHaveURL("/login");
});

test("403 giữ phiên, 401 đưa về đăng nhập", async ({ page }) => {
  let failedLogout = false;
  await page.route("**/api/v1/**", async (route) => {
    const path = new URL(route.request().url()).pathname;
    if (path.endsWith("/session")) return route.fulfill({ json: session(token) });
    if (path === "/api/v1/machines") return route.fulfill({ json: emptyMachines });
    if (path === "/api/v1/agent-groups/tree") return route.fulfill({ json: emptyTree });
    expect(path).toBe("/api/v1/auth/logout");
    expect(route.request().headers()["x-csrf-token"]).toBe(token);
    if (failedLogout) return route.fulfill({ status: 401, json: problem("SESSION_INVALID") });
    failedLogout = true;
    return route.fulfill({ status: 403, json: problem("FORBIDDEN") });
  });

  await page.goto("/machines");
  await openAccount(page);
  await page.getByRole("menuitem", { name: "Đăng xuất" }).click();
  await expect(page.getByRole("alert")).toHaveText("Bạn không có quyền thực hiện thao tác này.");
  await expect(page).toHaveURL("/machines");
  await openAccount(page);
  await page.getByRole("menuitem", { name: "Đăng xuất" }).click();
  await expect(page).toHaveURL("/login");
  await expect(page.getByRole("status")).toHaveText("Phiên đã hết hạn. Vui lòng đăng nhập lại.");
});

test("phiên hạn chế chỉ mở đổi mật khẩu, tải lại yêu cầu đăng nhập", async ({ page }) => {
  let restricted = false;
  let changed = false;
  let attempted = false;
  const newPassword = "ả".repeat(64);
  await page.route("**/api/v1/**", async (route) => {
    const request = route.request();
    const path = new URL(request.url()).pathname;
    if (path.endsWith("/session")) {
      return restricted
        ? route.fulfill({ status: 403, json: problem("PASSWORD_CHANGE_REQUIRED") })
        : route.fulfill({ status: 401, json: problem("SESSION_INVALID") });
    }
    if (path.endsWith("/login")) {
      restricted = !changed;
      expect(request.postDataJSON().password).toBe(changed ? newPassword : account.password);
      return route.fulfill({ json: session(token, restricted) });
    }
    if (path === "/api/v1/machines") return route.fulfill({ json: emptyMachines });
    if (path === "/api/v1/agent-groups/tree") return route.fulfill({ json: emptyTree });
    if (path === "/api/v1/alerts") return route.fulfill({ json: emptyAlerts });
    if (path === "/api/v1/alerts/summary") return route.fulfill({ json: stillActiveNone });
    expect(path).toBe("/api/v1/auth/password/change");
    expect(request.headers()["x-csrf-token"]).toBe(token);
    const body = request.postDataJSON();
    expect(body).toEqual({ current_password: attempted ? account.password : "wrong", new_password: newPassword });
    if (!attempted) {
      attempted = true;
      return route.fulfill({ status: 422, json: problem("VALIDATION_FAILED", { current_password: "INCORRECT" }) });
    }
    changed = true;
    restricted = false;
    return route.fulfill({ status: 204 });
  });

  await page.goto("/login");
  await fillLogin(page);
  await expect(page).toHaveURL("/change-password");
  await expect(page.getByRole("navigation")).toHaveCount(0);
  await page.goto("/machines");
  await expect(page).toHaveURL("/login");
  await expect(page.getByRole("status")).toHaveText("Đăng nhập lại để đổi mật khẩu.");
  await fillLogin(page);
  await expect(page).toHaveURL("/change-password");
  await page.getByLabel("Mật khẩu hiện tại", { exact: true }).fill("wrong");
  await page.getByLabel("Mật khẩu mới", { exact: true }).fill(newPassword);
  await page.getByLabel("Nhập lại mật khẩu mới", { exact: true }).fill("different");
  await page.getByRole("button", { name: "Đổi và đăng nhập lại" }).click();
  await expect(page.getByText("Hai mật khẩu mới chưa khớp.")).toBeVisible();
  await page.getByLabel("Nhập lại mật khẩu mới", { exact: true }).fill(newPassword);
  await page.getByRole("button", { name: "Đổi và đăng nhập lại" }).click();
  await expect(page.getByText("Mật khẩu hiện tại không đúng.")).toBeVisible();
  await page.getByLabel("Mật khẩu hiện tại", { exact: true }).fill(account.password);
  await page.getByRole("button", { name: "Đổi và đăng nhập lại" }).click();
  await expect(page).toHaveURL("/login");
  await expect(page.getByRole("status")).toHaveText("Đã đổi mật khẩu. Vui lòng đăng nhập lại.");
  await fillLogin(page, newPassword);
  await expect(page).toHaveURL("/machines"); // Trang đã xin trước khi phải đổi mật khẩu.
});

// Liên kết trong email mở /alerts/{alert_id}. Người chưa đăng nhập phải tới đúng trang đó sau khi đăng nhập, còn đăng
// xuất và hết phiên giữa chừng thì không được đưa người đăng nhập sau tới trang của người trước.
const linked = "/alerts/6f1c2b1e-7a44-4f0e-9a2c-1d9b8c7a6e55";

test("mở liên kết khi chưa có phiên thì đăng nhập xong, kể cả sau khi đổi mật khẩu, vào đúng trang đó", async ({ page }) => {
  let restricted = false;
  let changed = false;
  await page.route("**/api/v1/**", async (route) => {
    const path = new URL(route.request().url()).pathname;
    if (path.endsWith("/session")) return route.fulfill({ status: 401, json: problem("SESSION_INVALID") });
    if (path.endsWith("/login")) {
      restricted = !changed;
      return route.fulfill({ json: session(token, restricted) });
    }
    if (path.endsWith("/password/change")) {
      changed = true;
      return route.fulfill({ status: 204 });
    }
    return route.fulfill({ status: 404, json: problem("NOT_FOUND") });
  });

  await page.goto(`${linked}?status=new`);
  await expect(page).toHaveURL("/login"); // Đường quay lại không nằm trên URL.
  await fillLogin(page);
  await expect(page).toHaveURL("/change-password");
  await page.getByLabel("Mật khẩu hiện tại", { exact: true }).fill(account.password);
  await page.getByLabel("Mật khẩu mới", { exact: true }).fill("mat-khau-moi-12345");
  await page.getByLabel("Nhập lại mật khẩu mới", { exact: true }).fill("mat-khau-moi-12345");
  await page.getByRole("button", { name: "Đổi và đăng nhập lại" }).click();
  await expect(page).toHaveURL("/login");
  await fillLogin(page, "mat-khau-moi-12345");
  await expect(page).toHaveURL(`${linked}?status=new`);
  expect(await page.evaluate(() => Object.keys(sessionStorage))).toEqual([]); // Đọc một lần rồi xoá.
});

test("đăng xuất và hết phiên giữa chừng không lưu đường quay lại", async ({ page }) => {
  let loggedIn = true;
  let expired = false;
  // Phiên hết hạn từ lúc trình duyệt đã sang trang Máy. Hết hạn ngay khi đặt thì yêu cầu còn đang bay của
  // trang Cảnh báo gặp 401 trước, đưa về đăng nhập và cú bấm không còn liên kết để bấm.
  let expireOnMachines = false;
  await page.route("**/api/v1/**", async (route) => {
    const path = new URL(route.request().url()).pathname;
    if (path.endsWith("/session")) {
      return loggedIn ? route.fulfill({ json: session(token) }) : route.fulfill({ status: 401, json: problem("SESSION_INVALID") });
    }
    if (path.endsWith("/login")) {
      loggedIn = true;
      expired = false;
      expireOnMachines = false;
      return route.fulfill({ json: session(token) });
    }
    if (path.endsWith("/logout")) {
      loggedIn = false;
      return route.fulfill({ status: 204 });
    }
    if (expireOnMachines && new URL(page.url()).pathname === "/machines") expired = true;
    if (expired) return route.fulfill({ status: 401, json: problem("SESSION_INVALID") });
    if (path === "/api/v1/machines") return route.fulfill({ json: emptyMachines });
    if (path === "/api/v1/agent-groups/tree") return route.fulfill({ json: emptyTree });
    if (path === "/api/v1/alerts") return route.fulfill({ json: emptyAlerts });
    if (path === "/api/v1/alerts/summary") return route.fulfill({ json: stillActiveNone });
    return route.fulfill({ status: 404, json: problem("NOT_FOUND") });
  });

  await page.goto("/machines");
  await openAccount(page);
  await page.getByRole("menuitem", { name: "Đăng xuất" }).click();
  await expect(page).toHaveURL("/login");
  await fillLogin(page);
  await expect(page).toHaveURL("/alerts");

  // Phiên hết hạn khi trang đang chạy: người đăng nhập sau đó vào trang Cảnh báo, không phải trang đang xem.
  expireOnMachines = true;
  await page.getByRole("link", { name: "Máy", exact: true }).click();
  await expect(page).toHaveURL("/login");
  expect(await page.evaluate(() => Object.keys(sessionStorage))).toEqual([]);
  await fillLogin(page);
  await expect(page).toHaveURL("/alerts");
});

test("thử lại bootstrap và đổi giao diện bằng bàn phím trên màn hình hẹp", async ({ page }) => {
  let ready = false;
  await page.setViewportSize({ width: 375, height: 812 });
  await page.emulateMedia({ colorScheme: "light" });
  await page.route("**/api/v1/auth/session", (route) => ready
    ? route.fulfill({ status: 401, json: problem("SESSION_INVALID") })
    : route.fulfill({ status: 503, json: problem("TEMPORARILY_UNAVAILABLE") }));

  await page.goto("/login");
  await expect(page.getByRole("alert")).toContainText("Chưa thể kết nối");
  ready = true;
  await page.getByRole("button", { name: "Thử lại" }).click();
  await expect(page.getByRole("heading", { name: "Đăng nhập" })).toBeVisible();
  const toggle = page.getByRole("button", { name: "Chuyển sang giao diện tối" });
  await toggle.focus();
  await toggle.press("Enter");
  await expect(page.locator("html")).toHaveAttribute("data-theme", "dark");
  await page.reload();
  await expect(page.locator("html")).toHaveAttribute("data-theme", "dark");
  await expect(page.getByRole("button", { name: "Chuyển sang giao diện sáng" })).toBeVisible();
});

// Ngăn chi tiết tài khoản (ticket 10): mỗi thao tác gửi đúng tuyến, CSRF và
// thân yêu cầu; lỗi Administrator cuối cùng hiện trong ngăn, không rời trang.
test("quản lý tài khoản từ ngăn chi tiết của màn Người dùng", async ({ page }) => {
  const analyst = {
    user_id: "7b0f4f53-3cb6-4f2e-9d6b-5d1b8f7a1c11",
    username: "analyst1",
    role: "soc_analyst",
    password_change_required: false,
    created_at: "2026-12-01T08:00:00Z",
    manually_locked: false,
    locked_until: null as string | null,
    deleted_at: null as string | null,
  };
  const admin = { ...analyst, user_id: session(token).user_id, username: "fixture-admin", role: "administrator" };
  const calls: string[] = [];
  await page.route("**/api/v1/**", async (route) => {
    const request = route.request();
    const path = new URL(request.url()).pathname;
    if (path.endsWith("/auth/session")) return route.fulfill({ json: session(token) });
    if (path === "/api/v1/users" && request.method() === "GET") {
      return route.fulfill({ json: { items: [admin, analyst], next_cursor: null } });
    }
    expect(request.headers()["x-csrf-token"]).toBe(token);
    calls.push(`${request.method()} ${path} ${request.postData() ?? ""}`.trim());
    if (path.endsWith("/role") && path.includes(admin.user_id)) {
      return route.fulfill({ status: 409, json: problem("LAST_ADMINISTRATOR") });
    }
    if (path.endsWith("/password/reset") && request.postDataJSON().temporary_password === "Temp-Pass-123") {
      return route.fulfill({ status: 422, json: problem("VALIDATION_FAILED", { temporary_password: "PASSWORD_SPECIAL_REQUIRED" }) });
    }
    if (path.endsWith("/lock")) analyst.manually_locked = true;
    if (request.method() === "DELETE") analyst.deleted_at = "2026-12-02T08:00:00Z";
    return route.fulfill({ status: 204 });
  });

  await page.goto("/users");
  // Mỗi dòng tài khoản dẫn tới lịch sử kiểm toán của chính tài khoản đó (06.23 mục 8.7).
  await expect(page.getByRole("link", { name: "Lịch sử kiểm toán của analyst1" }))
    .toHaveAttribute("href", new RegExp(`^/audit\\?object_type=user&object_id=${analyst.user_id}&from=`));
  await page.getByRole("button", { name: "Quản lý analyst1" }).click();
  const panel = page.getByRole("complementary", { name: "analyst1" });
  await panel.getByLabel("Vai trò").selectOption("read_only");
  await panel.getByRole("button", { name: "Lưu vai trò" }).click();
  await expect(page.getByRole("status").first()).toContainText("Đã đổi vai trò của analyst1 thành Read-only");
  await panel.getByRole("button", { name: "Khoá tài khoản" }).click();
  await expect(panel.getByRole("button", { name: "Mở khoá" })).toBeVisible();
  await panel.getByRole("button", { name: "Buộc đăng xuất" }).click();
  await panel.getByLabel("Mật khẩu tạm mới").fill("Temp-Pass-123");
  await panel.getByRole("button", { name: "Đặt lại mật khẩu" }).click();
  await expect(panel.getByText("Mật khẩu cần có ký tự đặc biệt.")).toBeVisible();
  await panel.getByLabel("Mật khẩu tạm mới").fill("Temp-Pass-123!");
  await panel.getByRole("button", { name: "Đặt lại mật khẩu" }).click();
  await panel.getByRole("button", { name: "Xoá tài khoản…" }).click();
  await panel.getByRole("button", { name: "Xác nhận xoá analyst1" }).click();
  await expect(panel.getByText("Tài khoản đã bị xoá")).toBeVisible();

  await page.getByRole("button", { name: "Quản lý fixture-admin" }).click();
  const own = page.getByRole("complementary", { name: "fixture-admin" });
  await expect(own.getByText("Đây là tài khoản của bạn.")).toBeVisible();
  await own.getByLabel("Vai trò").selectOption("read_only");
  await own.getByRole("button", { name: "Lưu vai trò" }).click();
  await expect(own.getByRole("alert")).toContainText("cần ít nhất một Administrator");

  const base = `/api/v1/users/${analyst.user_id}`;
  expect(calls).toEqual([
    `PUT ${base}/role {"role":"read_only"}`,
    `POST ${base}/lock`,
    `POST ${base}/sessions/revoke`,
    `POST ${base}/password/reset {"temporary_password":"Temp-Pass-123"}`,
    `POST ${base}/password/reset {"temporary_password":"Temp-Pass-123!"}`,
    `DELETE ${base}`,
    `PUT /api/v1/users/${admin.user_id}/role {"role":"read_only"}`,
  ]);
});

// Màn Cấu hình bảo mật (ticket 12): gửi đủ cấu hình kèm version, đổi phút sang
// giây, báo lỗi tự chặn IP tại ô CIDR và xử lý xung đột phiên bản.
test("sửa cấu hình bảo mật với version, chặn tự loại IP và xung đột", async ({ page }) => {
  const policy = {
    version: 1, min_password_length: 12, require_uppercase: false, require_lowercase: false,
    require_digit: false, require_special_character: false, max_password_age_days: 0,
    password_history_count: 0, failed_login_limit: 5, temporary_lock_seconds: 900,
    max_concurrent_sessions: 3, idle_timeout_seconds: 1800, absolute_timeout_seconds: 43200,
    allowed_admin_cidrs: ["127.0.0.1/32"],
  };
  const bodies: Record<string, unknown>[] = [];
  await page.route("**/api/v1/**", async (route) => {
    const request = route.request();
    const path = new URL(request.url()).pathname;
    if (path.endsWith("/auth/session")) return route.fulfill({ json: session(token) });
    if (path === "/api/v1/users") return route.fulfill({ json: { items: [], next_cursor: null } });
    expect(path).toBe("/api/v1/security-policy");
    if (request.method() === "GET") return route.fulfill({ json: policy });
    expect(request.headers()["x-csrf-token"]).toBe(token);
    const body = request.postDataJSON();
    bodies.push(body);
    if (bodies.length === 1) return route.fulfill({ status: 409, json: problem("CALLER_IP_EXCLUDED") });
    if (bodies.length === 2) {
      policy.version = 2;
      return route.fulfill({ status: 409, json: problem("POLICY_VERSION_CONFLICT") });
    }
    Object.assign(policy, body, { version: policy.version + 1 });
    return route.fulfill({ json: policy });
  });

  await page.goto("/users");
  await page.getByRole("link", { name: "Cấu hình bảo mật" }).click();
  await expect(page).toHaveURL("/users/security");
  await expect(page.getByRole("link", { name: "Người dùng", exact: true }).first()).toHaveAttribute("aria-current", "page");
  await page.getByLabel("Độ dài tối thiểu (ký tự)").fill("14");
  await page.getByLabel("Có chữ số").check();
  await page.getByLabel("Thời gian khoá tạm (phút)").fill("30");
  await page.getByLabel("Dải IP được phép đăng nhập Console").fill("10.0.0.0/8");
  await page.getByRole("button", { name: "Lưu cấu hình" }).click();
  await expect(page.getByText("không còn chứa địa chỉ IP bạn đang dùng")).toBeVisible();
  await expect(page.getByLabel("Dải IP được phép đăng nhập Console")).toBeFocused();
  await page.getByLabel("Dải IP được phép đăng nhập Console").fill("10.0.0.0/8\n127.0.0.1/32");
  await page.getByRole("button", { name: "Lưu cấu hình" }).click();
  await expect(page.getByRole("alert")).toContainText("người khác thay đổi");
  await page.getByRole("button", { name: "Tải lại cấu hình" }).click();
  await expect(page.getByText("Phiên bản cấu hình 2")).toBeVisible();
  await page.getByLabel("Thời gian khoá tạm (phút)").fill("30");
  await page.getByRole("button", { name: "Lưu cấu hình" }).click();
  await expect(page.getByRole("status")).toHaveText("Đã lưu cấu hình (phiên bản 3).");
  await expect(page.getByLabel("Thời gian khoá tạm (phút)")).toHaveValue("30");

  expect(bodies[0]).toMatchObject({ version: 1, min_password_length: 14, require_digit: true, temporary_lock_seconds: 1800, allowed_admin_cidrs: ["10.0.0.0/8"] });
  expect(bodies[1]).toMatchObject({ version: 1, allowed_admin_cidrs: ["10.0.0.0/8", "127.0.0.1/32"] });
  expect(bodies[2]).toEqual({ ...policy, version: 2 });
});
