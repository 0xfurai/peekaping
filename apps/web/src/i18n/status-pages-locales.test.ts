import { describe, expect, it } from "vitest";

type Strings = Record<string, string>;
const PARTS = ["sections", "custom_css", "incidents", "password"] as const;
const files = import.meta.glob<{ status_pages: Partial<Record<(typeof PARTS)[number], Strings>> }>(
  "./locales/*.json",
  { eager: true, import: "default" }
);
const placeholders = (value: string) => (value.match(/\{\{\w+\}\}/g) ?? []).sort();

describe.each(PARTS)("the strings of status_pages.%s", (part) => {
  const english = files["./locales/en-US.json"].status_pages[part]!;

  it.each(Object.entries(files))("are all in %s, with English's placeholders", (_, locale) => {
    const strings = locale.status_pages[part] ?? {};
    expect(Object.keys(strings).sort()).toEqual(Object.keys(english).sort());
    for (const [key, value] of Object.entries(strings)) {
      expect(value.trim(), key).not.toBe("");
      expect(placeholders(value), key).toEqual(placeholders(english[key]));
    }
  });
});
