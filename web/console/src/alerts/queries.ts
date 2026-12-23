import { queryOptions } from "@tanstack/react-query";
import type { ApiRequest } from "../api";
import { alertDetailSchema } from "./contracts";

// Câu hỏi đọc chi tiết một cảnh báo, dùng chung cho trang chi tiết và phần nói "ai vừa đổi" khi bị xung
// đột, để hai nơi chia nhau một bộ đệm. request là hàm của phiên hiện tại, alertID là ID đã kiểm dạng.
// Trả lỗi khi API từ chối, khi phản hồi sai khuôn, hoặc khi phản hồi là của cảnh báo khác.
export const alertDetailQuery = (request: ApiRequest, alertID: string) => queryOptions({
  queryKey: ["alert", alertID],
  queryFn: async ({ signal }) => {
    const item = alertDetailSchema.parse(await request<unknown>(`/alerts/${alertID}`, { signal }));
    if (item.alert_id !== alertID) throw new Error("Chi tiết trả về sai ID cảnh báo.");
    return item;
  },
});
