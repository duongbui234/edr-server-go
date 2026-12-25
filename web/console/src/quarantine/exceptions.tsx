import { useInfiniteQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { useEffect, useId, useRef, useState } from "react";
import { Link } from "react-router";
import { showsOldData } from "../alerts/contracts";
import { ChangedNotice } from "../alerts/status";
import { ApiError, apiErrorMessage } from "../api";
import { useAuth } from "../auth/auth-provider";
import { machineName } from "../commands/contracts";
import { FormAlert } from "../components/auth-form";
import { ModalDialog } from "../components/modal-dialog";
import { Button } from "../components/ui/button";
import { machineTime } from "../machines/contracts";
import { useCanManageQuarantine } from "./access";
import { exceptionsSchema, removeErrorMessage, type FileException } from "./contracts";

// Mục "Ngoại lệ tệp" của ngăn chi tiết Máy (LLD 9.4 mục 10): các nội dung tệp được phép trên bản cài hiện hành, ai cho phép
// và khi nào.
//
// - agentID: bản cài hiện hành; null khi Máy không còn bản cài nào. Ngoại lệ mất khi cài lại Agent.
export function MachineFileExceptions({ agentID, hostname }: { agentID: string | null; hostname: string }) {
  const { request } = useAuth();
  const client = useQueryClient();
  const canRemove = useCanManageQuarantine();
  const region = useRef<HTMLDivElement>(null);
  const [removing, setRemoving] = useState<FileException | null>(null);
  const [notice, setNotice] = useState<{ text: string } | null>(null);
  const list = useInfiniteQuery({
    queryKey: ["machines", "file-exceptions", agentID],
    enabled: agentID !== null,
    initialPageParam: null as string | null,
    queryFn: async ({ pageParam, signal }) => {
      const query = new URLSearchParams({ agent_id: agentID! });
      if (pageParam) query.set("cursor", pageParam);
      return exceptionsSchema.parse(await request<unknown>(`/file-exceptions?${query}`, { signal }));
    },
    getNextPageParam: (page) => page.next_cursor,
  });
  if (agentID === null) return <p className="text-sm text-muted-foreground">Không còn bản cài nào có ngoại lệ tệp.</p>;
  const pages = showsOldData(list.error) ? list.data?.pages : undefined;
  const items = pages?.flatMap((page) => page.items) ?? [];

  // Nút vừa bấm bị khoá rồi có thể biến mất, nên đưa tiêu điểm về cả danh sách.
  function read(more: () => Promise<unknown>) {
    region.current?.focus({ preventScroll: true });
    void more();
  }

  // Đã gỡ, hoặc server nói không còn gì để gỡ. Lệnh khôi phục Chờ gửi của tệp cũng vừa bị huỷ nên đọc lại cả ba phần.
  function done(text: string) {
    setRemoving(null);
    setNotice({ text });
    for (const view of ["file-exceptions", "quarantine", "commands"]) void client.invalidateQueries({ queryKey: ["machines", view] });
  }

  return <div ref={region} role="group" aria-label="Ngoại lệ tệp" tabIndex={-1} className="space-y-2.5 text-sm outline-none">
    {notice && <ChangedNotice notice={notice} />}
    {list.isPending && <p role="status" className="text-muted-foreground">Đang tải ngoại lệ tệp…</p>}
    {pages && items.length === 0 && <p className="text-muted-foreground">Không có tệp nào được phép riêng trên Máy này.</p>}
    {items.length > 0 && <ul aria-label="Các ngoại lệ tệp" className="space-y-2">
      {items.map((item) => <li key={item.sha256} className="space-y-1.5 rounded border border-border px-2.5 py-2 wrap-anywhere">
        <p className="font-semibold">{item.file_name}</p>
        {item.path && <p><span className="text-muted-foreground">Chỗ cũ:</span> <code>{item.path}</code></p>}
        <p><span className="text-muted-foreground">SHA-256:</span> <code>{item.sha256}</code></p>
        <p className="text-muted-foreground">{item.created_by_name} khôi phục lúc {machineTime(item.created_at)}</p>
        {item.command_state === "unknown" && <p className="font-semibold">Chưa biết tệp đã về chỗ cũ hay chưa.</p>}
        {item.command_id && <p><Link className="text-primary underline" to={`/commands/${item.command_id}`}>
          Mở lệnh khôi phục<span className="sr-only"> {item.file_name}</span></Link></p>}
        {canRemove && <Button variant="outline" onClick={() => {
          setNotice(null);
          setRemoving(item);
        }}>Gỡ<span className="sr-only"> ngoại lệ của {item.file_name}</span></Button>}
      </li>)}
    </ul>}
    {list.isError && <>
      <FormAlert>Chưa đọc được ngoại lệ tệp. {apiErrorMessage(list.error)}</FormAlert>
      <Button variant="outline" onClick={() => read(list.isFetchNextPageError ? list.fetchNextPage : list.refetch)}>Thử lại ngoại lệ tệp</Button>
    </>}
    {pages && list.hasNextPage && !list.isError && <Button variant="outline" disabled={list.isFetchingNextPage} onClick={() => read(list.fetchNextPage)}>
      {list.isFetchingNextPage ? "Đang tải…" : "Tải thêm ngoại lệ tệp"}</Button>}
    {removing && <RemoveExceptionDialog item={removing} agentID={agentID} name={machineName(hostname)} onDone={done} onClose={() => setRemoving(null)} />}
  </div>;
}

// Hỏi lại trước khi gỡ một ngoại lệ.
//
// - name:    tên Máy dùng giữa câu.
// - onDone:  không còn ngoại lệ đó; nhận câu báo cho trang.
// - onClose: người dùng thôi.
function RemoveExceptionDialog({ item, agentID, name, onDone, onClose }: {
  item: FileException;
  agentID: string;
  name: string;
  onDone: (text: string) => void;
  onClose: () => void;
}) {
  const { request } = useAuth();
  const titleID = useId();
  const alert = useRef<HTMLDivElement>(null);
  const send = useMutation({
    mutationFn: () => request<void>("/file-exceptions/remove", { method: "POST", body: { agent_id: agentID, sha256: item.sha256 } }),
    onSuccess: () => onDone(`Đã gỡ ngoại lệ của ${item.file_name}.`),
    onError: (error) => {
      // Người khác vừa gỡ, hoặc lần gửi trước đã xong mà mất câu trả lời: không còn gì để làm.
      if (error instanceof ApiError && error.status === 404) onDone(`Ngoại lệ của ${item.file_name} không còn. Có thể đã được gỡ từ trước.`);
    },
  });
  useEffect(() => {
    if (send.error) alert.current?.focus(); // Nút vừa bấm bị khoá trong lúc chờ nên mất tiêu điểm.
  }, [send.error]);
  return <ModalDialog labelledBy={titleID} busy={send.isPending} onClose={onClose} className="w-[min(92vw,30rem)] space-y-4 text-sm wrap-anywhere">
    <h3 id={titleID} className="text-base font-semibold">Gỡ ngoại lệ của {item.file_name}?</h3>
    <p>Tệp này thôi được phép trên {name}. Lần quét sau, hoặc khi có người mở tệp, Agent sẽ cách ly lại nếu bộ quét coi nó là mã độc.</p>
    <p>Lệnh khôi phục đang chờ gửi của tệp này cũng bị huỷ.</p>
    {send.isError && <div ref={alert} tabIndex={-1}><FormAlert>{removeErrorMessage(send.error)}</FormAlert></div>}
    <div className="flex flex-wrap justify-end gap-2">
      <Button variant="outline" disabled={send.isPending} onClick={onClose}>Không gỡ</Button>
      <Button disabled={send.isPending} onClick={() => send.mutate()}>{send.isPending ? "Đang gỡ…" : send.isError ? "Thử lại" : "Gỡ ngoại lệ"}</Button>
    </div>
  </ModalDialog>;
}
