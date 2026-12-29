import { describe, expect, it } from "vitest";
import { keyNotices, noKeysText, packageStateText, packageStoreSchema, sizeText } from "./contracts";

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
    "state":"locked"}]}`) as { packages: object[]; trusted_keys: { key_ids: string[] }[] };

describe("hợp đồng kho gói", () => {
  it("đọc được thân của API Gateway", () => {
    const store = packageStoreSchema.parse(body);
    expect(store.packages[0].version).toBe("1.10.0");
    expect(store.trusted_keys.map(({ kind }) => kind)).toEqual(["agent", "content", "rules"]);
  });

  // Tình trạng hay loại lạ là lỗi tải, không được vẽ thành một gói dùng được.
  it.each([{ state: "unknown" }, { kind: "driver" }, { version: null }])("từ chối gói sai khuôn %o", (wrong) => {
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

it("gói đang xoá nói đúng bên phải chờ", () => {
  expect(packageStateText({ kind: "rules", state: "removing" })).toBe("Đang xoá, chờ Detection engine");
  expect(packageStateText({ kind: "agent", state: "removing" })).toBe("Đang xoá, chờ Agent Management");
});

it("đổi cỡ sang chữ theo bậc 1.024", () => {
  expect([0, 1023, 1024, 1_610_612_736, 5_368_709_120, 2 ** 50].map(sizeText))
    .toEqual(["0 byte", "1.023 byte", "1 KB", "1,5 GB", "5 GB", "1.024 TB"]);
});
