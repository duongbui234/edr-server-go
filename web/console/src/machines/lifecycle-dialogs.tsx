import { zodResolver } from "@hookform/resolvers/zod";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Copy } from "lucide-react";
import { useEffect, useId, useRef, useState, type ReactNode } from "react";
import { useForm } from "react-hook-form";
import { z } from "zod";
import { apiErrorMessage } from "../api";
import { useAuth } from "../auth/auth-provider";
import { machineName } from "../commands/contracts";
import { TTLField } from "../commands/ttl-field";
import { FormAlert, FormField } from "../components/auth-form";
import { ModalDialog } from "../components/modal-dialog";
import { Button } from "../components/ui/button";
import { Input } from "../components/ui/input";
import { shortMoment } from "./contracts";
import {
  codeTTLChoices, defaultCodeTTL, doubtText, isFinalRefusal, issuedSchema, lifecycleErrorMessage, lifecycleReason, pendingRequestsText, quarantineWarning,
  rotatedSchema, rotateWarnings, unenrolledNotice, unenrolledSchema, unenrollWarnings, type IssuedCode, type LifecycleAction,
} from "./lifecycle";
import type { LifecycleNotice, LifecycleTarget } from "./uninstall";

// Ba hộp thoại của mục Huỷ đăng ký và gỡ (LLD 9.7 mục 10). Trang giữ hộp; gỡ khỏi trang là đóng. Lỗi thì hộp ở lại với chữ đã gõ.

const dialogClass = "w-[min(92vw,32rem)] space-y-4 text-sm wrap-anywhere";
const reasonForm = z.object({ reason: lifecycleReason });
const agentPath = ({ machineID, installation }: LifecycleTarget): `/${string}` => `/machines/${machineID}/agents/${installation.agent_id}`;

// Mở đúng hộp của thao tác trong target.
//
// - onDone:   huỷ đăng ký hoặc cấp lại xong; nhận lời báo cho trang. Lấy mã thì hộp tự hiện mã và ở lại.
// - onReview: người dùng bấm xem yêu cầu cài lại đang chờ của Máy.
// - onClose:  người dùng đóng hộp.
export function LifecycleDialog({ target, onDone, onReview, onClose }: {
  target: LifecycleTarget;
  onDone: (notice: LifecycleNotice) => void;
  onReview: () => void;
  onClose: () => void;
}) {
  switch (target.action) {
    case "unenroll": return <UnenrollDialog target={target} onDone={onDone} onReview={onReview} onClose={onClose} />;
    case "issue": return <IssueCodeDialog target={target} onClose={onClose} />;
    case "rotate": return <RotateSecretDialog target={target} onDone={onDone} onClose={onClose} />;
  }
}

// Đọc lại những phần của trang Máy mà thao tác vừa làm đổi. Không đọc lại "Lần ghi kho cuối": mỗi lần đọc nó tốn một truy vấn kho.
function useRefresh() {
  const client = useQueryClient();
  return (...views: ("list" | "detail" | "commands")[]) => {
    for (const view of views) void client.invalidateQueries({ queryKey: ["machines", view] });
  };
}

