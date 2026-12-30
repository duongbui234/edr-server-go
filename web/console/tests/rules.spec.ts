import { fileURLToPath } from "node:url";
import { expect, test, type Page, type Route } from "@playwright/test";
import type { AlertDetail } from "../src/alerts/contracts";
import type { Rule, RuleDetail, RuleHealth, RuleList, Scan } from "../src/rules/contracts";
import { serveTree } from "./groups";

const now = "2026-12-23T03:00:00.000Z";

// Tình trạng của một luật đang chạy tốt; edit đổi phần mà từng ca cần.
function health(edit: Partial<RuleHealth> = {}): RuleHealth {
  return {
    last_ok_at: "2026-12-23T02:59:50.000Z", scanned_to: "2026-12-23T02:59:45.000Z",
    failures: 0, last_error: "", open_gaps: 0, unscanned_seconds: 0, behind: false, ...edit,
  };
}

// Luật mẫu thứ n: một luật lọc SOC đang bật cảnh báo và chạy tốt.
function rule(n: number, edit: Partial<Rule> = {}): Rule {
  return {
    rule_id: `0190f3c2-7a11-7c55-9d0e-${String(n).padStart(12, "0")}`, source: "soc", mode: "alert", version: 1, change_seq: 1,
    matches_today: 0, health: health(), name: `Luật ${n}`, description: "", query: `class_uid=1007 process.name="tool${n}.exe"`,
    every_seconds: 60, window_seconds: 0, alert_per_event: false, entity_fields: ["edr.agent_id"],
    group_seconds: 86_400, cooldown_seconds: 300, severity_id: 4, risk_score: 70, attack: [], ...edit,
  };
}

test.use({ timezoneId: "Asia/Ho_Chi_Minh" });

// Dựng phiên. Mặc định là Read-only, vai trò ít quyền nhất vẫn phải xem được luật.
async function authenticate(page: Page, role = "read_only") {
  await page.route("**/api/v1/auth/session", (route) => route.fulfill({ json: {
    user_id: "aaf55c44-85fa-4e20-9ab0-69b04c48350a", role,
    password_change_required: false, csrf_token: "a".repeat(43),
    idle_expires_at: "2027-01-01T00:00:00Z", absolute_expires_at: "2027-01-01T12:00:00Z",
  } }));
  await page.route("**/api/v1/auth/session/activity", (route) => route.fulfill({ status: 204 }));
  await page.route("**/api/v1/alerts/summary", (route) => route.fulfill({ json: { still_active: 0, tallies: [] } }));
  // Trang chi tiết luật hỏi cả lượt thử trên dữ liệu cũ. Mặc định là chưa có lượt nào; ca cần thì đăng ký
  // tuyến khác sau, Playwright ưu tiên tuyến đăng ký sau cùng.
  await page.route("**/api/v1/rules/*/scans", (route) => route.fulfill({ json: { items: [] } }));
}

// Một trang của danh sách luật đúng khuôn API Gateway; mặc định là trang duy nhất, không luật lỗi, không gói nào.
function listPage(items: Rule[], edit: Partial<RuleList> = {}): RuleList {
  return {
    items, next_page_token: "", total: items.length, failing: 0, behind: 0, package_names: [], dropped_drafts: 0, ...edit,
  };
}

// Giả tuyến danh sách luật. answer nhận tham số của lượt đọc, trả một trang hoặc một số là mã lỗi HTTP.
async function serveRules(page: Page, answer: (query: URLSearchParams) => RuleList | number) {
  await page.route(/\/api\/v1\/rules(?:\?|$)/, (route) => {
    const result = answer(new URL(route.request().url()).searchParams);
    return typeof result === "number"
      ? route.fulfill({ status: result, json: { code: "TEMPORARILY_UNAVAILABLE" } })
      : route.fulfill({ json: result });
  });
}

test("trang Luật hiện mỗi luật cùng truy vấn, phiên bản, cách gộp, mức độ, lần chạy cuối và số khớp", async ({ page }) => {
  await authenticate(page);
  await serveRules(page, () => listPage([
    rule(1, {
      name: "Tải tệp bằng certutil", version: 3, matches_today: 12, severity_id: 4, risk_score: 70,
      query: 'class_uid=1007 process.cmd_line="*certutil*"', entity_fields: ["edr.agent_id"], group_seconds: 86_400, cooldown_seconds: 300,
    }),
    rule(2, {
      name: "Cảnh báo tại máy", source: "system", mode: "trial", severity_id: 0, risk_score: 0,
      query: 'class_uid=2004 edr.stream="ALERT"', entity_fields: ["edr.agent_id", "finding_info.types"],
    }),
  ]));

  await page.goto("/alerts");
  await page.getByRole("navigation", { name: "Điều hướng chính" }).getByRole("link", { name: "Luật" }).click();
  await expect(page).toHaveURL("/rules");
  await expect(page.getByRole("heading", { name: "Luật", level: 1 })).toBeFocused();

  const certutil = page.getByRole("row", { name: /Tải tệp bằng certutil/ });
  await expect(certutil).toContainText('class_uid=1007 process.cmd_line="*certutil*"');
  await expect(certutil).toContainText("Phiên bản 3");
  await expect(certutil).toContainText("Theo Máy");
  await expect(certutil).toContainText("mỗi cảnh báo gộp trong 1 ngày");
  await expect(certutil).toContainText("Cao");
  await expect(certutil).toContainText("70");
  await expect(certutil).toContainText("Bật cảnh báo");
  await expect(certutil).toContainText("SOC");
  await expect(certutil).toContainText("09:59:50"); // 02:59:50Z theo giờ Việt Nam.
  await expect(certutil).toContainText("12");
  await expect(certutil).toContainText("Bình thường");

  const atHost = page.getByRole("row", { name: /Cảnh báo tại máy/ });
  await expect(atHost).toContainText("Hệ thống");
  await expect(atHost).toContainText("Chạy thử");
  await expect(atHost).toContainText("Theo Máy, Loại phát hiện");
  await expect(atHost).toContainText("Lấy từ sự kiện");
});

test("luật đang lỗi và luật chậm lịch đứng đầu theo thứ tự server, được đánh dấu và đếm riêng", async ({ page }) => {
  await authenticate(page);
  // Server đã xếp sẵn: đang lỗi, chậm lịch, rồi theo tên. Trang giữ nguyên thứ tự đó.
  await serveRules(page, () => listPage([
    rule(3, { name: "C đang lỗi", health: health({ failures: 4, last_error: "quá hạn bộ nhớ của truy vấn", behind: true, last_ok_at: null }) }),
    rule(2, { name: "B chậm lịch", health: health({ behind: true, last_ok_at: "2026-12-23T02:00:00.000Z" }) }),
    rule(1, { name: "A chạy tốt" }),
    rule(4, { name: "D còn khoảng trống", health: health({ open_gaps: 2 }) }),
    rule(5, { name: "E tạm dừng", mode: "paused" }),
    rule(6, { name: "F còn nháp", mode: "draft", health: null }),
  ], { failing: 1, behind: 1 }));
  await page.goto("/rules");

  await expect(page.getByRole("status").filter({ hasText: "đang lỗi" })).toHaveText("1 luật đang lỗi, 1 luật chậm lịch.");
  const rows = page.getByRole("row");
  await expect(rows).toHaveCount(7); // Một hàng tiêu đề và sáu luật.
  await expect(rows.nth(1)).toContainText("C đang lỗi");
  await expect(rows.nth(1)).toContainText("Đang lỗi");
  await expect(rows.nth(1)).toContainText("quá hạn bộ nhớ của truy vấn");
  await expect(rows.nth(1)).toContainText("Lỗi liên tiếp: 4");
  await expect(rows.nth(1)).toContainText("Chưa chạy lần nào");
  await expect(rows.nth(1)).not.toContainText("Bình thường");
  await expect(rows.nth(2)).toContainText("B chậm lịch");
  await expect(rows.nth(2)).toContainText("Chậm lịch");
  await expect(rows.nth(2)).not.toContainText("Bình thường");
  await expect(rows.nth(3)).toContainText("A chạy tốt");
  await expect(rows.nth(3)).toContainText("Bình thường");
  await expect(rows.nth(4)).toContainText("D còn khoảng trống");
  await expect(rows.nth(4)).toContainText("2 đoạn chưa quét");
  await expect(rows.nth(4)).not.toContainText("Bình thường");
  await expect(rows.nth(5)).toContainText("Không quét");
  await expect(rows.nth(5)).not.toContainText("Bình thường");
  await expect(rows.nth(6)).toContainText("Không quét");
});

test("không có luật lỗi thì nói rõ; API lỗi thì có nút thử lại", async ({ page }) => {
  await authenticate(page);
  let failing = true;
  await serveRules(page, () => failing ? 503 : listPage([rule(1)]));
  await page.goto("/rules");
  await expect(page.getByRole("alert")).toBeVisible();
  failing = false;
  await page.getByRole("button", { name: "Thử lại" }).click();
  await expect(page.getByRole("status").filter({ hasText: "đang lỗi" })).toHaveText("Không có luật đang lỗi hay chậm lịch.");
  await expect(page.getByRole("alert")).toHaveCount(0);
});

