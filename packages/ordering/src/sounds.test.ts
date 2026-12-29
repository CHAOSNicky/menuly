import { afterEach, describe, expect, it, vi } from "vitest";
import { call, line, order, phone, table, view } from "./fixtures";
import { createBeeper, hasNews, nextSound } from "./sounds";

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
      "an order someone confirmed",
      view({ orders: [order({ lines: [line({ state: "waiting_for_staff" })] })] }),
      view({ orders: [order()] }),
      "none",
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

describe("one sound when an order becomes fully ready", () => {
  const cooking = line({ state: "being_made" });
  const ready = line({ state: "ready" });
  const other = line({ id: "00000000-0000-0000-0000-0000000000c2", state: "being_made" });
  const gone = line({ id: "00000000-0000-0000-0000-0000000000c2", state: "cancelled" });
  const of = (...lines: ReturnType<typeof line>[]) => view({ orders: [order({ lines })] });
  const served = (...lines: ReturnType<typeof line>[]) =>
    view({ orders: [order({ lines, served_at: "2026-01-01T10:05:00Z" })] });
  it.each([
    ["the last dish ready", of(cooking), of(ready), true],
    ["the last dish ready beside a cancelled one", of(cooking, gone), of(ready, gone), true],
    ["one of two ready", of(cooking, other), of(ready, other), false],
    ["an order already served", served(cooking), served(ready), false],
    ["the first load", null, of(ready), false],
    ["still ready", of(ready), of(ready), false],
    ["ready again after an undo", of(cooking), of(ready), true],
  ])("%s", (_, before, after, want) => {
    expect(hasNews(before, after)).toBe(want);
  });
});

describe("the beeper", () => {
  afterEach(() => vi.unstubAllGlobals());

  // A browser suspends audio when the tablet sleeps: each sound wakes it again.
  it("wakes the audio before it plays", () => {
    const resume = vi.fn(() => Promise.resolve());
    const tone = {
      frequency: { value: 0 },
      connect: (next: object) => next,
      start() {},
      stop() {},
    };
    vi.stubGlobal(
      "AudioContext",
      class {
        currentTime = 0;
        destination = {};
        resume = resume;
        createOscillator = () => tone;
        createGain = () => ({ gain: { value: 0 }, connect: (next: object) => next });
      },
    );
    const beeper = createBeeper();
    beeper.unlock();
    resume.mockClear();
    beeper.play();
    expect(resume).toHaveBeenCalled();
  });
});
