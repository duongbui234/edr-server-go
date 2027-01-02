import { fileURLToPath } from "node:url";
import { expect, test, type Page, type Route } from "@playwright/test";

// Thân GET /api/v1/packages của một server mới dựng: kho trống, chỉ loại agent có khoá.
const emptyStore = {
  server_version: "0.6.0", free_bytes: 8 * 1024 ** 3, min_free_bytes: 1024 ** 3,
  trusted_keys: [
    { kind: "agent", key_ids: ["0123456789abcdef"], rejected_files: [] },
    { kind: "content", key_ids: [], rejected_files: ["content/K2.pem"] },
    { kind: "rules", key_ids: [], rejected_files: [] },
  ],
  packages: [] as object[],
  uploads: [] as object[], // Server chỉ gửi lượt nhập cho người nhập được gói.
  rules_synced_at: "2026-12-30T02:00:00.000Z" as string | null, rules_overdue: false, // Detection engine vừa nhận danh sách gói luật.
  catalog_synced_at: "2026-12-30T03:05:00.000Z" as string | null, catalog_overdue: false, // Agent Management nhận danh sách gói đều đặn.
};

// Một gói đúng hợp đồng; phần khác biệt đưa vào change.
const stored = (change: object) => ({
  id: "8f14e45f-ceea-467f-a0f4-5c3b7e1d2a90", kind: "agent", name: "", title: "", version: "1.10.0", min_server_version: "0.6.0",
  released_at: "2026-12-01T02:00:00.000Z", file_count: 2, total_bytes: 48 * 1024 ** 2, manifest_sha256: "ab".repeat(32),
  key_ids: ["0123456789abcdef"], imported_by_name: "quan-tri", imported_at: "2026-12-30T02:00:00.000Z", state: "available",
  rule_review: "", rule_problems: [] as object[], rule_problem_count: 0, uses: [] as string[], remove_error: "", ...change,
});

const me = "aaf55c44-85fa-4e20-9ab0-69b04c48350a"; // Tài khoản của phiên giả.

