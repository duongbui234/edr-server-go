import { expect, test, type Page } from "@playwright/test";
import type { AuditRecord } from "../src/audit/contracts";

// Dòng kiểm toán mẫu thứ n. n càng lớn càng mới.
function record(n: number, edit: Partial<AuditRecord> = {}): AuditRecord {
  return {
    id: `0190f3c2-7a11-7c55-9d0e-${String(n).padStart(12, "0")}`, occurred_at: `2026-12-24T03:00:${String(n).padStart(2, "0")}Z`,
    service: "identity-access", event_type: "user_admin", actor_type: "user", actor_id: "aaf55c44-85fa-4e20-9ab0-69b04c48350a",
    actor_username: "admin", actor_ip: "198.51.100.7", agent_id: null, action: `action.${n}`, object_type: "user",
    object_id: `user-${n}`, outcome: "success", reason_code: null, operation_reason: null,
    request_id: "0190f3c2-7a11-7c55-9d0e-2b6f0c1d4e60", details: null, received_at: `2026-12-24T03:00:${String(n).padStart(2, "0")}.250Z`, ...edit,
  };
}

test.use({ timezoneId: "Asia/Ho_Chi_Minh" });

// Dựng phiên của một vai trò.
async function authenticate(page: Page, role: "administrator" | "soc_analyst" | "read_only") {
  await page.route("**/api/v1/auth/session", (route) => route.fulfill({ json: {
    user_id: "aaf55c44-85fa-4e20-9ab0-69b04c48350a", role, password_change_required: false, csrf_token: "a".repeat(43),
    idle_expires_at: "2027-01-01T00:00:00Z", absolute_expires_at: "2027-01-01T12:00:00Z",
  } }));
  await page.route("**/api/v1/auth/session/activity", (route) => route.fulfill({ status: 204 }));
}

// Mốc đầy đủ khi cả bốn nơi gửi đều kịp.
const caughtUp = {
  complete_until: "2026-12-24T03:00:00Z",
  sources: ["agent-management", "alert-management", "detection-engine", "event-search"]
    .map((service) => ({ service, complete_until: "2026-12-24T03:00:00Z", stale: false })),
};

// Giả GET /api/v1/audit. answer nhận query của yêu cầu và trả JSON, hoặc một số là mã lỗi HTTP. Trả danh
// sách query đã gửi.
async function serveAudit(page: Page, answer: (query: URLSearchParams) => object | number) {
  const queries: URLSearchParams[] = [];
  await page.route(/\/api\/v1\/audit(?:\?|$)/, (route) => {
    const query = new URL(route.request().url()).searchParams;
    queries.push(query);
    const result = answer(query);
    return typeof result === "number"
      ? route.fulfill({ status: result, json: { code: "TEMPORARILY_UNAVAILABLE" } })
      : route.fulfill({ json: { ...caughtUp, ...result } });
  });
  return queries;
}

const rows = (page: Page) => page.getByRole("region", { name: "Bản ghi kiểm toán" }).getByRole("row");

test("Administrator đọc nhật ký, mở chi tiết và tải thêm trang sau", async ({ page }) => {
  await authenticate(page, "administrator");
  const queries = await serveAudit(page, (query) => query.get("cursor")
    ? { rejected_count: 0, next_cursor: null, items: [record(1, { actor_type: "anonymous", actor_id: null, actor_username: null, outcome: "failure",
      reason_code: "LOGIN_DENIED" })] }
    : { rejected_count: 0, next_cursor: "c1", items: [record(3, { details: { rows: 7 } }), record(2)] });
  await page.goto("/audit");

  await expect(page.getByRole("heading", { name: "Kiểm toán" })).toBeVisible();
  await expect(page.getByRole("link", { name: "Kiểm toán" })).toHaveAttribute("aria-current", "page");
  await expect(rows(page).nth(1)).toContainText("action.3");
  await expect(rows(page).nth(2)).toContainText("action.2");
  await expect(rows(page).nth(1)).toContainText("10:00:03"); // Giờ của trình duyệt, tới giây.
  await expect(rows(page).nth(1)).toContainText("Identity & Access");

  const open = page.getByRole("button", { name: /^Chi tiết action\.3 / });
  await expect(open).toHaveAttribute("aria-expanded", "false");
  await open.click();
  await expect(open).toHaveAttribute("aria-expanded", "true");
  await expect(page.getByRole("region", { name: "Bản ghi kiểm toán" }).getByText('"rows": 7')).toBeVisible();
  await expect(page.getByText("198.51.100.7")).toBeVisible();

  const before = queries.length;
  await page.getByRole("button", { name: "Tải thêm" }).click();
  await expect(rows(page).filter({ hasText: "action.1" })).toContainText("Chưa xác thực");
  await expect(rows(page).filter({ hasText: "action.1" })).toContainText("Thất bại");
  await expect(page.getByRole("button", { name: "Tải thêm" })).toHaveCount(0);
  // Mỗi lượt đọc được ghi kiểm toán, nên trang không tự đọc lại gì ngoài trang được xin.
  expect(queries.slice(before).map((query) => query.toString())).toEqual(["cursor=c1"]);
});

