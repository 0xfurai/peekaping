---
sidebar_position: 3
---

# Run without login

If you are the only person who uses Peekaping, at home, you can turn login off. Peekaping then opens straight to your monitors: no account, no password and no login page.

:::danger
Without login, anyone who can reach Peekaping's address has full control of it. They can read the passwords and keys saved in your monitors and notification channels, change or delete everything, and make Peekaping send requests inside your network. Never expose it to the internet.
:::

## Turn login off

Set `DISABLE_AUTH=true` and restart Peekaping:

```bash
docker run -d --restart=always \
  -p 8383:8383 \
  -e DB_NAME=/app/data/peekaping.db \
  -e DISABLE_AUTH=true \
  -v $(pwd)/.data/sqlite:/app/data \
  --name peekaping \
  0xfurai/peekaping:latest
```

It works on a new install and on one that has an account already. The server's log and the web app both warn that login is off. There is no switch for it in the web app, so nobody can turn login off from a browser.

Peekaping doesn't start with `DISABLE_AUTH=true` when:

- the install has more than one user. Delete the others in Admin → Users first
- its only account is disabled
- `SIGNUP_MODE=open` or [SSO](sso.md) (`OIDC_ISSUER_URL`) is set
- `CORS_ORIGINS` is `*`, which would let any website you visit use your Peekaping

## What changes

Everyone who opens Peekaping acts as its one user, the owner. The web app hides what is about accounts and other people: members and invites, the password, two-factor authentication, the user list and logging out. The server refuses to change any of those, and doesn't delete workspaces, so a visitor can't lock you out before you turn login on again.

The API still needs an API key, which you make on the Security page. API keys stay valid when you turn login on again, so delete the ones you don't know then.

## The address you open it at

Peekaping opens without login at:

- an IP address, `localhost` or a name without a dot, such as `http://192.168.1.10:8383` or `http://nas:8383`
- a name that ends in `.local`, `.lan`, `.internal`, `.home.arpa` or `.localhost`
- the address in `CLIENT_URL`, and those in `CORS_ORIGINS`

At any other name it shows an error instead. A website could otherwise point its own name at your Peekaping and use it through your browser. If you use a name of your own at home, such as `https://peekaping.example.com`, set `CLIENT_URL` to it.

## Keep it private

- Don't forward its port on your router, and don't publish it with a tunnel such as Cloudflare Tunnel, unless something in front of it asks for a login.
- A public status page or a custom domain on the same server puts all of Peekaping on the internet, not only that page. Keep login on if you want one.
- To reach it from outside, use a VPN such as WireGuard or Tailscale, or put an authenticating [reverse proxy](reverse-proxy.md) in front of it.
- Everyone on your network can open it, guests and smart devices included.

## Turn login on again

Unset `DISABLE_AUTH` and restart. The sessions that were opened without login end.

With the Helm chart, or several API servers, stop them all before you start one with login on: a rolling update runs old and new servers side by side, and one that still runs with login off keeps letting everyone in, also as the person who just signed up.

- **If the install had an account before**, sign in with it. Its password and two-factor authentication are as you left them.
- **If the install started without login**, it has no account yet. Open Peekaping right away and sign up: the first person to sign up becomes the owner of everything in it.

Do this before you go back to a version of Peekaping that doesn't have `DISABLE_AUTH`. If the install started without login, sign up first too: an older version has no way to take over its owner, who has no password.
