// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The tabs of Settings and the old addresses that lead to them. Nothing
// here touches the page, so it is tested by itself.

/** The tabs of Settings, in order: their address and their name. */
export const TABS = [
  ["connections", "Connections"],
  ["scope", "What I work on"],
  ["behaviour", "How it works"],
  ["app", "App & account"],
];

/** The address of a tab of Settings, and of one item on it to light. */
export function settingsHref(tab, at) {
  return "#/settings/" + tab + (at ? "?at=" + encodeURIComponent(at) : "");
}

/**
 * The address of the page where a piece of the assistant's work shows, by
 * the place the server names for it; "" for a place this page does not know.
 */
export function placeHref(p) {
  const id = encodeURIComponent(p?.id || "");
  switch (p?.kind) {
    case "task": return `#/task/${id}/chat`;
    case "changes": return "#/changes/" + id;
    case "review": return "#/review/" + id;
    case "prs": return "#/prs";
    case "colleagues": return "#/?at=colleagues";
    case "errors": return "#/errors";
    case "projects": return "#/projects";
    case "project": return "#/project/" + id;
    case "note": return `#/note/${encodeURIComponent(p.project || "")}/${id}`;
    case "assistant": return "#/assistant";
    case "knowledge": return "#/assistant?at=knowledge";
    case "learned": return "#/assistant?at=learned";
    case "app": return settingsHref("app");
    default: return "";
  }
}

/**
 * Where the line about the assistant leads: one link for each place an
 * agent works in now, in the order they started, each place once.
 */
export function workPlaces(agents) {
  const out = [];
  for (const g of agents || []) {
    const href = placeHref(g.place);
    if (href && !out.some((s) => s.href === href)) out.push({ href, name: g.place.name || g.task || g.text });
  }
  return out;
}

/**
 * The address an old one leads to now, or "" when it is current. Phones and
 * old links keep working: the System page and the picker are tabs of
 * Settings, and Settings alone opens its first tab.
 */
export function redirectOf(hash) {
  const [path, qs] = (hash || "").replace(/^#\/?/, "").split("?");
  const parts = path.split("/").filter(Boolean);
  const keep = qs ? "?" + qs : "";
  if (parts[0] === "system") return "#/settings/connections" + keep;
  if (parts[0] === "pick") return "#/settings/scope" + keep;
  if (parts[0] === "settings" && (parts.length === 1 || !TABS.some(([id]) => id === parts[1]))) return "#/settings/connections" + keep;
  return "";
}