test("bộ lọc nằm trên địa chỉ trang, gửi tới API và điền lại form", async ({ page }) => {
  await authenticate(page, "administrator");
  const queries = await serveAudit(page, (query) => ({ rejected_count: 0, next_cursor: null, items: query.get("actor") ? [record(2)] : [record(3), record(2)] }));
  await page.goto("/audit");
  const form = page.getByRole("form", { name: "Bộ lọc kiểm toán" });

  await form.getByLabel("Người thực hiện").fill("admin");
  await form.getByLabel("Kết quả").selectOption("success");
  await form.getByLabel("Từ giờ").fill("2026-12-24T09:00");
  await form.getByRole("button", { name: "Áp dụng" }).click();
  await expect(page).toHaveURL("/audit?actor=admin&outcome=success&from=2026-12-24T02%3A00%3A00.000Z");
  // Đợi yêu cầu tới máy chủ giả: URL đổi và bảng trống trước khi trang gửi nó.
  await expect.poll(() => queries.at(-1)?.toString()).toBe("actor=admin&outcome=success&from=2026-12-24T02%3A00%3A00.000Z");
  await expect(rows(page).filter({ hasText: "action.2" })).toHaveCount(1);
  await expect(rows(page).filter({ hasText: "action.3" })).toHaveCount(0);

  await page.reload();
  await expect(form.getByLabel("Người thực hiện")).toHaveValue("admin");
  await expect(form.getByLabel("Kết quả")).toHaveValue("success");
  await expect(form.getByLabel("Từ giờ")).toHaveValue("2026-12-24T09:00");

  await form.getByRole("button", { name: "Đặt lại" }).click();
  await expect(page).toHaveURL("/audit");
  await expect(form.getByLabel("Người thực hiện")).toHaveValue("");
  await expect(rows(page).filter({ hasText: "action.3" })).toHaveCount(1);

  // Ô sai khuôn báo ngay tại ô, không gửi lên API.
  const sent = queries.length;
  await form.getByLabel("Hành động").fill("Users Create");
  await form.getByRole("button", { name: "Áp dụng" }).click();
  await expect(form.getByLabel("Hành động")).toHaveAttribute("aria-invalid", "true");
  expect(queries.length).toBe(sent);
});

test("kho gom từ chối bản tin thì trang cảnh báo đang thiếu bản ghi", async ({ page }) => {
  await authenticate(page, "administrator");
  await serveAudit(page, () => ({ rejected_count: 1234, next_cursor: null, items: [record(1)] }));
  await page.goto("/audit");
  await expect(page.getByRole("alert")).toContainText("Kho gom đã từ chối 1.234 bản tin kiểm toán");
  await expect(rows(page)).toHaveCount(2); // Bản ghi đọc được vẫn hiện.
});

