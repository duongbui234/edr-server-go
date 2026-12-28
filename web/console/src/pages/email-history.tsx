import { zodResolver } from "@hookform/resolvers/zod";
import { QueryClient, QueryClientProvider, useInfiniteQuery, useQuery, useQueryClient } from "@tanstack/react-query";
import { RefreshCw, Search } from "lucide-react";
import { Fragment, useEffect, useRef, useState } from "react";
import { useForm } from "react-hook-form";
import { Link } from "react-router";
import { severityLabels } from "../alerts/contracts";
import { ApiError, apiErrorMessage } from "../api";
import { useSessionActivity } from "../auth/activity";
import { useAuth } from "../auth/auth-provider";
import { FormAlert, FormField } from "../components/auth-form";
import { Button, buttonVariants } from "../components/ui/button";
import { Input } from "../components/ui/input";
import {
  historyFilterSchema, historyItemSchema, historyPageSchema, historyReason, historyResults, noFilter, resultLabels,
  ruleOptions, type HistoryAlert, type HistoryEntry, type HistoryFilter,
} from "../email-history/contracts";
import { emailRuleListSchema } from "../email-rules/contracts";

const columns = ["Thời gian", "Quy tắc", "Người nhận", "Cảnh báo", "Mức cao nhất", "Kết quả", "Chi tiết"];
const number = new Intl.NumberFormat("vi-VN");
const dateTime = new Intl.DateTimeFormat("vi-VN", { dateStyle: "short", timeStyle: "medium" });
const formatTime = (value: string) => dateTime.format(new Date(value));
const linkClass = "text-primary underline";
const selectClass = "min-h-10 w-full rounded-[7px] border border-input bg-card px-3 text-sm text-foreground";

// Trang Lịch sử email (06.22 mục 26), chỉ cho Administrator được quản mọi nhóm; mở từ trang Tích hợp hay trang
// Quy tắc email. Server là nơi quyết quyền: người bị giới hạn nhóm nhận 403.
export function EmailHistoryPage() {
  // Bấm và gõ là người dùng đang thao tác nên phiên được gia hạn.
  const { signalActivity } = useSessionActivity();
  // Bộ đệm chỉ sống khi trang đang mở, để địa chỉ người nhận không ở lại sau khi rời trang hay đổi phiên. Không
  // tự thử lại: lỗi phải hiện ngay, và mỗi lời bị từ chối đều ghi kiểm toán.
  const [client] = useState(() => new QueryClient({
    defaultOptions: { queries: { retry: false, gcTime: 0, refetchOnWindowFocus: false, refetchOnReconnect: false } },
  }));
  return <QueryClientProvider client={client}>
    <div onClick={signalActivity} onChange={signalActivity}><EmailHistory /></div>
  </QueryClientProvider>;
}

// Bộ lọc đang áp dụng. picked nhớ một dòng của quy tắc đang lọc, để quy tắc đã xoá còn tên trong ô chọn cả khi
// kết quả lọc rỗng.
type Applied = { filter: HistoryFilter; picked?: Pick<HistoryEntry, "rule_id" | "rule_name"> };

