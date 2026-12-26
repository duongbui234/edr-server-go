import type { ReactNode } from "react";

// Bảng của một phần chi tiết. label là tên của khung, columns là tiêu đề cột, rows mỗi dòng một khoá và
// các ô theo đúng thứ tự cột. Khung cuộn nhận tiêu điểm để cuộn được bằng bàn phím, vì có bảng rất dài
// (cảnh báo lớn nhất có 1.000 Máy). relative giữ chữ chỉ dành cho trình đọc màn hình nằm trong khung: nó đứng tuyệt đối nên
// không có relative thì nó nới rộng cả trang ở màn hẹp.
export function DetailTable({ label, columns, rows }: { label: string; columns: string[]; rows: { key: string; cells: ReactNode[] }[] }) {
  return <div role="group" aria-label={label} tabIndex={0} className="relative max-h-96 overflow-auto rounded-lg border border-border">
    <table className="w-full min-w-[36rem] text-left text-sm">
      <thead className="sticky top-0 bg-muted text-muted-foreground"><tr>
        {columns.map((column) => <th key={column} scope="col" className="px-3 py-2 text-xs font-semibold">{column}</th>)}
      </tr></thead>
      <tbody>{rows.map(({ key, cells }) => <tr key={key} className="border-t border-border align-top">
        {cells.map((cell, index) => <td key={columns[index]} className="px-3 py-2 wrap-anywhere">{cell}</td>)}
      </tr>)}</tbody>
    </table>
  </div>;
}
