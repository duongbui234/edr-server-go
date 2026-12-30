// Loại trừ quét và chặn ứng dụng trên trang Nhóm (LLD 9.4 mục 10) với API giả theo khuôn của mục 8.4.
import { expect, test, type Page } from "@playwright/test";
import { rootGroupID, type EffectiveEntry, type GroupPolicy, type ListSetting, type PolicyEntry, type PolicyVersion } from "../src/groups/contracts";
import {
  accounting, digest, history, impact, inherit, lunch, now, open, outcome, outside, own, people, policy, problem, ref, root, savedAt, schedule, tree,
  unavailable, warehouse,
} from "./group-page";

test.use({ timezoneId: "Asia/Ho_Chi_Minh" });

const backup: PolicyEntry = { kind: "folder", value: "D:\\SaoLuu", note: "sao lưu đêm làm máy chậm" };
const ketoan: PolicyEntry = { kind: "file", value: "C:\\KeToan\\ketoan.exe", note: "hãng xác nhận sạch" };
const psexec: PolicyEntry = { kind: "sha256", value: "a".repeat(64), note: "cấm công cụ quản trị từ xa" };
const accountingRef = ref(accounting, "Kế toán");
const list = (entries: PolicyEntry[], locked = false): ListSetting => ({ entries, locked });
const from = (source: EffectiveEntry["source"], ...entries: PolicyEntry[]): EffectiveEntry[] => entries.map((entry) => ({ ...entry, source }));
// Policy của nhóm Kế toán: loại trừ một thư mục, và kế thừa một mục chặn của nhóm gốc.
const example = (change: Partial<GroupPolicy> = {}): GroupPolicy => policy({
  version: 3, saved_at: savedAt, saved_by_name: "hoa", scan_exclusions: list([backup]),
  effective_exclusions: { entries: from(accountingRef, backup), locked_by: null }, effective_blocks: { entries: from(root, psexec), locked_by: null }, ...change,
});

const exclusions = (page: Page) => page.getByRole("region", { name: "Loại trừ quét" });
const blocks = (page: Page) => page.getByRole("region", { name: "Chặn ứng dụng" });
const ownRows = (page: Page, name: "Loại trừ quét" | "Chặn ứng dụng") => page.getByRole("group", { name: `${name} của nhóm này` }).locator("tbody tr");
const changeForm = (page: Page) => exclusions(page).getByRole("form", { name: "Sửa một mục loại trừ quét" });
const saveDialog = (page: Page, name: string) => page.getByRole("dialog", { name: `Lưu ${name} của Kế toán?` });

test("chỉ dùng bàn phím: thêm một thư mục dán có dấu nháy, xem ảnh hưởng rồi lưu; chỉ gửi đúng mục đang sửa", async ({ page, context }) => {
  await context.grantPermissions(["clipboard-read", "clipboard-write"]);
  await page.clock.setFixedTime(new Date(now));
  const server = await open(page);
  const setting = list([{ kind: "folder", value: "D:\\Sao Luu", note: "sao lưu đêm" }]);
  server.write = ({ body }) => {
    if (body.dry_run) return outcome(3);
    server.policies[accounting] = own(accounting, "Kế toán", { version: 4, scan_exclusions: setting, effective_exclusions: { entries: from(accountingRef, ...setting.entries), locked_by: null } });
    return outcome(4);
  };
  await page.goto("/groups/" + accounting);
  await expect(exclusions(page)).toContainText("0/500 mục đang có hiệu lực, tính chung hai danh sách.");
  await expect(exclusions(page)).toContainText("Nhóm này chưa có mục riêng nào.");
  const save = exclusions(page).getByRole("button", { name: "Lưu loại trừ quét" });
  await expect(save).toBeDisabled();

  const form = exclusions(page).getByRole("form", { name: "Thêm mục loại trừ quét" });
  await expect(form.getByLabel("Loại").getByRole("option")).toHaveText(["Thư mục", "Tệp", "SHA-256"]);
  await form.getByLabel("Loại").focus();
  await page.keyboard.press("Tab");
  const value = form.getByLabel("Đường dẫn thư mục");
  await expect(value).toBeFocused();
  await expect(value).toHaveAccessibleDescription(/Ghi đường dẫn thật/);
  await page.evaluate(() => navigator.clipboard.writeText('"d:/Sao Luu/"')); // "Copy as path" của Windows bọc dấu nháy.
  await page.keyboard.press("ControlOrMeta+v");
  await expect(value).toHaveValue("d:/Sao Luu/");
  await page.keyboard.press("Enter"); // Thiếu ghi chú.
  await expect(form.getByLabel("Ghi chú")).toHaveAccessibleDescription(/Ghi chú vì sao có mục này\./);
  await expect(form.getByLabel("Ghi chú")).toBeFocused();
  await page.keyboard.type("sao lưu đêm");
  await page.keyboard.press("Enter");

  await expect(ownRows(page, "Loại trừ quét")).toHaveText([/Thư mục.*D:\\Sao Luu.*Chưa lưu.*sao lưu đêm/]);
  await expect(exclusions(page).getByText("Đã thêm D:\\Sao Luu vào danh sách, chưa lưu.")).toBeVisible();
  await expect(value).toBeFocused(); // Sẵn sàng cho mục kế tiếp.
  await expect(value).toHaveValue("");
  expect(server.sent).toEqual([]);

  await save.focus();
  await page.keyboard.press("Enter");
  const dialog = saveDialog(page, "loại trừ quét");
  await expect(dialog).toContainText("Thêm 1 mục");
  await expect(dialog.getByRole("listitem")).toHaveText(["Thư mục D:\\Sao Luu (sao lưu đêm)"]);
  await expect(dialog.getByRole("status")).toHaveText("2 nhóm, 42 Máy sẽ đổi loại trừ quét. 3 Máy có Agent chưa hỗ trợ nên không đổi.");
  await dialog.getByRole("button", { name: "Lưu" }).focus();
  await page.keyboard.press("Enter");
  await expect(exclusions(page).getByText("Đã lưu phiên bản 4.")).toBeFocused();
  await expect(exclusions(page)).toContainText("1/500 mục đang có hiệu lực");
  await expect(blocks(page)).toContainText("1/500 mục đang có hiệu lực");
  await expect(exclusions(page).getByText("Chưa lưu", { exact: true })).toHaveCount(0);
  await expect(save).toBeDisabled();
  // Không gửi lịch và chặn ứng dụng: vắng là giữ nguyên.
  expect(server.sent).toEqual([true, false].map((dry_run) => ({ method: "PUT", path: `/${accounting}/policy`,
    body: { expected_version: 3, scan_exclusions: setting, dry_run, confirmed_losses: null } })));
});

