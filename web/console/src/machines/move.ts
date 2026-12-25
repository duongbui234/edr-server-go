// Hợp đồng và các câu của việc chuyển Máy sang nhóm khác (LLD 9.3 mục 22.4 và 23.3).
import { z } from "zod";
import { ApiError, apiErrorMessage } from "../api";

// Một Máy trong hộp thoại chuyển nhóm. groupID là nhóm người dùng đang thấy: server so với nhóm thật để phát hiện có
// người vừa chuyển.
export type MachineToMove = { agentID: string; hostname: string; groupID: string };

const movedSchema = z.object({
  agent_id: z.uuid(),
  hostname: z.string().nullable(), // null khi ngoài phạm vi.
  result: z.enum(["moved", "unchanged", "conflict", "ended", "out_of_scope"]),
  group_id: z.string().nullable(), // Nhóm của Máy sau thao tác; null khi ngoài phạm vi.
});
export type MovedMachine = z.infer<typeof movedSchema>;
export const moveResponseSchema = z.object({ items: z.array(movedSchema) });

// Trần số Máy một lần chuyển, khớp hằng số của Agent Management (LLD 9.3 mục 28).
export const maxMoves = 100;

// Vì sao chưa gửi được với count Máy đang chọn; null là gửi được.
export function moveProblem(count: number): string | null {
  if (count > maxMoves) return `Mỗi lần chuyển tối đa ${maxMoves} Máy. Hãy bỏ bớt.`;
  return count === 0 ? "Chọn ít nhất một Máy." : null;
}

// Thân của POST /machines/move.
export function moveBody(targetGroupID: string, machines: readonly MachineToMove[]) {
  return { target_group_id: targetGroupID, machines: machines.map(({ agentID, groupID }) => ({ agent_id: agentID, from_group_id: groupID })) };
}

// Kết quả của một Máy bằng lời. groups là tên nhóm theo ID.
export function moveOutcome({ result, group_id }: MovedMachine, groups: ReadonlyMap<string, string>): string {
  switch (result) {
    case "moved": return "Đã chuyển";
    // Gửi lại sau lỗi mạng thì Máy đã chuyển ở lần trước cũng ra kết quả này.
    case "unchanged": return "Đã ở nhóm đích từ trước";
    case "conflict": return `Chưa chuyển, vì người khác vừa chuyển Máy này sang nhóm ${groups.get(group_id ?? "") ?? group_id ?? "khác"}`;
    case "ended": return "Không chuyển được, vì bản cài này đã kết thúc vòng đời";
    // Server cố ý không nói rõ là trường hợp nào.
    case "out_of_scope": return "Không có Máy này, hoặc Máy ngoài phạm vi của bạn";
  }
}

// Các Máy còn được đánh dấu sau khi có kết quả. Máy bị người khác chuyển thì giữ lại kèm nhóm mới, để người dùng xem
// lại rồi chuyển tiếp mà không phải tìm; Máy không gửi trong lần này giữ nguyên; các Máy khác đã xong việc.
export function stillMarked<M extends MachineToMove>(marked: ReadonlyMap<string, M>, items: readonly MovedMachine[]): Map<string, M> {
  const results = new Map(items.map((item) => [item.agent_id, item]));
  return new Map([...marked].flatMap(([id, machine]): [string, M][] => {
    const item = results.get(machine.agentID);
    if (!item) return [[id, machine]];
    return item.result === "conflict" && item.group_id ? [[id, { ...machine, groupID: item.group_id }]] : [];
  }));
}

// Lời nhắn khi gửi không xong. Mất mạng hoặc 5xx thì server có thể đã chuyển; gửi lại là an toàn, và người dùng cần
// biết điều đó để dám bấm Thử lại.
export function moveErrorMessage(error: unknown): string {
  if (!(error instanceof ApiError) || error.status >= 500) {
    return "Chưa biết Máy đã được chuyển hay chưa. Bấm Thử lại được: Máy đã ở nhóm đích thì giữ nguyên.";
  }
  if (error.status === 404) return "Nhóm đích không còn. Hãy chọn nhóm khác.";
  if (error.code === "FORBIDDEN") return "Bạn không có quyền chuyển Máy sang nhóm này.";
  return apiErrorMessage(error);
}
