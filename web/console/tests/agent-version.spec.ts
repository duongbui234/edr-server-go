// Phiên bản Agent đích trên trang Nhóm (06.21 mục 15), với API giả theo khuôn của mục 12.4.
import { fileURLToPath } from "node:url";
import { expect, test, type Page } from "@playwright/test";
import { rootGroupID, type AgentVersion, type GroupPolicy, type UpgradeImpact } from "../src/groups/contracts";
import { accounting, exampleTree, impact, open, outcome, own, people, policy, problem, ref, savedAt, warehouse, type Sent } from "./group-page";

test.use({ timezoneId: "Asia/Ho_Chi_Minh" });

const root = ref(rootGroupID, "Toàn tổ chức");
const halt = { halt_id: "7a2e0c11-0b1d-4a53-8d0f-2f6f8f1c9b22", halted_at: "2026-12-28T16:40:00Z", failed: 9, tried: 40 };
const versions: AgentVersion[] = [
  { version: "1.2.0", available: true, halt }, { version: "1.1.0", available: true, halt: null }, { version: "1.0.0", available: true, halt: null },
];
const counts = (on_target: number, waiting: number, failed = 0, unsupported = 0) => ({
  on_target, waiting, downloading: 0, restarting: 0, failed, higher: 0, unsupported,
});
const upgrade: UpgradeImpact = { upgrade: 19, downgrade: 2, on_target: 0, unsupported: 1, download_bytes: 19 * 100 * 1024 ** 2, machines: 22 };

// Đích của một nhóm: own là phần nhóm tự đặt, effective là phần đang có hiệu lực.
const target = (
  setting: NonNullable<GroupPolicy["agent_version"]>, effective: Partial<NonNullable<GroupPolicy["effective_agent_version"]>>,
): Pick<GroupPolicy, "agent_version" | "effective_agent_version"> => ({
  agent_version: setting,
  effective_agent_version: { version: null, source: null, locked_by: null, available: false, halted: false, ...effective },
});
const inheritsRoot = target({ mode: "inherit", version: null, locked: false }, { version: "1.0.0", source: root, available: true });

// Cây có đích ở nhánh Kế toán: 28/38 Máy của Kế toán và 2/4 Máy của Kế toán kho đã lên.
function upgradingTree() {
  const tree = exampleTree();
  tree.groups.find((node) => node.group_id === accounting)!.upgrade = counts(28, 8, 1, 1);
  tree.groups.find((node) => node.group_id === warehouse)!.upgrade = counts(2, 2);
  return tree;
}

const section = (page: Page) => page.getByRole("region", { name: "Phiên bản Agent đích" });
const save = (page: Page) => section(page).getByRole("button", { name: "Lưu phiên bản Agent đích" });
const dialog = (page: Page) => page.getByRole("dialog", { name: "Lưu phiên bản Agent đích của Kế toán?" });

// Đích do chính Kế toán đặt, đang có hiệu lực.
const ownTarget = (version: string) => own(accounting, "Kế toán", target({ mode: "version", version, locked: false }, {
  version, source: ref(accounting, "Kế toán"), available: true,
}));

// Câu trả lời của lượt ghi khi có Máy chạy bản cao hơn đích. Như server: chỉ lượt kèm xác nhận mới tính tải cho Máy sẽ hạ.
// count đọc lại ở mỗi lượt để bài thử đổi số Máy giữa chừng; groups là số nhóm đổi đích, 0 khi chỉ xác nhận hạ.
const higherReplies = (count: () => { downgrade: number; machines: number }, groups = 1) => (sent: Sent) => {
  const { downgrade, machines } = count();
  return outcome(sent.body.dry_run ? 3 : 4, {
    groups, machines: groups && machines, unsupported_machines: 0,
    upgrade: { upgrade: 0, downgrade, on_target: machines - downgrade, unsupported: 0, machines,
      download_bytes: sent.body.confirm_downgrade ? downgrade * 100 * 1024 ** 2 : 0 },
  });
};
const downgradeBox = (page: Page) => page.getByRole("dialog").getByRole("group", { name: "Đây là hạ phiên bản." });

