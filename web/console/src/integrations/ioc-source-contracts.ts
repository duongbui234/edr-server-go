import { z } from "zod";
import { skipSentences } from "../ioc/contracts";
import { certificateSchema, connectionErrorMessages, iocSkippedSchema, type IocSourceStatus } from "./contracts";

// Mục "Nguồn IoC" của trang Tích hợp (06.22 mục 41.3 và 42). API Gateway dựng thân ở
// internal/apigateway/integrations_ioc.go; đổi bên nào phải đổi bên kia.

// Trạng thái của một nguồn (06.22 mục 38.1). Kiểu Record buộc thêm câu khi thêm trạng thái.
export const iocStateLabels: Record<IocSourceStatus["state"], string> = {
  declared: "Chưa kéo thử",
  tested: "Đã kéo thử, chưa bật",
  enabled: "Đang bật",
  disabled: "Đang tắt",
};

// Câu cho mã lỗi riêng của nguồn (06.22 mục 37.5), cả lúc đọc nguồn lẫn lúc giao cho Detection engine; mã kết
// nối dùng chung với SIEM.
const sourceErrorMessages: Readonly<Record<string, string>> = {
  TAXII_AUTH_FAILED: "Sai tài khoản hoặc token",
  TAXII_FORBIDDEN: "Tài khoản không được đọc collection này",
  TAXII_COLLECTION_NOT_FOUND: "Không có collection ở URL này",
  TAXII_NOT_SUPPORTED: "Máy chủ không nói TAXII 2.1",
  TAXII_REDIRECT: "Máy chủ chuyển hướng; hãy khai đúng URL cuối",
  TAXII_RATE_LIMITED: "Máy chủ yêu cầu giãn; hãy thử lại sau",
  TAXII_SERVER_ERROR: "Máy chủ báo lỗi",
  TAXII_TOO_LARGE: "Nguồn trả quá nhiều dữ liệu; giảm số ngày hiệu lực hoặc khai collection hẹp hơn",
  TAXII_PAGINATION: "Máy chủ phân trang lỗi",
  TAXII_TIMEOUT: "Máy chủ trả lời quá chậm",
  SECRET_REQUIRED: "Không mở được mật khẩu hoặc token đã lưu, hãy nhập lại",
  // Đọc được nguồn nhưng chưa vào được danh sách của Detection engine: danh sách cũ vẫn đang dùng.
  DETECTION_UNAVAILABLE: "Không nạp được vào bộ phát hiện; sẽ giao lại",
  DETECTION_REJECTED: "Bộ phát hiện từ chối bản giao; xem log",
  IOC_LIST_NAME_TAKEN: "Tên nguồn trùng một danh sách nhập từ tệp; hãy đổi tên nguồn hoặc xoá danh sách đó",
  IOC_SOURCE_DELETED: "Nguồn này đã bị xoá ở bộ phát hiện; hãy khai lại thành nguồn mới",
  STORE_REJECTED: "Không ghi được kết quả kéo vào kho dữ liệu; xem log",
};

// Câu cho một mã lỗi: mã riêng của nguồn trước, rồi mã kết nối.
export function iocSourceErrorText(code: string): string {
  return sourceErrorMessages[code] ?? connectionErrorMessages[code] ?? `Lỗi đọc nguồn (mã ${code})`;
}

export const iocAuthKinds = ["none", "basic", "bearer"] as const;
export type IocAuthKind = (typeof iocAuthKinds)[number];

const count = z.number().int().nonnegative();
const version = z.number().int().positive(); // Bản của cấu hình, gửi lại khi sửa, bật, tắt.
const severity = z.number().int().min(2).max(5);

// Cấu hình một nguồn trong GET /api/v1/integrations/ioc-sources. Không trường nào mang mật khẩu hay token.
export const iocSourceSchema = z.object({
  source_id: z.uuid(),
  version,
  name: z.string(),
  url: z.string(), // URL collection đã chuẩn hoá.
  auth_kind: z.enum(iocAuthKinds),
  username: z.string(), // Chỉ với basic.
  interval_seconds: z.number().int(),
  validity_days: z.number().int(),
  severity_sha256: severity,
  severity_sha1: severity,
  severity_md5: severity,
  severity_ip: severity,
  max_iocs: z.number().int(),
  ca: z.array(certificateSchema), // CA riêng; [] là dùng CA hệ thống.
  has_secret: z.boolean(),
  secret_readable: z.boolean(), // false: tệp khoá mất hay đổi, phải nhập lại.
});
export type IocSource = z.infer<typeof iocSourceSchema>;
export const iocSourcesSchema = z.object({ sources: z.array(iocSourceSchema) });

