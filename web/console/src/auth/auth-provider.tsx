import { createContext, useCallback, useContext, useEffect, useMemo, useState } from "react";
import type { ReactNode } from "react";
import { ApiError, apiDownload, apiRequest } from "../api";
import type { ApiDownload, ApiOptions, ApiRequest } from "../api";
import { sessionSchema } from "./contracts";
import type { ChangePasswordInput, LoginInput, Session } from "./contracts";
import { forgetReturnPath, saveReturnPath, tabStorage, takeReturnPath } from "./return-path";

type SessionResponse = ReturnType<typeof sessionSchema.parse>;

type AuthState =
  | { status: "loading" }
  | { status: "error"; error: unknown }
  | { status: "anonymous"; notice?: string }
  // returnTo: trang phải mở ngay sau lần đăng nhập này, chỉ có khi Console được mở từ ngoài lúc chưa có phiên.
  | { status: "authenticated"; session: SessionResponse; returnTo?: string };

type AuthContextValue = {
  status: AuthState["status"];
  session: Session | null;
  notice?: string;
  returnTo?: string; // Trang phải mở thay cho trang Cảnh báo ngay sau khi đăng nhập.
  error?: unknown;
  retryBootstrap: () => void;
  request: ApiRequest;
  download: ApiDownload;
  login: (input: LoginInput) => Promise<void>;
  logout: () => Promise<void>;
  changePassword: (input: ChangePasswordInput) => Promise<void>;
};

const AuthContext = createContext<AuthContextValue | null>(null);

export function AuthProvider({ children }: { children: ReactNode }) {
  const [state, setState] = useState<AuthState>({ status: "loading" });
  const [bootstrapAttempt, setBootstrapAttempt] = useState(0);

  // Khôi phục phiên đầy đủ từ cookie HttpOnly qua API. Phiên đổi mật khẩu chỉ tồn tại từ lần Login.
  useEffect(() => {
    const controller = new AbortController();
    // Chỉ ở lượt hỏi phiên của lần tải trang mới lưu đường đang xin: hết phiên giữa chừng và đăng xuất không lưu.
    const remember = () => saveReturnPath(tabStorage(), window.location, Date.now());
    void apiRequest<unknown>("/auth/session", { signal: controller.signal })
      .then((response) => {
        if (controller.signal.aborted) return;
        const session = sessionSchema.parse(response);
        if (session.password_change_required) remember();
        setState(session.password_change_required
          ? { status: "anonymous", notice: "Đăng nhập lại để đổi mật khẩu." }
          : { status: "authenticated", session });
      })
      .catch((error: unknown) => {
        if (controller.signal.aborted) return;
        if (error instanceof ApiError && error.status === 401) {
          remember();
          setState({ status: "anonymous" });
        } else if (error instanceof ApiError && error.code === "PASSWORD_CHANGE_REQUIRED") {
          remember();
          setState({ status: "anonymous", notice: "Đăng nhập lại để đổi mật khẩu." });
        } else {
          setState({ status: "error", error });
        }
      });
    return () => controller.abort();
  }, [bootstrapAttempt]);

  const session = state.status === "authenticated" ? state.session : null;
  const csrfToken = session?.csrf_token;

  // So token để phản hồi muộn của phiên cũ không làm mất phiên người dùng vừa đăng nhập.
  const endSession = useCallback((notice?: string) => {
    setState((current) => current.status === "authenticated" && current.session.csrf_token === csrfToken
      ? { status: "anonymous", notice }
      : current);
  }, [csrfToken]);

  // Phản ứng chung với lỗi phiên của mọi lượt gọi, kể cả lượt tải tệp.
  const sessionAware = useCallback(async <T,>(call: () => Promise<T>): Promise<T> => {
    try {
      return await call();
    } catch (error) {
      if (error instanceof ApiError && error.status === 401) {
        endSession("Phiên đã hết hạn. Vui lòng đăng nhập lại.");
      }
      if (error instanceof ApiError && error.status === 403 && error.code === "PASSWORD_CHANGE_REQUIRED") {
        setState((current) => current.status === "authenticated"
          && current.session.csrf_token === csrfToken
          && !current.session.password_change_required
          ? { status: "authenticated", session: { ...current.session, password_change_required: true } }
          : current);
      }
      throw error;
    }
  }, [csrfToken, endSession]);

  const request = useCallback(<T,>(path: `/${string}`, options?: ApiOptions): Promise<T> =>
    sessionAware(() => apiRequest<T>(path, options, csrfToken)), [csrfToken, sessionAware]);

  const download = useCallback((path: `/${string}`, options?: ApiOptions) =>
    sessionAware(() => apiDownload(path, options, csrfToken)), [csrfToken, sessionAware]);

  const value = useMemo<AuthContextValue>(() => ({
    status: state.status,
    session: session && {
      user_id: session.user_id,
      username: session.username,
      role: session.role,
      password_change_required: session.password_change_required,
      idle_expires_at: session.idle_expires_at,
      absolute_expires_at: session.absolute_expires_at,
    },
    notice: state.status === "anonymous" ? state.notice : undefined,
    returnTo: state.status === "authenticated" ? state.returnTo : undefined,
    error: state.status === "error" ? state.error : undefined,
    retryBootstrap() {
      setState({ status: "loading" });
      setBootstrapAttempt((attempt) => attempt + 1);
    },
    request,
    download,
    async login(input) {
      const response = await apiRequest<unknown>("/auth/login", { method: "POST", body: input });
      const next = sessionSchema.parse(response);
      // Phải đổi mật khẩu thì giữ đường lại cho lần đăng nhập sau đó.
      const returnTo = next.password_change_required
        ? undefined
        : takeReturnPath(tabStorage(), window.location.origin, Date.now()) ?? undefined;
      setState({ status: "authenticated", session: next, returnTo });
    },
    async logout() {
      await request<void>("/auth/logout", { method: "POST" });
      forgetReturnPath(tabStorage());
      endSession();
    },
    async changePassword(input) {
      await request<void>("/auth/password/change", { method: "POST", body: input });
      endSession("Đã đổi mật khẩu. Vui lòng đăng nhập lại.");
    },
  }), [state, session, request, download, endSession]);

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

// Các trang có phiên lấy vai trò và dùng request để tự động gửi CSRF và xử lý 401.
export function useAuth(): AuthContextValue {
  const auth = useContext(AuthContext);
  if (!auth) throw new Error("useAuth cần được gọi trong AuthProvider.");
  return auth;
}