test("trang Luật tự làm mới 30 giây", async ({ page }) => {
  await page.clock.install({ time: new Date(now) });
  await authenticate(page);
  let name = "Luật 1";
  await serveRules(page, () => listPage([rule(1, { name })]));
  await page.goto("/rules");
  await expect(page.getByRole("link", { name: "Luật 1" })).toBeVisible();
  name = "Luật vừa đổi tên";
  await page.clock.fastForward(30_000);
  await expect(page.getByRole("link", { name: "Luật vừa đổi tên" })).toBeVisible();
});

// Chi tiết của một luật có hai phiên bản: bản tạo sẵn và một bản người dùng sửa.
function detail(item: Rule): RuleDetail {
  const { rule_id: _id, source: _source, mode: _mode, version: _version, change_seq: _seq, matches_today: _matches, health: _health, ...content } = item;
  return {
    ...item, versions: [
      { ...content, version: 2, created_by: "aaf55c44-85fa-4e20-9ab0-69b04c48350a", created_at: "2026-12-23T01:00:00.000Z" },
      { ...content, query: 'class_uid=1007 process.name="certutil.exe"', version: 1, created_by: "system", created_at: "2026-12-22T01:00:00.000Z" },
    ],
  };
}

const certutil = rule(1, {
  name: "Tải tệp bằng certutil", description: "certutil được dùng để tải tệp từ ngoài vào.", version: 2,
  query: 'class_uid=1007 process.cmd_line="*certutil*"', attack: ["T1105"], matches_today: 3,
  health: health({ open_gaps: 1 }),
});

// Giả tuyến chi tiết: biết đúng một luật, ID khác trả 404 như API Gateway.
async function serveRule(page: Page, item: Rule) {
  await page.route("**/api/v1/rules/*", (route) => new URL(route.request().url()).pathname.endsWith(item.rule_id)
    ? route.fulfill({ json: detail(item) })
    : route.fulfill({ status: 404, json: { code: "RULE_NOT_FOUND" } }));
}

test("mở một luật xem truy vấn, lịch chạy, cách gộp và mọi phiên bản", async ({ page }) => {
  await authenticate(page);
  await serveRules(page, () => listPage([certutil]));
  await serveRule(page, certutil);
  await page.goto("/rules");
  await page.getByRole("link", { name: "Tải tệp bằng certutil" }).click();
  await expect(page).toHaveURL(`/rules/${certutil.rule_id}`);
  await expect(page.getByRole("heading", { name: "Chi tiết luật", level: 1 })).toBeFocused();
  const record = page.getByRole("region", { name: "Tải tệp bằng certutil" });
  await expect(record).toContainText("certutil được dùng để tải tệp từ ngoài vào.");
  await expect(record).toContainText('class_uid=1007 process.cmd_line="*certutil*"');
  await expect(record).toContainText("Bật cảnh báo");
  await expect(record).toContainText("Mỗi 1 phút");
  await expect(record).toContainText("Theo Máy");
  await expect(record).toContainText("5 phút"); // Giãn cách giữa hai lần cập nhật.
  await expect(record).toContainText("T1105");
  await expect(record).toContainText("1 đoạn chưa quét");
  await expect(record.getByRole("link", { name: "Cảnh báo của luật này" }))
    .toHaveAttribute("href", `/alerts?rule_id=${certutil.rule_id}&status=all`);

  const versions = page.getByRole("group", { name: "Các phiên bản" }).getByRole("row");
  await expect(versions).toHaveCount(3); // Một hàng tiêu đề và hai phiên bản.
  await expect(versions.nth(1)).toContainText("aaf55c44-85fa-4e20-9ab0-69b04c48350a");
  await expect(versions.nth(2)).toContainText('class_uid=1007 process.name="certutil.exe"');
  await expect(versions.nth(2)).toContainText("Tạo sẵn");

  await page.getByRole("link", { name: "Về danh sách luật" }).click();
  await expect(page).toHaveURL("/rules");
});

test("ID luật lạ hoặc sai dạng thì báo rõ, không hiện hồ sơ", async ({ page }) => {
  await authenticate(page);
  await serveRule(page, certutil);
  await page.goto("/rules/0190f3c2-7a11-7c55-9d0e-000000000009");
  await expect(page.getByRole("alert")).toHaveText("Không tìm thấy luật. Luật có thể đã bị xoá.");
  await page.goto("/rules/khong-phai-uuid");
  await expect(page.getByRole("alert")).toHaveText("Mã luật không hợp lệ.");
});

// Một cảnh báo do certutil sinh ra; edit đổi nơi phát hiện.
function alertOf(edit: Partial<AlertDetail>): AlertDetail {
  return {
    alert_id: "1".padStart(64, "0"), source: "rule", rule_id: certutil.rule_id, rule_version: 1, title: certutil.name,
    attack: [], severity_id: 4, risk_score: 70, entity_fields: ["edr.agent_id"], entity_value: "7dcff4ce-88bf-463e-8482-e9bf56ed7af1",
    event_count: 1, partial: false, first_seen_at: now, last_seen_at: now, last_received_at: now, status: "new", status_seq: 1,
    events_after_close: null, still_active: false, account_name: "", agent_count: 1, latest_hostname: "KT-05",
    description: "", agents: [], agents_outside_scope: false, observables: [], events: [], pulses: [], history: [], ioc: null, ...edit,
  };
}

test("từ cảnh báo mở được luật đã sinh ra nó", async ({ page }) => {
  await authenticate(page);
  await serveRule(page, certutil);
  let source: AlertDetail["source"] = "rule";
  await page.route(/\/api\/v1\/machines(?:\?|$)/, (route) => route.fulfill({ json: { items: [], next_cursor: null } }));
  await serveTree(page, []);
  await page.route("**/api/v1/alerts/0*", (route) => route.fulfill({ json: alertOf({ source }) }));
  const open = page.getByRole("link", { name: "Mở luật này" });

  await page.goto(`/alerts/${alertOf({}).alert_id}`);
  await open.click();
  await expect(page).toHaveURL(`/rules/${certutil.rule_id}`);
  await expect(page.getByRole("region", { name: "Tải tệp bằng certutil" })).toBeVisible();

  // Cảnh báo tại máy do một luật hệ thống chuyển thẳng, nên cũng mở được.
  source = "endpoint";
  await page.goto(`/alerts/${alertOf({}).alert_id}`);
  await expect(open).toBeVisible();

  // Cảnh báo hệ thống về Agent hay tài khoản không có luật trên trang Luật.
  source = "system";
  await page.goto(`/alerts/${alertOf({}).alert_id}`);
  await expect(page.getByRole("link", { name: "Cảnh báo cùng luật này" })).toBeVisible();
  await expect(open).toHaveCount(0);
});

// Một lời gọi ghi mà trang đã gửi.
type Sent = { path: string; body: Record<string, unknown>; csrf: string | undefined };

// Giả ba tuyến ghi của trang Luật. Mặc định câu nào cũng đúng và lưu được thành luật saved; check và save
// đổi câu trả lời. Trả danh sách lời gọi lưu, không gồm lời gọi kiểm.
async function serveWrites(page: Page, {
  saved = rule(7), check = () => [] as object[], save,
}: { saved?: Rule; check?: (query: string) => object[]; save?: () => { status: number; json: object } } = {}) {
  const sent: Sent[] = [];
  await page.route(/\/api\/v1\/rules(\/[^/]+\/versions|\/check)?(?:\?|$)/, async (route) => {
    const request = route.request();
    if (request.method() !== "POST") return route.fallback(); // Để serveRules trả danh sách.
    const path = new URL(request.url()).pathname;
    const body = request.postDataJSON() as Record<string, unknown>;
    if (path.endsWith("/check")) return route.fulfill({ json: { problems: check(String(body.query)) } });
    sent.push({ path, body, csrf: request.headers()["x-csrf-token"] });
    return route.fulfill(save?.() ?? { status: path.endsWith("/versions") ? 200 : 201, json: saved });
  });
  return sent;
}

// Vị trí tính bằng byte UTF-8, như server trả.
const bytes = (text: string) => new TextEncoder().encode(text).length;
const unknownField = (before: string, field: string) => ({
  reason: "FIELD_UNKNOWN", offset: bytes(before), length: bytes(field), message: `không có trường "${field}"`,
});

test("câu sai được gạch chân đúng chỗ kể cả khi có chữ có dấu, sửa xong thì hết", async ({ page }) => {
  await authenticate(page, "soc_analyst");
  await serveRules(page, () => listPage([]));
  const before = 'process.cmd_line="*tải về 🔒*" ';
  await serveWrites(page, { check: (query) => query === `${before}đâu=1` ? [unknownField(before, "đâu")] : [] });

  await page.goto("/rules");
  await page.getByRole("link", { name: "Tạo luật" }).click();
  await expect(page).toHaveURL("/rules/new");
  await expect(page.getByRole("heading", { name: "Tạo luật", level: 1 })).toBeFocused();

  const query = page.getByRole("textbox", { name: "Truy vấn" });
  await query.fill(`${before}đâu=1`);
  await expect(page.locator("mark")).toHaveText("đâu");
  await expect(query).toHaveAttribute("aria-invalid", "true");
  await expect(query).toHaveAccessibleDescription(/«đâu»: không có trường "đâu"/);

  await query.fill("class_uid=1007");
  await expect(page.locator("mark")).toHaveCount(0);
  await expect(query).toHaveAttribute("aria-invalid", "false");
});

