import type { components } from "@/lib/api/schema";

type Schemas = components["schemas"];

/** The notification types (D34); each can be switched per channel in settings. */
export const NOTIFICATION_TYPES = ["recommendation", "lesson_completed", "milestone", "reminder", "assessment_result"] as const;
export type NotificationType = (typeof NOTIFICATION_TYPES)[number];

/**
 * A notification as stored: a type, its parameters and a path in the app. The words are built
 * here, in the current language (see `useNotificationText`).
 */
export type AppNotification = Omit<Schemas["Notification"], "params" | "url"> & { params: Record<string, string | number | null>; url: string | null };

export type NotificationPage = { data: AppNotification[]; meta: Schemas["PageMeta"] };

export type NotificationPreference = Schemas["Preference"];
