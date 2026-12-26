import { z } from "zod";

export const connectionLabels = {
  awaiting_first_session: "Chờ phiên đầu tiên",
  online: "Online",
  offline: "Offline",
} as const;

export const lifecycleLabels = {
  active: "Đang hoạt động",
  lost: "Mất liên lạc lâu",
  replaced: "Đã thay thế",
  unenrolled: "Đã huỷ đăng ký",
  uninstalled: "Đã gỡ",
} as const;

export const identityLabels = {
  verified: "Đã xác minh định danh Máy",
  legacy_missing_guid: "Thiếu thông tin định danh Máy",
  legacy_duplicate_guid: "Cần xác minh định danh Máy",
} as const;

export const uninstallSecretLabels = {
  unsupported: "Chưa hỗ trợ mã gỡ",
  pending_confirmation: "Chờ xác nhận lưu",
  stored: "Đã xác nhận lưu",
  needs_attention: "Cần xử lý",
} as const;

// Hợp đồng đọc của 06.11 mục 4. Kết nối và vòng đời do Agent Management tính.
const time = z.iso.datetime({ offset: true });
const identity = z.enum(["verified", "legacy_missing_guid", "legacy_duplicate_guid"]);
const connection = z.enum(["awaiting_first_session", "online", "offline"]);
const lifecycle = z.enum(["active", "lost", "replaced", "unenrolled", "uninstalled"]);
// Khoảng thiếu công khai của 06.11. Chuỗi thập phân giữ chính xác số bản ghi int64.
const receiveGap = z.object({
  kind: z.literal([1, 2, 3]), // ReceiveGapKind của 06.1; nhãn ở receiveGapLabels.
  stream: z.literal([1, 2, 3, 4, 5]), // Stream của 06.1: luồng bị mất.
  recorded_at: time, // Lúc Agent Management ghi khoảng.
  // Lý do Agent khai báo (GapReason của 06.1), chỉ có ở kind 1; 1 là hàng đợi đầy.
  agent_reason: z.number().int().nullable(),
  // Số bản ghi mất đã biết, dạng chuỗi thập phân; null khi chưa biết (kind 2).
  record_count: z.string().regex(/^[1-9][0-9]*$/).nullable(),
});
// Phản hồi tuyến last-ingest (06.23 mục 3): giờ ghi kho gần nhất của một bản
// cài; null khi kho chưa có dòng nào còn hạn của bản cài đó.
export const lastIngestSchema = z.object({ last_ingest_at: time.nullable() });
const certificate = z.object({
  serial_hex: z.string(),
  not_before: time,
  not_after: time,
  revoked_at: time.nullable(),
});
const machineSchema = z.object({
  machine_id: z.uuid(),
  identity_status: identity,
  hostname: z.string(),
  group_id: z.uuid(),
  agent_id: z.uuid(),
  agent_version: z.string(),
  connection,
  lifecycle,
  last_seen_at: time.nullable(),
});

export const machineListSchema = z.object({
  items: z.array(machineSchema),
  next_cursor: z.string().min(1).nullable(),
  groups: z.array(z.object({ group_id: z.uuid(), name: z.string(), created_at: time })),
});

// Khi Máy chỉ còn lịch sử, các trường của Agent hiện hành có thể là null.
export const machineDetailSchema = machineSchema.extend({
  agent_id: machineSchema.shape.agent_id.nullable(),
  connection: connection.nullable(),
  lifecycle: lifecycle.nullable(),
  os_version: z.string(),
  // IP mà Gateway thấy ở đường nối gần nhất của bản cài hiện hành; null khi chưa biết.
  connection_ip: z.string().nullable(),
  session_opened_at: time.nullable(),
  certificate: certificate.nullable(),
  uninstall_secret_status: z.enum(["unsupported", "pending_confirmation", "stored", "needs_attention"]).nullable(),
  supports_scan: z.boolean(), // Agent hiện hành khai nhận lệnh quét ở phiên gần nhất; không xét chứng chỉ.
  // Lần quét gần nhất của Agent hiện hành; null khi chưa có báo cáo nào.
  last_scan: z.object({
    finished_at: time,
    num_files: z.number().int().nonnegative(),
    num_detections: z.number().int().nonnegative(),
    source: z.enum(["unknown", "command", "schedule"]), // Agent bản cũ không báo nguồn nên là unknown.
    command_id: z.uuid().nullable(),
  }).nullable(),
  installations: z.array(z.object({
    agent_id: z.uuid(),
    install_id: z.uuid(),
    group_id: z.uuid(),
    enrolled_at: time,
    agent_version: z.string(),
    lifecycle,
    replaced_by: z.uuid().nullable(),
    certificate: certificate.nullable(),
    last_seen_at: time.nullable().default(null),
    last_event_received_at: time.nullable().default(null),
    receive_gaps: z.array(receiveGap).default([]),
  })),
});

export type Machine = z.infer<typeof machineSchema>;
export type MachineDetail = z.infer<typeof machineDetailSchema>;
// Một bản cài trong lịch sử của Máy, kèm mốc nhận và các khoảng mất của nó.
export type MachineInstallation = MachineDetail["installations"][number];

const dateFormat = new Intl.DateTimeFormat("vi-VN", { dateStyle: "short", timeStyle: "medium" });

// Hiển thị giờ API theo múi giờ trình duyệt và giữ nhãn riêng cho mốc chưa có.
export function machineTime(value: string | null): string {
  return value ? dateFormat.format(new Date(value)) : "Chưa có";
}

// Tên Máy để hiển thị. hostname là tên Agent gửi trong Status (06.1 khối StatusV1); Agent Management
// lưu tên trống hoặc toàn khoảng trắng thành chuỗi rỗng. Trả "Chưa biết" cho trường hợp đó, để danh
// sách và tiêu đề ngăn chi tiết không hiện một dòng trống; còn lại trả nguyên tên.
export function machineHostname(hostname: string): string {
  return hostname.trim() || "Chưa biết";
}

// Nhãn ba loại khoảng thiếu (trường kind của receive_gaps), theo đúng cụm từ của spec câu chuyện 18.
// Trang Máy và trang Tình trạng thu thập dùng chung để cùng một loại không mang hai tên.
// 1: Agent khai báo đã bỏ bản ghi. 2: Agent tạo lại hàng đợi, không biết mất bao nhiêu.
// 3: mốc nhận phía server lùi, dữ liệu có thể vẫn còn trong kho nên cần đối soát.
export const receiveGapLabels: Readonly<Record<1 | 2 | 3, string>> = {
  1: "Dữ liệu đã bị bỏ",
  2: "Tạo lại hàng đợi, số mất chưa biết",
  3: "Cần đối soát vì dữ liệu có thể còn trong kho",
};

// Nguồn của lần quét gần nhất (LLD 9.3 mục 9).
export const scanSourceLabels = {
  unknown: "Agent không báo nguồn",
  command: "Lệnh từ Console",
  schedule: "Theo lịch",
} as const;
