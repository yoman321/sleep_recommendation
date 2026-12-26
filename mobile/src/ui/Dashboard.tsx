// The main screen on the phone, option E (plans/option-e-screen.md, ported
// from web/src/ui/Dashboard.tsx; plans/mobile-app.md, Design 1): a "Right now"
// card under a sky where the sun crosses from the person's wake to bed and the
// moon from bed to wake, with the Coach line; sleep debt over 14 nights and
// last night; how the times were picked; today; and the rest of today on a
// timeline. Only what can change sleep. The logic is web's lib; this file only
// places it. Model and plan text shows as plain Text only.
import { useEffect, useState } from "react";
import type { ReactNode } from "react";
import { ScrollView, StyleSheet, Text, View } from "react-native";
import { oneRefresh } from "../../../web/src/lib/api.ts";
import type { Api, ManualLog, NightDetail, NightRow, User, Workout } from "../../../web/src/lib/api.ts";
import { bedChange, bedChip, coachLine } from "../../../web/src/lib/coach.ts";
import { dayline } from "../../../web/src/lib/dayline.ts";
import { DASH, duration } from "../../../web/src/lib/format.ts";
import { debtCard, lastNightView, todayView } from "../../../web/src/lib/focus.ts";
import type { Section } from "../../../web/src/lib/focus.ts";
import { adviceAt, dayStrip, nowCard, nowDetail, whyLines } from "../../../web/src/lib/now.ts";
import type { StripItem } from "../../../web/src/lib/now.ts";
import { heroWarnings } from "../../../web/src/lib/plan.ts";
import type { Plan, Recommendation } from "../../../web/src/lib/plan.ts";
import { readDeps } from "../../../web/src/lib/reads.ts";
import { adviceShown } from "../../../web/src/lib/settings.ts";
import { arcLabels, hourIn, skyBody, skyTimes } from "../../../web/src/lib/sky.ts";
import { clock, until, zonedToday } from "../../../web/src/lib/time.ts";
import { arcDots } from "../lib/colors.ts";
import { nightStats } from "../lib/stats.ts";
import { greeting, longDay, message } from "../lib/words.ts";
import { Card, Chip, Eyebrow, Fold, H, Notice, Txt, s, useLoad, usePalette } from "./common.tsx";
import type { Loaded } from "./common.tsx";
import { BedIcon, BoltIcon, BowlIcon, CoffeeIcon, GlassIcon, HeartIcon, LeafIcon, MoonIcon, ScreenIcon, SunIcon } from "./Icons.tsx";

export type Tonight = { plan: Recommendation | null; latest: Recommendation | null; previous: Recommendation | null };

type Icon = (p: { size?: number; color?: string }) => ReactNode;

