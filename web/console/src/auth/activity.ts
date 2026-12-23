import { useRef } from "react";
import { useAuth } from "./auth-provider";

// Báo cho server rằng người dùng đang thao tác, để phiên không hết hạn giữa lúc làm việc (06.23 mục
// 2.3). Mọi tuyến GET đều thụ động, nên trang tự làm mới phải dùng hook này cho thao tác thật và không
// bao giờ gọi từ hẹn giờ hay lúc tải dữ liệu.
export function useSessionActivity() {
  const { request } = useAuth();
  const activity = useRef({ lastAttempt: -Infinity, pending: null as Promise<void> | null });

  // Gửi một lượt và trả promise của nó. Gộp gõ và bấm liên tiếp bằng mốc trong tab, không hẹn gửi POST
  // sau khi người dùng đã rời; force bỏ qua mốc đó. Trả undefined khi không cần gửi.
  function recordActivity(force = false) {
    if (activity.current.pending) return activity.current.pending;
    const now = performance.now();
    if (!force && now - activity.current.lastAttempt < 1_000) return;
    activity.current.lastAttempt = now;
    activity.current.pending = request<void>("/auth/session/activity", { method: "POST" })
      .finally(() => { activity.current.pending = null; });
    return activity.current.pending;
  }

  // Chỉ chuyển tương tác do trình duyệt phát thành tín hiệu hoạt động cho server. Lỗi bị bỏ qua: phiên
  // hết hạn thì lượt đọc kế tiếp sẽ báo.
  function signalActivity(event: { isTrusted: boolean }) {
    if (event.isTrusted) void recordActivity()?.catch(() => {});
  }

  return { recordActivity, signalActivity };
}
