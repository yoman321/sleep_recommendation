// Small pieces every phone screen uses (plans/mobile-app.md, Design 1): the
// colour palette, cards, text, fields, buttons, notices, and the same
// useSubmit, useLoad and useNow hooks web has. Every text colour comes from
// the palette, on the background MOBILE_PAIRS names for it (G4).
import { createContext, useContext, useEffect, useState } from "react";
import type { ReactNode } from "react";
import { Pressable, StyleSheet, Text, TextInput, View } from "react-native";
import type { KeyboardTypeOptions, TextStyle } from "react-native";
import { ApiError } from "../../../web/src/lib/api.ts";
import { zoneOk } from "../lib/words.ts";

export type Palette = Record<string, string>;

export const PaletteContext = createContext<Palette>({});

export function usePalette(): Palette {
  return useContext(PaletteContext);
}

// Txt is text on a card unless a tone says otherwise. tone names the pair:
// "ink"/"sub"/"label"/"warn" on card, "foot"/"footSub"/"pageLabel" on page.
export type Tone = "ink" | "sub" | "label" | "warn" | "foot" | "footSub" | "pageLabel" | "chip" | "chipSub" | "coach" | "coachLabel" | "heroInk" | "arcLabel" | "heroLabel";

const TONE: Record<Tone, string> = {
  ink: "ink", sub: "sub", label: "label", warn: "warn",
  foot: "footInk", footSub: "footSub", pageLabel: "pageLabel",
  chip: "chipStrong", chipSub: "chipInk",
  coach: "coachInk", coachLabel: "coachLabel",
  heroInk: "ink", arcLabel: "arcLabel", heroLabel: "label",
};

export function Txt(props: { tone?: Tone; size?: number; bold?: boolean; style?: TextStyle; children: ReactNode; selectable?: boolean }) {
  const p = usePalette();
  return (
    <Text
      selectable={props.selectable}
      style={[{ color: p[TONE[props.tone ?? "ink"]], fontSize: props.size ?? 15, lineHeight: Math.round((props.size ?? 15) * 1.4), fontWeight: props.bold ? "700" : "400" }, props.style]}
    >
      {props.children}
    </Text>
  );
}

export function H(props: { children: ReactNode; tone?: Tone; size?: number }) {
  return (
    <Txt tone={props.tone} size={props.size ?? 18} bold style={{ marginBottom: 6 }}>
      {props.children}
    </Txt>
  );
}

export function Eyebrow(props: { children: ReactNode; tone?: Tone }) {
  return (
    <Txt tone={props.tone ?? "sub"} size={12} bold style={{ letterSpacing: 0.8, textTransform: "uppercase", marginBottom: 4 }}>
      {props.children}
    </Txt>
  );
}

export function Card(props: { children: ReactNode; bg?: string }) {
  const p = usePalette();
  return <View style={[s.card, { backgroundColor: p[props.bg ?? "card"], borderColor: p.line }]}>{props.children}</View>;
}

export function Field(props: {
  label: string;
  value: string;
  onChange: (v: string) => void;
  secure?: boolean;
  hint?: string;
  error?: boolean;
  keyboard?: KeyboardTypeOptions;
  autoComplete?: "email" | "password" | "new-password" | "name" | "one-time-code" | "off";
}) {
  const p = usePalette();
  return (
    <View style={s.field}>
      <Txt tone="sub" size={13} bold>
        {props.label}
      </Txt>
      <TextInput
        value={props.value}
        onChangeText={props.onChange}
        secureTextEntry={props.secure}
        keyboardType={props.keyboard}
        autoComplete={props.autoComplete}
        autoCapitalize="none"
        autoCorrect={false}
        accessibilityLabel={props.label}
        style={[s.input, { color: p.ink, backgroundColor: p.card, borderColor: props.error ? p.warn : p.line }]}
        placeholderTextColor={p.sub}
      />
      {props.hint ? (
        <Txt tone="sub" size={12}>
          {props.hint}
        </Txt>
      ) : null}
    </View>
  );
}