// Biểu mẫu chung của ba hộp: ô lý do, lời báo lỗi và hai nút. children là phần riêng của từng hộp, đứng trước ô lý do.
//
// - action, error: thao tác và lỗi của lần gửi vừa rồi; error null khi chưa gửi.
// - submit, busyText: chữ trên nút gửi, và chữ của nó trong lúc gửi.
// - extra: ô nhập riêng đứng sau ô lý do.
// - onSend: nhận lý do đã kiểm và cắt khoảng trắng.
function LifecycleForm({ action, busy, error, submit, busyText, extra, onSend, onClose, children }: {
  action: LifecycleAction;
  busy: boolean;
  error: unknown;
  submit: string;
  busyText: string;
  extra?: ReactNode;
  onSend: (reason: string) => void;
  onClose: () => void;
  children: ReactNode;
}) {
  const reasonID = useId();
  const alert = useRef<HTMLDivElement>(null);
  const { register, handleSubmit, formState: { errors } } = useForm({ resolver: zodResolver(reasonForm), defaultValues: { reason: "" } });
  const refused = isFinalRefusal(error);
  // Bấm hai lần thật nhanh thì lần sau tới trước khi nút kịp khoá. Với Lấy mã, mỗi yêu cầu là thêm một mã có hiệu lực.
  const sending = useRef(false);
  useEffect(() => {
    if (!busy) sending.current = false;
  }, [busy]);
  // Nút vừa bấm bị khoá trong lúc chờ nên mất tiêu điểm; đưa tiêu điểm tới lời giải thích.
  useEffect(() => {
    if (error) alert.current?.focus();
  }, [error]);
  return <form noValidate className="space-y-4" aria-busy={busy} onSubmit={handleSubmit(({ reason }) => {
    if (sending.current || refused) return;
    sending.current = true;
    onSend(reason);
  })}>
    {children}
    <FormField id={reasonID} label="Lý do" error={errors.reason?.message}>
      {/* readOnly thay cho disabled: chữ đã gõ còn nguyên và ô không mất tiêu điểm trong lúc gửi. */}
      <Input id={reasonID} autoComplete="off" readOnly={busy} aria-required="true" {...register("reason")} aria-invalid={Boolean(errors.reason)}
        aria-describedby={errors.reason ? `${reasonID}-error` : `${reasonID}-hint`} />
      <p id={`${reasonID}-hint`} className="text-muted-foreground">Lý do vào nhật ký kiểm toán và hiện trên trang Máy cho mọi vai trò.</p>
    </FormField>
    {extra}
    {Boolean(error) && <div ref={alert} tabIndex={-1}><FormAlert>{lifecycleErrorMessage(error, action)}</FormAlert></div>}
    <div className="flex flex-wrap justify-end gap-2">
      <Button variant="outline" disabled={busy} onClick={onClose}>{refused ? "Đóng" : "Thôi"}</Button>
      {!refused && <Button type="submit" disabled={busy}>{busy ? busyText : error ? "Thử lại" : submit}</Button>}
    </div>
  </form>;
}

// Các câu người dùng phải đọc trước khi bấm. id để trình đọc màn hình đọc chúng ngay khi hộp mở.
function Warnings({ id, items }: { id: string; items: (string | null)[] }) {
  return <div id={id} className="space-y-2">{items.map((item) => item && <p key={item}>{item}</p>)}</div>;
}

// Yêu cầu cài lại đang chờ duyệt, đọc từ GET /enrollment-requests; ở đây chỉ cần biết có bao nhiêu.
const pendingSchema = z.object({ items: z.array(z.object({ request_id: z.uuid() })) });

