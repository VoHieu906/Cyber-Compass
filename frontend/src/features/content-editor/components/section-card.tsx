"use client";

import { AlertTriangle, Link2 } from "lucide-react";
import { useTranslations } from "next-intl";
import { useId, useState } from "react";
import { useIssueText } from "@/lib/api/use-issue-text";
import type { Issue } from "@/lib/api/client";
import { controlClasses } from "@/components/ui/input";
import { SegmentedControl } from "@/components/ui/segmented-control";
import { trimContent, type LevelIssue } from "@/features/learning/outline";
import { cn } from "@/lib/utils";
import { errorAt, errorsUnder, type FieldErrors } from "../editor-state";
import type { BlockTypeInfo, EditorSection } from "../types";
import { IconField } from "./icon-picker";
import { RowControls, SourceListEditor } from "./list-editors";
import { StepsEditor } from "./steps-editor";
import { InputRow, JsonField, SelectRow, TextArea } from "./fields";
import { MediaPicker } from "./media-picker";
import { calloutTones } from "@/features/learning/blocks/schemas";
import { isVisualBlock } from "@/features/learning/blocks/visual-block";
import { SceneEditor, ScriptEditor } from "./scene-editors";
import { LayerStackEditor } from "./layer-stack-editor";
import { FORM_VISUAL_EDITORS, JsonVisualEditor } from "./visual-editors";

type Props = {
  section: EditorSection;
  index: number;
  count: number;
  blockType: BlockTypeInfo | undefined;
  errors: FieldErrors;
  onChange: (section: EditorSection) => void;
  onMove: (to: number) => void;
  onRemove: () => void;
  /** Exercise questions that point at this block for their theory (D30). */
  usedBy?: string[];
  /** Reports whether this block's JSON text currently fails to parse (saving is blocked meanwhile). */
  onJsonValidity: (invalid: boolean) => void;
  /** This block's heading level breaks the outline rule (D113), checked over the whole document as you type. */
  levelIssue?: LevelIssue;
};

/**
 * One lesson block in the editor. Flat block types get a form; graph-shaped ones (bespoke
 * diagrams, layer stacks, sequences, flows, trees, topologies, bit fields, step-throughs) get a
 * JSON editor checked against the shared contract as you type. Visual blocks show the learner
 * renderer as a live preview. Server messages appear next to the field they name.
 */
