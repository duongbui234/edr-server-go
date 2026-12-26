import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { useDeferredValue, useEffect, useRef, useState, type KeyboardEvent, type SubmitEvent } from "react";
import { z } from "zod";
import { apiErrorMessage, type QueryProblem } from "../api";
import { useAuth } from "../auth/auth-provider";
import { FormAlert, FormField } from "../components/auth-form";
import { Button } from "../components/ui/button";
import { Input } from "../components/ui/input";
import { GroupSelect } from "../groups/group-select";
import { lifecycleLabels, machineDetailSchema, machineListSchema } from "../machines/contracts";
import { QueryField } from "../rules/query-field";
import { eventClasses, eventFilterParams, filterLocalTime } from "./contracts";

// Lớp Tailwind của ô chọn, cùng cỡ và viền với Input để hàng lọc thẳng hàng.
const selectClass = "min-h-10 w-full rounded-[7px] border border-input bg-card px-3 text-sm text-foreground";

// Enter gửi form như ô tìm kiếm; Shift+Enter xuống dòng. Đang gõ dở bằng bộ gõ tiếng Việt thì Enter là của
// bộ gõ.
function submitOnEnter(event: KeyboardEvent<HTMLTextAreaElement>) {
  if (event.key !== "Enter" || event.shiftKey || event.nativeEvent.isComposing) return;
  event.preventDefault();
  event.currentTarget.form?.requestSubmit();
}

