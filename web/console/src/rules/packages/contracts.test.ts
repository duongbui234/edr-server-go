import { describe, expect, it } from "vitest";
import { ApiError } from "../../api";
import {
  blockText, changesOf, changeWarning, dropsText, groupPackages, isOutcomeUnknown, modeChangeText, packagePreviewSchema, previewSummary, restText,
  rulePackageErrorMessage, rulePackageListSchema, ruleProblemText, truncatedText, type RuleChange, type RulePackage,
} from "./contracts";

// Hai thân dưới đây chép đúng chuỗi mà test của API Gateway đòi (internal/apigateway/rule_packages_test.go), để lệch hợp
// đồng thì đỏ.
const listBody = JSON.parse(`{"packages":[
  {"package_id":"8f14e45f-ceea-467f-a0f4-5c3b7e1d2a90","name":"windows-co-ban","title":"Luật Windows cơ bản","version":"3.0.0",
    "released_at":"2026-12-30T01:00:00.000Z","imported_by_name":"nhap","received_at":"2026-12-30T02:00:00.000Z","state":"applied","rule_count":200,
    "blocked":"key_removed","problems":[],"problem_count":0,"applied_at":"2026-12-30T03:00:00.000Z","applied_by_name":"quan-tri","running_count":50},
  {"package_id":"p2","name":"windows-co-ban","title":"","version":"3.1.0","released_at":null,"imported_by_name":"","received_at":null,"state":"rejected",
    "rule_count":0,"blocked":"unknown","problems":[{"rule_key":"luat-1","code":"QUERY_INVALID","detail":"cột 5"}],"problem_count":2000,
    "applied_at":null,"applied_by_name":"","running_count":0}]}`) as { packages: object[] };
const previewBody = JSON.parse(`{"package":{"package_id":"8f14e45f-ceea-467f-a0f4-5c3b7e1d2a90","name":"windows-co-ban","title":"","version":"3.1.0","released_at":null,
    "imported_by_name":"","received_at":null,"state":"pending","rule_count":0,"blocked":"none","problems":[],"problem_count":0,"applied_at":null,
    "applied_by_name":"","running_count":0},
  "preview_token":"abc","replaces_version":"3.0.0","unchanged":7,"drops_versions":["3.0.1"],"changes":[
    {"kind":"added","rule_key":"a","rule_id":"r1","name":"Luật A","counting":true,"mode_after":"draft","no_slot":true,"rest_skipped":false},
    {"kind":"changed","rule_key":"b","rule_id":"r2","name":"Luật B","counting":false,"mode_before":"paused","mode_after":"trial","no_slot":false,"mode_remembered":"alert","rest_skipped":true},
    {"kind":"dropped","rule_key":"c","rule_id":"r3","name":"Luật C","counting":false,"mode_before":"alert","mode_after":"paused","no_slot":false,"rest_skipped":false}]}`) as object;

const { packages } = rulePackageListSchema.parse(listBody);
const item = (change: Partial<RulePackage>): RulePackage => ({ ...packages[0], ...change });
const change = (edit: Partial<RuleChange>): RuleChange => ({
  kind: "added", rule_key: "a", rule_id: "r1", name: "Luật A", counting: false, mode_after: "trial", no_slot: false, rest_skipped: false, ...edit,
});
const repeat = (count: number, edit: Partial<RuleChange>) => Array.from({ length: count }, () => change(edit));

describe("hợp đồng gói luật", () => {
  it("đọc được hai thân của API Gateway", () => {
    expect(packages.map(({ state }) => state)).toEqual(["applied", "rejected"]);
    const preview = packagePreviewSchema.parse(previewBody);
    expect(preview.changes.map(modeChangeText)).toEqual(["Luật mới → Nháp", "Tạm dừng, trước đây Bật cảnh báo → Chạy thử", "Bật cảnh báo → Tạm dừng"]);
  });

  // Tình trạng lạ là lỗi tải, không được vẽ thành một gói áp dụng được.
  it.each([{ state: "new" }, { blocked: "" }, { rule_count: -1 }])("từ chối gói sai khuôn %o", (wrong) => {
    expect(rulePackageListSchema.safeParse({ packages: [{ ...listBody.packages[0], ...wrong }] }).success).toBe(false);
  });
});