// Phục vụ GET /agent-versions; đổi list của kết quả để đổi câu trả lời kế tiếp, null là 503.
async function serveVersions(page: Page, list: AgentVersion[] | null = versions) {
  const state = { list, reads: 0 };
  await page.route("**/api/v1/agent-versions", (route) => {
    state.reads++;
    return state.list ? route.fulfill({ json: { versions: state.list } }) : route.fulfill({ status: 503, json: { code: "TEMPORARILY_UNAVAILABLE" } });
  });
  return state;
}

test("đặt phiên bản đích: chỉ mời bản dùng được, thấy số Máy sẽ nâng cấp rồi mới lưu", async ({ page }) => {
  const server = await open(page, { policies: { [accounting]: own(accounting, "Kế toán", inheritsRoot) } });
  const catalog = await serveVersions(page);
  server.write = (sent) => outcome(sent.body.dry_run ? 3 : 4, { groups: 2, machines: 42, unsupported_machines: 1, upgrade });
  await page.goto("/groups/" + accounting);

  await expect(section(page)).toContainText("Phiên bản 1.0.0. Kế thừa từ Toàn tổ chức.");
  await expect(section(page).getByRole("radio", { name: "Theo đích của nhóm cha" })).toBeChecked();
  await expect(save(page)).toBeDisabled();
  expect(catalog.reads).toBe(1); // Trang đọc một lần cho dải báo khoá; ô chọn chưa mở thì không đọc thêm.

  await section(page).getByRole("radio", { name: "Đặt phiên bản" }).check();
  const select = section(page).getByRole("combobox", { name: "Phiên bản" });
  await expect(select).toHaveValue("1.0.0"); // Điền sẵn đích đang có hiệu lực.
  await expect(select.getByRole("option")).toHaveText(["Chọn phiên bản", "1.2.0 (đang ngừng)", "1.1.0", "1.0.0"]);
  await expect(select.getByRole("option", { name: "1.2.0 (đang ngừng)" })).toBeDisabled();
  await select.selectOption("1.1.0");
  await save(page).click();

  await expect(dialog(page)).toContainText("Phần của nhóm này sẽ là: Phiên bản 1.1.0.");
  await expect(dialog(page).getByRole("status")).toHaveText("2 nhóm, 42 Máy sẽ đổi phiên bản Agent đích. 19 Máy sẽ nâng cấp lên 1.1.0, "
    + "tải khoảng 1,9 GB. 2 Máy đang chạy bản cao hơn giữ nguyên. 1 Máy có Agent chưa hỗ trợ nên không đổi.");
  await dialog(page).getByRole("button", { name: "Lưu" }).click();
  await expect(section(page).getByText("Đã lưu phiên bản 4.")).toBeVisible();
  const body = { expected_version: 3, agent_version: { mode: "version", version: "1.1.0", locked: false }, confirmed_losses: null };
  expect(server.sent).toEqual([true, false].map((dry_run) => ({ method: "PUT", path: `/${accounting}/policy`, body: { ...body, dry_run } })));
});

test("giữ nguyên bản đang chạy và khoá cho nhóm dưới gửi đúng mục này", async ({ page }) => {
  const server = await open(page, { policies: { [accounting]: own(accounting, "Kế toán", inheritsRoot) } });
  server.write = () => outcome(3, { upgrade: { ...upgrade, upgrade: 0, downgrade: 0, unsupported: 0, download_bytes: 0 } });
  await page.goto("/groups/" + accounting);
  await section(page).getByRole("radio", { name: "Giữ nguyên bản đang chạy" }).check();
  await section(page).getByRole("checkbox", { name: "Khoá phiên bản đích cho các nhóm bên dưới" }).check();
  await save(page).click();
  await expect(dialog(page)).toContainText("Phần của nhóm này sẽ là: Giữ nguyên bản đang chạy, khoá cho các nhóm bên dưới.");
  await expect(dialog(page).getByRole("status")).toContainText("Không Máy nào sẽ nâng cấp.");
  expect(server.sent[0]!.body.agent_version).toEqual({ mode: "keep", version: null, locked: true });
});

