"use client";

import { useQueryClient } from "@tanstack/react-query";
import { BookOpen, Download, PackageOpen, Upload } from "lucide-react";
import { useTranslations } from "next-intl";
import { useState } from "react";
import { Alert } from "@/components/ui/alert";
import { Button, buttonVariants } from "@/components/ui/button";
import { Dialog } from "@/components/ui/dialog";
import { labGuideUrl, labOverviewUrl, labPackageUrl } from "@/features/content-packages/api";
import { ImportDialog } from "@/features/content-packages/components/import-dialog";
import { labAdminKeys } from "../hooks";

/** The AI lab guide: its own download, apart from the lesson and post guide (D81). */
export function LabGuideLink() {
  const t = useTranslations("labAdmin.package");
  return (
    <a href={labGuideUrl()} className={buttonVariants({ variant: "secondary" })}>
      <BookOpen aria-hidden />
      {t("downloadGuide")}
    </a>
  );
}

/** The labs overview a chatbot reads before it writes a lab: what exists, with no answers (D81). */
export function LabOverviewLinks() {
  const t = useTranslations("labAdmin.package");
  return (
    <>
      <a href={labOverviewUrl("md")} className={buttonVariants({ variant: "secondary" })}>
        <BookOpen aria-hidden />
        {t("overviewMd")}
      </a>
      <a href={labOverviewUrl("json")} className={buttonVariants({ variant: "secondary" })}>
        <BookOpen aria-hidden />
        {t("overviewJson")}
      </a>
    </>
  );
}

/** Imports a lab package into drafts, with the preview and the replay result of the F6 pipeline (D81). */
export function LabImport({ afterApply }: { afterApply?: () => void }) {
  const t = useTranslations("labAdmin.package");
  const queryClient = useQueryClient();
  const [open, setOpen] = useState(false);
  return (
    <>
      <Button variant="secondary" onClick={() => setOpen(true)}>
        <Upload aria-hidden />
        {t("import")}
      </Button>
      <ImportDialog
        open={open}
        onClose={() => setOpen(false)}
        onApplied={() => {
          void queryClient.invalidateQueries({ queryKey: labAdminKeys.list });
          afterApply?.();
        }}
      />
    </>
  );
}

/**
 * Exports one lab as a package a chatbot can edit. The dialog says what the file holds (answers) and
 * points to the AI lab guide the chatbot must also be given.
 */
export function LabExport({ id, blockedReason }: { id: number; blockedReason?: string | null }) {
  const t = useTranslations("labAdmin.package");
  const [open, setOpen] = useState(false);
  return (
    <>
      <Button variant="ghost" onClick={() => setOpen(true)}>
        <PackageOpen aria-hidden />
        {t("export")}
      </Button>
      <Dialog
        open={open}
        onClose={() => setOpen(false)}
        title={t("exportTitle")}
        description={t("exportIntro")}
        closeLabel={t("close")}
      >
        <div className="flex flex-col gap-4 text-sm">
          {blockedReason ? <Alert tone="info">{blockedReason}</Alert> : null}
          <Alert tone="info">{t("exportAnswers")}</Alert>
          <p>{t("exportGuide")}</p>
          <div className="flex flex-wrap gap-2">
            <a href={labPackageUrl(id)} className={buttonVariants({ size: "sm" })}>
              <Download aria-hidden />
              {t("downloadPackage")}
            </a>
            <a href={labGuideUrl()} className={buttonVariants({ variant: "secondary", size: "sm" })}>
              <BookOpen aria-hidden />
              {t("downloadGuide")}
            </a>
          </div>
        </div>
      </Dialog>
    </>
  );
}
