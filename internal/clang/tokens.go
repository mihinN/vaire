package clang

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// Token is one line of `-Xclang -dump-tokens` / `-dump-raw-tokens` output:
//
//	identifier 'main'	 [StartOfLine] [LeadingSpace]	Loc=<t.c:4:5>
type Token struct {
	Kind     string
	Spelling string
	Flags    string
	Loc      string
}

// ParseTokens splits clang's token dump into tokens and any other lines
// (diagnostics that clang interleaves on stderr).
func ParseTokens(out string) (toks []Token, other []string) {
	for len(out) > 0 {
		line, rest, _ := strings.Cut(out, "\n")
		out = rest
		if strings.TrimSpace(line) == "" {
			continue
		}
		// Older Clang versions can print literal newlines in raw tokens.
		if tokenStart(line) && !strings.Contains(line, "Loc=<") {
			for tail := rest; tail != ""; {
				next, remaining, _ := strings.Cut(tail, "\n")
				if tokenStart(next) {
					break
				}
				if strings.Contains(next, "Loc=<") {
					size := len(rest) - len(tail) + len(next)
					candidate := line + "\n" + rest[:size]
					if _, ok := parseTokenLine(candidate); ok {
						line, out = candidate, remaining
					}
					break
				}
				tail = remaining
			}
		}
		if t, ok := parseTokenLine(line); ok {
			toks = append(toks, t)
		} else {
			other = append(other, line)
		}
	}
	return toks, other
}

func tokenStart(line string) bool {
	i := strings.IndexAny(line, " \t")
	if i < 1 || !strings.HasPrefix(strings.TrimLeft(line[i:], " \t"), "'") {
		return false
	}
	for _, c := range line[:i] {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_') {
			return false
		}
	}
	return true
}

// The location can contain nested <Spelling=...> entries. Flags can appear
// on either side and may themselves contain quotes (e.g. UnClean).
var tokenRecord = regexp.MustCompile(`(?s)^(\w+)[ \t]+'(.*?)'[ \t]+((?:\[.*?\][ \t]+)*)Loc=<(.+?)>(?:[ \t]+(\[.*\]))?[ \t\r]*$`)

var flagBrackets = strings.NewReplacer("[", "", "]", "")

func parseTokenLine(line string) (Token, bool) {
	fields := tokenRecord.FindStringSubmatch(line)
	if fields == nil {
		return Token{}, false
	}
	flags := strings.TrimSpace(fields[3] + " " + fields[5])
	flags = strings.Join(strings.Fields(flagBrackets.Replace(flags)), " ")
	return Token{Kind: fields[1], Spelling: fields[2], Flags: flags, Loc: fields[4]}, true
}

var spellingEscaper = strings.NewReplacer("\n", `\n`, "\t", `\t`, "\r", `\r`)

// FormatTokens renders tokens as an aligned table followed by a kind histogram.
func FormatTokens(toks []Token, other []string) string {
	const maxKind, maxSpell, maxFlags = 22, 36, 28
	kindW, spellW, flagsW := len("KIND"), len("SPELLING"), len("FLAGS")
	counts := map[string]int{}
	for _, t := range toks {
		kindW = min(max(kindW, len(t.Kind)), maxKind)
		spellW = min(max(spellW, len(spellingEscaper.Replace(t.Spelling))), maxSpell)
		flagsW = min(max(flagsW, len(t.Flags)), maxFlags)
		counts[t.Kind]++
	}

	var b strings.Builder
	fmt.Fprintf(&b, "%d tokens\n\n", len(toks))
	fmt.Fprintf(&b, "%6s  %-*s  %-*s  %-*s  %s\n", "#", kindW, "KIND", spellW, "SPELLING", flagsW, "FLAGS", "LOCATION")
	for i, t := range toks {
		fmt.Fprintf(&b, "%6d  %-*s  %-*s  %-*s  %s\n", i+1,
			kindW, clip(t.Kind, kindW),
			spellW, clip(spellingEscaper.Replace(t.Spelling), spellW),
			flagsW, clip(t.Flags, flagsW), t.Loc)
	}

	kinds := make([]string, 0, len(counts))
	for k := range counts {
		kinds = append(kinds, k)
	}
	sort.Slice(kinds, func(i, j int) bool {
		if counts[kinds[i]] != counts[kinds[j]] {
			return counts[kinds[i]] > counts[kinds[j]]
		}
		return kinds[i] < kinds[j]
	})
	b.WriteString("\nToken kinds:\n")
	for _, k := range kinds {
		fmt.Fprintf(&b, "  %-*s %d\n", kindW, k, counts[k])
	}
	if len(other) > 0 {
		b.WriteString("\n--- other compiler output ---\n" + strings.Join(other, "\n") + "\n")
	}
	return b.String()
}

func clip(s string, w int) string {
	if len(s) <= w {
		return s
	}
	if w <= 1 {
		return s[:w]
	}
	return s[:w-1] + "~"
}
