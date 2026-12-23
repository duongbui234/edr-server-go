import { useQuery } from "@tanstack/react-query";
import { useAuth } from "../auth/auth-provider";
import { scanListSchema } from "./contracts";

export type ScanList = ReturnType<typeof scanListSchema.parse>;

// Khoá bộ nhớ đệm của danh sách việc quét của một luật, để chỗ ghi xong đọc lại đúng danh sách.
export const ruleScansKey = (ruleID: string) => ["rule-scans", ruleID];

// Lượt chạy thử và khoảng trống phát hiện của luật ruleID. Mục thử trên dữ liệu cũ và mục khoảng trống cùng
// đọc một danh sách này.
export function useRuleScans(ruleID: string) {
  const { request } = useAuth();
  return useQuery({
    queryKey: ruleScansKey(ruleID),
    queryFn: async ({ signal }) => scanListSchema.parse(await request<unknown>(`/rules/${ruleID}/scans`, { signal })),
    // Lượt thử đang chạy thì hỏi dày để tiến độ nhúc nhích. Đang quét bù thì thưa hơn: nó có thể kéo dài,
    // hoặc chờ luật lỗi được sửa. Không có gì đang chạy thì như các trang khác.
    refetchInterval: (query) => {
      const active = query.state.data?.items.filter((s) => s.state === "active") ?? [];
      return active.some((s) => s.kind === "preview") ? 2_000 : active.length ? 10_000 : 30_000;
    },
    refetchIntervalInBackground: false,
    refetchOnWindowFocus: true,
  });
}
