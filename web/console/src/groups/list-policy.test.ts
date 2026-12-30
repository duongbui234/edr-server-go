import { describe, expect, it } from "vitest";
import { listSections, rootGroupID, type GroupPolicy, type GroupRef, type ListSetting, type PolicyEntry } from "./contracts";
import {
  activeCountText, cleanValue, entryFormSchema, entryProblemText, groupedProblems, inheritedEntries, isWideFolder, kindsOf, listChanges, listLockText, listLockedAbove,
  overLimitText, sameList, unquote,
} from "./list-policy";

const accounting = "6f1d1c58-4b4e-4c7e-9a3e-000000000001";
const ref = (group_id: string, name: string): GroupRef => ({ group_id, name, outside_scope: false });
const root = ref(rootGroupID, "Toàn tổ chức");
const hidden: GroupRef = { group_id: null, name: null, outside_scope: true };
const backup: PolicyEntry = { kind: "folder", value: "D:\\SaoLuu", note: "sao lưu đêm làm máy chậm" };
const psexec: PolicyEntry = { kind: "sha256", value: "a".repeat(64), note: "cấm công cụ quản trị từ xa" };
const list = (entries: PolicyEntry[], locked = false): ListSetting => ({ entries, locked });
const policy = (change: Partial<GroupPolicy> = {}): GroupPolicy => ({
  version: 1, scan_schedule: { value: null, locked: false }, effective: { value: null, source: null, locked_by: null },
  scan_exclusions: list([]), app_blocks: list([]), effective_exclusions: { entries: [], locked_by: null }, effective_blocks: { entries: [], locked_by: null },
  lists_over_limit: false, saved_at: null, saved_by_name: null, agent_version: null, effective_agent_version: null, ...change,
});

// LLD 9.4 mục 10: "Copy as path" của Windows bọc đường dẫn trong dấu nháy.
describe("dán đường dẫn", () => {
  it.each([
    ['"C:\\KeToan\\bin\\hoadon.dll"', "C:\\KeToan\\bin\\hoadon.dll"],
    ['  "D:\\Sao Luu" ', "D:\\Sao Luu"],
    ["C:\\KeToan", "C:\\KeToan"],
    ['"C:\\KeToan', '"C:\\KeToan'], // Thiếu một nháy thì không đoán; server nói ký tự sai.
    ['""', '""'],
    ['"a" "b"', '"a" "b"'],
  ])("%s", (typed, shown) => expect(unquote(typed)).toBe(shown));
});

// Cùng phép đổi với server ở LLD 9.4 mục 3.1 bước 1 và 3, để danh sách đang sửa giống danh sách sẽ được lưu.
describe("chuẩn hoá giá trị trước khi gửi", () => {
  it.each<[PolicyEntry["kind"], string, string]>([
    ["folder", " d:/SaoLuu/ ", "D:\\SaoLuu"],
    ["folder", "D:\\\\SaoLuu\\\\2026\\", "D:\\SaoLuu\\2026"],
    ["folder", "c:\\", "C:\\"], // Cả ổ đĩa: để nguyên cho server từ chối đúng lý do.
    ["file", "\\\\may\\chung\\a.exe", "\\\\may\\chung\\a.exe"], // Gộp hai gạch đầu thì đường dẫn mạng bị báo nhầm là thiếu ổ đĩa.
    ["file", "//may/chung", "\\\\may\\chung"],
    ["file", "psexec.exe", "psexec.exe"],
    ["file", '"C:\\a.exe"', "C:\\a.exe"],
    ["sha256", ` ${"AB".repeat(32)} `, "ab".repeat(32)],
  ])("%s %s", (kind, typed, sent) => expect(cleanValue(kind, typed)).toBe(sent));
});

