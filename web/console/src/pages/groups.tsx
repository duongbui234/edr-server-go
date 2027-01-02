import { QueryClient, QueryClientProvider, useQuery } from "@tanstack/react-query";
import { Plus, RefreshCw } from "lucide-react";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { flushSync } from "react-dom";
import { useNavigate, useParams } from "react-router";
import { showsOldData } from "../alerts/contracts";
import { apiErrorMessage } from "../api";
import { useSessionActivity } from "../auth/activity";
import { useAuth } from "../auth/auth-provider";
import { FormAlert } from "../components/auth-form";
import { ModalDialog } from "../components/modal-dialog";
import { Button } from "../components/ui/button";
import { useCanEditGroups } from "../groups/access";
import type { GroupNode, GroupTree } from "../groups/contracts";
import { GroupDetail, type GroupNotice } from "../groups/detail";
import { CreateGroupDialog } from "../groups/manage";
import { lowerFirst } from "../groups/ref-name";
import { treePollInterval } from "../groups/text";
import { flattenTree } from "../groups/tree";
import { GroupTreeView } from "../groups/tree-view";
import { useAgentVersions } from "../groups/use-agent-versions";
import { useRefreshGroups } from "../groups/use-group-policy";
import { groupTreeKey, useGroupTree } from "../groups/use-group-tree";
import { machineTime } from "../machines/contracts";
import { rolloutSchema } from "../packages/content-contracts";
import { UpgradeLockBanner } from "../upgrades/lock";

// Trang Nhóm (LLD 9.3 mục 26, LLD 9.4 mục 10). Bộ đệm chỉ sống khi trang có phiên, không tự thử lại: lỗi phải hiện ngay kèm nút Thử lại.
export function GroupsPage() {
  const { signalActivity } = useSessionActivity();
  const [client] = useState(() => {
    const client = new QueryClient({
      defaultOptions: { queries: { retry: false, gcTime: 0, refetchOnWindowFocus: false, refetchOnReconnect: false } },
    });
    // Tab vừa hiện lại thì đọc ngay: lúc ẩn trang ngừng hỏi, nên số đang hiện có thể đã cũ. "always" vì cây được coi
    // là còn mới trong 5 phút.
    client.setQueryDefaults(groupTreeKey, { refetchOnWindowFocus: ({ state }) => showsOldData(state.error) ? "always" : false });
    return client;
  });
  return <QueryClientProvider client={client}>
    <div onClick={signalActivity} onChangeCapture={signalActivity}><Groups /></div>
  </QueryClientProvider>;
}

