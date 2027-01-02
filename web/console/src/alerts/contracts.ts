import { z } from "zod";
import { ApiError, apiErrorMessage } from "../api";
import { eventIDSchema, eventItemSchema } from "../events/contracts";
import { machineTime } from "../machines/contracts";

const utc = z.iso.datetime();
const count = z.number().int().nonnegative();
// ID cảnh báo (06.19 mục 3.1): 64 ký tự hex thường. Kiểm cả ID lấy từ URL trước khi gọi tuyến chi tiết.
export const alertIDSchema = z.string().regex(/^[0-9a-f]{64}$/);

const statusSchema = z.enum(["new", "in_progress", "resolved", "false_positive"]);

// Một dòng của danh sách, cũng là phần đầu của chi tiết (06.19 mục 9.2). Chỉ khai báo trường mà trang
// đang dùng; zod bỏ qua phần còn lại của phản hồi.
const alertSchema = z.object({
  alert_id: alertIDSchema, // Khoá của tuyến chi tiết.
  source: z.enum(["rule", "ioc", "endpoint", "system"]), // Nơi phát hiện, nhãn ở sourceLabels.
  rule_id: z.uuid(), // Luật đã tạo cảnh báo.
  rule_version: z.number().int().positive(), // Phiên bản luật cao nhất đã góp vào.
  title: z.string(), // Tên luật.
  attack: z.array(z.string()), // Mã MITRE ATT&CK, có thể rỗng.
  severity_id: z.number().int(), // Mức độ theo OCSF, nhãn ở severityLabels.
  risk_score: count, // Điểm rủi ro 0 tới 100.
  entity_fields: z.array(z.string()), // Trường dùng để gộp, nhãn ở entityLabels.
  entity_value: z.string(), // Giá trị của các trường đó.
  event_count: count, // Số lần xuất hiện của cả cảnh báo.
  partial: z.boolean(), // true: số lần chỉ là mức tối thiểu.
  first_seen_at: utc, // Giờ phát sinh sớm nhất, theo đồng hồ của Máy nên có thể lệch.
  last_seen_at: utc, // Giờ phát sinh muộn nhất, cùng đồng hồ.
  last_received_at: utc, // Giờ server nhận bản tin gần nhất; danh sách sắp theo giờ này.
  status: statusSchema, // Trạng thái xử lý, nhãn ở statusLabels.
  status_seq: z.number().int().positive(), // Gửi lại khi đổi trạng thái, để server phát hiện hai người cùng sửa.
  events_after_close: count.nullable(), // Số lần thêm sau khi đóng; null khi đang mở.
  still_active: z.boolean(), // true: đã xử lý mà còn bản tin mới, kể cả khi số lần không tăng.
  account_name: z.string(), // Tên đăng nhập khi thực thể là tài khoản; rỗng khi không phải hoặc chưa biết.
  agent_count: count, // Số bản cài trong phạm vi người xem.
  latest_hostname: z.string(), // Tên Máy thấy gần nhất trong phạm vi; rỗng khi không có hoặc chưa biết.
});
// Phản hồi của GET /api/v1/alerts: một trang và mốc của trang sau, null ở trang cuối.
export const alertListSchema = z.object({ items: z.array(alertSchema), next_cursor: z.string().min(1).nullable() });
// Một sự kiện của cảnh báo như hồ sơ và sổ khớp ghi, chưa kèm nội dung đọc từ kho.
const sampleEventSchema = z.object({
  event_id: eventIDSchema, // ID sự kiện ở kho; dùng để đọc nội dung và làm khoá của dòng.
  agent_id: z.uuid(), // Bản cài gửi sự kiện.
  time: utc, // Giờ phát sinh, theo đồng hồ của Máy; đi kèm ID để server khỏi tìm cả kho.
  expires_at: utc, // Hạn lưu của sự kiện trong kho.
  disposition_id: z.number().int().nullable(), // Lớp bảo vệ trên máy đã làm gì; null khi không biết.
});
export type SampleEvent = z.infer<typeof sampleEventSchema>;

