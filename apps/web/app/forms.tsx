"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import { useEffect, useId, useRef, type ReactNode } from "react";
import { useForm } from "react-hook-form";
import { z } from "zod";
import { errorMessage } from "../lib/api";
import { useChange, type Change } from "../lib/query";
import { Button, Card, ErrorBanner, Field, Input, Select, Textarea } from "./ui";

export type Option = { value: string | number; label: string };

export type FieldSpec = {
  name: string;
  label: string;
  type?: "text" | "number" | "email" | "password" | "date" | "time" | "datetime-local" | "textarea" | "checkbox" | "select";
  options?: Option[];
  // numeric sends a select's value as a number.
  numeric?: boolean;
  optional?: boolean;
  hint?: string;
};

export type Values = Record<string, string | number | boolean>;

function schemaFor(fields: FieldSpec[]) {
  return z.object(
    Object.fromEntries(
      fields.map((field) => {
        if (field.type === "checkbox") return [field.name, z.boolean()];
        // Passwords are sent exactly as typed.
        const text = field.type === "password" ? z.string() : z.string().trim();
        const required = field.optional ? text : text.min(1, `Enter ${field.label.toLowerCase()}.`);
        return [field.name, field.type === "number" ? required.refine((v) => v === "" || Number.isFinite(Number(v)), "Enter a number.") : required];
      }),
    ),
  );
}

// toBody converts form text to the types the API expects.
function toBody(fields: FieldSpec[], raw: Record<string, string | boolean>): Values {
  const body: Values = {};
  for (const field of fields) {
    const value = raw[field.name];
    if (typeof value === "boolean") body[field.name] = value;
    else if (field.type === "number" || field.numeric) {
      if (value !== "") body[field.name] = Number(value);
    } else if (field.type === "datetime-local") {
      if (value !== "") body[field.name] = new Date(value).toISOString();
    } else body[field.name] = value;
  }
  return body;
}

// RecordForm is a card with the given fields that sends one change.
export function RecordForm({
  title,
  fields,
  initial,
  submit,
  submitLabel = "Save",
  onDone,
  onCancel,
}: {
  title: string;
  fields: FieldSpec[];
  initial?: object;
  submit: (values: Values) => Change;
  submitLabel?: string;
  onDone?: () => void;
  onCancel?: () => void;
}) {
  const prefix = useId();
  const form = useRef<HTMLFormElement>(null);
  // A form opened by a button may be far from it, so bring it into view.
  const opened = Boolean(onCancel);
  useEffect(() => {
    if (!opened) return;
    form.current?.scrollIntoView?.({ block: "center", behavior: "smooth" });
    form.current?.querySelector<HTMLElement>("input, select, textarea")?.focus({ preventScroll: true });
  }, [opened]);
  const defaults = Object.fromEntries(
    fields.map((field) => {
      const value = (initial as Record<string, unknown> | undefined)?.[field.name];
      if (field.type === "checkbox") return [field.name, Boolean(value)];
      return [field.name, value === undefined || value === null ? "" : String(value)];
    }),
  );
  const {
    register,
    handleSubmit,
    reset,
    formState: { errors },
  } = useForm<Record<string, string | boolean>>({ resolver: zodResolver(schemaFor(fields)) as never, defaultValues: defaults });
  const change = useChange(() => {
    reset(initial ? undefined : defaults, { keepValues: Boolean(initial) });
    onDone?.();
  });

  return (
    <Card className="mb-6 p-5">
      <h2 className="mb-4 text-base font-semibold text-slate-900">{title}</h2>
      <form
        ref={form}
        onSubmit={handleSubmit((raw) => change.mutate(submit(toBody(fields, raw))))}
        noValidate
        className="grid grid-cols-1 gap-4 sm:grid-cols-2"
      >
        {change.error ? (
          <div className="sm:col-span-2">
            <ErrorBanner message={errorMessage(change.error)} />
          </div>
        ) : null}
        {fields.map((field) => {
          const id = `${prefix}-${field.name}`;
          const error = errors[field.name]?.message as string | undefined;
          if (field.type === "checkbox") {
            return (
              <label key={field.name} className="flex items-center gap-2 text-sm text-slate-700">
                <input type="checkbox" className="size-4 rounded border-slate-300 text-indigo-600" {...register(field.name)} />
                {field.label}
              </label>
            );
          }
          return (
            <div key={field.name} className={field.type === "textarea" ? "sm:col-span-2" : "min-w-0"}>
              <Field label={field.label} htmlFor={id} error={error} hint={field.hint}>
                {field.type === "select" ? (
                  <Select id={id} aria-invalid={!!error} {...register(field.name)}>
                    <option value="">Choose…</option>
                    {field.options?.map((option) => (
                      <option key={option.value} value={option.value}>
                        {option.label}
                      </option>
                    ))}
                  </Select>
                ) : field.type === "textarea" ? (
                  <Textarea id={id} rows={3} className="font-sans text-sm" aria-invalid={!!error} {...register(field.name)} />
                ) : (
                  <Input id={id} type={field.type ?? "text"} step={field.type === "number" ? "any" : undefined} autoComplete="off" aria-invalid={!!error} {...register(field.name)} />
                )}
              </Field>
            </div>
          );
        })}
        <div className="flex items-center gap-2 sm:col-span-2">
          <Button type="submit" disabled={change.isPending}>
            {change.isPending ? "Saving…" : submitLabel}
          </Button>
          {onCancel ? (
            <Button type="button" variant="secondary" onClick={onCancel}>
              Cancel
            </Button>
          ) : null}
        </div>
      </form>
    </Card>
  );
}

// ActionButton sends a change when pressed, after asking if confirm is set.
export function ActionButton({ change, confirm, danger, children }: { change: Change; confirm?: string; danger?: boolean; children: ReactNode }) {
  const mutation = useChange();
  return (
    <span className="inline-flex flex-col items-end gap-1">
      <Button
        variant={danger ? "danger" : "secondary"}
        disabled={mutation.isPending}
        onClick={() => {
          if (!confirm || window.confirm(confirm)) mutation.mutate(change);
        }}
      >
        {children}
      </Button>
      {mutation.error ? (
        <span role="alert" className="max-w-52 text-xs text-rose-600">
          {errorMessage(mutation.error)}
        </span>
      ) : null}
    </span>
  );
}
