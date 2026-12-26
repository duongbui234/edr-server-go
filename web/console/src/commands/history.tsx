import { useQuery } from "@tanstack/react-query";
import { Link } from "react-router";
import { showsOldData } from "../alerts/contracts";
import { useAuth } from "../auth/auth-provider";
import { FormAlert } from "../components/auth-form";
import { Button } from "../components/ui/button";
import { machineTime } from "../machines/contracts";
import { commandListErrorMessage, commandListSchema, commandOutcome, commandTitle } from "./contracts";
import { CommandStateBadge } from "./state";

const shown = 10; // Số lệnh mới nhất hiện ở ngăn Máy (LLD 9.3 mục 9).

// Mục "Lịch sử lệnh" của ngăn chi tiết Máy, gồm cả lệnh của các bản cài cũ. Khoá truy vấn nằm dưới "machines" để dùng
// chung nhịp tải lại và nút Làm mới của trang Máy.
export function MachineCommands({ machineID }: { machineID: string }) {
  const { request } = useAuth();
  const list = useQuery({
    queryKey: ["machines", "commands", machineID],
    queryFn: async ({ signal }) => commandListSchema.parse(
      await request<unknown>(`/commands?${new URLSearchParams({ machine_id: machineID, limit: String(shown) })}`, { signal })),
  });
  const items = showsOldData(list.error) ? list.data?.items : undefined;
  return <>
    {list.isPending && <p role="status" className="text-sm text-muted-foreground">Đang tải lịch sử lệnh…</p>}
    {items?.length === 0 && <p className="text-sm text-muted-foreground">Chưa có lệnh nào.</p>}
    {items && items.length > 0 && <>
      <ul aria-label="Lịch sử lệnh" className="space-y-2 text-sm">
        {items.map((command) => {
          const created = machineTime(command.created_at);
          const outcome = commandOutcome(command);
          return <li key={command.command_id} className="rounded border border-border px-2.5 py-2">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <Link className="min-w-0 wrap-anywhere text-primary underline" to={`/commands/${command.command_id}`}>
                {commandTitle(command)}<span className="sr-only"> lúc {created}</span></Link>
              <CommandStateBadge state={command.state} />
            </div>
            {outcome && <p className="mt-1 wrap-anywhere">{outcome}</p>}
            <p className="mt-1 text-xs wrap-anywhere text-muted-foreground">{created} · {command.created_by_name}</p>
          </li>;
        })}
      </ul>
      <Link className="text-sm text-primary underline" to={`/commands?${new URLSearchParams({ machine_id: machineID })}`}>Mọi lệnh của Máy này</Link>
    </>}
    {list.isError && <>
      <FormAlert>{commandListErrorMessage(list.error)}</FormAlert>
      <Button variant="outline" onClick={() => void list.refetch()}>Thử lại lịch sử lệnh</Button>
    </>}
  </>;
}