// Phản hồi của GET /api/v1/alerts/{alert_id}.
export const alertDetailSchema = alertSchema.extend({
  description: z.string(), // Mô tả luật, có thể rỗng.
  agents: z.array(z.object({
    agent_id: z.uuid(), // Bản cài.
    group_id: z.string(), // Nhóm lúc nhận sự kiện; rỗng khi bản tin không ghi.
    hostname: z.string(), // Tên Máy lúc đó; rỗng khi chưa biết.
    last_seen_at: utc, // Lần thấy muộn nhất trên bản cài này.
    // IP mà Gateway thấy ở đường nối của Máy. Rỗng khi máy chủ chưa biết; null khi lần mở này không đọc
    // được từ Agent Management. Hai trường hợp phải hiện khác nhau.
    connection_ip: z.string().nullable(),
  })),
  agents_outside_scope: z.boolean(), // true: còn Máy mà người xem không có quyền.
  observables: z.array(z.object({
    name: z.string(), // Tên trường OCSF.
    type_id: z.number().int(), // Loại theo OCSF, nhãn ở observableLabels.
    value: z.string(),
  })),
  events: z.array(sampleEventSchema), // Sự kiện mẫu trong phạm vi, theo giờ phát sinh, tối đa 50.
  pulses: z.array(z.object({
    received_at: utc, // Giờ nhận bản tin.
    event_count: count, // Số sự kiện mới; 0 khi bản tin chỉ báo còn tiếp diễn.
  })),
  history: z.array(z.object({
    from: statusSchema, // Trạng thái cũ.
    to: statusSchema, // Trạng thái mới.
    reason: z.string(), // Lý do người đổi ghi, có thể rỗng.
    changed_by: z.string(), // Tên đăng nhập lúc đổi.
    changed_at: utc, // Giờ đổi.
  })), // Mới nhất trước.
  ioc: z.object({
    kind: z.string(), // sha256, sha1, md5 hoặc ip.
    value: z.string(), // Giá trị đã khớp.
    lists: z.array(z.string()), // Tên các danh sách có nó lúc khớp.
  }).nullable(), // null với cảnh báo không phải của IoC.
});
// Một sự kiện của cảnh báo kèm tình trạng đọc (06.19 mục 6.4).
const sourceEventSchema = sampleEventSchema.extend({
  state: z.enum(["readable", "expired", "unreadable"]), // Nhãn ở sourceStateLabels.
  event: eventItemSchema.nullable(), // Nội dung tóm tắt; null khi không đọc được.
});
// Mã mục cách ly của tệp mà sự kiện nói tới (LLD 9.4 mục 8.4); null hoặc rỗng khi sự kiện không có, ví dụ Agent bản cũ.
const quarantineItemID = z.string().nullable();
// Phản hồi của GET /api/v1/alerts/{alert_id}/events: nội dung các sự kiện mẫu.
export const alertEventsSchema = z.object({ items: z.array(sourceEventSchema.extend({ quarantine_item_id: quarantineItemID })) });
// Phản hồi của GET /api/v1/alerts/{alert_id}/matches: một trang mọi sự kiện, null ở trang cuối. LLD chỉ hứa mã mục cách ly ở
// tuyến sự kiện mẫu, nên ở đây có thì dùng.
export const alertMatchesSchema = z.object({
  items: z.array(sourceEventSchema.extend({ quarantine_item_id: quarantineItemID.optional() })), next_cursor: z.string().min(1).nullable(),
});
export type SourceEvent = z.infer<typeof alertMatchesSchema>["items"][number];
export const sourceStateLabels = {
  readable: "Đọc được",
  expired: "Đã quá hạn lưu",
  unreadable: "Chưa đọc được",
} as const;

