import { describe, expect, it } from "vitest";
import { ApiError } from "../api";
import { rootGroupID, type GroupPolicy, type GroupRef, type GroupTree, type Impact, type PolicyLoss, type PolicyVersion } from "./contracts";
import {
  effectiveText, groupErrorMessage, impactText, isLockedAbove, lockText, lockedSectionsText, lossText, originText, remainingInGroup, savedMoment,
  settingText, treePollInterval,
} from "./text";

const accounting = "6f1d1c58-4b4e-4c7e-9a3e-000000000001";
const warehouse = "6f1d1c58-4b4e-4c7e-9a3e-000000000002";
const lunch = { mode: "quick" as const, days: [1, 2, 3, 4, 5], time: "12:30" };
const ref = (group_id: string, name: string): GroupRef => ({ group_id, name, outside_scope: false });
const hidden: GroupRef = { group_id: null, name: null, outside_scope: true };
const policy = (effective: Partial<GroupPolicy["effective"]>): GroupPolicy => ({
  version: 1, scan_schedule: { value: null, locked: false }, effective: { value: null, source: null, locked_by: null, ...effective },
  scan_exclusions: { entries: [], locked: false }, app_blocks: { entries: [], locked: false },
  effective_exclusions: { entries: [], locked_by: null }, effective_blocks: { entries: [], locked_by: null }, lists_over_limit: false,
  saved_at: "2026-12-28T07:32:25Z", saved_by_name: "hoa",
});

describe("lịch đang có hiệu lực và nguồn", () => {
  it.each([
    [policy({}), "Chưa đặt lịch."],
    [policy({ value: lunch, source: ref(accounting, "Kế toán") }), "Quét nhanh, thứ Hai–thứ Sáu, 12:30, theo giờ của từng Máy. Kế thừa từ Kế toán."],
    [policy({ value: lunch, source: ref(warehouse, "Kế toán kho") }), "Quét nhanh, thứ Hai–thứ Sáu, 12:30, theo giờ của từng Máy. Đặt riêng cho nhóm này."],
    [policy({ value: { mode: "off" }, source: ref(accounting, "Kế toán") }), "Không quét theo lịch. Kế thừa từ Kế toán."],
    [policy({ value: lunch, source: hidden }), "Quét nhanh, thứ Hai–thứ Sáu, 12:30, theo giờ của từng Máy. Kế thừa từ một nhóm phía trên ngoài phạm vi của bạn."],
  ])("%#", (given, text) => expect(effectiveText(given, warehouse)).toBe(text));

  it("nói nhóm nào đang khoá, và chỉ nhóm phía trên khoá mới chặn sửa", () => {
    const above = policy({ locked_by: ref(rootGroupID, "Toàn tổ chức") });
    expect(lockText(above, warehouse)).toBe("Toàn tổ chức đang khoá lịch quét.");
    expect(isLockedAbove(above, warehouse)).toBe(true);
    const own = policy({ locked_by: ref(warehouse, "Kế toán kho") });
    expect(lockText(own, warehouse)).toBe("Nhóm này đang khoá lịch quét cho các nhóm bên dưới.");
    expect(isLockedAbove(own, warehouse)).toBe(false);
    expect(lockText(policy({ locked_by: hidden }), warehouse)).toBe("Một nhóm phía trên ngoài phạm vi của bạn đang khoá lịch quét.");
    expect(isLockedAbove(policy({ locked_by: hidden }), warehouse)).toBe(true);
    expect(lockText(policy({}), warehouse)).toBeNull();
    expect(isLockedAbove(policy({}), warehouse)).toBe(false);
  });
});

describe("ảnh hưởng của một thay đổi", () => {
  const impact = (change: Partial<Impact>): Impact => ({ groups: 2, machines: 1042, unsupported_machines: 0, losses: [], losses_digest: null, ...change });
  it.each([
    [impact({}), "2 nhóm, 1.042 Máy sẽ đổi lịch."],
    [impact({ machines: 42, unsupported_machines: 3 }), "2 nhóm, 42 Máy sẽ đổi lịch. 3 Máy có Agent chưa hỗ trợ nên không đổi."],
    [impact({ groups: 0, machines: 0 }), "Không nhóm nào đổi lịch."],
  ])("%#", (given, text) => expect(impactText(given, "lịch")).toBe(text));

  it("nói đúng phần nào đổi", () => {
    expect(impactText(impact({}), "chặn ứng dụng")).toBe("2 nhóm, 1.042 Máy sẽ đổi chặn ứng dụng.");
    expect(impactText(impact({ groups: 0 }), "policy")).toBe("Không nhóm nào đổi policy.");
  });

  const loss = (change: Partial<PolicyLoss>): PolicyLoss => ({ group_id: accounting, name: "Kế toán", scan_schedule: null, lists: [], ...change });
  it.each([
    [loss({ scan_schedule: { value: lunch, locked: false } }), "sẽ mất lịch riêng: quét nhanh, thứ Hai–thứ Sáu, 12:30"],
    [loss({ scan_schedule: { value: null, locked: true } }), "sẽ mất khoá riêng"],
    [loss({ scan_schedule: { value: { mode: "off" }, locked: true } }), "sẽ mất khoá riêng và lịch riêng: không quét theo lịch"],
    [loss({ lists: [{ section: "scan_exclusions", entries: 1200, locked: false }] }), "sẽ mất 1.200 mục loại trừ quét"],
    [loss({ lists: [{ section: "app_blocks", entries: 0, locked: true }] }), "sẽ mất khoá riêng ở chặn ứng dụng"],
    // Dời nhóm có thể làm mất nhiều mục cùng lúc. Lịch đứng cuối vì câu của nó có sẵn dấu phẩy.
    [loss({ scan_schedule: { value: lunch, locked: false }, lists: [{ section: "scan_exclusions", entries: 3, locked: false }, { section: "app_blocks", entries: 2, locked: true }] }),
      "sẽ mất 3 mục loại trừ quét; khoá riêng và 2 mục chặn ứng dụng; lịch riêng: quét nhanh, thứ Hai–thứ Sáu, 12:30"],
  ])("giá trị sẽ mất %#", (given, text) => expect(lossText(given)).toBe(text));
});

