import { z } from "zod";
import { ApiError, apiErrorMessage } from "../api";
import { phase2EventClasses } from "./class-labels";

// Phần chiếu công khai theo 06.23. Chỉ tuyến chi tiết có JSON đã lọc.
const utc = z.iso.datetime();
// ID logic của sự kiện (06.4 mục 2): 64 ký tự hex thường. Kiểm cả ID lấy từ
// URL trước khi gọi tuyến chi tiết.
export const eventIDSchema = z.string().regex(/^[0-9a-f]{64}$/);
// Một dòng sự kiện công khai, cùng khuôn cho danh sách, chi tiết và sự kiện của cảnh báo.
export const eventItemSchema = z.object({
  event_id: eventIDSchema, // Khoá của tuyến chi tiết.
  agent_id: z.uuid(), // Bản cài gửi sự kiện.
  hostname: z.string(), // Tên máy lúc sự kiện phát sinh; có thể rỗng.
  class_uid: z.number().int().positive(), // Loại OCSF, đổi nhãn bằng eventClasses.
  status_id: z.number().int().nonnegative(), // Kết quả OCSF, đổi nhãn bằng eventStatuses.
  ocsf_version: z.string(), // Phiên bản OCSF của bản ghi.
  time: utc, // Giờ phát sinh, theo đồng hồ máy cài Agent (có thể lệch).
  received_at: utc, // Giờ Agent Gateway nhận lô, theo đồng hồ server.
  ingest_time: utc, // Giờ Event sink ghi kho lần đầu, theo đồng hồ server.
});
// Phản hồi của GET /api/v1/events: một trang và cursor trang sau (null ở trang cuối).
export const eventListSchema = z.object({ items: z.array(eventItemSchema), next_cursor: z.string().min(1).nullable() });
// Phản hồi của GET /api/v1/events/{event_id}: dòng sự kiện kèm OCSF đã chiếu theo danh sách trường và các
// luật đã khớp.
export const eventDetailSchema = eventItemSchema.extend({
  ocsf: z.record(z.string(), z.json()),
  matched_rules: z.array(z.object({
    rule_id: z.uuid(),
    rule_name: z.string(), // Tên hiện tại của luật.
    rule_version: z.number().int().positive(), // Phiên bản lúc khớp.
    alert_id: z.string().regex(/^[0-9a-f]{64}$/).nullable(), // null khi luật đang Chạy thử.
    matched_at: utc,
  })).nullable(), // null: lần này không đọc được; rỗng: không luật nào khớp.
});
// Kiểu TypeScript của một dòng sự kiện đã kiểm.
export type EventItem = z.infer<typeof eventItemSchema>;

// Tên loại cho cột Loại và bộ lọc. Ticket 17/18 chỉ bổ sung mã mới,
// không ghi đè Xác thực của KT-05.
export const eventClasses: Readonly<Record<number, string>> = { 3002: "Xác thực", ...phase2EventClasses };
// Nhãn của status_id theo OCSF (0 chưa biết, 1 thành công, 2 thất bại, 99 khác).
export const eventStatuses: Readonly<Record<number, string>> = { 0: "Chưa biết", 1: "Thành công", 2: "Thất bại", 99: "Khác" };

// Dùng tên tại lúc nhận từ dòng sự kiện. Tên trống có nhãn riêng.
export function eventHostname(hostname: string): string {
  return hostname.trim() || "Chưa biết";
}

// Ngưỡng chậm từ lúc nhận tới lúc ghi kho của lab (LLD 9.1 mục 5.2: chặng
// chờ từ 60 giây là Chậm).
const slowIngestThresholdMs = 60_000;
// Dung sai lệch đồng hồ giữa Agent Gateway (ghi received_at) và Event sink
// (ghi ingest_time); bằng mặc định EDR_EVENT_SEARCH_MAX_CLOCK_SKEW.
const clockSkewMs = 5_000;

// Chỉ báo chậm cho dòng đã ghi. Trừ dung sai giữa hai máy trước khi so
// ngưỡng của lab; khoảng âm không đủ để kết luận bị chậm.
// receivedAt và ingestTime là hai chuỗi UTC của cùng một dòng sự kiện.
export function slowIngest(receivedAt: string, ingestTime: string): boolean {
  return Date.parse(ingestTime) - Date.parse(receivedAt) >= slowIngestThresholdMs + clockSkewMs;
}

// Khoảng tra cứu dài nhất (06.23 mục 3, MaxRange của eventsearchcontract).
const maxRangeDays = 30;

