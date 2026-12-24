import { describe, expect, it } from "vitest";
import { call, line, order, phone, table, view } from "./fixtures";
import { nextSound } from "./sounds";

const second = phone({ id: "00000000-0000-0000-0000-0000000000f2" });

describe("nextSound", () => {
  it.each([
    [
      "the first phone waiting at a table",
      view(),
      view({ tables: [table({ phones: [phone()] })] }),
      "once",
    ],
    [
      "a second phone waiting at the same table",
      view({ tables: [table({ phones: [phone()] })] }),
      view({ tables: [table({ phones: [phone(), second] })] }),
      "none",
    ],
    ["a new order in the kitchen", view(), view({ orders: [order()] }), "once"],
    [
      "an order a PIN sends to the kitchen",
      view({ orders: [order({ lines: [line({ state: "waiting_for_table" })] })] }),
      view({ orders: [order()] }),
      "once",
    ],
    [
      "a dish of a known order marked as being made",
      view({ orders: [order()] }),
      view({ orders: [order({ lines: [line({ state: "being_made" })] })] }),
      "none",
    ],
    [
      "a phone that calls the staff",
      view(),
      view({ tables: [table({ phones: [phone({ staff_called: true })] })] }),
      "repeat",
    ],
    [
      "a call someone answered",
      view(),
      view({
        tables: [table({ phones: [phone({ staff_called: true, staff_on_the_way: true })] })],
      }),
      "once",
    ],
    ["a call for the waiter", view(), view({ calls: [call()] }), "repeat"],
    [
      "an order waiting for staff",
      view(),
      view({ orders: [order({ lines: [line({ state: "waiting_for_staff" })] })] }),
      "repeat",
    ],
    [
      "nothing on the first load",
      null,
      view({ orders: [order()], tables: [table({ phones: [phone()] })] }),
      "none",
    ],
    ["a call on the first load", null, view({ calls: [call()] }), "repeat"],
    [
      "an order waiting for staff on the first load",
      null,
      view({ orders: [order({ lines: [line({ state: "waiting_for_staff" })] })] }),
      "repeat",
    ],
  ] as const)("%s", (_, before, after, want) => {
    expect(nextSound(before, after)).toBe(want);
  });
});
