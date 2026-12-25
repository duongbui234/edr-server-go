import { describe, expect, it } from "vitest";
import { groupTreeSchema, rootGroupID, type GroupNode } from "./contracts";
import { ancestors, flattenTree, groupNames, moveTargets, nestRows, scheduleText, type TreeBranch } from "./tree";

const id = (n: number) => `6f1d1c58-4b4e-4c7e-9a3e-${String(n).padStart(12, "0")}`;
const node = (group_id: string, name: string, parent_id: string | null, machines: number, failed = 0): GroupNode => ({
  group_id, name, parent_id, revision: 1, created_at: "2026-12-25T07:35:10Z", machines,
  policy: { applied: machines - failed, pending: 0, slow: 0, failed, unsupported: 0 }, has_own_policy: false,
});

describe("cây nhóm", () => {
  it("xếp cha trước con, theo tên, và cộng Máy của nhóm con", () => {
    const rows = flattenTree([
      node(id(3), "Kế toán kho", id(1), 4, 1), node(id(2), "Nhân sự", rootGroupID, 12),
      node(rootGroupID, "Toàn tổ chức", null, 0), node(id(1), "Kế toán", rootGroupID, 38),
    ]);
    expect(rows.map((row) => [row.node.name, row.depth, row.machines, row.policy.failed])).toEqual([
      ["Toàn tổ chức", 0, 54, 1], ["Kế toán", 1, 42, 1], ["Kế toán kho", 2, 4, 1], ["Nhân sự", 1, 12, 0],
    ]);
  });

  it("nhóm có nhóm cha không thấy được vẫn hiện ở tầng trên cùng", () => {
    expect(flattenTree([node(id(3), "Kế toán kho", id(9), 4)]).map((row) => row.depth)).toEqual([0]);
  });

  it("tên nhóm đã xoá có đuôi, kể cả khi tên được dùng lại", () => {
    const names = groupNames({ groups: [node(id(1), "Kho", null, 0)], deleted: [{ group_id: id(2), name: "Kho", deleted_at: "2026-12-20T02:00:00Z" }] });
    expect([names.get(id(1)), names.get(id(2)), names.get(id(3))]).toEqual(["Kho", "Kho (đã xoá)", undefined]);
  });

  it("nhận ID của nhóm gốc", () => {
    expect(groupTreeSchema.parse({ groups: [node(rootGroupID, "Toàn tổ chức", null, 0)], deleted: [] }).groups).toHaveLength(1);
  });
});

describe("nhánh của cây", () => {
  const rows = flattenTree([
    node(rootGroupID, "Toàn tổ chức", null, 0), node(id(1), "Kế toán", rootGroupID, 38), node(id(3), "Kế toán kho", id(1), 4),
    node(id(2), "Nhân sự", rootGroupID, 12), node(id(4), "Lạc", id(9), 1),
  ]);

  it("xếp các dòng thành danh sách lồng", () => {
    const names = ({ row, children }: TreeBranch): unknown => [row.node.name, children.map(names)];
    expect(nestRows(rows).map(names)).toEqual([
      ["Lạc", []], ["Toàn tổ chức", [["Kế toán", [["Kế toán kho", []]]], ["Nhân sự", []]]],
    ]);
  });

  it("chỗ dời tới bỏ chính nhánh đang dời, và đánh dấu nhóm cha hiện tại", () => {
    expect(moveTargets(rows, id(1)).map(({ row, current }) => [row.node.name, current])).toEqual([
      ["Lạc", false], ["Toàn tổ chức", true], ["Nhân sự", false],
    ]);
  });

  it("các nhóm phía trên, gần nhất trước", () => {
    expect(ancestors(rows, id(3)).map((group) => group.name)).toEqual(["Kế toán", "Toàn tổ chức"]);
    expect(ancestors(rows, id(4))).toEqual([]);
  });
});

describe("câu mô tả lịch", () => {
  it.each([
    [null, "Chưa đặt lịch"],
    [{ mode: "off" }, "Không quét theo lịch"],
    [{ mode: "quick", days: [1, 2, 3, 4, 5], time: "12:30" }, "Quét nhanh, thứ Hai–thứ Sáu, 12:30"],
    [{ mode: "full", days: [7], time: "02:00" }, "Quét toàn bộ, Chủ nhật, 02:00"],
    [{ mode: "full", days: [1, 2, 4], time: "02:00" }, "Quét toàn bộ, thứ Hai, thứ Ba, thứ Năm, 02:00"],
    [{ mode: "quick", days: [1, 2, 3, 4, 5, 6, 7], time: "23:59" }, "Quét nhanh, hằng ngày, 23:59"],
  ] as const)("%j", (schedule, text) => {
    expect(scheduleText(schedule as never)).toBe(text);
  });
});
