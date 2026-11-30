import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { ApiError } from "@/lib/api/client";
import { renderWithProviders } from "@/test/render";
import { PasswordForm } from "./password-form";

const replace = vi.fn();
vi.mock("next/navigation", () => ({
  useRouter: () => ({ replace, refresh: vi.fn(), push: vi.fn() }),
  useSearchParams: () => new URLSearchParams(),
}));

const changeMock = vi.fn();
vi.mock("../api", () => ({ changePassword: (...args: unknown[]) => changeMock(...args) }));

async function submit(current: string, next: string) {
  await userEvent.type(screen.getByLabelText("Current password"), current);
  await userEvent.type(screen.getByLabelText("New password"), next);
  await userEvent.type(screen.getByLabelText("Confirm new password"), next);
  await userEvent.click(screen.getByRole("button", { name: "Update password" }));
}

describe("PasswordForm", () => {
  beforeEach(() => {
    replace.mockReset();
    changeMock.mockReset();
  });

  it("signs the learner out and sends them to log in after the API ended every session (E21)", async () => {
    changeMock.mockResolvedValue(undefined);
    renderWithProviders(<PasswordForm />);

    await submit("old-pass-1", "new-pass-22");

    await waitFor(() => expect(replace).toHaveBeenCalledWith("/login?notice=password-changed"));
  });

  it("words a wrong current password on its field and stays", async () => {
    changeMock.mockRejectedValue(
      new ApiError(422, { code: "validation_failed", issues: [{ path: "current_password", code: "current_password", message: "English." }] }),
    );
    renderWithProviders(<PasswordForm />);

    await submit("wrong-pass-1", "new-pass-22");

    expect(await screen.findByText("The current password is not correct.")).toBeInTheDocument();
    expect(replace).not.toHaveBeenCalled();
  });
});
