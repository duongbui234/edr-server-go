import { useQuery } from "@tanstack/react-query";
import { useAuth } from "../auth/auth-provider";
import { machineListSchema, type Machine } from "./contracts";

// Máy đang dùng bản cài agentID, cho những trang chỉ biết bản cài, như chi tiết cảnh báo: để mở trang Máy, và để biết Máy
// hiện ở nhóm nào. API không có bộ lọc theo bản cài nên tìm theo tên rồi so mã. null khi không thấy: bản cài đã bị thay, Máy
// đổi tên, hoặc hơn 100 Máy có tên gần giống.
export function useMachineOfAgent(agentID: string, hostname: string, enabled = true) {
  const { request } = useAuth();
  const name = hostname.trim();
  return useQuery({
    queryKey: ["machines", "of-agent", agentID, name],
    enabled,
    queryFn: async ({ signal }): Promise<Machine | null> => {
      if (!name) return null;
      const { items } = machineListSchema.parse(await request<unknown>(`/machines?${new URLSearchParams({ q: name, limit: "100" })}`, { signal }));
      return items.find((machine) => machine.agent_id === agentID) ?? null;
    },
  });
}
