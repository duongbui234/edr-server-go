import { expect, test } from "@playwright/test";

test("Console đóng gói đăng nhập và đăng xuất qua API Gateway HTTPS", async ({ page, context, baseURL }) => {
  const { EDR_CONSOLE_TEST_USERNAME: username, EDR_CONSOLE_TEST_PASSWORD: password } = process.env;
  if (!username || !password || !baseURL) {
    throw new Error("Cần đặt EDR_CONSOLE_TEST_USERNAME, EDR_CONSOLE_TEST_PASSWORD và EDR_CONSOLE_BASE_URL.");
  }

  // Chặn mọi tài nguyên ngoài Gateway để kiểm Console có đủ tài nguyên cục bộ.
  const externalRequests: string[] = [];
  const origin = new URL(baseURL).origin;
  await context.route("**/*", (route) => {
    const url = new URL(route.request().url());
    if (url.origin === origin) return route.continue();
    externalRequests.push(url.origin);
    return route.abort();
  });

  await page.goto("/machines");
  await expect(page).toHaveURL("/login");
  await page.getByLabel("Tên đăng nhập").fill(username);
  await page.getByLabel("Mật khẩu", { exact: true }).fill(password);
  const login = page.waitForResponse((response) => response.url() === `${origin}/api/v1/auth/login`);
  await page.getByRole("button", { name: "Đăng nhập", exact: true }).click();
  expect((await login).status()).toBe(200);
  // Trang đã xin lúc chưa có phiên: đăng nhập xong Console vào đúng đó.
  await expect(page).toHaveURL("/machines");
  await expect(page.getByRole("table", { name: "Danh sách Máy" })).toBeVisible();

  const cookie = (await context.cookies()).find((item) => item.name === "__Host-edr_session");
  expect(cookie).toMatchObject({ httpOnly: true, secure: true, sameSite: "Strict", path: "/" });

  await page.reload();
  await expect(page.getByRole("heading", { name: "Máy", exact: true })).toBeVisible();

  // Liên kết trong email mở từ một site khác. Cookie SameSite=Strict không đi theo lượt điều hướng đó, nhưng lời hỏi
  // phiên Console gửi sau đó cùng site nên vẫn kèm: người đang đăng nhập không bị đòi đăng nhập lại (06.19 mục 23).
  await page.route("https://mail.example.test/**", (route) => route.fulfill({
    contentType: "text/html; charset=utf-8", body: `<a href="${origin}/alerts">Mở cảnh báo</a>`,
  }));
  await page.goto("https://mail.example.test/thu");
  await page.getByRole("link", { name: "Mở cảnh báo" }).click();
  await expect(page.getByRole("heading", { name: "Cảnh báo", exact: true })).toBeVisible();
  await expect(page).toHaveURL("/alerts");

  await page.getByRole("button", { name: "Tài khoản · Administrator" }).click();
  const logout = page.waitForResponse((response) => response.url() === `${origin}/api/v1/auth/logout`);
  await page.getByRole("menuitem", { name: "Đăng xuất" }).click();
  expect((await logout).status()).toBe(204);
  await expect(page).toHaveURL("/login");
  expect((await context.cookies()).find((item) => item.name === "__Host-edr_session")).toBeUndefined();
  if (!cookie) throw new Error("Gateway chưa cấp cookie phiên.");
  await context.addCookies([cookie]);
  const expired = await context.request.get("/api/v1/auth/session");
  expect(expired.status()).toBe(401);
  expect(externalRequests).toEqual([]);
});
