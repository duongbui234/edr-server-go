import { readFile } from "node:fs/promises";
import { setTimeout as sleep } from "node:timers/promises";

// Bảng địa chỉ IPv6 của máy chạy test. Mỗi dòng một địa chỉ: địa chỉ, số thứ
// tự card, độ dài prefix, phạm vi, cờ (hệ 16), tên card.
const addressTable = "/proc/net/if_inet6";
// Hai cờ của Linux: địa chỉ còn đang kiểm tra trùng, và đã kiểm tra thất bại
// (địa chỉ thất bại giữ cờ đầu mãi mãi nên không chờ nó).
const tentative = 0x40, failed = 0x08;

// checking cho biết trong bảng còn địa chỉ nào đang kiểm tra trùng không.
// table là nội dung của addressTable.
function checking(table: string): boolean {
  return table.trim().split("\n").some((line) => {
    const flags = parseInt(line.trim().split(/\s+/)[4], 16);
    return (flags & tentative) !== 0 && (flags & failed) === 0;
  });
}

// networkSettled chờ mạng của máy chạy test đứng yên sau một lệnh Docker bật
// hoặc dừng container, trước khi test thao tác tiếp trên trang.
//
// Mỗi container có một card mạng ảo trên máy. Khoảng 1,5 giây sau khi
// container chạy, địa chỉ IPv6 của card đó mới được dùng chính thức; lúc đó, và
// lúc card biến mất, Chromium huỷ mọi yêu cầu đang chạy của mọi trang với
// net::ERR_NETWORK_CHANGED. Thao tác đúng lúc ấy thì trang đứng ở /login hoặc
// không gọi API, dù máy chủ vẫn khoẻ.
//
// Mạng đứng yên khi hai lần đọc liền nhau giống hệt và không còn địa chỉ đang
// kiểm tra. Hàm luôn trả về, không báo lỗi: quá 10 giây thì đi tiếp, vì máy có
// thể đang chạy container khác không liên quan. Máy không có bảng này (macOS,
// hoặc Linux tắt IPv6) không gặp hiện tượng trên nên trả về ngay.
export async function networkSettled(): Promise<void> {
  const deadline = Date.now() + 10_000;
  let previous: string | undefined;
  while (Date.now() < deadline) {
    const current = await readFile(addressTable, "utf8").catch(() => undefined);
    if (current === undefined) return;
    if (current === previous && !checking(current)) return;
    previous = current;
    await sleep(250);
  }
}

// changesNetwork cho biết lệnh con của docker compose có bật hoặc dừng
// container không. command là đối số đầu tiên, ví dụ "run", "stop" hay "exec".
export function changesNetwork(command: string): boolean {
  return ["up", "run", "start", "stop", "kill"].includes(command);
}
