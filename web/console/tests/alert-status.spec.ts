import { expect, test, type Page, type Route } from "@playwright/test";
import type { Alert, AlertDetail } from "../src/alerts/contracts";
import { serveTree } from "./groups";

const now = "2026-12-23T03:00:00.000Z";
const csrf = "a".repeat(43);

// Cảnh báo mẫu thứ n, đang mở và chưa ai đổi trạng thái.
function alert(n: number, edit: Partial<Alert> = {}): Alert {
  return {
    alert_id: String(n).padStart(64, "0"), source: "rule", rule_id: "0190f3c2-7a11-7c55-9d0e-2b6f0c1d4e5f", rule_version: 1,
    title: `Cảnh báo ${n}`, attack: [], severity_id: 4, risk_score: 70,
    entity_fields: ["src_endpoint.ip"], entity_value: `198.51.100.${n}`, event_count: 3, partial: false,
    first_seen_at: "2026-12-23T02:00:00.000Z", last_seen_at: "2026-12-23T02:41:00.000Z", last_received_at: "2026-12-23T02:41:05.000Z",
    status: "new", status_seq: 1, events_after_close: null, still_active: false, account_name: "", agent_count: 1, latest_hostname: "KT-05", ...edit,
  };
}

function detail(item: Alert, history: AlertDetail["history"] = []): AlertDetail {
  return { ...item, description: "", agents: [], agents_outside_scope: false, observables: [], events: [], pulses: [], history, ioc: null };
}

test.use({ timezoneId: "Asia/Ho_Chi_Minh" });

type Change = { alerts: { alert_id: string; status_seq: number }[]; status: string; reason: string };

// Dựng phiên theo vai trò cùng các tuyến cảnh báo giả. Bài kiểm sửa server rồi xem trang phản ứng.
async function serve(page: Page, role = "soc_analyst") {
  const server = {
    open: [alert(1), alert(2), alert(3)] as Alert[], // Danh sách chưa đóng.
    closed: [] as Alert[], // Danh sách đã xử lý mà còn tiếp diễn.
    stillActive: 0 as number | null, // null: đếm lỗi.
    details: new Map<string, AlertDetail>(),
    changes: [] as { body: Change; csrf: string | undefined }[],
    // Trả lời của tuyến đổi trạng thái.
    change: (body: Change): [number, object] => [200, { alerts: body.alerts.map((ref) => alert(Number(ref.alert_id),
      { status: body.status as Alert["status"], status_seq: ref.status_seq + 1, events_after_close: null })) }],
  };
  await page.route("**/api/v1/auth/session", (route) => route.fulfill({ json: {
    user_id: "aaf55c44-85fa-4e20-9ab0-69b04c48350a", role, password_change_required: false, csrf_token: csrf,
    idle_expires_at: "2027-01-01T00:00:00Z", absolute_expires_at: "2027-01-01T12:00:00Z",
  } }));
  await page.route("**/api/v1/auth/session/activity", (route) => route.fulfill({ status: 204 }));
  await page.route(/\/api\/v1\/machines(?:\?|$)/, (route) => route.fulfill({ json: { items: [], next_cursor: null } }));
  await serveTree(page, []);
  await page.route(/\/api\/v1\/alerts(?:\?|$)/, (route) => {
    const stillActive = new URL(route.request().url()).searchParams.get("still_active") === "true";
    return route.fulfill({ json: { items: stillActive ? server.closed : server.open, next_cursor: null } });
  });
  await page.route("**/api/v1/alerts/summary", (route) => server.stillActive === null
    ? route.fulfill({ status: 503, json: { code: "TEMPORARILY_UNAVAILABLE" } })
    : route.fulfill({ json: { still_active: server.stillActive, tallies: [] } }));
  await page.route("**/api/v1/alerts/status", (route) => {
    const body = route.request().postDataJSON() as Change;
    server.changes.push({ body, csrf: route.request().headers()["x-csrf-token"] });
    const [status, json] = server.change(body);
    return route.fulfill({ status, json });
  });
  await page.route(/\/api\/v1\/alerts\/[0-9a-f]{64}$/, (route) => {
    const id = route.request().url().slice(-64);
    return route.fulfill({ json: server.details.get(id) ?? detail(alert(Number(id))) });
  });
  return server;
}

