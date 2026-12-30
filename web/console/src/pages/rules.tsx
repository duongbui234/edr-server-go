import { keepPreviousData, QueryClient, QueryClientProvider, useInfiniteQuery } from "@tanstack/react-query";
import { RefreshCw } from "lucide-react";
import { useRef, useState } from "react";
import { Link, useLocation, useParams, useSearchParams } from "react-router";
import { showsOldData } from "../alerts/contracts";
import { Severity } from "../alerts/labels";
import { useSessionActivity } from "../auth/activity";
import { useAuth } from "../auth/auth-provider";
import { FormAlert } from "../components/auth-form";
import { Button, buttonVariants } from "../components/ui/button";
import { machineTime } from "../machines/contracts";
import { useCanWriteRules } from "../rules/access";
import {
  duration, groupedBy, modeLabels, ruleErrorMessage, ruleListSchema, ruleState, schedule, sourceLabels, usesIocList,
  type Rule,
} from "../rules/contracts";
import { RuleDetail } from "../rules/detail";
import { RuleEditor } from "../rules/editor";
import { listFilters, RuleFilters } from "../rules/filters";
import { PackageWarnings } from "../rules/package-warnings";
import { RuleStateBadge, stateRowClasses } from "../rules/state";
import { RuleTabs } from "../rules/tabs";

const columns = ["Tình trạng", "Luật", "Chế độ", "Truy vấn", "Cách gộp", "Mức độ", "Lần chạy cuối", "Khớp hôm nay"];
const number = new Intl.NumberFormat("vi-VN");

// Lần chạy xong gần nhất. Luật không quét kho thì không có mốc này.
function lastRun({ health }: Rule): string {
  if (!health) return "—";
  return health.last_ok_at ? machineTime(health.last_ok_at) : "Chưa chạy lần nào";
}

