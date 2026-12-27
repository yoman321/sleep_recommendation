// Small pieces every screen uses.
import { useEffect, useState } from "react";
import type { FormEvent, ReactNode } from "react";
import { ApiError } from "../lib/api.ts";
import { tooMany } from "../lib/format.ts";

// message turns an API error into words for the person.
export function message(e: unknown): string {
  if (e instanceof ApiError) {
    if (e.code === "rate_limited" && e.retryAfter != null) return tooMany(e.retryAfter);
    if (e.code === "rate_limited") return "Lots of sign-ins at once. Wait a few seconds, then try again.";
    // Oura, Google Calendar and email all answer 503 not_configured; only the message tells them apart.
    if (e.code === "not_configured" && e.message.startsWith("Oura")) return "Oura is not set up on this server yet. Ask whoever runs it to add the Oura settings. You can skip this for now.";
    if (e.code === "not_configured" && e.message.startsWith("Google Calendar")) return "Google Calendar is not set up on this server yet. Ask whoever runs it to add the Google Calendar settings.";
    if (e.code === "not_configured" && e.message.startsWith("The demo")) return "The demo is not set up on this server.";
    if (e.code === "not_configured") return "Email codes are not set up on this server yet, so sign-up and password reset are off. Ask whoever runs it to add the SMTP settings.";
    // Gateway messages start lowercase; the page shows them as sentences.
    return e.message.charAt(0).toUpperCase() + e.message.slice(1);
  }
  return "Something went wrong. Try again.";
}

export function fieldOf(e: unknown): string | null {
  return e instanceof ApiError ? e.field : null;
}

export function Field(props: {
  label: string;
  name: string;
  type?: string;
  value: string;
  onChange: (v: string) => void;
  autoComplete?: string;
  hint?: string;
  error?: boolean;
  inputMode?: "numeric" | "decimal" | "email" | "text";
  step?: string;
  min?: string;
  max?: string;
  required?: boolean;
}) {
  return (
    <label className={"field" + (props.error ? " field-error" : "")}>
      <span className="field-label">{props.label}</span>
      <input
        name={props.name}
        type={props.type ?? "text"}
        value={props.value}
        onChange={(e) => props.onChange(e.target.value)}
        autoComplete={props.autoComplete}
        inputMode={props.inputMode}
        step={props.step}
        min={props.min}
        max={props.max}
        required={props.required ?? true}
        aria-invalid={props.error ? true : undefined}
      />
      {props.hint && <span className="field-hint">{props.hint}</span>}
    </label>
  );
}

export function ZoneField(props: { value: string; onChange: (v: string) => void }) {
  const zones = Intl.supportedValuesOf("timeZone");
  const list = zones.includes(props.value) ? zones : [props.value, ...zones];
  return (
    <label className="field">
      <span className="field-label">Time zone</span>
      <select value={props.value} onChange={(e) => props.onChange(e.target.value)}>
        {list.map((z) => (
          <option key={z} value={z}>
            {z.replaceAll("_", " ")}
          </option>
        ))}
      </select>
    </label>
  );
}

export function Notice({ kind, children }: { kind: "error" | "ok" | "info"; children: ReactNode }) {
  return (
    <div className={"notice notice-" + kind} role={kind === "error" ? "alert" : "status"}>
      {children}
    </div>
  );
}

// useSubmit runs one async action at a time and keeps its error.
export function useSubmit(run: () => Promise<void>) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>(null);
  const onSubmit = async (e?: FormEvent) => {
    e?.preventDefault();
    if (busy) return;
    setBusy(true);
    setError(null);
    try {
      await run();
    } catch (err) {
      setError(err);
    } finally {
      setBusy(false);
    }
  };
  return { busy, error, onSubmit, setError };
}

export function browserZone(): string {
  return Intl.DateTimeFormat().resolvedOptions().timeZone || "UTC";
}

export interface Loaded<T> {
  data: T | null;
  error: unknown;
  loading: boolean;
}

// useLoad runs one read when its deps change; old data stays until new data comes.
export function useLoad<T>(load: () => Promise<T>, deps: unknown[]): Loaded<T> {
  const [state, setState] = useState<Loaded<T>>({ data: null, error: null, loading: true });
  useEffect(() => {
    let live = true;
    load().then(
      (data) => live && setState({ data, error: null, loading: false }),
      (error) => live && setState({ data: null, error, loading: false }),
    );
    return () => {
      live = false;
    };
  }, deps);
  return state;
}

// useNow is the clock, ticking every everyMs.
export function useNow(everyMs: number): Date {
  const [now, setNow] = useState(() => new Date());
  useEffect(() => {
    const id = setInterval(() => setNow(new Date()), everyMs);
    return () => clearInterval(id);
  }, [everyMs]);
  return now;
}
