import { expect, test, type Page } from "@playwright/test";
import { deletedGroup, groupNode, rootGroup, serveTree } from "./groups";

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

const groupID = "6f1d1c58-4b4e-4c7e-9a3e-5d1f0c2b7a11";
const tree = [rootGroup, groupNode(groupID, "Kế toán"), groupNode("5b0c2f6e-9d1a-4c37-8a54-3e7f1b2d6c90", "Kế toán kho", groupID)];

// Phiên giả lập, mặc định read_only; quyền đọc sự kiện vẫn do backend kiểm ở mỗi lượt gọi. Trả cây nhóm đang phục vụ.
async function authenticate(page: Page, role = "read_only") {
  await page.route("**/api/v1/auth/session", (route) => route.fulfill({ json: {
    user_id: "aaf55c44-85fa-4e20-9ab0-69b04c48350a", role,
    password_change_required: false, csrf_token: "a".repeat(43),
    idle_expires_at: "2027-01-01T00:00:00Z", absolute_expires_at: "2027-01-01T12:00:00Z",
  } }));
  await page.route("**/api/v1/auth/session/activity", (route) => route.fulfill({ status: 204 }));
  return serveTree(page, tree, [deletedGroup]);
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
  total_groups: 2, total_events: 6, missing: 1, from: "2026-12-23T10:00:00.000Z", to: "2026-12-24T10:00:00.000Z",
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
  // Trang không chọn giờ, nhưng nhóm mở ra phải tìm đúng khoảng đã đếm.
  expect((await opened).postDataJSON()).toEqual({
    query, group: { field: "process.name", value: "certutil.exe" }, from: counted.counts.from, to: counted.counts.to,
  });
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

// Một truy vấn đã lưu như API trả.
const savedItem = (over: object) => ({
  query_id: "0b6c7a2e-5b8e-4f61-9a43-1c2d3e4f5a6b", owner_name: "an", mine: true, name: "Đăng nhập lỗi",
  query: "status_id = 2", range_seconds: 604_800, time_basis: "event", shared: false, version: 1,
  updated_at: "2026-12-24T07:00:00.000Z", ...over,
});
const theirs = savedItem({
  query_id: "3f0d5a1b-7c2e-4a9d-8b6f-2e1c4d5a6b7c", owner_name: "binh", mine: false, name: "Tải tệp bằng certutil",
  query: 'process.name="certutil.exe"', range_seconds: 3_600, shared: true,
});
const savedPaths = /\/api\/v1\/saved-queries(\/|\?|$)/;

test("lưu câu đang xem cùng bộ lọc, mở truy vấn của đội, sửa và xoá", async ({ page }) => {
  await authenticate(page, "soc_analyst");
  const searched: { query: string; from: string; to: string }[] = [];
  await page.route("**/api/v1/events/search", (route) => {
    searched.push(route.request().postDataJSON());
    return route.fulfill({ json: found([]) });
  });
  const writes: { method: string; url: string; body: unknown; csrf?: string }[] = [];
  let items = [theirs];
  await page.route(savedPaths, (route) => {
    const request = route.request();
    if (request.method() === "GET") return route.fulfill({ json: { items, truncated: false } });
    writes.push({ method: request.method(), url: request.url(), body: request.postDataJSON(), csrf: request.headers()["x-csrf-token"] });
    if (request.method() === "POST") {
      items = [savedItem({ name: "Lỗi gần đây" }), theirs];
      return route.fulfill({ status: 201, json: items[0] });
    }
    if (request.method() === "PUT") return route.fulfill({ status: 409, json: { code: "SAVED_QUERY_CHANGED" } });
    items = [theirs];
    return route.fulfill({ status: 204 });
  });
  await page.goto("/events?q=status_id%20%3D%202&class_uid=3002&from=2026-12-19T00%3A00%3A00.000Z&to=2026-12-19T01%3A00%3A00.000Z");

  await page.getByRole("button", { name: "Lưu", exact: true }).click();
  const dialog = page.getByRole("dialog", { name: "Lưu truy vấn" });
  await expect(dialog).toContainText("(status_id = 2) class_uid=3002");
  await expect(dialog).toContainText("1 giờ tính lùi từ lúc chạy");
  await dialog.getByLabel("Tên").fill("  Lỗi gần đây  ");
  await dialog.getByLabel("Chia sẻ cho cả đội").check();
  await dialog.getByRole("button", { name: "Lưu" }).click();
  await expect(page.getByText("Đã lưu truy vấn “Lỗi gần đây”.")).toBeVisible();
  await expect(dialog).toBeHidden();
  expect(writes[0]).toMatchObject({ method: "POST", csrf: "a".repeat(43), body: {
    name: "Lỗi gần đây", query: "(status_id = 2) class_uid=3002", range_seconds: 3600, time_basis: "event", shared: true,
  } });

  await page.getByText("Truy vấn đã lưu", { exact: true }).click();
  const mine = page.getByRole("region", { name: "Của tôi" });
  const team = page.getByRole("region", { name: "Của đội" });
  await expect(mine.getByRole("button", { name: "Lỗi gần đây", exact: true })).toBeVisible();
  await expect(team).toContainText("của binh");
  // Người không phải chủ và không phải Administrator không thấy nút sửa, xoá.
  await expect(team.getByRole("button", { name: /^(Sửa|Xoá) / })).toHaveCount(0);

  // Mở truy vấn của đội: điền câu, khoảng giờ tính lùi từ lúc mở, bỏ bộ lọc cũ và chạy.
  const before = Date.now();
  await team.getByRole("button", { name: "Tải tệp bằng certutil" }).click();
  await expect(page.getByLabel("Truy vấn", { exact: true })).toHaveValue('process.name="certutil.exe"');
  await expect.poll(() => searched.at(-1)?.query).toBe('process.name="certutil.exe"');
  const ran = searched.at(-1)!;
  expect(Date.parse(ran.to) - Date.parse(ran.from)).toBe(3_600_000);
  expect(Date.parse(ran.to)).toBeGreaterThanOrEqual(before);
  expect(ran).not.toHaveProperty("class_uid");

  // Khung vẫn mở sau khi chạy, để chạy tiếp truy vấn khác.
  await page.getByRole("button", { name: "Sửa Lỗi gần đây" }).click();
  const edit = page.getByRole("dialog", { name: "Sửa truy vấn đã lưu" });
  await edit.getByLabel("Tên").fill("Lỗi trong tuần");
  await edit.getByLabel("Khoảng giờ").selectOption("86400");
  await edit.getByRole("button", { name: "Lưu" }).click();
  await expect(edit.getByRole("alert")).toContainText("vừa được sửa");
  expect(writes[1]).toMatchObject({ method: "PUT", body: {
    version: 1, name: "Lỗi trong tuần", query: "status_id = 2", range_seconds: 86400, time_basis: "event", shared: false,
  } });
  await edit.getByRole("button", { name: "Huỷ" }).click();

  await page.getByRole("button", { name: "Xoá Lỗi gần đây" }).click();
  await page.getByRole("dialog", { name: "Xoá truy vấn đã lưu" }).getByRole("button", { name: "Xoá" }).click();
  await expect(page.getByText("Đã xoá truy vấn “Lỗi gần đây”.")).toBeVisible();
  expect(writes[2].method).toBe("DELETE");
  expect(writes[2].url).toContain("/saved-queries/0b6c7a2e-5b8e-4f61-9a43-1c2d3e4f5a6b?version=1");
  await expect(mine).toContainText("Chưa có truy vấn.");
});

test("Read-only xem và chạy truy vấn chia sẻ, không lưu, sửa hay xoá được", async ({ page }) => {
  await authenticate(page);
  await page.route("**/api/v1/events/search", (route) => route.fulfill({ json: found([]) }));
  await page.route(savedPaths, (route) => route.fulfill({ json: { items: [theirs], truncated: true } }));
  await page.goto("/events?q=status_id%20%3D%202");
  await expect(page.getByText("Không có sự kiện phù hợp.")).toBeVisible();
  await expect(page.getByRole("button", { name: "Lưu", exact: true })).toHaveCount(0);
  await page.getByText("Truy vấn đã lưu", { exact: true }).click();
  await expect(page.getByText("Danh sách của đội quá dài, chỉ hiện một phần.")).toBeVisible();
  await expect(page.getByRole("button", { name: /^(Sửa|Xoá) / })).toHaveCount(0);
  await page.getByRole("button", { name: "Tải tệp bằng certutil" }).click();
  await expect(page).toHaveURL(/q=process\.name/);
});

// Một việc xuất như API trả; mặc định đang chạy.
const exportJob = (over: object = {}) => ({
  job_id: "7a1f3c52-9d84-4b6e-a1c5-0e2f8b7d6a91", query: `status_id=2 edr.agent_id=${agentID}`,
  from: "2026-12-19T00:00:00.000Z", to: "2026-12-19T02:00:00.000Z", time_basis: "event", format: "jsonl",
  state: "running", row_count: 1000, created_at: "2026-12-19T02:00:05.000Z", ...over,
});
const exportPaths = /\/api\/v1\/events\/exports$/;

test("Xuất tạo việc chạy nền; trang Tệp xuất tự cập nhật tới khi tải được và nói vì sao việc khác hỏng", async ({ page }) => {
  await authenticate(page, "soc_analyst");
  await page.route("**/api/v1/events/search", (route) => route.fulfill({ json: found([item]) }));
  const creates: { body: unknown; csrf: string | undefined }[] = [];
  let lists = 0;
  await page.route(exportPaths, (route) => {
    const request = route.request();
    if (request.method() === "POST") {
      creates.push({ body: request.postDataJSON(), csrf: request.headers()["x-csrf-token"] });
      return creates.length === 1 ? route.fulfill({ status: 201, json: exportJob({ state: "queued", row_count: 0 }) })
        : route.fulfill({ status: 409, json: { code: "EXPORT_IN_PROGRESS" } });
    }
    lists += 1;
    const failed = exportJob({ job_id: "3f0d5a1b-7c2e-4a9d-8b6f-2e1c4d5a6b7c", query: "", format: "csv", state: "failed",
      reason: "EXPORT_TOO_LARGE", row_count: 0, expires_at: "2026-12-20T01:00:00.000Z" });
    const current = lists === 1 ? exportJob()
      : exportJob({ state: "done", row_count: 1234, expires_at: "2026-12-20T02:00:30.000Z" });
    return route.fulfill({ json: { items: [current, failed] } });
  });
  const search = `/events?q=status_id%3D2&agent_id=${agentID}&from=2026-12-19T00%3A00%3A00.000Z&to=2026-12-19T02%3A00%3A00.000Z`;

  await page.goto(search);
  await page.getByRole("button", { name: "Xuất", exact: true }).click();
  const dialog = page.getByRole("dialog", { name: "Xuất kết quả ra tệp" });
  await expect(dialog).toContainText(`(status_id=2) edr.agent_id=${agentID}`); // Ngoặc để OR không tách khỏi bộ lọc.
  await dialog.getByRole("radio", { name: /JSON Lines/ }).check();
  await dialog.getByRole("button", { name: "Tạo tệp" }).click();

  await expect(page.getByRole("heading", { name: "Tệp xuất" })).toBeVisible();
  expect(creates).toEqual([{ csrf: "a".repeat(43), body: {
    query: `(status_id=2) edr.agent_id=${agentID}`, format: "jsonl",
    from: "2026-12-19T00:00:00.000Z", to: "2026-12-19T02:00:00.000Z",
  } }]);
  const rows = page.getByRole("group", { name: "Danh sách tệp xuất" }).getByRole("row");
  await expect(rows.nth(1)).toContainText("Đang xuất");
  await expect(rows.nth(1)).toContainText("1.000");
  await expect(rows.nth(1).getByRole("link")).toHaveCount(0);
  await expect(rows.nth(2)).toContainText("Mọi sự kiện");
  await expect(rows.nth(2)).toContainText("Số sự kiện vượt trần của một tệp (mặc định 100.000)."); // Trần là cấu hình của server, không phải số Console tự biết.
  // Trang tự hỏi lại khi còn việc đang chạy.
  await expect(rows.nth(1)).toContainText("Xong");
  await expect(rows.nth(1)).toContainText("1.234");
  await expect(rows.nth(1).getByRole("link", { name: /^Tải tệp/ }))
    .toHaveAttribute("href", `/api/v1/events/exports/${exportJob().job_id}/file`);

  await page.goto(search);
  await page.getByRole("button", { name: "Xuất", exact: true }).click();
  await dialog.getByRole("button", { name: "Tạo tệp" }).click();
  await expect(dialog.getByRole("alert")).toContainText("Bạn còn một việc xuất chưa xong.");
  await dialog.getByRole("button", { name: "Huỷ" }).click();
  await expect(dialog).toBeHidden();
});

test("Tệp xuất huỷ được việc đang chạy, xoá được tệp đã xong và không đưa đường dẫn cho tệp không còn đủ quyền", async ({ page }) => {
  await authenticate(page, "soc_analyst");
  const ids = { running: "1a1f3c52-9d84-4b6e-a1c5-0e2f8b7d6a91", done: "2a1f3c52-9d84-4b6e-a1c5-0e2f8b7d6a91",
    narrowed: "3a1f3c52-9d84-4b6e-a1c5-0e2f8b7d6a91" };
  const expires = "2026-12-20T02:00:30.000Z";
  const jobs: (ReturnType<typeof exportJob> & { expires_at?: string; reason?: string })[] = [
    exportJob({ job_id: ids.running }),
    exportJob({ job_id: ids.done, state: "done", expires_at: expires }),
    exportJob({ job_id: ids.narrowed, state: "done", expires_at: expires, reason: "EXPORT_SCOPE_CHANGED" }),
  ];
  const cancels: { url: string; csrf: string | undefined }[] = [];
  await page.route(exportPaths, (route) => route.fulfill({ json: { items: jobs } }));
  await page.route(/\/api\/v1\/events\/exports\/[^/]+\/cancel$/, (route) => {
    const request = route.request();
    cancels.push({ url: new URL(request.url()).pathname, csrf: request.headers()["x-csrf-token"] });
    const id = request.url().split("/").at(-2);
    const index = jobs.findIndex((job) => job.job_id === id);
    jobs[index] = { ...jobs[index], state: "cancelled", expires_at: expires, reason: undefined };
    return route.fulfill({ json: jobs[index] });
  });
  await page.goto("/events/exports");
  const rows = page.getByRole("group", { name: "Danh sách tệp xuất" }).getByRole("row");
  await expect(rows.nth(3)).toContainText("Quyền xem của bạn đã hẹp hơn lúc tạo tệp.");
  await expect(rows.nth(3).getByRole("link")).toHaveCount(0);
  await expect(rows.nth(3).getByRole("button", { name: /^Xoá tệp/ })).toBeVisible();

  await rows.nth(1).getByRole("button", { name: /^Huỷ việc xuất/ }).click();
  await expect(rows.nth(1)).toContainText("Đã huỷ");
  await expect(rows.nth(1).getByRole("button")).toHaveCount(0);
  await rows.nth(2).getByRole("button", { name: /^Xoá tệp/ }).click();
  await expect(rows.nth(2)).toContainText("Đã huỷ");
  await expect(rows.nth(2).getByRole("link")).toHaveCount(0);
  expect(cancels).toEqual([ids.running, ids.done].map((id) => ({ url: `/api/v1/events/exports/${id}/cancel`, csrf: "a".repeat(43) })));
});

test("Read-only không thấy nút Xuất và không xem được Tệp xuất", async ({ page }) => {
  await authenticate(page);
  await page.route("**/api/v1/events/search", (route) => route.fulfill({ json: found([item]) }));
  let asked = 0;
  await page.route(exportPaths, (route) => { asked += 1; return route.fulfill({ status: 403, json: { code: "FORBIDDEN" } }); });
  await page.goto("/events");
  await expect(page.getByRole("row").filter({ hasText: eventID })).toBeVisible();
  await expect(page.getByRole("button", { name: "Xuất", exact: true })).toHaveCount(0);
  await expect(page.getByRole("link", { name: "Tệp xuất" })).toHaveCount(0);
  await page.goto("/events/exports");
  await expect(page.getByRole("alert")).toContainText("Bạn không có quyền xuất tệp.");
  expect(asked).toBe(0);
});

test("mở cây tiến trình từ chi tiết sự kiện, đi bằng phím mũi tên và nói rõ chỗ thiếu", async ({ page }) => {
  await authenticate(page);
  await page.route(new RegExp(`/api/v1/events/${eventID}(\\?|$)`), (route) => route.fulfill({ json: {
    ...item, class_uid: 1007, ocsf: { class_uid: 1007, process: { pid: 40 } }, matched_rules: [],
  } }));
  const node = (id: string, parent: string, link: string, pid: number, name: string, event = "a".repeat(64)) => ({
    node_id: id, parent_node_id: parent, parent_link: link, pid, started_at: event ? "2026-12-19T01:00:00.000Z" : null,
    ended_at: null, name, path: "", cmd_line: name && `${name} /x`, user_name: "", event_id: event,
    event_time: event ? "2026-12-19T01:00:00.000Z" : null, blocked: false,
  });
  let asked = "";
  await page.route(`**/api/v1/events/${eventID}/process-tree?*`, (route) => {
    asked = new URL(route.request().url()).searchParams.get("event_time") ?? "";
    return route.fulfill({ json: { focus_node_id: "p40", truncated: true, complete: false, nodes: [
      node("p1", "", "none", 1, "", ""), node("p30", "p1", "missing", 30, "cmd.exe"),
      node("p40", "p30", "inferred", 40, "certutil.exe", eventID), node("p50", "p40", "inferred", 50, "whoami.exe", "b".repeat(64)),
    ] } });
  });
  await page.goto(`/events/${eventID}?time=${item.time}`);
  await page.getByRole("link", { name: "Cây tiến trình" }).click();
  await expect(page.getByRole("heading", { name: "Cây tiến trình" })).toBeVisible();
  const tree = page.getByRole("tree", { name: "Cây tiến trình" });
  await expect(tree.getByRole("treeitem")).toHaveCount(4);
  expect(asked).toBe(item.time);
  await expect(tree.getByRole("treeitem", { name: "Không có sự kiện khởi chạy của PID 1", exact: true })).toBeVisible();
  const focus = tree.getByRole("treeitem", { name: "certutil.exe · PID 40 (suy đoán theo PID), đang xem", exact: true });
  await expect(focus).toHaveAttribute("aria-level", "3");
  await expect(page.getByText("Còn tiến trình con chưa hiện.")).toBeVisible();
  await expect(page.getByText("Hết giờ nên còn tầng chưa tìm.")).toBeVisible();
  await expect(page.getByText("chạy trước khi cài Agent")).toBeVisible();

  // Tab vào cây là vào nút đang xem; mũi tên đi trong cây, trái thu nhánh.
  await page.getByRole("link", { name: "Về chi tiết sự kiện" }).focus();
  await page.keyboard.press("Tab");
  await expect(focus).toBeFocused();
  await page.keyboard.press("ArrowDown");
  await expect(tree.getByRole("treeitem", { name: /whoami\.exe/ })).toBeFocused();
  await page.keyboard.press("ArrowLeft");
  await expect(focus).toBeFocused();
  await page.keyboard.press("ArrowLeft");
  await expect(focus).toHaveAttribute("aria-expanded", "false");
  await expect(tree.getByRole("treeitem")).toHaveCount(3);
  await page.keyboard.press("Enter");
  await expect(page.getByRole("heading", { name: "Chi tiết sự kiện" })).toBeVisible();
});

// LLD 9.4 mục 8.2: lần chạy bị chặn là sự kiện tiến trình thất bại, và cây không được bày nó như đang chạy.
test("lần chạy bị chặn: nói rõ ở danh sách, chi tiết và cây tiến trình", async ({ page }) => {
  await authenticate(page);
  const blocked = { ...item, class_uid: 1007, status_id: 2 };
  await page.route("**/api/v1/events/search", (route) => route.fulfill({ json: found([blocked]) }));
  await page.route(new RegExp(`/api/v1/events/${eventID}(\\?|$)`), (route) => route.fulfill({ json: {
    ...blocked, matched_rules: [], ocsf: { class_uid: 1007, process: { pid: 40 }, edr: { app_block: { kind: "file", value: "C:\\CongCu\\psexec.exe", attempts: 4 } } },
  } }));
  await page.route(`**/api/v1/events/${eventID}/process-tree?*`, (route) => route.fulfill({ json: { focus_node_id: "p40", truncated: false, complete: true, nodes: [{
    node_id: "p40", parent_node_id: "", parent_link: "none", pid: 40, started_at: "2026-12-19T01:00:00.000Z", ended_at: null, name: "psexec.exe", path: "",
    cmd_line: "", user_name: "", event_id: eventID, event_time: "2026-12-19T01:00:00.000Z", blocked: true,
  }] } }));
  await page.goto("/events");
  await expect(page.getByLabel("Loại sự kiện").locator("option", { hasText: "Bản kê cách ly" })).toHaveAttribute("value", "5001");
  await expect(page.getByRole("row").nth(1)).toContainText("Đã bị chặn, không chạy");
  await page.getByRole("link", { name: eventID }).click();
  const block = page.getByRole("region", { name: "Chặn ứng dụng" });
  await expect(block).toContainText("Khớp mục chặn Tệp C:\\CongCu\\psexec.exe.");
  await expect(block).toContainText("Số lần thử trong sự kiện này: 4.");
  await page.getByRole("link", { name: "Cây tiến trình" }).click();
  await expect(page.getByRole("treeitem", { name: "psexec.exe · PID 40, đã bị chặn, không chạy, đang xem" })).toHaveAccessibleDescription(/^Thử chạy lúc/);
});

test("sự kiện không gắn tiến trình thì không có nút Cây tiến trình", async ({ page }) => {
  await authenticate(page);
  await page.route(new RegExp(`/api/v1/events/${eventID}(\\?|$)`), (route) => route.fulfill({ json: {
    ...item, ocsf: { class_uid: 3002, user: { name: "an" } }, matched_rules: [],
  } }));
  await page.route(`**/api/v1/events/${eventID}/process-tree?*`, (route) =>
    route.fulfill({ status: 400, json: { code: "EVENT_NO_PROCESS" } }));
  await page.goto(`/events/${eventID}?time=${item.time}`);
  await expect(page.getByRole("region", { name: "JSON OCSF" })).toBeVisible();
  await expect(page.getByRole("link", { name: "Cây tiến trình" })).toHaveCount(0);
  // Mở thẳng địa chỉ cây thì server nói lý do.
  await page.goto(`/events/${eventID}/tree?time=${item.time}`);
  await expect(page.getByRole("alert")).toContainText("không gắn tiến trình nào");
});

// LLD 9.3 mục 23.4: ô lọc áp cho danh sách, đếm, mở một dòng của bảng đếm, tải thêm và xuất tệp.
test("lọc theo nhóm lúc nhận: nhóm nằm trên địa chỉ và theo mọi lượt đọc, kể cả đếm và tải thêm", async ({ page }) => {
  await authenticate(page, "soc_analyst");
  const bodies: Record<string, unknown>[] = [];
  await page.route("**/api/v1/events/search", (route) => {
    const body = route.request().postDataJSON();
    bodies.push(body);
    if (String(body.query).includes("stats") && !body.group) return route.fulfill({ json: counted });
    return route.fulfill({ json: body.cursor ? found([item]) : found([{ ...item, event_id: "a".repeat(64) }], "trang-2") });
  });
  await page.goto("/events");
  const group = page.getByLabel("Nhóm", { exact: true });
  await expect(group).toHaveAccessibleDescription("Theo nhóm lúc nhận, gồm nhóm con");
  await expect(group.locator('optgroup[label="Nhóm đã xoá"] option')).toHaveText(["Kho cũ (đã xoá)"]);
  await group.selectOption(groupID);
  await page.getByRole("button", { name: "Tìm", exact: true }).click();
  await expect(page).toHaveURL(`/events?group_id=${groupID}`);
  await page.getByRole("button", { name: "Tải thêm" }).click();
  await expect(page.getByRole("row").filter({ hasText: eventID })).toBeVisible();
  expect(bodies.slice(1)).toEqual([{ query: "", group_id: groupID }, { query: "", group_id: groupID, cursor: "trang-2" }]);

  // Mở một sự kiện rồi quay về vẫn giữ nhóm; tải lại ra đúng yêu cầu cũ.
  await expect(page.getByRole("link", { name: eventID })).toHaveAttribute("href", new RegExp(`group_id=${groupID}`));
  await page.reload();
  await expect(group).toHaveValue(groupID);
  await expect.poll(() => bodies.at(-1)).toEqual({ query: "", group_id: groupID });

  const query = "class_uid=1007 | stats count by process.name";
  await page.getByLabel("Truy vấn", { exact: true }).fill(query);
  await page.getByRole("button", { name: "Tìm", exact: true }).click();
  const table = page.getByRole("region", { name: "Bảng đếm" });
  await expect(table).toBeVisible();
  expect(bodies.at(-1)).toEqual({ query, group_id: groupID });
  await table.getByRole("link", { name: "certutil.exe" }).click();
  await expect.poll(() => bodies.at(-1)).toEqual({
    query, group: { field: "process.name", value: "certutil.exe" }, group_id: groupID, from: counted.counts.from, to: counted.counts.to,
  });
  await page.getByRole("link", { name: "Về bảng đếm" }).click();
  await expect(table).toBeVisible();
  expect(bodies.at(-1)).toEqual({ query, group_id: groupID, from: counted.counts.from, to: counted.counts.to });
  // Truy vấn đã lưu là câu chữ, không giữ được nhóm: nói ra thay vì lặng lẽ bỏ.
  await page.getByRole("button", { name: "Lưu", exact: true }).click();
  await expect(page.getByRole("dialog", { name: "Lưu truy vấn" })).toContainText("Bộ lọc nhóm không được lưu cùng truy vấn.");
  await page.keyboard.press("Escape");
  // Luật cũng không có điều kiện nhóm: nói trước khi người dùng mở form với câu đã mất bộ lọc.
  await expect(page.getByRole("link", { name: "Tạo luật" })).toHaveAccessibleDescription("Luật tạo từ câu này áp dụng cho mọi Máy, không giữ bộ lọc nhóm.");
});

test("xuất tệp theo nhóm đang lọc; trang Tệp xuất nói nhóm và nhóm con", async ({ page }) => {
  await authenticate(page, "soc_analyst");
  await page.route("**/api/v1/events/search", (route) => route.fulfill({ json: found([item]) }));
  let created: unknown;
  await page.route(exportPaths, (route) => {
    if (route.request().method() === "POST") {
      created = route.request().postDataJSON();
      return route.fulfill({ status: 201, json: exportJob({ group_id: groupID }) });
    }
    const id = (n: number) => `${n}a1f3c52-9d84-4b6e-a1c5-0e2f8b7d6a91`;
    return route.fulfill({ json: { items: [
      exportJob({ job_id: id(1), query: "", group_id: groupID }), exportJob({ job_id: id(2), group_id: deletedGroup.group_id }),
      exportJob({ job_id: id(3), group_id: null }), exportJob({ job_id: id(4), group_id: agentID }),
    ].map((job) => ({ ...job, state: "done", expires_at: "2026-12-20T02:00:30.000Z" })) } });
  });
  await page.goto(`/events?group_id=${groupID}`);
  await page.getByRole("button", { name: "Xuất", exact: true }).click();
  const dialog = page.getByRole("dialog", { name: "Xuất kết quả ra tệp" });
  await expect(dialog).toContainText("Nhóm: Kế toán và nhóm con");
  await dialog.getByRole("button", { name: "Tạo tệp" }).click();
  await expect(page.getByRole("heading", { name: "Tệp xuất" })).toBeVisible();
  expect(created).toEqual({ query: "", format: "csv", group_id: groupID });
  const rows = page.getByRole("group", { name: "Danh sách tệp xuất" }).getByRole("row");
  await expect(rows.nth(1)).toContainText("Nhóm: Kế toán và nhóm con");
  await expect(rows.nth(2)).toContainText("Nhóm: Kho cũ (đã xoá) và nhóm con");
  await expect(rows.nth(3)).not.toContainText("Nhóm:");
  await expect(rows.nth(4)).toContainText(`Nhóm: ${agentID} và nhóm con`); // Không có tên thì hiện ID.
});

test("lọc theo nhóm mà không đọc được cây nhóm thì nói rõ, cả khi tìm lẫn khi xuất", async ({ page }) => {
  const groupTree = await authenticate(page, "soc_analyst");
  let searchDown = true;
  const down = { status: 503, json: { code: "TEMPORARILY_UNAVAILABLE" } };
  await page.route("**/api/v1/events/search", (route) => route.fulfill(searchDown ? down : { json: found([item]) }));
  await page.route(exportPaths, (route) => route.fulfill(down));
  groupTree.tree = null;
  const message = "Chưa đọc được cây nhóm nên chưa lọc được theo nhóm. Hãy thử lại, hoặc bỏ lọc theo nhóm để xem tiếp.";
  await page.goto(`/events?group_id=${groupID}`);
  await expect(page.getByRole("alert")).toHaveText(message);
  await expect(page.getByText("Không có sự kiện phù hợp.")).toHaveCount(0);

  searchDown = false;
  await page.getByRole("button", { name: "Thử lại", exact: true }).click();
  await expect(page.getByRole("row").filter({ hasText: eventID })).toBeVisible();
  await page.getByRole("button", { name: "Xuất", exact: true }).click();
  const dialog = page.getByRole("dialog", { name: "Xuất kết quả ra tệp" });
  await dialog.getByRole("button", { name: "Tạo tệp" }).click();
  await expect(dialog.getByRole("alert")).toHaveText(message);

  // Không lọc theo nhóm thì 503 là lỗi của kho sự kiện.
  searchDown = true;
  await page.goto("/events");
  await expect(page.getByRole("alert")).toHaveText("Chưa thể kết nối với EDR Server. Vui lòng thử lại.");
});