const select = (page: Page, n: number) => page.getByRole("checkbox", { name: `Chọn Cảnh báo ${n} · 198.51.100.${n}` });
const form = (page: Page) => page.getByRole("form", { name: "Đổi trạng thái" });

test("SOC Analyst chọn nhiều cảnh báo, phải ghi lý do khi đánh dấu báo sai", async ({ page }) => {
  const server = await serve(page);
  await page.goto("/alerts");
  await expect(form(page)).toHaveCount(0);
  await select(page, 1).check();
  await select(page, 3).press("Space");
  await expect(form(page)).toContainText("Đã chọn 2 cảnh báo");

  await form(page).getByLabel("Chuyển sang").selectOption({ label: "Cảnh báo sai" });
  const reason = form(page).getByLabel("Lý do");
  await expect(reason).toHaveAttribute("required", "");
  await reason.fill("   ");
  await form(page).getByRole("button", { name: "Đổi trạng thái" }).click();
  await expect(form(page)).toContainText("Chọn Cảnh báo sai thì phải ghi lý do.");
  await expect(reason).toBeFocused();
  expect(server.changes).toHaveLength(0);

  await reason.fill("  công cụ quản trị  ");
  server.open = [alert(2)];
  await reason.press("Enter");
  await expect(page.getByRole("status").filter({ hasText: "Đã chuyển 2 cảnh báo sang Cảnh báo sai." })).toBeFocused();
  expect(server.changes).toEqual([{ csrf, body: {
    alerts: [{ alert_id: alert(1).alert_id, status_seq: 1 }, { alert_id: alert(3).alert_id, status_seq: 1 }],
    status: "false_positive", reason: "công cụ quản trị",
  } }]);
  await expect(form(page)).toHaveCount(0);
  await expect(page.getByRole("row")).toHaveCount(2); // Danh sách được đọc lại.
});

test("chọn cả trang và bỏ chọn; Đã xử lý không cần lý do", async ({ page }) => {
  const server = await serve(page);
  await page.goto("/alerts");
  const all = page.getByRole("checkbox", { name: "Chọn tất cả cảnh báo trong trang" });
  await select(page, 2).check();
  await expect(all).toHaveJSProperty("indeterminate", true);
  await all.check();
  await expect(form(page)).toContainText("Đã chọn 3 cảnh báo");
  await form(page).getByRole("button", { name: "Bỏ chọn" }).click();
  await expect(form(page)).toHaveCount(0);
  await expect(select(page, 2)).not.toBeChecked();

  await all.check();
  await form(page).getByLabel("Chuyển sang").selectOption({ label: "Đã xử lý" });
  await expect(form(page).getByLabel("Lý do")).not.toHaveAttribute("required", "");
  await form(page).getByRole("button", { name: "Đổi trạng thái" }).click();
  await expect(page.getByText("Đã chuyển 3 cảnh báo sang Đã xử lý.")).toBeVisible();
  expect(server.changes[0].body.reason).toBe("");
});

test("đang chọn thì tự làm mới không thay dòng dưới tay, chỉ báo có dữ liệu mới", async ({ page }) => {
  await page.clock.install({ time: new Date(now) });
  const server = await serve(page);
  await page.goto("/alerts");
  await select(page, 2).check();

  server.open = [alert(9), alert(1), alert(2, { status: "in_progress", status_seq: 2 }), alert(3)];
  await page.clock.fastForward(30_000);
  await expect(page.getByText("Có dữ liệu mới.")).toBeVisible();
  await expect(page.getByRole("row")).toHaveCount(4);
  await expect(page.getByRole("row").nth(2)).toContainText("Mới");

  await page.getByRole("button", { name: "Hiện dữ liệu mới" }).click();
  await expect(page.getByRole("row")).toHaveCount(5);
  await expect(select(page, 2)).toBeChecked();
  await expect(page.getByText("Có dữ liệu mới.")).toHaveCount(0);
  await form(page).getByRole("button", { name: "Đổi trạng thái" }).click();
  await expect.poll(() => server.changes[0]?.body.alerts).toEqual([{ alert_id: alert(2).alert_id, status_seq: 2 }]);
});

