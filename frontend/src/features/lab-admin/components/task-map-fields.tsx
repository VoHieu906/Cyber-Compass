"use client";

import { Plus, Trash2 } from "lucide-react";
import { useTranslations } from "next-intl";
import { Button } from "@/components/ui/button";
import { controlClasses } from "@/components/ui/input";
import { withField } from "../state";
import type { CheckpointDef, PathMessages, PhaseDef } from "../types";
import { Field } from "./parts";

const TYPES = ["investigate", "fix", "verify", "protect", "decide"] as const;

/** The stages the task map groups the tasks by (D118). */
export function PhasesEditor({
  phases,
  messages,
  onChange,
}: {
  phases: PhaseDef[];
  messages: PathMessages;
  onChange: (phases: PhaseDef[]) => void;
}) {
  const t = useTranslations("labAdmin.checkpoints");
  const update = (index: number, change: Partial<PhaseDef>) =>
    onChange(phases.map((phase, at) => (at === index ? { ...phase, ...change } : phase)));

  return (
    <section aria-labelledby="lab-phases" className="panel flex flex-col gap-3 p-5">
      <h3 id="lab-phases" className="text-[length:var(--text-base)] font-medium">
        {t("phases")}
      </h3>
      <p className="max-w-[44rem] text-sm">{t("phasesIntro")}</p>
      {phases.map((phase, index) => (
        <div key={index} className="grid items-end gap-3 sm:grid-cols-[minmax(0,1fr)_minmax(0,2fr)_auto]">
          {(["id", "title"] as const).map((key) => (
            <Field
              key={key}
              label={t(key === "id" ? "phaseId" : "phaseTitle", { number: index + 1 })}
              messages={messages[`scenario.phases.${index}.${key}`]}
            >
              {({ id, invalid, describedBy }) => (
                <input
                  id={id}
                  value={phase[key]}
                  maxLength={key === "id" ? 60 : 80}
                  onChange={(event) => update(index, { [key]: event.target.value })}
                  aria-invalid={invalid || undefined}
                  aria-describedby={describedBy}
                  className={controlClasses(invalid)}
                />
              )}
            </Field>
          ))}
          <Button
            variant="ghost"
            size="icon"
            aria-label={t("removePhase", { number: index + 1 })}
            onClick={() => onChange(phases.filter((_, at) => at !== index))}
          >
            <Trash2 aria-hidden />
          </Button>
        </div>
      ))}
      <Button
        variant="secondary"
        size="sm"
        className="self-start"
        disabled={phases.length >= 8}
        onClick={() => {
          let number = phases.length + 1;
          while (phases.some((phase) => phase.id === `phase-${number}`)) number++;
          onChange([...phases, { id: `phase-${number}`, title: "" }]);
        }}
      >
        <Plus aria-hidden />
        {t("addPhase")}
      </Button>
    </section>
  );
}

/** Where a task stands on the map, and what its review says. None of it changes how the task is checked. */
export function MapFields({
  checkpoint,
  number,
  phases,
  others,
  messages,
  path,
  onChange,
}: {
  checkpoint: CheckpointDef;
  number: number;
  phases: PhaseDef[];
  others: CheckpointDef[];
  messages: PathMessages;
  path: string;
  onChange: (checkpoint: CheckpointDef) => void;
}) {
  const t = useTranslations("labAdmin.checkpoints");
  const set = (key: string, value: unknown) => onChange(withField(checkpoint, key, value));
  const after = checkpoint.after ?? [];
  // Ids of tasks that were removed or renamed: listed so that they can be unticked.
  const missing = after.filter((id) => !others.some((other) => other.id === id));
  const used = Boolean(checkpoint.phase || checkpoint.type || checkpoint.optional || after.length || checkpoint.why);

  return (
    <details open={used || phases.length > 0} className="rounded-control border border-rule p-3">
      <summary className="w-fit text-sm font-medium text-ink">
        {t("map")} <span className="sr-only">({number})</span>
      </summary>
      <div className="mt-3 flex flex-col gap-4">
        <div className="grid gap-4 sm:grid-cols-2">
          <Field label={t("phase")} messages={messages[`${path}.phase`]}>
            {({ id, invalid }) => (
              <select
                id={id}
                value={checkpoint.phase ?? ""}
                onChange={(event) => set("phase", event.target.value)}
                className={controlClasses(invalid)}
              >
                <option value="">{t("noPhase")}</option>
                {phases.map((phase) => (
                  <option key={phase.id} value={phase.id}>
                    {phase.title || phase.id}
                  </option>
                ))}
                {checkpoint.phase && !phases.some((phase) => phase.id === checkpoint.phase) ? (
                  <option value={checkpoint.phase}>{t("missing", { id: checkpoint.phase })}</option>
                ) : null}
              </select>
            )}
          </Field>
          <Field label={t("type")} messages={messages[`${path}.type`]}>
            {({ id, invalid }) => (
              <select
                id={id}
                value={checkpoint.type ?? ""}
                onChange={(event) => set("type", event.target.value)}
                className={controlClasses(invalid)}
              >
                <option value="">{t("noType")}</option>
                {TYPES.map((type) => (
                  <option key={type} value={type}>
                    {t(`types.${type}`)}
                  </option>
                ))}
              </select>
            )}
          </Field>
        </div>
        <label className="flex items-center gap-2 text-sm text-ink">
          <input
            type="checkbox"
            checked={checkpoint.optional === true}
            onChange={(event) => set("optional", event.target.checked)}
          />
          {t("optional")}
        </label>
        {others.length || missing.length ? (
          <fieldset className="flex flex-col gap-1">
            <legend className="text-sm font-medium text-ink">{t("after")}</legend>
            <p className="text-sm">{t("afterHint")}</p>
            <div className="mt-1 flex max-h-40 flex-col gap-1 overflow-y-auto">
              {[...others, ...missing.map((id) => ({ id, title: t("missing", { id }) }))].map((other) => (
                <label key={other.id} className="flex items-start gap-2 text-sm text-ink">
                  <input
                    type="checkbox"
                    checked={after.includes(other.id)}
                    onChange={(event) =>
                      set("after", event.target.checked ? [...after, other.id] : after.filter((id) => id !== other.id))
                    }
                    className="mt-1"
                  />
                  <span>{other.title || other.id}</span>
                </label>
              ))}
            </div>
            {messages[`${path}.after`]?.map((message) => (
              <p key={message} className="text-sm text-bad">
                {message}
              </p>
            ))}
          </fieldset>
        ) : null}
        <Field label={t("why")} hint={t("whyHint")} messages={messages[`${path}.why`]}>
          {({ id, invalid, describedBy }) => (
            <textarea
              id={id}
              value={checkpoint.why ?? ""}
              rows={2}
              maxLength={600}
              onChange={(event) => set("why", event.target.value)}
              aria-invalid={invalid || undefined}
              aria-describedby={describedBy}
              className={controlClasses(invalid, "h-auto py-2")}
            />
          )}
        </Field>
      </div>
    </details>
  );
}