describe("câu nói cách sửa một mục sai", () => {
  const reasons = ["bad_kind", "network_path", "drive_root", "not_absolute", "wildcard", "bad_character", "bad_segment", "environment_variable", "short_name",
    "too_long", "bad_sha256", "empty_file_hash", "note_required", "note_too_long", "note_bad_character", "duplicate", "protected_file"];

  it("mỗi mã ở LLD 9.4 mục 3.1 có một câu riêng, không lộ mã", () => {
    for (const section of listSections) {
      const texts = reasons.map((reason) => entryProblemText(section, reason));
      expect(new Set(texts).size).toBe(reasons.length);
      texts.forEach((text, index) => {
        expect(text).toMatch(/\.$/);
        expect(text).not.toContain(reasons[index]);
      });
    }
  });

  // Chặn ứng dụng không nhận thư mục, nên không được mời ghi thư mục.
  it("chỉ mời cách mà danh sách đó nhận", () => {
    expect(entryProblemText("app_blocks", "not_absolute")).toBe("Ghi đường dẫn đầy đủ, như C:\\CongCu\\psexec.exe, hoặc chặn bằng SHA-256.");
    expect(entryProblemText("scan_exclusions", "not_absolute")).toBe("Ghi đường dẫn đầy đủ, như D:\\SaoLuu, hoặc loại trừ bằng SHA-256.");
    expect(entryProblemText("app_blocks", "wildcard")).not.toContain("thư mục");
    expect(entryProblemText("scan_exclusions", "wildcard")).toContain("thư mục");
  });

  it("mã server mới thêm thì hiện nguyên mã, để không bị che mất", () => {
    expect(entryProblemText("app_blocks", "la")).toBe("Mục này chưa dùng được (la). Sửa hoặc xoá rồi lưu lại.");
  });

  it("gom lý do theo vị trí, bỏ mục của danh sách khác", () => {
    const problems = [{ section: "app_blocks", index: 1, reason: "wildcard" }, { section: "scan_exclusions", index: 0, reason: "drive_root" },
      { section: "app_blocks", index: 1, reason: "note_required" }];
    expect([...groupedProblems(problems, "app_blocks")]).toEqual([[1, ["wildcard", "note_required"]]]);
  });
});

describe("biểu mẫu thêm mục", () => {
  const problems = (values: object) => entryFormSchema("app_blocks").safeParse({ kind: "file", value: "C:\\a.exe", note: "thử", ...values })
    .error?.issues.map(({ path, message }) => [path[0], message]);

  it("chuẩn hoá giá trị và bỏ khoảng trắng thừa của ghi chú", () => {
    expect(entryFormSchema("scan_exclusions").parse({ kind: "folder", value: ' "d:/SaoLuu/" ', note: "  sao lưu đêm " }))
      .toEqual({ kind: "folder", value: "D:\\SaoLuu", note: "sao lưu đêm" });
  });

  // Đường dẫn sai vẫn thêm được vào danh sách; server mới là nơi nói sai chỗ nào.
  it("chỉ bắt ô trống và ghi chú dài", () => {
    expect(problems({ value: "psexec.exe" })).toBeUndefined();
    expect(problems({ value: " ", note: "" })).toEqual([["value", "Nhập đường dẫn."], ["note", "Ghi chú vì sao có mục này."]]);
    expect(problems({ kind: "sha256", value: "" })).toEqual([["value", "Nhập SHA-256."]]);
    // Đếm điểm mã như server: 200 biểu tượng cảm xúc vẫn vừa.
    expect(problems({ note: "😀".repeat(200) })).toBeUndefined();
    expect(problems({ note: "😀".repeat(201) })).toEqual([["note", "Rút ghi chú còn tối đa 200 ký tự."]]);
  });
});

it("loại của mục: chặn ứng dụng không có thư mục", () => {
  expect(kindsOf("scan_exclusions")).toEqual(["folder", "file", "sha256"]);
  expect(kindsOf("app_blocks")).toEqual(["file", "sha256"]);
});

it("cảnh báo đúng năm thư mục rất rộng, không kể hoa thường", () => {
  for (const value of ["C:\\Windows", "c:/users/", "C:\\ProgramData", "C:\\Program Files", "C:\\PROGRAM FILES (x86)"]) {
    expect(isWideFolder("folder", value), value).toBe(true);
  }
  expect(isWideFolder("folder", "C:\\Windows\\Temp")).toBe(false);
  expect(isWideFolder("folder", "D:\\SaoLuu")).toBe(false);
  expect(isWideFolder("file", "C:\\Windows")).toBe(false);
});

