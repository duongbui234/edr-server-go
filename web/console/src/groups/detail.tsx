import { FolderInput, Pencil, Plus, Trash2, TriangleAlert } from "lucide-react";
import { useCallback, useId, useRef, useState } from "react";
import { Link, useNavigate } from "react-router";
import { showsOldData } from "../alerts/contracts";
import { ChangedNotice } from "../alerts/status";
import { ApiError, apiErrorMessage } from "../api";
import { FormAlert } from "../components/auth-form";
import { Button } from "../components/ui/button";
import { AgentVersionSection } from "./agent-version";
import { listSections, policyStateLabels, rootGroupID, type GroupTree, type PolicyState } from "./contracts";
import { PolicyHistory } from "./history";
import { overLimitText } from "./list-policy";
import { groupMachinesPath } from "./machine-links";
import { DeleteGroupDialog, MoveGroupDialog, RenameGroupDialog } from "./manage";
import { policyIcons } from "./policy-icons";
import { PolicyListSection } from "./policy-list";
import { ScheduleSection } from "./schedule";
import { ancestors, type TreeRow } from "./tree";
import { useGroupPolicy } from "./use-group-policy";

const number = new Intl.NumberFormat("vi-VN");
const stateColors: Readonly<Record<PolicyState, string>> = {
  applied: "text-emerald-600",
  pending: "text-muted-foreground",
  failed: "text-destructive",
  unsupported: "text-amber-600",
};

// Lời báo của một thao tác, gắn với nhóm mà nó nói tới: sang nhóm khác thì thôi hiện. moved: thao tác đã đưa người dùng
// sang nhóm này (tạo, xoá), nên tiêu điểm ở tên nhóm chứ không ở lời báo.
export type GroupNotice = { groupID: string; text: string; moved?: boolean };

// Một con số dẫn sang trang Máy đã lọc đúng nhóm và trạng thái. Bằng 0 thì không có gì để mở.
//
// - context: phần chỉ trình đọc màn hình nghe, để phân biệt các liên kết.
function CountLink({ groupID, state, count, context }: { groupID: string; state: PolicyState | "slow"; count: number; context: string }) {
  if (count === 0) return <span>0</span>;
  return <Link to={groupMachinesPath(groupID, state)} className="text-primary underline">{number.format(count)}<span className="sr-only"> {context}</span></Link>;
}

