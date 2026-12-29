import { useId } from "react";
import { useT } from "@menuly/i18n";
import type { Branding } from "./brandingApi";
import { TEMPLATES, templateOf } from "./previewView";
import type { Template } from "./previewView";

export function DesignPicker({
  templates,
  value,
  error,
  onChange,
}: {
  templates: Branding["templates"];
  value: Template;
  error: string | null;
  onChange: (value: Template) => void;
}) {
  const t = useT();
  const group = useId();
  return (
    <fieldset className="branding-designs">
      <legend>{t("branding.design")}</legend>
      {templates
        .filter((d) => (TEMPLATES as string[]).includes(d.key))
        .map((design) => (
          <label key={design.key} className="branding-choice">
            <input
              type="radio"
              name={group}
              checked={value === design.key}
              onChange={() => onChange(templateOf(design.key))}
            />
            <span>
              <strong>{design.name}</strong>
              <span className="auth-hint">
                {t(`branding.design.${templateOf(design.key)}` as const)}
              </span>
            </span>
          </label>
        ))}
      {error ? <p className="auth-error auth-field-error">{error}</p> : null}
    </fieldset>
  );
}
