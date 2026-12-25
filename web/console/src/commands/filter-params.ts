// Bộ lọc của trang Lệnh (LLD 9.3 mục 9) giữa ba nơi: địa chỉ trang, form lọc và dòng "Đang lọc". Địa chỉ trang dùng
// đúng tên tham số của GET /api/v1/commands, nên gửi cho người khác thì họ hỏi server đúng câu đó.
import { z } from "zod";
import type { GroupNames } from "../alerts/contracts";
import { filterLocalTime } from "../events/contracts";
import { maxTargets, stateLabels } from "./contracts";

// Số ký tự nhiều nhất của tên đăng nhập, khớp MaxUsernameLength của identityaccesscontract.
const maxUsername = 128;

// Giá trị đang chọn trên form lọc. Chuỗi rỗng hoặc mảng rỗng là không lọc theo ô đó.
export const commandFilterSchema = z.object({
  machineID: z.string(), // UUID Máy, chọn từ danh sách.
  groupID: z.string(), // UUID nhóm, chọn từ danh sách.
  states: z.array(z.string()), // Mã trạng thái đã đánh dấu.
  author: z.string().trim().refine((name) => [...name].length <= maxUsername, `Tên đăng nhập tối đa ${maxUsername} ký tự.`),
  from: z.string(), // Giá trị ô datetime-local, giờ của trình duyệt.
  to: z.string(), // Như from.
  batchID: z.string(), // Đợt lệnh. Không có ô nhập; giữ lại để lọc thêm trong một đợt.
  alertID: z.string(), // Cảnh báo dẫn tới lệnh. Như batchID.
}).refine((form) => !form.from || !form.to || Date.parse(form.to) > Date.parse(form.from),
  { path: ["to"], message: "Giờ kết thúc phải sau giờ bắt đầu." });
export type CommandFilterForm = z.infer<typeof commandFilterSchema>;

// Đọc địa chỉ trang thành giá trị của form.
export function commandFilterForm(params: URLSearchParams): CommandFilterForm {
  return {
    machineID: params.get("machine_id") ?? "",
    groupID: params.get("group_id") ?? "",
    states: params.get("states")?.split(",") ?? [],
    author: params.get("created_by_name") ?? "",
    from: filterLocalTime(params.get("created_from")),
    to: filterLocalTime(params.get("created_to")),
    batchID: params.get("batch_id") ?? "",
    alertID: params.get("alert_id") ?? "",
  };
}

// Đổi giá trị của form, đã qua commandFilterSchema, thành địa chỉ trang không kèm mốc trang. Ô rỗng không lên địa chỉ.
export function commandFilterParams(form: CommandFilterForm): URLSearchParams {
  // Ô datetime-local cho giờ của trình duyệt; API nhận UTC.
  const instant = (local: string) => local ? new Date(local).toISOString() : "";
  const values = {
    machine_id: form.machineID, group_id: form.groupID, states: form.states.join(","), created_by_name: form.author,
    created_from: instant(form.from), created_to: instant(form.to), batch_id: form.batchID, alert_id: form.alertID,
  };
  return new URLSearchParams(Object.entries(values).filter(([, value]) => value !== ""));
}

// Đường dẫn API đọc một trang ứng với địa chỉ của trang Lệnh. Tham số lạ hay sai chuyển nguyên vẹn, để API báo lỗi
// thay vì bỏ qua một bộ lọc. Lọc theo đợt thì xin cỡ trang lớn nhất, nên thấy trọn đợt.
export function commandListPath(page: URLSearchParams): `/${string}` {
  const query = new URLSearchParams(page);
  if (query.has("batch_id")) query.set("limit", String(maxTargets));
  return query.size > 0 ? `/commands?${query}` : "/commands";
}

// Các cụm của dòng "Đang lọc", theo đúng địa chỉ trang đang xem. Rỗng khi không lọc gì.
//
// - groups:  tên nhóm người xem được thấy.
// - machine: tên Máy của machine_id, rỗng khi chưa đọc được.
export function commandFilterSummary(params: URLSearchParams, groups: GroupNames, machine: string): string[] {
  const form = commandFilterForm(params);
  const labels: Readonly<Record<string, string>> = stateLabels;
  const parts: string[] = [];
  if (form.machineID) parts.push(`Máy ${machine || form.machineID}`);
  if (form.groupID) parts.push(`Nhóm ${groups.get(form.groupID) ?? form.groupID} và nhóm con`);
  if (form.states.length > 0) parts.push(form.states.map((state) => labels[state] ?? state).join(", "));
  if (form.author) parts.push(`Người tạo ${form.author}`);
  const from = params.get("created_from"), to = params.get("created_to");
  if (from || to) {
    const time = (value: string) => Number.isNaN(Date.parse(value)) ? value : new Date(value).toLocaleString("vi-VN");
    parts.push(`Tạo ${[from && `từ ${time(from)}`, to && `đến trước ${time(to)}`].filter(Boolean).join(" ")}`);
  }
  if (form.batchID) parts.push(`Đợt ${form.batchID}`);
  if (form.alertID) parts.push(`Cảnh báo ${form.alertID}`);
  return parts;
}
