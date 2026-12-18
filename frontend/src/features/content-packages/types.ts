/** Content packages (F6, D67, D70): API shapes from backend TransferResource and PackagePlan. */

export type TransferStatus = "uploading" | "validating" | "ready" | "applying" | "applied" | "exporting" | "failed";

export type SectionChange = {
  change: "added" | "replaced" | "removed" | "kept";
  key: string;
  uuid: string;
  type: string | null;
  heading: string | null;
};

export type ReportDocument = {
  type: "lesson" | "post" | "lab";
  slug: string;
  title: string;
  id: number | null;
  is_new: boolean;
  chapter: { id: number; title: string } | null;
  lock_version: number;
  fingerprint: string | null;
  changes: SectionChange[];
  /** A lab (D81) lists the fields it sets or changes, by name (values hold answers), and whether publishing it would restart attempts. */
  fields?: { field: string; change: "added" | "changed" }[];
  breaking?: boolean;
};

/** One thing wrong in a package: its place, a stable code and a sentence that already says what was expected and found (and an example). */
export type PackageIssue = {
  path: string;
  code: string;
  message: string;
  params?: { expected?: string; found?: string; example?: string };
};

/** The preview of an import: issues by place in the package, warnings, and what changes per document. */
export type PackageReport = {
  kind: string | null;
  generator: string | null;
  valid: boolean;
  /** At most 100 issues; the rest are only counted. */
  issues: PackageIssue[];
  more_issues?: number;
  warnings: { path: string; code?: string; message: string }[];
  documents: ReportDocument[];
  /** What a course package does to the course itself; null for other kinds. */
  course?: CourseReport | null;
  /** Blocks that fail validation and are imported as broken into the draft (D105); they do not make the package invalid. */
  broken_blocks?: BrokenBlockReport[];
};

/** A block imported as broken: where it is in the package and in its document, and why (paths are package paths). */
export type BrokenBlockReport = {
  document: string;
  index: number;
  key: string;
  path: string;
  type: string;
  issues: PackageIssue[];
};

export type CourseReport = {
  slug: string;
  action: "create" | "update" | "unchanged" | "skipped" | "none";
  fields: string[];
  chapters: { title: string; action: "create" | "exists" }[];
  map: { action: "none" | "create" | "replace" | "unchanged" | "skip" };
};

/** What a zip export holds. */
export type ExportSummary = { kind: string; documents: number; images: number };

export type UploadPlan = {
  mode: "s3" | "chunked";
  part_bytes: number;
  parts: { number: number; url: string | null }[];
};

export type Transfer = {
  id: number;
  direction: "import" | "export";
  status: TransferStatus;
  file_name: string;
  size_bytes: number | null;
  report: PackageReport | ExportSummary | null;
  error: string | null;
  expires_at: string;
  created_at: string | null;
  upload?: UploadPlan;
};

export type ExportSubject = { type: "lesson" | "post" | "course"; id: number; sections?: string[] };