test("chưa chọn phiên bản thì báo ở ô và chưa gửi gì; kho trống thì chỉ đường nhập gói", async ({ page }) => {
  const server = await open(page);
  const catalog = await serveVersions(page);
  await page.goto("/groups/" + accounting);
  await expect(section(page)).toContainText("Chưa đặt đích, Máy giữ bản đang chạy.");
  await section(page).getByRole("radio", { name: "Đặt phiên bản" }).check();
  const select = section(page).getByRole("combobox", { name: "Phiên bản" });
  await expect(select).toHaveValue(""); // Không có đích nào để điền sẵn.
  await save(page).click();
  await expect(section(page).getByText("Chọn một phiên bản.")).toBeVisible();
  await expect(select).toHaveAttribute("aria-invalid", "true");
  await expect(select).toBeFocused();
  expect(server.sent).toEqual([]);

  catalog.list = [];
  await page.getByRole("navigation", { name: "Cây nhóm" }).getByRole("link", { name: "Nhân sự", exact: true }).click();
  await page.getByRole("button", { name: "Bỏ và đi tiếp" }).click(); // Đang sửa dở nên trang hỏi.
  await section(page).getByRole("radio", { name: "Đặt phiên bản" }).check();
  await expect(section(page)).toContainText("Kho chưa có gói Agent nào dùng được. Nhập gói ở trang Gói cập nhật.");
  await save(page).click(); // Không có ô nào để chỉ vào, nên câu lỗi phải tự báo.
  await expect(section(page).getByRole("alert")).toHaveText("Chọn một phiên bản.");
  expect(server.sent).toEqual([]);
});

test("đọc danh sách phiên bản lỗi thì thử lại được; gói vừa bị xoá thì đọc lại danh sách", async ({ page }) => {
  const server = await open(page);
  const catalog = await serveVersions(page, null);
  server.write = () => problem(409, "AGENT_VERSION_UNAVAILABLE");
  await page.goto("/groups/" + accounting);
  await section(page).getByRole("radio", { name: "Đặt phiên bản" }).check();
  await expect(section(page).getByRole("alert")).toContainText("Chưa đọc được danh sách phiên bản.");
  catalog.list = versions;
  await section(page).getByRole("button", { name: "Thử lại danh sách phiên bản" }).click();
  await section(page).getByRole("combobox", { name: "Phiên bản" }).selectOption("1.1.0");

  catalog.list = versions.filter(({ version }) => version !== "1.1.0"); // Người khác vừa xoá gói 1.1.0.
  const before = catalog.reads;
  await save(page).click();
  await expect(dialog(page)).toHaveCount(0);
  await expect(section(page).getByRole("alert")).toHaveText("Phiên bản này không còn trong kho gói. Chọn bản khác.");
  await expect.poll(() => catalog.reads).toBeGreaterThan(before);
});

