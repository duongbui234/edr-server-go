import { useQuery, useQueryClient } from "@tanstack/react-query";
import { RefreshCw } from "lucide-react";
import { useLayoutEffect, useRef, useState, type ReactNode } from "react";
import { Link, useLocation } from "react-router";
import { showsOldData } from "../alerts/contracts";
import { useAuth } from "../auth/auth-provider";
import { FormAlert, FormNotice } from "../components/auth-form";
import { Button } from "../components/ui/button";
import { machineHostname, machineTime } from "../machines/contracts";
import { useCanSendCommands } from "./access";
import { CancelDialog } from "./cancel";
import {
  batchPath, commandErrorMessage, commandIDSchema, commandNotes, commandReason, commandSchema, existingNotice, isOpen, pollInterval, scanModeLabels,
  type Command,
} from "./contracts";
import { CommandStateBadge } from "./state";

const number = new Intl.NumberFormat("vi-VN");
const linkClass = "text-primary underline";

// Số do Agent báo. Vắng khác với 0: Agent có thể dừng trước khi đếm.
const reported = (value: number | null) => value === null ? "Agent không báo" : number.format(value);

// Hồ sơ một lệnh: trạng thái kèm lời giải thích, rồi các mốc giờ và kết quả.
function CommandRecord({ command }: { command: Command }) {
  const reason = commandReason(command);
  const stopped = command.state === "failed" || command.state === "interrupted";
  // Lệnh khôi phục không quét gì nên không có số đếm.
  const counted = !command.restore && (command.state === "succeeded" || command.num_files !== null || command.num_detections !== null);
  const last = machineTime(command.last_activity_at);
  const { restore } = command;
  const fields: [string, ReactNode][] = [
    ["Máy", <Link className={linkClass} to={`/machines?${new URLSearchParams({ machine_id: command.machine_id })}`}>
      {machineHostname(command.hostname ?? "")}</Link>],
    // Tên tệp và đường dẫn do Agent gửi, chỉ hiện như chữ thường.
    ...(restore ? [["Tệp cần khôi phục", restore.file_name], ["Chỗ cũ", restore.path ?? "Agent không gửi"],
      ["SHA-256", restore.sha256 ? <code>{restore.sha256}</code> : "Không có"]] as [string, ReactNode][]
      : [["Kiểu quét", command.scan_mode ? scanModeLabels[command.scan_mode] : "Không rõ"]] as [string, ReactNode][]),
    ["Người tạo", command.created_by_name],
    ["Tạo lúc", machineTime(command.created_at)],
    ["Hạn", machineTime(command.expires_at)],
    ["Gửi lần đầu", machineTime(command.sent_at)],
    ["Agent nhận", machineTime(command.received_at)],
    [restore ? "Bắt đầu khôi phục" : "Bắt đầu quét", machineTime(command.started_at)],
    [stopped ? "Dừng lúc" : restore ? "Khôi phục xong" : "Quét xong", machineTime(command.finished_at)],
  ];
  // Lệnh hết hạn, bị huỷ hay không rõ kết quả thì đây là mốc kết thúc duy nhất.
  if (command.ended_at) fields.push(["Server ghi kết thúc", machineTime(command.ended_at)]);
  // Trước khi Agent xác nhận, mốc này chỉ là giờ server gửi; gọi là tin của Agent thì người trực tưởng Agent còn sống.
  if (command.received_at) fields.push(["Tin cuối của Agent", last]);
  else if (command.sent_at) fields.push(["Lần gửi gần nhất", last]);
  if (counted) fields.push(["Số tệp đã quét", reported(command.num_files)], ["Số phát hiện", reported(command.num_detections)]);
  fields.push(["Đợt lệnh", <Link className={linkClass} to={batchPath(command.batch_id)}>Các lệnh cùng đợt</Link>]);
  if (command.alert_id) fields.push(["Cảnh báo dẫn tới lệnh", <Link className={linkClass} to={`/alerts/${command.alert_id}`}>Mở cảnh báo</Link>]);
  fields.push(["ID bản cài", <code>{command.agent_id}</code>], ["ID lệnh", <code>{command.command_id}</code>]);
  return <section aria-label="Hồ sơ lệnh" className="space-y-4 rounded-lg border border-border bg-card p-4">
    {/* Vùng này đứng yên trên trang, nên trình đọc màn hình đọc lại mỗi khi trạng thái đổi. */}
    <div role="status" className="space-y-1.5 text-sm">
      <CommandStateBadge state={command.state} />
      {commandNotes(command).map((note) => <p key={note}>{note}</p>)}
      {reason && <p>Lý do: <span>{reason}</span></p>}
    </div>
    {/* Lời của Agent là dữ liệu không tin được, chỉ hiện như chữ thường. */}
    {command.detail && <div className="text-sm">
      <p className="text-xs font-semibold text-muted-foreground">Agent giải thích</p>
      <p className="mt-1 whitespace-pre-line wrap-anywhere">{command.detail}</p>
    </div>}
    <dl className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
      {fields.map(([label, value]) => <div key={label} className="min-w-0">
        <dt className="text-xs font-semibold text-muted-foreground">{label}</dt>
        <dd className="mt-1 text-sm wrap-anywhere">{value}</dd>
      </div>)}
    </dl>
  </section>;
}

