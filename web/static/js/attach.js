// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// What the owner sends along with a message: a picture, a voice message, a
// video or a recording of the screen. A file goes to the app on this machine
// as soon as it is chosen, so the owner sees what the assistant will get
// (the words of a voice message, the pictures of a video) before sending.
import { h, icon } from "./dom.js";
import { state, changed, notice, isOwn } from "./store.js";

const MAX = 500 << 20; // the largest file the app takes, a video
const KINDS = "image/png,image/jpeg,image/gif,image/webp,audio/*,video/*,.xlsx,.xlsm,.ods,.xls,.csv,.tsv";
const TABLE = /\.(xlsx|xlsm|ods|xls|csv|tsv)$/i;

state.attached = {};    // conversation -> what waits to be sent with the next message
state.recording = null; // { conv, what, stop } while the microphone or the screen is recorded

const ability = (id) => (state.snap?.capabilities || []).find((c) => c.id === id);
/** Whether files can be sent here at all: with one's own data, and when the app has a place for them. */
export const canAttach = () => isOwn() && !!ability("voice");

const list = (conv) => (state.attached[conv] ||= []);
const address = (id) => "api/attachment?id=" + encodeURIComponent(id);
const length = (s) => s ? `${Math.floor(s / 60)}:${String(s % 60).padStart(2, "0")}` : "";

/** Send one file to the app and show it above the message box while it is prepared. */
export async function attachFile(conv, file) {
  if (file.size > MAX) return notice("This file is larger than 500 MB", "error");
  const item = { busy: true, name: file.name || "", kind: TABLE.test(file.name || "") ? "table" : file.type.startsWith("image/") ? "picture" : file.type.startsWith("audio/") ? "voice" : "video" };
  list(conv).push(item);
  changed();
  const drop = (why) => { state.attached[conv] = list(conv).filter((x) => x !== item); notice(why, "error"); changed(); };
  try {
    const res = await fetch("api/attachment", { method: "POST", body: file, headers: { "Content-Type": "application/octet-stream", Accept: "application/json",
      "X-File-Name": encodeURIComponent(file.name || "").slice(0, 200), "X-Conversation": encodeURIComponent(conv) } });
    const answer = await res.json().catch(() => ({}));
    if (!res.ok || !answer.file) return drop(answer.message || "The file was not taken");
    if (!list(conv).includes(item)) return forget(answer.file.id); // taken away while it was prepared
    Object.assign(item, answer.file, { busy: false });
    changed();
  } catch {
    drop("No connection to the server; the file was not sent");
  }
}

function forget(id) {
  if (id) fetch(address(id), { method: "DELETE" }).catch(() => {});
}

function remove(conv, item) {
  state.attached[conv] = list(conv).filter((x) => x !== item);
  forget(item.id);
  changed();
}

/** What goes with the message being sent: the names of the files, or null while one is still being prepared. */
export function takeAttached(conv) {
  const items = list(conv);
  if (items.some((x) => x.busy)) { notice("A file is still being prepared; send when it is ready", "error"); return null; }
  state.attached[conv] = [];
  return items;
}

/** Put back what was taken, when the message was refused. */
export function giveBack(conv, items) {
  state.attached[conv] = [...items, ...list(conv)];
  changed();
}

/** Record the microphone or the screen until the owner stops; the recording is attached like a chosen file. */
async function record(conv, what) {
  if (state.recording) return;
  const devices = navigator.mediaDevices;
  if (!devices || !window.MediaRecorder || (what === "screen" && !devices.getDisplayMedia)) {
    return notice(what === "screen" ? "This browser cannot record the screen; attach a video file instead" : "This browser cannot record here; attach a sound file instead", "error");
  }
  let stream;
  try {
    stream = what === "screen" ? await devices.getDisplayMedia({ video: true, audio: true }) : await devices.getUserMedia({ audio: true });
  } catch {
    return notice(what === "screen" ? "The screen was not shared, so nothing was recorded" : "The microphone is not allowed for this page, so nothing was recorded", "error");
  }
  const recorder = new MediaRecorder(stream), parts = [];
  recorder.ondataavailable = (e) => { if (e.data.size) parts.push(e.data); };
  recorder.onstop = () => {
    stream.getTracks().forEach((t) => t.stop());
    state.recording = null;
    changed();
    const type = recorder.mimeType || (what === "screen" ? "video/webm" : "audio/webm");
    if (parts.length) attachFile(conv, new File(parts, what === "screen" ? "Screen recording" : "", { type }));
  };
  const stop = () => { if (recorder.state !== "inactive") recorder.stop(); };
  stream.getTracks().forEach((t) => t.addEventListener("ended", stop)); // the browser's own "stop sharing"
  state.recording = { conv, what, stop };
  recorder.start();
  changed();
}