test("cây và trang nhóm hiện tiến độ gồm nhóm con; gói không còn trong kho thì nói rõ", async ({ page }) => {
  await open(page, {
    tree: upgradingTree(),
    policies: { [accounting]: own(accounting, "Kế toán", target({ mode: "version", version: "1.0.0", locked: true }, {
      version: "1.0.0", source: ref(accounting, "Kế toán"), locked_by: ref(accounting, "Kế toán"),
    })) },
  });
  await page.goto("/groups/" + accounting);
  const tree = page.getByRole("navigation", { name: "Cây nhóm" });
  await expect(tree.getByRole("listitem").filter({ hasText: "Kế toán kho" }).last()).toContainText("2/4 đã lên");
  await expect(tree.getByText("30/42 đã lên ở Kế toán, gồm nhóm con")).toBeVisible();
  await expect(tree.getByRole("link", { name: "1 lỗi nâng cấp ở Kế toán, gồm nhóm con" })).toHaveAttribute("href", `/machines?group_id=${accounting}&upgrade_state=failed`);
  await expect(tree.getByText("đã lên ở Nhân sự", { exact: false })).toHaveCount(0); // Nhóm không có đích thì không hiện.

  await expect(section(page)).toContainText("Phiên bản 1.0.0. Đặt riêng cho nhóm này.");
  await expect(section(page)).toContainText("Nhóm này đang khoá phiên bản Agent đích cho các nhóm bên dưới.");
  await expect(section(page)).toContainText("Gói 1.0.0 không còn trong kho nên Máy chưa nhận được. Nhập lại gói hoặc chọn bản khác.");
  await expect(section(page)).toContainText("Gồm nhóm con: 30/42 Máy đã lên đích, 1 Máy lỗi, 1 Máy có Agent chưa hỗ trợ.");
});

// 06.21 việc mở 5: dời nhóm xuống dưới một nhóm có đích khác là đổi đích của cả nhánh.
test("hộp dời nhóm nói số Máy sẽ nâng cấp trước khi xác nhận", async ({ page }) => {
  const server = await open(page);
  server.write = () => ({ json: { group: null, impact: impact({ unsupported_machines: 0, upgrade }) } });
  await page.goto("/groups/" + accounting);
  await page.getByRole("button", { name: "Dời", exact: true }).click();
  await page.getByLabel("Nhóm cha mới").selectOption(people);
  await page.getByRole("button", { name: "Xem ảnh hưởng" }).click();
  await expect(page.getByRole("dialog", { name: "Dời Kế toán vào dưới Nhân sự?" }).getByRole("status")).toHaveText(
    "2 nhóm, 42 Máy sẽ đổi policy. 19 Máy sẽ nâng cấp, tải khoảng 1,9 GB. 2 Máy đang chạy bản cao hơn giữ nguyên.");
  expect(server.sent.map(({ body }) => body.dry_run)).toEqual([true]); // Mới xem trước, chưa dời.
});

test("nhóm phía trên khoá thì không sửa được; Read-only không có biểu mẫu", async ({ page }) => {
  await open(page, { policies: { [accounting]: own(accounting, "Kế toán", target({ mode: "inherit", version: null, locked: false }, {
    version: "1.0.0", source: root, locked_by: root, available: true,
  })) } });
  await page.goto("/groups/" + accounting);
  await expect(section(page)).toContainText("Toàn tổ chức đang khoá phiên bản Agent đích.");
  await expect(section(page).getByRole("radio", { name: "Đặt phiên bản" })).toBeDisabled();
  await expect(save(page)).toBeDisabled();

  const reader = await page.context().newPage();
  await open(reader, { role: "read_only", policies: { [accounting]: own(accounting, "Kế toán", inheritsRoot) } });
  await reader.goto("/groups/" + accounting);
  await expect(section(reader)).toContainText("Phiên bản 1.0.0. Kế thừa từ Toàn tổ chức.");
  await expect(section(reader).getByRole("form")).toHaveCount(0);
  await expect(section(reader).getByRole("radio")).toHaveCount(0);
});

