import { expect, test, type Locator, type Page } from "@playwright/test";
import type { GroupPolicy } from "../src/groups/contracts";
import type { Machine, MachineDetail } from "../src/machines/contracts";
import { deletedGroup, emptyLists, groupNode, rootGroup, serveQuarantine, serveTree } from "./groups";

const created = "2026-12-19T01:00:00Z";
const accounting = { group_id: "e0b8d3dd-70af-43d1-a947-2e649ff431fa", name: "Kế toán", created_at: created };
const engineering = { ...accounting, group_id: "a6e63087-2cf8-4254-9861-e2d80541f8dc", name: "Kỹ thuật" };
const groups = [accounting, engineering];
const warehouse = groupNode("5b0c2f6e-9d1a-4c37-8a54-3e7f1b2d6c90", "Kế toán kho", accounting.group_id);
const tree = [rootGroup, groupNode(accounting.group_id, accounting.name), warehouse, groupNode(engineering.group_id, engineering.name)];
const first: Machine = {
  machine_id: "a7fc72bc-b9eb-42f1-85f5-b8d532b2549a",
  identity_status: "legacy_missing_guid",
  hostname: "KT-05",
  group_id: accounting.group_id,
  agent_id: "7dcff4ce-88bf-463e-8482-e9bf56ed7af1",
  agent_version: "1.2.0",
  connection: "awaiting_first_session",
  lifecycle: "active",
  last_seen_at: null,
  policy_state: "applied",
  policy_slow: false,
};
const second: Machine = {
  ...first,
  machine_id: "eb60f17c-dba4-458e-ac64-0c1161e679fb",
  identity_status: "legacy_duplicate_guid",
  agent_id: "552c71c8-f1ae-497d-9b1a-2d686d140fe5",
  agent_version: "1.2.1",
};
const oldAgent = "e0229c98-4226-4c5a-91d8-2c36a2ba640b";
const oldInstall = "860dbc76-d3cc-4c2b-88f6-f3ad70cd570d";
const filler = Array.from({ length: 25 }, (_, index): Machine => ({
  ...first,
  machine_id: `be45c176-237f-4582-9c9e-${String(index).padStart(12, "0")}`,
  agent_id: `7e7af97c-9f61-4b38-8d68-${String(index).padStart(12, "0")}`,
  identity_status: "verified",
  hostname: `KT-${String(index).padStart(2, "0")}-lab`,
}));

// Dựng JSON đúng 06.11 cho bản cài chưa mở phiên, với serial riêng để bắt nhầm Máy.
function detail(machine: Machine, serial_hex: string): MachineDetail {
  const certificate = { serial_hex, not_before: created, not_after: "2027-12-19T01:00:00Z", revoked_at: null };
  const installation = {
    agent_id: machine.agent_id,
    install_id: "0351b21f-d691-4c13-b219-40690541a8a3",
    group_id: machine.group_id,
    enrolled_at: created,
    agent_version: machine.agent_version,
    lifecycle: machine.lifecycle,
    replaced_by: null,
    certificate,
    last_seen_at: null,
    last_event_received_at: null,
    receive_gaps: [],
  };
  return {
    ...machine,
    os_version: "Windows 11 Pro",
    connection_ip: "10.20.30.40",
    session_opened_at: null,
    certificate,
    uninstall_secret_status: "pending_confirmation",
    supports_scan: true,
    last_scan: null,
    policy: [{ section: "scan_schedule", state: machine.policy_state, slow: machine.policy_slow, failure: null, detail: null, reported_at: created }],
    installations: [installation, {
      ...installation,
      agent_id: oldAgent,
      install_id: oldInstall,
      group_id: engineering.group_id,
      agent_version: "1.1.4",
      lifecycle: "replaced",
      replaced_by: machine.agent_id,
      certificate: { ...certificate, serial_hex: "aabb", revoked_at: created },
    }],
  };
}

// Lịch đang có hiệu lực ở một nhóm như GET /agent-groups/{group_id}/policy trả.
const groupPolicy = (effective: Partial<GroupPolicy["effective"]> = {}): GroupPolicy => ({
  version: 0, scan_schedule: { value: null, locked: false }, effective: { value: null, source: null, locked_by: null, ...effective }, ...emptyLists,
  saved_at: null, saved_by_name: null,
});
const weekdays = { mode: "quick" as const, days: [1, 2, 3, 4, 5], time: "12:30" };

// Cookie và phiên do bài xác thực kiểm. Ở đây chỉ dựng phiên với vai trò cần đọc Máy.
// Trả cây nhóm đang phục vụ, để bài kiểm đổi nó.
async function authenticate(page: Page, role: "administrator" | "soc_analyst" | "read_only") {
  await page.route("**/api/v1/auth/session", (route) => route.fulfill({ json: {
    user_id: "aaf55c44-85fa-4e20-9ab0-69b04c48350a",
    role,
    password_change_required: false,
    csrf_token: "a".repeat(43),
    idle_expires_at: "2027-01-01T00:00:00Z",
    absolute_expires_at: "2027-01-01T12:00:00Z",
  } }));
  await page.route("**/api/v1/auth/session/activity", (route) => route.fulfill({ status: 204 }));
  await page.route("**/api/v1/machines/*/installations/*/last-ingest", (route) => route.fulfill({ json: { last_ingest_at: null } }));
  // Lịch sử lệnh của ngăn Máy; commands.spec.ts kiểm phần này.
  await page.route("**/api/v1/commands?*", (route) => route.fulfill({ json: { items: [], next_cursor: null } }));
  await page.route("**/api/v1/agent-groups/*/policy", (route) => route.fulfill({ json: groupPolicy() }));
  await serveQuarantine(page);
  return serveTree(page, tree, [deletedGroup]);
}

test("bản cài cũ vẫn hiện hồ sơ và khoảng thiếu khi kho gặp lỗi", async ({ page }) => {
  await authenticate(page, "read_only");
  const machine = detail(first, "aabbcc");
  await page.route("**/api/v1/machines", (route) => route.fulfill({ json: { items: [first], groups, next_cursor: null } }));
  await page.route(`**/api/v1/machines/${first.machine_id}`, (route) => route.fulfill({ json: {
    ...machine,
    installations: machine.installations.map((install) => ({
      ...install, last_seen_at: created, last_event_received_at: created,
      receive_gaps: install.agent_id === oldAgent ? [
        { kind: 2, stream: 1, recorded_at: created, agent_reason: null, record_count: null },
        { kind: 3, stream: 2, recorded_at: created, agent_reason: null, record_count: "5" },
      ] : [],
    })),
  } }));
  await page.route(`**/api/v1/machines/${first.machine_id}/installations/*/last-ingest`, (route) => {
    if (route.request().url().includes(oldAgent)) {
      return route.fulfill({ status: 503, json: { code: "TEMPORARILY_UNAVAILABLE" } });
    }
    return route.fulfill({ json: { last_ingest_at: null } });
  });

  await page.goto("/machines");
  await page.getByRole("button", { name: /KT-05 · ID Máy/ }).click();
  const panel = page.getByRole("dialog");
  const history = panel.locator("details").filter({ hasText: oldAgent });
  await history.locator("summary").click();
  await expect(history.getByText("Lần nhận sự kiện cuối", { exact: true })).toBeVisible();
  await expect(history.getByText("Tạo lại hàng đợi, số mất chưa biết", { exact: true })).toBeVisible();
  await expect(history.getByText("Cần đối soát vì dữ liệu có thể còn trong kho", { exact: true })).toBeVisible();
  await expect(history.getByText(/Số bản ghi cần đối soát 5/)).toBeVisible();
  await expect(history.getByRole("alert")).toContainText("Chưa thể đọc lần ghi kho cuối");
  await expect(panel.getByText("Chờ phiên đầu tiên", { exact: true })).toBeVisible();
  await expect(history.getByRole("link", { name: "Xem sự kiện" })).toHaveAttribute("href",
    `/events?machine_id=${first.machine_id}&agent_id=${oldAgent}`);
});

// Review trục Spec phần 3 (b)1: "Lần ghi kho cuối" là một lượt đọc kho đầy đủ, chiếm ngân sách
// truy vấn và ghi kiểm toán của Event Search. Nó chỉ tải khi mở chi tiết và khi người dùng bấm
// "Làm mới", không theo nhịp 30 giây của danh sách và chi tiết Máy.
test("lần ghi kho cuối không tải lại theo nhịp, chỉ khi bấm Làm mới", async ({ page }) => {
  await page.clock.install({ time: new Date(created) });
  await authenticate(page, "read_only");
  let details = 0;
  let ingests = 0;
  await page.route(/\/api\/v1\/machines(?:\?|$)/, (route) => route.fulfill({ json: { items: [first, second], groups, next_cursor: null } }));
  await page.route(`**/api/v1/machines/${first.machine_id}`, (route) => {
    details++;
    return route.fulfill({ json: detail(first, `aa0${details}`) });
  });
  await page.route(`**/api/v1/machines/${first.machine_id}/installations/*/last-ingest`, (route) => {
    ingests++;
    return route.fulfill({ json: { last_ingest_at: null } });
  });

  await page.goto("/machines");
  await page.getByRole("button", { name: `KT-05 · ID Máy ${first.machine_id}` }).click();
  const panel = page.getByRole("dialog", { name: "KT-05" });
  await expect(panel.getByText("Lần ghi kho cuối", { exact: true })).toBeVisible();
  await expect.poll(() => ingests).toBe(1);
  // Đợi lượt đọc hiện ra rồi mới tua tiếp: nhịp sau tới khi lượt trước còn dở thì trang bỏ qua nhịp đó.
  await page.clock.fastForward(30_000);
  await expect(panel.getByText("aa02").first()).toBeVisible();
  await page.clock.fastForward(30_000);
  await expect(panel.getByText("aa03").first()).toBeVisible();
  expect(ingests).toBe(1);
  await page.getByRole("button", { name: "Làm mới", exact: true }).click();
  await expect.poll(() => ingests).toBe(2);
});

// Spec câu chuyện 16: Agent gửi tên toàn khoảng trắng qua Status, Agent Management lưu chuỗi rỗng.
// Danh sách, tiêu đề ngăn chi tiết và mục Tổng quan đều phải hiện "Chưa biết" thay vì để trống.
test("tên Máy rỗng hiện Chưa biết ở danh sách và chi tiết", async ({ page }) => {
  await authenticate(page, "read_only");
  const unnamed: Machine = { ...first, hostname: "" };
  await page.route("**/api/v1/machines", (route) => route.fulfill({ json: { items: [unnamed], groups, next_cursor: null } }));
  await page.route(`**/api/v1/machines/${first.machine_id}`, (route) => route.fulfill({ json: detail(unnamed, "aabbcc") }));

  await page.goto("/machines");
  await page.getByRole("button", { name: `Chưa biết · ID Máy ${first.machine_id}` }).click();
  const panel = page.getByRole("dialog", { name: "Chưa biết" });
  await expect(panel.getByRole("heading", { name: "Chưa biết" })).toBeVisible();
  await expect(panel.getByText("Tên Máy", { exact: true }).locator("..").getByText("Chưa biết")).toBeVisible();
});

// Cho yêu cầu cũ vẫn nhận được phản hồi HTTP đến muộn dù Query đã huỷ signal.
async function letLateResponseArrive(page: Page, path: string) {
  await page.addInitScript((latePath) => {
    const fetchOriginal = window.fetch.bind(window);
    window.fetch = (input, options) => input === latePath
      ? fetchOriginal(input, { ...options, signal: undefined })
      : fetchOriginal(input, options);
  }, path);
}

// Giữ phản hồi fixture đến khi bài kiểm đã thấy kết quả của yêu cầu mới hơn.
function responseGate() {
  let release!: () => void;
  const wait = new Promise<void>((resolve) => { release = resolve; });
  return { wait, release };
}

