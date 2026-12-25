import { expect, test, type Page } from "@playwright/test";
import type { Alert, AlertDetail } from "../src/alerts/contracts";
import { deletedGroup, groupNode, rootGroup, serveTree } from "./groups";

const agentID = "7dcff4ce-88bf-463e-8482-e9bf56ed7af1";
const groupID = "e0b8d3dd-70af-43d1-a947-2e649ff431fa";
const now = "2026-12-23T03:00:00.000Z";

// Cảnh báo mẫu thứ n. Tên khác nhau để bài kiểm chỉ đúng dòng cần xem.
function alert(n: number, edit: Partial<Alert> = {}): Alert {
  return {
    alert_id: String(n).padStart(64, "0"), source: "rule", rule_id: "0190f3c2-7a11-7c55-9d0e-2b6f0c1d4e5f", rule_version: 2,
    title: `Cảnh báo ${n}`, attack: ["T1110"], severity_id: 4, risk_score: 70,
    entity_fields: ["src_endpoint.ip"], entity_value: `198.51.100.${n}`, event_count: 11, partial: false,
    first_seen_at: "2026-12-23T02:00:00.000Z", last_seen_at: "2026-12-23T02:41:00.000Z", last_received_at: "2026-12-23T02:41:05.000Z",
    status: "new", status_seq: 1, events_after_close: null, still_active: false, account_name: "", agent_count: 1, latest_hostname: "KT-05", ...edit,
  };
}

// Hồ sơ của một cảnh báo mẫu: hai Máy thấy được, còn Máy ngoài phạm vi, ba bản tin.
function detail(item: Alert, edit: Partial<AlertDetail> = {}): AlertDetail {
  return {
    ...item, description: "Một IP đăng nhập sai nhiều lần.",
    agents: [
      { agent_id: agentID, group_id: groupID, hostname: "KT-05", last_seen_at: "2026-12-23T02:41:00.000Z", connection_ip: "198.51.100.23" },
      // Server chưa biết IP của bản cài này.
      { agent_id: "552c71c8-f1ae-497d-9b1a-2d686d140fe5", group_id: "", hostname: "", last_seen_at: "2026-12-23T02:07:00.000Z", connection_ip: "" },
    ],
    agents_outside_scope: true,
    observables: [
      { name: "src_endpoint.ip", type_id: 2, value: "198.51.100.1" },
      { name: "process.file.path", type_id: 99, value: "C:\\Windows\\System32\\certutil.exe" },
    ],
    events: [],
    pulses: [
      { received_at: "2026-12-23T02:41:05.000Z", event_count: 0 },
      { received_at: "2026-12-23T02:12:00.000Z", event_count: 200 },
      { received_at: "2026-12-23T02:07:00.000Z", event_count: 800 },
    ],
    history: [],
    ioc: null,
    ...edit,
  };
}

test.use({ timezoneId: "Asia/Ho_Chi_Minh" });

const tree = [rootGroup, groupNode(groupID, "Kế toán"), groupNode("5b0c2f6e-9d1a-4c37-8a54-3e7f1b2d6c90", "Kế toán kho", groupID)];

// Dựng phiên của vai trò role và cây nhóm. Trả bộ đếm số lần console báo người dùng có thao tác, kèm cây nhóm đang phục vụ.
async function authenticate(page: Page, role = "read_only") {
  const activity = { count: 0, groups: await serveTree(page, tree, [deletedGroup]) };
  await page.route("**/api/v1/auth/session", (route) => route.fulfill({ json: {
    user_id: "aaf55c44-85fa-4e20-9ab0-69b04c48350a", role,
    password_change_required: false, csrf_token: "a".repeat(43),
    idle_expires_at: "2027-01-01T00:00:00Z", absolute_expires_at: "2027-01-01T12:00:00Z",
  } }));
  await page.route("**/api/v1/auth/session/activity", (route) => {
    activity.count++;
    return route.fulfill({ status: 204 });
  });
  await page.route(/\/api\/v1\/machines(?:\?|$)/, (route) => route.fulfill({ json: { items: [], next_cursor: null } }));
  await page.route("**/api/v1/alerts/summary", (route) => route.fulfill({ json: { still_active: 0, tallies: [] } }));
  return activity;
}

// Giả tuyến danh sách. answer nhận cursor của yêu cầu và trả JSON, hoặc một số là mã lỗi HTTP. Trả danh
// sách query đã gửi.
async function serveList(page: Page, answer: (cursor: string | null) => object | number) {
  const queries: URLSearchParams[] = [];
  await page.route(/\/api\/v1\/alerts(?:\?|$)/, (route) => {
    const query = new URL(route.request().url()).searchParams;
    queries.push(query);
    const result = answer(query.get("cursor"));
    return typeof result === "number"
      ? route.fulfill({ status: result, json: { code: "TEMPORARILY_UNAVAILABLE" } })
      : route.fulfill({ json: result });
  });
  return queries;
}

test("danh sách mở sẵn bộ lọc chưa đóng, giữ thứ tự của server và nói rõ thực thể, Máy, số lần", async ({ page }) => {
  await authenticate(page);
  const queries = await serveList(page, () => ({ next_cursor: null, items: [
    alert(3, { partial: true, event_count: 1000, agent_count: 13, status: "in_progress" }),
    // Giờ phát sinh của Máy sai đồng hồ không được đổi thứ tự.
    alert(1, { title: "Nghi Agent bị nhân bản", entity_fields: ["edr.agent_id"], entity_value: agentID, last_seen_at: "2031-01-01T00:00:00.000Z" }),
    alert(2, { title: "Tài khoản quản trị bị khoá tạm", source: "system", severity_id: 3, risk_score: 40, entity_fields: ["user.uid"],
      entity_value: "8767b332-a783-46d3-a8b8-1a2755469109", agent_count: 0, latest_hostname: "", attack: [] }),
    alert(4, { title: "Agent mới đăng ký", severity_id: 2, entity_fields: ["edr.group_id"], entity_value: groupID, latest_hostname: "" }),
  ] }));

  await page.goto("/machines");
  const links = page.getByRole("navigation", { name: "Điều hướng chính" }).getByRole("link");
  await expect(links.first()).toHaveText("Cảnh báo");
  await links.first().click();
  await expect(page.getByRole("heading", { name: "Cảnh báo", level: 1 })).toBeFocused();
  await expect(page.getByText("Đang lọc: Chưa đóng")).toBeVisible();
  expect(queries[0].get("status")).toBe("new,in_progress");

  const rows = page.getByRole("row");
  await expect(rows).toHaveCount(5); // Một hàng tiêu đề và bốn cảnh báo.
  await expect(rows.nth(1)).toContainText("Cao");
  await expect(rows.nth(1)).toContainText("70");
  await expect(rows.nth(1)).toContainText("IP nguồn");
  await expect(rows.nth(1)).toContainText("198.51.100.3");
  await expect(rows.nth(1)).toContainText("KT-05 và 12 Máy khác");
  await expect(rows.nth(1)).toContainText("từ 1.000 lần trở lên");
  await expect(rows.nth(1)).toContainText("Đang xử lý");
  await expect(rows.nth(2)).toContainText("Nghi Agent bị nhân bản");
  await expect(rows.nth(2)).not.toContainText(agentID);
  await expect(rows.nth(3)).toContainText("Tài khoản quản trị bị khoá tạm");
  await expect(rows.nth(3)).toContainText("Trung bình");
  await expect(rows.nth(3)).toContainText("Mới");
  await expect(rows.nth(4)).toContainText("Kế toán");
  await expect(rows.nth(4)).not.toContainText(groupID);
});

