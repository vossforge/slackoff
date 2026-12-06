// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Small helpers for building the page without any library.

/** Create an element. attrs: class, on* handlers, data, and plain attributes. */
export function h(tag, attrs, ...children) {
  const el = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs || {})) {
    if (v === null || v === undefined || v === false) continue;
    if (k === "class") el.className = v;
    else if (k.startsWith("on")) el.addEventListener(k.slice(2), v);
    else if (k === "data") Object.assign(el.dataset, v);
    else if (k === "value") el.value = v;
    else if (v === true) el.setAttribute(k, "");
    else el.setAttribute(k, v);
  }
  append(el, children);
  return el;
}

function append(el, children) {
  for (const c of children) {
    if (c === null || c === undefined || c === false) continue;
    if (Array.isArray(c)) append(el, c);
    else el.append(c.nodeType ? c : document.createTextNode(String(c)));
  }
}

// Small line drawings, made for this app: where something came from.
const ICONS = {
  // a pull request: two branches that meet
  pr: ["M4 5.5v5", "M12 10.5V7a3 3 0 0 0-3-3H7.2", "M9 2 7 4l2 2"],
  // the sections of the app, for the phone's tab bar: a house, a board of columns, two sliders
  home: ["M2.6 7.6 8 2.9l5.4 4.7", "M4.1 6.6v6.5h7.8V6.6", "M6.8 13.1V9.6h2.4v3.5"],
  projects: ["M2.8 3h4.2v10H2.8Z", "M9 3h4.2v6.2H9Z"],
  sliders: ["M2.5 5h5.8", "M11.7 5h1.8", "M2.5 11h1.8", "M7.7 11h5.8"],
  // looking for something: a magnifying glass
  search: ["M7 2.8a4.2 4.2 0 1 0 0 8.4 4.2 4.2 0 0 0 0-8.4Z", "M10.2 10.2 13.4 13.4"],
  // a message in a chat
  chat: ["M4 2.5h8A1.5 1.5 0 0 1 13.5 4v5A1.5 1.5 0 0 1 12 10.5H7.5L4.5 13v-2.5H4A1.5 1.5 0 0 1 2.5 9V4A1.5 1.5 0 0 1 4 2.5Z", "M5.5 5.5h5", "M5.5 7.7h3"],
  // the assistant
  // a branch that lives only on this machine: a laptop
  local: ["M3.5 4h9v6h-9Z", "M2 12.2h12"],
  // a document: a sheet with a folded corner and two lines
  doc: ["M4.5 2.5h4.8l2.2 2.2v8.8h-7Z", "M9.3 2.5v2.2h2.2", "M6.3 8h3.4", "M6.3 10.3h3.4"],
  // a list of files: a folder, and a file (a sheet with a folded corner)
  folder: ["M2.2 4.2a1 1 0 0 1 1-1h3l1.4 1.5h5.2a1 1 0 0 1 1 1v6.3a1 1 0 0 1-1 1H3.2a1 1 0 0 1-1-1Z"],
  file: ["M4.2 2.2h5l2.6 2.6v9H4.2Z", "M9.2 2.2v2.6h2.6"],
  chev: ["M6.2 4.2 10 8l-3.8 3.8"], // turned down by the page when a folder is open
  // a new chat: an empty bubble with a plus
  newchat: ["M2.8 3.2h10.4v7.2H7.6l-3 2.6v-2.6H2.8Z", "M8 5.2v3.2", "M6.4 6.8h3.2"],
  // something new: a plus
  plus: ["M8 3.2v9.6", "M3.2 8h9.6"],
  // answering in one's own words
  reply: ["M6.5 4 3 7.5 6.5 11", "M3 7.5h6a4 4 0 0 1 4 4v.5"],
  // the Codex agent: a prompt in a hexagon
  // Gemini, the twins: two stars, drawn for this app
  gemini: ["M6.4 3.4 7.5 6.9 11 8 7.5 9.1 6.4 12.6 5.3 9.1 1.8 8 5.3 6.9Z", "M12.2 2.4l.55 1.65 1.65.55-1.65.55-.55 1.65-.55-1.65L10 4.6l1.65-.55Z"],
  codex: ["M8 1.6 13.5 4.8v6.4L8 14.4 2.5 11.2V4.8Z", "M6 6.4 7.7 8 6 9.6", "M8.9 9.9h1.4"],
  spark: ["M8 1.8 9.5 6.5 14.2 8 9.5 9.5 8 14.2 6.5 9.5 1.8 8 6.5 6.5Z"],
  // reading everything again
  refresh: ["M13 8a5 5 0 0 1-8.6 3.5", "M3 8a5 5 0 0 1 8.6-3.5", "M11.7 1.9v2.7H9", "M4.3 14.1v-2.7H7"],
  // the themes: the device's own, light, dark
  auto: ["M2.5 3.5h11v7h-11Z", "M6 13h4", "M8 10.5V13"],
  sun: ["M8 5.2a2.8 2.8 0 1 0 0 5.6 2.8 2.8 0 0 0 0-5.6Z", "M8 1.6V3", "M8 13v1.4", "M1.6 8H3", "M13 8h1.4", "M3.5 3.5l1 1", "M11.5 11.5l1 1", "M3.5 12.5l1-1", "M11.5 4.5l1-1"],
  // the way into something
  arrow: ["M3.2 8h9.4", "M8.6 4 12.6 8l-4 4"],
  // sending a message
  up: ["M8 13V3.6", "M3.8 7.6 8 3.4l4.2 4.2"],
  // something sent along with a message: a paper clip, a microphone, a screen that is being recorded
  clip: ["M10.8 5.2 6.3 9.7a1.4 1.4 0 0 0 2 2l4.6-4.6a2.6 2.6 0 0 0-3.7-3.7L4.4 8.2a3.9 3.9 0 0 0 5.5 5.5l3.4-3.4"],
  mic: ["M8 2.2a1.9 1.9 0 0 0-1.9 1.9v3.6a1.9 1.9 0 0 0 3.8 0V4.1A1.9 1.9 0 0 0 8 2.2Z", "M4.2 7.6a3.8 3.8 0 0 0 7.6 0", "M8 11.4v2.4"],
  screen: ["M2.5 3.5h11v7h-11Z", "M6 13h4", "M8 10.5V13"],
  // overnight
  moon: ["M12.9 9.7A5.3 5.3 0 0 1 6.3 3.1a5.3 5.3 0 1 0 6.6 6.6Z"],
};
const DOTS = { pr: [[4, 3.7], [4, 12.3], [12, 12.3]], sliders: [[10, 5], [6, 11]], screen: [[8, 7]] };
const SVG = "http://www.w3.org/2000/svg";

