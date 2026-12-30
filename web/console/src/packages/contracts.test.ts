import { describe, expect, it } from "vitest";
import { ApiError } from "../api";
import {
  catalogOverdueText, isActive, isRuleHandoff, keyNote, keyNotices, noKeysText, packageCountTexts, packageStateText, packageStoreSchema, packageUsesText,
  rejectionText, removeErrorText, removeProblemText, rulesOverdueText, sizeText,
  uploadPackageText, uploadPercent, uploadReplySchema, uploadResultText, type PackageUpload, type StoredPackage,
} from "./contracts";

// Thân GET /api/v1/packages đúng như test của API Gateway đòi (internal/apigateway/packages_test.go). Hai bên chép
// cùng một chuỗi để lệch hợp đồng thì đỏ.
const body = JSON.parse(`{"server_version":"0.6.0","free_bytes":8589934592,"min_free_bytes":1073741824,
  "trusted_keys":[
    {"kind":"agent","key_ids":["0123456789abcdef"],"rejected_files":["agent/K2.pem"]},
    {"kind":"content","key_ids":[],"rejected_files":[]},
    {"kind":"rules","key_ids":[],"rejected_files":[]}],
  "packages":[{"id":"8f14e45f-ceea-467f-a0f4-5c3b7e1d2a90","kind":"rules","name":"windows-co-ban","title":"Luật Windows cơ bản",
    "version":"1.10.0","min_server_version":"0.6.0","released_at":"2026-12-01T02:00:00.000Z","file_count":3,"total_bytes":4096,
    "manifest_sha256":"ab","key_ids":["0123456789abcdef"],"imported_by_name":"quan-tri","imported_at":"2026-12-30T02:00:00.000Z",
    "state":"locked","rule_review":"rejected","rule_problems":[{"rule_key":"luat-1","code":"QUERY_INVALID","detail":"cột 5"}],
    "rule_problem_count":2000,"uses":["target","previous","unknown"],"remove_error":"PACKAGE_IN_USE"}],"uploads":[],
  "rules_synced_at":"2026-12-30T03:00:00.000Z","rules_overdue":true,
  "catalog_synced_at":"2026-12-30T03:05:00.000Z","catalog_overdue":true}`) as { packages: object[]; trusted_keys: { key_ids: string[] }[] };

// Thân của một lượt nhập, cùng chuỗi với receivingJSON ở internal/apigateway/package_uploads_test.go.
const receiving = uploadReplySchema.parse({ upload: JSON.parse(`{"id":"0b9b8f0e-3a55-4d4e-9d0a-6f1d3f6a7c11",
  "file_name":"agent-1.1.0.edrpkg","size_bytes":104857600,"received_bytes":4194304,
  "state":"receiving","kind":"agent","name":"","version":"1.1.0","released_at":"2027-01-11T02:00:00.000Z","file_count":3,
  "package_id":"","already_stored":false,"signatures_added":false,"error_code":"","error_detail":"",
  "created_by":"8767b332-a783-46d3-a8b8-1a2755469109","created_by_name":"quan-tri",
  "created_at":"2027-01-12T02:10:00.000Z","updated_at":"2027-01-12T02:10:05.000Z"}`) }).upload;

describe("hợp đồng kho gói", () => {
  it("đọc được thân của API Gateway", () => {
    const store = packageStoreSchema.parse(body);
    expect(store.packages[0].version).toBe("1.10.0");
    expect(store.trusted_keys.map(({ kind }) => kind)).toEqual(["agent", "content", "rules"]);
  });

  // Tình trạng hay loại lạ là lỗi tải, không được vẽ thành một gói dùng được.
  it.each([{ state: "unknown" }, { kind: "driver" }, { version: null }, { rule_review: "unknown" }, { uses: ["moi"] }])("từ chối gói sai khuôn %o", (wrong) => {
    expect(packageStoreSchema.safeParse({ ...body, packages: [{ ...body.packages[0], ...wrong }] }).success).toBe(false);
  });
});

