import { z } from "zod";
import { ApiError } from "../api";
import { eventErrorMessage, ruleQueryFromSearch } from "./contracts";

// Xuất tệp chạy nền (LLD 9.9 mục 8 và 10). Khuôn phản hồi của GET và POST /api/v1/events/exports.
export const exportJobSchema = z.object({
  job_id: z.uuid(),
  query: z.string(), // Câu pipe đã ghép bộ lọc bản cài và loại; rỗng là mọi sự kiện.
  from: z.iso.datetime(), // Khoảng giờ server đã chốt lúc tạo việc.
  to: z.iso.datetime(),
  time_basis: z.enum(["event", "received"]),
  format: z.enum(["csv", "jsonl"]),
  group_id: z.uuid().nullish(), // Nhóm đã chọn lúc bấm Xuất, tệp gồm cả nhóm con; không có là không lọc theo nhóm.
  state: z.enum(["queued", "running", "done", "failed", "cancelled"]),
  // Mã lý do hỏng của việc failed, hoặc EXPORT_SCOPE_CHANGED trên việc done mà người xem không còn tải được.
  reason: z.string().optional(),
  row_count: z.number().int().nonnegative(), // Số sự kiện đã lấy tới lúc này.
  created_at: z.iso.datetime(),
  expires_at: z.iso.datetime().optional(), // Chỉ việc đã kết thúc có.
});
export const exportListSchema = z.object({ items: z.array(exportJobSchema) });
export type ExportJob = z.infer<typeof exportJobSchema>;
export type ExportFormat = ExportJob["format"];

export const exportsKey = ["exports"];
export const formatLabels: Record<ExportFormat, string> = { csv: "CSV", jsonl: "JSON Lines" };
export const stateLabels: Record<ExportJob["state"], string> = {
  queued: "Đang chờ", running: "Đang xuất", done: "Xong", failed: "Hỏng", cancelled: "Đã huỷ",
};

// Thân yêu cầu tạo việc từ bộ lọc đang xem của trang Sự kiện: câu đã ghép bản cài và loại, nhóm, khoảng giờ và
// mốc thời gian. Cận vắng thì server chốt mặc định như lượt tìm; trang Tệp xuất hiện khoảng đã chốt.
export function exportBody(params: URLSearchParams, format: ExportFormat): Record<string, string> {
  const body: Record<string, string> = { query: ruleQueryFromSearch(params), format };
  for (const key of ["group_id", "time_basis", "from", "to"]) {
    const value = params.get(key);
    if (value) body[key] = value;
  }
  return body;
}

// Nhóm mà một tệp xuất gồm. Không có tên thì hiện ID.
export function exportGroupText(groupID: string, names: ReadonlyMap<string, string>): string {
  return `Nhóm: ${names.get(groupID) ?? groupID} và nhóm con`;
}

// Câu cho từng lý do một việc hỏng, nói người dùng làm gì tiếp.
const failures: Readonly<Record<string, string>> = {
  // Trần cấu hình được (EDR_EVENT_SEARCH_EXPORT_MAX_ROWS), nên con số chỉ là mặc định.
  EXPORT_TOO_LARGE: "Số sự kiện vượt trần của một tệp (mặc định 100.000). Thu hẹp khoảng giờ hoặc thêm điều kiện rồi xuất lại.",
  EXPORT_TIMEOUT: "Đọc quá 30 phút. Thu hẹp khoảng giờ hoặc thêm điều kiện rồi xuất lại.",
  EXPORT_UNAVAILABLE: "Hệ thống lỗi nhiều lần giữa chừng. Đợi vài phút rồi xuất lại.",
  EXPORT_STALE: "Có dữ liệu mới bị chặn sau khi tạo tệp, nên tệp đã bị xoá. Hãy xuất lại.",
  EXPORT_STORAGE_FULL: "Kho tệp xuất đã đầy. Xoá tệp không cần nữa rồi xuất lại.",
  EXPORT_SCOPE_CHANGED: "Quyền xem của bạn đã hẹp hơn lúc tạo tệp. Hãy xuất lại.",
  EXPORT_FAILED: "Không đọc được dữ liệu của câu này. Thử khoảng giờ khác; vẫn lỗi thì báo người quản trị.",
};

export function exportFailureMessage(reason: string | undefined): string {
  return (reason && failures[reason]) || "Việc xuất hỏng. Hãy xuất lại.";
}

// Lời nhắn cho mã lỗi của các tuyến xuất tệp.
export function exportErrorMessage(error: unknown): string {
  if (error instanceof ApiError && error.code === "EXPORT_IN_PROGRESS") {
    return "Bạn còn một việc xuất chưa xong. Đợi việc đó xong rồi tạo việc mới.";
  }
  if (error instanceof ApiError && error.code === "EXPORT_STORAGE_FULL") {
    return "Kho tệp xuất đã đầy. Xoá tệp không cần nữa ở trang Tệp xuất, hoặc đợi tệp cũ hết hạn rồi thử lại.";
  }
  return eventErrorMessage(error);
}