// Các luật hệ thống đang canh, mỗi lượt đọc một trang (06.16 mục 10 và 25). Server xếp luật đang lỗi và chậm lịch đứng
// đầu; chúng có nhãn và nền riêng, để không lẫn với luật chạy tốt. Mọi vai trò xem như nhau; chỉ người được viết luật
// thấy nút tạo.
function RuleList() {
  const { request } = useAuth();
  const canWrite = useCanWriteRules();
  const [params, setParams] = useSearchParams();
  const filters = listFilters(params);
  const view = filters.toString(); // Đổi bộ lọc thì chuỗi này đổi, và danh sách được đọc lại từ trang đầu.
  // Khối kết quả, nhận tiêu điểm khi nút vừa bấm biến mất.
  const results = useRef<HTMLDivElement>(null);
  const list = useInfiniteQuery({
    queryKey: ["rules", view],
    initialPageParam: "", // Mốc của trang đầu là rỗng.
    queryFn: async ({ pageParam, signal }) => {
      const query = new URLSearchParams(filters);
      if (pageParam) query.set("page_token", pageParam);
      const search = query.toString();
      return ruleListSchema.parse(await request<unknown>(search ? `/rules?${search}` : "/rules", { signal }));
    },
    getNextPageParam: (page) => page.next_page_token || undefined, // undefined: không còn trang nào.
    // Giữ danh sách cũ trong lúc đọc bộ lọc mới, để trang không nhảy và ô chọn gói không mất các lựa chọn.
    placeholderData: keepPreviousData,
    // Tình trạng chạy đổi liên tục, nên trang tự đọc lại khi tab đang hiện: đọc lại mọi trang đã mở, mỗi trang một
    // lượt nối nhau bằng mốc mới.
    refetchInterval: 30_000,
    refetchIntervalInBackground: false,
    refetchOnWindowFocus: true,
  });
  const data = showsOldData(list.error) ? list.data : undefined;
  const first = data?.pages[0]; // Ba số đếm và danh sách gói lấy từ trang đầu.
  // Luật đổi hạng giữa hai lượt đọc trang có thể nằm ở cả hai trang; Map giữ một dòng, ở chỗ gặp đầu tiên.
  const rules = data && [...new Map(data.pages.flatMap((page) => page.items).map((rule) => [rule.rule_id, rule])).values()];
  const problems = first && [first.failing > 0 && `${number.format(first.failing)} luật đang lỗi`,
    first.behind > 0 && `${number.format(first.behind)} luật chậm lịch`].filter(Boolean).join(", ");
  const updated = list.dataUpdatedAt ? new Date(list.dataUpdatedAt).toISOString() : null;

  // Hiện hoặc ẩn luật Nháp không còn trong gói. Nút vừa bấm biến mất nên tiêu điểm chuyển về khối kết quả.
  function showDropped(show: boolean) {
    const next = new URLSearchParams(filters);
    if (show) next.set("dropped_drafts", "true");
    else next.delete("dropped_drafts");
    results.current?.focus({ preventScroll: true });
    setParams(next);
  }

  async function more() {
    if (list.isFetchingNextPage) return; // Nút tắt bằng aria-disabled nên vẫn bấm được.
    const result = await list.fetchNextPage();
    if (!result.hasNextPage) results.current?.focus({ preventScroll: true }); // Nút Xem thêm vừa biến mất.
  }

  return <section aria-labelledby="page-heading" className="space-y-4">
    <div className="flex flex-wrap items-center justify-between gap-3">
      <h1 id="page-heading" tabIndex={-1} className="page-title">Luật</h1>
      <div className="flex flex-wrap items-center gap-3">
        <p className="text-sm text-muted-foreground">
          Danh sách cập nhật lúc {updated ? <time dateTime={updated}>{machineTime(updated)}</time> : "—"}
        </p>
        <Button variant="outline" onClick={() => void list.refetch()}><RefreshCw aria-hidden="true" />Làm mới</Button>
        {canWrite && <Link className={buttonVariants()} to="/rules/new">Tạo luật</Link>}
      </div>
    </div>
    <RuleTabs />
    <RuleFilters filters={filters} packageNames={first?.package_names ?? []} onApply={setParams} />
    {list.isError && <div className="space-y-2">
      <FormAlert>{ruleErrorMessage(list.error)}{rules ? " Danh sách bên dưới là lần đọc trước." : ""}</FormAlert>
      {!rules && <Button variant="outline" onClick={() => void list.refetch()}>Thử lại</Button>}
    </div>}
    <div ref={results} tabIndex={-1} aria-busy={list.isPlaceholderData} className="space-y-4">
      {!first || !rules ? !list.isError && <p role="status">Đang tải luật…</p> : <>
        {rules.length === 0 ? <p role="status">
          {filters.has("package") || filters.has("name") ? "Không có luật nào khớp bộ lọc."
            : first.dropped_drafts > 0 ? "Không có luật nào đang hiện." : "Chưa có luật nào."}
        </p> : <>
          <p role="status" className="text-sm font-semibold">
            {problems ? `${problems}.` : "Không có luật đang lỗi hay chậm lịch."}
          </p>
          <RuleTable rules={rules} />
          {list.hasNextPage && !list.isPlaceholderData && <div className="flex flex-wrap items-center gap-3">
            <p className="text-sm text-muted-foreground">Đang hiện {number.format(rules.length)} trong {number.format(first.total)} luật.</p>
            <Button variant="outline" aria-disabled={list.isFetchingNextPage} onClick={() => void more()}>
              {list.isFetchingNextPage ? "Đang tải…" : "Xem thêm"}
            </Button>
          </div>}
        </>}
        {first.dropped_drafts > 0 && <div className="flex flex-wrap items-center gap-3 text-sm">
          <p>{number.format(first.dropped_drafts)} luật Nháp không còn trong gói đang ẩn.</p>
          <Button variant="outline" onClick={() => showDropped(true)}>Hiện</Button>
        </div>}
        {/* Lọc theo gói thì server luôn liệt kê các luật này, nên không có gì để ẩn. */}
        {filters.has("dropped_drafts") && !filters.has("package") && <div className="flex flex-wrap items-center gap-3 text-sm">
          <p>Đang hiện cả luật Nháp không còn trong gói.</p>
          <Button variant="outline" onClick={() => showDropped(false)}>Ẩn</Button>
        </div>}
      </>}
    </div>
  </section>;
}

