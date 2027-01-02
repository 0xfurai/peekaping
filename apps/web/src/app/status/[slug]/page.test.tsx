import { describe, expect, it, vi } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { AxiosError, AxiosHeaders } from "axios";
import {
  getStatusPagesSlugBySlugMonitorsQueryKey,
  getStatusPagesSlugBySlugQueryKey,
} from "@/api/@tanstack/react-query.gen";
import type {
  StatusPageMonitorWithHeartbeatsAndUptimeDto,
  StatusPagePublicHeartbeatDto,
  StatusPagePublicIncidentDto,
  StatusPagePublicSectionDto,
} from "@/api/types.gen";
import { text } from "@/test-support/render-with-me";
import { createCustomDomainUnavailableRoute } from "@/routes/public-routes";
import PublicStatusPage from "./page";

vi.mock("@/lib/config", () => ({ getConfig: () => ({ API_URL: "" }) }));
// The bars read the timezone, and its provider needs a browser's localStorage
vi.mock("@/context/timezone-context", () => ({
  useTimezone: () => ({ timezone: "UTC", setTimezone: () => {} }),
}));

const answer = (status: number, data: unknown) => {
  const config = { headers: new AxiosHeaders() };
  return new AxiosError("Request failed", "ERR_BAD_RESPONSE", config, null, {
    status,
    statusText: "",
    headers: {},
    config,
    data,
  });
};

const UNAVAILABLE = answer(503, {
  message: "This status page is unavailable",
  data: null,
  error: { code: "STATUS_PAGE_UNAVAILABLE" },
});
const LOCKED = answer(403, {
  message: "This status page needs a password",
  data: null,
  error: { code: "STATUS_PAGE_PASSWORD_REQUIRED", slug: "acme" },
});
const NOT_FOUND = answer(404, { message: "Status page not found" });

// The public page of /status/acme after the server answered its request with the error. Static
// markup runs no effects, and retryOnMount off keeps the failed request from looking pending again.
const pageAfter = (error: AxiosError) => {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false, retryOnMount: false } },
  });
  const queryKey = getStatusPagesSlugBySlugQueryKey({ path: { slug: "acme" } });
  queryClient.getQueryCache().build(queryClient, { queryKey }).setState({
    status: "error",
    error,
    fetchStatus: "idle",
    errorUpdateCount: 1,
    errorUpdatedAt: Date.now(),
  });
  return renderToStaticMarkup(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter initialEntries={["/status/acme"]}>
        <Routes>
          <Route path="/status/:slug" element={<PublicStatusPage />} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>
  );
};

describe("PublicStatusPage", () => {
  it("says the page is unavailable, neither an error nor not found, for a suspended workspace's page", () => {
    const html = pageAfter(UNAVAILABLE);
    expect(html).toContain(text("status.messages.status_page_unavailable"));
    expect(html).not.toContain(text("status.messages.status_page_not_found"));
    expect(html).not.toContain('role="alert"');
  });

  it("asks for the password of a page that has one, and doesn't call it missing", () => {
    const html = pageAfter(LOCKED);
    expect(html).toContain(text("status.password.title"));
    expect(html).toContain('type="password"');
    expect(html).not.toContain(text("status.messages.status_page_not_found"));
  });

  it("still says not found for a page that isn't there", () => {
    const html = pageAfter(NOT_FOUND);
    expect(html).toContain(text("status.messages.status_page_not_found"));
    expect(html).not.toContain(text("status.messages.status_page_unavailable"));
  });
});

const PAGE = {
  auto_refresh_interval: 30,
  created_at: "2026-10-01T00:00:00Z",
  custom_css: "",
  description: "",
  footer_text: "",
  icon: "",
  incidents: [] as StatusPagePublicIncidentDto[],
  id: "page-1",
  published: true,
  sections: [],
  show_locations: true,
  slug: "acme",
  theme: "auto",
  title: "Acme status",
  updated_at: "2026-10-01T00:00:00Z",
};

const UP = 1;
const DOWN = 0;
const MAINTENANCE = 3;