test("lịch sử nói đích trước và sau; quay về thấy đích sẽ đặt và số Máy sẽ nâng cấp", async ({ page }) => {
  const server = await open(page, {
    versions: [
      { version: 3, created_at: savedAt, created_by_name: "hoa", origin: "save", restored_from: null, cause: null },
      { version: 2, created_at: savedAt, created_by_name: "hoa", origin: "save", restored_from: null, cause: null },
    ],
    details: { 2: {
      scan_schedule: { value: null, locked: false }, previous_scan_schedule: { value: null, locked: false },
      agent_version: { mode: "version", version: "1.1.0", locked: false }, previous_agent_version: { mode: "keep", version: null, locked: false },
    } },
  });
  server.write = () => outcome(4, { unsupported_machines: 0, upgrade: { ...upgrade, downgrade: 0, unsupported: 0 } });
  await page.goto("/groups/" + accounting);
  const history = page.getByRole("region", { name: "Lịch sử" });
  await history.getByRole("button", { name: /^Bản 2/ }).click();
  await expect(history).toContainText(/Phiên bản Agent đích\s*Trước\s*Giữ nguyên bản đang chạy\s*Sau\s*Phiên bản 1\.1\.0/);
  await history.getByRole("button", { name: "Quay về bản này" }).click();
  const restore = page.getByRole("dialog", { name: "Quay về bản 2?" });
  await expect(restore).toContainText("Phiên bản Agent đích sẽ là: Phiên bản 1.1.0.");
  await expect(restore.getByRole("status")).toHaveText("2 nhóm, 42 Máy sẽ đổi policy. 19 Máy sẽ nâng cấp lên 1.1.0, tải khoảng 1,9 GB.");
  expect(server.sent[0]!.body).toEqual({ expected_version: 3, includes_agent_version: true, dry_run: true, confirmed_losses: null });
});

test("đặt đích thấp hơn: hộp nói rõ đây là hạ phiên bản và số Máy, đánh dấu thì mới gửi xác nhận", async ({ page }) => {
  const server = await open(page, { policies: { [accounting]: ownTarget("1.1.0") } });
  await serveVersions(page);
  server.write = higherReplies(() => ({ downgrade: 2, machines: 22 }));
  await page.goto("/groups/" + accounting);
  await section(page).getByRole("combobox", { name: "Phiên bản" }).selectOption("1.0.0");
  await save(page).click();

  await expect(downgradeBox(page)).toContainText("Đây là hạ phiên bản. 2 trên 22 Máy đang chạy bản cao hơn 1.0.0.");
  const agree = downgradeBox(page).getByRole("checkbox", { name: "Hạ các Máy này về 1.0.0" });
  await expect(agree).not.toBeChecked();
  await expect(dialog(page).getByRole("status")).toContainText("2 Máy đang chạy bản cao hơn giữ nguyên.");
  await agree.check();
  await expect(dialog(page).getByRole("status")).toContainText("2 Máy sẽ hạ về 1.0.0. Tải khoảng 200 MB.");
  await dialog(page).getByRole("button", { name: "Lưu" }).click();
  await expect(section(page).getByText("Đã lưu phiên bản 4.")).toBeVisible();

  const body = { expected_version: 3, agent_version: { mode: "version", version: "1.0.0", locked: false }, confirmed_losses: null };
  expect(server.sent.map(({ body }) => body)).toEqual([
    { ...body, dry_run: true },
    { ...body, dry_run: true, confirm_downgrade: true },
    { ...body, dry_run: false, confirm_downgrade: true, confirm_downgrade_machines: 22 },
  ]);
});

test("nhóm vừa thêm Máy lúc lưu: trang hiện số mới, bỏ dấu chọn và chờ đồng ý lại", async ({ page }) => {
  const server = await open(page, { policies: { [accounting]: ownTarget("1.1.0") } });
  await serveVersions(page);
  let count = { downgrade: 2, machines: 22 };
  const answer = higherReplies(() => count);
  server.write = (sent) => sent.body.dry_run || sent.body.confirm_downgrade_machines === count.machines
    ? answer(sent) : problem(409, "DOWNGRADE_COUNT_CHANGED");
  await page.goto("/groups/" + accounting);
  await section(page).getByRole("combobox", { name: "Phiên bản" }).selectOption("1.0.0");
  await save(page).click();
  const agree = downgradeBox(page).getByRole("checkbox", { name: "Hạ các Máy này về 1.0.0" });
  await agree.check();
  await expect(dialog(page).getByRole("status")).toContainText("2 Máy sẽ hạ về 1.0.0.");

  count = { downgrade: 3, machines: 23 }; // Một Máy đang chạy bản cao vừa vào nhóm.
  await dialog(page).getByRole("button", { name: "Lưu" }).click();
  await expect(dialog(page).getByRole("alert")).toHaveText("Nhóm vừa có thêm Máy, xem lại trước khi hạ.");
  await expect(downgradeBox(page)).toContainText("3 trên 23 Máy đang chạy bản cao hơn 1.0.0.");
  await expect(agree).not.toBeChecked();
  await expect(dialog(page).getByRole("status")).toContainText("3 Máy đang chạy bản cao hơn giữ nguyên.");

  await agree.check();
  await dialog(page).getByRole("button", { name: "Lưu" }).click();
  await expect(section(page).getByText("Đã lưu phiên bản 4.")).toBeVisible();
  expect(server.sent.at(-1)!.body).toMatchObject({ dry_run: false, confirm_downgrade: true, confirm_downgrade_machines: 23 });
});

