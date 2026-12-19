import { createServer } from "node:http";
import { createConnection } from "node:net";

// Chỉ nối đến cổng Agent trong project thử nghiệm. Hai socket chuyển byte
// TLS nguyên vẹn, proxy không có chứng chỉ hay thông tin xác thực.
createServer((_request, response) => response.writeHead(405).end())
  .on("connect", (request, client, buffered) => {
    client.on("error", () => client.destroy());
    if (request.url !== "agent-gateway:8443") {
      client.end("HTTP/1.1 403 Forbidden\r\n\r\n");
      return;
    }
    const gateway = createConnection({ host: "agent-gateway", port: 8443 });
    gateway.once("connect", () => {
      console.info("CONNECT agent-gateway:8443");
      client.write("HTTP/1.1 200 Connection Established\r\n\r\n");
      if (buffered.length) gateway.write(buffered);
      client.pipe(gateway).pipe(client);
    });
    gateway.once("error", () => client.destroy());
    gateway.once("close", () => client.destroy());
    client.once("close", () => gateway.destroy());
  })
  .listen(3128);
