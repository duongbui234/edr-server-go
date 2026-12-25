// Tên nhóm đặt trong câu, dùng chung cho các câu chữ của trang Nhóm, trang Máy và hộp khôi phục.
import type { GroupRef } from "./contracts";

export const lowerFirst = (text: string) => text.charAt(0).toLocaleLowerCase("vi") + text.slice(1);
export const upperFirst = (text: string) => text.charAt(0).toLocaleUpperCase("vi") + text.slice(1);

// Tên của một nhóm được dẫn tới, dùng giữa câu. Nhóm ngoài phạm vi người xem thì không lộ tên (LLD 9.3 Đ13).
export function refName(ref: GroupRef): string {
  return (ref.outside_scope ? null : ref.name) ?? "một nhóm phía trên ngoài phạm vi của bạn";
}
