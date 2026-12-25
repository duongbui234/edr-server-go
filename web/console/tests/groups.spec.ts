// Trang Nhóm (LLD 9.3 mục 26) với API giả theo khuôn của mục 23.3.
import { expect, test, type Locator, type Page } from "@playwright/test";
import { rootGroupID, type GroupNode, type GroupPolicy, type GroupTree, type Impact, type PolicyVersion, type Setting } from "../src/groups/contracts";

const id = (n: number) => `6f1d1c58-4b4e-4c7e-9a3e-${String(n).padStart(12, "0")}`;
const accounting = id(1), warehouse = id(2), people = id(3), oldStore = id(9);
const now = "2026-12-28T07:40:00Z"; // 14:40 ở Việt Nam.
const savedAt = "2026-12-28T07:32:25Z"; // 14:32.
const digest = (letter: string) => letter.repeat(64);
const lunch = { mode: "quick" as const, days: [1, 2, 3, 4, 5], time: "12:30" };
const lunchText = "Quét nhanh, thứ Hai–thứ Sáu, 12:30";
const sunday = { mode: "full" as const, days: [7], time: "02:00" };
const inherit: Setting = { value: null, locked: false };
const outside = { group_id: null, name: null, outside_scope: true };
const ref = (group_id: string, name: string) => ({ group_id, name, outside_scope: false });
const root = ref(rootGroupID, "Toàn tổ chức");

test.use({ timezoneId: "Asia/Ho_Chi_Minh" });

const group = (group_id: string, name: string, parent_id: string | null, machines: number, policy: Partial<GroupNode["policy"]> = {}, has_own_policy = false): GroupNode => ({
  group_id, name, parent_id, revision: 1, created_at: "2026-12-25T07:35:10Z", machines, has_own_policy,
  policy: { applied: machines, pending: 0, slow: 0, failed: 0, unsupported: 0, ...policy },
});
const deletedGroups = [{ group_id: oldStore, name: "Kho cũ", deleted_at: "2026-12-20T02:00:00Z" }];
// Cây của ví dụ ở LLD 9.3 mục 18.
const exampleTree = (): GroupTree => ({ deleted: deletedGroups, groups: [
  group(rootGroupID, "Toàn tổ chức", null, 0),
  group(accounting, "Kế toán", rootGroupID, 38, { applied: 28, pending: 6, slow: 1, failed: 1, unsupported: 3 }, true),
  group(warehouse, "Kế toán kho", accounting, 4, { applied: 2, pending: 1, failed: 1 }),
  group(people, "Nhân sự", rootGroupID, 12),
] });

const policy = (change: Partial<GroupPolicy> = {}): GroupPolicy => ({
  version: 0, scan_schedule: inherit, effective: { value: null, source: null, locked_by: null }, saved_at: null, saved_by_name: null, ...change,
});
const inherited = policy({ effective: { value: lunch, source: ref(accounting, "Kế toán"), locked_by: null } });
const own = (group_id: string, name: string, change: Partial<GroupPolicy> = {}) => policy({
  version: 3, scan_schedule: { value: lunch, locked: false }, effective: { value: lunch, source: ref(group_id, name), locked_by: null },
  saved_at: savedAt, saved_by_name: "hoa", ...change,
});

type Reply = { status?: number; json: unknown } | "mất mạng";
type Sent = { method: string; path: string; body: Record<string, unknown> };
const problem = (status: number, code: string, counts: Record<string, number> = {}): Reply => ({ status, json: { code, message: "Fixture", request_id: "fixture", ...counts } });
const unavailable = problem(503, "TEMPORARILY_UNAVAILABLE");
const impact = (change: Partial<Impact> = {}): Impact => ({ groups: 2, machines: 42, unsupported_machines: 3, losses: [], losses_digest: null, ...change });
const outcome = (version: number, change: Partial<Impact> = {}): Reply => ({ json: { version, impact: impact(change) } });

// Mở Console với vai trò role. server là trạng thái của API giả, bài thử sửa trực tiếp được giữa chừng:
// - tree, policies, versions: thứ trả cho các lượt đọc. failing: đường dẫn đang lỗi, và câu trả lời thay thế.
// - write: trả lời một lượt ghi, kể cả dry_run. sent: các lượt ghi đã nhận. reads: đường dẫn các lượt đọc.
async function open(page: Page, { role = "administrator", tree = exampleTree(), policies = {}, versions = [], details = {} }: {
  role?: string;
  tree?: GroupTree;
  policies?: Record<string, GroupPolicy>;
  versions?: PolicyVersion[];
  details?: Record<number, { scan_schedule: Setting; previous_scan_schedule: Setting | null }>;
} = {}) {
  const server = {
    tree, versions, details,
    policies: { [rootGroupID]: policy(), [accounting]: own(accounting, "Kế toán"), [warehouse]: inherited, [people]: policy(), ...policies } as Record<string, GroupPolicy>,
    failing: new Map<string, Reply>(),
    write: (_: Sent): Reply => unavailable,
    sent: [] as Sent[],
    reads: [] as string[],
  };
  await page.route("**/api/v1/auth/session", (route) => route.fulfill({ json: {
    user_id: "aaf55c44-85fa-4e20-9ab0-69b04c48350a", username: "hoa", role, password_change_required: false, csrf_token: "a".repeat(43),
    idle_expires_at: "2027-01-01T00:00:00Z", absolute_expires_at: "2027-01-01T12:00:00Z",
  } }));
  await page.route("**/api/v1/auth/session/activity", (route) => route.fulfill({ status: 204 }));
  await page.route("**/api/v1/agent-groups**", (route) => route.fallback());
  await page.route(/\/api\/v1\/agent-groups/, (route) => {
    const request = route.request();
    const url = new URL(request.url());
    const path = url.pathname.replace("/api/v1/agent-groups", "");
    const answer = (reply: Reply) => reply === "mất mạng" ? route.abort()
      : route.fulfill(reply.json === null ? { status: 204 } : reply);
    if (request.method() !== "GET") {
      expect(request.headers()["x-csrf-token"]).toBe("a".repeat(43));
      const sent = { method: request.method(), path, body: request.postDataJSON() };
      server.sent.push(sent);
      return answer(server.write(sent));
    }
    server.reads.push(path + url.search);
    const failing = server.failing.get(path);
    if (failing) return answer(failing);
    if (path === "/tree") return answer({ json: server.tree });
    const [, groupID, , , version] = path.split("/");
    if (version) return answer({ json: { ...server.versions.find((item) => item.version === Number(version)), ...server.details[Number(version)] } });
    if (path.endsWith("/versions")) {
      const before = Number(url.searchParams.get("before_version") ?? Infinity), limit = Number(url.searchParams.get("limit"));
      const older = server.versions.filter((item) => item.version < before);
      return answer({ json: { items: older.slice(0, limit), has_more: older.length > limit } });
    }
    return answer({ json: server.policies[groupID!] });
  });
  return server;
}

const tree = (page: Page) => page.getByRole("navigation", { name: "Cây nhóm" });
const schedule = (page: Page) => page.getByRole("region", { name: "Lịch quét" });
const history = (page: Page) => page.getByRole("region", { name: "Lịch sử" });
const saveDialog = (page: Page, name = "Kế toán kho") => page.getByRole("dialog", { name: `Lưu lịch quét của ${name}?` });
const row = (page: Page, name: string) => tree(page).getByRole("listitem").filter({ has: page.getByRole("link", { name, exact: true }) }).last();

for (const role of ["administrator", "soc_analyst", "read_only"]) {
  test(`mục Nhóm trên thanh điều hướng mở được trang với vai trò ${role}`, async ({ page }) => {
    await open(page, { role });
    await page.goto("/groups/" + accounting);
    await page.getByRole("navigation", { name: "Điều hướng chính" }).getByRole("link", { name: "Nhóm" }).click();
    await expect(page).toHaveURL("/groups");
    await expect(page.getByRole("heading", { name: "Nhóm", level: 1 })).toBeFocused();
    await expect(page.getByRole("heading", { name: "Toàn tổ chức", level: 2 })).toBeVisible();
  });
}