test("mục bị từ chối nói cách sửa ngay tại dòng; mở ra sửa thì lý do ở đúng ô", async ({ page }) => {
  const server = await open(page, { policies: { [accounting]: example() } });
  server.write = ({ body }) => {
    const { entries } = body.app_blocks as ListSetting;
    if (entries[0]!.value === "psexec.exe") return problem(400, "POLICY_ENTRY_INVALID", { entries: [
      { section: "app_blocks", index: 0, reason: "not_absolute" }, { section: "app_blocks", index: 2, reason: "duplicate" },
    ] });
    return outcome(3);
  };
  await page.goto("/groups/" + accounting);
  const form = blocks(page).getByRole("form", { name: "Thêm mục chặn ứng dụng" });
  await expect(form.getByLabel("Loại").getByRole("option")).toHaveText(["Tệp", "SHA-256"]);
  const add = async (kind: string, field: string, value: string) => {
    await form.getByLabel("Loại").selectOption({ label: kind });
    await form.getByLabel(field).fill(value);
    await form.getByLabel("Ghi chú").fill("cấm");
    await form.getByRole("button", { name: "Thêm vào danh sách" }).click();
  };
  await add("Tệp", "Đường dẫn tệp", "psexec.exe");
  await add("SHA-256", "Mã SHA-256 của tệp", "B".repeat(64));
  await add("SHA-256", "Mã SHA-256 của tệp", "b".repeat(64));
  await blocks(page).getByRole("button", { name: "Lưu chặn ứng dụng" }).click();

  await expect(saveDialog(page, "chặn ứng dụng")).toHaveCount(0);
  await expect(blocks(page).getByRole("alert")).toHaveText("Có 2 mục chưa dùng được, xem cách sửa ở từng dòng. Chưa lưu gì.");
  const rows = ownRows(page, "Chặn ứng dụng");
  await expect(rows.nth(0)).toContainText("Ghi đường dẫn đầy đủ, như C:\\CongCu\\psexec.exe, hoặc chặn bằng SHA-256.");
  await expect(rows.nth(1)).not.toContainText("Trùng");
  await expect(rows.nth(2)).toContainText("Trùng một mục khác trong danh sách này. Xoá một trong hai.");
  const edit = rows.nth(0).getByRole("button", { name: "Sửa psexec.exe" });
  await expect(edit).toBeFocused();
  await expect(edit).toHaveAccessibleDescription(/Ghi đường dẫn đầy đủ/);

  await page.keyboard.press("Enter");
  const editing = blocks(page).getByRole("form", { name: "Sửa một mục chặn ứng dụng" });
  const path = editing.getByLabel("Đường dẫn tệp");
  await expect(path).toBeFocused();
  await expect(path).toHaveValue("psexec.exe");
  await expect(path).toHaveAccessibleDescription(/hoặc chặn bằng SHA-256\./);
  await path.fill("C:\\CongCu\\psexec.exe");
  await page.keyboard.press("Enter");
  await expect(rows.nth(0)).toContainText("C:\\CongCu\\psexec.exe");
  await expect(rows.nth(0)).not.toContainText("Ghi đường dẫn đầy đủ");
  await expect(rows.nth(0).getByRole("button", { name: /^Sửa/ })).toBeFocused();
  await expect(rows.nth(2)).toContainText("Trùng một mục khác"); // Lý do của mục chưa sửa vẫn còn.

  // Xoá mục cuối thì tiêu điểm sang nút xoá của mục còn lại gần nhất.
  await rows.nth(2).getByRole("button", { name: /^Xoá/ }).focus();
  await page.keyboard.press("Enter");
  await expect(rows).toHaveCount(2);
  await expect(rows.nth(1).getByRole("button", { name: /^Xoá/ })).toBeFocused();
  await blocks(page).getByRole("button", { name: "Lưu chặn ứng dụng" }).click();
  await expect(saveDialog(page, "chặn ứng dụng").getByRole("listitem")).toHaveText([`Tệp C:\\CongCu\\psexec.exe (cấm)`, `SHA-256 ${"b".repeat(64)} (cấm)`]);
  // Tên tệp không thôi thì server nói sai; trang gửi nguyên chứ không tự chặn.
  expect((server.sent[0]!.body.app_blocks as ListSetting).entries.map(({ value }) => value)).toEqual(["psexec.exe", "b".repeat(64), "b".repeat(64)]);
});

