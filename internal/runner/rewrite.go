package runner

import "strings"

type shellTokKind int

const (
	shellTokWord shellTokKind = iota
	shellTokSep
	shellTokRedir
	shellTokComment
)

type shellTok struct {
	kind       shellTokKind
	start, end int
	plain      bool
	text       string
}

type scriptEdit struct {
	start, end int
	repl       string
}

// RewriteScriptBody rewrites npm/bun run commands into direct `r` invocations
// while leaving all other shell text byte-for-byte unchanged.
func RewriteScriptBody(body string) string {
	tokens := lexShell(body)
	var edits []scriptEdit
	expectCommand := true
	for i := 0; i < len(tokens); {
		tok := tokens[i]
		switch tok.kind {
		case shellTokComment:
			i++
		case shellTokSep:
			expectCommand = true
			i++
		case shellTokRedir:
			i = skipRedirection(tokens, i)
		case shellTokWord:
			if expectCommand {
				if tok.plain && (tok.text == "{" || tok.text == "}") {
					i++
					continue
				}
				if isEnvAssignment(tok) {
					i++
					continue
				}
				expectCommand = false
				edits = append(edits, packageCommandEdits(body, tokens, i)...)
			}
			i++
		default:
			i++
		}
	}
	return applyEdits(body, edits)
}

func lexShell(body string) []shellTok {
	var tokens []shellTok
	for i := 0; i < len(body); {
		c := body[i]
		switch {
		case c == ' ' || c == '\t' || c == '\r':
			i++
		case c == '\n':
			tokens = append(tokens, shellTok{kind: shellTokSep, start: i, end: i + 1, text: "\n"})
			i++
		case c == '#':
			start := i
			for i < len(body) && body[i] != '\n' {
				i++
			}
			tokens = append(tokens, shellTok{kind: shellTokComment, start: start, end: i})
		case c == ';':
			tokens = append(tokens, shellTok{kind: shellTokSep, start: i, end: i + 1, text: ";"})
			i++
		case c == '&':
			start := i
			switch {
			case i+1 < len(body) && body[i+1] == '&':
				i += 2
				tokens = append(tokens, shellTok{kind: shellTokSep, start: start, end: i, text: "&&"})
			case i+1 < len(body) && body[i+1] == '>':
				i += 2
				if i < len(body) && body[i] == '>' {
					i++
				}
				tokens = append(tokens, shellTok{kind: shellTokRedir, start: start, end: i})
			default:
				i++
				tokens = append(tokens, shellTok{kind: shellTokSep, start: start, end: i, text: "&"})
			}
		case c == '|':
			start := i
			if i+1 < len(body) && (body[i+1] == '|' || body[i+1] == '&') {
				i += 2
			} else {
				i++
			}
			tokens = append(tokens, shellTok{kind: shellTokSep, start: start, end: i, text: body[start:i]})
		case c == '(' || c == ')':
			tokens = append(tokens, shellTok{kind: shellTokSep, start: i, end: i + 1, text: body[i : i+1]})
			i++
		case c == '<' || c == '>':
			end := scanRedir(body, i)
			tokens = append(tokens, shellTok{kind: shellTokRedir, start: i, end: end})
			i = end
		case c >= '0' && c <= '9':
			j := i
			for j < len(body) && body[j] >= '0' && body[j] <= '9' {
				j++
			}
			if j < len(body) && (body[j] == '<' || body[j] == '>') {
				end := scanRedir(body, j)
				tokens = append(tokens, shellTok{kind: shellTokRedir, start: i, end: end})
				i = end
				continue
			}
			tok, next := scanWord(body, i)
			tokens = append(tokens, tok)
			i = next
		default:
			tok, next := scanWord(body, i)
			tokens = append(tokens, tok)
			i = next
		}
	}
	return tokens
}

func scanRedir(body string, i int) int {
	c := body[i]
	j := i + 1
	if j >= len(body) {
		return j
	}
	switch body[j] {
	case '<', '>':
		if body[j] == c {
			j++
			if j < len(body) && body[j] == '&' {
				j++
			} else if j < len(body) && c == '<' && body[j] == '<' {
				j++
			}
		} else if c == '<' && body[j] == '>' {
			j++
		}
	case '&', '|':
		j++
	}
	return j
}

