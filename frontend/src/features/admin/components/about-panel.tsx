"use client";

import { useTranslations } from "next-intl";
import { Alert } from "@/components/ui/alert";
import { APP_BUILD, buildsDiffer, type Build } from "@/lib/app-version";
import { useHealth } from "@/features/system/use-health";

/** Which builds run: this frontend's stamp and the API's (/api/v1/health), with a warning when they differ. */
export function AboutPanel() {
  const t = useTranslations("admin.about");
  const health = useHealth();
  const api: Build | null = health.data
    ? { version: health.data.version, sha: health.data.sha, builtAt: health.data.built_at }
    : null;
  const rows: [string, Build | null][] = [
    [t("frontend"), APP_BUILD],
    [t("api"), api],
  ];

  return (
    <section aria-labelledby="admin-about" className="flex flex-col gap-4">
      <h2 id="admin-about" className="text-[length:var(--text-lg)]">
        {t("title")}
      </h2>
      {api && buildsDiffer(APP_BUILD, api) && <Alert tone="warning">{t("mismatch")}</Alert>}
      {health.isError && <Alert tone="error">{t("apiUnavailable")}</Alert>}
      <div className="panel overflow-hidden">
        <table className="w-full border-collapse text-left text-sm">
          <thead>
            <tr className="border-b border-rule text-xs text-muted">
              <th scope="col" className="px-5 py-3 font-medium">
                {t("part")}
              </th>
              <th scope="col" className="px-3 py-3 font-medium">
                {t("version")}
              </th>
              <th scope="col" className="px-3 py-3 font-medium">
                {t("sha")}
              </th>
              <th scope="col" className="px-5 py-3 font-medium">
                {t("builtAt")}
              </th>
            </tr>
          </thead>
          <tbody>
            {rows.map(([part, build]) => (
              <tr key={part} className="border-b border-rule last:border-b-0">
                <th scope="row" className="px-5 py-3 font-medium text-ink">
                  {part}
                </th>
                <td className="measured px-3 py-3 break-all">{build?.version ?? "…"}</td>
                <td className="measured px-3 py-3 break-all">{build?.sha ?? "…"}</td>
                <td className="measured px-5 py-3 break-all">{build?.builtAt ?? "…"}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </section>
  );
}
