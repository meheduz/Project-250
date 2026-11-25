"use client";

import { forwardRef, useEffect, useImperativeHandle, useRef, useState } from "react";

// Cloudflare Turnstile, the "I'm not a robot" check. It renders only when
// NEXT_PUBLIC_TURNSTILE_SITE_KEY was set at build time; the server checks
// the token only when TURNSTILE_SECRET_KEY is set.
export const TURNSTILE_SITE_KEY = process.env.NEXT_PUBLIC_TURNSTILE_SITE_KEY ?? "";

const SCRIPT_URL = "https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit";

type RenderOptions = {
  sitekey: string;
  action?: string;
  theme?: "light" | "dark" | "auto";
  "refresh-expired"?: "auto" | "manual" | "never";
  callback: (token: string) => void;
  "expired-callback": () => void;
  "error-callback": () => boolean | void;
  "timeout-callback": () => void;
};
type TurnstileAPI = { render: (el: HTMLElement, options: RenderOptions) => string; reset: (id: string) => void; remove: (id: string) => void };
declare global {
  interface Window {
    turnstile?: TurnstileAPI;
  }
}

let loading: Promise<TurnstileAPI> | undefined;
function loadScript(): Promise<TurnstileAPI> {
  if (window.turnstile) return Promise.resolve(window.turnstile);
  loading ??= new Promise((resolve, reject) => {
    const script = document.createElement("script");
    script.src = SCRIPT_URL;
    script.async = true;
    script.onload = () => (window.turnstile ? resolve(window.turnstile) : reject(new Error("turnstile missing")));
    script.onerror = () => {
      loading = undefined;
      script.remove();
      reject(new Error("turnstile failed to load"));
    };
    document.head.appendChild(script);
  });
  return loading;
}

export type TurnstileHandle = { reset: () => void };

// Turnstile reports the current token through onToken: a string once the
// check passes, undefined when it expires, errors or is reset. A token is
// good for one sign-in attempt, so the form resets the widget after each.
export const Turnstile = forwardRef<TurnstileHandle, { onToken: (token: string | undefined) => void }>(function Turnstile({ onToken }, ref) {
  const container = useRef<HTMLDivElement>(null);
  const widget = useRef<string | undefined>(undefined);
  const latest = useRef(onToken);
  latest.current = onToken;
  const [problem, setProblem] = useState<string | undefined>();

  useImperativeHandle(ref, () => ({
    reset() {
      latest.current(undefined);
      if (widget.current && window.turnstile) window.turnstile.reset(widget.current);
    },
  }));

  useEffect(() => {
    let cancelled = false;
    loadScript()
      .then((api) => {
        if (cancelled || !container.current) return;
        widget.current = api.render(container.current, {
          sitekey: TURNSTILE_SITE_KEY,
          action: "login",
          theme: "light",
          "refresh-expired": "auto",
          callback: (token) => {
            setProblem(undefined);
            latest.current(token);
          },
          "expired-callback": () => {
            latest.current(undefined);
            setProblem("The check expired. It will refresh by itself; tick it again if asked.");
          },
          "timeout-callback": () => {
            latest.current(undefined);
            setProblem("The check timed out. Please tick it again.");
          },
          "error-callback": () => {
            latest.current(undefined);
            setProblem("The check couldn't run. Reload the page, or check your connection or ad blocker.");
          },
        });
      })
      .catch(() => {
        if (!cancelled) setProblem("The “I'm not a robot” check couldn't load. Reload the page, or check your connection or ad blocker.");
      });
    return () => {
      cancelled = true;
      if (widget.current && window.turnstile) window.turnstile.remove(widget.current);
      widget.current = undefined;
    };
  }, []);

  return (
    <div role="group" aria-label="I'm not a robot check" aria-describedby={problem ? "turnstile-status" : undefined}>
      <div ref={container} className="min-h-[65px]" />
      <p id="turnstile-status" role="status" aria-live="polite" className="mt-1 text-sm text-red-700">
        {problem ?? ""}
      </p>
    </div>
  );
});
