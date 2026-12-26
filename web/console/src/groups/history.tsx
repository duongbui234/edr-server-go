import { keepPreviousData, useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { ChevronRight } from "lucide-react";
import { useCallback, useId, useRef, useState, type ReactNode } from "react";
import { showsOldData } from "../alerts/contracts";
import { ChangedNotice } from "../alerts/status";
import { ApiError, apiErrorMessage } from "../api";
import { useAuth } from "../auth/auth-provider";
import { FormAlert } from "../components/auth-form";
import { Button } from "../components/ui/button";
import { policyVersionSchema, policyVersionsSchema, savedPolicySchema, type GroupPolicy, type PolicyVersion, type Setting } from "./contracts";
import { ImpactDialog } from "./impact-dialog";
import { sameSetting } from "./schedule-form";
import { groupErrorMessage, originText, savedMoment, settingText, unchangedText } from "./text";
import { policyVersionsKey } from "./use-group-policy";

// Phiên bản cũ có thể đã bị xoá theo hạn lưu 365 ngày trong lúc trang còn hiện nó.
const versionErrorMessage = (error: unknown) => error instanceof ApiError && error.status === 404
  ? "Phiên bản này không còn. Lịch sử chỉ giữ 365 ngày." : null;

// Lịch trước và sau của một phiên bản. Nội dung phiên bản không bao giờ đổi nên chỉ đọc một lần.
//
// - onRestore: người dùng bấm quay về bản này, nhận nội dung của nó; vắng thì không có nút.
function VersionDetail({ groupID, version, onRestore }: { groupID: string; version: number; onRestore?: (setting: Setting) => void }) {
  const { request } = useAuth();
  const detail = useQuery({
    queryKey: ["group-policy", groupID, "version", version],
    staleTime: Infinity,
    queryFn: async ({ signal }) => policyVersionSchema.parse(await request<unknown>(`/agent-groups/${groupID}/policy/versions/${version}`, { signal })),
  });
  if (detail.isPending) return <p role="status">Đang tải bản {version}…</p>;
  if (detail.isError) return <div className="space-y-2">
    <FormAlert>{versionErrorMessage(detail.error) ?? apiErrorMessage(detail.error)}</FormAlert>
    {showsOldData(detail.error) && <Button variant="outline" onClick={() => void detail.refetch()}>Thử lại bản {version}</Button>}
  </div>;
  const { scan_schedule, previous_scan_schedule } = detail.data;
  return <div className="space-y-3">
    <dl className="grid gap-3 sm:grid-cols-2">
      <div>
        <dt className="text-xs font-semibold text-muted-foreground">Trước</dt>
        <dd>{previous_scan_schedule ? settingText(previous_scan_schedule, groupID)
          : version === 1 ? "Chưa đặt gì" : "Bản trước đã xoá theo hạn lưu"}</dd>
      </div>
      <div>
        <dt className="text-xs font-semibold text-muted-foreground">Sau</dt>
        <dd>{settingText(scan_schedule, groupID)}</dd>
      </div>
    </dl>
    {onRestore && <Button variant="outline" onClick={() => onRestore(scan_schedule)}>Quay về bản này</Button>}
  </div>;
}

// Phần "Lịch sử" của một nhóm (LLD 9.3 mục 26): mỗi phiên bản có người, giờ, lý do; mở ra thì thấy trước và sau.
//
// - policy:   bản đang có hiệu lực của nhóm; số phiên bản của nó đi cùng yêu cầu quay về để server phát hiện sửa chồng.
// - canEdit:  người xem sửa được policy.
// - onReload: đọc lại policy, trả bản vừa đọc; undefined khi đọc lỗi.
// - onSaved:  đã quay về; trang đọc lại cây và policy.
export function PolicyHistory({ groupID, policy, canEdit, onReload, onSaved }: {
  groupID: string;
  policy: GroupPolicy;
  canEdit: boolean;
  onReload: () => Promise<GroupPolicy | undefined>;
  onSaved: () => Promise<void>;
}) {
  const { request } = useAuth();
  const titleID = useId();
  const section = useRef<HTMLElement>(null);
  const [open, setOpen] = useState<number | null>(null); // Phiên bản đang mở.
  const [restoring, setRestoring] = useState<{ version: number; setting: Setting; from: number } | null>(null);
  const [refusal, setRefusal] = useState("");
  const [notice, setNotice] = useState<{ text: string } | null>(null);
  const history = useInfiniteQuery({
    queryKey: policyVersionsKey(groupID, policy.version),
    enabled: policy.version > 0,
    initialPageParam: 0,
    queryFn: async ({ signal, pageParam }) => {
      const query = new URLSearchParams({ limit: "20" });
      if (pageParam > 0) query.set("before_version", String(pageParam));
      return policyVersionsSchema.parse(await request<unknown>(`/agent-groups/${groupID}/policy/versions?${query}`, { signal }));
    },
    getNextPageParam: (page) => page.has_more ? page.items.at(-1)?.version : undefined,
    placeholderData: keepPreviousData, // Vừa có bản mới thì giữ danh sách cũ tới khi đọc xong.
  });
  const items = history.data?.pages.flatMap((page) => page.items) ?? [];

  const refused = useCallback(async (error: unknown) => {
    setRestoring(null);
    const latest = await onReload();
    const locked = error instanceof ApiError && error.code === "POLICY_SECTION_LOCKED";
    const conflict = error instanceof ApiError && error.code === "POLICY_VERSION_CONFLICT";
    if (conflict && !latest) {
      // Bản mới có thể chính là lần quay về trước đã xong mà mất câu trả lời, nên không nói "chưa quay về".
      setRefusal("Nhóm vừa có phiên bản mới nhưng chưa đọc được. Bấm Làm mới để xem bản đang dùng rồi hãy quay về.");
    } else if (conflict && latest && restoring && sameSetting(latest.scan_schedule, restoring.setting)) {
      // Lần trước đã xong mà mất câu trả lời, hoặc người khác vừa đặt đúng nội dung đó: không còn gì để làm.
      setNotice({ text: unchangedText(latest) });
      await onSaved();
    } else if (conflict && latest?.saved_at) {
      setRefusal(`${latest.saved_by_name ?? "Có người"} vừa lưu phiên bản ${latest.version} lúc ${savedMoment(latest.saved_at, new Date())}. Chưa quay về bản nào.`);
    } else {
      setRefusal(versionErrorMessage(error) ?? `${groupErrorMessage(error)}${locked || conflict ? " Chưa quay về bản nào." : ""}`);
    }
  }, [onReload, onSaved, restoring]);

  // Đọc trang lịch sử kế tiếp, hoặc đọc lại khi lỗi. Nút vừa bấm bị khoá trong lúc đọc rồi có thể biến mất, nên đưa tiêu
  // điểm về cả phần này.
  function readMore(read: () => Promise<unknown>) {
    section.current?.focus({ preventScroll: true });
    void read();
  }

  return <section ref={section} tabIndex={-1} aria-labelledby={titleID} className="space-y-3 rounded-lg border border-border bg-card p-4 text-sm">
    <h3 id={titleID} className="text-base font-bold">Lịch sử</h3>
    {notice && <ChangedNotice notice={notice} />}
    {refusal && <FormAlert>{refusal}</FormAlert>}
    {policy.version === 0 ? <p>Chưa có thay đổi nào.</p> : history.isPending ? <p role="status">Đang tải lịch sử…</p> : null}
    {history.isError && <div className="space-y-2">
      <FormAlert>Chưa đọc được lịch sử. {apiErrorMessage(history.error)}</FormAlert>
      <Button variant="outline" onClick={() => readMore(items.length > 0 && history.isFetchNextPageError ? history.fetchNextPage : history.refetch)}>Thử lại lịch sử</Button>
    </div>}
    {items.length > 0 && <ul aria-label="Các phiên bản, mới nhất trước" className="divide-y divide-border rounded-[7px] border border-border">
      {items.map((item) => <VersionRow key={item.version} item={item} current={item.version === policy.version} open={open === item.version}
        onToggle={() => setOpen(open === item.version ? null : item.version)}>
        <VersionDetail groupID={groupID} version={item.version} onRestore={canEdit && item.version !== policy.version ? (setting) => {
          setRefusal("");
          setNotice(null);
          setRestoring({ version: item.version, setting, from: policy.version });
        } : undefined} />
      </VersionRow>)}
    </ul>}
    {history.hasNextPage && !history.isError && <Button variant="outline" disabled={history.isFetching} onClick={() => readMore(history.fetchNextPage)}>
      {history.isFetchingNextPage ? "Đang tải…" : "Tải thêm"}</Button>}
    {restoring && <ImpactDialog title={`Quay về bản ${restoring.version}?`} submit="Quay về" onRefused={refused} onClose={() => setRestoring(null)}
      send={async (options, signal) => savedPolicySchema.parse(await request<unknown>(
        `/agent-groups/${groupID}/policy/versions/${restoring.version}/restore`,
        { method: "POST", body: { expected_version: restoring.from, ...options }, signal }))}
      onDone={async ({ version }) => {
        await onSaved();
        setRestoring(null);
        // Server không tạo phiên bản khi nội dung không khác bản đang dùng.
        setNotice({ text: version === restoring.from ? `Bản đang dùng đã giống bản ${restoring.version}, không có gì để đổi.`
          : `Đã quay về bản ${restoring.version}, lưu thành phiên bản ${version}.` });
      }}>
      <p>Phần của nhóm này sẽ là: {settingText(restoring.setting, groupID)}.</p>
    </ImpactDialog>}
  </section>;
}

// Một dòng lịch sử. children là phần trước và sau, chỉ dựng khi mở nên chưa mở thì chưa đọc nội dung.
function VersionRow({ item, current, open, onToggle, children }: {
  item: PolicyVersion;
  current: boolean;
  open: boolean;
  onToggle: () => void;
  children: ReactNode;
}) {
  const panelID = useId();
  return <li>
    <button type="button" aria-expanded={open} aria-controls={open ? panelID : undefined} onClick={onToggle}
      className="flex w-full cursor-pointer items-start gap-2 px-3 py-2.5 text-left hover:bg-muted">
      <ChevronRight aria-hidden="true" className={`mt-0.5 size-4 shrink-0 text-muted-foreground ${open ? "rotate-90" : ""}`} />
      <span className="min-w-0 flex-1 wrap-anywhere">
        <span className="font-semibold">Bản {item.version}</span>{current && " (đang dùng)"}: {originText(item)}
        <span className="block text-muted-foreground">{item.created_by_name}, {savedMoment(item.created_at, new Date())}</span>
      </span>
    </button>
    {open && <div id={panelID} className="border-t border-border bg-muted px-3 py-3 sm:pl-9">{children}</div>}
  </li>;
}
