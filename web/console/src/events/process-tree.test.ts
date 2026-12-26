import { describe, expect, it } from "vitest";
import { buildProcessTree, eventPID, nodeTitle, processTreeSchema, treeKey, type ProcessNode } from "./process-tree";

const node = (id: string, parent: string, more: Partial<ProcessNode> = {}): ProcessNode => ({
  node_id: id, parent_node_id: parent, parent_link: parent ? "inferred" : "none", pid: Number(id.slice(1)),
  started_at: "2026-12-22T07:20:00.000Z", ended_at: null, name: `${id}.exe`, path: "", cmd_line: "", user_name: "",
  event_id: "a".repeat(64), event_time: "2026-12-22T07:20:00.000Z", blocked: false, ...more,
});

// Chuỗi: p1 (chỉ biết PID) → p2 → p3 (đang xem) → p4 và p5; p4 → p6.
const nodes = [
  node("p1", "", { event_id: "", name: "", started_at: null, event_time: null }),
  node("p2", "p1", { parent_link: "missing" }), node("p3", "p2"), node("p4", "p3"), node("p5", "p3"), node("p6", "p4"),
];

describe("cây tiến trình", () => {
  it("đọc phản hồi của API và từ chối loại liên kết lạ", () => {
    const body = { focus_node_id: "p3", truncated: false, complete: true, nodes };
    expect(processTreeSchema.parse(body).nodes).toHaveLength(6);
    expect(processTreeSchema.safeParse({ ...body, nodes: [{ ...nodes[1], parent_link: "guess" }] }).success).toBe(false);
  });

  it("chỉ có nút Cây tiến trình khi sự kiện gắn một tiến trình", () => {
    expect(eventPID(1007, { process: { pid: 40 }, actor: { process: { pid: 30 } } })).toBe(40);
    expect(eventPID(4001, { actor: { process: { pid: 30 } } })).toBe(30);
    expect(eventPID(3002, { user: { name: "an" } })).toBeNull();
    expect(eventPID(4001, { actor: { process: { pid: 0 } } })).toBeNull();
  });

  it("gọi tên nút bằng chữ: đang xem, suy đoán, thiếu sự kiện khởi chạy và chưa tìm", () => {
    const tree = buildProcessTree(nodes);
    expect(nodeTitle(tree.byID.get("p1")!, "p3", tree)).toBe("Không có sự kiện khởi chạy của PID 1");
    // Liên kết thiếu đã nói ở dòng cha, không nhắc lại.
    expect(nodeTitle(tree.byID.get("p2")!, "p3", tree)).toBe("p2.exe · PID 2");
    expect(nodeTitle(tree.byID.get("p3")!, "p3", tree)).toBe("p3.exe · PID 3 (suy đoán theo PID), đang xem");
    // LLD 9.4 mục 8.2: lần chạy bị chặn cũng là sự kiện khởi chạy, nên phải nói là nó không chạy.
    const blocked = buildProcessTree([node("p2", ""), node("p3", "p2", { parent_link: "exact", blocked: true })]);
    expect(nodeTitle(blocked.byID.get("p3")!, "p2", blocked)).toBe("p3.exe · PID 3, đã bị chặn, không chạy");
    expect(nodeTitle(blocked.byID.get("p3")!, "p3", blocked)).toBe("p3.exe · PID 3, đã bị chặn, không chạy, đang xem");
    const cut = buildProcessTree([nodes[0], node("p2", "p1", { parent_link: "not_searched" })]);
    expect(nodeTitle(cut.byID.get("p1")!, "p2", cut)).toBe("Chưa tìm tiến trình cha PID 1");
  });

  it("đi bằng phím mũi tên, thu và mở nhánh", () => {
    const tree = buildProcessTree(nodes);
    const press = (key: string, current: string, collapsed: ReadonlySet<string> = new Set<string>()) =>
      treeKey(tree, key, current, collapsed);
    expect(press("ArrowDown", "p3")?.focus).toBe("p4");
    expect(press("ArrowDown", "p6")?.focus).toBe("p5"); // Theo thứ tự trên màn hình: p4, p6, rồi p5.
    expect(press("ArrowUp", "p5")?.focus).toBe("p6");
    expect(press("ArrowDown", "p5")?.focus).toBe("p5");
    expect(press("Home", "p5")?.focus).toBe("p1");
    expect(press("End", "p1")?.focus).toBe("p5");
    // Trái: thu nhánh đang mở; lá hay nhánh đã thu thì lên cha.
    expect([...press("ArrowLeft", "p4")!.collapsed]).toEqual(["p4"]);
    expect(press("ArrowLeft", "p4", new Set(["p4"]))?.focus).toBe("p3");
    expect(press("ArrowLeft", "p6")?.focus).toBe("p4");
    // Phải: mở nhánh đã thu; đang mở thì xuống con đầu.
    expect([...press("ArrowRight", "p4", new Set(["p4"]))!.collapsed]).toEqual([]);
    expect(press("ArrowRight", "p3")?.focus).toBe("p4");
    expect(press("ArrowDown", "p4", new Set(["p4"]))?.focus).toBe("p5");
    expect(press("a", "p3")).toBeNull();
  });
});
