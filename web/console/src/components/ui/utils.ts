import { clsx, type ClassValue } from "clsx";
import { twMerge } from "tailwind-merge";

// Giữ lớp Tailwind do trang truyền vào khi nó ghi đè kiểu mặc định của thành phần.
export function cn(...inputs: ClassValue[]) {
  return twMerge(clsx(inputs));
}
