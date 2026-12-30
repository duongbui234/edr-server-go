import { ChevronRight } from "lucide-react";
import { useEffect, useMemo, useState } from "react";
import { Link } from "react-router";
import { groupMachinesPath, groupUpgradesPath } from "./machine-links";
import { policyIcons } from "./policy-icons";
import { upgradeTotal } from "./text";
import { ancestors, nestRows, type TreeBranch, type TreeRow } from "./tree";

const number = new Intl.NumberFormat("vi-VN");
const countClass = "inline-flex items-center gap-1 rounded px-1 whitespace-nowrap hover:underline";

// Cây nhóm ở bên trái trang Nhóm, dạng danh sách lồng: trình đọc màn hình đọc được tầng, và mọi liên kết đi được bằng
// phím Tab. Mỗi dòng có tên, dấu policy riêng, số Máy lỗi và chậm nếu có, tiến độ nâng cấp Agent nếu nhánh có đích, tổng
// Máy; các số đều gồm nhóm con.
//
// - rows:       kết quả của flattenTree.
// - selectedID: nhóm đang xem ở bên phải.
// - trialGroups: các nhóm đang dùng để thử bộ nhận diện (06.20 mục 33): nhóm đã chọn và nhóm của bản đang thử.
export function GroupTreeView({ rows, selectedID, trialGroups }: { rows: TreeRow[]; selectedID: string; trialGroups: ReadonlySet<string> }) {
  const [folded, setFolded] = useState<ReadonlySet<string>>(new Set()); // Các nhóm đang thu gọn.
  const branches = useMemo(() => nestRows(rows), [rows]);

  // Vừa mở một nhóm nằm trong nhánh đang thu gọn (ví dụ nhóm mới tạo) thì bung nhánh đó ra. Chỉ khi đổi nhóm: người dùng
  // tự thu gọn nhánh đang xem thì cứ để vậy.
  const above = ancestors(rows, selectedID).map(({ group_id }) => group_id).join();
  useEffect(() => {
    setFolded((current) => new Set([...current].filter((id) => !above.split(",").includes(id))));
  }, [selectedID, above]);

  const branch = ({ row: { node, machines, policy, upgrade }, children }: TreeBranch) => {
    const open = !folded.has(node.group_id);
    const childrenID = `group-children-${node.group_id}`;
    const suffix = <span className="sr-only"> ở {node.name}, gồm nhóm con</span>;
    return <li key={node.group_id}>
      <div className={`flex items-start gap-1 rounded-md py-1 pr-2 ${node.group_id === selectedID ? "bg-primary/10" : "hover:bg-muted"}`}>
        {children.length > 0 ? <button type="button" aria-expanded={open} aria-controls={open ? childrenID : undefined} aria-label={`Nhóm con của ${node.name}`}
          className="grid size-7 shrink-0 cursor-pointer place-items-center rounded text-muted-foreground hover:text-primary"
          onClick={() => {
            const next = new Set(folded);
            if (open) next.add(node.group_id);
            else next.delete(node.group_id);
            setFolded(next);
          }}>
          <ChevronRight aria-hidden="true" className={`size-4 ${open ? "rotate-90" : ""}`} />
        </button> : <span aria-hidden="true" className="size-7 shrink-0" />}
        <div className="flex min-h-7 min-w-0 flex-1 flex-wrap items-center gap-x-2">
          <Link to={`/groups/${node.group_id}`} aria-current={node.group_id === selectedID ? "page" : undefined}
            className="min-w-0 rounded font-semibold wrap-anywhere text-primary hover:underline aria-[current=page]:text-foreground">{node.name}</Link>
          {node.has_own_policy && <span className="rounded border border-border px-1 text-xs whitespace-nowrap text-muted-foreground">Policy riêng</span>}
          {trialGroups.has(node.group_id) && <span className="rounded border border-border px-1 text-xs whitespace-nowrap text-muted-foreground">
            Nhóm thử bộ nhận diện</span>}
          <span className="ml-auto flex flex-wrap items-center justify-end gap-x-1 text-xs">
            {policy.failed > 0 && <Link to={groupMachinesPath(node.group_id, "failed")} className={`${countClass} text-destructive`}>
              <policyIcons.failed aria-hidden="true" className="size-3.5" />{number.format(policy.failed)} lỗi{suffix}</Link>}
            {policy.slow > 0 && <Link to={groupMachinesPath(node.group_id, "slow")} className={countClass}>
              <policyIcons.slow aria-hidden="true" className="size-3.5 text-amber-600" />{number.format(policy.slow)} chậm{suffix}</Link>}
            {upgrade && <span className={`${countClass} text-muted-foreground hover:no-underline`}>
              {number.format(upgrade.on_target)}/{number.format(upgradeTotal(upgrade))} đã lên{suffix}</span>}
            {upgrade && upgrade.failed > 0 && <Link to={groupUpgradesPath(node.group_id, "failed")} className={`${countClass} text-destructive`}>
              <policyIcons.failed aria-hidden="true" className="size-3.5" />{number.format(upgrade.failed)} lỗi nâng cấp{suffix}</Link>}
            <Link to={groupMachinesPath(node.group_id)} className={`${countClass} text-muted-foreground`}>{number.format(machines)} Máy{suffix}</Link>
          </span>
        </div>
      </div>
      {children.length > 0 && open && <ul id={childrenID} className="ml-3.5 border-l border-border pl-1.5">{children.map(branch)}</ul>}
    </li>;
  };
  return <ul className="text-sm">{branches.map(branch)}</ul>;
}