// The marks of the services an item comes from. They belong to their owners
// and are shown only to say "this is from there".
const MARKS = {
  // the Claude agent: a burst, drawn for this app
  claude: { box: 16, parts: [["#D97757", "M8 .4l.71 5.41 3.76-3.96-2.61 4.8 5.37-1-4.93 2.35 4.93 2.35-5.37-1 2.61 4.8-3.76-3.96L8 15.6l-.71-5.41-3.76 3.96 2.61-4.8-5.37 1L5.7 8 .77 5.65l5.37 1-2.61-4.8 3.76 3.96Z"]] },
  gitlab: { box: 24, parts: [["#E24329", "m23.6004 9.5927-.0337-.0862L20.3.9814a.851.851 0 0 0-.3362-.405.8748.8748 0 0 0-.9997.0539.8748.8748 0 0 0-.29.4399l-2.2055 6.748H7.5375l-2.2057-6.748a.8573.8573 0 0 0-.29-.4412.8748.8748 0 0 0-.9997-.0537.8585.8585 0 0 0-.3362.4049L.4332 9.5015l-.0325.0862a6.0657 6.0657 0 0 0 2.0119 7.0105l.0113.0087.03.0213 4.976 3.7264 2.462 1.8633 1.4995 1.1321a1.0085 1.0085 0 0 0 1.2197 0l1.4995-1.1321 2.4619-1.8633 5.006-3.7489.0125-.01a6.0682 6.0682 0 0 0 2.0094-7.003z"]] },
  github: { box: 16, parts: [["", "M8 0c4.42 0 8 3.58 8 8a8.013 8.013 0 0 1-5.45 7.59c-.4.08-.55-.17-.55-.38 0-.27.01-1.13.01-2.2 0-.75-.25-1.23-.54-1.48 1.78-.2 3.65-.88 3.65-3.95 0-.88-.31-1.59-.82-2.15.08-.2.36-1.02-.08-2.12 0 0-.67-.22-2.2.82-.64-.18-1.32-.27-2-.27-.68 0-1.36.09-2 .27-1.53-1.03-2.2-.82-2.2-.82-.44 1.1-.16 1.92-.08 2.12-.51.56-.82 1.28-.82 2.15 0 3.06 1.86 3.75 3.64 3.95-.23.2-.44.55-.51 1.07-.46.21-1.61.55-2.33-.66-.15-.24-.6-.83-1.23-.82-.67.01-.27.38.01.53.34.19.73.9.82 1.13.16.45.68 1.31 2.69.94 0 .67.01 1.3.01 1.49 0 .21-.15.45-.55.38A7.995 7.995 0 0 1 0 8c0-4.42 3.58-8 8-8Z"]] },
  slack: {
    box: 24, parts: [
      ["#E01E5A", "M5.042 15.165a2.528 2.528 0 0 1-2.52 2.523A2.528 2.528 0 0 1 0 15.165a2.527 2.527 0 0 1 2.522-2.52h2.52v2.52zM6.313 15.165a2.527 2.527 0 0 1 2.521-2.52 2.527 2.527 0 0 1 2.521 2.52v6.313A2.528 2.528 0 0 1 8.834 24a2.528 2.528 0 0 1-2.521-2.522v-6.313z"],
      ["#36C5F0", "M8.834 5.042a2.528 2.528 0 0 1-2.521-2.52A2.528 2.528 0 0 1 8.834 0a2.528 2.528 0 0 1 2.521 2.522v2.52H8.834zM8.834 6.313a2.528 2.528 0 0 1 2.521 2.521 2.528 2.528 0 0 1-2.521 2.521H2.522A2.528 2.528 0 0 1 0 8.834a2.528 2.528 0 0 1 2.522-2.521h6.312z"],
      ["#2EB67D", "M18.956 8.834a2.528 2.528 0 0 1 2.522-2.521A2.528 2.528 0 0 1 24 8.834a2.528 2.528 0 0 1-2.522 2.521h-2.522V8.834zM17.688 8.834a2.528 2.528 0 0 1-2.523 2.521 2.527 2.527 0 0 1-2.52-2.521V2.522A2.527 2.527 0 0 1 15.165 0a2.528 2.528 0 0 1 2.523 2.522v6.312z"],
      ["#ECB22E", "M15.165 18.956a2.528 2.528 0 0 1 2.523 2.522A2.528 2.528 0 0 1 15.165 24a2.527 2.527 0 0 1-2.52-2.522v-2.522h2.52zM15.165 17.688a2.527 2.527 0 0 1-2.52-2.523 2.526 2.526 0 0 1 2.52-2.52h6.313A2.527 2.527 0 0 1 24 15.165a2.528 2.528 0 0 1-2.522 2.523h-6.313z"],
    ],
  },
};

