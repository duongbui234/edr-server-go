import { useState } from "react";
import { Link } from "react-router";
import { Button } from "../components/ui/button";
import { countsCSV, type EventCounts } from "./contracts";

// Bảng đếm của câu "stats count by" (LLD 9.9 mục 6, 11). counts là phản hồi của lượt đếm; params là câu và bộ
// lọc của lượt đó, để mở một nhóm thì danh sách giữ đúng điều kiện đã đếm.
export function CountTable({ counts, params }: { counts: EventCounts; params: URLSearchParams }) {
  const [copied, setCopied] = useState("");
  // Địa chỉ của danh sách sự kiện thuộc một nhóm. value null là nhóm không có trường được đếm.
  function groupPath(value: string | null) {
    const next = new URLSearchParams(params);
    // Đúng khoảng đã đếm: để trống thì server tính lại 24 giờ từ lúc bấm, và số sự kiện của
    // danh sách lệch với số trong bảng.
    next.set("from", counts.from);
    next.set("to", counts.to);
    next.set("group_field", counts.field);
    if (value !== null) next.set("group_value", value);
    return { pathname: "/events", search: next.toString() };
  }
  async function copy() {
    try {
      await navigator.clipboard.writeText(countsCSV(counts));
      setCopied(`Đã chép ${counts.items.length} dòng.`);
    } catch {
      setCopied("Trình duyệt không cho chép vào bộ nhớ tạm.");
    }
  }
  const number = (value: number) => value.toLocaleString("vi-VN");

  return <div className="space-y-2">
    <p role="status" className="text-sm">
      {number(counts.total_events)} sự kiện khớp, {number(counts.total_groups)} nhóm.
      {counts.total_groups > counts.items.length && ` Chỉ hiện ${number(counts.items.length)} nhóm nhiều nhất.`}
    </p>
    {counts.missing > 0 && <p className="text-sm">
      <Link className="text-primary underline" to={groupPath(null)}>{number(counts.missing)} sự kiện không có {counts.field}</Link>
    </p>}
    {counts.items.length === 0 ? <p className="text-sm">Không có nhóm nào phù hợp.</p> : <>
      <div role="region" aria-label="Bảng đếm" tabIndex={0} className="max-h-[60dvh] overflow-auto rounded-lg border border-border bg-card">
        <table className="w-full text-left text-sm">
          <caption className="sr-only">Số sự kiện theo {counts.field}</caption>
          <thead className="bg-muted text-muted-foreground">
            <tr>
              <th scope="col" className="px-3 py-3 text-xs font-semibold">{counts.field}</th>
              <th scope="col" className="px-3 py-3 text-right text-xs font-semibold">Số sự kiện</th>
            </tr>
          </thead>
          <tbody>
            {counts.items.map((item) => <tr key={item.value} className="border-t border-border align-top">
              <td className="px-3 py-2.5 wrap-anywhere"><Link className="text-primary underline" to={groupPath(item.value)}>{item.value || "(rỗng)"}</Link></td>
              <td className="px-3 py-2.5 text-right tabular-nums">{number(item.count)}</td>
            </tr>)}
          </tbody>
        </table>
      </div>
      <div className="flex flex-wrap items-center gap-2">
        <Button variant="outline" onClick={() => void copy()}>Sao chép CSV</Button>
        <p role="status" className="text-sm">{copied}</p>
      </div>
    </>}
  </div>;
}
