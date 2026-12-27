import { z } from "zod";

// Khuôn của GET /api/v1/integrations (06.22 mục 9.2). API Gateway dựng thân ở internal/apigateway/integrations.go;
// đổi bên nào phải đổi bên kia.

// Năm tình trạng của kết nối SIEM, đúng tên mà integrationservicecontract.StateName trả về.
const siemStates = ["not_configured", "disabled", "connected", "reconnecting", "secret_required"] as const;
export type SiemState = (typeof siemStates)[number];

// Câu người dùng đọc cho từng tình trạng (06.22 mục 11). Kiểu Record buộc thêm câu khi thêm tình trạng.
export const siemStateLabels: Record<SiemState, string> = {
  not_configured: "Chưa khai SIEM", // Chưa ai lưu cấu hình SIEM.
  disabled: "Đang tắt", // Đã lưu nhưng công tắc Bật đang tắt.
  connected: "Đang gửi", // Đang có kết nối tới SIEM.
  reconnecting: "Không nối được", // Kết nối lỗi, dịch vụ đang thử lại.
  secret_required: "Phải nạp lại khoá", // Không mở được khoá riêng đã lưu.
};

// Một mốc giờ; null khi chưa có, để trang không hiện năm 1970.
const time = z.iso.datetime().nullable();

// Một khoảng cảnh báo không được gửi vì SIEM tắt hoặc hỏng.
const gapSchema = z.object({
  id: z.string(), // Để gửi lại đúng khoảng này.
  from: time, // Đầu khoảng.
  to: time, // null: SIEM còn đang tắt.
  resent: z.boolean(), // Đã gửi lại xong.
  lost: z.boolean(), // Bản ghi đã bị xoá theo hạn lưu, không gửi lại được.
});

// Lần gửi lại bằng tay gần nhất.
const resendSchema = z.object({
  id: z.string(), // Để huỷ.
  state: z.string(), // running, done, cancelled hoặc failed.
  from: time, // Đầu khoảng gửi lại.
  to: time, // Cuối khoảng gửi lại.
  sent_count: z.number().int().nonnegative(), // Số dòng đã gửi.
  sent_until: time, // Đã gửi tới bản tin lúc nào.
  error_code: z.string(), // Vì sao huỷ hoặc hỏng; rỗng khi không có.
});

// Toàn bộ phản hồi: mỗi kết nối ra ngoài một khoá, nay chỉ có SIEM. Không có địa chỉ hay cấu hình nào,
// vì cả ba vai trò đọc được.
export const integrationsSchema = z.object({
  siem: z.object({
    state: z.enum(siemStates), // Tình trạng kết nối; giá trị lạ làm cả phản hồi thành lỗi.
    last_sent_at: time, // Lần gần nhất ghi được lên kết nối.
    last_error_code: z.string(), // Mã lỗi kết nối; rỗng khi chưa lỗi lần nào.
    last_error_at: time, // Giờ của lỗi trên.
    pending_messages: z.number().int().nonnegative(), // Bản tin cảnh báo chưa gửi.
    oldest_pending_at: time, // Tuổi của phần chờ.
    updated_at: time, // Các số trên cập nhật lúc nào; null khi chưa có luồng gửi.
    gaps: z.array(gapSchema), // Khoảng chưa gửi; [] khi không có.
    resend: resendSchema.nullable(), // null khi chưa gửi lại lần nào.
  }),
});
