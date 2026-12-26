// Small icons as text glyphs (no svg package). The text-style selector
// (U+FE0E) asks the phone for a plain glyph, not a colour emoji. Decoration
// only: every icon sits next to words that say the same thing.
import { Text } from "react-native";
import { usePalette } from "./common.tsx";

function Glyph({ ch, size = 18, color }: { ch: string; size?: number; color?: string }) {
  const p = usePalette();
  return (
    <Text accessible={false} style={{ fontSize: size, lineHeight: Math.round(size * 1.2), color: color ?? p.ink }}>
      {ch + "︎"}
    </Text>
  );
}

type P = { size?: number; color?: string };

export const MoonIcon = (p: P) => <Glyph ch="☾" {...p} />;
export const SunIcon = (p: P) => <Glyph ch="☀" {...p} />;
export const CoffeeIcon = (p: P) => <Glyph ch="☕" {...p} />;
export const BoltIcon = (p: P) => <Glyph ch="⚡" {...p} />;
export const LeafIcon = (p: P) => <Glyph ch="❦" {...p} />;
export const BedIcon = (p: P) => <Glyph ch="⏾" {...p} />;
export const HeartIcon = (p: P) => <Glyph ch="♥" {...p} />;
export const BowlIcon = (p: P) => <Glyph ch="◡" {...p} />;
export const GlassIcon = (p: P) => <Glyph ch="⊽" {...p} />;
export const ScreenIcon = (p: P) => <Glyph ch="▭" {...p} />;
export const GearIcon = (p: P) => <Glyph ch="⚙" {...p} />;
export const RingIcon = (p: P) => <Glyph ch="◯" {...p} />;
export const CalendarIcon = (p: P) => <Glyph ch="▦" {...p} />;
