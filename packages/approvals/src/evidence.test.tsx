import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { useState } from "react";
import { afterEach, describe, expect, it } from "vitest";
import { LocaleProvider } from "@menuly/i18n";
import type { UILocale } from "@menuly/i18n";
import {
  EvidenceFields,
  emptyEvidence,
  evidenceErrorsFrom,
  isoToIst,
  istToIso,
  toEvidence,
} from ".";
import type { EvidenceMember, EvidenceValue } from ".";

afterEach(() => cleanup());

const member = (
  n: number,
  role: string,
  status: "active" | "invited",
  canApprove = status === "active" && role !== "staff",
): EvidenceMember => ({
  id: `00000000-0000-0000-0000-00000000010${n}`,
  user_id: `00000000-0000-0000-0000-00000000020${n}`,
  email: `person${n}@example.test`,
  full_name: `Person ${n}`,
  role,
  is_owner: role === "owner",
  status,
  version: 1,
  created_at: "2026-12-01T00:00:00Z",
  can_approve: canApprove,
});
const MEMBERS = [
  member(1, "owner", "active"),
  member(2, "manager", "active"),
  member(3, "staff", "active"),
  member(4, "manager", "invited"),
  // An active Manager whose account the server says cannot approve (for example a disabled account).
  member(5, "manager", "active", false),
];

const FILLED: EvidenceValue = {
  method: "whatsapp",
  agreedBy: MEMBERS[1]?.user_id ?? "",
  agreedAt: "2026-12-20T10:30",
  note: "  Agreed on the call  ",
};
const NOW = Date.parse("2026-12-21T00:00:00Z");

function Harness({
  locale = "en",
  withAgreedBy = true,
}: {
  locale?: UILocale;
  withAgreedBy?: boolean;
}) {
  const [value, setValue] = useState<EvidenceValue>(emptyEvidence);
  return (
    <LocaleProvider locale={locale}>
      <EvidenceFields
        value={value}
        onChange={setValue}
        members={MEMBERS}
        withAgreedBy={withAgreedBy}
      />
      <output>{JSON.stringify(value)}</output>
    </LocaleProvider>
  );
}

describe("India time", () => {
  it("reads a datetime-local value as IST and writes UTC with seconds", () => {
    expect(istToIso("2026-12-20T10:30")).toBe("2026-12-20T05:00:00Z");
    expect(istToIso("2026-12-20T02:00")).toBe("2026-12-19T20:30:00Z");
    expect(istToIso("")).toBeNull();
    expect(isoToIst("2026-12-19T20:30:00Z")).toBe("2026-12-20T02:00");
    expect(isoToIst(null)).toBe("");
  });
});

describe("toEvidence", () => {
  it("builds the evidence with the date in UTC and the note trimmed", () => {
    expect(toEvidence(FILLED, { now: NOW })).toEqual({
      evidence: {
        method: "whatsapp",
        agreed_by_user_id: FILLED.agreedBy,
        agreed_at: "2026-12-20T05:00:00Z",
        note: "Agreed on the call",
      },
    });
  });

  it("sends no agreed_by_user_id for an external approval", () => {
    const result = toEvidence({ ...FILLED, agreedBy: "" }, { withAgreedBy: false, now: NOW });
    expect(result).toEqual({
      evidence: {
        method: "whatsapp",
        agreed_at: "2026-12-20T05:00:00Z",
        note: "Agreed on the call",
      },
    });
  });

  it("names every empty field and refuses a future date and a long note", () => {
    expect(toEvidence(emptyEvidence, { now: NOW })).toEqual({
      errors: {
        method: "evidence.error.required",
        agreed_by_user_id: "evidence.error.required",
        agreed_at: "evidence.error.required",
        note: "evidence.error.required",
      },
    });
    expect(toEvidence({ ...FILLED, agreedAt: "2026-12-22T10:00" }, { now: NOW })).toEqual({
      errors: { agreed_at: "evidence.error.agreed_at_future" },
    });
    expect(toEvidence({ ...FILLED, note: "x".repeat(2001) }, { now: NOW })).toEqual({
      errors: { note: "evidence.error.note_invalid" },
    });
  });

  it("maps the server's whole-evidence refusals to their own messages", () => {
    expect(evidenceErrorsFrom({ evidence: "external_not_allowed_dietary" })).toEqual({
      form: "item.error.external_not_allowed_dietary",
    });
    expect(evidenceErrorsFrom({ evidence: "evidence_required" })).toEqual({
      form: "evidence.error.evidence_required",
    });
  });

  it("maps the server's evidence field errors", () => {
    expect(
      evidenceErrorsFrom({
        evidence: "something_else",
        "evidence.note": "note_invalid",
        "evidence.agreed_by_user_id": "agreed_by_invalid",
        "evidence.method": "weird",
        name_en: "name_required",
      }),
    ).toEqual({
      form: "evidence.error.invalid",
      note: "evidence.error.note_invalid",
      agreed_by_user_id: "evidence.error.agreed_by_invalid",
      method: "evidence.error.invalid",
    });
  });
});

describe("EvidenceFields", () => {
  it("lists only active members the server says can approve as who agreed, and fills the value", () => {
    render(<Harness />);
    const by = screen.getByLabelText("Who agreed") as HTMLSelectElement;
    expect(Array.from(by.options).map((o) => o.text)).toEqual([
      "Choose a person",
      "Person 1 (person1@example.test)",
      "Person 2 (person2@example.test)",
    ]);
    fireEvent.change(screen.getByLabelText("How it was agreed"), { target: { value: "phone" } });
    fireEvent.change(screen.getByLabelText("When it was agreed (India time)"), {
      target: { value: "2026-12-20T10:30" },
    });
    fireEvent.change(screen.getByLabelText("Note on what was agreed"), {
      target: { value: "ok" },
    });
    expect(screen.getByRole("status").textContent).toContain('"method":"phone"');
    expect(screen.getByRole("status").textContent).toContain('"agreedAt":"2026-12-20T10:30"');
  });

  it("has no who-agreed field for an external approval", () => {
    render(<Harness withAgreedBy={false} />);
    expect(screen.queryByLabelText("Who agreed")).toBeNull();
    expect(screen.getByLabelText("Note on what was agreed")).toBeDefined();
  });

  it("every field is named by its visible label in English and Kannada", () => {
    for (const [locale, labels] of [
      [
        "en",
        [
          "How it was agreed",
          "Who agreed",
          "When it was agreed (India time)",
          "Note on what was agreed",
        ],
      ],
      ["kn", ["ಹೇಗೆ ಒಪ್ಪಲಾಯಿತು", "ಯಾರು ಒಪ್ಪಿದರು", "ಯಾವಾಗ ಒಪ್ಪಲಾಯಿತು (ಭಾರತೀಯ ಸಮಯ)", "ಒಪ್ಪಿದ ವಿಷಯದ ಟಿಪ್ಪಣಿ"]],
    ] as const) {
      const { unmount } = render(<Harness locale={locale} />);
      for (const label of labels) expect(screen.getByLabelText(label)).toBeDefined();
      unmount();
    }
  });
});