// Bộ lọc nằm trong state chứ không trên URL: địa chỉ người nhận không nên ở lại trong lịch sử trình duyệt. Trang
// không tự làm mới: chỉ đọc khi mở, khi đổi bộ lọc và khi người dùng bấm.
function EmailHistory() {
  const { request } = useAuth();
  const client = useQueryClient();
  const [applied, setApplied] = useState<Applied>({ filter: noFilter });
  const [opened, setOpened] = useState<ReadonlySet<number>>(new Set()); // Mã các dòng đang mở chi tiết.
  const region = useRef<HTMLDivElement>(null);
  const { filter } = applied;
  const form = useForm<HistoryFilter>({ resolver: zodResolver(historyFilterSchema), defaultValues: noFilter });

  const list = useInfiniteQuery({
    queryKey: ["email-history", filter],
    initialPageParam: "", // Rỗng: trang đầu.
    // Tìm bằng POST để địa chỉ người nhận không nằm trong URL của log truy cập.
    queryFn: async ({ signal, pageParam }) => historyPageSchema.parse(await request<unknown>("/email-history/search", {
      method: "POST", body: { ...filter, page_token: pageParam }, signal,
    })),
    // Mã trang là khoá của dòng cuối, nên thư mới tới không làm lặp hay sót dòng.
    getNextPageParam: (page) => page.next_page_token || undefined,
    staleTime: Infinity,
  });
  const forbidden = list.error instanceof ApiError && list.error.status === 403 && list.error.code !== "CSRF_INVALID";
  // Bị từ chối thì bỏ phần đã đọc: quyền có thể vừa bị rút.
  const entries = forbidden ? undefined : list.data?.pages.flatMap((page) => page.entries);
  const truncated = !forbidden && (list.data?.pages[0]?.waiting_truncated ?? false);

  // Tên quy tắc đang có, cho ô chọn. Chỉ đọc khi đã đọc được lịch sử, để người không có quyền không sinh thêm một
  // lời bị từ chối.
  const rules = useQuery({
    queryKey: ["email-rules"],
    enabled: list.isSuccess,
    queryFn: async ({ signal }) => emailRuleListSchema.parse(await request<unknown>("/email-rules", { signal })),
  });
  const options = ruleOptions(rules.data?.rules.map((rule) => ({ id: rule.rule_id, name: rule.name })),
    [...(entries ?? []), ...(applied.picked ? [applied.picked] : [])]);

  // Server từ chối ô người nhận (luật địa chỉ của nó chặt hơn) thì báo ngay tại ô.
  const rejectedRecipient = list.error instanceof ApiError && list.error.fields.recipient !== undefined;
  const recipientError = form.formState.errors.recipient?.message
    ?? (rejectedRecipient ? "Nhập đầy đủ một địa chỉ email." : undefined);
  const { setFocus } = form;
  useEffect(() => {
    if (rejectedRecipient) setFocus("recipient");
  }, [rejectedRecipient, setFocus]);

  // Đọc lại từ trang đầu với bộ lọc đang áp dụng.
  function refresh() {
    setOpened(new Set());
    void client.resetQueries({ queryKey: ["email-history"] });
  }

  // Áp dụng bộ lọc mới. Bấm "Tìm" với đúng bộ lọc đang xem là muốn đọc lại.
  function apply(next: HistoryFilter) {
    if (next.recipient === filter.recipient && next.rule_id === filter.rule_id && next.result === filter.result) {
      refresh();
      return;
    }
    const picked = entries?.find((entry) => entry.rule_id === next.rule_id)
      ?? (applied.picked?.rule_id === next.rule_id ? applied.picked : undefined);
    setOpened(new Set());
    setApplied({ filter: next, picked });
  }

  function clear() {
    form.reset(noFilter);
    apply(noFilter);
  }

  async function loadMore() {
    const result = await list.fetchNextPage();
    // Hết trang thì nút Tải thêm biến mất; giữ tiêu điểm ở danh sách.
    if (!result.hasNextPage) region.current?.focus({ preventScroll: true });
  }

  function retry() {
    region.current?.focus({ preventScroll: true }); // Nút Thử lại biến mất khi đọc được.
    refresh();
  }

  function toggle(id: number) {
    setOpened((before) => {
      const next = new Set(before);
      if (!next.delete(id)) next.add(id);
      return next;
    });
  }

  const filtered = filter.recipient !== "" || filter.rule_id !== "" || filter.result !== "";

  return <section aria-labelledby="page-heading" className="space-y-4">
    <div className="flex flex-wrap items-center justify-between gap-3">
      <h1 id="page-heading" tabIndex={-1} className="page-title">Lịch sử email</h1>
      <div className="flex flex-wrap items-center gap-2">
        <Link to="/email-rules" className={buttonVariants({ variant: "outline" })}>Quy tắc email</Link>
        {!forbidden && <Button variant="outline" onClick={refresh}><RefreshCw aria-hidden="true" />Làm mới</Button>}
      </div>
    </div>
    {forbidden ? <FormAlert>Lịch sử email chỉ dành cho Administrator được quản mọi nhóm Máy.</FormAlert> : <>
      <p className="text-sm text-muted-foreground">Mỗi dòng là một thư tới một người. Lịch sử giữ 30 ngày.</p>
      <form noValidate aria-label="Lọc lịch sử email" onSubmit={form.handleSubmit(apply)}
        className="grid items-start gap-3 sm:grid-cols-2 lg:grid-cols-[minmax(0,1fr)_minmax(0,14rem)_minmax(0,14rem)_auto]">
        <FormField id="history-recipient" label="Người nhận" error={recipientError}>
          <Input id="history-recipient" type="email" autoComplete="off" spellCheck={false} autoCapitalize="none"
            aria-invalid={recipientError !== undefined}
            aria-describedby={recipientError ? "history-recipient-error" : undefined} {...form.register("recipient")} />
        </FormField>
        <FormField id="history-rule" label="Quy tắc">
          <select id="history-rule" className={selectClass} {...form.register("rule_id")}>
            <option value="">Mọi quy tắc</option>
            {options.map((rule) => <option key={rule.id} value={rule.id}>{rule.name}</option>)}
          </select>
        </FormField>
        <FormField id="history-result" label="Kết quả">
          <select id="history-result" className={selectClass} {...form.register("result")}>
            <option value="">Mọi kết quả</option>
            {historyResults.map((result) => <option key={result} value={result}>{resultLabels[result]}</option>)}
          </select>
        </FormField>
        {/* 1.625rem là chiều cao nhãn cộng khoảng cách, để nút thẳng hàng với ô nhập cả khi có lỗi bên dưới. */}
        <div className="flex gap-2 sm:mt-[1.625rem]">
          <Button type="submit"><Search aria-hidden="true" />Tìm</Button>
          <Button variant="outline" onClick={clear}>Xoá lọc</Button>
        </div>
      </form>
      {entries && <p role="status" className="text-sm text-muted-foreground">
        Đang hiện {number.format(entries.length)} email, mới nhất trước.
      </p>}
      {truncated && <p className="text-sm text-muted-foreground">
        Còn email đang chờ chưa hiện. Lọc theo người nhận hoặc quy tắc để thấy.
      </p>}
      {list.isError && entries && <FormAlert>{apiErrorMessage(list.error)} Danh sách bên dưới là phần đã tải.</FormAlert>}
      <div ref={region} role="region" aria-label="Danh sách email" tabIndex={0}
        className="max-h-[min(70dvh,48rem)] overflow-auto rounded-lg border border-border bg-card">
        {entries && entries.length > 0 ? <table className="w-full min-w-[60rem] text-left text-sm">
          <caption className="sr-only">Lịch sử email, mới nhất trước</caption>
          <thead className="sticky top-0 z-1 bg-muted text-muted-foreground"><tr>
            {columns.map((column) => <th key={column} scope="col" className="px-3 py-3 text-xs font-semibold">{column}</th>)}
          </tr></thead>
          <tbody>
            {entries.map((entry) => <EntryRow key={entry.entry_id} entry={entry} open={opened.has(entry.entry_id)}
              onToggle={() => toggle(entry.entry_id)} />)}
          </tbody>
        </table> : <div className="flex min-h-44 flex-col items-center justify-center gap-3 px-4 py-6 text-center">
          {entries ? <p className="font-semibold">
            {filtered ? "Không có email nào khớp bộ lọc." : "Chưa có email nào trong 30 ngày"}
          </p> : list.isError ? <>
            <FormAlert>Không lấy được lịch sử email.</FormAlert>
            <Button variant="outline" onClick={retry}>Thử lại</Button>
          </> : <p role="status">Đang tải lịch sử email…</p>}
        </div>}
      </div>
      {entries && list.hasNextPage && <Button variant="outline" disabled={list.isFetchingNextPage} onClick={() => void loadMore()}>
        {list.isFetchingNextPage ? "Đang tải…" : "Tải thêm"}
      </Button>}
    </>}
  </section>;
}

