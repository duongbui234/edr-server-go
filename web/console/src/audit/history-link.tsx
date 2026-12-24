// Liên kết từ một đối tượng tới lịch sử thao tác trên nó (06.23 mục 8.7, việc 3.5 của kế hoạch).
import type { ReactNode } from "react";
import { Link } from "react-router";
import { useAuth } from "../auth/auth-provider";
import { auditHistoryPath, type AuditObjectType } from "./contracts";

// Liên kết "Lịch sử kiểm toán" mở trang Kiểm toán đã lọc sẵn. Chỉ Administrator đọc được kiểm toán nên vai
// trò khác không thấy gì; nơi chặn thật là Identity & Access.
//
// - objectType, objectID: đối tượng đang xem, đúng cặp mà service ghi vào bản ghi kiểm toán.
// - className: kiểu của liên kết theo chỗ đặt.
// - children:  chữ thêm sau nhãn, dùng cho phần chỉ trình đọc màn hình nghe khi trang có nhiều liên kết giống nhau.
export function AuditHistoryLink({ objectType, objectID, className, children }: {
  objectType: AuditObjectType;
  objectID: string;
  className?: string;
  children?: ReactNode;
}) {
  const { session } = useAuth();
  if (session?.role !== "administrator") return null;
  return <Link className={className} to={auditHistoryPath(objectType, objectID, Date.now())}>Lịch sử kiểm toán{children}</Link>;
}
