import { useQuery } from "@tanstack/react-query";
import type { ReactNode } from "react";
import { useAuth } from "../auth/auth-provider";
import { FormAlert } from "../components/auth-form";
import { Button } from "../components/ui/button";
import { groupPolicySchema, policyStateLabels, type PolicyState } from "../groups/contracts";
import { policyIcons } from "../groups/policy-icons";

const badgeClass = "inline-flex items-center gap-1.5 rounded-full px-2 py-1 text-xs font-semibold whitespace-nowrap";
const colors: Readonly<Record<PolicyState, string>> = {
  applied: "bg-emerald-500/12",
  pending: "bg-foreground/8",
  failed: "bg-destructive/8 text-destructive",
  unsupported: "bg-foreground/8",
};

// Trạng thái áp dụng policy của một Máy (LLD 9.3 mục 21), thêm "Chậm" khi Máy online quá 5 phút mà chưa áp.
export function PolicyBadge({ state, slow }: { state: PolicyState; slow: boolean }) {
  const Icon = policyIcons[state];
  return <span className="inline-flex flex-wrap gap-1">
    <span className={`${badgeClass} ${colors[state]}`}><Icon aria-hidden="true" className="size-3.5 shrink-0" />{policyStateLabels[state]}</span>
    {slow && <span className={`${badgeClass} bg-amber-500/15`}><policyIcons.slow aria-hidden="true" className="size-3.5 shrink-0" />Chậm</span>}
  </span>;
}

// Policy của một nhóm: phần riêng, phần đang có hiệu lực và nhóm nguồn. Khoá truy vấn nằm dưới "machines" để dùng chung nhịp
// tải lại và nút Làm mới của trang Máy. groupID rỗng là chưa chọn nhóm nào nên chưa hỏi.
export function useGroupPolicy(groupID: string) {
  const { request } = useAuth();
  return useQuery({
    queryKey: ["machines", "group-policy", groupID],
    enabled: groupID !== "",
    queryFn: async ({ signal }) => groupPolicySchema.parse(await request<unknown>(`/agent-groups/${groupID}/policy`, { signal })),
  });
}

// Lời báo khi không đọc được lịch của nhóm, kèm nút thử lại.
export function GroupPolicyError({ policy }: { policy: ReturnType<typeof useGroupPolicy> }): ReactNode {
  return policy.isError && <div className="space-y-2">
    <FormAlert>Chưa đọc được lịch của nhóm.</FormAlert>
    <Button variant="outline" disabled={policy.isFetching} onClick={() => void policy.refetch()}>Thử lại lịch của nhóm</Button>
  </div>;
}
