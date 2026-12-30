import { fileURLToPath } from "node:url";
import { expect, test, type Page, type Route } from "@playwright/test";
import type { PackagePreview, RuleChange, RulePackage } from "../src/rules/packages/contracts";

// Ca G20 (06.16 mục 28): thẻ Gói luật và trang xem trước ở mọi trạng thái của mục 25, với API giả.

const id = "8f14e45f-ceea-467f-a0f4-5c3b7e1d2a90"; // Gói đang chờ trong mọi ca.
const title = "Luật Windows cơ bản";

// Một gói đang chờ, đúng hợp đồng; phần khác biệt đưa vào edit.
const rulePackage = (edit: Partial<RulePackage> = {}): RulePackage => ({
  package_id: id, name: "windows-co-ban", title, version: "3.0.0", released_at: "2026-12-29T02:00:00.000Z", imported_by_name: "quan-tri",
  received_at: "2026-12-30T02:00:00.000Z", state: "pending", rule_count: 200, blocked: "none", problems: [], problem_count: 0,
  applied_at: null, applied_by_name: "", running_count: 0, ...edit,
});
const applied = rulePackage({ state: "applied", applied_at: "2026-12-30T03:00:00.000Z", applied_by_name: "quan-tri", running_count: 50 });

// Một luật thay đổi; mặc định là luật lọc mới vào Chạy thử.
const change = (n: number, edit: Partial<RuleChange> = {}): RuleChange => ({
  kind: "added", rule_key: `luat-${n}`, rule_id: `0190f3c2-7a11-7c55-9d0e-${String(n).padStart(12, "0")}`, name: `Luật ${n}`, counting: false,
  mode_after: "trial", no_slot: false, rest_skipped: false, ...edit,
});
const preview = (edit: Partial<PackagePreview> = {}): PackagePreview => ({
  package: rulePackage(), preview_token: "ma-1", replaces_version: "", changes: [change(1)], unchanged: 0, drops_versions: [], ...edit,
});

type Answer = { status?: number; json: object } | "offline"; // offline: đứt mạng giữa chừng.
const refused = (status: number, code: string): Answer => ({ status, json: { code } });

// Server giả. Mỗi tuyến một hàm trả lời, đổi được giữa ca; applies ghi mã xem trước của từng lượt áp dụng đã tới.
class RulePackageServer {
  list: () => Answer = () => ({ json: { packages: [rulePackage()] } });
  preview: () => Answer = () => ({ json: preview() });
  apply: () => Answer | Promise<Answer> = () => ({ json: { package: applied } });
  remove: (packageID: string) => Answer = () => ({ json: { paused: 50 } });
  applies: string[] = [];
  removes: { packageID: string; state: string }[] = []; // Mỗi lượt gỡ đã tới.
  previews = 0; // Số lượt xem trước đã tới.

  handle = async (route: Route, path: string) => {
    let answer: Answer;
    if (path === "") {
      answer = this.list();
    } else if (path.endsWith("/remove")) {
      expect(route.request().method()).toBe("POST");
      expect(route.request().headers()["x-csrf-token"]).toBeTruthy();
      const packageID = path.split("/")[1];
      this.removes.push({ packageID, state: (route.request().postDataJSON() as { expected_state: string }).expected_state });
      answer = this.remove(packageID);
    } else if (path === `/${id}/preview`) {
      this.previews++;
      answer = this.preview();
    } else {
      expect(path).toBe(`/${id}/apply`);
      expect(route.request().headers()["x-csrf-token"]).toBeTruthy();
      this.applies.push((route.request().postDataJSON() as { preview_token: string }).preview_token);
      answer = await this.apply();
    }
    await (answer === "offline" ? route.abort("internetdisconnected") : route.fulfill(answer));
  };
}

