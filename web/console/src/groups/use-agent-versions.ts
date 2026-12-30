import { useQuery } from "@tanstack/react-query";
import { useAuth } from "../auth/auth-provider";
import { agentVersionsSchema } from "./contracts";

// useAgentVersions đọc GET /agent-versions cho trang Nhóm: danh sách phiên bản của ô chọn đích và khoá sau khôi phục. Hai nơi
// dùng chung một bản đọc, nên mở khoá xong thì cả hai cùng đổi.
//
// - enabled: sai thì không tự đọc, chỉ dùng bản nơi khác đã đọc.
export function useAgentVersions(enabled: boolean) {
  const { request } = useAuth();
  return useQuery({
    queryKey: ["agent-versions"],
    enabled,
    queryFn: async ({ signal }) => agentVersionsSchema.parse(await request<unknown>("/agent-versions", { signal })),
  });
}