test("lọc, cuộn và chọn hai Máy cùng hostname; phản hồi chi tiết cũ không đổi Máy đang xem", async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 800 });
  await authenticate(page, "soc_analyst");
  const firstURL = `/api/v1/machines/${first.machine_id}`;
  await letLateResponseArrive(page, firstURL);
  const late = responseGate();
  await page.route(`**${firstURL}`, async (route) => {
    await late.wait;
    await route.fulfill({ json: { ...detail(first, "1a2b"), uninstall_secret_status: "needs_attention" } });
  });
  await page.route(`**/api/v1/machines/${second.machine_id}`, (route) => route.fulfill({
    json: { ...detail(second, "2a3b"), uninstall_secret_status: "stored" },
  }));
  await page.route(/\/api\/v1\/machines(?:\?|$)/, (route) => {
    const { searchParams } = new URL(route.request().url());
    expect(route.request().method()).toBe("GET");
    expect(route.request().headers()["x-csrf-token"]).toBeUndefined();
    expect(searchParams.get("group_id")).toBe(searchParams.size ? accounting.group_id : null);
    return route.fulfill({ json: { items: searchParams.size ? [...filler, first, second] : [first, second], groups, next_cursor: null } });
  });

  await page.goto("/machines");
  const firstRow = page.getByRole("button", { name: `KT-05 · ID Máy ${first.machine_id}` });
  const secondRow = page.getByRole("button", { name: `KT-05 · ID Máy ${second.machine_id}` });
  const firstTr = page.getByRole("row").filter({ has: firstRow });
  const secondTr = page.getByRole("row").filter({ has: secondRow });
  const tableRegion = page.getByRole("region", { name: "Danh sách Máy" });
  const panel = page.getByRole("dialog", { name: "KT-05" });
  await expect(panel).toHaveCount(0);
  await expect(firstTr).toContainText("Thiếu thông tin định danh Máy");
  await page.getByLabel("Nhóm", { exact: true }).selectOption(accounting.group_id);
  await page.getByRole("searchbox", { name: "Tìm Máy" }).fill("KT");
  await expect(page.getByText("Hiển thị 27 Máy")).toBeVisible();
  await secondRow.scrollIntoViewIfNeeded();
  const scroll = await tableRegion.evaluate((element) => element.scrollTop);
  const fullWidth = await tableRegion.evaluate((element) => element.clientWidth);
  expect(scroll).toBeGreaterThan(0);

  const firstRequest = page.waitForRequest((request) => request.url().endsWith(firstURL));
  await firstRow.focus();
  await firstRow.press("Enter");
  await firstRequest;
  await expect(panel.getByRole("status")).toHaveText("Đang tải chi tiết Máy…");
  await expect(firstRow).toHaveAttribute("aria-expanded", "true");
  expect(await tableRegion.evaluate((element) => element.clientWidth)).toBeLessThan(fullWidth);
  await secondRow.click();
  await expect(secondTr).toHaveAttribute("data-selected", "true");
  await expect(firstRow).toHaveAttribute("aria-expanded", "false");
  await expect(secondTr).toContainText("Chờ phiên đầu tiên");
  await expect(secondTr.getByRole("cell", { name: "Chưa có", exact: true })).toBeVisible();
  await expect(panel.getByText("Chờ phiên đầu tiên", { exact: true })).toBeVisible();
  await expect(panel.getByText("Cần xác minh định danh Máy")).toBeVisible();
  await expect(panel.getByText("Windows 11 Pro")).toBeVisible();
  await expect(panel.getByText("2a3b", { exact: true }).first()).toBeVisible();
  await expect(panel.getByText("Lần thấy cuối", { exact: true }).locator("+ dd")).toHaveText("Chưa có");
  await expect(panel.getByText("Đã xác nhận lưu")).toBeVisible();

  const firstResponse = page.waitForResponse((response) => response.url().endsWith(firstURL));
  late.release();
  await (await firstResponse).finished();
  await expect(panel.getByText(first.agent_id, { exact: true })).toHaveCount(0);
  await expect(panel.getByText("Cần xử lý", { exact: true })).toHaveCount(0);
  await expect(panel.getByText("Đã xác nhận lưu")).toBeVisible();
  await expect(panel.getByText(second.agent_id, { exact: true }).first()).toBeVisible();
  await panel.locator("summary").filter({ hasText: oldAgent }).click();
  await expect(panel.getByText(oldInstall, { exact: true })).toBeVisible();
  await expect(panel.getByText("aabb", { exact: true })).toBeVisible();

  await page.keyboard.press("Escape");
  await expect(panel).toHaveCount(0);
  await expect(secondRow).toBeFocused();
  await expect(page.getByLabel("Nhóm", { exact: true })).toHaveValue(accounting.group_id);
  await expect(page.getByRole("searchbox", { name: "Tìm Máy" })).toHaveValue("KT");
  expect(await tableRegion.evaluate((element) => element.scrollTop)).toBe(scroll);
});

test("bộ lọc và cursor đi qua REST, kết quả muộn không ghi đè, các trạng thái tải và lỗi có thể thử lại", async ({ page }) => {
  await authenticate(page, "administrator");
  const oldSearch = "/api/v1/machines?q=KT";
  await letLateResponseArrive(page, oldSearch);
  const late = responseGate();
  const requestLog: URLSearchParams[] = [];
  let unavailable = true;
  await page.route(/\/api\/v1\/machines(?:\?|$)/, async (route) => {
    const url = new URL(route.request().url());
    const params = url.searchParams;
    requestLog.push(params);
    if (unavailable) {
      return route.fulfill({ status: 503, json: { code: "SERVICE_UNAVAILABLE", message: "Fixture", request_id: "fixture" } });
    }
    if (url.pathname + url.search === oldSearch) await late.wait;
    const result = params.get("q") === "KT-05" ? [first] : params.get("q") === "KT" ? [second] : [];
    const firstPage = params.get("lifecycle") === "active" && !params.has("cursor");
    return route.fulfill({ json: { items: params.has("cursor") ? [second] : result, next_cursor: firstPage ? "mờ+/=" : null, groups } });
  });
  await page.route(`**/api/v1/machines/${first.machine_id}`, (route) => route.fulfill({
    status: 403, json: { code: "FORBIDDEN", message: "Fixture", request_id: "fixture" },
  }));

  await page.goto("/machines");
  await expect(page.getByRole("alert")).toContainText("Chưa thể kết nối");
  unavailable = false;
  await page.getByRole("button", { name: "Thử lại danh sách" }).click();
  await expect(page.getByText("Chưa có dữ liệu Máy")).toBeVisible();

  const search = page.getByRole("searchbox", { name: "Tìm Máy" });
  const oldRequest = page.waitForRequest((request) => request.url().endsWith(oldSearch));
  await search.fill("KT");
  await oldRequest;
  await expect(page.getByRole("status")).toHaveText("Đang tải danh sách Máy…");
  await search.fill(" KT-05 ");
  const firstRow = page.getByRole("button", { name: `KT-05 · ID Máy ${first.machine_id}` });
  const secondRow = page.getByRole("button", { name: `KT-05 · ID Máy ${second.machine_id}` });
  await expect(firstRow).toBeVisible();
  const lateResponse = page.waitForResponse((response) => response.url().endsWith(oldSearch));
  late.release();
  await (await lateResponse).finished();
  await expect(secondRow).toHaveCount(0);
  await expect(firstRow).toBeVisible();

  await page.getByLabel("Nhóm", { exact: true }).selectOption(accounting.group_id);
  await page.getByLabel("Kết nối", { exact: true }).selectOption("awaiting_first_session");
  await page.getByLabel("Vòng đời Agent", { exact: true }).selectOption("active");
  await page.getByRole("button", { name: "Tải thêm" }).click();
  await expect(secondRow).toBeVisible();
  expect(Object.fromEntries(requestLog.at(-1)!)).toEqual({
    q: "KT-05", group_id: accounting.group_id, connection: "awaiting_first_session", lifecycle: "active", cursor: "mờ+/=",
  });
  await firstRow.click();
  const panel = page.getByRole("dialog", { name: "KT-05" });
  await expect(panel.getByRole("alert")).toContainText("không có quyền");
  await expect(panel.getByText(first.agent_id, { exact: true })).toHaveCount(0);
  await expect(page).toHaveURL(`/machines?group_id=${accounting.group_id}`); // Mở ngăn không đổi địa chỉ.
  await panel.getByRole("button", { name: "Đóng chi tiết Máy" }).click();
  await expect(firstRow).toBeFocused();

  await search.fill("không có");
  await expect(page.getByRole("status")).toHaveText("Không tìm thấy Máy phù hợp.");
  expect(requestLog.at(-1)?.has("cursor")).toBe(false);
  await page.getByRole("button", { name: "Xoá bộ lọc" }).click();
  await expect(search).toHaveValue("");
  await expect(page).toHaveURL("/machines");
});

test("ngăn phủ trên màn hình hẹp giữ và trả tiêu điểm khi đóng bằng Escape hoặc nút", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.emulateMedia({ colorScheme: "dark" });
  await authenticate(page, "read_only");
  let currentAgent = true;
  await page.route("**/api/v1/machines", (route) => route.fulfill({ json: { items: [first], next_cursor: null, groups } }));
  await page.route(`**/api/v1/machines/${first.machine_id}`, (route) => {
    const result = detail(first, "1a2b");
    // Agent có thể thôi hiện hành sau khi đã tải trang danh sách.
    return route.fulfill({ json: currentAgent ? result : {
      ...result,
      agent_id: null,
      connection: null,
      lifecycle: null,
      certificate: null,
      uninstall_secret_status: null,
      installations: result.installations.slice(1),
    } });
  });

  await page.goto("/machines");
  const row = page.getByRole("button", { name: `KT-05 · ID Máy ${first.machine_id}` });
  const panel = page.getByRole("dialog", { name: "KT-05" });
  const close = panel.getByRole("button", { name: "Đóng chi tiết Máy" });
  await row.focus();
  await row.press("Enter");
  await expect(close).toBeFocused();
  expect(await panel.evaluate((element) => element.matches(":modal"))).toBe(true);
  await expect(panel.getByText("Thiếu thông tin định danh Máy")).toBeVisible();
  await page.keyboard.press("Tab");
  expect(await panel.evaluate((element) => element.contains(document.activeElement))).toBe(true);
  await page.keyboard.press("Escape");
  await expect(panel).toHaveCount(0);
  await expect(row).toBeFocused();

  currentAgent = false;
  await row.press("Space");
  await expect(panel.getByText("Chưa có Agent hiện hành")).toBeVisible();
  await expect(panel.locator("summary").filter({ hasText: oldAgent })).toBeVisible();
  await Promise.all([
    page.waitForResponse("**/api/v1/auth/session/activity"),
    page.waitForResponse("**/api/v1/machines"),
    page.waitForResponse(`**/api/v1/machines/${first.machine_id}`),
    panel.getByRole("button", { name: "Làm mới" }).click(),
  ]);
  await close.click();
  await expect(panel).toHaveCount(0);
  await expect(row).toBeFocused();
  await page.reload();
  await expect(row).toBeVisible();
  await expect(panel).toHaveCount(0);
});

