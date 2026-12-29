import { expect, test, type Page, type Route } from "@playwright/test";
import { serveTree } from "./groups";

const list = {
  list_id: "0190f3c2-7a11-7c55-9d0e-000000000001", name: "Nguồn A", revision: 2, file_name: "a.csv", imported_by: "lan",
  imported_at: "2026-12-24T01:00:00.000Z", active: 4, expired: 1, revoked: 0, excluded: 0,
  retro_remaining_seconds: 0, retro_incomplete: false, source_id: "",
};
// Danh sách do một nguồn TAXII giữ: các cột của tệp để giá trị giữ chỗ (06.17 mục 20).
const sourceList = {
  ...list, list_id: "0190f3c2-7a11-7c55-9d0e-000000000002", name: "CERT-A", file_name: "", imported_by: "integration-service",
  source_id: "0190f3c2-7a11-7c55-9d0e-0000000000aa",
};
const entry = {
  list_id: list.list_id, list_name: list.name, value: "203.0.113.10", kind: "ip", severity_id: 3, description: "Máy chủ điều khiển",
  expires_at: "2027-03-01T00:00:00.000Z", added_at: "2026-12-24T01:00:00.000Z", state: "active",
  revoked_by: "", revoke_reason: "", revoked_at: null, last_match_at: null as string | null, source_id: "",
};
const summary = {
  added: 1, kept: 1, removed: 4, revived: 0, duplicated: 1, expired: 0, excluded: 0, active_total: 2, ignored_columns: ["ghi chú"],
  indicators: 0, other_objects: 0, skipped: [] as { code: string; count: number }[],
};
const file = { name: "moi.csv", mimeType: "text/csv", buffer: Buffer.from("value\n203.0.113.10\n198.51.100.20\n") };
const stixFile = { name: "tin.JSON", mimeType: "application/json", buffer: Buffer.from('{"type":"bundle","objects":[]}') };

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

const exclusion = {
  value: "2001:db8::1", kind: "ip", reason: "máy của đội", created_by: "lan", created_at: "2026-12-24T02:00:00.000Z",
};

const iocRuleID = "b3f1c8a2-6d4e-4f59-8a17-2c9e5d0b6f84";
const iocRule = {
  rule_id: iocRuleID, source: "system", mode: "alert", version: 1, change_seq: 1, matches_today: 0,
  health: {
    last_ok_at: "2026-12-24T02:59:50.000Z", scanned_to: "2026-12-24T02:00:00.000Z",
    failures: 0, last_error: "", open_gaps: 0, unscanned_seconds: 0, behind: false,
  },
  name: "Đối chiếu IoC", description: "", query: "", every_seconds: 1, window_seconds: 0, alert_per_event: false,
  entity_fields: ["edr.ioc", "edr.agent_id"], group_seconds: 86_400, cooldown_seconds: 300, severity_id: 0, risk_score: 70,
  attack: [], versions: [],
};
// Đoạn lúc luật tạm dừng, chưa ai quyết quét bù.
const pausedGap = {
  scan_id: "0190f3c2-7a11-7c55-9d0e-000000000009", rule_id: iocRuleID, kind: "gap", reason: "paused", state: "waiting",
  rule_version: 0, range_from: null, from: "2026-12-24T02:00:00.000Z", to: "2026-12-24T03:30:00.000Z",
  matches: 0, alerts: 0, partial: false, last_error: "",
};

// Giả hai tuyến mà trang IoC hỏi để biết IoC có đang được đối chiếu không.
async function serveIocRule(page: Page, edit: object = {}, gaps: object[] = []) {
  await page.route(`**/api/v1/rules/${iocRuleID}`, (route) => route.fulfill({ json: { ...iocRule, ...edit } }));
  await page.route(`**/api/v1/rules/${iocRuleID}/scans`, (route) => route.fulfill({ json: { items: gaps } }));
}