/** The mark of a service, in its own colours (or the text colour where it has none). */
export function mark(name, size = 16) {
  const m = MARKS[name], svg = document.createElementNS(SVG, "svg");
  for (const [k, v] of Object.entries({ viewBox: `0 0 ${m.box} ${m.box}`, width: String(size), height: String(size), "aria-hidden": "true" })) svg.setAttribute(k, v);
  svg.classList.add("icon", "mark");
  for (const [fill, d] of m.parts) { const p = document.createElementNS(SVG, "path"); p.setAttribute("d", d); p.setAttribute("fill", fill || "currentColor"); svg.append(p); }
  return svg;
}

export function icon(name) {
  const svg = document.createElementNS(SVG, "svg");
  for (const [k, v] of Object.entries({ viewBox: "0 0 16 16", width: "16", height: "16", fill: "none", stroke: "currentColor", "stroke-width": "1.4", "stroke-linecap": "round", "stroke-linejoin": "round", "aria-hidden": "true" })) svg.setAttribute(k, v);
  svg.classList.add("icon");
  for (const d of ICONS[name] || []) { const p = document.createElementNS(SVG, "path"); p.setAttribute("d", d); svg.append(p); }
  for (const [cx, cy] of DOTS[name] || []) { const c = document.createElementNS(SVG, "circle"); c.setAttribute("cx", cx); c.setAttribute("cy", cy); c.setAttribute("r", "1.7"); svg.append(c); }
  return svg;
}

export const MAC = /Mac|iPhone|iPad/.test(navigator.platform);

const UNITS = [["day", 86400], ["hour", 3600], ["min", 60]];

