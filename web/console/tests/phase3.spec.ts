import { randomUUID } from "node:crypto";
import { expect, test } from "@playwright/test";

// Các ca Web Console của Phase 3 trên lab thật. Chạy qua make lab-console, sau phase2.spec.ts.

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
  await expect(page).toHaveURL("/machines");
  const session = await (await context.request.get("/api/v1/auth/session")).json();
  const headers = { Origin: origin, "X-CSRF-Token": session.csrf_token as string };
  try {
    const created = await context.request.post("/api/v1/users", { headers, data: {
      username: "p3-khoa-tam", role: "read_only", temporary_password: `tam-${randomUUID()}`,
    } });
    expect(created.status()).toBe(201);
    const userID = (await created.json()).user_id as string;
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

    await page.getByRole("link", { name: "Cảnh báo", exact: true }).click();
    // Dòng của đúng tài khoản này: cột Thực thể hiện user_id.
    const row = page.getByRole("region", { name: "Danh sách cảnh báo" }).getByRole("row").filter({ hasText: userID });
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