const beat = (status: number): StatusPagePublicHeartbeatDto => ({
  id: `beat-${status}`,
  status,
  ping: 10,
  time: "2026-10-25T00:00:00Z",
  end_time: "2026-10-25T00:00:00Z",
});

const monitor = (
  name: string,
  status: number,
  extra: Partial<StatusPageMonitorWithHeartbeatsAndUptimeDto> = {}
): StatusPageMonitorWithHeartbeatsAndUptimeDto => ({
  active: true,
  heartbeats: [beat(UP), beat(status)],
  id: `id-${name}`,
  name,
  section_id: "",
  status,
  type: "http",
  uptime_24h: 99.5,
  ...extra,
});

// The opening tag and the text of every element with the test id in the markup
const elementsWith = (html: string, testId: string) =>
  [...html.matchAll(new RegExp(`<[^>]*data-testid="${testId}"[^>]*>([^<]*)`, "g"))].map((match) => ({
    tag: match[0],
    text: match[1],
  }));

// The markup of /status/acme once both requests answered
const markupOf = (
  monitors: StatusPageMonitorWithHeartbeatsAndUptimeDto[],
  sections: StatusPagePublicSectionDto[] = [],
  page: Partial<typeof PAGE> = {}
) => {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  const path = { slug: "acme" };
  queryClient.setQueryData(getStatusPagesSlugBySlugQueryKey({ path }), {
    data: { ...PAGE, ...page, sections },
    message: "",
  });
  queryClient.setQueryData(getStatusPagesSlugBySlugMonitorsQueryKey({ path }), {
    data: monitors,
    message: "",
  });
  return renderToStaticMarkup(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter initialEntries={["/status/acme"]}>
        <Routes>
          <Route path="/status/:slug" element={<PublicStatusPage />} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>
  );
};

const pageWith = (monitors: StatusPageMonitorWithHeartbeatsAndUptimeDto[]) => {
  const html = markupOf(monitors);
  return {
    overall: elementsWith(html, "status-page-overall-status")[0]?.text,
    cards: html
      .split('data-testid="status-page-monitor"')
      .slice(1)
      .map((card) => ({
        status: elementsWith(card, "status-page-monitor-status")[0]?.text,
        locations: elementsWith(card, "status-page-location-status").map((el) => el.text),
        history: elementsWith(card, "status-page-history").map((el) =>
          el.tag.includes("opacity-50")
        ),
      })),
  };
};

it("renders monitor icons on the public page as plain text", () => {
  const html = markupOf([monitor("Shop", UP, { icon: "🛒" }), monitor("Web", DOWN, { icon: "<img>" })]);
  expect(html).toContain("🛒</bdi>Shop");
  expect(html).toContain("&lt;img&gt;</bdi>Web");
});

const LOCATIONS = [
  { name: "Local", status: DOWN, uptime_24h: 90, heartbeats: [beat(DOWN)] },
  { name: "Paris", status: UP, uptime_24h: 100, heartbeats: [beat(UP)] },
];

