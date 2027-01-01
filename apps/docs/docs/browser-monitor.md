---
sidebar_position: 5
---

# Browser monitors

A browser monitor opens a page in Chromium, as a visitor's browser does: it runs the page's scripts and loads its images and styles. Use it for a page that an HTTP monitor can't judge, such as a web app that answers `200` with an empty page and fills it in with JavaScript.

The monitor is Up when all of this happens before its timeout:

- the page finishes loading
- its status is an accepted one (`2XX` by default), after any redirects
- the page shows the **keyword**, if you set one
- every one of your [tests](#test-the-page) passes, if you add any

The keyword is looked for in the text a visitor can see, and the case counts. Text that a script adds after the page has loaded counts too: the check waits for it until the timeout.

For anything an HTTP monitor can tell you, use an HTTP monitor. It takes a fraction of the memory and time.

## Test the page

Under **Tests** in the monitor's form, add the steps a visitor would take and what the page must show after them. For example, to test that people can sign in:

| Step | Element | Value |
| --- | --- | --- |
| Fill in a field | `#email` | `monitor@example.com` |
| Fill in a field | `#password` | the password of a test account |
| Click an element | `text=Sign in` | |
| Address contains | | `/dashboard` |
| Text is shown | | `Welcome back` |

The steps run in order once the page has loaded. The first one that fails makes the monitor Down, and the message names it: `step 3 failed: click "text=Sign in": no such element is shown`.

| Step | Passes when |
| --- | --- |
| **Click an element** | The element is shown, enabled and not covered by another one. It gets a real mouse click. |
| **Fill in a field** | The field is shown and can be edited. The value replaces what it had, and no value empties it. |
| **Text is shown**, **Text is not shown** | The page, or the element if you name one, shows the text or doesn't. The case counts. |
| **Element is shown**, **Element is not shown** | A visitor can see the element, or can't. |
| **Address contains** | The address of the page has the value in it. |
| **JavaScript is true** | The expression is true, such as `document.querySelectorAll(".product").length > 3`. A promise is waited for. |

Name an element by a CSS selector, such as `#login` or `button[type=submit]`, or by its text, as in `text=Sign in`. The case doesn't count there, and an element with exactly that text goes before one that only contains it.

- A step that doesn't pass yet is tried again until the monitor's timeout, so there is no need to wait for a slow page. All the steps together have that timeout: raise it for a long list.
- Every page the steps lead to must load with an accepted status too.
- End with a test of what the page shows. Nothing looks at the page after the last step, so a click at the end passes whatever comes of it.
- The JavaScript runs in the page, with the access the page's own scripts have, and never in Peekaping. It can run several times in one check, so only read with it.
- The steps don't reach into frames, shadow DOM or new tabs.
- A monitor takes up to 50 steps.

:::warning Use an account made for the monitor
Whoever can open the monitor's form in Peekaping can read the values typed by its steps. They never appear in a message or a log. Also remember that the steps run at every check: don't let them place an order or send a message.
:::

## Set up a browser

Chromium isn't part of the Peekaping images, which would be several times larger with it. You run it as a container beside Peekaping and name it with `BROWSER_URL`. An install without browser monitors needs none of this.

```yaml
services:
  peekaping:
    image: 0xfurai/peekaping:latest
    restart: always
    ports:
      - "8383:8383"
    environment:
      - DB_NAME=/app/data/peekaping.db
      - BROWSER_URL=http://chromium:9222
    volumes:
      - ./.data/sqlite:/app/data

  chromium:
    image: chromedp/headless-shell:stable
    restart: always
    init: true
    shm_size: 512m
```

:::warning Don't publish the browser's port
Whoever reaches port 9222 controls the browser, and through it can reach your network. Leave it out of `ports`, so that only the containers beside it can connect.
:::

Then create a monitor of the type **Browser Monitor**.

| Variable | Default | What it does |
| --- | --- | --- |
| `BROWSER_URL` | | The address of Chromium's debugging port, such as `http://chromium:9222`. The `ws://` or `wss://` address of a service that speaks the Chrome DevTools Protocol works too. |
| `BROWSER_CONCURRENCY` | `4` | How many pages are open at the same time. A check waits for its turn, and that wait doesn't count toward its timeout. A check that gets no turn for a whole check interval is skipped. |

An address of another kind, such as `chromium:9222`, stops startup.

Chromium itself takes some 50 MB when idle. Each open page adds to that, from a few tens of MB to several hundred for a heavy one, so lower `BROWSER_CONCURRENCY` on a small machine.

## Where to set it

Set the variables on the process that runs the checks:

- **Single mode** (the default images): on Peekaping itself, as above.
- **Cluster mode**: on the `peekaping-probe` instances. The Docker Compose files pass on `BROWSER_URL` from your `.env`. With Helm, set it under `config.env` in the chart's values.
- **A [remote probe](./self-hosting/remote-probes.md)**: on the probe, with a browser of its own beside it.

A probe without `BROWSER_URL` runs no browser monitors, and the monitor form doesn't let you choose it for one. In single mode, a browser monitor on an install without `BROWSER_URL` is Down and says so.

## Good to know

- Each check opens the page in a fresh session, without cookies or cache from the one before.
- The response time runs from opening the page until it has loaded, or until it shows the keyword and the last step has passed.
- **Ignore TLS/SSL errors** opens a page whose certificate isn't trusted, such as a self-signed one.
- A page that opens an alert is loaded as if the visitor had closed it, and downloads are refused.
- Browser monitors don't run while [`BLOCK_PRIVATE_TARGETS`](./architecture/api-server.md#blocking-private-targets) is on. The browser makes the connections, so Peekaping can't check their addresses.

## Messages

| Message | What to do |
| --- | --- |
| `no browser is set up for browser checks: set BROWSER_URL` | Set `BROWSER_URL` on the process that runs the check. |
| `could not open a page in the browser: …` | Peekaping can't reach the browser, or it isn't a Chromium. Check that it runs and that the address is right. |
| `the page failed to load: net::ERR_…` | Chromium couldn't open the page. The code is the one Chrome shows, such as `net::ERR_NAME_NOT_RESOLVED`. The name is looked up from the browser's container, not from Peekaping's. |
| `the page failed to load: it did not finish loading within …` | Something on the page never finished. Raise the timeout, or use an HTTP monitor. |
| `the page loaded with status: …` | The status isn't one of the accepted ones. |
| `the page loaded, but the keyword did not appear on it` | The text didn't show before the timeout. |
| `step … failed: …` | The step and what kept it from passing at the timeout. Open the page in a private window and take the same steps. |
| `at step …, the page loaded with status: …` | A step led to a page whose status isn't an accepted one. |
