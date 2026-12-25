import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useId, useRef, useState, type ReactNode } from "react";
import { useNavigate } from "react-router";
import { ApiError, apiErrorMessage } from "../api";
import { useAuth } from "../auth/auth-provider";
import { defaultTTL, machineName } from "../commands/contracts";
import { TTLField } from "../commands/ttl-field";
import { FormAlert } from "../components/auth-form";
import { ModalDialog } from "../components/modal-dialog";
import { Button } from "../components/ui/button";
import { useMachineOfAgent } from "../machines/of-agent";
import { useGroupPolicy } from "../machines/policy";
import {
  blockedIn, blockedText, folderOf, incompleteText, inventoryText, quarantineSchema, restoreBlock, restoredSchema, restoreErrorMessage,
  restoreRequestBody, type QuarantineItem,
} from "./contracts";

// Tệp cần khôi phục, chụp lại lúc bấm nút.
//
// - item, groupID: có khi mở từ trang Máy, nơi đã biết cả hồ sơ tệp và nhóm hiện tại của Máy. Vắng khi mở từ cảnh báo: hộp
//   tự hỏi server mục itemID và tự tìm nhóm.
// - alertID:       cảnh báo dẫn tới lần khôi phục; null khi mở từ trang Máy.
// - seenAt:        giờ của sự kiện mà cảnh báo nói tới; vắng khi mở từ trang Máy.
export type RestoreTarget = {
  agentID: string;
  hostname: string;
  itemID: string;
  item?: QuarantineItem;
  groupID?: string;
  alertID: string | null;
  seenAt?: string;
};

// Sự kiện cũ hơn chừng này thì không còn là chuyện sự kiện cách ly tới chậm: tệp đã rời, và danh sách chỉ nhớ nó 30 ngày.
const lateArrivalMs = 60 * 60_000;

// Hộp khôi phục tệp cách ly (LLD 9.4 mục 10), dùng chung cho trang Máy và chi tiết cảnh báo. Gỡ khỏi trang là đóng. Nói rõ
// tệp sẽ được phép trên Máy này rồi mới cho gửi; gửi xong thì mở lệnh vừa tạo, hoặc lệnh đang có của tệp đó.
export function RestoreDialog({ target, onClose }: { target: RestoreTarget; onClose: () => void }) {
  const { request } = useAuth();
  const navigate = useNavigate();
  const client = useQueryClient();
  const titleID = useId();
  const promiseID = useId();
  const { agentID, hostname, itemID, alertID, seenAt } = target;
  const [ttlSeconds, setTTL] = useState(defaultTTL);
  // Khoá chống tạo trùng ở server, như mã đợt của hộp thoại Quét: giữ nguyên khi gửi lại đúng nội dung cũ, đổi hạn thì mới.
  const [batchID, setBatchID] = useState(() => crypto.randomUUID());
  const read = useQuery({
    queryKey: ["quarantine-item", agentID, itemID],
    enabled: !target.item,
    queryFn: async ({ signal }) => quarantineSchema.parse(
      await request<unknown>(`/quarantine?${new URLSearchParams({ agent_id: agentID, item_id: itemID })}`, { signal })),
  });
  const send = useMutation({
    mutationFn: async () => restoredSchema.parse(await request<unknown>("/quarantine/restore", {
      method: "POST", body: restoreRequestBody(batchID, agentID, itemID, ttlSeconds, alertID) })),
    onSuccess: ({ command_id, existing }) => navigate(`/commands/${command_id}`, { state: { existing } }),
    // Bị từ chối nghĩa là danh sách đang hiện đã cũ.
    onError: (error) => { if (isRefusal(error)) void client.invalidateQueries({ queryKey: ["machines", "quarantine", agentID] }); },
  });
  const item = target.item ?? read.data?.items[0];
  const name = machineName(hostname);
  // Mở từ trang Máy thì nút đã tắt sẵn khi không khôi phục được.
  const block = item && read.data ? restoreBlock(item, read.data.can_restore, null, Date.now()) : null;

  let content: ReactNode;
  const ready = item && !item.gone && !block;
  if (ready) {
    content = <RestoreForm item={item} promiseID={promiseID} arrived={!target.item} name={name} agentID={agentID} hostname={hostname} groupID={target.groupID} ttlSeconds={ttlSeconds}
      busy={send.isPending} error={send.error} onClose={onClose} onSubmit={() => send.mutate()} onTTL={(seconds) => {
        setTTL(seconds);
        setBatchID(crypto.randomUUID());
        send.reset(); // Lời báo lỗi nói về nội dung cũ.
      }} />;
  } else {
    content = <>
      <div role="status" className="space-y-2 text-sm wrap-anywhere">
        {read.isFetching ? <p>Đang tìm tệp trong danh sách cách ly…</p> : item?.gone
          ? <p>Tệp <code>{item.file_name}</code> đã rời khu cách ly của {name}: đã được khôi phục hoặc đã bị xoá.</p>
          : block ? <p>{block}. Tệp <code>{item?.file_name}</code> vẫn nằm trong khu cách ly của {name}.</p>
            // Cảnh báo thường tới trước sự kiện cách ly vài giây, nên không được nói là tệp đã mất.
            : read.data && <>
              <p className="font-semibold">Chưa thấy tệp này trong danh sách cách ly của {name}.</p>
              <p>{seenAt && Date.now() - Date.parse(seenAt) > lateArrivalMs
                ? "Sự kiện này đã lâu. Tệp có thể đã được khôi phục hoặc bị xoá: danh sách chỉ nhớ tệp đã rời trong 30 ngày."
                : "Cảnh báo thường tới trước sự kiện cách ly vài giây. Đợi một chút rồi đọc lại."}</p>
              <p>{inventoryText(read.data.inventory_at, new Date())}</p>
              {read.data.incomplete && <p>{incompleteText}</p>}
            </>}
      </div>
      {read.isError && !read.isFetching && <FormAlert>{error404(read.error) ? `Không tìm thấy bản cài này, hoặc ${name} nằm ngoài phạm vi của bạn.`
        : `Chưa đọc được danh sách cách ly. ${apiErrorMessage(read.error)}`}</FormAlert>}
      <div className="flex flex-wrap justify-end gap-2">
        {!read.isFetching && !item && <Button variant="outline" onClick={(event) => {
          event.currentTarget.closest("dialog")?.focus(); // Nút này biến mất trong lúc đọc.
          void read.refetch();
        }}>Đọc lại</Button>}
        <Button onClick={onClose}>Đóng</Button>
      </div>
    </>;
  }
  return <ModalDialog labelledBy={titleID} describedBy={ready ? promiseID : undefined} busy={send.isPending} onClose={onClose}
    className="w-[min(92vw,32rem)] space-y-4">
    <h3 id={titleID} className="text-base font-semibold">Khôi phục tệp</h3>
    {content}
  </ModalDialog>;
}

