import { z } from "zod";

// Một chỗ sai của truy vấn luật (06.16 mục 10). offset và length tính bằng byte UTF-8 của chuỗi đã gửi.
export const queryProblemSchema = z.object({
  reason: z.string(), // Mã ổn định, ví dụ FIELD_UNKNOWN.
  offset: z.number().int().nonnegative(), // Byte đầu của đoạn sai.
  length: z.number().int().nonnegative(), // 0: thiếu thứ gì đó tại offset.
  message: z.string(), // Câu giải thích tiếng Việt do server viết.
});
export type QueryProblem = z.infer<typeof queryProblemSchema>;

// Một chỗ sai của tệp gửi lên (06.17 mục 3.2). line 0 là lỗi của cả tệp, column rỗng là lỗi của cả dòng.
export const fileProblemSchema = z.object({
  line: z.number().int().nonnegative(), // Số dòng trong tệp, từ 1.
  column: z.string(), // Tên cột sai.
  code: z.string(), // Mã ổn định; console đổi thành câu.
  value: z.string(), // Nội dung ô sai, server cắt ở 64 ký tự.
});
export type FileProblem = z.infer<typeof fileProblemSchema>;

// Những gì còn trong một nhóm không xoá được (LLD 9.3 mục 22.3). Server bỏ con số mà nó không biết.
const groupCountsSchema = z.object({
  machines: z.number().int().nonnegative().optional(), // Máy có Agent hiện hành.
  children: z.number().int().nonnegative().optional(), // Nhóm con.
  tokens: z.number().int().nonnegative().optional(), // Token đăng ký còn hiệu lực.
});
export type GroupCounts = z.infer<typeof groupCountsSchema>;

// Một mục sai của loại trừ quét hoặc chặn ứng dụng (LLD 9.4 mục 8.4). Console đổi reason thành câu nói cách sửa.
export const policyEntryProblemSchema = z.object({
  section: z.string(), // scan_exclusions hoặc app_blocks.
  index: z.number().int().nonnegative(), // Vị trí trong mảng entries đã gửi, từ 0.
  reason: z.string(), // Mã ở LLD 9.4 mục 3.1, ví dụ not_absolute.
});
export type PolicyEntryProblem = z.infer<typeof policyEntryProblemSchema>;

// Một nhóm sẽ có quá nhiều mục sau khi cộng dồn (LLD 9.4 mục 4.2).
export const overLimitGroupSchema = z.object({
  group_id: z.string(),
  name: z.string(),
  entries: z.number().int().nonnegative(), // Tính chung hai danh sách.
});
export type OverLimitGroup = z.infer<typeof overLimitGroupSchema>;

const errorSchema = z.object({
  code: z.string(),
  request_id: z.string().optional(),
  fields: z.record(z.string(), z.string()).optional(),
  problems: z.array(queryProblemSchema).optional(), // Chỉ lỗi lưu luật có truy vấn sai.
  errors: z.array(fileProblemSchema).optional(), // Chỉ lỗi của tệp gửi lên: vài lỗi đầu.
  error_count: z.number().int().nonnegative().optional(), // Tổng số lỗi của tệp.
  ...groupCountsSchema.shape, // Chỉ lỗi GROUP_NOT_EMPTY.
  entries: z.array(policyEntryProblemSchema).optional(), // Chỉ lỗi POLICY_ENTRY_INVALID, tối đa 50 mục.
  groups: z.array(overLimitGroupSchema).optional(), // Chỉ lỗi POLICY_TOO_MANY_ENTRIES, tối đa 20 nhóm.
  ended_reason: z.string().nullish(), // Chỉ lỗi AGENT_ENDED của huỷ đăng ký và cấp lại bí mật (LLD 9.7 mục 8.4).
  received_bytes: z.number().int().nonnegative().optional(), // Chỉ lỗi PACKAGE_UPLOAD_OFFSET: gửi tiếp gói từ đây (LLD 06.20 mục 9.5).
});

