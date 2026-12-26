import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useEffect, useId, useRef, useState, type FormEvent } from "react";
import { ApiError } from "../api";
import { useAuth } from "../auth/auth-provider";
import { FormAlert } from "../components/auth-form";
import { ModalDialog } from "../components/modal-dialog";
import { Button } from "../components/ui/button";
import type { GroupPolicy } from "../groups/contracts";
import { GroupSelect } from "../groups/group-select";
import { scheduleText } from "../groups/tree";
import { useGroupNames } from "../groups/use-group-names";
import { groupTreeKey } from "../groups/use-group-tree";
import { machineHostname, policySourceText } from "./contracts";
import { maxMoves, moveBody, moveErrorMessage, moveOutcome, moveProblem, moveResponseSchema, type MachineToMove, type MovedMachine } from "./move";
import { GroupPolicyError, useGroupPolicy } from "./policy";

// Chỉ Administrator chuyển Máy (machines.move, LLD 9.3 mục 25). Trang ẩn nút với vai trò khác; nơi chặn thật là server.
export function useCanMoveMachines(): boolean {
  return useAuth().session?.role === "administrator";
}

// Hộp thoại chuyển Máy sang nhóm khác (LLD 9.3 mục 22.4 và 26). Gỡ khỏi trang là đóng.
//
// - machines: các Máy đã đánh dấu, chọn sẵn tất cả. Hộp giữ danh sách lúc mở: trang phía sau tự làm mới, mà nhóm gửi
//   kèm phải là nhóm người dùng đang thấy, nếu không server không phát hiện được có người vừa chuyển.
// - onMoved:  nhận kết quả từng Máy ngay khi có; hộp vẫn mở để người dùng đọc.
// - onClose:  người dùng đóng hộp.
export function MoveDialog({ machines: offered, onMoved, onClose }: {
  machines: MachineToMove[];
  onMoved: (items: MovedMachine[]) => void;
  onClose: () => void;
}) {
  const { request } = useAuth();
  const queryClient = useQueryClient();
  const titleID = useId();
  const [machines] = useState(offered);
  const [agentIDs, setAgentIDs] = useState<string[]>(() => machines.map(({ agentID }) => agentID));
  const [target, setTarget] = useState("");
  const names = useGroupNames();

  const send = useMutation({
    mutationFn: async () => moveResponseSchema.parse(await request<unknown>("/machines/move", {
      method: "POST", body: moveBody(target, machines.filter(({ agentID }) => agentIDs.includes(agentID))),
    })).items,
    onSuccess: (items) => {
      onMoved(items);
      // Nhóm và trạng thái policy của Máy vừa đổi, số Máy của các nhóm cũng vậy.
      void queryClient.invalidateQueries({ queryKey: ["machines", "list"] });
      void queryClient.invalidateQueries({ queryKey: ["machines", "detail"] });
      void queryClient.invalidateQueries({ queryKey: groupTreeKey });
    },
    onError: (error) => {
      if (error instanceof ApiError && error.status === 404) void queryClient.invalidateQueries({ queryKey: groupTreeKey });
    },
  });

  return <ModalDialog labelledBy={titleID} busy={send.isPending} onClose={onClose} className="w-[min(92vw,34rem)]">
    <h3 id={titleID} className="text-base font-semibold">Chuyển nhóm</h3>
    {/* Có kết quả rồi thì không còn nút Chuyển: danh sách trong hộp mang nhóm cũ của từng Máy. */}
    {send.isSuccess
      ? <MoveReport machines={machines} items={send.data} target={names.get(target) ?? target} names={names} onClose={onClose} />
      : <MoveForm machines={machines} names={names} agentIDs={agentIDs} target={target} busy={send.isPending} error={send.error}
        onAgents={(next) => { setAgentIDs(next); send.reset(); }} onTarget={(next) => { setTarget(next); send.reset(); }}
        onSubmit={() => send.mutate()} onClose={onClose} />}
  </ModalDialog>;
}

