package commandai

import (
	"regexp"
	"strings"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/script"
)

// Check is what SquirrelBot's own checker found in a generated script.
// Problems would make the script fail to save or fail when it runs.
type Check struct {
	OK       bool     `json:"ok"`
	Problems []string `json:"problems"`
}

var luaBlock = regexp.MustCompile("(?s)```[ \\t]*lua[^\\n]*\\n(.*?)```")

// ExtractScript returns the last fenced lua block in a reply, or "" when there is none.
func ExtractScript(reply string) string {
	matches := luaBlock.FindAllStringSubmatch(reply, -1)
	if len(matches) == 0 {
		return ""
	}
	return strings.TrimSpace(matches[len(matches)-1][1])
}

type lintRule struct {
	pattern *regexp.Regexp
	message string
}

// Code here has strings and comments blanked out, so these only match real code.
var lintRules = []lintRule{
	{regexp.MustCompile(`//`), "Lua 5.1 has no // operator. Use math.floor(a / b)."},
	{regexp.MustCompile(`\bgoto\b|::[A-Za-z_]\w*::`), "Lua 5.1 has no goto or labels."},
	{regexp.MustCompile(`&|\||<<|>>|~[^=]`), "Lua 5.1 has no bitwise operators."},
	{regexp.MustCompile(`\btable\s*\.\s*unpack\b`), "table.unpack is Lua 5.2+. Use unpack."},
	{regexp.MustCompile(`\btable\s*\.\s*pack\b`), "table.pack is Lua 5.2+. Use {...} and select(\"#\", ...)."},
	{regexp.MustCompile(`\butf8\s*\.`), "There is no utf8 library in Lua 5.1."},
	{regexp.MustCompile(`\bmath\s*\.\s*(tointeger|type|ult)\b`), "math.tointeger, math.type, and math.ult are Lua 5.3+."},
	{regexp.MustCompile(`\bstring\s*\.\s*(pack|unpack|packsize)\b`), "string.pack and string.unpack are Lua 5.3+."},
	{regexp.MustCompile(`\b(os|io|debug|coroutine|package)\s*\.`), "os, io, debug, coroutine, and package are not available in commands."},
	{regexp.MustCompile(`\b(print|require|load|loadstring|dofile|loadfile|setfenv|getfenv)\s*[\("'\[{]`), "print, require, load, and similar functions are not available. Use reply to send text."},
	{regexp.MustCompile(`\b_G\b|\b_ENV\b`), "_G and _ENV are not available."},
}

// CheckScript compiles a script, looks for Lua 5.2+ features and missing libraries,
// and renders every literal liquid() template with sample values.
func CheckScript(source string) Check {
	problems := []string{}
	if len([]rune(source)) > maxScriptRunes {
		problems = append(problems, "The script is longer than 8000 characters.")
	}
	if err := script.Compile(source); err != nil {
		problems = append(problems, "Syntax error: "+script.ErrorText(err))
	}
	code, literals := scanLua(source)
	for _, rule := range lintRules {
		if rule.pattern.MatchString(code) {
			problems = append(problems, rule.message)
		}
	}
	problems = append(problems, unknownGlobals(code)...)
	for _, lit := range literals {
		if !lit.liquidArg {
			continue
		}
		if err := script.CheckLiquid(lit.value); err != nil {
			problems = append(problems, "Liquid template "+quoteShort(lit.value)+": "+script.ErrorText(err))
		}
	}
	return Check{OK: len(problems) == 0, Problems: problems}
}

func quoteShort(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > 60 {
		s = string(r[:60]) + "…"
	}
	return `"` + s + `"`
}

type literal struct {
	value     string
	liquidArg bool
}

var liquidCall = regexp.MustCompile(`\bliquid\s*\(?\s*$`)

