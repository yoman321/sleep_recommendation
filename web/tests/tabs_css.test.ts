// G2 (plans/phone-section-tabs.md): the tab bar's CSS. 44 px targets, the
// iPhone safe areas, a screen-tall shell that never scrolls, and a flex chain
// that hands each panel a bounded height so it scrolls inside itself.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { WEB, last, px, squash } from "./css_rules.ts";

const HTML = readFileSync(join(WEB, "index.html"), "utf8");
const SHELL = ".shell:has(.dash-tabbed)";
const CONTENT = ".shell:has(.dash-tabbed) .content";
const BANNER = ".shell:has(.dash-tabbed) .banner-wrap";

test("G2 the viewport draws edge to edge", () => {
  const meta = HTML.match(/<meta\s+name="viewport"\s+content="([^"]*)"/);
  assert.ok(meta, "viewport meta");
  assert.match(meta[1], /viewport-fit=cover/);
});

test("G2 tab buttons are at least 44 x 44 px, five fit in 360 px", () => {
  assert.ok(px(last(".tab", "min-height")) >= 44, `min-height ${last(".tab", "min-height")}`);
  assert.ok(px(last(".tab", "min-width")) >= 44, `min-width ${last(".tab", "min-width")}`);
  assert.equal(squash(last(".tabbar", "grid-template-columns")), "repeat(5,minmax(0,1fr))");
  const pl = px(last(".tabbar", "padding-left"));
  const pr = px(last(".tabbar", "padding-right"));
  const gap = px(last(".tabbar", "column-gap"));
  const col = (360 - pl - pr - 4 * gap) / 5;
  assert.ok(col >= 44, `column at 360 px is ${col}`);
});

test("G2 safe areas: bottom bar, top bar, left and right", () => {
  assert.match(last(".tabbar", "padding-bottom") ?? "", /env\(safe-area-inset-bottom\)/);
  assert.match(last(".topbar", "padding-top") ?? "", /env\(safe-area-inset-top\)/);
  assert.match(last("body", "padding-left") ?? "", /env\(safe-area-inset-left\)/);
  assert.match(last("body", "padding-right") ?? "", /env\(safe-area-inset-right\)/);
});

test("G2 the shell is one screen tall and hides overflow; panels scroll", () => {
  assert.equal(last(SHELL, "display"), "flex");
  assert.equal(last(SHELL, "flex-direction"), "column");
  assert.equal(last(SHELL, "height"), "100dvh");
  assert.equal(last(SHELL, "overflow"), "hidden");
  assert.equal(last("body:has(.dash-tabbed)", "min-height"), "0");
  assert.equal(last(".tab-panel", "flex"), "1");
  assert.equal(last(".tab-panel", "overflow-y"), "auto");
  assert.equal(last(".tab-panel", "min-height"), "0");
});

test("G2 the flex chain from .content to the panel, full width", () => {
  for (const sel of [CONTENT, ".dash-tabbed"]) {
    assert.equal(last(sel, "flex"), "1", `${sel} flex`);
    assert.equal(last(sel, "min-height"), "0", `${sel} min-height`);
    assert.equal(last(sel, "display"), "flex", `${sel} display`);
    assert.equal(last(sel, "flex-direction"), "column", `${sel} flex-direction`);
  }
  assert.equal(last(CONTENT, "width"), "100%");
  assert.equal(last(BANNER, "width"), "100%");
});
