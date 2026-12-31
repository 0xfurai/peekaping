// The monitor types whose target is usually a public name, so that its domain can be looked up. The
// server has the same list (watchedTypes in its domain_expiry module).
const WATCHED_TYPES = [
  "http",
  "http-keyword",
  "http-json-query",
  "tcp",
  "ping",
  "dns",
  "grpc-keyword",
  "smtp",
  "mqtt",
  "websocket",
  "browser",
];

// Whether domain expiry notifications have an effect for a monitor of the type
export const watchesDomain = (type: string | undefined): boolean => WATCHED_TYPES.includes(type ?? "");