test("tải lại theo nhịp và khi tab hiện, giữ Máy đang xem và giờ thành công khi lỗi", async ({ page }) => {
  await page.clock.install({ time: new Date(created) });
  await page.setViewportSize({ width: 1440, height: 800 });
  await authenticate(page, "soc_analyst");
  await serveTree(page, tree.slice(1)); // Người xem chỉ được cấp các nhóm dưới nhóm gốc.
  const calls: string[] = [];
  const problem = { code: "SERVICE_UNAVAILABLE", message: "Fixture", request_id: "fixture" };
  let current = first;
  let ordered = false;
  let outage = false;
  let detailDenied = false;
  await page.route("**/api/v1/auth/session/activity", (route) => {
    expect(route.request().method()).toBe("POST");
    expect(route.request().headers()["x-csrf-token"]).toBe("a".repeat(43));
    calls.push("activity");
    return route.fulfill({ status: 204 });
  });
  await page.route(/\/api\/v1\/machines(?:\?|$)/, (route) => {
    expect(route.request().method()).toBe("GET");
    expect(route.request().headers()["x-csrf-token"]).toBeUndefined();
    const params = new URL(route.request().url()).search;
    calls.push(`list${params}`);
    return outage
      ? route.fulfill({ status: 503, json: problem })
      : route.fulfill({ json: { items: [...filler, ...(ordered ? [second, current] : [current, second])], groups, next_cursor: null } });
  });
  await page.route(`**/api/v1/machines/${first.machine_id}`, (route) => {
    expect(route.request().method()).toBe("GET");
    expect(route.request().headers()["x-csrf-token"]).toBeUndefined();
    calls.push("detail");
    return outage || detailDenied
      ? route.fulfill({ status: outage ? 503 : 403, json: outage ? problem : { ...problem, code: "FORBIDDEN" } })
      : route.fulfill({ json: { ...detail(current, "1a2b"), session_opened_at: current.last_seen_at && created } });
  });

  await page.goto("/machines");
  const search = page.getByRole("searchbox", { name: "Tìm Máy" });
  const group = page.getByLabel("Nhóm", { exact: true });
  const row = page.getByRole("button", { name: `KT-05 · ID Máy ${first.machine_id}` });
  const panel = page.getByRole("dialog", { name: "KT-05" });
  const region = page.getByRole("region", { name: "Danh sách Máy" });
  const timestamp = page.locator("time");
  await expect(row).toBeVisible();
  expect([...new Set(calls)]).toEqual(["list"]);
  await search.focus();
  await page.keyboard.type("KT");
  await expect.poll(() => calls.filter((call) => call === "activity").length).toBe(1);
  await page.clock.fastForward(1_000);
  await group.press("ArrowDown");
  await expect(group).toHaveValue(accounting.group_id);
  await expect.poll(() => calls.filter((call) => call === "activity").length).toBe(2);
  await expect(row).toBeVisible();
  await row.click();
  await expect(panel.getByText("Chờ phiên đầu tiên")).toBeVisible();
  await row.focus();
  const scroll = await region.evaluate((element) => element.scrollTop);
  expect(scroll).toBeGreaterThan(0);
  const previousTime = await timestamp.getAttribute("datetime");
  const listCall = `list?q=KT&group_id=${accounting.group_id}`;
  calls.length = 0;
  ordered = true;
  current = { ...first, connection: "online", last_seen_at: created };

  await page.clock.fastForward(28_000);
  expect(calls).toEqual([]);
  await page.clock.fastForward(2_000);
  await expect(panel.getByText("Online", { exact: true })).toBeVisible();
  await expect(row).toHaveAttribute("aria-expanded", "true");
  await expect(row).toBeFocused();
  await expect(region.getByRole("row").last()).toContainText("Online");
  await expect(timestamp).not.toHaveAttribute("datetime", previousTime!);
  expect(calls.slice().sort()).toEqual(["detail", listCall]);
  expect(await region.evaluate((element) => element.scrollTop)).toBe(scroll);

  // Ngắt Agent khi ngăn KT-05 vẫn mở. Sau lần làm mới, cả hai nơi phải
  // hiển thị Offline, vòng đời vẫn hoạt động và cùng lần thấy cuối.
  current = { ...current, connection: "offline", last_seen_at: "2026-12-19T01:02:00Z" };
  await page.getByRole("button", { name: "Làm mới", exact: true }).click();
  const selected = region.getByRole("row").filter({ has: row });
  await expect(selected).toContainText("Offline");
  await expect(selected).toContainText("Đang hoạt động");
  await expect(panel.getByText("Offline", { exact: true })).toBeVisible();
  await expect(panel.getByText("Đang hoạt động", { exact: true }).first()).toBeVisible();
  await expect(panel.getByText("Lần thấy cuối", { exact: true }).locator("+ dd")).toHaveText(await selected.getByRole("cell").last().innerText());
  await expect(row).toHaveAttribute("aria-expanded", "true");

  // Agent Management nhận bản gộp còn mới của đúng phiên và trả giờ quan
  // sát trong cả hai đáp ứng. Bản phát lại cũ giữ nguyên giờ đó.
  const observedAt = "2026-12-19T01:02:50Z";
  current = { ...current, connection: "online", last_seen_at: observedAt };
  const observedText = new Intl.DateTimeFormat("vi-VN", { dateStyle: "short", timeStyle: "medium" })
    .format(new Date(observedAt));
  for (let refresh = 0; refresh < 2; refresh++) {
    calls.length = 0;
    await page.getByRole("button", { name: "Làm mới", exact: true }).click();
    await expect.poll(() => calls.slice(1).sort()).toEqual(["detail", listCall]);
    await expect(selected).toContainText("Online");
    await expect(selected.getByRole("cell").last()).toHaveText(observedText);
    await expect(panel.getByText("Online", { exact: true })).toBeVisible();
    await expect(panel.getByText("Lần thấy cuối", { exact: true }).locator("+ dd")).toHaveText(observedText);
    await expect(row).toHaveAttribute("aria-expanded", "true");
  }

  current = { ...current, connection: "offline", lifecycle: "lost" };
  await page.getByRole("button", { name: "Làm mới", exact: true }).click();
  await expect(selected).toContainText("Mất liên lạc lâu");
  await expect(panel.getByText("Mất liên lạc lâu", { exact: true }).first()).toBeVisible();
  await expect(panel.getByText("Offline", { exact: true })).toBeVisible();

  await page.evaluate(() => {
    Object.defineProperty(document, "visibilityState", { configurable: true, value: "hidden" });
    document.dispatchEvent(new Event("visibilitychange", { bubbles: true }));
  });
  calls.length = 0;
  await page.clock.fastForward(90_000);
  expect(calls).toEqual([]);
  const successfulTime = await timestamp.getAttribute("datetime");
  outage = true;
  await page.evaluate(() => {
    Reflect.deleteProperty(document, "visibilityState");
    document.dispatchEvent(new Event("visibilitychange", { bubbles: true }));
  });
  await expect(page.getByRole("alert")).toHaveCount(2);
  await expect(timestamp).toHaveAttribute("datetime", successfulTime!);
  await expect(panel.getByText("Mất liên lạc lâu", { exact: true }).first()).toBeVisible();
  expect(calls.slice().sort()).toEqual(["detail", listCall]);

  outage = false;
  detailDenied = true;
  calls.length = 0;
  const refresh = page.getByRole("button", { name: "Làm mới", exact: true });
  await refresh.click();
  await expect(panel.getByRole("alert")).toContainText("không có quyền");
  await expect(panel.getByText(first.agent_id, { exact: true })).toHaveCount(0);
  await expect(panel.getByText("1a2b", { exact: true })).toHaveCount(0);
  await expect(timestamp).not.toHaveAttribute("datetime", successfulTime!);
  expect(calls[0]).toBe("activity");
  expect(calls.slice(1).sort()).toEqual(["detail", listCall]);
  await expect(page).toHaveURL(`/machines?group_id=${accounting.group_id}`);
  await expect(row).toHaveAttribute("aria-expanded", "true");
  await expect(refresh).toBeFocused();
  await expect(search).toHaveValue("KT");
  await expect(group).toHaveValue(accounting.group_id);
  expect(await region.evaluate((element) => element.scrollTop)).toBe(scroll);
});

test("Máy rời bộ lọc Online đóng ngăn dứt điểm, 403 danh sách dọn dữ liệu và giữ phiên", async ({ page }) => {
  await page.clock.install({ time: new Date(created) });
  await authenticate(page, "read_only");
  const firstURL = `/api/v1/machines/${first.machine_id}`;
  await letLateResponseArrive(page, firstURL);
  const late = responseGate();
  const online: Machine = { ...first, connection: "online", last_seen_at: created };
  let phase: "online" | "offline" | "denied" = "online";
  await page.route(/\/api\/v1\/machines(?:\?|$)/, async (route) => {
    if (phase === "denied") return route.fulfill({
      status: 403, json: { code: "FORBIDDEN", message: "Fixture", request_id: "fixture" },
    });
    const { searchParams } = new URL(route.request().url());
    const leftFilter = phase === "offline" && searchParams.get("connection") === "online";
    return route.fulfill({
      json: { items: [...(leftFilter ? [] : [online]), { ...second, connection: "online" }], groups, next_cursor: null },
    });
  });
  await page.route(`**${firstURL}`, async (route) => {
    if (phase === "offline") await late.wait;
    await route.fulfill({ json: detail(online, "1a2b") });
  });

  await page.goto("/machines");
  const connection = page.getByLabel("Kết nối", { exact: true });
  const row = page.getByRole("button", { name: `KT-05 · ID Máy ${first.machine_id}` });
  const nextRow = page.getByRole("button", { name: `KT-05 · ID Máy ${second.machine_id}` });
  const panel = page.getByRole("dialog", { name: "KT-05" });
  await expect(row).toBeVisible();
  await connection.selectOption("online");
  await row.click();
  await expect(panel.getByText("1a2b", { exact: true }).first()).toBeVisible();
  const lateRequest = page.waitForRequest((request) => request.url().endsWith(firstURL));
  phase = "offline";
  await page.getByRole("button", { name: "Làm mới", exact: true }).click();
  await lateRequest;
  await expect(page.getByRole("status")).toHaveText("Máy đã rời kết quả hiện tại.");
  await expect(panel).toHaveCount(0);
  await expect(nextRow).toHaveAttribute("aria-expanded", "false");
  const lateResponse = page.waitForResponse((response) => response.url().endsWith(firstURL));
  late.release();
  await (await lateResponse).finished();
  phase = "online";
  await page.clock.fastForward(30_000);
  await expect(row).toHaveAttribute("aria-expanded", "false");
  await expect(panel).toHaveCount(0);
  await expect(connection).toHaveValue("online");

  phase = "denied";
  await page.clock.fastForward(30_000);
  await expect(page.getByRole("alert")).toContainText("không có quyền");
  await expect(row).toHaveCount(0);
  await expect(nextRow).toHaveCount(0);
  await expect(page).toHaveURL("/machines");
});

for (const manual of [false, true]) test(manual
  ? "bấm Làm mới ở phút 20 dời mốc hết phiên idle"
  : "30 phút GET nền không gia hạn phiên", async ({ page }) => {
  await page.clock.install({ time: new Date(created) });
  await authenticate(page, "administrator");
  const idleMs = 30 * 60_000;
  let deadline = Date.parse(created) + idleMs;
  let writes = 0;
  const expired = { code: "SESSION_INVALID", message: "Fixture", request_id: "fixture" };
  await page.route("**/api/v1/auth/session/activity", async (route) => {
    expect(route.request().method()).toBe("POST");
    expect(route.request().headers()["x-csrf-token"]).toBe("a".repeat(43));
    const now = await page.evaluate(() => Date.now());
    if (now >= deadline) return route.fulfill({ status: 401, json: expired });
    writes++;
    deadline = now + idleMs;
    return route.fulfill({ status: 204 });
  });
  await page.route("**/api/v1/machines", async (route) => {
    if (await page.evaluate(() => Date.now()) >= deadline) return route.fulfill({ status: 401, json: expired });
    return route.fulfill({ json: { items: [first], groups, next_cursor: null } });
  });

  await page.goto("/machines");
  const timestamp = page.locator("time");
  await expect(timestamp).toBeVisible();
  // Fast-forward gộp các nhịp đã bỏ qua như lúc máy ngủ. Ca trên kiểm riêng chu kỳ 30 giây.
  const initialTime = await timestamp.getAttribute("datetime");
  await page.clock.fastForward(20 * 60_000);
  await expect(timestamp).not.toHaveAttribute("datetime", initialTime!);
  expect(writes).toBe(0);
  if (manual) {
    const beforeClick = await timestamp.getAttribute("datetime");
    await page.getByRole("button", { name: "Làm mới", exact: true }).click();
    await expect(timestamp).not.toHaveAttribute("datetime", beforeClick!);
    expect(writes).toBe(1);
    const beforeOldDeadline = await timestamp.getAttribute("datetime");
    await page.clock.fastForward(10 * 60_000);
    await expect(timestamp).not.toHaveAttribute("datetime", beforeOldDeadline!);
    await expect(page).toHaveURL("/machines");
  }
  await page.clock.fastForward((manual ? 20 : 10) * 60_000);
  await expect(page).toHaveURL("/login");
  await expect(page.getByRole("status")).toHaveText("Phiên đã hết hạn. Vui lòng đăng nhập lại.");
  await expect(page.getByRole("table")).toHaveCount(0);
  expect(writes).toBe(manual ? 1 : 0);
});

