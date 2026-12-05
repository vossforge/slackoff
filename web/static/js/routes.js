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
