import { zodResolver } from "@hookform/resolvers/zod";
import { useMutation } from "@tanstack/react-query";
import { useCallback, useEffect, useId, useRef, useState, type ReactNode } from "react";
import { useForm } from "react-hook-form";
import { Link } from "react-router";
import { z } from "zod";
import { ApiError } from "../api";
import { useAuth } from "../auth/auth-provider";
import { FormAlert, FormField } from "../components/auth-form";
import { ModalDialog } from "../components/modal-dialog";
import { Button } from "../components/ui/button";
import { Input } from "../components/ui/input";
import { impactSchema, type GroupNode, type GroupTree } from "./contracts";
import { ImpactDialog } from "./impact-dialog";
import { groupMachinesPath } from "./machine-links";
import { groupErrorMessage, moveImpactText, remainingInGroup, type Remaining } from "./text";
import { moveTargets, type TreeRow } from "./tree";

// Các hộp thoại đổi cây nhóm (LLD 9.3 mục 22, 26): tạo nhóm con, đổi tên, dời, xoá.

const dialogClass = "w-[min(92vw,32rem)] space-y-4 text-sm wrap-anywhere"; // Câu nào cũng có thể mang tên nhóm dài viết liền.
const number = new Intl.NumberFormat("vi-VN");
const isCode = (error: unknown, code: string) => error instanceof ApiError && error.code === code;

const nameForm = z.object({
  // Đếm điểm mã Unicode như server.
  name: z.string().trim().min(1, "Nhập tên nhóm.").refine((name) => [...name].length <= 200, "Tên dài tối đa 200 ký tự."),
});
type NameForm = z.infer<typeof nameForm>;

// Lời báo lỗi trong hộp thoại, tự nhận tiêu điểm: nút vừa bấm bị khoá trong lúc chờ nên tiêu điểm đã mất. error là lỗi
// của lần gửi vừa rồi; lần gửi sau lỗi nữa là đối tượng mới, nên tiêu điểm lại được đưa tới.
function Problem({ error, children }: { error: unknown; children: ReactNode }) {
  const box = useRef<HTMLDivElement>(null);
  useEffect(() => box.current?.focus(), [error]);
  return <div ref={box} tabIndex={-1}><FormAlert>{children}</FormAlert></div>;
}

function Actions({ busy, submit, onClose }: { busy: boolean; submit: string; onClose: () => void }) {
  return <div className="flex flex-wrap justify-end gap-2">
    <Button variant="outline" disabled={busy} onClick={onClose}>Huỷ</Button>
    <Button type="submit" disabled={busy}>{busy ? "Đang gửi…" : submit}</Button>
  </div>;
}

// revision mà người dùng đang nhìn thấy, để gửi lên server phát hiện sửa chồng. Giữ bản lúc mở hộp: cây phía sau tự làm
// mới, nên lấy thẳng bản mới nhất là bỏ qua thay đổi người dùng chưa thấy. Server báo GROUP_CHANGED thì đọc lại cây,
// hộp nói nhóm nay ra sao, và lần gửi sau mới dùng bản mới.
//
// Trả bản đang dùng (seen) và settle, hàm xử lý lỗi của một lần gửi. settle nhận lỗi và phép thử "nhóm đã đúng như vừa
// yêu cầu chưa", trả lỗi để hiện, hoặc null khi đã đúng: lần gửi trước đã xong mà mất câu trả lời thì lần gửi lại cũng
// nhận GROUP_CHANGED, và người dùng không còn gì để làm.
function useSeenGroup(group: GroupNode, onReload: () => Promise<GroupTree | undefined>) {
  const [seen, setSeen] = useState(group);
  const settle = useCallback(async (error: unknown, isDone: (now: GroupNode) => boolean): Promise<unknown> => {
    if (!isCode(error, "GROUP_CHANGED")) return error;
    const now = (await onReload())?.groups.find(({ group_id }) => group_id === group.group_id);
    // Chưa đọc được cây thì chưa biết ai đổi nhóm. Lỗi không phải ApiError được groupErrorMessage nói đúng là chưa biết.
    if (!now) return new Error("Chưa đọc lại được cây nhóm.");
    setSeen(now);
    return isDone(now) ? null : error;
  }, [group.group_id, onReload]);
  return { seen, settle };
}

