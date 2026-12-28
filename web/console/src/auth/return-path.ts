// Đường quay lại sau khi đăng nhập (06.19 mục 23), để liên kết trong email mở đúng cảnh báo cho người chưa đăng nhập.
// Chỉ lưu khi Console được mở từ ngoài mà chưa có phiên, chỉ trong tab (sessionStorage), và không đưa vào URL.
export const returnKey = "edr-console-return";
export const returnLifetime = 10 * 60_000; // 10 phút; cũ hơn thì về danh sách Cảnh báo.

// Phần của Storage mà module này dùng, để test thay được.
export type ReturnStorage = Pick<Storage, "getItem" | "setItem" | "removeItem">;

// Trả path nếu nó là một trang của Console, ngược lại null. origin là window.location.origin. Chỉ nhận đường dẫn bắt
// đầu bằng đúng một "/" và khi ghép với origin vẫn ở origin đó; nhờ vậy giá trị bị sửa không đưa người vừa đăng nhập
// sang trang khác.
export function safeReturnPath(path: unknown, origin: string): string | null {
  if (typeof path !== "string" || !path.startsWith("/") || path.startsWith("//")) return null;
  let url: URL;
  try {
    url = new URL(path, origin);
  } catch {
    return null;
  }
  // Trình duyệt coi "\" như "/" và bỏ ký tự tab, xuống dòng, nên chỉ kiểm chuỗi gốc là không đủ.
  if (url.origin !== origin || url.pathname.startsWith("//")) return null;
  // Trang đầu, trang đăng nhập và trang đổi mật khẩu không phải chỗ để quay lại: người buộc đổi mật khẩu đã được
  // đưa tới trang đó, người không bị buộc thì không nên mở ra đúng trang đó sau khi đăng nhập.
  if (url.pathname === "/" || url.pathname === "/login" || url.pathname === "/change-password") return null;
  return url.pathname + url.search + url.hash;
}

// Lưu đường dẫn đang xin kèm giờ. location là window.location, now tính bằng mili giây.
export function saveReturnPath(storage: ReturnStorage, location: Pick<Location, "origin" | "pathname" | "search" | "hash">, now: number) {
  const path = safeReturnPath(location.pathname + location.search + location.hash, location.origin);
  if (path === null) return;
  try {
    storage.setItem(returnKey, JSON.stringify({ path, at: now }));
  } catch {
    // Trình duyệt chặn bộ nhớ thì đăng nhập xong về danh sách Cảnh báo như thường.
  }
}

// Đọc rồi xoá đường quay lại. Trả null khi không có, đã quá returnLifetime, hỏng, hay không phải trang của Console.
export function takeReturnPath(storage: ReturnStorage, origin: string, now: number): string | null {
  try {
    const stored = storage.getItem(returnKey);
    storage.removeItem(returnKey);
    if (stored === null) return null;
    const { path, at } = JSON.parse(stored) as { path?: unknown; at?: unknown };
    if (typeof at !== "number" || now - at > returnLifetime || now < at) return null;
    return safeReturnPath(path, origin);
  } catch {
    return null;
  }
}

// Quên đường quay lại, dùng khi đăng xuất: người đăng nhập sau trên cùng tab không bị đưa tới trang của người trước.
export function forgetReturnPath(storage: ReturnStorage) {
  try {
    storage.removeItem(returnKey);
  } catch {
    // Không đọc được bộ nhớ thì cũng không có gì để đọc lại về sau.
  }
}

// sessionStorage của tab. Trình duyệt chặn lưu trữ thì ngay việc đọc thuộc tính này cũng ném lỗi, nên trả một kho
// rỗng: chỉ mất việc quay lại đúng trang.
export function tabStorage(): ReturnStorage {
  try {
    return window.sessionStorage;
  } catch {
    return { getItem: () => null, setItem: () => {}, removeItem: () => {} };
  }
}
