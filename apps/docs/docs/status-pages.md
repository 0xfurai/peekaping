---
sidebar_position: 5
---

# Status pages

A status page shows the public the status and uptime of the monitors you choose. Create one under **Status Pages**. Once published, it is served at `/status/<slug>` and at its [custom domains](./self-hosting/docker-with-sqlite.md#custom-domains-and-https).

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
| `status-page-section` | A section, with its heading and monitors |
| `status-page-monitor` | A monitor's card |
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
