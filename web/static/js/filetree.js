// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// The changed files of a pull request as folders. Pure, so the grouping is
// tested on its own (web/testdata/filetree.mjs).

/** At or under this many files the list stays flat: a tree would only add rows. */
export const FLAT_UP_TO = 5;

/**
 * Groups files ({name, added, removed}) by folder. A folder is
 * {kind: "dir", name, path, files, dirs, count, added, removed}: name is what
 * its row shows, path the whole way from the top (a key that stays put), count
 * the changed files under it at any depth. A file is {kind: "file", name, path,
 * added, removed}. A folder that holds only one folder and no file of its own
 * is one row with the next ("src/app/ui"), as code hosts show it. The top is
 * a folder with no name; it is never a row of its own.
 */
export function fileTree(files) {
  const top = dir("", "");
  for (const f of files) {
    const parts = f.name.split("/").filter(Boolean);
    let at = top;
    for (const part of parts.slice(0, -1)) {
      const path = at.path ? at.path + "/" + part : part;
      let next = at.dirs.find((d) => d.path === path);
      if (!next) { next = dir(part, path); at.dirs.push(next); }
      at = next;
    }
    at.files.push({ kind: "file", name: parts.at(-1) || f.name, path: f.name, added: f.added || 0, removed: f.removed || 0 });
  }
  const finish = (d) => {
    d.dirs = d.dirs.map((c) => {
      // one folder in a folder and nothing else: one row
      while (!c.files.length && c.dirs.length === 1) {
        const only = c.dirs[0];
        c = { ...only, name: c.name + "/" + only.name };
      }
      return finish(c);
    });
    d.dirs.sort((a, b) => a.name.localeCompare(b.name));
    d.files.sort((a, b) => a.name.localeCompare(b.name));
    d.count = d.files.length + d.dirs.reduce((n, c) => n + c.count, 0);
    d.added = d.files.reduce((n, f) => n + f.added, 0) + d.dirs.reduce((n, c) => n + c.added, 0);
    d.removed = d.files.reduce((n, f) => n + f.removed, 0) + d.dirs.reduce((n, c) => n + c.removed, 0);
    return d;
  };
  return finish(top);
}

/** Whether a list of this many files is shown as a tree. */
export const asTree = (files) => files.length > FLAT_UP_TO && files.some((f) => f.name.includes("/"));

function dir(name, path) {
  return { kind: "dir", name, path, files: [], dirs: [], count: 0, added: 0, removed: 0 };
}
