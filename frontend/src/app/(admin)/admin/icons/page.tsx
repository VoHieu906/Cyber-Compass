import type { Metadata } from "next";
import { getTranslations } from "next-intl/server";
import { IconGallery } from "@/features/content-editor/components/icon-gallery";

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations("admin.icons");
  return { title: t("title") };
}

/** The whole icon registry (D96), for authors and for reviewing the shapes after a registry change. */
export default async function AdminIconsPage() {
  const t = await getTranslations("admin.icons");
  const icons = await getTranslations("content.icons");
  return (
    <div className="flex flex-col gap-6">
      <h1 className="text-[length:var(--text-2xl)]">{t("title")}</h1>
      <p className="max-w-[44rem]">
        {icons("galleryIntro")} {icons("gallerySource")}
      </p>
      <IconGallery showSource />
    </div>
  );
}