// Cây ở bên trái, nhóm đang chọn ở bên phải. Địa chỉ không có nhóm thì chọn nhóm trên cùng.
function Groups() {
  const { groupID } = useParams();
  const navigate = useNavigate();
  const refresh = useRefreshGroups();
  const [savedAt, setSavedAt] = useState<number | null>(null); // Lần đổi policy gần nhất, để hỏi nhanh hơn trong 2 phút.
  const [notice, setNotice] = useState<GroupNotice | null>(null);
  const [parent, setParent] = useState<GroupNode | null>(null); // Nhóm cha của nhóm đang tạo; null là hộp tạo đang đóng.
  const editing = useRef(new Set<string>()); // Tên các mục policy đang có thay đổi chưa lưu.
  const setEditing = useCallback((label: string, value: boolean) => {
    if (value) editing.current.add(label);
    else editing.current.delete(label);
  }, []);
  // Việc đang chờ người dùng đồng ý bỏ phần chưa lưu: mở một địa chỉ, hoặc tạo nhóm dưới nhóm này.
  const [leaving, setLeaving] = useState<{ to: string | GroupNode; unsaved: string } | null>(null);
  // Chỉ để gắn nhãn: đọc hỏng thì không có nhãn, còn xoá nhóm thử thì server vẫn từ chối và nói lý do.
  const { request } = useAuth();
  const rollout = useQuery({
    queryKey: ["content-rollout"],
    queryFn: async ({ signal }) => rolloutSchema.parse(await request<unknown>("/content-rollout", { signal })),
  });
  const trialGroups = new Set([rollout.data?.trial_group?.group_id, rollout.data?.trial?.trial_group?.group_id].filter((id) => id != null));
  const tree = useGroupTree(({ data, error }) => showsOldData(error) && treePollInterval(savedAt, Date.now(), data));
  // Khoá sau khôi phục chặn mọi đích, nên trang đọc ngay cả khi người dùng chưa mở ô chọn phiên bản (06.21 mục 15).
  const versions = useAgentVersions(true);
  const lockUnknown = versions.isError || (versions.isPending && versions.errorUpdateCount > 0);
  const shown = showsOldData(tree.error) ? tree.data : undefined;
  const rows = useMemo(() => flattenTree(shown?.groups ?? []), [shown]);
  const canEdit = useCanEditGroups(shown);
  const selectedID = groupID?.toLowerCase() ?? rows[0]?.node.group_id ?? "";
  const selected = rows.find(({ node }) => node.group_id === selectedID);
  // Mở nhóm khác thì tiêu đề của nhóm là tiêu đề chính, nên khung ứng dụng đặt tiêu điểm và tên tab theo nó.
  const detailIsMain = groupID !== undefined && selected !== undefined;
  const pageTitle = useRef<HTMLHeadingElement>(null);
  // Khung ứng dụng đặt tiêu điểm lúc địa chỉ đổi, có khi trước khi cây có nhóm đó: mở thẳng một địa chỉ, hoặc nhóm vừa
  // tạo. Khi ấy tiêu điểm đang ở chữ "Nhóm"; nhóm hiện ra thì đưa tiếp tới tên nhóm. Người dùng đã đi chỗ khác thì thôi.
  useEffect(() => {
    if (detailIsMain && document.activeElement === pageTitle.current) document.getElementById("page-heading")?.focus({ preventScroll: true });
  }, [detailIsMain]);
  // Tên tab. Khung ứng dụng cũng đặt nó, nhưng chỉ lúc địa chỉ đổi: không biết cây tới sau, hay nhóm vừa đổi tên.
  const pageName = detailIsMain ? selected.node.name : "Nhóm";
  useEffect(() => {
    document.title = `${pageName} · EDR Server`;
  }, [pageName]);
  // Rời một nhóm thì bỏ lời báo của nó, để quay về không thấy lại chuyện cũ. Lời báo cho nhóm sắp mở (vừa tạo, hoặc nhóm
  // cha của nhóm vừa xoá) được đặt trước khi chuyển trang nên phải giữ.
  useEffect(() => () => setNotice((current) => current?.groupID === selectedID ? null : current), [selectedID]);
  const updated = tree.dataUpdatedAt ? new Date(tree.dataUpdatedAt).toISOString() : null;

  const saved = useCallback(async () => {
    setSavedAt(Date.now());
    await refresh();
  }, [refresh]);

  // Bấm một liên kết khi đang sửa dở policy thì hỏi trước. Nghe ở document vì thanh điều hướng và menu tài khoản nằm ngoài
  // trang này, và ở pha capture để chặn được trước khi router đổi địa chỉ. Mở thẻ mới (Ctrl, chuột giữa) không làm mất gì
  // nên cho qua.
  //
  // Giới hạn: nút Quay lại của trình duyệt, tải lại và đóng tab thì không hỏi. Chặn nút Quay lại cần data router của
  // React Router, mà ứng dụng đang dùng BrowserRouter.
  useEffect(() => {
    function askBeforeLeaving(event: MouseEvent) {
      const link = (event.target as Element).closest<HTMLAnchorElement>("a[href]");
      if (editing.current.size === 0 || !link || event.button !== 0 || event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) return;
      const to = new URL(link.href);
      if (to.origin !== location.origin || to.pathname === location.pathname && to.search === location.search) return;
      event.preventDefault();
      event.stopPropagation();
      setLeaving({ to: to.pathname + to.search, unsaved: unsavedText(editing.current) });
    }
    document.addEventListener("click", askBeforeLeaving, true);
    return () => document.removeEventListener("click", askBeforeLeaving, true);
  }, []);

  // Mở hộp tạo nhóm dưới node. Tạo xong là trang tự sang nhóm mới, nên đang sửa dở policy thì cũng phải hỏi trước.
  function create(node: GroupNode) {
    if (editing.current.size > 0) setLeaving({ to: node, unsaved: unsavedText(editing.current) });
    else setParent(node);
  }

  return <section aria-labelledby="groups-title" className="space-y-4">
    <div className="flex flex-wrap items-center justify-between gap-3">
      <h1 ref={pageTitle} id={detailIsMain ? undefined : "page-heading"} tabIndex={-1} className="page-title"><span id="groups-title">Nhóm</span></h1>
      <div className="flex flex-wrap items-center gap-3">
        <p className="text-sm text-muted-foreground">Cập nhật lúc {updated ? <time dateTime={updated}>{machineTime(updated)}</time> : "—"}</p>
        <Button variant="outline" onClick={() => {
          void refresh();
          void versions.refetch();
        }}><RefreshCw aria-hidden="true" />Làm mới</Button>
      </div>
    </div>
    <UpgradeLockBanner lock={versions.data?.lock} reload={versions.refetch} />
    {lockUnknown && <div className="space-y-2">
      <FormAlert>Chưa đọc được việc nâng cấp Agent có đang khoá không.</FormAlert>
      <Button variant="outline" aria-busy={versions.isFetching} onClick={() => void versions.refetch()}>Thử lại tình trạng khoá</Button>
    </div>}
    {tree.isError && <div className="space-y-2">
      <FormAlert>Chưa đọc được cây nhóm. {apiErrorMessage(tree.error)}{shown ? " Cây bên dưới là lần đọc trước." : ""}</FormAlert>
      <Button variant="outline" onClick={() => {
        pageTitle.current?.focus({ preventScroll: true }); // Nút này biến mất khi đọc được.
        void tree.refetch();
      }}>Thử lại</Button>
    </div>}
    {!shown && !tree.isError && <p role="status">Đang tải cây nhóm…</p>}
    {shown && rows.length === 0 && <p role="status">Bạn chưa được cấp nhóm nào.</p>}
    {rows.length > 0 && <div className="grid items-start gap-5 lg:grid-cols-[minmax(25rem,2fr)_minmax(0,4fr)]">
      <nav aria-label="Cây nhóm" className="max-h-[min(45dvh,30rem)] overflow-auto rounded-lg border border-border bg-card p-2 lg:sticky lg:top-4 lg:max-h-[calc(100dvh-2rem)]">
        {/* Cây có thể dài cả nghìn nhóm: cho người dùng bàn phím đi thẳng tới nhóm đang chọn. */}
        <a href="#group-detail" className="sr-only rounded px-2 py-1 text-sm text-primary underline focus:not-sr-only">Bỏ qua cây nhóm</a>
        <GroupTreeView rows={rows} selectedID={selectedID} trialGroups={trialGroups} />
        {rows.length === 1 && canEdit && <div className="space-y-2 border-t border-border px-2 pt-3 pb-1 text-sm">
          <p>Chưa có nhóm nào dưới {rows[0]!.node.name}.</p>
          <Button onClick={() => create(rows[0]!.node)}><Plus aria-hidden="true" />Tạo nhóm</Button>
        </div>}
      </nav>
      <div id="group-detail" tabIndex={-1} className="min-w-0 outline-none">
        {selected ? <GroupDetail key={selectedID} row={selected} rows={rows} canEdit={canEdit} headingID={detailIsMain ? "page-heading" : undefined}
          notice={notice} onNotice={setNotice} onCreate={() => create(selected.node)} onRefresh={refresh} onSaved={saved} onEditing={setEditing} />
          : <p role="status" className="wrap-anywhere">{missingGroup(shown, selectedID)}</p>}
      </div>
    </div>}
    {leaving && <ModalDialog labelledBy="leave-title" busy={false} className="w-[min(28rem,calc(100vw-2rem))] space-y-4 wrap-anywhere" onClose={() => setLeaving(null)}>
      <h2 id="leave-title" className="text-base font-bold">Bỏ phần đang sửa?</h2>
      <p className="text-sm">{leaving.unsaved}{selected ? ` của ${selected.node.name}` : ""} chưa được lưu. {typeof leaving.to === "string"
        ? "Rời đi thì phần đang nhập sẽ mất." : "Tạo xong thì trang mở nhóm mới, và phần đang nhập sẽ mất."}</p>
      <div className="flex justify-end gap-2">
        <Button variant="outline" onClick={() => setLeaving(null)}>Ở lại</Button>
        <Button onClick={() => {
          flushSync(() => setLeaving(null)); // Như khi tạo nhóm: gỡ hộp trước để tiêu điểm tới được trang mới.
          if (typeof leaving.to === "string") void navigate(leaving.to);
          else setParent(leaving.to);
        }}>Bỏ và đi tiếp</Button>
      </div>
    </ModalDialog>}
    {parent && <CreateGroupDialog parent={parent} onReload={refresh} onClose={() => setParent(null)} onDone={async ({ group_id, name }) => {
      await refresh(); // Có nhóm mới trong cây rồi mới sang, để tiêu điểm tới được tên nhóm.
      setNotice({ groupID: group_id, text: `Đã tạo nhóm ${name}.`, moved: true });
      // Gỡ hộp xong mới chuyển trang: còn hộp thì phần bên dưới bị khoá, tiêu điểm không tới được tên nhóm mới.
      flushSync(() => setParent(null));
      void navigate(`/groups/${group_id}`);
    }} />}
  </section>;
}

// "Lịch quét và chặn ứng dụng", từ tên các mục chưa lưu.
function unsavedText(labels: ReadonlySet<string>): string {
  return [...labels].map((label, index) => index === 0 ? label : lowerFirst(label)).join(" và ");
}

// Vì sao nhóm trên địa chỉ không có trong cây. Không hỏi server về nhóm đó: hỏi nhóm ngoài phạm vi là một dòng kiểm toán.
function missingGroup(tree: GroupTree | undefined, groupID: string): string {
  const deleted = tree?.deleted.find((group) => group.group_id === groupID);
  if (deleted) return `Nhóm ${deleted.name} đã bị xoá lúc ${machineTime(deleted.deleted_at)}.`;
  return "Không tìm thấy nhóm này. Nhóm không có, hoặc nằm ngoài phạm vi của bạn.";
}