describe("lịch sử", () => {
  const version = (change: Partial<PolicyVersion>): PolicyVersion => ({
    version: 4, created_at: "2026-12-28T07:32:25Z", created_by_name: "hoa", origin: "save", restored_from: null, cause: null, ...change,
  });
  it.each([
    [version({}), "Sửa policy"],
    [version({ origin: "restore", restored_from: 2 }), "Quay về bản 2"],
    [version({ origin: "parent_lock", cause: ref(rootGroupID, "Toàn tổ chức") }), "Bị xoá vì Toàn tổ chức khoá"],
    [version({ origin: "parent_lock", cause: hidden }), "Bị xoá vì một nhóm phía trên ngoài phạm vi của bạn khoá"],
    [version({ origin: "parent_lock" }), "Bị xoá vì nhóm phía trên khoá"],
    [version({ origin: "group_move", cause: ref(accounting, "Kế toán") }), "Bị xoá vì dời nhóm vào dưới Kế toán đang khoá"],
    [version({ origin: "group_delete" }), "Bị xoá cùng với nhóm"],
  ])("lý do %#", (given, text) => expect(originText(given)).toBe(text));

  it("nội dung của một phiên bản", () => {
    expect(settingText({ value: null, locked: false }, accounting)).toBe("Kế thừa nhóm cha");
    expect(settingText({ value: null, locked: false }, rootGroupID)).toBe("Chưa đặt lịch");
    expect(settingText({ value: lunch, locked: true }, accounting)).toBe("Quét nhanh, thứ Hai–thứ Sáu, 12:30, khoá cho các nhóm bên dưới");
  });

  it("giờ lưu trong ngày thì chỉ ghi giờ", () => {
    const saved = new Date(2026, 11, 28, 14, 32, 25);
    expect(savedMoment(saved.toISOString(), new Date(2026, 11, 28, 23, 59))).toBe("14:32");
    expect(savedMoment(saved.toISOString(), new Date(2026, 11, 29, 0, 1))).toBe("14:32 28/12/2026");
  });
});

describe("nhịp hỏi lại", () => {
  const tree = (pending: number): GroupTree => ({ deleted: [], groups: [{
    group_id: accounting, name: "Kế toán", parent_id: null, revision: 1, created_at: "2026-12-25T07:35:10Z", machines: 9, has_own_policy: true,
    policy: { applied: 9 - pending, pending, slow: 0, failed: 0, unsupported: 0 },
  }] });
  it.each([
    ["vừa lưu, còn Máy đang chờ", 119_999, tree(1), 3_000],
    ["quá hai phút", 120_000, tree(1), 30_000],
    ["mọi Máy đã xong", 1_000, tree(0), 30_000],
    ["chưa đọc được cây", 1_000, undefined, 30_000],
  ])("%s", (_, elapsed, given, wait) => expect(treePollInterval(50_000, 50_000 + elapsed, given)).toBe(wait));
  it("chưa lưu gì", () => expect(treePollInterval(null, 50_000, tree(1))).toBe(30_000));
});