// params là câu và bộ lọc đã áp dụng trong URL. Người dùng tìm Máy qua API Máy rồi
// chọn một Agent trong lịch sử. onApply nhận bộ lọc đã đổi sang giờ UTC. problems
// là chỗ sai mà server báo cho đúng câu trong URL.
export function EventFilters({ params, problems, onApply }: {
  params: URLSearchParams; problems: readonly QueryProblem[]; onApply: (next: URLSearchParams) => void;
}) {
  const { request } = useAuth();
  const applied = params.get("q") ?? "";
  const [query, setQuery] = useState(applied);
  const queryBox = useRef<HTMLTextAreaElement>(null);
  // Vị trí chỗ sai chỉ đúng với câu đã gửi, nên câu đổi thì bỏ gạch.
  const shown = query === applied ? problems : [];
  // Câu bị từ chối thì đưa tiêu điểm về ô, để trình đọc màn hình đọc chỗ sai đi kèm.
  useEffect(() => {
    if (problems.length > 0) queryBox.current?.focus();
  }, [problems]);
  const [machineID, setMachineID] = useState(params.get("machine_id") ?? "");
  const [agentID, setAgentID] = useState(params.get("agent_id") ?? "");
  const [groupID, setGroupID] = useState(params.get("group_id") ?? "");
  const [classUID, setClassUID] = useState(params.get("class_uid") ?? "");
  const [basis, setBasis] = useState(params.get("time_basis") ?? "event");
  const [from, setFrom] = useState(filterLocalTime(params.get("from")));
  const [to, setTo] = useState(filterLocalTime(params.get("to")));
  const [search, setSearch] = useState("");
  const [error, setError] = useState("");
  const q = useDeferredValue(search.trim());

  // Tìm Máy theo chuỗi người dùng gõ, qua API Máy. Chỉ gọi khi đã có chữ:
  // chuỗi rỗng sẽ liệt kê mọi Máy, không giúp chọn mà tốn một lượt đọc.
  const machines = useInfiniteQuery({
    queryKey: ["event-filter-machines", q],
    enabled: q !== "",
    initialPageParam: null as string | null,
    queryFn: async ({ signal, pageParam }) => {
      const query = new URLSearchParams({ q });
      if (pageParam) query.set("cursor", pageParam);
      return machineListSchema.parse(await request<unknown>(`/machines?${query}`, { signal }));
    },
    getNextPageParam: (page) => page.next_cursor,
  });
  // Đọc chi tiết Máy đã chọn để lấy lịch sử bản cài. Chỉ gọi khi machineID
  // là UUID: giá trị trong URL do người dùng sửa được, chuỗi hỏng sẽ chỉ nhận
  // 400 từ API.
  const machine = useQuery({
    queryKey: ["event-filter-machine", machineID],
    enabled: z.uuid().safeParse(machineID).success,
    queryFn: async ({ signal }) => machineDetailSchema.parse(await request<unknown>(`/machines/${machineID}`, { signal })),
  });
  const options = machines.isError ? [] : machines.data?.pages.flatMap((page) => page.items) ?? [];
  const history = machine.isError ? [] : machine.data?.installations ?? [];
  // Khi chọn Máy từ danh sách, mặc định bản cài hiện hành. Liên kết từ lịch sử
  // đã mang agent_id: giữ nguyên kể cả khi bản cài đó đã được thay thế.
  const selected = agentID || machine.data?.agent_id || history[0]?.agent_id || "";

  // Chỉ gửi hoạt động khi người dùng áp dụng bộ lọc. Các GET tìm Máy và
  // tra cứu vẫn thụ động. Nếu phiên hết hạn, AuthProvider chuyển về đăng nhập.
  function apply(event: SubmitEvent<HTMLFormElement>) {
    event.preventDefault();
    setError("");
    if (machineID && !selected) {
      setError("Hãy chọn bản cài của Máy.");
      return;
    }
    let next: URLSearchParams;
    try {
      next = eventFilterParams({ query, agentID: selected, groupID, classUID, basis, from, to });
    } catch (error) {
      setError(error instanceof Error ? error.message : "Bộ lọc tra cứu không hợp lệ.");
      return;
    }
    if (machineID) next.set("machine_id", machineID);
    if (event.isTrusted) {
      void request<void>("/auth/session/activity", { method: "POST" }).catch(() => {});
    }
    onApply(next);
  }

  return <form className="space-y-3 rounded-lg border border-border bg-card p-4" onSubmit={apply}>
    <QueryField id="event-query" query={query} problems={shown} ref={queryBox}
      value={query} onChange={(event) => setQuery(event.target.value)} onKeyDown={submitOnEnter}
      help={<>Ví dụ <code>process.name="certutil.exe" user.name!=system</code>. Để trống để xem mọi sự kiện. Thêm{" "}
        <code>| stats count by user.name</code> để đếm. Enter để tìm, Shift+Enter để xuống dòng.</>} />
    <div className="grid items-start gap-3 sm:grid-cols-2 lg:grid-cols-5">
      <FormField id="event-find-machine" label="Tìm Máy">
        <Input id="event-find-machine" type="search" placeholder="Tên hoặc ID Máy" value={search} onChange={(event) => setSearch(event.target.value)} />
      </FormField>
      <FormField id="event-machine" label="Máy">
        <select id="event-machine" className={selectClass} value={machineID} onChange={(event) => {
          setMachineID(event.target.value);
          setAgentID("");
        }}>
          <option value="">Tất cả Máy</option>
          {machineID && !options.some((option) => option.machine_id === machineID) && <option value={machineID}>
            {machine.isError ? machineID : machine.data?.hostname || machineID}
          </option>}
          {options.map((option) => <option key={option.machine_id} value={option.machine_id}>{option.hostname} · {option.machine_id}</option>)}
        </select>
      </FormField>
      <div className="sm:col-span-2 lg:col-span-3">
        <FormField id="event-installation" label="Bản cài">
          <select id="event-installation" className={selectClass} value={selected} onChange={(event) => setAgentID(event.target.value)}>
            {!machineID && <option value="">Tất cả bản cài</option>}
            {machineID && !selected && <option value="">{machine.isPending ? "Đang tải bản cài…" : "Chưa có bản cài"}</option>}
            {selected && !history.some((installation) => installation.agent_id === selected) && <option value={selected}>{selected}</option>}
            {history.map((installation) => <option key={installation.agent_id} value={installation.agent_id}>
              {installation.agent_id} · {lifecycleLabels[installation.lifecycle]}
            </option>)}
          </select>
        </FormField>
      </div>
      <GroupSelect id="event-group" filterBy="received" value={groupID} onChange={(event) => setGroupID(event.target.value)} />
      <FormField id="event-class" label="Loại sự kiện">
        <select id="event-class" className={selectClass} value={classUID} onChange={(event) => setClassUID(event.target.value)}>
          <option value="">Tất cả loại</option>
          {classUID && !eventClasses[Number(classUID)] && <option value={classUID}>OCSF {classUID}</option>}
          {Object.entries(eventClasses).map(([id, label]) => <option key={id} value={id}>{label}</option>)}
        </select>
      </FormField>
      <FormField id="event-time-basis" label="Mốc thời gian">
        <select id="event-time-basis" className={selectClass} value={basis} onChange={(event) => setBasis(event.target.value)}>
          <option value="event">Giờ phát sinh</option>
          <option value="received">Giờ nhận</option>
        </select>
      </FormField>
      <FormField id="event-from" label="Từ giờ">
        <Input id="event-from" type="datetime-local" step="0.001" value={from} onChange={(event) => setFrom(event.target.value)} />
      </FormField>
      <FormField id="event-to" label="Đến giờ">
        <Input id="event-to" type="datetime-local" step="0.001" value={to} onChange={(event) => setTo(event.target.value)} />
      </FormField>
    </div>
    {q && machines.isPending && <p role="status" className="text-sm text-muted-foreground">Đang tìm Máy…</p>}
    {q && machines.isSuccess && options.length === 0 && <p role="status" className="text-sm text-muted-foreground">Không tìm thấy Máy phù hợp.</p>}
    {machines.isError && <FormAlert>{apiErrorMessage(machines.error)} <Button variant="outline" onClick={() => void machines.refetch()}>Thử lại tìm Máy</Button></FormAlert>}
    {machines.hasNextPage && !machines.isError && <Button variant="outline" disabled={machines.isFetchingNextPage} onClick={() => void machines.fetchNextPage()}>
      {machines.isFetchingNextPage ? "Đang tải…" : "Tải thêm Máy"}
    </Button>}
    {machine.isError && <FormAlert>{apiErrorMessage(machine.error)}</FormAlert>}
    {error && <FormAlert>{error}</FormAlert>}
    <div className="flex flex-wrap items-center justify-between gap-2">
      <p className="text-xs text-muted-foreground">Giờ theo trình duyệt. Mặc định tra cứu 24 giờ gần nhất.</p>
      <Button type="submit">Tìm</Button>
    </div>
  </form>;
}
