import { expect, test, type Page } from "@playwright/test";

const agentID = "7dcff4ce-88bf-463e-8482-e9bf56ed7af1";
const eventID = "d".repeat(64);
const item = {
  event_id: eventID, agent_id: agentID, hostname: "", class_uid: 3002, status_id: 2, ocsf_version: "1.4.0",
  time: "2026-12-19T01:00:00.000Z", received_at: "2026-12-19T01:00:10.000Z", ingest_time: "2026-12-19T01:02:00.000Z",
};

test.use({ timezoneId: "Asia/Ho_Chi_Minh" });

// Một trang kết quả tìm như API trả; mặc định là trang cuối đã tìm hết.
const found = (items: object[], next: string | null = null, complete = true) => ({ page: {
  items, next_cursor: next, complete, searched_to: "2026-12-19T00:00:00.000Z",
} });

// Phiên giả lập, mặc định read_only; quyền đọc sự kiện vẫn do backend kiểm ở mỗi lượt gọi.
async function authenticate(page: Page, role = "read_only") {
  await page.route("**/api/v1/auth/session", (route) => route.fulfill({ json: {
    user_id: "aaf55c44-85fa-4e20-9ab0-69b04c48350a", role,
    password_change_required: false, csrf_token: "a".repeat(43),
    idle_expires_at: "2027-01-01T00:00:00Z", absolute_expires_at: "2027-01-01T12:00:00Z",
  } }));
  await page.route("**/api/v1/auth/session/activity", (route) => route.fulfill({ status: 204 }));
}

test("lọc theo giờ nhận, giữ cursor và mở chi tiết qua ID khi tải lại", async ({ page }) => {
  await authenticate(page);
  await page.route("**/api/v1/events/search", (route) => {
    const body = route.request().postDataJSON();
    return route.fulfill({ json: body.cursor ? found([item]) : body.time_basis
      ? found([{ ...item, event_id: "a".repeat(64), hostname: "KT-05" }], "trang-2")
      : found([]) });
  });
  const asked: (string | null)[] = [];
  await page.route(new RegExp(`/api/v1/events/${eventID}(\\?|$)`), (route) => {
    asked.push(new URL(route.request().url()).searchParams.get("time"));
    return route.fulfill({ json: { ...item, ocsf: { class_uid: 3002, status_id: 2 }, matched_rules: [
      { rule_id: "896b78b8-7a11-7c55-9d0e-2b6f0c1d4e5f", rule_name: "Dò mật khẩu", rule_version: 2,
        alert_id: "e".repeat(64), matched_at: "2026-12-19T01:00:20.000Z" },
      { rule_id: "2936248d-7a11-7c55-9d0e-2b6f0c1d4e5f", rule_name: "Luật đang thử", rule_version: 1,
        alert_id: null, matched_at: "2026-12-19T01:00:21.000Z" },
    ] } });
  });
  await page.goto("/machines");
  await page.getByRole("link", { name: "Sự kiện", exact: true }).click();
  await expect(page.getByText("Không có sự kiện phù hợp.")).toBeVisible();
  await page.getByLabel("Mốc thời gian").selectOption("received");
  await page.getByLabel("Loại sự kiện").selectOption("3002");
  await page.getByLabel("Từ giờ").fill("2026-12-19T08:00");
  const listRequest = page.waitForRequest((request) => request.method() === "POST" && request.url().endsWith("/events/search")
    && request.postDataJSON().time_basis === "received");
  await page.getByRole("button", { name: "Tìm", exact: true }).click();
  const filters = (await listRequest).postDataJSON();
  expect(filters).toEqual({ query: "", time_basis: "received", class_uid: 3002, from: "2026-12-19T01:00:00.000Z" });
  expect((await listRequest).headers()["x-csrf-token"]).toBe("a".repeat(43));
  const next = page.waitForRequest((request) => request.url().endsWith("/events/search") && request.postDataJSON().cursor === "trang-2");
  await page.getByRole("button", { name: "Tải thêm" }).click();
  expect((await next).postDataJSON().from).toBe(filters.from);
  await expect(page.getByRole("row").filter({ hasText: eventID })).toContainText("Chưa biết");
  await expect(page.getByRole("row").filter({ hasText: eventID })).toContainText("Ghi kho chậm");
  await page.getByRole("link", { name: eventID }).click();
  await expect(page.getByRole("heading", { name: "Chi tiết sự kiện" })).toBeVisible();
  await page.reload();
  await expect(page.getByRole("region", { name: "JSON OCSF" })).toContainText('"class_uid": 3002');
  await expect(page.getByText("Thất bại", { exact: true })).toBeVisible();
  // Liên kết từ danh sách mang giờ phát sinh, giữ được qua tải lại.
  expect(asked).toEqual([item.time, item.time]);
  const rules = page.getByRole("region", { name: "Luật đã khớp" });
  await expect(rules.getByRole("link", { name: "Dò mật khẩu" })).toHaveAttribute("href", "/rules/896b78b8-7a11-7c55-9d0e-2b6f0c1d4e5f");
  await expect(rules.getByRole("row").nth(1).getByRole("link", { name: "Mở cảnh báo" })).toHaveAttribute("href", `/alerts/${"e".repeat(64)}`);
  await expect(rules.getByRole("row").nth(2)).toContainText("Chạy thử");
  await expect(page.getByRole("link", { name: "Về danh sách sự kiện" })).toHaveAttribute("href", "/events?class_uid=3002&time_basis=received&from=2026-12-19T01%3A00%3A00.000Z");
});

