import { useInfiniteQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { z } from "zod";
import { ApiError, apiErrorMessage } from "../api";
import { useAuth } from "../auth/auth-provider";
import { FormAlert } from "../components/auth-form";
import { Button } from "../components/ui/button";
import { lifecycleLabels, machineTime } from "./contracts";

const time = z.iso.datetime({ offset: true });
const installation = z.object({
  install_id: z.uuid(),
  hostname: z.string(),
  os_version: z.string(),
  agent_version: z.string(),
  group: z.object({ group_id: z.uuid(), name: z.string() }),
});
const enrollmentRequest = z.object({
  request_id: z.uuid(),
  machine_id: z.uuid(),
  expires_at: time,
  status: z.enum(["pending", "approved", "rejected", "expired", "stale", "token_unusable"]),
  conflict_reason: z.literal("MACHINE_GUID_CONFLICT"),
  previous: installation.extend({
    agent_id: z.uuid(),
    lifecycle: z.enum(["active", "lost", "replaced", "unenrolled", "uninstalled"]),
  }),
  incoming: installation.extend({ token_id: z.uuid() }),
  issued_agent_id: z.uuid().nullable(),
});
const enrollmentPage = z.object({
  items: z.array(enrollmentRequest),
  next_cursor: z.string().nullable(),
});

type EnrollmentRequest = z.infer<typeof enrollmentRequest>;
type Decision = "approve" | "reject";
type Confirmation = { item: EnrollmentRequest; decision: Decision };
const decisionLabels = { approve: "Duyệt thay thế", reject: "Từ chối" };
const decisionErrors: Record<string, string> = {
  APPROVAL_STALE: "Agent hiện hành đã đổi. Bản cài này cần gửi yêu cầu đăng ký mới.",
  APPROVAL_EXPIRED: "Yêu cầu đã hết hạn. Bản cài này cần gửi yêu cầu đăng ký mới.",
  APPROVAL_ALREADY_DECIDED: "Yêu cầu đã được xử lý.",
  APPROVAL_REJECTED: "Yêu cầu đã bị từ chối.",
  TOKEN_INVALID: "Token không còn hiệu lực. Hãy đăng ký lại bằng token mới.",
  TOKEN_EXPIRED: "Token đã hết hạn. Hãy đăng ký lại bằng token mới.",
  TOKEN_EXHAUSTED: "Token đã hết lượt. Hãy đăng ký lại bằng token mới.",
};

// Lời nhắn khi quyết định bị từ chối. Máy vừa chuyển nhóm thì server đã cập nhật yêu cầu, chỉ cần xem lại rồi duyệt (LLD
// 9.3 mục 22.4).
//
// - current: hồ sơ của yêu cầu sau khi tải lại, để nói nhóm mới; vắng khi nó không còn trong danh sách.
function decisionErrorMessage(error: unknown, current: EnrollmentRequest | undefined): string {
  if (!(error instanceof ApiError)) return apiErrorMessage(error);
  if (error.code === "APPROVAL_GROUP_CHANGED") {
    return `Máy vừa được chuyển sang nhóm ${current?.previous.group.name || "khác"}. Kiểm lại rồi duyệt.`;
  }
  return decisionErrors[error.code] ?? apiErrorMessage(error);
}

// Hiện hai bản cài cạnh nhau, kèm ID chính xác để Administrator đối chiếu.
function Installation({ item, incoming }: { item: EnrollmentRequest; incoming: boolean }) {
  const install = incoming ? item.incoming : item.previous;
  const fields = [
    ["Tên Máy", install.hostname],
    ["Nhóm", install.group.name],
    ["Hệ điều hành", install.os_version],
    ["Phiên bản Agent", install.agent_version],
    ["ID bản cài", install.install_id],
    incoming ? ["ID token", item.incoming.token_id] : ["Agent ID", item.previous.agent_id],
    ["Vòng đời Agent", incoming ? "Chưa cấp chứng chỉ" : lifecycleLabels[item.previous.lifecycle]],
  ];
  return <div className="min-w-0 space-y-2">
    <h4 className="text-sm font-semibold">{incoming ? "Bản cài mới" : "Agent hiện hành"}</h4>
    <dl className="grid gap-2 text-sm">
      {fields.map(([name, value]) => <div key={name}>
        <dt className="text-xs text-muted-foreground">{name}</dt>
        <dd className="wrap-anywhere">{value || "Chưa có"}</dd>
      </div>)}
    </dl>
  </div>;
}

// Đọc hàng chờ đúng phạm vi do server quyết định. machineID chỉ giới hạn
// hồ sơ liên quan khi người dùng đi từ ngăn chi tiết Máy.
export function EnrollmentRequests({ machineID, onDecided }: {
  machineID?: string;
  onDecided: (machineID: string, decision: Decision) => void;
}) {
  const { request } = useAuth();
  const queryClient = useQueryClient();
  const queryKey = ["machines", "enrollment-requests", machineID];
  const [confirmation, setConfirmation] = useState<Confirmation>();
  const list = useInfiniteQuery({
    queryKey,
    initialPageParam: null as string | null,
    queryFn: async ({ pageParam, signal }) => {
      const params = new URLSearchParams();
      if (machineID) params.set("machine_id", machineID);
      if (pageParam) params.set("cursor", pageParam);
      const suffix = params.size ? `?${params}` : "";
      return enrollmentPage.parse(await request(`/enrollment-requests${suffix}`, { signal }));
    },
    getNextPageParam: (page) => page.next_cursor,
  });

  const decide = useMutation({
    mutationFn: async ({ item, decision }: Confirmation) => {
      const result = enrollmentRequest.parse(await request(`/enrollment-requests/${item.request_id}/${decision}`, {
        method: "POST",
        body: { expected_agent_id: item.previous.agent_id },
      }));
      if (result.request_id !== item.request_id || result.machine_id !== item.machine_id
        || result.status !== (decision === "approve" ? "approved" : "rejected")) {
        throw new Error("Kết quả xử lý không khớp yêu cầu.");
      }
      return result;
    },
    // Làm mới Máy kể cả khi người dùng rời ngăn trong lúc POST đang chạy.
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ["machines"] }),
    onError: async (error) => {
      if (error instanceof ApiError && (error.status === 409 || error.status === 403)) {
        setConfirmation(undefined);
        await queryClient.invalidateQueries({ queryKey });
      }
    },
  });

  const items = list.data?.pages.flatMap((page) => page.items) ?? [];
  const confirm = (item: EnrollmentRequest, decision: Decision) => {
    decide.reset();
    setConfirmation({ item, decision });
  };
  return <section className="mt-4 space-y-3" aria-labelledby="enrollment-requests-heading">
    <h2 id="enrollment-requests-heading" className="text-base font-semibold">
      {machineID ? "Yêu cầu của Máy đang chọn" : "Yêu cầu đăng ký chờ duyệt"}
    </h2>
    {decide.isError && <FormAlert>
      {decisionErrorMessage(decide.error, items.find((item) => item.request_id === decide.variables.item.request_id))}
    </FormAlert>}
    {list.isError && <div className="space-y-2">
      <FormAlert>{apiErrorMessage(list.error)}</FormAlert>
      <Button variant="outline" disabled={list.isFetching} onClick={() => void list.refetch()}>Thử lại yêu cầu</Button>
    </div>}
    {list.isPending && <p role="status">Đang tải yêu cầu đăng ký…</p>}
    {list.isSuccess && items.length === 0 && <p role="status">Không có yêu cầu đang chờ.</p>}
    {items.map((item) => <article key={item.request_id} className="space-y-4 rounded-lg border border-border bg-card p-4">
      <div>
        <h3 className="wrap-anywhere text-base font-semibold">{item.previous.hostname}</h3>
        <p className="text-sm text-muted-foreground">Hai bản cài khai cùng GUID của Máy.</p>
        <p className="text-sm text-muted-foreground">Hết hạn {machineTime(item.expires_at)}</p>
      </div>
      <div className="grid gap-4 sm:grid-cols-2">
        <Installation item={item} incoming={false} />
        <Installation item={item} incoming />
      </div>
      {confirmation?.item.request_id === item.request_id ? <div className="space-y-2 border-t border-border pt-3">
        <p className="text-sm">{confirmation.decision === "approve"
          ? "Xác nhận thay Agent đã xem, thu hồi chứng chỉ cũ và dùng một lượt token."
          : "Xác nhận từ chối bản cài mới. Agent hiện hành được giữ nguyên."}</p>
        <div className="flex flex-wrap gap-2">
          <Button variant="outline" disabled={decide.isPending} onClick={() => setConfirmation(undefined)}>Huỷ</Button>
          <Button disabled={decide.isPending} onClick={() => decide.mutate(confirmation, {
            // Callback của ngăn chỉ chạy khi ngăn còn mở.
            onSuccess: (result, input) => onDecided(result.machine_id, input.decision),
          })}>{decide.isPending ? "Đang xử lý…" : confirmation.decision === "approve" ? "Xác nhận thay thế" : "Xác nhận từ chối"}</Button>
        </div>
      </div> : <div className="flex flex-wrap gap-2">
        <Button variant="outline" disabled={decide.isPending} onClick={() => confirm(item, "reject")}>{decisionLabels.reject}</Button>
        <Button disabled={decide.isPending} onClick={() => confirm(item, "approve")}>{decisionLabels.approve}</Button>
      </div>}
    </article>)}
    {list.hasNextPage && <Button variant="outline" disabled={list.isFetching} onClick={() => void list.fetchNextPage()}>Tải thêm yêu cầu</Button>}
  </section>;
}