test("trang nói dữ liệu đầy đủ tới lúc nào và nơi nào đang trễ", async ({ page }) => {
  await authenticate(page, "administrator");
  let behind = true;
  await serveAudit(page, () => ({
    rejected_count: 0, next_cursor: null, items: [],
    ...(behind ? { complete_until: null, sources: [
      { service: "agent-management", complete_until: "2026-12-24T03:00:00Z", stale: false },
      { service: "alert-management", complete_until: null, stale: false },
      { service: "detection-engine", complete_until: "2026-12-24T02:55:00Z", stale: true },
      { service: "event-search", complete_until: null, stale: false },
    ] } : {}),
  }));
  await page.goto("/audit");

  // Không có dòng nào thì càng phải biết là chưa tới hay không có.
  await expect(page.getByText("Đầy đủ tới: chưa xác định")).toBeVisible();
  await expect(page.getByRole("alert")).toContainText("Đang trễ: Detection engine (đầy đủ tới 09:55:00 24/12/26).");
  await expect(page.getByRole("alert")).toContainText("Chưa nhận mốc: Alert Management, Event Search.");
  await expect(page.getByText("Bản ghi của công cụ DLQ tới sau mỗi lần chạy lệnh")).toBeVisible();

  behind = false;
  await page.getByRole("button", { name: "Làm mới" }).click();
  await expect(page.getByText("Đầy đủ tới: 10:00:00 24/12/26")).toBeVisible();
  await expect(page.getByRole("alert")).toHaveCount(0);
});

test("xuất CSV đúng bộ lọc đang xem và nói rõ khi quá lớn", async ({ page }) => {
  await authenticate(page, "administrator");
  await serveAudit(page, () => ({ rejected_count: 0, next_cursor: null, items: [record(1)] }));
  let tooLarge = false;
  const sent: { body: unknown; csrf: string | undefined }[] = [];
  await page.route("**/api/v1/audit/export", (route) => {
    sent.push({ body: route.request().postDataJSON(), csrf: route.request().headers()["x-csrf-token"] });
    return tooLarge
      ? route.fulfill({ status: 422, json: { code: "EXPORT_TOO_LARGE" } })
      : route.fulfill({ body: "\ufeffid\r\n1\r\n", headers: {
        "Content-Type": "text/csv; charset=utf-8", "Content-Disposition": 'attachment; filename="edr-audit-20261224-030000.csv"',
      } });
  });
  await page.goto("/audit?outcome=success&actor=admin&utm=1");

  const saved = page.waitForEvent("download");
  await page.getByRole("button", { name: "Xuất CSV" }).click();
  expect((await saved).suggestedFilename()).toBe("edr-audit-20261224-030000.csv");
  await expect(page.getByRole("status").filter({ hasText: "Đã tải tệp CSV." })).toBeVisible();
  // Chỉ bộ lọc mà API nhận, kèm CSRF của phiên.
  expect(sent).toEqual([{ body: { actor: "admin", outcome: "success" }, csrf: "a".repeat(43) }]);

  tooLarge = true;
  await page.getByRole("button", { name: "Xuất CSV" }).click();
  await expect(page.getByRole("alert")).toContainText("Hãy thu hẹp khoảng thời gian hoặc bộ lọc.");

  // Không chọn khoảng giờ thì tệp lấy 24 giờ tính tới lúc bấm, không phải tới lúc trang được đọc: nút phải nói ra.
  const button = page.getByRole("button", { name: "Xuất CSV" });
  await expect(button).toHaveAccessibleDescription(/24 giờ tính tới lúc bấm/);
  await page.goto("/audit?from=2026-12-20T00%3A00%3A00.000Z");
  await expect(button).toHaveAccessibleDescription("");
});

test("lỗi máy chủ không hiện dòng nào và cho thử lại", async ({ page }) => {
  await authenticate(page, "administrator");
  let down = true;
  await serveAudit(page, () => down ? 503 : { rejected_count: 0, next_cursor: null, items: [] });
  await page.goto("/audit");
  await expect(page.getByRole("alert")).toContainText("Chưa đọc được nhật ký kiểm toán.");
  await expect(page.getByRole("table")).toHaveCount(0);
  down = false;
  await page.getByRole("button", { name: "Thử lại" }).click();
  await expect(page.getByText("Không có bản ghi nào trong 24 giờ gần nhất.")).toBeVisible();
});

for (const role of ["soc_analyst", "read_only"] as const) {
  test(`${role} mở thẳng /audit thấy không có quyền và không gọi API`, async ({ page }) => {
    await authenticate(page, role);
    const queries = await serveAudit(page, () => ({ rejected_count: 0, next_cursor: null, items: [] }));
    await page.goto("/audit");
    await expect(page.getByRole("alert")).toHaveText("Bạn không có quyền truy cập trang này.");
    await expect(page.getByRole("link", { name: "Kiểm toán" })).toHaveCount(0);
    expect(queries).toHaveLength(0);
  });
}