const error404 = (error: unknown) => error instanceof ApiError && error.status === 404;
// Server đã trả lời là không được: gửi lại đúng yêu cầu này cũng vậy.
const isRefusal = (error: unknown) => error instanceof ApiError && error.status < 500;

// Phần xác nhận: tệp về đâu, được phép ở Máy nào, có đang bị chặn ứng dụng không, và hạn của lệnh.
//
// - promiseID: id cho câu nói tệp sẽ được phép, là điều người dùng đồng ý khi bấm.
// - arrived:   phần này hiện ra sau khi hộp đã mở, thay cho dòng chờ. Nút đang có tiêu điểm vừa mất, nên đưa tiêu điểm tới câu đó.
// - name:      tên Máy dùng giữa câu.
// - busy:      đang gửi; khoá mọi ô để nội dung không đổi giữa chừng.
// - error:     lỗi của lần gửi vừa rồi, null khi chưa gửi hoặc hạn đã đổi.
function RestoreForm({ item, promiseID, arrived, name, agentID, hostname, groupID, ttlSeconds, busy, error, onTTL, onSubmit, onClose }: {
  item: QuarantineItem;
  promiseID: string;
  arrived: boolean;
  name: string;
  agentID: string;
  hostname: string;
  groupID?: string;
  ttlSeconds: number;
  busy: boolean;
  error: unknown;
  onTTL: (seconds: number) => void;
  onSubmit: () => void;
  onClose: () => void;
}) {
  const alert = useRef<HTMLDivElement>(null);
  const promise = useRef<HTMLParagraphElement>(null);
  const folder = folderOf(item.path);
  const refused = isRefusal(error);
  useEffect(() => {
    if (arrived) promise.current?.focus();
  }, [arrived]);
  // Nút vừa bấm bị khoá trong lúc chờ nên mất tiêu điểm; đưa tiêu điểm tới lời giải thích.
  useEffect(() => {
    if (error) alert.current?.focus();
  }, [error]);

  return <form className="space-y-4" aria-busy={busy} onSubmit={(event) => {
    event.preventDefault();
    if (!busy && !refused) onSubmit();
  }}>
    <p ref={promise} id={promiseID} tabIndex={-1} className="text-sm wrap-anywhere outline-none"><code>{item.file_name}</code> sẽ về {folder ? <code>{folder}</code> : "chỗ cũ"} và{" "}
      <strong>được phép trên {name}</strong> từ nay, kể cả khi bộ quét coi nó là mã độc. Máy khác không bị ảnh hưởng.</p>
    <BlockedNotice item={item} agentID={agentID} hostname={hostname} groupID={groupID} />
    <TTLField value={ttlSeconds} disabled={busy} onChange={onTTL} hint="Máy đang tắt thì lệnh chờ tới hạn này. Quá hạn thì tệp ở lại khu cách ly." />
    {Boolean(error) && <div ref={alert} tabIndex={-1}><FormAlert>{restoreErrorMessage(error)}</FormAlert></div>}
    <div className="flex flex-wrap justify-end gap-2">
      <Button variant="outline" disabled={busy} onClick={onClose}>{refused ? "Đóng" : "Huỷ"}</Button>
      {!refused && <Button type="submit" disabled={busy}>{busy ? "Đang gửi…" : error ? "Thử lại" : "Khôi phục"}</Button>}
    </div>
  </form>;
}

// Nói trước khi tệp vẫn không chạy được vì chặn ứng dụng, là thứ ngoại lệ tệp không vượt được. Xét theo nhóm hiện tại của
// Máy. Không đọc được thì nói là chưa biết và vẫn cho khôi phục.
function BlockedNotice({ item, agentID, hostname, groupID }: { item: QuarantineItem; agentID: string; hostname: string; groupID?: string }) {
  const machine = useMachineOfAgent(agentID, hostname, groupID === undefined);
  const policy = useGroupPolicy(groupID ?? machine.data?.group_id ?? "");
  const unknown = policy.isError || groupID === undefined && (machine.isError || machine.data === null);
  const source = policy.data ? blockedIn(policy.data, item) : null;
  return <div role="status" className="text-sm font-semibold wrap-anywhere empty:hidden">
    {source ? blockedText(source) : unknown ? "Chưa đọc được danh sách chặn ứng dụng của Máy này, nên chưa biết tệp có đang bị chặn hay không." : ""}
  </div>;
}
