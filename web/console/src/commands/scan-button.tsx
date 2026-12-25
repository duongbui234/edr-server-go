import { ScanSearch } from "lucide-react";
import { useId, useState } from "react";
import { Button } from "../components/ui/button";
import type { MachineDetail } from "../machines/contracts";
import { useCanSendCommands } from "./access";
import { scanBlock } from "./contracts";
import { ScanDialog } from "./scan-dialog";

// Nút Quét ngay của một Máy (LLD 9.3 mục 9). Read-only không thấy gì. Máy không nhận lệnh được thì nút tắt và nói
// lý do ngay bên dưới, vì nút tắt không nhận tiêu điểm nên lời trong title không ai đọc được.
export function ScanMachineButton({ detail }: { detail: MachineDetail }) {
  const canSend = useCanSendCommands();
  const [open, setOpen] = useState(false);
  const reasonID = useId();
  if (!canSend) return null;
  const block = scanBlock(detail, Date.now());
  return <div>
    <Button disabled={block !== null} aria-describedby={block ? reasonID : undefined} onClick={() => setOpen(true)}>
      <ScanSearch aria-hidden="true" />Quét ngay
    </Button>
    {block && <p id={reasonID} className="mt-1.5 text-sm text-muted-foreground">{block}.</p>}
    {/* Hộp thoại không phụ thuộc block: hồ sơ Máy tự làm mới, và hộp đang mở không được biến mất dưới tay người dùng. */}
    {open && detail.agent_id && <ScanDialog machines={[{ agentID: detail.agent_id, hostname: detail.hostname }]} onClose={() => setOpen(false)} />}
  </div>;
}
