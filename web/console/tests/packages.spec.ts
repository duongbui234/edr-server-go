import { fileURLToPath } from "node:url";
import { expect, test, type Page } from "@playwright/test";

// Thân GET /api/v1/packages của một server mới dựng: kho trống, chỉ loại agent có khoá.
const emptyStore = {
  server_version: "0.6.0", free_bytes: 8 * 1024 ** 3, min_free_bytes: 1024 ** 3,
  trusted_keys: [
    { kind: "agent", key_ids: ["0123456789abcdef"], rejected_files: [] },
    { kind: "content", key_ids: [], rejected_files: ["content/K2.pem"] },
    { kind: "rules", key_ids: [], rejected_files: [] },
  ],
  packages: [] as object[],
};

// Một gói đúng hợp đồng; phần khác biệt đưa vào change.
const stored = (change: object) => ({
  id: "8f14e45f-ceea-467f-a0f4-5c3b7e1d2a90", kind: "agent", name: "", title: "", version: "1.10.0", min_server_version: "0.6.0",
  released_at: "2026-12-01T02:00:00.000Z", file_count: 2, total_bytes: 48 * 1024 ** 2, manifest_sha256: "ab".repeat(32),
  key_ids: ["0123456789abcdef"], imported_by_name: "quan-tri", imported_at: "2026-12-30T02:00:00.000Z", state: "available", ...change,
});

// Dựng API giả cho một phiên của role. reply là câu trả lời của GET /packages ở lượt hỏi đó; mọi đường dẫn khác ngoài
// phiên trả 404, đủ cho test vì test không đọc chúng.
async function mockAPI(page: Page, role: string, reply: () => { status?: number; json: object } | Promise<{ status?: number; json: object }>) {
  await page.route("**/api/v1/**", async (route) => {
    const path = new URL(route.request().url()).pathname;
    if (path === "/api/v1/auth/session") {
      await route.fulfill({ json: {
        user_id: "aaf55c44-85fa-4e20-9ab0-69b04c48350a", role, password_change_required: false,
        csrf_token: "a".repeat(43), idle_expires_at: "2027-01-01T00:00:00Z", absolute_expires_at: "2027-01-01T12:00:00Z",
      } });
    } else if (path === "/api/v1/auth/session/activity") {
      await route.fulfill({ status: 204 });
    } else if (path === "/api/v1/packages") {
      await route.fulfill(await reply());
    } else {
      await route.fulfill({ status: 404, json: { code: "NOT_FOUND" } });
    }
  });
}

const stopped = { status: 503, json: { code: "TEMPORARILY_UNAVAILABLE" } };

// Cả ba vai trò mở trang từ thanh điều hướng bằng bàn phím và thấy kho trống, chỗ trống, loại nào chưa có khoá.
for (const role of ["administrator", "soc_analyst", "read_only"]) {
  test(`Trang Gói cập nhật hiện kho trống cho ${role}`, async ({ page }) => {
    await mockAPI(page, role, () => ({ json: emptyStore }));
    await page.goto("/collection");
    const link = page.getByRole("navigation", { name: "Điều hướng chính" }).getByRole("link", { name: "Gói cập nhật", exact: true });
    await link.focus();
    await page.keyboard.press("Enter");
    await expect(page).toHaveURL("/packages");
    // Đổi trang thì focus về tiêu đề, để người dùng bàn phím biết mình đang ở đâu.
    await expect(page.getByRole("heading", { name: "Gói cập nhật", level: 1 })).toBeFocused();
    await expect(link).toHaveAttribute("aria-current", "page");
    const main = page.getByRole("main");
    await expect(main.getByText("0.6.0", { exact: true })).toBeVisible();
    await expect(main.getByText("8 GB (phải còn ít nhất 1 GB sau khi nhập)")).toBeVisible();
    await expect(main.getByText("Chưa có gói nào. Chỉ Administrator nhập được gói do bên phát hành ký.")).toBeVisible();

    const missing = "Chưa có khoá công khai cho loại này";
    await expect(page.getByRole("region", { name: "Gói Agent" })).not.toContainText(missing);
    await expect(page.getByRole("region", { name: "Bộ nhận diện" })).toContainText(`${missing}. Đặt tệp khoá vào thư mục con content`);
    await expect(page.getByRole("region", { name: "Bộ nhận diện" })).toContainText("Không dùng được tệp khoá K2.pem. Xem log của Update Service.");
    await expect(page.getByRole("region", { name: "Gói luật" })).toContainText(`${missing}. Đặt tệp khoá vào thư mục con rules`);
    await expect(main).not.toContainText("Server không đọc được khoá công khai nào");
    // Khoá chỉ vào server qua tệp trên máy chủ: trang không có chỗ nào để thêm khoá hay tải tệp lên.
    await expect(main.locator("input, form, button")).toHaveCount(0);
  });
}

