import { describe, expect, it } from "vitest";

type Strings = Record<string, string>;
const files = import.meta.glob<{ status_pages: { sections?: Strings } }>("./locales/*.json", {
  eager: true,
  import: "default",
});
const english = files["./locales/en-US.json"].status_pages.sections!;
const placeholders = (value: string) => (value.match(/\{\{\w+\}\}/g) ?? []).sort();

describe("the strings of the status page sections", () => {
  it.each(Object.entries(files))("are all in %s, with English's placeholders", (_, locale) => {
    const strings = locale.status_pages.sections ?? {};
    expect(Object.keys(strings).sort()).toEqual(Object.keys(english).sort());
    for (const [key, value] of Object.entries(strings)) {
      expect(value.trim(), key).not.toBe("");
      expect(placeholders(value), key).toEqual(placeholders(english[key]));
    }
  });
});
