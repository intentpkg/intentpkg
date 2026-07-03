package main

// A faithful Go port of intentpkg.py's focused YAML-subset parser. It handles
// exactly the shapes the ledger and bundle artifacts use — nested mappings,
// sequences of mappings/scalars, inline flow lists [a, b] and maps {k: v}, and
// block scalars (| and >) captured as one literal string. It is NOT a general
// YAML parser and deliberately diverges from the spec in load-bearing ways that
// the ledgers were authored against (and that gopkg.in/yaml.v3 would NOT match):
//
//   - numbers are NOT coerced — "200" / "1.5" stay strings (str()-based field
//     comparisons in the ledger depend on this);
//   - only the literal tokens true/True/false/False become bools; everything
//     else unquoted stays a string; a quoted value is always a string ("null",
//     "0", "true" stay strings);
//   - block-scalar indicators |, >, |-, >-, |+, >+ all collapse to the SAME
//     literal capture joined with "\n" (no chomping/folding distinction);
//   - a tab anywhere in leading indentation is an error (fail-closed), never
//     silently flattened;
//   - last-key-wins on a repeated mapping key;
//   - key partitioning is quote- and bracket-aware so '"GET /x": ...' is not
//     split mid-key, and a quoted scalar that merely contains a colon
//     ('- "a: b"') stays a scalar rather than becoming a mapping.
//
// An unparseable file returns an error so callers fail closed. The 23 cases in
// tests/test_driver.py (ported to yaml_test.go) are this parser's conformance
// spec; nothing here should change without re-running them.

import (
	"fmt"
	"strings"
)

// parseYAML parses the subset into nested map[string]any / []any / string /
// bool / nil. It returns an error on structures it does not support.
func parseYAML(text string) (any, error) {
	raw, err := preprocessLines(text)
	if err != nil {
		return nil, err
	}
	p := &yparser{raw: raw, n: len(raw)}
	res, err := p.parseBlock(0)
	if err != nil {
		return nil, err
	}
	if res == nil {
		return map[string]any{}, nil
	}
	return res, nil
}

