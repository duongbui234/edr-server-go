import { describe, expect, it } from "vitest";
import { ApiError } from "../api";
import {
  rootGroupID, type AgentVersionSetting, type EffectiveAgentVersion, type GroupPolicy, type GroupRef, type GroupTree, type Impact, type PolicyLoss,
  type PolicyVersion,
} from "./contracts";
import {
  agentVersionText, downgradeText, effectiveText, effectiveVersionText, groupErrorMessage, impactText, isLockedAbove, isVersionLockedAbove, lockedSectionsText, lockText,
  lossText, moveImpactText, originText, remainingInGroup, savedMoment, settingText, treePollInterval, upgradeProgressText, upgradeText, upgradeTotal, versionImpactText,
  versionLockText,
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
  saved_at: "2026-12-28T07:32:25Z", saved_by_name: "hoa", agent_version: null, effective_agent_version: null,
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
  const impact = (change: Partial<Impact>): Impact => ({
    groups: 2, machines: 1042, unsupported_machines: 0, losses: [], losses_digest: null, upgrade: null, ...change,
  });
  it.each([
    [impact({}), "2 nhóm, 1.042 Máy sẽ đổi lịch."],
    [impact({ machines: 42, unsupported_machines: 3 }), "2 nhóm, 42 Máy sẽ đổi lịch. 3 Máy có Agent chưa hỗ trợ nên không đổi."],
    [impact({ groups: 0, machines: 0 }), "Không nhóm nào đổi lịch."],
  ])("%#", (given, text) => expect(impactText(given, "lịch")).toBe(text));

  it("nói đúng phần nào đổi", () => {
    expect(impactText(impact({}), "chặn ứng dụng")).toBe("2 nhóm, 1.042 Máy sẽ đổi chặn ứng dụng.");
    expect(impactText(impact({ groups: 0 }), "policy")).toBe("Không nhóm nào đổi policy.");
  });

  const loss = (change: Partial<PolicyLoss>): PolicyLoss => ({
    group_id: accounting, name: "Kế toán", scan_schedule: null, lists: [], agent_version: null, ...change,
  });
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

describe("phiên bản Agent đích", () => {
  const effective = (change: Partial<EffectiveAgentVersion>): EffectiveAgentVersion => ({
    version: null, source: null, locked_by: null, available: false, halted: false, ...change,
  });
  it.each([
    [effective({}), "Chưa đặt đích, Máy giữ bản đang chạy."],
    [effective({ source: ref(warehouse, "Kế toán kho") }), "Giữ nguyên bản đang chạy. Đặt riêng cho nhóm này."],
    [effective({ version: "1.1.0", source: ref(accounting, "Kế toán") }), "Phiên bản 1.1.0. Kế thừa từ Kế toán."],
  ])("đích có hiệu lực %#", (given, text) => expect(effectiveVersionText(given, warehouse)).toBe(text));

  it("chỉ nhóm phía trên khoá mới chặn sửa", () => {
    const locked = (locked_by: GroupRef | null) => ({ ...policy({}), effective_agent_version: effective({ locked_by }) });
    expect(versionLockText(locked(ref(rootGroupID, "Toàn tổ chức")), warehouse)).toBe("Toàn tổ chức đang khoá phiên bản Agent đích.");
    expect(isVersionLockedAbove(locked(ref(rootGroupID, "Toàn tổ chức")), warehouse)).toBe(true);
    expect(versionLockText(locked(ref(warehouse, "Kế toán kho")), warehouse)).toBe("Nhóm này đang khoá phiên bản Agent đích cho các nhóm bên dưới.");
    expect(isVersionLockedAbove(locked(ref(warehouse, "Kế toán kho")), warehouse)).toBe(false);
    expect(versionLockText(locked(null), warehouse)).toBeNull();
    expect(isVersionLockedAbove(policy({}), warehouse)).toBe(false); // Agent Management bản cũ không trả trường này.
    expect(lockedSectionsText(locked(hidden), warehouse)).toBe("Nhóm phía trên đang khoá phiên bản Agent đích.");
  });

  it.each([
    [{ mode: "inherit", version: null, locked: false }, accounting, "Kế thừa nhóm cha"],
    [{ mode: "inherit", version: null, locked: false }, rootGroupID, "Chưa đặt đích"],
    [{ mode: "keep", version: null, locked: false }, accounting, "Giữ nguyên bản đang chạy"],
    [{ mode: "version", version: "1.1.0", locked: true }, accounting, "Phiên bản 1.1.0, khoá cho các nhóm bên dưới"],
  ] as const)("thiết đặt của riêng nhóm %#", (given, groupID, text) => expect(agentVersionText(given, groupID)).toBe(text));

  it("đích sẽ mất được nói sau tên nhóm", () => {
    const lost = (agent_version: AgentVersionSetting) => lossText({ group_id: accounting, name: "Kế toán", scan_schedule: null, lists: [], agent_version });
    expect(lost({ mode: "version", version: "1.0.0", locked: false })).toBe("sẽ mất phiên bản Agent đích riêng: 1.0.0");
    expect(lost({ mode: "keep", version: null, locked: true })).toBe("sẽ mất khoá riêng và phiên bản Agent đích riêng: giữ nguyên bản đang chạy");
    expect(lost({ mode: "inherit", version: null, locked: true })).toBe("sẽ mất khoá riêng ở phiên bản Agent đích");
  });

  it("tiến độ chỉ kể những số khác 0", () => {
    const counts = { on_target: 17, waiting: 2, downloading: 0, restarting: 0, failed: 0, higher: 0, unsupported: 0 };
    expect(upgradeTotal(counts)).toBe(19);
    expect(upgradeProgressText(counts)).toBe("Gồm nhóm con: 17/19 Máy đã lên đích.");
    expect(upgradeProgressText({ ...counts, failed: 1, higher: 2, unsupported: 3 }))
      .toBe("Gồm nhóm con: 17/25 Máy đã lên đích, 1 Máy lỗi, 2 Máy đang chạy bản cao hơn đích, 3 Máy có Agent chưa hỗ trợ.");
  });

  const upgrade = { upgrade: 19, downgrade: 0, on_target: 0, unsupported: 1, download_bytes: 19 * 100 * 1024 ** 2, machines: 20 };
  const impact = (change: Partial<Impact>): Impact => ({
    groups: 1, machines: 20, unsupported_machines: 1, losses: [], losses_digest: null, upgrade, ...change,
  });
  it("câu trước khi lưu: số Máy sẽ nâng cấp, lượng tải, Máy chưa hỗ trợ", () => {
    expect(versionImpactText(impact({}), "1.1.0")).toBe(
      "1 nhóm, 20 Máy sẽ đổi phiên bản Agent đích. 19 Máy sẽ nâng cấp lên 1.1.0, tải khoảng 1,9 GB. 1 Máy có Agent chưa hỗ trợ nên không đổi.");
    expect(versionImpactText(impact({ groups: 0 }), "1.1.0")).toBe("Không nhóm nào đổi phiên bản Agent đích.");
  });

  it("Máy chạy bản cao hơn thì nói là giữ nguyên, vì hạ phiên bản phải xác nhận riêng", () => {
    expect(upgradeText({ ...upgrade, upgrade: 0, downgrade: 17, download_bytes: 0 }, "1.0.0"))
      .toBe("Không Máy nào sẽ nâng cấp. 17 Máy đang chạy bản cao hơn giữ nguyên.");
    expect(upgradeText({ ...upgrade, upgrade: 2, download_bytes: 1024 ** 3 }, null)).toBe("2 Máy sẽ nâng cấp, tải khoảng 1 GB.");
  });

  it("đã đánh dấu ô hạ thì nói số Máy sẽ hạ, lượng tải tính chung", () => {
    const lower = { ...upgrade, upgrade: 0, downgrade: 17, machines: 22, download_bytes: 17 * 100 * 1024 ** 2 };
    expect(downgradeText(lower, "1.0.0")).toBe("17 trên 22 Máy đang chạy bản cao hơn 1.0.0.");
    expect(upgradeText(lower, "1.0.0", true)).toBe("17 Máy sẽ hạ về 1.0.0. Tải khoảng 1,7 GB.");
    expect(upgradeText({ ...upgrade, upgrade: 2, downgrade: 1, download_bytes: 1024 ** 3 }, "1.0.0", true))
      .toBe("2 Máy sẽ nâng cấp lên 1.0.0. 1 Máy sẽ hạ về 1.0.0. Tải khoảng 1 GB.");
    // Không còn Máy nào cao hơn thì dấu chọn không đổi câu.
    expect(upgradeText(upgrade, "1.1.0", true)).toBe(upgradeText(upgrade, "1.1.0"));
  });

  it("chỉ xác nhận hạ thì đích không đổi nhưng vẫn kể số Máy", () => {
    const only = impact({ groups: 0, unsupported_machines: 0, upgrade: { ...upgrade, upgrade: 0, downgrade: 17, unsupported: 0, download_bytes: 0 } });
    expect(versionImpactText(only, "1.0.0")).toBe("Đích không đổi. Không Máy nào sẽ nâng cấp. 17 Máy đang chạy bản cao hơn giữ nguyên.");
  });

  // 06.21 việc mở 5: dời nhóm là một cách đổi đích của cả nhánh.
  it("dời nhóm nói thêm số Máy sẽ nâng cấp khi đích của nhánh đổi", () => {
    expect(moveImpactText(impact({ groups: 2, unsupported_machines: 0, upgrade: { ...upgrade, downgrade: 1 } }))).toBe(
      "2 nhóm, 20 Máy sẽ đổi policy. 19 Máy sẽ nâng cấp, tải khoảng 1,9 GB. 1 Máy đang chạy bản cao hơn giữ nguyên.");
    expect(moveImpactText(impact({ upgrade: null }))).toBe("1 nhóm, 20 Máy sẽ đổi policy. 1 Máy có Agent chưa hỗ trợ nên không đổi.");
  });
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
    policy: { applied: 9 - pending, pending, slow: 0, failed: 0, unsupported: 0 }, upgrade: null,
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
