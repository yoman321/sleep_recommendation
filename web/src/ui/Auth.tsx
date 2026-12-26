// Sign in, sign up with the emailed code, and reset a password
// (plans/email-auth.md). The password stays in this page's memory between
// sign-up and the code, and goes to the gateway only with the code.
import { useEffect, useState } from "react";
import type { ReactNode } from "react";
import { ApiError } from "../lib/api.ts";
import type { Api } from "../lib/api.ts";
import { demoAvailable } from "../lib/demo.ts";
import { Field, Notice, ZoneField, browserZone, fieldOf, message, useSubmit } from "./common.tsx";
import { Moon } from "./Icons.tsx";

export interface Pending {
  email: string;
  password?: string;
}

function AuthShell({ title, lead, children }: { title: string; lead: string; children: ReactNode }) {
  return (
    <div className="auth">
      <section className="auth-hero" aria-hidden="true">
        <div className="stars" />
        <div className="auth-hero-text">
          <span className="brand">
            <Moon size={22} /> Sleep planner
          </span>
          <h2>Move well by day. Rest well by night.</h2>
          <p>Your ring's data turns into one clear plan for tonight: when to stop the coffee, when to wind down, when to be in bed.</p>
        </div>
      </section>
      <section className="auth-panel">
        <div className="auth-card">
          <h1>{title}</h1>
          <p className="lead">{lead}</p>
          {children}
        </div>
      </section>
    </div>
  );
}

export function Login({ api, onSignedIn }: { api: Api; onSignedIn: () => void }) {
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const s = useSubmit(async () => {
    await api.login({ email, password });
    onSignedIn();
  });
  // "Try the demo" shows only when the gateway has a demo snapshot
  // (plans/demo-account.md, Design 5). Each click makes a fresh demo user.
  const [demo, setDemo] = useState(false);
  useEffect(() => {
    let live = true;
    demoAvailable(api).then((on) => live && setDemo(on));
    return () => {
      live = false;
    };
  }, [api]);
  const d = useSubmit(async () => {
    await api.demoStart();
    onSignedIn();
  });
  return (
    <AuthShell title="Welcome back" lead="Sign in to see tonight's plan.">
      <form onSubmit={s.onSubmit} noValidate>
        <Field label="Email" name="email" type="email" inputMode="email" autoComplete="username" value={email} onChange={setEmail} />
        <Field label="Password" name="password" type="password" autoComplete="current-password" value={password} onChange={setPassword} />
        {s.error != null && <Notice kind="error">{message(s.error)}</Notice>}
        <button className="btn btn-primary btn-wide" disabled={s.busy}>
          {s.busy ? "Signing in…" : "Sign in"}
        </button>
      </form>
      {demo && (
        <>
          {d.error != null && <Notice kind="error">{message(d.error)}</Notice>}
          <button className="btn btn-ghost btn-wide" onClick={() => d.onSubmit()} disabled={d.busy || s.busy}>
            {d.busy ? "Opening the demo…" : "Try the demo"}
          </button>
          <p className="muted">See the app with sample data. No account needed; the demo is deleted after a day.</p>
        </>
      )}
      <p className="auth-links">
        <a href="#/forgot">Forgot password?</a>
        <span>
          New here? <a href="#/signup">Create an account</a>
        </span>
      </p>
    </AuthShell>
  );
}

export function Signup({ api, onPending }: { api: Api; onPending: (p: Pending) => void }) {
  const [name, setName] = useState("");
  const [email, setEmail] = useState("");
  const [zone, setZone] = useState(browserZone);
  const [invite, setInvite] = useState("");
  const [password, setPassword] = useState("");
  const s = useSubmit(async () => {
    if ([...password].length < 10) throw new Error("short");
    await api.signup({ email, display_name: name, timezone: zone, invite_code: invite });
    onPending({ email, password });
    location.hash = "#/verify";
  });
  const short = s.error instanceof Error && s.error.message === "short";
  return (
    <AuthShell title="Create your account" lead="We'll email you a 6-digit code to check it's you.">
      <form onSubmit={s.onSubmit} noValidate>
        <Field label="Your name" name="name" autoComplete="given-name" value={name} onChange={setName} required={false} />
        <Field label="Email" name="email" type="email" inputMode="email" autoComplete="email" value={email} onChange={setEmail} error={fieldOf(s.error) === "email"} />
        <ZoneField value={zone} onChange={setZone} />
        <Field label="Password" name="password" type="password" autoComplete="new-password" value={password} onChange={setPassword} hint="At least 10 characters." error={short} />
        <Field label="Invite code" name="invite_code" autoComplete="off" value={invite} onChange={setInvite} hint="Leave it empty if you don't have one." error={s.error instanceof ApiError && (s.error.code === "invalid_invite" || s.error.field === "invite_code")} required={false} />
        {s.error != null && <Notice kind="error">{short ? "Use at least 10 characters for your password." : message(s.error)}</Notice>}
        <button className="btn btn-primary btn-wide" disabled={s.busy}>
          {s.busy ? "Sending code…" : "Send my code"}
        </button>
      </form>
      <p className="auth-links">
        <span>
          Have an account? <a href="#/login">Sign in</a>
        </span>
      </p>
    </AuthShell>
  );
}