export class ApiError extends Error {
  constructor(
    public readonly status: number,
    public readonly code: string,
    public readonly fields: Readonly<Record<string, string>> = {},
    public readonly requestId?: string,
    public readonly problems: readonly QueryProblem[] = [],
    public readonly fileProblems: readonly FileProblem[] = [],
    public readonly fileProblemCount: number = 0,
    public readonly groupCounts: GroupCounts = {},
    public readonly policyEntries: readonly PolicyEntryProblem[] = [],
    public readonly overLimitGroups: readonly OverLimitGroup[] = [],
    public readonly endedReason?: string,
    public readonly receivedBytes?: number,
  ) {
    super(code);
    this.name = "ApiError";
  }
}

export type ApiOptions = {
  method?: "GET" | "POST" | "PUT" | "PATCH" | "DELETE";
  body?: unknown; // Gửi dạng JSON.
  file?: { content: Blob; type: "text/csv" | "application/json" | "application/octet-stream" }; // Gửi nguyên byte đúng kiểu nội dung; không dùng cùng body.
  signal?: AbortSignal;
};

export type ApiRequest = <T>(path: `/${string}`, options?: ApiOptions) => Promise<T>;

export type ApiDownload = (path: `/${string}`, options?: ApiOptions) => Promise<void>;

// Gửi một yêu cầu tới API cùng origin. Trả phản hồi thành công; phản hồi lỗi thành ApiError theo hợp đồng.
async function send(
  path: `/${string}`,
  { method = "GET", body, file, signal }: ApiOptions,
  accept: string,
  csrfToken?: string,
): Promise<Response> {
  const headers = new Headers({ Accept: accept });
  if (body !== undefined) headers.set("Content-Type", "application/json");
  if (file !== undefined) headers.set("Content-Type", file.type);
  if (method !== "GET" && csrfToken) headers.set("X-CSRF-Token", csrfToken);

  const response = await fetch(`/api/v1${path}`, {
    method,
    headers,
    credentials: "same-origin",
    cache: "no-store",
    redirect: "error",
    signal,
    body: file?.content ?? (body === undefined ? undefined : JSON.stringify(body)),
  });

  if (!response.ok) {
    const problem = errorSchema.safeParse(await response.json().catch(() => undefined));
    if (problem.success) {
      const { code, fields, request_id, problems, errors, error_count, machines, children, tokens, entries, groups, ended_reason, received_bytes } = problem.data;
      throw new ApiError(response.status, code, fields, request_id, problems, errors, error_count, { machines, children, tokens }, entries, groups,
        ended_reason ?? undefined, received_bytes);
    }
    throw new ApiError(response.status, "UNEXPECTED_RESPONSE");
  }
  return response;
}

// Gọi API cùng origin. AuthProvider truyền token của phiên hiện tại cho các thao tác ghi.
export async function apiRequest<T>(path: `/${string}`, options: ApiOptions = {}, csrfToken?: string): Promise<T> {
  const response = await send(path, options, "application/json", csrfToken);
  if (response.status === 204) return undefined as T;
  return response.json();
}

// Tải một tệp do server dựng rồi đưa cho trình duyệt lưu, với tên server đặt ở Content-Disposition.
export async function apiDownload(path: `/${string}`, options: ApiOptions = {}, csrfToken?: string): Promise<void> {
  const response = await send(path, options, "*/*", csrfToken);
  const name = /filename="([^"]+)"/.exec(response.headers.get("Content-Disposition") ?? "")?.[1] ?? "tep-xuat";
  const url = URL.createObjectURL(await response.blob());
  const link = document.createElement("a");
  link.href = url;
  link.download = name;
  document.body.append(link);
  link.click();
  link.remove();
  // Trình duyệt đọc URL sau khi click trả về, nên thu hồi muộn một chút.
  setTimeout(() => URL.revokeObjectURL(url), 10_000);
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