test("Read-only thấy cây, tình trạng, lịch và nguồn, không có nút sửa nào", async ({ page }) => {
  const server = await open(page, { role: "read_only", versions: [
    { version: 1, created_at: savedAt, created_by_name: "hoa", origin: "save", restored_from: null, cause: null },
  ], details: { 1: { scan_schedule: inherit, previous_scan_schedule: { value: lunch, locked: false } } } });
  server.policies[warehouse] = { ...inherited, version: 2, saved_at: savedAt, saved_by_name: "hoa" };
  await page.goto("/groups/" + warehouse);

  // Tổng gồm nhóm con; mỗi con số dẫn sang trang Máy đã lọc.
  await expect(tree(page).getByRole("link", { name: "54 Máy ở Toàn tổ chức, gồm nhóm con" })).toHaveAttribute("href", `/machines?group_id=${rootGroupID}`);
  await expect(tree(page).getByRole("link", { name: "42 Máy ở Kế toán, gồm nhóm con" })).toBeVisible();
  await expect(tree(page).getByRole("link", { name: "2 lỗi ở Kế toán, gồm nhóm con" })).toHaveAttribute("href", `/machines?group_id=${accounting}&policy_state=failed`);
  await expect(tree(page).getByRole("link", { name: "1 chậm ở Kế toán, gồm nhóm con" })).toHaveAttribute("href", `/machines?group_id=${accounting}&policy_slow=true`);
  await expect(tree(page).getByRole("link", { name: /chậm ở Kế toán kho/ })).toHaveCount(0);
  await expect(tree(page).getByText("Policy riêng")).toHaveCount(1);
  await expect(tree(page).getByRole("link", { name: "Kế toán kho", exact: true })).toHaveAttribute("aria-current", "page");
  // Danh sách lồng: Kế toán kho nằm trong mục của Kế toán.
  await expect(row(page, "Kế toán kho").locator("xpath=ancestor::li[1]")).toContainText("Kế toán");

  await expect(page.getByRole("heading", { name: "Kế toán kho", level: 2 })).toBeVisible();
  await expect(schedule(page)).toContainText(`${lunchText}, theo giờ của từng Máy. Kế thừa từ Kế toán.`);
  await expect(schedule(page)).toContainText("Phiên bản 2, hoa lưu lúc");
  await history(page).getByRole("button", { name: /Bản 1/ }).click();
  await expect(history(page).getByText("Kế thừa nhóm cha")).toBeVisible();

  await expect(page.getByRole("main").getByRole("form")).toHaveCount(0);
  const buttons = await page.getByRole("main").getByRole("button").evaluateAll((nodes) => nodes.map((node) => node.getAttribute("aria-label") ?? node.textContent));
  expect(buttons.filter((name) => !/^(Làm mới|Nhóm con của|Bản 1)/.test(name ?? ""))).toEqual([]);
});

test("chọn nhóm trong cây đưa tiêu điểm tới tên nhóm; con số ở chi tiết dẫn sang trang Máy", async ({ page }) => {
  await open(page, { role: "soc_analyst" });
  await page.goto("/groups");
  await tree(page).getByRole("link", { name: "Kế toán", exact: true }).click();
  await expect(page).toHaveURL("/groups/" + accounting);
  await expect(page.getByRole("heading", { name: "Kế toán", level: 2 })).toBeFocused();
  await expect(page).toHaveTitle("Kế toán · EDR Server");
  await expect(schedule(page)).toContainText("Đặt riêng cho nhóm này.");
  const status = page.getByRole("region", { name: /Tình trạng áp dụng/ });
  await expect(status.getByRole("link", { name: "3 Máy agent chưa hỗ trợ" })).toHaveAttribute("href", `/machines?group_id=${accounting}&policy_state=unsupported`);
  await expect(status.getByRole("link", { name: "7 Máy đang chờ" })).toHaveAttribute("href", `/machines?group_id=${accounting}&policy_state=pending`);
  await expect(status.getByRole("link", { name: "1 Máy" })).toHaveAttribute("href", `/machines?group_id=${accounting}&policy_slow=true`);
});

test("mở thẳng địa chỉ một nhóm: cây tới sau thì tiêu điểm vẫn tới tên nhóm", async ({ page }) => {
  await open(page);
  let release = () => {};
  const held = new Promise<void>((resolve) => { release = resolve; });
  await page.route("**/api/v1/agent-groups/tree", async (route) => {
    await held;
    await route.fallback();
  });
  await page.goto("/groups/" + people);
  await expect(page.getByRole("heading", { name: "Nhóm", exact: true })).toBeFocused();
  release();
  await expect(page.getByRole("heading", { name: "Nhân sự" })).toBeFocused();
});

test("thu gọn một nhánh, rồi mở nhóm trong nhánh đó thì nhánh bung lại", async ({ page }) => {
  await open(page);
  await page.goto("/groups/" + warehouse);
  const toggle = tree(page).getByRole("button", { name: "Nhóm con của Kế toán" });
  await toggle.focus();
  await page.keyboard.press("Enter");
  await expect(toggle).toHaveAttribute("aria-expanded", "false");
  await expect(tree(page).getByRole("link", { name: "Kế toán kho", exact: true })).toHaveCount(0);
  await tree(page).getByRole("link", { name: "Nhân sự", exact: true }).click();
  await page.goBack();
  await expect(tree(page).getByRole("link", { name: "Kế toán kho", exact: true })).toBeVisible();
});

test("chỉ dùng bàn phím: bỏ qua cây, đặt lịch riêng, xem ảnh hưởng rồi lưu", async ({ page }) => {
  await page.clock.setFixedTime(new Date(now));
  const server = await open(page);
  const setting = { value: { mode: "quick", days: [1, 2, 3, 4, 5, 6], time: "12:30" }, locked: false };
  server.write = ({ body }) => {
    if (body.dry_run) return outcome(0);
    server.policies[warehouse] = policy({ version: 1, scan_schedule: setting as Setting, saved_at: savedAt, saved_by_name: "hoa",
      effective: { value: setting.value as never, source: ref(warehouse, "Kế toán kho"), locked_by: null } });
    server.versions = [{ version: 1, created_at: savedAt, created_by_name: "hoa", origin: "save", restored_from: null, cause: null }];
    return outcome(1);
  };
  await page.goto("/groups/" + warehouse);
  await tree(page).getByRole("link", { name: "Bỏ qua cây nhóm" }).focus();
  await page.keyboard.press("Enter");
  const press = async (key: string, times = 1) => { for (let i = 0; i < times; i++) await page.keyboard.press(key); };
  await page.getByRole("radio", { name: "Kế thừa nhóm cha" }).focus();
  await press("ArrowDown", 2);
  await expect(page.getByRole("radio", { name: "Đặt lịch riêng" })).toBeChecked();
  // Điền sẵn lịch đang kế thừa, nên chỉ cần thêm thứ Bảy.
  await expect(page.getByRole("radio", { name: "Quét nhanh" })).toBeChecked();
  await expect(page.getByLabel("Giờ quét")).toHaveValue("12:30");
  await press("Tab", 7);
  await expect(page.getByRole("checkbox", { name: "Thứ Bảy" })).toBeFocused();
  await press("Space");
  await page.getByRole("button", { name: "Lưu", exact: true }).focus();
  await press("Enter");

  const dialog = saveDialog(page);
  await expect(dialog).toContainText("Phần của nhóm này sẽ là: Quét nhanh, thứ Hai–thứ Bảy, 12:30.");
  await expect(dialog.getByRole("status")).toHaveText("2 nhóm, 42 Máy sẽ đổi lịch. 3 Máy có Agent chưa hỗ trợ nên không đổi.");
  await expect(dialog.getByRole("list")).toHaveCount(0);
  expect(server.sent).toHaveLength(1);
  await expect(dialog.getByRole("button", { name: "Huỷ" })).toBeFocused();
  await press("Tab");
  await press("Enter");

  await expect(dialog).toHaveCount(0);
  await expect(schedule(page).getByText("Đã lưu phiên bản 1.")).toBeFocused();
  await expect(schedule(page)).toContainText("Đặt riêng cho nhóm này.");
  await expect(schedule(page)).toContainText("Phiên bản 1, hoa lưu lúc 14:32.");
  await expect(history(page).getByRole("button", { name: /Bản 1 \(đang dùng\)/ })).toBeVisible();
  await expect(page.getByRole("button", { name: "Lưu", exact: true })).toBeDisabled();
  const body = { expected_version: 0, scan_schedule: setting, confirmed_losses: null };
  expect(server.sent).toEqual([true, false].map((dry_run) => ({ method: "PUT", path: `/${warehouse}/policy`, body: { ...body, dry_run } })));
});

test("bỏ lịch riêng để kế thừa lại, đặt không quét, và thôi giữa chừng", async ({ page }) => {
  const server = await open(page);
  server.write = () => outcome(3, { groups: 0, machines: 0, unsupported_machines: 0 });
  await page.goto("/groups/" + accounting);
  const save = page.getByRole("button", { name: "Lưu", exact: true });
  await expect(save).toBeDisabled();
  await page.getByRole("radio", { name: "Kế thừa nhóm cha" }).check();
  await save.click();
  await expect(saveDialog(page, "Kế toán").getByRole("status")).toHaveText("Không nhóm nào đổi lịch.");
  await page.keyboard.press("Escape");
  await expect(saveDialog(page, "Kế toán")).toHaveCount(0);
  await expect(save).toBeFocused();
  await expect(page.getByRole("radio", { name: "Kế thừa nhóm cha" })).toBeChecked();
  await page.getByRole("radio", { name: "Không quét theo lịch" }).check();
  await save.click();
  await expect(saveDialog(page, "Kế toán")).toContainText("Phần của nhóm này sẽ là: Không quét theo lịch.");
  expect(server.sent.map(({ body }) => [body.scan_schedule, body.dry_run])).toEqual([
    [{ value: null, locked: false }, true], [{ value: { mode: "off" }, locked: false }, true],
  ]);
});

