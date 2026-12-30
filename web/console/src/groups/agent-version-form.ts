// Biểu mẫu sửa phiên bản Agent đích của một nhóm (06.21 mục 4.1 và 15): giá trị các ô, luật kiểm, phép đổi qua lại với
// hợp đồng, và các phiên bản mời chọn.
import { z } from "zod";
import type { AgentVersion, AgentVersionSetting, GroupPolicy } from "./contracts";

const formShape = z.object({
  choice: z.enum(["inherit", "keep", "version"]), // Kế thừa (ở nhóm gốc là chưa đặt), giữ nguyên, đúng một phiên bản.
  version: z.string(), // Ô chọn phiên bản, chỉ dùng khi choice là version; rỗng là chưa chọn.
  locked: z.boolean(), // Ô khoá cho các nhóm bên dưới.
});
export type AgentVersionFormValues = z.infer<typeof formShape>;

// Phần cài đặt ứng với giá trị đang có trên biểu mẫu, kể cả khi chưa hợp lệ. Lựa chọn khác "version" thì bỏ phiên bản:
// server từ chối một thiết đặt "kế thừa" mà vẫn kèm số.
export function formAgentVersion({ choice, version, locked }: AgentVersionFormValues): AgentVersionSetting {
  return { mode: choice, version: choice === "version" ? version : null, locked };
}

// Kiểm các ô rồi đổi thành nội dung gửi server.
export const agentVersionFormSchema = formShape.superRefine(({ choice, version }, ctx) => {
  if (choice === "version" && !version) ctx.addIssue({ code: "custom", path: ["version"], message: "Chọn một phiên bản." });
}).transform(formAgentVersion);

// Giá trị ban đầu của biểu mẫu. Nhóm chưa tự đặt phiên bản thì ô chọn điền sẵn đích đang có hiệu lực, để chọn "Đặt
// phiên bản" là sửa tiếp từ đó; đích đó không còn trong kho hay đang ngừng thì để trống, vì server sẽ từ chối.
export function agentVersionFormValues({ agent_version, effective_agent_version }: GroupPolicy): AgentVersionFormValues {
  const usable = effective_agent_version?.available && !effective_agent_version.halted;
  return {
    choice: agent_version?.mode ?? "inherit",
    version: agent_version?.version ?? (usable ? effective_agent_version.version : null) ?? "",
    locked: agent_version?.locked ?? false,
  };
}

// Hai phần cài đặt có cùng nội dung không. Server không tạo phiên bản khi lưu đúng nội dung đang có.
export function sameAgentVersion(a: AgentVersionSetting | null, b: AgentVersionSetting | null): boolean {
  return a?.mode === b?.mode && a?.version === b?.version && a?.locked === b?.locked;
}

// Một dòng của ô chọn phiên bản.
export type VersionOption = { version: string; label: string; disabled: boolean };

// Các phiên bản mời chọn, cao nhất trước như server trả: mọi bản còn trong kho, bản đang ngừng thì mờ đi. Phiên bản đang
// đặt (saved) luôn có mặt và chọn được, kể cả khi đang ngừng hay không còn trong kho: lưu lại đúng nó thì server không
// kiểm, nên sửa được ô khoá mà không phải đổi đích.
export function versionOptions(versions: readonly AgentVersion[], saved: string | null): VersionOption[] {
  const options = versions.filter((item) => item.available).map(({ version, halt }) => ({
    version, label: halt ? `${version} (đang ngừng)` : version, disabled: halt !== null && version !== saved,
  }));
  if (saved && !options.some(({ version }) => version === saved)) {
    options.unshift({ version: saved, label: `${saved} (không còn trong kho)`, disabled: false });
  }
  return options;
}
