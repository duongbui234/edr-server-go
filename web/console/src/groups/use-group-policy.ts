import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useCallback } from "react";
import { showsOldData } from "../alerts/contracts";
import { useAuth } from "../auth/auth-provider";
import { groupPolicySchema, type GroupTree } from "./contracts";
import { groupTreeKey } from "./use-group-tree";

const groupPolicyKey = (groupID: string) => ["group-policy", groupID] as const;

// Khoá cache của lịch sử policy. Kèm phiên bản hiện hành: có bản mới là đọc lại từ trang đầu.
export const policyVersionsKey = (groupID: string, version: number) => [...groupPolicyKey(groupID), "versions", version] as const;

// Policy của nhóm groupID: phần riêng, phần đang có hiệu lực, phiên bản. Hỏi lại mỗi 30 giây khi tab đang hiện, để thấy
// thay đổi của người khác. Bị từ chối (4xx) thì ngừng: mỗi lần hỏi một nhóm không thấy được, server ghi một dòng kiểm toán.
export function useGroupPolicy(groupID: string) {
  const { request } = useAuth();
  return useQuery({
    queryKey: groupPolicyKey(groupID),
    queryFn: async ({ signal }) => groupPolicySchema.parse(await request<unknown>(`/agent-groups/${groupID}/policy`, { signal })),
    refetchInterval: ({ state: { error } }) => showsOldData(error) ? 30_000 : false,
    refetchOnWindowFocus: ({ state: { error } }) => showsOldData(error), // Tab ẩn thì ngừng hỏi, nên hiện lại là đọc ngay.
  });
}

// Trả hàm đọc lại cây và policy đang xem. Promise xong khi đã có kết quả, kể cả khi đọc lỗi: lỗi hiện ở nơi vẽ. Kết quả
// là cây vừa đọc, hoặc undefined khi đọc cây lỗi: cache lúc đó còn cây cũ, nơi gọi không được coi là mới.
export function useRefreshGroups() {
  const client = useQueryClient();
  return useCallback(async (): Promise<GroupTree | undefined> => {
    await Promise.all([
      client.invalidateQueries({ queryKey: groupTreeKey }),
      // Chỉ policy. Lịch sử tự đọc lại khi phiên bản đổi.
      client.invalidateQueries({ predicate: ({ queryKey }) => queryKey[0] === "group-policy" && queryKey.length === 2 }),
    ]);
    const tree = client.getQueryState<GroupTree>(groupTreeKey);
    return tree?.status === "success" ? tree.data : undefined;
  }, [client]);
}