test("tạo luật lọc và luật đếm gửi đúng nội dung rồi mở luật vừa lưu", async ({ page }) => {
  await authenticate(page, "administrator");
  await serveRules(page, () => listPage([]));
  const saved = rule(7, { name: "Dò mật khẩu", mode: "draft", health: null });
  await serveRule(page, saved);
  const sent = await serveWrites(page, { saved });
  await page.goto("/rules/new");

  await page.getByLabel("Tên luật").fill("Dò mật khẩu");
  await page.getByLabel("Mô tả").fill("Một IP thử quá nhiều lần.");
  const query = "class_uid=3002 status_id=2 | stats count by src_endpoint.ip | where count>=10";
  await page.getByRole("textbox", { name: "Truy vấn" }).fill(query);
  await page.getByLabel("Gộp theo trường").fill("user.name");
  await page.getByLabel("Cửa sổ đếm", { exact: true }).fill("10");
  // Luật đếm gộp theo thứ được đếm, nên hai lựa chọn gộp bị khoá.
  await expect(page.getByLabel("Gộp theo trường")).toBeDisabled();
  await expect(page.getByLabel("Mỗi sự kiện một cảnh báo")).toBeDisabled();
  await page.getByLabel("Cửa sổ gộp", { exact: true }).fill("2");
  await page.getByLabel("Đơn vị của cửa sổ gộp").selectOption("d");
  await page.getByLabel("Giãn cách cập nhật", { exact: true }).fill("0");
  await page.getByLabel("Mức độ").selectOption("4");
  await page.getByLabel("Điểm rủi ro").fill("60");
  await page.getByLabel("Mã MITRE ATT&CK").fill("T1110, T1110.003");
  await page.getByRole("button", { name: "Lưu luật" }).click();

  await expect(page).toHaveURL(`/rules/${saved.rule_id}`);
  await expect(page.getByRole("region", { name: "Dò mật khẩu" })).toBeVisible();
  expect(sent).toEqual([{ path: "/api/v1/rules", csrf: "a".repeat(43), body: {
    name: "Dò mật khẩu", description: "Một IP thử quá nhiều lần.", query, every_seconds: 60, window_seconds: 600,
    alert_per_event: false, entity_fields: [], group_seconds: 172_800, cooldown_seconds: 0, severity_id: 4, risk_score: 60,
    attack: ["T1110", "T1110.003"],
  } }]);
});

test("cửa sổ gộp và thời gian chờ ngoài khoảng bị chặn ngay, không gửi gì", async ({ page }) => {
  await authenticate(page, "soc_analyst");
  const sent = await serveWrites(page);
  await page.goto("/rules/new");
  await page.getByLabel("Tên luật").fill("Luật");
  await page.getByRole("textbox", { name: "Truy vấn" }).fill("class_uid=1007");
  const group = page.getByLabel("Cửa sổ gộp", { exact: true });
  const cooldown = page.getByLabel("Giãn cách cập nhật", { exact: true });
  await group.fill("8");
  await cooldown.fill("25");
  await page.getByLabel("Đơn vị của giãn cách cập nhật").selectOption("h");
  await page.getByRole("button", { name: "Lưu luật" }).click();

  await expect(group).toHaveAttribute("aria-invalid", "true");
  await expect(group).toHaveAccessibleDescription(/Cửa sổ gộp phải từ 1 giờ tới 7 ngày/);
  await expect(cooldown).toHaveAttribute("aria-invalid", "true");
  await expect(cooldown).toHaveAccessibleDescription(/phải từ 0 tới 24 giờ/);
  expect(sent).toEqual([]);
});

test("server từ chối khi lưu thì gạch chân, báo cạnh ô và giữ nguyên chữ đã gõ", async ({ page }) => {
  await authenticate(page, "soc_analyst");
  const before = 'user.name="Người dùng" ';
  const typed = `${before}proces.name=a`;
  await serveWrites(page, { save: () => ({ status: 400, json: {
    code: "QUERY_INVALID", message: "x", request_id: "r-1",
    fields: { entity_fields: "UNKNOWN_FIELD" }, problems: [unknownField(before, "proces.name")],
  } }) });
  await page.goto("/rules/new");
  await page.getByLabel("Tên luật").fill("Luật");
  await page.getByRole("textbox", { name: "Truy vấn" }).fill(typed);
  await page.getByLabel("Gộp theo trường").fill("khong.co");
  await page.getByRole("button", { name: "Lưu luật" }).click();

  await expect(page.getByRole("alert")).toHaveText("Chưa lưu được luật. Sửa các chỗ được đánh dấu rồi lưu lại.");
  await expect(page.locator(":focus")).toHaveText("Chưa lưu được luật. Sửa các chỗ được đánh dấu rồi lưu lại.");
  await expect(page.locator("mark")).toHaveText("proces.name");
  await expect(page.getByLabel("Gộp theo trường")).toHaveAccessibleDescription(/Có tên trường không dùng được/);
  await expect(page.getByRole("textbox", { name: "Truy vấn" })).toHaveValue(typed);
  await expect(page).toHaveURL("/rules/new");
});

test("người khác vừa sửa: báo xung đột, không ghi đè, tải bản mới rồi sửa tiếp được", async ({ page }) => {
  await authenticate(page, "soc_analyst");
  let current = rule(1, { name: "Bản tôi mở" });
  await page.route("**/api/v1/rules/*", (route) => route.request().method() === "GET"
    ? route.fulfill({ json: detail(current) }) : route.fallback());
  let conflict = true;
  const sent = await serveWrites(page, { save: () => conflict
    ? { status: 409, json: { code: "RULE_CHANGED", message: "x", request_id: "r-2" } }
    : { status: 200, json: current } });

  await page.goto(`/rules/${current.rule_id}`);
  await page.getByRole("link", { name: "Sửa luật" }).click();
  await expect(page).toHaveURL(`/rules/${current.rule_id}/edit`);
  const name = page.getByLabel("Tên luật");
  await expect(name).toHaveValue("Bản tôi mở");
  await name.fill("Tên tôi đặt");
  current = rule(1, { name: "Bản người khác vừa lưu", change_seq: 2, version: 2 });
  await page.getByRole("button", { name: "Lưu phiên bản mới" }).click();

  await expect(page.getByRole("alert")).toContainText("Người khác vừa sửa luật này. Thay đổi của bạn chưa được lưu.");
  await expect(name).toHaveValue("Tên tôi đặt");
  await expect(page).toHaveURL(`/rules/${current.rule_id}/edit`);
  await page.getByRole("button", { name: "Tải bản mới nhất (bỏ thay đổi của tôi)" }).click();
  await expect(name).toHaveValue("Bản người khác vừa lưu");
  await expect(page.getByRole("alert")).toHaveCount(0);

  conflict = false;
  await page.getByRole("button", { name: "Lưu phiên bản mới" }).click();
  await expect(page).toHaveURL(`/rules/${current.rule_id}`);
  expect(sent.map(({ path, body }) => [path, body.change_seq, body.name])).toEqual([
    [`/api/v1/rules/${current.rule_id}/versions`, 1, "Tên tôi đặt"],
    [`/api/v1/rules/${current.rule_id}/versions`, 2, "Bản người khác vừa lưu"],
  ]);
});

test("luật đi kèm server không sửa được, nhưng nhân bản thành luật mới để sửa", async ({ page }) => {
  await authenticate(page, "soc_analyst");
  const builtIn = rule(1, {
    name: "Tải tệp bằng certutil", source: "system", description: "Xem dòng lệnh.", severity_id: 4, risk_score: 70,
    query: 'class_uid=1007 process.cmd_line="*urlcache*"', entity_fields: [], attack: ["T1105"], every_seconds: 1,
  });
  await serveRule(page, builtIn);
  const sent = await serveWrites(page);

  await page.goto(`/rules/${builtIn.rule_id}`);
  await expect(page.getByRole("link", { name: "Nhân bản" })).toBeVisible();
  await expect(page.getByRole("link", { name: "Sửa luật" })).toHaveCount(0);
  // Gõ thẳng địa chỉ sửa cũng không mở được biểu mẫu.
  await page.goto(`/rules/${builtIn.rule_id}/edit`);
  await expect(page.getByRole("alert")).toHaveText("Luật đi kèm server không sửa được. Hãy nhân bản để sửa bản sao.");
  await expect(page.getByLabel("Tên luật")).toHaveCount(0);

  await page.goto(`/rules/${builtIn.rule_id}`);
  await page.getByRole("link", { name: "Nhân bản" }).click();
  await expect(page).toHaveURL(`/rules/new?from=${builtIn.rule_id}`);
  await expect(page.getByLabel("Tên luật")).toHaveValue("Tải tệp bằng certutil (bản sao)");
  await expect(page.getByRole("textbox", { name: "Truy vấn" })).toHaveValue(builtIn.query);
  await page.getByRole("button", { name: "Lưu luật" }).click();
  await expect.poll(() => sent.length).toBe(1);
  expect(sent[0].path).toBe("/api/v1/rules");
  expect(sent[0].body).toEqual({
    name: "Tải tệp bằng certutil (bản sao)", description: "Xem dòng lệnh.", query: builtIn.query, every_seconds: 1,
    window_seconds: 0, alert_per_event: false, entity_fields: [], group_seconds: 86_400, cooldown_seconds: 300,
    severity_id: 4, risk_score: 70, attack: ["T1105"],
  });
});