test("bị xung đột thì giữ lựa chọn, đọc lại, đánh dấu dòng vừa bị đổi và nói ai đổi", async ({ page }) => {
  const server = await serve(page);
  await page.goto("/alerts");
  await select(page, 1).check();
  await select(page, 2).check();
  await select(page, 3).check();

  // Cảnh báo 2 vừa được nhận, cảnh báo 3 vừa được đóng nên rời danh sách chưa đóng.
  const taken = alert(2, { status: "in_progress", status_seq: 2 });
  const gone = alert(3, { status: "resolved", status_seq: 2, events_after_close: 0 });
  server.change = () => {
    server.open = [alert(1), taken];
    server.details.set(taken.alert_id, detail(taken, [{ from: "new", to: "in_progress", reason: "", changed_by: "binh", changed_at: now }]));
    server.details.set(gone.alert_id, detail(gone, [{ from: "new", to: "resolved", reason: "", changed_by: "chi", changed_at: now }]));
    return [409, { code: "ALERTS_NOT_UPDATED", fields: { [taken.alert_id]: "ALERT_CHANGED", [gone.alert_id]: "ALERT_CHANGED" } }];
  };
  await form(page).getByRole("button", { name: "Đổi trạng thái" }).click();

  const problems = page.getByRole("alert");
  await expect(problems).toContainText("Không cảnh báo nào được đổi.");
  await expect(problems).toContainText("Cảnh báo 2 · 198.51.100.2: binh vừa chuyển sang Đang xử lý");
  await expect(problems).toContainText("Cảnh báo 3 · 198.51.100.3: chi vừa chuyển sang Đã xử lý");
  await expect(page.getByRole("row")).toHaveCount(3);
  await expect(page.getByRole("row").nth(2)).toContainText("Vừa bị đổi");
  await expect(page.getByRole("row").nth(1)).not.toContainText("Vừa bị đổi");
  await expect(select(page, 1)).toBeChecked();
  await expect(select(page, 2)).toBeChecked();
  await expect(form(page)).toContainText("Đã chọn 2 cảnh báo");

  // Gửi lại mang số thứ tự vừa đọc.
  server.change = (body) => [200, { alerts: body.alerts.map((ref) => alert(Number(ref.alert_id), { status: "resolved", status_seq: ref.status_seq + 1, events_after_close: 0 })) }];
  await form(page).getByLabel("Chuyển sang").selectOption({ label: "Đã xử lý" });
  await form(page).getByRole("button", { name: "Đổi trạng thái" }).click();
  await expect(page.getByText("Đã chuyển 2 cảnh báo sang Đã xử lý.")).toBeVisible();
  await expect(page.getByRole("alert")).toHaveCount(0);
  expect(server.changes[1].body.alerts).toEqual([
    { alert_id: alert(1).alert_id, status_seq: 1 }, { alert_id: alert(2).alert_id, status_seq: 2 },
  ]);
});

test("máy chủ lỗi thì giữ lựa chọn và lý do để thử lại", async ({ page }) => {
  const server = await serve(page);
  server.change = () => [503, { code: "TEMPORARILY_UNAVAILABLE" }];
  await page.goto("/alerts");
  await select(page, 1).check();
  await form(page).getByLabel("Lý do").fill("đang xem");
  await form(page).getByRole("button", { name: "Đổi trạng thái" }).click();
  await expect(page.getByRole("alert")).toContainText("Chưa đổi được trạng thái.");
  await expect(select(page, 1)).toBeChecked();
  await expect(form(page).getByLabel("Lý do")).toHaveValue("đang xem");
});

test("Read-only không có ô chọn và không có nút ghi nào", async ({ page }) => {
  const server = await serve(page, "read_only");
  await page.goto("/alerts");
  await expect(page.getByRole("link", { name: "Cảnh báo 1" })).toBeVisible();
  // Form lọc vẫn có ô đánh dấu; bảng thì không có ô chọn nào.
  await expect(page.getByRole("region", { name: "Danh sách cảnh báo" }).getByRole("checkbox")).toHaveCount(0);
  await page.getByRole("link", { name: "Cảnh báo 1" }).click();
  await expect(page.getByRole("heading", { name: "Lịch sử trạng thái" })).toBeVisible();
  await expect(form(page)).toHaveCount(0);
  expect(server.changes).toHaveLength(0);
});

