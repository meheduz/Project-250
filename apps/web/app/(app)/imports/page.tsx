"use client";

import { useQuery } from "@tanstack/react-query";
import { useId, useRef, useState } from "react";
import { api, errorMessage } from "../../../lib/api";
import type { Data, ImportKind, ImportResult } from "../../../lib/types";
import { toast } from "../../toast";
import { Badge, Button, Card, ErrorBanner, Loading, PageHeader, Select, Table } from "../../ui";

// The API caps request bodies at 1 MB; JSON encoding adds a little.
const maxFileBytes = 900 * 1024;

// runImport sends the file. Unlike api(), it keeps the body of a 422 reply,
// which lists the rows that failed.
async function runImport(kind: string, csv: string, dryRun: boolean): Promise<ImportResult> {
  const response = await fetch(`/api/v1/imports/${kind}`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ csv, dry_run: dryRun }),
    cache: "no-store",
  });
  if (response.status === 401) {
    window.location.assign(`/login?next=${encodeURIComponent(window.location.pathname)}`);
  }
  const body = (await response.json().catch(() => ({}))) as { data?: ImportResult; error?: string };
  if (body.data && (response.ok || response.status === 422)) return body.data;
  throw new Error(body.error ?? `Import failed (${response.status})`);
}

export default function ImportsPage() {
  const kinds = useQuery({ queryKey: ["imports"], queryFn: () => api<Data<ImportKind[]>>("/imports").then((body) => body.data) });
  const [chosen, setChosen] = useState<string>("");
  const kind = kinds.data?.find((item) => item.name === chosen) ?? kinds.data?.[0];

  return (
    <>
      <PageHeader
        eyebrow="Administration"
        title="Import data"
        description="Load records from CSV files, such as exports from your student information system. Check a file first: nothing is saved unless every row is valid."
      />
      {kinds.isPending ? (
        <Loading />
      ) : kinds.error ? (
        <ErrorBanner message={errorMessage(kinds.error)} />
      ) : !kind ? (
        <p className="text-sm text-slate-600">Your role cannot import any data.</p>
      ) : (
        <div className="max-w-4xl">
          <div className="mb-6 sm:w-80">
            <label htmlFor="import-kind" className="mb-1.5 block text-sm font-medium text-slate-700">
              What to import
            </label>
            <Select id="import-kind" value={kind.name} onChange={(event) => setChosen(event.target.value)}>
              {kinds.data.map((item) => (
                <option key={item.name} value={item.name}>
                  {item.label}
                </option>
              ))}
            </Select>
          </div>
          {/* Remounting on change clears the previous file and results. */}
          <ImportForm key={kind.name} kind={kind} />
        </div>
      )}
    </>
  );
}

function ImportForm({ kind }: { kind: ImportKind }) {
  const fileInput = useRef<HTMLInputElement>(null);
  const fileId = useId();
  const [file, setFile] = useState<{ name: string; text: string } | null>(null);
  const [result, setResult] = useState<ImportResult | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function choose(selected: File | undefined) {
    setResult(null);
    setError(null);
    setFile(null);
    if (!selected) return;
    if (selected.size > maxFileBytes) {
      setError("The file is larger than 900 KB. Split it into smaller files.");
      return;
    }
    setFile({ name: selected.name, text: await selected.text() });
  }

  async function submit(dryRun: boolean) {
    if (!file) return;
    setBusy(true);
    setError(null);
    try {
      const outcome = await runImport(kind.name, file.text, dryRun);
      setResult(outcome);
      if (outcome.saved) {
        toast(`Imported ${outcome.rows} ${outcome.rows === 1 ? "row" : "rows"}.`);
        setFile(null);
        if (fileInput.current) fileInput.current.value = "";
      }
    } catch (failure) {
      setError(errorMessage(failure));
    } finally {
      setBusy(false);
    }
  }

  const checked = result?.dry_run && result.errors.length === 0;

  return (
    <>
      <Card className="mb-6 p-5">
        <p className="text-sm text-slate-700">{kind.description}</p>
        <h2 className="mb-2 mt-4 text-sm font-semibold text-slate-900">Columns</h2>
        <Table head={["Column", "Required", "Notes"]}>
          {kind.columns.map((column) => (
            <tr key={column.name}>
              <td className="whitespace-nowrap px-4 py-2 font-mono text-sm text-slate-900">{column.name}</td>
              <td className="px-4 py-2 text-sm text-slate-700">{column.required ? "Yes" : "No"}</td>
              <td className="px-4 py-2 text-sm text-slate-600">{column.hint}</td>
            </tr>
          ))}
        </Table>
        <a className="mt-4 inline-block text-sm font-medium text-indigo-700 underline hover:text-indigo-900" href={`/api/v1/imports/${kind.name}/template`} download>
          Download a blank template
        </a>
      </Card>

      <Card className="mb-6 p-5">
        <label htmlFor={fileId} className="mb-1.5 block text-sm font-medium text-slate-700">
          CSV file
        </label>
        <input
          ref={fileInput}
          id={fileId}
          type="file"
          accept=".csv,text/csv"
          aria-describedby={`${fileId}-hint`}
          onChange={(event) => void choose(event.target.files?.[0])}
          className="block w-full text-sm text-slate-700 file:mr-3 file:rounded-lg file:border-0 file:bg-slate-100 file:px-3 file:py-2 file:text-sm file:font-medium file:text-slate-800 hover:file:bg-slate-200"
        />
        <p id={`${fileId}-hint`} className="mt-2 text-sm text-slate-600">
          The first row must be the column names. Existing records with the same code are updated.
        </p>
        <div className="mt-4 flex flex-wrap gap-2">
          <Button type="button" variant="secondary" disabled={!file || busy} onClick={() => void submit(true)}>
            Check file
          </Button>
          <Button type="button" disabled={!file || busy || !checked} onClick={() => void submit(false)}>
            Import
          </Button>
        </div>
        {!checked && file ? <p className="mt-2 text-sm text-slate-600">Check the file before importing it.</p> : null}
      </Card>

      <div aria-live="polite">
        {error ? <ErrorBanner message={error} /> : null}
        {result ? <ImportOutcome result={result} /> : null}
      </div>
    </>
  );
}

function ImportOutcome({ result }: { result: ImportResult }) {
  const failed = result.errors.length > 0;
  return (
    <Card className="p-5">
      <div className="flex flex-wrap items-center gap-2">
        <h2 className="text-base font-semibold text-slate-900">{result.saved ? "Imported" : failed ? "Problems found" : "Ready to import"}</h2>
        <Badge tone={failed ? "red" : "green"}>{failed ? `${result.errors.length} ${result.errors.length === 1 ? "problem" : "problems"}` : "No problems"}</Badge>
      </div>
      <p className="mt-2 text-sm text-slate-700">
        {result.rows} {result.rows === 1 ? "row" : "rows"}: {result.created} new, {result.updated} updated
        {result.saved ? "." : failed ? ". Nothing was saved; fix these rows and check the file again." : ". Nothing is saved until you import."}
      </p>
      {failed ? (
        <div className="mt-4">
          <Table head={["Line", "Problem"]}>
            {result.errors.map((item, index) => (
              <tr key={`${item.line}-${index}`}>
                <td className="whitespace-nowrap px-4 py-2 text-sm tabular-nums text-slate-900">{item.line}</td>
                <td className="px-4 py-2 text-sm text-slate-700">{item.message}</td>
              </tr>
            ))}
          </Table>
        </div>
      ) : null}
    </Card>
  );
}
