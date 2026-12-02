import type { components } from "@/lib/api/schema";

/** The admin console API, from the generated contract (docs/API_SPECIFICATION.md#admin, ARCHITECTURE §6.6). */
type Schemas = components["schemas"];

export type Role = Schemas["AdminUser"]["role"];
export type AccountStatus = Schemas["AdminUser"]["status"];
export type AdminUser = Schemas["AdminUser"];
export type AuditEntry = Schemas["AuditEntry"];
export type AdminUserDetail = Schemas["AdminUserDetail"];
export type AdminOverview = Schemas["AdminOverview"];

export const USER_SORTS = ["-created_at", "created_at", "name", "-name", "-last_login_at", "last_login_at"] as const;
export type UserSort = (typeof USER_SORTS)[number];

export type UserQuery = {
  q: string;
  role: Role | "";
  status: AccountStatus | "";
  sort: UserSort;
  page: number;
};

export const SUBJECT_TYPES = ["user", "lesson", "chapter", "course", "media"] as const;
export type SubjectType = (typeof SUBJECT_TYPES)[number];

export type AuditQuery = {
  actor: number | null;
  subjectType: SubjectType | "";
  subjectId: number | null;
  page: number;
};