test("đầu trang luôn hiện số còn tiếp diễn, kể cả số 0, và bấm vào thì ra danh sách", async ({ page }) => {
  await page.clock.install({ time: new Date(now) });
  const server = await serve(page);
  await page.goto("/alerts");
  const count = page.getByRole("link", { name: /Đã xử lý còn tiếp diễn/ });
  await expect(count).toHaveText("Đã xử lý còn tiếp diễn: 0");

  server.stillActive = 2;
  server.closed = [
    alert(7, { status: "resolved", status_seq: 2, events_after_close: 1200, still_active: true }),
    alert(8, { status: "resolved", status_seq: 2, events_after_close: 0, still_active: true }), // Đã chạm trần đếm.
  ];
  await page.clock.fastForward(30_000);
  await expect(count).toHaveText("Đã xử lý còn tiếp diễn: 2");
  await count.click();
  await expect(page.getByText("Đang lọc: Đã xử lý còn tiếp diễn")).toBeVisible();
  await expect(count).toHaveText("Đã xử lý còn tiếp diễn: 2");
  await expect(page.getByRole("row").nth(1)).toContainText("còn 1.200 lần sau khi đóng");
  await expect(page.getByRole("row").nth(2)).toContainText("còn tiếp diễn sau khi đóng");
  // Trang chi tiết cũng nói ra, dù số lần sau khi đóng vẫn là 0.
  server.details.set(server.closed[1].alert_id, detail(server.closed[1]));
  await page.getByRole("link", { name: "Cảnh báo 8" }).click();
  await expect(page.getByRole("heading", { name: "Cảnh báo 8" })).toBeVisible();
  await expect(page.getByText("còn tiếp diễn sau khi đóng")).toBeVisible();
  await page.goBack();
  await page.getByRole("button", { name: "Đặt lại" }).click();
  await expect(page.getByText("Đang lọc: Chưa đóng")).toBeVisible();

  server.stillActive = null;
  await page.reload();
  await expect(count).toHaveText("Đã xử lý còn tiếp diễn: chưa đếm được");
});

test("chi tiết kể ai đã đổi, và mở lại được cảnh báo đã đóng", async ({ page }) => {
  const server = await serve(page);
  const closed = alert(1, {
    status: "false_positive", status_seq: 3, events_after_close: 4, source: "system", title: "Tài khoản quản trị bị khoá tạm",
    entity_fields: ["user.uid"], entity_value: "8767b332-a783-46d3-a8b8-1a2755469109", account_name: "an.ke-toan",
  });
  server.details.set(closed.alert_id, detail(closed, [
    { from: "in_progress", to: "false_positive", reason: "họ quên mật khẩu", changed_by: "binh", changed_at: "2026-12-23T02:50:00.000Z" },
    { from: "new", to: "in_progress", reason: "", changed_by: "chi", changed_at: "2026-12-23T02:45:00.000Z" },
  ]));
  await page.goto(`/alerts/${closed.alert_id}`);

  const summary = page.getByRole("region", { name: "Tài khoản quản trị bị khoá tạm" });
  await expect(summary).toContainText("an.ke-toan");
  await expect(summary).toContainText("còn 4 lần sau khi đóng");
  const history = page.getByRole("region", { name: "Lịch sử trạng thái" });
  await expect(history.getByRole("row").nth(1)).toContainText("binh");
  await expect(history.getByRole("row").nth(1)).toContainText("Đang xử lý → Cảnh báo sai");
  await expect(history.getByRole("row").nth(1)).toContainText("họ quên mật khẩu");
  await expect(history.getByRole("row").nth(1)).toContainText("9:50:00");
  await expect(history.getByRole("row").nth(2)).toContainText("chi");

  await expect(form(page).getByLabel("Chuyển sang").getByRole("option")).toHaveText(["Đang xử lý"]);
  const reopened = { ...closed, status: "in_progress" as const, status_seq: 4, events_after_close: null };
  server.change = () => {
    server.details.set(closed.alert_id, detail(reopened, [
      { from: "false_positive", to: "in_progress", reason: "", changed_by: "an", changed_at: now },
    ]));
    return [200, { alerts: [reopened] }];
  };
  await form(page).getByRole("button", { name: "Đổi trạng thái" }).click();
  await expect(page.getByRole("status").filter({ hasText: "Đã chuyển 1 cảnh báo sang Đang xử lý." })).toBeVisible();
  await expect(history.getByRole("row").nth(1)).toContainText("Cảnh báo sai → Đang xử lý");
  await expect(form(page).getByLabel("Chuyển sang").getByRole("option")).toHaveText(["Đã xử lý", "Cảnh báo sai"]);
  expect(server.changes[0].body.alerts).toEqual([{ alert_id: closed.alert_id, status_seq: 3 }]);
});

