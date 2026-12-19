import { KeyRound, Users } from "lucide-react";
import type { LucideIcon } from "lucide-react";
import type { ComponentType } from "react";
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
  // Không có icon nên không hiện trên thanh điều hướng; mở từ màn Người dùng.
  { path: "/users/security", label: "Cấu hình bảo mật", component: SecurityPolicyPage },
];