// pySplitlines mimics Python str.splitlines() for LF / CRLF input (the corpus
// and ledgers are LF, verified): it splits on newlines and drops a single
// trailing empty element so "a\n" -> ["a"] (not ["a", ""]).
func pySplitlines(s string) []string {
	if s == "" {
		return nil
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	lines := strings.Split(s, "\n")
	if n := len(lines); n > 0 && lines[n-1] == "" {
		lines = lines[:n-1]
	}
	return lines
}

// blockScalarOpener reports whether a line opens a block scalar (its value,
// after the key, is exactly one of | > |- >- |+ >+ — the same trigger parseMap
// uses) and, if so, the parent indent parseBlockScalar will terminate at: the
// line's own indent, or +2 for a `- key:` inline-sequence item (the key column
// the parser rewrites it to). The detection mirrors the parser exactly so the
// preprocessor's notion of "inside a block scalar" cannot drift from parseBlockScalar's.
func blockScalarOpener(line string) (int, bool) {
	st := strings.TrimSpace(line)
	_, rest, ok := partitionKey(st)
	if !ok {
		return 0, false
	}
	switch strings.TrimSpace(rest) {
	case "|", ">", "|-", ">-", "|+", ">+":
		pi := indentOf(line)
		if strings.HasPrefix(st, "- ") {
			pi += 2 // the key column after the dash (parseSeq rewrites it there)
		}
		return pi, true
	}
	return 0, false
}

// preprocessLines drops full-line comments and document markers but PRESERVES
// blank lines (block-scalar fidelity), and fails closed on a tab in indentation.
// It is BLOCK-SCALAR-AWARE: while inside a block scalar body (lines indented past
// the opener's key column, blank lines included) it preserves every line verbatim
// — a '#'-leading or '---'/'...' line there is pasted evidence, not a comment or a
// document marker, so stripping it would silently corrupt the captured scalar.
func preprocessLines(text string) ([]string, error) {
	var raw []string
	inBlock := false
	parentIndent := 0
	for i, ln := range pySplitlines(text) {
		if inBlock {
			// A blank line stays in the body (parseBlockScalar keeps consuming
			// blanks); a line indented past the opener is literal body content and
			// is kept verbatim (no comment/marker strip, no tab check — evidence may
			// legitimately contain tabs). A non-blank line at or under the opener's
			// key column ends the scalar and is reprocessed normally below.
			if strings.TrimSpace(ln) == "" {
				raw = append(raw, ln)
				continue
			}
			if indentOf(ln) > parentIndent {
				raw = append(raw, ln)
				continue
			}
			inBlock = false
		}
		st := strings.TrimSpace(ln)
		if strings.HasPrefix(st, "#") || st == "---" || st == "..." {
			continue
		}
		if st == "" {
			raw = append(raw, ln) // blank lines preserved for block-scalar fidelity
			continue
		}
		// the leading-whitespace prefix (spaces AND tabs, mirroring str.lstrip())
		leading := ln[:len(ln)-len(strings.TrimLeft(ln, " \t"))]
		if strings.IndexByte(leading, '\t') != -1 {
			return nil, fmt.Errorf("tab in indentation at line %d (use spaces)", i+1)
		}
		raw = append(raw, ln)
		if pi, ok := blockScalarOpener(ln); ok {
			inBlock, parentIndent = true, pi
		}
	}
	return raw, nil
}

// indentOf counts leading SPACES only (tabs are already rejected), mirroring
// Python's len(s) - len(s.lstrip(" ")).
func indentOf(s string) int {
	n := 0
	for n < len(s) && s[n] == ' ' {
		n++
	}
	return n
}

type yparser struct {
	raw []string
	pos int
	n   int
}

func (p *yparser) skipBlank() {
	for p.pos < p.n && strings.TrimSpace(p.raw[p.pos]) == "" {
		p.pos++
	}
}

func (p *yparser) parseBlock(minIndent int) (any, error) {
	p.skipBlank()
	if p.pos >= p.n {
		return nil, nil
	}
	cur := indentOf(p.raw[p.pos])
	if cur < minIndent {
		return nil, nil
	}
	if strings.HasPrefix(strings.TrimSpace(p.raw[p.pos]), "- ") {
		return p.parseSeq(cur)
	}
	return p.parseMap(cur)
}

// parseBlockScalar consumes lines more-indented than parentIndent as a literal
// string (leading indentation preserved), joined with "\n".
func (p *yparser) parseBlockScalar(parentIndent int) string {
	var out []string
	for p.pos < p.n {
		ln := p.raw[p.pos]
		if strings.TrimSpace(ln) == "" {
			out = append(out, "")
			p.pos++
			continue
		}
		if indentOf(ln) <= parentIndent {
			break
		}
		out = append(out, ln)
		p.pos++
	}
	return strings.Join(out, "\n")
}

func (p *yparser) parseMap(curIndent int) (map[string]any, error) {
	d := map[string]any{}
	for p.pos < p.n {
		p.skipBlank()
		if p.pos >= p.n {
			break
		}
		ln := p.raw[p.pos]
		ci := indentOf(ln)
		if ci < curIndent {
			break
		}
		if ci > curIndent {
			return nil, fmt.Errorf("unexpected indent at line %d: %s", p.pos+1, pyRepr(ln))
		}
		s := strings.TrimSpace(ln)
		if strings.HasPrefix(s, "- ") {
			break
		}
		rawkey, rawrest, ok := partitionKey(s)
		if !ok {
			return nil, fmt.Errorf("expected key: at line %d: %s", p.pos+1, pyRepr(ln))
		}
		key := atomKey(strings.TrimSpace(rawkey))
		rest := strings.TrimSpace(rawrest)
		p.pos++
		switch {
		case rest == "|" || rest == ">" || rest == "|-" || rest == ">-" || rest == "|+" || rest == ">+":
			d[key] = p.parseBlockScalar(curIndent)
		case rest == "":
			// a sequence under a key may sit at the key's OWN column (canonical
			// YAML) or deeper; a nested map must be deeper.
			k := p.pos
			for k < p.n && strings.TrimSpace(p.raw[k]) == "" {
				k++
			}
			if k < p.n && strings.HasPrefix(strings.TrimLeft(p.raw[k], " \t"), "- ") && indentOf(p.raw[k]) >= curIndent {
				p.pos = k
				seq, err := p.parseSeq(indentOf(p.raw[k]))
				if err != nil {
					return nil, err
				}
				d[key] = seq
			} else {
				child, err := p.parseBlock(curIndent + 1)
				if err != nil {
					return nil, err
				}
				d[key] = child // may be nil
			}
		default:
			d[key] = scalar(stripInlineComment(rest))
		}
	}
	return d, nil
}

func (p *yparser) parseSeq(curIndent int) ([]any, error) {
	items := []any{}
	for p.pos < p.n {
		p.skipBlank()
		if p.pos >= p.n {
			break
		}
		ln := p.raw[p.pos]
		ci := indentOf(ln)
		if ci < curIndent || !strings.HasPrefix(strings.TrimSpace(ln), "- ") {
			break
		}
		if ci > curIndent {
			return nil, fmt.Errorf("unexpected indent in seq at line %d", p.pos+1)
		}
		after := strings.TrimSpace(ln)[2:]
		// an inline mapping item ("- key: value") has a TOP-LEVEL colon and is
		// not a flow [..]/{..}. A quoted scalar that merely contains a colon
		// ('- "a: b"') is NOT a mapping — partitionKey returns ok=false for it.
		if _, _, ok := partitionKey(after); ok && !strings.HasPrefix(after, "{") && !strings.HasPrefix(after, "[") {
			// rewrite the line in place to the first key of a mapping item at the
			// column where the key starts, then parse it as a map there.
			keyCol := ci + 2
			p.raw[p.pos] = strings.Repeat(" ", keyCol) + after
			item, err := p.parseMap(keyCol)
			if err != nil {
				return nil, err
			}
			items = append(items, item)
		} else {
			p.pos++
			items = append(items, scalar(stripInlineComment(after)))
		}
	}
	return items, nil
}

// partitionKey splits "key: value" at the first colon NOT inside quotes or
// [] / {}. Returns (key, rest, true) with the colon removed, or ("", "", false)
// if there is no top-level colon.
func partitionKey(s string) (string, string, bool) {
	depth := 0
	var q byte = 0
	for i := 0; i < len(s); i++ {
		ch := s[i]
		switch {
		case q != 0:
			if ch == q {
				q = 0
			}
		case ch == '"' || ch == '\'':
			q = ch
		case ch == '[' || ch == '{':
			depth++
		case ch == ']' || ch == '}':
			depth--
		case ch == ':' && depth == 0:
			return s[:i], s[i+1:], true
		}
	}
	return "", "", false
}

// stripInlineComment removes a trailing ` #...` comment from a block mapping or
// sequence scalar value, mirroring YAML's rule: a '#' that is at flow-depth 0,
// not inside a quoted run, and either at the start of the value or preceded by
// whitespace begins a comment. A '#' with no leading whitespace (a URL fragment,
// an id like a#b) or one inside quotes / [..] / {..} is preserved. It is applied
// only to the scalar value of a block mapping key and to a plain (non-mapping,
// non-flow) sequence item — never to block scalars (| / >), whose '#' lines are
// literal. A quote only opens a quoted run when it starts a token (line start, or
// after whitespace / [ / { / ,), so an apostrophe inside a word (isn't) does not
// swallow a following comment. This keeps a hand-edited ledger value like
// `verdict: ready  # approved` from parsing as "ready  # approved" and silently
// breaking a gate or the ratchet.
func stripInlineComment(s string) string {
	depth := 0
	var q byte = 0
	tokenStart := func(i int) bool {
		if i == 0 {
			return true
		}
		switch s[i-1] {
		case ' ', '\t', '[', '{', ',':
			return true
		}
		return false
	}
	for i := 0; i < len(s); i++ {
		ch := s[i]
		switch {
		case q != 0:
			if ch == q {
				q = 0
			}
		case (ch == '"' || ch == '\'') && tokenStart(i):
			q = ch
		case ch == '[' || ch == '{':
			depth++
		case ch == ']' || ch == '}':
			depth--
		case ch == '#' && depth == 0 && (i == 0 || s[i-1] == ' ' || s[i-1] == '\t'):
			return strings.TrimRight(s[:i], " \t")
		}
	}
	return s
}

// splitTop splits on top-level commas, respecting [] and {} nesting and quotes.
// Intermediate empty elements are kept (on each comma); a blank trailing element
// is dropped, mirroring intentpkg.py's _split_top.
func splitTop(s string) []string {
	var out []string
	depth := 0
	var q byte = 0
	var cur []byte
	for i := 0; i < len(s); i++ {
		ch := s[i]
		switch {
		case q != 0:
			cur = append(cur, ch)
			if ch == q {
				q = 0
			}
		case ch == '"' || ch == '\'':
			q = ch
			cur = append(cur, ch)
		case ch == '[' || ch == '{':
			depth++
			cur = append(cur, ch)
		case ch == ']' || ch == '}':
			depth--
			cur = append(cur, ch)
		case ch == ',' && depth == 0:
			out = append(out, string(cur))
			cur = cur[:0]
		default:
			cur = append(cur, ch)
		}
	}
	if strings.TrimSpace(string(cur)) != "" {
		out = append(out, string(cur))
	}
	return out
}

// atom resolves a scalar token: a quoted value is always a string; the literal
// tokens true/True/false/False are bools; everything else (including numbers)
// stays a string. Mirrors intentpkg.py's _atom.
func atom(v string) any {
	v = strings.TrimSpace(v)
	if len(v) >= 1 && ((v[0] == '"' && v[len(v)-1] == '"') || (v[0] == '\'' && v[len(v)-1] == '\'')) {
		if len(v) <= 2 { // "", '', or a lone quote -> Python v[1:-1] == ""
			return ""
		}
		return v[1 : len(v)-1]
	}
	switch v {
	case "true", "True":
		return true
	case "false", "False":
		return false
	}
	return v
}

// atomKey is atom for a mapping key; keys are always strings in this subset, so
// a bool-looking key keeps its literal text (no real ledger uses one).
func atomKey(v string) string {
	if s, ok := atom(v).(string); ok {
		return s
	}
	return v
}

// scalar resolves a scalar or an inline flow collection ([...] / {...}).
func scalar(v string) any {
	v = strings.TrimSpace(v)
	if v == "" {
		return nil
	}
	if strings.HasPrefix(v, "[") && strings.HasSuffix(v, "]") {
		inner := strings.TrimSpace(v[1 : len(v)-1])
		if inner == "" {
			return []any{}
		}
		parts := splitTop(inner)
		out := make([]any, 0, len(parts))
		for _, x := range parts {
			out = append(out, scalar(x))
		}
		return out
	}
	if strings.HasPrefix(v, "{") && strings.HasSuffix(v, "}") {
		inner := strings.TrimSpace(v[1 : len(v)-1])
		d := map[string]any{}
		if inner != "" {
			for _, pair := range splitTop(inner) {
				if kk, vv, ok := partitionKey(pair); ok {
					d[atomKey(strings.TrimSpace(kk))] = scalar(vv)
				}
			}
		}
		return d
	}
	return atom(v)
}
