import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { useState } from "react";
import { useParams } from "react-router";
import { useSessionActivity } from "../auth/activity";
import { RulePackageList } from "../rules/packages/list";
import { RulePackagePreview } from "../rules/packages/preview";

// Thẻ Gói luật (/rules/packages) và trang xem trước (/rules/packages/{package_id}), 06.16 mục 25.
export function RulePackagesPage() {
  const { packageID } = useParams();
  const { signalActivity } = useSessionActivity();
  // Bộ đệm chỉ sống khi trang có phiên. Không tự thử lại: lỗi phải hiện ngay, và lượt xem trước tốn nhiều việc ở server.
  const [client] = useState(() => new QueryClient({
    defaultOptions: { queries: { retry: false, gcTime: 0, refetchOnWindowFocus: false, refetchOnReconnect: false } },
  }));
  // Bấm bằng chuột hay phím đều phát sự kiện click, nên một chỗ này đủ để gia hạn phiên cho mọi thao tác của trang.
  return <QueryClientProvider client={client}><div onClick={signalActivity}>
    {/* key: đổi gói thì bỏ kết quả áp dụng của gói trước. */}
    {packageID ? <RulePackagePreview key={packageID} packageID={packageID} /> : <RulePackageList />}
  </div></QueryClientProvider>;
}
