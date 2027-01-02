import type { ReactNode } from "react";

// Hiện các cặp nhãn và giá trị của API trong từng mục chi tiết.
export function DetailFields({ fields }: { fields: [string, ReactNode][] }) {
  return <dl className="grid grid-cols-2 gap-x-4 gap-y-2.5 text-sm">
    {fields.map(([label, value]) => <div key={label} className="min-w-0">
      <dt className="text-xs text-muted-foreground">{label}</dt>
      <dd className="mt-0.5 wrap-anywhere">{value}</dd>
    </div>)}
  </dl>;
}