/** The buttons beside the message box: attach a file, record a voice message, record the screen. */
export function attachTools(conv) {
  if (!canAttach()) return null;
  const rec = state.recording;
  if (rec?.conv === conv) {
    return h("button", { class: "recording", onclick: rec.stop }, h("span", { class: "dot" }), rec.what === "screen" ? "Stop recording the screen" : "Stop and attach");
  }
  const chosen = (e) => { for (const f of e.target.files) attachFile(conv, f); e.target.value = ""; };
  const need = (id, run) => () => { const c = ability(id); if (c?.state === "ready") run(); else notice(c?.text || "This is not possible here", "error"); };
  return [
    h("label", { class: "icon-button round file", title: "Attach a picture, a sound file, a video or a spreadsheet" }, icon("clip"),
      h("input", { type: "file", class: "out-of-sight", "aria-label": "Attach a picture, a sound file, a video or a spreadsheet", accept: KINDS, multiple: true, onchange: chosen })),
    h("button", { class: "icon-button round", title: "Record a voice message", "aria-label": "Record a voice message", disabled: !!rec, onclick: need("voice", () => record(conv, "voice")) }, icon("mic")),
    navigator.mediaDevices?.getDisplayMedia ? h("button", { class: "icon-button round", title: "Record the screen", "aria-label": "Record the screen", disabled: !!rec, onclick: need("video", () => record(conv, "screen")) }, icon("screen")) : null,
  ];
}

/** Files pasted or dropped into the message box are attached. */
export function takeFiles(conv, e) {
  const files = [...(e.clipboardData || e.dataTransfer)?.files || []].filter((f) => /^(image|audio|video)\//.test(f.type));
  if (!files.length || !canAttach()) return;
  e.preventDefault();
  files.forEach((f) => attachFile(conv, f));
}

/** What waits to be sent, above the message box: each with a way to take it back. */
export function attachedRow(conv) {
  const items = list(conv);
  if (!items.length) return null;
  return h("div", { class: "attached" }, items.map((x) => h("div", { class: "chip" + (x.busy ? " busy" : "") },
    x.busy ? h("span", { class: "muted" }, x.kind === "picture" ? "Sending the picture…" : x.kind === "voice" ? "Turning the recording into text…" : x.kind === "table" ? "Reading the spreadsheet…" : "Preparing the video…")
      : x.kind === "picture" ? h("img", { src: address(x.id), alt: x.name || "The attached picture" })
        : h("span", {}, h("strong", {}, x.kind === "voice" ? "Voice message" : x.name || (x.kind === "table" ? "Spreadsheet" : "Video")), " ", h("span", { class: "muted" }, length(x.seconds),
          x.kind === "video" ? ` · ${x.stills} ${x.stills === 1 ? "picture" : "pictures"} for the assistant` : ""),
        x.text ? h("span", { class: "heard" }, "“" + x.text + "”") : x.kind === "video" ? h("span", { class: "heard muted" }, ability("voice")?.state === "ready" ? "No words were heard in it." : "Its sound is not turned into text on this machine yet.") : null),
    h("button", { class: "quiet", title: "Do not send this", "aria-label": "Do not send this", onclick: () => remove(conv, x) }, "✕"))));
}

/** What was sent with a message, in the conversation: pictures to look at, recordings to play, and their words. */
export function sentFiles(files) {
  if (!files?.length) return null;
  return h("div", { class: "sent-files" }, files.map((f) =>
    f.kind === "picture" ? h("a", { href: address(f.id), target: "_blank", rel: "noopener" }, h("img", { src: address(f.id), alt: f.name || "A picture you sent", loading: "lazy" }))
      : f.kind === "table" ? h("a", { href: address(f.id), target: "_blank", rel: "noopener" }, f.name || "Spreadsheet")
      : h("div", { class: "sent-recording" },
        h(f.kind === "voice" ? "audio" : "video", { src: address(f.id), controls: true, preload: f.kind === "voice" ? "none" : "metadata" }),
        f.text ? h("p", { class: "heard" }, "“" + f.text + "”") : null)));
}
