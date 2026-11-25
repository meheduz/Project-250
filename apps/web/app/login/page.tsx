"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useRouter, useSearchParams } from "next/navigation";
import { Suspense, useEffect, useRef, useState } from "react";
import { useForm } from "react-hook-form";
import { z } from "zod";
import { api, errorMessage } from "../../lib/api";
import type { Data, Session } from "../../lib/types";
import { Button, ErrorBanner, Field, Input } from "../ui";
import { TURNSTILE_SITE_KEY, Turnstile, type TurnstileHandle } from "./turnstile";

const schema = z.object({
  email: z.email("Enter a valid email address."),
  password: z.string().min(1, "Enter your password."),
});
type Values = z.infer<typeof schema>;

// Only same-site paths are accepted, so the link cannot send users elsewhere.
function safeNext(value: string | null): string {
  return value && value.startsWith("/") && !value.startsWith("//") ? value : "/dashboard";
}

// SingleSignOn shows the identity provider button when the API has single
// sign-on configured. It is a plain link: the browser leaves for the
// provider and comes back to /api/sso/callback.
function SingleSignOn({ next }: { next: string }) {
  const config = useQuery({
    queryKey: ["sso-config"],
    queryFn: () => api<Data<{ enabled: boolean; label: string }>>("/api/sso/config").then((body) => body.data),
    staleTime: 5 * 60 * 1000,
  });
  if (!config.data?.enabled) return null;
  return (
    <>
      <a
        href={`/api/sso/start?next=${encodeURIComponent(next)}`}
        className="flex w-full items-center justify-center rounded-lg border-2 border-slate-200 bg-white px-4 py-2.5 text-sm font-semibold text-slate-900 shadow-sm hover:bg-slate-50 focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-indigo-600"
      >
        {config.data.label}
      </a>
      <div className="my-5 flex items-center gap-3 text-xs font-medium uppercase tracking-wide text-slate-500" role="separator" aria-label="or">
        <span className="h-px flex-1 bg-slate-200" />
        or with your password
        <span className="h-px flex-1 bg-slate-200" />
      </div>
    </>
  );
}

function LoginForm() {
  const router = useRouter();
  const params = useSearchParams();
  const queryClient = useQueryClient();
  const [error, setError] = useState<string | undefined>(params.get("sso_error") ?? undefined);
  const {
    register,
    handleSubmit,
    formState: { errors, isSubmitting },
  } = useForm<Values>({ resolver: zodResolver(schema) });
  // The API sleeps when idle on the free hosting plan; a sign-in that takes a
  // while is most likely waiting for it to wake, so say so.
  const [slow, setSlow] = useState(false);
  useEffect(() => {
    if (!isSubmitting) {
      setSlow(false);
      return;
    }
    const timer = setTimeout(() => setSlow(true), 4000);
    return () => clearTimeout(timer);
  }, [isSubmitting]);

  const turnstile = useRef<TurnstileHandle>(null);
  const [captcha, setCaptcha] = useState<string | undefined>();

  async function onSubmit(values: Values) {
    setError(undefined);
    if (TURNSTILE_SITE_KEY && !captcha) {
      setError("Complete the “I'm not a robot” check before signing in.");
      return;
    }
    try {
      const body = await api<Data<Session>>("/api/session", {
        method: "POST",
        body: TURNSTILE_SITE_KEY ? { ...values, turnstileToken: captcha } : values,
      });
      queryClient.setQueryData(["session"], body.data);
      router.replace(safeNext(params.get("next")));
    } catch (err) {
      setError(errorMessage(err));
      // Each token is good for one attempt; get a fresh one for the next.
      if (TURNSTILE_SITE_KEY) turnstile.current?.reset();
    }
  }

  return (
    <>
    <SingleSignOn next={safeNext(params.get("next"))} />
    <form onSubmit={handleSubmit(onSubmit)} noValidate className="space-y-5">
      {error ? <ErrorBanner message={error} /> : null}
      <Field label="Email" htmlFor="email" error={errors.email?.message}>
        <Input id="email" type="email" autoComplete="email" aria-invalid={!!errors.email} {...register("email")} />
      </Field>
      <Field label="Password" htmlFor="password" error={errors.password?.message}>
        <Input id="password" type="password" autoComplete="current-password" aria-invalid={!!errors.password} {...register("password")} />
      </Field>
      {TURNSTILE_SITE_KEY ? <Turnstile ref={turnstile} onToken={setCaptcha} /> : null}
      <Button type="submit" disabled={isSubmitting} className="w-full">
        {isSubmitting ? "Signing in…" : "Sign in"}
      </Button>
      {slow ? (
        <p role="status" className="text-center text-sm text-slate-600">
          Waking the server up. The first sign-in after a quiet spell can take up to a minute.
        </p>
      ) : null}
    </form>
    </>
  );
}

export default function LoginPage() {
  return (
    <main className="grid min-h-screen place-items-center px-4">
      <div className="w-full max-w-sm">
        <div className="mb-8 flex flex-col items-center text-center">
          <span className="grid size-12 place-items-center rounded-2xl border-2 border-white bg-brand font-extrabold text-slate-900 shadow-sm">CF</span>
          <h1 className="mt-4 text-2xl font-extrabold text-slate-900">Sign in to CampusFlow</h1>
        </div>
        <div className="rounded-2xl border-2 border-white bg-white p-6 shadow-md">
          <Suspense>
            <LoginForm />
          </Suspense>
        </div>
      </div>
    </main>
  );
}
