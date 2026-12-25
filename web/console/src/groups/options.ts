// Các lựa chọn của ô chọn nhóm, tính thuần từ cây nhóm.
import type { GroupNode, GroupTree } from "./contracts";
import { flattenTree } from "./tree";

export type GroupOption = {
  id: string;
  text: string; // Chữ hiện trong danh sách, đã thụt lề.
  name: string; // Tên cho trình đọc màn hình: nó không đọc phần thụt lề nên phải nói ra nhóm cha.
};

// Ô <select> bỏ khoảng trắng thường ở đầu dòng, nên thụt bằng EM SPACE. Không dùng khoảng trắng không ngắt: lúc ô đóng,
// Chrome bỏ EM SPACE nên tên thẳng hàng với các ô khác, còn khoảng trắng không ngắt thì vẫn đẩy tên lệch vào. Gõ chữ để
// tìm trong danh sách vẫn chạy, vì trình duyệt bỏ qua ký tự trắng ở đầu.
const indent = "\u2003";

// treeOptions xếp các nhóm đang dùng theo cây: cha rồi tới con.
export function treeOptions(groups: readonly GroupNode[]): GroupOption[] {
  const names = new Map(groups.map((group) => [group.group_id, group.name]));
  return flattenTree(groups).map(({ node, depth }) => {
    // Nhóm cha ngoài phạm vi người xem thì không có trong cây, và ở đây cũng không nhắc tới.
    const parent = node.parent_id === null ? undefined : names.get(node.parent_id);
    return { id: node.group_id, text: indent.repeat(depth) + node.name, name: parent ? `${node.name}, thuộc ${parent}` : node.name };
  });
}

const dateFormat = new Intl.DateTimeFormat("vi-VN");

// deletedOptions liệt kê nhóm đã xoá theo tên. Tên dùng lại được sau khi xoá (Đ15), nên hai nhóm đã xoá có thể trùng
// tên; khi đó thêm ngày xoá, theo giờ của trình duyệt, để người dùng biết đang chọn nhóm nào.
export function deletedOptions(deleted: GroupTree["deleted"]): GroupOption[] {
  const count = new Map<string, number>();
  for (const { name } of deleted) count.set(name, (count.get(name) ?? 0) + 1);
  return [...deleted]
    .sort((a, b) => a.name.localeCompare(b.name, "vi") || Date.parse(b.deleted_at) - Date.parse(a.deleted_at))
    .map(({ group_id, name, deleted_at }) => {
      const text = `${name} (đã xoá${count.get(name)! > 1 ? ` ${dateFormat.format(new Date(deleted_at))}` : ""})`;
      return { id: group_id, text, name: text };
    });
}