test("kho lỗi không hiện thành trang rỗng; thử lại và mở theo ID báo đúng lỗi", async ({ page }) => {
  await authenticate(page);
  let listCalls = 0;
  await page.route("**/api/v1/events/search", (route) => {
    listCalls += 1;
    return listCalls === 1 ? route.fulfill({ status: 503, json: { code: "TEMPORARILY_UNAVAILABLE" } })
      : route.fulfill({ json: found([item]) });
  });
  let detailCalls = 0;
  await page.route(/\/api\/v1\/events\/[0-9a-f]{64}$/, (route) => {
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

test("mở link có câu truy vấn ra đúng câu; hết giờ thì nói đã tìm tới đâu và Tìm tiếp ghép thêm", async ({ page }) => {
  await authenticate(page);
  const bodies: Record<string, unknown>[] = [];
  await page.route("**/api/v1/events/search", (route) => {
    const body = route.request().postDataJSON();
    bodies.push(body);
    if (!body.cursor) return route.fulfill({ json: found([], "giua-chung", false) });
    return bodies.length === 2 ? route.fulfill({ status: 503, json: { code: "EVENT_QUERY_TIMEOUT" } })
      : route.fulfill({ json: found([item]) });
  });
  await page.goto(`/events?q=${encodeURIComponent('process.name="certutil.exe"')}&from=2026-12-18T00%3A00%3A00.000Z`);
  await expect(page.getByLabel("Truy vấn")).toHaveValue('process.name="certutil.exe"');
  // Chưa tìm hết thì không được nói là không có sự kiện.
  await expect(page.getByRole("status").filter({ hasText: "Mới tìm tới" })).toContainText("Chưa thấy sự kiện phù hợp trong phần đã tìm.");
  expect(bodies[0]).toEqual({ query: 'process.name="certutil.exe"', from: "2026-12-18T00:00:00.000Z" });
  await expect(page.getByText("Không có sự kiện phù hợp.")).toHaveCount(0);
  await page.getByRole("button", { name: "Tìm tiếp" }).click();
  await expect(page.getByRole("alert")).toContainText("thu hẹp khoảng giờ");
  await page.getByRole("button", { name: "Tìm tiếp" }).click();
  await expect(page.getByRole("row").filter({ hasText: eventID })).toBeVisible();
  await expect(page.getByText("Mới tìm tới")).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Tìm tiếp" })).toHaveCount(0);
});

test("câu sai được chỉ đúng chỗ, trình đọc màn hình đọc được; Enter gửi, câu nằm trên URL", async ({ page }) => {
  await authenticate(page);
  await page.route("**/api/v1/events/search", (route) => route.request().postDataJSON().query === "khong_co=1"
    ? route.fulfill({ status: 400, json: { code: "EVENT_QUERY_INVALID", problems: [
      { reason: "FIELD_UNKNOWN", offset: 0, length: 8, message: 'không có trường "khong_co"' }] } })
    : route.fulfill({ json: found([item]) }));
  await page.goto("/events");
  const box = page.getByLabel("Truy vấn");
  await box.fill("khong_co=1");
  await box.press("Enter");
  await expect(page).toHaveURL(/\/events\?q=khong_co%3D1$/);
  await expect(box).toHaveAttribute("aria-invalid", "true");
  await expect(box).toBeFocused();
  await expect(box).toHaveAccessibleDescription(/«khong_co»: không có trường "khong_co"/);
  await expect(page.getByRole("alert")).toContainText("Câu truy vấn chưa dùng được.");
  await expect(page.getByRole("row")).toHaveCount(0);
  // Gõ tiếp thì bỏ gạch: vị trí chỉ đúng với câu đã gửi.
  await box.press("x");
  await expect(box).toHaveAttribute("aria-invalid", "false");
});

test("Tạo luật chỉ hiện với người được viết luật và điền câu kèm bộ lọc", async ({ page }) => {
  await authenticate(page, "soc_analyst");
  await page.route("**/api/v1/events/search", (route) => route.fulfill({ json: found([item]) }));
  await page.route("**/api/v1/rules/check", (route) => route.fulfill({ json: { problems: [] } }));
  await page.goto(`/events?q=${encodeURIComponent("process.name=a OR process.name=b")}&class_uid=1007`);
  await page.getByRole("link", { name: "Tạo luật" }).click();
  await expect(page.getByRole("heading", { name: "Tạo luật" })).toBeVisible();
  await expect(page.getByLabel("Truy vấn")).toHaveValue("(process.name=a OR process.name=b) class_uid=1007");
});

test("Read-only không thấy Tạo luật", async ({ page }) => {
  await authenticate(page);
  await page.route("**/api/v1/events/search", (route) => route.fulfill({ json: found([item]) }));
  await page.goto("/events?class_uid=1007");
  await expect(page.getByRole("row").filter({ hasText: eventID })).toBeVisible();
  await expect(page.getByRole("link", { name: "Tạo luật" })).toHaveCount(0);
});

// Phản hồi đếm như API trả.
const counted = { counts: {
  field: "process.name", items: [{ value: "certutil.exe", count: 3 }, { value: "=cmd.exe", count: 2 }],
  total_groups: 2, total_events: 6, missing: 1,
} };

test("câu có stats hiện bảng đếm; bấm một nhóm mở đúng danh sách của nhóm", async ({ page, context }) => {
  await context.grantPermissions(["clipboard-read", "clipboard-write"]);
  await authenticate(page);
  await page.route("**/api/v1/events/search", (route) =>
    route.fulfill({ json: route.request().postDataJSON().group ? found([item]) : counted }));
  const query = "class_uid=1007 | stats count by process.name";
  await page.goto(`/events?q=${encodeURIComponent(query)}`);

  const table = page.getByRole("region", { name: "Bảng đếm" });
  await expect(table.getByRole("row")).toHaveCount(3);
  await expect(page.getByText("6 sự kiện khớp, 2 nhóm.")).toBeVisible();
  await page.getByRole("button", { name: "Sao chép CSV" }).click();
  await expect(page.getByText("Đã chép 2 dòng.")).toBeVisible();
  // Trình duyệt trên Windows đổi xuống dòng khi chép, nên so theo từng dòng.
  expect((await page.evaluate(() => navigator.clipboard.readText())).split(/\r?\n/))
    .toEqual(["process.name,Số sự kiện", "certutil.exe,3", "'=cmd.exe,2", ""]);

  const opened = page.waitForRequest((request) => request.url().endsWith("/events/search") && Boolean(request.postDataJSON().group));
  await table.getByRole("link", { name: "certutil.exe" }).click();
  expect((await opened).postDataJSON()).toEqual({ query, group: { field: "process.name", value: "certutil.exe" } });
  await expect(page.getByText("Đang xem nhóm process.name: certutil.exe")).toBeVisible();
  await expect(page.getByRole("row").filter({ hasText: eventID })).toBeVisible();
  await page.getByRole("link", { name: "Về bảng đếm" }).click();
  await expect(table).toBeVisible();

  const missing = page.waitForRequest((request) => request.url().endsWith("/events/search") && Boolean(request.postDataJSON().group));
  await page.getByRole("link", { name: "1 sự kiện không có process.name" }).click();
  expect((await missing).postDataJSON().group).toEqual({ field: "process.name" });
  await expect(page.getByText("Đang xem nhóm process.name: không có trường này")).toBeVisible();
});

test("đếm quá nhiều nhóm thì báo lỗi kèm gợi ý, không hiện số nào", async ({ page }) => {
  await authenticate(page);
  await page.route("**/api/v1/events/search", (route) =>
    route.fulfill({ status: 400, json: { code: "EVENT_TOO_MANY_GROUPS" } }));
  await page.goto(`/events?q=${encodeURIComponent("class_uid=1007 | stats count by process.cmd_line")}`);
  await expect(page.getByRole("alert")).toContainText("lọc thêm");
  await expect(page.getByRole("region", { name: "Bảng đếm" })).toHaveCount(0);
  await expect(page.getByRole("row")).toHaveCount(0);
});