test("lật trang bằng mốc của API; chỉ trang đầu tự làm mới 30 giây", async ({ page }) => {
  await page.clock.install({ time: new Date(now) });
  const activity = await authenticate(page);
  let title = "Cảnh báo 1";
  const queries = await serveList(page, (cursor) => cursor === null
    ? { items: [alert(1, { title })], next_cursor: "trang-2" }
    : { items: [alert(2)], next_cursor: null });

  await page.goto("/alerts");
  await expect(page.getByRole("link", { name: "Cảnh báo 1" })).toBeVisible();
  title = "Cảnh báo vừa tới";
  await page.clock.fastForward(29_000);
  expect(queries).toHaveLength(1);
  await page.clock.fastForward(1_000);
  await expect(page.getByRole("link", { name: "Cảnh báo vừa tới" })).toBeVisible();
  expect(activity.count, "tự làm mới không được gia hạn phiên").toBe(0);

  await page.getByRole("link", { name: "Trang sau" }).press("Enter");
  await expect(page.getByRole("link", { name: "Cảnh báo 2" })).toBeVisible();
  await expect(page.getByRole("link", { name: "Cảnh báo vừa tới" })).toHaveCount(0);
  await expect(page.getByRole("region", { name: "Danh sách cảnh báo" })).toBeFocused();
  await expect(page.getByRole("link", { name: "Trang sau" })).toHaveCount(0);
  expect(queries.at(-1)?.get("cursor")).toBe("trang-2");
  expect(queries.at(-1)?.get("status")).toBe("new,in_progress");
  await expect.poll(() => activity.count, { message: "bấm phím là thao tác của người dùng" }).toBe(1);
  const sent = queries.length;
  await page.clock.fastForward(120_000);
  await expect(page.getByRole("link", { name: "Cảnh báo 2" })).toBeVisible();
  expect(queries).toHaveLength(sent);

  await page.getByRole("link", { name: "Về trang đầu" }).click();
  await expect(page.getByRole("link", { name: "Cảnh báo vừa tới" })).toBeVisible();
  const back = queries.length;
  await page.clock.fastForward(30_000);
  await expect.poll(() => queries.length).toBe(back + 1);

  // Tab ẩn thì dừng, tab hiện lại thì tải ngay một lần.
  const showTab = (state: "hidden" | "visible") => page.evaluate((value) => {
    Object.defineProperty(document, "visibilityState", { configurable: true, value });
    document.dispatchEvent(new Event("visibilitychange", { bubbles: true }));
  }, state);
  await showTab("hidden");
  await page.clock.fastForward(90_000);
  expect(queries).toHaveLength(back + 1);
  await showTab("visible");
  await expect.poll(() => queries.length).toBe(back + 2);
});

test("làm mới giữ tiêu điểm bàn phím khi dòng đổi chỗ, và giữ danh sách cũ khi lỗi", async ({ page }) => {
  await page.clock.install({ time: new Date(now) });
  await authenticate(page);
  let answer: object | number = { items: [alert(1), alert(2), alert(3)], next_cursor: null };
  await serveList(page, () => answer);
  await page.goto("/alerts");
  const second = page.getByRole("link", { name: "Cảnh báo 2" });
  await second.focus();

  answer = { items: [alert(3), alert(1), alert(2)], next_cursor: null };
  await page.clock.fastForward(30_000);
  await expect(page.getByRole("row").nth(1)).toContainText("Cảnh báo 3");
  await expect(second).toBeFocused();

  answer = 503;
  await page.clock.fastForward(30_000);
  await expect(page.getByRole("alert")).toContainText("Chưa đọc được cảnh báo.");
  await expect(second).toBeFocused();
  await expect(page.getByRole("row")).toHaveCount(4);

  answer = { items: [alert(1)], next_cursor: null }; // Cảnh báo đang có tiêu điểm rời danh sách.
  await page.clock.fastForward(30_000);
  await expect(second).toHaveCount(0);
  await expect(page.getByRole("alert")).toHaveCount(0);
  await expect(page.getByRole("region", { name: "Danh sách cảnh báo" })).toBeFocused();
});

test("phân biệt đang tải, lỗi tải và không có cảnh báo", async ({ page }) => {
  await authenticate(page);
  let release!: () => void;
  const wait = new Promise<void>((resolve) => { release = resolve; });
  let calls = 0;
  await page.route(/\/api\/v1\/alerts(?:\?|$)/, async (route) => {
    if (++calls > 1) return route.fulfill({ json: { items: [], next_cursor: null } });
    await wait;
    return route.fulfill({ status: 503, json: { code: "TEMPORARILY_UNAVAILABLE" } });
  });
  const empty = page.getByText("Không có cảnh báo nào chưa đóng.");

  await page.goto("/alerts");
  await expect(page.getByRole("status")).toHaveText("Đang tải cảnh báo…");
  await expect(empty).toHaveCount(0);
  release();
  await expect(page.getByRole("alert")).toContainText("Chưa đọc được cảnh báo.");
  await expect(empty).toHaveCount(0);
  await page.getByRole("button", { name: "Thử lại" }).press("Enter");
  await expect(empty).toBeVisible();
  await expect(page.getByRole("alert")).toHaveCount(0);
});