// Ô lý do khi đổi trạng thái trên trang. Trần 500 ký tự khớp MaxReason của alertmanagementcontract; đổi
// phía backend thì sửa cả ở đây.
export const reasonRequired = "Chọn Cảnh báo sai thì phải ghi lý do.";
export const statusChangeSchema = z.object({
  status: z.enum(["in_progress", "resolved", "false_positive"]), // Trạng thái muốn chuyển tới; không có "Mới".
  reason: z.string()
    // Server từ chối ký tự điều khiển. Ô nhập một dòng vẫn nhận tab khi dán, nên đổi thành khoảng trắng.
    .transform((value) => value.replace(/[\u0000-\u001f\u007f-\u009f\u2028\u2029]/g, " ").trim())
    .refine((value) => [...value].length <= 500, "Lý do tối đa 500 ký tự."), // Đếm điểm mã như server.
}).refine(({ status, reason }) => status !== "false_positive" || reason !== "", { path: ["reason"], message: reasonRequired });
export type StatusChange = z.infer<typeof statusChangeSchema>;

// Phản hồi của GET /api/v1/alerts/summary. Chỉ khai báo số mà trang đang dùng.
export const alertSummarySchema = z.object({ still_active: count });
// Phản hồi của POST /api/v1/alerts/status khi đổi được: giá trị mới, đúng thứ tự yêu cầu.
export const alertChangedSchema = z.object({ alerts: z.array(alertSchema) });

export type Alert = z.infer<typeof alertSchema>;
export type AlertDetail = z.infer<typeof alertDetailSchema>;
// Cảnh báo do một luật quét kho sinh ra: có luật trên trang Luật và có dòng trong sổ khớp. Cảnh báo "Hệ thống"
// về Agent hay tài khoản mang ID cố định của một loại cảnh báo nằm trong mã nên không có cả hai. Riêng "Can
// thiệp Agent" là nguồn "Hệ thống" mà có luật, nhận ra qua trường gộp của nó.
export function hasRule(alert: Pick<Alert, "source" | "entity_fields">): boolean {
  return alert.source === "rule" || alert.source === "endpoint" || alert.entity_fields.includes("edr.tamper_type");
}
export type AlertPulse = AlertDetail["pulses"][number];
export type AlertStatus = Alert["status"];
// Bảng ID nhóm → tên nhóm, lấy từ cây nhóm; nhóm đã xoá có đuôi "(đã xoá)". Rỗng khi chưa đọc được; lúc đó trang hiện ID.
export type GroupNames = ReadonlyMap<string, string>;

export const statusLabels = {
  new: "Mới",
  in_progress: "Đang xử lý",
  resolved: "Đã xử lý",
  false_positive: "Cảnh báo sai",
} as const;

export const sourceLabels = {
  rule: "Luật phát hiện",
  ioc: "IoC",
  endpoint: "Lớp bảo vệ trên máy",
  system: "Hệ thống",
} as const;

// Việc lớp bảo vệ trên máy đã làm, theo mã disposition_id của OCSF mà Vector ghi (deploy/vector/event-normalize.vrl).
const dispositionLabels: Readonly<Record<number, string>> = { 2: "Đã chặn", 3: "Đã cách ly", 5: "Đã xoá", 15: "Chỉ ghi nhận" };

export const quarantinedDisposition = 3;

// Lời cho disposition_id của một sự kiện mẫu. null là sự kiện không nói Agent đã làm gì: phải ghi là chưa biết,
// vì đoán "chỉ ghi nhận" sẽ làm người trực tưởng mối đe doạ vẫn còn, hay ngược lại.
export function dispositionLabel(id: number | null): string {
  return id === null ? "Chưa biết" : dispositionLabels[id] ?? `OCSF ${id}`;
}

