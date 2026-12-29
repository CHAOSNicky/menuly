import { useEffect, useState } from "react";
import type { FormEvent } from "react";
import { useT } from "@menuly/i18n";
import type { MessageKey } from "@menuly/i18n";
import { Field, FormError, useAuth } from "@menuly/auth-ui";
import type { ApiClient } from "@menuly/api-client";
import { getContacts, putContacts } from "./contactsApi";
import type { ContactProfile } from "./contactsApi";
import type { MemberApi } from "./membersApi";

type Key = Exclude<keyof ContactProfile, "version">;
type Values = Record<Key, string>;
type Load =
  { status: "loading" } | { status: "error" } | { status: "ready"; profile: ContactProfile };

const FIELDS: { key: Key; label: MessageKey; phone?: true }[] = [
  { key: "phone", label: "contacts.phone", phone: true },
  { key: "whatsapp", label: "contacts.whatsapp", phone: true },
  { key: "email", label: "contacts.email" },
  { key: "address_line1", label: "contacts.address_line1" },
  { key: "address_line2", label: "contacts.address_line2" },
  { key: "locality", label: "contacts.locality" },
  { key: "city", label: "contacts.city" },
  { key: "pincode", label: "contacts.pincode" },
  { key: "maps_url", label: "contacts.maps_url" },
];

const FIELD_ERROR: Record<Key, MessageKey> = {
  phone: "contacts.error.phone",
  whatsapp: "contacts.error.phone",
  email: "contacts.error.email",
  address_line1: "contacts.error.text",
  address_line2: "contacts.error.text",
  locality: "contacts.error.text",
  city: "contacts.error.text",
  pincode: "contacts.error.pincode",
  maps_url: "contacts.error.maps_url",
};

const PHONE_PREFIX = "+91";

// The number as the form shows it: the country code is added on saving (design note 7).
function toInput(phone: string | null): string {
  if (phone === null) return "";
  return phone.startsWith(PHONE_PREFIX) ? phone.slice(PHONE_PREFIX.length) : phone;
}

// The number as the API takes it: `+91` and ten digits. A value the person typed with the
// prefix is kept as it is; the server decides whether it is a valid number.
function toApi(input: string): string {
  const compact = input.replace(/[\s-]/g, "");
  if (compact === "") return "";
  return compact.startsWith(PHONE_PREFIX) ? compact : PHONE_PREFIX + compact;
}

function formatPhone(phone: string): string {
  const match = /^\+91(\d{5})(\d{5})$/.exec(phone);
  return match ? `${PHONE_PREFIX} ${match[1]} ${match[2]}` : phone;
}

function valuesOf(profile: ContactProfile): Values {
  const out = {} as Values;
  for (const { key, phone } of FIELDS) {
    const value = profile[key];
    out[key] = phone ? toInput(value) : (value ?? "");
  }
  return out;
}

// The team's save is refused without the restaurant's recorded request (D-144).
const REFUSED: Partial<Record<string, MessageKey>> = {
  change_request_required: "change_request.locked",
  change_request_invalid: "change_request.invalid",
  onboarding_approval_open: "change_request.waiting",
};

