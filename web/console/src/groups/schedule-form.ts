// Biểu mẫu sửa lịch quét của một nhóm (LLD 9.3 mục 26): giá trị các ô, luật kiểm, và phép đổi qua lại với hợp đồng.
import { z } from "zod";
import type { GroupPolicy, Schedule, Setting } from "./contracts";

const formShape = z.object({
  choice: z.enum(["inherit", "off", "own"]), // Kế thừa (ở nhóm gốc là chưa đặt), không quét, đặt lịch riêng.
  mode: z.enum(["quick", "full"]), // Ba ô mode, days, time chỉ dùng khi choice là own; còn lại giữ nguyên để đổi ý.
  days: z.array(z.string()), // Giá trị của các ô đánh dấu, "1" là thứ Hai … "7" là Chủ nhật.
  time: z.string(), // Giá trị ô giờ, dạng HH:MM.
  locked: z.boolean(),
});
export type ScheduleFormValues = z.infer<typeof formShape>;

// Phần cài đặt ứng với giá trị đang có trên biểu mẫu, kể cả khi chưa hợp lệ.
export function formSetting({ choice, mode, days, time, locked }: ScheduleFormValues): Setting {
  const value: Schedule | null = choice === "inherit" ? null
    : choice === "off" ? { mode: "off" }
      : { mode, days: days.map(Number).sort((a, b) => a - b), time };
  return { value, locked };
}

// Kiểm các ô rồi đổi thành nội dung gửi server.
export const scheduleFormSchema = formShape.superRefine(({ choice, days, time }, ctx) => {
  if (choice !== "own") return;
  if (days.length === 0) ctx.addIssue({ code: "custom", path: ["days"], message: "Chọn ít nhất một ngày." });
  if (!/^([01]\d|2[0-3]):[0-5]\d$/.test(time)) ctx.addIssue({ code: "custom", path: ["time"], message: "Nhập giờ quét." });
}).transform(formSetting);

// Giá trị ban đầu của biểu mẫu. Nhóm chưa có lịch riêng thì điền sẵn lịch đang có hiệu lực, để chọn "Đặt lịch riêng"
// là sửa tiếp từ đó.
export function scheduleFormValues({ scan_schedule: { value, locked }, effective }: GroupPolicy): ScheduleFormValues {
  const known = [value, effective.value].find((schedule) => schedule !== null && schedule.mode !== "off");
  const { mode, days, time } = known ?? { mode: "quick", days: [1, 2, 3, 4, 5], time: "12:00" };
  return { choice: value === null ? "inherit" : value.mode === "off" ? "off" : "own", mode, days: days.map(String), time, locked };
}

// Hai phần cài đặt có cùng nội dung không. Server không tạo phiên bản khi lưu đúng nội dung đang có.
export function sameSetting(a: Setting, b: Setting): boolean {
  const key = ({ value, locked }: Setting) => JSON.stringify([locked, value && (value.mode === "off" ? "off" : [value.mode, [...value.days].sort(), value.time])]);
  return key(a) === key(b);
}
