// Địa chỉ trang Máy lọc theo một nhóm (gồm nhóm con), thêm trạng thái policy khi có (LLD 9.3 mục 26).
import type { PolicyState, UpgradeCounts } from "./contracts";

export function groupMachinesPath(groupID: string, state?: PolicyState | "slow"): string {
  const query = new URLSearchParams({ group_id: groupID });
  if (state === "slow") query.set("policy_slow", "true");
  else if (state) query.set("policy_state", state);
  return `/machines?${query}`;
}

// Như trên, lọc theo trạng thái nâng cấp Agent (06.21 mục 15).
export function groupUpgradesPath(groupID: string, state: keyof UpgradeCounts): string {
  return `/machines?${new URLSearchParams({ group_id: groupID, upgrade_state: state })}`;
}
