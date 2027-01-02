import { LoaderCircle } from "lucide-react";
import { useEffect } from "react";
import { Navigate, Outlet, Route, Routes, useLocation } from "react-router";
import { adminRoutes } from "./admin-routes";
import { apiErrorMessage } from "./api";
import { useAuth } from "./auth/auth-provider";
import { FormAlert } from "./components/auth-form";
import { Header } from "./components/header";
import { Button } from "./components/ui/button";
import { AlertsPage } from "./pages/alerts";
import { ChangePasswordPage } from "./pages/change-password";
import { CollectionPage } from "./pages/collection";
import { CommandsPage } from "./pages/commands";
import { EventsPage } from "./pages/events";
import { ExportsPage } from "./pages/exports";
import { GroupsPage } from "./pages/groups";
import { IntegrationsPage } from "./pages/integrations";
import { IocPage } from "./pages/ioc";
import { LoginPage } from "./pages/login";
import { MachinesPage } from "./pages/machines";
import { PackagesPage } from "./pages/packages";
import { RulePackagesPage } from "./pages/rule-packages";
import { RulesPage } from "./pages/rules";

function RequireFullSession() {
  const { session } = useAuth();
  if (!session) return <Navigate to="/login" replace />;
  if (session.password_change_required) return <Navigate to="/change-password" replace />;
  return <Outlet />;
}

function RequireAdministrator() {
  const { session } = useAuth();
  if (session?.role === "administrator") return <Outlet />;
  return <FormAlert>Bạn không có quyền truy cập trang này.</FormAlert>;
}

export function App() {
  const { status, session, error, retryBootstrap, returnTo } = useAuth();
  const { pathname } = useLocation();
  // Đăng nhập xong mở trang Cảnh báo, việc đầu tiên của người trực. Đề xuất của người viết, chưa chốt (06.19
  // mục 10); muốn mở lại trang Máy thì đổi đúng đường dẫn này.
  const landing = !session ? "/login" : session.password_change_required ? "/change-password" : "/alerts";
  const formLayout = !session || pathname === "/change-password";

  useEffect(() => {
    // Giúp người dùng bàn phím và trình đọc màn hình nhận biết trang đã đổi.
    const heading = document.getElementById("page-heading");
    if (heading) {
      document.title = `${heading.textContent} · EDR Server`;
      heading.focus({ preventScroll: true });
    } else {
      document.title = "EDR Server";
    }
  }, [pathname, status]);

  return <>
    <a href="#main-content" className="skip-link">Đến nội dung chính</a>
    <Header />
    <main id="main-content" tabIndex={-1} className={formLayout ? "auth-background min-h-[calc(100dvh-62px)]" : undefined}>
      <div className={`layout-width ${formLayout ? "pt-10 pb-12 sm:pt-14" : "py-6"}`}>
        {status === "loading" ? (
          <p role="status" className="mx-auto flex max-w-[410px] items-center gap-2 text-sm text-muted-foreground">
            <LoaderCircle aria-hidden="true" size={17} className="motion-safe:animate-spin" /> Đang kiểm tra phiên…
          </p>
        ) : status === "error" ? (
          <div className="mx-auto grid max-w-[410px] justify-items-start gap-3">
            <h1 id="page-heading" tabIndex={-1} className="page-title">Không thể tải Web Console</h1>
            <FormAlert>{apiErrorMessage(error)}</FormAlert>
            <Button onClick={retryBootstrap}>Thử lại</Button>
          </div>
        ) : (
          <Routes>
            {/* Vừa đăng nhập từ một liên kết thì đi tiếp tới trang của liên kết đó. */}
            <Route path="/login" element={session ? <Navigate to={returnTo ?? landing} replace /> : <LoginPage />} />
            <Route path="/change-password" element={session ? <ChangePasswordPage /> : <Navigate to="/login" replace />} />
            <Route element={<RequireFullSession />}>
              <Route path="/alerts/:alertID?" element={<AlertsPage />} />
              <Route path="/machines" element={<MachinesPage />} />
              <Route path="/groups/:groupID?" element={<GroupsPage />} />
              <Route path="/commands/:commandID?" element={<CommandsPage />} />
              <Route path="/events/:eventID?" element={<EventsPage />} />
              <Route path="/events/:eventID/tree" element={<EventsPage />} />
              <Route path="/events/exports" element={<ExportsPage />} />
              <Route path="/rules/:ruleID?" element={<RulesPage />} />
              <Route path="/rules/new" element={<RulesPage editing />} />
              <Route path="/rules/:ruleID/edit" element={<RulesPage editing />} />
              {/* Thẻ Gói luật. React Router xếp đoạn chữ cố định trên :ruleID, nên "packages" không bị hiểu là ID luật. */}
              <Route path="/rules/packages/:packageID?" element={<RulePackagesPage />} />
              <Route path="/ioc" element={<IocPage />} />
              <Route path="/collection" element={<CollectionPage />} />
              {/* Trang Tích hợp mở cho cả ba vai trò (06.22 mục 11); quyền ghi do API Gateway kiểm. */}
              <Route path="/integrations" element={<IntegrationsPage />} />
              {/* Trang Gói cập nhật mở cho cả ba vai trò (06.20 mục 12). */}
              <Route path="/packages" element={<PackagesPage />} />
              <Route element={<RequireAdministrator />}>
                {adminRoutes.map(({ path, component: Component }) => <Route key={path} path={path} element={<Component />} />)}
              </Route>
            </Route>
            <Route path="*" element={<Navigate to={landing} replace />} />
          </Routes>
        )}
      </div>
    </main>
  </>;
}
