---
sidebar_position: 5
---

# WebSocket monitors

A WebSocket monitor connects to a `ws://` or `wss://` URL and is Up when the server accepts the upgrade. It then closes the connection without sending or reading a message, so it tells you that clients can connect, not that the messages are right. It is available from 0.3.0.

## Settings

| Setting | API field | What it does |
|---|---|---|
| **URL** | `url` | The address to connect to, such as `wss://example.com/socket`. A user name and password in it are sent as Basic authentication |
| **Subprotocols** | `subprotocols` | The subprotocols to offer, separated by commas, such as `graphql-ws, mqtt`. The monitor is Down when the server accepts none of them |
| **Headers** | `headers` | A JSON object of headers to send with the upgrade request, such as `{"Authorization": "Bearer token"}`. In the API it is a string that holds this JSON |
| **Ignore TLS/SSL errors** | `ignore_tls_errors` | Accepts a certificate that isn't valid, such as a self-signed one |
| **Ignore a wrong Sec-WebSocket-Accept header** | `ignore_accept_header` | For a server that opens the connection but answers the handshake incorrectly |

The API fields go in the monitor's `config`, with the type `websocket`. `config` is a JSON string too, so the quotes inside `headers` are escaped twice:

```json
{
  "type": "websocket",
  "config": "{\"url\": \"wss://example.com/socket\", \"headers\": \"{\\\"Authorization\\\": \\\"Bearer token\\\"}\"}"
}
```

## When it is Down

| Message | What to check |
|---|---|
| `the server answered 404 Not Found instead of upgrading` | The path of the URL, and the headers when the answer is 401 or 403. Behind a reverse proxy, check that it passes the `Upgrade` and `Connection` headers on |
| `the server accepted none of the subprotocols` | The name of the subprotocol the server expects |
| `the server sent an invalid Sec-WebSocket-Accept header` | The server's handshake is wrong. If your clients connect anyway, turn on **Ignore a wrong Sec-WebSocket-Accept header** |

## Remote probes

Update your [remote probes](./self-hosting/remote-probes.md) to 0.3.0 or later before you run a WebSocket monitor from them. An older probe has no check for it.
