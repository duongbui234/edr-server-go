import { describe, expect, it } from "vitest";
import { auditFilterForm, auditFilterParams, auditFilterSchema } from "./filter-params";

// Áp dụng form đọc từ địa chỉ rồi sửa, như khi người dùng bấm "Áp dụng". Trả địa chỉ mới.
function apply(page: string, edit: Record<string, unknown> = {}) {
  return auditFilterParams(auditFilterSchema.parse({ ...auditFilterForm(new URLSearchParams(page)), ...edit })).toString();
}

// Lời nhắn lỗi của từng ô sai, theo tên ô.
function problems(edit: Record<string, unknown>) {
  const result = auditFilterSchema.safeParse({ ...auditFilterForm(new URLSearchParams()), ...edit });
  return Object.fromEntries(result.error?.issues.map((issue) => [issue.path.join("."), issue.message]) ?? []);
}

describe("form lọc kiểm toán và địa chỉ trang", () => {
  it("không nhập gì thì địa chỉ không có tham số", () => {
    expect(apply("")).toBe("");
  });

  it("đọc lại đúng những gì đã ghi lên địa chỉ", () => {
    const page = "actor=an&action=users.create&object_type=user&object_id=u-1&service=identity-access&outcome=failure";
    expect(apply(page)).toBe(page);
  });

  it("đổi giờ của trình duyệt sang UTC", () => {
    const from = "2026-12-21T09:00", to = "2026-12-22T09:00";
    const params = new URLSearchParams(apply("", { from, to }));
    expect(params.get("from")).toBe(new Date(from).toISOString());
    expect(params.get("to")).toBe(new Date(to).toISOString());
    expect(auditFilterForm(params)).toMatchObject({ from: `${from}:00.000`, to: `${to}:00.000` });
  });

  it("bỏ khoảng trắng đầu cuối và bỏ qua ô rỗng", () => {
    expect(apply("", { actor: "  an  ", action: "   " })).toBe("actor=an");
  });

  it("chỉ đúng ô sai thay vì để API trả 400", () => {
    expect(Object.keys(problems({ action: "Users.Create" }))).toEqual(["action"]);
    expect(Object.keys(problems({ objectType: "máy" }))).toEqual(["objectType"]);
    expect(Object.keys(problems({ actor: "a".repeat(257) }))).toEqual(["actor"]);
    expect(Object.keys(problems({ objectID: "a\u0007b" }))).toEqual(["objectID"]);
    expect(Object.keys(problems({ from: "2026-12-22T09:00", to: "2026-12-21T09:00" }))).toEqual(["to"]);
  });
});
