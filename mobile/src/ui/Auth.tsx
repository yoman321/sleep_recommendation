// Sign in, sign up with the emailed code, and reset a password, as web's
// Auth.tsx (plans/email-auth.md, plans/mobile-app.md Design 1). The password
// stays in the app's memory between sign-up and the code, and goes to the
// gateway only with the code. Routes move through go(), never a URL.
import { useEffect, useState } from "react";
import type { ReactNode } from "react";
import { KeyboardAvoidingView, Platform, ScrollView, View } from "react-native";
import { ApiError } from "../../../web/src/lib/api.ts";
import type { Api } from "../../../web/src/lib/api.ts";
import { demoAvailable } from "../../../web/src/lib/demo.ts";
import { PRIVACY_ROUTE } from "../lib/routes.ts";
import { message } from "../lib/words.ts";
import { Button, Card, Field, H, LinkButton, Notice, Txt, ZoneField, fieldOf, phoneZone, s, usePalette, useSubmit } from "./common.tsx";
import { MoonIcon } from "./Icons.tsx";

export interface Pending {
  email: string;
  password?: string;
}

// AuthPage is web's AuthShell: a short heading on the page colour (web's hero
// is decoration), then the card. The keyboard pushes the page up, not over.
function AuthPage({ title, lead, children }: { title: string; lead: string; children: ReactNode }) {
  const p = usePalette();
  return (
    <KeyboardAvoidingView style={{ flex: 1 }} behavior={Platform.OS === "ios" ? "padding" : undefined}>
      <ScrollView contentContainerStyle={s.page} keyboardShouldPersistTaps="handled">
        <View style={{ marginBottom: 16, gap: 4 }}>
          <View style={s.row}>
            <MoonIcon size={22} color={p.footInk} />
            <Txt tone="foot" bold size={17}>
              Sleep planner
            </Txt>
          </View>
          <Txt tone="foot" bold size={22}>
            Move well by day. Rest well by night.
          </Txt>
          <Txt tone="footSub">Your ring's data turns into one clear plan for tonight: when to stop the coffee, when to wind down, when to be in bed.</Txt>
        </View>
        <Card>
          <H size={22}>{title}</H>
          <Txt tone="sub" style={{ marginBottom: 14 }}>
            {lead}
          </Txt>
          {children}
        </Card>
      </ScrollView>
    </KeyboardAvoidingView>
  );
}

// LinkRow is web's "New here? Create an account": words, then the link.
function LinkRow({ words, children }: { words: string; children: ReactNode }) {
  return (
    <View style={[s.row, { flexWrap: "wrap" }]}>
      <Txt tone="sub">{words}</Txt>
      {children}
    </View>
  );
}

export function Login({ api, go, onSignedIn }: { api: Api; go: (route: string) => void; onSignedIn: () => Promise<void> }) {
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const sub = useSubmit(async () => {
    await api.login({ email, password });
    await onSignedIn();
  });
  // "Try the demo" shows only when the gateway has a demo snapshot
  // (plans/demo-account.md, Design 5). Each tap makes a fresh demo user.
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
    await onSignedIn();
  });
  return (
    <AuthPage title="Welcome back" lead="Sign in to see tonight's plan.">
      <Field label="Email" keyboard="email-address" autoComplete="email" value={email} onChange={setEmail} />
      <Field label="Password" secure autoComplete="password" value={password} onChange={setPassword} />
      {sub.error != null && <Notice kind="error">{message(sub.error)}</Notice>}
      <Button title={sub.busy ? "Signing in…" : "Sign in"} onPress={sub.onSubmit} disabled={sub.busy} />
      {demo && (
        <>
          {d.error != null && <Notice kind="error">{message(d.error)}</Notice>}
          <Button title={d.busy ? "Opening the demo…" : "Try the demo"} onPress={d.onSubmit} disabled={d.busy || sub.busy} secondary />
          <Txt tone="sub" size={13}>
            See the app with sample data. No account needed; the demo is deleted after a day.
          </Txt>
        </>
      )}
      <View style={{ marginTop: 10 }}>
        <LinkButton title="Forgot password?" onPress={() => go("#/forgot")} />
        <LinkRow words="New here?">
          <LinkButton title="Create an account" onPress={() => go("#/signup")} />
        </LinkRow>
        <LinkButton title="Privacy" onPress={() => go(PRIVACY_ROUTE)} />
      </View>
    </AuthPage>
  );
}