// Dựng phiên của role với server giả rồi mở path.
async function open(page: Page, server: RulePackageServer, path: string, role = "administrator") {
  await page.route("**/api/v1/**", async (route) => {
    const path = new URL(route.request().url()).pathname.slice("/api/v1".length);
    if (path.startsWith("/rule-packages")) return server.handle(route, path.slice("/rule-packages".length));
    if (path === "/auth/session") {
      return route.fulfill({ json: {
        user_id: "aaf55c44-85fa-4e20-9ab0-69b04c48350a", role, password_change_required: false,
        csrf_token: "a".repeat(43), idle_expires_at: "2027-01-01T00:00:00Z", absolute_expires_at: "2027-01-01T12:00:00Z",
      } });
    }
    if (path === "/auth/session/activity") return route.fulfill({ status: 204 });
    if (path === "/rules") {
      return route.fulfill({ json: { items: [], next_page_token: "", total: 0, failing: 0, behind: 0, package_names: [], dropped_drafts: 0 } });
    }
    return route.fulfill({ status: 404, json: { code: "NOT_FOUND" } });
  });
  await page.goto(path);
}

const listPath = "/rules/packages", previewPath = `${listPath}/${id}`;
const applyButton = (page: Page) => page.getByRole("button", { name: "Áp dụng", exact: true });
const buttons = (page: Page) => page.getByRole("main").getByRole("button");

test("Hai thẻ của trang Luật đi lại bằng bàn phím, và chưa có gói thì chỉ đường tới trang Gói cập nhật", async ({ page }) => {
  const server = new RulePackageServer();
  server.list = () => ({ json: { packages: [] } });
  await open(page, server, "/rules", "read_only");
  const tabs = page.getByRole("navigation", { name: "Thẻ của trang Luật" });
  await expect(tabs.getByRole("link", { name: "Luật", exact: true })).toHaveAttribute("aria-current", "page");
  await tabs.getByRole("link", { name: "Gói luật" }).focus();
  await page.keyboard.press("Enter");
  await expect(page).toHaveURL(listPath);
  await expect(page.getByRole("heading", { name: "Gói luật", level: 1 })).toBeFocused();
  await expect(tabs.getByRole("link", { name: "Gói luật" })).toHaveAttribute("aria-current", "page");
  await expect(tabs.getByRole("link", { name: "Luật", exact: true })).not.toHaveAttribute("aria-current");
  await expect(page.getByText("Chưa có gói luật nào. Administrator nhập gói ở trang Gói cập nhật.")).toBeVisible();
  await expect(page.getByRole("main").getByRole("link", { name: "Gói cập nhật" })).toHaveAttribute("href", "/packages");
  await expect(buttons(page)).toHaveCount(0);
});

test("Thẻ Gói luật nêu bản đang dùng, bản đang chờ và bản bị từ chối theo từng tên gói", async ({ page }) => {
  const server = new RulePackageServer();
  server.list = () => ({ json: { packages: [
    rulePackage({ version: "3.1.0" }),
    { ...applied, package_id: "2", blocked: "key_removed" },
    rulePackage({ package_id: "3", version: "2.9.0", blocked: "not_newer" }),
    rulePackage({ package_id: "4", name: "linux-co-ban", title: "", version: "1.0.0", state: "rejected", rule_count: 1500, problem_count: 120,
      problems: Array.from({ length: 100 }, (_, n) => ({ rule_key: `luat-${n}`, code: "REQUIRED", detail: "name" })) }),
    rulePackage({ package_id: "5", name: "linux-co-ban", title: "", version: "0.9.0", state: "rejected", rule_count: 0, problem_count: 1,
      problems: [{ rule_key: "", code: "RULES_FORMAT_UNSUPPORTED", detail: "format 2" }] }),
  ] } });
  await open(page, server, listPath, "soc_analyst");
  const windows = page.getByRole("region", { name: title, exact: true });
  await expect(windows).toContainText(/Đang dùng phiên bản 3\.0\.0, áp dụng lúc .* bởi quan-tri\. 50\/200 luật đang chạy\./);
  await expect(windows).toContainText("Khoá ký đã bị gỡ. Luật vẫn chạy. Gỡ gói nếu không còn tin bên phát hành.");
  await expect(windows.getByRole("row").nth(1)).toContainText(/3\.1\.0.*Chờ xem trước/);
  await expect(windows.getByRole("row").nth(2)).toContainText(/2\.9\.0.*Đang dùng phiên bản bằng hoặc mới hơn\./);
  await expect(windows.getByRole("link", { name: `Xem trước ${title} 3.1.0` })).toHaveAttribute("href", previewPath);

  const linux = page.getByRole("region", { name: "linux-co-ban", exact: true });
  await expect(linux).toContainText("Chưa áp dụng phiên bản nào.");
  await expect(linux.getByRole("link")).toHaveCount(0); // Bản bị từ chối không có gì để xem trước.
  const rejected = linux.getByRole("region", { name: "linux-co-ban 1.0.0 bị từ chối" });
  await expect(rejected).toContainText("Bị từ chối: 120 luật sai.");
  await expect(rejected.getByRole("row").nth(1)).toHaveText(/^luat-0.*Thiếu giá trị bắt buộc: name$/);
  await expect(rejected).toContainText("Danh sách chỉ hiện các lỗi đầu tiên.");
  await expect(rejected).toContainText("Nếu server vừa nâng cấp, hãy gỡ rồi nhập lại để kiểm lại.");
  const broken = linux.getByRole("region", { name: "linux-co-ban 0.9.0 bị từ chối" });
  await expect(broken).toContainText("Gói viết theo khuôn mà bản EDR Server này không đọc được: format 2");
  await expect(broken).not.toContainText("luật sai"); // Lỗi của cả tệp, không của luật nào.
  await expect(buttons(page)).toHaveCount(0);
});