// A restaurant's contact details (D-44 basic fields). `canEdit` shows the form; without
// it the details are read-only. `saveWith` is the client that saves, where the save names
// something (the team's change request); `locked` holds Save until it can. The server
// checks the capability whatever the screen shows.
export function ContactsForm({
  rid,
  api,
  canEdit,
  saveWith,
  locked = false,
}: {
  rid: string;
  api: MemberApi;
  canEdit: boolean;
  saveWith?: ApiClient;
  locked?: boolean;
}) {
  const t = useT();
  const { client } = useAuth();
  const [load, setLoad] = useState<Load>({ status: "loading" });
  const [tick, setTick] = useState(0);
  const [values, setValues] = useState<Values | null>(null);
  const [errors, setErrors] = useState<Partial<Record<Key, MessageKey>>>({});
  const [problem, setProblem] = useState<MessageKey | null>(null);
  const [done, setDone] = useState(false);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    let current = true;
    getContacts(client, api, rid).then(
      (result) => {
        if (!current) return;
        if (result.ok && result.data) {
          setLoad({ status: "ready", profile: result.data });
          setValues(valuesOf(result.data));
        } else {
          setLoad({ status: "error" });
        }
      },
      () => {
        if (current) setLoad({ status: "error" });
      },
    );
    return () => {
      current = false;
    };
  }, [client, api, rid, tick]);

  async function submit(event: FormEvent) {
    event.preventDefault();
    if (load.status !== "ready" || values === null) return;
    setBusy(true);
    setErrors({});
    setProblem(null);
    setDone(false);
    try {
      const body = { version: load.profile.version } as Record<string, string | number>;
      for (const { key, phone } of FIELDS) {
        body[key] = phone ? toApi(values[key]) : values[key].trim();
      }
      const send = saveWith ?? client;
      const result = await putContacts(send, api, rid, body as { version: number });
      if (result.ok) {
        setDone(true);
        setTick((n) => n + 1);
      } else if (result.status === 422 && result.errors) {
        const found: Partial<Record<Key, MessageKey>> = {};
        for (const field of Object.keys(result.errors) as Key[]) {
          if (field in FIELD_ERROR) found[field] = FIELD_ERROR[field];
        }
        setErrors(found);
        if (Object.keys(found).length === 0) setProblem("auth.error.generic");
      } else if (result.code !== undefined && REFUSED[result.code]) {
        setProblem(REFUSED[result.code] ?? "auth.error.generic");
      } else if (result.status === 409) {
        setProblem("contacts.error.version_conflict");
        setTick((n) => n + 1);
      } else {
        setProblem(result.status === 403 ? "contacts.error.forbidden" : "auth.error.generic");
      }
    } catch {
      setProblem("auth.error.generic");
    } finally {
      setBusy(false);
    }
  }

  if (load.status === "loading") return <p role="status">{t("common.loading")}</p>;
  if (load.status === "error") {
    return (
      <>
        <p role="alert" className="auth-error">
          {t("contacts.load_failed")}
        </p>
        <button
          type="button"
          className="auth-link-button"
          onClick={() => {
            setLoad({ status: "loading" });
            setTick((n) => n + 1);
          }}
        >
          {t("common.retry")}
        </button>
      </>
    );
  }

  if (!canEdit || values === null) {
    const profile = load.profile;
    return (
      <>
        <dl className="shell-details">
          {FIELDS.map(({ key, label, phone }) => {
            const value = profile[key];
            return (
              <div key={key} className="shell-detail">
                <dt>{t(label)}</dt>
                <dd>
                  {value === null || value === ""
                    ? t("contacts.not_set")
                    : phone
                      ? formatPhone(value)
                      : value}
                </dd>
              </div>
            );
          })}
        </dl>
        <p>{t("contacts.read_only")}</p>
      </>
    );
  }

  return (
    <form className="shell-panel" onSubmit={(event) => void submit(event)} noValidate>
      <FormError error={problem} />
      {done ? (
        <p role="status" className="shell-ok">
          {t("contacts.saved")}
        </p>
      ) : null}
      {FIELDS.map(({ key, label, phone }) => {
        const error = errors[key];
        return (
          <Field
            key={key}
            label={t(label)}
            value={values[key]}
            onChange={(value) => setValues({ ...values, [key]: value })}
            autoComplete="off"
            inputMode={phone ? "numeric" : "text"}
            {...(phone ? { hint: t("contacts.phone_hint") } : {})}
            error={error ? t(error) : null}
          />
        );
      })}
      <button type="submit" className="auth-primary" disabled={busy || locked}>
        {t("contacts.save")}
      </button>
    </form>
  );
}
