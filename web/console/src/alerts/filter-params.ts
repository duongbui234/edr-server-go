// Bộ lọc của trang Cảnh báo (06.19 mục 6.2) giữa ba nơi: địa chỉ trang, form lọc và dòng "Đang lọc".
//
// Địa chỉ trang dùng đúng tên tham số của GET /api/v1/alerts, trừ hai điểm chỉ Console hiểu:
//   - không có status: trang mở sẵn "chưa đóng" (Mới và Đang xử lý);
//   - status=all: mọi trạng thái.
import { z } from "zod";
import { filterLocalTime } from "../events/contracts";
import { severityLabels, sourceLabels, statusLabels, type GroupNames } from "./contracts";

// Trạng thái chưa đóng, bộ lọc mở sẵn của trang.
export const openStatuses: readonly string[] = ["new", "in_progress"];

// Số ký tự ít nhất và nhiều nhất của chuỗi tìm, khớp MinQuery và MaxQuery của alertmanagementcontract.
const minQuery = 2;
const maxQuery = 200;

// Giá trị đang chọn trên form lọc và lời nhắn khi một ô sai, để người dùng biết sửa ô nào thay vì nhận
// 400 từ API. Chuỗi rỗng hoặc mảng rỗng là không lọc theo ô đó.
export const alertFilterSchema = z.object({
  statuses: z.array(z.string()), // Mã trạng thái đã đánh dấu; rỗng là mọi trạng thái.
  stillActive: z.boolean(), // Chỉ cảnh báo đã xử lý nhưng còn tiếp diễn; khi đó bỏ qua statuses.
  severities: z.array(z.string()), // "2" tới "5".
  sources: z.array(z.string()), // rule, ioc, endpoint, system.
  q: z.string().trim().refine((q) => q === "" || ([...q].length >= minQuery && [...q].length <= maxQuery),
    `Chuỗi tìm cần từ ${minQuery} tới ${maxQuery} ký tự.`), // Đếm theo ký tự như server, không theo đơn vị UTF-16.
  machineID: z.string(), // UUID Máy, chọn từ danh sách.
  groupID: z.string(), // UUID nhóm, chọn từ danh sách.
  ruleID: z.string().trim().refine((id) => id === "" || z.uuid().safeParse(id).success,
    "ID luật không đúng dạng. Chép ID ở trang chi tiết cảnh báo."),
  basis: z.string(), // "received" (giờ nhận) hoặc "event" (giờ phát sinh).
  from: z.string(), // Giá trị ô datetime-local, giờ của trình duyệt.
  to: z.string(), // Như from.
}).refine((form) => !form.from || !form.to || Date.parse(form.to) > Date.parse(form.from),
  { path: ["to"], message: "Giờ kết thúc phải sau giờ bắt đầu." });
export type AlertFilterForm = z.infer<typeof alertFilterSchema>;

const list = (value: string | null) => value?.split(",") ?? [];

// Đọc địa chỉ trang thành giá trị của form. Khi địa chỉ không nói trạng thái, form đánh dấu sẵn "chưa
// đóng" kể cả lúc đang xem "còn tiếp diễn", để bỏ đánh dấu ô đó là về đúng bộ lọc mở sẵn.
export function alertFilterForm(params: URLSearchParams): AlertFilterForm {
  const status = params.get("status");
  return {
    statuses: status === "all" ? [] : status === null ? [...openStatuses] : list(status),
    stillActive: params.get("still_active") === "true",
    severities: list(params.get("severity")),
    sources: list(params.get("source")),
    q: params.get("q") ?? "",
    machineID: params.get("machine_id") ?? "",
    groupID: params.get("group_id") ?? "",
    ruleID: params.get("rule_id") ?? "",
    basis: params.get("time_basis") === "event" ? "event" : "received",
    from: filterLocalTime(params.get("from")),
    to: filterLocalTime(params.get("to")),
  };
}

// Đổi giá trị của form, đã qua alertFilterSchema, thành địa chỉ trang không kèm mốc trang.
export function alertFilterParams(form: AlertFilterForm): URLSearchParams {
  const params = new URLSearchParams();
  if (form.stillActive) {
    params.set("still_active", "true");
  } else if (form.statuses.length === 0) {
    params.set("status", "all");
  } else if (form.statuses.length !== openStatuses.length || !openStatuses.every((status) => form.statuses.includes(status))) {
    params.set("status", form.statuses.join(","));
  }
  if (form.severities.length > 0) params.set("severity", [...form.severities].sort().join(","));
  if (form.sources.length > 0) params.set("source", form.sources.join(","));
  if (form.q) params.set("q", form.q);
  if (form.machineID) params.set("machine_id", form.machineID);
  if (form.groupID) params.set("group_id", form.groupID);
  if (form.ruleID) params.set("rule_id", form.ruleID);
  // Ô datetime-local cho giờ của trình duyệt; API nhận UTC.
  const instant = (local: string) => new Date(local).toISOString();
  if (form.from) params.set("from", instant(form.from));
  if (form.to) params.set("to", instant(form.to));
  // Mốc thời gian chỉ có nghĩa khi có ít nhất một cận.
  if (form.basis === "event" && (form.from || form.to)) params.set("time_basis", "event");
  return params;
}

// Các cụm của dòng "Đang lọc", theo đúng địa chỉ trang đang xem.
//
// - params:  địa chỉ trang.
// - groups:  tên nhóm người xem được thấy.
// - machine: tên Máy của machine_id, rỗng khi chưa đọc được.
export function alertFilterSummary(params: URLSearchParams, groups: GroupNames, machine: string): string[] {
  const form = alertFilterForm(params);
  const label = (labels: Readonly<Record<string, string>>, values: string[]) => values.map((value) => labels[value] ?? value).join(", ");
  const parts: string[] = [];
  if (params.get("status") === null && !form.stillActive) parts.push("Chưa đóng (Mới và Đang xử lý)");
  else if (params.get("status") === "all") parts.push("Mọi trạng thái");
  else if (params.get("status") !== null) parts.push(label(statusLabels, form.statuses));
  if (form.stillActive) parts.push("Đã xử lý còn tiếp diễn");
  if (form.severities.length > 0) parts.push(`Mức ${label(severityLabels, form.severities)}`);
  if (form.sources.length > 0) parts.push(`Nơi phát hiện: ${label(sourceLabels, form.sources)}`);
  if (form.q) parts.push(`Tìm “${form.q}”`);
  if (form.machineID) parts.push(`Máy ${machine || form.machineID}`);
  if (form.groupID) parts.push(`Nhóm ${groups.get(form.groupID) ?? form.groupID} và nhóm con`);
  if (form.ruleID) parts.push(`Luật ${form.ruleID}`);
  const from = params.get("from"), to = params.get("to");
  if (from || to) {
    const time = (value: string) => Number.isNaN(Date.parse(value)) ? value : new Date(value).toLocaleString("vi-VN");
    const range = [from && `từ ${time(from)}`, to && `đến trước ${time(to)}`].filter(Boolean).join(" ");
    parts.push(`${form.basis === "event" ? "Có sự kiện" : "Nhận"} ${range}`);
  }
  return parts;
}