const createdSchema = z.object({ group_id: z.uuid(), name: z.string() });

// Tạo một nhóm dưới parent. onDone nhận ID và tên nhóm mới.
export function CreateGroupDialog({ parent, onReload, onDone, onClose }: {
  parent: GroupNode;
  onReload: () => Promise<GroupTree | undefined>;
  onDone: (created: { group_id: string; name: string }) => Promise<void>;
  onClose: () => void;
}) {
  const { request } = useAuth();
  // Tên của lần gửi vừa rồi mà không biết server đã tạo nhóm chưa; rỗng khi không có lần nào như vậy.
  const lostName = useRef("");
  const send = useMutation({
    mutationFn: async ({ name }: NameForm) => {
      try {
        return createdSchema.parse(await request<unknown>("/agent-groups", { method: "POST", body: { name, parent_id: parent.group_id } }));
      } catch (error) {
        // Trùng tên ngay sau một lần như vậy thì nhóm trùng có thể là nhóm lần đó đã tạo. Trùng tên từ lần đầu thì luôn
        // là nhóm của người khác.
        if (isCode(error, "GROUP_NAME_CONFLICT") && lostName.current === name) {
          const mine = (await onReload())?.groups.find((node) => node.name === name && node.parent_id === parent.group_id);
          if (mine) return mine;
        }
        lostName.current = error instanceof ApiError && error.status < 500 ? "" : name;
        throw error;
      }
    },
    onSuccess: onDone,
  });
  return <NameDialog title={`Tạo nhóm trong ${parent.name}`} initial="" submit="Tạo nhóm" busy={send.isPending} error={send.error}
    onSend={send.mutate} onClose={onClose}>
    <p className="text-muted-foreground">Nhóm mới theo lịch quét đang có hiệu lực ở {parent.name} cho tới khi đặt lịch riêng.
      Tài khoản giới hạn nhóm chưa thấy nhóm này tới khi được cấp.</p>
  </NameDialog>;
}

// Đổi tên group.
export function RenameGroupDialog({ group, onReload, onDone, onClose }: {
  group: GroupNode;
  onReload: () => Promise<GroupTree | undefined>;
  onDone: (name: string) => Promise<void>;
  onClose: () => void;
}) {
  const { request } = useAuth();
  const { seen, settle } = useSeenGroup(group, onReload);
  const send = useMutation({
    mutationFn: async ({ name }: NameForm) => {
      try {
        await request<unknown>(`/agent-groups/${group.group_id}/rename`, { method: "POST", body: { name, expected_revision: seen.revision } });
      } catch (error) {
        const problem = await settle(error, (now) => now.name === name);
        if (problem) throw problem;
      }
      return name;
    },
    onSuccess: onDone,
  });
  return <NameDialog title="Đổi tên nhóm" initial={group.name} submit="Đổi tên" busy={send.isPending} error={send.error}
    changed={`Nhóm vừa được người khác đổi tên hoặc dời, nay tên là ${seen.name}. Bấm Đổi tên lần nữa để dùng tên bạn đang nhập.`}
    onSend={send.mutate} onClose={onClose}>
    <p className="text-muted-foreground">Sự kiện, cảnh báo, token và lệnh cũ cũng hiện tên mới.</p>
  </NameDialog>;
}