test("duyệt bản cài thay thế rồi quay lại đúng Máy và bộ lọc", async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 800 });
  await authenticate(page, "administrator");
  await page.route("**/api/v1/auth/session/activity", (route) => route.fulfill({ status: 204 }));
  const replacement = { ...first, agent_id: second.agent_id, agent_version: second.agent_version };
  const item = {
    request_id: "8f09f9c2-1c46-4ec5-adb6-170787d73dff",
    machine_id: first.machine_id,
    status: "pending",
    expires_at: "2027-01-01T00:00:00Z",
    conflict_reason: "MACHINE_GUID_CONFLICT",
    previous: {
      agent_id: first.agent_id, install_id: oldInstall, hostname: first.hostname, os_version: "Windows 11 Pro",
      lifecycle: "active", agent_version: first.agent_version, group: accounting,
    },
    incoming: {
      install_id: "e56fc954-dd4b-4130-9a23-b0137c4b16d3", hostname: first.hostname, os_version: "Windows 11 Pro",
      agent_version: replacement.agent_version, group: accounting, token_id: "84f0d56c-06ae-41a3-b98d-f7b2235549c5",
    },
    issued_agent_id: null,
  };
  let approved = false;
  await page.route(/\/api\/v1\/machines(?:\?|$)/, (route) =>
    route.fulfill({ json: { items: [approved ? replacement : first], groups, next_cursor: null } }));
  await page.route(`**/api/v1/machines/${first.machine_id}`, (route) => {
    if (!approved) return route.fulfill({ json: detail(first, "1a2b") });
    const updated = detail(replacement, "2a3b");
    updated.installations[1] = { ...updated.installations[1]!, agent_id: first.agent_id };
    return route.fulfill({ json: updated });
  });
  await page.route(`**/api/v1/enrollment-requests?machine_id=${first.machine_id}`, (route) => {
    expect(route.request().method()).toBe("GET");
    return route.fulfill({ json: { items: approved ? [] : [item], next_cursor: null } });
  });
  await page.route(`**/api/v1/enrollment-requests/${item.request_id}/approve`, (route) => {
    expect(route.request().method()).toBe("POST");
    expect(route.request().postDataJSON()).toEqual({ expected_agent_id: first.agent_id });
    expect(route.request().headers()["x-csrf-token"]).toBe("a".repeat(43));
    approved = true;
    return route.fulfill({ json: { ...item, status: "approved", issued_agent_id: replacement.agent_id } });
  });

  await page.goto("/machines");
  await page.getByRole("searchbox", { name: "Tìm Máy" }).fill("KT-05");
  await page.getByRole("button", { name: `KT-05 · ID Máy ${first.machine_id}` }).click();
  await page.getByRole("button", { name: "Xem yêu cầu cài lại" }).click();
  await expect(page.getByRole("heading", { name: "Agent hiện hành" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Bản cài mới" })).toBeVisible();
  await page.getByRole("button", { name: "Duyệt thay thế" }).click();
  await page.getByRole("button", { name: "Xác nhận thay thế" }).click();

  await expect(page.getByRole("searchbox", { name: "Tìm Máy" })).toHaveValue("KT-05");
  await expect(page.getByText("Hiển thị 1 Máy")).toBeVisible();
  const panel = page.getByRole("dialog", { name: "KT-05" });
  await expect(panel.getByText(replacement.agent_id, { exact: true }).first()).toBeVisible();
  await expect(panel.locator("summary").filter({ hasText: first.agent_id })).toContainText("Đã thay thế");
  await expect(page.getByRole("button", { name: "Xác nhận thay thế" })).toHaveCount(0);
});

test("chỉ thu hồi chứng chỉ đã xác nhận trong ngăn Danh tính", async ({ page }) => {
  // Ngăn Máy cũng là dialog trên màn hình hẹp. Escape chỉ đóng xác nhận.
  await page.setViewportSize({ width: 390, height: 760 });
  await authenticate(page, "administrator");
  await page.route("**/api/v1/machines", (route) =>
    route.fulfill({ json: { items: [first, second], groups, next_cursor: null } }));
  let confirmed = false;
  await page.route(`**/api/v1/machines/${first.machine_id}`, (route) =>
    route.fulfill({ json: detail(first, "1a2b") }));
  await page.route(`**/api/v1/machines/${second.machine_id}`, (route) => {
    const data = detail(second, "9a2b");
    if (confirmed && data.certificate) data.certificate.revoked_at = created;
    return route.fulfill({ json: data });
  });
  const writes: string[] = [];
  await page.route("**/api/v1/machines/**/revoke", (route) => {
    expect(route.request().method()).toBe("POST");
    expect(route.request().headers()["x-csrf-token"]).toBe("a".repeat(43));
    expect(route.request().postDataJSON()).toEqual({ reason: "suspected_key_exposure" });
    writes.push(new URL(route.request().url()).pathname);
    confirmed = true;
    return route.fulfill({ status: 204 });
  });

  await page.goto("/machines");
  await page.getByRole("button", { name: `KT-05 · ID Máy ${first.machine_id}` }).click();
  const panel = page.getByRole("dialog", { name: "KT-05", exact: true });
  const trigger = panel.getByRole("button", { name: "Thu hồi chứng chỉ…" });
  const dialog = page.getByRole("dialog", { name: "Thu hồi chứng chỉ khẩn cấp" });
  await trigger.click();
  await expect(dialog).toContainText("1a2b");
  await page.keyboard.press("Escape");
  await expect(dialog).toBeHidden();
  await expect(panel).toBeVisible();
  await expect(trigger).toBeFocused();
  await trigger.click();
  await dialog.getByRole("button", { name: "Hủy" }).click();
  await expect(dialog).toBeHidden();
  expect(writes).toEqual([]);

  await panel.getByRole("button", { name: "Đóng chi tiết Máy" }).click();
  await page.getByRole("button", { name: `KT-05 · ID Máy ${second.machine_id}` }).click();
  await trigger.click();
  await expect(dialog).toContainText("KT-05");
  await expect(dialog).toContainText(second.agent_id);
  await expect(dialog).toContainText("9a2b");
  await dialog.getByLabel("Lý do thu hồi").selectOption("suspected_key_exposure");
  // Ngăn đổi giữa lớp phủ và cột bên khi qua 1024px: hộp xác nhận vẫn ở trên, lý do đã chọn còn nguyên.
  for (const width of [1300, 390]) {
    await page.setViewportSize({ width, height: 760 });
    await expect(panel).toHaveCSS("position", width < 1024 ? "fixed" : "static");
    await expect(dialog.getByLabel("Lý do thu hồi")).toBeFocused();
    await expect(dialog.getByLabel("Lý do thu hồi")).toHaveValue("suspected_key_exposure");
  }
  await dialog.getByRole("button", { name: "Xác nhận thu hồi" }).click();
  await expect(panel.getByRole("status")).toHaveText("Đã thu hồi chứng chỉ.");
  expect(writes).toEqual([`/api/v1/machines/${second.machine_id}/agents/${second.agent_id}/certificates/9a2b/revoke`]);
});

// Định dạng giờ như machineTime của Console để so đúng chuỗi người dùng nhìn thấy.
// value là mốc ISO lấy từ fixture JSON; trả chuỗi ngày giờ vi-VN theo múi giờ máy chạy thử.
const shownTime = (value: string) => new Intl.DateTimeFormat("vi-VN", { dateStyle: "short", timeStyle: "medium" })
  .format(new Date(value));

// Lấy một mục của ngăn chi tiết theo tiêu đề h3, để nhãn trùng ở mục khác
// (ví dụ "Nhóm" trong Tổng quan và trong từng bản cài) không làm nhầm ô.
// panel là ngăn chi tiết Máy; name là tiêu đề mục đúng như detail.tsx hiển thị.
function detailSection(panel: Locator, name: string) {
  return panel.locator("section").filter({ has: panel.page().getByRole("heading", { level: 3, name, exact: true }) });
}

// Trả ô dd đứng ngay sau nhãn dt trong các dl con trực tiếp của scope (một mục
// của ngăn). Chỉ lấy dl trực tiếp để bỏ qua dl trong hộp thu hồi của Administrator
// và trong từng bản cài, vốn lặp lại nhãn "Agent ID", "Nhóm".
function fieldValue(scope: Locator, label: string) {
  return scope.locator(":scope > dl").getByText(label, { exact: true }).locator("+ dd");
}

// Dựng hồ sơ chờ duyệt đúng JSON của API Gateway (toEnrollmentRequestJSON):
// previous là Agent hiện hành của Máy, incoming là bản cài mới khai cùng GUID.
// incomingVersion là phiên bản Agent mà bản cài mới báo khi gọi Enroll.
function pendingRequest(previous: Machine, incomingVersion: string) {
  return {
    request_id: "8f09f9c2-1c46-4ec5-adb6-170787d73dff",
    machine_id: previous.machine_id,
    status: "pending",
    created_at: created,
    expires_at: "2027-01-01T00:00:00Z", // Hạn mặc định 24 giờ do server đặt, console chỉ hiển thị.
    decided_at: null,
    conflict_reason: "MACHINE_GUID_CONFLICT",
    previous: {
      agent_id: previous.agent_id, install_id: oldInstall, hostname: previous.hostname, os_version: "Windows 11 Pro",
      lifecycle: previous.lifecycle, agent_version: previous.agent_version, group: accounting,
    },
    incoming: {
      install_id: "e56fc954-dd4b-4130-9a23-b0137c4b16d3", hostname: previous.hostname, os_version: "Windows 11 Pro",
      agent_version: incomingVersion, group: accounting, token_id: "84f0d56c-06ae-41a3-b98d-f7b2235549c5",
    },
    issued_agent_id: null,
    token_failure_reason: null,
  };
}

// Ticket 15 việc 4 và 7, ticket 20 việc 3: bảng mặc định toàn chiều rộng với sáu
// cột (LLD 9.3 mục 26 thêm cột Policy), kết nối và vòng đời là hai nhãn chữ riêng; ngăn có năm mục với nhóm, phiên
// bản, hạn chứng chỉ, và giờ mở phiên tách khỏi lần thấy cuối.
test("bảng mặc định có bảy cột và ô chọn, ngăn chi tiết có mục thu thập và giờ mở phiên tách khỏi lần thấy cuối", async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 800 });
  // SOC Analyst không có nút thu hồi, nên mục Danh tính chỉ có một bộ nhãn chứng chỉ.
  await authenticate(page, "soc_analyst");
  const seen: Machine = { ...first, identity_status: "verified", connection: "online", last_seen_at: "2026-12-19T01:05:30Z" };
  // Máy thứ hai offline nhưng vòng đời khác, để chứng minh hai nhãn không gộp làm một.
  const lost: Machine = {
    ...second, identity_status: "verified", hostname: "KT-06", group_id: engineering.group_id,
    connection: "offline", lifecycle: "lost", last_seen_at: "2026-12-18T01:00:00Z",
  };
  const sessionOpenedAt = "2026-12-19T01:00:30Z";
  await page.route("**/api/v1/machines", (route) => route.fulfill({ json: { items: [seen, lost], groups, next_cursor: null } }));
  await page.route(`**/api/v1/machines/${seen.machine_id}`, (route) => route.fulfill({
    json: { ...detail(seen, "5c6d"), session_opened_at: sessionOpenedAt, uninstall_secret_status: "stored" },
  }));

  await page.goto("/machines");
  const region = page.getByRole("region", { name: "Danh sách Máy" });
  const panel = page.getByRole("dialog", { name: "KT-05" });
  // Cột đầu là ô chọn Máy để quét, không có chữ.
  await expect(region.getByRole("columnheader")).toHaveText(["", "Tên Máy", "Nhóm", "Kết nối", "Policy", "Vòng đời Agent", "Phiên bản", "Lần thấy cuối"]);
  const seenRow = region.getByRole("row").filter({ has: page.getByRole("button", { name: `KT-05 · ID Máy ${seen.machine_id}` }) });
  const lostRow = region.getByRole("row").filter({ has: page.getByRole("button", { name: `KT-06 · ID Máy ${lost.machine_id}` }) });
  await expect(seenRow.getByRole("cell")).toHaveText(["", /^KT-05/, "Kế toán", "Online", "Đã áp dụng", "Đang hoạt động", "1.2.0", shownTime(seen.last_seen_at!)]);
  await expect(lostRow.getByRole("cell")).toHaveText(["", /^KT-06/, "Kỹ thuật", "Offline", "Đã áp dụng", "Mất liên lạc lâu", "1.2.1", shownTime(lost.last_seen_at!)]);
  // Chưa chọn Máy thì không có ngăn và bảng chiếm đủ chiều rộng của thanh điều hướng trang.
  await expect(panel).toHaveCount(0);
  const fullWidth = (await page.getByRole("navigation", { name: "Trang Máy" }).boundingBox())!.width;
  expect(Math.abs((await region.boundingBox())!.width - fullWidth)).toBeLessThanOrEqual(1);

  await seenRow.getByRole("button").click();
  await expect(panel.getByRole("heading", { level: 3 })).toHaveText(["Tổng quan", "Kết nối", "Policy", "Lần quét gần nhất", "Tệp cách ly", "Ngoại lệ tệp", "Lịch sử lệnh", "Thu thập sự kiện", "Danh tính", "Lịch sử bản cài", "Trạng thái mã gỡ"]);
  const overview = detailSection(panel, "Tổng quan");
  await expect(fieldValue(overview, "Tên Máy")).toHaveText("KT-05");
  // Tên nhóm lấy từ cây nhóm, không hiện UUID thô.
  await expect(fieldValue(overview, "Nhóm")).toHaveText("Kế toán");
  await expect(fieldValue(overview, "Hệ điều hành")).toHaveText("Windows 11 Pro");
  await expect(fieldValue(overview, "Phiên bản Agent")).toHaveText("1.2.0");

  const connection = detailSection(panel, "Kết nối");
  await expect(fieldValue(connection, "Tình trạng kết nối")).toHaveText("Online");
  await expect(fieldValue(connection, "IP kết nối")).toHaveText("10.20.30.40");
  await expect(fieldValue(connection, "Vòng đời Agent")).toHaveText("Đang hoạt động");
  // Hai mốc khác nhau trong fixture; nếu ngăn lấy nhầm một trường cho cả hai, một trong hai dòng sau sẽ sai.
  expect(shownTime(sessionOpenedAt)).not.toBe(shownTime(seen.last_seen_at!));
  await expect(fieldValue(connection, "Lần thấy cuối")).toHaveText(shownTime(seen.last_seen_at!));
  await expect(fieldValue(connection, "Mở phiên")).toHaveText(shownTime(sessionOpenedAt));

  const identity = detailSection(panel, "Danh tính");
  await expect(fieldValue(identity, "Agent ID")).toHaveText(seen.agent_id);
  await expect(fieldValue(identity, "Số sê-ri chứng chỉ")).toHaveText("5c6d");
  await expect(fieldValue(identity, "Có hiệu lực từ")).toHaveText(shownTime(created));
  await expect(fieldValue(identity, "Hạn chứng chỉ")).toHaveText(shownTime("2027-12-19T01:00:00Z"));
  await expect(fieldValue(identity, "Thu hồi")).toHaveText("Chưa thu hồi");

  const history = detailSection(panel, "Lịch sử bản cài").locator("summary");
  await expect(history).toHaveCount(2);
  await expect(history.nth(0)).toContainText(seen.agent_id);
  await expect(history.nth(0)).toContainText("Đang hoạt động");
  await expect(history.nth(1)).toContainText(oldAgent);
  await expect(history.nth(1)).toContainText("Đã thay thế");
  await expect(detailSection(panel, "Trạng thái mã gỡ").locator("p")).toHaveText("Đã xác nhận lưu");

  // Ticket 05 Phase 3: từ Máy mở thẳng danh sách cảnh báo của nó. Liên kết lọc theo ID Máy (gồm cả bản cài cũ)
  // và lấy mọi trạng thái, nên yêu cầu gửi đi không kèm bộ lọc trạng thái mặc định.
  await page.route(/\/api\/v1\/alerts(\?.*)?$/, (route) => route.fulfill({ json: { items: [], next_cursor: null } }));
  const asked = page.waitForRequest((request) => new URL(request.url()).pathname === "/api/v1/alerts");
  await overview.getByRole("link", { name: "Cảnh báo của Máy này" }).click();
  await expect(page).toHaveURL(`/alerts?machine_id=${seen.machine_id}&status=all`);
  expect(new URL((await asked).url()).search).toBe(`?machine_id=${seen.machine_id}`);
});