test("Máy cao hơn đích của chính nhóm: Hạ các Máy này chỉ xác nhận hạ, đích không đổi", async ({ page }) => {
  const tree = exampleTree();
  tree.groups.find((node) => node.group_id === accounting)!.upgrade = { ...counts(36, 0), higher: 2 };
  const server = await open(page, { tree, policies: { [accounting]: ownTarget("1.0.0") } });
  await serveVersions(page);
  server.write = higherReplies(() => ({ downgrade: 2, machines: 42 }), 0);
  await page.goto("/groups/" + accounting);
  const lower = section(page).getByRole("button", { name: "Hạ các Máy này" });
  const lock = section(page).getByRole("checkbox", { name: "Khoá phiên bản đích cho các nhóm bên dưới" });

  // Đang sửa dở thì chưa hạ được: hộp xác nhận dùng thiết đặt đã lưu, không phải thứ đang nhập.
  await lock.check();
  await expect(lower).toBeDisabled();
  await expect(lower).toHaveAccessibleDescription("Lưu hoặc bỏ phần đang sửa rồi mới hạ được.");
  await lock.uncheck();
  await lower.click();

  const confirm = page.getByRole("dialog", { name: "Hạ các Máy của Kế toán về 1.0.0?" });
  const submit = confirm.getByRole("button", { name: "Xác nhận hạ" });
  await expect(confirm.getByRole("status")).toContainText("Đích không đổi.");
  await expect(submit).toBeDisabled();
  await confirm.getByRole("checkbox", { name: "Hạ các Máy này về 1.0.0" }).check();
  await expect(confirm.getByRole("status")).toHaveText("Đích không đổi. 2 Máy sẽ hạ về 1.0.0. Tải khoảng 200 MB.");
  await submit.click();
  await expect(section(page).getByText("Đã lưu phiên bản 4.")).toBeVisible();
  expect(server.sent.at(-1)!.body).toEqual({
    expected_version: 3, agent_version: { mode: "version", version: "1.0.0", locked: false }, confirmed_losses: null,
    dry_run: false, confirm_downgrade: true, confirm_downgrade_machines: 42,
  });
});

test("đích kế thừa mà có Máy cao hơn: trang chỉ sang nhóm đã đặt đích", async ({ page }) => {
  const tree = exampleTree();
  tree.groups.find((node) => node.group_id === warehouse)!.upgrade = { ...counts(3, 0), higher: 1 };
  await open(page, { tree, policies: { [warehouse]: policy(target({ mode: "inherit", version: null, locked: false }, {
    version: "1.0.0", source: ref(accounting, "Kế toán"), available: true,
  })) } });
  await page.goto("/groups/" + warehouse);
  await expect(section(page)).toContainText("Muốn hạ các Máy cao hơn đích thì hạ ở Kế toán, nơi đặt đích này, hoặc đặt đích riêng cho nhóm này.");
  await expect(section(page).getByRole("link", { name: "Kế toán", exact: true })).toHaveAttribute("href", "/groups/" + accounting);
  await expect(section(page).getByRole("button", { name: "Hạ các Máy này" })).toHaveCount(0);
});

