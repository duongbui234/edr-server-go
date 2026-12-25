import { CircleCheck, CircleSlash, CircleX, Clock, Hourglass, type LucideIcon } from "lucide-react";
import type { PolicyState } from "./contracts";

// Icon của bốn trạng thái áp dụng policy và dấu "chậm" (LLD 9.3 mục 21), dùng chung cho trang Nhóm và trang Máy để cùng một
// trạng thái luôn cùng một hình. Mỗi trạng thái một icon riêng, nên màu không phải nguồn tin duy nhất. Màu nằm ở nơi vẽ,
// vì con số, nhãn và dòng của cây có nền khác nhau.
export const policyIcons: Readonly<Record<PolicyState | "slow", LucideIcon>> = {
  applied: CircleCheck,
  pending: Clock,
  slow: Hourglass,
  failed: CircleX,
  unsupported: CircleSlash, // Không dùng dấu hỏi: ở trang Lệnh dấu hỏi là "Không rõ kết quả".
};
