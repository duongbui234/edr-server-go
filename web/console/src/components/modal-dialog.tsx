import { useLayoutEffect, useRef, type ReactNode } from "react";
import { cn } from "./ui/utils";

// Hộp thoại phủ trang cho một thao tác gửi lên server. Gỡ khỏi trang là đóng; trình duyệt trả tiêu điểm về nút đã mở.
//
// - labelledBy:  id của tiêu đề trong hộp.
// - describedBy: id của câu người dùng phải nghe trước khi bấm, nếu có; trình đọc màn hình đọc nó cùng tiêu đề.
// - busy:       đang gửi. Khi đó hộp không đóng, để còn chỗ báo kết quả và nút Thử lại.
// - onClose:    người dùng bấm Escape. Trang phải tự gỡ hộp, để trạng thái của React khớp với màn hình.
export function ModalDialog({ labelledBy, describedBy, busy, onClose, className, children }: {
  labelledBy: string;
  describedBy?: string;
  busy: boolean;
  onClose: () => void;
  className?: string;
  children: ReactNode;
}) {
  const dialog = useRef<HTMLDialogElement>(null);
  // Layout effect để close() chạy khi hộp còn trên trang: nhờ vậy trình duyệt mới trả tiêu điểm.
  useLayoutEffect(() => {
    const node = dialog.current;
    node?.showModal();
    return () => node?.close();
  }, []);
  // tabIndex: nút vừa bấm bị khoá thì nội dung đưa được tiêu điểm về chính hộp. Lúc mở, trình duyệt vẫn chọn phần tử đầu
  // tiên bên trong.
  return <dialog ref={dialog} tabIndex={-1} aria-labelledby={labelledBy} aria-describedby={describedBy}
    className={cn("m-auto max-h-[90dvh] overflow-y-auto rounded-lg border border-border bg-card p-5 text-foreground backdrop:bg-black/45", className)}
    onKeyDown={(event) => {
      // Ngăn chi tiết Máy cũng bắt Escape; phím này chỉ đóng hộp trên cùng.
      if (event.key === "Escape") event.stopPropagation();
    }}
    onCancel={(event) => {
      event.preventDefault();
      event.stopPropagation();
      if (!busy) onClose();
    }}
    onClose={(event) => {
      event.stopPropagation();
      // Sự kiện tới sau khi hộp đã đóng một nhịp. Hộp đang mở nghĩa là nó vừa được đóng rồi mở lại ngay: StrictMode
      // dựng hai lần, hoặc ngăn Máy đưa hộp lên trên.
      if (event.currentTarget.open) return;
      // Trình duyệt tự đóng hộp: nó chỉ cho chặn Escape khi vừa có thao tác khác của người dùng, nên bấm vài lần là
      // preventDefault ở trên hết tác dụng.
      if (busy) event.currentTarget.showModal();
      else onClose();
    }}>
    {children}
  </dialog>;
}
