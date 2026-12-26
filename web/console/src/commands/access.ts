import { useAuth } from "../auth/auth-provider";

// Chỉ Administrator và SOC Analyst ra lệnh (commands.write, LLD 9.3 mục 8). Trang ẩn nút cho Read-only; nơi chặn
// thật là server.
export function useCanSendCommands(): boolean {
  const { session } = useAuth();
  return session?.role === "administrator" || session?.role === "soc_analyst";
}
