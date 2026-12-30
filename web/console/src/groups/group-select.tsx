import { useMemo, type ComponentProps } from "react";
import { FormField } from "../components/auth-form";
import { Button } from "../components/ui/button";
import { deletedOptions, treeOptions } from "./options";
import { groupNames } from "./tree";
import { useGroupTree } from "./use-group-tree";

// Trang lọc theo nhóm nào của dữ liệu (LLD 9.3 mục 23.4). current: nhóm hiện tại của Máy. received: nhóm lúc nhận, nên
// dữ liệu có thể thuộc một nhóm đã xoá và ô có thêm phần "Nhóm đã xoá".
const filterNotes = {
  current: "Theo nhóm hiện tại của Máy, gồm nhóm con",
  received: "Theo nhóm lúc nhận, gồm nhóm con",
} as const;

// Ô chọn nhóm dạng cây, dùng chung cho các bộ lọc, form cấp token và hộp thoại chuyển nhóm (LLD 9.3 mục 26). Là một
// <select> thật nên phím mũi tên, gõ chữ để tìm và trình đọc màn hình đều dùng được sẵn.
//
// - emptyLabel: chữ của lựa chọn rỗng, ví dụ "Tất cả nhóm" ở bộ lọc.
// - filterBy:   chỉ đặt ở bộ lọc; quyết định câu dưới ô và phần nhóm đã xoá.
// - hint:       câu giải thích dưới ô, dùng khi không phải bộ lọc.
// - error:      lỗi của ô do form hay API báo; có thì ô được đánh dấu sai và đọc kèm câu lỗi.
// - hideRoot:   bỏ nhóm gốc khỏi lựa chọn, cho chỗ server không nhận nó (nhóm thử bộ nhận diện).
// - select:     thuộc tính còn lại của <select>, gồm value, onChange và ref của react-hook-form.
export function GroupSelect({ id, label = "Nhóm", emptyLabel = "Tất cả nhóm", filterBy, hint, error, hideRoot, ...select }: {
  id: string;
  label?: string;
  emptyLabel?: string;
  filterBy?: keyof typeof filterNotes;
  hint?: string;
  error?: string;
  hideRoot?: boolean;
} & Omit<ComponentProps<"select">, "id" | "children" | "className">) {
  const tree = useGroupTree();
  const options = useMemo(() => {
    const groups = tree.data?.groups ?? [];
    const root = hideRoot ? groups.find((group) => group.parent_id === null)?.group_id : undefined;
    return treeOptions(groups).filter((option) => option.id !== root);
  }, [tree.data, hideRoot]);
  const deleted = useMemo(() => filterBy === "received" ? deletedOptions(tree.data?.deleted ?? []) : [], [filterBy, tree.data]);
  // Địa chỉ trang có thể mang một nhóm không nằm trong danh sách: chưa tải xong, đã xoá, hoặc ngoài phạm vi. Vẫn hiện
  // nó, nếu không ô sẽ nói "Tất cả nhóm" trong khi trang đang lọc.
  const chosen = typeof select.value === "string" ? select.value : "";
  const missing = chosen !== "" && ![...options, ...deleted].some((option) => option.id === chosen);
  const note = filterBy ? filterNotes[filterBy] : hint;
  const described = [error && `${id}-error`, note && `${id}-note`, tree.isError && `${id}-tree-error`]
    .filter(Boolean).join(" ");

  // FormField tự hiện câu lỗi với id `${id}-error` mà aria-describedby ở trên trỏ tới.
  return <FormField id={id} label={label} error={error}>
    <select id={id} aria-invalid={error ? true : undefined} aria-describedby={described || undefined} {...select}
      className="min-h-10 w-full rounded-[7px] border border-input bg-card px-3 text-sm text-foreground disabled:opacity-60">
      <option value="">{emptyLabel}</option>
      {missing && <option value={chosen}>{groupNames(tree.data).get(chosen) ?? chosen}</option>}
      {options.map((option) => <option key={option.id} value={option.id} aria-label={option.name}>{option.text}</option>)}
      {deleted.length > 0 && <optgroup label="Nhóm đã xoá">
        {deleted.map((option) => <option key={option.id} value={option.id}>{option.text}</option>)}
      </optgroup>}
    </select>
    {note && <p id={`${id}-note`} className="text-xs text-muted-foreground">{note}</p>}
    {tree.isError && <div className="flex flex-wrap items-center gap-2">
      <p id={`${id}-tree-error`} className="text-sm text-destructive">Chưa đọc được cây nhóm.</p>
      <Button variant="outline" disabled={tree.isFetching} onClick={() => {
        document.getElementById(id)?.focus({ preventScroll: true }); // Nút này bị khoá trong lúc đọc, rồi biến mất khi đọc được.
        void tree.refetch();
      }}>Thử lại cây nhóm</Button>
    </div>}
  </FormField>;
}