describe("PublicStatusPage, a monitor that isn't checked", () => {
  const NOT_MONITORED = text("status.messages.not_monitored");

  it("says Not monitored for a paused monitor instead of its last status", () => {
    const page = pageWith([monitor("api", DOWN, { active: false })]);
    expect(page.cards[0].status).toBe(NOT_MONITORED);
  });

  // The server sends active: false for a monitor of a turned-off type as well
  it("says Not monitored for a monitor of a turned-off type, whatever its last status", () => {
    const page = pageWith([
      monitor("docker", UP, { active: false, type: "docker" }),
      monitor("other", MAINTENANCE, { active: false, type: "docker" }),
    ]);
    expect(page.cards.map((card) => card.status)).toEqual([NOT_MONITORED, NOT_MONITORED]);
  });

  it("says Not monitored for each location too", () => {
    const page = pageWith([monitor("api", DOWN, { active: false, locations: LOCATIONS })]);
    expect(page.cards[0].status).toBe(NOT_MONITORED);
    expect(page.cards[0].locations).toEqual([NOT_MONITORED, NOT_MONITORED]);
  });

  it("keeps the locations' own statuses for a monitor that is checked", () => {
    const page = pageWith([monitor("api", UP, { locations: LOCATIONS })]);
    expect(page.cards[0].locations).toEqual([text("status.messages.down"), text("status.messages.operational")]);
  });

  it("still draws the history, dimmed, and leaves a checked monitor's history as it was", () => {
    const page = pageWith([
      monitor("unchecked", DOWN, { active: false }),
      monitor("live", UP),
      monitor("unchecked-locations", UP, { active: false, locations: LOCATIONS }),
    ]);
    expect(page.cards.map((card) => card.history)).toEqual([[true], [false], [true, true]]);
  });

  it("doesn't let a stale Down change the page's overall state", () => {
    const page = pageWith([monitor("live", UP), monitor("unchecked", DOWN, { active: false })]);
    expect(page.overall).toBe(text("status.messages.all_systems_operational"));
  });

  it("doesn't let a stale Maintenance change the page's overall state", () => {
    const page = pageWith([monitor("live", UP), monitor("unchecked", MAINTENANCE, { active: false })]);
    expect(page.overall).toBe(text("status.messages.all_systems_operational"));
  });

  it("still lets a monitor that is checked and Down make the page a partial outage", () => {
    const page = pageWith([monitor("live", DOWN), monitor("unchecked", UP, { active: false })]);
    expect(page.overall).toBe(text("status.messages.partial_system_outage"));
  });

  it("shows the overall state of a page with no monitors when none is checked", () => {
    const page = pageWith([
      monitor("a", DOWN, { active: false }),
      monitor("b", MAINTENANCE, { active: false }),
    ]);
    expect(page.overall).toBe(text("status.messages.all_systems_operational"));
  });
});

// A monitor that is checked but has no result yet is Pending, not Down (PP-361)
describe("PublicStatusPage, a monitor that is checked and Pending", () => {
  const PENDING = 2;

  it("says Pending, not Down, and doesn't make the page an outage", () => {
    const page = pageWith([monitor("new", PENDING, { heartbeats: [] })]);
    expect(page.cards[0].status).toBe(text("monitors.view.status.pending"));
    expect(page.overall).toBe(text("status.messages.all_systems_operational"));
  });

  it("is not taken for a monitor that isn't checked", () => {
    const page = pageWith([monitor("new", PENDING), monitor("paused", PENDING, { active: false })]);
    expect(page.cards.map((card) => card.status)).toEqual([
      text("monitors.view.status.pending"),
      text("status.messages.not_monitored"),
    ]);
  });
});