export function Signup({ api, go, onPending }: { api: Api; go: (route: string) => void; onPending: (p: Pending) => void }) {
  const [name, setName] = useState("");
  const [email, setEmail] = useState("");
  const [zone, setZone] = useState(phoneZone);
  const [invite, setInvite] = useState("");
  const [password, setPassword] = useState("");
  // App moves to #/verify once onPending has the password.
  const sub = useSubmit(async () => {
    if ([...password].length < 10) throw new Error("short");
    await api.signup({ email, display_name: name, timezone: zone, invite_code: invite });
    onPending({ email, password });
  });
  const short = sub.error instanceof Error && sub.error.message === "short";
  return (
    <AuthPage title="Create your account" lead="We'll email you a 6-digit code to check it's you.">
      <Field label="Your name" autoComplete="name" value={name} onChange={setName} />
      <Field label="Email" keyboard="email-address" autoComplete="email" value={email} onChange={setEmail} error={fieldOf(sub.error) === "email"} />
      <ZoneField value={zone} onChange={setZone} />
      <Field label="Password" secure autoComplete="new-password" value={password} onChange={setPassword} hint="At least 10 characters." error={short} />
      <Field label="Invite code" autoComplete="off" value={invite} onChange={setInvite} hint="Leave it empty if you don't have one." error={sub.error instanceof ApiError && (sub.error.code === "invalid_invite" || sub.error.field === "invite_code")} />
      {sub.error != null && <Notice kind="error">{short ? "Use at least 10 characters for your password." : message(sub.error)}</Notice>}
      <Button title={sub.busy ? "Sending code…" : "Send my code"} onPress={sub.onSubmit} disabled={sub.busy} />
      <View style={{ marginTop: 10 }}>
        <LinkRow words="Have an account?">
          <LinkButton title="Sign in" onPress={() => go("#/login")} />
        </LinkRow>
      </View>
    </AuthPage>
  );
}

export function Verify({ api, go, pending, onSignedIn }: { api: Api; go: (route: string) => void; pending: Pending | null; onSignedIn: () => Promise<void> }) {
  const [code, setCode] = useState("");
  const sub = useSubmit(async () => {
    if (!pending?.password) return;
    await api.verify({ email: pending.email, code: code.trim(), password: pending.password });
    await onSignedIn();
  });
  if (!pending?.password) {
    return (
      <AuthPage title="Check your email" lead="This page forgot your sign-up when it reloaded, so start again to get a new code.">
        <Button title="Start sign-up again" onPress={() => go("#/signup")} />
      </AuthPage>
    );
  }
  return (
    <AuthPage title="Check your email" lead={`We sent a 6-digit code to ${pending.email}. It works for 15 minutes.`}>
      <Field label="Code" keyboard="number-pad" autoComplete="one-time-code" value={code} onChange={setCode} error={sub.error != null} />
      {sub.error != null && <Notice kind="error">{message(sub.error)}</Notice>}
      <Button title={sub.busy ? "Checking…" : "Finish sign-up"} onPress={sub.onSubmit} disabled={sub.busy} />
      <View style={{ marginTop: 10 }}>
        <LinkButton title="Use a different email" onPress={() => go("#/signup")} />
      </View>
    </AuthPage>
  );
}

export function Forgot({ api, go, onPending }: { api: Api; go: (route: string) => void; onPending: (p: Pending) => void }) {
  const [email, setEmail] = useState("");
  // App moves to #/reset once onPending has the email.
  const sub = useSubmit(async () => {
    await api.forgot({ email });
    onPending({ email });
  });
  return (
    <AuthPage title="Reset your password" lead="Enter your email. If it has an account, we'll send a code.">
      <Field label="Email" keyboard="email-address" autoComplete="email" value={email} onChange={setEmail} />
      {sub.error != null && <Notice kind="error">{message(sub.error)}</Notice>}
      <Button title={sub.busy ? "Sending…" : "Send a code"} onPress={sub.onSubmit} disabled={sub.busy} />
      <View style={{ marginTop: 10 }}>
        <LinkButton title="Back to sign in" onPress={() => go("#/login")} />
      </View>
    </AuthPage>
  );
}

export function Reset({ api, go, pending, onSignedIn }: { api: Api; go: (route: string) => void; pending: Pending | null; onSignedIn: () => Promise<void> }) {
  const [email, setEmail] = useState(pending?.email ?? "");
  const [code, setCode] = useState("");
  const [password, setPassword] = useState("");
  const sub = useSubmit(async () => {
    await api.reset({ email, code: code.trim(), password });
    await onSignedIn();
  });
  return (
    <AuthPage title="Set a new password" lead="Use the code from your email. Signing in elsewhere stops working after this.">
      <Field label="Email" keyboard="email-address" autoComplete="email" value={email} onChange={setEmail} />
      <Field label="Code" keyboard="number-pad" autoComplete="one-time-code" value={code} onChange={setCode} error={fieldOf(sub.error) === "code"} />
      <Field label="New password" secure autoComplete="new-password" value={password} onChange={setPassword} hint="At least 10 characters." error={fieldOf(sub.error) === "password"} />
      {sub.error != null && <Notice kind="error">{message(sub.error)}</Notice>}
      <Button title={sub.busy ? "Saving…" : "Save and sign in"} onPress={sub.onSubmit} disabled={sub.busy} />
      <View style={{ marginTop: 10 }}>
        <LinkButton title="Send a new code" onPress={() => go("#/forgot")} />
      </View>
    </AuthPage>
  );
}