export function Verify({ api, pending, onSignedIn }: { api: Api; pending: Pending | null; onSignedIn: () => void }) {
  const [code, setCode] = useState("");
  const s = useSubmit(async () => {
    if (!pending?.password) return;
    await api.verify({ email: pending.email, code: code.trim(), password: pending.password });
    onSignedIn();
  });
  if (!pending?.password) {
    return (
      <AuthShell title="Check your email" lead="This page forgot your sign-up when it reloaded, so start again to get a new code.">
        <a className="btn btn-primary btn-wide" href="#/signup">
          Start sign-up again
        </a>
      </AuthShell>
    );
  }
  return (
    <AuthShell title="Check your email" lead={`We sent a 6-digit code to ${pending.email}. It works for 15 minutes.`}>
      <form onSubmit={s.onSubmit} noValidate>
        <Field label="Code" name="code" inputMode="numeric" autoComplete="one-time-code" value={code} onChange={setCode} error={s.error != null} />
        {s.error != null && <Notice kind="error">{message(s.error)}</Notice>}
        <button className="btn btn-primary btn-wide" disabled={s.busy}>
          {s.busy ? "Checking…" : "Finish sign-up"}
        </button>
      </form>
      <p className="auth-links">
        <a href="#/signup">Use a different email</a>
      </p>
    </AuthShell>
  );
}

export function Forgot({ api, onPending }: { api: Api; onPending: (p: Pending) => void }) {
  const [email, setEmail] = useState("");
  const s = useSubmit(async () => {
    await api.forgot({ email });
    onPending({ email });
    location.hash = "#/reset";
  });
  return (
    <AuthShell title="Reset your password" lead="Enter your email. If it has an account, we'll send a code.">
      <form onSubmit={s.onSubmit} noValidate>
        <Field label="Email" name="email" type="email" inputMode="email" autoComplete="username" value={email} onChange={setEmail} />
        {s.error != null && <Notice kind="error">{message(s.error)}</Notice>}
        <button className="btn btn-primary btn-wide" disabled={s.busy}>
          {s.busy ? "Sending…" : "Send a code"}
        </button>
      </form>
      <p className="auth-links">
        <a href="#/login">Back to sign in</a>
      </p>
    </AuthShell>
  );
}

export function Reset({ api, pending, onSignedIn }: { api: Api; pending: Pending | null; onSignedIn: () => void }) {
  const [email, setEmail] = useState(pending?.email ?? "");
  const [code, setCode] = useState("");
  const [password, setPassword] = useState("");
  const s = useSubmit(async () => {
    await api.reset({ email, code: code.trim(), password });
    onSignedIn();
  });
  return (
    <AuthShell title="Set a new password" lead="Use the code from your email. Signing in elsewhere stops working after this.">
      <form onSubmit={s.onSubmit} noValidate>
        <Field label="Email" name="email" type="email" inputMode="email" autoComplete="username" value={email} onChange={setEmail} />
        <Field label="Code" name="code" inputMode="numeric" autoComplete="one-time-code" value={code} onChange={setCode} error={fieldOf(s.error) === "code"} />
        <Field label="New password" name="password" type="password" autoComplete="new-password" value={password} onChange={setPassword} hint="At least 10 characters." error={fieldOf(s.error) === "password"} />
        {s.error != null && <Notice kind="error">{message(s.error)}</Notice>}
        <button className="btn btn-primary btn-wide" disabled={s.busy}>
          {s.busy ? "Saving…" : "Save and sign in"}
        </button>
      </form>
      <p className="auth-links">
        <a href="#/forgot">Send a new code</a>
      </p>
    </AuthShell>
  );
}