test("Read-only không có nút tạo, sửa, nhân bản; gõ thẳng địa chỉ soạn thì bị báo không có quyền", async ({ page }) => {
  await authenticate(page);
  await serveRules(page, () => listPage([certutil]));
  await serveRule(page, certutil);
  await page.goto("/rules");
  await expect(page.getByRole("link", { name: certutil.name })).toBeVisible();
  await expect(page.getByRole("link", { name: "Tạo luật" })).toHaveCount(0);
  await page.getByRole("link", { name: certutil.name }).click();
  await expect(page.getByRole("region", { name: certutil.name })).toBeVisible();
  await expect(page.getByRole("link", { name: "Sửa luật" })).toHaveCount(0);
  await expect(page.getByRole("link", { name: "Nhân bản" })).toHaveCount(0);
  for (const path of ["/rules/new", `/rules/${certutil.rule_id}/edit`]) {
    await page.goto(path);
    await expect(page.getByRole("alert")).toHaveText("Bạn không có quyền thực hiện thao tác này.");
    await expect(page.getByLabel("Tên luật")).toHaveCount(0);
  }
});

test("phiên bản cũ xem được đủ cửa sổ gộp, giãn cách cập nhật, điểm rủi ro, mã ATT&CK và mô tả", async ({ page }) => {
  await authenticate(page);
  const record = detail(certutil);
  Object.assign(record.versions[1], {
    group_seconds: 7_200, cooldown_seconds: 0, risk_score: 15, attack: ["T1140"], description: "Mô tả bản đầu.",
  });
  await page.route("**/api/v1/rules/*", (route) => route.fulfill({ json: record }));
  await page.goto(`/rules/${certutil.rule_id}`);
  const first = page.getByRole("group", { name: "Các phiên bản" }).getByRole("row").nth(2);
  for (const text of ["2 giờ", "Không giãn cách", "15", "T1140", "Mô tả bản đầu."]) await expect(first).toContainText(text);
});

// Giả tuyến chi tiết và tuyến đổi chế độ của một luật, nhớ chế độ như server. refuse trả mã từ chối cho một lời
// gọi, hay undefined để đổi thật. replace đổi luật đang lưu, như khi người khác vừa đổi.
async function serveModes(page: Page, start: Rule, refuse: (body: Record<string, unknown>) => string | undefined = () => undefined) {
  let current = start;
  const sent: Sent[] = [];
  await page.route("**/api/v1/rules/*", (route) => route.fulfill({ json: detail(current) }));
  await page.route("**/api/v1/rules/*/mode", (route) => {
    const request = route.request();
    const body = request.postDataJSON() as Record<string, unknown>;
    sent.push({ path: new URL(request.url()).pathname, body, csrf: request.headers()["x-csrf-token"] });
    const code = refuse(body);
    if (code) return route.fulfill({ status: 409, json: { code, message: "x", request_id: "r-3" } });
    const mode = body.mode as Rule["mode"];
    current = {
      ...current, mode, change_seq: current.change_seq + 1, health: health(),
      resume_mode: mode === "paused" ? current.mode as Rule["resume_mode"] : undefined,
    };
    return route.fulfill({ json: current });
  });
  return { sent, replace: (next: Rule) => { current = next; } };
}

// Hồ sơ của luật tên name, ô "Chế độ" và nhóm nút đổi chế độ trong đó.
function record(page: Page, name: string) {
  const region = page.getByRole("region", { name });
  return {
    region, mode: region.locator("dt", { hasText: /^Chế độ$/ }).locator("+ dd"),
    actions: region.getByRole("group", { name: "Đổi chế độ" }),
  };
}

test("bật luật chưa chạy thử phải xác nhận: huỷ thì giữ nguyên, đồng ý mới bật", async ({ page }) => {
  await authenticate(page, "soc_analyst");
  const start = rule(1, { name: "Luật mới viết", mode: "draft", health: null });
  const { sent } = await serveModes(page, start,
    (body) => body.mode === "alert" && !body.confirm_untrialled ? "RULE_NOT_TRIALLED" : undefined);
  await page.goto(`/rules/${start.rule_id}`);
  const { mode, actions } = record(page, start.name);
  await expect(actions.getByRole("button")).toHaveText(["Chạy thử", "Bật cảnh báo"]);
  const enable = actions.getByRole("button", { name: "Bật cảnh báo" });
  const dialog = page.getByRole("dialog", { name: "Bật luật chưa chạy thử?" });

  await enable.click();
  // Lựa chọn an toàn nhận tiêu điểm, Escape đóng hộp và trả tiêu điểm về nút đã mở.
  await expect(dialog.getByRole("button", { name: "Huỷ" })).toBeFocused();
  await page.keyboard.press("Escape");
  await expect(dialog).toBeHidden();
  await expect(enable).toBeFocused();
  await enable.click();
  await dialog.getByRole("button", { name: "Huỷ" }).click();
  await expect(dialog).toBeHidden();
  await expect(mode).toHaveText("Nháp");

  await enable.click();
  await dialog.getByRole("button", { name: "Vẫn bật" }).click();
  await expect(dialog).toBeHidden();
  await expect(mode).toHaveText("Bật cảnh báo");
  await expect(page.getByRole("status").filter({ hasText: "Đã chuyển" })).toHaveText("Đã chuyển sang Bật cảnh báo.");
  await expect(page.locator(":focus")).toHaveText("Đã chuyển sang Bật cảnh báo.");
  expect(sent.map(({ body }) => body.confirm_untrialled)).toEqual([false, false, false, true]);
  expect(sent[3]).toEqual({
    path: `/api/v1/rules/${start.rule_id}/mode`, csrf: "a".repeat(43),
    body: { change_seq: 1, mode: "alert", confirm_untrialled: true },
  });
});

test("tạm dừng rồi chạy lại về đúng chế độ trước, nút theo chế độ đang có", async ({ page }) => {
  await authenticate(page, "administrator");
  const start = rule(1, { name: "Luật đang bật" });
  const { sent } = await serveModes(page, start);
  await page.goto(`/rules/${start.rule_id}`);
  const { mode, actions } = record(page, start.name);
  await expect(actions.getByRole("button")).toHaveText(["Chuyển sang chạy thử", "Tạm dừng"]);
  await actions.getByRole("button", { name: "Tạm dừng" }).click();
  await expect(mode).toHaveText("Tạm dừng");
  await expect(actions.getByRole("button")).toHaveText(["Chạy lại (Bật cảnh báo)"]);
  await actions.getByRole("button", { name: "Chạy lại (Bật cảnh báo)" }).click();
  await expect(mode).toHaveText("Bật cảnh báo");
  await actions.getByRole("button", { name: "Chuyển sang chạy thử" }).click();
  await expect(mode).toHaveText("Chạy thử");
  await expect(actions.getByRole("button")).toHaveText(["Bật cảnh báo", "Tạm dừng"]);
  expect(sent.map(({ body }) => [body.change_seq, body.mode])).toEqual([[1, "paused"], [2, "alert"], [3, "trial"]]);
});

test("server từ chối đổi chế độ thì nói lý do; luật vừa đổi ở nơi khác thì tải bản mới", async ({ page }) => {
  await authenticate(page, "soc_analyst");
  const start = rule(1, { name: "Luật đếm", mode: "draft", health: null, window_seconds: 600 });
  let code = "RULE_LIMIT_COUNTING";
  const { replace } = await serveModes(page, start, () => code);
  await page.goto(`/rules/${start.rule_id}`);
  const { mode, actions } = record(page, start.name);
  const trial = actions.getByRole("button", { name: "Chạy thử" });
  await trial.click();
  const refused = "Đã đủ 50 luật đếm đang chạy. Tạm dừng một luật đếm khác trước.";
  await expect(page.getByRole("alert")).toHaveText(refused);
  await expect(page.locator(":focus")).toHaveText(refused);
  await expect(mode).toHaveText("Nháp");

  code = "RULE_CHANGED";
  replace({ ...start, mode: "trial", change_seq: 2, health: health() });
  await trial.click();
  await expect(page.getByRole("alert")).toHaveText("Luật vừa được đổi ở nơi khác. Xem lại bản mới rồi bấm lại.");
  await expect(mode).toHaveText("Chạy thử");
  await expect(actions.getByRole("button")).toHaveText(["Bật cảnh báo", "Tạm dừng"]);
});

test("Read-only và luật không quét kho không có nút đổi chế độ", async ({ page }) => {
  await authenticate(page);
  await serveRule(page, certutil);
  await page.goto(`/rules/${certutil.rule_id}`);
  await expect(record(page, certutil.name).region).toBeVisible();
  await expect(page.getByRole("group", { name: "Đổi chế độ" })).toHaveCount(0);

  await page.unroute("**/api/v1/auth/session");
  await authenticate(page, "administrator");
  const noQuery = rule(2, { name: "Tài khoản bị khoá", source: "system", query: "", health: null });
  await serveRule(page, noQuery);
  await page.goto(`/rules/${noQuery.rule_id}`);
  await expect(record(page, noQuery.name).region).toBeVisible();
  await expect(record(page, noQuery.name).region).toContainText("Theo đối tượng gặp lỗi");
  await expect(page.getByRole("group", { name: "Đổi chế độ" })).toHaveCount(0);
});