test("Read-only thấy hai bảng, nhóm nguồn và lời nhắc, không có biểu mẫu hay nút sửa", async ({ page }) => {
  const markup = { ...backup, note: '<img src=x onerror="alert(1)">' };
  await open(page, { role: "read_only", policies: { [accounting]: example({
    scan_exclusions: list([markup]),
    effective_exclusions: { entries: [...from(accountingRef, markup), ...from(root, ketoan)], locked_by: null },
    effective_blocks: { entries: [...from(root, psexec), { ...ketoan, note: null, source: outside }], locked_by: null },
  }) } });
  await page.goto("/groups/" + accounting);
  await expect(exclusions(page)).toContainText("4/500 mục đang có hiệu lực, tính chung hai danh sách.");
  await expect(blocks(page)).toContainText("4/500 mục đang có hiệu lực");
  await expect(ownRows(page, "Loại trừ quét")).toHaveCount(1);
  await expect(ownRows(page, "Loại trừ quét")).toContainText('<img src=x onerror="alert(1)">'); // Chữ thường.
  await expect(exclusions(page).getByRole("group", { name: "Loại trừ quét kế thừa" }).locator("tbody tr")).toHaveText([/Tệp.*ketoan\.exe.*hãng xác nhận sạch.*Toàn tổ chức/]);
  const inherited = blocks(page).getByRole("group", { name: "Chặn ứng dụng kế thừa" }).locator("tbody tr");
  await expect(inherited.nth(1)).toContainText("Không xem được");
  await expect(inherited.nth(1)).toContainText("Một nhóm phía trên ngoài phạm vi của bạn");
  await expect(blocks(page)).toContainText("Nhóm này chưa có mục riêng nào.");
  await expect(blocks(page)).toContainText(/Không bao giờ bị chặn: smss\.exe.*lsass\.exe.*mọi tệp của EDR Agent/);
  await expect(page.getByRole("main").getByRole("form")).toHaveCount(0);
  for (const region of [exclusions(page), blocks(page)]) await expect(region.getByRole("button")).toHaveCount(0);
});

test("thư mục rất rộng được cảnh báo khi nhập và trong bảng; ô SHA-256 của loại trừ nói không quét nhanh hơn", async ({ page }) => {
  await open(page, { policies: { [accounting]: example() } });
  await page.goto("/groups/" + accounting);
  const form = exclusions(page).getByRole("form", { name: "Thêm mục loại trừ quét" });
  await form.getByLabel("Đường dẫn thư mục").fill("c:\\program files (x86)");
  const warning = "Thư mục rất rộng: mọi tệp bên trong C:\\program files (x86) sẽ không được kiểm.";
  await expect(form.getByRole("status")).toHaveText(warning);
  await form.getByLabel("Ghi chú").fill("thử");
  await form.getByRole("button", { name: "Thêm vào danh sách" }).click(); // Vẫn thêm được.
  await expect(ownRows(page, "Loại trừ quét").nth(1)).toContainText(warning);
  await expect(ownRows(page, "Loại trừ quét").nth(0)).not.toContainText("rất rộng");
  await form.getByLabel("Loại").selectOption({ label: "SHA-256" });
  await expect(form.getByLabel("Mã SHA-256 của tệp")).toHaveAccessibleDescription(/Không làm quét nhanh hơn\./);
  await expect(form.getByRole("status")).toHaveText("");
});

