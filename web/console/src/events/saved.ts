import { z } from "zod";
import { ApiError } from "../api";
import { eventErrorMessage } from "./contracts";

// Truy vấn đã lưu (LLD 9.9 mục 7). Khuôn phản hồi của GET /api/v1/saved-queries và các
// tuyến ghi.
export const savedQuerySchema = z.object({
  query_id: z.uuid(),
  owner_name: z.string(), // Người lưu.
  mine: z.boolean(), // Của người đang xem.
  name: z.string().min(1),
  query: z.string().min(1), // Câu pipe đã ghép bộ lọc bản cài và loại.
  range_seconds: z.number().int().positive(), // Khoảng giờ tính lùi từ lúc chạy.
  time_basis: z.enum(["event", "received"]),
  shared: z.boolean(),
  version: z.number().int().positive(), // Gửi lại khi sửa hay xoá.
  updated_at: z.iso.datetime(),
});
export const savedListSchema = z.object({
  items: z.array(savedQuerySchema),
  truncated: z.boolean(), // Còn truy vấn chia sẻ chưa gửi.
});
export type SavedQuery = z.infer<typeof savedQuerySchema>;

// Giới hạn của eventsearchcontract: MinSavedRange, MaxSavedRange và khoảng mặc định của trang.
const minRange = 60;
const maxRange = 30 * 86_400;
const defaultRange = 86_400;

// Bộ lọc của trang Sự kiện khi mở một truy vấn: câu, mốc thời gian và khoảng giờ tính lùi
// từ now. Không mang theo bộ lọc nào đang có trên trang.
export function savedFilters(saved: SavedQuery, now: number): URLSearchParams {
  const params = new URLSearchParams({
    q: saved.query,
    from: new Date(now - saved.range_seconds * 1_000).toISOString(),
    to: new Date(now).toISOString(),
  });
  if (saved.time_basis === "received") params.set("time_basis", "received");
  return params;
}

// Độ dài khoảng giờ đang xem, để lưu cùng câu. Cận thiếu lấy như trang tìm: to là bây giờ,
// from là 24 giờ trước to.
export function rangeSeconds(params: URLSearchParams, now: number): number {
  const to = params.has("to") ? Date.parse(params.get("to") ?? "") : now;
  const from = params.has("from") ? Date.parse(params.get("from") ?? "") : to - defaultRange * 1_000;
  const seconds = Math.round((to - from) / 1_000);
  if (!Number.isFinite(seconds)) return defaultRange;
  return Math.min(maxRange, Math.max(minRange, seconds));
}

// "7 ngày", "24 giờ", "90 phút": đơn vị lớn nhất chia hết; ngày chỉ dùng từ 2 ngày.
export function rangeLabel(seconds: number): string {
  if (seconds >= 2 * 86_400 && seconds % 86_400 === 0) return `${seconds / 86_400} ngày`;
  if (seconds % 3_600 === 0) return `${seconds / 3_600} giờ`;
  if (seconds % 60 === 0) return `${seconds / 60} phút`;
  return `${seconds} giây`;
}

// Lời nhắn cho mã lỗi của các tuyến truy vấn đã lưu.
const savedErrors: Readonly<Record<string, string>> = {
  SAVED_QUERY_CHANGED: "Truy vấn này vừa được sửa. Đóng hộp thoại rồi mở lại để xem bản mới.",
  SAVED_QUERY_NAME_TAKEN: "Bạn đã có truy vấn cùng tên.",
  SAVED_QUERY_LIMIT: "Mỗi người lưu được tối đa 100 truy vấn. Hãy xoá bớt.",
  NOT_FOUND: "Truy vấn này không còn hoặc không còn được chia sẻ.",
  INVALID_REQUEST: "Tên, khoảng giờ hoặc câu truy vấn không hợp lệ.",
};

export function savedErrorMessage(error: unknown): string {
  return error instanceof ApiError ? savedErrors[error.code] ?? eventErrorMessage(error) : eventErrorMessage(error);
}