// Một dòng của bảng, và hàng chi tiết ngay dưới khi đang mở.
//
// - entry:    dòng từ lời tìm.
// - open:     đang mở chi tiết hay không; trang giữ trạng thái này để đổi bộ lọc thì đóng hết.
// - onToggle: mở hay đóng chi tiết của dòng.
function EntryRow({ entry, open, onToggle }: { entry: HistoryEntry; open: boolean; onToggle: () => void }) {
  // Dòng còn chờ chưa có giờ kết thúc nên hiện giờ xếp thư.
  const at = entry.finished_at ?? entry.created_at;
  const time = formatTime(at);
  const detailID = `email-${entry.entry_id}`;
  // Lý do của thư đã bỏ vì đóng hay gỡ người nhận đã nằm trong tên kết quả.
  const reason = entry.error_code && (entry.result === "failed" || entry.result === "waiting")
    ? historyReason(entry.error_code) : "";
  return <Fragment>
    <tr className="border-t border-border align-top hover:bg-muted">
      <td className="px-3 py-2.5 whitespace-nowrap">
        {entry.finished_at === null && <span className="text-muted-foreground">Xếp lúc </span>}
        <time dateTime={at}>{time}</time>
      </td>
      <td className="max-w-48 px-3 py-2.5 wrap-anywhere">{entry.rule_name}</td>
      <td className="px-3 py-2.5 wrap-anywhere">{entry.recipient}</td>
      <td className="px-3 py-2.5">{entry.notice ? "Báo nhóm không còn" : number.format(entry.alert_count)}</td>
      <td className="px-3 py-2.5">{entry.notice ? "—" : severityLabels[entry.top_severity] ?? `OCSF ${entry.top_severity}`}</td>
      <td className="px-3 py-2.5">
        <span className={entry.result === "failed" ? "font-semibold text-destructive" : undefined}>{resultLabels[entry.result]}</span>
        {reason && <span className="block text-xs text-muted-foreground">{reason}</span>}
      </td>
      <td className="px-3 py-2.5">
        <Button variant="outline" aria-expanded={open} aria-controls={open ? detailID : undefined} onClick={onToggle}>
          {/* Tên đủ để trình đọc màn hình phân biệt các nút giống nhau. */}
          Chi tiết<span className="sr-only"> email tới {entry.recipient}, quy tắc {entry.rule_name}, {time}</span>
        </Button>
      </td>
    </tr>
    {open && <tr id={detailID} className="bg-muted/50">
      <td colSpan={columns.length} className="px-3 py-3"><EntryDetail entryID={entry.entry_id} /></td>
    </tr>}
  </Fragment>;
}

