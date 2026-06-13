// render.go — a single-file, zero-dependency static blog engine.
//
// Aesthetic: terminal / teletype, in the spirit of pierre.computer.
// The whole page is one <pre><code> block in a monospace font. There is no
// external CSS and no JavaScript — only a ~30-line inline <style> for the font
// and automatic light/dark mode. The Markdown source passes through almost
// verbatim; the engine only does four things:
//
//   - Links: [text](foo.md) keeps its literal look, but the URL becomes a real
//     <a> and an in-site *.md target is rewritten to *.html.
//   - Headings (# .. ######) are upper-cased, underlined, and given an anchor id
//     so the TOC can link to them. Everything else (including "---" divider
//     lines) passes through as literal text.
//   - {{toc}}   expands to a table of contents built from this page's headings.
//   - {{pages}} expands to a folder-grouped index of every page on the site.
//
// Everything else — lists written as " - item", "~~~" dividers, code, prose —
// is shown exactly as you typed it, because in a monospace <pre> it already
// looks right.
//
// Usage:
//
//	go run render.go                    # render ./ into ./_site once
//	go run render.go -o public          # render into ./public
//	go run render.go -src docs          # render a different source dir
//	go run render.go -serve :8000       # render, then serve _site on :8000
//	go run render.go -watch -serve :8000  # dev mode: rebuild on save + serve
//
// Authoring model:
//
//	index.md          -> _site/index.html      (your home page; drop {{pages}} in it)
//	notes/hello.md    -> _site/notes/hello.html
//
// That's the whole framework.
package main

import (
	"flag"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

func main() {
	src := flag.String("src", ".", "source directory containing .md files")
	out := flag.String("o", "_site", "output directory for generated .html")
	serve := flag.String("serve", "", "serve the output dir on this address, e.g. :8000")
	watch := flag.Bool("watch", false, "rebuild whenever a source file changes")
	flag.Parse()

	if err := build(*src, *out, !*watch); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	// Serve in the background so watch (or a plain serve) can hold the foreground.
	if *serve != "" {
		fs := http.FileServer(http.Dir(*out))
		fmt.Printf("serving %s on http://localhost%s\n", *out, *serve)
		go func() {
			if err := http.ListenAndServe(*serve, fs); err != nil {
				fmt.Fprintln(os.Stderr, "serve:", err)
				os.Exit(1)
			}
		}()
	}

	switch {
	case *watch:
		watchLoop(*src, *out)
	case *serve != "":
		select {} // serving only: block forever
	}
}

// build renders every page once. When verbose, it logs each output path.
func build(src, out string, verbose bool) error {
	pages, err := collect(src)
	if err != nil {
		return fmt.Errorf("scan: %w", err)
	}
	if len(pages) == 0 {
		return fmt.Errorf("no .md files found under %s", src)
	}
	for _, p := range pages {
		if err := p.write(out, pages); err != nil {
			return fmt.Errorf("render %s: %w", p.Rel, err)
		}
		if verbose {
			fmt.Println("rendered", filepath.Join(out, p.HTMLRel))
		}
	}
	fmt.Printf("built %d page(s) -> %s\n", len(pages), out)
	return nil
}

// watchLoop polls the source tree and rebuilds when a .md file is added,
// removed, or modified. Polling keeps the engine dependency-free.
func watchLoop(src, out string) {
	fmt.Println("watching", src, "for changes (ctrl-c to stop)")
	prev := snapshot(src)
	for {
		time.Sleep(500 * time.Millisecond)
		cur := snapshot(src)
		if !sameSnapshot(prev, cur) {
			prev = cur
			if err := build(src, out, false); err != nil {
				fmt.Fprintln(os.Stderr, err) // keep watching despite errors
			}
		}
	}
}

// snapshot maps each .md file under root to its modification time.
func snapshot(root string) map[string]time.Time {
	m := map[string]time.Time{}
	filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if info.IsDir() {
			name := info.Name()
			if path != root && (name == "_site" || strings.HasPrefix(name, ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(strings.ToLower(path), ".md") {
			m[path] = info.ModTime()
		}
		return nil
	})
	return m
}

func sameSnapshot(a, b map[string]time.Time) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if w, ok := b[k]; !ok || !v.Equal(w) {
			return false
		}
	}
	return true
}

// style is the entire stylesheet: a monospace font and automatic dark mode.
// No external file, no JS. Adapted from pierre.computer.
const style = `<style type="text/css">
	:root { color-scheme: light dark; }
	body {
		background-color: #f7f7f8;
		color: #111;
		font-family: ui-monospace, 'SF Mono', Menlo, Monaco, Consolas, 'Liberation Mono', monospace;
		font-size: 13px;
		line-height: 20px;
		padding: 30px;
		margin: 0;
	}
	pre, code { font-family: inherit; font-size: inherit; line-height: inherit; }
	pre { white-space: pre-wrap; overflow-wrap: anywhere; margin: 0; }
	.h { text-decoration: underline; }
	@media (prefers-color-scheme: dark) {
		body { background-color: #070708; color: #f7f7f8; }
	}
	@media (min-width: 640px) { body { padding: 40px; } }
</style>`

