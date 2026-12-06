// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// A popup always stands wholly in the window: it stays where it opens when it
// fits, lines up with its button's right edge when it would spill over the
// right, and is pushed in from the edge when neither fits. Its reactions wrap
// on a narrow window. Run by popupfit_test.go: node web/testdata/popupfit.mjs.

import { readFileSync } from "node:fs";
import { check, done } from "./page.mjs";

const { popupShift } = await import("../static/js/parts.js");

check(popupShift(100, 200, 140, 1440) === 0, "a popup that fits stays where it opens");
check(popupShift(1300, 250, 1330, 1440) === 1330 - 250 - 1300, "one spilling over the right lines up with its button's right edge");
check(popupShift(100, 250, 120, 390) === 0, "one that fits on a phone stays");
const dx = popupShift(300, 250, 320, 390);
check(300 + dx >= 8 && 300 + dx + 250 <= 382, "on a phone it is pushed in from both edges: " + dx);
check(popupShift(-40, 200, 100, 1024) + -40 === 8, "one spilling over the left is pushed in to the gutter");
check(popupShift(10, 400, 30, 320) + 10 === 8, "one wider than the window starts at the gutter");

const css = readFileSync(new URL("../static/app.css", import.meta.url), "utf8");
check(/\.popup\s*{[^}]*translate:\s*var\(--popup-shift/.test(css), "the popup moves by its measured shift");
check(/\.reactions\s*{[^}]*flex-wrap:\s*wrap/.test(css), "the reactions wrap on a narrow window");
done();