export function SectionCard({
  section,
  index,
  count,
  blockType,
  errors,
  onChange,
  onMove,
  onRemove,
  usedBy = [],
  onJsonValidity,
  levelIssue,
}: Props) {
  const t = useTranslations("content.editor");
  const { text: issueText } = useIssueText();
  const headingId = useId();
  const at = `sections.${index}`;
  const payload = section.payload;
  const setPayload = (patch: Record<string, unknown>) => onChange({ ...section, payload: { ...payload, ...patch } });
  const label = blockType?.label ?? section.type;
  const headingError = errorAt(errors, `${at}.heading`);
  const levelError = levelIssue
    ? issueText({ ...levelIssue, path: `${at}.heading_level`, message: "" })
    : errorAt(errors, `${at}.heading_level`);
  const blockErrors = errorsUnder(errors, at);
  const hasErrors = Object.keys(blockErrors).length > 0;
  // The stored issues describe the payload as loaded or last saved: once the block is edited they are history.
  const [stored, setStored] = useState({ issues: section.issues, json: JSON.stringify(payload) });
  if (stored.issues !== section.issues) setStored({ issues: section.issues, json: JSON.stringify(payload) });
  const edited = !!section.issues?.length && JSON.stringify(payload) !== stored.json;

  return (
    <li
      id={`block-${index}`}
      className={cn(
        "panel flex scroll-mt-[calc(var(--header-height)+5rem)] flex-col gap-4 p-4 sm:p-5",
        hasErrors && "border-bad",
        !hasErrors && section.issues?.length && "border-attn",
      )}
      data-broken={section.issues?.length ? "true" : undefined}
      aria-label={t("blockLabel", { index: index + 1, type: label })}
    >
      <div className="flex items-center justify-between gap-3">
        <p className="flex min-w-0 items-baseline gap-2.5">
          <span className="measured text-xs text-muted">{String(index + 1).padStart(2, "0")}</span>
          <span className="truncate text-sm font-medium text-ink">{label}</span>
        </p>
        <RowControls
          index={index}
          count={count}
          label={t("blockLabel", { index: index + 1, type: label })}
          onMove={onMove}
          onRemove={onRemove}
        />
      </div>

      {usedBy.length ? (
        <p className="flex items-start gap-2 text-sm text-ink">
          <Link2 aria-hidden className="mt-0.5 size-4 shrink-0 text-muted" />
          <span>{t("usedByExercise", { count: usedBy.length, questions: usedBy.join(", ") })}</span>
        </p>
      ) : null}

      {section.issues?.length ? <BrokenNote issues={section.issues} edited={edited} /> : null}

      {errorAt(errors, `${at}.type`) ? <p className="text-sm text-bad">{errorAt(errors, `${at}.type`)}</p> : null}

      <div className="flex flex-col gap-1.5">
        <label htmlFor={headingId} className="text-sm font-medium text-ink">
          {section.type === "callout" ? t("calloutTitle") : t("heading")}
          <span className="font-normal text-muted"> ({t("optional")})</span>
        </label>
        <input
          id={headingId}
          value={section.heading ?? ""}
          maxLength={160}
          onChange={(e) => {
            const heading = e.target.value === "" ? null : e.target.value;
            // Without a heading the level picker is disabled: drop the level so a deeper one cannot get stuck.
            const titled = heading !== null && trimContent(heading) !== "";
            onChange({ ...section, heading, ...(titled ? {} : { heading_level: undefined }) });
          }}
          aria-invalid={Boolean(headingError)}
          className={controlClasses(Boolean(headingError))}
        />
        {headingError ? <p className="text-sm text-bad">{headingError}</p> : null}
      </div>

      {section.type !== "callout" ? (
        <div className="flex flex-col gap-1.5">
          <SegmentedControl
            label={t("headingLevel")}
            options={(["1", "2", "3"] as const).map((v) => ({ value: v, label: t("headingLevelN", { level: v }) }))}
            value={String(section.heading_level ?? 1) as "1" | "2" | "3"}
            onChange={(v) => onChange({ ...section, heading_level: Number(v) })}
            disabled={!section.heading || trimContent(section.heading) === ""}
            className="self-start"
          />
          <p className="text-xs text-muted">{t("headingLevelHint")}</p>
          {levelError ? (
            <p role="alert" className="flex items-start gap-1.5 text-sm text-bad">
              <AlertTriangle aria-hidden className="mt-0.5 size-4 shrink-0" />
              {levelError}
            </p>
          ) : null}
        </div>
      ) : null}

      <Body
        section={section}
        at={at}
        blockType={blockType}
        errors={errors}
        setPayload={setPayload}
        replacePayload={(p) => onChange({ ...section, payload: p })}
        onJsonValidity={onJsonValidity}
      />

      <SourceListEditor
        items={section.sources ?? []}
        onChange={(sources) => onChange({ ...section, sources: sources.length ? sources : null })}
        errors={errors}
        errorPrefix={`${at}.sources`}
      />
    </li>
  );
}