// ---------------------------------------------------------------------------
// Page model
// ---------------------------------------------------------------------------

// Page is one source .md file and everything derived from it.
type Page struct {
	Src      string    // absolute source path
	Rel      string    // path relative to src root, e.g. "notes/hello.md"
	HTMLRel  string    // output path relative to out root, e.g. "notes/hello.html"
	Title    string    // first H1, or a title derived from the filename
	Body     string    // raw markdown
	Headings []Heading // collected during render, used for the TOC
}

// Heading is one heading line, used to build the per-page table of contents.
type Heading struct {
	Level int
	Text  string
	ID    string
}

// collect walks root and loads every .md file into a Page.
func collect(root string) ([]Page, error) {
	var pages []Page
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			name := info.Name()
			if path != root && (name == "_site" || strings.HasPrefix(name, ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(strings.ToLower(path), ".md") {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		body := string(data)
		pages = append(pages, Page{
			Src:     path,
			Rel:     filepath.ToSlash(rel),
			HTMLRel: filepath.ToSlash(strings.TrimSuffix(rel, filepath.Ext(rel)) + ".html"),
			Title:   deriveTitle(body, rel),
			Body:    body,
		})
		return nil
	})
	sort.Slice(pages, func(i, j int) bool { return pages[i].Rel < pages[j].Rel })
	return pages, err
}

// deriveTitle returns the first # heading, else a title-cased filename.
func deriveTitle(body, rel string) string {
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(line, "# ") {
			return strings.TrimSpace(line[2:])
		}
	}
	base := strings.TrimSuffix(filepath.Base(rel), filepath.Ext(rel))
	base = strings.ReplaceAll(base, "-", " ")
	base = strings.ReplaceAll(base, "_", " ")
	if base == "index" {
		base = "Home"
	}
	return strings.Title(base)
}

// write renders this page to disk inside out.
func (p *Page) write(out string, all []Page) error {
	body, headings := renderTerminal(p.Body)
	p.Headings = headings

	body = strings.ReplaceAll(body, tocMarker, renderTOC(headings))
	body = strings.ReplaceAll(body, pagesMarker, renderPages(all, p))

	// "← home" backlink on every page except the home page itself.
	if p.HTMLRel != "index.html" {
		home := relTo(p.HTMLRel, "index.html")
		body = `<a href="` + escapeAttr(home) + `">&larr; home</a>` + "\n\n" + body
	}

	doc := "<!doctype html>\n<html lang=\"en\">\n<head>\n<meta charset=\"UTF-8\">\n" +
		"<meta name=\"viewport\" content=\"width=device-width, initial-scale=1.0\">\n" +
		"<title>" + escapeHTML(p.Title) + "</title>\n" + style + "\n</head>\n<body>\n" +
		`<pre style="margin: 0;"><code>` + body + "</code></pre>\n</body>\n</html>\n"

	dst := filepath.Join(out, filepath.FromSlash(p.HTMLRel))
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	return os.WriteFile(dst, []byte(doc), 0o644)
}

// ---------------------------------------------------------------------------
// Markdown -> terminal-style HTML
// ---------------------------------------------------------------------------

const (
	tocToken    = "{{toc}}"
	pagesToken  = "{{pages}}"
	tocMarker   = "\x00TOC\x00"
	pagesMarker = "\x00PAGES\x00"
)

// renderTerminal converts markdown to text-inside-a-<pre>, returning the body
// and the headings it found. Output is plain text plus inline <a> tags only —
// it is meant to live inside a single <pre><code>.
func renderTerminal(md string) (string, []Heading) {
	md = strings.ReplaceAll(md, "\r\n", "\n")
	var out []string
	var headings []Heading
	seen := map[string]int{} // de-duplicates heading anchors

	for _, line := range strings.Split(md, "\n") {
		trimmed := strings.TrimSpace(line)
		switch {
		case trimmed == tocToken:
			out = append(out, tocMarker)

		case trimmed == pagesToken:
			out = append(out, pagesMarker)

		case strings.HasPrefix(line, "```"): // drop code-fence markers; keep contents
			continue

		case isHeading(line):
			level, text := parseHeading(line)
			id := anchor(text, seen)
			headings = append(headings, Heading{Level: level, Text: text, ID: id})
			out = append(out, `<a id="`+id+`" class="h">`+escapeHTML(strings.ToUpper(text))+`</a>`)

		default:
			out = append(out, linkify(line))
		}
	}
	return strings.Join(out, "\n"), headings
}

func isHeading(line string) bool {
	n := 0
	for n < len(line) && line[n] == '#' {
		n++
	}
	return n >= 1 && n <= 6 && n < len(line) && line[n] == ' '
}

func parseHeading(line string) (int, string) {
	n := 0
	for n < len(line) && line[n] == '#' {
		n++
	}
	return n, strings.TrimSpace(line[n:])
}