test("mở chi tiết bằng bàn phím: tóm tắt, thực thể, Máy, đối tượng và nhịp xuất hiện", async ({ page }) => {
  await authenticate(page);
  const item = alert(1, { event_count: 1000, partial: true, agent_count: 2 });
  await serveList(page, (cursor) => ({ items: cursor ? [item] : [alert(9)], next_cursor: cursor ? null : "trang-2" }));
  await page.route(`**/api/v1/alerts/${item.alert_id}`, (route) => route.fulfill({ json: detail(item) }));

  await page.goto("/alerts?cursor=trang-2");
  await page.getByRole("link", { name: "Cảnh báo 1" }).press("Enter");
  await expect(page).toHaveURL(new RegExp(`/alerts/${item.alert_id}`));
  await expect(page.getByRole("heading", { name: "Chi tiết cảnh báo", level: 1 })).toBeFocused();
  await page.reload();

  const summary = page.getByRole("region", { name: "Cảnh báo 1" });
  await expect(summary).toContainText("Một IP đăng nhập sai nhiều lần.");
  for (const [label, value] of [
    ["Mức độ", "Cao"], ["Điểm rủi ro", "70"], ["Trạng thái", "Mới"], ["Thực thể", "198.51.100.1"], ["Thực thể", "IP nguồn"],
    ["Số lần", "từ 1.000 lần trở lên"], ["Lần đầu", "9:00:00"], ["Lần cuối", "9:41:00"], ["Nhận gần nhất", "9:41:05"],
    ["Nơi phát hiện", "Luật phát hiện"], ["MITRE ATT&CK", "T1110"],
  ]) await expect(summary.getByRole("term").filter({ hasText: label }).locator("..")).toContainText(value);

  const machines = page.getByRole("region", { name: "Máy" });
  await expect(machines.getByRole("row").nth(1)).toContainText("KT-05");
  await expect(machines.getByRole("row").nth(1)).toContainText("Kế toán");
  await expect(machines.getByRole("row").nth(2)).toContainText("Chưa biết");
  await expect(machines.getByRole("columnheader", { name: "IP kết nối" })).toBeVisible();
  await expect(machines.getByRole("row").nth(1)).toContainText("198.51.100.23");
  // Nhãn phải nói đúng đây là IP của đường nối, không phải IP trong mạng của Máy.
  await expect(machines).toContainText("sau NAT");
  await expect(machines).toContainText("Còn Máy ngoài phạm vi của bạn.");

  const observables = page.getByRole("region", { name: "Đối tượng" });
  await expect(observables.getByRole("row").nth(1)).toContainText("Địa chỉ IP");
  await expect(observables.getByRole("row").nth(2)).toContainText("process.file.path");
  await expect(observables.getByRole("row").nth(2)).toContainText("certutil.exe");

  const pulses = page.getByRole("region", { name: "Nhịp xuất hiện" });
  await expect(pulses.getByRole("img")).toHaveAttribute("aria-label", /3 bản tin.*nhiều nhất 800 lần/);
  await pulses.getByText("Xem dạng bảng").press("Enter");
  await expect(pulses.getByRole("row").nth(1)).toContainText("Còn tiếp diễn");
  await expect(pulses.getByRole("row").nth(3)).toContainText("800 lần");

  await page.getByRole("link", { name: "Về danh sách cảnh báo" }).press("Enter");
  await expect(page).toHaveURL(/\/alerts\?cursor=trang-2$/);
});

test("chi tiết vẫn mở khi không đọc được IP kết nối, và nói rõ là chưa đọc được", async ({ page }) => {
  await authenticate(page);
  const item = alert(1);
  const loaded = detail(item);
  await page.route(`**/api/v1/alerts/${item.alert_id}`, (route) =>
    route.fulfill({ json: { ...loaded, agents: loaded.agents.map((agent) => ({ ...agent, connection_ip: null })) } }));

  await page.goto(`/alerts/${item.alert_id}`);
  const machines = page.getByRole("region", { name: "Máy" });
  await expect(machines.getByRole("row").nth(1)).toContainText("KT-05");
  await expect(machines.getByRole("row").nth(1)).toContainText("Chưa đọc được");
});

test("chi tiết không tự tải lại, và nói đúng lý do khi không mở được", async ({ page }) => {
  await page.clock.install({ time: new Date(now) });
  await authenticate(page);
  const item = alert(1);
  const answers: [number, object][] = [
    [404, { code: "ALERT_NOT_FOUND" }], [503, { code: "TEMPORARILY_UNAVAILABLE" }],
    [200, detail(item, { agents: [], agents_outside_scope: false, observables: [], pulses: [{ received_at: now, event_count: 1 }] })],
  ];
  let calls = 0;
  await page.route(`**/api/v1/alerts/${item.alert_id}`, (route) => {
    const [status, json] = answers[calls++];
    return route.fulfill({ status, json });
  });

  await page.goto("/alerts/khong-hop-le");
  await expect(page.getByRole("alert")).toContainText("Mã cảnh báo không hợp lệ.");
  await page.goto(`/alerts/${item.alert_id}`);
  await expect(page.getByRole("alert")).toContainText("Không tìm thấy cảnh báo.");
  // Mỗi lần mở một ID không thấy được đều ghi kiểm toán, nên trang không được tự hỏi lại.
  await page.clock.fastForward(120_000);
  expect(calls).toBe(1);
  await page.getByRole("button", { name: "Thử lại" }).click();
  await expect(page.getByRole("alert")).toContainText("Chưa đọc được cảnh báo.");
  await page.getByRole("button", { name: "Thử lại" }).click();
  await expect(page.getByText("Cảnh báo không gắn với Máy nào.")).toBeVisible();
  await expect(page.getByText("Không có đối tượng nào.")).toBeVisible();
  await expect(page.getByRole("region", { name: "Nhịp xuất hiện" }).getByRole("img")).toHaveCount(0);
  expect(calls).toBe(3);
});

