import { describe, expect, it } from "vitest";
import { acceptedStatusCodeOptions, isStatusCode } from "./accepted-status-codes";

const values = (selected: string[], search: string) =>
  acceptedStatusCodeOptions(selected, search).map((option) => option.value);

describe("isStatusCode", () => {
  it("takes a code from 100 to 599", () => {
    expect(["100", "200", "301", "404", "599"].every(isStatusCode)).toBe(true);
  });

  it("takes no class, no code out of range and nothing but three digits", () => {
    expect(["2XX", "099", "600", "20", "2000", " 200", "+20", ""].some(isStatusCode)).toBe(false);
  });
});

describe("acceptedStatusCodeOptions", () => {
  it("offers the classes the server takes", () => {
    expect(values([], "")).toEqual(["2XX", "3XX", "4XX", "5XX"]);
  });

  it("offers a code typed in the search, so that it can be picked", () => {
    expect(values(["2XX"], "418")).toEqual(["2XX", "3XX", "4XX", "5XX", "418"]);
    expect(values([], " 301 ")).toEqual(["2XX", "3XX", "4XX", "5XX", "301"]);
  });

  it("offers no option for a search that isn't a code", () => {
    expect(values([], "41")).toEqual(["2XX", "3XX", "4XX", "5XX"]);
    expect(values([], "600")).toEqual(["2XX", "3XX", "4XX", "5XX"]);
  });

  it("keeps the chosen codes in the list, in order, so that they can be unpicked", () => {
    expect(values(["404", "2XX", "301"], "")).toEqual(["2XX", "3XX", "4XX", "5XX", "301", "404"]);
  });

  it("lists a code once when it is both chosen and typed", () => {
    expect(values(["404"], "404")).toEqual(["2XX", "3XX", "4XX", "5XX", "404"]);
  });
});
