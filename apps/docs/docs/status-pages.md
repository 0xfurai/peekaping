---
sidebar_position: 5
---

# Status pages

A status page shows the public the status and uptime of the monitors you choose. Create one under **Status Pages**. Once published, it is served at `/status/<slug>` and at its [custom domains](./self-hosting/docker-with-sqlite.md#custom-domains-and-https).

The page's title is the title of its browser tab, and its **Icon URL** is the tab's icon.

## Password

**Settings → Password protection** in the status page form makes the page ask its visitors for a password, on its slug and on its custom domains. The password has at least 8 characters. Peekaping stores only a hash of it, so nobody can read it back; type a new one to replace it.

A visitor who enters the password isn't asked again in that browser for 30 days. Changing the password asks everyone again. An address that keeps getting it wrong is locked out of the page for a while, by the same [settings](./architecture/api-server.md) as the login (`BRUTEFORCE_MAX_ATTEMPTS`, `BRUTEFORCE_WINDOW`, `BRUTEFORCE_LOCKOUT`).

- The page shows nothing about itself before the password, not even its title. Members of the workspace are asked too.
- A page with a password doesn't make the [badges](./badges.md) of its monitors public. A monitor that is on another published page without a password keeps its badges.
- The workspace export holds the hash, so an imported page has the same password.

In the API, `password` on create and update sets it, an empty one removes it, and `password_protected` says whether there is one. The public endpoints of the page, `/api/v1/status-pages/slug/{slug}/monitors/homepage` included, answer 403 with the code `STATUS_PAGE_PASSWORD_REQUIRED` without a token. `POST /api/v1/status-pages/slug/{slug}/unlock` with `{"password": "..."}` answers the token, which you send as the `X-Status-Page-Token` header.

## Incidents

An incident is a notice you write for the visitors of a status page, such as "Payments are delayed". Post one from the **Incidents** card at the top of the page's edit page. It has a title, an optional message and a severity: information, warning or critical. The message is plain text and keeps its line breaks.

Open incidents show at the top of the public page, newest first, with when each was posted and last changed. **Resolve** takes an incident off the public page and keeps it in the list, where you can reopen it. Each change is saved right away, without saving the page's form, and an open page picks it up at its next refresh.

An incident is only what you write. A monitor going down doesn't post one, and an incident changes no monitor's status and sends no notification.

In the API, `GET` and `POST /api/v1/status-pages/incidents/{id}` list and post the incidents of the status page with that ID, and `PATCH` and `DELETE /api/v1/status-pages/incidents/{id}/{incidentId}` change and delete one. The public page answers its open ones as `incidents`. The workspace export holds the incidents of each page, open and resolved.

## Sections

Sections split a page into named parts, such as "Website" and "Payments". Press **Add section** in the status page form, name it and add its monitors. A monitor is in one section at most.

- **Order**: drag monitors to reorder them or to move them to another section, and move a section with its up and down buttons. A page without sections can have its monitors put in order too.
- **On the public page**, the monitors in no section come first, and then each section under its heading. A section with no monitor to show is left out.
- **Removing a section** keeps its monitors on the page, in no section.

**Add group as a section** makes a section with the name of a [monitor group](./monitor-groups.md) and the monitors that the group and its inner groups hold at that moment. Later changes to the group don't change the page.

In the API, `sections` on create and update is the list of sections in order, each with a `name` and its `monitor_ids`. An update replaces the whole list, and an empty one removes the sections.

## Custom CSS

**Customization → Custom CSS** in the status page form holds CSS that the public page applies, on its slug and on its custom domains. The dashboard never applies it. In the API it is the `custom_css` field of a status page.

```css
.status-page {
  --background: #0b1020;
  --foreground: #e8ecff;
  --card: #151b33;
}

.status-page-title {
  letter-spacing: -0.02em;
}

.dark .status-page-monitor {
  border-color: #2b3563;
}
```

Your rules win over the page's own without `!important`. Use these class names, which stay the same between versions; any other class on the page can change:

| Class | What it is |
|---|---|
| `status-page` | The whole page |
| `status-page-icon` | The icon at the top |
| `status-page-title` | The title |
| `status-page-description` | The description |
| `status-page-overall` | The overall status line |
| `status-page-incident` | An open incident |
| `status-page-section` | A section, with its heading and monitors |
| `status-page-monitor` | A monitor's row |
| `status-page-footer` | The footer text |

The page's colors are CSS variables you can set on `.status-page`: `--background`, `--foreground`, `--card`, `--card-foreground`, `--primary`, `--muted-foreground` and `--border`. The `html` element has the class `dark` while a visitor uses the dark theme.

### What it can't do

The CSS runs in every visitor's browser, so it can't load anything from another address: that would tell the address who visits your page, and let it change the page later. Saving is refused, with an error that names the problem, when the CSS has:

- `@import`, `image-set()`, `image()` or `src()`
- a `url()` other than a `data:` URL or a `#fragment`, so an image or a font has to be embedded as a `data:` URL
- the characters `</`
- more than 50,000 characters

These are refused in comments and strings too.

Every member of a workspace can edit its status pages, their CSS included. CSS can hide or cover parts of the page and add text to it, so give the member role only to people you trust with what your status page says.
