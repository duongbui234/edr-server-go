import { useEffect } from "react";
import { ApiError } from "../api";
import { useGroupTree } from "./use-group-tree";

// Câu báo khi không lọc được vì server không đọc được cây nhóm (LLD 9.3 mục 27.2).
export const treeOutageMessage = "Chưa đọc được cây nhóm nên chưa lọc được theo nhóm. Hãy thử lại, hoặc bỏ lọc theo nhóm để xem tiếp.";

// useTreeOutage cho biết một lượt đọc Cảnh báo hoặc Sự kiện hỏng vì server không bung được cây nhóm. Hợp đồng dùng
// chung mã TEMPORARILY_UNAVAILABLE cho mọi phần phụ thuộc bị dừng, nên Console tự đọc lại cây: cây cũng hỏng thì đúng
// là nó, cây đọc được thì lỗi ở chỗ khác và trang giữ lời báo chung.
//
// - error:   lỗi của lượt đọc gần nhất, null khi không lỗi.
// - groupID: nhóm đang lọc, null hoặc rỗng khi không lọc theo nhóm.
export function useTreeOutage(error: unknown, groupID: string | null): boolean {
  const { refetch, isError } = useGroupTree();
  const suspected = Boolean(groupID) && error instanceof ApiError && error.status === 503 && error.code === "TEMPORARILY_UNAVAILABLE";
  useEffect(() => {
    if (suspected) void refetch();
  }, [error, refetch, suspected]);
  return suspected && isError;
}