// Nội dung một thư: các cảnh báo (hay lời báo nhóm), lý do và số lượt. Đọc lúc mở, từng trang 100 mục.
// entryID là mã dòng của lời tìm; dòng đã bị dọn từ đó thì server trả 404.
function EntryDetail({ entryID }: { entryID: number }) {
  const { request } = useAuth();
  const detail = useInfiniteQuery({
    queryKey: ["email-history", "item", entryID],
    initialPageParam: "",
    queryFn: async ({ signal, pageParam }) => historyItemSchema.parse(await request<unknown>(
      `/email-history/${entryID}${pageParam ? `?page_token=${encodeURIComponent(pageParam)}` : ""}`, { signal })),
    getNextPageParam: (page) => page.next_page_token || undefined,
    staleTime: Infinity,
  });
  const first = detail.data?.pages[0];
  if (!first) {
    if (!detail.isError) return <p role="status">Đang tải chi tiết…</p>;
    // Dòng đã đổi hay đã bị dọn từ lúc liệt kê.
    const gone = detail.error instanceof ApiError && detail.error.status === 404;
    return <FormAlert>{gone ? "Không còn email này trong lịch sử. Bấm Làm mới để đọc lại." : "Không lấy được chi tiết email."}</FormAlert>;
  }
  const alerts = detail.data?.pages.flatMap((page) => page.alerts) ?? [];
  const { entry, smtp_code: smtpCode, attempts } = first;
  return <div className="space-y-2">
    {entry.error_code && <p>Lý do: {historyReason(entry.error_code)}{smtpCode > 0 && ` (mã máy chủ thư ${smtpCode})`}</p>}
    {attempts > 0 && <p>Đã thử {number.format(attempts)} lượt liền nhau chưa được.</p>}
    <ul aria-label="Nội dung thư" className="space-y-1">
      {alerts.map((alert, index) => <li key={alert.alert_id || index} className="wrap-anywhere"><AlertLine alert={alert} /></li>)}
    </ul>
    {detail.hasNextPage && <Button variant="outline" disabled={detail.isFetchingNextPage} onClick={() => void detail.fetchNextPage()}>
      {detail.isFetchingNextPage ? "Đang tải…" : "Tải thêm cảnh báo"}
    </Button>}
    {detail.isError && <FormAlert>Không lấy được phần còn lại.</FormAlert>}
  </div>;
}

// Một mục của thư (alert) thành một dòng chữ. Cảnh báo có liên kết tới trang của nó; thư báo thì không.
function AlertLine({ alert }: { alert: HistoryAlert }) {
  const facts = [
    alert.notice_group ? "" : severityLabels[alert.severity_id] ?? `OCSF ${alert.severity_id}`,
    alert.hostnames.join(", "),
    `khớp lúc ${formatTime(alert.matched_at)}`,
    alert.closed ? "đã đóng" : "",
    alert.unknown_attempts > 0 ? `${number.format(alert.unknown_attempts)} lượt không rõ máy chủ thư đã nhận chưa` : "",
    alert.error_code ? historyReason(alert.error_code) : "",
  ].filter(Boolean);
  return <>
    {alert.notice_group ? <span>Nhóm “{alert.notice_group}” không còn</span>
      : <Link className={linkClass} to={`/alerts/${alert.alert_id}`}>{alert.detection_name || "Cảnh báo"}</Link>}
    <span className="text-muted-foreground"> · {facts.join(" · ")}</span>
  </>;
}
