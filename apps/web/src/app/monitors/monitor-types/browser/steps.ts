import { z } from "zod";

// What each action of a step takes, in the order they are offered. The server checks the same.
const FIELDS = {
  click: { selector: "required", value: "none" },
  fill: { selector: "required", value: "optional" }, // without a value it empties the field
  expect_text: { selector: "optional", value: "required" },
  expect_no_text: { selector: "optional", value: "required" },
  expect_element: { selector: "required", value: "none" },
  expect_no_element: { selector: "required", value: "none" },
  expect_url: { selector: "none", value: "required" },
  expect_script: { selector: "none", value: "required" },
} as const;

export type StepAction = keyof typeof FIELDS;

export const STEP_ACTIONS = Object.keys(FIELDS) as [StepAction, ...StepAction[]];
export const MAX_STEPS = 50;
const MAX_LENGTH = { selector: 1000, value: 5000 }; // in characters, as the server counts them

export const stepFields = (action: StepAction) => FIELDS[action];

export const stepSchema = z
  .object({
    action: z.enum(STEP_ACTIONS),
    selector: z.string(),
    value: z.string(),
  })
  .superRefine((step, ctx) => {
    const fields = FIELDS[step.action];
    const given = { selector: step.selector.replace(/^text=/, ""), value: step.value };
    for (const name of ["selector", "value"] as const) {
      if (fields[name] === "none") continue; // not shown, and not saved
      const maximum = MAX_LENGTH[name];
      if ([...step[name]].length > maximum) {
        ctx.addIssue({ code: z.ZodIssueCode.too_big, type: "string", maximum, inclusive: true, path: [name] });
      }
      if (fields[name] === "required" && !given[name].trim()) {
        ctx.addIssue({ code: z.ZodIssueCode.custom, path: [name], message: "Required" });
      }
    }
  });

export type BrowserStep = z.infer<typeof stepSchema>;

export const newStep: BrowserStep = { action: "click", selector: "", value: "" };

const isAction = (value: unknown): value is StepAction => typeof value === "string" && value in FIELDS;

export const readSteps = (saved: unknown): BrowserStep[] => {
  if (!Array.isArray(saved)) return [];
  const text = (value: unknown) => (typeof value === "string" ? value : "");
  return saved.flatMap((step) =>
    isAction(step?.action) ? [{ action: step.action, selector: text(step.selector), value: text(step.value) }] : []
  );
};

// The steps to save, without what was typed for another action
export const writeSteps = (steps: BrowserStep[]): Partial<BrowserStep>[] =>
  steps.map(({ action, selector, value }) => ({
    action,
    ...(FIELDS[action].selector !== "none" && selector && { selector }),
    ...(FIELDS[action].value !== "none" && value && { value }),
  }));
