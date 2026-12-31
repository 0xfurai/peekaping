import { describe, expect, it } from "vitest";

type Form = { type: Record<string, string>; browser?: Record<string, unknown> & { actions: Record<string, string> } };
const files = import.meta.glob<{ monitors: { form: Form } }>("./locales/*.json", {
  eager: true,
  import: "default",
});

const strings = ({ monitors: { form } }: (typeof files)[string]): Record<string, unknown> => {
  const { actions, ...rest } = form.browser ?? { actions: {} };
  return {
    "type.browser": form.type.browser,
    ...rest,
    ...Object.fromEntries(Object.entries(actions).map(([action, label]) => [`actions.${action}`, label])),
  };
};

// i18next shows the key itself for a string a locale leaves out
describe("the strings of the browser monitor type", () => {
  it.each(Object.entries(files))("are all in %s", (_, locale) => {
    const found = strings(locale);
    expect(Object.keys(found).sort()).toEqual(Object.keys(strings(files["./locales/en-US.json"])).sort());
    for (const [key, value] of Object.entries(found)) expect(value, key).toMatch(/\S/);
    for (const key of ["step", "move_up", "move_down", "remove_step"]) expect(found[key], key).toContain("{{number}}");
    expect(found.description).toContain("BROWSER_URL");
  });
});
