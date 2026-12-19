import { describe, expect, it } from "vitest";
import { formatRupees, parseRupees, toInputRupees } from "./rupees";

describe("parseRupees", () => {
  it.each([
    ["120", 12000],
    ["120.5", 12050],
    ["120.50", 12050],
    ["0.05", 5],
    ["  35 ", 3500],
    ["1000000", 100000000],
  ])("reads %j as %i paise", (input, paise) => {
    expect(parseRupees(input)).toEqual({ paise });
  });

  it.each([
    ["-5", "invalid"],
    ["1.234", "invalid"],
    ["1,200", "invalid"],
    ["₹120", "invalid"],
    ["", "invalid"],
    ["abc", "invalid"],
    ["12.", "invalid"],
    [".5", "invalid"],
    ["1e3", "invalid"],
    ["0", "zero"],
    ["0.00", "zero"],
    ["1000000.01", "too_large"],
    ["99999999999999999999", "too_large"],
  ])("refuses %j as %s, never a wrong amount", (input, error) => {
    expect(parseRupees(input)).toEqual({ error });
  });
});

describe("formatRupees", () => {
  it("groups the way Indian prices are written", () => {
    expect(formatRupees(12000)).toBe("₹120");
    expect(formatRupees(12050)).toBe("₹120.50");
    expect(formatRupees(100000000)).toBe("₹10,00,000");
  });

  it("gives the editable text of an amount", () => {
    expect(toInputRupees(12000)).toBe("120");
    expect(toInputRupees(12050)).toBe("120.50");
    expect(toInputRupees(5)).toBe("0.05");
  });
});