// ZoneField: Hermes may lack Intl.supportedValuesOf, so it is a text box with
// the phone's zone as a one-tap choice; zoneOk checks it, the gateway again.
export function ZoneField(props: { value: string; onChange: (v: string) => void }) {
  const here = phoneZone();
  return (
    <View>
      <Field label="Time zone" value={props.value} onChange={props.onChange} error={!zoneOk(props.value)} hint="An IANA name, like Europe/Paris." />
      {props.value !== here && <LinkButton title={`Use this phone's zone (${here.replaceAll("_", " ")})`} onPress={() => props.onChange(here)} />}
    </View>
  );
}

export function Notice({ kind, children }: { kind: "error" | "ok" | "info"; children: ReactNode }) {
  const p = usePalette();
  const [bg, fg] = kind === "error" ? ["badBg", "badInk"] : kind === "ok" ? ["okBg", "okInk"] : ["chipBg", "chipStrong"];
  return (
    <View style={[s.notice, { backgroundColor: p[bg] }]} accessibilityRole={kind === "error" ? "alert" : "text"}>
      <Text style={{ color: p[fg], fontSize: 14, lineHeight: 20 }}>{children}</Text>
    </View>
  );
}

export function Button(props: { title: string; onPress: () => void; busy?: boolean; disabled?: boolean; secondary?: boolean; selected?: boolean }) {
  const p = usePalette();
  const off = props.disabled || props.busy;
  // A disabled button looks like a chip: still readable, clearly not the main action.
  const quiet = props.secondary || off;
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityState={{ disabled: !!off, busy: !!props.busy, selected: props.selected }}
      onPress={off ? undefined : props.onPress}
      style={[s.button, { backgroundColor: quiet ? p.chipBg : p.btnBg }]}
    >
      <Text style={{ color: off ? p.chipInk : props.secondary ? p.chipStrong : p.btnInk, fontSize: 16, fontWeight: "700" }}>
        {props.busy ? "Working…" : props.title}
      </Text>
    </Pressable>
  );
}

// LinkButton is a text link on a card (tone label) or on the page (pageLabel).
export function LinkButton(props: { title: string; onPress: () => void; onPage?: boolean }) {
  return (
    <Pressable accessibilityRole="link" onPress={props.onPress} hitSlop={8} style={{ paddingVertical: 8 }}>
      <Txt tone={props.onPage ? "pageLabel" : "label"} bold style={{ textDecorationLine: "underline" }}>
        {props.title}
      </Txt>
    </Pressable>
  );
}

// Fold is web's <details>: a tappable summary that shows its children.
export function Fold(props: { summary: string; children: ReactNode; tone?: Tone }) {
  const [open, setOpen] = useState(false);
  return (
    <View>
      <Pressable accessibilityRole="button" accessibilityState={{ expanded: open }} onPress={() => setOpen(!open)} style={{ paddingVertical: 8 }}>
        <Txt tone={props.tone ?? "label"} bold>
          {(open ? "▾ " : "▸ ") + props.summary}
        </Txt>
      </Pressable>
      {open && props.children}
    </View>
  );
}

export function Chip(props: { children: ReactNode; sub?: boolean }) {
  const p = usePalette();
  return (
    <View style={[s.chip, { backgroundColor: p.chipBg }]}>
      <Txt tone={props.sub ? "chipSub" : "chip"} size={13}>
        {props.children}
      </Txt>
    </View>
  );
}

// fieldOf is the input an API error names, to mark that field.
export function fieldOf(e: unknown): string | null {
  return e instanceof ApiError ? e.field : null;
}

// useSubmit runs one async action at a time and keeps its error.
export function useSubmit(run: () => Promise<void>) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>(null);
  const onSubmit = async () => {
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

export function phoneZone(): string {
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

export const s = StyleSheet.create({
  card: { borderRadius: 18, padding: 18, marginBottom: 14, borderWidth: StyleSheet.hairlineWidth },
  field: { marginBottom: 14, gap: 4 },
  input: { borderWidth: 1, borderRadius: 12, paddingHorizontal: 12, paddingVertical: 10, fontSize: 16 },
  notice: { borderRadius: 12, padding: 12, marginBottom: 12 },
  button: { borderRadius: 14, paddingVertical: 14, alignItems: "center", marginTop: 6, marginBottom: 6 },
  chip: { borderRadius: 999, paddingHorizontal: 10, paddingVertical: 4, alignSelf: "flex-start", marginRight: 6, marginBottom: 6 },
  row: { flexDirection: "row", alignItems: "center", gap: 8 },
  page: { padding: 16, paddingBottom: 48 },
});