// Bảng luật theo đúng thứ tự server trả.
function RuleTable({ rules }: { rules: Rule[] }) {
  return <div role="region" aria-label="Danh sách luật" tabIndex={0} className="overflow-auto rounded-lg border border-border bg-card">
    <table className="w-full min-w-[68rem] text-left text-sm">
      <caption className="sr-only">Danh sách luật, luật đang lỗi và chậm lịch đứng đầu</caption>
      <thead className="bg-muted text-muted-foreground">
        <tr>{columns.map((column) => <th key={column} scope="col" className="px-3 py-3 text-xs font-semibold">{column}</th>)}</tr>
      </thead>
      <tbody>
        {rules.map((rule) => <tr key={rule.rule_id} className={`border-t border-border align-top ${stateRowClasses[ruleState(rule)]}`}>
          <td className="max-w-56 px-3 py-2.5 wrap-anywhere"><RuleStateBadge rule={rule} /></td>
          <td className="px-3 py-2.5 wrap-anywhere">
            <Link className="font-semibold text-primary underline" to={`/rules/${rule.rule_id}`}>{rule.name}</Link>
            <span className="block text-xs text-muted-foreground">{sourceLabels[rule.source]} · Phiên bản {rule.version}</span>
            {rule.package && <span className="block text-xs text-muted-foreground">
              Gói {rule.package.name}, phiên bản {rule.package.version}
            </span>}
            <PackageWarnings rule={rule} />
          </td>
          <td className="px-3 py-2.5">{modeLabels[rule.mode]}</td>
          <td className="max-w-80 px-3 py-2.5 wrap-anywhere">
            {rule.query && <code className="text-xs">{rule.query}</code>}
            {usesIocList(rule) && <span className="block text-xs">
              So sự kiện với <Link className="text-primary underline" to="/ioc">Danh sách IoC</Link>
            </span>}
            <span className="block text-xs text-muted-foreground">{schedule(rule)}</span>
          </td>
          <td className="px-3 py-2.5 wrap-anywhere">
            {groupedBy(rule)}
            <span className="block text-xs text-muted-foreground">mỗi cảnh báo gộp trong {duration(rule.group_seconds)}</span>
          </td>
          <td className="px-3 py-2.5">
            {rule.severity_id ? <Severity id={rule.severity_id} /> : "Lấy từ sự kiện"}
            <span className="block text-xs text-muted-foreground">Điểm {rule.risk_score}</span>
          </td>
          <td className="px-3 py-2.5">{lastRun(rule)}</td>
          <td className="px-3 py-2.5">{number.format(rule.matches_today)}</td>
        </tr>)}
      </tbody>
    </table>
  </div>;
}

// Bộ đệm chỉ sống khi trang có phiên. Không tự thử lại: lỗi phải hiện ngay. editing: đường dẫn tạo, sửa hay
// nhân bản.
export function RulesPage({ editing = false }: { editing?: boolean }) {
  const { ruleID } = useParams();
  const { search } = useLocation();
  const { signalActivity } = useSessionActivity();
  const [client] = useState(() => new QueryClient({
    defaultOptions: { queries: { retry: false, gcTime: 0, refetchOnWindowFocus: false, refetchOnReconnect: false } },
  }));
  // Bấm bằng chuột hay phím đều phát sự kiện click, nên một chỗ này đủ cho mọi thao tác của trang.
  return <QueryClientProvider client={client}><div onClick={signalActivity}>
    {editing ? <RuleEditor key={`${ruleID ?? "new"}${search}`} ruleID={ruleID} />
      : ruleID ? <RuleDetail key={ruleID} ruleID={ruleID} /> : <RuleList />}
  </div></QueryClientProvider>;
}