// linkify HTML-escapes a line and turns [text](url) into [text](<a>url</a>):
// the brackets and label stay literal, only the URL becomes clickable — the
// pierre.computer convention. In-site *.md targets are rewritten to *.html.
func linkify(line string) string {
	var b strings.Builder
	i := 0
	for i < len(line) {
		if line[i] == '[' {
			if text, url, n, ok := parseLink(line[i:]); ok {
				href := rewriteHref(url)
				b.WriteString("[" + escapeHTML(text) + "](")
				b.WriteString(`<a href="` + escapeAttr(href) + `">` + escapeHTML(href) + "</a>)")
				i += n
				continue
			}
		}
		writeByteEscaped(&b, line[i])
		i++
	}
	return b.String()
}

// parseLink parses a leading "[text](url)" and returns text, url, bytes consumed.
func parseLink(s string) (text, url string, n int, ok bool) {
	if len(s) == 0 || s[0] != '[' {
		return
	}
	close := strings.IndexByte(s, ']')
	if close < 0 || close+1 >= len(s) || s[close+1] != '(' {
		return
	}
	open := close + 1
	end := strings.IndexByte(s[open:], ')')
	if end < 0 {
		return
	}
	end += open
	return s[1:close], strings.TrimSpace(s[open+1 : end]), end + 1, true
}

// rewriteHref turns in-site links to *.md into *.html, leaving URLs untouched.
func rewriteHref(href string) string {
	if strings.Contains(href, "://") || strings.HasPrefix(href, "#") || strings.HasPrefix(href, "mailto:") {
		return href
	}
	if strings.HasSuffix(strings.ToLower(href), ".md") {
		return href[:len(href)-3] + ".html"
	}
	return href
}

// ---------------------------------------------------------------------------
// Tokens: {{toc}} and {{pages}}
// ---------------------------------------------------------------------------

// renderTOC builds a plaintext contents list from headings (levels 2..6).
// Following pierre's convention, the clickable part is the #anchor.
func renderTOC(hs []Heading) string {
	var lines []string
	for _, h := range hs {
		if h.Level < 2 {
			continue
		}
		indent := strings.Repeat("   ", h.Level-2)
		anchor := "#" + h.ID
		lines = append(lines, indent+" - ["+escapeHTML(strings.ToUpper(h.Text))+"]("+
			`<a href="`+escapeAttr(anchor)+`">`+escapeHTML(anchor)+"</a>)")
	}
	if len(lines) == 0 {
		return ""
	}
	return strings.Join(lines, "\n")
}

// renderPages builds a folder-grouped, plaintext index of every page.
func renderPages(all []Page, from *Page) string {
	groups := map[string][]Page{}
	var order []string
	for _, p := range all {
		dir := filepath.ToSlash(filepath.Dir(p.Rel))
		if dir == "." {
			dir = ""
		}
		if _, ok := groups[dir]; !ok {
			order = append(order, dir)
		}
		groups[dir] = append(groups[dir], p)
	}
	sort.Strings(order)

	var blocks []string
	for _, dir := range order {
		var lines []string
		for _, p := range groups[dir] {
			if p.Rel == from.Rel {
				continue // don't link a page to itself
			}
			href := relTo(from.HTMLRel, p.HTMLRel)
			lines = append(lines, " - ["+escapeHTML(p.Title)+"]("+
				`<a href="`+escapeAttr(href)+`">`+escapeHTML(href)+"</a>)")
		}
		if len(lines) == 0 {
			continue
		}
		if dir != "" {
			lines = append([]string{dir + "/"}, lines...)
		}
		blocks = append(blocks, strings.Join(lines, "\n"))
	}
	return strings.Join(blocks, "\n\n")
}

// ---------------------------------------------------------------------------
// Anchors, paths, escaping
// ---------------------------------------------------------------------------

// anchor builds a URL-safe, unique slug for a heading.
func anchor(text string, seen map[string]int) string {
	var b strings.Builder
	for _, r := range strings.ToLower(text) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == ' ' || r == '-' || r == '_':
			b.WriteByte('-')
		}
	}
	slug := strings.Trim(b.String(), "-")
	if slug == "" {
		slug = "section"
	}
	if n, ok := seen[slug]; ok {
		seen[slug] = n + 1
		return fmt.Sprintf("%s-%d", slug, n+1)
	}
	seen[slug] = 0
	return slug
}

// relTo returns a relative href from one output page to another.
func relTo(from, to string) string {
	rel, err := filepath.Rel(filepath.Dir(from), to)
	if err != nil {
		return to
	}
	return filepath.ToSlash(rel)
}

func escapeHTML(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(s)
}

func escapeAttr(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;").Replace(s)
}

// writeByteEscaped writes one byte, HTML-escaping &, <, > and passing every
// other byte (including UTF-8 continuation bytes) through untouched.
func writeByteEscaped(b *strings.Builder, c byte) {
	switch c {
	case '&':
		b.WriteString("&amp;")
	case '<':
		b.WriteString("&lt;")
	case '>':
		b.WriteString("&gt;")
	default:
		b.WriteByte(c)
	}
}