test("cảnh báo do Agent báo nói Agent đã làm gì, và can thiệp Agent mở được luật của nó", async ({ page }) => {
  await authenticate(page);
  const forwarded = alert(1, {
    source: "endpoint", title: "Cảnh báo tại máy", entity_fields: ["edr.agent_id", "finding_info.types"],
    entity_value: JSON.stringify([agentID, "trojan"]), event_count: 1000,
  });
  const tamper = alert(2, {
    source: "system", title: "Can thiệp Agent", entity_fields: ["edr.agent_id", "edr.tamper_type"], entity_value: JSON.stringify([agentID, "synthetic"]),
  });
  const sample = (n: number, disposition_id: number | null) => ({
    event_id: String(n).padStart(64, "0"), agent_id: agentID, time: "2026-12-23T02:00:00.000Z", expires_at: "2027-01-23T02:00:00.000Z", disposition_id,
  });
  await page.route(`**/api/v1/alerts/${forwarded.alert_id}`, (route) => route.fulfill({ json: detail(forwarded, { events: [sample(1, 3), sample(2, null)] }) }));
  await page.route(`**/api/v1/alerts/${tamper.alert_id}`, (route) => route.fulfill({ json: detail(tamper, { events: [sample(3, null)] }) }));

  await page.goto(`/alerts/${forwarded.alert_id}`);
  const summary = page.getByRole("region", { name: "Cảnh báo tại máy" });
  await expect(summary).toContainText("KT-05 · trojan");
  await expect(summary).toContainText("Máy, Loại phát hiện");
  const events = page.getByRole("region", { name: "Sự kiện mẫu" });
  await expect(events.getByRole("columnheader", { name: "Xử lý tại máy" })).toBeVisible();
  await expect(events.getByRole("row").nth(1)).toContainText("Đã cách ly");
  await expect(events.getByRole("row").nth(1)).toContainText("KT-05");
  await expect(events.getByRole("row").nth(2)).toContainText("Chưa biết");
  await expect(events).toContainText("Hiện 2 sự kiện mẫu trong 1.000 lần.");

  await page.goto(`/alerts/${tamper.alert_id}`);
  await expect(page.getByRole("link", { name: "Mở luật này" })).toHaveAttribute("href", `/rules/${tamper.rule_id}`);
  // Can thiệp không có kết quả xử lý, nên bảng không bày cột toàn "Chưa biết".
  await expect(page.getByRole("region", { name: "Sự kiện mẫu" }).getByRole("columnheader", { name: "Xử lý tại máy" })).toHaveCount(0);
});

test("cảnh báo tình trạng phát hiện mở được luật đang gặp sự cố", async ({ page }) => {
  await authenticate(page);
  const ruleID = "0190f3c2-7a11-7c55-9d0e-2b6f0c1d4e5f";
  const health = { source: "system" as const, attack: [], agent_count: 0, latest_hostname: "" };
  const about = alert(1, { ...health, entity_fields: ["edr.rule_id"], entity_value: ruleID });
  const system = alert(2, { ...health, entity_fields: ["edr.check"], entity_value: "holds" });
  for (const item of [about, system]) {
    await page.route(`**/api/v1/alerts/${item.alert_id}`, (route) =>
      route.fulfill({ json: detail(item, { agents: [], agents_outside_scope: false, observables: [] }) }));
  }

  await page.goto(`/alerts/${about.alert_id}`);
  await expect(page.getByRole("link", { name: "Mở luật đang gặp sự cố" })).toHaveAttribute("href", `/rules/${ruleID}`);

  // Sự cố không gắn với luật nào thì không có gì để mở.
  await page.goto(`/alerts/${system.alert_id}`);
  await expect(page.getByRole("region", { name: "Cảnh báo 2" })).toContainText("Phạm vi chặn");
  await expect(page.getByRole("link", { name: "Mở luật đang gặp sự cố" })).toHaveCount(0);
});

// Đếm hàng cảnh báo, không kể hàng tiêu đề.
const rows = (page: Page) => page.getByRole("region", { name: "Danh sách cảnh báo" }).locator("tbody tr");

test("lọc và tìm: địa chỉ và API cùng bộ lọc, giữ qua lật trang, chi tiết và liên kết lạ", async ({ page }) => {
  await authenticate(page);
  const item = alert(1);
  const queries = await serveList(page, (cursor) => ({ items: [cursor ? alert(2) : item], next_cursor: cursor ? null : "trang-2" }));
  await page.route(`**/api/v1/alerts/${item.alert_id}`, (route) => route.fulfill({ json: detail(item) }));
  const last = () => Object.fromEntries(queries.at(-1)!);
  const form = page.getByRole("form", { name: "Bộ lọc cảnh báo" });

  await page.goto("/alerts");
  await expect(form.getByRole("group", { name: "Trạng thái" }).getByRole("checkbox", { checked: true })).toHaveCount(2);
  await form.getByRole("checkbox", { name: "Cao" }).check();
  await form.getByRole("checkbox", { name: "Nghiêm trọng" }).check();
  await form.getByRole("checkbox", { name: "IoC" }).check();
  await form.getByLabel("Nhóm").selectOption(groupID);
  await form.getByLabel("Tìm cảnh báo").fill("  certutil ");
  await form.getByLabel("Tìm cảnh báo").press("Enter");

  const chosen = { severity: "4,5", source: "ioc", group_id: groupID, q: "certutil" };
  await expect.poll(last).toEqual({ ...chosen, status: "new,in_progress" });
  expect(Object.fromEntries(new URL(page.url()).searchParams)).toEqual(chosen);
  await expect(page.getByText("Đang lọc:")).toContainText("Chưa đóng (Mới và Đang xử lý) · Mức Cao, Nghiêm trọng · Nơi phát hiện: IoC · Tìm “certutil” · Nhóm Kế toán và nhóm con");
  await expect(page.getByRole("region", { name: "Danh sách cảnh báo" })).toBeFocused();

  // Trang sau, chi tiết rồi quay lại đều giữ bộ lọc.
  await page.getByRole("link", { name: "Trang sau" }).click();
  await expect.poll(last).toEqual({ ...chosen, status: "new,in_progress", cursor: "trang-2" });
  await page.getByRole("link", { name: "Về trang đầu" }).click();
  await expect.poll(() => new URL(page.url()).searchParams.get("cursor")).toBeNull();
  await page.getByRole("link", { name: "Cảnh báo 1" }).click();
  await page.getByRole("link", { name: "Về danh sách cảnh báo" }).click();
  await expect(form.getByLabel("Tìm cảnh báo")).toHaveValue("certutil");
  await expect(form.getByRole("checkbox", { name: "Cao" })).toBeChecked();

  // Bỏ hết đánh dấu trạng thái là mọi trạng thái: không gửi status.
  await form.getByRole("checkbox", { name: "Mới" }).uncheck();
  await form.getByRole("checkbox", { name: "Đang xử lý" }).uncheck();
  await form.getByRole("button", { name: "Áp dụng" }).click();
  await expect.poll(last).toEqual(chosen);
  await expect(page).toHaveURL(/status=all/);

  await form.getByRole("checkbox", { name: "Đã xử lý còn tiếp diễn" }).check();
  await expect(form.getByRole("group", { name: "Trạng thái" }).getByRole("checkbox", { name: "Mới" })).toBeDisabled();
  await form.getByRole("button", { name: "Áp dụng" }).click();
  await expect.poll(last).toEqual({ ...chosen, still_active: "true" });

  await form.getByRole("button", { name: "Đặt lại" }).click();
  await expect(page).toHaveURL(/\/alerts$/);
  await expect.poll(last).toEqual({ status: "new,in_progress" });
  await expect(form.getByLabel("Tìm cảnh báo")).toHaveValue("");

  // Liên kết "cùng luật" ở chi tiết mở danh sách mọi trạng thái của luật đó, và form hiện đúng.
  await page.getByRole("link", { name: "Cảnh báo 1" }).click();
  await page.getByRole("link", { name: "Cảnh báo cùng luật này" }).click();
  await expect.poll(last).toEqual({ rule_id: item.rule_id });
  await expect(form.getByLabel("ID luật")).toHaveValue(item.rule_id);
  await expect(form.getByRole("group", { name: "Trạng thái" }).getByRole("checkbox", { checked: true })).toHaveCount(0);
});