// Hộp có một ô tên. changed là câu thay cho lỗi GROUP_CHANGED; phần đang nhập luôn được giữ.
function NameDialog({ title, initial, submit, busy, error, changed, onSend, onClose, children }: {
  title: string;
  initial: string;
  submit: string;
  busy: boolean;
  error: unknown;
  changed?: string;
  onSend: (form: NameForm) => void;
  onClose: () => void;
  children: ReactNode;
}) {
  const titleID = useId();
  const nameID = useId();
  const { register, handleSubmit, setError, formState: { errors } } = useForm<NameForm>({ resolver: zodResolver(nameForm), defaultValues: { name: initial } });
  const taken = isCode(error, "GROUP_NAME_CONFLICT");
  // Trùng tên là lỗi của chính ô nhập, nên hiện dưới ô và đưa tiêu điểm về đó.
  useEffect(() => {
    if (taken && !busy) setError("name", { message: groupErrorMessage(error) }, { shouldFocus: true });
  }, [taken, busy, error, setError]);
  return <ModalDialog labelledBy={titleID} busy={busy} onClose={onClose} className={dialogClass}>
    <h2 id={titleID} className="text-base font-semibold wrap-anywhere">{title}</h2>
    <form noValidate aria-busy={busy} className="space-y-4" onSubmit={handleSubmit((form) => onSend(form))}>
      <FormField id={nameID} label="Tên nhóm" error={errors.name?.message}>
        <Input id={nameID} autoComplete="off" autoFocus required disabled={busy} aria-invalid={Boolean(errors.name)}
          aria-describedby={errors.name && `${nameID}-error`} {...register("name")} />
      </FormField>
      {children}
      {Boolean(error) && !taken && !busy && <Problem error={error}>{isCode(error, "GROUP_CHANGED") && changed ? changed : groupErrorMessage(error)}</Problem>}
      <Actions busy={busy} submit={submit} onClose={onClose} />
    </form>
  </ModalDialog>;
}

const moveForm = z.object({ parentID: z.string().min(1, "Chọn nhóm cha mới.") });
type MoveForm = z.infer<typeof moveForm>;
const movedSchema = z.object({ impact: impactSchema });

// Dời group cùng cả nhánh: chọn nhóm cha mới, rồi xem ảnh hưởng và xác nhận ở hộp dùng chung. Server từ chối thì quay
// lại bước chọn, kèm lý do.
//
// - rows: cả cây, để mời chọn nhóm cha.
export function MoveGroupDialog({ group, rows, onReload, onDone, onClose }: {
  group: GroupNode;
  rows: TreeRow[];
  onReload: () => Promise<GroupTree | undefined>;
  onDone: (parentName: string) => Promise<void>;
  onClose: () => void;
}) {
  const { request } = useAuth();
  const titleID = useId();
  const parentID = useId();
  const { seen, settle } = useSeenGroup(group, onReload);
  const [target, setTarget] = useState<{ group_id: string; name: string } | null>(null); // Đã chọn xong, đang ở bước xác nhận.
  const [refusal, setRefusal] = useState<unknown>(null);
  const { register, handleSubmit, formState: { errors } } = useForm<MoveForm>({ resolver: zodResolver(moveForm), defaultValues: { parentID: "" } });
  const targets = moveTargets(rows, group.group_id);

  if (target) {
    // Hộp xác nhận ở lại tới khi đọc xong cây, để không báo "chưa được dời" rồi lại báo đã dời.
    const refused = async (error: unknown) => {
      const problem = await settle(error, (now) => now.parent_id === target.group_id);
      if (!problem) return onDone(target.name);
      setTarget(null);
      setRefusal(problem);
    };
    return <ImpactDialog key="confirm" title={`Dời ${group.name} vào dưới ${target.name}?`} submit="Dời nhóm" summary={moveImpactText} onRefused={refused} onClose={onClose}
      send={async (options, signal) => movedSchema.parse(await request<unknown>(`/agent-groups/${group.group_id}/move`, {
        method: "POST", body: { new_parent_id: target.group_id, expected_revision: seen.revision, ...options }, signal,
      }))}
      onDone={() => onDone(target.name)}>
      <p>Các nhóm con đi theo. Dời nhóm không đổi ai được xem gì.</p>
    </ImpactDialog>;
  }
  return <ModalDialog key="choose" labelledBy={titleID} busy={false} onClose={onClose} className={dialogClass}>
    <h2 id={titleID} className="text-base font-semibold wrap-anywhere">Dời nhóm {group.name}</h2>
    {Boolean(refusal) && <Problem error={refusal}>{groupErrorMessage(refusal)}{refusal instanceof ApiError && " Nhóm chưa được dời."}</Problem>}
    <form noValidate className="space-y-4" onSubmit={handleSubmit(({ parentID }) => {
      const found = targets.find(({ row }) => row.node.group_id === parentID);
      if (found) setTarget(found.row.node);
    })}>
      <FormField id={parentID} label="Nhóm cha mới" error={errors.parentID?.message}>
        <select id={parentID} required aria-invalid={Boolean(errors.parentID)} aria-describedby={errors.parentID && `${parentID}-error`}
          className="min-h-10 w-full rounded-[7px] border border-input bg-card px-3 text-sm text-foreground aria-invalid:border-destructive" {...register("parentID")}>
          <option value="">Chọn nhóm</option>
          {/* Thụt lề bằng EM SPACE: trình duyệt bỏ khoảng trắng thường ở đầu option. */}
          {targets.map(({ row: { node, depth }, current }) => <option key={node.group_id} value={node.group_id} disabled={current}>
            {"\u2003".repeat(depth)}{node.name}{current ? " (đang ở đây)" : ""}</option>)}
        </select>
      </FormField>
      <Actions busy={false} submit="Xem ảnh hưởng" onClose={onClose} />
    </form>
  </ModalDialog>;
}