// Thân trả về của POST và PUT.
export const iocSavedSchema = z.object({ source_id: z.uuid(), version, disabled_by_change: z.boolean() });

// Thân trả về của …/enable và …/disable.
export const iocToggledSchema = z.object({ version });

// Thân trả về của …/pull: số IoC đã gỡ, 0 khi bỏ bản kéo.
export const iocDecidedSchema = z.object({ removed_values: count });

// Thân trả về của DELETE một nguồn.
export const iocDeletedSchema = z.object({
  removed_values: count, // Số IoC bộ phát hiện vừa gỡ; 0 khi danh sách chưa gỡ được.
  list_removal_pending: z.boolean(), // true: nguồn đã xoá, bộ phát hiện chưa trả lời, server tự gỡ danh sách sau.
});

// Thân trả về của …/test.
export const iocTestSchema = z.object({
  error_code: z.string(), // Rỗng khi kéo thử được.
  indicators: count, // Số chỉ dấu đã đọc.
  accepted: count, // Số giá trị sẽ nhận.
  skipped: z.array(iocSkippedSchema),
  partial: z.boolean(), // Mới đọc phần đầu của nguồn.
  examples: z.array(z.object({ object_id: z.string(), code: z.string() })),
});
export type IocTest = z.infer<typeof iocTestSchema>;

const number = new Intl.NumberFormat("vi-VN");

// Các câu của một lần kéo thử được: số đọc và nhận, số bỏ theo lý do, và cảnh báo khi mới đọc một phần.
export function iocTestSentences(out: IocTest): string[] {
  return [
    `Đọc được ${number.format(out.indicators)} chỉ dấu, sẽ nhận ${number.format(out.accepted)} giá trị.`,
    ...skipSentences(out.skipped),
    ...(out.partial ? ["Mới đọc phần đầu của nguồn."] : []),
  ];
}

// Ô số nguyên trong khoảng; ô để trống (NaN) nhận cùng câu.
function integer(min: number, max: number, message: string) {
  return z.number(message).int(message).min(min, message).max(max, message);
}

// Giá trị của form. secret rỗng nghĩa là giữ bí mật đang lưu; bí mật đã lưu không bao giờ quay về đây.
export const iocFormSchema = z.object({
  name: z.string().trim().min(1, "Nhập tên nguồn."),
  url: z.string().trim().min(1, "Nhập URL collection."),
  auth_kind: z.enum(iocAuthKinds),
  username: z.string(),
  secret: z.string(),
  ca_mode: z.enum(["keep", "system", "custom"]),
  ca_pem: z.string(), // Chỉ dùng khi ca_mode là custom.
  interval_minutes: integer(15, 1440, "Chu kỳ kéo phải từ 15 đến 1440 phút."),
  validity_days: integer(1, 365, "Số ngày hiệu lực phải từ 1 đến 365."),
  severity_sha256: severity, // Chọn từ danh sách nên không có câu lỗi riêng.
  severity_sha1: severity,
  severity_md5: severity,
  severity_ip: severity,
  max_iocs: integer(1, 40000, "Số IoC tối đa phải từ 1 đến 40000."),
}).superRefine((form, context) => {
  const issue = (path: string, message: string) => context.addIssue({ code: "custom", path: [path], message });
  if (form.ca_mode === "custom" && !form.ca_pem.trim()) issue("ca_pem", "Dán hoặc chọn tệp CA.");
  if (form.auth_kind === "basic" && !form.username.trim()) issue("username", "Nhập tên đăng nhập.");
});
export type IocForm = z.infer<typeof iocFormSchema>;

// Giá trị ban đầu của form: từ nguồn đang sửa, hay mặc định của bảng ioc_source khi thêm mới.
export function toIocForm(source?: IocSource): IocForm {
  return {
    name: source?.name ?? "",
    url: source?.url ?? "",
    auth_kind: source?.auth_kind ?? "none",
    username: source?.username ?? "",
    secret: "",
    ca_mode: source && source.ca.length > 0 ? "keep" : "system",
    ca_pem: "",
    interval_minutes: source ? Math.round(source.interval_seconds / 60) : 60,
    validity_days: source?.validity_days ?? 90,
    severity_sha256: source?.severity_sha256 ?? 4,
    severity_sha1: source?.severity_sha1 ?? 4,
    severity_md5: source?.severity_md5 ?? 4,
    severity_ip: source?.severity_ip ?? 3,
    max_iocs: source?.max_iocs ?? 20000,
  };
}