test("lọc theo Máy và giờ, và báo ô sai mà không gửi đi", async ({ page }) => {
  await authenticate(page);
  const machineID = "c0c9a2f6-5b0e-4a55-9d1a-1d3b8a0f9e21";
  const machine = {
    machine_id: machineID, identity_status: "verified", agent_id: agentID, group_id: groupID, hostname: "KT-07",
    connection: "online", lifecycle: "active", agent_version: "1.0.0", last_seen_at: now, policy_state: "applied", policy_slow: false,
  };
  // Đăng ký sau authenticate nên hai tuyến này được xét trước danh sách Máy rỗng.
  await page.route(/\/api\/v1\/machines\?q=/, (route) => route.fulfill({ json: {
    items: [machine], next_cursor: null,
  } }));
  await page.route(`**/api/v1/machines/${machineID}`, (route) => route.fulfill({ json: {
    ...machine, os_version: "Windows 11", session_opened_at: now, certificate: null, uninstall_secret_status: null, supports_scan: false, last_scan: null,
    installations: [], connection_ip: null, policy: [],
  } }));
  const queries = await serveList(page, () => ({ items: [], next_cursor: null }));
  const form = page.getByRole("form", { name: "Bộ lọc cảnh báo" });

  await page.goto("/alerts");
  await expect(page.getByText("Không có cảnh báo nào chưa đóng.")).toBeVisible();

  await form.getByLabel("Tìm cảnh báo").fill("K");
  await form.getByLabel("ID luật").fill("T1110");
  await form.getByRole("button", { name: "Áp dụng" }).click();
  await expect(form.getByLabel("Tìm cảnh báo")).toHaveAttribute("aria-invalid", "true");
  await expect(form.getByLabel("Tìm cảnh báo")).toHaveAccessibleDescription("Chuỗi tìm cần từ 2 tới 200 ký tự.");
  await expect(form.getByLabel("Tìm cảnh báo")).toBeFocused();
  await expect(form.getByLabel("ID luật")).toHaveAccessibleDescription(/ID luật không đúng dạng/);
  expect(queries).toHaveLength(1);

  await form.getByRole("button", { name: "Đặt lại" }).click();
  await form.getByLabel("Tìm Máy").fill("KT-07");
  await form.getByLabel("Máy", { exact: true }).selectOption(machineID);
  await form.getByLabel("Mốc thời gian").selectOption("event");
  await form.getByLabel("Từ giờ").fill("2026-12-21T09:00");
  await form.getByLabel("Đến giờ").fill("2026-12-22T09:00");
  await form.getByRole("button", { name: "Áp dụng" }).click();
  await expect.poll(() => Object.fromEntries(queries.at(-1)!)).toEqual({
    status: "new,in_progress", machine_id: machineID, time_basis: "event",
    from: "2026-12-21T02:00:00.000Z", to: "2026-12-22T02:00:00.000Z",
  });
  await expect(page.getByText("Đang lọc:")).toContainText("Máy KT-07");
  await expect(page.getByText("Đang lọc:")).toContainText("Có sự kiện từ ");
  await expect(page.getByText("Không có cảnh báo nào khớp bộ lọc.")).toBeVisible();

  // Địa chỉ sai do sửa tay: lời nhắn chỉ cách thoát, form vẫn dùng được.
  await page.route(/\/api\/v1\/alerts(?:\?|$)/, (route) => new URL(route.request().url()).searchParams.has("severity")
    ? route.fulfill({ status: 400, json: { code: "INVALID_REQUEST" } })
    : route.fulfill({ json: { items: [alert(1)], next_cursor: null } }));
  await page.goto("/alerts?severity=9");
  await expect(page.getByRole("alert")).toContainText("Hãy đặt lại bộ lọc.");
  await form.getByRole("button", { name: "Đặt lại" }).click();
  await expect(rows(page)).toHaveCount(1);
});