test("chi tiết bị xung đột thì đọc lại và nói ai vừa đổi", async ({ page }) => {
  const server = await serve(page);
  const item = alert(1);
  server.details.set(item.alert_id, detail(item));
  await page.goto(`/alerts/${item.alert_id}`);
  server.change = () => {
    server.details.set(item.alert_id, detail({ ...item, status: "in_progress", status_seq: 2 },
      [{ from: "new", to: "in_progress", reason: "", changed_by: "binh", changed_at: now }]));
    return [409, { code: "ALERTS_NOT_UPDATED", fields: { [item.alert_id]: "ALERT_CHANGED" } }];
  };
  await form(page).getByRole("button", { name: "Đổi trạng thái" }).click();
  await expect(page.getByRole("alert")).toContainText("binh vừa chuyển sang Đang xử lý");
  await expect(page.getByRole("region", { name: "Cảnh báo 1" })).toContainText("Đang xử lý");
});

// Xuất cảnh báo đã chọn ra tệp (06.19 mục 7). Trả lời của tuyến xuất do từng bài kiểm đặt.
async function serveExport(page: Page, answer: (format: string) => Parameters<Route["fulfill"]>[0]) {
  const sent: { body: { alert_ids: string[]; format: string }; csrf: string | undefined }[] = [];
  await page.route("**/api/v1/alerts/export", (route) => {
    const body = route.request().postDataJSON() as { alert_ids: string[]; format: string };
    sent.push({ body, csrf: route.request().headers()["x-csrf-token"] });
    return route.fulfill(answer(body.format));
  });
  return sent;
}

const exportBar = (page: Page) => page.getByRole("group", { name: "Xuất cảnh báo đã chọn" });

test("SOC Analyst tải tệp CEF và STIX của các cảnh báo đã chọn", async ({ page }) => {
  await serve(page);
  const sent = await serveExport(page, (format) => ({
    body: "nội dung",
    headers: {
      "content-type": format === "cef" ? "text/plain; charset=utf-8" : "application/stix+json;version=2.1",
      "content-disposition": `attachment; filename="edr-canh-bao-20261224-030000.${format === "cef" ? "cef" : "stix.json"}"`,
    },
  }));
  await page.goto("/alerts");
  await expect(exportBar(page)).toHaveCount(0);
  await select(page, 1).check();
  await select(page, 3).check();

  let download = page.waitForEvent("download");
  await exportBar(page).getByRole("button", { name: "Xuất CEF" }).click();
  expect((await download).suggestedFilename()).toBe("edr-canh-bao-20261224-030000.cef");
  await expect(page.getByRole("status").filter({ hasText: "Đã tải tệp của 2 cảnh báo." })).toBeVisible();
  download = page.waitForEvent("download");
  await exportBar(page).getByRole("button", { name: "Xuất STIX" }).click();
  expect((await download).suggestedFilename()).toBe("edr-canh-bao-20261224-030000.stix.json");

  const ids = [alert(1).alert_id, alert(3).alert_id];
  expect(sent).toEqual([{ csrf, body: { alert_ids: ids, format: "cef" } }, { csrf, body: { alert_ids: ids, format: "stix" } }]);
  await expect(select(page, 1)).toBeChecked(); // Xuất không đổi gì nên giữ lựa chọn để làm việc tiếp.
});