// Mức độ theo OCSF mà hợp đồng bản tin cho phép.
export const severityLabels: Readonly<Record<number, string>> = { 2: "Thấp", 3: "Trung bình", 4: "Cao", 5: "Nghiêm trọng" };
// Loại đối tượng theo OCSF. Loại 99 không có tên riêng nên trang hiện kèm tên trường.
export const observableLabels: Readonly<Record<number, string>> = { 2: "Địa chỉ IP", 4: "Tài khoản", 7: "Tên tệp", 8: "Hash", 99: "Khác" };
// Tên dễ đọc của các trường hay dùng để gộp. Trường không có ở đây hiện nguyên tên OCSF.
export const entityLabels: Readonly<Record<string, string>> = {
  "src_endpoint.ip": "IP nguồn",
  "user.name": "Tài khoản",
  "user.uid": "Tài khoản",
  "edr.agent_id": "Máy",
  "edr.machine_id": "Máy",
  "edr.group_id": "Nhóm",
  "finding_info.types": "Loại phát hiện", // Luật "Cảnh báo tại máy" (06.16 mục 3.4).
  "edr.tamper_type": "Loại can thiệp", // Luật "Can thiệp Agent".
  "edr.ioc": "IoC", // Luật "Đối chiếu IoC": một cảnh báo cho mỗi IoC trên mỗi Máy (06.17 mục 6).
  // Hai trường dưới đây chỉ có ở cảnh báo "Tình trạng phát hiện" (06.16 mục 8.3): đối tượng gặp lỗi là một
  // luật, hoặc một phần của cả hệ thống.
  "edr.rule_id": "Luật",
  "edr.check": "Phần gặp sự cố",
  // Hai cảnh báo về kết nối SIEM do Integration Service phát (06.22 mục 8): đối tượng là kết nối gặp lỗi.
  "edr.integration": "Kết nối",
  // Cảnh báo chung khi nhiều Máy cùng mất lớp bảo vệ (LLD 9.4 mục 22.2). Giá trị là mã của đợt, trang thay bằng giờ thấy đầu tiên.
  "edr.protection_burst": "Đợt mất bảo vệ",
  // Cảnh báo "phiên bản Agent bị ngừng" của Agent Management (06.21 mục 9.2). Giá trị đã đọc được: "1.1.0 (ngừng … UTC)".
  "edr.agent_version": "Phiên bản Agent",
};
// Giá trị của edr.integration là tên kết nối do Integration Service ghi. Tên chưa biết hiện nguyên.
const integrationLabels: Readonly<Record<string, string>> = { siem: "SIEM" };
// Giá trị của edr.check là mã do Detection engine ghi; đổi mã phía backend thì sửa cả ở đây. Mã chưa biết
// (server mới hơn console) hiện nguyên.
const checkLabels: Readonly<Record<string, string>> = {
  horizon: "Nhịp quét", // Có luật đang chạy chậm hơn giờ kho.
  clock: "Đồng hồ của kho sự kiện", // Đồng hồ kho bị chỉnh lùi.
  holds: "Phạm vi chặn", // Không hỏi được Agent Management dữ liệu nào đang bị chặn.
};

const number = new Intl.NumberFormat("vi-VN");

// Số lần xuất hiện. partial là nơi phát hiện đã chạm trần đếm, nên con số chỉ là mức tối thiểu và phải
// nói ra, nếu không người xem tưởng đó là số đúng.
export function alertCount(events: number, partial: boolean): string {
  return partial ? `từ ${number.format(events)} lần trở lên` : `${number.format(events)} lần`;
}