test("Detection engine dừng thì thẻ báo lỗi và thử lại được", async ({ page }) => {
  const server = new RulePackageServer();
  server.list = () => refused(503, "TEMPORARILY_UNAVAILABLE");
  await open(page, server, listPath);
  await expect(page.getByRole("alert")).toHaveText("Chưa thể kết nối với EDR Server. Vui lòng thử lại.");
  server.list = () => ({ json: { packages: [applied] } });
  await page.getByRole("button", { name: "Thử lại" }).click();
  await expect(page.getByRole("region", { name: title })).toBeVisible();
  await expect(page.getByRole("alert")).toHaveCount(0);
});

test("Xem trước nêu từng luật đổi ra sao, luật hết chỗ hoặc sẽ dừng đứng đầu, rồi áp dụng đúng bản đã xem", async ({ page }) => {
  const server = new RulePackageServer();
  server.preview = () => ({ json: preview({
    package: rulePackage({ version: "3.1.0" }), replaces_version: "3.0.0", unchanged: 7, drops_versions: ["3.0.1"], changes: [
      ...Array.from({ length: 50 }, (_, n) => change(n)),
      ...Array.from({ length: 150 }, (_, n) => change(100 + n, { mode_after: "draft", no_slot: true, counting: true })),
      change(300, { kind: "changed", mode_before: "alert", mode_after: "alert" }),
      change(301, { kind: "changed", mode_before: "paused", mode_remembered: "alert", mode_after: "trial", rest_skipped: true }),
      change(302, { kind: "changed", mode_before: "alert", mode_after: "paused", no_slot: true }),
      change(303, { kind: "dropped", mode_before: "draft", mode_after: "draft" }),
      change(304, { kind: "dropped", mode_before: "trial", mode_after: "paused" }),
    ],
  }) });
  let release!: (answer: Answer) => void;
  server.apply = () => new Promise((resolve) => { release = resolve; }); // Giữ câu trả lời để nhìn được lúc đang áp dụng.
  await open(page, server, listPath);
  await page.getByRole("link", { name: `Xem trước ${title} 3.0.0` }).click();
  await expect(page.getByRole("heading", { name: "Xem trước gói luật", level: 1 })).toBeFocused();
  const main = page.getByRole("main");
  await expect(main.getByRole("heading", { name: `${title} 3.1.0` })).toBeVisible();
  await expect(main).toContainText("Thay cho phiên bản 3.0.0 đang dùng.");
  await expect(main.getByText("Thêm 200 luật: 50 Chạy thử, 150 Nháp vì hết chỗ. Đổi 3. Bỏ 2.", { exact: true })).toBeVisible();
  await expect(main).toContainText("7 luật giữ nguyên.");
  await expect(main).toContainText("3.0.1 đang chờ cũng sẽ rời kho.");

  const added = page.getByRole("region", { name: "Thêm (200)" }).getByRole("row");
  await expect(added).toHaveCount(201);
  await expect(added.nth(1)).toHaveText(/^Luật 100luat-100Luật đếmLuật mới → NhápVào Nháp vì hết chỗ$/);
  await expect(added.nth(151)).toHaveText(/^Luật 0luat-0Luật lọcLuật mới → Chạy thử—$/);
  await expect(added.getByRole("link")).toHaveCount(0); // Luật chưa có thì chưa mở được trang của nó.
  const changed = page.getByRole("region", { name: "Đổi (3)" }).getByRole("row");
  await expect(changed.nth(1)).toContainText(/Luật 302.*Bật cảnh báo → Tạm dừng.*Sẽ Tạm dừng vì hết chỗ/);
  await expect(changed.nth(2)).toContainText(/Luật 300.*Giữ Bật cảnh báo/);
  await expect(changed.nth(3)).toContainText(/Luật 301.*Tạm dừng, trước đây Bật cảnh báo → Chạy thử.*Đoạn đã nghỉ được bỏ qua/);
  await expect(changed.getByRole("link", { name: "Luật 300" })).toHaveAttribute("href", `/rules/${change(300).rule_id}`);
  await expect(page.getByRole("region", { name: "Bỏ (2)" }).getByRole("row").nth(1)).toContainText(/Luật 304.*Chạy thử → Tạm dừng.*Sẽ Tạm dừng/);

  await applyButton(page).focus();
  await page.keyboard.press("Enter");
  await expect(page.getByRole("status").filter({ hasText: "Đang áp dụng, có thể mất tới một phút." })).toBeVisible();
  await expect(applyButton(page)).toBeDisabled();
  await expect(applyButton(page)).toBeFocused(); // Nút tắt mà không làm rơi tiêu điểm.
  await page.keyboard.press("Enter"); // Bấm lần nữa không gửi thêm lượt nào.
  release({ json: { package: { ...applied, version: "3.1.0" } } });
  await expect(page.getByRole("status").filter({ hasText: `Đã áp dụng ${title} 3.1.0. 50/200 luật đang chạy.` })).toBeVisible();
  await expect(buttons(page)).toHaveCount(0);
  await expect(page.getByRole("region", { name: "Thêm (200)" })).toHaveCount(0);
  expect(server.applies).toEqual(["ma-1"]);
});