test("Tệp quá cỡ hoặc cảnh báo không còn thì trang nói rõ phải làm gì", async ({ page }) => {
  await serve(page);
  let answer: [number, string] = [422, "EXPORT_TOO_LARGE"];
  await serveExport(page, () => ({ status: answer[0], json: { code: answer[1] } }));
  await page.goto("/alerts");
  await select(page, 1).check();

  await exportBar(page).getByRole("button", { name: "Xuất STIX" }).click();
  await expect(page.getByRole("alert")).toHaveText("Tệp xuất quá 8 MiB. Hãy chọn ít cảnh báo hơn.");
  await select(page, 2).check(); // Đổi lựa chọn thì lời báo cũ không còn đúng.
  await expect(page.getByRole("alert")).toHaveCount(0);

  answer = [404, "ALERT_NOT_FOUND"];
  await exportBar(page).getByRole("button", { name: "Xuất CEF" }).click();
  await expect(page.getByRole("alert")).toContainText("Hãy làm mới rồi chọn lại.");
  answer = [503, "TEMPORARILY_UNAVAILABLE"];
  await exportBar(page).getByRole("button", { name: "Xuất CEF" }).click();
  await expect(page.getByRole("alert")).toContainText("Chưa xuất được.");
});

// Lượt tải tệp đi đường riêng (không đọc JSON) nhưng phải phản ứng với lỗi phiên như mọi lượt gọi khác.
test("Phiên hết hạn đúng lúc xuất thì về trang đăng nhập và không tải tệp nào", async ({ page }) => {
  await serve(page);
  await serveExport(page, () => ({ status: 401, json: { code: "AUTHENTICATION_REQUIRED" } }));
  let downloads = 0;
  page.on("download", () => downloads++);
  await page.goto("/alerts");
  await select(page, 1).check();

  await exportBar(page).getByRole("button", { name: "Xuất CEF" }).click();
  await expect(page).toHaveURL(/\/login/);
  await expect(page.getByRole("status")).toHaveText("Phiên đã hết hạn. Vui lòng đăng nhập lại.");
  expect(downloads).toBe(0);
});

test("Read-only không chọn được cảnh báo nên không có nút xuất", async ({ page }) => {
  await serve(page, "read_only");
  await page.goto("/alerts");
  await expect(page.getByRole("link", { name: "Cảnh báo 1" })).toBeVisible();
  await expect(page.getByRole("checkbox", { name: /^Chọn / })).toHaveCount(0);
  await expect(exportBar(page)).toHaveCount(0);
});

// Đi từ đối tượng tới lịch sử kiểm toán (06.23 mục 8.7): lọc đúng cảnh báo này, 365 ngày gần nhất.
test("Administrator đi từ cảnh báo tới lịch sử kiểm toán của nó", async ({ page }) => {
  await page.clock.setFixedTime(new Date("2026-12-24T03:00:00.000Z"));
  await serve(page, "administrator");
  const queries: string[] = [];
  await page.route(/\/api\/v1\/audit(?:\?|$)/, (route) => {
    queries.push(new URL(route.request().url()).searchParams.toString());
    return route.fulfill({ json: { items: [], next_cursor: null, rejected_count: 0, sources: [], complete_until: null } });
  });
  const id = alert(1).alert_id;
  await page.goto(`/alerts/${id}`);
  await page.getByRole("link", { name: "Lịch sử kiểm toán" }).click();

  const query = `object_type=alert&object_id=${id}&from=2025-12-24T03%3A00%3A00.000Z`;
  await expect(page).toHaveURL(`/audit?${query}`);
  await expect(page.getByRole("heading", { name: "Kiểm toán" })).toBeFocused();
  await expect.poll(() => queries.at(-1)).toBe(query);
});

test("SOC Analyst không thấy liên kết lịch sử kiểm toán ở cảnh báo", async ({ page }) => {
  await serve(page);
  await page.goto(`/alerts/${alert(1).alert_id}`);
  await expect(page.getByRole("region", { name: "Cảnh báo 1" })).toBeVisible();
  await expect(page.getByRole("link", { name: "Lịch sử kiểm toán" })).toHaveCount(0);
});
