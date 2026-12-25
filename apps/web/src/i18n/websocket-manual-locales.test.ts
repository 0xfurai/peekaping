import { describe, expect, it } from "vitest";

type Form = { type: Record<string, string>; websocket?: Record<string, string>; manual?: Record<string, string> };
const files = import.meta.glob<{ monitors: { form: Form; view: Record<string, unknown> } }>("./locales/*.json", {
  eager: true,
  import: "default",
});

const strings = ({ monitors: { form, view } }: (typeof files)[string]) => ({
  "type.websocket": form.type.websocket,
  "type.manual": form.type.manual,
  "view.set_status": view.set_status,
  ...form.websocket,
  ...form.manual,
});

// i18next shows the key itself for a string a locale leaves out
describe("the strings of the WebSocket and manual monitor types", () => {
  it.each(Object.entries(files))("are all in %s", (_, locale) => {
    const found = strings(locale);
    expect(Object.keys(found).sort()).toEqual(Object.keys(strings(files["./locales/en-US.json"])).sort());
    for (const [key, value] of Object.entries(found)) expect(value, key).toMatch(/\S/);
  });
});