// Ba lý do bị chặn; nút vẫn tới được bằng bàn phím để nghe lý do, nhưng bấm không gửi gì.
for (const [blocked, reason] of [
  ["key_removed", "Khoá ký gói này đã bị gỡ khỏi server."], ["not_newer", "Đang dùng phiên bản bằng hoặc mới hơn."],
  ["unknown", "Server đang chặn gói này vì một lý do trang chưa biết."],
] as const) {
  test(`Gói bị chặn (${blocked}) thì nút Áp dụng tắt và nêu lý do`, async ({ page }) => {
    const server = new RulePackageServer();
    server.preview = () => ({ json: preview({ package: rulePackage({ blocked }) }) });
    await open(page, server, previewPath);
    await expect(page.getByText(reason, { exact: true })).toBeVisible();
    await expect(applyButton(page)).toBeDisabled();
    await expect(applyButton(page)).toHaveAccessibleDescription(reason);
    await applyButton(page).focus();
    await page.keyboard.press("Enter");
    await expect(page.getByRole("status").filter({ hasText: "Đang áp dụng" })).toHaveCount(0);
    expect(server.applies).toEqual([]);
  });
}

test("Luật đổi sau khi xem thì trang tự tải lại bản xem trước, không tự áp dụng", async ({ page }) => {
  const server = new RulePackageServer();
  server.apply = () => {
    server.preview = () => ({ json: preview({ preview_token: "ma-2", changes: [change(1, { mode_after: "draft", no_slot: true })] }) });
    return refused(409, "RULE_PACKAGE_PREVIEW_STALE");
  };
  await open(page, server, previewPath);
  await expect(page.getByText("Thêm 1 luật: 1 Chạy thử. Đổi 0. Bỏ 0.")).toBeVisible();
  await applyButton(page).click();
  await expect(page.getByRole("alert")).toHaveText("Luật đã đổi từ lúc bạn xem. Hãy xem lại rồi áp dụng.");
  await expect(page.getByText("Thêm 1 luật: 1 Nháp vì hết chỗ. Đổi 0. Bỏ 0.")).toBeVisible();
  expect(server.applies).toEqual(["ma-1"]);

  // Xem lại rồi bấm lần nữa thì gửi mã của bản mới.
  server.apply = () => ({ json: { package: applied } });
  await applyButton(page).click();
  await expect(page.getByText(`Đã áp dụng ${title} 3.0.0.`)).toBeVisible();
  await expect(page.getByRole("alert")).toHaveCount(0);
  expect(server.applies).toEqual(["ma-1", "ma-2"]);
});