test("nhóm phía trên đang khoá: danh sách riêng còn đó nhưng không áp dụng, và không sửa được", async ({ page }) => {
  await open(page, { policies: { [accounting]: example({ app_blocks: list([ketoan]), effective_blocks: { entries: from(root, psexec), locked_by: root } }) } });
  await page.goto("/groups/" + accounting);
  await expect(blocks(page)).toContainText("Toàn tổ chức đang khoá chặn ứng dụng.");
  await expect(blocks(page)).toContainText("Không áp dụng vì nhóm trên đang khoá.");
  await expect(ownRows(page, "Chặn ứng dụng")).toHaveCount(1);
  await expect(blocks(page).getByRole("button", { name: /^(Sửa|Xoá)/ })).toHaveCount(0);
  await expect(blocks(page).getByLabel("Đường dẫn tệp")).toBeDisabled();
  await expect(blocks(page).getByRole("group", { name: "Thêm mục" })).toHaveAccessibleDescription("Toàn tổ chức đang khoá chặn ứng dụng.");
  await expect(blocks(page).getByRole("button", { name: "Lưu chặn ứng dụng" })).toBeDisabled();
  // Khoá riêng từng mục: loại trừ quét vẫn sửa được.
  await expect(exclusions(page).getByLabel("Đường dẫn thư mục")).toBeEnabled();
  await expect(exclusions(page)).not.toContainText("đang khoá");
  await expect(exclusions(page).getByRole("button", { name: /^Bỏ cả danh sách/ })).toHaveCount(0);
});

test("danh sách riêng nằm dưới khoá thì bỏ được cả danh sách; thôi thì danh sách còn nguyên", async ({ page }) => {
  await page.clock.setFixedTime(new Date(now));
  const locked = { effective_blocks: { entries: from(root, psexec), locked_by: root } };
  const server = await open(page, { policies: { [accounting]: example({ app_blocks: list([ketoan]), ...locked }) } });
  server.write = ({ body }) => {
    if (body.dry_run) return outcome(3, { machines: 0 });
    server.policies[accounting] = example({ version: 4, app_blocks: list([]), ...locked });
    return outcome(4, { machines: 0 });
  };
  await page.goto("/groups/" + accounting);
  const drop = blocks(page).getByRole("button", { name: "Bỏ cả danh sách chặn ứng dụng của nhóm này" });
  await drop.click();
  await expect(saveDialog(page, "chặn ứng dụng")).toContainText(/Bớt 1 mục.*C:\\KeToan\\ketoan\.exe/s);
  await page.keyboard.press("Escape");
  await expect(drop).toBeFocused();
  await expect(ownRows(page, "Chặn ứng dụng")).toHaveCount(1);
  await expect(blocks(page).getByRole("alert")).toHaveCount(0);

  await drop.click();
  await saveDialog(page, "chặn ứng dụng").getByRole("button", { name: "Lưu" }).click();
  await expect(blocks(page).getByText("Đã lưu phiên bản 4.")).toBeFocused();
  await expect(blocks(page)).toContainText("Nhóm này chưa có mục riêng nào.");
  await expect(blocks(page).getByRole("alert")).toHaveCount(0);
  await expect(drop).toHaveCount(0);
  expect(server.sent.at(-1)!.body).toMatchObject({ expected_version: 3, app_blocks: { entries: [], locked: false } });
});