/** "5 min", "3 days": the distance between a time and now, in words. */
export function span(iso, now = Date.now()) {
  const s = Math.abs(now - new Date(iso).getTime()) / 1000;
  for (const [name, size] of UNITS) {
    if (s >= size) {
      const n = Math.floor(s / size);
      return n + " " + (name === "min" || n === 1 ? name : name + "s");
    }
  }
  return "a moment";
}

/**
 * Shows what a link landed on with a soft tint that fades in about 1.5 s.
 * The mark is put on the element drawn now, so a redraw never brings it back.
 */
export function flash(el) {
  if (!el) return;
  el.classList.remove("flash");
  void el.offsetWidth; // a second flash on the same element starts over
  el.classList.add("flash");
  el.addEventListener("animationend", () => el.classList.remove("flash"), { once: true });
}

export function ago(iso) {
  if (!iso) return "";
  const s = span(iso);
  if (s === "a moment") return "just now"; // also when the server's clock is a few seconds ahead of this device
  return new Date(iso).getTime() > Date.now() ? "in " + s : s + " ago";
}

export function day(iso) {
  return new Date(iso).toLocaleDateString(undefined, { day: "numeric", month: "short" });
}

/** "14:05" */
export function clock(iso) {
  return new Date(iso).toLocaleTimeString(undefined, { hour: "2-digit", minute: "2-digit" });
}

/** "Today", "Yesterday", or the date. */
export function dayName(iso) {
  const d = new Date(iso), start = (x) => new Date(x.getFullYear(), x.getMonth(), x.getDate()).getTime();
  const days = Math.round((start(new Date()) - start(d)) / 86400000);
  return days === 0 ? "Today" : days === 1 ? "Yesterday" : day(iso);
}

/** Only secure web links are ever rendered as links. */
export function link(href, text, attrs = {}) {
  if (typeof href !== "string" || !href.startsWith("https://")) return h("span", attrs, text);
  return h("a", { href, target: "_blank", rel: "noopener noreferrer", ...attrs }, text);
}

/** Render a small, safe subset of Markdown as elements (never as HTML text). */
export function md(text) {
  const root = h("div", { class: "md" });
  const lines = String(text || "").split("\n");
  let list = null, para = [];
  const flush = () => {
    if (para.length) root.append(h("p", {}, inline(para.join(" "))));
    para = [];
  };
  for (let i = 0; i < lines.length; i++) {
    const line = lines[i];
    const head = /^(#{1,4})\s+(.*)$/.exec(line);
    const item = /^\s*(?:[-*]|\d+\.)\s+(.*)$/.exec(line);
    if (head) {
      flush(); list = null;
      root.append(h("h" + Math.min(head[1].length + 2, 6), {}, inline(head[2])));
    } else if (item) {
      flush();
      const ordered = /^\s*\d+\./.test(line);
      if (!list || (list.tagName === "OL") !== ordered) root.append(list = h(ordered ? "ol" : "ul", {}));
      list.append(h("li", {}, inline(item[1])));
    } else if (/^\s*\|.*\|\s*$/.test(line)) {
      flush(); list = null;
      const rows = [];
      while (i < lines.length && /^\s*\|.*\|\s*$/.test(lines[i])) rows.push(lines[i++]);
      i--;
      const cells = (r) => r.trim().slice(1, -1).split("|").map((c) => c.trim());
      const body = rows.filter((r) => !/^\s*\|[\s:|-]+\|\s*$/.test(r));
      root.append(h("table", {}, body.map((r, n) => h("tr", {}, cells(r).map((c) => h(n === 0 ? "th" : "td", {}, inline(c)))))));
    } else if (!line.trim()) {
      flush(); list = null;
    } else {
      list = null;
      para.push(line.trim());
    }
  }
  flush();
  return root;
}

function inline(text) {
  const out = [];
  const re = /(\*\*([^*]+)\*\*|`([^`]+)`|\[([^\]]+)\]\((https:\/\/[^)\s]+)\))/g;
  let last = 0, m;
  while ((m = re.exec(text))) {
    if (m.index > last) out.push(text.slice(last, m.index));
    if (m[2]) out.push(h("strong", {}, m[2]));
    else if (m[3]) out.push(h("code", {}, m[3]));
    else out.push(link(m[5], m[4]));
    last = re.lastIndex;
  }
  if (last < text.length) out.push(text.slice(last));
  return out;
}

/** The first paragraph of an answer, and the rest. */
export function firstParagraph(text) {
  const i = String(text).indexOf("\n\n");
  return i < 0 ? [text, ""] : [text.slice(0, i), text.slice(i + 2)];
}
