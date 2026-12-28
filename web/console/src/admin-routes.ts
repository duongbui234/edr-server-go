import { KeyRound, ScrollText, Users } from "lucide-react";
import type { LucideIcon } from "lucide-react";
import type { ComponentType } from "react";
import { AuditPage } from "./pages/audit";
import { EmailHistoryPage } from "./pages/email-history";
import { EmailRulesPage } from "./pages/email-rules";
import { EnrollmentTokensPage } from "./pages/enrollment-tokens";
import { SecurityPolicyPage } from "./pages/security-policy";
import { UsersPage } from "./pages/users";

export type AdminRoute = {
  path: `/${string}`;
  label: string;
  component: ComponentType;
  // Các trang con như cấu hình bảo mật có thể mở từ trang Người dùng.
  icon?: LucideIcon;
};

export const adminRoutes: AdminRoute[] = [
  { path: "/enrollment-tokens", label: "Token đăng ký", component: EnrollmentTokensPage, icon: KeyRound },
  { path: "/users", label: "Người dùng", component: UsersPage, icon: Users },
  { path: "/audit", label: "Kiểm toán", component: AuditPage, icon: ScrollText },
  // Không có icon nên không hiện trên thanh điều hướng; mở từ màn Người dùng.
  { path: "/users/security", label: "Cấu hình bảo mật", component: SecurityPolicyPage },
  // Cũng không có icon: thanh điều hướng đã đầy ở màn 1280px. Mở từ trang Tích hợp.
  { path: "/email-rules", label: "Quy tắc email", component: EmailRulesPage },
  // Mở từ trang Tích hợp và trang Quy tắc email.
  { path: "/email-history", label: "Lịch sử email", component: EmailHistoryPage },
];