test("nhóm vượt trần thì nói chưa áp dụng được, và lưu bị từ chối thì nêu tên nhóm", async ({ page }) => {
  const many = Array.from({ length: 599 }, (_, index) => ({ ...backup, value: `D:\\${index}` }));
  const server = await open(page, { policies: { [accounting]: example({ lists_over_limit: true, effective_exclusions: { entries: from(root, ...many), locked_by: null } }) } });
  await page.goto("/groups/" + accounting);
  await expect(page.getByText("Nhóm này có 600 mục, quá 500, nên chưa áp dụng được. Bớt mục hoặc dời nhóm.")).toBeVisible();
  await expect(exclusions(page)).toContainText("600/500 mục, tính chung hai danh sách.");

  const save = async () => {
    await exclusions(page).getByRole("button", { name: "Lưu loại trừ quét" }).click();
    await expect(page.getByRole("dialog")).toHaveCount(0);
  };
  server.write = () => problem(409, "POLICY_TOO_MANY_ENTRIES", { groups: [{ group_id: warehouse, name: "Kế toán kho", entries: 501 }] });
  await exclusions(page).getByRole("checkbox", { name: "Khoá loại trừ quét cho các nhóm bên dưới" }).check();
  await save();
  await expect(exclusions(page).getByRole("alert")).toHaveText("Mỗi nhóm tối đa 500 mục, tính chung hai danh sách và phần kế thừa. Sẽ vượt: Kế toán kho (501 mục).");
  server.write = () => problem(409, "POLICY_TOO_LARGE");
  await save();
  await expect(exclusions(page).getByRole("alert")).toContainText("quá 32 MiB");
});

test("người khác vừa lưu mục khác thì phần đang nhập còn nguyên và lưu được ngay; lưu đúng mục này thì hỏi", async ({ page }) => {
  await page.clock.install({ time: new Date(now) });
  const server = await open(page, { policies: { [accounting]: example() } });
  await page.goto("/groups/" + accounting);
  await exclusions(page).getByRole("button", { name: "Xoá D:\\SaoLuu" }).click();
  await expect(exclusions(page)).toContainText("Nhóm này chưa có mục riêng nào.");
  await expect(exclusions(page).getByLabel("Đường dẫn thư mục")).toBeFocused();

  // Bản mới tới lúc trang tự làm mới, chỉ đổi lịch.
  const scheduled = { scan_schedule: { value: lunch, locked: false }, effective: { value: lunch, source: accountingRef, locked_by: null }, saved_by_name: "lan" };
  server.policies[accounting] = example({ version: 4, ...scheduled });
  await page.clock.runFor(30_000);
  await expect(schedule(page)).toContainText("Phiên bản 4, lan lưu lúc");
  await expect(exclusions(page).getByRole("alert")).toHaveCount(0);
  await expect(ownRows(page, "Loại trừ quét")).toHaveCount(0);

  // Bản mới tới đúng lúc bấm Lưu.
  server.write = ({ body }) => {
    if (body.expected_version === 5) return outcome(5);
    server.policies[accounting] = example({ version: 5, ...scheduled });
    return problem(409, "POLICY_VERSION_CONFLICT");
  };
  const save = exclusions(page).getByRole("button", { name: "Lưu loại trừ quét" });
  await save.click();
  await expect(exclusions(page).getByText(/^lan vừa lưu phiên bản 5 lúc 14:32, ở phần khác của policy\. Thay đổi của bạn chưa được lưu, bấm Lưu lần nữa/)).toBeFocused();
  await save.click();
  const dialog = saveDialog(page, "loại trừ quét");
  await expect(dialog).toContainText("Bớt 1 mục");
  await page.keyboard.press("Escape");
  await expect(dialog).toHaveCount(0);
  expect(server.sent.map(({ body }) => body.expected_version)).toEqual([4, 5]);

  server.policies[accounting] = example({ version: 6, ...scheduled, scan_exclusions: list([backup, ketoan]) });
  await page.clock.runFor(30_000);
  await expect(exclusions(page).getByRole("alert")).toContainText("lan vừa lưu phiên bản 6");
  await expect(ownRows(page, "Loại trừ quét")).toHaveCount(0);
  await exclusions(page).getByRole("button", { name: "Xem bản mới" }).click();
  await expect(ownRows(page, "Loại trừ quét")).toHaveCount(2);
  await expect(exclusions(page).getByRole("alert")).toHaveCount(0);
});

test("đang sửa dở một mục mà người khác đổi đúng mục đó thì chữ vừa gõ còn nguyên và trang hỏi", async ({ page }) => {
  await page.clock.install({ time: new Date(now) });
  const server = await open(page, { policies: { [accounting]: example() } });
  await page.goto("/groups/" + accounting);
  await exclusions(page).getByRole("button", { name: "Sửa D:\\SaoLuu" }).click();
  const note = changeForm(page).getByLabel("Ghi chú");
  await note.fill("ghi chú của hoa");
  // Mục khác đổi thì không có gì để hỏi.
  server.policies[accounting] = example({ version: 4, saved_by_name: "lan", scan_exclusions: list([backup, ketoan]) });
  await page.clock.runFor(30_000);
  await expect(ownRows(page, "Loại trừ quét")).toHaveCount(2);
  await expect(note).toHaveValue("ghi chú của hoa");
  await expect(exclusions(page).getByRole("alert")).toHaveCount(0);

  server.policies[accounting] = example({ version: 5, saved_by_name: "lan", scan_exclusions: list([{ ...backup, note: "ghi chú của lan" }, ketoan]) });
  await page.clock.runFor(30_000);
  await expect(exclusions(page).getByRole("alert")).toHaveText("lan vừa lưu phiên bản 5 lúc 14:32. Thay đổi của bạn chưa được lưu.");
  await expect(note).toHaveValue("ghi chú của hoa");
  await expect(note).toBeFocused();
  await exclusions(page).getByRole("button", { name: "Xem bản mới" }).click();
  await expect(ownRows(page, "Loại trừ quét").first()).toContainText("ghi chú của lan");
  await expect(exclusions(page).getByRole("form", { name: "Thêm mục loại trừ quét" })).toBeVisible();
});

