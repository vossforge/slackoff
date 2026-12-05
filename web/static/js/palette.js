// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Quick search: one box that finds a page, a project, a task or a pull
// request and goes there. Opened with Cmd+K, Ctrl+K, "/" or its button.
import { h, icon, MAC } from "./dom.js";
import { state } from "./store.js";
import { shown } from "./own.js";
import { numberOf } from "./parts.js";

const MAX = 12;

function entries() {
  const s = state.snap, out = [];
  const page = (id, href, label) => { if (shown(id)) out.push({ kind: "Page", label, href }); };
  page("home", "#/", "Home");
  page("prs", "#/prs", "My pull requests");
  page("projects", "#/projects", "Projects");
  page("assistant", "#/assistant", "Assistant");
  page("errors", "#/errors", "Errors");
  page("settings", "#/settings/connections", "Settings · Connections");
  page("settings", "#/settings/scope", "Settings · What I work on");
  page("settings", "#/settings/behaviour", "Settings · How it works");
  page("settings", "#/settings/app", "Settings · App & account");
  if (shown("projects")) {
    for (const p of s.projects) out.push({ kind: "Project", label: p.name, href: "#/project/" + encodeURIComponent(p.id) });
    for (const t of s.tasks) out.push({ kind: "Task", code: t.key, label: t.title, href: "#/task/" + encodeURIComponent(t.key) });
  }
  if (shown("prs")) for (const p of s.pullRequests) out.push({ kind: "Pull request", code: p.number ? numberOf(p) : "", label: p.title, href: "#/changes/" + encodeURIComponent(p.id) });
  return out;
}

function matches(all, text) {
  const words = text.toLowerCase().split(/\s+/).filter(Boolean);
  return all.filter((e) => { const hay = ((e.code || "") + " " + e.label + " " + e.kind).toLowerCase(); return words.every((w) => hay.includes(w)); }).slice(0, MAX);
}

export function openPalette() {
  if (!state.snap || document.querySelector("dialog.palette")) return;
  const all = entries();
  let found = matches(all, ""), at = 0;
  const list = h("div", { class: "palette-list", role: "listbox", id: "palette-list" });
  const box = h("input", { type: "text", placeholder: "Go to a task, a pull request, a project or a page", "aria-label": "Search", role: "combobox", "aria-expanded": "true", "aria-controls": "palette-list", autocomplete: "off", spellcheck: "false" });
  const d = h("dialog", { class: "palette", "aria-label": "Search" }, box, list,
    h("p", { class: "palette-hint" }, h("kbd", {}, "↑"), h("kbd", {}, "↓"), " to move ", h("kbd", {}, "Enter"), " to open ", h("kbd", {}, "Esc"), " to close"));
  const go = (e) => { d.close(); location.hash = e.href; };
  const draw = () => {
    list.replaceChildren(...(found.length ? found.map((e, i) => h("button", { class: "palette-item", role: "option", "aria-selected": String(i === at), onclick: () => go(e), onmousemove: () => { if (at !== i) { at = i; draw(); } } },
      h("span", { class: "kind" }, e.kind), e.code ? h("span", { class: "code" }, e.code) : null, h("span", { class: "grow" }, e.label)))
      : [h("p", { class: "muted palette-none" }, "Nothing found.")]));
    list.querySelector('[aria-selected="true"]')?.scrollIntoView({ block: "nearest" });
  };
  box.addEventListener("input", () => { found = matches(all, box.value); at = 0; draw(); });
  box.addEventListener("keydown", (e) => {
    if (e.key === "ArrowDown" || e.key === "ArrowUp") { e.preventDefault(); if (found.length) { at = (at + (e.key === "ArrowDown" ? 1 : found.length - 1)) % found.length; draw(); } }
    else if (e.key === "Enter" && found[at]) { e.preventDefault(); go(found[at]); }
  });
  d.addEventListener("click", (e) => { if (e.target === d) d.close(); });
  d.addEventListener("close", () => d.remove());
  draw();
  document.body.append(d);
  d.showModal();
  box.focus();
}

/** The visible way in, for those who do not know the shortcut. */
export function searchButton() {
  return h("button", { class: "search-button", "aria-label": "Search", onclick: openPalette }, icon("search"), h("span", { class: "label" }, "Search"), h("kbd", {}, MAC ? "⌘K" : "Ctrl K"));
}

export function listenForPalette() {
  document.addEventListener("keydown", (e) => {
    const typing = /^(INPUT|TEXTAREA|SELECT)$/.test(document.activeElement?.tagName || "") || document.activeElement?.isContentEditable;
    if ((e.key === "k" && (e.metaKey || e.ctrlKey)) || (e.key === "/" && !typing && !e.metaKey && !e.ctrlKey && !e.altKey)) {
      if (!state.snap || state.flow || document.querySelector("dialog[open]")) return;
      e.preventDefault();
      openPalette();
    }
  });
}
