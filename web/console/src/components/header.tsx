import * as DropdownMenu from "@radix-ui/react-dropdown-menu";
import { Activity, ChevronDown, Fingerprint, FolderTree, KeyRound, List, ListChecks, LogOut, Monitor, Moon, Package, Plug, ShieldAlert, SquareTerminal, Sun, UserRound } from "lucide-react";
import { useEffect, useState } from "react";
import { Link, NavLink } from "react-router";
import { adminRoutes } from "../admin-routes";
import { apiErrorMessage } from "../api";
import { useAuth } from "../auth/auth-provider";
import { roleLabels, type Role } from "../auth/contracts";
import { FormAlert } from "./auth-form";
import { Button } from "./ui/button";

const themeKey = "edr-console-theme";

function readTheme() {
  try {
    const stored = localStorage.getItem(themeKey);
    if (stored === "light" || stored === "dark") return stored;
  } catch {
    // Trình duyệt có thể chặn bộ nhớ cục bộ trong phiên riêng tư.
  }
  return window.matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light";
}

function ThemeButton() {
  const [theme, setTheme] = useState(readTheme);
  useEffect(() => {
    document.documentElement.dataset.theme = theme;
  }, [theme]);

  function toggleTheme() {
    const next = theme === "dark" ? "light" : "dark";
    setTheme(next);
    try {
      localStorage.setItem(themeKey, next);
    } catch {
      // Lựa chọn vẫn dùng được trong tab nếu không lưu được.
    }
  }

  const label = theme === "dark" ? "Chuyển sang giao diện sáng" : "Chuyển sang giao diện tối";
  return (
    <Button variant="ghost" className="w-9 px-0 text-header-muted hover:text-white" aria-label={label} title={label} onClick={toggleTheme}>
      {theme === "dark" ? <Sun aria-hidden="true" /> : <Moon aria-hidden="true" />}
    </Button>
  );
}

// Tên sản phẩm và liên kết về trang đầu. narrow: thanh có nhiều mục (Administrator), nên từ 640px tới dưới
// 1400px chỉ còn biểu tượng. Tên truy cập của liên kết không đổi.
function Brand({ narrow }: { narrow: boolean }) {
  return (
    <Link to="/" className="inline-flex shrink-0 items-center gap-2.5 rounded text-lg font-bold tracking-tight text-white" aria-label="Trang đầu EDR Server">
      <svg aria-hidden="true" width="25" height="29" viewBox="0 0 28 32">
        <path fill="#357bee" d="M14 1 26 5v10q0 10-12 16Q2 25 2 15V5Z" />
        <path fill="#36cbcc" d="M14 1 26 5v10q0 10-12 16Z" />
        <path fill="none" stroke="white" strokeWidth="2.6" d="M8 20V10l12 11V10" />
      </svg>
      <span className={narrow ? "sm:max-[1400px]:hidden" : undefined}>EDR <span className="font-normal text-[#b7d4ff]">EDR</span></span>
    </Link>
  );
}

const menuItemClass = "flex min-h-9 cursor-pointer items-center gap-2.5 rounded-md px-2.5 text-sm outline-none data-highlighted:bg-primary/10 data-highlighted:text-primary";

function AccountMenu({ role }: { role: Role }) {
  const { logout } = useAuth();
  const [pending, setPending] = useState(false);
  const [error, setError] = useState("");

  async function signOut() {
    setError("");
    setPending(true);
    try {
      await logout();
    } catch (error) {
      setError(apiErrorMessage(error));
    } finally {
      setPending(false);
    }
  }

  return <>
    <DropdownMenu.Root modal={false}>
      <DropdownMenu.Trigger
        aria-label={`Tài khoản · ${roleLabels[role]}`}
        aria-busy={pending}
        className="flex min-h-10 cursor-pointer items-center gap-2 rounded-[7px] px-2 font-semibold text-header-muted hover:bg-white/10 hover:text-white"
      >
        <span className="grid size-7 shrink-0 place-items-center rounded-full bg-[#27416c] text-[#d7e7ff]">
          <UserRound aria-hidden="true" size={15} />
        </span>
        {/* Administrator có mười ba mục điều hướng: dưới 1482px, chữ vai trò làm menu rớt xuống dòng hai. Tên truy
            cập của nút và đầu menu vẫn nói vai trò. */}
        <span className={`hidden text-[13px] ${role === "administrator" ? "min-[1500px]:inline" : "sm:inline"}`}>{roleLabels[role]}</span>
        <ChevronDown aria-hidden="true" size={14} />
      </DropdownMenu.Trigger>
      <DropdownMenu.Portal>
        <DropdownMenu.Content align="end" sideOffset={8} collisionPadding={12} className="z-20 w-52 rounded-lg border border-border bg-card p-1.5 text-foreground shadow-lg">
          <DropdownMenu.Label className="px-2.5 pt-1.5 pb-2 text-xs font-semibold text-muted-foreground">
            {roleLabels[role]}
          </DropdownMenu.Label>
          <DropdownMenu.Separator className="mb-1 h-px bg-border" />
          <DropdownMenu.Item asChild className={menuItemClass}>
            <Link to="/change-password"><KeyRound aria-hidden="true" size={16} /> Đổi mật khẩu</Link>
          </DropdownMenu.Item>
          <DropdownMenu.Item onSelect={() => void signOut()} disabled={pending} className={`${menuItemClass} data-disabled:opacity-60`}>
            <LogOut aria-hidden="true" size={16} /> {pending ? "Đang đăng xuất…" : "Đăng xuất"}
          </DropdownMenu.Item>
        </DropdownMenu.Content>
      </DropdownMenu.Portal>
    </DropdownMenu.Root>
    {error && <div className="absolute top-full right-0 z-10 mt-2 w-max max-w-[min(360px,calc(100vw-2rem))] rounded-lg bg-card shadow-md"><FormAlert>{error}</FormAlert></div>}
  </>;
}