test("mục mới gõ dở còn nguyên sau khi sửa một mục khác", async ({ page }) => {
  await page.clock.setFixedTime(new Date(now));
  await open(page, { policies: { [accounting]: example() } });
  await page.goto("/groups/" + accounting);
  const add = exclusions(page).getByRole("form", { name: "Thêm mục loại trừ quét" });
  await add.getByLabel("Đường dẫn thư mục").fill("E:\\Moi");
  await add.getByLabel("Ghi chú").fill("đang gõ dở");
  await exclusions(page).getByRole("button", { name: "Sửa D:\\SaoLuu" }).click();
  const change = changeForm(page);
  await expect(change.getByLabel("Đường dẫn thư mục")).toBeFocused();
  await expect(add).toHaveCount(0); // Mỗi lúc một biểu mẫu.
  await change.getByRole("button", { name: "Thôi sửa" }).click();
  await expect(exclusions(page).getByRole("button", { name: "Sửa D:\\SaoLuu" })).toBeFocused();
  await expect(add.getByLabel("Đường dẫn thư mục")).toHaveValue("E:\\Moi");
  await expect(add.getByLabel("Ghi chú")).toHaveValue("đang gõ dở");
});

test("chỉ đổi hoa thường của đường dẫn thì hộp xác nhận nói đổi cách viết", async ({ page }) => {
  await page.clock.setFixedTime(new Date(now));
  const server = await open(page, { policies: { [accounting]: example() } });
  server.write = () => outcome(3);
  await page.goto("/groups/" + accounting);
  await exclusions(page).getByRole("button", { name: "Sửa D:\\SaoLuu" }).click();
  await changeForm(page).getByLabel("Đường dẫn thư mục").fill("D:\\saoluu");
  await exclusions(page).getByRole("button", { name: "Cập nhật mục" }).click();
  await exclusions(page).getByRole("button", { name: "Lưu loại trừ quét" }).click();
  await expect(saveDialog(page, "loại trừ quét")).toContainText(/Đổi cách viết 1 mục.*D:\\saoluu/s);
  await expect(saveDialog(page, "loại trừ quét")).not.toContainText("Không đổi.");
});

test("lưu một danh sách không đụng tới phần đang nhập ở lịch quét", async ({ page }) => {
  await page.clock.setFixedTime(new Date(now));
  const server = await open(page, { policies: { [accounting]: own(accounting, "Kế toán", { scan_exclusions: list([backup]) }) } });
  server.write = ({ body }) => {
    if (body.dry_run) return outcome(3);
    server.policies[accounting] = own(accounting, "Kế toán", { version: 4, scan_exclusions: list([]) });
    return outcome(4);
  };
  await page.goto("/groups/" + accounting);
  await page.getByLabel("Giờ quét").fill("13:15");
  await exclusions(page).getByRole("button", { name: "Xoá D:\\SaoLuu" }).click();
  await exclusions(page).getByRole("button", { name: "Lưu loại trừ quét" }).click();
  await saveDialog(page, "loại trừ quét").getByRole("button", { name: "Lưu" }).click();
  await expect(exclusions(page).getByText("Đã lưu phiên bản 4.")).toBeVisible();
  await expect(page.getByLabel("Giờ quét")).toHaveValue("13:15");
  await expect(schedule(page).getByRole("alert")).toHaveCount(0);
  await page.getByRole("button", { name: "Lưu", exact: true }).click();
  await expect(page.getByRole("dialog", { name: "Lưu lịch quét của Kế toán?" })).toBeVisible();
  expect(server.sent.at(-1)!.body).toMatchObject({ expected_version: 4, scan_schedule: { value: { time: "13:15" } } });
});

