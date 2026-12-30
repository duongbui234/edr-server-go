import { TriangleAlert } from "lucide-react";
import { packageWarnings, type Rule } from "./contracts";

// Các nhãn của một luật đến từ gói, dùng chung cho danh sách và chi tiết (06.16 mục 25). Chữ đã đủ nghĩa nên icon ẩn
// với trình đọc màn hình. Không vẽ gì với luật không có nhãn nào.
export function PackageWarnings({ rule }: { rule: Pick<Rule, "package"> }) {
  return packageWarnings(rule).map((label) => <span key={label} className="flex items-center gap-1.5 text-xs font-semibold">
    <TriangleAlert aria-hidden="true" className="size-3.5 shrink-0 text-amber-600" />{label}
  </span>);
}