// LLD 9.3 mục 23.4 và 26: theo nhóm lúc nhận, gồm nhóm con, nên chọn được cả nhóm đã xoá.
test("lọc theo nhóm lúc nhận: chọn được nhóm cha và nhóm đã xoá, tên nhóm đã xoá có đuôi", async ({ page }) => {
  await authenticate(page);
  const old = alert(1, { entity_fields: ["edr.group_id"], entity_value: deletedGroup.group_id });
  const queries = await serveList(page, () => ({ items: [old], next_cursor: null }));
  await page.goto("/alerts");
  const group = page.getByRole("form", { name: "Bộ lọc cảnh báo" }).getByLabel("Nhóm");
  await expect(group).toHaveAccessibleDescription("Theo nhóm lúc nhận, gồm nhóm con");
  expect((await group.getByRole("option").allInnerTexts()).map((text) => text.trim()))
    .toEqual(["Tất cả nhóm", "Toàn tổ chức", "Kế toán", "Kế toán kho", "Kho cũ (đã xoá)"]);
  await expect(group.locator('optgroup[label="Nhóm đã xoá"] option')).toHaveCount(1);
  await expect(rows(page).first()).toContainText("Kho cũ (đã xoá)"); // Thực thể của cảnh báo là nhóm đã xoá.

  await group.selectOption(deletedGroup.group_id);
  await page.getByRole("button", { name: "Áp dụng" }).click();
  await expect.poll(() => queries.at(-1)!.get("group_id")).toBe(deletedGroup.group_id);
  await expect(page.getByText("Đang lọc:")).toContainText("Nhóm Kho cũ (đã xoá) và nhóm con");
  await group.selectOption(groupID);
  await page.getByRole("button", { name: "Áp dụng" }).click();
  await expect.poll(() => queries.at(-1)!.get("group_id")).toBe(groupID);
});

// LLD 9.3 mục 27.2: Agent Management dừng thì không bung được cây. Không nói rõ thì người trực tưởng kho cảnh báo hỏng.
test("lọc theo nhóm mà không đọc được cây nhóm thì nói rõ; bỏ lọc thì trang vẫn chạy", async ({ page }) => {
  const { groups } = await authenticate(page);
  let outage = "cây";
  await page.route(/\/api\/v1\/alerts(?:\?|$)/, (route) => {
    const filtered = new URL(route.request().url()).searchParams.has("group_id");
    return filtered || outage === "kho" ? route.fulfill({ status: 503, json: { code: "TEMPORARILY_UNAVAILABLE" } })
      : route.fulfill({ json: { items: [alert(1)], next_cursor: null } });
  });
  const region = page.getByRole("region", { name: "Danh sách cảnh báo" });
  groups.tree = null;
  await page.goto(`/alerts?group_id=${groupID}`);
  await expect(region.getByRole("alert")).toHaveText("Chưa đọc được cây nhóm nên chưa lọc được theo nhóm. Hãy thử lại, hoặc bỏ lọc theo nhóm để xem tiếp.");
  await page.getByRole("form", { name: "Bộ lọc cảnh báo" }).getByRole("button", { name: "Đặt lại" }).click();
  await expect(rows(page)).toHaveCount(1);

  // Cây đọc được nghĩa là lỗi ở chỗ khác: không đổ cho cây nhóm.
  groups.tree = { groups: tree, deleted: [] };
  outage = "kho";
  await page.goto(`/alerts?group_id=${groupID}`);
  await expect(region.getByRole("alert")).toContainText("Chưa đọc được cảnh báo.");
  await expect(page.getByText(/cây nhóm/)).toHaveCount(0);
});

// Mỗi lần hỏi một nhóm ngoài phạm vi, server ghi một dòng kiểm toán thất bại.
test("lọc nhóm ngoài phạm vi bị 403 thì thôi tự hỏi lại, bấm Thử lại thì hỏi", async ({ page }) => {
  await page.clock.install({ time: new Date(now) });
  await authenticate(page);
  const queries = await serveList(page, () => 403);
  await page.goto(`/alerts?group_id=${groupID}`);
  await expect(page.getByRole("region", { name: "Danh sách cảnh báo" }).getByRole("alert")).toBeVisible();
  const before = queries.length;
  await page.clock.runFor(95_000);
  await page.evaluate(() => document.dispatchEvent(new Event("visibilitychange", { bubbles: true })));
  await page.clock.runFor(1_000);
  expect(queries).toHaveLength(before);
  await page.getByRole("button", { name: "Thử lại" }).click();
  await expect.poll(() => queries.length).toBe(before + 1);
});

// Một sự kiện mẫu thứ n trong hồ sơ và dòng tương ứng của tuyến đọc nội dung.
const sampleEvent = (n: number, expires_at = "2027-01-23T02:00:00.000Z") => ({
  event_id: String(n).padStart(64, "0"), agent_id: agentID, time: "2026-12-23T02:00:00.000Z", expires_at, disposition_id: null,
});
const sourceEvent = (n: number, state: "readable" | "expired" | "unreadable") => ({
  ...sampleEvent(n), state, quarantine_item_id: null,
  event: state !== "readable" ? null : {
    event_id: sampleEvent(n).event_id, agent_id: agentID, hostname: "KT-05", class_uid: 3002, status_id: 2, ocsf_version: "1.4.0",
    time: "2026-12-23T02:00:00.000Z", received_at: "2026-12-23T02:00:01.000Z", ingest_time: "2026-12-23T02:00:02.000Z",
  },
});

test("sự kiện mẫu nói tình trạng đọc, mở được từng sự kiện, và Xem tất cả đi qua các trang", async ({ page }) => {
  await authenticate(page);
  const item = alert(1, { event_count: 120 });
  await page.route(`**/api/v1/alerts/${item.alert_id}`, (route) =>
    route.fulfill({ json: detail(item, { events: [sampleEvent(1), sampleEvent(2), sampleEvent(3)] }) }));
  let reads = 0;
  await page.route(`**/api/v1/alerts/${item.alert_id}/events`, (route) => {
    reads++;
    return route.fulfill({ json: { items: [sourceEvent(1, "readable"), sourceEvent(2, "expired"), sourceEvent(3, "unreadable")] } });
  });
  const cursors: (string | null)[] = [];
  await page.route(new RegExp(`/api/v1/alerts/${item.alert_id}/matches(\\?|$)`), (route) => {
    const cursor = new URL(route.request().url()).searchParams.get("cursor");
    cursors.push(cursor);
    return route.fulfill({ json: cursor ? { items: [sourceEvent(5, "expired")], next_cursor: null }
      : { items: [sourceEvent(4, "readable")], next_cursor: "trang-2" } });
  });

  await page.goto(`/alerts/${item.alert_id}`);
  const events = page.getByRole("region", { name: "Sự kiện mẫu" });
  const row = (n: number) => events.getByRole("row").nth(n);
  await expect(row(2)).toContainText("Đã quá hạn lưu");
  await expect(row(3)).toContainText("Chưa đọc được");
  // Đường dẫn mang giờ phát sinh, để server khỏi tìm ID trong cả kho.
  await expect(row(1).getByRole("link", { name: "Mở sự kiện Xác thực" }))
    .toHaveAttribute("href", `/events/${sampleEvent(1).event_id}?time=2026-12-23T02%3A00%3A00.000Z`);
  await expect(row(2).getByRole("link")).toHaveCount(0);

  await events.getByRole("button", { name: "Xem tất cả" }).click();
  const all = page.getByRole("region", { name: "Tất cả sự kiện" });
  await expect(all.getByRole("row")).toHaveCount(2); // Dòng tiêu đề và một sự kiện.
  await all.getByRole("button", { name: "Tải thêm" }).click();
  await expect(all.getByRole("row")).toHaveCount(3);
  await expect(all.getByRole("row").nth(2)).toContainText("Đã quá hạn lưu");
  await expect(all.getByRole("button", { name: "Tải thêm" })).toHaveCount(0);
  expect(cursors).toEqual([null, "trang-2"]);

  // Làm mới đọc lại cả tình trạng sự kiện: hạn lưu và phạm vi chặn đổi theo giờ.
  expect(reads).toBe(1);
  await page.getByRole("button", { name: "Làm mới" }).click();
  await expect.poll(() => reads).toBe(2);

  // Điền sẵn bản cài và khoảng từ 15 phút trước lần đầu tới 15 phút sau lần cuối.
  const link = page.getByRole("region", { name: "Máy" }).getByRole("row").nth(1).getByRole("link", { name: "Mở trong Sự kiện" });
  const href = new URL((await link.getAttribute("href"))!, "http://console");
  expect(href.pathname).toBe("/events");
  expect(Object.fromEntries(href.searchParams)).toEqual({
    agent_id: agentID, from: "2026-12-23T01:45:00.000Z", to: "2026-12-23T02:56:00.000Z",
  });
});

