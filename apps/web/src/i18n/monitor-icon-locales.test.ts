import { describe, expect, it } from "vitest";

type IconStrings = { monitor_icon: string };
const files = import.meta.glob<{ forms: { labels: IconStrings; validation: IconStrings } }>("./locales/*.json", {
  eager: true,
  import: "default",
});
const english = files["./locales/en-US.json"].forms;
const placeholders = (value: string) => (value.match(/\{\{\w+\}\}/g) ?? []).sort();

describe("monitor icon messages", () => {
  it("explains that a single emoji can use multiple code points", () => {
    expect(english.validation.monitor_icon).toMatch(/8 Unicode code points/i);
    expect(english.validation.monitor_icon).toMatch(/emoji.*(several|multiple|more than one)/i);
  });

  it.each(Object.entries(files))("includes the label and Unicode limit in %s", (_, { forms }) => {
    for (const key of ["labels", "validation"] as const) {
      const message = forms[key].monitor_icon;
      expect(message).toMatch(/\S/);
      expect(placeholders(message)).toEqual(placeholders(english[key].monitor_icon));
    }
    expect(forms.validation.monitor_icon).toContain("Unicode");
  });
});