// Ticket 23 việc 2 và 4: Agent Phase 0 hiện "Chưa hỗ trợ mã gỡ"; Agent báo mất
// sau xác nhận hiện "Cần xử lý" mà Console không có thao tác tự cấp lại.
test("trạng thái mã gỡ hiện Chưa hỗ trợ mã gỡ và Cần xử lý theo đúng Máy đang chọn", async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 800 });
  // Administrator có nhiều thao tác nhất; nếu có nút cấp lại bí mật thì vai trò này sẽ thấy.
  await authenticate(page, "administrator");
  const legacy: Machine = { ...first, identity_status: "verified" };
  const lostSecret: Machine = { ...second, identity_status: "verified", hostname: "KT-06" };
  await page.route("**/api/v1/machines", (route) => route.fulfill({ json: { items: [legacy, lostSecret], groups, next_cursor: null } }));
  await page.route(`**/api/v1/machines/${legacy.machine_id}`, (route) => route.fulfill({
    json: { ...detail(legacy, "1a2b"), uninstall_secret_status: "unsupported" },
  }));
  await page.route(`**/api/v1/machines/${lostSecret.machine_id}`, (route) => route.fulfill({
    json: { ...detail(lostSecret, "2a3b"), uninstall_secret_status: "needs_attention" },
  }));

  await page.goto("/machines");
  const states: [Machine, string, string][] = [
    [legacy, "Chưa hỗ trợ mã gỡ", "Cần xử lý"],
    [lostSecret, "Cần xử lý", "Chưa hỗ trợ mã gỡ"],
    [legacy, "Chưa hỗ trợ mã gỡ", "Cần xử lý"],
  ];
  for (const [machine, shown, other] of states) {
    await page.getByRole("button", { name: `${machine.hostname} · ID Máy ${machine.machine_id}` }).click();
    const panel = page.getByRole("dialog", { name: machine.hostname });
    // Đợi chi tiết của đúng Agent hiện hành trước khi đọc trạng thái mã gỡ.
    await expect(fieldValue(detailSection(panel, "Danh tính"), "Agent ID")).toHaveText(machine.agent_id);
    const secret = detailSection(panel, "Trạng thái mã gỡ");
    await expect(secret.locator("p")).toHaveText(shown);
    await expect(panel.getByText(other, { exact: true })).toHaveCount(0);
    await expect(secret.getByRole("button")).toHaveCount(0);
  }
});

// Ticket 16 việc 5–7 phần Console: Administrator mở yêu cầu từ ngăn KT-05, đối
// chiếu hai bản cài, từ chối có xác nhận rồi quay về bảng đã lọc với Agent cũ giữ nguyên.
test("Administrator từ chối yêu cầu cài lại, giữ Agent hiện hành và quay về bảng đã lọc", async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 800 });
  await authenticate(page, "administrator");
  const item = pendingRequest(first, second.agent_version);
  let rejected = false;
  const listQueries: string[] = [];
  const decisions: string[] = [];
  await page.route(/\/api\/v1\/machines(?:\?|$)/, (route) => route.fulfill({ json: { items: [first], groups, next_cursor: null } }));
  await page.route(`**/api/v1/machines/${first.machine_id}`, (route) => route.fulfill({ json: detail(first, "1a2b") }));
  // Mặc định server chỉ trả hồ sơ pending, nên sau khi từ chối danh sách chờ trống.
  await page.route(/\/api\/v1\/enrollment-requests(?:\?|$)/, (route) => {
    expect(route.request().method()).toBe("GET");
    listQueries.push(new URL(route.request().url()).search);
    return route.fulfill({ json: { items: rejected ? [] : [item], next_cursor: null } });
  });
  await page.route(`**/api/v1/enrollment-requests/${item.request_id}/*`, (route) => {
    const request = route.request();
    decisions.push(new URL(request.url()).pathname);
    expect(request.method()).toBe("POST");
    expect(request.headers()["x-csrf-token"]).toBe("a".repeat(43));
    // expected_agent_id là Agent cũ Administrator vừa đối chiếu, server dùng để phát hiện lỗi thời.
    expect(request.postDataJSON()).toEqual({ expected_agent_id: first.agent_id });
    rejected = true;
    return route.fulfill({ json: { ...item, status: "rejected", decided_at: "2026-12-19T01:10:00Z" } });
  });

  await page.goto("/machines");
  const search = page.getByRole("searchbox", { name: "Tìm Máy" });
  await search.fill("KT-05");
  await page.getByRole("button", { name: `KT-05 · ID Máy ${first.machine_id}` }).click();
  await page.getByRole("button", { name: "Xem yêu cầu cài lại" }).click();
  await expect(page.getByRole("heading", { name: "Yêu cầu của Máy đang chọn" })).toBeVisible();
  expect(listQueries).toEqual([`?machine_id=${first.machine_id}`]);
  const request = page.getByRole("article").filter({ hasText: item.incoming.install_id });
  await expect(request.getByRole("heading", { name: "Agent hiện hành" })).toBeVisible();
  await expect(request.getByRole("heading", { name: "Bản cài mới" })).toBeVisible();
  await expect(request).toContainText(first.agent_id);
  await expect(request).toContainText(item.incoming.token_id);

  // Huỷ ở bước xác nhận không gửi quyết định nào.
  await request.getByRole("button", { name: "Từ chối", exact: true }).click();
  await expect(request).toContainText("Xác nhận từ chối bản cài mới. Agent hiện hành được giữ nguyên.");
  await request.getByRole("button", { name: "Huỷ", exact: true }).click();
  expect(decisions).toEqual([]);
  await request.getByRole("button", { name: "Từ chối", exact: true }).click();
  await request.getByRole("button", { name: "Xác nhận từ chối" }).click();

  await expect(page.getByRole("button", { name: "Danh sách Máy", exact: true })).toHaveAttribute("aria-pressed", "true");
  expect(decisions).toEqual([`/api/v1/enrollment-requests/${item.request_id}/reject`]);
  await expect(search).toHaveValue("KT-05");
  await expect(page.getByText("Hiển thị 1 Máy")).toBeVisible();
  const panel = page.getByRole("dialog", { name: "KT-05" });
  const identity = detailSection(panel, "Danh tính");
  await expect(fieldValue(identity, "Agent ID")).toHaveText(first.agent_id);
  await expect(fieldValue(identity, "Thu hồi")).toHaveText("Chưa thu hồi");

  // Hàng chờ chung đọc lại từ server và không còn yêu cầu đã từ chối.
  await page.getByRole("button", { name: "Chờ xác nhận", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Yêu cầu đăng ký chờ duyệt" })).toBeVisible();
  await expect(page.getByRole("status")).toHaveText("Không có yêu cầu đang chờ.");
  expect(listQueries.at(-1)).toBe("");
  await expect(page.getByRole("article")).toHaveCount(0);
});

// Ticket 16 việc 7: chỉ Administrator có enrollment.read và enrollment.decide;
// vai trò khác không thấy tab Chờ xác nhận, nút mở yêu cầu và không tải hồ sơ.
for (const role of ["soc_analyst", "read_only"] as const) test(`${role} không thấy thao tác hay dữ liệu yêu cầu cài lại`, async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 800 });
  await authenticate(page, role);
  const requests: string[] = [];
  page.on("request", (request) => {
    if (new URL(request.url()).pathname.startsWith("/api/v1/enrollment-requests")) requests.push(request.url());
  });
  await page.route("**/api/v1/machines", (route) => route.fulfill({ json: { items: [first], groups, next_cursor: null } }));
  await page.route(`**/api/v1/machines/${first.machine_id}`, (route) => route.fulfill({ json: detail(first, "1a2b") }));
  // Server từ chối vai trò này; nếu Console vẫn gọi thì bài kiểm ghi lại ở requests.
  await page.route(/\/api\/v1\/enrollment-requests/, (route) => route.fulfill({
    status: 403, json: { code: "FORBIDDEN", message: "Fixture", request_id: "fixture" },
  }));

  await page.goto("/machines");
  await page.getByRole("button", { name: `KT-05 · ID Máy ${first.machine_id}` }).click();
  const panel = page.getByRole("dialog", { name: "KT-05" });
  // Đợi ngăn tải xong Agent hiện hành, vì nút chỉ có thể hiện sau khi có agent_id.
  await expect(fieldValue(detailSection(panel, "Danh tính"), "Agent ID")).toHaveText(first.agent_id);
  await expect(page.getByRole("navigation", { name: "Trang Máy" })).toHaveText("Danh sách Máy");
  await expect(page.getByRole("navigation", { name: "Trang Máy" }).getByRole("button")).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Xem yêu cầu cài lại" })).toHaveCount(0);
  await expect(page.getByText("Bản cài mới", { exact: true })).toHaveCount(0);
  expect(requests).toEqual([]);
});

// Ticket 17 việc 7: hộp thu hồi khẩn cấp đang mở dở cho Agent cũ, với lý do đã
// chọn, không được chuyển sang Agent mới sau khi một tab khác duyệt thay thế.
test("duyệt thay thế ở tab khác không chuyển hộp thu hồi đang mở dở của Agent cũ sang Agent mới", async ({ context, page }) => {
  const replacement: Machine = { ...first, agent_id: second.agent_id, agent_version: second.agent_version };
  const item = pendingRequest(first, replacement.agent_version);
  let approved = false;
  const revokes: string[] = [];
  // Hai tab dùng chung một fixture server nên tab sau thấy kết quả duyệt của tab trước.
  await context.route(/\/api\/v1\/machines(?:\?|$)/, (route) =>
    route.fulfill({ json: { items: [approved ? replacement : first], groups, next_cursor: null } }));
  await context.route(`**/api/v1/machines/${first.machine_id}`, (route) => {
    if (!approved) return route.fulfill({ json: detail(first, "1a2b") });
    const updated = detail(replacement, "2a3b");
    // Agent cũ vào lịch sử, đã bị thay và chứng chỉ cũ đã thu hồi trong cùng giao dịch duyệt.
    updated.installations[1] = { ...updated.installations[1]!, agent_id: first.agent_id };
    return route.fulfill({ json: updated });
  });
  await context.route(/\/api\/v1\/enrollment-requests(?:\?|$)/, (route) =>
    route.fulfill({ json: { items: approved ? [] : [item], next_cursor: null } }));
  await context.route(`**/api/v1/enrollment-requests/${item.request_id}/approve`, (route) => {
    approved = true;
    return route.fulfill({ json: { ...item, status: "approved", decided_at: created, issued_agent_id: replacement.agent_id } });
  });
  await context.route("**/api/v1/machines/**/revoke", (route) => {
    revokes.push(new URL(route.request().url()).pathname);
    return route.fulfill({ status: 204 });
  });

  // Tab thứ nhất mở hộp thu hồi cho Agent cũ, chọn lý do nhưng chưa xác nhận.
  await page.clock.install({ time: new Date(created) });
  await page.setViewportSize({ width: 1440, height: 800 });
  await authenticate(page, "administrator");
  await page.goto("/machines");
  await page.getByRole("button", { name: `KT-05 · ID Máy ${first.machine_id}` }).click();
  const panel = page.getByRole("dialog", { name: "KT-05", exact: true });
  const trigger = panel.getByRole("button", { name: "Thu hồi chứng chỉ…" });
  const revocation = page.getByRole("dialog", { name: "Thu hồi chứng chỉ khẩn cấp" });
  await trigger.click();
  await expect(revocation).toContainText(first.agent_id);
  await expect(revocation).toContainText("1a2b");
  await revocation.getByLabel("Lý do thu hồi").selectOption("suspected_key_exposure");

  // Tab thứ hai duyệt thay thế qua Chờ xác nhận như ca 8.
  const approver = await context.newPage();
  await approver.setViewportSize({ width: 1440, height: 800 });
  await authenticate(approver, "administrator");
  await approver.goto("/machines");
  await approver.getByRole("button", { name: `KT-05 · ID Máy ${first.machine_id}` }).click();
  await approver.getByRole("button", { name: "Xem yêu cầu cài lại" }).click();
  await approver.getByRole("button", { name: "Duyệt thay thế" }).click();
  await approver.getByRole("button", { name: "Xác nhận thay thế" }).click();
  await expect(fieldValue(detailSection(approver.getByRole("dialog", { name: "KT-05" }), "Danh tính"), "Agent ID"))
    .toHaveText(replacement.agent_id);

  // Nhịp làm mới 30 giây của tab thứ nhất đưa Agent mới vào ngăn đang mở.
  await page.clock.fastForward(30_000);
  await expect(revocation).toBeHidden();
  const identity = detailSection(panel, "Danh tính");
  await expect(fieldValue(identity, "Agent ID")).toHaveText(replacement.agent_id);
  await expect(panel.locator("summary").filter({ hasText: first.agent_id })).toContainText("Đã thay thế");
  expect(revokes).toEqual([]);

  // Mở lại hộp: đích là Agent và chứng chỉ mới, lý do cũ không được giữ.
  await trigger.click();
  await expect(revocation).toContainText(replacement.agent_id);
  await expect(revocation).toContainText("2a3b");
  await expect(revocation).not.toContainText(first.agent_id);
  await expect(revocation.getByLabel("Lý do thu hồi")).toHaveValue("");
  await revocation.getByRole("button", { name: "Hủy" }).click();
  await expect(revocation).toBeHidden();
  expect(revokes).toEqual([]);
});