test("không đọc được nội dung sự kiện thì bảng vẫn nói cái nào đã quá hạn, và thử lại được", async ({ page }) => {
  await authenticate(page);
  const item = alert(1, { event_count: 2 });
  await page.route(`**/api/v1/alerts/${item.alert_id}`, (route) =>
    route.fulfill({ json: detail(item, { events: [sampleEvent(1), sampleEvent(2, "2020-01-01T00:00:00.000Z")] }) }));
  let calls = 0;
  await page.route(`**/api/v1/alerts/${item.alert_id}/events`, (route) => {
    calls++;
    return calls === 1 ? route.fulfill({ status: 503, json: { code: "TEMPORARILY_UNAVAILABLE" } })
      : route.fulfill({ json: { items: [sourceEvent(1, "readable"), sourceEvent(2, "expired")] } });
  });

  await page.goto(`/alerts/${item.alert_id}`);
  const events = page.getByRole("region", { name: "Sự kiện mẫu" });
  await expect(events.getByRole("alert")).toBeVisible();
  await expect(events.getByRole("row").nth(1)).toContainText("Chưa đọc được");
  await expect(events.getByRole("row").nth(2)).toContainText("Đã quá hạn lưu");
  // Đủ mẫu rồi thì không mời xem tất cả.
  await expect(events.getByRole("button", { name: "Xem tất cả" })).toHaveCount(0);
  await events.getByRole("button", { name: "Đọc lại sự kiện" }).click();
  await expect(events.getByRole("link", { name: "Mở sự kiện Xác thực" })).toBeVisible();
  await expect(events.getByRole("alert")).toHaveCount(0);
});

test("người bị giới hạn nhóm không còn sự kiện mẫu nào vẫn xem được sự kiện của mình qua Xem tất cả", async ({ page }) => {
  await authenticate(page);
  // Hồ sơ chỉ giữ 50 sự kiện mẫu, tính trên mọi nhóm: có thể không mẫu nào thuộc nhóm của người xem.
  const item = alert(1, { event_count: 120 });
  await page.route(`**/api/v1/alerts/${item.alert_id}`, (route) => route.fulfill({ json: detail(item, { events: [] }) }));
  await page.route(new RegExp(`/api/v1/alerts/${item.alert_id}/matches(\\?|$)`), (route) =>
    route.fulfill({ json: { items: [sourceEvent(60, "readable")], next_cursor: null } }));

  await page.goto(`/alerts/${item.alert_id}`);
  const events = page.getByRole("region", { name: "Sự kiện mẫu" });
  await expect(events).toContainText("Không có sự kiện mẫu nào trong phạm vi của bạn");
  await expect(events.getByRole("table")).toHaveCount(0);
  await events.getByRole("button", { name: "Xem tất cả" }).click();
  await expect(page.getByRole("region", { name: "Tất cả sự kiện" }).getByRole("row")).toHaveCount(2);
});

test("cảnh báo không do luật sinh ra và không có sự kiện thì không bày mục sự kiện", async ({ page }) => {
  await authenticate(page);
  // Khoá tài khoản: sổ khớp không có dòng nào, mời xem tất cả chỉ dẫn tới một danh sách rỗng.
  const item = alert(1, { source: "system", event_count: 3, entity_fields: ["user.uid"] });
  await page.route(`**/api/v1/alerts/${item.alert_id}`, (route) => route.fulfill({ json: detail(item, { events: [] }) }));

  await page.goto(`/alerts/${item.alert_id}`);
  await expect(page.getByRole("heading", { name: item.title })).toBeVisible();
  await expect(page.getByRole("region", { name: "Sự kiện mẫu" })).toHaveCount(0);
});

test("trình duyệt lệch đồng hồ ít phút không kết luận sự kiện đã quá hạn lưu", async ({ page }) => {
  await authenticate(page);
  // Hạn lưu vừa qua hai phút theo giờ trình duyệt: có thể chỉ là đồng hồ máy người xem chạy nhanh.
  const expires = new Date(Date.now() - 2 * 60_000).toISOString();
  const item = alert(1, { event_count: 1 });
  await page.route(`**/api/v1/alerts/${item.alert_id}`, (route) => route.fulfill({ json: detail(item, { events: [sampleEvent(1, expires)] }) }));
  await page.route(`**/api/v1/alerts/${item.alert_id}/events`, (route) =>
    route.fulfill({ status: 503, json: { code: "TEMPORARILY_UNAVAILABLE" } }));

  await page.goto(`/alerts/${item.alert_id}`);
  const events = page.getByRole("region", { name: "Sự kiện mẫu" });
  await expect(events.getByRole("alert")).toBeVisible();
  await expect(events.getByRole("row").nth(1)).toContainText("Chưa đọc được");
});

