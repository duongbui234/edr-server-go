import { describe, expect, it } from "vitest";
import { ApiError } from "../api";
import { moveBody, moveErrorMessage, moveOutcome, moveProblem, moveResponseSchema, stillMarked, type MovedMachine } from "./move";

const target = "7a2e0c11-0b1d-4a53-8d0f-2f6f8f1c9b22";
const elsewhere = "a6e63087-2cf8-4254-9861-e2d80541f8dc";
const agent = (n: number) => `0b9e6c1e-52a0-4c58-8a53-${String(n).padStart(12, "0")}`;
const names = new Map([[target, "Nhân sự"], [elsewhere, "Kho"]]);
const moved = (change: Partial<MovedMachine>): MovedMachine => ({ agent_id: agent(1), hostname: "KT-05", result: "moved", group_id: target, ...change });

describe("chuyển Máy sang nhóm khác", () => {
  it("gửi kèm nhóm người dùng đang thấy ở từng Máy", () => {
    expect(moveBody(target, [{ agentID: agent(1), hostname: "KT-05", groupID: elsewhere }])).toEqual({
      target_group_id: target, machines: [{ agent_id: agent(1), from_group_id: elsewhere }],
    });
  });

  it("chặn khi chưa chọn Máy hoặc quá 100 Máy", () => {
    expect(moveProblem(0)).toBe("Chọn ít nhất một Máy.");
    expect(moveProblem(100)).toBeNull();
    expect(moveProblem(101)).toBe("Mỗi lần chuyển tối đa 100 Máy. Hãy bỏ bớt.");
  });

  it("nói đúng năm loại kết quả; nhóm lạ thì hiện ID", () => {
    expect(moveOutcome(moved({}), names)).toBe("Đã chuyển");
    expect(moveOutcome(moved({ result: "unchanged" }), names)).toBe("Đã ở nhóm đích từ trước");
    expect(moveOutcome(moved({ result: "conflict", group_id: elsewhere }), names)).toBe("Chưa chuyển, vì người khác vừa chuyển Máy này sang nhóm Kho");
    expect(moveOutcome(moved({ result: "conflict", group_id: agent(9) }), names)).toContain(agent(9));
    expect(moveOutcome(moved({ result: "ended" }), names)).toBe("Không chuyển được, vì bản cài này đã kết thúc vòng đời");
    expect(moveOutcome(moved({ result: "out_of_scope", hostname: null, group_id: null }), names))
      .toBe("Không có Máy này, hoặc Máy ngoài phạm vi của bạn");
  });

  // Người dùng phải xem lại Máy bị người khác chuyển; lần sau gửi nhóm mới thì mới chuyển được.
  it("chỉ giữ dấu chọn của Máy vừa bị người khác chuyển, kèm nhóm mới của nó", () => {
    const marked = new Map([1, 2, 3].map((n) => [`may-${n}`, { agentID: agent(n), hostname: `KT-0${n}`, groupID: "cu" }]));
    expect([...stillMarked(marked, [moved({}), moved({ agent_id: agent(2), result: "conflict", group_id: elsewhere })])]).toEqual([
      ["may-2", { agentID: agent(2), hostname: "KT-02", groupID: elsewhere }],
      ["may-3", { agentID: agent(3), hostname: "KT-03", groupID: "cu" }], // Không gửi trong lần này.
    ]);
  });

  it("đọc được Máy ngoài phạm vi, không có tên và nhóm; từ chối kết quả lạ", () => {
    expect(moveResponseSchema.parse({ items: [moved({ result: "out_of_scope", hostname: null, group_id: null })] }).items).toHaveLength(1);
    expect(moveResponseSchema.safeParse({ items: [{ ...moved({}), result: "xong" }] }).success).toBe(false);
  });

  it("lỗi mạng và 5xx thì nói bấm lại không sao; nhóm đích mất hoặc không có quyền thì nói rõ", () => {
    for (const error of [new Error("mạng"), new ApiError(503, "TEMPORARILY_UNAVAILABLE")]) {
      expect(moveErrorMessage(error)).toBe("Chưa biết Máy đã được chuyển hay chưa. Bấm Thử lại được: Máy đã ở nhóm đích thì giữ nguyên.");
    }
    expect(moveErrorMessage(new ApiError(404, "NOT_FOUND"))).toBe("Nhóm đích không còn. Hãy chọn nhóm khác.");
    expect(moveErrorMessage(new ApiError(403, "FORBIDDEN"))).toBe("Bạn không có quyền chuyển Máy sang nhóm này.");
    expect(moveErrorMessage(new ApiError(403, "CSRF_INVALID"))).toContain("tải lại trang");
  });
});
