// The local service e2e monitors check and notify, so no test needs a public host.
// docker-compose.e2e.yml runs it as `e2e-target`. It has no dependencies, so it
// runs straight from the node image.
//
//   GET  /health         200, for the start-up wait
//   PUT  /targets/<id>   {"status": 500, "rejectContentType": true} sets the code
//                        /targets/<id> answers with and optionally rejects a
//                        bodyless request that carries Content-Type
//   *    /targets/<id>   answers with that code (200 until set)
//                        A WebSocket upgrade is accepted, unless another code is set
//   POST /webhooks/<id>  records the request: headers, parsed body and raw body
//   GET  /webhooks/<id>  the recorded requests, oldest first
//   GET  /rdap-servers   the list of RDAP servers RDAP_BOOTSTRAP_URL points at: this one,
//                        for every domain under .test
//   PUT  /domains/<name> {"expiresAt": "2027-01-31T00:00:00Z"} sets when the domain expires
//   GET  /domain/<name>  the domain as its registry answers it (404 until set)
//   POST /apprise/<id>/notify[/<key>]
//                        stands in for an Apprise API server at /apprise/<id>: records the request
//                        under /webhooks/<id> and answers as Apprise does, with 400 for a nope:// URL
//
// Tests pick a random id each, so they don't see each other's state.
import { createHash } from "node:crypto";
import { STATUS_CODES, createServer } from "node:http";

const port = Number(process.env.PORT ?? 3033);
const targetConfig = new Map();
const webhookRequests = new Map();
const domainExpiries = new Map();

const readBody = async (req) => {
  const chunks = [];
  for await (const chunk of req) chunks.push(chunk);
  return Buffer.concat(chunks).toString("utf8");
};

const parseJSON = (text) => {
  try {
    return JSON.parse(text);
  } catch {
    return text;
  }
};

const send = (res, status, body) => {
  res.writeHead(status, { "Content-Type": "application/json" });
  res.end(JSON.stringify(body));
};

// Keeps a request for GET /webhooks/<id>
const record = (id, req, body) => {
  const received = webhookRequests.get(id) ?? [];
  received.push({
    receivedAt: new Date().toISOString(),
    path: req.url,
    headers: req.headers,
    body: parseJSON(body),
    rawBody: body,
  });
  webhookRequests.set(id, received);
};

const handle = async (req, res) => {
  const [, resource, id, ...rest] = new URL(req.url, "http://localhost").pathname.split("/");
  const body = await readBody(req);

  if (resource === "health" && !id) return send(res, 200, { status: "ok" });
  if (resource === "rdap-servers" && !id) {
    return send(res, 200, { services: [[["test"], [`http://${req.headers.host}/`]]] });
  }

  if (resource === "apprise" && rest[0] === "notify" && rest.length <= 2 && req.method === "POST") {
    record(id, req, body);
    if (parseJSON(body)?.urls?.startsWith("nope://")) {
      return send(res, 400, { error: "There was no valid URLs provided to notify" });
    }
    return send(res, 200, { error: null, details: [] });
  }

  if (!id || rest.length > 0) return send(res, 404, { error: "not found" });

  if (resource === "targets") {
    if (req.method === "PUT") {
      const { status, rejectContentType = false } = parseJSON(body) ?? {};
      if (!Number.isInteger(status) || status < 100 || status > 599) {
        return send(res, 400, { error: "status must be an HTTP status code" });
      }
      if (typeof rejectContentType !== "boolean") {
        return send(res, 400, { error: "rejectContentType must be a boolean" });
      }
      targetConfig.set(id, { status, rejectContentType });
      return send(res, 200, { status, rejectContentType });
    }
    const { status, rejectContentType } = targetConfig.get(id) ?? {
      status: 200,
      rejectContentType: false,
    };
    if (rejectContentType && !body && req.headers["content-type"]) {
      return send(res, 400, { error: "bodyless request must not send Content-Type" });
    }
    return send(res, status, { status });
  }

  if (resource === "domains" && req.method === "PUT") {
    domainExpiries.set(id, parseJSON(body).expiresAt);
    return send(res, 200, { ok: true });
  }
  if (resource === "domain" && req.method === "GET") {
    const eventDate = domainExpiries.get(id);
    if (!eventDate) return send(res, 404, { errorCode: 404 });
    return send(res, 200, { ldhName: id, events: [{ eventAction: "expiration", eventDate }] });
  }

  if (resource === "webhooks") {
    if (req.method === "POST") {
      record(id, req, body);
      return send(res, 200, { ok: true });
    }
    if (req.method === "GET") return send(res, 200, webhookRequests.get(id) ?? []);
  }

  return send(res, 404, { error: "not found" });
};

// A bad request must not crash the server: a restart would lose every test's state.
const server = createServer((req, res) =>
  handle(req, res).catch((err) => {
    console.error(err);
    if (!res.headersSent) send(res, 500, { error: String(err) });
  }),
);

// Accepts the WebSocket handshake (RFC 6455, 4.2.2) and hangs up at the client's first frame.
server.on("upgrade", (req, socket) => {
  socket.on("error", () => socket.destroy());
  const [, resource, id] = new URL(req.url, "http://localhost").pathname.split("/");
  const status = resource === "targets" && id ? (targetConfig.get(id)?.status ?? 200) : 404;
  if (status !== 200) {
    return socket.end(`HTTP/1.1 ${status} ${STATUS_CODES[status] ?? ""}\r\nContent-Length: 0\r\nConnection: close\r\n\r\n`);
  }
  const accept = createHash("sha1")
    .update(`${req.headers["sec-websocket-key"]}258EAFA5-E914-47DA-95CA-C5AB0DC85B11`)
    .digest("base64");
  socket.write(
    `HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: ${accept}\r\n\r\n`,
  );
  socket.once("data", () => socket.end());
});

server.listen(port, () => console.log(`e2e target listening on :${port}`));

// PID 1 in a container gets no default SIGTERM handler; exit so `compose down` doesn't wait.
for (const signal of ["SIGTERM", "SIGINT"]) process.on(signal, () => process.exit(0));
