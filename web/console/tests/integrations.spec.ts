import { expect, test, type Page } from "@playwright/test";

// Thân GET /api/v1/integrations khi chưa ai khai SIEM, đúng hợp đồng của API Gateway.
const notConfigured = { siem: {
  state: "not_configured", last_sent_at: null, last_error_code: "", last_error_at: null, pending_messages: 0,
  oldest_pending_at: null, updated_at: null, gaps: [], resend: null,
} };

// Dựng API giả cho một phiên của role. available quyết định GET /integrations trả thân hay 503, và có thể trả
// Promise để test giữ phản hồi lại; mọi đường dẫn khác ngoài phiên trả 404, đủ cho test vì test không đọc
// chúng. Trả số lần trang báo người dùng đang thao tác.
async function mockAPI(page: Page, role: string, available: () => boolean | Promise<boolean>) {
  const calls = { activity: 0 };
  await page.route("**/api/v1/**", async (route) => {
    const path = new URL(route.request().url()).pathname;
    if (path === "/api/v1/auth/session") {
      await route.fulfill({ json: {
        user_id: "aaf55c44-85fa-4e20-9ab0-69b04c48350a", role, password_change_required: false,
        csrf_token: "a".repeat(43), idle_expires_at: "2027-01-01T00:00:00Z", absolute_expires_at: "2027-01-01T12:00:00Z",
      } });
    } else if (path === "/api/v1/auth/session/activity") {
      calls.activity++;
      await route.fulfill({ status: 204 });
    } else if (path === "/api/v1/integrations") {
      if (await available()) await route.fulfill({ json: notConfigured });
      else await route.fulfill({ status: 503, json: { code: "TEMPORARILY_UNAVAILABLE" } });
    } else {
      await route.fulfill({ status: 404, json: { code: "NOT_FOUND" } });
    }
  });
  return calls;
}

// Cả ba vai trò thấy mục điều hướng, mở trang bằng bàn phím và đọc được "Chưa khai SIEM".
for (const role of ["administrator", "soc_analyst", "read_only"]) {
  test(`Trang Tích hợp báo chưa khai SIEM cho ${role}`, async ({ page }) => {
    const calls = await mockAPI(page, role, () => true);
    await page.goto("/collection");
    const link = page.getByRole("navigation", { name: "Điều hướng chính" }).getByRole("link", { name: "Tích hợp", exact: true });
    await link.focus();
    await page.keyboard.press("Enter");
    await expect(page).toHaveURL("/integrations");
    // Đổi trang thì focus về tiêu đề, để người dùng bàn phím biết mình đang ở đâu.
    await expect(page.getByRole("heading", { name: "Tích hợp", level: 1 })).toBeFocused();
    await expect(page.getByRole("region", { name: "SIEM" }).getByText("Chưa khai SIEM")).toBeVisible();
    await expect(link).toHaveAttribute("aria-current", "page");
    expect(calls.activity).toBe(0); // Chỉ xem thì phiên không được gia hạn.
  });
}

// Integration Service dừng: trang nói không lấy được tình trạng, nút thử lại dùng được bằng bàn phím,
// và các mục khác của Console vẫn mở được.
test("Trang Tích hợp báo không lấy được tình trạng và thử lại được", async ({ page }) => {
  // Câu trả lời cho lượt hỏi kế tiếp; false là dịch vụ đang dừng.
  let answer = Promise.resolve(false);
  const calls = await mockAPI(page, "read_only", () => answer);
  await page.goto("/integrations");
  const alert = page.getByRole("alert");
  await expect(alert).toHaveText("Không lấy được tình trạng tích hợp.");
  await expect(page.getByRole("region", { name: "SIEM" })).toHaveCount(0);

  // Giữ phản hồi của lượt thử lại để nhìn được lúc đang tải.
  let reply!: (up: boolean) => void;
  answer = new Promise((resolve) => { reply = resolve; });
  const retry = page.getByRole("button", { name: "Thử lại" });
  await retry.focus();
  await page.keyboard.press("Enter");
  // Đang tải: thông báo và nút còn đó, focus không rơi mất.
  await expect(retry).toHaveAttribute("aria-busy", "true");
  await expect(retry).toBeFocused();
  await expect(alert).toHaveText("Không lấy được tình trạng tích hợp.");
  await expect.poll(() => calls.activity).toBe(1);
  reply(false);
  await expect(retry).toHaveAttribute("aria-busy", "false");
  await expect(retry).toBeFocused();

  answer = Promise.resolve(true);
  await page.keyboard.press("Enter");
  await expect(page.getByRole("region", { name: "SIEM" }).getByText("Chưa khai SIEM")).toBeVisible();
  await expect(alert).toHaveCount(0);
  await expect(page.getByRole("heading", { name: "Tích hợp", level: 1 })).toBeFocused();

  await page.getByRole("link", { name: "Tình trạng thu thập", exact: true }).click();
  await expect(page).toHaveURL("/collection");
});
