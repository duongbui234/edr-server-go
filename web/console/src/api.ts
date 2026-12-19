import { z } from "zod";

const errorSchema = z.object({
  code: z.string(),
  request_id: z.string().optional(),
  fields: z.record(z.string(), z.string()).optional(),
});

export class ApiError extends Error {
  constructor(
    public readonly status: number,
    public readonly code: string,
    public readonly fields: Readonly<Record<string, string>> = {},
    public readonly requestId?: string,
  ) {
    super(code);
    this.name = "ApiError";
  }
}

export type ApiOptions = {
  method?: "GET" | "POST" | "PUT" | "PATCH" | "DELETE";
  body?: unknown;
  signal?: AbortSignal;
};

export type ApiRequest = <T>(path: `/${string}`, options?: ApiOptions) => Promise<T>;

// Gọi API cùng origin. AuthProvider truyền token của phiên hiện tại cho các thao tác ghi.
export async function apiRequest<T>(
  path: `/${string}`,
  { method = "GET", body, signal }: ApiOptions = {},
  csrfToken?: string,
): Promise<T> {
  const headers = new Headers({ Accept: "application/json" });
  if (body !== undefined) headers.set("Content-Type", "application/json");
  if (method !== "GET" && csrfToken) headers.set("X-CSRF-Token", csrfToken);

  const response = await fetch(`/api/v1${path}`, {
    method,
    headers,
    credentials: "same-origin",
    cache: "no-store",
    redirect: "error",
    signal,
    body: body === undefined ? undefined : JSON.stringify(body),
  });

  if (!response.ok) {
    const problem = errorSchema.safeParse(await response.json().catch(() => undefined));
    if (problem.success) {
      const { code, fields, request_id } = problem.data;
      throw new ApiError(response.status, code, fields, request_id);
    }
    throw new ApiError(response.status, "UNEXPECTED_RESPONSE");
  }

  if (response.status === 204) return undefined as T;
  return response.json();
}

// Chuyển lỗi hợp đồng sang lời nhắn dùng chung mà không hiển thị dữ liệu thô từ máy chủ.
export function apiErrorMessage(error: unknown): string {
  if (!(error instanceof ApiError) || error.status >= 500) {
    return "Chưa thể kết nối với EDR Server. Vui lòng thử lại.";
  }
  if (error.status === 401) return "Phiên đã hết hạn. Vui lòng đăng nhập lại.";
  if (error.status === 403) {
    if (error.code === "CSRF_INVALID") return "Không thể xác minh yêu cầu. Hãy tải lại trang rồi thử lại.";
    if (error.code === "PASSWORD_CHANGE_REQUIRED") return "Bạn cần đổi mật khẩu để tiếp tục.";
    return "Bạn không có quyền thực hiện thao tác này.";
  }
  return "Không thể hoàn thành yêu cầu. Vui lòng thử lại.";
}
