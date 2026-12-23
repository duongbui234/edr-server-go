import { useAuth } from "../auth/auth-provider";

// Chỉ Administrator và SOC Analyst viết luật (06.16 mục 10). Trang ẩn nút ghi cho Read-only; nơi chặn
// thật là server.
export function useCanWriteRules(): boolean {
  const { session } = useAuth();
  return session?.role === "administrator" || session?.role === "soc_analyst";
}
