import { describe, expect, it, vi } from "vitest";
import { getMonitorGroupsQueryKey } from "@/api/@tanstack/react-query.gen";
import { renderAs, text } from "@/test-support/render-with-me";
import CreateEditForm, { type StatusPageFormValues } from "./create-edit-form";

vi.mock("@/lib/config", () => ({ getConfig: () => ({ API_URL: "" }) }));
// The domains field reads the host of the page it is on
vi.stubGlobal("window", { location: { hostname: "localhost" } });

const list = (...names: string[]) => names.map((name) => ({ value: `id-${name}`, label: name }));

type Shown = Pick<StatusPageFormValues, "monitors" | "sections"> & Partial<StatusPageFormValues>;

const values = (layout: Shown): StatusPageFormValues => ({
  title: "Acme",
  slug: "acme",
  published: true,
  show_locations: false,
  protected: false,
  password: "",
  has_password: false,
  domains: [],
  ...layout,
});

const editor = (layout: Shown, groups: unknown[] = []) =>
  renderAs(
    { instanceAdmin: false, role: "member" },
    <CreateEditForm mode="edit" id="page-1" initialValues={values(layout)} />,
    undefined,
    (queryClient) => queryClient.setQueryData(getMonitorGroupsQueryKey(), { data: groups })
  );

// The names of the monitor rows, and of the section name fields, from the top
const rows = (html: string) => [...html.matchAll(/data-testid="page-monitor-name">([^<]*)</g)].map((m) => m[1]);
const sectionNames = (html: string) =>
  [...html.matchAll(/<input[^>]*name="sections\.\d\.name"[^>]*value="([^"]*)"/g)].map((m) => m[1]);
const escaped = (key: string) => text(key).replace("'", "&#x27;");

const SECTIONED = {
  monitors: list("blog"),
  sections: [
    { key: "s1", name: "Web", monitors: list("site", "api") },
    { key: "s2", name: "Databases", monitors: [] },
  ],
};

describe("the status page editor's monitors", () => {
  it("lists the monitors in no section, then each section with its name and monitors in order", () => {
    const html = editor(SECTIONED);

    expect(rows(html)).toEqual(["blog", "site", "api"]);
    expect(sectionNames(html)).toEqual(["Web", "Databases"]);
    expect(html).toContain(text("status_pages.sections.outside"));
    expect(html).toContain(text("status_pages.sections.empty"));
  });

  it("says that removing a section keeps its monitors", () => {
    expect(editor(SECTIONED)).toContain(text("status_pages.sections.remove_hint"));
  });

  it("gives every monitor a handle to reorder it and a button to remove it", () => {
    const html = editor(SECTIONED);

    for (const name of ["blog", "site", "api"]) {
      expect(html).toContain(`aria-label="Reorder ${name}"`);
      expect(html).toContain(`aria-label="Remove ${name}"`);
    }
  });

  it("can't move the first section up or the last one down", () => {
    const html = editor(SECTIONED);
    const disabled = (label: string) =>
      new RegExp(`<button[^>]*aria-label="${label}"[^>]*>`).exec(html)![0].includes(' disabled=""');

    expect(disabled("Move section Web up")).toBe(true);
    expect(disabled("Move section Web down")).toBe(false);
    expect(disabled("Move section Databases up")).toBe(false);
    expect(disabled("Move section Databases down")).toBe(true);
  });

  it("shows a page without sections as its monitors and the picker alone", () => {
    const html = editor({ monitors: list("site", "api"), sections: [] });

    expect(rows(html)).toEqual(["site", "api"]);
    expect(html).toContain(text("status_pages.sections.add"));
    expect(html).not.toContain(text("status_pages.sections.outside"));
    expect(html).not.toContain(text("status_pages.sections.remove_hint"));
  });

  it("offers to add a group as a section only when the workspace has groups", () => {
    const layout = { monitors: [], sections: [] };
    const offer = `aria-label="${escaped("status_pages.sections.add_group")}"`;

    expect(editor(layout, [{ id: "g1", name: "Europe", parent_id: "" }])).toContain(offer);
    expect(editor(layout)).not.toContain(offer);
  });
});

describe("the status page editor's password", () => {
  const layout = { monitors: [], sections: [] };
  const SET = text("admin.settings.sender.password_set");

  it("has a field for the password only while protection is on", () => {
    expect(editor(layout)).not.toContain('name="password"');
    const html = editor({ ...layout, protected: true });
    expect(html).toContain('name="password"');
    expect(html).not.toContain(SET);
  });

  it("says that a page has a password, and never holds it", () => {
    const html = editor({ ...layout, protected: true, has_password: true });
    expect(html).toContain(SET);
    expect(/<input[^>]*name="password"[^>]*>/.exec(html)![0]).toContain('value=""');
  });
});