// Thực thể của cảnh báo dưới dạng nhãn và giá trị. Bản cài, Máy, nhóm và tài khoản được ghi bằng UUID
// trong hồ sơ, nên thay bằng tên khi biết: tên Máy và tên đăng nhập lấy ở chính cảnh báo, tên nhóm lấy ở groups.
// Mã của edr.check được thay bằng lời, còn mã đợt của edr.protection_burst thay bằng giờ thấy đầu tiên của cảnh báo: mã ấy
// không nói gì với người đọc. Thực thể nhiều trường thì thay từng phần rồi nối bằng " · ".
export function alertEntity(alert: Alert, groups: GroupNames): { label: string; value: string } {
  const label = alert.entity_fields.map((name) => entityLabels[name] ?? name).join(", ");
  const named = (field: string, value: string) => (field === "edr.agent_id" || field === "edr.machine_id" ? alert.latest_hostname
    : field === "edr.group_id" ? groups.get(value)
      : field === "edr.check" ? checkLabels[value]
      : field === "edr.integration" ? integrationLabels[value]
        : field === "edr.protection_burst" ? machineTime(alert.first_seen_at)
          : field === "user.uid" ? alert.account_name : undefined) || value || "Không có";
  if (alert.entity_fields.length < 2) return { label, value: named(alert.entity_fields[0] ?? "", alert.entity_value) };
  const parts = entityParts(alert.entity_value, alert.entity_fields.length);
  return { label, value: parts ? parts.map((part, index) => named(alert.entity_fields[index], part)).join(" · ") : alert.entity_value };
}

// Tách giá trị của thực thể nhiều trường: Detection engine ghi nó thành mảng JSON các chuỗi theo đúng thứ
// tự trường (06.16 mục 8.1). Trả null khi không phải dạng đó, ví dụ cảnh báo của nguồn khác hoặc giá trị
// đã bị cắt vì quá dài; khi đó trang hiện nguyên giá trị.
function entityParts(value: string, fields: number): string[] | null {
  try {
    const parsed: unknown = JSON.parse(value);
    return Array.isArray(parsed) && parsed.length === fields && parsed.every((part) => typeof part === "string") ? parsed : null;
  } catch {
    return null;
  }
}

// Các trạng thái chuyển tới được từ from (06.19 mục 5.1). Chỉ để trang không mời chọn việc chắc chắn bị
// từ chối; server mới là nơi quyết định.
export function nextStatuses(from: AlertStatus): StatusChange["status"][] {
  if (from === "new") return ["in_progress", "resolved", "false_positive"];
  return from === "in_progress" ? ["resolved", "false_positive"] : ["in_progress"];
}

// Lời "còn tiếp diễn" của cảnh báo đã đóng, null khi không có gì để nói. Số lần có thể không tăng (cảnh báo
// đã chạm trần đếm) mà bản tin vẫn tới; lúc đó chỉ còn still_active của server nói ra.
export function sinceClosed({ events_after_close, still_active }: Alert): string | null {
  if (events_after_close === null) return null;
  if (events_after_close > 0) return `còn ${number.format(events_after_close)} lần sau khi đóng`;
  return still_active ? "còn tiếp diễn sau khi đóng" : null;
}

// Tên Máy của một dòng danh sách: Máy thấy gần nhất và số Máy còn lại trong phạm vi người xem.
export function alertMachine({ agent_count, latest_hostname }: Alert): string {
  if (agent_count === 0) return "Không có";
  const name = latest_hostname || "Chưa biết";
  return agent_count > 1 ? `${name} và ${number.format(agent_count - 1)} Máy khác` : name;
}

// Đường dẫn API đọc trang danh sách ứng với địa chỉ của trang Cảnh báo: cùng tên tham số, trừ hai điểm chỉ
// Console hiểu (xem filter-params.ts): không nói trạng thái là "chưa đóng", status=all là mọi trạng thái.
// Tham số khác, kể cả cursor, chuyển nguyên vẹn để API trả lỗi khi địa chỉ sai thay vì bỏ qua một bộ lọc.
export function alertListPath(page: URLSearchParams): `/${string}` {
  const query = new URLSearchParams(page);
  const status = query.get("status");
  if (status === "all") query.delete("status");
  else if (status === null && query.get("still_active") !== "true") query.set("status", "new,in_progress");
  return `/alerts?${query}`;
}

