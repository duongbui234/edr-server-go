import { expect, test, type Page, type Route } from "@playwright/test";

const list = {
  list_id: "0190f3c2-7a11-7c55-9d0e-000000000001", name: "Nguồn A", revision: 2, file_name: "a.csv", imported_by: "lan",
  imported_at: "2026-12-24T01:00:00.000Z", active: 4, expired: 1, revoked: 0, excluded: 0,
};
const entry = {
  list_id: list.list_id, list_name: list.name, value: "203.0.113.10", kind: "ip", severity_id: 3, description: "Máy chủ điều khiển",
  expires_at: "2027-03-01T00:00:00.000Z", added_at: "2026-12-24T01:00:00.000Z", state: "active",
  revoked_by: "", revoke_reason: "", revoked_at: null,
};
const summary = {
  added: 1, kept: 1, removed: 4, revived: 0, duplicated: 1, expired: 0, excluded: 0, active_total: 2, ignored_columns: ["ghi chú"],
};
const file = { name: "moi.csv", mimeType: "text/csv", buffer: Buffer.from("value\n203.0.113.10\n198.51.100.20\n") };

test.use({ timezoneId: "Asia/Ho_Chi_Minh" });

async function authenticate(page: Page, role: string) {
  await page.route("**/api/v1/auth/session", (route) => route.fulfill({ json: {
    user_id: "aaf55c44-85fa-4e20-9ab0-69b04c48350a", role,
    password_change_required: false, csrf_token: "a".repeat(43),
    idle_expires_at: "2027-01-01T00:00:00Z", absolute_expires_at: "2027-01-01T12:00:00Z",
  } }));
  await page.route("**/api/v1/auth/session/activity", (route) => route.fulfill({ status: 204 }));
  await page.route("**/api/v1/alerts/summary", (route) => route.fulfill({ json: { still_active: 0, tallies: [] } }));
}

// Giả hai tuyến đọc và ghi lại địa chỉ các lượt đọc trang IoC.
async function serveIoc(page: Page) {
  const asked: string[] = [];
  await page.route("**/api/v1/ioc/lists", (route) => route.fulfill({ json: { items: [list] } }));
  await page.route(/\/api\/v1\/ioc\/entries(?:\?|$)/, (route) => {
    asked.push(new URL(route.request().url()).search);
    return route.fulfill({ json: { items: [entry], next_cursor: null } });
  });
  return asked;
}

// Giả tuyến nhập. answer nhận yêu cầu và trả lời.
async function serveImports(page: Page, answer: (route: Route, dryRun: boolean) => Promise<void>) {
  const sent: { query: URLSearchParams; body: string; type: string; csrf: string }[] = [];
  await page.route("**/api/v1/ioc/imports?**", async (route) => {
    const request = route.request();
    const query = new URL(request.url()).searchParams;
    sent.push({
      query, body: request.postDataBuffer()?.toString("utf8") ?? "",
      type: request.headers()["content-type"], csrf: request.headers()["x-csrf-token"],
    });
    await answer(route, query.get("dry_run") === "true");
  });
  return sent;
}

const result = (committed: boolean) => ({ committed, list_id: list.list_id, scan_id: "", summary });

test("Read-only xem danh sách và IoC, lọc được, không có phần nhập", async ({ page }) => {
  await authenticate(page, "read_only");
  const asked = await serveIoc(page);

  await page.goto("/alerts");
  await page.getByRole("navigation", { name: "Điều hướng chính" }).getByRole("link", { name: "IoC" }).click();
  await expect(page.getByRole("heading", { name: "IoC", level: 1 })).toBeFocused();

  const lists = page.getByRole("region", { name: "Các danh sách IoC" });
  await expect(lists.getByRole("row", { name: /Nguồn A/ })).toContainText("a.csv");
  await expect(lists.getByRole("row", { name: /Nguồn A/ })).toContainText("lan");
  const row = page.getByRole("region", { name: "Các IoC" }).getByRole("row", { name: /203\.0\.113\.10/ });
  await expect(row).toContainText("Địa chỉ IP");
  await expect(row).toContainText("Đang hiệu lực");
  await expect(row).toContainText("Trung bình");
  await expect(row).toContainText("Máy chủ điều khiển");
  await expect(page.getByRole("button", { name: "Kiểm tệp" })).toHaveCount(0);

  await page.getByLabel("Loại").selectOption("ip");
  await page.getByLabel("Tình trạng").selectOption("active");
  await page.getByLabel("Giá trị").fill("203.0 ");
  await page.getByRole("button", { name: "Tìm" }).click();
  await expect(page).toHaveURL("/ioc?kind=ip&state=active&q=203.0");
  await expect.poll(() => asked.at(-1)).toBe("?kind=ip&state=active&q=203.0");

  await lists.getByRole("link", { name: "Nguồn A" }).click();
  await expect.poll(() => asked.at(-1)).toBe(`?list_id=${list.list_id}`);
  await expect(page.getByLabel("Trong danh sách")).toHaveValue(list.list_id);
});

