import { useId, useState } from "react";
import { isUILocale, OWN_NAMES, UI_LOCALES, useLocale, useT } from "@menuly/i18n";
import type { UILocale } from "@menuly/i18n";

// The language of an invitation email: the inviter's own until they pick another.
export function useInviteLanguage(): [UILocale, (language: UILocale) => void] {
  const { locale } = useLocale();
  const [picked, setPicked] = useState<UILocale | null>(null);
  return [picked ?? locale, setPicked];
}

export function InviteLanguage({
  value,
  onChange,
}: {
  value: UILocale;
  onChange: (language: UILocale) => void;
}) {
  const t = useT();
  const id = useId();
  return (
    <div className="auth-field">
      <label htmlFor={id}>{t("members.invite.language")}</label>
      <select
        id={id}
        className="shell-select"
        value={value}
        onChange={(event) => {
          if (isUILocale(event.target.value)) onChange(event.target.value);
        }}
      >
        {UI_LOCALES.map((l) => (
          <option key={l} value={l} lang={l}>
            {OWN_NAMES[l]}
          </option>
        ))}
      </select>
    </div>
  );
}