test("sự kiện mẫu loại tiến trình mở thẳng được cây tiến trình", async ({ page }) => {
  await authenticate(page);
  const item = alert(1, { event_count: 1 });
  await page.route(`**/api/v1/alerts/${item.alert_id}`, (route) =>
    route.fulfill({ json: detail(item, { events: [sampleEvent(1)] }) }));
  const process = sourceEvent(1, "readable");
  await page.route(`**/api/v1/alerts/${item.alert_id}/events`, (route) =>
    route.fulfill({ json: { items: [{ ...process, event: { ...process.event!, class_uid: 1007 } }] } }));
  await page.goto(`/alerts/${item.alert_id}`);
  await expect(page.getByRole("region", { name: "Sự kiện mẫu" }).getByRole("link", { name: "Cây tiến trình" }))
    .toHaveAttribute("href", `/events/${sampleEvent(1).event_id}/tree?time=2026-12-23T02%3A00%3A00.000Z`);
});

// Mở chi tiết của một cảnh báo có agents bản cài với vai trò SOC Analyst. Trả thân các yêu cầu quét đã nhận.
async function openForScan(page: Page, agents: number, edit: Partial<AlertDetail> = {}) {
  await authenticate(page, "soc_analyst");
  const item = alert(1);
  const found = Array.from({ length: agents }, (_, index) => ({
    agent_id: `0b9e6c1e-52a0-4c58-8a53-${String(index + 1).padStart(12, "0")}`, group_id: groupID, hostname: `KT-${index + 1}`,
    last_seen_at: now, connection_ip: "",
  }));
  await page.route(`**/api/v1/alerts/${item.alert_id}`, (route) => route.fulfill({ json: detail(item, { agents: found, agent_count: agents, ...edit }) }));
  const sent: Record<string, unknown>[] = [];
  await page.route("**/api/v1/commands", (route) => {
    const body = route.request().postDataJSON();
    sent.push(body);
    return route.fulfill({ json: { batch_id: body.batch_id, targets: body.agent_ids.map((agent_id: string, index: number) => ({
      agent_id, hostname: null, result: "created", command_id: `c1a7e0d2-3b54-4f1e-9c86-${String(index).padStart(12, "0")}`, machine_id: null, ended_reason: null,
    })) } });
  });
  await page.goto(`/alerts/${item.alert_id}`);
  return { sent, item, found, button: page.getByRole("button", { name: "Quét ngay" }), dialog: page.getByRole("dialog", { name: "Quét Máy" }) };
}

test("quét từ cảnh báo có một Máy: chọn sẵn, ghi lại cảnh báo và mở thẳng lệnh vừa tạo", async ({ page }) => {
  const { sent, item, found, button, dialog } = await openForScan(page, 1, { agents_outside_scope: false });
  await button.focus();
  await page.keyboard.press("Enter");
  await expect(dialog.getByRole("checkbox", { name: /KT-1/ })).toBeChecked();
  await expect(dialog.getByText("ngoài phạm vi")).toHaveCount(0);
  await page.keyboard.press("Escape");
  await expect(button).toBeFocused();
  await button.click();
  await dialog.getByRole("button", { name: "Quét", exact: true }).click();
  await expect(page).toHaveURL("/commands/c1a7e0d2-3b54-4f1e-9c86-000000000000");
  expect(sent).toHaveLength(1);
  expect(sent[0]).toMatchObject({ agent_ids: [found[0].agent_id], alert_id: item.alert_id });
});

test("quét từ cảnh báo có nhiều Máy: đúng 100 thì chọn sẵn tất cả và sang trang Lệnh của đợt", async ({ page }) => {
  const { sent, item, button, dialog } = await openForScan(page, 100);
  await button.click();
  await expect(dialog.getByText("Đã chọn 100/100")).toBeVisible();
  // Chỉ nói là còn, không nêu tên hay số Máy ngoài phạm vi.
  await expect(dialog.getByText("Còn Máy ngoài phạm vi của bạn.")).toBeVisible();
  await dialog.getByRole("checkbox", { name: /KT-100/ }).uncheck();
  await dialog.getByRole("button", { name: "Quét", exact: true }).click();
  await expect(page).toHaveURL(/\/commands\?batch_id=/);
  expect(sent[0].agent_ids).toHaveLength(99);
  expect(sent[0].alert_id).toBe(item.alert_id);
});

test("cảnh báo có hơn 100 Máy thì không chọn sẵn Máy nào; bản cài đã bị thay dẫn sang trang Máy", async ({ page }) => {
  const { found, button, dialog } = await openForScan(page, 101);
  await button.click();
  await expect(dialog.getByText("Đã chọn 0/100")).toBeVisible();
  await expect(dialog.getByRole("button", { name: "Quét", exact: true })).toBeDisabled();
  await dialog.getByRole("checkbox", { name: /KT-7 / }).check();
  const machineID = "5d2f8b34-7c1a-4e96-b0d3-6f4a9c8e2b17";
  await page.route("**/api/v1/commands", (route) => route.fulfill({ json: { batch_id: route.request().postDataJSON().batch_id, targets: [
    { agent_id: found[6].agent_id, hostname: "KT-7", result: "agent_ended", command_id: null, machine_id: machineID, ended_reason: "replaced" }] } }));
  await dialog.getByRole("button", { name: "Quét", exact: true }).click();
  await expect(dialog.getByRole("list", { name: "Máy không có lệnh mới" }).getByRole("listitem")).toContainText("KT-7: Bản cài này đã bị thay");
  await dialog.getByRole("link", { name: /quét bản cài hiện hành/ }).click();
  await expect(page).toHaveURL(`/machines?machine_id=${machineID}`);
});

test("không có nút quét với Read-only, và khi cảnh báo không gắn với Máy nào", async ({ page }) => {
  const { button } = await openForScan(page, 0);
  await expect(page.getByRole("heading", { name: "Máy", exact: true })).toBeVisible();
  await expect(button).toHaveCount(0);
  const item = alert(1);
  await authenticate(page);
  await page.route(`**/api/v1/alerts/${item.alert_id}`, (route) => route.fulfill({ json: detail(item) }));
  await page.reload();
  await expect(page.getByRole("group", { name: "Bảng các bản cài" })).toBeVisible();
  await expect(button).toHaveCount(0);
});
