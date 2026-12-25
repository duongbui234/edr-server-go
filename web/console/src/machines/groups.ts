import { useQuery } from "@tanstack/react-query";
import { useMemo } from "react";
import { groupNamesSchema, type GroupNames } from "../alerts/contracts";
import { useAuth } from "../auth/auth-provider";

// Tên các nhóm người xem được thấy, cho những trang mà dữ liệu chỉ có ID nhóm. Rỗng khi chưa đọc được: trang hiện ID,
// các phần khác vẫn dùng được.
export function useGroupNames(): GroupNames {
  const { request } = useAuth();
  const names = useQuery({
    queryKey: ["group-names"],
    staleTime: Infinity, // Tên nhóm hiếm khi đổi; đọc một lần mỗi khi vào trang.
    queryFn: async ({ signal }) => groupNamesSchema.parse(await request<unknown>("/machines?limit=1", { signal })),
  });
  return useMemo(() => new Map(names.data?.groups.map((group) => [group.group_id, group.name])), [names.data]);
}