// The tonight read runs in App.tsx, so one read feeds the colours and this
// screen. active grows each time the app comes back to the front: every read
// runs again then.
export function Dashboard({ api, me, now, active, tonight }: { api: Api; me: User; now: Date; active: number; tonight: Loaded<Tonight> }) {
  // Reads run once per mount, again when the day changes or the app comes
  // back. Once per mount the screen asks for a fresh Oura run; when one is
  // kept, the reads in readDeps run again. Old data stays until new data comes.
  const day = zonedToday(me.timezone, now);
  const [fresh, setFresh] = useState(0);
  const [refresh] = useState(() => oneRefresh(api));
  useEffect(() => {
    refresh(me, () => setFresh((n) => n + 1));
  }, [me.id]);
  const workouts = useLoad(() => api.workouts(me, new Date()), [active, ...readDeps("workouts", me.id, day, fresh)]);
  const last = useLoad(() => api.lastNight(me, new Date()), [active, ...readDeps("last", me.id, day, fresh)]);
  const nights = useLoad(() => api.recentNights(me, new Date()), [active, ...readDeps("nights", me.id, day, fresh)]);
  const logs = useLoad(() => api.restedLogs(me, new Date()), [active, ...readDeps("logs", me.id, day, fresh)]);
  const tz = me.timezone;
  const shown = tonight.data?.plan ?? tonight.data?.latest ?? null;
  const isTonight = tonight.data?.plan != null;
  // The need is the shown plan's, so every card agrees.
  const needHours = shown?.plan.sleep_need_hours ?? null;
  const change = isTonight ? bedChange(tonight.data?.plan ?? null, tonight.data?.previous ?? null, tz) : null;
  const times = skyTimes(shown, tz);
  const body = skyBody(hourIn(tz, now), times.wake, times.bed);
  const plan = isTonight && tonight.data?.plan ? adviceShown(tonight.data.plan.plan, me.settings) : null;
  const left = plan ? until(body.kind === "sun" ? plan.bedtime_target_utc : plan.wake_time_utc, now) : "passed";
  const p = usePalette();

  return (
    <ScrollView contentContainerStyle={s.page}>
      <View style={st.head}>
        <Eyebrow tone="footSub">
          {longDay(day)} · {clock(now.toISOString(), tz)}
        </Eyebrow>
        <H tone="foot" size={28}>
          {greeting(tz, now)}
          {me.display_name ? `, ${me.display_name}` : ""}
        </H>
        {left !== "passed" && (
          <View style={[st.headChip, { backgroundColor: p.card }]}>
            <Txt tone="sub" size={14}>
              {body.kind === "sun" ? "Bedtime in" : "Wake in"}{" "}
              <Txt tone="ink" size={14} bold>
                {left}
              </Txt>
            </Txt>
          </View>
        )}
      </View>
      <Hero tonight={tonight} plan={plan} now={now} tz={tz} body={body} labels={arcLabels(times, body.kind)}
        coach={last.loading ? null : coachLine(last.data?.main_sleep?.total_sleep_seconds ?? null, needHours, change)} />
      <DebtCard last={last} nights={nights} logs={logs} needHours={needHours} today={day} tz={tz} />
      <PickedCard tonight={tonight} settings={me.settings} />
      <TodayCard tonight={tonight} workouts={workouts} last={last} today={day} />
      <RestOfToday plan={plan} change={change} now={now} tz={tz} />
      <Txt tone="footSub" size={13} style={{ marginTop: 10 }}>
        Times are in {tz.replaceAll("_", " ")}.
      </Txt>
    </ScrollView>
  );
}

const STRIP_ICONS: Record<string, Icon> = {
  wake_daylight: SunIcon,
  coffee_by: CoffeeIcon,
  lunch_by: BowlIcon,
  caffeine_cutoff: CoffeeIcon,
  workout_cutoff: BoltIcon,
  wind_down_start: LeafIcon,
  bedtime_target: BedIcon,
};

// One icon per advice category (plans/recap-advice.md).
const CATEGORY_ICONS: Record<string, Icon> = {
  caffeine: CoffeeIcon,
  exercise: BoltIcon,
  nap: MoonIcon,
  light: SunIcon,
  meal: BowlIcon,
  alcohol: GlassIcon,
  screens: ScreenIcon,
  wind_down: LeafIcon,
};

// Last night's numbers, by nightStats' labels.
const STAT_ICONS: Record<string, Icon> = {
  asleep: MoonIcon,
  deep: BedIcon,
  REM: BedIcon,
  efficiency: LeafIcon,
  "lowest heart rate": HeartIcon,
  "sleep score": MoonIcon,
  readiness: BoltIcon,
};

// A code row keeps its own icon, joined advice or not (plans/advice-fixes.md).
function iconFor(plan: Plan, key: string): Icon | null {
  if (STRIP_ICONS[key]) return STRIP_ICONS[key];
  const advice = adviceAt(plan, key);
  return advice ? (CATEGORY_ICONS[advice.category] ?? null) : null;
}

// Skeleton stands in for a card's words while its read runs. No text.
function Skeleton({ height }: { height: number }) {
  const p = usePalette();
  return <View style={{ height, borderRadius: 14, backgroundColor: p.line, marginBottom: 12 }} />;
}