// Một cột của biểu đồ nhịp xuất hiện: các bản tin nhận từ from tới trước to (mili giây).
export type PulseBucket = {
  from: number;
  to: number;
  events: number; // Tổng số sự kiện mới.
  messages: number; // Số bản tin. Khác 0 mà events bằng 0 là cảnh báo chỉ báo còn tiếp diễn.
};

const maxBuckets = 48; // Nhiều cột hơn thì mỗi cột quá mảnh trên màn hình hẹp.
const bucketMinutes = [1, 5, 10, 15, 30, 60, 120, 180, 360, 720, 1440]; // Các độ dài khoảng dễ đọc trên trục giờ.

// Gom bản tin (thứ tự bất kỳ) vào các khoảng bằng nhau, cũ trước, từ bản tin đầu tới bản tin cuối. Dùng
// khoảng ngắn nhất cho tối đa 48 cột. Khoảng không có bản tin vẫn nằm trong kết quả, để chỗ trống trên
// biểu đồ là lúc không có gì xảy ra. Trả mảng rỗng khi không có bản tin.
export function pulseBuckets(pulses: readonly AlertPulse[]): PulseBucket[] {
  if (pulses.length === 0) return [];
  const times = pulses.map((pulse) => Date.parse(pulse.received_at));
  const first = Math.min(...times), last = Math.max(...times);
  const columns = (step: number) => Math.floor(last / step) - Math.floor(first / step) + 1;
  let step = (bucketMinutes.find((minutes) => columns(minutes * 60_000) <= maxBuckets) ?? 1440) * 60_000;
  while (columns(step) > maxBuckets) step *= 2; // Cảnh báo kéo dài hơn 48 ngày.
  const start = Math.floor(first / step);
  const buckets = Array.from({ length: columns(step) }, (_, index): PulseBucket => (
    { from: (start + index) * step, to: (start + index + 1) * step, events: 0, messages: 0 }
  ));
  pulses.forEach((pulse, index) => {
    const bucket = buckets[Math.floor(times[index] / step) - start];
    bucket.events += pulse.event_count;
    bucket.messages += 1;
  });
  return buckets;
}

// Lời nhắn cho các mã lỗi riêng của hai tuyến cảnh báo. Số giây khớp QueryTimeout của
// alertmanagementcontract; đổi phía backend thì sửa cả ở đây.
const alertErrors: Readonly<Record<string, string>> = {
  ALERT_NOT_FOUND: "Không tìm thấy cảnh báo. Cảnh báo có thể đã hết hạn lưu hoặc nằm ngoài nhóm bạn được xem.",
  ALERT_QUERY_TIMEOUT: "Chưa đọc được cảnh báo. Lượt đọc vượt quá 5 giây, hãy thử lại.",
  INVALID_REQUEST: "Bộ lọc hoặc địa chỉ trang không hợp lệ. Hãy đặt lại bộ lọc.",
};

// Ánh xạ lỗi sang lời nhắn. Lỗi máy chủ và phản hồi sai khuôn mở đầu bằng "Chưa đọc được cảnh báo" để
// không ai hiểu nhầm là không có cảnh báo; lỗi phiên và quyền theo lời nhắn chung.
export function alertErrorMessage(error: unknown): string {
  if (error instanceof ApiError) {
    if (alertErrors[error.code]) return alertErrors[error.code];
    if (error.status < 500) return apiErrorMessage(error);
  }
  return `Chưa đọc được cảnh báo. ${apiErrorMessage(error)}`;
}

// Có được giữ dữ liệu đã đọc trên màn hình khi lượt đọc mới lỗi không. Máy chủ tạm lỗi thì giữ, để người
// trực không mất danh sách đang xem. Bị từ chối (4xx) thì bỏ: quyền có thể vừa bị rút hoặc cảnh báo vừa
// hết hạn lưu. error là lỗi của lượt đọc gần nhất, null khi không lỗi.
export function showsOldData(error: unknown): boolean {
  return !(error instanceof ApiError) || error.status >= 500;
}