test("nhóm gốc không có Kế thừa nhóm cha, và không đổi tên, dời, xoá được", async ({ page }) => {
  await open(page);
  await page.goto("/groups");
  await expect(schedule(page)).toContainText("Chưa đặt lịch.");
  await expect(schedule(page)).toContainText("Nhóm này chưa từng đặt gì riêng.");
  await expect(page.getByRole("radio", { name: "Kế thừa nhóm cha" })).toHaveCount(0);
  await expect(page.getByRole("radio", { name: "Chưa đặt lịch" })).toBeChecked();
  await expect(history(page)).toContainText("Chưa có thay đổi nào.");
  await expect(page.getByRole("button", { name: "Tạo nhóm con" })).toBeVisible();
  for (const name of ["Đổi tên", "Dời", "Xoá"]) await expect(page.getByRole("button", { name, exact: true })).toHaveCount(0);
});

test("đang sửa dở lịch mà bấm sang nhóm khác thì hỏi trước; chưa sửa gì thì đi luôn", async ({ page }) => {
  await open(page);
  await page.goto("/groups/" + accounting);
  await tree(page).getByRole("link", { name: "Nhân sự", exact: true }).click(); // Chưa sửa gì.
  await expect(page).toHaveURL("/groups/" + people);
  await tree(page).getByRole("link", { name: "Kế toán", exact: true }).click();

  const time = schedule(page).getByLabel("Giờ quét");
  await time.fill("08:15");
  const ask = page.getByRole("dialog", { name: "Bỏ phần lịch đang sửa?" });
  await tree(page).getByRole("link", { name: "Nhân sự", exact: true }).focus();
  await page.keyboard.press("Enter");
  await expect(ask).toContainText("Lịch quét của Kế toán chưa được lưu.");
  await ask.getByRole("button", { name: "Ở lại" }).click();
  await expect(page).toHaveURL("/groups/" + accounting);
  await expect(time).toHaveValue("08:15");

  await tree(page).getByRole("link", { name: "Nhân sự", exact: true }).click();
  await expect(ask).toBeVisible();
  await page.keyboard.press("Escape"); // Escape cũng là ở lại.
  await expect(ask).toHaveCount(0);
  await expect(time).toHaveValue("08:15");
  await tree(page).getByRole("link", { name: "Nhân sự", exact: true }).click();
  await ask.getByRole("button", { name: "Bỏ và đi tiếp" }).click();
  await expect(page).toHaveURL("/groups/" + people);
  await expect(page.getByRole("heading", { name: "Nhân sự" })).toBeFocused();
});

test("đang sửa dở lịch mà bấm thanh điều hướng, menu tài khoản hay Tạo nhóm con thì cũng hỏi trước", async ({ page }) => {
  const server = await open(page);
  const created = id(20);
  server.write = ({ body }) => {
    server.tree = { ...server.tree, groups: [...server.tree.groups, group(created, String(body.name), accounting, 0)] };
    server.policies[created] = inherited;
    return { status: 201, json: { group_id: created, name: body.name } };
  };
  await page.goto("/groups/" + accounting);
  const time = schedule(page).getByLabel("Giờ quét");
  await time.fill("08:15");
  const ask = page.getByRole("dialog", { name: "Bỏ phần lịch đang sửa?" });
  const stay = async () => {
    await expect(ask).toBeVisible();
    await ask.getByRole("button", { name: "Ở lại" }).click();
    await expect(ask).toHaveCount(0);
    await expect(page).toHaveURL("/groups/" + accounting);
    await expect(time).toHaveValue("08:15");
  };
  const navigation = page.getByRole("navigation", { name: "Điều hướng chính" });
  await navigation.getByRole("link", { name: "Nhóm" }).click();
  await stay();
  await navigation.getByRole("link", { name: "Máy", exact: true }).focus();
  await page.keyboard.press("Enter");
  await stay();
  await page.getByRole("button", { name: /^Tài khoản/ }).focus();
  await page.keyboard.press("Enter");
  await expect(page.getByRole("menuitem", { name: "Đổi mật khẩu" })).toBeFocused();
  await page.keyboard.press("Enter");
  await stay();

  // Tạo xong là trang tự sang nhóm mới, nên phải hỏi trước khi mở hộp. Thôi giữa chừng thì phần đang nhập còn nguyên.
  const create = page.getByRole("button", { name: "Tạo nhóm con" });
  await create.click();
  await expect(ask).toContainText("Tạo xong thì trang mở nhóm mới");
  await stay();
  await expect(create).toBeFocused();
  await create.click();
  await ask.getByRole("button", { name: "Bỏ và đi tiếp" }).click();
  const dialog = page.getByRole("dialog", { name: "Tạo nhóm trong Kế toán" });
  await dialog.getByRole("button", { name: "Huỷ" }).click();
  await expect(time).toHaveValue("08:15");
  await create.click();
  await ask.getByRole("button", { name: "Bỏ và đi tiếp" }).click();
  await dialog.getByLabel("Tên nhóm").fill("Kế toán thuế");
  await page.keyboard.press("Enter");
  await expect(page).toHaveURL("/groups/" + created);
  await expect(page.getByRole("heading", { name: "Kế toán thuế", level: 2 })).toBeFocused();

  // Sang nhóm mới rồi thì không còn gì chưa lưu.
  await navigation.getByRole("link", { name: "Máy", exact: true }).click();
  await expect(page).toHaveURL("/machines");
});

test("lịch riêng thiếu ngày hoặc giờ thì báo ở đúng ô và chưa gửi gì", async ({ page }) => {
  const server = await open(page);
  await page.goto("/groups/" + accounting);
  for (const name of ["Thứ Hai", "Thứ Ba", "Thứ Tư", "Thứ Năm", "Thứ Sáu"]) await page.getByRole("checkbox", { name }).uncheck();
  await page.getByLabel("Giờ quét").fill("");
  await page.getByRole("button", { name: "Lưu", exact: true }).click();
  await expect(page.getByRole("group", { name: "Ngày trong tuần" })).toHaveAccessibleDescription("Chọn ít nhất một ngày.");
  await expect(page.getByLabel("Giờ quét")).toHaveAccessibleDescription(/Nhập giờ quét\./);
  await expect(page.getByRole("dialog")).toHaveCount(0);
  expect(server.sent).toEqual([]);
});

const twoLosses = impact({ groups: 4, machines: 54, losses_digest: digest("a"), losses: [
  { group_id: accounting, name: "Kế toán", scan_schedule: { value: lunch, locked: false } },
  { group_id: people, name: "Nhân sự", scan_schedule: { value: { mode: "off" }, locked: true } },
] });

test("khoá ở nhóm gốc liệt kê nhóm mất giá trị; danh sách đổi giữa chừng thì hiện danh sách mới và hỏi lại", async ({ page }) => {
  const server = await open(page);
  let current = twoLosses;
  server.write = ({ body }) => {
    if (body.dry_run) return { json: { version: 0, impact: current } };
    if (body.confirmed_losses !== current.losses_digest) return problem(409, "POLICY_IMPACT_CHANGED");
    server.policies[rootGroupID] = policy({ version: 1, scan_schedule: { value: sunday, locked: true }, effective: { value: sunday, source: root, locked_by: root }, saved_at: savedAt, saved_by_name: "hoa" });
    return { json: { version: 1, impact: current } };
  };
  await page.goto("/groups");
  await page.getByRole("radio", { name: "Đặt lịch riêng" }).check();
  await page.getByRole("radio", { name: "Quét toàn bộ" }).check();
  for (const name of ["Thứ Hai", "Thứ Ba", "Thứ Tư", "Thứ Năm", "Thứ Sáu"]) await page.getByRole("checkbox", { name }).uncheck();
  await page.getByRole("checkbox", { name: "Chủ nhật" }).check();
  await page.getByLabel("Giờ quét").fill("02:00");
  await page.getByRole("checkbox", { name: "Khoá cho các nhóm bên dưới" }).check();
  await page.getByRole("button", { name: "Lưu", exact: true }).click();

  const dialog = saveDialog(page, "Toàn tổ chức");
  const losses = dialog.getByRole("list", { name: "Nhóm mất giá trị riêng" }).getByRole("listitem");
  await expect(dialog).toContainText("Quét toàn bộ, Chủ nhật, 02:00, khoá cho các nhóm bên dưới.");
  await expect(losses).toHaveText([
    "Kế toán sẽ mất lịch riêng: quét nhanh, thứ Hai–thứ Sáu, 12:30", "Nhân sự sẽ mất khoá riêng và lịch riêng: không quét theo lịch",
  ]);

  // Có người vừa đặt lịch cho Kế toán kho.
  current = { ...twoLosses, losses_digest: digest("b"), losses: [...twoLosses.losses, { group_id: warehouse, name: "Kế toán kho", scan_schedule: { value: sunday, locked: false } }] };
  await dialog.getByRole("button", { name: "Lưu" }).click();
  await expect(dialog.getByRole("alert")).toHaveText("Danh sách nhóm mất giá trị riêng vừa đổi, chưa lưu gì. Xem lại rồi xác nhận.");
  await expect(losses).toHaveCount(3);
  await dialog.getByRole("button", { name: "Lưu" }).click();
  await expect(dialog).toHaveCount(0);
  await expect(schedule(page)).toContainText("Nhóm này đang khoá lịch quét cho các nhóm bên dưới.");
  expect(server.sent.map(({ body }) => [body.dry_run, body.confirmed_losses])).toEqual([
    [true, null], [false, digest("a")], [true, null], [false, digest("b")],
  ]);
});