describe("lỗi của API", () => {
  const error = (status: number, code: string, counts = {}) => new ApiError(status, code, {}, undefined, [], [], 0, counts);
  it.each([
    ["GROUP_NAME_CONFLICT", "Tên này đang dùng ở nhóm khác."],
    ["GROUP_CHANGED", "Nhóm vừa được người khác đổi tên hoặc dời."],
    ["GROUP_TOO_DEEP", "Cây nhóm chỉ có tối đa 5 tầng, tính cả nhóm gốc."],
    ["GROUP_CYCLE", "Không dời được nhóm vào chính nhánh của nó."],
    ["GROUP_LIMIT", "Đã chạm số nhóm tối đa: 1.000 nhóm đang dùng, hoặc 2.000 nhóm tính cả nhóm xoá trong 460 ngày gần nhất."],
    ["GROUP_ROOT_FIXED", "Không đổi tên, dời hay xoá được nhóm gốc."],
    ["GROUP_NOT_EMPTY", "Nhóm còn Máy, nhóm con hoặc token còn hiệu lực."],
    ["POLICY_SECTION_LOCKED", "Nhóm phía trên đang khoá mục policy này."],
    ["POLICY_VERSION_CONFLICT", "Có người vừa lưu policy của nhóm này."],
    ["POLICY_TOO_LARGE", "Các danh sách của cả cây nhóm quá 32 MiB khi gửi xuống Máy. Bớt mục, nhất là mục ở nhóm có nhiều nhóm con."],
  ])("%s", (code, text) => expect(groupErrorMessage(error(409, code))).toBe(text));

  it("thiếu quyền, nhóm đã mất và lỗi máy chủ", () => {
    expect(groupErrorMessage(error(403, "FORBIDDEN"))).toBe("Tài khoản của bạn không được làm việc này. Sửa nhóm và policy cần Administrator có phạm vi mọi nhóm.");
    expect(groupErrorMessage(error(403, "CSRF_INVALID"))).toBe("Không thể xác minh yêu cầu. Hãy tải lại trang rồi thử lại.");
    expect(groupErrorMessage(error(404, "NOT_FOUND"))).toBe("Nhóm không còn. Có thể nhóm vừa bị xoá.");
    expect(groupErrorMessage(error(400, "INVALID_REQUEST"))).toBe("Server không nhận nội dung này. Kiểm lại các ô rồi thử lại.");
    expect(groupErrorMessage(error(503, "TEMPORARILY_UNAVAILABLE"))).toBe("Chưa biết thay đổi đã được lưu hay chưa. Thử lại sẽ không lưu hai lần.");
    expect(groupErrorMessage(new TypeError("mất mạng"))).toBe("Chưa biết thay đổi đã được lưu hay chưa. Thử lại sẽ không lưu hai lần.");
  });

  // LLD 9.4 mục 4.2: từ chối kèm tên nhóm, để người dùng biết bớt ở đâu.
  it("quá trần thì nêu từng nhóm và số mục; cả cây quá trần thì không có tên nhóm nào", () => {
    const over = (count: number) => new ApiError(409, "POLICY_TOO_MANY_ENTRIES", {}, undefined, [], [], 0, {}, [],
      Array.from({ length: count }, (_, index) => ({ group_id: accounting, name: `Nhóm ${index + 1}`, entries: 501 + index })));
    expect(groupErrorMessage(over(2))).toBe("Mỗi nhóm tối đa 500 mục, tính chung hai danh sách và phần kế thừa. Sẽ vượt: Nhóm 1 (501 mục), Nhóm 2 (502 mục).");
    expect(groupErrorMessage(over(20))).toMatch(/Nhóm 20 \(520 mục\), và có thể còn nhóm khác\.$/);
    expect(groupErrorMessage(over(0))).toBe("Cả cây nhóm tối đa 10.000 mục riêng. Bớt mục rồi lưu lại.");
  });

  it("có mục sai thì chỉ xuống từng dòng", () => {
    const invalid = (count: number) => new ApiError(400, "POLICY_ENTRY_INVALID", {}, undefined, [], [], 0, {},
      Array.from({ length: count }, (_, index) => ({ section: "app_blocks", index, reason: "wildcard" })));
    expect(groupErrorMessage(invalid(1))).toBe("Có 1 mục chưa dùng được, xem cách sửa ở từng dòng. Chưa lưu gì.");
    expect(groupErrorMessage(invalid(50))).toBe("Có từ 50 mục trở lên chưa dùng được, xem cách sửa ở từng dòng. Chưa lưu gì.");
    expect(groupErrorMessage(invalid(0))).toBe("Có mục chưa dùng được. Chưa lưu gì.");
  });

  it("nói nhóm phía trên khoá những mục nào", () => {
    const root = ref(rootGroupID, "Toàn tổ chức");
    const locked = { ...policy({ locked_by: root }), effective_blocks: { entries: [], locked_by: root } };
    expect(lockedSectionsText(locked, accounting)).toBe("Nhóm phía trên đang khoá lịch quét và chặn ứng dụng.");
    expect(lockedSectionsText(policy({ locked_by: ref(accounting, "Kế toán") }), accounting)).toBeNull();
  });

  it("ba con số của nhóm chưa trống", () => {
    expect(remainingInGroup(error(409, "GROUP_NOT_EMPTY", { machines: 4, children: 1, tokens: 0 }))).toEqual({ machines: 4, children: 1, tokens: 0 });
    // Server bỏ con số nó không đọc được. Thiếu một số thì không đoán.
    expect(remainingInGroup(error(409, "GROUP_NOT_EMPTY", { machines: 4 }))).toBeNull();
    expect(remainingInGroup(error(409, "GROUP_NOT_EMPTY"))).toBeNull();
    expect(remainingInGroup(error(409, "GROUP_CHANGED", { machines: 4, children: 1, tokens: 0 }))).toBeNull();
    expect(remainingInGroup(new TypeError("mất mạng"))).toBeNull();
  });
});