it("gom theo tên gói, tách bản đang dùng khỏi các bản khác", () => {
  const groups = groupPackages([
    item({ package_id: "a", version: "3.1.0", state: "pending" }), item({ package_id: "b" }),
    item({ package_id: "c", name: "linux", title: "", version: "1.0.0", state: "rejected" }),
  ]);
  expect(groups.map(({ name, title, applied, others }) => [name, title, applied?.version, others.map(({ version }) => version)])).toEqual([
    ["windows-co-ban", "Luật Windows cơ bản", "3.0.0", ["3.1.0"]], ["linux", "linux", undefined, ["1.0.0"]],
  ]);
});

describe("câu của bản xem trước", () => {
  it("tóm tắt đúng như mẫu ở 06.16 mục 25", () => {
    const changes = [...repeat(150, { mode_after: "draft", no_slot: true }), ...repeat(50, {})];
    expect(previewSummary(changes)).toBe("Thêm 200 luật: 50 Chạy thử, 150 Nháp vì hết chỗ. Đổi 0. Bỏ 0.");
    expect(previewSummary([])).toBe("Thêm 0 luật. Đổi 0. Bỏ 0.");
    expect(previewSummary([...repeat(2, { kind: "changed" }), ...repeat(1, { kind: "dropped" })])).toBe("Thêm 0 luật. Đổi 2. Bỏ 1.");
  });

  // Luật từng bị bỏ rồi trở lại cũng thuộc nhóm Thêm, và hết chỗ thì vẫn Tạm dừng chứ không vào Nháp.
  it("đếm riêng luật trở lại mà hết chỗ", () => {
    expect(previewSummary([change({ mode_before: "paused", mode_after: "paused", no_slot: true }), change({})]))
      .toBe("Thêm 2 luật: 1 Chạy thử, 1 Tạm dừng vì hết chỗ. Đổi 0. Bỏ 0.");
  });

  it("nhãn cho luật hết chỗ hoặc sẽ bị Tạm dừng, và chỉ cho chúng", () => {
    const warnings: [Partial<RuleChange>, string][] = [
      [{ mode_after: "draft", no_slot: true }, "Vào Nháp vì hết chỗ"],
      [{ kind: "changed", mode_before: "alert", mode_after: "paused", no_slot: true }, "Sẽ Tạm dừng vì hết chỗ"],
      [{ kind: "changed", mode_before: "paused", mode_after: "paused", no_slot: true }, "Vẫn Tạm dừng vì hết chỗ"],
      [{ kind: "dropped", mode_before: "trial", mode_after: "paused" }, "Sẽ Tạm dừng"],
      [{ kind: "changed", mode_before: "paused", mode_after: "paused" }, ""],
      [{ kind: "changed", mode_before: "draft", mode_after: "draft" }, ""],
      [{}, ""],
    ];
    for (const [edit, text] of warnings) expect(changeWarning(change(edit)), JSON.stringify(edit)).toBe(text);
  });

  it("đưa luật cần chú ý lên đầu, phần còn lại giữ thứ tự của gói", () => {
    const changes = [
      change({ rule_key: "1" }), change({ rule_key: "2", mode_after: "draft", no_slot: true }), change({ rule_key: "3" }),
      change({ rule_key: "4", kind: "dropped" }), change({ rule_key: "5", mode_after: "draft", no_slot: true }),
    ];
    expect(changesOf(changes, "added").map(({ rule_key }) => rule_key)).toEqual(["2", "5", "1", "3"]);
  });

  it("chế độ trước và sau, và đoạn đã nghỉ", () => {
    expect(modeChangeText(change({ mode_before: "alert", mode_after: "alert" }))).toBe("Giữ Bật cảnh báo");
    const back = { mode_before: "paused", mode_remembered: "alert" } as const;
    expect(restText(change({ ...back, mode_after: "alert" }))).toBe("Đoạn đã nghỉ chờ người quyết có quét bù không");
    expect(restText(change({ ...back, rest_skipped: true }))).toBe("Đoạn đã nghỉ được bỏ qua");
    expect(restText(change({ ...back, mode_after: "paused" }))).toBe("");
    expect(restText(change({}))).toBe("");
  });

  it("phiên bản sẽ rời kho, và lý do bị chặn", () => {
    expect(dropsText([])).toBe("");
    expect(dropsText(["3.0.1"])).toBe("3.0.1 đang chờ cũng sẽ rời kho.");
    expect(blockText("none")).toBe("");
    // Lý do lạ vẫn phải là bị chặn.
    for (const blocked of ["key_removed", "not_newer", "unknown"] as const) expect(blockText(blocked)).not.toBe("");
  });
});

