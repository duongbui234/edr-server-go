import { expect, test, type Page } from "@playwright/test";
import type { AlertDetail } from "../src/alerts/contracts";
import type { Rule, RuleDetail, RuleHealth } from "../src/rules/contracts";

const now = "2026-12-23T03:00:00.000Z";

// Tình trạng của một luật đang chạy tốt; edit đổi phần mà từng ca cần.
function health(edit: Partial<RuleHealth> = {}): RuleHealth {
  return {
    last_ok_at: "2026-12-23T02:59:50.000Z", scanned_to: "2026-12-23T02:59:45.000Z",
    failures: 0, last_error: "", open_gaps: 0, behind: false, ...edit,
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
}

// Giả tuyến danh sách luật. answer trả JSON, hoặc một số là mã lỗi HTTP.
async function serveRules(page: Page, answer: () => object | number) {
  await page.route(/\/api\/v1\/rules(?:\?|$)/, (route) => {
    const result = answer();
    return typeof result === "number"
      ? route.fulfill({ status: result, json: { code: "TEMPORARILY_UNAVAILABLE" } })
      : route.fulfill({ json: result });
  });
}

test("trang Luật hiện mỗi luật cùng truy vấn, phiên bản, cách gộp, mức độ, lần chạy cuối và số khớp", async ({ page }) => {
  await authenticate(page);
  await serveRules(page, () => ({ items: [
    rule(1, {
      name: "Tải tệp bằng certutil", version: 3, matches_today: 12, severity_id: 4, risk_score: 70,
      query: 'class_uid=1007 process.cmd_line="*certutil*"', entity_fields: ["edr.agent_id"], group_seconds: 86_400, cooldown_seconds: 300,
    }),
    rule(2, {
      name: "Cảnh báo tại máy", source: "system", mode: "trial", severity_id: 0, risk_score: 0,
      query: 'class_uid=2004 edr.stream="ALERT"', entity_fields: ["edr.agent_id", "finding_info.types"],
    }),
  ] }));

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
  await expect(atHost).toContainText("Theo Máy, finding_info.types");
  await expect(atHost).toContainText("Lấy từ sự kiện");
});

test("luật đang lỗi và luật chậm lịch đứng đầu, được đánh dấu và đếm riêng", async ({ page }) => {
  await authenticate(page);
  await serveRules(page, () => ({ items: [
    rule(1, { name: "A chạy tốt" }),
    rule(2, { name: "B chậm lịch", health: health({ behind: true, last_ok_at: "2026-12-23T02:00:00.000Z" }) }),
    rule(3, { name: "C đang lỗi", health: health({ failures: 4, last_error: "quá hạn bộ nhớ của truy vấn", behind: true, last_ok_at: null }) }),
    rule(4, { name: "D còn khoảng trống", health: health({ open_gaps: 2 }) }),
    rule(5, { name: "E tạm dừng", mode: "paused" }),
    rule(6, { name: "F còn nháp", mode: "draft", health: null }),
  ] }));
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
  // Ba luật còn lại giữ thứ tự của server.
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
  await serveRules(page, () => failing ? 503 : { items: [rule(1)] });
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
  await serveRules(page, () => ({ items: [rule(1, { name })] }));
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
  await serveRules(page, () => ({ items: [certutil] }));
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
    description: "", agents: [], agents_outside_scope: false, observables: [], pulses: [], history: [], ...edit,
  };
}

test("từ cảnh báo mở được luật đã sinh ra nó", async ({ page }) => {
  await authenticate(page);
  await serveRule(page, certutil);
  let source: AlertDetail["source"] = "rule";
  await page.route(/\/api\/v1\/machines(?:\?|$)/, (route) => route.fulfill({ json: { items: [], next_cursor: null, groups: [] } }));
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
  await serveRules(page, () => ({ items: [] }));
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
  await serveRules(page, () => ({ items: [] }));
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
  await serveRules(page, () => ({ items: [certutil] }));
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
