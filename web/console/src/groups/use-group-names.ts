import { useMemo } from "react";
import { groupNames } from "./tree";
import { useGroupTree } from "./use-group-tree";

// useGroupNames trả tên theo ID nhóm, cho những trang mà dữ liệu chỉ có ID. Nhóm đã xoá có đuôi "(đã xoá)". Rỗng khi
// chưa đọc được cây: trang hiện ID, các phần khác vẫn dùng được.
export function useGroupNames(): ReadonlyMap<string, string> {
  const { data } = useGroupTree();
  return useMemo(() => groupNames(data), [data]);
}