describe("câu về khoá công khai", () => {
  it("chưa có khoá thì nêu tên thư mục cần đặt khoá", () => {
    for (const keys of [undefined, { kind: "rules" as const, key_ids: [], rejected_files: [] }]) {
      const notices = keyNotices("rules", keys);
      expect(notices).toHaveLength(1);
      expect(notices[0]).toMatch(/^Chưa có khoá công khai cho loại này\. .*thư mục con rules /);
    }
  });

  it("nêu tên tệp bị bỏ qua, và cả thư mục khi không đọc được", () => {
    expect(keyNotices("agent", { kind: "agent", key_ids: ["0123456789abcdef"], rejected_files: ["agent/K2.pem"] }))
      .toEqual(["Không dùng được tệp khoá K2.pem. Xem log của Update Service."]);
    expect(keyNotices("agent", { kind: "agent", key_ids: [], rejected_files: ["agent"] })[1])
      .toBe("Không đọc được thư mục khoá agent. Xem log của Update Service.");
    expect(keyNotices("agent", { kind: "agent", key_ids: ["0123456789abcdef"], rejected_files: [] })).toEqual([]);
  });

  it("cảnh báo khi không còn khoá nào, và không nói đã khoá gói khi kho trống", () => {
    const store = packageStoreSchema.parse(body);
    expect(noKeysText(store)).toBe("");
    const none = store.trusted_keys.map((keys) => ({ ...keys, key_ids: [] }));
    expect(noKeysText({ ...store, trusted_keys: none })).toContain("đã khoá mọi gói");
    expect(noKeysText({ ...store, trusted_keys: none, packages: [] })).toContain("chưa nhập được gói nào");
  });
});

describe("tình trạng của một gói", () => {
  const text = (change: Partial<StoredPackage>) => packageStateText({ kind: "rules", state: "available", rule_review: "", rule_problems: [], ...change });
  const refused = [{ rule_key: "", code: "RULE_PACKAGE_INVALID", detail: "" }]; // Detection engine không nhận cả gói.

  it("gói đang xoá nói đúng bên phải chờ", () => {
    expect(text({ state: "removing" })).toBe("Đang xoá, chờ Detection engine");
    expect(text({ kind: "agent", state: "removing" })).toBe("Đang xoá, chờ Agent Management");
  });

  it("gói luật dùng được thì nói nó đang ở đâu bên Detection engine", () => {
    expect((["waiting", "pending", "rejected", "applied"] as const).map((rule_review) => text({ rule_review })))
      .toEqual(["Đang chờ Detection engine", "Chờ xem trước", "Bị từ chối", "Đang dùng"]);
    expect(text({ rule_review: "waiting", rule_problems: refused })).toBe("Detection engine không nhận gói này");
    expect(text({ kind: "agent" })).toBe("Dùng được");
  });

  it("tệp trong kho hỏng hay khoá đã gỡ thì nói điều đó trước", () => {
    expect(text({ state: "missing", rule_review: "waiting" })).toBe("Thiếu tệp, hãy nhập lại");
    expect(text({ state: "locked", rule_review: "applied" })).toBe("Khoá đã gỡ");
  });

  it("chỉ gói còn đang được giao mới làm trang đọc lại dày hơn", () => {
    const item = (change: Partial<StoredPackage>) => ({ state: "available", rule_review: "waiting", rule_problems: [], ...change }) as unknown as StoredPackage;
    expect(isRuleHandoff(item({}))).toBe(true);
    for (const change of [{ rule_problems: refused }, { state: "missing" }, { rule_review: "pending" }] as const) {
      expect(isRuleHandoff(item(change as Partial<StoredPackage>))).toBe(false);
    }
  });

  it("nói Detection engine chưa nhận danh sách từ lúc nào", () => {
    const now = new Date("2026-12-30T08:00:00.000Z");
    const synced = "2026-12-30T03:05:00.000Z";
    expect(rulesOverdueText({ rules_overdue: false, rules_synced_at: synced }, now)).toBe("");
    expect(rulesOverdueText({ rules_overdue: true, rules_synced_at: synced }, now))
      .toMatch(/^Detection engine chưa nhận danh sách gói luật từ \d\d:05 \d\d\/12\. Gói luật mới nhập chưa xem trước được\.$/);
    expect(rulesOverdueText({ rules_overdue: true, rules_synced_at: null }, now))
      .toBe("Detection engine chưa nhận danh sách gói luật lần nào. Gói luật mới nhập chưa xem trước được.");
  });
});

