import { describe, expect, it } from "vitest";

type Strings = { [key: string]: string | Strings };
const files = import.meta.glob<{ settings: { workspace_import: { kuma?: Strings } } }>("./locales/*.json", {
  eager: true,
  import: "default",
});
const placeholders = (value: string) => (value.match(/\{\{\w+\}\}/g) ?? []).sort();

const flatten = (strings: Strings, prefix = ""): [string, string][] =>
  Object.entries(strings).flatMap(([key, value]) =>
    typeof value === "string" ? [[prefix + key, value] as [string, string]] : flatten(value, `${prefix}${key}.`)
  );
const stringsOf = (path: string) => new Map(flatten(files[path].settings.workspace_import.kuma ?? {}));
const english = stringsOf("./locales/en-US.json");

describe("the strings of the import from Uptime Kuma", () => {
  it.each(Object.keys(files))("are all in %s, with English's placeholders", (path) => {
    const strings = stringsOf(path);
    expect([...strings.keys()].sort()).toEqual([...english.keys()].sort());
    for (const [key, value] of strings) {
      expect(value.trim(), key).not.toBe("");
      expect(placeholders(value), key).toEqual(placeholders(english.get(key)!));
    }
  });
});
