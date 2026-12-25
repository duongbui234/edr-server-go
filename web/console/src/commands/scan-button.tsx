import { ScanSearch } from "lucide-react";
import { useId } from "react";
import { Button } from "../components/ui/button";
import type { MachineDetail } from "../machines/contracts";
import { useCanSendCommands } from "./access";
import { scanBlock } from "./contracts";
import type { ScanMachine } from "./scan-dialog";

// Nút Quét ngay của một Máy (LLD 9.3 mục 9). Read-only không thấy gì. Máy không nhận lệnh được thì nút tắt và nói
// lý do ngay bên dưới, vì nút tắt không nhận tiêu điểm nên lời trong title không ai đọc được.
//
// - detail: hồ sơ Máy đang hiện.
// - onScan: mở hộp thoại Quét với bản cài hiện hành lúc bấm. Hộp do trang giữ: nút này mất theo ngăn chi tiết, hoặc
//   theo hồ sơ vừa tải lại, còn hộp đang mở thì không được mất.
export function ScanMachineButton({ detail, onScan }: { detail: MachineDetail; onScan: (machine: ScanMachine) => void }) {
  const canSend = useCanSendCommands();
  const reasonID = useId();
  if (!canSend) return null;
  const { agent_id: agentID, hostname } = detail;
  const block = scanBlock(detail, Date.now());
  return <div>
    <Button disabled={block !== null} aria-describedby={block ? reasonID : undefined}
      onClick={() => { if (agentID) onScan({ agentID, hostname }); }}>
      <ScanSearch aria-hidden="true" />Quét ngay
    </Button>
    {block && <p id={reasonID} className="mt-1.5 text-sm text-muted-foreground">{block}.</p>}
  </div>;
}