test("quay về một bản có đích thấp hơn: đánh dấu ô hạ thì lần quay về mới kèm xác nhận", async ({ page }) => {
  const server = await open(page, {
    versions: [
      { version: 3, created_at: savedAt, created_by_name: "hoa", origin: "save", restored_from: null, cause: null },
      { version: 2, created_at: savedAt, created_by_name: "hoa", origin: "save", restored_from: null, cause: null },
    ],
    details: { 2: {
      scan_schedule: { value: null, locked: false }, previous_scan_schedule: { value: null, locked: false },
      agent_version: { mode: "version", version: "1.0.0", locked: false }, previous_agent_version: { mode: "keep", version: null, locked: false },
    } },
  });
  server.write = higherReplies(() => ({ downgrade: 2, machines: 22 }));
  await page.goto("/groups/" + accounting);
  const history = page.getByRole("region", { name: "Lịch sử" });
  await history.getByRole("button", { name: /^Bản 2/ }).click();
  await history.getByRole("button", { name: "Quay về bản này" }).click();
  const restore = page.getByRole("dialog", { name: "Quay về bản 2?" });
  // Không đánh dấu vẫn quay về được: đích đổi, còn Máy đang chạy bản cao hơn giữ nguyên.
  await expect(restore.getByRole("button", { name: "Quay về", exact: true })).toBeEnabled();
  await downgradeBox(page).getByRole("checkbox", { name: "Hạ các Máy này về 1.0.0" }).check();
  await expect(restore.getByRole("status")).toContainText("2 Máy sẽ hạ về 1.0.0.");
  await restore.getByRole("button", { name: "Quay về", exact: true }).click();
  await expect(restore).toHaveCount(0);
  expect(server.sent.at(-1)!.body).toEqual({
    expected_version: 3, includes_agent_version: true, confirmed_losses: null, dry_run: false, confirm_downgrade: true, confirm_downgrade_machines: 22,
  });
});

for (const colorScheme of ["light", "dark"] as const) {
  test(`mục Phiên bản Agent đích đạt axe trên màn hình hẹp, nền ${colorScheme}`, async ({ page }) => {
    await page.emulateMedia({ colorScheme });
    await page.setViewportSize({ width: 390, height: 844 });
    const tree = upgradingTree();
    tree.groups.find((node) => node.group_id === accounting)!.upgrade!.higher = 2; // Để có nút và hộp hạ phiên bản.
    const server = await open(page, {
      tree,
      policies: { [accounting]: own(accounting, "Kế toán", target({ mode: "version", version: "1.0.0", locked: false }, {
        version: "1.0.0", source: ref(accounting, "Kế toán"), halted: true,
      })) },
    });
    await serveVersions(page);
    server.write = higherReplies(() => ({ downgrade: 2, machines: 42 }), 0);
    await page.goto("/groups/" + accounting);
    await expect(section(page).getByRole("combobox", { name: "Phiên bản" })).toHaveValue("1.0.0");
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
    await page.addScriptTag({ path: fileURLToPath(import.meta.resolve("axe-core/axe.min.js")) });
    const violations = (context: string) => page.evaluate(async (context) => {
      const { axe } = window as unknown as { axe: { run: (context: string, options: object) => Promise<{ violations: { id: string; nodes: { html: string }[] }[] }> } };
      const result = await axe.run(context, { runOnly: ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa"] });
      return result.violations.map(({ id, nodes }) => `${id}: ${nodes.map(({ html }) => html).join(" ")}`);
    }, context);
    expect(await violations("#main-content")).toEqual([]);
    await section(page).getByRole("button", { name: "Hạ các Máy này" }).click();
    await expect(downgradeBox(page)).toBeVisible();
    expect(await violations("dialog[open]")).toEqual([]);
  });
}
