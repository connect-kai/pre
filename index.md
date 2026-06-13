# Kai

STATUS: ONLINE
LOCATION: /dev/blog
BUILT BY: render.go (one Go file, no deps, no css*)

A terminal-style blog. The whole page is one monospace <pre>.
No JavaScript. The only css is ~20 inline lines for the font and dark mode.

---

## Writing

{{pages}}

---

## How it works

Write a .md file anywhere. Run `go run render.go`. Get an .html file.

 - Link pages with plain markdown: [a note](notes/hello.md) — the .md is
   rewritten to .html, and the url becomes clickable.
 - Drop {{toc}} on a line for a table of contents.
 - Drop {{pages}} on a line to list every page (above).
 - A line with just --- becomes a divider.

---

* one asterisk of a lie: ~20 inline css lines for the mono font + dark mode.
  no external stylesheet, no js. small enough for the 1mb club.