test("lưu mất câu trả lời rồi gửi lại: nhận ra danh sách đã được lưu", async ({ page }) => {
  await page.clock.setFixedTime(new Date(now));
  const server = await open(page, { policies: { [accounting]: example({ scan_exclusions: list([]) }) } });
  server.write = ({ body }) => {
    if (body.dry_run) return outcome(3);
    if (server.policies[accounting]!.version === 4) return problem(409, "POLICY_VERSION_CONFLICT");
    server.policies[accounting] = example({ version: 4, scan_exclusions: list([backup]) });
    return "mất mạng";
  };
  await page.goto("/groups/" + accounting);
  const form = exclusions(page).getByRole("form", { name: "Thêm mục loại trừ quét" });
  await form.getByLabel("Đường dẫn thư mục").fill("d:\\\\SaoLuu\\"); // Server lưu thành D:\SaoLuu.
  await form.getByLabel("Ghi chú").fill(backup.note);
  await page.keyboard.press("Enter");
  await exclusions(page).getByRole("button", { name: "Lưu loại trừ quét" }).click();
  const dialog = saveDialog(page, "loại trừ quét");
  await dialog.getByRole("button", { name: "Lưu" }).click();
  await expect(dialog.getByRole("alert")).toHaveText("Chưa biết thay đổi đã được lưu hay chưa. Thử lại sẽ không lưu hai lần.");
  await dialog.getByRole("button", { name: "Thử lại" }).click();
  await expect(exclusions(page).getByText("Nhóm đã có đúng nội dung này ở phiên bản 4, hoa lưu lúc 14:32.")).toBeFocused();
});

test("khoá liệt kê nhóm mất danh sách; nhóm không mất lịch thì không nói tới lịch", async ({ page }) => {
  const server = await open(page, { policies: { [rootGroupID]: policy({ app_blocks: list([psexec]), effective_blocks: { entries: from(root, psexec), locked_by: null } }) } });
  const losses = impact({ groups: 4, machines: 54, losses_digest: digest("a"), losses: [
    { group_id: accounting, name: "Kế toán", scan_schedule: null, lists: [{ section: "app_blocks", entries: 3, locked: false }], agent_version: null },
    { group_id: people, name: "Nhân sự", scan_schedule: null, lists: [{ section: "app_blocks", entries: 0, locked: true }], agent_version: null },
  ] });
  server.write = () => ({ json: { version: 1, impact: losses } });
  await page.goto("/groups");
  await blocks(page).getByRole("checkbox", { name: "Khoá chặn ứng dụng cho các nhóm bên dưới" }).check();
  await blocks(page).getByRole("button", { name: "Lưu chặn ứng dụng" }).click();
  const dialog = page.getByRole("dialog", { name: "Lưu chặn ứng dụng của Toàn tổ chức?" });
  await expect(dialog.getByRole("list", { name: "Nhóm mất giá trị riêng" }).getByRole("listitem"))
    .toHaveText(["Kế toán sẽ mất 3 mục chặn ứng dụng", "Nhân sự sẽ mất khoá riêng ở chặn ứng dụng"]);
  await dialog.getByRole("button", { name: "Lưu" }).click();
  await expect(dialog).toHaveCount(0);
  expect(server.sent.at(-1)!.body).toEqual({ expected_version: 0, app_blocks: list([psexec], true), dry_run: false, confirmed_losses: digest("a") });
});