test("nhập tệp: kiểm trước, bỏ quá nửa thì gõ lại tên, rồi gửi đúng tệp đã kiểm", async ({ page }) => {
  await authenticate(page, "soc_analyst");
  await serveIoc(page);
  const sent = await serveImports(page, (route, dryRun) => route.fulfill({ json: result(!dryRun) }));
  await page.goto("/ioc");

  await page.getByLabel("Nhập vào danh sách").selectOption(list.list_id);
  await page.getByLabel("Tệp CSV").setInputFiles(file);
  await page.getByRole("button", { name: "Kiểm tệp" }).click();

  await expect(page.getByText("Thêm 1, giữ 1, bỏ 4.")).toBeVisible();
  await expect(page.getByText("1 dòng trùng đã gộp.")).toBeVisible();
  await expect(page.getByText("Cột không đọc: ghi chú.")).toBeVisible();
  const confirm = page.getByRole("button", { name: "Nhập", exact: true });
  await expect(confirm).toBeDisabled();
  await page.getByLabel(/Gõ lại tên “Nguồn A”/).fill("Nguồn B");
  await expect(confirm).toBeDisabled();
  await page.getByLabel(/Gõ lại tên “Nguồn A”/).fill("Nguồn A");
  await confirm.click();

  await expect(page.getByRole("status").filter({ hasText: "Đã nhập danh sách “Nguồn A”" })).toBeVisible();
  expect(sent).toHaveLength(2);
  for (const request of sent) {
    expect(request.type).toBe("text/csv");
    expect(request.csrf).toBe("a".repeat(43));
    expect(request.body).toBe(file.buffer.toString("utf8"));
    expect(request.query.get("list")).toBe("Nguồn A");
    expect(request.query.get("file")).toBe("moi.csv");
    expect(request.query.get("revision")).toBe("2");
  }
  expect(sent.map((request) => request.query.get("dry_run"))).toEqual(["true", "false"]);
  await expect(page.getByRole("button", { name: "Nhập", exact: true })).toHaveCount(0);
});

test("tệp sai hiện lỗi theo dòng và không có nút Nhập; tên trùng và thiếu tệp báo ngay ở form", async ({ page }) => {
  await authenticate(page, "administrator");
  await serveIoc(page);
  const sent = await serveImports(page, (route) => route.fulfill({ status: 422, json: {
    code: "IOC_FILE_INVALID", message: "", request_id: "r1", error_count: 101,
    errors: [{ line: 3, column: "value", code: "IP_INTERNAL", value: "10.0.0.8" }, { line: 0, column: "", code: "FILE_EMPTY", value: "" }],
  } }));
  await page.goto("/ioc");

  await page.getByRole("button", { name: "Kiểm tệp" }).click();
  await expect(page.getByLabel("Tên danh sách mới")).toHaveAttribute("aria-invalid", "true");
  await expect(page.getByText("Chọn một tệp CSV.")).toBeVisible();
  await page.getByLabel("Tên danh sách mới").fill("nguồn a");
  await page.getByLabel("Tệp CSV").setInputFiles(file);
  await page.getByRole("button", { name: "Kiểm tệp" }).click();
  await expect(page.getByText(/Đã có danh sách tên này/)).toBeVisible();
  expect(sent).toHaveLength(0);

  await page.getByLabel("Tên danh sách mới").fill("Nguồn B");
  await page.getByRole("button", { name: "Kiểm tệp" }).click();
  await expect(page.getByRole("alert")).toContainText("Tệp có dòng sai nên không nhập dòng nào.");
  await expect(page.getByText("101 lỗi, hiện 2 lỗi đầu.")).toBeVisible();
  const problems = page.getByRole("region", { name: "Lỗi của tệp" });
  await expect(problems.getByRole("row", { name: /10\.0\.0\.8/ })).toContainText("Địa chỉ nội bộ");
  await expect(problems.getByRole("row", { name: /Cả tệp/ })).toContainText("không có dòng IoC nào");
  await expect(page.getByRole("button", { name: "Nhập", exact: true })).toHaveCount(0);
  expect(sent[0].query.get("revision")).toBe("0");
});

test("danh sách đổi ở nơi khác hoặc quá trần thì nói rõ và không báo là đã nhập", async ({ page }) => {
  await authenticate(page, "soc_analyst");
  await serveIoc(page);
  let refusal = { code: "IOC_LIST_CHANGED", fields: {} as Record<string, string> };
  await serveImports(page, (route, dryRun) => dryRun
    ? route.fulfill({ json: { ...result(false), summary: { ...summary, removed: 0 } } })
    : route.fulfill({ status: 409, json: { code: refusal.code, message: "", request_id: "r1", fields: refusal.fields } }));
  await page.goto("/ioc");
  await page.getByLabel("Nhập vào danh sách").selectOption(list.list_id);
  await page.getByLabel("Tệp CSV").setInputFiles(file);

  await page.getByRole("button", { name: "Kiểm tệp" }).click();
  await page.getByRole("button", { name: "Nhập", exact: true }).click();
  await expect(page.getByRole("alert")).toContainText("vừa được nhập ở nơi khác");
  await expect(page.getByRole("button", { name: "Nhập", exact: true })).toHaveCount(0); // Phải kiểm lại.

  refusal = { code: "IOC_LIMIT", fields: { active: "49999", adding: "2" } };
  await page.getByRole("button", { name: "Kiểm tệp" }).click();
  await page.getByRole("button", { name: "Nhập", exact: true }).click();
  await expect(page.getByRole("alert")).toContainText("Đang có 49.999, tệp này thêm 2.");
  await expect(page.getByText(/Đã nhập danh sách/)).toHaveCount(0);
});
