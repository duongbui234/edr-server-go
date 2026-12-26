import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { useState } from "react";
import { useParams } from "react-router";
import { useSessionActivity } from "../auth/activity";
import { CommandDetail } from "../commands/detail";
import { CommandList } from "../commands/list";

// Trang Lệnh: danh sách, hoặc chi tiết khi địa chỉ có mã lệnh. Bộ đệm chỉ sống khi trang có phiên, không tự thử lại:
// lỗi phải hiện ngay, và mỗi lần hỏi một mã không thấy được đều ghi kiểm toán.
export function CommandsPage() {
  const { commandID } = useParams();
  const { signalActivity } = useSessionActivity();
  const [client] = useState(() => new QueryClient({
    defaultOptions: { queries: { retry: false, gcTime: 0, refetchOnWindowFocus: false, refetchOnReconnect: false } },
  }));
  // Bấm bằng chuột hay phím đều phát sự kiện click, nên một chỗ này đủ cho mọi thao tác. key để mở lệnh khác thì nhịp
  // tự làm mới tính lại từ đầu.
  return <QueryClientProvider client={client}>
    <div onClick={signalActivity}>{commandID ? <CommandDetail key={commandID} commandID={commandID} /> : <CommandList />}</div>
  </QueryClientProvider>;
}