test("lịch sử hiện mục thêm và bớt; quay về bản có trước hai danh sách thì nói danh sách giữ nguyên", async ({ page }) => {
  await page.clock.setFixedTime(new Date(now));
  const item = (version: number): PolicyVersion => ({ version, created_at: savedAt, created_by_name: "hoa", origin: "save", restored_from: null, cause: null });
  const schedules = { scan_schedule: inherit, previous_scan_schedule: inherit };
  const server = await open(page, { policies: { [accounting]: example() }, versions: [item(3), item(2), item(1)], details: {
    3: { ...schedules, scan_exclusions: list([backup]), app_blocks: list([]), previous_scan_exclusions: list([ketoan, { ...backup, note: "cũ" }], true), previous_app_blocks: list([]) },
    // Bản đầu tiên sau khi nâng cấp: không có gì để so, nên không được nói là vừa thêm.
    2: { ...schedules, scan_exclusions: list([ketoan, { ...backup, note: "cũ" }], true), app_blocks: list([]) },
    1: schedules,
  } });
  await page.goto("/groups/" + accounting);
  const open1 = async (version: number) => history(page).getByRole("button", { name: new RegExp(`^Bản ${version}`) }).click();
  await open1(3);
  const changes = history(page).getByRole("group", { name: "Thay đổi ở loại trừ quét" });
  await expect(changes).toContainText("Bớt 1 mục");
  await expect(changes).toContainText("Tệp C:\\KeToan\\ketoan.exe (hãng xác nhận sạch)");
  await expect(changes).toContainText("Đổi ghi chú 1 mục");
  await expect(changes).toContainText("Mở khoá cho các nhóm bên dưới");
  await expect(changes).not.toContainText("Thêm");
  await expect(history(page).getByText("Không đổi.")).toBeVisible(); // Chặn ứng dụng.
  await open1(2);
  await expect(history(page)).toContainText("Không có bản trước để so. Bản này có 2 mục, khoá cho các nhóm bên dưới.");

  server.write = () => outcome(3, { unsupported_machines: 0 });
  await page.getByRole("button", { name: "Quay về bản này" }).click();
  const dialog = page.getByRole("dialog", { name: "Quay về bản 2?" });
  // So với bản đang dùng: đây mới là thứ sắp đổi.
  await expect(dialog.getByRole("group", { name: "Thay đổi ở loại trừ quét" })).toContainText("Thêm 1 mục");
  await expect(dialog.getByRole("group", { name: "Thay đổi ở loại trừ quét" })).toContainText("Khoá cho các nhóm bên dưới");
  await expect(dialog.getByRole("group", { name: "Thay đổi ở chặn ứng dụng" })).toHaveCount(0);
  await expect(dialog.getByRole("status")).toHaveText("2 nhóm, 42 Máy sẽ đổi policy.");
  await page.keyboard.press("Escape");

  await open1(1);
  await expect(history(page)).toContainText("Phiên bản này có từ trước khi có hai danh sách, nên không nói gì về chúng.");
  await page.getByRole("button", { name: "Quay về bản này" }).click();
  await expect(page.getByRole("dialog", { name: "Quay về bản 1?" })).toContainText("Hai danh sách giữ nguyên.");
});

test("rời nhóm khi danh sách chưa lưu, kể cả ô mới gõ dở, thì hỏi trước và nêu tên phần chưa lưu", async ({ page }) => {
  await open(page, { policies: { [accounting]: example() } });
  await page.goto("/groups/" + accounting);
  const ask = page.getByRole("dialog", { name: "Bỏ phần đang sửa?" });
  const leave = () => tree(page).getByRole("link", { name: "Nhân sự", exact: true }).click();
  await blocks(page).getByLabel("Đường dẫn tệp").fill("C:\\a.exe");
  await leave();
  await expect(ask).toContainText("Chặn ứng dụng của Kế toán chưa được lưu.");
  await ask.getByRole("button", { name: "Ở lại" }).click();
  await exclusions(page).getByRole("button", { name: "Xoá D:\\SaoLuu" }).click();
  await leave();
  await expect(ask).toContainText("Chặn ứng dụng và loại trừ quét của Kế toán chưa được lưu.");
  await ask.getByRole("button", { name: "Bỏ và đi tiếp" }).click();
  await expect(page).toHaveURL("/groups/" + people);
});

test("đọc policy lỗi 503 thì giữ hai bảng đã tải và có nút thử lại", async ({ page }) => {
  const server = await open(page, { role: "read_only", policies: { [accounting]: example() } });
  await page.goto("/groups/" + accounting);
  await expect(ownRows(page, "Loại trừ quét")).toHaveCount(1);
  server.failing.set(`/${accounting}/policy`, unavailable);
  await page.getByRole("button", { name: "Làm mới" }).click();
  await expect(page.getByRole("alert")).toHaveText("Chưa đọc được policy của nhóm. Chưa thể kết nối với EDR Server. Vui lòng thử lại. Policy bên dưới là lần đọc trước.");
  await expect(ownRows(page, "Loại trừ quét")).toHaveCount(1);
  server.failing.clear();
  await page.getByRole("button", { name: "Thử lại policy" }).click();
  await expect(page.getByRole("alert")).toHaveCount(0);
});

test("đường dẫn dài không làm trang tràn ngang ở màn hẹp", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 800 });
  const long = { ...backup, value: `D:\\${"thu_muc_rat_dai_".repeat(40)}` };
  await open(page, { policies: { [accounting]: example({ scan_exclusions: list([long, psexec]), effective_blocks: { entries: from(root, long as PolicyEntry), locked_by: null } }) } });
  await page.goto("/groups/" + accounting);
  await expect(ownRows(page, "Loại trừ quét")).toHaveCount(2);
  expect(await page.locator("html").evaluate((node) => node.scrollWidth <= node.clientWidth)).toBe(true);
  await exclusions(page).getByRole("button", { name: /^Xoá D:/ }).click();
  await exclusions(page).getByRole("button", { name: "Lưu loại trừ quét" }).click();
  expect(await page.locator("dialog").evaluate((node) => node.scrollWidth <= node.clientWidth)).toBe(true);
});