test("Mất câu trả lời khi áp dụng thì đọc lại tình trạng: đang dùng rồi là xong", async ({ page }) => {
  const server = new RulePackageServer();
  server.apply = () => {
    server.list = () => ({ json: { packages: [applied] } }); // Server đã ghi xong, chỉ câu trả lời bị mất.
    return "offline";
  };
  await open(page, server, previewPath);
  await applyButton(page).click();
  await expect(page.getByText(`Đã áp dụng ${title} 3.0.0. 50/200 luật đang chạy.`)).toBeVisible();
  await expect(page.getByRole("alert")).toHaveCount(0);
  await expect(buttons(page)).toHaveCount(0);
});

test("Quá hạn mà chưa biết kết quả thì không nói là đã hỏng, và kiểm tra lại được", async ({ page }) => {
  const server = new RulePackageServer();
  server.apply = () => {
    server.list = () => refused(503, "TEMPORARILY_UNAVAILABLE"); // Detection engine dừng hẳn.
    return refused(503, "TEMPORARILY_UNAVAILABLE");
  };
  await open(page, server, previewPath);
  await applyButton(page).click();
  const alert = page.getByRole("alert");
  await expect(alert).toHaveText("Chưa biết đã áp dụng xong chưa. Chờ ít giây rồi bấm Kiểm tra lại.");
  await expect(buttons(page)).toHaveText(["Kiểm tra lại"]); // Không mời áp dụng lần nữa khi chưa biết lần trước ra sao.
  await buttons(page).click();
  await expect(alert).toHaveText("Chưa biết đã áp dụng xong chưa. Chờ ít giây rồi bấm Kiểm tra lại.");

  // Detection engine chạy lại, giao dịch cũ đã bị huỷ: gói vẫn chờ, và nút Áp dụng trở lại.
  server.list = () => ({ json: { packages: [rulePackage()] } });
  await buttons(page).click();
  await expect(page.getByRole("status").filter({ hasText: "Gói vẫn đang chờ áp dụng." })).toBeVisible();
  await expect(alert).toHaveCount(0);
  await expect(applyButton(page)).toBeEnabled();
  expect(server.applies).toHaveLength(1);
});

test("Mỗi lý do từ chối một câu, và gói không còn chờ thì không còn nút nào", async ({ page }) => {
  const server = new RulePackageServer();
  await open(page, server, previewPath);
  const alert = page.getByRole("alert");
  for (const [answer, text] of [
    // Administrator chỉ có một nhóm vẫn thấy nút, vì phiên ở trình duyệt không có phạm vi nhóm.
    [refused(403, "FORBIDDEN"), "Bạn không có quyền thực hiện thao tác này."],
    [refused(409, "RULE_PACKAGE_INVALID"), "Bản server này không nhận một luật trong gói. Gỡ gói rồi nhập lại để xem luật nào."],
  ] as const) {
    server.apply = () => answer;
    await applyButton(page).click();
    await expect(alert).toHaveText(text);
    await expect(applyButton(page)).toBeEnabled();
  }
  // Administrator khác vừa áp dụng gói này.
  server.apply = () => {
    server.preview = () => refused(409, "RULE_PACKAGE_CHANGED");
    return refused(409, "RULE_PACKAGE_CHANGED");
  };
  await applyButton(page).click();
  await expect(alert).toHaveText("Gói này không còn chờ áp dụng. Xem tình trạng ở thẻ Gói luật.");
  await expect(buttons(page)).toHaveCount(0);
});

