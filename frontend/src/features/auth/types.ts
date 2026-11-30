import type { components } from "@/lib/api/schema";
import type { Overrides } from "@/lib/shortcuts/registry";

export type ThemePreference = "light" | "dark" | "system";
export type EducationLevel = "high_school" | "undergraduate" | "graduate" | "other";

type Schemas = components["schemas"];

/** The signed-in user, as returned by GET /api/v1/me (backend/api/common.yaml `User`). */
export type User = Omit<Schemas["User"], "profile"> & {
  profile: Omit<Schemas["UserProfile"], "shortcuts"> & {
    /** Keyboard shortcut overrides by action id; null disables one (D52, D53). */
    shortcuts: Overrides;
  };
};

export type SelfLevel = NonNullable<Schemas["LearningGoal"]["self_level"]>;

/** The learner's goal (PUT /api/v1/me/learning-goal). Careers and domains are named by slug. */
export type LearningGoal = Schemas["LearningGoal"];

export type LoginInput = { email: string; password: string; remember: boolean };
export type RegisterInput = { name: string; email: string; password: string; password_confirmation: string };
export type ResetPasswordInput = { token: string; email: string; password: string; password_confirmation: string };