// Sky is web's .sky without svg: dots on the curve skyBody moves along, and
// the sun or moon. Decoration only: the arc labels and the hero say the same.
function Sky({ body }: { body: ReturnType<typeof skyBody> }) {
  const p = usePalette();
  const low = body.kind === "sun" && body.low;
  const at = { left: `${Number(body.left.toFixed(2))}%` as const, top: Number(body.top.toFixed(1)) };
  return (
    <View style={[st.sky, { backgroundColor: p.heroMid, borderBottomColor: p.horizon }]} accessibilityElementsHidden importantForAccessibility="no-hide-descendants">
      <View style={st.track}>
        {arcDots(24).map((d, i) => (
          <View key={i} style={[st.dot, { left: `${d.left}%`, top: d.top, backgroundColor: p.arc }]} />
        ))}
        {body.kind === "sun" ? (
          // The low sun's orange is decoration with no text, as on web (docs/project.md, Style).
          <View style={[st.sun, at, low ? { backgroundColor: "#FB923C", boxShadow: "0 0 44px 14px rgba(251,146,60,0.45)" } : null]} />
        ) : (
          <View style={[st.moon, at]}>
            <MoonIcon size={30} />
          </View>
        )}
      </View>
    </View>
  );
}

// Hero is the "Right now" card: the sky, what to do now and why, the Coach.
// Every word in it sits on heroMid, the coach box or a warning.
function Hero({ tonight, plan, now, tz, body, labels, coach }: {
  tonight: Loaded<Tonight>; plan: Plan | null; now: Date; tz: string;
  body: ReturnType<typeof skyBody>; labels: [string, string] | null; coach: string | null;
}) {
  const p = usePalette();
  const card = plan ? nowCard(plan, now) : null;
  const why = plan && card ? whyLines(plan, card.key, tz) : [];
  const warnings = tonight.data ? heroWarnings(tonight.data) : [];
  return (
    <View style={[st.hero, { backgroundColor: p.heroMid, borderColor: p.line }]}>
      <Sky body={body} />
      <View style={st.arcLabels}>
        {labels ? (
          <>
            <Txt tone="arcLabel" size={12}>{labels[0]}</Txt>
            <Txt tone="arcLabel" size={12}>{labels[1]}</Txt>
          </>
        ) : null}
      </View>
      <Txt tone="heroLabel" size={14} bold style={{ marginBottom: 4 }}>
        Right now · {clock(now.toISOString(), tz)}
      </Txt>
      {tonight.loading && <Skeleton height={120} />}
      {tonight.error != null && <Notice kind="error">{message(tonight.error)}</Notice>}
      {!tonight.loading && tonight.error == null && !card && (
        <>
          <Txt tone="heroInk" size={28} bold style={st.heroTitle}>
            {tonight.data?.latest ? "Tonight's plan is on its way" : "Your first plan is on its way"}
          </Txt>
          <Txt tone="arcLabel" size={17}>
            Plans are made each evening from your ring's data. Once Oura has synced a night or two, your plan shows up here.
          </Txt>
        </>
      )}
      {plan && card && (
        <>
          <Txt tone="heroInk" size={30} bold style={st.heroTitle}>
            {card.text}
          </Txt>
          <Txt tone="arcLabel" size={17}>
            {nowDetail(plan, card.key, now, tz)}
          </Txt>
          {why.length > 1 && (
            <Fold summary="Why now">
              <View style={{ gap: 4, marginBottom: 8 }}>
                {why.map((line, i) => (
                  <Txt key={i} tone="arcLabel">
                    {"• " + line}
                  </Txt>
                ))}
              </View>
            </Fold>
          )}
        </>
      )}
      {coach && (
        <View style={[st.coach, { backgroundColor: p.coachBg }]}>
          <Txt tone="coachLabel" size={12} bold style={st.caps}>
            Coach
          </Txt>
          <Txt tone="coach" size={16}>
            {coach}
          </Txt>
        </View>
      )}
      {warnings.length > 0 && (
        <View style={{ gap: 6, marginTop: 12 }}>
          {warnings.map((line) => (
            <View key={line} style={[st.warnLine, { backgroundColor: p.badBg }]}>
              <Text style={{ color: p.badInk, fontSize: 15, lineHeight: 21 }}>{line}</Text>
            </View>
          ))}
        </View>
      )}
    </View>
  );
}