describe("so hai danh sách", () => {
  it("cùng mục, cùng ghi chú và cùng khoá mới là giống", () => {
    expect(sameList(list([backup]), list([{ ...backup }]))).toBe(true);
    expect(sameList(list([backup]), list([backup], true))).toBe(false);
    expect(sameList(list([backup]), list([{ ...backup, note: "khác" }]))).toBe(false);
    expect(sameList(list([backup, psexec]), list([backup]))).toBe(false);
  });

  it("nêu mục thêm, mục bớt, mục đổi ghi chú và đổi khoá", () => {
    const renoted = { ...backup, note: "đổi lịch sao lưu" };
    expect(listChanges(list([backup]), list([renoted, psexec], true))).toEqual({ added: [psexec], removed: [], respelled: [], renoted: [renoted], lock: "locked" });
    expect(listChanges(list([backup, psexec], true), list([backup]))).toEqual({ added: [], removed: [psexec], respelled: [], renoted: [], lock: "unlocked" });
    // Chỉ khác hoa thường là cùng một mục như server so, nhưng Máy vẫn nhận nội dung mới nên phải nói ra.
    const lower = { ...backup, value: "d:\\saoluu" };
    expect(listChanges(list([backup]), list([lower]))).toEqual({ added: [], removed: [], respelled: [lower], renoted: [], lock: null });
  });
});

describe("danh sách đang có hiệu lực", () => {
  const effective = policy({
    effective_exclusions: { entries: [{ ...backup, source: ref(accounting, "Kế toán") }], locked_by: null },
    effective_blocks: { entries: [{ ...psexec, source: root }, { ...psexec, value: "b".repeat(64), note: null, source: hidden }], locked_by: root },
  });

  it("đếm chung hai danh sách", () => {
    expect(activeCountText(effective)).toBe("3/500 mục đang có hiệu lực, tính chung hai danh sách.");
  });

  it("mục kế thừa là mục nhóm khác thêm, kể cả nhóm ngoài phạm vi", () => {
    expect(inheritedEntries(effective, "scan_exclusions", accounting)).toEqual([]);
    expect(inheritedEntries(effective, "app_blocks", accounting).map(({ source }) => source)).toEqual([root, hidden]);
  });

  it("nói nhóm nào đang khoá đúng danh sách đó", () => {
    expect(listLockText(effective, "app_blocks", accounting)).toBe("Toàn tổ chức đang khoá chặn ứng dụng.");
    expect(listLockedAbove(effective, "app_blocks", accounting)).toBe(true);
    expect(listLockText(effective, "app_blocks", rootGroupID)).toBe("Nhóm này đang khoá chặn ứng dụng cho các nhóm bên dưới.");
    expect(listLockedAbove(effective, "app_blocks", rootGroupID)).toBe(false);
    expect(listLockText(effective, "scan_exclusions", accounting)).toBeNull();
  });

  // LLD 9.4 mục 4.4. Server có thể vẫn trả danh sách cũ, khi đó không biết con số.
  it("nhóm vượt trần thì nói chưa áp dụng được", () => {
    expect(overLimitText(effective)).toBeNull();
    const many = Array.from({ length: 600 }, (_, index) => ({ ...backup, value: `D:\\${index}`, source: root }));
    const over = policy({ lists_over_limit: true, effective_exclusions: { entries: many, locked_by: null } });
    expect(overLimitText(over)).toBe("Nhóm này có 600 mục, quá 500, nên chưa áp dụng được. Bớt mục hoặc dời nhóm.");
    expect(activeCountText(over)).toBe("600/500 mục, tính chung hai danh sách.");
    expect(overLimitText({ ...effective, lists_over_limit: true })).toBe("Nhóm này có quá 500 mục nên chưa áp dụng được. Bớt mục hoặc dời nhóm.");
  });
});
