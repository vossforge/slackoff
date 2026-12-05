// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The search of the picker: plain words, in any order and any case, each
// found in the name or the owner. It imports nothing, so it is tested alone.

/** The words of a search, in lower case. */
export function words(query) {
  return String(query || "").toLowerCase().split(/[\s/]+/).filter(Boolean);
}

/** Whether every word is in the item's name or owner. An empty search finds all. */
export function matches(item, query) {
  const ws = words(query);
  if (!ws.length) return true;
  const hay = ((item.name || "") + " " + (item.owner || "")).toLowerCase();
  return ws.every((w) => hay.includes(w));
}

/**
 * The items found, by state: worked on, the others, hidden. Each group is
 * sorted by name; the hidden ones are only returned when they are shown.
 */
export function grouped(items, query, showHidden = false) {
  const out = { working: [], other: [], hidden: [] };
  for (const item of items || []) {
    if (!matches(item, query)) continue;
    const group = item.state === "working" ? out.working : item.state === "hidden" ? out.hidden : out.other;
    group.push(item);
  }
  const byName = (a, b) => (a.name || "").toLowerCase().localeCompare((b.name || "").toLowerCase());
  out.working.sort(byName);
  out.other.sort(byName);
  out.hidden.sort(byName);
  out.hiddenCount = out.hidden.length;
  if (!showHidden) out.hidden = [];
  return out;
}
