import { describe, expect, it } from "vitest";
import { integrationsSchema, siemStateLabels } from "./contracts";

// Thân GET /api/v1/integrations khi chưa ai khai SIEM, đúng như test tích hợp của API Gateway đòi
// (test/integration/integrationservice/rest_test.go). Hai bên chép cùng một chuỗi để lệch hợp đồng thì đỏ.
const notConfigured = JSON.parse('{"siem":{"state":"not_configured","last_sent_at":null,"last_error_code":"","last_error_at":null,'
  + '"pending_messages":0,"oldest_pending_at":null,"updated_at":null,"gaps":[],"resend":null}}') as { siem: object };

describe("hợp đồng tình trạng tích hợp", () => {
  it("đọc được thân khi chưa khai SIEM và gọi đúng tên", () => {
    const { siem } = integrationsSchema.parse(notConfigured);
    expect(siem.state).toBe("not_configured");
    expect(siemStateLabels[siem.state]).toBe("Chưa khai SIEM");
  });

  // Thân thiếu tình trạng hoặc có tình trạng lạ là lỗi, không được vẽ thành một thẻ trống.
  it("từ chối tình trạng không biết", () => {
    expect(integrationsSchema.safeParse({ siem: { ...notConfigured.siem, state: "unspecified" } }).success).toBe(false);
    expect(integrationsSchema.safeParse({}).success).toBe(false);
  });
});
