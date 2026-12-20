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

test("Chặng Agent hiện bản ghi, byte và tuổi chờ theo Status cho phiên giới hạn nhóm", async ({ page }) => {
  await page.route("**/api/v1/auth/session", (route) => route.fulfill({ json: {
    user_id: "aaf55c44-85fa-4e20-9ab0-69b04c48350a",
    role: "read_only",
    password_change_required: false,
    csrf_token: "a".repeat(43),
    idle_expires_at: "2027-01-01T00:00:00Z",
    absolute_expires_at: "2027-01-01T12:00:00Z",
  } }));
  // Phiên giới hạn nhóm: Gateway chỉ trả chặng Agent và khoảng thiếu của nhóm.
  await page.route("**/api/v1/collection/status", (route) => route.fulfill({ json: {
    agent: {
      status: "slow",
      pending: "9",
      pending_payload_bytes: "1050",
      oldest_age_ms: "61000",
      sampled_at: "2026-12-20T06:59:30Z",
      errors: [],
      delivery_failures: [],
    },
    receive_gaps: [],
  } }));
  await page.goto("/collection");
  const agent = page.getByRole("region", { name: "Agent" });
  await expect(agent.getByText("Chậm")).toBeVisible();
  await expect(agent.getByText("9 bản ghi")).toBeVisible();
  await expect(agent.getByText("Byte payload chờ gửi")).toBeVisible();
  await expect(agent.getByText("1.050 byte")).toBeVisible();
  await expect(agent.getByText("61 giây")).toBeVisible();
  await expect(page.getByText("Chuẩn hoá", { exact: true })).toHaveCount(0);
});

// Người dùng chốt 20/12/2026 (LLD 9.1 mục 5.2): bản cài có Status quá 90 giây ra khỏi tổng của chặng Agent,
// Console hiện số bản cài bị bỏ. Khi mọi bản cài đều đã ngừng gửi, chặng là no_data nhưng số này vẫn phải hiện.
test("Chặng Agent hiện số bản cài ngừng gửi Status kể cả khi chưa có số liệu", async ({ page }) => {
  await page.route("**/api/v1/auth/session", (route) => route.fulfill({ json: {
    user_id: "aaf55c44-85fa-4e20-9ab0-69b04c48350a",
    role: "read_only",
    password_change_required: false,
    csrf_token: "a".repeat(43),
    idle_expires_at: "2027-01-01T00:00:00Z",
    absolute_expires_at: "2027-01-01T12:00:00Z",
  } }));
  await page.route("**/api/v1/collection/status", (route) => route.fulfill({ json: {
    agent: { status: "no_data", stale_installations: "3" },
    receive_gaps: [
      { kind: 1, gaps: "1", known_records: "7", unknown_gaps: "0" },
      { kind: 3, gaps: "2", known_records: "0", unknown_gaps: "2" },
    ],
  } }));
  await page.goto("/collection");
  const agent = page.getByRole("region", { name: "Agent" });
  await expect(agent.getByText("Chưa có số liệu")).toBeVisible();
  await expect(agent.getByText("Bản cài ngừng gửi Status quá 90 giây (không tính vào tổng): 3")).toBeVisible();
  // Cùng cụm từ của spec câu chuyện 18 như chi tiết Máy.
  await expect(agent.getByText(/^Dữ liệu đã bị bỏ · 1 khoảng · 7 bản ghi đã xác định/)).toBeVisible();
  await expect(agent.getByText(/^Cần đối soát vì dữ liệu có thể còn trong kho · 2 khoảng/)).toBeVisible();
});