test("nhóm chưa có lịch riêng cũng khoá được, giữ lịch đang kế thừa", async ({ page }) => {
  const server = await open(page);
  server.write = () => outcome(0, { groups: 0, machines: 0, unsupported_machines: 0 });
  await page.goto("/groups/" + warehouse);
  await page.getByRole("checkbox", { name: "Khoá cho các nhóm bên dưới" }).check();
  await page.getByRole("button", { name: "Lưu", exact: true }).click();
  await expect(saveDialog(page).getByRole("status")).toHaveText("Không nhóm nào đổi lịch.");
  await expect(saveDialog(page).getByRole("list")).toHaveCount(0);
  expect(server.sent[0]!.body.scan_schedule).toEqual({ value: null, locked: true });
});

test("nhóm phía trên đang khoá thì phần sửa tắt và nói nhóm nào khoá", async ({ page }) => {
  await open(page, { policies: { [warehouse]: policy({ effective: { value: sunday, source: root, locked_by: root } }) } });
  await page.goto("/groups/" + warehouse);
  await expect(schedule(page)).toContainText("Quét toàn bộ, Chủ nhật, 02:00, theo giờ của từng Máy. Kế thừa từ Toàn tổ chức.");
  await expect(schedule(page).getByRole("group", { name: "Lịch của riêng nhóm này" })).toHaveAccessibleDescription("Toàn tổ chức đang khoá lịch quét.");
  await expect(page.getByRole("radio", { name: "Đặt lịch riêng" })).toBeDisabled();
  await expect(page.getByRole("button", { name: "Lưu", exact: true })).toBeDisabled();
});

test("người giới hạn nhóm: nguồn ngoài phạm vi không lộ tên, Administrator không có nút sửa", async ({ page }) => {
  await open(page, {
    tree: { deleted: [], groups: [{ ...group(warehouse, "Kế toán kho", null, 4) }] },
    policies: { [warehouse]: policy({ effective: { value: lunch, source: outside, locked_by: outside } }) },
  });
  await page.goto("/groups");
  await expect(schedule(page)).toContainText("Kế thừa từ một nhóm phía trên ngoài phạm vi của bạn.");
  await expect(schedule(page)).toContainText("Một nhóm phía trên ngoài phạm vi của bạn đang khoá lịch quét.");
  await expect(page.getByRole("button", { name: /Tạo nhóm|Đổi tên|Dời|Xoá|Lưu/ })).toHaveCount(0);
});

test("hai người cùng sửa: nói ai lưu lúc nào, giữ phần đang nhập, xem bản mới rồi sửa tiếp", async ({ page }) => {
  await page.clock.setFixedTime(new Date(now));
  const server = await open(page);
  server.write = ({ body }) => {
    if (body.expected_version === 4) return outcome(4);
    server.policies[accounting] = own(accounting, "Kế toán", { version: 4, scan_schedule: { value: sunday, locked: false }, effective: { value: sunday, source: ref(accounting, "Kế toán"), locked_by: null }, saved_by_name: "lan" });
    return problem(409, "POLICY_VERSION_CONFLICT");
  };
  await page.goto("/groups/" + accounting);
  await page.getByLabel("Giờ quét").fill("13:15");
  await page.getByRole("button", { name: "Lưu", exact: true }).click();
  await expect(schedule(page).getByRole("alert")).toHaveText("lan vừa lưu phiên bản 4 lúc 14:32. Thay đổi của bạn chưa được lưu.");
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await expect(page.getByLabel("Giờ quét")).toHaveValue("13:15");
  await expect(page.getByRole("checkbox", { name: "Thứ Hai" })).toBeChecked();

  await page.getByRole("button", { name: "Xem bản mới" }).click();
  await expect(schedule(page).getByText("Đang hiện phiên bản 4, lan lưu lúc 14:32.")).toBeFocused();
  await expect(schedule(page).getByRole("alert")).toHaveCount(0);
  await expect(page.getByLabel("Giờ quét")).toHaveValue("02:00");
  await page.getByLabel("Giờ quét").fill("03:00");
  await page.getByRole("button", { name: "Lưu", exact: true }).click();
  await expect(saveDialog(page, "Kế toán").getByRole("status")).toContainText("2 nhóm");
  expect(server.sent.map(({ body }) => body.expected_version)).toEqual([3, 4]);
});

test("đọc lại lỗi thì Xem bản mới giữ phần đang nhập, và lịch sử không gán nhầm người hay phiên bản", async ({ page }) => {
  await page.clock.setFixedTime(new Date(now));
  const server = await open(page, { versions, details: versionDetails });
  server.write = () => {
    server.policies[accounting] = own(accounting, "Kế toán", { version: 4, scan_schedule: { value: sunday, locked: false }, saved_by_name: "lan" });
    return problem(409, "POLICY_VERSION_CONFLICT");
  };
  await page.goto("/groups/" + accounting);
  await page.getByLabel("Giờ quét").fill("13:15");
  await page.getByRole("button", { name: "Lưu", exact: true }).click();
  await expect(schedule(page).getByRole("alert")).toContainText("lan vừa lưu phiên bản 4");
  server.failing.set(`/${accounting}/policy`, unavailable);
  await page.getByRole("button", { name: "Xem bản mới" }).click();
  await expect(schedule(page).getByText("Chưa đọc được bản mới. Phần đang nhập vẫn còn nguyên.")).toBeFocused();
  await expect(page.getByLabel("Giờ quét")).toHaveValue("13:15");
  server.failing.clear();
  await page.getByRole("button", { name: "Xem bản mới" }).click();
  await expect(schedule(page).getByText("Đang hiện phiên bản 4, lan lưu lúc 14:32.")).toBeFocused();

  await history(page).getByRole("button", { name: /^Bản 2/ }).click();
  server.write = () => {
    server.failing.set(`/${accounting}/policy`, unavailable);
    return problem(409, "POLICY_VERSION_CONFLICT");
  };
  await page.getByRole("button", { name: "Quay về bản này" }).click();
  await expect(history(page).getByRole("alert")).toHaveText("Nhóm vừa có phiên bản mới nhưng chưa đọc được. Bấm Làm mới để xem bản đang dùng rồi hãy quay về.");
});

test("bản mới của người khác tới lúc trang tự làm mới: chưa sửa gì thì theo bản mới, đang sửa thì hỏi", async ({ page }) => {
  await page.clock.install({ time: new Date(now) });
  const server = await open(page);
  await page.goto("/groups/" + accounting);
  await expect(page.getByLabel("Giờ quét")).toHaveValue("12:30");
  const next = (version: number, time: string) => {
    const value = { ...lunch, time };
    server.policies[accounting] = own(accounting, "Kế toán", { version, scan_schedule: { value, locked: false }, effective: { value, source: ref(accounting, "Kế toán"), locked_by: null }, saved_by_name: "lan" });
  };
  next(4, "11:00");
  await page.clock.runFor(30_000);
  await expect(page.getByLabel("Giờ quét")).toHaveValue("11:00");
  await expect(schedule(page).getByRole("alert")).toHaveCount(0);
  await page.getByLabel("Giờ quét").fill("13:15");
  next(5, "10:00");
  await page.clock.runFor(30_000);
  await expect(schedule(page).getByRole("alert")).toContainText("lan vừa lưu phiên bản 5");
  await expect(page.getByLabel("Giờ quét")).toHaveValue("13:15");
  expect(server.sent).toEqual([]);
});

test("nhóm cha đổi lịch mà phiên bản của nhóm giữ nguyên: chưa sửa gì thì biểu mẫu điền sẵn lịch kế thừa mới", async ({ page }) => {
  await page.clock.install({ time: new Date(now) });
  const server = await open(page);
  await page.goto("/groups/" + warehouse);
  await expect(schedule(page)).toContainText(lunchText);
  const fromParent = (time: string) => {
    server.policies[warehouse] = policy({ effective: { value: { ...lunch, time }, source: ref(accounting, "Kế toán"), locked_by: null } });
  };
  fromParent("09:45");
  await page.clock.runFor(30_000);
  await expect(schedule(page)).toContainText("09:45");
  await page.getByRole("radio", { name: "Đặt lịch riêng" }).check();
  await expect(page.getByLabel("Giờ quét")).toHaveValue("09:45");
  // Đang sửa thì lịch của nhóm cha đổi cũng không đụng tới phần đang nhập, và không phải là có người lưu nhóm này.
  fromParent("10:10");
  await page.clock.runFor(30_000);
  await expect(schedule(page)).toContainText("10:10");
  await expect(page.getByLabel("Giờ quét")).toHaveValue("09:45");
  await expect(schedule(page).getByRole("alert")).toHaveCount(0);
});