// DebtCard is sleep debt over 14 nights and last night, with the rest of last
// night one tap away (A6).
function DebtCard({ last, nights, logs, needHours, today, tz }: {
  last: Loaded<NightDetail | null>; nights: Loaded<NightRow[]>; logs: Loaded<ManualLog[]>; needHours: number | null; today: string; tz: string;
}) {
  const debt = nights.data ? debtCard(nights.data, today, needHours) : null;
  const sl = last.data?.main_sleep ?? null;
  const span = sl ? `${clock(sl.start_at, tz)} to ${clock(sl.end_at, tz)}` : DASH;
  return (
    <Card>
      <View style={st.debtRow}>
        <View style={st.debtCell}>
          <Eyebrow>Sleep debt, last 14 nights</Eyebrow>
          {nights.loading ? <Skeleton height={20} /> : (
            <>
              <Txt size={34} bold>
                {debt?.debt ?? DASH}
              </Txt>
              <Txt tone="sub">
                <Txt tone={debt?.change.startsWith("+") ? "warn" : "sub"} bold={debt?.change.startsWith("+")}>
                  {debt?.change ?? DASH}
                </Txt>{" "}
                since yesterday {debt?.note ?? ""}
              </Txt>
            </>
          )}
        </View>
        <View style={st.debtCell}>
          <Eyebrow>Last night</Eyebrow>
          <Txt size={26} bold>
            {last.loading ? DASH : duration(sl?.total_sleep_seconds)}
          </Txt>
          <Txt tone="sub">
            {span} · need {needHours === null ? DASH : duration(needHours * 3600)}
          </Txt>
        </View>
      </View>
      {nights.error != null && <Notice kind="error">{message(nights.error)}</Notice>}
      {debt?.extra ? <Txt tone="sub">{debt.extra}</Txt> : null}
      <Fold summary="See the night">
        <NightDetails state={last} nights={nights} logs={logs} today={today} />
      </Fold>
    </Card>
  );
}

