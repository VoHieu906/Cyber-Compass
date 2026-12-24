import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { User } from "@/features/auth/types";
import messages from "@/i18n/messages/en.json";
import { renderWithProviders } from "@/test/render";
import { PreferencesPanel } from "./preferences-panel";

vi.mock("next/navigation", () => ({ useRouter: () => ({ refresh: vi.fn() }) }));
const mocks = vi.hoisted(() => ({ me: vi.fn(), update: vi.fn() }));
vi.mock("@/features/auth/api", () => ({ fetchCurrentUser: () => mocks.me() }));
vi.mock("@/features/profile/api", () => ({ updatePreferences: (input: unknown) => mocks.update(input) }));

const person = (profile: Partial<User["profile"]> = {}): User => ({
  id: 1,
  name: "Lan",
  email: "lan@example.com",
  role: "learner",
  email_verified_at: null,
  created_at: null,
  profile: { avatar_url: null, phone: null, date_of_birth: null, education_level: null, locale: "en", theme: "dark", timezone: null, compass_enabled: true, sync_outline_folding: true, shortcuts: {}, ...profile },
  learning_goal: null,
});

describe("the switches of the preferences tab", () => {
  beforeEach(() => {
    mocks.me.mockReset().mockResolvedValue(person());
    mocks.update.mockReset().mockImplementation(async (input: Partial<User["profile"]>) => person(input));
  });

  it("saves folding the list with the text to the account, on by default (D113)", async () => {
    mocks.me.mockResolvedValue(person({ compass_enabled: false }));
    mocks.update.mockImplementation(async (input) => person({ compass_enabled: false, ...input }));
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<PreferencesPanel />);
    const toggle = await screen.findByRole("switch", { name: "Fold the list and the text together" });
    expect(toggle).toBeChecked();
    await waitFor(() => expect(screen.getByRole("switch", { name: "Show the compass menu" })).not.toBeChecked());
    await user.click(toggle);
    expect(mocks.update).toHaveBeenCalledWith({ sync_outline_folding: false });
    await waitFor(() => expect(toggle).not.toBeChecked());
    expect(screen.getByRole("switch", { name: "Show the compass menu" })).not.toBeChecked();
  });

  it("goes back and says so when the save fails", async () => {
    mocks.me.mockResolvedValue(person({ compass_enabled: false }));
    mocks.update.mockRejectedValue(new Error("offline"));
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<PreferencesPanel />);
    const toggle = await screen.findByRole("switch", { name: "Fold the list and the text together" });
    // The account has answered: before that a change would be a guest's.
    await waitFor(() => expect(screen.getByRole("switch", { name: "Show the compass menu" })).not.toBeChecked());
    await user.click(toggle);
    expect(await screen.findByText(messages.settings.preferences.saveFailed)).toBeInTheDocument();
    expect(toggle).toBeChecked();
  });
});