describe("luật sai trong gói bị từ chối", () => {
  // Đủ mọi mã ở internal/detectionengine/rulesfile.go và content.go. Hai mã chung một câu thì bên phát hành không biết sửa gì.
  it("mỗi mã một câu riêng, không câu nào lộ mã", () => {
    const codes = [
      "RULES_FILE_INVALID", "RULES_FORMAT_UNSUPPORTED", "RULES_EMPTY", "RULES_TOO_MANY", "KEY_INVALID", "KEY_DUPLICATE", "FIELD_UNKNOWN",
      "FIELD_DUPLICATE", "FIELD_TYPE", "REQUIRED", "TOO_LONG", "INVALID", "OUT_OF_RANGE", "NOT_ALLOWED", "TOO_FREQUENT", "TOO_MANY", "DUPLICATE",
      "UNKNOWN_FIELD", "MUST_BE_COUNT_FIELD",
    ];
    const texts = codes.map((code) => ruleProblemText({ code, detail: "" }));
    expect(new Set(texts).size).toBe(codes.length);
    for (const [index, text] of texts.entries()) expect(text).not.toContain(codes[index]);
    expect(ruleProblemText({ code: "MA_MOI", detail: "name" })).toBe("Lỗi MA_MOI: name");
  });

  // Bộ phân tích truy vấn cũng có mã FIELD_UNKNOWN: phải nói về câu truy vấn, không phải trường lạ của tệp.
  it("lỗi câu truy vấn nêu vị trí, kể cả khi mã trùng tên với mã của tệp", () => {
    expect(ruleProblemText({ code: "FIELD_UNKNOWN", detail: "query, ký tự 14: không có trường này" }))
      .toBe("Câu truy vấn sai: ký tự 14: không có trường này");
    expect(ruleProblemText({ code: "CHARACTER_INVALID", detail: "luật thứ 3, query, ký tự 1: chữ lạ" }))
      .toBe("Câu truy vấn sai: luật thứ 3, ký tự 1: chữ lạ");
    expect(ruleProblemText({ code: "FIELD_UNKNOWN", detail: '"Query"' })).toBe('Có trường mà bản EDR Server này không biết: "Query"');
    expect(ruleProblemText({ code: "REQUIRED", detail: "query" })).toBe("Thiếu giá trị bắt buộc: query");
  });

  it("nhắc danh sách bị cắt khi đủ 100 dòng hoặc ít hơn số luật sai", () => {
    const problems = (count: number) => Array.from({ length: count }, () => ({ rule_key: "a", code: "REQUIRED", detail: "name" }));
    expect(truncatedText(problems(2), 2)).toBe("");
    expect(truncatedText(problems(3), 1)).toBe(""); // Một luật sai ba chỗ.
    expect(truncatedText(problems(2), 3)).not.toBe("");
    expect(truncatedText(problems(100), 60)).not.toBe("");
  });
});

describe("lỗi khi xem trước và áp dụng", () => {
  it("mỗi mã một câu, mã khác dùng câu chung", () => {
    expect(rulePackageErrorMessage(new ApiError(409, "RULE_PACKAGE_PREVIEW_STALE"))).toBe("Luật đã đổi từ lúc bạn xem. Hãy xem lại rồi áp dụng.");
    expect(rulePackageErrorMessage(new ApiError(429, "RULE_PACKAGE_PREVIEW_BUSY"))).toBe("Bạn đang có một lượt xem trước khác. Chờ nó xong rồi thử lại.");
    expect(rulePackageErrorMessage(new ApiError(403, "FORBIDDEN"))).toBe("Bạn không có quyền thực hiện thao tác này.");
  });

  it("chỉ mất câu trả lời mới là chưa biết", () => {
    expect([new TypeError("Failed to fetch"), new ApiError(503, "TEMPORARILY_UNAVAILABLE"), new ApiError(504, "UNEXPECTED_RESPONSE")].map(isOutcomeUnknown))
      .toEqual([true, true, true]);
    expect([new ApiError(409, "RULE_PACKAGE_CHANGED"), new ApiError(403, "FORBIDDEN"), new ApiError(404, "RULE_PACKAGE_NOT_FOUND")].map(isOutcomeUnknown))
      .toEqual([false, false, false]);
  });
});