test("lưu phiên bản mới làm vượt trần luật đang chạy thì nói lý do", async ({ page }) => {
  await authenticate(page, "soc_analyst");
  await page.route("**/api/v1/rules/*", (route) => route.request().method() === "GET"
    ? route.fulfill({ json: detail(rule(1)) }) : route.fallback());
  await serveWrites(page, { save: () => ({ status: 409, json: { code: "RULE_LIMIT_FREQUENT_COUNTING" } }) });
  await page.goto(`/rules/${rule(1).rule_id}/edit`);
  await page.getByRole("button", { name: "Lưu phiên bản mới" }).click();
  await expect(page.getByRole("alert")).toHaveText(
    "Đã đủ 10 luật đếm chạy dưới 60 giây một lần. Đặt chu kỳ từ 60 giây, hoặc tạm dừng một luật đếm chạy dày khác.");
});

const eventID = "ab".repeat(32);

// Một lượt thử đang chạy được nửa khoảng hai ngày; edit đổi phần mà từng ca cần.
function scan(item: Rule, edit: Partial<Scan> = {}): Scan {
  return {
    scan_id: "0190f3c2-7a11-7c55-9d0e-00000000a001", rule_id: item.rule_id, kind: "preview", reason: "", state: "active",
    rule_version: item.version, range_from: "2026-12-21T03:00:00.000Z", from: "2026-12-22T03:00:00.000Z",
    to: now, matches: 12, alerts: 4, partial: false, last_error: "",
    alert_only: false, scoped: false, counts_hidden: false, ...edit,
  };
}

// Giả bốn tuyến chạy thử của một luật. current là các lượt server đang có, đổi được giữa ca; refuse trả mã lỗi
// thay cho việc tạo lượt. Trả danh sách lời gọi ghi.
async function servePreviews(page: Page, item: Rule, current: { scans: Scan[] }, refuse?: string) {
  const sent: { path: string; body: unknown; csrf: string | undefined }[] = [];
  await page.route("**/api/v1/rules/*/scans", (route) => route.fulfill({ json: { items: current.scans } }));
  await page.route("**/api/v1/rules/*/previews", (route) => {
    const request = route.request();
    sent.push({ path: new URL(request.url()).pathname, body: request.postDataJSON(), csrf: request.headers()["x-csrf-token"] });
    if (refuse) return route.fulfill({ status: 409, json: { code: refuse, message: "x", request_id: "r-4" } });
    current.scans = [scan(item)];
    return route.fulfill({ status: 201, json: { scan_id: current.scans[0].scan_id } });
  });
  await page.route("**/api/v1/scans/*/cancel", (route) => {
    const request = route.request();
    sent.push({ path: new URL(request.url()).pathname, body: request.postData(), csrf: request.headers()["x-csrf-token"] });
    current.scans = current.scans.map((s) => ({ ...s, state: "skipped" }));
    return route.fulfill({ status: 204 });
  });
  await page.route("**/api/v1/scans/*/matches", (route) => route.fulfill({ json: { items: [{
    rule_id: item.rule_id, rule_version: item.version, event_id: eventID, agent_id: "7dcff4ce-88bf-463e-8482-e9bf56ed7af1",
    entity: "may-ke-toan", event_time: "2026-12-22T01:30:00.000Z", matched_at: "2026-12-23T03:00:01.000Z",
  }] } }));
  return sent;
}

test("thử luật trên dữ liệu cũ: chọn số ngày, thấy tiến độ, cảnh báo dự kiến và kết quả mẫu", async ({ page }) => {
  await authenticate(page, "soc_analyst");
  const draft = rule(1, { name: "Luật mới viết", mode: "draft", health: null, version: 2 });
  await serveRule(page, draft);
  const current = { scans: [] as Scan[] };
  const sent = await servePreviews(page, draft, current);
  await page.goto(`/rules/${draft.rule_id}`);
  const section = page.getByRole("region", { name: "Thử trên dữ liệu cũ" });
  await expect(section).toContainText("Không tạo cảnh báo.");

  const days = section.getByLabel("Số ngày dữ liệu cũ");
  await expect(days).toHaveValue("1");
  await expect(days.locator("option")).toHaveCount(7);
  await days.selectOption("2");
  await section.getByRole("button", { name: "Bắt đầu thử" }).click();

  await expect(section.getByRole("progressbar", { name: "Tiến độ lượt thử" })).toHaveAttribute("value", "50");
  await expect(section).toContainText("Đang chạy");
  await expect(section).toContainText("Đã xét 50%");
  const count = (label: string) => section.locator("dt", { hasText: new RegExp(`^${label}$`) }).locator("+ dd");
  await expect(count("Cảnh báo dự kiến")).toHaveText("4");
  await expect(count("Số lần khớp")).toHaveText("12");
  await expect(section.getByRole("button", { name: "Bắt đầu thử" })).toBeDisabled();
  await expect(page.locator(":focus")).toContainText("Đã bắt đầu lượt thử.");

  const sample = section.getByRole("row", { name: /may-ke-toan/ });
  await expect(sample).toContainText("08:30:00"); // 01:30Z theo giờ Việt Nam.
  await expect(sample.getByRole("link", { name: "Mở sự kiện" })).toHaveAttribute("href", `/events/${eventID}`);
  expect(sent).toEqual([{ path: `/api/v1/rules/${draft.rule_id}/previews`, csrf: "a".repeat(43), body: { days: 2, version: 2 } }]);

  // Trang tự hỏi lại khi lượt còn chạy; lượt bị cắt vì quá nhiều kết quả thì nói rõ là chưa đủ.
  current.scans = [scan(draft, { state: "done", from: now, matches: 10_000, alerts: 31, partial: true })];
  await expect(section).toContainText("Đã xong");
  await expect(section).toContainText("Chưa đủ");
  await expect(count("Số lần khớp")).toHaveText("10.000");
  await expect(section.getByRole("button", { name: "Bắt đầu thử" })).toBeEnabled();
  await expect(section.getByRole("button", { name: "Huỷ lượt thử" })).toHaveCount(0);
});

test("huỷ lượt thử giữa chừng; lượt không khớp gì và lượt dừng vì lỗi nói rõ", async ({ page }) => {
  await authenticate(page, "administrator");
  const item = rule(1, { name: "Luật đang bật" });
  await serveRule(page, item);
  const current = { scans: [scan(item)] };
  const sent = await servePreviews(page, item, current);
  await page.goto(`/rules/${item.rule_id}`);
  const section = page.getByRole("region", { name: "Thử trên dữ liệu cũ" });

  await section.getByRole("button", { name: "Huỷ lượt thử" }).click();
  await expect(section).toContainText("Đã huỷ");
  await expect(section.getByRole("button", { name: "Huỷ lượt thử" })).toHaveCount(0);
  await expect(page.locator(":focus")).toContainText("Đã huỷ lượt thử.");
  expect(sent).toEqual([{ path: `/api/v1/scans/${current.scans[0].scan_id}/cancel`, csrf: "a".repeat(43), body: null }]);

  current.scans = [scan(item, { state: "done", from: now, matches: 0, alerts: 0 })];
  await page.reload();
  await expect(section).toContainText("Không sự kiện nào khớp.");
  await expect(section).not.toContainText("Chưa đủ");

  current.scans = [scan(item, { state: "skipped", partial: true, last_error: "TOO_HEAVY" })];
  await page.reload();
  await expect(section).toContainText("Dừng vì lỗi (TOO_HEAVY)");
  await expect(section).toContainText("Chưa đủ");
});

test("Read-only xem được lượt thử nhưng không bắt đầu hay huỷ; server từ chối thì nói lý do", async ({ page }) => {
  await authenticate(page);
  await serveRule(page, certutil);
  const current = { scans: [scan(certutil)] };
  await servePreviews(page, certutil, current);
  await page.goto(`/rules/${certutil.rule_id}`);
  const section = page.getByRole("region", { name: "Thử trên dữ liệu cũ" });
  await expect(section).toContainText("Đang chạy");
  await expect(section.getByRole("button")).toHaveCount(0);

  await page.unroute("**/api/v1/auth/session");
  await authenticate(page, "soc_analyst");
  const refused = await servePreviews(page, certutil, { scans: [] }, "PREVIEW_RUNNING");
  await page.reload();
  await section.getByRole("button", { name: "Bắt đầu thử" }).click();
  await expect(section.getByRole("alert")).toHaveText("Luật này đang có một lượt thử chưa xong. Chờ nó xong hoặc huỷ trước.");
  expect(refused).toHaveLength(1);
});

test("luật không quét kho không có mục thử trên dữ liệu cũ", async ({ page }) => {
  await authenticate(page, "administrator");
  const noQuery = rule(2, { name: "Tài khoản bị khoá", source: "system", query: "", health: null });
  await serveRule(page, noQuery);
  await page.goto(`/rules/${noQuery.rule_id}`);
  await expect(record(page, noQuery.name).region).toBeVisible();
  await expect(page.getByRole("region", { name: "Thử trên dữ liệu cũ" })).toHaveCount(0);
});

// Một khoảng trống của luật item: tạm dừng ba giờ (07:00 đến 10:00 giờ Việt Nam), đang chờ quyết.
function gap(item: Rule, edit: Partial<Scan> = {}): Scan {
  return scan(item, {
    scan_id: "0190f3c2-7a11-7c55-9d0e-00000000b001", kind: "gap", reason: "paused", state: "waiting",
    rule_version: 0, range_from: null, from: "2026-12-23T00:00:00.000Z", to: now, matches: 0, alerts: 0, ...edit,
  });
}