test("lưu xong mà đọc lại lỗi: phần vừa lưu không bị coi là chưa lưu, đọc được thì theo bản của server", async ({ page }) => {
  await page.clock.setFixedTime(new Date(now));
  const server = await open(page);
  server.write = ({ body }) => {
    if (body.dry_run) return outcome(3);
    const { value } = body.scan_schedule as Setting;
    server.policies[accounting] = own(accounting, "Kế toán", { version: 4, scan_schedule: { value, locked: false }, effective: { value, source: ref(accounting, "Kế toán"), locked_by: null } });
    server.failing.set(`/${accounting}/policy`, unavailable);
    return outcome(4);
  };
  await page.goto("/groups/" + accounting);
  await page.getByLabel("Giờ quét").fill("13:15");
  await page.getByRole("button", { name: "Lưu", exact: true }).click();
  await saveDialog(page, "Kế toán").getByRole("button", { name: "Lưu" }).click();
  await expect(schedule(page).getByText("Đã lưu phiên bản 4.")).toBeFocused();
  await expect(page.getByRole("alert")).toContainText("Lịch bên dưới là lần đọc trước.");
  await expect(page.getByLabel("Giờ quét")).toHaveValue("13:15");
  await expect(page.getByRole("button", { name: "Lưu", exact: true })).toBeDisabled();
  server.failing.clear();
  await page.getByRole("button", { name: "Thử lại lịch quét" }).click();
  await expect(schedule(page)).toContainText("Phiên bản 4, hoa lưu lúc 14:32.");
  await expect(page.getByLabel("Giờ quét")).toHaveValue("13:15");
  await tree(page).getByRole("link", { name: "Nhân sự", exact: true }).click();
  await expect(page).toHaveURL("/groups/" + people); // Không hỏi gì.
});