// Trang chi tiết mở theo mã trên URL, nên server kiểm quyền cả khi người dùng dán đường dẫn.
//
// Lệnh chưa kết thúc thì tự hỏi lại theo pollInterval, chỉ khi tab đang hiện. Bị từ chối (4xx) thì ngừng hẳn: mỗi lần
// hỏi một mã không thấy được, server ghi một dòng kiểm toán.
export function CommandDetail({ commandID }: { commandID: string }) {
  const { request } = useAuth();
  // state.existing do hộp thoại Quét và hộp khôi phục đặt khi đưa người dùng tới lệnh đang có. search là bộ lọc của danh sách vừa rời.
  const { state, search } = useLocation();
  const [openedAt] = useState(() => Date.now());
  const valid = commandIDSchema.safeParse(commandID).success;
  const client = useQueryClient();
  const canSend = useCanSendCommands();
  const [cancelling, setCancelling] = useState<Command | null>(null); // Lệnh lúc bấm Huỷ; giữ để hộp không mất khi trang tự tải lại.
  const [refusal, setRefusal] = useState("");
  const detail = useQuery({
    queryKey: ["command", commandID],
    enabled: valid,
    queryFn: async ({ signal }) => {
      const command = commandSchema.parse(await request<unknown>(`/commands/${commandID}`, { signal }));
      if (command.command_id !== commandID.toLowerCase()) throw new Error("Chi tiết trả về sai mã lệnh.");
      return command;
    },
    refetchInterval: ({ state: { data, error } }) => data && isOpen(data) && showsOldData(error) ? pollInterval(openedAt, Date.now()) : false,
    refetchIntervalInBackground: false,
    refetchOnWindowFocus: ({ state: { data, error } }) => Boolean(data && isOpen(data) && showsOldData(error)),
  });
  const command = showsOldData(detail.error) ? detail.data : undefined;
  const updated = detail.dataUpdatedAt ? new Date(detail.dataUpdatedAt).toISOString() : null;

  // Nút vừa bấm sắp biến mất, nên đưa tiêu điểm về tiêu đề.
  const focusHeading = () => document.getElementById("page-heading")?.focus({ preventScroll: true });

  function retry() {
    focusHeading();
    void detail.refetch();
  }

  // Hộp thoại đang mở thì phần còn lại của trang không nhận tiêu điểm, nên chỉ đưa tiêu điểm về tiêu đề sau khi hộp
  // đã gỡ. Người dùng tự thôi thì trình duyệt trả tiêu điểm về nút Huỷ lệnh, không cần làm gì.
  const answered = useRef(false);
  useLayoutEffect(() => {
    if (cancelling || !answered.current) return;
    answered.current = false;
    focusHeading();
  }, [cancelling]);

  function cancelled(command: Command) {
    client.setQueryData(["command", commandID], command);
    answered.current = true;
    setCancelling(null);
  }

  function refused(message: string) {
    setRefusal(message);
    answered.current = true;
    setCancelling(null);
    void detail.refetch(); // Hiện ngay trạng thái đã làm việc huỷ không kịp.
  }

  return <section aria-labelledby="page-heading" className="space-y-4">
    <Link className={`text-sm ${linkClass}`} to={{ pathname: "/commands", search }}>Về trang Lệnh</Link>
    <div className="flex flex-wrap items-center justify-between gap-3">
      <h1 id="page-heading" tabIndex={-1} className="page-title">Chi tiết lệnh</h1>
      {command && <div className="flex flex-wrap items-center gap-3">
        <p className="text-sm text-muted-foreground">Cập nhật lúc {updated ? <time dateTime={updated}>{machineTime(updated)}</time> : "—"}</p>
        <Button variant="outline" onClick={() => void detail.refetch()}><RefreshCw aria-hidden="true" />Làm mới</Button>
        {canSend && command.state === "pending" && <Button variant="outline" onClick={() => {
          setRefusal("");
          setCancelling(command);
        }}>Huỷ lệnh</Button>}
      </div>}
    </div>
    {!valid ? <FormAlert>Mã lệnh không hợp lệ.</FormAlert> : <>
      {detail.isPending && <p role="status">Đang tải lệnh…</p>}
      {detail.isError && <div className="space-y-2">
        <FormAlert>{commandErrorMessage(detail.error)}{command ? " Bên dưới là lần đọc trước." : ""}</FormAlert>
        {showsOldData(detail.error) && <Button variant="outline" onClick={retry}>Thử lại</Button>}
      </div>}
      {refusal && <FormAlert>{refusal}</FormAlert>}
      {cancelling && <CancelDialog command={cancelling} onDone={cancelled} onRefused={refused} onClose={() => setCancelling(null)} />}
      {/* Lệnh kết thúc rồi thì câu "chưa kết thúc" không còn đúng. */}
      {command && state?.existing === true && isOpen(command) && <FormNotice>{existingNotice(command)}</FormNotice>}
      {command && <CommandRecord command={command} />}
    </>}
  </section>;
}
