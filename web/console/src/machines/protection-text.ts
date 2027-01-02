import { shortMoment, type MachineProtection } from "./contracts";

// Chữ về tình trạng lớp bảo vệ của một Máy (LLD 9.4 mục 24). Phần thuần tính toán, tách khỏi protection.tsx để kiểm bằng
// vitest.

export const protectionStateLabels = { on: "Đang bật", off: "Bị tắt", error: "Lỗi", unknown: "Chưa biết" } as const;

// Các lựa chọn của ô lọc, theo thứ tự ở LLD 9.4 mục 24. Khoá trùng giá trị protection_state của API.
export const protectionFilterLabels = {
  on: protectionStateLabels.on,
  off: protectionStateLabels.off,
  error: protectionStateLabels.error,
  not_on: "Tắt hoặc lỗi",
  unknown: protectionStateLabels.unknown,
} as const;

const reasons: Readonly<Record<string, string>> = {
  turned_off: "tắt trong phần cài đặt",
  service_stopped: "dịch vụ quét dừng",
  engine: "công cụ quét báo lỗi",
  no_content: "chưa có bộ nhận diện nào dùng được",
  driver: "driver không nạp được",
  other: "không rõ lý do",
};

// Vì sao lớp bảo vệ không chạy, viết để đặt sau dấu hai chấm. Mã chưa biết (server mới hơn Console) hiện nguyên.
export function protectionReasonText(code: string | null): string {
  const known = code ?? "other";
  return reasons[known] ?? known;
}

// Đang nối mà Agent ngừng báo (server trả unknown): lần báo cuối cũ hơn lần thấy cuối quá khoảng này. Server coi là ngừng
// báo khi quá 3 phút so với giờ của nó, còn lần thấy cuối trễ so với giờ đó nhiều nhất một nhịp heartbeat (60 giây), nên
// 90 giây tách được hai trường hợp mà không phải dùng đồng hồ của trình duyệt.
const silentAfterMs = 90_000;

// Câu về lớp bảo vệ ở ngăn chi tiết, đúng bảng chữ ở LLD 9.4 mục 24.
//
// - protection:          phần protection của Máy; null khi server là bản cũ.
// - connection, lastSeen: kết nối và lần thấy cuối của Máy, để nói "trước khi mất kết nối".
// - now:                 giờ hiện tại, để viết giờ gọn (thêm năm khi khác năm).
export function protectionText(
  protection: MachineProtection | null,
  { connection, lastSeen }: { connection: string | null; lastSeen: string | null },
  now: Date,
): string {
  if (protection === null) return "Chưa biết. Server chưa báo tình trạng lớp bảo vệ";
  const { state, reason, since, reported_at, last_state } = protection;
  if (last_state === null) return "Chưa biết. Agent bản này không báo tình trạng lớp bảo vệ";
  const moment = (value: string | null) => value === null ? "không rõ lúc nào" : shortMoment(value, now);
  const lower = (value: keyof typeof protectionStateLabels) => protectionStateLabels[value].toLocaleLowerCase("vi-VN");
  if (state === "unknown") {
    const silent = connection === "online" && reported_at !== null && lastSeen !== null
      && Date.parse(lastSeen) - Date.parse(reported_at) > silentAfterMs;
    return `Chưa biết. ${silent ? `Agent không báo từ ${moment(reported_at)}. ` : ""}Lần cuối có báo: ${lower(last_state)}`;
  }
  if (connection !== "online") {
    const lost = `Trước khi mất kết nối lúc ${moment(lastSeen ?? reported_at)}: ${lower(state)}`;
    if (state !== "on" || last_state === "on") return lost;
    // Vài giây cuối trước khi tắt máy, Agent có thể báo dịch vụ quét dừng. Server không tin lời lẻ đó.
    const said = reason === null || reason === "other" ? "lớp bảo vệ dừng" : protectionReasonText(reason);
    return `${lost}. Vài giây cuối Agent báo ${said}, thường là do tắt máy`;
  }
  if (state === "on") return `${protectionStateLabels.on} từ ${moment(since)}`;
  return `${protectionStateLabels[state]} từ ${moment(since)}: ${protectionReasonText(reason)}`;
}