// Máy lọc theo bản cài hiện hành, là ID mà Agent Management ghi ở đối tượng "agent" (06.23 mục 8.7).
test("chỉ Administrator thấy liên kết tới lịch sử kiểm toán của Máy", async ({ page }) => {
  await page.clock.setFixedTime(new Date("2026-12-24T03:00:00.000Z"));
  await authenticate(page, "administrator");
  await page.route(/\/api\/v1\/enrollment-requests(?:\?|$)/, (route) => route.fulfill({ json: { items: [], next_cursor: null } }));
  await page.route(/\/api\/v1\/machines(?:\?|$)/, (route) => route.fulfill({ json: { items: [first], groups, next_cursor: null } }));
  await page.route(`**/api/v1/machines/${first.machine_id}`, (route) => route.fulfill({ json: detail(first, "1a2b") }));
  await page.goto("/machines");
  await page.getByRole("button", { name: /KT-05 · ID Máy/ }).click();
  await expect(page.getByRole("dialog").getByRole("link", { name: "Lịch sử kiểm toán" }))
    .toHaveAttribute("href", `/audit?object_type=agent&object_id=${first.agent_id}&from=2025-12-24T03%3A00%3A00.000Z`);

  await authenticate(page, "read_only");
  await page.reload();
  await page.getByRole("button", { name: /KT-05 · ID Máy/ }).click();
  await expect(page.getByRole("dialog").getByRole("link", { name: "Cảnh báo của Máy này" })).toBeVisible();
  await expect(page.getByRole("link", { name: "Lịch sử kiểm toán" })).toHaveCount(0);
});

// LLD 9.3 mục 9: trang khác dẫn thẳng tới một Máy, kể cả khi Máy đó không nằm trong trang danh sách đang tải.
test("địa chỉ có machine_id mở thẳng ngăn chi tiết, đóng hoặc chọn dòng khác thì địa chỉ thôi trỏ tới Máy cũ", async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 800 });
  await authenticate(page, "read_only");
  const elsewhere: Machine = { ...second, hostname: "KT-99", identity_status: "verified" };
  let lists = 0;
  await page.route(/\/api\/v1\/machines(?:\?|$)/, (route) => {
    lists++;
    return route.fulfill({ json: { items: [first], groups, next_cursor: "trang-2" } });
  });
  await page.route(`**/api/v1/machines/${first.machine_id}`, (route) => route.fulfill({ json: detail(first, "1a2b") }));
  await page.route(`**/api/v1/machines/${elsewhere.machine_id}`, (route) => route.fulfill({ json: detail(elsewhere, "2a3b") }));

  await page.goto(`/machines?machine_id=${elsewhere.machine_id}`);
  const panel = page.getByRole("dialog", { name: "KT-99" });
  const row = page.getByRole("button", { name: `KT-05 · ID Máy ${first.machine_id}` });
  await expect(panel.getByText(elsewhere.agent_id, { exact: true }).first()).toBeVisible();
  await expect(row).toHaveAttribute("aria-expanded", "false");

  // Danh sách tải lại mà vẫn không có Máy này: ngăn không tự đóng như với một dòng vừa rời bộ lọc.
  await page.getByRole("button", { name: "Làm mới", exact: true }).click();
  await expect.poll(() => lists).toBe(2);
  await expect(panel).toBeVisible();
  await expect(page.getByText("Máy đã rời kết quả hiện tại.")).toHaveCount(0);

  await row.click();
  await expect(page.getByRole("dialog", { name: "KT-05" }).getByText(first.agent_id, { exact: true }).first()).toBeVisible();
  await expect(page).toHaveURL("/machines");

  await page.goto(`/machines?machine_id=${elsewhere.machine_id}`);
  await expect(panel).toBeVisible();
  await panel.getByRole("button", { name: "Đóng chi tiết Máy" }).click();
  await expect(panel).toHaveCount(0);
  await expect(page).toHaveURL("/machines");
  await expect(page.getByRole("region", { name: "Danh sách Máy" })).toBeFocused();
});

test("địa chỉ mở một dòng đang có trong danh sách thì đánh dấu dòng đó", async ({ page }) => {
  await authenticate(page, "read_only");
  await page.route("**/api/v1/machines", (route) => route.fulfill({ json: { items: [first, second], groups, next_cursor: null } }));
  await page.route(`**/api/v1/machines/${first.machine_id}`, (route) => route.fulfill({ json: detail(first, "1a2b") }));
  await page.goto(`/machines?machine_id=${first.machine_id.toUpperCase()}`);
  const row = page.getByRole("button", { name: `KT-05 · ID Máy ${first.machine_id}` });
  await expect(row).toHaveAttribute("aria-expanded", "true");
  await page.keyboard.press("Escape");
  await expect(row).toBeFocused();
  await expect(page).toHaveURL("/machines");
});

// Mã Máy đi vào đường dẫn API, mà địa chỉ có thể do người khác gửi tới.
test("machine_id sai dạng trên địa chỉ không gọi API chi tiết", async ({ page }) => {
  await authenticate(page, "read_only");
  const calls: string[] = [];
  page.on("request", (request) => { if (request.url().includes("/api/v1/")) calls.push(new URL(request.url()).pathname); });
  await page.route("**/api/v1/machines", (route) => route.fulfill({ json: { items: [first], groups, next_cursor: null } }));
  await page.goto("/machines?machine_id=..%2Fusers");
  await expect(page.getByRole("alert")).toHaveText("Mã Máy trên địa chỉ không hợp lệ.");
  await expect(page.getByRole("button", { name: `KT-05 · ID Máy ${first.machine_id}` })).toBeVisible();
  expect(new Set(calls)).toEqual(new Set(["/api/v1/auth/session", "/api/v1/machines", "/api/v1/agent-groups/tree"]));
});

test("ngăn chi tiết hiện lần quét gần nhất và dẫn tới lệnh đã gây ra nó", async ({ page }) => {
  await authenticate(page, "read_only");
  const commandID = "c1a7e0d2-3b54-4f1e-9c86-5a2b7d9e4f10";
  let lastScan: object | null = null;
  await page.route("**/api/v1/machines", (route) => route.fulfill({ json: { items: [first], groups, next_cursor: null } }));
  await page.route(`**/api/v1/machines/${first.machine_id}`, (route) => route.fulfill({ json: { ...detail(first, "aabbcc"), last_scan: lastScan } }));
  const open = async () => {
    await page.goto(`/machines?machine_id=${first.machine_id}`);
    return detailSection(page.getByRole("dialog", { name: "KT-05" }), "Lần quét gần nhất");
  };

  await expect(await open()).toContainText("Chưa có báo cáo quét.");
  lastScan = { finished_at: created, num_files: 48213, num_detections: 1, source: "command", command_id: commandID };
  const byCommand = await open();
  await expect(byCommand).toContainText("48.213");
  await expect(byCommand).toContainText("Lệnh từ Console");
  await expect(byCommand.getByRole("link", { name: "Mở lệnh quét này" })).toHaveAttribute("href", `/commands/${commandID}`);
  lastScan = { finished_at: created, num_files: 12, num_detections: 0, source: "unknown", command_id: null };
  const byOldAgent = await open();
  await expect(byOldAgent).toContainText("Agent không báo nguồn");
  await expect(byOldAgent.getByRole("link")).toHaveCount(0);
  lastScan = { finished_at: created, num_files: 48213, num_detections: 0, source: "schedule", command_id: null };
  await expect(await open()).toContainText("Theo lịch");
});

const machineRegion = (page: Page) => page.getByRole("region", { name: "Danh sách Máy" });
const groupBox = (page: Page) => page.getByLabel("Nhóm", { exact: true });
// Máy thứ n của các bài về policy và chuyển nhóm.
const numbered = (n: number, change: Partial<Machine> = {}): Machine => ({
  ...first, identity_status: "verified", hostname: `KT-${String(n).padStart(3, "0")}`, connection: "online", last_seen_at: created,
  machine_id: `5d2f8b34-7c1a-4e96-b0d3-${String(n).padStart(12, "0")}`, agent_id: `0b9e6c1e-52a0-4c58-8a53-${String(n).padStart(12, "0")}`, ...change,
});

// LLD 9.3 mục 26: ô chọn nhóm hiện theo cây, chọn nhóm cha là gồm nhóm con, theo nhóm hiện tại của Máy.
test("lọc theo nhóm cha bằng ô chọn dạng cây; nhóm nằm trên địa chỉ", async ({ page }) => {
  await authenticate(page, "read_only");
  const queries: string[] = [];
  await page.route(/\/api\/v1\/machines(?:\?|$)/, (route) => {
    queries.push(new URL(route.request().url()).search);
    return route.fulfill({ json: { items: [numbered(1), numbered(2, { group_id: warehouse.group_id })], next_cursor: null } });
  });
  await page.goto("/machines");
  await expect(groupBox(page)).toHaveAccessibleDescription("Theo nhóm hiện tại của Máy, gồm nhóm con");
  const options = groupBox(page).getByRole("option");
  await expect(options).toHaveCount(5); // Không có phần Nhóm đã xoá: Máy không nằm trong nhóm đã xoá.
  // Thụt lề theo tầng. Trình đọc màn hình không đọc phần thụt, nên tên lựa chọn nói nhóm cha.
  expect(await options.evaluateAll((nodes) => nodes.map((node) => node.textContent))).toEqual([
    "Tất cả nhóm", "Toàn tổ chức", "\u2003Kế toán", "\u2003\u2003Kế toán kho", "\u2003Kỹ thuật",
  ]);
  await expect(groupBox(page).getByRole("option", { name: "Kế toán kho, thuộc Kế toán" })).toHaveCount(1);

  // Bàn phím: gõ chữ đầu để nhảy tới nhóm dù tên bị thụt, và phím mũi tên đi theo thứ tự cây.
  await groupBox(page).focus();
  await page.keyboard.press("k");
  await expect(groupBox(page)).toHaveValue(accounting.group_id);
  await page.keyboard.press("ArrowDown");
  await expect(groupBox(page)).toHaveValue(warehouse.group_id);
  await page.keyboard.press("ArrowUp");
  await expect(groupBox(page)).toHaveValue(accounting.group_id);
  await expect(page).toHaveURL(`/machines?group_id=${accounting.group_id}`);
  // Chỉ gửi nhóm đã chọn, server tự bung cây.
  await expect.poll(() => queries.at(-1)).toBe(`?group_id=${accounting.group_id}`);
  await expect(machineRegion(page).getByRole("cell", { name: "Kế toán kho", exact: true })).toBeVisible();

  await page.reload();
  await expect(groupBox(page)).toHaveValue(accounting.group_id);
  await expect.poll(() => queries.at(-1)).toBe(`?group_id=${accounting.group_id}`);
});

// Mỗi lần hỏi một nhóm ngoài phạm vi, server ghi một dòng kiểm toán thất bại.
test("lọc nhóm ngoài phạm vi bị 403 thì thôi tự hỏi lại, bấm Thử lại thì hỏi", async ({ page }) => {
  await page.clock.install({ time: new Date(created) });
  await authenticate(page, "read_only");
  let reads = 0;
  await page.route(/\/api\/v1\/machines(?:\?|$)/, (route) => { reads++; return route.fulfill({ status: 403, json: { code: "FORBIDDEN" } }); });
  await page.goto(`/machines?group_id=${accounting.group_id}`);
  await expect(page.getByRole("alert")).toContainText("không có quyền");
  const before = reads;
  await page.clock.runFor(95_000);
  await page.evaluate(() => document.dispatchEvent(new Event("visibilitychange", { bubbles: true })));
  await page.clock.runFor(1_000);
  expect(reads).toBe(before);
  await page.getByRole("button", { name: "Thử lại danh sách" }).click();
  await expect.poll(() => reads).toBe(before + 1);
});

test("không đọc được cây nhóm thì nói rõ, bảng hiện ID và thử lại được", async ({ page }) => {
  const groupTree = await authenticate(page, "read_only");
  groupTree.tree = null;
  await page.route(/\/api\/v1\/machines(?:\?|$)/, (route) => route.fulfill({ json: { items: [numbered(1)], next_cursor: null } }));
  await page.goto(`/machines?group_id=${deletedGroup.group_id}`);
  await expect(groupBox(page)).toHaveAccessibleDescription(/Chưa đọc được cây nhóm\./);
  await expect(machineRegion(page).getByRole("cell", { name: accounting.group_id })).toBeVisible();
  await expect(groupBox(page)).toHaveValue(deletedGroup.group_id);

  groupTree.tree = { groups: tree, deleted: [deletedGroup] };
  await page.getByRole("button", { name: "Thử lại cây nhóm" }).press("Enter");
  await expect(machineRegion(page).getByRole("cell", { name: "Kế toán", exact: true })).toBeVisible();
  await expect(groupBox(page)).toBeFocused(); // Nút vừa bấm đã biến mất.
  await expect(groupBox(page)).not.toHaveAccessibleDescription(/Chưa đọc được/);
  // Địa chỉ trỏ tới nhóm đã xoá: ô vẫn nói đang lọc nhóm nào.
  await expect(groupBox(page).getByRole("option", { name: "Kho cũ (đã xoá)" })).toHaveCount(1);
});