// Thân POST (source vắng) hay PUT. CA và bí mật muốn giữ thì không gửi.
export function toIocSaveBody(source: IocSource | undefined, form: IocForm) {
  const { ca_mode, ca_pem, secret, interval_minutes, username, ...rest } = form;
  return {
    ...(source ? { version: source.version } : {}), // Bản đang sửa; đã cũ thì server trả 409.
    ...rest,
    name: form.name.trim(),
    url: form.url.trim(),
    username: form.auth_kind === "basic" ? username.trim() : "",
    interval_seconds: interval_minutes * 60,
    ...(ca_mode === "keep" ? {} : { ca_pem: ca_mode === "custom" ? ca_pem : "" }),
    ...(secret && form.auth_kind !== "none" ? { secret } : {}), // Nguyên văn: khoảng trắng là một phần bí mật.
  };
}

// Tên trường của server → ô của form.
const fieldNames: Readonly<Record<string, keyof IocForm>> = {
  name: "name", url: "url", auth_kind: "auth_kind", username: "username", secret: "secret", ca_pem: "ca_pem",
  interval_seconds: "interval_minutes", validity_days: "validity_days", severity_sha256: "severity_sha256",
  severity_sha1: "severity_sha1", severity_md5: "severity_md5", severity_ip: "severity_ip", max_iocs: "max_iocs",
};

// Câu cho từng mã lỗi trường (contract.Field… ở server).
const fieldMessages: Readonly<Record<string, string>> = {
  REQUIRED: "Không được để trống.",
  INVALID: "Giá trị không hợp lệ.",
  OUT_OF_RANGE: "Giá trị ngoài miền cho phép.",
  TOO_LARGE: "Giá trị quá dài.",
  NOT_CERTIFICATE: "Chỉ dán khối CERTIFICATE. Không dán khoá riêng hay chữ khác vào ô này.",
  NOT_CA: "Không có chứng chỉ CA nào trong nội dung này.",
  CERTIFICATE_EXPIRED: "Chứng chỉ đã hết hạn hoặc chưa tới hạn dùng.",
  SECRET_REQUIRED: "Nhập mật khẩu hoặc token. Đổi máy chủ, cổng, CA, tài khoản hay cách đăng nhập thì phải nhập lại.",
  ADDRESS_BLOCKED: "Địa chỉ bị chặn: loopback, link-local hoặc trỏ vào EDR Server.",
};

// Câu cụ thể hơn cho một số cặp "trường mã".
const specificMessages: Readonly<Record<string, string>> = {
  "url INVALID": "Nhập URL https của collection, không kèm tài khoản, dấu ? hay #.",
  "ca_pem TOO_LARGE": "Nội dung PEM dài quá 64 KiB.",
};

// Ô của form và câu lỗi cho một cặp (trường, mã) trong phản hồi 422; undefined khi form không có ô đó.
export function iocFieldError(field: string, code: string): { name: keyof IocForm; message: string } | undefined {
  const name = fieldNames[field];
  if (!name) return undefined;
  return { name, message: specificMessages[`${field} ${code}`] ?? fieldMessages[code] ?? fieldMessages.INVALID };
}

// Câu cho lý do server từ chối (HTTP 409); undefined khi không phải một trong các lý do đó.
export function iocRefusal(code: string): string | undefined {
  return ({
    IOC_SOURCE_NAME_TAKEN: "Tên này đã dùng cho một nguồn khác.",
    IOC_SOURCE_LIMIT: "Đã đủ 20 nguồn IoC.",
    IOC_SOURCE_NOT_TESTED: "Nguồn chưa kéo thử được. Hãy kéo thử rồi bật.",
    IOC_SOURCE_BUSY: "Nguồn đang bận. Hãy thử lại sau ít phút.",
    SECRET_REQUIRED: "Phải nhập lại mật khẩu hoặc token của nguồn.",
    INTEGRATION_VERSION_CONFLICT: "Nguồn đã được người khác lưu. Đã tải lại bản mới, hãy làm lại.",
    IOC_PULL_CHANGED: "Bản kéo đang chờ đã đổi. Hãy xem lại tình trạng nguồn trước khi bấm lại.",
  } as Readonly<Record<string, string>>)[code];
}