// Phần chọn Máy và nhóm đích.
//
// - agentIDs, target: lựa chọn hiện tại; onAgents và onTarget nhận lựa chọn mới.
// - busy:  đang gửi; khoá mọi ô để nội dung không đổi giữa chừng.
// - error: lỗi của lần gửi vừa rồi, null khi chưa gửi hoặc lựa chọn đã đổi.
function MoveForm({ machines, names, agentIDs, target, busy, error, onAgents, onTarget, onSubmit, onClose }: {
  machines: MachineToMove[];
  names: ReadonlyMap<string, string>;
  agentIDs: string[];
  target: string;
  busy: boolean;
  error: unknown;
  onAgents: (next: string[]) => void;
  onTarget: (next: string) => void;
  onSubmit: () => void;
  onClose: () => void;
}) {
  const problemID = useId();
  const targetID = useId();
  const alert = useRef<HTMLDivElement>(null);
  const policy = useGroupPolicy(target);
  const problem = moveProblem(agentIDs.length);
  // Người dùng phải thấy lịch Máy sẽ theo trước khi chuyển, nên chưa đọc được lịch thì chưa cho gửi.
  const ready = !busy && !problem && policy.data !== undefined;

  // Nút vừa bấm bị khoá trong lúc chờ nên mất tiêu điểm; đưa tiêu điểm tới lời giải thích.
  useEffect(() => {
    if (error) alert.current?.focus();
  }, [error]);

  function submit(event: FormEvent) {
    event.preventDefault();
    if (ready) onSubmit();
  }

  return <form className="mt-4 space-y-4" aria-busy={busy} onSubmit={submit}>
    <fieldset disabled={busy} aria-describedby={problem ? problemID : undefined} className="space-y-2">
      <legend className="text-sm font-semibold">Máy</legend>
      <ul className="max-h-60 overflow-y-auto rounded-[7px] border border-input">
        {machines.map(({ agentID, hostname, groupID }) => <li key={agentID} className="not-first:border-t not-first:border-border">
          <label className="flex cursor-pointer items-start gap-2 px-3 py-2 text-sm">
            <input type="checkbox" className="mt-1" checked={agentIDs.includes(agentID)}
              // Lọc theo danh sách gốc để thứ tự Máy không phụ thuộc thứ tự bấm.
              onChange={(event) => onAgents(machines.map((machine) => machine.agentID)
                .filter((id) => id === agentID ? event.target.checked : agentIDs.includes(id)))} />
            {/* Hai Máy có thể trùng tên, nên kèm ID bản cài. */}
            <span className="min-w-0 wrap-anywhere">{machineHostname(hostname)}
              <span className="block text-xs text-muted-foreground">Đang ở nhóm {names.get(groupID) ?? groupID} · {agentID}</span></span>
          </label>
        </li>)}
      </ul>
      <p aria-live="polite" className="text-sm">Đã chọn {agentIDs.length}/{maxMoves}</p>
      {problem && <p id={problemID} role="alert" className="text-sm text-destructive">{problem}</p>}
    </fieldset>
    <GroupSelect id={targetID} label="Nhóm đích" emptyLabel="Chọn nhóm đích" required disabled={busy} value={target}
      onChange={(event) => onTarget(event.target.value)} />
    {/* Vùng này đứng yên, nên trình đọc màn hình đọc lịch mỗi khi đổi nhóm đích. */}
    <div aria-live="polite" className="text-sm">
      {policy.data ? <TargetSchedule policy={policy.data} /> : <p className="text-muted-foreground">
        {!target ? "Chọn nhóm đích để xem lịch quét Máy sẽ theo." : policy.isFetching ? "Đang đọc lịch của nhóm đích…" : "Chưa có lịch để xem nên chưa chuyển được."}</p>}
    </div>
    <GroupPolicyError policy={policy} />
    <p className="text-sm text-muted-foreground">Sự kiện và cảnh báo cũ vẫn thuộc nhóm cũ.</p>
    {Boolean(error) && <div ref={alert} tabIndex={-1}><FormAlert>{moveErrorMessage(error)}</FormAlert></div>}
    <div className="flex flex-wrap justify-end gap-2">
      <Button variant="outline" disabled={busy} onClick={onClose}>Huỷ</Button>
      <Button type="submit" disabled={!ready}>{busy ? "Đang chuyển…" : error ? "Thử lại" : "Chuyển"}</Button>
    </div>
  </form>;
}

// Lịch Máy sẽ theo sau khi chuyển.
function TargetSchedule({ policy: { effective: { value, source } } }: { policy: GroupPolicy }) {
  return <p className="wrap-anywhere"><span className="font-semibold">Lịch ở nhóm đích:</span> {value === null ? <>{scheduleText(null)}. Máy sẽ không quét theo lịch.</>
    : <>{scheduleText(value)}{value.mode === "off" ? "." : ", theo giờ của từng Máy."} Nguồn: {policySourceText(source)}.</>}</p>;
}

// Kết quả của từng Máy, Máy không chuyển được đứng trước.
//
// - machines: danh sách lúc mở, để lấy tên Máy khi server không trả tên.
// - items:    kết quả từng Máy, theo thứ tự yêu cầu.
// - target:   tên nhóm đích.
function MoveReport({ machines, items, target, names, onClose }: {
  machines: MachineToMove[];
  items: MovedMachine[];
  target: string;
  names: ReadonlyMap<string, string>;
  onClose: () => void;
}) {
  const region = useRef<HTMLDivElement>(null);
  const hostnames = new Map(machines.map(({ agentID, hostname }) => [agentID, hostname]));
  const moved = items.filter(({ result }) => result === "moved");
  const others = items.filter(({ result }) => result !== "moved");
  // Biểu mẫu vừa biến mất cùng nút đang có tiêu điểm.
  useEffect(() => region.current?.focus(), []);

  return <div ref={region} tabIndex={-1} className="mt-4 space-y-4 text-sm outline-none">
    <p role="status">{moved.length > 0 ? `Đã chuyển ${moved.length} Máy sang nhóm ${target}.` : "Không có Máy nào được chuyển."}</p>
    <ul aria-label="Kết quả từng Máy" className="max-h-72 space-y-2 overflow-y-auto">
      {[...others, ...moved].map((item) => <li key={item.agent_id} className="rounded-[7px] border border-border px-3 py-2 wrap-anywhere">
        <span className="font-semibold">{machineHostname(item.hostname || hostnames.get(item.agent_id) || "")}</span>: {moveOutcome(item, names)}.
      </li>)}
    </ul>
    <div className="flex justify-end"><Button onClick={onClose}>Đóng</Button></div>
  </div>;
}
