---
sidebar_position: 5
---

# Host header

An HTTP monitor can connect to one address and ask for another host name. Use it to check:

- one server behind a load balancer, by its own IP address
- a site on a new server, before its DNS record points there
- a virtual host of a reverse proxy, without a DNS record

Put the address to connect to in the URL, and the host name in **Headers**:

```
http://192.168.1.10/health
```

```json
{
  "Host": "app.example.com"
}
```

This is what `curl -H "Host: app.example.com" http://192.168.1.10/health` does. It works for HTTP, keyword and JSON query monitors, and `Host` can be in any case. Add the port when the server expects one, such as `app.example.com:8443`. Write a name with other letters than ASCII in its `xn--` form.

An empty `Host` counts as none, and spaces around one are left out. A `Host` with a space inside, a line break anywhere or another character that can't be in one takes the monitor Down with `invalid Host header`, and so do two of them, such as `Host` and `host`.

## HTTPS

The header changes only the HTTP request. The TLS connection still uses the host of the URL, for the server name it asks for (SNI) and for the check of the certificate. With `https://192.168.1.10/`, the certificate must be valid for the IP address, unless you turn on **Ignore TLS/SSL errors for HTTPS websites**. A server that picks its site or certificate by SNI can still refuse the connection or answer for another site.

To check one server over HTTPS, keep the host name in the URL and have the machine that runs the checks resolve it to that server, with `extra_hosts` in Docker Compose or `hostAliases` in Kubernetes:

```yaml
extra_hosts:
  - "app.example.com:192.168.1.10"
```

## Redirects

The `Host` stays when a redirect goes to the same host and port as the URL, or from HTTP to HTTPS on the same host with the default ports, such as from `http://192.168.1.10/` to `https://192.168.1.10/`. When a redirect goes to any other host or port, or from HTTPS to HTTP, the `Host` is dropped with the other custom headers, and the request carries the host of its new address.

With `http://192.168.1.10/` and the `Host` `app.example.com`, a redirect to `https://app.example.com/` is such a redirect: the check follows it to the address that DNS gives, not to `192.168.1.10`. To check only the first answer, set **Maximum Redirects** to 0 and accept the redirect's status code.

## Proxies

Through an HTTP proxy, a monitor of an `http://` URL still reaches the host of the URL, but most proxies replace the `Host` with that host. Use a SOCKS proxy or no proxy for such a monitor.

## Remote probes

The probe makes the request, so update your [remote probes](./self-hosting/remote-probes.md) too. An older probe ignores the `Host` and sends the host of the URL.