// Bên phải trang Nhóm: tên và nút thao tác, tình trạng áp dụng, ba mục policy, phiên bản Agent đích, lịch sử (LLD 9.3
// mục 26, LLD 9.4 mục 10, 06.21 mục 15).
//
// - row:       nhóm đang xem, số liệu đã gồm nhóm con.
// - rows:      cả cây, để biết nhóm phía trên và mời chọn khi dời.
// - canEdit:   người xem sửa được cây và policy.
// - headingID: id của tiêu đề. Trang đặt là tiêu đề chính khi địa chỉ có nhóm, để mở nhóm khác thì tiêu điểm tới đây.
// - notice, onNotice: lời báo của thao tác vừa xong. Trang giữ, vì tạo và xoá nhóm chuyển sang nhóm khác.
// - onCreate:  mở hộp tạo nhóm con; trang giữ hộp, vì cây trống cũng có nút tạo.
// - onRefresh: đọc lại cây và policy, trả cây vừa đọc như useRefreshGroups.
// - onSaved:   vừa đổi policy; đọc lại và hỏi nhanh hơn một lúc.
// - onEditing: như SectionProps.
export function GroupDetail({ row, rows, canEdit, headingID, notice, onNotice, onCreate, onRefresh, onSaved, onEditing }: {
  row: TreeRow;
  rows: TreeRow[];
  canEdit: boolean;
  headingID?: string;
  notice: GroupNotice | null;
  onNotice: (notice: GroupNotice | null) => void;
  onCreate: () => void;
  onRefresh: () => Promise<GroupTree | undefined>;
  onSaved: () => Promise<void>;
  onEditing: (label: string, editing: boolean) => void;
}) {
  const { node, machines, policy: counts } = row;
  const navigate = useNavigate();
  const statusID = useId();
  const title = useRef<HTMLHeadingElement>(null);
  const [dialog, setDialog] = useState<"rename" | "move" | "delete" | null>(null);
  const policy = useGroupPolicy(node.group_id);
  const shown = showsOldData(policy.error) ? policy.data : undefined;
  const { refetch } = policy;
  // Đọc lỗi thì data vẫn là bản cũ. Trả undefined, để nơi nhận không coi bản cũ là bản mới nhất.
  const reload = useCallback(async () => {
    const { data, isError } = await refetch();
    return isError ? undefined : data;
  }, [refetch]);
  const above = ancestors(rows, node.group_id).reverse();
  const children = rows.filter((other) => other.node.parent_id === node.group_id).map((other) => other.node);
  const isRoot = node.group_id === rootGroupID;
  const sectionProps = { groupID: node.group_id, name: node.name, canEdit, onReload: reload, onSaved, onEditing };
  const close = () => setDialog(null);
  const open = (next: typeof dialog) => {
    onNotice(null);
    setDialog(next);
  };

  return <div className="space-y-4">
    <div className="space-y-2">
      {above.length > 0 && <nav aria-label="Nhóm phía trên" className="flex flex-wrap gap-x-1.5 text-sm text-muted-foreground">
        {above.map((group) => <span key={group.group_id} className="wrap-anywhere">
          <Link to={`/groups/${group.group_id}`} className="text-primary underline">{group.name}</Link> /</span>)}
      </nav>}
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="min-w-0">
          <h2 ref={title} id={headingID} tabIndex={-1} className="text-xl font-bold wrap-anywhere outline-none">{node.name}</h2>
          <p className="text-sm text-muted-foreground">{number.format(machines)} Máy gồm nhóm con, {number.format(node.machines)} Máy nằm thẳng trong nhóm.</p>
        </div>
        {canEdit && <div className="flex flex-wrap gap-2">
          <Button variant="outline" onClick={onCreate}><Plus aria-hidden="true" />Tạo nhóm con</Button>
          {!isRoot && <>
            <Button variant="outline" onClick={() => open("rename")}><Pencil aria-hidden="true" />Đổi tên</Button>
            <Button variant="outline" onClick={() => open("move")}><FolderInput aria-hidden="true" />Dời</Button>
            <Button variant="outline" onClick={() => open("delete")}><Trash2 aria-hidden="true" />Xoá</Button>
          </>}
        </div>}
      </div>
    </div>
    {notice?.groupID === node.group_id && <ChangedNotice notice={notice} keepFocus={notice.moved} />}

    <section aria-labelledby={statusID} className="space-y-3 rounded-lg border border-border bg-card p-4">
      <h3 id={statusID} className="font-bold">Tình trạng áp dụng <span className="text-sm font-normal text-muted-foreground">gồm nhóm con</span></h3>
      <dl className="grid grid-cols-2 gap-3 sm:grid-cols-4">
        {(Object.keys(policyStateLabels) as PolicyState[]).map((state) => {
          const Icon = policyIcons[state];
          return <div key={state}>
            <dt className="flex items-center gap-1.5 text-sm"><Icon aria-hidden="true" className={`size-4 shrink-0 ${stateColors[state]}`} />{policyStateLabels[state]}</dt>
            <dd className="mt-0.5 text-lg font-semibold tabular-nums">
              <CountLink groupID={node.group_id} state={state} count={counts[state]} context={`Máy ${policyStateLabels[state].toLocaleLowerCase("vi")}`} />
              {state === "pending" && counts.slow > 0 && <span className="ml-2 text-sm font-normal">
                trong đó <CountLink groupID={node.group_id} state="slow" count={counts.slow} context="Máy" /> chậm</span>}
            </dd>
          </div>;
        })}
      </dl>
    </section>

    {policy.isError && <div className="space-y-2">
      <FormAlert>{policyReadError(policy.error)}{shown ? " Policy bên dưới là lần đọc trước." : ""}</FormAlert>
      <Button variant="outline" onClick={() => {
        title.current?.focus({ preventScroll: true }); // Nút này biến mất khi đọc được.
        void refetch();
      }}>Thử lại policy</Button>
    </div>}
    {!shown && !policy.isError && <p role="status">Đang tải policy…</p>}
    {shown && <>
      <ScheduleSection {...sectionProps} policy={shown} />
      {shown.lists_over_limit && <p className="flex items-start gap-2 rounded-lg border border-amber-600/40 bg-amber-500/10 px-3 py-2.5 text-sm">
        <TriangleAlert aria-hidden="true" className="mt-0.5 size-4 shrink-0 text-amber-600" />{overLimitText(shown)}</p>}
      {listSections.map((section) => <PolicyListSection key={section} section={section} {...sectionProps} policy={shown} />)}
      <AgentVersionSection {...sectionProps} policy={shown} upgrade={row.upgrade} />
      <PolicyHistory groupID={node.group_id} policy={shown} canEdit={canEdit} onReload={reload} onSaved={onSaved} />
    </>}

    {dialog === "rename" && <RenameGroupDialog group={node} onReload={onRefresh} onClose={close} onDone={async (name) => {
      await onRefresh();
      onNotice({ groupID: node.group_id, text: `Đã đổi tên nhóm thành ${name}.` });
      close();
    }} />}
    {dialog === "move" && <MoveGroupDialog group={node} rows={rows} onReload={onRefresh} onClose={close} onDone={async (parent) => {
      await onSaved(); // Dời nhóm có thể đổi policy của cả nhánh.
      onNotice({ groupID: node.group_id, text: `Đã dời nhóm vào dưới ${parent}.` });
      close();
    }} />}
    {dialog === "delete" && <DeleteGroupDialog group={node} firstChild={children[0]} onReload={onRefresh} onClose={close} onDone={async () => {
      // Rời nhóm trước rồi mới đọc lại cây, nếu không trang hỏi policy của nhóm vừa xoá và báo không tìm thấy.
      onNotice({ groupID: node.parent_id ?? rootGroupID, text: `Đã xoá nhóm ${node.name}.`, moved: true });
      void navigate(`/groups/${node.parent_id ?? rootGroupID}`);
      await onRefresh();
    }} />}
  </div>;
}

function policyReadError(error: unknown): string {
  if (error instanceof ApiError && error.status === 404) return "Nhóm không còn. Có thể nhóm vừa bị xoá.";
  if (error instanceof ApiError && error.status === 403) return "Bạn không có quyền xem policy của nhóm này.";
  return `Chưa đọc được policy của nhóm. ${apiErrorMessage(error)}`;
}