// Mỗi loại một bảng, giữ thứ tự của server; gói luật có thêm tên, và mỗi tình trạng đọc thành câu.
test("Trang Gói cập nhật xếp gói theo loại và nói rõ tình trạng", async ({ page }) => {
  await mockAPI(page, "read_only", () => ({ json: { ...emptyStore, trusted_keys: emptyStore.trusted_keys.map((keys) => ({ ...keys, key_ids: [] })), packages: [
    stored({ id: "1", version: "1.10.0" }), stored({ id: "2", version: "1.9.0", state: "locked" }),
    stored({ id: "3", kind: "rules", name: "windows-co-ban", title: "Luật Windows cơ bản", version: "2.0.0", state: "removing" }),
  ] } }));
  await page.goto("/packages");
  await expect(page.getByText("Server không đọc được khoá công khai nào nên đã khoá mọi gói.")).toBeVisible();
  const agent = page.getByRole("region", { name: "Gói Agent" }).getByRole("row");
  await expect(agent).toHaveCount(3); // Tiêu đề và hai gói.
  await expect(agent.nth(1)).toContainText(/1\.10\.0.*48 MB.*quan-tri.*Dùng được/);
  await expect(agent.nth(2)).toContainText(/1\.9\.0.*Khoá đã gỡ/);
  await expect(page.getByRole("region", { name: "Gói Agent" }).getByRole("columnheader", { name: "Tên gói" })).toHaveCount(0);
  await expect(page.getByRole("region", { name: "Gói luật" }).getByRole("row").nth(1))
    .toContainText(/Luật Windows cơ bản.*2\.0\.0.*Đang xoá, chờ Detection engine/);
  await expect(page.getByRole("region", { name: "Bộ nhận diện" })).toContainText("Chưa có gói loại này.");
  await expect(page.getByText("Chưa có gói nào.")).toHaveCount(0);
  // Bảng cuộn được bằng bàn phím: khung của nó nhận tiêu điểm.
  await page.getByRole("group", { name: "Danh sách Gói Agent" }).focus();
  await expect(page.getByRole("group", { name: "Danh sách Gói Agent" })).toBeFocused();
});

// Update Service dừng: trang nói tạm thời không dùng được, nút thử lại dùng được bằng bàn phím, và các mục khác của
// Console vẫn mở được.
test("Trang Gói cập nhật báo tạm thời không dùng được và thử lại được", async ({ page }) => {
  // Câu trả lời cho lượt hỏi kế tiếp.
  let answer: Promise<{ status?: number; json: object }> = Promise.resolve(stopped);
  await mockAPI(page, "read_only", () => answer);
  await page.goto("/packages");
  const alert = page.getByRole("alert");
  const message = "Trang Gói cập nhật tạm thời không dùng được. Các trang khác vẫn hoạt động.";
  await expect(alert).toHaveText(message);
  await expect(page.getByRole("region", { name: "Gói Agent" })).toHaveCount(0);

  // Giữ phản hồi của lượt thử lại để nhìn được lúc đang tải.
  let reply!: (value: { status?: number; json: object }) => void;
  answer = new Promise((resolve) => { reply = resolve; });
  const retry = page.getByRole("button", { name: "Thử lại" });
  await retry.focus();
  await page.keyboard.press("Enter");
  // Đang tải: thông báo và nút còn đó, focus không rơi mất.
  await expect(retry).toHaveAttribute("aria-busy", "true");
  await expect(retry).toBeFocused();
  await expect(alert).toHaveText(message);
  reply(stopped);
  await expect(retry).toHaveAttribute("aria-busy", "false");
  await expect(retry).toBeFocused();

  answer = Promise.resolve({ json: emptyStore });
  await page.keyboard.press("Enter");
  await expect(page.getByRole("region", { name: "Gói Agent" })).toBeVisible();
  await expect(alert).toHaveCount(0);
  await expect(page.getByRole("heading", { name: "Gói cập nhật", level: 1 })).toBeFocused();

  await page.getByRole("link", { name: "Tình trạng thu thập", exact: true }).click();
  await expect(page).toHaveURL("/collection");
});

for (const colorScheme of ["light", "dark"] as const) {
  test(`trang Gói cập nhật đạt axe trên màn hình hẹp, nền ${colorScheme}`, async ({ page }) => {
    await page.emulateMedia({ colorScheme });
    await page.setViewportSize({ width: 390, height: 844 });
    await mockAPI(page, "administrator", () => ({ json: { ...emptyStore, packages: [stored({}), stored({ id: "2", version: "1.9.0", state: "missing" })] } }));
    await page.goto("/packages");
    await expect(page.getByRole("group", { name: "Danh sách Gói Agent" })).toBeVisible();
    // Bảng cuộn trong khung của nó, không nới rộng cả trang.
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
    await page.addScriptTag({ path: fileURLToPath(import.meta.resolve("axe-core/axe.min.js")) });
    const violations = await page.evaluate(async () => {
      const { axe } = window as unknown as { axe: { run: (context: string, options: object) => Promise<{ violations: { id: string; nodes: { html: string }[] }[] }> } };
      const result = await axe.run("#main-content", { runOnly: ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa"] });
      return result.violations.map(({ id, nodes }) => `${id}: ${nodes.map(({ html }) => html).join(" ")}`);
    });
    expect(violations).toEqual([]);
  });
}