// Giả ba tuyến khoảng trống của một luật. current là các dòng server đang có, đổi được giữa ca; quyết định và
// yêu cầu quét lại sửa current như server. refuse trả mã lỗi thay cho việc ghi. Trả danh sách lời gọi ghi.
async function serveGaps(page: Page, item: Rule, current: { scans: Scan[] }, refuse?: string) {
  const sent: Sent[] = [];
  const record = (route: Route) => {
    const request = route.request();
    const body = request.postDataJSON() as Record<string, unknown>;
    sent.push({ path: new URL(request.url()).pathname, body, csrf: request.headers()["x-csrf-token"] });
    return body;
  };
  const refused = (route: Route) => route.fulfill({ status: 400, json: { code: refuse, message: "x", request_id: "r-5" } });
  await page.route("**/api/v1/rules/*/scans", (route) => route.fulfill({ json: { items: current.scans } }));
  await page.route("**/api/v1/scans/*/resolve", (route) => {
    const body = record(route);
    if (refuse) return refused(route);
    const state = body.scan ? "active" : "skipped";
    current.scans = current.scans.map((s) => route.request().url().includes(s.scan_id) ? { ...s, state } : s);
    return route.fulfill({ json: current.scans[0] });
  });
  await page.route("**/api/v1/rules/*/rescans", (route) => {
    const body = record(route);
    if (refuse) return refused(route);
    current.scans = [gap(item, { reason: "manual", state: "active", from: body.from as string, to: body.to as string })];
    return route.fulfill({ status: 201, json: current.scans[0] });
  });
  return sent;
}

// Mục "Khoảng trống phát hiện" của trang chi tiết.
const gapSection = (page: Page) => page.getByRole("region", { name: "Khoảng trống phát hiện" });

test("chạy lại sau tạm dừng thì được hỏi có quét bù không; chưa trả lời thì trang Luật vẫn hiện còn 3 giờ chưa quét", async ({ page }) => {
  await authenticate(page, "soc_analyst");
  const paused = rule(1, { name: "Luật tạm dừng", mode: "paused", resume_mode: "alert" });
  const { sent: modes } = await serveModes(page, paused);
  const current = { scans: [] as Scan[] };
  const sent = await serveGaps(page, paused, current);
  // Khoảng trống chỉ có sau khi luật chạy lại.
  await page.route("**/api/v1/rules/*/scans", (route) => route.fulfill({ json: { items: modes.length ? [gap(paused)] : [] } }));
  await serveRules(page, () => listPage([
    rule(1, { name: "Luật tạm dừng", health: health({ open_gaps: 1, unscanned_seconds: 10_803 }) }),
  ]));
  await page.goto(`/rules/${paused.rule_id}`);

  await record(page, paused.name).actions.getByRole("button", { name: "Chạy lại (Bật cảnh báo)" }).click();
  const ask = page.getByRole("dialog", { name: "Quét bù đoạn vừa tạm dừng?" });
  await expect(ask).toContainText("07:00:00");
  await expect(ask).toContainText("10:00:00");
  await expect(ask).toContainText("3 giờ");
  await expect(ask.getByRole("button", { name: "Để sau" })).toBeFocused();
  await ask.getByRole("button", { name: "Để sau" }).click();
  await expect(ask).toBeHidden();
  expect(sent).toEqual([]);

  const row = gapSection(page).getByRole("row", { name: /Tạm dừng/ });
  await expect(row).toContainText("Chờ quyết");
  await expect(row.getByRole("button", { name: "Quét bù" })).toBeVisible();

  await page.getByRole("link", { name: "Về danh sách luật" }).click();
  await expect(page.getByRole("row", { name: /Luật tạm dừng/ })).toContainText("Còn 3 giờ chưa quét");
});

