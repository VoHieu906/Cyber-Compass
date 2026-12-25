"use client";

import { useTranslations } from "next-intl";
import { useState } from "react";
import { LocaleSwitcher } from "@/components/shared/locale-switcher";
import { ThemeSwitcher } from "@/components/shared/theme-switcher";
import { Alert } from "@/components/ui/alert";
import { TimezoneField } from "@/features/progress/components/timezone";
import { useNavPrefs } from "@/features/shortcuts/prefs";
import { SettingsSection } from "./settings-section";

export function PreferencesPanel() {
  const t = useTranslations("settings.preferences");
  const { compassEnabled, syncOutlineFolding } = useNavPrefs();
  const [saved, setSaved] = useState<boolean | null>(null);

  return (
    <div className="flex flex-col gap-8">
      <SettingsSection title={t("appearance")} description={t("appearanceHint")}>
        <div>
          <ThemeSwitcher iconOnly={false} onSaved={setSaved} />
        </div>
      </SettingsSection>
      <SettingsSection title={t("language")} description={t("languageHint")}>
        <div>
          <LocaleSwitcher long onSaved={setSaved} />
        </div>
      </SettingsSection>
      <SettingsSection title={t("time")} description={t("timeHint")}>
        <div>
          <TimezoneField onSaved={setSaved} />
        </div>
      </SettingsSection>
      <SettingsSection title={t("compass")} description={t("compassHint")}>
        <PreferenceSwitch field="compass_enabled" checked={compassEnabled} label={t("compassToggle")} onSaved={setSaved} />
      </SettingsSection>
      <SettingsSection title={t("outline")} description={t("outlineHint")}>
        <PreferenceSwitch
          field="sync_outline_folding"
          checked={syncOutlineFolding}
          label={t("outlineToggle")}
          onSaved={setSaved}
        />
      </SettingsSection>
      {saved === true ? <Alert tone="success">{t("saved")}</Alert> : null}
      {saved === false ? <Alert tone="error">{t("saveFailed")}</Alert> : null}
    </div>
  );
}

/** A preference that is on or off: the compass menu (D51, D53), folding the list with the text (D113). */
function PreferenceSwitch({
  field,
  checked,
  label,
  onSaved,
}: {
  field: "compass_enabled" | "sync_outline_folding";
  checked: boolean;
  label: string;
  onSaved: (ok: boolean) => void;
}) {
  const { save, saving } = useNavPrefs();
  // Shows the new position at once; falls back to the saved value if the save fails.
  const [pending, setPending] = useState<boolean | null>(null);
  return (
    <label className="flex items-center gap-3 text-sm text-ink">
      <input
        type="checkbox"
        role="switch"
        checked={pending ?? checked}
        disabled={saving}
        onChange={(e) => {
          setPending(e.target.checked);
          void save({ [field]: e.target.checked }).then((ok) => {
            setPending(null);
            onSaved(ok);
          });
        }}
        className="size-4 rounded-chip border-field-edge accent-[var(--color-accent)]"
      />
      {label}
    </label>
  );
}