test("Đang có lượt xem trước khác thì nói rõ và thử lại được; gói không còn thì không có nút", async ({ page }) => {
  const server = new RulePackageServer();
  server.preview = () => refused(429, "RULE_PACKAGE_PREVIEW_BUSY");
  await open(page, server, previewPath, "read_only");
  await expect(page.getByRole("alert")).toHaveText("Bạn đang có một lượt xem trước khác. Chờ nó xong rồi thử lại.");
  server.preview = () => ({ json: preview() });
  await page.getByRole("button", { name: "Thử lại" }).click();
  await expect(page.getByText("Thêm 1 luật: 1 Chạy thử. Đổi 0. Bỏ 0.")).toBeVisible();
  await expect(page.getByRole("heading", { level: 1 })).toBeFocused(); // Nút Thử lại vừa biến mất.
  server.preview = () => refused(404, "RULE_PACKAGE_NOT_FOUND");
  await page.reload();
  await expect(page.getByRole("alert")).toHaveText("Không tìm thấy gói này. Gói có thể đã bị gỡ hoặc vừa được nhập lại.");
  await expect(buttons(page)).toHaveCount(0);
});

for (const role of ["soc_analyst", "read_only"]) {
  test(`${role} xem trước được nhưng không có nút Áp dụng`, async ({ page }) => {
    const server = new RulePackageServer();
    await open(page, server, previewPath, role);
    await expect(page.getByText("Thêm 1 luật: 1 Chạy thử. Đổi 0. Bỏ 0.")).toBeVisible();
    await expect(buttons(page)).toHaveCount(0);
  });
}

