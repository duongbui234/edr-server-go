import { useState } from "react";
import { machineTime } from "../machines/contracts";
import { alertCount, pulseBuckets, type AlertPulse, type PulseBucket } from "./contracts";

const maxPulses = 200; // Bằng MaxPulses của alertmanagementcontract: API chỉ trả chừng này bản tin gần nhất.
const clock = new Intl.DateTimeFormat("vi-VN", { hour: "2-digit", minute: "2-digit", day: "2-digit", month: "2-digit" });

// Độ dài một khoảng của biểu đồ, bằng đơn vị lớn nhất chia hết.
function duration(milliseconds: number): string {
  const minutes = milliseconds / 60_000;
  return minutes % 1440 === 0 ? `${minutes / 1440} ngày` : minutes % 60 === 0 ? `${minutes / 60} giờ` : `${minutes} phút`;
}

// Nhịp xuất hiện của cảnh báo: số sự kiện mới theo giờ nhận bản tin. Biểu đồ chỉ để nhìn nhanh; bảng bên
// dưới có đủ số cho người dùng bàn phím và trình đọc màn hình.
export function AlertPulses({ pulses }: { pulses: readonly AlertPulse[] }) {
  const [pointed, setPointed] = useState<PulseBucket | null>(null);
  const buckets = pulseBuckets(pulses);
  const peak = buckets.reduce<PulseBucket | undefined>((top, bucket) => !top || bucket.events > top.events ? bucket : top, undefined);
  const width = peak ? duration(peak.to - peak.from) : "";

  return <section aria-labelledby="alert-pulses" className="space-y-3 rounded-lg border border-border bg-card p-4">
    <h2 id="alert-pulses" className="text-base font-semibold">Nhịp xuất hiện</h2>
    <p className="text-sm text-muted-foreground">
      {pulses.length >= maxPulses ? `${maxPulses} bản tin gần nhất` : `${pulses.length} bản tin`}, theo giờ server nhận.
    </p>
    {/* Một khoảng duy nhất thì biểu đồ chỉ có một cột, không nói thêm gì ngoài con số. */}
    {/* Bề ngang theo số cột, để hai nhãn giờ nằm đúng dưới cột đầu và cột cuối. */}
    {peak && buckets.length > 1 && <div style={{ maxWidth: `${Math.max(buckets.length, 12) * 1.625}rem` }}>
      <div
        role="img"
        aria-label={`Biểu đồ ${pulses.length} bản tin từ ${clock.format(buckets[0].from)} đến ${clock.format(buckets.at(-1)!.to)}, nhiều nhất ${alertCount(peak.events, false)} trong ${width}.`}
        className="flex h-28 items-stretch gap-0.5 border-b border-border"
        onPointerLeave={() => setPointed(null)}
      >
        {/* Vùng nhận con trỏ cao hết biểu đồ, vì cột thấp khó trỏ trúng. */}
        {buckets.map((bucket) => <div key={bucket.from} className="flex min-w-0 flex-1 items-end justify-center hover:bg-foreground/5" onPointerEnter={() => setPointed(bucket)}>
          {bucket.events > 0
            ? <div className="min-h-0.5 w-full max-w-6 rounded-t bg-chart" style={{ height: `${bucket.events / peak.events * 100}%` }} />
            // Bản tin chỉ báo còn tiếp diễn: vạch mảnh, để khác với lúc không có gì.
            : bucket.messages > 0 && <div className="h-0.5 w-full max-w-6 bg-muted-foreground" />}
        </div>)}
      </div>
      <div aria-hidden="true" className="mt-1 flex justify-between text-xs text-muted-foreground">
        <span>{clock.format(buckets[0].from)}</span><span>{clock.format(buckets.at(-1)!.to)}</span>
      </div>
      <p aria-hidden="true" className="mt-2 text-sm">
        {pointed ? `Từ ${clock.format(pointed.from)}, ${width}: ${alertCount(pointed.events, false)}, ${pointed.messages} bản tin.`
          : `Mỗi cột là ${width}. Cao nhất ${alertCount(peak.events, false)}, từ ${clock.format(peak.from)}.`}
      </p>
    </div>}
    <details>
      <summary className="cursor-pointer text-sm font-semibold text-primary">Xem dạng bảng</summary>
      <div role="group" aria-label="Bảng bản tin" tabIndex={0} className="mt-2 max-h-80 overflow-auto rounded-lg border border-border">
        <table className="w-full text-left text-sm">
          <thead className="bg-muted text-muted-foreground"><tr>
            <th scope="col" className="px-3 py-2 text-xs font-semibold">Giờ nhận</th>
            <th scope="col" className="px-3 py-2 text-xs font-semibold">Số lần mới</th>
          </tr></thead>
          <tbody>{pulses.map((pulse, index) => <tr key={index} className="border-t border-border">
            <td className="px-3 py-2">{machineTime(pulse.received_at)}</td>
            <td className="px-3 py-2">{pulse.event_count === 0 ? "Còn tiếp diễn" : alertCount(pulse.event_count, false)}</td>
          </tr>)}</tbody>
        </table>
      </div>
    </details>
  </section>;
}