// scanLua blanks out comments and string literals, keeping newlines, and returns
// the string literals it found. A literal right after liquid( or liquid is marked
// as a template, which covers liquid("..."), liquid "...", and liquid[[...]].
func scanLua(src string) (string, []literal) {
	var code strings.Builder
	var lits []literal
	n := len(src)
	blank := func(s string) {
		for _, r := range s {
			if r == '\n' {
				code.WriteByte('\n')
			} else {
				code.WriteByte(' ')
			}
		}
	}
	for i := 0; i < n; {
		c := src[i]
		switch {
		case c == '-' && i+1 < n && src[i+1] == '-':
			end := n
			if level, ok := longBracket(src, i+2); ok {
				if close := strings.Index(src[i+2:], "]"+strings.Repeat("=", level)+"]"); close >= 0 {
					end = i + 2 + close + level + 2
				}
			} else if nl := strings.IndexByte(src[i:], '\n'); nl >= 0 {
				end = i + nl
			}
			blank(src[i:end])
			i = end
		case c == '"' || c == '\'':
			j := i + 1
			var value strings.Builder
			for j < n && src[j] != c && src[j] != '\n' {
				if src[j] == '\\' && j+1 < n {
					value.WriteString(unescape(src[j+1]))
					j += 2
					continue
				}
				value.WriteByte(src[j])
				j++
			}
			end := min(j+1, n)
			lits = append(lits, literal{value: value.String(), liquidArg: liquidCall.MatchString(code.String())})
			blank(src[i:end])
			i = end
		case c == '[':
			level, ok := longBracket(src, i)
			if !ok {
				code.WriteByte(c)
				i++
				continue
			}
			open := level + 2
			end := n
			body := src[i+open:]
			if close := strings.Index(body, "]"+strings.Repeat("=", level)+"]"); close >= 0 {
				body = body[:close]
				end = i + open + close + level + 2
			}
			body = strings.TrimPrefix(body, "\n")
			lits = append(lits, literal{value: body, liquidArg: liquidCall.MatchString(code.String())})
			blank(src[i:end])
			i = end
		default:
			code.WriteByte(c)
			i++
		}
	}
	return code.String(), lits
}

// longBracket reports whether src[i:] opens a long bracket like [[ or [==[, and its level.
func longBracket(src string, i int) (int, bool) {
	if i >= len(src) || src[i] != '[' {
		return 0, false
	}
	j := i + 1
	for j < len(src) && src[j] == '=' {
		j++
	}
	if j < len(src) && src[j] == '[' {
		return j - i - 1, true
	}
	return 0, false
}

func unescape(c byte) string {
	switch c {
	case 'n':
		return "\n"
	case 't':
		return "\t"
	case 'r':
		return "\r"
	default:
		return string(c)
	}
}

var (
	keywords = map[string]bool{
		"and": true, "break": true, "do": true, "else": true, "elseif": true, "end": true,
		"false": true, "for": true, "function": true, "if": true, "in": true, "local": true,
		"nil": true, "not": true, "or": true, "repeat": true, "return": true, "then": true,
		"true": true, "until": true, "while": true,
	}
	knownGlobals = func() map[string]bool {
		out := map[string]bool{"self": true}
		for _, name := range script.Globals() {
			out[name] = true
		}
		return out
	}()
	localNames = regexp.MustCompile(`\blocal\s+(?:function\s+)?([A-Za-z_][\w\s,]*)`)
	paramNames = regexp.MustCompile(`\bfunction\b[\w.:\s]*\(([^)]*)\)`)
	forNames   = regexp.MustCompile(`\bfor\s+([A-Za-z_][\w\s,]*?)\s*(?:=|\bin\b)`)
	globalFunc = regexp.MustCompile(`(?m)(?:^|[^\w.])function\s+([A-Za-z_]\w*)\s*[.:(]`)
	usedGlobal = regexp.MustCompile(`([A-Za-z_]\w*)\s*([.(\[:]|$)`)
	nameInList = regexp.MustCompile(`[A-Za-z_]\w*`)
)

// unknownGlobals finds names used as functions or tables that are neither declared
// with local nor provided by the sandbox, such as an invented sendMessage(...) or
// message.content. gopher-lua reports those only as "attempt to call a
// non-function object", which does not say which name was wrong.
func unknownGlobals(code string) []string {
	declared := map[string]bool{}
	for _, re := range []*regexp.Regexp{localNames, paramNames, forNames} {
		for _, m := range re.FindAllStringSubmatch(code, -1) {
			list := m[1]
			if i := strings.Index(list, "="); i >= 0 {
				list = list[:i]
			}
			for _, name := range nameInList.FindAllString(list, -1) {
				if !keywords[name] {
					declared[name] = true
				}
			}
		}
	}
	problems := []string{}
	seen := map[string]bool{}
	for _, m := range globalFunc.FindAllStringSubmatch(code, -1) {
		if name := m[1]; !declared[name] && !knownGlobals[name] && !seen[name] {
			seen[name] = true
			problems = append(problems, "function "+name+" is a global, and globals are read-only. Write local function "+name+".")
		}
	}
	for _, idx := range usedGlobal.FindAllStringSubmatchIndex(code, -1) {
		name := code[idx[2]:idx[3]]
		if keywords[name] || declared[name] || knownGlobals[name] || seen[name] {
			continue
		}
		// Skip fields and methods (a.b, a:b), and table keys inside a constructor.
		before := strings.TrimRight(code[:idx[2]], " \t\n")
		if strings.HasSuffix(before, ".") && !strings.HasSuffix(before, "..") || strings.HasSuffix(before, ":") {
			continue
		}
		if idx[4] == idx[5] { // matched end of text, not a use
			continue
		}
		seen[name] = true
		problems = append(problems, name+" does not exist in commands. Declare it with local, or use the SquirrelBot API.")
	}
	return problems
}