for (const colorScheme of ["light", "dark"] as const) {
  test(`thẻ Gói luật và trang xem trước đạt axe trên màn hình hẹp, nền ${colorScheme}`, async ({ page }) => {
    await page.emulateMedia({ colorScheme });
    await page.setViewportSize({ width: 390, height: 844 });
    const server = new RulePackageServer();
    server.list = () => ({ json: { packages: [
      { ...applied, package_id: "1", version: "2.0.0", blocked: "key_removed" }, rulePackage(),
      rulePackage({ package_id: "2", version: "2.1.0", state: "rejected", problem_count: 1, problems: [{ rule_key: "a", code: "REQUIRED", detail: "name" }] }),
    ] } });
    server.preview = () => ({ json: preview({ package: rulePackage({ blocked: "key_removed" }), drops_versions: ["2.1.0"], changes: [
      change(1), change(2, { mode_after: "draft", no_slot: true }), change(3, { kind: "dropped", mode_before: "alert", mode_after: "paused" }),
    ] }) });
    for (const [path, ready] of [[listPath, title], [previewPath, "Bỏ (1)"]] as const) {
      await (path === listPath ? open(page, server, path) : page.goto(path));
      await expect(page.getByRole("region", { name: ready, exact: true })).toBeVisible();
      // Bảng cuộn trong khung của nó, không nới rộng cả trang.
      expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
      await page.addScriptTag({ path: fileURLToPath(import.meta.resolve("axe-core/axe.min.js")) });
      const violations = await page.evaluate(async () => {
        const { axe } = window as unknown as { axe: { run: (context: string, options: object) => Promise<{ violations: { id: string; nodes: { html: string }[] }[] }> } };
        const result = await axe.run("#main-content", { runOnly: ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa"] });
        return result.violations.map(({ id, nodes }) => `${id}: ${nodes.map(({ html }) => html).join(" ")}`);
      });
      expect(violations).toEqual([]);
    }
  });
}

// Nút Gỡ (06.16 mục 23 và 25, ticket 24).

const removeButton = (page: Page, version: string) => page.getByRole("button", { name: `Gỡ ${title} ${version}` });
const dialog = (page: Page) => page.getByRole("dialog");
const confirmRemove = (page: Page) => dialog(page).getByRole("button", { name: "Gỡ gói" });

test("Administrator gỡ được bản đang dùng, bản đang chờ và bản bị từ chối; hộp nói trước điều sẽ xảy ra", async ({ page }) => {
  const server = new RulePackageServer();
  let packages = [
    { ...applied, package_id: "a" }, rulePackage({ package_id: "b", version: "3.1.0" }),
    rulePackage({ package_id: "c", version: "2.9.0", state: "rejected" as const, problem_count: 1, problems: [{ rule_key: "x", code: "REQUIRED", detail: "name" }] }),
  ];
  server.list = () => ({ json: { packages } });
  server.remove = (packageID) => {
    packages = packages.filter((item) => item.package_id !== packageID);
    return { json: { paused: packageID === "a" ? 50 : 0 } };
  };
  await open(page, server, listPath);

  // Huỷ thì không gửi gì, và tiêu điểm trở về nút đã bấm.
  await removeButton(page, "3.1.0").click();
  await expect(dialog(page)).toHaveAccessibleName(`Gỡ ${title} 3.1.0?`);
  await expect(dialog(page)).toHaveAccessibleDescription("Không luật nào thay đổi.");
  await page.keyboard.press("Escape");
  await expect(dialog(page)).toHaveCount(0);
  await expect(removeButton(page, "3.1.0")).toBeFocused();
  expect(server.removes).toEqual([]);

  for (const [version, warning, done] of [
    ["3.1.0", "Không luật nào thay đổi.", `Đã gỡ ${title} 3.1.0. Không luật nào bị Tạm dừng.`],
    ["2.9.0", "Không luật nào thay đổi.", `Đã gỡ ${title} 2.9.0. Không luật nào bị Tạm dừng.`],
    ["3.0.0", "50 luật đang chạy của gói sẽ Tạm dừng. Muốn dùng lại phải nhập lại tệp.", `Đã gỡ ${title} 3.0.0. 50 luật đã Tạm dừng.`],
  ]) {
    await removeButton(page, version).click();
    await expect(dialog(page)).toHaveAccessibleDescription(warning);
    await confirmRemove(page).click();
    await expect(dialog(page)).toHaveCount(0);
    await expect(page.getByRole("status").filter({ hasText: "Đã gỡ" })).toHaveText(done);
    await expect(removeButton(page, version)).toHaveCount(0);
  }
  expect(server.removes).toEqual([{ packageID: "b", state: "pending" }, { packageID: "c", state: "rejected" }, { packageID: "a", state: "applied" }]);
  await expect(page.getByText("Chưa có gói luật nào.", { exact: false })).toBeVisible();
});

test("Gói đổi tình trạng trong lúc hộp đang mở thì không gửi lại bản đã thấy", async ({ page }) => {
  const server = new RulePackageServer();
  server.remove = () => {
    server.list = () => ({ json: { packages: [applied] } }); // Người khác vừa áp dụng gói này.
    return refused(409, "RULE_PACKAGE_CHANGED");
  };
  await open(page, server, listPath);
  await removeButton(page, "3.0.0").click();
  await confirmRemove(page).click();
  await expect(dialog(page).getByRole("alert")).toHaveText("Tình trạng của gói vừa đổi. Đóng hộp này, xem tình trạng mới rồi bấm Gỡ lại.");
  await expect(dialog(page)).toHaveAccessibleDescription("Không luật nào thay đổi."); // Vẫn là điều người dùng đã thấy.
  await expect(confirmRemove(page)).toBeDisabled();
  await confirmRemove(page).click({ force: true });
  expect(server.removes).toHaveLength(1);
  await dialog(page).getByRole("button", { name: "Không gỡ" }).click();
  await removeButton(page, "3.0.0").click();
  await expect(dialog(page)).toHaveAccessibleDescription(/luật đang chạy của gói sẽ Tạm dừng/);
});

test("Gỡ mà mất câu trả lời thì bấm lại được; bị từ chối quyền thì nói rõ", async ({ page }) => {
  const server = new RulePackageServer();
  server.remove = () => refused(403, "FORBIDDEN");
  await open(page, server, listPath);
  await removeButton(page, "3.0.0").click();
  const alert = dialog(page).getByRole("alert");
  await confirmRemove(page).click();
  await expect(alert).toHaveText("Bạn không có quyền thực hiện thao tác này.");

  server.remove = () => "offline";
  await confirmRemove(page).click();
  await expect(alert).toHaveText("Chưa biết đã gỡ xong chưa. Bấm Gỡ gói lần nữa để chắc chắn.");
  // Lần trước thật ra đã xong.
  server.remove = () => refused(404, "RULE_PACKAGE_NOT_FOUND");
  server.list = () => ({ json: { packages: [] } });
  await confirmRemove(page).click();
  await expect(dialog(page)).toHaveCount(0);
  await expect(page.getByRole("status").filter({ hasText: "không còn trong danh sách" }))
    .toHaveText(`${title} 3.0.0 không còn trong danh sách: gói đã được gỡ hoặc vừa được nhập lại.`);
});