function UnenrollDialog({ target, onDone, onReview, onClose }: {
  target: LifecycleTarget;
  onDone: (notice: LifecycleNotice) => void;
  onReview: () => void;
  onClose: () => void;
}) {
  const { request } = useAuth();
  const refresh = useRefresh();
  const titleID = useId();
  const warningsID = useId();
  const { machineID, hostname, installation } = target;
  const name = machineName(hostname);
  const pending = useQuery({
    queryKey: ["machines", "pending-requests", machineID],
    queryFn: async ({ signal }) => pendingSchema.parse(
      await request<unknown>(`/enrollment-requests?${new URLSearchParams({ machine_id: machineID })}`, { signal })).items.length,
  });
  const send = useMutation({
    mutationFn: async (reason: string) => unenrolledSchema.parse(await request<unknown>(`${agentPath(target)}/unenroll`, { method: "POST", body: { reason } })),
    onSuccess: (result) => {
      onDone({ agentID: installation.agent_id, text: unenrolledNotice(result, name, new Date()) });
      refresh("list", "detail", "commands"); // Lệnh đang chờ của Agent vừa bị huỷ theo.
    },
    onError: (error) => { if (isFinalRefusal(error)) refresh("detail"); }, // Bị từ chối nghĩa là trang đang hiện đã cũ.
  });
  return <ModalDialog labelledBy={titleID} describedBy={warningsID} busy={send.isPending} onClose={onClose} className={dialogClass}>
    <h3 id={titleID} className="text-base font-semibold">Huỷ đăng ký {name}?</h3>
    <LifecycleForm action="unenroll" busy={send.isPending} error={send.error} submit="Huỷ đăng ký" busyText="Đang huỷ đăng ký…"
      onSend={(reason) => send.mutate(reason)} onClose={onClose}>
      <Warnings id={warningsID} items={unenrollWarnings(name, installation.uninstall?.code_availability)} />
      {/* Vùng này đứng yên để trình đọc màn hình đọc cảnh báo khi câu trả lời tới sau lúc hộp đã mở. */}
      <div role="status" className="space-y-1 font-semibold empty:hidden">
        {pending.isPending ? <p>Đang kiểm yêu cầu cài lại của Máy này…</p> : pending.data ? <p>{pendingRequestsText(pending.data)}</p> : pending.isError
          ? <p>Chưa đọc được yêu cầu cài lại của Máy này, nên chưa biết có bản cài nào đang chờ duyệt. {apiErrorMessage(pending.error)}</p> : null}
      </div>
      {Boolean(pending.data) && <Button variant="outline" disabled={send.isPending} onClick={onReview}>Xem yêu cầu cài lại</Button>}
    </LifecycleForm>
  </ModalDialog>;
}

// Lấy mã gỡ rồi hiện mã đúng một lần. Mã chỉ nằm trong state của hộp này: hàm gửi không trả nó về cho react-query, và gỡ hộp khỏi
// trang là mất.
function IssueCodeDialog({ target, onClose }: { target: LifecycleTarget; onClose: () => void }) {
  const { request } = useAuth();
  const refresh = useRefresh();
  const titleID = useId();
  const warningsID = useId();
  const [ttlSeconds, setTTL] = useState(defaultCodeTTL);
  const [issued, setIssued] = useState<IssuedCode | null>(null);
  const { hostname, installation: { uninstall } } = target;
  const name = machineName(hostname);
  const now = new Date();
  const send = useMutation({
    mutationFn: async (reason: string): Promise<void> => {
      setIssued(issuedSchema.parse(await request<unknown>(`${agentPath(target)}/uninstall-codes`, {
        method: "POST", body: { reason, expires_in_seconds: ttlSeconds } })));
    },
    onSuccess: () => refresh("detail"),
    onError: (error) => { if (isFinalRefusal(error)) refresh("detail"); },
  });
  return <ModalDialog labelledBy={titleID} describedBy={issued ? undefined : warningsID} busy={send.isPending} onClose={onClose} className={dialogClass}>
    <h3 id={titleID} className="text-base font-semibold">Lấy mã gỡ cho {name}</h3>
    {issued ? <IssuedResult issued={issued} name={name} replacing={Boolean(uninstall?.rotation)} onClose={onClose} /> : <LifecycleForm action="issue" busy={send.isPending} error={send.error}
      submit="Lấy mã" busyText="Đang lấy mã…" onSend={(reason) => send.mutate(reason)} onClose={onClose}
      extra={<TTLField label="Hạn của mã" choices={codeTTLChoices} value={ttlSeconds} disabled={send.isPending} onChange={setTTL}
        hint="Tính theo giờ của Máy. Quá hạn thì lấy mã mới." />}>
      <Warnings id={warningsID} items={[
        `Người ở tại Máy gõ mã này để gỡ Agent khỏi ${name}, kể cả khi không có mạng.`,
        uninstall && quarantineWarning(name, uninstall),
        uninstall?.rotation ? `${name} đang chờ nhận bí mật mới. Mã này hết dùng được khi Máy nhận xong.` : null,
        uninstall?.secret_doubtful_since ? doubtText(name, uninstall.secret_doubtful_since, now) : null,
      ]} />
    </LifecycleForm>}
  </ModalDialog>;
}

