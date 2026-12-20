import { expect, test } from "@playwright/test";

test("Tình trạng thu thập chỉ làm mới khi tab hiển thị và giữ đúng phạm vi", async ({ page }) => {
  await page.clock.install({ time: new Date("2026-12-20T07:00:00Z") });
  let polls = 0;
  let activity = 0;
  await page.route("**/api/v1/auth/session", (route) => route.fulfill({ json: {
    user_id: "aaf55c44-85fa-4e20-9ab0-69b04c48350a",
    role: "read_only",
    password_change_required: false,
    csrf_token: "a".repeat(43),
    idle_expires_at: "2027-01-01T00:00:00Z",
    absolute_expires_at: "2027-01-01T12:00:00Z",
  } }));
  await page.route("**/api/v1/auth/session/activity", async (route) => {
    activity++;
    await route.fulfill({ status: 204 });
  });
  await page.route("**/api/v1/collection/status", async (route) => {
    polls++;
    await route.fulfill({ json: {
      agent: { status: "no_data" },
      receive_gaps: [{ kind: 2, gaps: String(polls), known_records: "0", unknown_gaps: String(polls) }],
    } });
  });
  await page.goto("/collection");
  await expect(page.getByRole("heading", { name: "Tình trạng thu thập" })).toBeVisible();
  await expect(page.getByText("Chưa có số liệu")).toBeVisible();
  await expect(page.getByText("Chuẩn hoá", { exact: true })).toHaveCount(0);
  const initialPolls = polls; // StrictMode có thể huỷ và gửi lại GET đầu tiên trong dev.
  await page.clock.fastForward(30_000);
  await expect.poll(() => polls).toBe(initialPolls + 1);

  // Trình duyệt thử nhận sự kiện visibilitychange như khi người dùng chuyển tab.
  await page.evaluate(() => {
    Object.defineProperty(document, "visibilityState", { configurable: true, value: "hidden" });
    document.dispatchEvent(new Event("visibilitychange"));
  });
  await page.clock.fastForward(60_000);
  expect(polls).toBe(initialPolls + 1);
  await page.evaluate(() => {
    Object.defineProperty(document, "visibilityState", { configurable: true, value: "visible" });
    document.dispatchEvent(new Event("visibilitychange"));
  });
  await page.clock.fastForward(30_000);
  await expect.poll(() => polls).toBeGreaterThan(initialPolls + 1);
  expect(activity).toBe(0);
});
