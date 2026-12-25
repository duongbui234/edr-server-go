import type { ListSection, ListSetting, PolicyEntry } from "./contracts";
import { kindLabels, listChanges, listLabels, sameList } from "./list-policy";
import { lowerFirst } from "./ref-name";

const number = new Intl.NumberFormat("vi-VN");

// Mục thêm, bớt, đổi cách viết và đổi ghi chú giữa hai bản của một danh sách, dùng cho hộp xác nhận và lịch sử (LLD 9.4 mục 10). Khung cuộn
// nhận tiêu điểm để cuộn được bằng bàn phím, vì một lần lưu có thể đổi tới 500 mục.
export function ListChangesView({ section, before, after }: { section: ListSection; before: ListSetting; after: ListSetting }) {
  const { added, removed, respelled, renoted, lock } = listChanges(before, after);
  const parts: [string, PolicyEntry[]][] = [["Thêm", added], ["Bớt", removed], ["Đổi cách viết", respelled], ["Đổi ghi chú", renoted]];
  if (!lock && parts.every(([, entries]) => entries.length === 0)) return <p>{sameList(before, after) ? "Không đổi." : "Chỉ đổi thứ tự các mục."}</p>;
  return <div role="group" aria-label={`Thay đổi ở ${lowerFirst(listLabels[section])}`} tabIndex={0} className="max-h-60 space-y-2 overflow-y-auto">
    {parts.map(([verb, entries]) => entries.length > 0 && <div key={verb}>
      <p className="font-semibold">{verb} {number.format(entries.length)} mục</p>
      <EntryList entries={entries} />
    </div>)}
    {lock && <p className="font-semibold">{lock === "locked" ? "Khoá cho các nhóm bên dưới" : "Mở khoá cho các nhóm bên dưới"}</p>}
  </div>;
}

// Các mục viết gọn, mỗi mục một dòng.
export function EntryList({ entries }: { entries: readonly PolicyEntry[] }) {
  return <ul className="list-disc pl-5">
    {entries.map(({ kind, value, note }) => <li key={`${kind}:${value}`} className="wrap-anywhere">
      {kindLabels[kind]} <code>{value}</code> <span className="text-muted-foreground">({note})</span>
    </li>)}
  </ul>;
}