// Hỏi trước khi xoá group. Nhóm chưa trống thì nêu từng thứ còn lại kèm liên kết tới chỗ xử lý.
//
// - firstChild: nhóm con đầu tiên, đích của liên kết "nhóm con".
export function DeleteGroupDialog({ group, firstChild, onReload, onDone, onClose }: {
  group: GroupNode;
  firstChild?: GroupNode;
  onReload: () => Promise<GroupTree | undefined>;
  onDone: () => Promise<void>;
  onClose: () => void;
}) {
  const { request } = useAuth();
  const titleID = useId();
  const { seen, settle } = useSeenGroup(group, onReload);
  const send = useMutation({
    mutationFn: async () => {
      try {
        await request<void>(`/agent-groups/${group.group_id}/delete`, { method: "POST", body: { expected_revision: seen.revision } });
      } catch (error) {
        if (isCode(error, "GROUP_NOT_EMPTY")) await onReload(); // Cây đang hiện có thể thiếu nhóm con vừa tạo.
        throw await settle(error, () => false); // Nhóm còn trong cây nghĩa là chưa xoá.
      }
    },
    onSuccess: onDone,
  });
  const remaining = remainingInGroup(send.error);
  return <ModalDialog labelledBy={titleID} busy={send.isPending} onClose={onClose} className={dialogClass}>
    <h2 id={titleID} className="text-base font-semibold wrap-anywhere">Xoá nhóm {seen.name}?</h2>
    <p>Chỉ xoá được nhóm không còn Máy, nhóm con và token còn hiệu lực. Sự kiện và cảnh báo cũ vẫn hiện “{seen.name} (đã xoá)”.</p>
    {send.isError && !send.isPending && <Problem error={send.error}>{remaining
      ? <RemainingText groupID={group.group_id} remaining={remaining} firstChild={firstChild} onLeave={onClose} />
      : isCode(send.error, "GROUP_CHANGED") ? `Nhóm vừa được người khác đổi tên hoặc dời, nay tên là ${seen.name}. Bấm Xoá nhóm lần nữa nếu vẫn muốn xoá.`
        : groupErrorMessage(send.error)}</Problem>}
    <div className="flex flex-wrap justify-end gap-2">
      <Button variant="outline" disabled={send.isPending} onClick={onClose}>Không xoá</Button>
      <Button disabled={send.isPending} onClick={() => send.mutate()}>{send.isPending ? "Đang xoá…" : "Xoá nhóm"}</Button>
    </div>
  </ModalDialog>;
}

// "Còn 4 Máy, 1 nhóm con và 2 token còn hiệu lực", mỗi phần là một liên kết. onLeave đóng hộp khi đi theo liên kết.
function RemainingText({ groupID, remaining: { machines, children, tokens }, firstChild, onLeave }: {
  groupID: string;
  remaining: Remaining;
  firstChild?: GroupNode;
  onLeave: () => void;
}) {
  const parts = [
    { count: machines, unit: "Máy", to: groupMachinesPath(groupID) },
    { count: children, unit: "nhóm con", to: `/groups/${firstChild?.group_id ?? groupID}` },
    { count: tokens, unit: "token còn hiệu lực", to: "/enrollment-tokens" },
  ].filter(({ count }) => count > 0);
  return <p>Còn {parts.map(({ count, unit, to }, index) => <span key={unit}>
    {index === 0 ? "" : index === parts.length - 1 ? " và " : ", "}
    <Link to={to} onClick={onLeave} className="font-semibold underline">{number.format(count)} {unit}</Link>
  </span>)}.</p>;
}
