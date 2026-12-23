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

// Dựng phiên Read-only, vai trò ít quyền nhất vẫn phải xem được luật.
async function authenticate(page: Page) {
  await page.route("**/api/v1/auth/session", (route) => route.fulfill({ json: {
    user_id: "aaf55c44-85fa-4e20-9ab0-69b04c48350a", role: "read_only",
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