describe("PublicStatusPage, sections", () => {
  // The headings in the order the page has them: h2 names a section and h3 a monitor
  const headings = (html: string) =>
    [...html.matchAll(/<h([23])[^>]*>([^<]*)<\/h\1>/g)].map(([, level, name]) => `h${level} ${name}`);

  const WEB = { id: "web", name: "Web" };
  const DATA = { id: "data", name: "Databases" };

  it("shows the monitors in no section first, and then each section under its heading", () => {
    const html = markupOf(
      [
        monitor("blog", UP),
        monitor("site", UP, { section_id: "web" }),
        monitor("api", UP, { section_id: "web" }),
        monitor("db", UP, { section_id: "data" }),
      ],
      [WEB, DATA]
    );
    expect(headings(html)).toEqual(["h3 blog", "h2 Web", "h3 site", "h3 api", "h2 Databases", "h3 db"]);
  });

  it("orders the sections as the page lists them", () => {
    const html = markupOf(
      [monitor("db", UP, { section_id: "data" }), monitor("site", UP, { section_id: "web" })],
      [DATA, WEB]
    );
    expect(headings(html)).toEqual(["h2 Databases", "h3 db", "h2 Web", "h3 site"]);
  });

  it("leaves out a section with no monitor to show", () => {
    const html = markupOf([monitor("site", UP, { section_id: "web" })], [DATA, WEB]);
    expect(headings(html)).toEqual(["h2 Web", "h3 site"]);
  });

  // The page and its monitors are read by two requests, which a save can fall between
  it("shows a monitor of a section the page doesn't name yet with those in none", () => {
    const html = markupOf([monitor("new", UP, { section_id: "added" }), monitor("site", UP, { section_id: "web" })], [WEB]);
    expect(headings(html)).toEqual(["h3 new", "h2 Web", "h3 site"]);
  });

  it("has no section or heading of its own on a page without sections", () => {
    const html = markupOf([monitor("site", UP), monitor("api", UP)]);
    expect(headings(html)).toEqual(["h3 site", "h3 api"]);
    expect(html).not.toContain("<section");
    // The monitors share the one panel of the list
    expect(html.match(/rounded-2xl border bg-card/g)).toHaveLength(1);
    expect(html).toMatch(/<div class="space-y-4"><div class="[^"]*bg-card[^"]*"><div class="status-page-monitor/);
  });
});

describe("createCustomDomainUnavailableRoute", () => {
  // A custom domain whose lookup answered unavailable shows the same page at every address
  it("shows the unavailable page on a custom domain", () => {
    const html = renderToStaticMarkup(
      <MemoryRouter initialEntries={["/"]}>
        <Routes>{createCustomDomainUnavailableRoute()}</Routes>
      </MemoryRouter>
    );
    expect(html).toContain(text("status.messages.status_page_unavailable"));
  });
});

const INCIDENT: StatusPagePublicIncidentDto = {
  id: "incident-1",
  title: "Payments are <b>delayed</b>",
  message: "Line one\nLine two",
  severity: "warning",
  created_at: "2026-10-25T10:00:00Z",
  updated_at: "2026-10-25T10:00:00Z",
};

describe("PublicStatusPage, incidents", () => {
  const posted = text("status_pages.incidents.posted").replace("{{time}}", "");
  const updated = text("status_pages.incidents.updated").replace("{{time}}", "");

  it("shows them in the server's order, above the monitors, as plain text", () => {
    const html = markupOf([monitor("api", UP)], [], {
      incidents: [INCIDENT, { ...INCIDENT, id: "incident-2", title: "Search is down", severity: "critical" }],
    });
    expect([...html.matchAll(/data-severity="(\w+)"/g)].map((match) => match[1])).toEqual(["warning", "critical"]);
    expect(html).toContain("Payments are &lt;b&gt;delayed&lt;/b&gt;");
    expect(html).toContain("Line one\nLine two");
    expect(html.indexOf("Search is down")).toBeLessThan(html.indexOf('data-testid="status-page-monitor"'));
  });

  it("says when one was changed, once it was", () => {
    const html = markupOf([], [], { incidents: [INCIDENT] });
    expect(html).toContain(posted);
    expect(html).not.toContain(updated);
    expect(markupOf([], [], { incidents: [{ ...INCIDENT, updated_at: "2026-10-25T11:00:00Z" }] })).toContain(updated);
  });
});

describe("PublicStatusPage, custom CSS", () => {
  it("is in the page, after the app's own styles", () => {
    const html = markupOf([], [], { custom_css: "h1 { color: red }" });
    expect(elementsWith(html, "status-page-custom-css").map((el) => el.text)).toEqual(["h1 { color: red }"]);
  });

  it("adds no style element to a page without any", () => {
    expect(markupOf([])).not.toContain("<style");
  });

  // The class names are in the docs, and people's CSS relies on them
  it("finds the documented class names", () => {
    const html = markupOf(
      [monitor("api", UP, { section_id: "s1" })],
      [{ id: "s1", name: "Web" }],
      { description: "About", footer_text: "Bye", icon: "/icon.png", incidents: [INCIDENT] }
    );
    const classes = [...html.matchAll(/class="([^"]*)"/g)].flatMap((match) => match[1].split(" "));
    for (const name of ["", "-icon", "-title", "-description", "-overall", "-incident", "-section", "-monitor", "-footer"]) {
      expect(classes).toContain(`status-page${name}`);
    }
  });
});