func scanWord(body string, start int) (shellTok, int) {
	i := start
	plain := true
	for i < len(body) {
		c := body[i]
		if c == ' ' || c == '\t' || c == '\r' || c == '\n' || isShellMeta(c) {
			break
		}
		switch c {
		case '\'':
			plain = false
			i++
			for i < len(body) && body[i] != '\'' {
				i++
			}
			if i < len(body) {
				i++
			}
		case '"':
			plain = false
			i++
			for i < len(body) {
				if body[i] == '\\' && i+1 < len(body) {
					i += 2
					continue
				}
				if body[i] == '"' {
					i++
					break
				}
				i++
			}
		case '\\':
			plain = false
			i++
			if i < len(body) {
				i++
			}
		default:
			i++
		}
	}
	return shellTok{kind: shellTokWord, start: start, end: i, plain: plain, text: body[start:i]}, i
}

func isShellMeta(c byte) bool {
	switch c {
	case ';', '&', '|', '<', '>', '(', ')':
		return true
	}
	return false
}

func skipRedirection(tokens []shellTok, i int) int {
	i++
	if i < len(tokens) && tokens[i].kind == shellTokWord {
		i++
	}
	return i
}

func packageCommandEdits(body string, tokens []shellTok, cmdIdx int) []scriptEdit {
	cmd := tokens[cmdIdx]
	if !cmd.plain {
		return nil
	}
	var runNames []string
	switch cmd.text {
	case "npm":
		runNames = []string{"run", "run-script"}
	case "bun":
		runNames = []string{"run"}
	default:
		return nil
	}
	runIdx := cmdIdx + 1
	if runIdx+1 >= len(tokens) {
		return nil
	}
	runTok := tokens[runIdx]
	if runTok.kind != shellTokWord || !runTok.plain || !stringIn(runTok.text, runNames) {
		return nil
	}
	scriptTok := tokens[runIdx+1]
	if scriptTok.kind != shellTokWord || !scriptTok.plain {
		return nil
	}
	if scriptTok.text == "" || strings.HasPrefix(scriptTok.text, "-") {
		return nil
	}
	if runTok.start <= cmd.end || scriptTok.start <= runTok.end {
		return nil
	}
	if !isHorizontalSpace(body[cmd.end:runTok.start]) || !isHorizontalSpace(body[runTok.end:scriptTok.start]) {
		return nil
	}
	edits := []scriptEdit{{start: cmd.start, end: scriptTok.start, repl: "r "}}

	dashIdx := runIdx + 2
	if dashIdx >= len(tokens) {
		return edits
	}
	dash := tokens[dashIdx]
	if dash.kind != shellTokWord || !dash.plain || dash.text != "--" {
		return edits
	}
	if dash.start <= scriptTok.end || !isHorizontalSpace(body[scriptTok.end:dash.start]) {
		return edits
	}
	nextIdx := dashIdx + 1
	if nextIdx < len(tokens) && isSameCommandToken(tokens[nextIdx]) {
		next := tokens[nextIdx]
		if next.start > dash.end && isHorizontalSpace(body[dash.end:next.start]) {
			edits = append(edits, scriptEdit{start: scriptTok.end, end: next.start, repl: " "})
			return edits
		}
	}
	edits = append(edits, scriptEdit{start: scriptTok.end, end: dash.end, repl: ""})
	return edits
}

func isSameCommandToken(tok shellTok) bool {
	return tok.kind == shellTokWord || tok.kind == shellTokRedir
}

func isHorizontalSpace(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case ' ', '\t', '\r':
		default:
			return false
		}
	}
	return true
}

func isEnvAssignment(tok shellTok) bool {
	if tok.kind != shellTokWord {
		return false
	}
	eq := strings.IndexByte(tok.text, '=')
	if eq <= 0 {
		return false
	}
	name := tok.text[:eq]
	for i := 0; i < len(name); i++ {
		c := name[i]
		isLetter := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_'
		isDigit := c >= '0' && c <= '9'
		if i == 0 {
			if !isLetter {
				return false
			}
		} else if !isLetter && !isDigit {
			return false
		}
	}
	return true
}

func stringIn(s string, values []string) bool {
	for _, v := range values {
		if s == v {
			return true
		}
	}
	return false
}

func applyEdits(body string, edits []scriptEdit) string {
	if len(edits) == 0 {
		return body
	}
	var b strings.Builder
	last := 0
	for _, e := range edits {
		if e.start < last || e.end < e.start || e.end > len(body) {
			continue
		}
		b.WriteString(body[last:e.start])
		b.WriteString(e.repl)
		last = e.end
	}
	b.WriteString(body[last:])
	return b.String()
}
