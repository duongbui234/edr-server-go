import { useQuery } from "@tanstack/react-query";
import { Link } from "react-router";
import { useAuth } from "../auth/auth-provider";
import { FormAlert } from "../components/auth-form";
import { machineTime } from "../machines/contracts";
import { ruleErrorMessage, ruleSchema, scanListSchema } from "../rules/contracts";
import { iocRuleID } from "./contracts";

// Nhịp đọc lại, như trang Luật: người khác tạm dừng hay chạy lại luật thì trang này theo kịp.
const refresh = { refetchInterval: 30_000, refetchIntervalInBackground: false, refetchOnWindowFocus: true };

// Cho biết IoC có đang được đối chiếu không (06.17 mục 9): luật "Đối chiếu IoC" đang tạm dừng, hay còn đoạn
// lúc tạm dừng chưa ai quét bù. Có danh sách mà không đối chiếu thì người nhập tưởng đã được canh. Đang chạy
// bình thường thì không hiện gì. Đọc bằng hai tuyến của trang Luật, vai trò nào cũng xem được.
export function MatchingStatus() {
  const { request } = useAuth();
  // Khoá bắt đầu bằng "ioc" để trang đọc lại cùng các phần khác sau mỗi thao tác.
  const rule = useQuery({
    queryKey: ["ioc", "rule"],
    queryFn: async ({ signal }) => ruleSchema.parse(await request<unknown>(`/rules/${iocRuleID}`, { signal })),
    ...refresh,
  });
  const scans = useQuery({
    queryKey: ["ioc", "scans"],
    queryFn: async ({ signal }) => scanListSchema.parse(await request<unknown>(`/rules/${iocRuleID}/scans`, { signal })),
    ...refresh,
  });
  const failure = rule.error ?? scans.error;
  const paused = rule.data?.mode === "paused";
  const from = rule.data?.health?.scanned_to; // Lúc tạm dừng, mốc của luật đứng ở đây.
  // Đoạn đã quét bù xong thì hết thiếu; đoạn đã bỏ qua là quyết định của người, không nhắc lại.
  const missed = scans.data?.items.filter((scan) => scan.kind === "gap" && scan.reason === "paused"
    && (scan.state === "waiting" || scan.state === "active")) ?? [];
  if (!failure && !paused && missed.length === 0) return null;

  const open = <Link className="font-semibold underline" to={`/rules/${iocRuleID}`}>Mở luật Đối chiếu IoC</Link>;
  return <section aria-label="Tình trạng đối chiếu" className="space-y-2">
    {failure && <FormAlert>Chưa biết IoC có đang được đối chiếu hay không. {ruleErrorMessage(failure)}</FormAlert>}
    {paused && <FormAlert>
      <div>
        Luật Đối chiếu IoC đang tạm dừng: IoC chưa được đối chiếu.
        {from && ` Sự kiện vào kho từ ${machineTime(from)} chưa được xét.`} {open}
      </div>
    </FormAlert>}
    {missed.length > 0 && <FormAlert>
      <div>
        Sự kiện vào kho trong lúc luật tạm dừng chưa được đối chiếu:
        <ul className="list-disc pl-5">
          {missed.map((gap) => <li key={gap.scan_id}>
            {machineTime(gap.from)} – {machineTime(gap.to)}{gap.state === "active" ? " (đang quét bù)" : ""}
          </li>)}
        </ul>
        {open}
      </div>
    </FormAlert>}
  </section>;
}
