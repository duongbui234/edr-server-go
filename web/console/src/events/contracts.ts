import { z } from "zod";
import { ApiError, apiErrorMessage } from "../api";
import { phase2EventClasses } from "./class-labels";

// Phần chiếu công khai theo 06.23. Chỉ tuyến chi tiết có JSON đã lọc.
const utc = z.iso.datetime();
export const eventIDSchema = z.string().regex(/^[0-9a-f]{64}$/);
const eventItemSchema = z.object({
  event_id: eventIDSchema,
  agent_id: z.uuid(),
  hostname: z.string(),
  class_uid: z.number().int().positive(),
  status_id: z.number().int().nonnegative(),
  ocsf_version: z.string(),
  time: utc,
  received_at: utc,
  ingest_time: utc,
});
export const eventListSchema = z.object({ items: z.array(eventItemSchema), next_cursor: z.string().min(1).nullable() });
export const eventDetailSchema = eventItemSchema.extend({ ocsf: z.record(z.string(), z.json()) });
export type EventItem = z.infer<typeof eventItemSchema>;

// Tên loại cho cột Loại và bộ lọc. Ticket 17/18 chỉ bổ sung mã mới,
// không ghi đè Xác thực của KT-05.
export const eventClasses: Readonly<Record<number, string>> = { 3002: "Xác thực", ...phase2EventClasses };
export const eventStatuses: Readonly<Record<number, string>> = { 0: "Chưa biết", 1: "Thành công", 2: "Thất bại", 99: "Khác" };

// Dùng tên tại lúc nhận từ dòng sự kiện. Tên trống có nhãn riêng.
export function eventHostname(hostname: string): string {
  return hostname.trim() || "Chưa biết";
}

// Chỉ báo chậm cho dòng đã ghi. Trừ dung sai 5 giây giữa hai máy trước khi
// so ngưỡng 60 giây của lab; khoảng âm không đủ để kết luận bị chậm.
export function slowIngest(receivedAt: string, ingestTime: string): boolean {
  return Date.parse(ingestTime) - Date.parse(receivedAt) >= 60_000 + 5_000;
}

// Đổi giờ nhập địa phương thành UTC. Trả bộ lọc của API; ném lỗi khi giờ
// nhập không hợp lệ, đảo cận hoặc khoảng có hai cận vượt 30 ngày.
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
    if (end - start > 30 * 24 * 60 * 60 * 1_000) throw new Error("Khoảng tra cứu tối đa 30 ngày.");
  }
  if (start !== undefined) params.set("from", new Date(start).toISOString());
  if (end !== undefined) params.set("to", new Date(end).toISOString());
  return params;
}

// Trả giờ địa phương cho ô datetime-local từ cận UTC đã lưu trong URL.
export function filterLocalTime(value: string | null): string {
  if (!value || !utc.safeParse(value).success) return "";
  const time = new Date(value);
  return new Date(time.getTime() - time.getTimezoneOffset() * 60_000).toISOString().slice(0, -1);
}

const eventErrors: Readonly<Record<string, string>> = {
  EVENT_TIME_RANGE_LIMIT: "Khoảng tra cứu tối đa 30 ngày.",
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
