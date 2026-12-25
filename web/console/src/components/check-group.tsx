// Một nhóm ô đánh dấu của bộ lọc nhiều giá trị. fieldset cho trình đọc màn hình biết các ô cùng thuộc legend.
export function CheckGroup({ legend, labels, disabled, field }: {
  legend: string;
  labels: Readonly<Record<string, string>>; // Mã của API → nhãn, theo thứ tự hiện.
  disabled?: boolean;
  field: { value: string[]; onChange: (next: string[]) => void };
}) {
  return <fieldset disabled={disabled} className="space-y-1 disabled:opacity-60">
    <legend className="text-sm font-semibold">{legend}</legend>
    <div className="flex flex-wrap gap-x-4">
      {Object.entries(labels).map(([value, label]) => <label key={value} className="flex min-h-8 items-center gap-2 text-sm">
        <input type="checkbox" checked={field.value.includes(value)} onChange={(event) => {
          // Giữ thứ tự của labels, để cùng một lựa chọn luôn cho cùng một địa chỉ.
          field.onChange(Object.keys(labels).filter((key) => key === value ? event.target.checked : field.value.includes(key)));
        }} />
        {label}
      </label>)}
    </div>
  </fieldset>;
}