test("Máy vừa vào một nhóm mới tạo thì cột Nhóm có tên mà không cần bấm Làm mới", async ({ page }) => {
  await page.clock.install({ time: new Date(created) });
  const groupTree = await authenticate(page, "read_only");
  let machine = numbered(1);
  await page.route(/\/api\/v1\/machines(?:\?|$)/, (route) => route.fulfill({ json: { items: [machine], next_cursor: null } }));
  await page.goto("/machines");
  await expect(machineRegion(page).getByRole("cell", { name: "Kế toán", exact: true })).toBeVisible();
  const added = groupNode("0e6b2a7d-4c1f-4b8e-9d35-7a2c6f1e8b40", "Chi nhánh Huế");
  groupTree.tree = { groups: [...tree, added], deleted: [] };
  machine = { ...machine, group_id: added.group_id };
  await page.clock.fastForward(30_000);
  await expect(machineRegion(page).getByRole("cell", { name: "Chi nhánh Huế" })).toBeVisible();
});

// LLD 9.3 mục 21: bốn trạng thái, thêm "chậm" khi server đánh dấu.
test("cột Policy có chữ và icon riêng cho từng trạng thái, thêm Chậm khi cần", async ({ page }) => {
  await authenticate(page, "read_only");
  const states = ["applied", "pending", "failed", "unsupported"] as const;
  await page.route(/\/api\/v1\/machines(?:\?|$)/, (route) => route.fulfill({ json: { next_cursor: null, items: [
    ...states.map((policy_state, index) => numbered(index, { policy_state })), numbered(4, { policy_state: "pending", policy_slow: true }),
  ] } }));
  await page.goto("/machines");
  const cells = machineRegion(page).locator("tbody tr").locator("td:nth-child(4)");
  await expect(cells).toHaveText(["Đã áp dụng", "Đang chờ", "Lỗi", "Agent chưa hỗ trợ", "Đang chờChậm"]);
  const icons = await cells.locator("svg").evaluateAll((nodes) => nodes.map((node) => [node.innerHTML, node.getAttribute("aria-hidden")].join()));
  expect(new Set(icons).size).toBe(5); // Bốn trạng thái và dấu chậm; dòng cuối lặp lại icon Đang chờ.
  expect(icons.every((icon) => icon.endsWith("true"))).toBe(true);
});

// Trang Nhóm dẫn sang đây bằng địa chỉ có nhóm và trạng thái (LLD 9.3 mục 26).
test("lọc theo trạng thái policy và Máy chậm: địa chỉ và API cùng bộ lọc, kết hợp được với các ô khác", async ({ page }) => {
  await authenticate(page, "administrator");
  const queries: string[] = [];
  await page.route(/\/api\/v1\/machines(?:\?|$)/, (route) => {
    queries.push(new URL(route.request().url()).search);
    return route.fulfill({ json: { items: [], next_cursor: null } });
  });
  await page.goto(`/machines?group_id=${accounting.group_id}&policy_state=failed`);
  const state = page.getByLabel("Policy", { exact: true });
  const slow = page.getByRole("checkbox", { name: "Chỉ Máy chậm" });
  await expect(state).toHaveValue("failed");
  await expect(slow).not.toBeChecked();
  await expect(page.getByRole("status")).toHaveText("Không tìm thấy Máy phù hợp.");
  expect(queries).toEqual([`?group_id=${accounting.group_id}&policy_state=failed`]);
  expect(await state.locator("option").allInnerTexts()).toEqual(["Tất cả trạng thái", "Đã áp dụng", "Đang chờ", "Lỗi", "Agent chưa hỗ trợ"]);

  await state.selectOption("pending");
  await slow.focus();
  await page.keyboard.press("Space");
  await page.getByLabel("Kết nối", { exact: true }).selectOption("online");
  await expect.poll(() => queries.at(-1)).toBe(`?group_id=${accounting.group_id}&connection=online&policy_state=pending&policy_slow=true`);
  await expect(page).toHaveURL(`/machines?group_id=${accounting.group_id}&policy_state=pending&policy_slow=true`);
  await page.reload();
  await expect(slow).toBeChecked();
  await expect.poll(() => queries.at(-1)).toBe(`?group_id=${accounting.group_id}&policy_state=pending&policy_slow=true`);

  await page.getByRole("button", { name: "Xoá bộ lọc" }).click();
  await expect(page).toHaveURL("/machines");
  await expect(slow).not.toBeChecked();
  await expect(state).toHaveValue("");
  await expect.poll(() => queries.at(-1)).toBe("");
});

test("ngăn chi tiết có phần Policy: lịch có hiệu lực, nhóm nguồn, trạng thái, giờ báo cáo và lời Agent là chữ thường", async ({ page }) => {
  await authenticate(page, "read_only");
  const machine = numbered(1, { policy_state: "failed", group_id: warehouse.group_id });
  const injected = "<img src=x onerror=alert(1)>\nHết chỗ trống";
  await page.route(/\/api\/v1\/machines(?:\?|$)/, (route) => route.fulfill({ json: { items: [machine], next_cursor: null } }));
  await page.route(`**/api/v1/machines/${machine.machine_id}`, (route) => route.fulfill({ json: { ...detail(machine, "1a2b"), policy: [
    { section: "scan_schedule", state: "failed", slow: false, failure: "storage", detail: injected, reported_at: created },
  ] } }));
  let policyDown = true;
  const asked: string[] = [];
  const effective = { value: weekdays, source: { group_id: accounting.group_id, name: "Kế toán", outside_scope: false } };
  let policy = groupPolicy(effective);
  await page.route("**/api/v1/agent-groups/*/policy", (route) => {
    asked.push(new URL(route.request().url()).pathname);
    return policyDown ? route.fulfill({ status: 503, json: { code: "TEMPORARILY_UNAVAILABLE" } }) : route.fulfill({ json: policy });
  });

  await page.goto(`/machines?machine_id=${machine.machine_id}`);
  const section = detailSection(page.getByRole("dialog", { name: "KT-001" }), "Policy");
  // Không đọc được lịch thì vẫn thấy tình trạng của Máy.
  await expect(section.getByRole("alert")).toContainText("Chưa đọc được lịch của nhóm.");
  await expect(fieldValue(section, "Trạng thái")).toHaveText("Lỗi");
  policyDown = false;
  await section.getByRole("button", { name: "Thử lại lịch của nhóm" }).click();
  await expect(fieldValue(section, "Lịch quét có hiệu lực")).toHaveText("Quét nhanh, thứ Hai–thứ Sáu, 12:30, theo giờ của Máy");
  await expect(fieldValue(section, "Nguồn")).toHaveText("Kế toán");
  await expect(fieldValue(section, "Agent báo lúc")).toHaveText(shownTime(created));
  expect(new Set(asked)).toEqual(new Set([`/api/v1/agent-groups/${warehouse.group_id}/policy`]));
  await expect(section).toContainText("Lý do: Agent không ghi được policy xuống đĩa. Agent vẫn dùng bản trước đó.");
  await expect(section.getByText("Hết chỗ trống")).toContainText("<img src=x onerror=alert(1)>");
  await expect(section.locator("img")).toHaveCount(0);

  // Đ13: nhóm nguồn ngoài phạm vi không lộ tên nhưng lịch vẫn hiện.
  policy = groupPolicy({ value: { mode: "off" }, source: { group_id: null, name: null, outside_scope: true } });
  await page.getByRole("button", { name: "Làm mới", exact: true }).click();
  await expect(fieldValue(section, "Lịch quét có hiệu lực")).toHaveText("Không quét theo lịch");
  await expect(fieldValue(section, "Nguồn")).toHaveText("Một nhóm phía trên ngoài phạm vi của bạn");
});

// LLD 9.3 mục 26 "Tự làm mới": 3 giây trong 2 phút đầu khi còn đang chờ, rồi 30 giây.
test("ngăn chi tiết hỏi lại dày khi Máy online đang chờ policy, áp xong thì về nhịp 30 giây", async ({ page }) => {
  await page.clock.install({ time: new Date(created) });
  await authenticate(page, "read_only");
  let machine = numbered(1, { policy_state: "pending" });
  let reads = 0;
  await page.route(/\/api\/v1\/machines(?:\?|$)/, (route) => route.fulfill({ json: { items: [machine], next_cursor: null } }));
  await page.route(`**/api/v1/machines/${machine.machine_id}`, (route) => { reads++; return route.fulfill({ json: detail(machine, "1a2b") }); });
  await page.goto(`/machines?machine_id=${machine.machine_id}`);
  const state = fieldValue(detailSection(page.getByRole("dialog", { name: "KT-001" }), "Policy"), "Trạng thái");
  await expect(state).toHaveText("Đang chờ");
  machine = { ...machine, policy_state: "applied" };
  await page.clock.runFor(3_000);
  await expect(state).toHaveText("Đã áp dụng");
  expect(reads).toBe(2);
  await page.clock.runFor(27_000);
  expect(reads).toBe(2);

  // Vài phút sau nhóm có lịch mới: Máy lại chờ thì lại được hỏi dày, không dùng mốc của lần chờ trước.
  await page.clock.runFor(180_000);
  machine = { ...machine, policy_state: "pending" };
  await page.clock.runFor(30_000);
  await expect(state).toHaveText("Đang chờ");
  machine = { ...machine, policy_state: "applied" };
  await page.clock.runFor(3_500);
  await expect(state).toHaveText("Đã áp dụng");
});

const moveDialog = (page: Page) => page.getByRole("dialog", { name: "Chuyển nhóm" });
const markedBar = (page: Page) => page.getByRole("region", { name: "Máy đã chọn" });

// LLD 9.3 mục 22.4 và 26.
test("Administrator chuyển Máy bằng bàn phím: thấy lịch của nhóm đích, đủ năm kết quả, danh sách và cây tải lại", async ({ page }) => {
  const groupTree = await authenticate(page, "administrator");
  const machines = Array.from({ length: 5 }, (_, index) => numbered(index + 1));
  let lists = 0;
  await page.route(/\/api\/v1\/machines(?:\?|$)/, (route) => { lists++; return route.fulfill({ json: { items: machines, next_cursor: null } }); });
  await page.route(`**/api/v1/agent-groups/${engineering.group_id}/policy`, (route) => route.fulfill({
    json: groupPolicy({ value: weekdays, source: { group_id: rootGroup.group_id, name: "Toàn tổ chức", outside_scope: false } }),
  }));
  const sent: { body: unknown; csrf: string | undefined }[] = [];
  await page.route("**/api/v1/machines/move", (route) => {
    sent.push({ body: route.request().postDataJSON(), csrf: route.request().headers()["x-csrf-token"] });
    const answer = (index: number, result: string, group_id: string | null, hostname: string | null = machines[index]!.hostname) =>
      ({ agent_id: machines[index]!.agent_id, hostname, result, group_id });
    machines[0] = { ...machines[0]!, group_id: engineering.group_id };
    return route.fulfill({ json: { items: [
      answer(0, "moved", engineering.group_id), answer(1, "unchanged", engineering.group_id), answer(2, "conflict", warehouse.group_id),
      answer(3, "ended", accounting.group_id), answer(4, "out_of_scope", null, null),
    ] } });
  });

  await page.goto("/machines");
  await page.getByRole("checkbox", { name: "Chọn mọi Máy đang hiện" }).check();
  const button = markedBar(page).getByRole("button", { name: "Chuyển nhóm" });
  await button.focus();
  await page.keyboard.press("Enter");
  const dialog = moveDialog(page);
  await expect(dialog.getByText("Đã chọn 5/100")).toBeVisible();
  await expect(dialog.getByRole("checkbox", { name: /KT-001.*Kế toán/ })).toBeChecked();
  await expect(dialog.getByText("Sự kiện và cảnh báo cũ vẫn thuộc nhóm cũ.")).toBeVisible();
  // Escape đóng hộp mà không gửi gì, nút nhận lại tiêu điểm.
  await page.keyboard.press("Escape");
  await expect(dialog).toHaveCount(0);
  await expect(button).toBeFocused();
  await page.keyboard.press("Enter");

  const submit = dialog.getByRole("button", { name: "Chuyển", exact: true });
  await expect(submit).toBeDisabled(); // Chưa chọn nhóm đích.
  const target = dialog.getByLabel("Nhóm đích");
  await expect(target.getByRole("option", { name: /đã xoá/ })).toHaveCount(0);
  await target.focus();
  for (let press = 0; press < 4; press++) await page.keyboard.press("ArrowDown");
  await expect(target).toHaveValue(engineering.group_id);
  await expect(dialog.getByText("Quét nhanh, thứ Hai–thứ Sáu, 12:30, theo giờ của từng Máy.")).toContainText("Nguồn: Toàn tổ chức.");
  const before = { lists, trees: groupTree.reads };
  await submit.press("Enter");

  expect(sent).toEqual([{ csrf: "a".repeat(43), body: {
    target_group_id: engineering.group_id, machines: Array.from({ length: 5 }, (_, index) => ({ agent_id: numbered(index + 1).agent_id, from_group_id: accounting.group_id })),
  } }]);
  await expect(dialog.getByRole("status")).toHaveText("Đã chuyển 1 Máy sang nhóm Kỹ thuật.");
  // Máy không chuyển được đứng trước.
  await expect(dialog.getByRole("list", { name: "Kết quả từng Máy" }).getByRole("listitem")).toHaveText([
    "KT-002: Đã ở nhóm đích từ trước.",
    "KT-003: Chưa chuyển, vì người khác vừa chuyển Máy này sang nhóm Kế toán kho.",
    "KT-004: Không chuyển được, vì bản cài này đã kết thúc vòng đời.",
    "KT-005: Không có Máy này, hoặc Máy ngoài phạm vi của bạn.",
    "KT-001: Đã chuyển.",
  ]);
  await expect(dialog.getByRole("button", { name: "Chuyển", exact: true })).toHaveCount(0);
  await expect.poll(() => lists).toBe(before.lists + 1);
  await expect.poll(() => groupTree.reads).toBe(before.trees + 1);
  await dialog.getByRole("button", { name: "Đóng" }).press("Enter");
  await expect(dialog).toHaveCount(0);
  await expect(machineRegion(page).getByRole("row", { name: /KT-001/ })).toContainText("Kỹ thuật");
  // Chỉ Máy bị người khác chuyển còn được đánh dấu, để xem lại rồi chuyển tiếp với nhóm mới của nó.
  await expect(markedBar(page)).toContainText("Đã chọn 1 Máy");
  await expect(page.getByRole("checkbox", { name: /Chọn KT-003/ })).toBeChecked();
});

