// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// A question to the assistant about one line of a pull request. It goes to
// the pull request's conversation (or the review's) with the line quoted
// first, and the page puts the question and its answer back under the line
// by that quote. Nothing here touches the page: the tests read it as it is.

/** The first words of a question about a line; the same on the phones. */
export function lineHead(file, line, side) {
  return `> ${file}, ${side === "old" ? "removed line" : "line"} ${line}:`;
}

/** The whole message: the line quoted with its code, then the question. */
export function lineQuote(file, line, side, code, text) {
  return `${lineHead(file, line, side)} ${(code || "").trim().slice(0, 160)}\n${text}`;
}

/**
 * The questions asked about one line, oldest first, each with the
 * assistant's answer when it is there: the assistant's words between the
 * question and the next thing the owner said. `pending` are messages sent
 * and not read back yet.
 */
export function lineAsks(turns, pending, file, line, side) {
  const head = lineHead(file, line, side);
  const question = (text) => text.slice(text.indexOf("\n") + 1).trim();
  const out = [];
  (turns || []).forEach((t, i) => {
    if (t.role !== "owner" || !t.text?.startsWith(head)) return;
    const said = [];
    for (const next of turns.slice(i + 1)) {
      if (next.role === "owner") break;
      if (next.role === "assistant" && next.text) said.push(next.text);
    }
    out.push({ question: question(t.text), answer: said.join("\n\n"), time: t.time, waiting: !said.length });
  });
  for (const p of pending || []) {
    if (p.text?.startsWith(head)) out.push({ question: question(p.text), answer: "", waiting: true, sending: true });
  }
  return out;
}