// Dựng API giả cho một phiên của role. reply là câu trả lời của GET /packages ở lượt hỏi đó; uploads trả lời các tuyến
// của lượt nhập. Mọi đường dẫn khác ngoài phiên trả 404, đủ cho test vì test không đọc chúng.
async function mockAPI(page: Page, role: string, reply: () => { status?: number; json: object } | Promise<{ status?: number; json: object }>,
  uploads?: (route: Route, path: string) => Promise<void>) {
  await page.route("**/api/v1/**", async (route) => {
    const path = new URL(route.request().url()).pathname;
    if (uploads && path.startsWith("/api/v1/package-uploads")) {
      await uploads(route, path.slice("/api/v1/package-uploads".length));
    } else if (path === "/api/v1/auth/session") {
      await route.fulfill({ json: {
        user_id: me, role, password_change_required: false,
        csrf_token: "a".repeat(43), idle_expires_at: "2027-01-01T00:00:00Z", absolute_expires_at: "2027-01-01T12:00:00Z",
      } });
    } else if (path === "/api/v1/auth/session/activity") {
      await route.fulfill({ status: 204 });
    } else if (path === "/api/v1/content-rollout") {
      // Chưa phát hành bộ nhận diện nào; phần phát hành có bài riêng ở content.spec.ts.
      await route.fulfill({ json: { revision: 0, trial: null, released: null, previous: null, trial_group: null, trial_hours: 4,
        trial_group_machines: 0, newest_version: null, newest_imported_at: null, import_overdue: false } });
    } else if (path === "/api/v1/content-releases") {
      await route.fulfill({ json: { items: [], next_cursor: null } });
    } else if (path === "/api/v1/packages") {
      await route.fulfill(await reply());
    } else if (path === "/api/v1/agent-versions") {
      await route.fulfill({ json: { versions: [] } }); // Phần nâng cấp Agent có bài riêng ở agent-upgrades.spec.ts.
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
    await expect(main.getByText("Gói Agent 0/10", { exact: true })).toBeVisible();
    const admin = role === "administrator";
    await expect(main.getByText(admin ? "Chưa có gói nào. Bấm Nhập gói rồi chọn tệp .edrpkg do bên phát hành ký."
      : "Chưa có gói nào. Chỉ Administrator nhập được gói do bên phát hành ký.")).toBeVisible();

    const missing = "Chưa có khoá công khai cho loại này";
    await expect(page.getByRole("region", { name: "Gói Agent" })).not.toContainText(missing);
    await expect(page.getByRole("region", { name: "Bộ nhận diện" })).toContainText(`${missing}. Đặt tệp khoá vào thư mục con content`);
    await expect(page.getByRole("region", { name: "Bộ nhận diện" })).toContainText("Không dùng được tệp khoá K2.pem. Xem log của Update Service.");
    await expect(page.getByRole("region", { name: "Gói luật" })).toContainText(`${missing}. Đặt tệp khoá vào thư mục con rules`);
    await expect(main).not.toContainText("Server không đọc được khoá công khai nào");
    // Khoá chỉ vào server qua tệp trên máy chủ: trang không có chỗ nào để thêm khoá. Chỗ duy nhất gửi được tệp lên là
    // nút Nhập gói, và chỉ Administrator có nó.
    await expect(main.locator("input, form")).toHaveCount(admin ? 1 : 0);
    // Bảng Bộ nhận diện còn mời Administrator chọn nhóm thử, kể cả khi kho trống.
    await expect(main.getByRole("button")).toHaveText(admin ? ["Nhập gói", "Chọn nhóm thử"] : []);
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

// Gói luật còn đi tiếp sang Detection engine, nên dòng của nó nói đang ở đâu bên đó và dẫn tới việc kế tiếp.
test("Gói luật nói rõ đang ở đâu bên Detection engine, gói bị từ chối liệt kê luật sai", async ({ page }) => {
  const rules = (version: string, change: object) => stored({ id: version, kind: "rules", name: "windows-co-ban", title: "Luật Windows cơ bản", version, ...change });
  await mockAPI(page, "read_only", () => ({ json: { ...emptyStore, rules_overdue: true, packages: [
    rules("3.4.0", { rule_review: "waiting" }),
    rules("3.3.0", { rule_review: "waiting", rule_problems: [{ rule_key: "", code: "RULE_PACKAGE_INVALID", detail: "" }], rule_problem_count: 1 }),
    rules("3.2.0", { rule_review: "rejected", rule_problem_count: 2, rule_problems: [
      { rule_key: "certutil-tai-tep", code: "FIELD_TYPE", detail: "severity_id" }, { rule_key: "", code: "KEY_INVALID", detail: "luật thứ 17" },
    ] }),
    rules("3.1.0", { rule_review: "pending" }), rules("3.0.0", { rule_review: "applied" }),
  ] } }));
  await page.goto("/packages");
  const section = page.getByRole("region", { name: "Gói luật" });
  await expect(section).toContainText(/Detection engine chưa nhận danh sách gói luật từ \d\d:00 30\/12.*\. Gói luật mới nhập chưa xem trước được\./);
  const rows = section.getByRole("row");
  for (const [index, text] of ["Đang chờ Detection engine", "Detection engine không nhận gói này", "Bị từ chối", "Chờ xem trước", "Đang dùng"].entries()) {
    await expect(rows.nth(index + 1)).toContainText(text);
  }
  await expect(section.getByRole("link")).toHaveCount(1); // Chỉ gói chờ xem trước mới có chỗ để đi tiếp.
  await expect(section.getByRole("link", { name: "Chờ xem trước Gói luật windows-co-ban 3.1.0" })).toHaveAttribute("href", "/rules/packages/3.1.0");

  await page.getByRole("button", { name: "Xem chi tiết Gói luật windows-co-ban 3.2.0" }).click();
  const dialog = page.getByRole("dialog", { name: "Gói luật windows-co-ban 3.2.0" });
  await expect(dialog).toContainText("Bị từ chối: 2 luật sai.");
  await expect(dialog.getByRole("row").nth(1)).toHaveText(/^certutil-tai-tep.*Giá trị sai kiểu: severity_id$/);
  await expect(dialog.getByRole("row").nth(2)).toHaveText(/^—.*Thiếu mã luật hoặc mã sai khuôn: luật thứ 17$/);
  await expect(dialog).toContainText("Nếu server vừa nâng cấp, hãy gỡ rồi nhập lại để kiểm lại.");
  await expect(dialog).not.toContainText("Danh sách chỉ hiện các lỗi đầu tiên");
  await page.keyboard.press("Escape");
  await page.getByRole("button", { name: "Xem chi tiết Gói luật windows-co-ban 3.1.0" }).click();
  await expect(page.getByRole("dialog")).not.toContainText("Bị từ chối");
});

// Detection engine chạy lại thì gói đang chờ tự thành "Chờ xem trước", người vận hành không phải tải lại trang.
test("Gói luật đang chờ Detection engine tự cập nhật trên trang", async ({ page }) => {
  await page.clock.install();
  let review = "waiting", reads = 0;
  await mockAPI(page, "read_only", () => {
    reads++;
    return { json: { ...emptyStore, packages: [stored({ kind: "rules", name: "windows-co-ban", version: "3.0.0", rule_review: review })] } };
  });
  await page.goto("/packages");
  const section = page.getByRole("region", { name: "Gói luật" });
  await expect(section).toContainText("Đang chờ Detection engine");
  review = "pending";
  await expect(async () => {
    await page.clock.runFor(5_000);
    await expect(section.getByRole("link", { name: /^Chờ xem trước/ })).toBeVisible({ timeout: 100 });
  }).toPass();
  const seen = reads;
  await page.clock.runFor(60_000);
  expect(reads).toBe(seen); // Gói đã tới nơi thì trang thôi hỏi.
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

// Mã nội dung và mã khoá chỉ cần khi đối chiếu với bên phát hành, nên nằm trong hộp thoại mở từ mỗi dòng.
test("Chi tiết một gói mở và đóng được bằng bàn phím", async ({ page }) => {
  await mockAPI(page, "read_only", () => ({ json: { ...emptyStore, packages: [stored({})] } }));
  await page.goto("/packages");
  const open = page.getByRole("button", { name: "Xem chi tiết Gói Agent 1.10.0" });
  await open.focus();
  await page.keyboard.press("Enter");
  const dialog = page.getByRole("dialog", { name: "Gói Agent 1.10.0" });
  await expect(dialog).toContainText("ab".repeat(32));
  await expect(dialog).toContainText("0123456789abcdef");
  await expect(dialog).toContainText(/Số tệp2/);
  await expect(dialog).toContainText(/Cần EDR Server từ0\.6\.0/);
  await page.keyboard.press("Escape");
  await expect(dialog).toHaveCount(0);
  await expect(open).toBeFocused();
});

// Dòng của gói còn nhớ một khoá đang tin nhưng tệp trong kho không có chữ ký số đó: chỉ khoá ấy được ghi chú.
test("Chi tiết gói bị khoá nói tệp trong kho thiếu chữ ký số nào", async ({ page }) => {
  const [trusted] = emptyStore.trusted_keys[0].key_ids, removed = "fedcba9876543210";
  await mockAPI(page, "read_only", () => ({ json: { ...emptyStore, packages: [stored({ state: "locked", key_ids: [removed, trusted] })] } }));
  await page.goto("/packages");
  await page.getByRole("button", { name: "Xem chi tiết Gói Agent 1.10.0" }).click();
  await expect(page.getByRole("dialog", { name: "Gói Agent 1.10.0" }).getByRole("definition").nth(1))
    .toHaveText(`${removed}${trusted}Tệp trong kho thiếu chữ ký số này, hãy nhập lại.`);
});

// Dựng trang với các gói packages rồi trả lời lần bấm Xoá kế tiếp bằng answer. answer đổi được packages, như server đổi
// kho trước khi trả lời. Trả danh sách mã gói mà trang đã xin xoá.
async function openWithRemoval(page: Page, packages: () => object[], answer: (route: Route) => Promise<void>): Promise<string[]> {
  const asked: string[] = [];
  await mockAPI(page, "administrator", () => ({ json: { ...emptyStore, packages: packages() } }));
  await page.route("**/api/v1/packages/*", async (route) => { // Tuyến gắn sau được hỏi trước.
    expect(route.request().method()).toBe("DELETE");
    expect(route.request().headers()["x-csrf-token"]).toBeTruthy();
    asked.push(new URL(route.request().url()).pathname.split("/").at(-1)!);
    await answer(route);
  });
  await page.goto("/packages");
  await expect(page.getByRole("region", { name: "Gói Agent" }).getByRole("table")).toBeVisible();
  return asked;
}

const removeButton = (page: Page) => page.getByRole("button", { name: "Xoá Gói Agent 1.10.0", exact: true });
const removeDialog = (page: Page) => page.getByRole("dialog", { name: "Xoá Gói Agent 1.10.0?" });
const agentRow = (page: Page) => page.getByRole("region", { name: "Gói Agent" }).getByRole("row").nth(1);

test("Xoá gói bằng bàn phím: hỏi trước, xong thì dòng biến mất", async ({ page }) => {
  let packages = [stored({})];
  let release!: () => void;
  const answered = new Promise<void>((resolve) => { release = resolve; }); // Giữ câu trả lời để nhìn được lúc đang xoá.
  const asked = await openWithRemoval(page, () => packages, async (route) => {
    await answered;
    packages = [];
    await route.fulfill({ status: 204 });
  });
  await removeButton(page).focus();
  await page.keyboard.press("Enter");
  await expect(removeDialog(page)).toHaveAccessibleDescription("Lấy lại 48 MB trên đĩa máy chủ. Muốn dùng lại phải nhập lại tệp.");
  await expect(page.getByRole("button", { name: "Không xoá", exact: true })).toBeFocused(); // Enter lỡ tay thì không xoá gì.
  await page.keyboard.press("Escape");
  await expect(removeDialog(page)).toHaveCount(0);
  await expect(removeButton(page)).toBeFocused();
  expect(asked).toEqual([]);

  await page.keyboard.press("Enter");
  await page.keyboard.press("Tab");
  await page.keyboard.press("Enter");
  await expect(page.getByRole("button", { name: "Đang xoá…" })).toBeDisabled();
  await page.keyboard.press("Escape"); // Đang chờ kết quả thì hộp không đóng.
  await expect(removeDialog(page)).toBeVisible();
  release();
  await expect(removeDialog(page)).toHaveCount(0);
  await expect(page.getByRole("status").filter({ hasText: "Đã xoá Gói Agent 1.10.0." })).toBeVisible();
  await expect(page.getByRole("region", { name: "Gói Agent" })).toContainText("Chưa có gói loại này.");
  await expect(page.getByRole("heading", { name: "Gói cập nhật", level: 1 })).toBeFocused(); // Nút vừa bấm đã biến mất.
  expect(asked).toEqual([stored({}).id]);
});

// Agent Management dừng: dòng đứng ở "Đang xoá" và tự đổi khi có kết quả, vì trang tự đọc lại. Lần này bên kia trả lời
// là gói đang được dùng, nên lý do phải hiện ở dòng: người bấm không còn hộp thoại nào để xem.
test("Xoá gói khi Agent Management dừng: đang xoá, rồi hiện lý do bị từ chối", async ({ page }) => {
  await page.clock.install();
  let packages = [stored({})];
  await openWithRemoval(page, () => packages, async (route) => {
    packages = [stored({ state: "removing" })];
    await route.fulfill({ status: 202, json: { state: "removing" } });
  });
  await removeButton(page).click();
  await page.getByRole("button", { name: "Xoá gói", exact: true }).click();
  await expect(page.getByRole("status").filter({ hasText: "Server tự xoá nốt khi Agent Management trả lời." })).toBeVisible();
  await expect(agentRow(page)).toContainText("Đang xoá, chờ Agent Management");
  await expect(removeButton(page)).toHaveCount(0);
  packages = [stored({ uses: ["target"], remove_error: "PACKAGE_IN_USE" })];
  await expect(async () => {
    await page.clock.runFor(5_000);
    await expect(agentRow(page)).toContainText(/Dùng được.*Lần xoá gần nhất không được: gói đang là phiên bản đích của ít nhất một nhóm Máy\..*Phiên bản đích/, { timeout: 100 });
  }).toPass();
  await expect(removeButton(page)).toBeVisible();
});

test("Không xoá được thì hộp nói vì sao và để bấm lại; gói người khác vừa xoá thì chỉ báo", async ({ page }) => {
  let packages = [stored({})];
  let answer: { status: number; json: object } = { status: 409, json: { code: "PACKAGE_IN_USE" } };
  const asked = await openWithRemoval(page, () => packages, async (route) => {
    packages = [stored({ uses: ["target"], remove_error: "PACKAGE_IN_USE" })];
    await route.fulfill(answer);
  });
  await removeButton(page).click();
  const confirm = page.getByRole("button", { name: "Xoá gói", exact: true });
  await confirm.click();
  await expect(removeDialog(page).getByRole("alert")).toHaveText(/^Không xoá được: gói đang là phiên bản đích của ít nhất một nhóm Máy\./);
  await expect(agentRow(page)).toContainText("Phiên bản đích"); // Dòng phía sau hộp đã đọc lại.
  answer = { status: 403, json: { code: "FORBIDDEN" } };
  await confirm.click();
  await expect(removeDialog(page).getByRole("alert")).toHaveText("Chỉ Administrator có phạm vi toàn bộ nhóm xoá được gói.");
  answer = { status: 404, json: { code: "NOT_FOUND" } };
  await confirm.click();
  await expect(page.getByRole("status").filter({ hasText: "Gói Agent 1.10.0 không còn trong kho." })).toBeVisible();
  await expect(removeDialog(page)).toHaveCount(0);
  expect(asked).toHaveLength(3);
});

// Nút Xoá chỉ có với Administrator, vì hai vai trò kia không có quyền. Gói luật chỉ có nút khi Detection engine chưa giữ
// nó ("Đang chờ"), kể cả khi gói bị khoá; đã giao rồi thì gỡ ở trang Luật. Gói đang xoá thì chỉ còn chờ.
for (const role of ["administrator", "soc_analyst", "read_only"]) {
  test(`Nút Xoá gói đúng chỗ với ${role}`, async ({ page }) => {
    await mockAPI(page, role, () => ({ json: { ...emptyStore, packages: [
      stored({ id: "1" }), stored({ id: "2", version: "1.9.0", state: "removing" }), stored({ id: "3", version: "1.8.0", state: "locked" }),
      stored({ id: "4", kind: "content", version: "2.0.0", state: "missing" }),
      stored({ id: "5", kind: "rules", name: "windows-co-ban", version: "3.0.0", rule_review: "applied" }),
      stored({ id: "6", kind: "rules", name: "windows-co-ban", version: "3.1.0", rule_review: "pending" }),
      stored({ id: "7", kind: "rules", name: "windows-co-ban", version: "3.2.0", rule_review: "rejected" }),
      stored({ id: "8", kind: "rules", name: "windows-co-ban", version: "3.3.0", rule_review: "waiting", state: "locked" }),
    ] } }));
    await page.goto("/packages");
    await expect(page.getByRole("button", { name: /^Xem chi tiết / })).toHaveCount(8);
    const names = await page.getByRole("button", { name: /^Xoá / }).evaluateAll((buttons) => buttons.map((button) => button.getAttribute("aria-label")));
    expect(names).toEqual(role === "administrator"
      ? ["Xoá Gói Agent 1.10.0", "Xoá Gói Agent 1.8.0", "Xoá Bộ nhận diện 2.0.0", "Xoá Gói luật windows-co-ban 3.3.0"] : []);
  });
}

test("Cảnh báo khi Agent Management lâu chưa nhận danh sách gói", async ({ page }) => {
  await mockAPI(page, "read_only", () => ({ json: { ...emptyStore, catalog_overdue: true } }));
  await page.goto("/packages");
  await expect(page.getByText(/^Agent Management chưa nhận danh sách gói từ .*30\/12\/26.*\. Gói mới nhập chưa chọn được\.$/)).toBeVisible();
});

const partBytes = 4 * 1024 ** 2; // Cỡ mỗi phần, 06.20 mục 6.1.
const uploadId = "0b9b8f0e-3a55-4d4e-9d0a-6f1d3f6a7c11";
const packageFile = { name: "agent-1.1.0.edrpkg", mimeType: "application/octet-stream", buffer: Buffer.alloc(partBytes * 2 + 100, 7) };

// Một lượt nhập đúng hợp đồng; phần khác biệt đưa vào change.
const upload = (change: object) => ({
  id: uploadId, file_name: packageFile.name, size_bytes: packageFile.buffer.length, received_bytes: 0, state: "receiving",
  kind: "", name: "", version: "", released_at: null, file_count: 0, package_id: "", already_stored: false, signatures_added: false,
  error_code: "", error_detail: "", created_by: me, created_by_name: "quan-tri",
  created_at: "2027-01-12T02:10:00.000Z", updated_at: "2027-01-12T02:10:05.000Z", ...change,
});
type Upload = ReturnType<typeof upload>;
const known = { kind: "agent", version: "1.1.0", released_at: "2027-01-11T02:00:00.000Z", file_count: 3 }; // Biết sau phần đầu.

// Server giả cho lượt nhập, chạy đúng luật của 06.20 mục 6: nhận phần ở đúng chỗ, đủ byte thì kiểm rồi đưa gói vào kho.
class UploadServer {
  upload?: Upload; // Lượt gần nhất.
  packages: object[] = []; // Gói trong kho.
  parts: number[] = []; // Vị trí của mọi phần đã tới, kể cả phần bị ngắt.
  reject?: { error_code: string; error_detail: string }; // Đặt thì từ chối gói ngay phần đầu.
  offlineFrom = Infinity; // Phần từ vị trí này trở đi bị đứt mạng. Đặt trước khi gửi, để không đua với trang.
  hold?: { offset: number; until: Promise<void> }; // Phần ở offset đứng chờ tới khi until xong, để nhìn được lúc đang gửi.

  store = () => ({ json: { ...emptyStore, packages: this.packages, uploads: this.upload ? [this.upload] : [] } });

  handle = async (route: Route, path: string) => {
    const request = route.request();
    expect(request.method() === "GET" || request.headers()["x-csrf-token"]).toBeTruthy();
    if (path === "") {
      this.upload = upload(request.postDataJSON() as object);
    } else if (path === `/${uploadId}/content`) {
      const offset = Number(new URL(request.url()).searchParams.get("offset"));
      this.parts.push(offset);
      if (this.hold?.offset === offset) await this.hold.until;
      if (offset >= this.offlineFrom) return route.abort("internetdisconnected");
      expect(request.headers()["content-type"]).toBe("application/octet-stream");
      expect(offset).toBe(this.upload!.received_bytes);
      const received = offset + request.postDataBuffer()!.length;
      Object.assign(this.upload!, known, this.reject ? { state: "failed", ...this.reject }
        : { received_bytes: received, state: received === this.upload!.size_bytes ? "verifying" : "receiving" });
    } else if (path === `/${uploadId}/cancel`) {
      this.upload!.state = "cancelled";
    } else if (this.upload!.state === "verifying") {
      this.upload!.state = "done"; // Hỏi lại lần đầu là đã kiểm xong.
      this.packages = [stored({ version: "1.1.0" })];
    }
    await route.fulfill({ json: { upload: this.upload } });
  };
}

// Dựng trang của role với server giả và mở nó.
async function openStore(page: Page, server: UploadServer, role = "administrator") {
  await mockAPI(page, role, server.store, server.handle);
  await page.goto("/packages");
  await expect(page.getByRole("region", { name: "Gói Agent" })).toBeVisible();
}

// Chọn tệp qua nút name, đi đường của người dùng: bấm nút, trình duyệt mở hộp chọn tệp.
async function pick(page: Page, name: string, file = packageFile) {
  const [chooser] = await Promise.all([page.waitForEvent("filechooser"), page.getByRole("button", { name, exact: true }).click()]);
  await chooser.setFiles(file);
}

test("Nhập gói: thấy loại, phiên bản, giờ phát hành và cỡ trước khi gửi hết, xong thì gói vào kho", async ({ page }) => {
  const server = new UploadServer();
  let release!: () => void;
  server.hold = { offset: partBytes, until: new Promise((resolve) => { release = resolve; }) }; // Mới nhận được phần đầu.
  await openStore(page, server);
  await pick(page, "Nhập gói");
  const part = page.getByRole("region", { name: `Đang nhập ${packageFile.name}` });
  await expect(part).toContainText("Gói Agent 1.1.0, phát hành 11/01/2027, 3 tệp, 8 MB");
  await expect(part.getByRole("progressbar", { name: "Tiến độ gửi gói" })).toHaveAttribute("aria-valuenow", "49");
  await expect(part.getByRole("heading")).toBeFocused(); // Nút Nhập gói vừa biến mất.
  await expect(page.getByRole("button", { name: "Nhập gói", exact: true })).toHaveCount(0);
  await expect(page.getByRole("status").filter({ hasText: "Đang gửi gói." })).toHaveCount(1);
  release();
  await expect(page.getByText("Gói Agent 1.1.0: Đã nhập.")).toBeVisible();
  expect(server.parts).toEqual([0, partBytes, partBytes * 2]);
  await expect(page.getByRole("region", { name: "Gói Agent" }).getByRole("row").nth(1)).toContainText("1.1.0");
  await expect(page.getByRole("region", { name: "Lượt nhập gần đây" }).getByRole("row").nth(1)).toContainText(/agent-1\.1\.0\.edrpkg.*quan-tri.*Đã nhập\./);
  await expect(page.getByRole("heading", { name: "Gói cập nhật", level: 1 })).toBeFocused();
  await expect(page.getByRole("button", { name: "Nhập gói", exact: true })).toBeVisible();
});

test("Gói bị từ chối thì dừng ngay ở phần đầu và nói rõ vì sao", async ({ page }) => {
  const server = new UploadServer();
  server.reject = { error_code: "PACKAGE_SERVER_TOO_OLD", error_detail: "0.7.0" };
  await openStore(page, server);
  await pick(page, "Nhập gói");
  const reason = "Gói cần EDR Server từ phiên bản 0.7.0, server đang là 0.6.0. Hãy nâng cấp server trước.";
  await expect(page.getByRole("alert")).toHaveText(`Gói Agent 1.1.0: ${reason}`);
  await expect(page.getByRole("region", { name: "Lượt nhập gần đây" })).toContainText(reason);
  expect(server.parts).toEqual([0]);
  // Chọn tệp khác được ngay; kết quả cũ biến mất.
  server.reject = undefined;
  await pick(page, "Nhập gói");
  await expect(page.getByText("Gói Agent 1.1.0: Đã nhập.")).toBeVisible();
  await expect(page.getByRole("alert")).toHaveCount(0);
});

test("Mất mạng thì tự gửi lại đủ lượt, rồi hiện Gửi tiếp và đi tiếp từ chỗ đã gửi", async ({ page }) => {
  await page.clock.install();
  const server = new UploadServer();
  server.offlineFrom = partBytes; // Phần đầu tới nơi, phần thứ hai thì không.
  await openStore(page, server);
  await pick(page, "Nhập gói");
  // Đồng hồ giả của trang chạy nhanh qua các lần chờ 1, 2, 4, 8, 16, 30 giây.
  const resume = page.getByRole("button", { name: "Gửi tiếp", exact: true });
  await expect(async () => {
    await page.clock.runFor(30_000);
    await expect(resume).toBeVisible({ timeout: 100 });
  }).toPass();
  await expect(page.getByRole("alert")).toHaveText("Chưa gửi được tới EDR Server. Kiểm tra mạng rồi thử lại; phần đã gửi vẫn còn.");
  expect(server.parts).toEqual([0, ...Array<number>(7).fill(partBytes)]); // Phần thứ hai: lần đầu và sáu lần gửi lại.
  server.offlineFrom = Infinity;
  server.parts = [];
  await resume.click();
  await expect(page.getByRole("alert")).toHaveCount(0);
  await expect(async () => {
    await page.clock.runFor(1_000);
    await expect(page.getByText("Gói Agent 1.1.0: Đã nhập.")).toBeVisible({ timeout: 100 });
  }).toPass();
  expect(server.parts).toEqual([partBytes, partBytes * 2]);
});

test("Huỷ giữa lúc đang gửi", async ({ page }) => {
  const server = new UploadServer();
  await openStore(page, server);
  server.hold = { offset: 0, until: new Promise(() => undefined) }; // Phần đầu không bao giờ xong.
  await pick(page, "Nhập gói");
  await expect.poll(() => server.parts).toEqual([0]);
  await page.getByRole("button", { name: "Huỷ", exact: true }).click();
  await expect(page.getByText(`${packageFile.name}: Đã huỷ.`)).toBeVisible();
  await expect(page.getByRole("heading", { name: "Gói cập nhật", level: 1 })).toBeFocused();
  await expect(page.getByRole("button", { name: "Nhập gói", exact: true })).toBeVisible();
  expect(server.parts).toEqual([0]);
});

test("Lượt dở của mình: chọn lại đúng tệp thì gửi tiếp, tệp khác thì không gửi gì", async ({ page }) => {
  const server = new UploadServer();
  server.upload = upload({ ...known, received_bytes: partBytes });
  await openStore(page, server);
  const unfinished = page.getByRole("region", { name: `Lượt nhập ${packageFile.name}` });
  await expect(unfinished).toContainText(/Còn dở ở 49%, do bạn bắt đầu lúc \d\d:\d\d\. Chọn lại đúng tệp để gửi tiếp\./);
  await expect(page.getByRole("button", { name: "Nhập gói", exact: true })).toHaveCount(0);
  await pick(page, "Chọn tệp để gửi tiếp", { ...packageFile, name: "agent-1.2.0.edrpkg" });
  await expect(page.getByRole("alert")).toContainText("Tệp vừa chọn không phải tệp đang gửi dở.");
  expect(server.parts).toEqual([]);
  await pick(page, "Chọn tệp để gửi tiếp");
  await expect(page.getByText("Gói Agent 1.1.0: Đã nhập.")).toBeVisible();
  expect(server.parts).toEqual([partBytes, partBytes * 2]);
});

test("Lượt dở của người khác: nêu tên người đó, chỉ huỷ được", async ({ page }) => {
  const server = new UploadServer();
  server.upload = upload({ ...known, received_bytes: partBytes, created_by: "8767b332-a783-46d3-a8b8-1a2755469109", created_by_name: "truc-ca" });
  await openStore(page, server);
  const unfinished = page.getByRole("region", { name: `Lượt nhập ${packageFile.name}` });
  await expect(unfinished).toContainText("do truc-ca bắt đầu");
  await expect(unfinished.getByRole("button")).toHaveText(["Huỷ"]);
  await unfinished.getByRole("button", { name: "Huỷ" }).click();
  await expect(page.getByText("Gói Agent 1.1.0: Đã huỷ.")).toBeVisible();
  expect(server.upload!.state).toBe("cancelled");
});

// Người khác đang gửi: trang tự đọc lại nên thấy lượt đó xong mà không phải tải lại.
test("Lượt của người khác tự cập nhật trên trang", async ({ page }) => {
  await page.clock.install();
  const server = new UploadServer();
  server.upload = upload({ ...known, received_bytes: partBytes, created_by: "khac", created_by_name: "truc-ca" });
  await openStore(page, server);
  await expect(page.getByText("Còn dở ở 49%")).toBeVisible();
  server.upload.state = "done";
  server.packages = [stored({ version: "1.1.0" })];
  await expect(async () => {
    await page.clock.runFor(5_000);
    await expect(page.getByRole("region", { name: "Lượt nhập gần đây" })).toContainText("Đã nhập.", { timeout: 100 });
  }).toPass();
  await expect(page.getByRole("button", { name: "Nhập gói", exact: true })).toBeVisible();
});

// Console không biết phạm vi nhóm của tài khoản, nên Administrator bị giới hạn nhóm vẫn thấy nút; server từ chối.
test("Administrator bị giới hạn nhóm thấy lý do từ chối", async ({ page }) => {
  await mockAPI(page, "administrator", () => ({ json: emptyStore }), (route) => route.fulfill({ status: 403, json: { code: "FORBIDDEN" } }));
  await page.goto("/packages");
  await pick(page, "Nhập gói");
  await expect(page.getByRole("alert")).toHaveText("Chỉ Administrator có phạm vi toàn bộ nhóm nhập được gói, và chỉ người bắt đầu lượt gửi tiếp được.");
  await expect(page.getByRole("button", { name: "Nhập gói", exact: true })).toBeVisible();
});

for (const colorScheme of ["light", "dark"] as const) {
  test(`trang Gói cập nhật đạt axe trên màn hình hẹp, nền ${colorScheme}`, async ({ page }) => {
    await page.emulateMedia({ colorScheme });
    await page.setViewportSize({ width: 390, height: 844 });
    await mockAPI(page, "administrator", () => ({ json: {
      ...emptyStore, packages: [stored({}), stored({ id: "2", version: "1.9.0", state: "missing", uses: ["target"], remove_error: "PACKAGE_IN_USE" })],
      uploads: [upload({ ...known, received_bytes: partBytes }), upload({ id: "2", state: "failed", error_code: "PACKAGE_SIGNATURE" })],
    } }));
    await page.goto("/packages");
    await expect(page.getByRole("region", { name: `Lượt nhập ${packageFile.name}` })).toBeVisible();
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
