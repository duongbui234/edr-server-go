import { describe, expect, it } from "vitest";
import {
  agentVersionFormSchema, agentVersionFormValues, formAgentVersion, sameAgentVersion, versionOptions,
} from "./agent-version-form";
import { agentVersionsSchema, type AgentVersion, type AgentVersionSetting, type EffectiveAgentVersion, type GroupPolicy } from "./contracts";

const effective = (change: Partial<EffectiveAgentVersion> = {}): EffectiveAgentVersion => ({
  version: "1.1.0", source: null, locked_by: null, available: true, halted: false, ...change,
});
const policy = (own: AgentVersionSetting | null, above: EffectiveAgentVersion | null): GroupPolicy => ({
  version: 1, scan_schedule: { value: null, locked: false }, effective: { value: null, source: null, locked_by: null },
  scan_exclusions: { entries: [], locked: false }, app_blocks: { entries: [], locked: false },
  effective_exclusions: { entries: [], locked_by: null }, effective_blocks: { entries: [], locked_by: null }, lists_over_limit: false,
  saved_at: null, saved_by_name: null, agent_version: own, effective_agent_version: above,
});
const inherit: AgentVersionSetting = { mode: "inherit", version: null, locked: false };

describe("giá trị của biểu mẫu phiên bản đích", () => {
  it.each<[string, GroupPolicy, object]>([
    ["đặt riêng", policy({ mode: "version", version: "1.0.0", locked: true }, effective({ version: "1.0.0" })), { choice: "version", version: "1.0.0", locked: true }],
    ["kế thừa: điền sẵn đích đang có hiệu lực", policy(inherit, effective()), { choice: "inherit", version: "1.1.0", locked: false }],
    ["đích phía trên không còn trong kho thì không điền sẵn", policy(inherit, effective({ available: false })), { choice: "inherit", version: "", locked: false }],
    ["đích phía trên đang ngừng thì không điền sẵn", policy(inherit, effective({ halted: true })), { choice: "inherit", version: "", locked: false }],
    ["Agent Management bản cũ", policy(null, null), { choice: "inherit", version: "", locked: false }],
  ])("%s", (_, given, values) => expect(agentVersionFormValues(given)).toEqual(values));

  it("chỉ lựa chọn Đặt phiên bản mới gửi số phiên bản", () => {
    expect(formAgentVersion({ choice: "keep", version: "1.1.0", locked: false })).toEqual({ mode: "keep", version: null, locked: false });
    expect(formAgentVersion({ choice: "version", version: "1.1.0", locked: true })).toEqual({ mode: "version", version: "1.1.0", locked: true });
  });

  it("chọn Đặt phiên bản mà chưa chọn số thì báo ở ô phiên bản", () => {
    const result = agentVersionFormSchema.safeParse({ choice: "version", version: "", locked: false });
    expect(result.error?.issues.map(({ path, message }) => [path, message])).toEqual([[["version"], "Chọn một phiên bản."]]);
  });

  it("so hai phần cài đặt theo cả lựa chọn, số và ổ khoá", () => {
    const own: AgentVersionSetting = { mode: "version", version: "1.1.0", locked: false };
    expect(sameAgentVersion(own, { ...own })).toBe(true);
    expect(sameAgentVersion(own, { ...own, locked: true })).toBe(false);
    expect(sameAgentVersion(own, { ...own, version: "1.0.0" })).toBe(false);
    expect(sameAgentVersion(inherit, { ...inherit, mode: "keep" })).toBe(false);
  });
});

describe("phiên bản mời chọn", () => {
  const halt = { halt_id: "7a2e0c11-0b1d-4a53-8d0f-2f6f8f1c9b22", halted_at: "2026-12-28T16:40:00Z", failed: 9, tried: 40 };
  const versions: AgentVersion[] = [
    { version: "1.2.0", available: true, halt }, { version: "1.1.0", available: true, halt: null }, { version: "0.9.0", available: false, halt },
  ];

  it("khuôn phản hồi của GET /agent-versions", () => expect(agentVersionsSchema.parse({ versions }).versions).toHaveLength(3));

  it("bản đang ngừng mờ đi; bản đã xoá không có", () => expect(versionOptions(versions, null)).toEqual([
    { version: "1.2.0", label: "1.2.0 (đang ngừng)", disabled: true },
    { version: "1.1.0", label: "1.1.0", disabled: false },
  ]));

  it("bản đang đặt luôn chọn được, kể cả khi đang ngừng hay đã xoá", () => {
    expect(versionOptions(versions, "1.2.0")[0]).toEqual({ version: "1.2.0", label: "1.2.0 (đang ngừng)", disabled: false });
    expect(versionOptions(versions, "1.0.0")[0]).toEqual({ version: "1.0.0", label: "1.0.0 (không còn trong kho)", disabled: false });
  });
});
