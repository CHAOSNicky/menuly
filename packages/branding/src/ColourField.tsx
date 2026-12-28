import { useId } from "react";
import { useT } from "@menuly/i18n";

export const isColour = (value: string) => /^#[0-9a-f]{6}$/i.test(value);

// A colour as #rrggbb, typed or picked; empty stands for the design's own.
export function ColourField({
  label,
  value,
  own,
  error,
  onChange,
}: {
  label: string;
  value: string;
  // The design's own colour.
  own: string;
  error: string | null;
  onChange: (value: string) => void;
}) {
  const t = useT();
  const id = useId();
  return (
    <div className="auth-field">
      <label htmlFor={id}>{label}</label>
      <div className="branding-colour">
        <input
          type="color"
          aria-label={t("branding.colour.pick", { label })}
          value={isColour(value) ? value.toLowerCase() : own}
          onChange={(e) => onChange(e.target.value)}
        />
        <input
          id={id}
          type="text"
          value={value}
          placeholder={own}
          maxLength={7}
          autoComplete="off"
          spellCheck={false}
          aria-invalid={error ? true : undefined}
          aria-describedby={`${id}-hint${error ? ` ${id}-error` : ""}`}
          onChange={(e) => onChange(e.target.value)}
        />
      </div>
      <p id={`${id}-hint`} className="auth-hint">
        {t("branding.colour.hint")}
      </p>
      {error ? (
        <p id={`${id}-error`} className="auth-error auth-field-error">
          {error}
        </p>
      ) : null}
      {value ? (
        <button type="button" className="auth-link-button" onClick={() => onChange("")}>
          {t("branding.colour.reset", { label })}
        </button>
      ) : null}
    </div>
  );
}
