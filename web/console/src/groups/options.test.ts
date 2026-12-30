import { describe, expect, it } from "vitest";
import { rootGroupID, type GroupNode, type GroupTree } from "./contracts";
import { deletedOptions, treeOptions } from "./options";

const id = (n: number) => `6f1d1c58-4b4e-4c7e-9a3e-${String(n).padStart(12, "0")}`;
const node = (group_id: string, name: string, parent_id: string | null): GroupNode => ({
  group_id, name, parent_id, revision: 1, created_at: "2026-12-25T07:35:10Z", machines: 0,
  policy: { applied: 0, pending: 0, slow: 0, failed: 0, unsupported: 0 }, has_own_policy: false, upgrade: null,
});
const deleted = (n: number, name: string, deleted_at: string): GroupTree["deleted"][number] => ({ group_id: id(n), name, deleted_at });

describe("lựa chọn của ô chọn nhóm", () => {
  it("thụt lề theo tầng bằng EM SPACE, và nói nhóm cha cho trình đọc màn hình", () => {
    const options = treeOptions([
      node(rootGroupID, "Toàn tổ chức", null), node(id(1), "Kế toán", rootGroupID), node(id(2), "Kế toán kho", id(1)),
    ]);
    expect(options).toEqual([
      { id: rootGroupID, text: "Toàn tổ chức", name: "Toàn tổ chức" },
      { id: id(1), text: "\u2003Kế toán", name: "Kế toán, thuộc Toàn tổ chức" },
      { id: id(2), text: "\u2003\u2003Kế toán kho", name: "Kế toán kho, thuộc Kế toán" },
    ]);
  });

  it("nhóm có nhóm cha ngoài phạm vi đứng ở tầng trên cùng và không nói tên nhóm cha", () => {
    expect(treeOptions([node(id(2), "Kế toán kho", id(9))])).toEqual([{ id: id(2), text: "Kế toán kho", name: "Kế toán kho" }]);
  });

  // Đ15: tên của nhóm đã xoá dùng lại được, nên hai nhóm đã xoá có thể trùng tên.
  it("nhóm đã xoá xếp theo tên; trùng tên thì thêm ngày xoá để phân biệt", () => {
    const options = deletedOptions([
      deleted(1, "Kho", "2026-12-20T02:00:00Z"), deleted(2, "Bảo vệ", "2026-12-01T02:00:00Z"), deleted(3, "Kho", "2026-11-02T02:00:00Z"),
    ]);
    expect(options.map(({ name }) => name)).toEqual(["Bảo vệ (đã xoá)", "Kho (đã xoá 20/12/2026)", "Kho (đã xoá 2/11/2026)"]);
    expect(options.every(({ name, text }) => name === text)).toBe(true);
  });
});