// Đổi giờ nhập địa phương thành UTC. Trả bộ lọc của API; ném lỗi khi giờ
// nhập không hợp lệ, đảo cận hoặc khoảng có hai cận vượt 30 ngày.
// Tham số lấy từ ô lọc trên trang Sự kiện:
// - agentID: UUID bản cài, rỗng là mọi bản cài.
// - classUID: class_uid dạng chuỗi, rỗng là mọi loại.
// - basis: "event" (giờ phát sinh, mặc định của API) hoặc "received" (giờ nhận).
// - from, to: giá trị ô datetime-local ("YYYY-MM-DDTHH:mm", giờ địa phương), rỗng là bỏ cận.
export function eventFilterParams({ agentID, classUID, basis, from, to }: {
  agentID: string; classUID: string; basis: string; from: string; to: string;
}): URLSearchParams {
  const params = new URLSearchParams();
  if (agentID) params.set("agent_id", agentID);
  if (classUID) params.set("class_uid", classUID);
  if (basis === "received") params.set("time_basis", basis);
  const start = from ? Date.parse(from) : undefined;
  const end = to ? Date.parse(to) : undefined;
  if (Number.isNaN(start) || Number.isNaN(end)) throw new Error("Giờ tra cứu không hợp lệ.");
  if (start !== undefined && end !== undefined) {
    if (end <= start) throw new Error("Giờ kết thúc phải sau giờ bắt đầu.");
    if (end - start > maxRangeDays * 24 * 60 * 60 * 1_000) throw new Error(`Khoảng tra cứu tối đa ${maxRangeDays} ngày.`);
  }
  if (start !== undefined) params.set("from", new Date(start).toISOString());
  if (end !== undefined) params.set("to", new Date(end).toISOString());
  return params;
}

// Đường dẫn trang chi tiết một sự kiện, mang theo giờ phát sinh để server chỉ tìm ở đúng giờ đó thay vì cả
// kho. filters là bộ lọc của trang danh sách cần giữ lại để quay về.
export function eventDetailPath(eventID: string, time: string, filters = new URLSearchParams()) {
  const search = new URLSearchParams(filters);
  search.set("time", time);
  return { pathname: `/events/${eventID}`, search: `?${search}` };
}

// Khoảng thêm vào hai đầu khi mở các sự kiện quanh một cảnh báo (06.19 mục 6.4).
const aroundAlertMs = 15 * 60_000;

// Bộ lọc của trang Sự kiện cho một bản cài quanh một cảnh báo: từ 15 phút trước firstSeen tới 15 phút sau
// lastSeen. Cảnh báo dài hơn giới hạn tra cứu thì giữ phần gần lastSeen.
export function eventsAround(agentID: string, firstSeen: string, lastSeen: string): URLSearchParams {
  const to = Date.parse(lastSeen) + aroundAlertMs;
  const from = Math.max(Date.parse(firstSeen) - aroundAlertMs, to - maxRangeDays * 24 * 60 * 60 * 1_000);
  return new URLSearchParams({ agent_id: agentID, from: new Date(from).toISOString(), to: new Date(to).toISOString() });
}

// Trả giờ địa phương cho ô datetime-local từ cận UTC đã lưu trong URL.
export function filterLocalTime(value: string | null): string {
  if (!value || !utc.safeParse(value).success) return "";
  const time = new Date(value);
  return new Date(time.getTime() - time.getTimezoneOffset() * 60_000).toISOString().slice(0, -1);
}

// Lời nhắn cho từng mã lỗi API của tuyến sự kiện. Các con số khớp giới hạn
// của eventsearchcontract (MaxRange, MaxPage, MaxUserQueries,
// MaxGlobalQueries, QueryTimeout); đổi giới hạn phía backend thì sửa cả ở đây.
const eventErrors: Readonly<Record<string, string>> = {
  EVENT_TIME_RANGE_LIMIT: `Khoảng tra cứu tối đa ${maxRangeDays} ngày.`,
  EVENT_PAGE_LIMIT: "Mỗi trang tối đa 200 sự kiện.",
  EVENT_USER_QUERY_LIMIT: "Tài khoản đã có hai lượt tra cứu đồng thời. Hãy thử lại sau.",
  EVENT_GLOBAL_QUERY_LIMIT: "Hệ thống đã có tám lượt tra cứu đồng thời. Hãy thử lại sau.",
  EVENT_QUERY_TIMEOUT: "Lượt tra cứu vượt quá 30 giây. Hãy thu hẹp bộ lọc rồi thử lại.",
  INVALID_REQUEST: "Bộ lọc tra cứu hoặc mã sự kiện không hợp lệ.",
  NOT_FOUND: "Không tìm thấy sự kiện.",
};

// Ánh xạ mã API sang lời nhắn, giữ quy tắc lỗi phiên và quyền dùng chung.
export function eventErrorMessage(error: unknown): string {
  return error instanceof ApiError ? eventErrors[error.code] ?? apiErrorMessage(error) : apiErrorMessage(error);
}