test("trả lời Quét bù ngay trong hộp hỏi thì gửi quyết định và đoạn chuyển sang đang quét bù", async ({ page }) => {
  await authenticate(page, "administrator");
  const paused = rule(1, { name: "Luật tạm dừng", mode: "paused", resume_mode: "alert" });
  await serveModes(page, paused);
  const current = { scans: [gap(paused)] };
  const sent = await serveGaps(page, paused, current);
  await page.goto(`/rules/${paused.rule_id}`);

  await record(page, paused.name).actions.getByRole("button", { name: "Chạy lại (Bật cảnh báo)" }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Quét bù" }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
  const { from, to } = gap(paused); // Đoạn đang thấy đi kèm quyết định.
  expect(sent).toEqual([{ path: `/api/v1/scans/${current.scans[0].scan_id}/resolve`, csrf: "a".repeat(43), body: { scan: true, note: "", from, to } }]);
  await expect(gapSection(page).getByRole("row", { name: /Tạm dừng/ })).toContainText("Đang quét bù");
  await expect(page.locator(":focus")).toContainText("Đã bắt đầu quét bù.");
});

test("chạy lại ở chế độ chạy thử thì hộp hỏi và mục khoảng trống nói quét bù không tạo cảnh báo", async ({ page }) => {
  await authenticate(page, "administrator");
  const paused = rule(1, { name: "Luật tạm dừng", mode: "paused", resume_mode: "trial" });
  await serveModes(page, paused);
  await serveGaps(page, paused, { scans: [gap(paused)] });
  await page.goto(`/rules/${paused.rule_id}`);

  await record(page, paused.name).actions.getByRole("button", { name: "Chạy lại (Chạy thử)" }).click();
  const ask = page.getByRole("dialog");
  await expect(ask).toContainText("không tạo cảnh báo");
  await expect(ask).not.toContainText("tạo cảnh báo còn thiếu");
  await ask.getByRole("button", { name: "Để sau" }).click();
  await expect(gapSection(page)).toContainText("Luật đang chạy thử: đoạn được quét lúc này chỉ đếm kết quả khớp");
});

test("đoạn của lúc luật bật được giữ lại khi luật đang chạy thử", async ({ page }) => {
  await authenticate(page, "soc_analyst");
  const item = rule(1, { name: "Luật đang sửa", mode: "trial" });
  await serveRule(page, item);
  await serveGaps(page, item, { scans: [gap(item, { reason: "failed", state: "active", alert_only: true })] });
  await page.goto(`/rules/${item.rule_id}`);

  await expect(gapSection(page).getByRole("row", { name: /Chờ luật bật cảnh báo/ })).toBeVisible();
  await expect(gapSection(page)).toContainText("chỉ quét khi luật bật cảnh báo trở lại");
  await expect(gapSection(page)).not.toContainText("chỉ đếm kết quả khớp");
});

test("người bị giới hạn nhóm được báo số đếm của lượt thử chỉ tính nhóm của họ", async ({ page }) => {
  await authenticate(page, "soc_analyst");
  const item = rule(1);
  await serveRule(page, item);
  await servePreviews(page, item, { scans: [scan(item, { scoped: true, matches: 2, alerts: 1 })] });
  await page.goto(`/rules/${item.rule_id}`);
  await expect(page.getByText("Chỉ đếm Máy trong các nhóm bạn được xem.")).toBeVisible();
});

test("lượt thử không còn tính được theo nhóm thì không hiện số nào", async ({ page }) => {
  await authenticate(page, "soc_analyst");
  const item = rule(1);
  await serveRule(page, item);
  await servePreviews(page, item, { scans: [scan(item, { state: "done", scoped: true, counts_hidden: true, matches: 0, alerts: 0 })] });
  await page.goto(`/rules/${item.rule_id}`);
  await expect(page.getByText("không còn tính được số theo nhóm Máy của bạn")).toBeVisible();
  await expect(page.getByText("Không sự kiện nào khớp.")).toBeHidden();
});

test("danh sách việc quét bị cắt thì mục khoảng trống nói rõ còn đoạn không hiện", async ({ page }) => {
  await authenticate(page, "soc_analyst");
  const item = rule(1, { name: "Luật ồn" });
  await serveRule(page, item);
  await page.route("**/api/v1/rules/*/scans", (route) => route.fulfill({ json: { items: [gap(item)], truncated: true } }));
  await page.goto(`/rules/${item.rule_id}`);
  await expect(gapSection(page)).toContainText("Danh sách chưa đủ");
});

test("bỏ qua một đoạn phải ghi lý do", async ({ page }) => {
  await authenticate(page, "soc_analyst");
  const item = rule(1, { name: "Luật ồn", health: health({ open_gaps: 1, unscanned_seconds: 10_800 }) });
  await serveRule(page, item);
  const current = { scans: [gap(item, { reason: "overflow" })] };
  const sent = await serveGaps(page, item, current);
  await page.goto(`/rules/${item.rule_id}`);
  await expect(record(page, item.name).region).toContainText("Còn 3 giờ chưa quét");

  const row = gapSection(page).getByRole("row", { name: /Quá nhiều kết quả/ });
  await row.getByRole("button", { name: "Bỏ qua…" }).click();
  const dialog = page.getByRole("dialog", { name: "Bỏ qua đoạn này?" });
  const reason = dialog.getByLabel("Lý do bỏ qua");
  await dialog.getByRole("button", { name: "Bỏ qua đoạn" }).click();
  await expect(reason).toHaveAttribute("aria-invalid", "true");
  await expect(reason).toHaveAccessibleDescription("Phải ghi lý do.");
  expect(sent).toEqual([]);

  await reason.fill("  Luật đã thu hẹp  ");
  await dialog.getByRole("button", { name: "Bỏ qua đoạn" }).click();
  await expect(dialog).toBeHidden();
  expect(sent).toEqual([{
    path: `/api/v1/scans/${current.scans[0].scan_id}/resolve`, csrf: "a".repeat(43),
    body: { scan: false, note: "Luật đã thu hẹp", from: gap(item).from, to: gap(item).to },
  }]);
  await expect(row).toContainText("Đã bỏ qua");
  await expect(row.getByRole("button")).toHaveCount(0);
  await expect(page.locator(":focus")).toContainText("Đã bỏ qua đoạn.");
});

test("đoạn vừa dài thêm thì không bỏ qua: hộp hiện đoạn mới và lần bấm sau gửi đúng đoạn đó", async ({ page }) => {
  await authenticate(page, "soc_analyst");
  const item = rule(1, { name: "Luật ồn" });
  await serveRule(page, item);
  const short = "2026-12-23T02:00:00.000Z"; // 09:00 giờ Việt Nam; đoạn đang lưu đã tới 10:00.
  const current = { scans: [gap(item, { reason: "overflow", to: short })] };
  await serveGaps(page, item, current);
  const sent: unknown[] = [];
  await page.route("**/api/v1/scans/*/resolve", (route) => {
    const body = route.request().postDataJSON() as { to: string };
    sent.push(body.to);
    if (body.to === short) {
      current.scans = [gap(item, { reason: "overflow" })];
      return route.fulfill({ status: 409, json: { code: "GAP_CHANGED", message: "x", request_id: "r-6" } });
    }
    return route.fulfill({ json: current.scans[0] });
  });
  await page.goto(`/rules/${item.rule_id}`);
  await gapSection(page).getByRole("button", { name: "Bỏ qua…" }).click();
  const dialog = page.getByRole("dialog");
  await expect(dialog).toContainText("09:00:00");
  await dialog.getByLabel("Lý do bỏ qua").fill("đợt dò đã biết");
  await dialog.getByRole("button", { name: "Bỏ qua đoạn" }).click();

  await expect(dialog.getByRole("alert")).toHaveText("Đoạn này vừa đổi so với lúc bạn xem. Xem lại đoạn mới rồi bấm lại.");
  await expect(dialog).toContainText("10:00:00");
  await dialog.getByRole("button", { name: "Bỏ qua đoạn" }).click();
  await expect(dialog).toBeHidden();
  expect(sent).toEqual([short, gap(item).to]);
});

test("người khác đã quyết trước thì hộp bỏ qua nói rõ", async ({ page }) => {
  await authenticate(page, "soc_analyst");
  const item = rule(1, { name: "Luật ồn" });
  await serveRule(page, item);
  await serveGaps(page, item, { scans: [gap(item)] }, "GAP_NOT_WAITING");
  await page.goto(`/rules/${item.rule_id}`);
  await gapSection(page).getByRole("button", { name: "Bỏ qua…" }).click();
  const dialog = page.getByRole("dialog");
  await dialog.getByLabel("Lý do bỏ qua").fill("trùng");
  await dialog.getByRole("button", { name: "Bỏ qua đoạn" }).click();
  await expect(dialog.getByRole("alert")).toHaveText("Đoạn này không còn chờ quyết. Đóng hộp để xem trạng thái mới.");
});

test("Read-only thấy đoạn đã mất và đoạn đang chờ nhưng không quyết, không quét lại được", async ({ page }) => {
  await authenticate(page);
  await serveRule(page, certutil);
  await serveGaps(page, certutil, { scans: [
    gap(certutil, { reason: "failed", state: "active", last_error: "TOO_HEAVY" }),
    gap(certutil, { scan_id: "0190f3c2-7a11-7c55-9d0e-00000000b002", reason: "expired", state: "lost" }),
  ] });
  await page.goto(`/rules/${certutil.rule_id}`);
  const section = gapSection(page);
  await expect(section.getByRole("row", { name: /Luật lỗi/ })).toContainText("Đang thử lại (TOO_HEAVY)");
  await expect(section.getByRole("row", { name: /Quá hạn lưu/ })).toContainText("Đã mất, không quét được nữa");
  await expect(section.getByRole("button")).toHaveCount(0);
  await expect(section.getByLabel("Từ")).toHaveCount(0);
});

test("quét lại một đoạn tự chọn: giờ nhập là giờ máy người dùng, server từ chối thì nói lý do", async ({ page }) => {
  await authenticate(page, "soc_analyst");
  const item = rule(1, { name: "Luật đang bật" });
  await serveRule(page, item);
  const current = { scans: [] as Scan[] };
  const sent = await serveGaps(page, item, current);
  await page.goto(`/rules/${item.rule_id}`);
  const section = gapSection(page);
  await expect(section).toContainText("Không có đoạn nào.");

  await section.getByLabel("Từ").fill("2026-12-23T09:00");
  await section.getByLabel("Đến").fill("2026-12-23T08:00");
  await section.getByRole("button", { name: "Quét lại" }).click();
  await expect(section.getByLabel("Đến")).toHaveAccessibleDescription("Giờ cuối phải sau giờ đầu.");
  expect(sent).toEqual([]);

  await section.getByLabel("Từ").fill("2026-12-23T08:00");
  await section.getByLabel("Đến").fill("2026-12-23T09:00");
  await section.getByRole("button", { name: "Quét lại" }).click();
  await expect(section.getByRole("row", { name: /Yêu cầu quét lại/ })).toContainText("Đang quét bù");
  await expect(page.locator(":focus")).toContainText("Đã tạo việc quét lại.");
  expect(sent).toEqual([{
    path: `/api/v1/rules/${item.rule_id}/rescans`, csrf: "a".repeat(43),
    body: { from: "2026-12-23T01:00:00.000Z", to: "2026-12-23T02:00:00.000Z" },
  }]);

  await serveGaps(page, item, current, "RESCAN_RANGE_INVALID");
  await section.getByRole("button", { name: "Quét lại" }).click();
  await expect(section.getByRole("alert")).toHaveText(
    "Đoạn không quét lại được. Giờ cuối phải trước giờ luật đã quét tới, và giờ đầu còn trong thời hạn lưu.");
});

test("chỉ Administrator thấy liên kết tới lịch sử kiểm toán của luật", async ({ page }) => {
  await page.clock.setFixedTime(new Date("2026-12-24T03:00:00.000Z"));
  await authenticate(page, "administrator");
  await serveRule(page, certutil);
  await page.goto(`/rules/${certutil.rule_id}`);
  await expect(page.getByRole("link", { name: "Lịch sử kiểm toán" }))
    .toHaveAttribute("href", `/audit?object_type=rule&object_id=${certutil.rule_id}&from=2025-12-24T03%3A00%3A00.000Z`);

  await authenticate(page, "soc_analyst"); // Tuyến đăng ký sau cùng được ưu tiên.
  await page.reload();
  await expect(page.getByRole("region", { name: certutil.name })).toBeVisible();
  await expect(page.getByRole("link", { name: "Lịch sử kiểm toán" })).toHaveCount(0);
});

// Luật "Đối chiếu IoC" không có câu truy vấn nhưng vẫn quét kho: tạm dừng được, có khoảng trống để quyết, dẫn
// sang trang IoC; còn nhân bản và thử trên dữ liệu cũ thì không (06.17 mục 5.1).
test("luật Đối chiếu IoC dẫn sang trang IoC, chỉ bật hoặc tạm dừng, không nhân bản hay chạy thử", async ({ page }) => {
  await authenticate(page, "soc_analyst");
  const ioc = rule(1, {
    rule_id: "b3f1c8a2-6d4e-4f59-8a17-2c9e5d0b6f84", source: "system", name: "Đối chiếu IoC", query: "",
    every_seconds: 1, severity_id: 0, entity_fields: ["edr.ioc", "edr.agent_id"],
  });
  await serveRules(page, () => listPage([ioc]));
  const content: RuleDetail["versions"][number] = { ...ioc, created_by: "system", created_at: now };
  await page.route(`**/api/v1/rules/${ioc.rule_id}`, (route) => route.fulfill({ json: { ...ioc, versions: [content] } }));

  await page.goto("/rules");
  const row = page.getByRole("row", { name: /Đối chiếu IoC/ });
  await expect(row).toContainText("Theo IoC, Máy");
  await expect(row).toContainText("Tức thời");
  await expect(row.getByRole("link", { name: "Danh sách IoC" })).toHaveAttribute("href", "/ioc");

  await row.getByRole("link", { name: "Đối chiếu IoC" }).click();
  await expect(page.getByRole("link", { name: "Danh sách IoC" })).toHaveAttribute("href", "/ioc");
  await expect(page.getByRole("group", { name: "Đổi chế độ" }).getByRole("button")).toHaveText(["Tạm dừng"]);
  await expect(page.getByRole("link", { name: "Nhân bản" })).toHaveCount(0);
  await expect(page.getByRole("heading", { name: "Thử trên dữ liệu cũ" })).toHaveCount(0);
  await expect(page.getByRole("heading", { name: "Khoảng trống phát hiện" })).toBeVisible();
  await expect(page.getByRole("group", { name: "Các phiên bản" })).toContainText("So với danh sách IoC");
});

// Các ca G20 của ticket 24 (06.16 mục 25 và 28): phân trang, bộ lọc, luật Nháp đang ẩn và luật đến từ gói.

const rowNames = (page: Page) => page.getByRole("region", { name: "Danh sách luật" }).getByRole("row").getByRole("link");

test("trang Luật đọc từng trang, bấm Xem thêm thì nối thêm đúng mốc server đưa", async ({ page }) => {
  await authenticate(page);
  const asked: string[] = [];
  await serveRules(page, (query) => {
    const token = query.get("page_token") ?? "";
    asked.push(token);
    // Trang sau lặp lại Luật 2, như khi luật đổi hạng giữa hai lượt đọc.
    return token === "" ? listPage([rule(1), rule(2)], { total: 3, next_page_token: "moc-2" })
      : listPage([rule(2), rule(3)], { total: 3 });
  });
  await page.goto("/rules");
  await expect(rowNames(page)).toHaveText(["Luật 1", "Luật 2"]);
  await expect(page.getByText("Đang hiện 2 trong 3 luật.")).toBeVisible();
  await page.getByRole("button", { name: "Xem thêm" }).focus();
  await page.keyboard.press("Enter");
  await expect(rowNames(page)).toHaveText(["Luật 1", "Luật 2", "Luật 3"]);
  await expect(page.getByRole("button", { name: "Xem thêm" })).toHaveCount(0);
  // Nút vừa biến mất nên tiêu điểm về khối kết quả, không rơi ra đầu trang.
  expect(await page.evaluate(() => document.activeElement?.contains(document.querySelector("table")))).toBe(true);
  expect(asked).toEqual(["", "moc-2"]);
});

test("tìm theo tên và lọc theo gói nằm trên URL, chỉ gửi tham số server nhận", async ({ page }) => {
  await authenticate(page);
  const asked: string[] = [];
  await serveRules(page, (query) => {
    asked.push(query.toString());
    return listPage(query.get("name") === "không có" ? [] : [rule(1)], { package_names: ["linux-co-ban", "windows-co-ban"] });
  });
  await page.goto("/rules?la=1&dropped_drafts=yes"); // Tham số lạ và giá trị sai không được chuyển tiếp.
  await expect(rowNames(page)).toHaveText(["Luật 1"]);
  expect(asked).toEqual([""]);

  const search = page.getByRole("search", { name: "Lọc luật" });
  const name = search.getByLabel("Tìm theo tên");
  await name.fill("  certutil  ");
  await name.press("Enter");
  await expect(page).toHaveURL("/rules?name=certutil");
  await expect(name).toBeFocused();
  await search.getByLabel("Gói luật").selectOption("windows-co-ban");
  await expect(page).toHaveURL("/rules?name=certutil&package=windows-co-ban");
  expect(asked.slice(1)).toEqual(["name=certutil", "package=windows-co-ban&name=certutil"]); // Thứ tự của listFilters.

  await name.fill("không có");
  await search.getByRole("button", { name: "Tìm" }).click();
  await expect(page.getByRole("status").filter({ hasText: "khớp bộ lọc" })).toHaveText("Không có luật nào khớp bộ lọc.");
  await expect(search.getByLabel("Gói luật")).toHaveValue("windows-co-ban");
  await page.goBack(); // Quay lại thì cả danh sách lẫn chữ trong ô theo URL cũ.
  await expect(page).toHaveURL("/rules?name=certutil&package=windows-co-ban");
  await expect(name).toHaveValue("certutil");
  await expect(rowNames(page)).toHaveText(["Luật 1"]);
});

test("luật Nháp không còn trong gói được đếm, bấm Hiện mới liệt kê và ẩn lại được", async ({ page }) => {
  await authenticate(page);
  const gone = rule(2, {
    name: "Luật đã rời gói", source: "vendor", mode: "draft", health: null,
    package: { name: "windows-co-ban", rule_key: "cu", version: "3.0.0", present: false, key_removed: false, paused_by_package: false },
  });
  await serveRules(page, (query) => query.get("dropped_drafts") === "true" ? listPage([rule(1), gone])
    : listPage([rule(1)], { dropped_drafts: 1800 }));
  await page.goto("/rules");
  await expect(rowNames(page)).toHaveText(["Luật 1"]);
  await expect(page.getByText("1.800 luật Nháp không còn trong gói đang ẩn.")).toBeVisible();
  await page.getByRole("button", { name: "Hiện", exact: true }).click();
  await expect(page).toHaveURL("/rules?dropped_drafts=true");
  await expect(rowNames(page)).toHaveText(["Luật 1", "Luật đã rời gói"]);
  await expect(page.getByRole("row", { name: /Luật đã rời gói/ })).toContainText("Không còn trong gói");
  await page.getByRole("button", { name: "Ẩn", exact: true }).click();
  await expect(page).toHaveURL("/rules");
  await expect(rowNames(page)).toHaveText(["Luật 1"]);
});

// Một luật của gói đang bị hệ thống Tạm dừng vì hết chỗ.
const packaged = rule(1, {
  name: "Luật của gói", source: "vendor", mode: "paused", resume_mode: "alert", health: null,
  package: { name: "windows-co-ban", rule_key: "certutil", version: "3.1.0", present: true, key_removed: true, paused_by_package: true },
});

test("luật của gói ghi gói, phiên bản và vì sao bị tạm dừng; SOC đổi chế độ và nhân bản, không sửa thẳng", async ({ page }) => {
  await authenticate(page, "soc_analyst");
  await serveRules(page, () => listPage([packaged]));
  const record = detail(packaged);
  record.versions[0] = { ...record.versions[0], created_by: "system", package_version: "3.1.0" };
  await page.route("**/api/v1/rules/*", (route) => route.fulfill({ json: record }));
  await page.goto("/rules");
  const row = page.getByRole("row", { name: /Luật của gói/ });
  await expect(row).toContainText("Nhà cung cấp");
  await expect(row).toContainText("Gói windows-co-ban, phiên bản 3.1.0");
  await expect(row).toContainText("Gói tạm dừng vì hết chỗ");
  await expect(row).toContainText("Khoá ký đã gỡ");
  await expect(row).not.toContainText("Không còn trong gói");

  await row.getByRole("link", { name: "Luật của gói" }).click();
  const region = page.getByRole("region", { name: "Luật của gói" });
  await expect(region).toContainText("windows-co-ban, phiên bản 3.1.0");
  await expect(region).toContainText("certutil");
  await expect(region).toContainText("Gói đã Tạm dừng luật này vì hết chỗ cho luật đang chạy.");
  await expect(region.getByRole("link", { name: "Sửa luật" })).toHaveCount(0);
  await expect(region.getByRole("link", { name: "Nhân bản" })).toBeVisible();
  await expect(region.getByRole("button", { name: "Chạy lại (Bật cảnh báo)" })).toBeVisible();
  const versions = page.getByRole("group", { name: "Các phiên bản" });
  await expect(versions.getByRole("columnheader", { name: "Phiên bản gói" })).toBeVisible();
  await expect(versions.getByRole("row").nth(1)).toContainText("3.1.0");
});

test("Read-only xem được luật của gói nhưng không đổi chế độ", async ({ page }) => {
  await authenticate(page);
  await page.route("**/api/v1/rules/*", (route) => route.fulfill({ json: detail(packaged) }));
  await page.goto(`/rules/${packaged.rule_id}`);
  const region = page.getByRole("region", { name: "Luật của gói" });
  await expect(region).toContainText("Gói tạm dừng vì hết chỗ");
  await expect(region.getByRole("button")).toHaveCount(0);
  await expect(region.getByRole("link", { name: "Nhân bản" })).toHaveCount(0);
});

for (const [mode, noticed] of [["alert", true], ["trial", true], ["draft", false], ["paused", false]] as const) {
  test(`nhân bản luật đang ${mode} thì ${noticed ? "" : "không "}nhắc luật gốc vẫn chạy`, async ({ page }) => {
    await authenticate(page, "soc_analyst");
    const origin = rule(1, { source: "vendor", mode, health: mode === "draft" ? null : health() });
    await serveRule(page, origin);
    await serveWrites(page);
    await page.goto(`/rules/new?from=${origin.rule_id}`);
    await expect(page.getByRole("textbox", { name: "Truy vấn" })).toHaveValue(origin.query);
    await expect(page.getByText("Luật gốc vẫn chạy. Tạm dừng nó nếu không muốn hai cảnh báo cho cùng một việc."))
      .toHaveCount(noticed ? 1 : 0);
  });
}

test("trang Luật có bộ lọc đạt axe trên màn hình hẹp", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await authenticate(page);
  await serveRules(page, () => listPage([packaged], { package_names: ["windows-co-ban"], dropped_drafts: 2, next_page_token: "moc", total: 2 }));
  await page.goto("/rules");
  await expect(rowNames(page)).toHaveText(["Luật của gói"]);
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  await page.addScriptTag({ path: fileURLToPath(import.meta.resolve("axe-core/axe.min.js")) });
  const violations = await page.evaluate(async () => {
    const { axe } = window as unknown as { axe: { run: (context: string, options: object) => Promise<{ violations: { id: string; nodes: { html: string }[] }[] }> } };
    const result = await axe.run("#main-content", { runOnly: ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa"] });
    return result.violations.map(({ id, nodes }) => `${id}: ${nodes.map(({ html }) => html).join(" ")}`);
  });
  expect(violations).toEqual([]);
});