test("chuyển tiếp Máy vừa bị người khác chuyển gửi nhóm mới của nó, kể cả khi danh sách chưa tải lại được", async ({ page }) => {
  await authenticate(page, "administrator");
  let listDown = false;
  await page.route(/\/api\/v1\/machines(?:\?|$)/, (route) => listDown ? route.fulfill({ status: 503, json: { code: "TEMPORARILY_UNAVAILABLE" } })
    : route.fulfill({ json: { items: [numbered(1), numbered(2)], next_cursor: null } }));
  const sent: { machines: { from_group_id: string }[] }[] = [];
  await page.route("**/api/v1/machines/move", (route) => {
    sent.push(route.request().postDataJSON());
    listDown = true;
    const result = sent.length === 1 ? { result: "conflict", group_id: warehouse.group_id } : { result: "moved", group_id: engineering.group_id };
    return route.fulfill({ json: { items: [{ agent_id: numbered(1).agent_id, hostname: "KT-001", ...result }] } });
  });
  await page.goto("/machines");
  const loadedAt = await page.locator("time").getAttribute("datetime");
  await page.getByRole("checkbox", { name: /Chọn KT-001/ }).check();
  const dialog = moveDialog(page);
  const move = async () => {
    await markedBar(page).getByRole("button", { name: "Chuyển nhóm" }).click();
    await dialog.getByLabel("Nhóm đích").selectOption(engineering.group_id);
    await dialog.getByRole("button", { name: "Chuyển", exact: true }).click();
  };
  await move();
  await expect(dialog.getByRole("listitem")).toContainText("người khác vừa chuyển Máy này sang nhóm Kế toán kho");
  await dialog.getByRole("button", { name: "Đóng" }).click();
  await expect(page.getByRole("alert")).toBeVisible(); // Danh sách tải lại lỗi, bảng còn dữ liệu cũ.
  await expect(machineRegion(page).getByRole("row", { name: /KT-001/ })).toContainText("Kế toán kho");
  // Giờ cập nhật vẫn là giờ của lần đọc danh sách thành công.
  await expect(page.locator("time")).toHaveAttribute("datetime", loadedAt!);
  await move();
  await expect(dialog.getByRole("status")).toHaveText("Đã chuyển 1 Máy sang nhóm Kỹ thuật.");
  expect(sent.map(({ machines }) => machines[0]!.from_group_id)).toEqual([accounting.group_id, warehouse.group_id]);
});

test("chuyển Máy gặp lỗi máy chủ thì hộp ở lại, gửi lại đúng nội dung cũ; quá 100 Máy thì chưa cho gửi", async ({ page }) => {
  await authenticate(page, "administrator");
  const machines = Array.from({ length: 101 }, (_, index) => numbered(index + 1));
  await page.route(/\/api\/v1\/machines(?:\?|$)/, (route) => route.fulfill({ json: { items: machines, next_cursor: null } }));
  const sent: { target_group_id: string; machines: { agent_id: string }[] }[] = [];
  await page.route("**/api/v1/machines/move", (route) => {
    const body = route.request().postDataJSON();
    sent.push(body);
    return sent.length === 1 ? route.fulfill({ status: 503, json: { code: "TEMPORARILY_UNAVAILABLE" } })
      : route.fulfill({ json: { items: body.machines.map(({ agent_id }: { agent_id: string }, index: number) =>
        ({ agent_id, hostname: machines[index]!.hostname, result: "unchanged", group_id: engineering.group_id })) } });
  });
  await page.goto("/machines");
  await page.getByRole("checkbox", { name: "Chọn mọi Máy đang hiện" }).check();
  await markedBar(page).getByRole("button", { name: "Chuyển nhóm" }).click();
  const dialog = moveDialog(page);
  await dialog.getByLabel("Nhóm đích").selectOption(engineering.group_id);
  await expect(dialog.getByText("Chưa đặt lịch. Máy sẽ không quét theo lịch.")).toBeVisible();
  await expect(dialog.getByRole("alert")).toHaveText("Mỗi lần chuyển tối đa 100 Máy. Hãy bỏ bớt.");
  await expect(dialog.getByRole("button", { name: "Chuyển", exact: true })).toBeDisabled();
  await dialog.getByRole("checkbox", { name: /KT-101/ }).uncheck();
  await dialog.getByRole("button", { name: "Chuyển", exact: true }).click();

  const alert = dialog.getByRole("alert");
  await expect(alert).toHaveText("Chưa biết Máy đã được chuyển hay chưa. Bấm Thử lại được: Máy đã ở nhóm đích thì giữ nguyên.");
  await dialog.getByRole("button", { name: "Thử lại", exact: true }).click();
  await expect(dialog.getByRole("status")).toHaveText("Không có Máy nào được chuyển.");
  expect(sent[1]).toEqual(sent[0]);
  expect(sent[0]!.machines).toHaveLength(100);
  await dialog.getByRole("button", { name: "Đóng" }).click();
  await expect(markedBar(page)).toContainText("Đã chọn 1 Máy"); // KT-101 chưa gửi nên còn được đánh dấu.
});

test("không đọc được lịch của nhóm đích thì chưa cho chuyển; nhóm đích vừa bị xoá thì nói rõ", async ({ page }) => {
  await authenticate(page, "administrator");
  let policyDown = true;
  await page.route(/\/api\/v1\/machines(?:\?|$)/, (route) => route.fulfill({ json: { items: [numbered(1)], next_cursor: null } }));
  await page.route("**/api/v1/agent-groups/*/policy", (route) => policyDown
    ? route.fulfill({ status: 503, json: { code: "TEMPORARILY_UNAVAILABLE" } }) : route.fulfill({ json: groupPolicy() }));
  await page.route("**/api/v1/machines/move", (route) => route.fulfill({ status: 404, json: { code: "NOT_FOUND" } }));
  await page.goto("/machines");
  await page.getByRole("checkbox", { name: /Chọn KT-001/ }).check();
  await markedBar(page).getByRole("button", { name: "Chuyển nhóm" }).click();
  const dialog = moveDialog(page);
  await dialog.getByLabel("Nhóm đích").selectOption(engineering.group_id);
  await expect(dialog.getByRole("alert")).toContainText("Chưa đọc được lịch của nhóm.");
  await expect(dialog.getByRole("button", { name: "Chuyển", exact: true })).toBeDisabled();
  policyDown = false;
  await dialog.getByRole("button", { name: "Thử lại lịch của nhóm" }).click();
  await dialog.getByRole("button", { name: "Chuyển", exact: true }).click();
  await expect(dialog.getByRole("alert")).toHaveText("Nhóm đích không còn. Hãy chọn nhóm khác.");
});

test("tên nhóm dài viết liền không làm hộp thoại chuyển nhóm tràn ngang", async ({ page }) => {
  const groupTree = await authenticate(page, "administrator");
  const long = groupNode(engineering.group_id, "Ky_thuat_".repeat(22));
  groupTree.tree = { groups: [rootGroup, long], deleted: [] };
  await page.route(/\/api\/v1\/machines(?:\?|$)/, (route) => route.fulfill({ json: { items: [numbered(1, { group_id: long.group_id })], next_cursor: null } }));
  await page.route("**/api/v1/agent-groups/*/policy", (route) => route.fulfill({
    json: groupPolicy({ value: weekdays, source: { group_id: long.group_id, name: long.name, outside_scope: false } }),
  }));
  await page.setViewportSize({ width: 390, height: 800 });
  await page.goto("/machines");
  await page.getByRole("checkbox", { name: /Chọn KT-001/ }).check();
  await markedBar(page).getByRole("button", { name: "Chuyển nhóm" }).click();
  await moveDialog(page).getByLabel("Nhóm đích").selectOption(long.group_id);
  await expect(moveDialog(page).getByText("Lịch ở nhóm đích:")).toBeVisible();
  expect(await moveDialog(page).evaluate((node) => node.scrollWidth <= node.clientWidth)).toBe(true);
});

// Đ12 và mục 25: chỉ Administrator có machines.move.
for (const role of ["soc_analyst", "read_only"] as const) test(`${role} không thấy nút Chuyển nhóm`, async ({ page }) => {
  await authenticate(page, role);
  await page.route(/\/api\/v1\/machines(?:\?|$)/, (route) => route.fulfill({ json: { items: [numbered(1)], next_cursor: null } }));
  await page.goto("/machines");
  await expect(page.getByRole("button", { name: /KT-001 · ID Máy/ })).toBeVisible();
  if (role === "soc_analyst") {
    await page.getByRole("checkbox", { name: /Chọn KT-001/ }).check();
    await expect(markedBar(page).getByRole("button", { name: "Quét ngay" })).toBeVisible();
  } else await expect(page.getByRole("checkbox", { name: /Chọn/ })).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Chuyển nhóm" })).toHaveCount(0);
});

// LLD 9.3 mục 22.4: lần duyệt đầu sau khi chuyển nhóm bị trả lại, hồ sơ được cập nhật rồi duyệt lại được.
test("duyệt cài lại khi Máy vừa được chuyển nhóm: báo nhóm mới, tải lại hồ sơ, lần sau duyệt được", async ({ page }) => {
  await authenticate(page, "administrator");
  let item = pendingRequest(first, second.agent_version);
  let approvals = 0;
  await page.route(/\/api\/v1\/machines(?:\?|$)/, (route) => route.fulfill({ json: { items: [first], next_cursor: null } }));
  await page.route(`**/api/v1/machines/${first.machine_id}`, (route) => route.fulfill({ json: detail(first, "1a2b") }));
  await page.route(/\/api\/v1\/enrollment-requests(?:\?|$)/, (route) => route.fulfill({ json: { items: approvals > 1 ? [] : [item], next_cursor: null } }));
  await page.route(`**/api/v1/enrollment-requests/${item.request_id}/approve`, (route) => {
    approvals++;
    if (approvals === 1) {
      item = { ...item, previous: { ...item.previous, group: engineering } };
      return route.fulfill({ status: 409, json: { code: "APPROVAL_GROUP_CHANGED" } });
    }
    return route.fulfill({ json: { ...item, status: "approved", issued_agent_id: second.agent_id } });
  });
  await page.goto("/machines");
  await page.getByRole("button", { name: "Chờ xác nhận", exact: true }).click();
  const request = page.getByRole("article");
  await request.getByRole("button", { name: "Duyệt thay thế" }).click();
  await request.getByRole("button", { name: "Xác nhận thay thế" }).click();
  await expect(page.getByRole("alert")).toHaveText("Máy vừa được chuyển sang nhóm Kỹ thuật. Kiểm lại rồi duyệt.");
  await expect(request.getByText("Kỹ thuật", { exact: true })).toBeVisible();
  // Phải bấm lại từ đầu: lần xác nhận cũ dựa trên nhóm cũ.
  await expect(request.getByRole("button", { name: "Xác nhận thay thế" })).toHaveCount(0);
  await request.getByRole("button", { name: "Duyệt thay thế" }).click();
  await request.getByRole("button", { name: "Xác nhận thay thế" }).click();
  await expect(page.getByRole("button", { name: "Danh sách Máy", exact: true })).toHaveAttribute("aria-pressed", "true");
  expect(approvals).toBe(2);
});
