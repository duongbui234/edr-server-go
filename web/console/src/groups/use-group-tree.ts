import { useQuery } from "@tanstack/react-query";
import { useAuth } from "../auth/auth-provider";
import { groupTreeSchema, type GroupTree } from "./contracts";

// Khoá cache của cây nhóm. Thao tác nào đổi cây, policy hay nhóm của Máy thì làm mới khoá này.
export const groupTreeKey = ["group-tree"] as const;

// useGroupTree đọc cả cây nhóm trong phạm vi người xem, dùng chung một bản cho mọi trang.
//
// - refetchInterval: nhịp hỏi lại (ms) khi trang cần theo dõi việc áp policy; bỏ trống thì đọc một lần rồi dùng
//   lại trong 5 phút. Đưa một hàm khi nhịp phụ thuộc kết quả vừa đọc.
export function useGroupTree(refetchInterval?: number | ((state: { data?: GroupTree; error: unknown }) => number | false)) {
  const { request } = useAuth();
  return useQuery({
    queryKey: groupTreeKey,
    staleTime: 5 * 60_000,
    queryFn: async ({ signal }) => groupTreeSchema.parse(await request<unknown>("/agent-groups/tree", { signal })),
    refetchInterval: typeof refetchInterval === "function" ? ({ state }) => refetchInterval(state) : refetchInterval,
  });
}