function Body({
  section,
  at,
  blockType,
  errors,
  setPayload,
  replacePayload,
  onJsonValidity,
}: {
  section: EditorSection;
  at: string;
  blockType: BlockTypeInfo | undefined;
  errors: FieldErrors;
  setPayload: (patch: Record<string, unknown>) => void;
  replacePayload: (payload: Record<string, unknown>) => void;
  onJsonValidity: (invalid: boolean) => void;
}) {
  const t = useTranslations("content.editor");
  const p = section.payload;
  const err = (field: string) => errorAt(errors, `${at}.payload.${field}`);
  const payloadError = errorAt(errors, `${at}.payload`);

  // A broken block's payload may have any shape (D105): the form editors trust theirs, so it opens as JSON.
  if (section.issues?.length && (section.type === "layer-stack" || section.type in FORM_VISUAL_EDITORS)) {
    return (
      <JsonVisualEditor
        type={section.type}
        at={at}
        payload={p}
        errors={errors}
        replacePayload={replacePayload}
        blockType={blockType}
        onJsonValidity={onJsonValidity}
      />
    );
  }

  switch (section.type) {
    case "prose":
      return (
        <TextArea
          label={t("text")}
          value={String(p.text ?? "")}
          rows={8}
          error={err("text")}
          hint={t("proseHint")}
          markup
          onChange={(v) => setPayload({ text: v })}
        />
      );
    case "callout":
      return (
        <>
          <SelectRow
            label={t("tone")}
            value={String(p.tone ?? "info")}
            options={calloutTones.map((v) => ({ value: v, label: t(`tones.${v}`) }))}
            error={err("tone")}
            onChange={(v) => setPayload({ tone: v })}
          />
          <TextArea
            label={t("text")}
            value={String(p.text ?? "")}
            rows={3}
            error={err("text")}
            hint={t("inlineHint")}
            onChange={(v) => setPayload({ text: v })}
          />
          <IconField
            what={blockType?.label ?? section.type}
            value={typeof p.icon === "string" ? p.icon : undefined}
            error={err("icon")}
            onChange={(icon) => setPayload({ icon })}
          />
        </>
      );
    case "steps":
      return (
        <StepsEditor
          items={Array.isArray(p.items) ? (p.items as (string | { text: string; icon?: string })[]) : []}
          onChange={(items) => setPayload({ items })}
          errors={errors}
          errorPrefix={`${at}.payload.items`}
          maxItems={20}
        />
      );
    case "code":
      return (
        <>
          <InputRow
            label={t("language")}
            value={String(p.language ?? "")}
            error={err("language")}
            hint={t("languageHint")}
            measured
            onChange={(v) => setPayload({ language: v })}
          />
          <TextArea
            label={t("code")}
            value={String(p.code ?? "")}
            rows={8}
            error={err("code")}
            measured
            onChange={(v) => setPayload({ code: v })}
          />
        </>
      );
    case "media":
      return (
        <>
          <MediaPicker value={String(p.media ?? "")} error={err("media")} onChange={(media) => setPayload({ media })} />
          <InputRow
            label={t("caption")}
            optional
            value={String(p.caption ?? "")}
            error={err("caption")}
            onChange={(v) => setPayload({ caption: v === "" ? null : v })}
          />
        </>
      );
    case "scene-3d":
      return (
        <SceneEditor
          at={at}
          payload={p}
          errors={errors}
          replacePayload={replacePayload}
          onJsonValidity={onJsonValidity}
        />
      );
    case "script-3d":
      return <ScriptEditor at={at} payload={p} errors={errors} replacePayload={replacePayload} />;
    case "diagram":
      return (
        <>
          <SelectRow
            label={t("diagramKey")}
            value={String(p.key ?? "")}
            options={(blockType?.diagram_keys ?? []).map((k) => ({ value: k, label: k }))}
            error={err("key")}
            onChange={(v) => setPayload({ key: v })}
          />
          <InputRow
            label={t("caption")}
            optional
            value={String(p.caption ?? "")}
            error={err("caption")}
            onChange={(v) => setPayload({ caption: v === "" ? null : v })}
          />
          <JsonField
            label={t("diagramData")}
            value={p.data ?? {}}
            errors={errorsUnder(errors, `${at}.payload.data`)}
            onChange={(data) => setPayload({ data })}
            onValidity={onJsonValidity}
          />
        </>
      );
    case "layer-stack":
      return (
        <LayerStackEditor
          type={section.type}
          at={at}
          payload={p}
          errors={errors}
          replacePayload={replacePayload}
          blockType={blockType}
          onJsonValidity={onJsonValidity}
        />
      );
    case "comparison":
    case "timeline":
    case "spectrum":
    case "tension":
    case "cluster":
    case "calculator":
    case "knowledge-check": {
      const Editor = FORM_VISUAL_EDITORS[section.type];
      return <Editor type={section.type} at={at} payload={p} errors={errors} replacePayload={replacePayload} />;
    }
    default:
      if (isVisualBlock(section.type)) {
        return (
          <JsonVisualEditor
            type={section.type}
            at={at}
            payload={p}
            errors={errors}
            replacePayload={replacePayload}
            blockType={blockType}
            onJsonValidity={onJsonValidity}
          />
        );
      }
      // Future types: the whole payload as JSON, validated by the server's schema.
      return (
        <>
          <JsonField
            label={t("payload")}
            value={p}
            errors={errorsUnder(errors, `${at}.payload`)}
            onChange={replacePayload}
            onValidity={onJsonValidity}
          />
          {payloadError ? <p className="text-sm text-bad">{payloadError}</p> : null}
        </>
      );
  }
}

/** A block the server keeps although it no longer validates (D105): what learners see, and why. */
function BrokenNote({ issues, edited }: { issues: Issue[]; edited: boolean }) {
  const t = useTranslations("content.editor");
  const { text } = useIssueText();
  return (
    <div role="note" className="flex gap-2.5 rounded-control border border-attn bg-attn-soft p-3 text-sm text-ink">
      <AlertTriangle aria-hidden className="mt-0.5 size-4 shrink-0 text-attn" />
      <div className="flex min-w-0 flex-col gap-1.5">
        <p className="font-medium">{t("brokenTitle")}</p>
        <p>{edited ? t("brokenEdited") : t("brokenHint")}</p>
        <ul className="flex flex-col gap-1">
          {issues.map((issue, i) => (
            <li key={i} className="flex flex-wrap gap-x-2">
              {issue.path ? <span className="measured text-xs text-muted">{issue.path}</span> : null}
              <span>{text(issue)}</span>
            </li>
          ))}
        </ul>
      </div>
    </div>
  );
}