// Mã vừa cấp, đủ lớn để đọc qua điện thoại.
// replacing: Máy đang chờ nhận bí mật mới, nên mã có thể hết dùng được trước giờ hết hạn.
function IssuedResult({ issued: { code, expires_at }, name, replacing, onClose }: { issued: IssuedCode; name: string; replacing: boolean; onClose: () => void }) {
  const region = useRef<HTMLDivElement>(null);
  const [copied, setCopied] = useState("");
  // Biểu mẫu vừa biến mất cùng nút đang có tiêu điểm.
  useEffect(() => region.current?.focus(), []);
  async function copy() {
    try {
      await navigator.clipboard.writeText(code);
      setCopied("Đã chép mã.");
    } catch {
      setCopied("Trình duyệt không cho chép. Hãy chọn mã rồi chép tay.");
    }
  }
  return <div ref={region} role="group" aria-label={`Mã gỡ của ${name}`} tabIndex={-1} className="space-y-4 outline-none">
    <p className="rounded-[7px] border border-border bg-muted px-3 py-4 text-center font-mono text-2xl font-semibold whitespace-nowrap select-all">{code}</p>
    <div className="flex flex-wrap items-center gap-3">
      <Button variant="outline" onClick={() => void copy()}><Copy aria-hidden="true" />Chép mã</Button>
      <p role="status">{copied}</p>
    </div>
    <p>Chỉ dùng được trên {name}, tới {shortMoment(expires_at, new Date())} theo giờ của Máy.{replacing && " Mã hết dùng được sớm hơn nếu Máy nhận xong bí mật mới trước giờ đó."}</p>
    <p className="font-semibold">Đóng hộp này là không xem lại được mã.</p>
    <div className="flex justify-end"><Button onClick={onClose}>Đóng</Button></div>
  </div>;
}

function RotateSecretDialog({ target, onDone, onClose }: { target: LifecycleTarget; onDone: (notice: LifecycleNotice) => void; onClose: () => void }) {
  const { request } = useAuth();
  const refresh = useRefresh();
  const titleID = useId();
  const warningsID = useId();
  const { hostname, installation } = target;
  const name = machineName(hostname);
  const send = useMutation({
    mutationFn: async (reason: string) => rotatedSchema.parse(
      await request<unknown>(`${agentPath(target)}/uninstall-secret/rotate`, { method: "POST", body: { reason } })),
    onSuccess: () => {
      // Chưa phải là xong: bí mật mới chỉ có hiệu lực khi Agent xác nhận đã lưu. Việc đang chờ là câu của trang, vì chỉ trang biết
      // lúc nào hết chờ; lời báo này thì đứng yên.
      onDone({ agentID: installation.agent_id, text: `Đã yêu cầu cấp lại bí mật mã gỡ của ${name}.` });
      refresh("detail");
    },
    onError: (error) => { if (isFinalRefusal(error)) refresh("detail"); },
  });
  return <ModalDialog labelledBy={titleID} describedBy={warningsID} busy={send.isPending} onClose={onClose} className={dialogClass}>
    <h3 id={titleID} className="text-base font-semibold">Cấp lại bí mật mã gỡ của {name}?</h3>
    <LifecycleForm action="rotate" busy={send.isPending} error={send.error} submit="Cấp lại bí mật" busyText="Đang gửi yêu cầu…"
      onSend={(reason) => send.mutate(reason)} onClose={onClose}>
      <Warnings id={warningsID} items={installation.uninstall ? rotateWarnings(name, installation.uninstall, new Date()) : []} />
    </LifecycleForm>
  </ModalDialog>;
}