test("tên tab theo nhóm đang xem khi cây tới sau và khi nhóm đổi tên; lời báo cũ không hiện lại khi quay về", async ({ page }) => {
  const server = await open(page);
  let release = () => {};
  const held = new Promise<void>((resolve) => { release = resolve; });
  await page.route("**/api/v1/agent-groups/tree", async (route) => {
    await held;
    await route.fallback();
  });
  server.write = ({ body }) => {
    server.tree = { ...server.tree, groups: server.tree.groups.map((item) => item.group_id === people ? { ...item, name: String(body.name), revision: 2 } : item) };
    return { json: {} };
  };
  await page.goto("/groups/" + people);
  await expect(page).toHaveTitle("Nhóm · EDR Server");
  release();
  await expect(page).toHaveTitle("Nhân sự · EDR Server");
  await page.getByRole("button", { name: "Đổi tên" }).click();
  await page.getByRole("dialog").getByRole("textbox", { name: "Tên nhóm" }).fill("Hành chính");
  await page.keyboard.press("Enter");
  const notice = page.getByText("Đã đổi tên nhóm thành Hành chính.");
  await expect(notice).toBeFocused();
  await expect(page).toHaveTitle("Hành chính · EDR Server");
  await tree(page).getByRole("link", { name: "Kế toán", exact: true }).click();
  await expect(page).toHaveTitle("Kế toán · EDR Server");
  await tree(page).getByRole("link", { name: "Hành chính", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Hành chính", level: 2 })).toBeFocused();
  await expect(notice).toHaveCount(0);
  await page.getByRole("navigation", { name: "Điều hướng chính" }).getByRole("link", { name: "Nhóm" }).click();
  await expect(page).toHaveTitle("Nhóm · EDR Server");
});

// Nút vừa bấm bị khoá hoặc biến mất thì trình duyệt bỏ tiêu điểm về đầu trang, người dùng bàn phím phải đi lại từ đầu.
test("nút vừa bấm biến mất hay bị khoá thì tiêu điểm về vùng chứa nó", async ({ page }) => {
  const many = Array.from({ length: 25 }, (_, index): PolicyVersion => ({ ...versions[2]!, version: 25 - index }));
  const server = await open(page, { versions: many, policies: { [accounting]: own(accounting, "Kế toán", { version: 25 }) } });
  server.failing.set("/tree", unavailable).set(`/${accounting}/policy`, unavailable);
  const press = async (name: string, within: Page | Locator = page) => {
    await within.getByRole("button", { name, exact: true }).focus();
    await page.keyboard.press("Enter");
  };
  await page.goto("/groups/" + accounting);
  await expect(page.getByRole("alert")).toBeVisible();
  server.failing.delete("/tree");
  await press("Thử lại");
  const title = page.getByRole("heading", { name: "Kế toán", level: 2 });
  await expect(title).toBeFocused();
  await expect(page.getByRole("button", { name: "Thử lại lịch quét" })).toBeVisible();
  server.failing.clear();
  await press("Thử lại lịch quét");
  await expect(schedule(page)).toBeVisible();
  await expect(title).toBeFocused();
  await press("Tải thêm");
  await expect(history(page).getByRole("button", { name: /^Bản/ })).toHaveCount(25);
  await expect(history(page)).toBeFocused();

  let previews = 0;
  server.write = () => {
    if (++previews === 1) return unavailable;
    if (previews === 2) return outcome(25);
    server.policies[accounting] = own(accounting, "Kế toán", { version: 25, effective: { value: sunday, source: root, locked_by: root } });
    return problem(409, "POLICY_SECTION_LOCKED");
  };
  await page.getByLabel("Giờ quét").fill("13:15");
  await press("Lưu");
  const dialog = saveDialog(page, "Kế toán");
  await expect(dialog.getByRole("alert")).toBeVisible();
  await press("Thử lại", dialog);
  await expect(dialog.getByRole("status")).toContainText("2 nhóm");
  await expect(dialog).toBeFocused();
  await press("Lưu", dialog);
  await expect(dialog).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Lưu", exact: true })).toBeDisabled();
  // Tiêu điểm ở lời giải thích; Tab kế tiếp là nút Xem bản mới.
  await page.keyboard.press("Tab");
  await expect(page.getByRole("button", { name: "Xem bản mới" })).toBeFocused();
});

test("tên nhóm dài viết liền không làm trang hay hộp thoại tràn ngang", async ({ page }) => {
  const long = "Ke_toan_".repeat(24);
  const groups = exampleTree().groups.map((item) => item.group_id === accounting ? { ...item, name: long } : item);
  const locked = ref(accounting, long);
  const server = await open(page, { tree: { groups, deleted: [{ ...deletedGroups[0]!, name: long }] }, policies: {
    [accounting]: own(accounting, long), [warehouse]: policy({ effective: { value: lunch, source: locked, locked_by: locked } }),
  } });
  await page.setViewportSize({ width: 390, height: 800 });
  const fits = (selector: string) => page.locator(selector).last().evaluate((node) => node.scrollWidth <= node.clientWidth);
  await page.goto("/groups/" + warehouse);
  await expect(schedule(page)).toContainText("đang khoá lịch quét.");
  expect(await fits("html"), "trang có nguồn và nhóm đang khoá").toBe(true);
  await page.goto("/groups/" + accounting);
  for (const name of ["Tạo nhóm con", "Đổi tên", "Dời", "Xoá"]) {
    await page.getByRole("button", { name, exact: true }).click();
    expect(await fits("dialog"), `hộp ${name}`).toBe(true);
    await page.keyboard.press("Escape");
    await expect(page.getByRole("dialog")).toHaveCount(0);
  }
  server.write = () => ({ json: {} });
  await page.getByRole("button", { name: "Đổi tên" }).click();
  await page.keyboard.press("Enter");
  await expect(page.getByText(`Đã đổi tên nhóm thành ${long}.`)).toBeFocused();
  expect(await fits("html"), "trang của nhóm tên dài, có lời báo").toBe(true);
  await page.getByLabel("Giờ quét").fill("13:15");
  await page.getByRole("button", { name: "Tạo nhóm con" }).click();
  expect(await fits("dialog"), "hộp hỏi khi rời").toBe(true);
  await page.goto("/groups/" + oldStore);
  await expect(page.getByText(/đã bị xoá lúc/)).toBeVisible();
  expect(await fits("html"), "trang của nhóm đã xoá").toBe(true);
});

test("lưu gặp 503 thì thử lại được; lần trước thật ra đã lưu thì nhận ra đúng nội dung của mình", async ({ page }) => {
  await page.clock.setFixedTime(new Date(now));
  const server = await open(page);
  let previews = 0;
  server.write = ({ body }) => {
    if (body.dry_run) return ++previews === 1 ? unavailable : outcome(3);
    if (server.policies[accounting]!.version === 4) return problem(409, "POLICY_VERSION_CONFLICT");
    const { value } = body.scan_schedule as Setting;
    server.policies[accounting] = own(accounting, "Kế toán", { version: 4, scan_schedule: { value, locked: false }, effective: { value, source: ref(accounting, "Kế toán"), locked_by: null } });
    return "mất mạng";
  };
  await page.goto("/groups/" + accounting);
  await page.getByLabel("Giờ quét").fill("13:15");
  await page.getByRole("button", { name: "Lưu", exact: true }).click();
  const dialog = saveDialog(page, "Kế toán");
  await expect(dialog.getByRole("alert")).toHaveText("Chưa tính được ảnh hưởng, chưa lưu gì. Vui lòng thử lại.");
  await dialog.getByRole("button", { name: "Thử lại" }).click();
  await expect(dialog.getByRole("status")).toContainText("2 nhóm, 42 Máy");
  await dialog.getByRole("button", { name: "Lưu" }).click();
  await expect(dialog.getByRole("alert")).toHaveText("Chưa biết thay đổi đã được lưu hay chưa. Thử lại sẽ không lưu hai lần.");
  await dialog.getByRole("button", { name: "Thử lại" }).click();
  await expect(dialog).toHaveCount(0);
  await expect(schedule(page).getByText("Nhóm đã có đúng nội dung này ở phiên bản 4, hoa lưu lúc 14:32.")).toBeFocused();
  await expect(schedule(page).getByRole("alert")).toHaveCount(0);
});

test("nhóm phía trên vừa khoá lúc đang sửa: nói nhóm nào khoá và phần chưa lưu", async ({ page }) => {
  const server = await open(page);
  server.write = () => {
    server.policies[warehouse] = policy({ effective: { value: sunday, source: root, locked_by: root } });
    return problem(409, "POLICY_SECTION_LOCKED");
  };
  await page.goto("/groups/" + warehouse);
  await page.getByRole("radio", { name: "Không quét theo lịch" }).check();
  await page.getByRole("button", { name: "Lưu", exact: true }).click();
  await expect(schedule(page).getByRole("alert")).toHaveText("Lịch quét vừa bị nhóm phía trên khoá. Thay đổi của bạn chưa được lưu.");
  await expect(schedule(page)).toContainText("Toàn tổ chức đang khoá lịch quét.");
  await page.getByRole("button", { name: "Xem bản mới" }).click();
  await expect(schedule(page).getByRole("alert")).toHaveCount(0);
  await expect(page.getByRole("radio", { name: "Kế thừa nhóm cha" })).toBeChecked();
});

const versions: PolicyVersion[] = [
  { version: 3, created_at: savedAt, created_by_name: "hoa", origin: "restore", restored_from: 1, cause: null },
  { version: 2, created_at: "2026-12-27T03:05:00Z", created_by_name: "lan", origin: "parent_lock", restored_from: null, cause: root },
  { version: 1, created_at: "2026-12-26T03:05:00Z", created_by_name: "hoa", origin: "save", restored_from: null, cause: null },
];
const versionDetails = {
  3: { scan_schedule: { value: lunch, locked: false }, previous_scan_schedule: inherit },
  2: { scan_schedule: inherit, previous_scan_schedule: { value: lunch, locked: false } },
  1: { scan_schedule: { value: lunch, locked: false }, previous_scan_schedule: null },
};

test("lịch sử nói ai, lúc nào, vì sao, trước và sau; quay về có bước xác nhận", async ({ page }) => {
  await page.clock.setFixedTime(new Date(now));
  const server = await open(page, { versions, details: versionDetails });
  server.write = ({ body }) => {
    if (body.dry_run) return outcome(3, { unsupported_machines: 0 });
    server.policies[accounting] = policy({ version: 4, effective: { value: null, source: null, locked_by: null }, saved_at: savedAt, saved_by_name: "hoa" });
    server.versions = [{ version: 4, created_at: savedAt, created_by_name: "hoa", origin: "restore", restored_from: 2, cause: null }, ...versions];
    return outcome(4);
  };
  await page.goto("/groups/" + accounting);
  const rows = history(page).getByRole("list", { name: "Các phiên bản, mới nhất trước" }).getByRole("button", { name: /^Bản/ });
  await expect(rows).toHaveText([/Bản 3 \(đang dùng\): Quay về bản 1hoa, 14:32$/, /Bản 2: Bị xoá vì Toàn tổ chức khoálan, 10:05 27\/12\/2026$/, /Bản 1: Sửa lịch quéthoa, 10:05 26\/12\/2026$/]);

  await rows.nth(0).click();
  await expect(rows.nth(0)).toHaveAttribute("aria-expanded", "true");
  await expect(history(page).getByRole("definition")).toHaveText(["Kế thừa nhóm cha", lunchText]);
  await expect(page.getByRole("button", { name: "Quay về bản này" })).toHaveCount(0); // Đang dùng rồi.
  await rows.nth(1).click();
  await expect(history(page).getByRole("definition")).toHaveText([lunchText, "Kế thừa nhóm cha"]);
  await page.getByRole("button", { name: "Quay về bản này" }).click();
  const dialog = page.getByRole("dialog", { name: "Quay về bản 2?" });
  await expect(dialog).toContainText("Phần của nhóm này sẽ là: Kế thừa nhóm cha.");
  await expect(dialog.getByRole("status")).toHaveText("2 nhóm, 42 Máy sẽ đổi lịch.");
  await dialog.getByRole("button", { name: "Quay về" }).click();
  await expect(history(page).getByText("Đã quay về bản 2, lưu thành phiên bản 4.")).toBeFocused();
  await expect(rows).toHaveCount(4);
  await expect(rows.first()).toContainText("Bản 4 (đang dùng): Quay về bản 2");
  expect(server.sent).toEqual([true, false].map((dry_run) => ({ method: "POST", path: `/${accounting}/policy/versions/2/restore`, body: { expected_version: 3, dry_run, confirmed_losses: null } })));
});

test("quay về bị từ chối khi có người vừa lưu, hoặc nhóm phía trên đang khoá", async ({ page }) => {
  await page.clock.setFixedTime(new Date(now));
  const server = await open(page, { versions, details: versionDetails });
  await page.goto("/groups/" + accounting);
  const restore = async () => {
    await history(page).getByRole("button", { name: /^Bản 1/ }).click();
    await page.getByRole("button", { name: "Quay về bản này" }).click();
  };
  server.write = () => problem(409, "POLICY_SECTION_LOCKED");
  await restore();
  await expect(history(page).getByRole("alert")).toHaveText("Nhóm phía trên đang khoá lịch quét. Chưa quay về bản nào.");
  server.write = () => {
    server.policies[accounting] = own(accounting, "Kế toán", { version: 5, scan_schedule: { value: sunday, locked: false }, saved_by_name: "lan" });
    return problem(409, "POLICY_VERSION_CONFLICT");
  };
  await page.getByRole("button", { name: "Quay về bản này" }).click();
  await expect(history(page).getByRole("alert")).toHaveText("lan vừa lưu phiên bản 5 lúc 14:32. Chưa quay về bản nào.");
  server.write = () => problem(404, "NOT_FOUND");
  await page.getByRole("button", { name: "Quay về bản này" }).click();
  await expect(history(page).getByRole("alert")).toHaveText("Phiên bản này không còn. Lịch sử chỉ giữ 365 ngày.");
});

// LLD 9.3 mục 27.1: server đã commit mà câu trả lời bị mất, nên lần gửi lại bị từ chối vì chính thay đổi của mình.
test("tạo nhóm mà mất câu trả lời rồi gửi lại: nhận ra nhóm vừa tạo; trùng tên thật thì vẫn báo trùng", async ({ page }) => {
  const server = await open(page);
  const created = id(20);
  await page.goto("/groups/" + accounting);
  await page.getByRole("button", { name: "Tạo nhóm con" }).click();
  const dialog = page.getByRole("dialog", { name: "Tạo nhóm trong Kế toán" });
  // Trùng tên ngay từ lần đầu là nhóm của người khác, kể cả khi nó nằm đúng chỗ này.
  server.write = () => problem(409, "GROUP_NAME_CONFLICT");
  await dialog.getByLabel("Tên nhóm").fill("Kế toán kho");
  await dialog.getByRole("button", { name: "Tạo nhóm" }).click();
  await expect(dialog.getByLabel("Tên nhóm")).toHaveAccessibleDescription("Tên này đang dùng ở nhóm khác.");

  server.write = ({ body }) => {
    server.tree = { ...server.tree, groups: [...server.tree.groups, group(created, String(body.name), accounting, 0)] };
    server.policies[created] = inherited;
    server.write = () => problem(409, "GROUP_NAME_CONFLICT");
    return "mất mạng";
  };
  await dialog.getByLabel("Tên nhóm").fill("Kế toán thuế");
  await dialog.getByRole("button", { name: "Tạo nhóm" }).click();
  await expect(dialog.getByRole("alert")).toHaveText("Chưa biết thay đổi đã được lưu hay chưa. Thử lại sẽ không lưu hai lần.");
  await dialog.getByRole("button", { name: "Tạo nhóm" }).click();
  await expect(page).toHaveURL("/groups/" + created);
  await expect(page.getByText("Đã tạo nhóm Kế toán thuế.")).toBeVisible();
});

test("mất câu trả lời rồi thử lại: quay về, đổi tên và dời đã xong từ lần trước thì nhận là xong", async ({ page }) => {
  await page.clock.setFixedTime(new Date(now));
  const server = await open(page, { versions, details: versionDetails });
  const unknown = "Chưa biết thay đổi đã được lưu hay chưa. Thử lại sẽ không lưu hai lần.";
  server.write = ({ body }) => {
    if (body.dry_run) return outcome(3);
    if (server.policies[accounting]!.version === 4) return problem(409, "POLICY_VERSION_CONFLICT");
    server.policies[accounting] = policy({ version: 4, saved_at: savedAt, saved_by_name: "hoa" });
    return "mất mạng";
  };
  await page.goto("/groups/" + accounting);
  await history(page).getByRole("button", { name: /^Bản 2/ }).click();
  await page.getByRole("button", { name: "Quay về bản này" }).click();
  const restore = page.getByRole("dialog", { name: "Quay về bản 2?" });
  await restore.getByRole("button", { name: "Quay về" }).click();
  await expect(restore.getByRole("alert")).toHaveText(unknown);
  await restore.getByRole("button", { name: "Thử lại" }).click();
  await expect(history(page).getByText("Nhóm đã có đúng nội dung này ở phiên bản 4, hoa lưu lúc 14:32.")).toBeFocused();
  await expect(history(page).getByRole("alert")).toHaveCount(0);

  // Đổi tên và dời nhận ra nhau bằng revision của nhóm.
  const change = (edit: Partial<GroupNode>) => {
    server.tree = { ...server.tree, groups: server.tree.groups.map((item) => item.group_id === people ? { ...item, ...edit, revision: item.revision + 1 } : item) };
  };
  server.write = ({ path, body }) => {
    if (body.dry_run) return { json: { group: null, impact: impact() } };
    if (body.expected_revision !== server.tree.groups.find((item) => item.group_id === people)!.revision) return problem(409, "GROUP_CHANGED");
    change(path.endsWith("/rename") ? { name: String(body.name) } : { parent_id: String(body.new_parent_id) });
    return "mất mạng";
  };
  await tree(page).getByRole("link", { name: "Nhân sự", exact: true }).click();
  await page.getByRole("button", { name: "Đổi tên" }).click();
  const rename = page.getByRole("dialog", { name: "Đổi tên nhóm" });
  await rename.getByLabel("Tên nhóm").fill("Hành chính");
  await rename.getByRole("button", { name: "Đổi tên" }).click();
  await expect(rename.getByRole("alert")).toHaveText(unknown);
  await rename.getByRole("button", { name: "Đổi tên" }).click();
  await expect(page.getByText("Đã đổi tên nhóm thành Hành chính.")).toBeFocused();
  await expect(rename).toHaveCount(0);

  await page.getByRole("button", { name: "Dời", exact: true }).click();
  await page.getByLabel("Nhóm cha mới").selectOption(accounting);
  await page.getByRole("button", { name: "Xem ảnh hưởng" }).click();
  const move = page.getByRole("dialog", { name: "Dời Hành chính vào dưới Kế toán?" });
  await move.getByRole("button", { name: "Dời nhóm" }).click();
  await expect(move.getByRole("alert")).toHaveText(unknown);
  await move.getByRole("button", { name: "Thử lại" }).click();
  await expect(page.getByText("Đã dời nhóm vào dưới Kế toán.")).toBeFocused();
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await expect(page.getByRole("alert")).toHaveCount(0);
});

test("dời hay đổi tên khi người khác vừa đổi nhóm: chưa xong thì nói chưa, đọc lại lỗi thì nói chưa biết", async ({ page }) => {
  const server = await open(page);
  server.write = ({ body }) => {
    if (body.dry_run) return { json: { group: null, impact: impact() } };
    if (body.expected_revision === 1) {
      server.tree = { ...server.tree, groups: server.tree.groups.map((item) => item.group_id === people ? { ...item, name: "Hành chính", revision: 2 } : item) };
      return problem(409, "GROUP_CHANGED");
    }
    server.failing.set("/tree", unavailable);
    return problem(409, "GROUP_CHANGED");
  };
  await page.goto("/groups/" + people);
  await page.getByRole("button", { name: "Dời", exact: true }).click();
  await page.getByLabel("Nhóm cha mới").selectOption(accounting);
  await page.getByRole("button", { name: "Xem ảnh hưởng" }).click();
  await page.getByRole("button", { name: "Dời nhóm" }).click();
  const choose = page.getByRole("dialog", { name: "Dời nhóm Hành chính" });
  await expect(choose.getByRole("alert")).toHaveText("Nhóm vừa được người khác đổi tên hoặc dời. Nhóm chưa được dời.");
  await choose.getByRole("button", { name: "Xem ảnh hưởng" }).click();
  await page.getByRole("button", { name: "Dời nhóm" }).click();
  await expect(choose.getByRole("alert")).toHaveText("Chưa biết thay đổi đã được lưu hay chưa. Thử lại sẽ không lưu hai lần.");
  expect(server.sent.filter(({ body }) => !body.dry_run).map(({ body }) => body.expected_revision)).toEqual([1, 2]);
});

test("lịch sử dài thì tải thêm bằng số phiên bản", async ({ page }) => {
  const many = Array.from({ length: 25 }, (_, index): PolicyVersion => ({ ...versions[2]!, version: 25 - index }));
  const server = await open(page, { versions: many, policies: { [accounting]: own(accounting, "Kế toán", { version: 25 }) } });
  await page.goto("/groups/" + accounting);
  const rows = history(page).getByRole("button", { name: /^Bản/ });
  await expect(rows).toHaveCount(20);
  await history(page).getByRole("button", { name: "Tải thêm" }).click();
  await expect(rows).toHaveCount(25);
  await expect(history(page).getByRole("button", { name: "Tải thêm" })).toHaveCount(0);
  expect(server.reads.filter((path) => path.includes("versions"))).toEqual([
    `/${accounting}/policy/versions?limit=20`, `/${accounting}/policy/versions?limit=20&before_version=6`,
  ]);
});

test("dời nhóm: không mời chính nhánh của nó, bị từ chối thì chọn lại, có nhóm mất giá trị thì xác nhận", async ({ page }) => {
  const server = await open(page);
  const lost = impact({ losses_digest: digest("c"), losses: [{ group_id: accounting, name: "Kế toán", scan_schedule: { value: lunch, locked: false } }] });
  let refused = true;
  server.write = ({ body }) => {
    if (refused) return problem(409, "GROUP_TOO_DEEP");
    if (body.dry_run) return { json: { group: null, impact: lost } };
    server.tree = { ...server.tree, groups: server.tree.groups.map((item) => item.group_id === accounting ? { ...item, parent_id: people, revision: 2 } : item) };
    return { json: { group: { group_id: accounting, name: "Kế toán", parent_id: people, revision: 2, created_at: savedAt }, impact: lost } };
  };
  await page.goto("/groups/" + accounting);
  await page.getByRole("button", { name: "Dời", exact: true }).click();
  const choose = page.getByRole("dialog", { name: "Dời nhóm Kế toán" });
  const parent = choose.getByLabel("Nhóm cha mới");
  expect((await parent.locator("option").allInnerTexts()).map((text) => text.trim())).toEqual(["Chọn nhóm", "Toàn tổ chức (đang ở đây)", "Nhân sự"]);
  await choose.getByRole("button", { name: "Xem ảnh hưởng" }).click();
  await expect(parent).toHaveAccessibleDescription("Chọn nhóm cha mới.");
  await parent.selectOption(people);
  await choose.getByRole("button", { name: "Xem ảnh hưởng" }).click();
  await expect(choose.getByRole("alert")).toHaveText("Cây nhóm chỉ có tối đa 5 tầng, tính cả nhóm gốc. Nhóm chưa được dời.");
  await expect(parent).toHaveValue(people);

  refused = false;
  await choose.getByRole("button", { name: "Xem ảnh hưởng" }).click();
  const confirm = page.getByRole("dialog", { name: "Dời Kế toán vào dưới Nhân sự?" });
  await expect(confirm.getByRole("list", { name: "Nhóm mất giá trị riêng" })).toHaveText(/Kế toán sẽ mất lịch riêng/);
  await confirm.getByRole("button", { name: "Dời nhóm" }).click();
  await expect(page.getByText("Đã dời nhóm vào dưới Nhân sự.")).toBeFocused();
  await expect(page.getByRole("navigation", { name: "Nhóm phía trên" }).getByRole("link")).toHaveText(["Toàn tổ chức", "Nhân sự"]);
  expect(server.sent.at(-1)).toEqual({ method: "POST", path: `/${accounting}/move`, body: { new_parent_id: people, expected_revision: 1, dry_run: false, confirmed_losses: digest("c") } });
});

test("tạo nhóm con: trùng tên thì báo ở ô tên, tạo xong mở nhóm mới", async ({ page }) => {
  const server = await open(page);
  const created = id(20);
  let taken = true;
  server.write = ({ body }) => {
    if (taken) return problem(409, "GROUP_NAME_CONFLICT");
    server.tree = { ...server.tree, groups: [...server.tree.groups, group(created, String(body.name), accounting, 0)] };
    server.policies[created] = inherited;
    return { status: 201, json: { group_id: created, name: body.name, created_at: savedAt, parent_id: accounting, revision: 1 } };
  };
  await page.goto("/groups/" + accounting);
  await page.getByRole("button", { name: "Tạo nhóm con" }).click();
  const dialog = page.getByRole("dialog", { name: "Tạo nhóm trong Kế toán" });
  const name = dialog.getByLabel("Tên nhóm");
  await expect(name).toBeFocused();
  await page.keyboard.press("Enter");
  await expect(name).toHaveAccessibleDescription("Nhập tên nhóm.");
  await name.fill("  Kế toán thuế ");
  await page.keyboard.press("Enter");
  await expect(name).toHaveAccessibleDescription("Tên này đang dùng ở nhóm khác.");
  await expect(name).toBeFocused();
  taken = false;
  await page.keyboard.press("Enter");
  await expect(page).toHaveURL("/groups/" + created);
  await expect(page.getByRole("heading", { name: "Kế toán thuế", level: 2 })).toBeFocused();
  await expect(page.getByText("Đã tạo nhóm Kế toán thuế.")).toBeVisible();
  expect(server.sent.at(-1)).toEqual({ method: "POST", path: "", body: { name: "Kế toán thuế", parent_id: accounting } });
});

test("đổi tên khi người khác vừa đổi: nói tên mới, giữ phần đang nhập, gửi lại được", async ({ page }) => {
  const server = await open(page);
  const rename = (name: string, revision: number) => {
    server.tree = { ...server.tree, groups: server.tree.groups.map((item) => item.group_id === people ? { ...item, name, revision } : item) };
  };
  server.write = ({ body }) => {
    if (body.expected_revision === 1) {
      rename("Hành chính", 2);
      return problem(409, "GROUP_CHANGED");
    }
    rename(String(body.name), 3);
    return { json: { group_id: people, name: body.name, created_at: savedAt, parent_id: rootGroupID, revision: 3 } };
  };
  await page.goto("/groups/" + people);
  await page.getByRole("button", { name: "Đổi tên" }).click();
  const dialog = page.getByRole("dialog", { name: "Đổi tên nhóm" });
  await expect(dialog.getByLabel("Tên nhóm")).toHaveValue("Nhân sự");
  await dialog.getByLabel("Tên nhóm").fill("Nhân sự và hành chính");
  await dialog.getByRole("button", { name: "Đổi tên" }).click();
  await expect(dialog.getByRole("alert")).toContainText("nay tên là Hành chính");
  await expect(dialog.getByLabel("Tên nhóm")).toHaveValue("Nhân sự và hành chính");
  await dialog.getByRole("button", { name: "Đổi tên" }).click();
  await expect(page.getByText("Đã đổi tên nhóm thành Nhân sự và hành chính.")).toBeFocused();
  await expect(page.getByRole("heading", { name: "Nhân sự và hành chính", level: 2 })).toBeVisible();
  expect(server.sent.map(({ body }) => body.expected_revision)).toEqual([1, 2]);
});

test("xoá nhóm chưa trống nêu ba con số kèm liên kết; trống rồi thì xoá được và về nhóm cha", async ({ page }) => {
  const server = await open(page);
  server.write = () => problem(409, "GROUP_NOT_EMPTY", { machines: 4, children: 1, tokens: 2 });
  await page.goto("/groups/" + accounting);
  await page.getByRole("button", { name: "Xoá", exact: true }).click();
  const dialog = page.getByRole("dialog", { name: "Xoá nhóm Kế toán?" });
  await dialog.getByRole("button", { name: "Xoá nhóm" }).click();
  await expect(dialog.getByRole("alert")).toHaveText("Còn 4 Máy, 1 nhóm con và 2 token còn hiệu lực.");
  await expect(dialog.getByRole("link", { name: "4 Máy" })).toHaveAttribute("href", `/machines?group_id=${accounting}`);
  await expect(dialog.getByRole("link", { name: "2 token còn hiệu lực" })).toHaveAttribute("href", "/enrollment-tokens");
  await dialog.getByRole("link", { name: "1 nhóm con" }).click();
  await expect(page).toHaveURL("/groups/" + warehouse);
  await expect(dialog).toHaveCount(0);

  server.write = () => {
    server.tree = { groups: server.tree.groups.filter((item) => item.group_id !== warehouse), deleted: [...deletedGroups, { group_id: warehouse, name: "Kế toán kho", deleted_at: savedAt }] };
    server.failing.set(`/${warehouse}/policy`, problem(404, "NOT_FOUND"));
    return { json: null };
  };
  await page.getByRole("button", { name: "Xoá", exact: true }).click();
  await page.getByRole("button", { name: "Xoá nhóm" }).click();
  await expect(page).toHaveURL("/groups/" + accounting);
  await expect(page.getByText("Đã xoá nhóm Kế toán kho.")).toBeVisible();
  await expect(tree(page).getByRole("link", { name: "Kế toán kho", exact: true })).toHaveCount(0);
  await expect(page.getByRole("alert")).toHaveCount(0);
  expect(server.sent.at(-1)).toEqual({ method: "POST", path: `/${warehouse}/delete`, body: { expected_revision: 1 } });
});

test("mở nhóm đã xoá hoặc không thấy được thì nói rõ, không hỏi server về nhóm đó", async ({ page }) => {
  const server = await open(page);
  await page.goto("/groups/" + oldStore);
  await expect(page.getByText(/^Nhóm Kho cũ đã bị xoá lúc/)).toBeVisible();
  await page.goto("/groups/" + id(77));
  await expect(page.getByText("Không tìm thấy nhóm này. Nhóm không có, hoặc nằm ngoài phạm vi của bạn.")).toBeVisible();
  expect(new Set(server.reads)).toEqual(new Set(["/tree"]));
});

test("chỉ có nhóm gốc thì mời tạo nhóm", async ({ page }) => {
  await open(page, { tree: { groups: [group(rootGroupID, "Toàn tổ chức", null, 0)], deleted: [] } });
  await page.goto("/groups");
  await expect(tree(page)).toContainText("Chưa có nhóm nào dưới Toàn tổ chức.");
  await tree(page).getByRole("button", { name: "Tạo nhóm" }).click();
  await expect(page.getByRole("dialog", { name: "Tạo nhóm trong Toàn tổ chức" })).toBeVisible();
});

test("đọc lỗi 503 thì thử lại được, và giữ dữ liệu đã tải", async ({ page }) => {
  const server = await open(page, { role: "read_only" });
  server.failing.set("/tree", unavailable);
  await page.goto("/groups/" + accounting);
  await expect(page.getByRole("alert")).toHaveText("Chưa đọc được cây nhóm. Chưa thể kết nối với EDR Server. Vui lòng thử lại.");
  server.failing.clear();
  server.failing.set(`/${accounting}/policy`, unavailable);
  await page.getByRole("button", { name: "Thử lại" }).click();
  await expect(page.getByRole("alert")).toHaveText("Chưa đọc được lịch quét. Chưa thể kết nối với EDR Server. Vui lòng thử lại.");
  server.failing.clear();
  await page.getByRole("button", { name: "Thử lại lịch quét" }).click();
  await expect(schedule(page)).toContainText(lunchText);
  await expect(page.getByRole("alert")).toHaveCount(0);

  server.failing.set("/tree", unavailable).set(`/${accounting}/policy`, unavailable);
  await page.getByRole("button", { name: "Làm mới" }).click();
  await expect(page.getByRole("alert")).toHaveCount(2);
  await expect(tree(page).getByRole("link", { name: "Kế toán", exact: true })).toBeVisible();
  await expect(schedule(page)).toContainText(lunchText);
});

test("hỏi lại mỗi 3 giây trong 2 phút sau khi lưu nếu còn Máy đang chờ, rồi 30 giây", async ({ page }) => {
  await page.clock.install({ time: new Date(now) });
  const server = await open(page);
  server.write = ({ body }) => {
    if (!body.dry_run) server.policies[accounting] = own(accounting, "Kế toán", { version: 4, scan_schedule: body.scan_schedule as Setting });
    return outcome(4);
  };
  const reads = () => server.reads.filter((path) => path === "/tree").length;
  await page.goto("/groups/" + accounting);
  await expect(schedule(page)).toBeVisible();
  const before = reads();
  await page.clock.runFor(29_000);
  expect(reads()).toBe(before);
  await page.clock.runFor(1_500);
  await expect.poll(reads).toBe(before + 1);

  await page.getByRole("radio", { name: "Không quét theo lịch" }).check();
  await page.getByRole("button", { name: "Lưu", exact: true }).click();
  await saveDialog(page, "Kế toán").getByRole("button", { name: "Lưu" }).click();
  await expect(schedule(page).getByText("Đã lưu phiên bản 4.")).toBeVisible();
  const afterSave = reads();
  for (let i = 1; i <= 3; i++) {
    await page.clock.runFor(3_100);
    await expect.poll(reads).toBe(afterSave + i);
  }
  await page.clock.fastForward(120_000); // Hết hai phút: lượt đang hẹn chạy nốt rồi về nhịp 30 giây.
  await expect.poll(reads).toBeGreaterThan(afterSave + 3);
  await page.clock.runFor(4_000);
  const slow = reads();
  await page.clock.runFor(20_000);
  expect(reads()).toBe(slow);
});