const navClass = "flex min-h-11 items-center gap-1 rounded-t-sm px-1.5 text-[13px] font-semibold text-header-muted hover:bg-white/10 hover:text-white aria-[current=page]:bg-white/8 aria-[current=page]:text-white aria-[current=page]:shadow-[inset_0_-3px_#5dacf9] sm:min-h-[62px]";

// Administrator có mười ba mục. Với phông rộng như DejaVu Sans, thanh không icon cần màn rộng 1367px mới đủ một dòng, và
// 1269px khi bỏ thêm chữ EDR EDR (Brand); vì thế khoảng đệm của mục và khoảng cách giữa các mục, giữa các khối phải giữ
// hẹp. Có cả icon lẫn chữ vai trò thì rộng hơn khung trang (1648px), nên không màn nào đủ. Icon chỉ để trang trí nên
// bỏ; dưới 640px thanh vốn nằm nhiều dòng, giữ icon.
const adminNavClass = `${navClass} sm:[&>svg]:hidden`;

export function Header() {
  const { session } = useAuth();
  const role = session && !session.password_change_required ? session.role : null;
  const itemClass = role === "administrator" ? adminNavClass : navClass;

  return (
    <header className="bg-header text-white">
      <div className="layout-width flex min-h-[62px] flex-wrap items-center gap-x-3 sm:gap-x-4">
        <Brand narrow={role === "administrator"} />
        {role && <nav aria-label="Điều hướng chính" className="order-last flex w-full flex-wrap gap-0.5 sm:order-none sm:w-auto">
          <NavLink to="/alerts" className={itemClass}><ShieldAlert aria-hidden="true" size={16} />Cảnh báo</NavLink>
          <NavLink to="/rules" className={itemClass}><ListChecks aria-hidden="true" size={16} />Luật</NavLink>
          <NavLink to="/ioc" className={itemClass}><Fingerprint aria-hidden="true" size={16} />IoC</NavLink>
          <NavLink to="/machines" className={itemClass}><Monitor aria-hidden="true" size={16} />Máy</NavLink>
          <NavLink to="/groups" className={itemClass}><FolderTree aria-hidden="true" size={16} />Nhóm</NavLink>
          <NavLink to="/commands" className={itemClass}><SquareTerminal aria-hidden="true" size={16} />Lệnh</NavLink>
          <NavLink to="/events" className={itemClass}><List aria-hidden="true" size={16} />Sự kiện</NavLink>
          <NavLink to="/collection" className={itemClass}><Activity aria-hidden="true" size={16} />Tình trạng thu thập</NavLink>
          {/* Tình trạng các kết nối ra ngoài; mọi vai trò xem được (06.22 mục 11). */}
          <NavLink to="/integrations" className={itemClass}><Plug aria-hidden="true" size={16} />Tích hợp</NavLink>
          {/* Kho gói cập nhật; mọi vai trò xem được (06.20 mục 12). */}
          <NavLink to="/packages" className={itemClass}><Package aria-hidden="true" size={16} />Gói cập nhật</NavLink>
          {role === "administrator" && adminRoutes.map(({ path, icon: Icon, label }) => Icon && (
            <NavLink key={path} to={path} className={itemClass}><Icon aria-hidden="true" size={16} />{label}</NavLink>
          ))}
        </nav>}
        <div className="relative ml-auto flex min-h-[62px] items-center gap-1">
          <ThemeButton />
          {role && <AccountMenu role={role} />}
        </div>
      </div>
    </header>
  );
}
