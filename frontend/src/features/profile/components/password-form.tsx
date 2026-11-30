"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import { useTranslations } from "next-intl";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { useForm } from "react-hook-form";
import { useQueryClient } from "@tanstack/react-query";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { PasswordField } from "@/components/ui/input";
import { changePasswordSchema } from "@/features/auth/schemas";
import { currentUserKey } from "@/features/auth/hooks";
import { useErrorMessage } from "@/features/auth/use-error-message";
import { useIssueText } from "@/lib/api/use-issue-text";
import { applyServerErrors } from "@/lib/forms";
import type { PasswordInput } from "../api";
import { useChangePassword } from "../hooks";

const FIELDS = ["current_password", "password", "password_confirmation"] as const;
const EMPTY: PasswordInput = { current_password: "", password: "", password_confirmation: "" };

export function PasswordForm() {
  const t = useTranslations("settings.security");
  const ta = useTranslations("auth");
  const tv = useTranslations("validation");
  const errorMessage = useErrorMessage();
  const issues = useIssueText();
  const change = useChangePassword();
  const router = useRouter();
  const queryClient = useQueryClient();
  const [message, setMessage] = useState<{ tone: "error" | "success"; text: string } | null>(null);

  const form = useForm<PasswordInput>({ resolver: zodResolver(changePasswordSchema(tv)), defaultValues: EMPTY });
  const { errors, isSubmitting } = form.formState;
  const toggle = { showLabel: ta("showPassword"), hideLabel: ta("hidePassword") };

  const onSubmit = form.handleSubmit(async (values) => {
    setMessage(null);
    try {
      await change.mutateAsync(values);
      // The API ended every session, this one too (E21): leave the signed-in screens and log in again.
      queryClient.clear();
      queryClient.setQueryData(currentUserKey, null);
      router.replace("/login?notice=password-changed");
    } catch (error) {
      if (!applyServerErrors(error, form.setError, FIELDS, issues.text))
        setMessage({ tone: "error", text: errorMessage(error) });
    }
  });

  return (
    <form onSubmit={onSubmit} noValidate className="flex max-w-[26rem] flex-col gap-5">
      <PasswordField
        label={t("current")}
        autoComplete="current-password"
        error={errors.current_password?.message}
        {...toggle}
        {...form.register("current_password")}
      />
      <PasswordField
        label={t("new")}
        autoComplete="new-password"
        hint={ta("passwordHint")}
        error={errors.password?.message}
        {...toggle}
        {...form.register("password")}
      />
      <PasswordField
        label={t("confirm")}
        autoComplete="new-password"
        error={errors.password_confirmation?.message}
        {...toggle}
        {...form.register("password_confirmation")}
      />
      {message ? <Alert tone={message.tone}>{message.text}</Alert> : null}
      <div>
        <Button type="submit" loading={isSubmitting}>
          {t("submit")}
        </Button>
      </div>
    </form>
  );
}