// PickedCard is how the times were picked: confidence, the plan's words, tips
// on older plans, and each reason with its source.
function PickedCard({ tonight, settings }: { tonight: Loaded<Tonight>; settings: Record<string, unknown> }) {
  const p = usePalette();
  const row = tonight.data?.plan ?? tonight.data?.latest ?? null;
  if (tonight.loading || tonight.error != null || !row) return null; // the hero shows loading, errors and "on its way"
  const plan = adviceShown(row.plan, settings); // older tips hide too when AI advice is off
  const isTonight = tonight.data?.plan != null;
  const text = row.explanation ?? plan.explanation;
  return (
    <Card>
      <View style={st.pickedTop}>
        <Eyebrow>{isTonight ? "How we picked these times" : `Latest plan, night of ${row.night}`}</Eyebrow>
        {row.confidence ? <Chip>{row.confidence[0].toUpperCase() + row.confidence.slice(1)} confidence</Chip> : null}
      </View>
      {text ? <Txt size={16} style={{ marginBottom: 10 }}>{text}</Txt> : null}
      {plan.reasons.length > 0 && (
        <View style={{ gap: 10, marginBottom: 12 }}>
          {plan.reasons.map((r, i) => (
            <View key={i} style={st.reason}>
              <View style={[st.src, { backgroundColor: p.chipBg }]}>
                <Txt tone="chip" size={11} bold style={{ textAlign: "center" }}>
                  {r.source === "your_nights" ? "Your nights" : r.source === "research" ? "Research" : "Rule"}
                </Txt>
              </View>
              <Txt style={{ flex: 1 }}>{r.text}</Txt>
            </View>
          ))}
        </View>
      )}
      {/* Tips are on older plans only: new ones carry advice, shown in the hero. */}
      {plan.tips?.length > 0 && (
        <View style={[st.tips, { backgroundColor: p.coachBg }]}>
          <Txt tone="coachLabel" size={14} bold style={{ marginBottom: 6 }}>
            Tips for you
          </Txt>
          <View style={{ gap: 6 }}>
            {plan.tips.map((t) => (
              <Txt key={t.finding_id + t.text} tone="coach">
                {"• " + t.text}
              </Txt>
            ))}
          </View>
        </View>
      )}
      {!isTonight && <Txt tone="sub">Tonight's plan is made this evening. These are from the night of {row.night}.</Txt>}
    </Card>
  );
}

const PILLS: [key: "coffee" | "workout", label: string, at: "caffeine_cutoff_utc" | "workout_cutoff_utc", bg: string, ink: string][] = [
  ["coffee", "Last coffee", "caffeine_cutoff_utc", "coffeeBg", "coffeeInk"],
  ["workout", "Hard workout done", "workout_cutoff_utc", "workBg", "workInk"],
];

// RestOfToday is tonight's plan on a noon-to-morning axis, then every step.
// The hour labels take the first 52 px; the axis and blocks sit right of them.
function RestOfToday({ plan, change, now, tz }: { plan: Plan | null; change: number | null; now: Date; tz: string }) {
  const p = usePalette();
  if (!plan) {
    return (
      <Card>
        <Eyebrow>Rest of today</Eyebrow>
        <Txt tone="sub">Tonight's plan is made this evening. Its times show here.</Txt>
      </Card>
    );
  }
  const d = dayline(plan, now, tz);
  const strip = dayStrip(plan, now);
  const chip = bedChip(change);
  const steps = (
    <View style={{ gap: 6, marginTop: 6 }} accessibilityLabel="Your day">
      {strip.map((it: StripItem) => {
        const bg = it.next ? p.btnBg : p.chipBg;
        const fg = it.next ? p.btnInk : it.passed ? p.chipInk : p.chipStrong;
        const StepIcon = iconFor(plan, it.key);
        return (
          <View key={it.key} style={[st.stripRow, { backgroundColor: bg }]}>
            <View style={{ width: 24 }}>{StepIcon ? <StepIcon size={16} color={fg} /> : null}</View>
            <Text style={{ width: 56, color: fg, fontSize: 15, fontWeight: "800", textDecorationLine: it.passed ? "line-through" : "none" }}>{it.hhmm}</Text>
            <Text style={{ flex: 1, color: fg, fontSize: 13, lineHeight: 17 }}>{it.label}</Text>
          </View>
        );
      })}
    </View>
  );
  return (
    <Card>
      <Eyebrow>Rest of today</Eyebrow>
      {d && (
        <View style={[st.dl, { height: d.height }]}>
          <View style={[st.axis, { backgroundColor: p.line }]} />
          {d.labels.map((l) => (
            <Txt key={l.text} tone="sub" size={12} style={{ ...st.dlLabel, top: l.top }}>
              {l.text}
            </Txt>
          ))}
          {PILLS.map(([key, label, at, bg, ink]) => {
            const pill = d[key];
            return pill ? (
              <View key={key} style={[st.block, st.pill, { top: pill.top, backgroundColor: p[bg] }]}>
                <Text style={[st.blockText, { color: p[ink] }]}>{label}</Text>
                <Text style={[st.blockText, { color: p[ink] }]}>{clock(plan[at], tz)}</Text>
              </View>
            ) : null;
          })}
          <View style={[st.block, st.wind, { top: d.wind.top, height: d.wind.height, backgroundColor: p.windBg }]}>
            <Text style={[st.blockText, { color: p.windInk }]}>Wind down</Text>
            <Text style={[st.blockText, { color: p.windInk }]}>{clock(plan.wind_down_start_utc, tz)}</Text>
          </View>
          {/* The in-bed block keeps web's fixed colours: #FFFFFF on #4338CA. */}
          <View style={[st.sleep, { top: d.sleep.top, height: d.sleep.height }]}>
            <View style={st.sleepRow}>
              <Text style={st.sleepName}>In bed</Text>
              <Text style={st.sleepTime}>{clock(plan.bedtime_target_utc, tz)}</Text>
            </View>
            {chip ? (
              <View style={st.sleepChip}>
                <Text style={st.sleepChipText}>{chip}</Text>
              </View>
            ) : null}
            <Text style={st.sleepNeed}>{duration(plan.sleep_need_hours * 3600)} of sleep</Text>
            <View style={st.sleepRow}>
              <Text style={st.sleepName}>Wake</Text>
              <Text style={st.sleepTime}>{clock(plan.wake_time_utc, tz)}</Text>
            </View>
          </View>
          {d.now >= 0 && (
            <View style={[st.now, { top: d.now }]}>
              <View style={[st.nowDot, { backgroundColor: p.ink, borderColor: p.card }]} />
              <View style={[st.nowLine, { backgroundColor: p.ink }]} />
              <View style={[st.nowTag, { backgroundColor: p.ink }]}>
                <Text style={{ color: p.card, fontSize: 12, fontWeight: "700" }}>Now {clock(now.toISOString(), tz)}</Text>
              </View>
            </View>
          )}
        </View>
      )}
      {/* Web opens the list when there is no timeline; the phone shows it then, unfolded. */}
      {d ? (
        <Fold summary="Every step today">{steps}</Fold>
      ) : (
        <>
          <Txt tone="label" bold>
            Every step today
          </Txt>
          {steps}
        </>
      )}
    </Card>
  );
}

function StatTile({ icon: StatIcon, label, value }: { icon: Icon | undefined; label: string; value: string }) {
  const p = usePalette();
  return (
    <View style={[st.stat, { backgroundColor: p.chipBg }]}>
      <View style={[st.statIcon, { backgroundColor: p.card }]}>{StatIcon ? <StatIcon size={18} /> : null}</View>
      <View style={{ flex: 1 }}>
        <Txt tone="chip" size={19} bold>
          {value}
        </Txt>
        <Txt tone="chipSub" size={12}>
          {label}
        </Txt>
      </View>
    </View>
  );
}

// FocusSections shows a card's code-made lines as plain text.
function FocusSections({ sections }: { sections: Section[] }) {
  const p = usePalette();
  return (
    <>
      {sections.map((sec, i) => (
        <View key={i} style={{ marginBottom: 14 }}>
          {sec.heading ? (
            <Txt tone="sub" size={14} bold style={{ marginBottom: 6 }}>
              {sec.heading}
            </Txt>
          ) : null}
          <View style={{ gap: 8 }}>
            {sec.lines.map((l, j) => (
              <View key={j} style={[st.focusLine, { backgroundColor: l.warn ? p.badBg : p.chipBg, borderLeftColor: l.warn ? p.warn : "transparent" }]}>
                <Text style={{ color: l.warn ? p.badInk : p.chipStrong, fontSize: 15, lineHeight: 21 }}>{l.text}</Text>
              </View>
            ))}
          </View>
        </View>
      ))}
    </>
  );
}

// TodayCard is what today did that can change tonight: workouts and naps, each
// against tonight's plan (plans/sleep-focus-page.md, Design 1).
function TodayCard({ tonight, workouts, last, today }: { tonight: Loaded<Tonight>; workouts: Loaded<Workout[]>; last: Loaded<NightDetail | null>; today: string }) {
  const p = usePalette();
  const anyError = tonight.error ?? workouts.error ?? last.error;
  const loading = tonight.loading || workouts.loading || last.loading;
  // A read that failed is not "none recorded": its section is left out, and the error shows.
  const sections = todayView(tonight.data?.plan?.plan ?? null, workouts.data ?? [], last.data?.naps ?? [], today).filter(
    (sec) => !(sec.heading === "Workouts" && workouts.error != null) && !(sec.heading === "Naps" && last.error != null),
  );
  return (
    <Card>
      <View style={s.row}>
        <BoltIcon size={14} color={p.sub} />
        <Eyebrow>Today</Eyebrow>
      </View>
      <H>Today, before bed</H>
      {anyError != null && <Notice kind="error">{message(anyError)}</Notice>}
      {loading ? <Skeleton height={120} /> : <FocusSections sections={sections} />}
    </Card>
  );
}

// NightDetails is last night in full: its numbers, bed and wake against the
// usual, and what was far from usual.
function NightDetails({ state, nights, logs, today }: { state: Loaded<NightDetail | null>; nights: Loaded<NightRow[]>; logs: Loaded<ManualLog[]>; today: string }) {
  const p = usePalette();
  const n = state.data;
  const sl = n?.main_sleep ?? null;
  const view = lastNightView(n, nights.data, logs.data, null, today);
  const readError = nights.error ?? logs.error;
  return (
    <View style={{ marginTop: 8 }}>
      {state.error != null && <Notice kind="error">{message(state.error)}</Notice>}
      {!state.loading && state.error == null && !sl && <Txt tone="sub">No sleep recorded for last night yet. It shows up after your ring syncs this morning.</Txt>}
      {n && sl && (
        <View style={st.stats}>
          {nightStats(n).map((x) => (
            <StatTile key={x.label} icon={STAT_ICONS[x.label]} label={x.label} value={x.value} />
          ))}
        </View>
      )}
      {view.schedule && (
        <View style={{ marginBottom: 14 }}>
          <Txt tone="sub" size={14} bold style={{ marginBottom: 6 }}>
            Bed and wake
          </Txt>
          <View style={[st.tr, { borderBottomColor: p.line }]}>
            {["", "Last night", "Usual", "Difference"].map((h) => (
              <Txt key={h} tone="sub" size={12} bold style={st.td}>
                {h}
              </Txt>
            ))}
          </View>
          {view.schedule.map((r) => (
            <View key={r.label} style={[st.tr, { borderBottomColor: p.line }]}>
              <Txt tone="sub" size={13} bold style={st.td}>
                {r.label}
              </Txt>
              <Txt size={14} style={st.td}>{r.last}</Txt>
              <Txt size={14} style={st.td}>{r.usual}</Txt>
              <Txt size={14} style={st.td}>{r.diff}</Txt>
            </View>
          ))}
        </View>
      )}
      {readError != null && <Notice kind="error">{message(readError)}</Notice>}
      <FocusSections sections={view.sections} />
    </View>
  );
}

const st = StyleSheet.create({
  head: { marginBottom: 16, gap: 4 },
  headChip: { alignSelf: "flex-start", borderRadius: 999, paddingHorizontal: 14, paddingVertical: 8 },
  hero: { borderRadius: 28, overflow: "hidden", paddingHorizontal: 20, paddingBottom: 20, marginBottom: 14, borderWidth: StyleSheet.hairlineWidth },
  sky: { height: 150, marginHorizontal: -20, overflow: "hidden", borderBottomWidth: 1 },
  track: { position: "absolute", left: 36, right: 36, top: 0, bottom: 0 },
  dot: { position: "absolute", width: 3, height: 3, borderRadius: 2, marginLeft: -1.5, marginTop: -1.5 },
  sun: { position: "absolute", width: 44, height: 44, marginLeft: -22, marginTop: -22, borderRadius: 22, backgroundColor: "#FDB813", boxShadow: "0 0 44px 14px rgba(253,184,19,0.5)" },
  moon: { position: "absolute", width: 40, height: 40, marginLeft: -20, marginTop: -20, alignItems: "center", justifyContent: "center" },
  arcLabels: { flexDirection: "row", justifyContent: "space-between", gap: 12, minHeight: 20, marginTop: 6, marginBottom: 10 },
  heroTitle: { lineHeight: 34, letterSpacing: -0.4, marginBottom: 6 },
  caps: { letterSpacing: 0.8, textTransform: "uppercase", marginBottom: 4 },
  coach: { borderRadius: 18, paddingHorizontal: 18, paddingVertical: 16, marginTop: 10 },
  warnLine: { borderRadius: 10, paddingHorizontal: 12, paddingVertical: 8 },
  debtRow: { flexDirection: "row", flexWrap: "wrap", columnGap: 32, rowGap: 14 },
  debtCell: { flexGrow: 1, flexBasis: 150 },
  pickedTop: { flexDirection: "row", flexWrap: "wrap", justifyContent: "space-between", alignItems: "center", gap: 8 },
  reason: { flexDirection: "row", alignItems: "flex-start", gap: 12 },
  src: { width: 96, borderRadius: 999, paddingVertical: 3, marginTop: 2 },
  tips: { borderRadius: 14, paddingHorizontal: 16, paddingVertical: 14, marginBottom: 12 },
  dl: { position: "relative", marginTop: 12, marginBottom: 16 },
  axis: { position: "absolute", left: 52, top: 0, bottom: 0, width: 2 },
  dlLabel: { position: "absolute", left: 0, width: 44 },
  block: { position: "absolute", left: 68, right: 0, flexDirection: "row", justifyContent: "space-between", alignItems: "center", gap: 8, paddingHorizontal: 14 },
  pill: { height: 38, borderRadius: 12 },
  wind: { borderTopLeftRadius: 12, borderTopRightRadius: 12 },
  blockText: { fontSize: 14, fontWeight: "700" },
  sleep: { position: "absolute", left: 68, right: 0, overflow: "hidden", paddingHorizontal: 14, paddingVertical: 10, borderBottomLeftRadius: 12, borderBottomRightRadius: 12, justifyContent: "space-between", gap: 4, backgroundColor: "#4338CA" },
  sleepRow: { flexDirection: "row", justifyContent: "space-between", alignItems: "baseline", gap: 8 },
  sleepName: { color: "#FFFFFF", fontWeight: "700", fontSize: 15 },
  sleepTime: { color: "#FFFFFF", fontWeight: "700", fontSize: 22 },
  // The chip is an outline, so its words still sit on #4338CA.
  sleepChip: { alignSelf: "flex-start", borderRadius: 999, borderWidth: 1, borderColor: "rgba(255,255,255,0.6)", paddingHorizontal: 10, paddingVertical: 3 },
  sleepChipText: { color: "#FFFFFF", fontSize: 12, fontWeight: "700" },
  sleepNeed: { color: "#FFFFFF", fontSize: 14 },
  now: { position: "absolute", left: 46, right: 0, height: 14, zIndex: 2, flexDirection: "row", alignItems: "center", gap: 8 },
  nowDot: { width: 14, height: 14, borderRadius: 7, borderWidth: 2 },
  nowLine: { flex: 1, height: 2 },
  nowTag: { borderRadius: 999, paddingHorizontal: 8, paddingVertical: 2 },
  stripRow: { flexDirection: "row", alignItems: "center", gap: 8, paddingHorizontal: 12, paddingVertical: 8, borderRadius: 14 },
  stats: { flexDirection: "row", flexWrap: "wrap", justifyContent: "space-between", rowGap: 10, marginBottom: 16 },
  stat: { width: "48.5%", flexDirection: "row", alignItems: "center", gap: 10, borderRadius: 14, padding: 12 },
  statIcon: { width: 38, height: 38, borderRadius: 12, alignItems: "center", justifyContent: "center" },
  focusLine: { borderRadius: 14, paddingHorizontal: 14, paddingVertical: 10, borderLeftWidth: 3 },
  tr: { flexDirection: "row", borderBottomWidth: 1, paddingVertical: 8 },
  td: { flex: 1, paddingHorizontal: 4 },
});