describe("xoá gói", () => {
  const store = packageStoreSchema.parse(body);

  it("nói gói đang dùng vào việc gì, kể cả việc mà Gateway chưa biết", () => {
    expect(packageUsesText(store.packages[0])).toBe("Phiên bản đích, Bản trước, Đang dùng");
    expect(packageUsesText({ uses: [] })).toBe("—");
  });

  it("dòng của gói giữ lý do bị từ chối, trừ khi đang xoá lại", () => {
    expect(removeErrorText(store.packages[0])).toBe("Lần xoá gần nhất không được: gói đang được dùng.");
    // Gói Agent chỉ "đang được dùng" theo một nghĩa: có nhóm Máy chọn nó làm đích.
    expect(removeErrorText({ kind: "agent", state: "available", remove_error: "PACKAGE_IN_USE" }))
      .toBe("Lần xoá gần nhất không được: gói đang là phiên bản đích của ít nhất một nhóm Máy. "
        + "Chọn phiên bản khác cho các nhóm đó ở trang Nhóm rồi xoá.");
    expect(removeErrorText({ kind: "agent", state: "removing", remove_error: "PACKAGE_IN_USE" })).toBe("");
    expect(removeErrorText({ kind: "agent", state: "available", remove_error: "" })).toBe("");
    expect(removeErrorText({ kind: "agent", state: "available", remove_error: "MA_MOI" })).toContain("server từ chối (MA_MOI)");
  });

  it("mỗi lý do bấm Xoá không xong một câu riêng", () => {
    const texts = [
      new ApiError(409, "PACKAGE_IN_USE"), new ApiError(409, "CATALOG_REJECTED"), new ApiError(409, "PACKAGE_REMOVE_UNSUPPORTED"),
      new ApiError(403, "FORBIDDEN"), new ApiError(403, "CSRF_INVALID"), new ApiError(503, "TEMPORARILY_UNAVAILABLE"),
    ].map((error) => removeProblemText(error, "agent"));
    expect(new Set(texts).size).toBe(texts.length);
    for (const text of texts) expect(text).not.toMatch(/[A-Z]+_[A-Z]+/);
    // Đứt mạng thì server có thể đã nhận yêu cầu, nên không được nói là chưa xoá.
    expect(removeProblemText(new TypeError("Failed to fetch"), "agent")).toContain("chưa biết gói đã được xoá chưa");
  });

  it("cảnh báo từ lúc nào Agent Management chưa nhận danh sách gói", () => {
    const time = (value: string) => value.slice(11, 16);
    expect(catalogOverdueText(store, time)).toBe("Agent Management chưa nhận danh sách gói từ 03:05. Gói mới nhập chưa chọn được.");
    expect(catalogOverdueText({ ...store, catalog_synced_at: null }, time)).toContain("chưa nhận danh sách gói lần nào.");
    expect(catalogOverdueText({ ...store, catalog_overdue: false }, time)).toBe("");
  });
});

it("gói bị khoá dù còn mã khoá đang tin thì nói tệp trong kho thiếu chữ ký số đó", () => {
  expect(keyNote({ state: "locked" }, "k2", ["k2", "k3"])).toBe("Tệp trong kho thiếu chữ ký số này, hãy nhập lại.");
  expect(keyNote({ state: "locked" }, "k1", ["k2", "k3"])).toBe(""); // Khoá đã gỡ: tình trạng của gói đã nói rồi.
  expect(keyNote({ state: "available" }, "k2", ["k2"])).toBe("");
});

it("đổi cỡ sang chữ theo bậc 1.024", () => {
  expect([0, 1023, 1024, 1_610_612_736, 5_368_709_120, 2 ** 50].map(sizeText))
    .toEqual(["0 byte", "1.023 byte", "1 KB", "1,5 GB", "5 GB", "1.024 TB"]);
});

describe("số gói trên trần", () => {
  const packages = (count: number, change: (index: number) => object) =>
    Array.from({ length: count }, (_, index) => ({ kind: "agent", name: "", ...change(index) }) as StoredPackage);
  const store = packageStoreSchema.parse(body);

  it("đếm gói luật theo tên, không theo phiên bản", () => {
    const rules = packages(5, () => ({ kind: "rules", name: "windows-co-ban" }));
    expect(packageCountTexts({ ...store, packages: rules }, true)).toEqual(["Gói Agent 0/10", "Bộ nhận diện 0/5", "Gói luật 1/20 tên"]);
  });

  it("loại đã đầy thì nhắc xoá bớt, chỉ với người nhập được gói", () => {
    const full = { ...store, packages: packages(10, () => ({})) };
    expect(packageCountTexts(full, true)[0]).toBe("Gói Agent 10/10, hãy xoá bớt trước khi nhập");
    expect(packageCountTexts(full, false)[0]).toBe("Gói Agent 10/10");
  });
});