// Giả các tuyến đọc và ghi lại địa chỉ các lượt đọc trang IoC. Luật đối chiếu mặc định đang chạy bình thường.
async function serveIoc(page: Page) {
  const asked: string[] = [];
  await serveIocRule(page);
  await page.route("**/api/v1/ioc/lists", (route) => route.fulfill({ json: { items: [list] } }));
  await page.route(/\/api\/v1\/ioc\/exclusions(?:\?|$)/, (route) => route.request().method() === "GET"
    ? route.fulfill({ json: { items: [exclusion], next_cursor: null } })
    : route.fallback());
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

const result = (committed: boolean) => ({ committed, list_id: list.list_id, scan_id: "", summary, skipped_examples: [] });

test("Read-only xem danh sách và IoC, lọc được, không có phần nhập", async ({ page }) => {
  await authenticate(page, "read_only");
  const asked = await serveIoc(page);

  await page.goto("/alerts");
  await page.getByRole("navigation", { name: "Điều hướng chính" }).getByRole("link", { name: "IoC" }).click();
  await expect(page.getByRole("heading", { name: "IoC", level: 1 })).toBeFocused();

  const lists = page.getByRole("region", { name: "Các danh sách IoC" });
  await expect(lists.getByRole("row", { name: /Nguồn A/ })).toContainText("a.csv");
  await expect(page.getByRole("region", { name: "Tình trạng đối chiếu" })).toHaveCount(0); // Đang chạy bình thường.
  await expect(lists.getByRole("row", { name: /Nguồn A/ })).toContainText("lan");
  const row = page.getByRole("region", { name: "Các IoC" }).getByRole("row", { name: /203\.0\.113\.10/ });
  await expect(row).toContainText("Địa chỉ IP");
  await expect(row).toContainText("Đang hiệu lực");
  await expect(row).toContainText("Trung bình");
  await expect(row).toContainText("Máy chủ điều khiển");
  await expect(page.getByRole("button", { name: "Kiểm tệp" })).toHaveCount(0);
  const excluded = page.getByRole("region", { name: "Các giá trị loại trừ" });
  await expect(excluded.getByRole("row", { name: /2001:db8::1/ })).toContainText("máy của đội");
  await expect(page.getByRole("button", { name: /Thu hồi|Xoá|Bỏ loại trừ/ })).toHaveCount(0);

  await page.getByLabel("Loại", { exact: true }).selectOption("ip");
  await page.getByLabel("Tình trạng").selectOption("active");
  await page.getByLabel("Giá trị", { exact: true }).fill("203.0 ");
  await page.getByRole("button", { name: "Tìm" }).click();
  await expect(page).toHaveURL("/ioc?kind=ip&state=active&q=203.0");
  await expect.poll(() => asked.at(-1)).toBe("?kind=ip&state=active&q=203.0");

  await lists.getByRole("link", { name: "Nguồn A" }).click();
  await expect.poll(() => asked.at(-1)).toBe(`?list_id=${list.list_id}`);
  await expect(page.getByLabel("Trong danh sách")).toHaveValue(list.list_id);
});

// Địa chỉ đổi trước, trang vẽ lại sau. Lựa chọn thứ hai đến trong khoảng đó không được đè mất lựa chọn đầu,
// và chữ vừa gõ không được bị xoá. Ba thao tác chạy trong một lượt của trình duyệt để chắc chắn không có lần
// vẽ lại nào chen giữa theo nhịp của máy chạy test.
test("đổi hai ô lọc rồi gõ ngay thì không mất lựa chọn nào", async ({ page }) => {
  await authenticate(page, "read_only");
  await serveIoc(page);
  await page.goto("/ioc");
  await expect(page.getByRole("region", { name: "Các IoC" })).toBeVisible();

  await page.evaluate(() => {
    const pick = (id: string, value: string) => {
      const select = document.getElementById(id) as HTMLSelectElement;
      select.value = value;
      select.dispatchEvent(new Event("change", { bubbles: true }));
    };
    pick("ioc-filter-kind", "ip");
    pick("ioc-filter-state", "active");
    // React chỉ nhận ra chữ mới của ô nhập khi giá trị được đặt bằng setter gốc của trình duyệt.
    const input = document.getElementById("ioc-filter-q") as HTMLInputElement;
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value")!.set!.call(input, "203.0");
    input.dispatchEvent(new Event("input", { bubbles: true }));
  });

  await expect(page).toHaveURL("/ioc?kind=ip&state=active");
  await expect(page.getByLabel("Giá trị", { exact: true })).toHaveValue("203.0");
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
  await expect(page.getByText("Chọn một tệp CSV hoặc STIX.")).toBeVisible();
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

test("nhập tệp STIX: kiểm trước thấy số nhận, số bỏ qua theo lý do và ví dụ, gửi đúng định dạng", async ({ page }) => {
  await authenticate(page, "soc_analyst");
  await serveIoc(page);
  const checked = {
    ...summary, added: 1179, kept: 1, removed: 0, duplicated: 2, expired: 3, active_total: 1180, ignored_columns: [],
    indicators: 1201, other_objects: 4,
    skipped: [{ code: "REVOKED", count: 5 }, { code: "PATTERN_CONDITION", count: 9 }, { code: "IP_INTERNAL", count: 7 }],
  };
  const sent = await serveImports(page, (route, dryRun) => route.fulfill({ json: {
    ...result(!dryRun), summary: checked,
    skipped_examples: [{ line: 12, column: "", code: "PATTERN_CONDITION", value: "[ipv4-addr:value = '203.0.113.9' AND network-traffic:dst_port = " }],
  } }));
  await page.goto("/ioc");

  await page.getByLabel("Tên danh sách mới").fill("Chiến dịch X");
  await page.getByLabel("Tệp CSV hoặc STIX").setInputFiles(stixFile);
  await page.getByRole("button", { name: "Kiểm tệp" }).click();

  await expect(page.getByText("Nhận 1.180 giá trị từ 1.201 chỉ dấu.")).toBeVisible();
  await expect(page.getByText("Bỏ 14 chỉ dấu: 5 đã bị thu hồi, 9 có thêm điều kiện.")).toBeVisible();
  await expect(page.getByText("Bỏ 7 giá trị: 7 là IP nội bộ.")).toBeVisible();
  await expect(page.getByText("4 đối tượng không phải chỉ dấu.")).toBeVisible();
  await expect(page.getByText("2 giá trị trùng đã gộp.")).toBeVisible();
  await expect(page.getByText("3 giá trị đã hết hạn, sẽ không được đối chiếu.")).toBeVisible();
  const examples = page.getByRole("region", { name: "Chỉ dấu và giá trị bị bỏ qua" });
  const example = examples.getByRole("row", { name: /network-traffic/ });
  await expect(example).toContainText("12");
  await expect(example).toContainText("có thêm điều kiện");
  await page.getByRole("button", { name: "Nhập", exact: true }).click();

  await expect(page.getByRole("status").filter({ hasText: "Đã nhập danh sách “Chiến dịch X”" })).toBeVisible();
  expect(sent).toHaveLength(2);
  for (const request of sent) {
    expect(request.type).toBe("application/json");
    expect(request.query.get("format")).toBe("stix");
    expect(request.query.get("file")).toBe("tin.JSON");
    expect(request.body).toBe(stixFile.buffer.toString("utf8"));
  }
});

test("tệp STIX bị từ chối cả tệp thì nói lý do; server đang bận thì bảo thử lại", async ({ page }) => {
  await authenticate(page, "soc_analyst");
  await serveIoc(page);
  let busy = false;
  await serveImports(page, (route) => busy
    ? route.fulfill({ status: 429, json: { code: "IOC_IMPORT_BUSY", message: "", request_id: "r1" } })
    : route.fulfill({ status: 422, json: {
      code: "IOC_FILE_INVALID", message: "", request_id: "r1", error_count: 1,
      errors: [{ line: 0, column: "", code: "STIX_VERSION", value: "" }],
    } }));
  await page.goto("/ioc");
  await page.getByLabel("Tên danh sách mới").fill("Chiến dịch X");

  // Trần của STIX lớn hơn trần CSV, và được kiểm trước khi gửi.
  await page.getByLabel("Tệp CSV hoặc STIX").setInputFiles({ ...stixFile, buffer: Buffer.alloc(16 * 1024 * 1024 + 1, " ") });
  await page.getByRole("button", { name: "Kiểm tệp" }).click();
  await expect(page.getByText("Tệp STIX lớn hơn 16 MiB.")).toBeVisible();

  await page.getByLabel("Tệp CSV hoặc STIX").setInputFiles(stixFile);
  await page.getByRole("button", { name: "Kiểm tệp" }).click();
  await expect(page.getByRole("alert")).toContainText("Tệp STIX không dùng được nên không nhập gì.");
  await expect(page.getByRole("region", { name: "Lỗi của tệp" }).getByRole("row", { name: /Cả tệp/ })).toContainText("không phải STIX 2.1");

  busy = true;
  await page.getByRole("button", { name: "Kiểm tệp" }).click();
  await expect(page.getByRole("alert")).toContainText("Đang đọc một tệp STIX khác");
});

// Ghi lại các yêu cầu đổi danh sách và trả lời bằng answer.
async function serveChange(page: Page, pattern: RegExp, answer: (route: Route) => Promise<void>) {
  const sent: { method: string; path: string; body: unknown; csrf: string }[] = [];
  await page.route(pattern, async (route) => {
    const request = route.request();
    if (request.method() === "GET") return route.fallback();
    sent.push({
      method: request.method(), path: new URL(request.url()).pathname,
      body: request.postDataJSON(), csrf: request.headers()["x-csrf-token"],
    });
    await answer(route);
  });
  return sent;
}

test("thu hồi và loại trừ đặt cạnh nhau, đòi chọn một cách và ghi lý do", async ({ page }) => {
  await authenticate(page, "soc_analyst");
  await serveIoc(page);
  const revoked = await serveChange(page, /\/api\/v1\/ioc\/revoke$/, (route) => route.fulfill({ json: { lists: 2 } }));
  const excluded = await serveChange(page, /\/api\/v1\/ioc\/exclusions$/, (route) => route.fulfill({ status: 201, json: exclusion }));
  await page.goto("/ioc");
  const open = page.getByRole("button", { name: "Thu hồi hoặc loại trừ 203.0.113.10 trong Nguồn A" });
  const dialog = page.getByRole("dialog", { name: "Tắt IoC 203.0.113.10?" });

  // Escape đóng hộp và trả tiêu điểm về nút đã bấm.
  await open.press("Enter");
  await expect(dialog.getByRole("radio", { name: /^Thu hồi Bản này sai: thu hồi ở mọi danh sách đang có nó\./ })).toBeVisible();
  await expect(dialog.getByRole("radio", { name: /^Loại trừ Với chúng ta/ })).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(dialog).toHaveCount(0);
  await expect(open).toBeFocused();

  await open.click();
  await dialog.getByRole("button", { name: "Xác nhận" }).click();
  await expect(dialog.getByText("Chọn thu hồi hoặc loại trừ.")).toBeVisible();
  await expect(dialog.getByText("Hãy ghi lý do.")).toBeVisible();
  expect(revoked).toHaveLength(0);
  await dialog.getByRole("radio", { name: /^Thu hồi/ }).check();
  await dialog.getByLabel("Lý do").fill("  máy đã sạch ");
  await dialog.getByRole("button", { name: "Thu hồi" }).click();

  await expect(page.getByRole("status").filter({ hasText: "Đã thu hồi 203.0.113.10 ở 2 danh sách." })).toBeVisible();
  await expect(dialog).toHaveCount(0);
  // Dòng của danh sách nhập từ tệp: vẫn là mọi danh sách; server tự xem list_id có phải của một nguồn không.
  expect(revoked).toEqual([{
    method: "POST", path: "/api/v1/ioc/revoke", body: { value: "203.0.113.10", reason: "máy đã sạch", list_id: list.list_id }, csrf: "a".repeat(43),
  }]);

  await open.click();
  await dialog.getByRole("radio", { name: /^Loại trừ/ }).check();
  await dialog.getByLabel("Lý do").fill("máy chủ công cộng");
  await dialog.getByRole("button", { name: "Loại trừ" }).click();
  await expect(page.getByRole("status").filter({ hasText: "Đã loại trừ 203.0.113.10." })).toBeVisible();
  expect(excluded.map((request) => request.body)).toEqual([{ value: "203.0.113.10", reason: "máy chủ công cộng" }]);
});

// Dòng của một nguồn TAXII: thu hồi chỉ ở danh sách đó, nên hộp thoại phải nói giá trị còn được đối chiếu ở đâu (06.17
// mục 23, 26). Tắt nhầm một nửa mà tưởng đã tắt hết là điều câu này phòng.
test("thu hồi ở dòng của nguồn nói chỉ một danh sách và nơi giá trị còn hiệu lực", async ({ page }) => {
  await authenticate(page, "soc_analyst");
  await serveIoc(page);
  const row = { ...entry, list_id: sourceList.list_id, list_name: sourceList.name, source_id: sourceList.source_id };
  let elsewhere: object[] = [row, { ...entry, list_id: "0190f3c2-7a11-7c55-9d0e-0000000000cc", list_name: "Chiến dịch X" }];
  let more: string | null = null;
  let broken = false;
  const asked: string[] = [];
  await page.route(/\/api\/v1\/ioc\/entries(?:\?|$)/, (route) => {
    const query = new URL(route.request().url()).search;
    if (!query.includes("state=active")) return route.fulfill({ json: { items: [row], next_cursor: null } });
    asked.push(query);
    return broken ? route.fulfill({ status: 503, json: { code: "UNAVAILABLE", message: "", request_id: "r1" } })
      : route.fulfill({ json: { items: elsewhere, next_cursor: more } });
  });
  const revoked = await serveChange(page, /\/api\/v1\/ioc\/revoke$/, (route) => route.fulfill({ json: { lists: 1 } }));
  await page.goto("/ioc");
  const open = page.getByRole("button", { name: `Thu hồi hoặc loại trừ 203.0.113.10 trong ${sourceList.name}` });
  const dialog = page.getByRole("dialog", { name: "Tắt IoC 203.0.113.10?" });

  await open.click();
  await expect(dialog.getByRole("radio", { name: `Thu hồi Bản này sai: chỉ thu hồi ở danh sách ${sourceList.name}, tới khi nguồn phát hành bản mới hơn.` })).toBeVisible();
  await expect(dialog.getByRole("status")).toHaveText("Giá trị còn hiệu lực ở: Chiến dịch X. Không bao giờ muốn đối chiếu nó thì chọn Loại trừ.");
  expect(asked).toEqual(["?state=active&value=203.0.113.10"]);
  await dialog.getByRole("radio", { name: /^Thu hồi/ }).check();
  await dialog.getByLabel("Lý do").fill("báo nhầm");
  await dialog.getByRole("button", { name: "Thu hồi" }).click();

  await expect(page.getByRole("status").filter({ hasText: `Đã thu hồi 203.0.113.10 ở danh sách ${sourceList.name}.` })).toBeVisible();
  expect(revoked.map((request) => request.body)).toEqual([{ value: "203.0.113.10", reason: "báo nhầm", list_id: sourceList.list_id }]);

  // Nhiều danh sách hơn một trang: không được nói như thể đã kể hết.
  more = "trang-2";
  await open.click();
  await expect(dialog.getByRole("status")).toContainText("Giá trị còn hiệu lực ở: Chiến dịch X và các danh sách khác.");
  await page.keyboard.press("Escape");

  elsewhere = [row];
  more = null;
  await open.click();
  await expect(dialog.getByRole("status")).toHaveText("Không danh sách nào khác đang đối chiếu giá trị này.");
  await page.keyboard.press("Escape");

  // Không đọc được thì nói là chưa biết, và vẫn thu hồi được.
  broken = true;
  await open.click();
  await expect(dialog.getByRole("status")).toHaveText("Chưa xem được giá trị này còn hiệu lực ở danh sách nào khác.");
  await expect(dialog.getByRole("radio", { name: /^Thu hồi/ })).toBeEnabled();
  await page.keyboard.press("Escape");

  // Mất mạng thì lần đọc bị hoãn, không hỏng: vẫn là chưa biết, không phải "không danh sách nào khác".
  broken = false;
  await page.context().setOffline(true);
  await open.click();
  await expect(dialog.getByRole("status")).toHaveText("Chưa xem được giá trị này còn hiệu lực ở danh sách nào khác.");
  await page.context().setOffline(false);
});

// Detection engine bản cũ bỏ qua list_id và thu hồi ở mọi danh sách: trang phải nói theo số server trả.
test("server thu hồi ở nhiều danh sách hơn thì trang nói đúng số đó", async ({ page }) => {
  await authenticate(page, "soc_analyst");
  await serveIoc(page);
  const row = { ...entry, list_id: sourceList.list_id, list_name: sourceList.name, source_id: sourceList.source_id };
  await page.route(/\/api\/v1\/ioc\/entries(?:\?|$)/, (route) => route.fulfill({ json: { items: [row], next_cursor: null } }));
  await serveChange(page, /\/api\/v1\/ioc\/revoke$/, (route) => route.fulfill({ json: { lists: 3 } }));
  await page.goto("/ioc");

  await page.getByRole("button", { name: `Thu hồi hoặc loại trừ 203.0.113.10 trong ${sourceList.name}` }).click();
  const dialog = page.getByRole("dialog", { name: "Tắt IoC 203.0.113.10?" });
  await dialog.getByRole("radio", { name: /^Thu hồi/ }).check();
  await dialog.getByLabel("Lý do").fill("báo nhầm");
  await dialog.getByRole("button", { name: "Thu hồi" }).click();

  await expect(page.getByRole("status").filter({ hasText: "Đã thu hồi 203.0.113.10 ở 3 danh sách." })).toBeVisible();
});

// Thu hồi ở dòng của nguồn chỉ nhắm dòng đó, nên dòng đã thu hồi chỉ còn cách loại trừ. Dòng của danh sách tệp vẫn thu hồi
// được: ở đó thu hồi nhắm mọi danh sách, và danh sách khác có thể còn giá trị.
test("dòng của nguồn đã thu hồi chỉ còn mời loại trừ", async ({ page }) => {
  await authenticate(page, "soc_analyst");
  await serveIoc(page);
  const gone = { ...entry, state: "revoked", revoked_by: "lan", revoke_reason: "báo nhầm", revoked_at: "2026-12-29T01:00:00.000Z" };
  const row = { ...gone, list_id: sourceList.list_id, list_name: sourceList.name, source_id: sourceList.source_id };
  const active = { ...entry, list_id: "0190f3c2-7a11-7c55-9d0e-0000000000cc", list_name: "Chiến dịch X" };
  await page.route(/\/api\/v1\/ioc\/entries(?:\?|$)/, (route) =>
    route.fulfill({ json: { items: route.request().url().includes("state=active") ? [active] : [gone, row], next_cursor: null } }));
  await page.goto("/ioc");

  await page.getByRole("button", { name: `Loại trừ 203.0.113.10 trong ${sourceList.name}`, exact: true }).click();
  const dialog = page.getByRole("dialog", { name: "Tắt IoC 203.0.113.10?" });
  await expect(dialog.getByText(`Giá trị này đã bị thu hồi ở danh sách ${sourceList.name}.`)).toBeVisible();
  await expect(dialog.getByRole("status")).toContainText("Giá trị còn hiệu lực ở: Chiến dịch X.");
  await expect(dialog.getByRole("radio")).toHaveCount(1);
  await expect(dialog.getByRole("radio", { name: /^Loại trừ/ })).toBeVisible();
  await page.keyboard.press("Escape");

  await page.getByRole("button", { name: `Thu hồi hoặc loại trừ 203.0.113.10 trong ${list.name}` }).click();
  await expect(dialog.getByRole("radio")).toHaveCount(2);
});

// Danh sách của nguồn: lần giao kế sẽ ghi lại, nên trang không mời nhập đè hay xoá (06.17 mục 26).
test("danh sách của nguồn TAXII có nhãn và liên kết, không nhập đè và không xoá được", async ({ page }) => {
  await authenticate(page, "soc_analyst");
  await serveIoc(page);
  await page.route("**/api/v1/ioc/lists", (route) => route.fulfill({ json: { items: [list, sourceList] } }));
  const sent = await serveImports(page, (route) => route.fulfill({
    status: 409, json: { code: "IOC_LIST_FROM_SOURCE", message: "", request_id: "r1" },
  }));

  await page.goto("/ioc");

  const lists = page.getByRole("region", { name: "Các danh sách IoC" });
  const row = lists.getByRole("row", { name: /CERT-A/ });
  await expect(row).toContainText("Nguồn TAXII");
  await expect(row.getByRole("link", { name: "Trang Tích hợp" })).toHaveAttribute("href", "/integrations");
  await expect(lists.getByRole("button", { name: "Xoá danh sách CERT-A" })).toHaveCount(0);
  await expect(lists.getByRole("button", { name: "Xoá danh sách Nguồn A" })).toBeVisible();
  await expect(page.getByLabel("Nhập vào danh sách").getByRole("option")).toHaveText(["Danh sách mới", "Nguồn A"]);

  // Gõ tên trùng danh sách của nguồn: không khuyên chọn nó ở ô trên, vì nó không có ở đó.
  await page.getByLabel("Tên danh sách mới").fill("cert-a");
  await page.getByLabel("Tệp CSV").setInputFiles(file);
  await page.getByRole("button", { name: "Kiểm tệp" }).click();
  await expect(page.getByText("Tên này là danh sách của một nguồn TAXII. Đặt tên khác.")).toBeVisible();
  expect(sent).toHaveLength(0);

  // Nguồn vừa được thêm sau lúc trang đọc danh sách: server từ chối và trang nói vì sao.
  await page.getByLabel("Tên danh sách mới").fill("CERT-B");
  await page.getByRole("button", { name: "Kiểm tệp" }).click();
  await expect(page.getByRole("alert")).toContainText("do một nguồn TAXII giữ");
});

test("bỏ loại trừ và xoá danh sách kèm lý do; danh sách vừa đổi thì nói rõ", async ({ page }) => {
  await authenticate(page, "administrator");
  await serveIoc(page);
  const removed = await serveChange(page, /\/api\/v1\/ioc\/exclusions\/[^?]+$/, (route) => route.fulfill({ json: { scan_id: "" } }));
  let stale = true;
  const deleted = await serveChange(page, /\/api\/v1\/ioc\/lists\/[^?]+$/, (route) => stale
    ? route.fulfill({ status: 409, json: { code: "IOC_LIST_CHANGED", message: "", request_id: "r1" } })
    : route.fulfill({ status: 204 }));
  await page.goto("/ioc");

  await page.getByRole("button", { name: "Bỏ loại trừ 2001:db8::1" }).click();
  const unexclude = page.getByRole("dialog", { name: "Bỏ loại trừ 2001:db8::1?" });
  await unexclude.getByLabel("Lý do").fill("đối chiếu lại");
  await unexclude.getByRole("button", { name: "Bỏ loại trừ" }).click();
  await expect(page.getByRole("status").filter({ hasText: "Đã bỏ loại trừ 2001:db8::1." })).toBeVisible();
  // Dấu hai chấm để nguyên trong đường dẫn: Gateway từ chối đường dẫn mã hoá khác dạng chuẩn.
  expect(removed).toEqual([{ method: "DELETE", path: "/api/v1/ioc/exclusions/2001:db8::1", body: { reason: "đối chiếu lại" }, csrf: "a".repeat(43) }]);

  await page.getByRole("button", { name: "Xoá danh sách Nguồn A" }).click();
  const remove = page.getByRole("dialog", { name: "Xoá danh sách Nguồn A?" });
  await expect(remove).toContainText("Xoá 5 IoC của danh sách này, gồm 4 đang hiệu lực.");
  await remove.getByLabel("Lý do").fill("hết dùng");
  await remove.getByRole("button", { name: "Xoá danh sách" }).click();
  await expect(remove.getByRole("alert")).toContainText("vừa được nhập ở nơi khác");

  stale = false;
  await remove.getByRole("button", { name: "Xoá danh sách" }).click();
  await expect(page.getByRole("status").filter({ hasText: "Đã xoá danh sách Nguồn A." })).toBeVisible();
  expect(deleted[1]).toEqual({ method: "DELETE", path: `/api/v1/ioc/lists/${list.list_id}`, body: { revision: 2, reason: "hết dùng" }, csrf: "a".repeat(43) });
});

// Luật tạm dừng thì IoC không được đối chiếu: trang IoC phải nói ra, không thì người nhập tin là đã được canh
// (06.17 mục 9).
test("luật đối chiếu đang tạm dừng thì trang IoC nói rõ IoC chưa được đối chiếu", async ({ page }) => {
  await authenticate(page, "read_only");
  await serveIoc(page);
  await serveIocRule(page, { mode: "paused", resume_mode: "alert" });

  await page.goto("/ioc");

  const warning = page.getByRole("region", { name: "Tình trạng đối chiếu" });
  await expect(warning).toContainText("Luật Đối chiếu IoC đang tạm dừng: IoC chưa được đối chiếu.");
  await expect(warning).toContainText("Sự kiện vào kho từ 09:00:00"); // 02:00Z theo giờ Việt Nam.
  await expect(warning.getByRole("link", { name: "Mở luật Đối chiếu IoC" })).toHaveAttribute("href", `/rules/${iocRuleID}`);
});

test("đoạn tạm dừng chưa quét bù được nêu kể cả khi luật đã chạy lại", async ({ page }) => {
  await authenticate(page, "soc_analyst");
  await serveIoc(page);
  // Đoạn đã bỏ qua là quyết định của người, không nhắc lại.
  await serveIocRule(page, {}, [pausedGap, { ...pausedGap, scan_id: "0190f3c2-7a11-7c55-9d0e-000000000010", state: "skipped", from: "2026-12-24T05:00:00.000Z" }]);

  await page.goto("/ioc");

  const warning = page.getByRole("region", { name: "Tình trạng đối chiếu" });
  await expect(warning).toContainText("chưa được đối chiếu");
  await expect(warning).toContainText("09:00:00");
  await expect(warning).toContainText("10:30:00");
  await expect(warning).not.toContainText("12:00:00");
  await expect(warning).not.toContainText("đang tạm dừng");
});

test("không đọc được tình trạng luật thì trang IoC nói là chưa biết, không im lặng", async ({ page }) => {
  await authenticate(page, "read_only");
  await serveIoc(page);
  await page.route(`**/api/v1/rules/${iocRuleID}`, (route) => route.fulfill({ status: 503, json: { code: "TEMPORARILY_UNAVAILABLE" } }));

  await page.goto("/ioc");

  await expect(page.getByRole("region", { name: "Tình trạng đối chiếu" })).toContainText("Chưa biết IoC có đang được đối chiếu hay không");
});

// Nhập xong chưa phải là đã đối chiếu sự kiện cũ: mỗi danh sách nói phần đối chiếu lùi còn bao nhiêu, và chỉ khi
// xong mới mời xem cảnh báo, để người nhập không tưởng "chưa có cảnh báo" nghĩa là "không máy nào dính".
test("mỗi danh sách hiện tiến độ đối chiếu lùi, xong thì có liên kết tới cảnh báo IoC", async ({ page }) => {
  await authenticate(page, "read_only");
  await serveIoc(page);
  const other = (n: number, edit: object) => ({ ...list, list_id: `0190f3c2-7a11-7c55-9d0e-00000000000${n}`, ...edit });
  let remaining = 5 * 86_400;
  await page.route("**/api/v1/ioc/lists", (route) => route.fulfill({ json: { items: [
    other(1, { name: "Đang dò", retro_remaining_seconds: remaining }),
    other(2, { name: "Có đoạn treo", retro_incomplete: true }),
    other(3, { name: "Đã dò xong" }),
  ] } }));

  await page.goto("/ioc");

  const lists = page.getByRole("region", { name: "Các danh sách IoC" });
  await expect(lists.getByRole("columnheader", { name: "Đối chiếu lùi" })).toBeVisible();
  const running = lists.getByRole("row", { name: /Đang dò/ });
  await expect(running).toContainText("Đang tìm trong 7 ngày qua: đã xong 2 ngày");
  await expect(running.getByRole("link", { name: "Xem cảnh báo IoC" })).toHaveCount(0);
  const held = lists.getByRole("row", { name: /Có đoạn treo/ });
  await expect(held).not.toContainText("Đã tìm hết");
  await expect(held.getByRole("link", { name: "Có đoạn chờ quyết" })).toHaveAttribute("href", `/rules/${iocRuleID}`);
  const done = lists.getByRole("row", { name: /Đã dò xong/ });
  await expect(done).toContainText("Đã tìm hết 7 ngày qua");
  await expect(done.getByRole("link", { name: "Xem cảnh báo IoC" })).toHaveAttribute("href", "/alerts?source=ioc&status=all");

  // Đang dò thì trang tự đọc lại, người xem không phải tải lại trang.
  remaining = 0;
  await expect(running).toContainText("Đã tìm hết 7 ngày qua", { timeout: 15_000 });
});

// Luật Đối chiếu IoC không có câu truy vấn để thu hẹp: đoạn quá nhiều kết quả thì việc làm được là bỏ IoC gây nhiễu.
test("đoạn quá nhiều kết quả của luật đối chiếu chỉ sang việc thu hồi hoặc loại trừ IoC", async ({ page }) => {
  await authenticate(page, "soc_analyst");
  await serveIocRule(page, {}, [{ ...pausedGap, reason: "overflow" }]);

  await page.goto(`/rules/${iocRuleID}`);

  const gaps = page.getByRole("region", { name: "Khoảng trống phát hiện" });
  await expect(gaps).toContainText("thu hồi hoặc loại trừ IoC gây nhiễu trước rồi mới quét bù");
  await expect(gaps).not.toContainText("thu hẹp luật");
});

const alertID = "e".repeat(64);
const iocAlert = {
  alert_id: alertID, source: "ioc", rule_id: iocRuleID, rule_version: 1, title: "Phát hiện IoC 203.0.113.10",
  attack: [], severity_id: 3, risk_score: 70, entity_fields: ["edr.ioc", "edr.agent_id"],
  entity_value: JSON.stringify(["203.0.113.10", "7dcff4ce-88bf-463e-8482-e9bf56ed7af1"]), event_count: 1, partial: false,
  first_seen_at: "2026-12-24T02:00:00.000Z", last_seen_at: "2026-12-24T02:00:00.000Z", last_received_at: "2026-12-24T02:00:05.000Z",
  status: "new", status_seq: 1, events_after_close: null, still_active: false, account_name: "", agent_count: 0, latest_hostname: "",
  description: "Máy chủ điều khiển", agents: [], agents_outside_scope: false, observables: [], events: [], pulses: [], history: [],
  ioc: { kind: "ip", value: "203.0.113.10", lists: ["Nguồn A", "Chiến dịch X"] },
};

// Giả các tuyến của trang chi tiết một cảnh báo IoC.
async function serveAlert(page: Page) {
  await page.route(/\/api\/v1\/machines(?:\?|$)/, (route) => route.fulfill({ json: { items: [], next_cursor: null } }));
  await serveTree(page, []);
  await page.route(`**/api/v1/alerts/${alertID}`, (route) => route.fulfill({ json: iocAlert }));
}

// Người trực mở cảnh báo phải biết IoC thuộc danh sách nào và đi được tới đúng IoC đó (06.17 mục 6, 8).
test("chi tiết cảnh báo IoC nói danh sách nào có IoC và mở được đúng IoC đó", async ({ page }) => {
  await authenticate(page, "read_only");
  await serveAlert(page);
  const asked = await serveIoc(page);
  await page.goto(`/alerts/${alertID}`);

  const section = page.getByRole("region", { name: "IoC đã khớp" });
  await expect(section).toContainText("Địa chỉ IP");
  await expect(section).toContainText("203.0.113.10");
  await expect(section).toContainText("Nguồn A, Chiến dịch X");
  await expect(section.getByRole("button", { name: "Thu hồi hoặc loại trừ" })).toHaveCount(0); // Read-only không đổi được.

  await section.getByRole("link", { name: "Mở IoC" }).click();
  await expect(page).toHaveURL("/ioc?value=203.0.113.10");
  await expect.poll(() => asked.at(-1)).toBe("?value=203.0.113.10");
  await expect(page.getByText("Đang xem đúng IoC 203.0.113.10")).toBeVisible();
  await page.getByRole("button", { name: "Xem mọi IoC" }).click();
  await expect(page).toHaveURL("/ioc");
});

test("trên cảnh báo IoC, người viết luật thu hồi hoặc loại trừ ngay bằng hộp thoại của trang IoC", async ({ page }) => {
  await authenticate(page, "soc_analyst");
  await serveAlert(page);
  const revoked = await serveChange(page, /\/api\/v1\/ioc\/revoke$/, (route) => route.fulfill({ json: { lists: 2 } }));
  await page.goto(`/alerts/${alertID}`);

  await page.getByRole("region", { name: "IoC đã khớp" }).getByRole("button", { name: "Thu hồi hoặc loại trừ" }).click();
  const dialog = page.getByRole("dialog", { name: "Tắt IoC 203.0.113.10?" });
  await dialog.getByRole("radio", { name: /^Thu hồi/ }).check();
  await dialog.getByLabel("Lý do").fill("báo nhầm");
  await dialog.getByRole("button", { name: "Thu hồi" }).click();

  await expect(page.getByRole("status").filter({ hasText: "Đã thu hồi 203.0.113.10 ở 2 danh sách." })).toBeVisible();
  await expect(dialog).toHaveCount(0);
  expect(revoked.map((request) => request.body)).toEqual([{ value: "203.0.113.10", reason: "báo nhầm" }]);
});

test("IoC không còn trong danh sách nào thì trang IoC nói rõ", async ({ page }) => {
  await authenticate(page, "read_only");
  await serveIoc(page);
  await page.route(/\/api\/v1\/ioc\/entries(?:\?|$)/, (route) => route.fulfill({ json: { items: [], next_cursor: null } }));
  await page.goto("/ioc?value=198.51.100.9");

  await expect(page.getByRole("status").filter({ hasText: "IoC này không còn trong danh sách nào" })).toBeVisible();
});

test("trang IoC hiện lần khớp gần nhất của từng IoC", async ({ page }) => {
  await authenticate(page, "read_only");
  await serveIoc(page);
  await page.route(/\/api\/v1\/ioc\/entries(?:\?|$)/, (route) => route.fulfill({ json: { next_cursor: null, items: [
    { ...entry, last_match_at: "2026-12-24T02:30:00.000Z" }, { ...entry, value: "198.51.100.20" },
  ] } }));
  await page.goto("/ioc");

  const entries = page.getByRole("region", { name: "Các IoC" });
  await expect(entries.getByRole("columnheader", { name: "Khớp gần nhất" })).toBeVisible();
  await expect(entries.getByRole("row", { name: /203\.0\.113\.10/ })).toContainText("09:30:00");
  await expect(entries.getByRole("row", { name: /198\.51\.100\.20/ })).toContainText("Chưa thấy");
  await expect(page.getByText(/chỉ tính các Máy trong phạm vi/)).toBeVisible();
});

test("tệp STIX không còn giá trị nào thì cho thấy chỗ bị bỏ và lý do", async ({ page }) => {
  await authenticate(page, "soc_analyst");
  await serveIoc(page);
  await serveImports(page, (route) => route.fulfill({ status: 422, json: {
    code: "IOC_FILE_INVALID", message: "", request_id: "r1", error_count: 2,
    errors: [
      { line: 0, column: "", code: "STIX_NO_VALUES", value: "" },
      { line: 4, column: "", code: "PATTERN_CONDITION", value: "[network-traffic:dst_ref.type = 'ipv4-addr' AND …" },
    ],
  } }));
  await page.goto("/ioc");
  await page.getByLabel("Tên danh sách mới").fill("Chiến dịch X");
  await page.getByLabel("Tệp CSV hoặc STIX").setInputFiles(stixFile);
  await page.getByRole("button", { name: "Kiểm tệp" }).click();

  const problems = page.getByRole("region", { name: "Lỗi của tệp" });
  await expect(problems.getByRole("columnheader")).toHaveText(["Đối tượng", "Lý do", "Mẫu"]);
  await expect(problems.getByRole("row", { name: /Cả tệp/ })).toContainText("Không có IoC nào dùng được");
  await expect(problems.getByRole("row", { name: /^4 / })).toContainText("có thêm điều kiện");
  await expect(problems.getByRole("row", { name: /^4 / })).toContainText("network-traffic:dst_ref.type");
});
