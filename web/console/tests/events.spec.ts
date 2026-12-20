import { expect, test, type Page } from "@playwright/test";

const agentID = "7dcff4ce-88bf-463e-8482-e9bf56ed7af1";
const eventID = "d".repeat(64);
const item = {
  event_id: eventID, agent_id: agentID, hostname: "", class_uid: 3002, status_id: 2, ocsf_version: "1.4.0",
  time: "2026-12-19T01:00:00.000Z", received_at: "2026-12-19T01:00:10.000Z", ingest_time: "2026-12-19T01:02:00.000Z",
};

test.use({ timezoneId: "Asia/Ho_Chi_Minh" });

// Phiên read_only giả lập; quyền đọc sự kiện vẫn do backend kiểm ở mỗi lượt gọi.
async function authenticate(page: Page) {
  await page.route("**/api/v1/auth/session", (route) => route.fulfill({ json: {
    user_id: "aaf55c44-85fa-4e20-9ab0-69b04c48350a", role: "read_only",
    password_change_required: false, csrf_token: "a".repeat(43),
    idle_expires_at: "2027-01-01T00:00:00Z", absolute_expires_at: "2027-01-01T12:00:00Z",
  } }));
  await page.route("**/api/v1/auth/session/activity", (route) => route.fulfill({ status: 204 }));
}

test("lọc theo giờ nhận, giữ cursor và mở chi tiết qua ID khi tải lại", async ({ page }) => {
  await authenticate(page);
  await page.route(/\/api\/v1\/events(?:\?|$)/, (route) => {
    const query = new URL(route.request().url()).searchParams;
    return route.fulfill({ json: query.has("cursor") ? { items: [item], next_cursor: null } : query.has("time_basis")
      ? { items: [{ ...item, event_id: "a".repeat(64), hostname: "KT-05" }], next_cursor: "trang-2" }
      : { items: [], next_cursor: null } });
  });
  await page.route(`**/api/v1/events/${eventID}`, (route) => route.fulfill({ json: {
    ...item, ocsf: { class_uid: 3002, status_id: 2 },
  } }));
  await page.goto("/machines");
  await page.getByRole("link", { name: "Sự kiện", exact: true }).click();
  await expect(page.getByText("Không có sự kiện phù hợp.")).toBeVisible();
  await page.getByLabel("Mốc thời gian").selectOption("received");
  await page.getByLabel("Loại sự kiện").selectOption("3002");
  await page.getByLabel("Từ giờ").fill("2026-12-19T08:00");
  const listRequest = page.waitForRequest((request) => new URL(request.url()).searchParams.has("time_basis"));
  await page.getByRole("button", { name: "Tra cứu" }).click();
  const filters = new URL((await listRequest).url()).searchParams;
  expect(filters.get("from")).toBe("2026-12-19T01:00:00.000Z");
  expect(filters.get("time_basis")).toBe("received");
  expect(filters.get("class_uid")).toBe("3002");
  const next = page.waitForRequest((request) => new URL(request.url()).searchParams.get("cursor") === "trang-2");
  await page.getByRole("button", { name: "Tải thêm" }).click();
  expect(new URL((await next).url()).searchParams.get("from")).toBe(filters.get("from"));
  await expect(page.getByRole("row").filter({ hasText: eventID })).toContainText("Chưa biết");
  await expect(page.getByRole("row").filter({ hasText: eventID })).toContainText("Ghi kho chậm");
  await page.getByRole("link", { name: eventID }).click();
  await expect(page.getByRole("heading", { name: "Chi tiết sự kiện" })).toBeVisible();
  await page.reload();
  await expect(page.getByRole("region", { name: "JSON OCSF" })).toContainText('"class_uid": 3002');
  await expect(page.getByText("Thất bại", { exact: true })).toBeVisible();
});

test("kho lỗi không hiện thành trang rỗng; thử lại và mở theo ID báo đúng lỗi", async ({ page }) => {
  await authenticate(page);
  let listCalls = 0;
  await page.route(/\/api\/v1\/events(?:\?|$)/, (route) => {
    listCalls += 1;
    return listCalls === 1 ? route.fulfill({ status: 503, json: { code: "TEMPORARILY_UNAVAILABLE" } })
      : route.fulfill({ json: { items: [item], next_cursor: null } });
  });
  let detailCalls = 0;
  await page.route(/\/api\/v1\/events\/[^/?]+$/, (route) => {
    detailCalls += 1;
    return route.fulfill({ status: 404, json: { code: "NOT_FOUND" } });
  });

  await page.goto(`/events?agent_id=${agentID}`);
  await expect(page.getByRole("alert")).toContainText("Chưa thể kết nối với EDR Server. Vui lòng thử lại.");
  await expect(page.getByText("Không có sự kiện phù hợp.")).toHaveCount(0);
  await page.getByRole("button", { name: "Thử lại" }).click();
  await expect(page.getByRole("row").filter({ hasText: eventID })).toContainText("Chưa biết");
  expect(listCalls).toBe(2);

  await page.goto(`/events/${eventID}`);
  await expect(page.getByRole("alert")).toContainText("Không tìm thấy sự kiện.");
  await expect(page.getByRole("region", { name: "JSON OCSF" })).toHaveCount(0);
  expect(detailCalls).toBe(1);
  // Mã sai định dạng bị chặn ở trình duyệt, không gọi API chi tiết.
  await page.goto("/events/khong-hop-le");
  await expect(page.getByRole("alert")).toContainText("Mã sự kiện không hợp lệ.");
  expect(detailCalls).toBe(1);
});
