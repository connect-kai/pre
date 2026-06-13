# pre

A single-file, zero-dependency static blog engine. Your Markdown becomes plain
HTML — one monospace `<pre>` per page, no JavaScript, ~20 lines of inline CSS.
Terminal aesthetic, in the spirit of [pierre.computer](https://pierre.computer),
the [1MB Club](https://1mb.club), and the no-CSS club.

## Quick start

```
go install github.com/connect-kai/pre@latest   # install the `pre` binary
```

Or just run the single file from a clone:

```
go run render.go                      # build ./ into ./_site
go run render.go -watch -serve :8000  # dev: rebuild on save + serve
```

Then open http://localhost:8000.

## Authoring

```
index.md          ->  _site/index.html      (home page; put {{pages}} here)
notes/hello.md    ->  _site/notes/hello.html
```

- Link pages with plain Markdown: `[a note](notes/hello.md)` — the `.md` is
  rewritten to `.html`, and the URL becomes clickable (pierre style).
- `{{toc}}` expands to a table of contents from that page's headings.
- `{{pages}}` expands to a folder-grouped index of every page.
- `#` headings are upper-cased and underlined. Everything else — lists, `---`
  dividers, prose — passes through as literal text.

## Flags

| Command | Does |
|---|---|
| `go run render.go` | build once into `_site/` |
| `-o public` | output to a different dir |
| `-src docs` | build from a different source dir |
| `-serve :8000` | build, then serve |
| `-watch -serve :8000` | rebuild on save + serve |

## Why

A blog should outlive its framework. `pre` is one readable Go file with no
dependencies, and the output is HTML that renders in any browser, forever.

## License

MIT
