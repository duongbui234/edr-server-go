import { NavLink } from "react-router";

const tabClass = "border-b-2 border-transparent px-0.5 pb-2.5 text-sm font-semibold aria-[current=page]:border-primary aria-[current=page]:text-primary";

// Hai thẻ của trang Luật (06.16 mục 25). Mỗi thẻ là một đường dẫn riêng nên dùng liên kết, không dùng role="tab": mở được
// ở tab mới và nút Quay lại của trình duyệt chạy đúng. NavLink tự ghi aria-current="page" cho thẻ đang mở.
export function RuleTabs() {
  return <nav aria-label="Thẻ của trang Luật" className="flex gap-4 border-b border-border">
    {/* end: không coi /rules/packages là đang ở thẻ Luật. */}
    <NavLink to="/rules" end className={tabClass}>Luật</NavLink>
    {/* Trang xem trước nằm dưới đường dẫn này, nên thẻ vẫn được đánh dấu. */}
    <NavLink to="/rules/packages" className={tabClass}>Gói luật</NavLink>
  </nav>;
}