describe("câu của một lượt nhập", () => {
  const upload = (change: Partial<PackageUpload>): PackageUpload => ({ ...receiving, ...change });
  const rejected = (error_code: string, error_detail = "", kind: PackageUpload["kind"] = "agent") =>
    rejectionText({ error_code, error_detail, kind }, "0.6.0");

  // Đủ mọi mã ở internal/contract/packagecontract/reject.go và internal/contract/updateservicecontract. Hai mã chung một
  // câu thì người vận hành không biết sửa gì, nên mỗi mã một câu riêng.
  it("mỗi lý do từ chối một câu riêng, không câu nào lộ mã", () => {
    const codes = [
      "PACKAGE_FORMAT", "PACKAGE_SIGNATURE", "PACKAGE_WRONG_KEY", "PACKAGE_MANIFEST", "PACKAGE_SIZE_MISMATCH", "PACKAGE_TOO_LARGE",
      "PACKAGE_SERVER_TOO_OLD", "PACKAGE_VERSION_REUSED", "PACKAGE_NOT_NEWER", "PACKAGE_LIMIT", "PACKAGE_SIGNATURE_LIMIT",
      "PACKAGE_REMOVING", "PACKAGE_HASH_MISMATCH", "PACKAGE_STORE_FAILED",
    ];
    const texts = codes.map((code) => rejected(code, "0.7.0"));
    expect(new Set(texts).size).toBe(codes.length);
    for (const text of texts) expect(text).not.toContain("PACKAGE_");
    expect(rejected("PACKAGE_MOI")).toBe("Server từ chối gói (PACKAGE_MOI).");
  });

  it("gói cần server mới hơn thì nêu hai phiên bản, và thôi nhắc nâng cấp khi server đã đủ mới", () => {
    expect(rejected("PACKAGE_SERVER_TOO_OLD", "0.10.0"))
      .toBe("Gói cần EDR Server từ phiên bản 0.10.0, server đang là 0.6.0. Hãy nâng cấp server trước.");
    expect(rejected("PACKAGE_SERVER_TOO_OLD", "0.5.9")).toBe("Gói cần EDR Server từ phiên bản 0.5.9.");
    expect(rejected("PACKAGE_SERVER_TOO_OLD", "0.6.0")).toBe("Gói cần EDR Server từ phiên bản 0.6.0.");
  });

  it("nêu tệp sai mã băm, và nơi gỡ bớt gói luật", () => {
    expect(rejected("PACKAGE_HASH_MISMATCH", "payload/agent.exe")).toBe("Tệp payload/agent.exe trong gói không đúng mã băm.");
    expect(rejected("PACKAGE_LIMIT", "", "rules")).toContain("trang Luật");
    expect(rejected("PACKAGE_MANIFEST")).toBe("Thông tin trong gói không hợp lệ.");
  });

  it("gói đã có trong kho thì nói rõ có thêm gì không", () => {
    const done = { state: "done", already_stored: true } as const;
    expect(uploadResultText(upload({ state: "done" }), "0.6.0")).toBe("Đã nhập.");
    expect(uploadResultText(upload(done), "0.6.0")).toBe("Gói này đã có trong kho.");
    expect(uploadResultText(upload({ ...done, signatures_added: true }), "0.6.0")).toBe("Gói này đã có trong kho, đã thêm chữ ký số mới.");
    expect(uploadResultText(upload({ ...done, received_bytes: receiving.size_bytes }), "0.6.0")).toBe("Gói này đã có trong kho, đã nhập lại.");
  });

  it("tên gói, phần trăm và lượt còn chạy", () => {
    expect(uploadPackageText(receiving)).toBe("Gói Agent 1.1.0");
    expect(uploadPackageText({ kind: "rules", name: "windows-co-ban", version: "2.0.0" })).toBe("Gói luật windows-co-ban 2.0.0");
    expect(uploadPackageText({ kind: "", name: "", version: "" })).toBe("");
    expect(uploadPercent({ received_bytes: 999, size_bytes: 1000 })).toBe(99);
    expect((["receiving", "verifying", "done", "failed", "cancelled", "expired"] as const).filter((state) => isActive(upload({ state }))))
      .toEqual(["receiving", "verifying"]);
  });
});
