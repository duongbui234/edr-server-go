import { useAuth } from "../auth/auth-provider";
import { rootGroupID, type GroupTree } from "./contracts";

// Người xem có sửa được cây nhóm và policy không (groups.write, policies.write, LLD 9.3 mục 25). Trang ẩn nút cho người
// không sửa được; nơi chặn thật là server.
//
// Sửa cần Administrator có phạm vi mọi nhóm (Đ13). Phiên đăng nhập không cho biết phạm vi, nhưng người bị giới hạn nhóm
// thường không thấy nhóm gốc trong cây; được cấp riêng nhóm gốc thì vẫn thấy nút, và server trả FORBIDDEN.
export function useCanEditGroups(tree: GroupTree | undefined): boolean {
  const { session } = useAuth();
  return session?.role === "administrator" && Boolean(tree?.groups.some((group) => group.group_id === rootGroupID));
}
