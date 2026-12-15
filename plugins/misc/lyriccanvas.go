package misc

import (
	"encoding/json"
	"fmt"
	"hash/fnv"
	"image"
	"image/color"
	"image/draw"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode"

	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/gomonoitalic"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/f64"
	"golang.org/x/image/math/fixed"
)

const (
	vidW       = 720
	vidH       = 1280
	fontSize   = 40.0
	lineHeight = 69.0
	indentCols = 4.0
	vidFPS     = 40
)

type lyricStyle int

const (
	styleDefault lyricStyle = iota
	styleCinematic
)

var palette = map[string][3]uint8{
	"kw":  {199, 146, 255},
	"fn":  {95, 180, 255},
	"var": {255, 122, 157},
	"par": {255, 179, 107},
	"pr":  {83, 227, 255},
	"cls": {255, 211, 94},
	"str": {109, 255, 182},
	"cm":  {138, 104, 163},
	"cmt": {154, 118, 182},
	"num": {255, 179, 107},
	"op":  {104, 220, 255},
	"pun": {170, 182, 230},
	"b0":  {255, 211, 94},
	"b1":  {227, 140, 255},
	"b2":  {95, 180, 255},
	"sp":  {255, 255, 255},
}

var redPalette = map[string][3]uint8{
	"kw":  {255, 64, 64},
	"fn":  {255, 150, 120},
	"var": {255, 90, 90},
	"par": {255, 190, 150},
	"pr":  {255, 120, 100},
	"cls": {255, 210, 170},
	"str": {255, 170, 150},
	"cm":  {170, 90, 90},
	"cmt": {190, 105, 105},
	"num": {255, 190, 150},
	"op":  {255, 80, 80},
	"pun": {235, 220, 220},
	"b0":  {255, 210, 170},
	"b1":  {255, 90, 90},
	"b2":  {255, 150, 120},
	"sp":  {255, 255, 255},
}

var adlibWords = map[string]bool{
	"oh": true, "ooh": true, "ohh": true, "ooo": true, "oooh": true, "yeah": true,
	"yea": true, "hey": true, "la": true, "na": true, "nah": true, "uh": true,
	"uhh": true, "ah": true, "aah": true, "ahh": true, "mm": true, "mmm": true,
	"mmmm": true, "hmm": true, "woah": true, "whoa": true, "ay": true, "ayy": true,
	"yo": true, "ha": true, "eh": true, "huh": true, "woo": true, "doo": true,
	"da": true, "du": true,
}

var reservedWords = map[string]bool{
	"if": true, "else": true, "for": true, "while": true, "do": true, "in": true,
	"of": true, "new": true, "let": true, "const": true, "var": true,
	"function": true, "return": true, "class": true, "this": true, "true": true,
	"false": true, "null": true, "typeof": true, "void": true, "delete": true,
	"try": true, "catch": true, "finally": true, "throw": true, "switch": true,
	"case": true, "break": true, "continue": true, "default": true,
	"import": true, "export": true, "await": true, "async": true, "yield": true,
	"with": true, "extends": true, "super": true, "static": true, "enum": true,
	"interface": true, "package": true, "public": true, "private": true,
	"protected": true, "instanceof": true, "debugger": true,
}

var ctrlIfWords = map[string]bool{
	"if": true, "when": true, "whenever": true, "once": true, "unless": true,
	"since": true, "because": true, "cause": true, "though": true, "although": true,
}

var ctrlWhileWords = map[string]bool{"while": true, "until": true, "till": true, "during": true}

var builtinWords = map[byte][]string{
	'a': {"apply", "at", "all", "assign"}, 'b': {"bind", "blur"},
	'c': {"call", "concat", "catch", "clear"}, 'd': {"delete", "dispatch"},
	'e': {"emit", "every", "entries"}, 'f': {"find", "filter", "flat", "fill", "forEach"},
	'g': {"get", "group"}, 'h': {"has", "hash"}, 'i': {"includes", "indexOf", "insert"},
	'j': {"join"}, 'k': {"keys"}, 'l': {"log", "length", "lastIndexOf"},
	'm': {"map", "merge", "match"}, 'n': {"next", "normalize"},
	'o': {"on", "once", "open"}, 'p': {"push", "pop", "parse", "pipe"},
	'q': {"query"}, 'r': {"reduce", "replace", "resolve", "reverse"},
	's': {"slice", "split", "sort", "some", "send"}, 't': {"then", "toString", "trim"},
	'u': {"unshift", "update"}, 'v': {"values", "valueOf"},
	'w': {"wait", "write", "watch"}, 'x': {"xor"}, 'y': {"yield"}, 'z': {"zip"},
}

type statementTpl struct {
	min, max int
	tpl      string
}

var statementTpls = []statementTpl{
	{1, 1, "fn:{0} pun:( pun:) pun:;"},
	{1, 1, "kw:await _ fn:{0} pun:( pun:) pun:;"},
	{1, 1, "kw:return _ var:{0} pun:;"},
	{1, 1, "var:{0} op:++ pun:;"},
	{1, 1, "cls:console pun:. fn:log pun:( str:{'0} pun:) pun:;"},
	{1, 1, "kw:yield _ var:{0} pun:;"},
	{2, 2, "var:{0} pun:. fn:{1} pun:( pun:) pun:;"},
	{2, 2, "kw:let _ var:{0} _ op:= _ var:{1} pun:;"},
	{2, 2, "kw:await _ cls:{0^} pun:. fn:{1} pun:( pun:) pun:;"},
	{2, 2, "fn:{0} pun:( par:{1} pun:) pun:;"},
	{2, 2, "kw:if _ pun:( var:{0} pun:) _ fn:{1} pun:( pun:) pun:;"},
	{2, 2, "kw:new _ cls:{0^} pun:( par:{1} pun:) pun:;"},
	{2, 2, "kw:const _ var:{0} _ op:= _ str:{'1} pun:;"},
	{2, 2, "kw:return _ fn:{0} pun:( par:{1} pun:) pun:;"},
	{3, 3, "kw:let _ var:{0} _ op:= _ fn:{1} pun:( par:{2} pun:) pun:;"},
	{3, 3, "var:{0} pun:. fn:{1} pun:( par:{2} pun:) pun:;"},
	{3, 3, "var:{0} _ op:&& _ var:{1} pun:. fn:{2} pun:( pun:) pun:;"},
	{3, 3, "kw:const _ var:{0} _ op:= _ kw:await _ fn:{1} pun:( par:{2} pun:) pun:;"},
	{3, 3, "var:{0} _ op:= _ var:{1} _ op:?? _ par:{2} pun:;"},
	{3, 3, "kw:const _ var:{0} _ op:= _ var:{1} _ op:? _ par:{2} _ op:: _ kw:null pun:;"},
	{3, 3, "var:{0} pun:. fn:on pun:( str:{'1} pun:, _ par:{2} pun:) pun:;"},
	{3, 3, "kw:return _ var:{0} pun:. fn:{1} pun:( par:{2} pun:) pun:;"},
	{4, 99, "kw:let _ var:{0} _ op:= _ fn:{1} pun:( par:{2..} pun:) pun:;"},
	{4, 4, "cls:{0^} pun:. fn:{1} pun:( par:{2} pun:, _ par:{3} pun:) pun:;"},
	{4, 4, "kw:await _ var:{0} pun:. fn:{1} pun:( pun:{ _ pr:{2} pun:: _ par:{3} _ pun:} pun:) pun:;"},
	{4, 4, "var:{0} pun:. fn:{1} pun:( pun:) pun:. fn:{2} pun:( par:{3} pun:) pun:;"},
	{4, 4, "kw:const _ var:{0} _ op:= _ pun:[ str:{'1} pun:, _ str:{'2} pun:, _ str:{'3} pun:] pun:;"},
	{4, 4, "kw:if _ pun:( var:{0} _ op:&& _ var:{1} pun:) _ fn:{2} pun:( par:{3} pun:) pun:;"},
	{5, 99, "kw:let _ var:{0} _ op:= _ fn:{1} pun:( par:{2} pun:, _ fn:{3} pun:( par:{4..} pun:) pun:) pun:;"},
	{5, 99, "cls:{0^} pun:. fn:{1} pun:( par:{2} pun:, _ pun:{ _ pr:{3} pun:: _ str:{'4..} _ pun:} pun:) pun:;"},
	{5, 99, "kw:await _ var:{0} pun:. fn:{1} pun:( str:{'2..} pun:) pun:;"},
	{5, 99, "kw:return _ var:{0} _ op:? _ par:{1..2} _ op:: _ par:{3..} pun:;"},
	{5, 99, "cls:console pun:. fn:log pun:( str:{`0..} pun:) pun:;"},
	{6, 99, "var:{0} pun:. fn:{1} pun:( par:{2} pun:) NL > pun:. fn:then pun:( pun:( par:{3..4} pun:) _ op:=> _ str:{'5..} pun:) pun:;"},
	{7, 99, "kw:const _ var:{0} _ op:= _ kw:await _ var:{1} pun:. fn:{2} pun:( NL > par:{3..5} pun:, NL str:{'6..} NL < pun:) pun:;"},
	{7, 99, "kw:const _ pun:{ _ pr:{0} pun:, _ pr:{1} _ pun:} _ op:= _ kw:await _ fn:{2} pun:( NL > str:{'3..5} pun:, NL par:{6..} NL < pun:) pun:;"},
	{8, 99, "cls:{0^} pun:. fn:{1} pun:( NL > par:{2} pun:, NL pun:{ _ pr:{3} pun:: _ str:{'4..5} pun:, _ pr:{6} pun:: _ par:{7..} _ pun:} NL < pun:) pun:;"},
}

func clampF(v, a, b float64) float64 {
	return math.Min(b, math.Max(a, v))
}

func mixF(a, b, t float64) float64 {
	return a + (b-a)*t
}

func smoothF(t float64) float64 {
	t = clampF(t, 0, 1)
	return t * t * (3 - 2*t)
}

type rng struct{ state uint32 }

func newRng(seed uint32) *rng {
	if seed == 0 {
		seed = 0x9e3779b9
	}
	return &rng{state: seed}
}

func (r *rng) next() float64 {
	r.state ^= r.state << 13
	r.state ^= r.state >> 17
	r.state ^= r.state << 5
	return float64(r.state) / 4294967296.0
}

func hashSeed(s string) uint32 {
	h := fnv.New32a()
	h.Write([]byte(s))
	return h.Sum32()
}

type codeWord struct {
	raw, id, capID string
}

func cleanID(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func prepWords(text string) []codeWord {
	replacer := strings.NewReplacer("(", " ", ")", " ", "[", " ", "]", " ", "{", " ", "}", " ", "\"", " ")
	var out []codeWord
	for _, part := range strings.Fields(replacer.Replace(text)) {
		id := cleanID(part)
		if id == "" {
			continue
		}
		raw := strings.Trim(strings.ToLower(strings.ReplaceAll(part, "’", "'")), ".,!?;:'")
		if raw == "" {
			raw = id
		}
		if id[0] >= '0' && id[0] <= '9' {
			id = "_" + id
		}
		capID := strings.ToUpper(id[:1]) + id[1:]
		out = append(out, codeWord{raw: raw, id: id, capID: capID})
	}
	return out
}

type codeToken struct {
	text     string
	role     string
	wi, wiTo int
	c0, c1   int
	err      bool
	pop      []string
	t0, t1   float64
}

type docLine struct {
	ind          int
	tokens       []codeToken
	text         string
	x0           float64
	times        []float64
	t0, t1, born float64
	unit         int
	closer       bool
	roll         float64
	pitch        float64
	yaw          float64
}

type codeUnit struct {
	time, end float64
	words     []codeWord
}

var placeholderRe = regexp.MustCompile(`^\{([='` + "`" + `]?)(\d+)(?:(\.\.)(\d*))?(\^?)\}$`)

func expandTpl(tpl string, ws []codeWord) []docLine {
	n := len(ws)
	lines := []docLine{{ind: 0}}
	ind := 0
	cur := func() *docLine { return &lines[len(lines)-1] }
	for _, part := range strings.Split(tpl, " ") {
		if part == "" {
			continue
		}
		if part == "NL" {
			lines = append(lines, docLine{ind: ind})
			continue
		}
		if part == ">" || part == "<" {
			if part == ">" {
				ind++
			} else {
				ind--
			}
			cur().ind = ind
			continue
		}
		if part == "_" {
			cur().tokens = append(cur().tokens, codeToken{text: " ", role: "sp", wi: -1, wiTo: -1})
			continue
		}
		colon := strings.Index(part, ":")
		role := part[:colon]
		body := part[colon+1:]
		ph := placeholderRe.FindStringSubmatch(body)
		if ph == nil {
			cur().tokens = append(cur().tokens, codeToken{text: body, role: role, wi: -1, wiTo: -1})
			continue
		}
		a, _ := strconv.Atoi(ph[2])
		b := a
		if ph[3] != "" {
			if ph[4] != "" {
				b, _ = strconv.Atoi(ph[4])
			} else {
				b = n - 1
			}
		}
		if a > n-1 {
			a = n - 1
		}
		if b > n-1 {
			b = n - 1
		}
		if b < a {
			b = a
		}
		slice := ws[a : b+1]
		var text string
		if ph[1] != "" {
			raws := make([]string, len(slice))
			for i, w := range slice {
				raws[i] = w.raw
			}
			joined := strings.Join(raws, " ")
			q := ""
			if ph[1] == "'" {
				q = "'"
				if strings.Contains(joined, "'") {
					q = "\""
				}
			} else if ph[1] == "`" {
				q = "`"
			}
			text = q + joined + q
		} else if a == b {
			if ph[5] == "^" {
				text = slice[0].capID
			} else {
				text = slice[0].id
			}
		} else {
			pieces := make([]string, len(slice))
			for i, w := range slice {
				if i == 0 {
					pieces[i] = w.id
				} else {
					pieces[i] = w.capID
				}
			}
			text = strings.Join(pieces, "")
		}
		cur().tokens = append(cur().tokens, codeToken{text: text, role: role, wi: a, wiTo: b})
	}
	return lines
}

func condTpl(a, n int) string {
	c := n - a
	switch {
	case c <= 1:
		return fmt.Sprintf("var:{%d}", a)
	case c == 2:
		return fmt.Sprintf("var:{%d} pun:. pr:{%d}", a, a+1)
	case c == 3:
		return fmt.Sprintf("var:{%d} _ op:&& _ var:{%d} pun:. fn:{%d} pun:( pun:)", a, a+1, a+2)
	case c == 4:
		return fmt.Sprintf("var:{%d} _ op:&& _ var:{%d} pun:. fn:{%d} pun:( par:{%d} pun:)", a, a+1, a+2, a+3)
	default:
		return fmt.Sprintf("var:{%d} _ op:&& _ var:{%d} pun:. fn:{%d} pun:( par:{%d} pun:, _ par:{%d..} pun:)", a, a+1, a+2, a+3, a+4)
	}
}

func headerTpl(kind string, n int) (string, string) {
	switch kind {
	case "if":
		return "kw:if _ pun:( " + condTpl(0, n) + " pun:) _ pun:{", "}"
	case "while":
		return "kw:while _ pun:( " + condTpl(0, n) + " pun:) _ pun:{", "}"
	case "for":
		extra := ""
		if n > 3 {
			extra = "par:{3..} "
		}
		return "kw:for _ pun:( kw:const _ par:{0} _ kw:of _ var:{1} pun:. fn:{2} pun:( " + extra + "pun:) pun:) _ pun:{", "}"
	case "on":
		return "var:{0} pun:. fn:on pun:( str:{'1} pun:, _ pun:( par:{2..} pun:) _ op:=> _ pun:{", "});"
	case "async":
		return "kw:const _ var:{0} _ op:= _ kw:async _ pun:( par:{1..} pun:) _ op:=> _ pun:{", "};"
	case "fn":
		return "kw:function _ fn:{0} pun:( par:{1..} pun:) _ pun:{", "}"
	case "ctrlIf":
		return "kw:if _ pun:( " + condTpl(1, n) + " pun:) _ pun:{", "}"
	case "ctrlWhile":
		return "kw:while _ pun:( " + condTpl(1, n) + " pun:) _ pun:{", "}"
	}
	return "kw:if _ pun:( " + condTpl(0, n) + " pun:) _ pun:{", "}"
}

func closerLine(text string, ind int) docLine {
	line := docLine{ind: ind, closer: true}
	for _, ch := range text {
		role := "pun"
		if ch == ' ' {
			role = "sp"
		} else if unicode.IsDigit(ch) {
			role = "num"
		}
		line.tokens = append(line.tokens, codeToken{text: string(ch), role: role, wi: -1, wiTo: -1})
	}
	return line
}

func pickHeaderKind(words []codeWord, r *rng, depth int) string {
	n := len(words)
	if n >= 2 && ctrlIfWords[words[0].id] {
		return "ctrlIf"
	}
	if n >= 2 && ctrlWhileWords[words[0].id] {
		return "ctrlWhile"
	}
	pool := []string{"if", "while"}
	if n >= 3 {
		pool = append(pool, "for", "on", "on")
	}
	if n >= 2 {
		pool = append(pool, "async", "fn")
	}
	if depth > 0 {
		return pool[int(r.next()*2)]
	}
	return pool[int(r.next()*float64(len(pool)))]
}

type compiledDoc struct {
	units []codeUnit
	lines []docLine
}

func compileDoc(src []lyricLine, start float64, fnName string, seed uint32) compiledDoc {
	r := newRng(seed)
	var units []codeUnit
	var doc []docLine
	head := docLine{ind: 0, unit: -1, tokens: []codeToken{
		{text: "export", role: "kw", wi: -1, wiTo: -1},
		{text: " ", role: "sp", wi: -1, wiTo: -1},
		{text: "function", role: "kw", wi: -1, wiTo: -1},
		{text: " ", role: "sp", wi: -1, wiTo: -1},
		{text: fnName, role: "fn", wi: -1, wiTo: -1},
		{text: "(", role: "pun", wi: -1, wiTo: -1},
		{text: ")", role: "pun", wi: -1, wiTo: -1},
		{text: " ", role: "sp", wi: -1, wiTo: -1},
		{text: "{", role: "pun", wi: -1, wiTo: -1},
	}}
	doc = append(doc, head)
	vocabSet := map[string]bool{}
	for _, l := range src {
		for _, w := range prepWords(l.text) {
			if len(w.id) >= 5 {
				vocabSet[w.id] = true
			}
		}
	}
	var vocab []string
	for v := range vocabSet {
		vocab = append(vocab, v)
	}
	sort.Strings(vocab)
	seen := map[string]bool{}
	var stack []string
	since := 0
	lastTpl := ""
	for i, l := range src {
		words := prepWords(l.text)
		if len(words) == 0 {
			continue
		}
		end := l.at.Seconds() + 4
		if i+1 < len(src) {
			end = src[i+1].at.Seconds()
		}
		unit := codeUnit{time: l.at.Seconds() - start, end: end - start, words: words}
		unitIdx := len(units)
		units = append(units, unit)
		gap := 99.0
		if i > 0 {
			gap = l.at.Seconds() - src[i-1].at.Seconds()
		}
		ids := make([]string, len(words))
		allAdlib := true
		for k, w := range words {
			ids[k] = w.id
			if !adlibWords[w.id] {
				allAdlib = false
			}
		}
		key := strings.Join(ids, " ")
		dup := seen[key]
		seen[key] = true
		fresh := unitIdx == 0 || gap > 1.8 || since >= 5
		if fresh {
			for len(stack) > 0 {
				closer := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				cl := closerLine(closer, 1+len(stack))
				cl.unit = unitIdx
				doc = append(doc, cl)
			}
			since = 0
		}
		depth := len(stack)
		var tpl, close string
		if allAdlib || dup {
			tpl = "cm:// _ cmt:{=0..}"
		} else if len(words) >= 2 && depth < 3 && (fresh || (depth == 1 && since >= 2 && len(words) >= 3 && r.next() < 0.3) || ctrlIfWords[words[0].id] || ctrlWhileWords[words[0].id]) {
			tpl, close = headerTpl(pickHeaderKind(words, r, depth), len(words))
		} else {
			var pool []string
			for _, s := range statementTpls {
				if len(words) >= s.min && len(words) <= s.max && s.tpl != lastTpl {
					pool = append(pool, s.tpl)
				}
			}
			if len(pool) == 0 {
				for _, s := range statementTpls {
					if len(words) >= s.min && len(words) <= s.max {
						pool = append(pool, s.tpl)
					}
				}
			}
			tpl = pool[int(r.next()*float64(len(pool)))]
		}
		lastTpl = tpl
		body := expandTpl(tpl, words)
		if close != "" {
			stack = append(stack, close)
		}
		since++
		for _, bl := range body {
			bl.ind += 1 + depth
			bl.unit = unitIdx
			for ti := range bl.tokens {
				tok := &bl.tokens[ti]
				if tok.wi < 0 || tok.wi != tok.wiTo {
					continue
				}
				w := words[tok.wi]
				if reservedWords[w.id] && (tok.role == "var" || tok.role == "par" || tok.role == "cls") {
					tok.err = true
				}
				if tok.role == "fn" && !tok.err && len(tok.text) >= 5 && r.next() < 0.5 {
					f := tok.text[0]
					if f >= 'A' && f <= 'Z' {
						f += 32
					}
					var picks []string
					for _, v := range vocab {
						if v[0] == f && v != strings.ToLower(tok.text) {
							picks = append(picks, v)
						}
					}
					picks = append(picks, builtinWords[f]...)
					picks = append(picks, "toString", "valueOf")
					for _, p := range picks {
						dupPick := false
						for _, d := range tok.pop {
							if d == p {
								dupPick = true
							}
						}
						if !dupPick && !strings.EqualFold(p, tok.text) {
							tok.pop = append(tok.pop, p)
						}
						if len(tok.pop) == 2 {
							break
						}
					}
				}
			}
			doc = append(doc, bl)
		}
	}
	for len(stack) > 0 {
		closer := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		cl := closerLine(closer, 1+len(stack))
		cl.unit = -2
		doc = append(doc, cl)
	}
	last := closerLine("}", 0)
	last.unit = -2
	doc = append(doc, last)
	brackets := map[string]string{"(": ")", "[": "]", "{": "}"}
	depth := 0
	for li := range doc {
		line := &doc[li]
		line.x0 = float64(line.ind) * indentCols
		col := 0
		for ti := range line.tokens {
			tok := &line.tokens[ti]
			if tok.role == "pun" && len(tok.text) == 1 {
				if _, ok := brackets[tok.text]; ok {
					tok.role = fmt.Sprintf("b%d", depth%3)
					depth++
				} else if strings.ContainsRune(")]}", rune(tok.text[0])) && depth > 0 {
					depth--
					tok.role = fmt.Sprintf("b%d", depth%3)
				}
			}
			tok.c0 = col
			col += len([]rune(tok.text))
			tok.c1 = col
		}
		var sb strings.Builder
		for _, tok := range line.tokens {
			sb.WriteString(tok.text)
		}
		line.text = sb.String()
	}
	return compiledDoc{units: units, lines: doc}
}

func syllableCount(s string) int {
	n := 0
	inVowel := false
	for _, r := range s {
		v := strings.ContainsRune("aeiouy", r)
		if v && !inVowel {
			n++
		}
		inVowel = v
	}
	if n < 1 {
		n = 1
	}
	return n
}

type wordWindow struct{ a, b float64 }

func wordWindows(u codeUnit) []wordWindow {
	n := len(u.words)
	weights := make([]float64, n)
	total := 0.0
	syl := 0
	for i, w := range u.words {
		s := syllableCount(w.raw)
		syl += s
		weights[i] = float64(s) + 0.07*float64(len(w.raw))
		if i == n-1 {
			weights[i] *= 1.4
		}
		total += weights[i]
	}
	span := clampF(u.end-u.time-0.15, 0.4, math.Max(1.2, float64(syl)*0.55+0.6))
	out := make([]wordWindow, n)
	acc := 0.0
	for i, w := range weights {
		a := u.time + acc/total*span
		acc += w
		out[i] = wordWindow{a: a, b: u.time + acc/total*span}
	}
	return out
}

type charEvent struct {
	li, col, unit int
	t             float64
	anch          bool
}

func buildTimeline(doc []docLine, units []codeUnit, dur float64) (gaps [][2]float64, firstBorn float64) {
	wins := make([][]wordWindow, len(units))
	for i, u := range units {
		wins[i] = wordWindows(u)
	}
	var ev []charEvent
	for li := range doc {
		line := &doc[li]
		line.times = make([]float64, len([]rune(line.text)))
		for _, tok := range line.tokens {
			base := len(ev)
			for k := 0; k < tok.c1-tok.c0; k++ {
				ev = append(ev, charEvent{li: li, col: tok.c0 + k, unit: line.unit})
			}
			if line.unit >= 0 && tok.wi >= 0 {
				total := tok.c1 - tok.c0
				spanStart := wins[line.unit][tok.wi].a
				spanEnd := wins[line.unit][tok.wiTo].b
				step := clampF((spanEnd-spanStart)*0.9/float64(total), 0.018, 0.12)
				for k := 0; k < total; k++ {
					ev[base+k].t = spanStart + float64(k)*step
					ev[base+k].anch = true
				}
			}
		}
	}
	prev := math.Inf(-1)
	lastAnchor := 0.0
	for i := range ev {
		if ev[i].anch {
			ev[i].t = math.Max(ev[i].t, prev+0.012)
			prev = ev[i].t
			lastAnchor = ev[i].t
		}
	}
	i := 0
	for i < len(ev) {
		e := ev[i]
		if e.anch || e.unit < 0 {
			i++
			continue
		}
		j := i
		for j+1 < len(ev) && !ev[j+1].anch && ev[j+1].unit == e.unit {
			j++
		}
		if j+1 < len(ev) && ev[j+1].anch && ev[j+1].unit == e.unit {
			tEnd := ev[j+1].t - 0.03
			for q := j; q >= i; q-- {
				ev[q].t = tEnd
				tEnd -= 0.02
			}
		} else {
			before := units[e.unit].time
			if i > 0 && ev[i-1].unit == e.unit {
				before = ev[i-1].t
			}
			for q := i; q <= j; q++ {
				ev[q].t = before + 0.04 + float64(q-i)*0.022
			}
		}
		i = j + 1
	}
	lastUnitEnd := 0.0
	for _, u := range units {
		lastUnitEnd = math.Max(lastUnitEnd, u.time+0.3)
	}
	tailT := math.Max(lastAnchor+0.5, math.Min(lastUnitEnd+0.4, dur-1.7))
	for idx := range ev {
		if ev[idx].unit == -1 {
			ev[idx].t = -9
		} else if ev[idx].unit == -2 {
			ev[idx].t = tailT
			tailT += 0.07
		}
	}
	prev = math.Inf(-1)
	for idx := range ev {
		ev[idx].t = math.Max(ev[idx].t, prev+0.004)
		prev = ev[idx].t
		doc[ev[idx].li].times[ev[idx].col] = ev[idx].t
	}
	for li := range doc {
		line := &doc[li]
		for ti := range line.tokens {
			tok := &line.tokens[ti]
			tok.t0 = line.times[tok.c0]
			tok.t1 = line.times[tok.c1-1]
		}
		line.t0 = math.Inf(1)
		line.t1 = math.Inf(-1)
		for _, t := range line.times {
			line.t0 = math.Min(line.t0, t)
			line.t1 = math.Max(line.t1, t)
		}
		if line.unit == -1 {
			line.born = -10
		} else {
			line.born = line.t0 - 0.14
		}
	}
	for li := 1; li < len(doc); li++ {
		doc[li].born = math.Max(doc[li].born, doc[li-1].born)
	}
	unitEnd := make([]float64, len(units))
	unitStart := make([]float64, len(units))
	for u := range units {
		unitStart[u] = math.Inf(1)
	}
	for _, line := range doc {
		if line.unit >= 0 {
			unitEnd[line.unit] = math.Max(unitEnd[line.unit], line.t1)
			unitStart[line.unit] = math.Min(unitStart[line.unit], line.born)
		}
	}
	for u := 0; u+1 < len(units); u++ {
		a := unitEnd[u] + 0.3
		b := unitStart[u+1] - 0.45
		if b-a >= 1.0 {
			gaps = append(gaps, [2]float64{a, b})
		}
	}
	firstBorn = 0.5
	if len(doc) > 1 {
		firstBorn = doc[1].born
	}
	return gaps, firstBorn
}

func buildStyles(doc []docLine, units []codeUnit, seed uint32) {
	r := newRng(seed ^ 0x2f6b9d)
	sign := 1.0
	if r.next() < 0.5 {
		sign = -1
	}
	pitch, yaw, mag := 0.03, 0.1, 0.06
	for li := range doc {
		line := &doc[li]
		if line.unit >= 0 && !line.closer {
			sign = -sign
			if line.unit == 0 || units[line.unit].time-units[line.unit-1].end > 1.8 {
				pitch = (r.next() - 0.4) * 0.08
				yawSign := 1.0
				if r.next() < 0.5 {
					yawSign = -1
				}
				yaw = yawSign * (0.05 + r.next()*0.1)
				mag = 0.045 + r.next()*0.05
			}
		}
		line.roll = sign*mag + (r.next()-0.5)*0.03
		line.pitch = pitch + (r.next()-0.5)*0.025
		line.yaw = yaw + (r.next()-0.5)*0.05
	}
}

type springVal struct{ x, v float64 }

func springStep(o *springVal, target, w, dt float64) {
	f := 1 + 2*dt*w
	oo := w * w
	hoo := dt * oo
	hhoo := dt * hoo
	det := 1 / (f + hhoo)
	nx := (f*o.x + dt*o.v + hhoo*target) * det
	o.v = (o.v + hoo*(target-o.x)) * det
	o.x = nx
}

type camera struct {
	fx, fy, z, roll, pitch, yaw float64
	pull, out, intro, dof       float64
	caretLine, caretCol         int
	caretLast                   float64
}

type projector func(x, y float64) (float64, float64, float64)

func makeProj(cam camera) projector {
	cr, sr := math.Cos(cam.roll), math.Sin(cam.roll)
	cp, sp := math.Cos(cam.pitch), math.Sin(cam.pitch)
	cy, sy := math.Cos(cam.yaw), math.Sin(cam.yaw)
	r00 := cy*cr - sy*sp*sr
	r01 := -cp * sr
	r10 := cy*sr + sy*sp*cr
	r11 := cp * cr
	r20 := -sy * cp
	r21 := sp
	focal := 1.15 * vidW
	return func(x, y float64) (float64, float64, float64) {
		qx := (x - cam.fx) * cam.z
		qy := (y - cam.fy) * cam.z
		k := focal / math.Max(80, focal+r20*qx+r21*qy)
		return vidW/2 + (r00*qx+r01*qy)*k, vidH/2 + (r10*qx+r11*qy)*k, k * cam.z
	}
}

type faces struct {
	code, codeItalic, ui, uiBold, hud font.Face
}

func loadFace(ttf []byte, size float64) (font.Face, error) {
	f, err := opentype.Parse(ttf)
	if err != nil {
		return nil, err
	}
	return opentype.NewFace(f, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingFull})
}

type particle struct {
	x, y, r, vy, ph, a float64
	sprite             int
	front              bool
}

type scene struct {
	style     lyricStyle
	doc       []docLine
	units     []codeUnit
	gaps      [][2]float64
	cw        float64
	faces     faces
	bg        *image.RGBA
	vig       []uint8
	particles []particle
	title     string
	fileTab   string
	fnName    string
	mapX      float64
	zMacro    float64
	zFit      float64
	docCx     float64
	docCy     float64
	titleX    float64
	titleY    float64
	introEnd  float64
	dur       float64
	dir       struct {
		fx, fy, lz, roll, pitch, yaw springVal
		seen                         int
		rnd                          *rng
	}
}

func nameParts(track string) (fn, file string) {
	ws := prepWords(track)
	if len(ws) > 5 {
		ws = ws[:5]
	}
	if len(ws) == 0 {
		return "lyrics", "lyrics"
	}
	var fnB strings.Builder
	var fileParts []string
	for i, w := range ws {
		if i == 0 {
			fnB.WriteString(w.id)
		} else {
			fnB.WriteString(w.capID)
		}
		fileParts = append(fileParts, w.id)
	}
	return fnB.String(), strings.Join(fileParts, "-")
}

func makeBackground(style lyricStyle) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, vidW, vidH))
	top := [3]float64{11, 9, 34}
	mid := [3]float64{6, 5, 15}
	bot := [3]float64{3, 2, 8}
	if style == styleCinematic {
		top = [3]float64{26, 4, 6}
		mid = [3]float64{12, 2, 4}
		bot = [3]float64{4, 1, 2}
	}
	for y := 0; y < vidH; y++ {
		t := float64(y) / vidH
		var c [3]float64
		if t < 0.55 {
			k := t / 0.55
			for i := 0; i < 3; i++ {
				c[i] = mixF(top[i], mid[i], k)
			}
		} else {
			k := (t - 0.55) / 0.45
			for i := 0; i < 3; i++ {
				c[i] = mixF(mid[i], bot[i], k)
			}
		}
		for x := 0; x < vidW; x++ {
			o := img.PixOffset(x, y)
			img.Pix[o] = uint8(c[0])
			img.Pix[o+1] = uint8(c[1])
			img.Pix[o+2] = uint8(c[2])
			img.Pix[o+3] = 255
		}
	}
	glows := []struct {
		x, y, r float64
		col     [3]float64
		a       float64
	}{
		{0.88, 0.14, 0.75, [3]float64{120, 70, 255}, 0.2},
		{0.06, 0.86, 0.65, [3]float64{0, 190, 255}, 0.12},
		{0.5, 0.5, 0.55, [3]float64{60, 70, 200}, 0.08},
	}
	if style == styleCinematic {
		glows = []struct {
			x, y, r float64
			col     [3]float64
			a       float64
		}{
			{0.85, 0.12, 0.8, [3]float64{255, 30, 40}, 0.22},
			{0.08, 0.88, 0.7, [3]float64{200, 20, 30}, 0.14},
			{0.5, 0.45, 0.6, [3]float64{160, 25, 35}, 0.1},
		}
	}
	for _, g := range glows {
		cx, cy, rad := g.x*vidW, g.y*vidH, g.r*vidH
		x0 := int(math.Max(0, cx-rad))
		x1 := int(math.Min(vidW-1, cx+rad))
		y0 := int(math.Max(0, cy-rad))
		y1 := int(math.Min(vidH-1, cy+rad))
		for y := y0; y <= y1; y++ {
			for x := x0; x <= x1; x++ {
				d := math.Hypot(float64(x)-cx, float64(y)-cy) / rad
				if d >= 1 {
					continue
				}
				k := g.a * (1 - d) * (1 - d)
				o := img.PixOffset(x, y)
				for i := 0; i < 3; i++ {
					v := float64(img.Pix[o+i]) + g.col[i]*k
					if v > 255 {
						v = 255
					}
					img.Pix[o+i] = uint8(v)
				}
			}
		}
	}
	return img
}

func makeVignette() []uint8 {
	vig := make([]uint8, vidW*vidH)
	for y := 0; y < vidH; y++ {
		for x := 0; x < vidW; x++ {
			dx := (float64(x) - vidW/2) / (vidW / 2)
			dy := (float64(y) - vidH/2) / (vidH / 2)
			r := math.Sqrt(dx*dx*0.9 + dy*dy*0.55)
			v := 1 - 0.62*smoothF((r-0.38)/0.95)
			vig[y*vidW+x] = uint8(v * 255)
		}
	}
	return vig
}

func shortTrack(track string) string {
	if idx := strings.Index(track, " ("); idx >= 0 {
		track = track[:idx]
	}
	return strings.TrimSpace(track)
}

func newScene(title string, src []lyricLine, start, dur float64, seed uint32, style lyricStyle) (*scene, error) {
	code, err := loadFace(gomono.TTF, fontSize)
	if err != nil {
		return nil, err
	}
	codeItalic, err := loadFace(gomonoitalic.TTF, fontSize)
	if err != nil {
		return nil, err
	}
	ui, err := loadFace(goregular.TTF, fontSize)
	if err != nil {
		return nil, err
	}
	uiBold, err := loadFace(gobold.TTF, fontSize)
	if err != nil {
		return nil, err
	}
	hud, err := loadFace(goregular.TTF, 21)
	if err != nil {
		return nil, err
	}
	cw := float64(font.MeasureString(code, "M").Ceil())
	track := title
	if idx := strings.Index(title, " - "); idx >= 0 {
		track = title[:idx]
	}
	fnName, fileBase := nameParts(track)
	compiled := compileDoc(src, start, "ayaz", seed)
	doc := compiled.lines
	units := compiled.units
	if len(units) == 0 {
		return nil, fmt.Errorf("no lyrics")
	}
	gaps, firstBorn := buildTimeline(doc, units, dur)
	buildStyles(doc, units, seed)
	maxCols := 24.0
	for _, line := range doc {
		maxCols = math.Max(maxCols, line.x0+float64(len([]rune(line.text))))
	}
	mapX := (maxCols + 6) * cw
	right := mapX + maxCols*0.45*cw + 3*cw
	top := -5.6 * lineHeight
	bottom := (float64(len(doc)) + 0.6) * lineHeight
	s := &scene{
		style: style,
		doc:   doc, units: units, gaps: gaps, cw: cw,
		faces:    faces{code: code, codeItalic: codeItalic, ui: ui, uiBold: uiBold, hud: hud},
		bg:       makeBackground(style),
		vig:      makeVignette(),
		title:    "@ayazaliofc",
		fileTab:  fileBase + ".ts",
		fnName:   fnName,
		mapX:     mapX,
		zMacro:   0.052 * vidW / cw,
		zFit:     math.Min(0.8*vidH/(bottom-top), 0.8*vidW/(right+5*cw)),
		docCx:    (right - 5*cw) / 2,
		docCy:    (top + bottom) / 2,
		titleX:   7 * cw,
		titleY:   -3.9 * lineHeight,
		introEnd: clampF(firstBorn-0.1, 0.7, 1.6),
		dur:      dur,
	}
	r := newRng(seed ^ 0x1234abc)
	for i := 0; i < 26; i++ {
		s.particles = append(s.particles, particle{
			x: r.next() * vidW, y: r.next() * vidH,
			r: 8 + r.next()*r.next()*70, vy: 6 + r.next()*26,
			ph: r.next() * 6.28, a: 0.05 + r.next()*0.16,
			sprite: int(r.next() * 2), front: r.next() < 0.3,
		})
	}
	if style == styleCinematic {
		for i := 0; i < 80; i++ {
			s.particles = append(s.particles, particle{
				x: r.next() * vidW, y: r.next() * vidH,
				r: 1 + r.next()*3, vy: 3 + r.next()*10,
				ph: r.next() * 6.28, a: 0.1 + r.next()*0.3,
				sprite: int(r.next() * 2), front: r.next() < 0.5,
			})
		}
	}
	s.dir.fx = springVal{x: s.titleX}
	s.dir.fy = springVal{x: s.titleY}
	s.dir.lz = springVal{x: math.Log(s.zMacro * 0.5)}
	s.dir.roll = springVal{x: -0.13}
	s.dir.pitch = springVal{x: -0.05}
	s.dir.yaw = springVal{x: 0.12}
	s.dir.rnd = newRng(seed ^ 0x51ed27)
	return s, nil
}

func (s *scene) caretAt(t float64) (li, col int, last float64) {
	li, col, last = 0, len([]rune(s.doc[0].text)), -9
	for i, line := range s.doc {
		if line.born > t {
			break
		}
		cnt := 0
		for _, ct := range line.times {
			if ct <= t {
				cnt++
			}
		}
		if cnt > 0 {
			li, col = i, cnt
			last = line.times[cnt-1]
		} else if i > li {
			li, col = i, 0
		}
	}
	return li, col, last
}

func (s *scene) pullAt(t float64) float64 {
	p := 0.0
	for _, g := range s.gaps {
		up := smoothF((t - g[0]) / 0.45)
		dn := smoothF((g[1] - t) / 0.45)
		p = math.Max(p, math.Min(up, dn))
	}
	return p
}

func (s *scene) stepCam(t, dt float64) camera {
	carLi, carCol, carLast := s.caretAt(t + 0.2)
	_, _, _ = carCol, carLast, carLi
	lookLi, lookCol, _ := s.caretAt(t + 0.27)
	pull := s.pullAt(t)
	out := smoothF((t - (s.dur - 2.3)) / 1.5)
	intro := 1 - smoothF(t/s.introEnd)
	for s.dir.seen+1 < len(s.doc) && s.doc[s.dir.seen+1].born <= t+0.2 {
		s.dir.seen++
		line := s.doc[s.dir.seen]
		k := 1.0
		if line.closer {
			k = 0.25
		}
		sgn := 1.0
		if line.roll < 0 {
			sgn = -1
		}
		if s.style == styleCinematic {
			k *= 0.35
		}
		s.dir.roll.v += -sgn * 3.6 * k
		s.dir.pitch.v += (s.dir.rnd.next() - 0.5) * 2.4 * k
		s.dir.yaw.v += (s.dir.rnd.next() - 0.5) * 3.4 * k
		s.dir.lz.v += 1.4 * k
	}
	bass := 0.5 + 0.3*math.Sin(t*2*math.Pi*1.9)
	zt := s.zMacro * mixF(1, 0.4, pull) * mixF(1, s.zFit/s.zMacro, out) * mixF(1, 0.5, intro) * (1 + 0.03*bass + 0.012*math.Sin(t*0.9))
	if s.style == styleCinematic {
		zt *= 1.12 + 0.1*math.Sin(t*0.32) + 0.05*math.Sin(t*0.11+1.7)
	}
	zFocus := s.zMacro * mixF(1, 0.4, pull)
	lookLine := s.doc[lookLi]
	cx := (lookLine.x0 + float64(lookCol)) * s.cw
	sx := lookLine.x0 * s.cw
	fxT := math.Max(cx-0.08*vidW/zFocus, sx+0.42*vidW/zFocus)
	fyT := float64(carLi)*lineHeight - 0.28*fontSize - pull*2.1*lineHeight
	fxT = mixF(fxT, s.docCx, pull*0.45)
	fxT = mixF(fxT, s.docCx, out)
	fyT = mixF(fyT, s.docCy, out)
	fxT = mixF(fxT, s.titleX, intro)
	fyT = mixF(fyT, s.titleY, intro)
	if s.style == styleCinematic {
		fxT += math.Sin(t*0.21) * 2.2 * s.cw * (1 - out) * (1 - intro)
		fyT += math.Sin(t*0.16+0.8) * 0.35 * lineHeight * (1 - out)
	}
	st := s.doc[carLi]
	calm := 1 - out
	rollT := (st.roll*calm - 0.13*intro) * (1 - 0.5*pull)
	pitchT := st.pitch*calm - 0.05*intro - 0.1*pull
	yawT := st.yaw*calm + 0.12*intro + 0.2*pull + 0.05*math.Sin(t*0.7)*out
	errX := math.Abs(fxT-s.dir.fx.x) * math.Exp(s.dir.lz.x)
	fxW, fyW, lzW := 7.5+7*smoothF((errX-0.3*vidW)/(0.7*vidW)), 8.5, 4.6
	if s.style == styleCinematic {
		fxW, fyW, lzW = fxW*0.55, 5.2, 2.4
	}
	springStep(&s.dir.fx, fxT, fxW, dt)
	springStep(&s.dir.fy, fyT, fyW, dt)
	springStep(&s.dir.lz, math.Log(zt), lzW, dt)
	springStep(&s.dir.roll, rollT+0.004*math.Sin(t*1.7), 6.2, dt)
	springStep(&s.dir.pitch, pitchT, 6.2, dt)
	springStep(&s.dir.yaw, yawT, 6.2, dt)
	li, col, last := s.caretAt(t)
	dof := clampF(1-0.78*pull-0.92*out, 0.05, 1)
	if s.style == styleCinematic {
		dof = clampF(dof-0.45*math.Max(0, math.Sin(t*0.45))-0.35*pull, 0.05, 1)
	}
	return camera{
		fx: s.dir.fx.x, fy: s.dir.fy.x, z: math.Exp(s.dir.lz.x),
		roll: s.dir.roll.x, pitch: s.dir.pitch.x, yaw: s.dir.yaw.x,
		pull: pull, out: out, intro: intro,
		dof:       dof,
		caretLine: li, caretCol: col, caretLast: last,
	}
}

func blendPixel(img *image.RGBA, x, y int, col [3]uint8, alpha float64) {
	if x < 0 || x >= vidW || y < 0 || y >= vidH || alpha <= 0 {
		return
	}
	if alpha > 1 {
		alpha = 1
	}
	o := img.PixOffset(x, y)
	for i := 0; i < 3; i++ {
		img.Pix[o+i] = uint8(float64(img.Pix[o+i])*(1-alpha) + float64(col[i])*alpha)
	}
	img.Pix[o+3] = 255
}

func addPixel(img *image.RGBA, x, y int, col [3]uint8, alpha float64) {
	if x < 0 || x >= vidW || y < 0 || y >= vidH || alpha <= 0 {
		return
	}
	o := img.PixOffset(x, y)
	for i := 0; i < 3; i++ {
		v := float64(img.Pix[o+i]) + float64(col[i])*alpha
		if v > 255 {
			v = 255
		}
		img.Pix[o+i] = uint8(v)
	}
	img.Pix[o+3] = 255
}

func fillQuad(img *image.RGBA, p projector, x0, y0, x1, y1 float64, col [3]uint8, alpha float64) {
	pts := [4][2]float64{}
	for i, c := range [][2]float64{{x0, y0}, {x1, y0}, {x1, y1}, {x0, y1}} {
		px, py, _ := p(c[0], c[1])
		pts[i] = [2]float64{px, py}
	}
	minY, maxY := pts[0][1], pts[0][1]
	for _, pt := range pts {
		minY = math.Min(minY, pt[1])
		maxY = math.Max(maxY, pt[1])
	}
	yStart := int(math.Max(0, math.Floor(minY)))
	yEnd := int(math.Min(vidH-1, math.Ceil(maxY)))
	for y := yStart; y <= yEnd; y++ {
		fy := float64(y) + 0.5
		var xs []float64
		for i := 0; i < 4; i++ {
			a := pts[i]
			b := pts[(i+1)%4]
			if (a[1] <= fy && b[1] > fy) || (b[1] <= fy && a[1] > fy) {
				xs = append(xs, a[0]+(fy-a[1])/(b[1]-a[1])*(b[0]-a[0]))
			}
		}
		if len(xs) < 2 {
			continue
		}
		sort.Float64s(xs)
		xStart := int(math.Max(0, math.Floor(xs[0])))
		xEnd := int(math.Min(vidW-1, math.Ceil(xs[len(xs)-1])))
		for x := xStart; x <= xEnd; x++ {
			blendPixel(img, x, y, col, alpha)
		}
	}
}

func warpImage(dst *image.RGBA, p projector, src *image.RGBA, docX, docY, docW, docH float64) {
	p0x, p0y, _ := p(docX, docY)
	p1x, p1y, _ := p(docX+docW, docY)
	p2x, p2y, _ := p(docX, docY+docH)
	if p0y > vidH+200 && p2y > vidH+200 {
		return
	}
	if p0y < -200 && p2y < -200 {
		return
	}
	if p0x > vidW+200 && p1x > vidW+200 {
		return
	}
	if p0x < -200 && p1x < -200 {
		return
	}
	sw := float64(src.Bounds().Dx())
	sh := float64(src.Bounds().Dy())
	min := src.Bounds().Min
	a00, a01 := (p1x-p0x)/sw, (p2x-p0x)/sh
	a10, a11 := (p1y-p0y)/sw, (p2y-p0y)/sh
	m := f64.Aff3{
		a00, a01, p0x - a00*float64(min.X) - a01*float64(min.Y),
		a10, a11, p0y - a10*float64(min.X) - a11*float64(min.Y),
	}
	xdraw.ApproxBiLinear.Transform(dst, m, src, src.Bounds(), draw.Over, nil)
}

func (s *scene) dimImage(img *image.RGBA, alpha float64) {
	if s.style != styleCinematic {
		scaleAlpha(img, alpha)
		return
	}
	if alpha >= 0.999 {
		return
	}
	for i := 0; i < len(img.Pix); i++ {
		img.Pix[i] = uint8(float64(img.Pix[i]) * alpha)
	}
}

func scaleAlpha(img *image.RGBA, alpha float64) {
	if alpha >= 0.999 {
		return
	}
	for i := 3; i < len(img.Pix); i += 4 {
		img.Pix[i] = uint8(float64(img.Pix[i]) * alpha)
	}
}

func (s *scene) textImage(str string, face font.Face, col [3]uint8) *image.RGBA {
	w := font.MeasureString(face, str).Ceil() + 4
	if w < 4 {
		w = 4
	}
	h := int(fontSize * 1.45)
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	d := &font.Drawer{
		Dst:  img,
		Src:  image.NewUniform(color.RGBA{col[0], col[1], col[2], 255}),
		Face: face,
		Dot:  fixed.P(2, int(fontSize)),
	}
	d.DrawString(str)
	return img
}

func (s *scene) drawDocText(dst *image.RGBA, p projector, str string, x, yBase float64, col [3]uint8, alpha float64, face font.Face, scale float64) {
	if alpha < 0.02 || str == "" {
		return
	}
	img := s.textImage(str, face, col)
	s.dimImage(img, alpha)
	docW := float64(img.Bounds().Dx()) * scale
	docH := float64(img.Bounds().Dy()) * scale
	warpImage(dst, p, img, x, yBase-fontSize*scale, docW, docH)
}

func brightAt(d float64) float64 {
	if d < 0.55 {
		return 1
	}
	return 0.38 + 0.62*math.Exp(-(d-0.55)*0.45)
}

func (s *scene) pal(role string) [3]uint8 {
	if s.style == styleCinematic {
		if c, ok := redPalette[role]; ok {
			return c
		}
	}
	return palette[role]
}

func (s *scene) lineImage(line *docLine, t float64) *image.RGBA {
	cnt := 0
	for _, ct := range line.times {
		if ct <= t {
			cnt++
		}
	}
	if cnt <= 0 {
		return nil
	}
	totalCols := line.x0 + float64(len([]rune(line.text)))
	w := int(totalCols*s.cw) + 8
	h := int(fontSize * 1.45)
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	runes := []rune(line.text)
	for _, tok := range line.tokens {
		n := cnt - tok.c0
		if n <= 0 {
			continue
		}
		if n > tok.c1-tok.c0 {
			n = tok.c1 - tok.c0
		}
		col := s.pal(tok.role)
		face := s.faces.code
		if tok.role == "cm" || tok.role == "cmt" {
			face = s.faces.codeItalic
		}
		d := &font.Drawer{
			Dst:  img,
			Src:  image.NewUniform(color.RGBA{col[0], col[1], col[2], 255}),
			Face: face,
			Dot:  fixed.P(int((line.x0+float64(tok.c0))*s.cw)+4, int(fontSize)),
		}
		d.DrawString(string(runes[tok.c0 : tok.c0+n]))
		if tok.err && t >= tok.t1+0.25 && cnt >= tok.c1 {
			xa := int((line.x0+float64(tok.c0))*s.cw) + 4
			xb := int((line.x0+float64(tok.c1))*s.cw) + 4
			for x, k := xa, 0; x <= xb; x, k = x+3, k+1 {
				y := int(fontSize*1.3) + 2
				if k%2 == 0 {
					y -= 3
				}
				for dy := 0; dy < 2; dy++ {
					if x >= 0 && x < w && y+dy >= 0 && y+dy < h {
						o := img.PixOffset(x, y+dy)
						img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3] = 255, 77, 109, 242
					}
				}
			}
		}
	}
	for c := 0; c < cnt; c++ {
		age := t - line.times[c]
		if age < 0 || age >= 0.3 {
			continue
		}
		hot := 1 - age/0.3
		role := "pun"
		for _, tok := range line.tokens {
			if c >= tok.c0 && c < tok.c1 {
				role = tok.role
				break
			}
		}
		col := s.pal(role)
		for i := 0; i < 3; i++ {
			col[i] = uint8(float64(col[i]) + (255-float64(col[i]))*hot*0.5)
		}
		hotAlpha := uint8(hot * 255)
		if s.style == styleCinematic {
			hotAlpha = 255
		}
		d := &font.Drawer{
			Dst:  img,
			Src:  image.NewUniform(color.RGBA{col[0], col[1], col[2], hotAlpha}),
			Face: s.faces.code,
			Dot:  fixed.P(int((line.x0+float64(c))*s.cw)+4, int(fontSize)),
		}
		d.DrawString(string(runes[c]))
	}
	return img
}

func (s *scene) drawBand(img *image.RGBA, p projector, cam camera, amt float64) {
	if amt < 0.01 {
		return
	}
	yc := cam.fy
	hh := 0.5 * lineHeight
	xa := cam.fx - 1.6*vidW/cam.z
	xb := cam.fx + 1.6*vidW/cam.z
	steps := 16
	for i := 0; i < steps; i++ {
		k0 := float64(i) / float64(steps)
		k1 := float64(i+1) / float64(steps)
		mid := (k0 + k1) / 2
		alpha := amt * 0.22 * math.Sin(mid*math.Pi)
		y0 := yc - hh*1.25 + k0*2.5*hh
		y1 := yc - hh*1.25 + k1*2.5*hh
		bandCol := [3]uint8{92, 118, 255}
		if s.style == styleCinematic {
			bandCol = [3]uint8{255, 35, 45}
			alpha *= 0.8 + 0.35*math.Sin(cam.fy*0.01)
		}
		fillQuad(img, p, xa, y0, xb, y1, bandCol, alpha)
	}
	edgeCol := [3]uint8{150, 195, 255}
	if s.style == styleCinematic {
		edgeCol = [3]uint8{255, 90, 90}
	}
	for _, y := range []float64{yc - hh*0.82, yc + hh*0.82} {
		fillQuad(img, p, xa, y-1, xb, y+1, edgeCol, 0.5*amt)
	}
}

func (s *scene) drawParticles(img *image.RGBA, t float64, front bool, cam camera) {
	cols := [][3]uint8{{90, 200, 255}, {210, 110, 255}}
	if s.style == styleCinematic {
		cols = [][3]uint8{{255, 90, 90}, {255, 220, 210}}
	}
	for _, pt := range s.particles {
		if pt.front != front {
			continue
		}
		y := math.Mod(math.Mod(pt.y-t*pt.vy, vidH+160)+vidH+160, vidH+160) - 80
		x := pt.x + math.Sin(t*0.4+pt.ph)*24
		if s.style == styleCinematic {
			depth := 0.25
			if front {
				depth = 0.8
			}
			x -= math.Sin(t*0.21) * 26 * depth
			y -= (cam.fy / lineHeight) * 2.5 * depth
			y = math.Mod(math.Mod(y, vidH+160)+vidH+160, vidH+160) - 80
		}
		r := pt.r
		a := pt.a * (0.7 + 0.3*math.Sin(t*0.8+pt.ph))
		x0 := int(math.Max(0, x-r))
		x1 := int(math.Min(vidW-1, x+r))
		y0 := int(math.Max(0, y-r))
		y1 := int(math.Min(vidH-1, y+r))
		for yy := y0; yy <= y1; yy++ {
			for xx := x0; xx <= x1; xx++ {
				d := math.Hypot(float64(xx)-x, float64(yy)-y) / r
				if d >= 1 {
					continue
				}
				addPixel(img, xx, yy, cols[pt.sprite], a*(1-d)*(1-d))
			}
		}
	}
}

func (s *scene) drawChrome(img *image.RGBA, p projector, cam camera) {
	amt := 1 - smoothF((math.Abs(-3.3*lineHeight-cam.fy)/lineHeight-1.5)/3.5)
	if amt < 0.02 {
		return
	}
	tx := -3.2 * s.cw
	titleY := -5.0 * lineHeight
	fileW := float64(font.MeasureString(s.faces.uiBold, s.fileTab).Ceil()) * 0.95
	sepW := float64(font.MeasureString(s.faces.ui, "  —  ").Ceil()) * 0.95
	s.drawDocText(img, p, s.fileTab, tx, titleY, [3]uint8{236, 240, 255}, amt, s.faces.uiBold, 0.95)
	s.drawDocText(img, p, "  —  ", tx+fileW, titleY, [3]uint8{120, 128, 190}, amt, s.faces.ui, 0.95)
	titleShort := s.title
	if len([]rune(titleShort)) > 30 {
		titleShort = string([]rune(titleShort)[:30])
	}
	s.drawDocText(img, p, titleShort, tx+fileW+sepW, titleY, s.pal("kw"), amt, s.faces.uiBold, 0.95)
	tabY := -3.3 * lineHeight
	tabW := float64(font.MeasureString(s.faces.ui, s.fileTab).Ceil()) * 0.8
	fillQuad(img, p, tx, tabY-1.02*lineHeight, tx+tabW+6.4*s.cw, tabY+0.38*lineHeight, [3]uint8{30, 34, 80}, 0.6*amt)
	fillQuad(img, p, tx, tabY-1.02*lineHeight, tx+tabW+6.4*s.cw, tabY-1.02*lineHeight+3, s.pal("fn"), 0.95*amt)
	fillQuad(img, p, tx+0.7*s.cw, tabY-0.68*lineHeight, tx+2.3*s.cw, tabY-0.02*lineHeight, [3]uint8{49, 120, 198}, 0.95*amt)
	s.drawDocText(img, p, "TS", tx+0.78*s.cw, tabY-0.18*lineHeight, [3]uint8{255, 255, 255}, amt, s.faces.uiBold, 0.62)
	s.drawDocText(img, p, s.fileTab, tx+2.9*s.cw, tabY-0.14*lineHeight, [3]uint8{223, 230, 255}, amt, s.faces.ui, 0.8)
	crumbY := -1.7 * lineHeight
	s.drawDocText(img, p, s.fileTab, tx, crumbY, [3]uint8{135, 145, 196}, amt, s.faces.ui, 0.74)
	bx := tx + tabW*0.925 + 0.6*s.cw
	s.drawDocText(img, p, ">", bx, crumbY, [3]uint8{95, 104, 160}, amt, s.faces.code, 0.7)
	fillQuad(img, p, bx+1.5*s.cw, crumbY-0.52*lineHeight, bx+2.1*s.cw, crumbY-0.14*lineHeight, s.pal("kw"), 0.9*amt)
	s.drawDocText(img, p, s.fnName, bx+2.6*s.cw, crumbY, [3]uint8{190, 200, 245}, amt, s.faces.ui, 0.74)
}

func (s *scene) drawGutter(img *image.RGBA, p projector, t float64, cam camera, lo, hi int) {
	for li := lo; li <= hi; li++ {
		line := &s.doc[li]
		if line.born > t {
			continue
		}
		yb := float64(li) * lineHeight
		d := math.Abs(yb-0.28*fontSize-cam.fy) / lineHeight
		b := brightAt(d)
		if b < 0.02 {
			continue
		}
		num := strconv.Itoa(li + 1)
		col := [3]uint8{96, 104, 150}
		if d < 0.55 {
			col = [3]uint8{196, 208, 255}
		}
		s.drawDocText(img, p, num, -(2+float64(len(num)))*s.cw, yb, col, b, s.faces.code, 1)
		if li > 0 {
			fillQuad(img, p, -1.0*s.cw, yb-0.28*fontSize-0.44*lineHeight, -0.84*s.cw, yb-0.28*fontSize+0.44*lineHeight, s.pal("str"), 0.75*b)
		}
		for k := 0; k < line.ind; k++ {
			gx := float64(k)*indentCols*s.cw + 0.3*s.cw
			a := 0.08 * b
			if d < 1.2 {
				a = 0.16 * b
			}
			fillQuad(img, p, gx, yb-0.28*fontSize-0.5*lineHeight, gx+1.6, yb-0.28*fontSize+0.5*lineHeight, [3]uint8{150, 165, 255}, a)
		}
	}
}

func (s *scene) drawMinimap(img *image.RGBA, p projector, t float64, lo, hi int, amt float64) {
	if amt < 0.02 {
		return
	}
	for li := lo; li <= hi; li++ {
		line := &s.doc[li]
		if line.born > t {
			continue
		}
		yb := float64(li)*lineHeight - 0.28*fontSize
		for _, tok := range line.tokens {
			if tok.role == "sp" {
				continue
			}
			x0 := s.mapX + (line.x0+float64(tok.c0))*s.cw*0.45
			fillQuad(img, p, x0, yb-0.17*lineHeight, x0+float64(tok.c1-tok.c0)*s.cw*0.45-1, yb+0.17*lineHeight, s.pal(tok.role), 0.62*amt)
		}
	}
	fillQuad(img, p, s.mapX-0.6*s.cw, -0.6*lineHeight, s.mapX-0.6*s.cw+2, float64(len(s.doc))*lineHeight, [3]uint8{150, 165, 255}, 0.16*amt)
}

func (s *scene) drawPopup(img *image.RGBA, p projector, t float64, cam camera, amt float64) {
	if amt < 0.02 {
		return
	}
	for _, li := range []int{cam.caretLine, cam.caretLine - 1} {
		if li < 0 || li >= len(s.doc) {
			continue
		}
		line := &s.doc[li]
		for _, tok := range line.tokens {
			if len(tok.pop) == 0 {
				continue
			}
			tin := tok.t0 + (tok.t1-tok.t0)*0.35
			tout := tok.t1 + 0.32
			if t < tin || t > tout+0.15 {
				continue
			}
			a := smoothF((t-tin)/0.14) * (1 - smoothF((t-tout)/0.15)) * amt
			if a < 0.02 {
				continue
			}
			rows := append([]string{tok.text}, tok.pop...)
			cols := 0
			for _, r := range rows {
				cols = int(math.Max(float64(cols), float64(len(r))))
			}
			cols += 8
			rh := 0.8 * lineHeight
			x0 := (line.x0+float64(tok.c0))*s.cw - 0.5*s.cw
			y0 := float64(li)*lineHeight + 0.48*lineHeight + (1-a)*8
			x1 := x0 + float64(cols)*s.cw
			y1 := y0 + float64(len(rows))*rh
			fillQuad(img, p, x0-6, y0-6, x1+6, y1+6, s.pal("fn"), 0.1*a)
			fillQuad(img, p, x0, y0, x1, y1, [3]uint8{13, 12, 32}, 0.98*a)
			fillQuad(img, p, x0+1, y0+1, x1-1, y0+rh-1, s.pal("op"), 0.55*a)
			for i, r := range rows {
				ry := y0 + float64(i)*rh
				iconCol := [3]uint8{190, 150, 255}
				textCol := [3]uint8{255, 255, 255}
				kind := "fn"
				if i > 0 {
					iconCol = [3]uint8{140, 110, 220}
					textCol = [3]uint8{210, 218, 255}
					kind = "method"
				}
				fillQuad(img, p, x0+0.5*s.cw, ry+0.22*rh, x0+1.3*s.cw, ry+0.78*rh, iconCol, 0.95*a)
				s.drawDocText(img, p, r, x0+2.0*s.cw, ry+0.7*rh, textCol, a, s.faces.code, 0.82)
				s.drawDocText(img, p, kind, x1-6.2*s.cw, ry+0.7*rh, [3]uint8{150, 160, 215}, a*0.8, s.faces.code, 0.6)
			}
		}
	}
}

func (s *scene) drawCaret(img *image.RGBA, p projector, t float64, cam camera, amt float64) {
	if amt < 0.02 {
		return
	}
	line := &s.doc[cam.caretLine]
	x := (line.x0+float64(cam.caretCol))*s.cw - 1.4
	yb := float64(cam.caretLine) * lineHeight
	idle := t - cam.caretLast
	on := 1.0
	if idle >= 0.5 && int((idle-0.5)*2.3)%2 != 0 {
		on = 0.1
	}
	if s.style == styleCinematic {
		on = 0.25 + 0.75*math.Abs(math.Sin(t*3.4))
	}
	hot := math.Max(0, 1-idle/0.3)
	for _, g := range []struct {
		w   float64
		a   float64
		col [3]uint8
	}{
		{26, 0.035, [3]uint8{80, 150, 255}},
		{14, 0.07, [3]uint8{90, 170, 255}},
		{7, 0.14, [3]uint8{130, 200, 255}},
	} {
		if s.style == styleCinematic {
			g.col = [3]uint8{255, 40, 50}
			g.a *= 2.2
		}
		fillQuad(img, p, x-g.w/2+1.6, yb-0.98*fontSize, x+g.w/2+1.6, yb+0.27*fontSize, g.col, g.a*on*amt*(0.8+0.5*hot))
	}
	caretCol := [3]uint8{255, 255, 255}
	if s.style == styleCinematic {
		caretCol = [3]uint8{255, 60, 70}
	}
	fillQuad(img, p, x, yb-0.98*fontSize, x+3.4, yb+0.27*fontSize, caretCol, 0.98*on*amt)
}

func (s *scene) hudColor(fade float64) color.RGBA {
	if s.style == styleCinematic {
		return color.RGBA{255, 170, 170, uint8(255 * fade)}
	}
	return color.RGBA{190, 200, 255, uint8(128 * fade)}
}

func (s *scene) drawHud(img *image.RGBA, t, fade float64) {
	label := s.title
	if len([]rune(label)) > 44 {
		label = string([]rune(label)[:44])
	}
	w := font.MeasureString(s.faces.hud, label).Ceil()
	d := &font.Drawer{
		Dst:  img,
		Src:  image.NewUniform(s.hudColor(fade)),
		Face: s.faces.hud,
		Dot:  fixed.P((vidW-w)/2, vidH-78),
	}
	d.DrawString(label)
	x0, x1 := int(vidW*0.2), int(vidW*0.8)
	prog := clampF(t/s.dur, 0, 1)
	for x := x0; x < x1; x++ {
		for y := vidH - 56; y < vidH-53; y++ {
			blendPixel(img, x, y, [3]uint8{255, 255, 255}, 0.1*fade)
		}
	}
	px := x0 + int(float64(x1-x0)*prog)
	for x := x0; x < px; x++ {
		k := float64(x-x0) / float64(x1-x0)
		col := [3]uint8{uint8(mixF(199, 95, k)), uint8(mixF(146, 220, k)), 255}
		if s.style == styleCinematic {
			col = [3]uint8{255, uint8(mixF(50, 140, k)), uint8(mixF(60, 120, k))}
		}
		wave := int(math.Sin(float64(x)*0.09-t*14) * 7)
		for y := vidH - 56 + wave; y < vidH-52+wave; y++ {
			blendPixel(img, x, y, col, 0.95*fade)
		}
	}
	for x := px - 1; x < px+2; x++ {
		for y := vidH - 59; y < vidH-50; y++ {
			blendPixel(img, x, y, [3]uint8{255, 255, 255}, 0.95*fade)
		}
	}
}

func (s *scene) finalize(img *image.RGBA, fade, gAmt float64) {
	gw, gh := vidW/8, vidH/8
	glow := make([][3]int32, gw*gh)
	for gy := 0; gy < gh; gy++ {
		for gx := 0; gx < gw; gx++ {
			var acc [3]int32
			for _, off := range [][2]int{{2, 2}, {6, 2}, {2, 6}, {6, 6}} {
				o := ((gy*8+off[1])*vidW + gx*8 + off[0]) * 4
				r, g, b := int32(img.Pix[o]), int32(img.Pix[o+1]), int32(img.Pix[o+2])
				v := r
				if g > v {
					v = g
				}
				if b > v {
					v = b
				}
				if v > 90 {
					k := (v - 90) * 255 / 140
					if k > 255 {
						k = 255
					}
					k = k * k / 255 * 13 / 10
					acc[0] += r * k / 255
					acc[1] += g * k / 255
					acc[2] += b * k / 255
				}
			}
			for i := 0; i < 3; i++ {
				glow[gy*gw+gx][i] = acc[i] / 4
			}
		}
	}
	for pass := 0; pass < 1; pass++ {
		tmp := make([][3]int32, gw*gh)
		for y := 0; y < gh; y++ {
			for x := 0; x < gw; x++ {
				var acc [3]int32
				n := int32(0)
				for dy := -1; dy <= 1; dy++ {
					yy := y + dy
					if yy < 0 || yy >= gh {
						continue
					}
					for dx := -1; dx <= 1; dx++ {
						xx := x + dx
						if xx < 0 || xx >= gw {
							continue
						}
						for i := 0; i < 3; i++ {
							acc[i] += glow[yy*gw+xx][i]
						}
						n++
					}
				}
				for i := 0; i < 3; i++ {
					tmp[y*gw+x][i] = acc[i] / n
				}
			}
		}
		glow = tmp
	}
	gain := int32(gAmt * 256)
	fadeI := int32(fade * 256)
	for y := 0; y < vidH; y++ {
		gy := y / 8
		row := y * vidW
		for x := 0; x < vidW; x++ {
			o := (row + x) * 4
			g := glow[gy*gw+x/8]
			v := int32(s.vig[row+x]) * fadeI / 255
			for i := 0; i < 3; i++ {
				val := (int32(img.Pix[o+i]) + g[i]*gain/256) * v / 256
				if val > 255 {
					val = 255
				}
				img.Pix[o+i] = uint8(val)
			}
			img.Pix[o+3] = 255
		}
	}
}

func thickLine(img *image.RGBA, x0, y0, x1, y1, w float64, col [3]uint8, alpha float64) {
	steps := int(math.Hypot(x1-x0, y1-y0)) + 1
	for i := 0; i <= steps; i++ {
		k := float64(i) / float64(steps)
		cx, cy := mixF(x0, x1, k), mixF(y0, y1, k)
		r := int(w / 2)
		for dy := -r; dy <= r; dy++ {
			for dx := -r; dx <= r; dx++ {
				if dx*dx+dy*dy <= r*r {
					blendPixel(img, int(cx)+dx, int(cy)+dy, col, alpha)
				}
			}
		}
	}
}

func (s *scene) drawSpider(img *image.RGBA, t float64) {
	prog := clampF((t-1.2)/math.Max(1, s.dur-2.4), 0, 1)
	if prog <= 0 || prog >= 1 {
		return
	}
	fade := math.Min(smoothF(prog/0.06), 1-smoothF((prog-0.94)/0.06))
	cx := mixF(-90, vidW+90, prog)
	cy := vidH*0.3 + math.Sin(prog*math.Pi*2.2)*vidH*0.16 + math.Sin(t*2.1)*4
	ang := math.Atan2(math.Cos(prog*math.Pi*2.2)*0.35, 1)
	bob := math.Sin(t*9) * 2
	cy += bob
	for gx := -60; gx <= 60; gx += 4 {
		for gy := -60; gy <= 60; gy += 4 {
			d := math.Hypot(float64(gx), float64(gy)) / 60
			if d < 1 {
				addPixel(img, int(cx)+gx, int(cy)+gy, [3]uint8{255, 30, 40}, 0.05*fade*(1-d)*(1-d))
			}
		}
	}
	legCol := [3]uint8{18, 10, 12}
	rimCol := [3]uint8{255, 70, 80}
	for side := -1.0; side <= 1; side += 2 {
		for i := 0; i < 4; i++ {
			fi := float64(i)
			phase := t*10 + fi*1.6
			if side < 0 {
				phase += math.Pi
			}
			swing := math.Sin(phase) * 14
			lift := math.Max(0, math.Cos(phase)) * 10
			hipX := cx + math.Cos(ang)*(fi-1.5)*9 - math.Sin(ang)*side*10
			hipY := cy + math.Sin(ang)*(fi-1.5)*9 + math.Cos(ang)*side*10
			spread := (fi - 1.5) * 26
			kneeX := hipX + math.Cos(ang)*spread - math.Sin(ang)*side*(52-lift) + swing*0.4
			kneeY := hipY + math.Sin(ang)*spread + math.Cos(ang)*side*(52-lift) - 16 - lift
			footX := kneeX + math.Cos(ang)*(spread*0.7+swing) - math.Sin(ang)*side*46
			footY := kneeY + math.Sin(ang)*(spread*0.7+swing) + math.Cos(ang)*side*46 + 26
			thickLine(img, hipX, hipY, kneeX, kneeY, 5, legCol, 0.92*fade)
			thickLine(img, kneeX, kneeY, footX, footY, 4, legCol, 0.92*fade)
			thickLine(img, hipX, hipY-2, kneeX, kneeY-2, 1.6, rimCol, 0.35*fade)
		}
	}
	for _, seg := range []struct{ off, rx, ry float64 }{{-16, 24, 18}, {14, 15, 13}} {
		ex := cx + math.Cos(ang)*seg.off
		ey := cy + math.Sin(ang)*seg.off
		for gy := -int(seg.ry) - 3; gy <= int(seg.ry)+3; gy++ {
			for gx := -int(seg.rx) - 3; gx <= int(seg.rx)+3; gx++ {
				d := (float64(gx)*float64(gx))/(seg.rx*seg.rx) + (float64(gy)*float64(gy))/(seg.ry*seg.ry)
				if d <= 1 {
					shade := 0.75 + 0.25*float64(-gy)/seg.ry
					blendPixel(img, int(ex)+gx, int(ey)+gy, [3]uint8{uint8(34 * shade), uint8(16 * shade), uint8(20 * shade)}, 0.96*fade)
				} else if d <= 1.25 {
					blendPixel(img, int(ex)+gx, int(ey)+gy, rimCol, 0.4*fade)
				}
			}
		}
	}
	hx := cx + math.Cos(ang)*26
	hy := cy + math.Sin(ang)*26
	for _, side := range []float64{-1, 1} {
		ex := hx - math.Sin(ang)*side*6
		ey := hy + math.Cos(ang)*side*6
		for dy := -3; dy <= 3; dy++ {
			for dx := -3; dx <= 3; dx++ {
				if dx*dx+dy*dy <= 9 {
					addPixel(img, int(ex)+dx, int(ey)+dy, [3]uint8{255, 40, 50}, 0.8*fade)
				}
			}
		}
	}
}

func (s *scene) applyCinematic(img *image.RGBA, t float64, cam camera, fade float64) {
	pulse := 0.5 + 0.5*math.Sin(t*1.8)
	for y := 0; y < vidH; y += 2 {
		for x := 0; x < vidW; x += 2 {
			dx := (float64(x) - vidW/2) / vidW
			dy := (float64(y) - vidH*0.42) / vidH
			d := math.Sqrt(dx*dx + dy*dy)
			k := math.Max(0, 1-d*1.7)
			addPixel(img, x, y, [3]uint8{255, 25, 35}, (0.012+0.03*pulse)*k*k*fade)
			addPixel(img, x+1, y, [3]uint8{255, 25, 35}, (0.012+0.03*pulse)*k*k*fade)
			addPixel(img, x, y+1, [3]uint8{255, 25, 35}, (0.012+0.03*pulse)*k*k*fade)
			addPixel(img, x+1, y+1, [3]uint8{255, 25, 35}, (0.012+0.03*pulse)*k*k*fade)
		}
	}
	blurAmt := clampF((0.75-cam.dof)*0.85, 0, 0.6)
	if blurAmt > 0.04 {
		small := image.NewRGBA(image.Rect(0, 0, vidW/4, vidH/4))
		xdraw.ApproxBiLinear.Scale(small, small.Bounds(), img, img.Bounds(), draw.Src, nil)
		blurred := image.NewRGBA(image.Rect(0, 0, vidW, vidH))
		xdraw.ApproxBiLinear.Scale(blurred, blurred.Bounds(), small, small.Bounds(), draw.Src, nil)
		for i := 0; i < len(img.Pix); i += 4 {
			for c := 0; c < 3; c++ {
				img.Pix[i+c] = uint8(float64(img.Pix[i+c])*(1-blurAmt) + float64(blurred.Pix[i+c])*blurAmt)
			}
		}
	}
	src := make([]uint8, len(img.Pix))
	copy(src, img.Pix)
	for y := 0; y < vidH; y++ {
		row := y * vidW * 4
		for x := 1; x < vidW-1; x++ {
			o := row + x*4
			for c := 0; c < 3; c++ {
				v := float64(src[o+c])*0.62 + float64(src[o-4+c])*0.19 + float64(src[o+4+c])*0.19
				img.Pix[o+c] = uint8(v)
			}
		}
	}
	glitch := math.Mod(t, 3.7)
	if glitch < 0.09 && t > 1 {
		shift := 3 + int(glitch*80)
		copy(src, img.Pix)
		for y := 0; y < vidH; y++ {
			band := 0
			if (y/90+int(t*40))%3 == 0 {
				band = shift
			}
			for x := 0; x < vidW; x++ {
				o := (y*vidW + x) * 4
				rx := clampF(float64(x-shift-band), 0, vidW-1)
				bx := clampF(float64(x+shift), 0, vidW-1)
				img.Pix[o] = src[(y*vidW+int(rx))*4]
				img.Pix[o+2] = src[(y*vidW+int(bx))*4+2]
			}
		}
	}
	r := newRng(uint32(int(t*vidFPS))*2654435761 + 97)
	for i := 0; i < 9000; i++ {
		x := int(r.next() * vidW)
		y := int(r.next() * vidH)
		o := (y*vidW + x) * 4
		n := int((r.next() - 0.5) * 26 * fade)
		for c := 0; c < 3; c++ {
			v := int(img.Pix[o+c]) + n
			if v < 0 {
				v = 0
			}
			if v > 255 {
				v = 255
			}
			img.Pix[o+c] = uint8(v)
		}
	}
}

func (s *scene) renderFrame(t float64, cam camera) *image.RGBA {
	p := makeProj(cam)
	img := image.NewRGBA(image.Rect(0, 0, vidW, vidH))
	draw.Draw(img, img.Bounds(), s.bg, image.Point{}, draw.Src)
	s.drawParticles(img, t, false, cam)
	span := 0.95 * vidH / cam.z
	lo := int(clampF(math.Floor((cam.fy-span)/lineHeight), 0, float64(len(s.doc)-1)))
	hi := int(clampF(math.Ceil((cam.fy+span)/lineHeight), 0, float64(len(s.doc)-1)))
	calm := (1 - 0.8*cam.pull) * (1 - cam.out)
	bass := 0.5 + 0.3*math.Sin(t*2*math.Pi*1.9)
	s.drawBand(img, p, cam, (0.85+0.3*bass)*calm)
	for li := lo; li <= hi; li++ {
		line := &s.doc[li]
		if line.born > t {
			continue
		}
		yb := float64(li) * lineHeight
		d := math.Abs(yb-0.28*fontSize-cam.fy) / lineHeight
		bright := brightAt(d)
		if bright < 0.015 {
			continue
		}
		lineImg := s.lineImage(line, t)
		if lineImg == nil {
			continue
		}
		s.dimImage(lineImg, bright)
		docW := float64(lineImg.Bounds().Dx())
		docH := float64(lineImg.Bounds().Dy())
		strip := 8 * s.cw
		for sx := 0.0; sx < docW; sx += strip {
			sw := math.Min(strip, docW-sx)
			sub := lineImg.SubImage(image.Rect(int(sx), 0, int(sx+sw), int(docH))).(*image.RGBA)
			warpImage(img, p, sub, -4+sx, yb-fontSize, sw, docH)
		}
	}
	s.drawGutter(img, p, t, cam, lo, hi)
	s.drawChrome(img, p, cam)
	s.drawMinimap(img, p, t, lo, hi, math.Max(cam.out, cam.pull*0.45))
	s.drawPopup(img, p, t, cam, calm)
	s.drawCaret(img, p, t, cam, 1-0.7*cam.out)
	s.drawParticles(img, t, true, cam)
	if s.style == styleCinematic {
		s.drawSpider(img, t)
	}
	fade := math.Min(smoothF(t/0.8), 1-smoothF((t-(s.dur-1.0))/1.0))
	s.drawHud(img, t, fade)
	s.finalize(img, fade, 0.9*(0.6+0.4*fade))
	if s.style == styleCinematic {
		s.applyCinematic(img, t, cam, fade)
	}
	return img
}

type lyricAudioCandidate struct {
	ID       string  `json:"id"`
	Title    string  `json:"title"`
	Channel  string  `json:"channel"`
	Uploader string  `json:"uploader"`
	Duration float64 `json:"duration"`
}

func pickLyricAudio(candidates []lyricAudioCandidate, duration float64) string {
	best := ""
	bestScore := math.Inf(1)
	for _, c := range candidates {
		if c.ID == "" {
			continue
		}
		score := 0.0
		if duration > 0 && c.Duration > 0 {
			score = math.Abs(c.Duration - duration)
		}
		text := strings.ToLower(c.Title + " " + c.Channel + " " + c.Uploader)
		for _, word := range []string{"live", "remix", "cover", "sped up", "slowed", "karaoke", "instrumental", "reaction", "nightcore", "8d audio"} {
			if strings.Contains(text, word) {
				score += 30
			}
		}
		if strings.Contains(text, "official audio") || strings.Contains(text, "- topic") {
			score -= 5
		}
		if score < bestScore {
			bestScore = score
			best = c.ID
		}
	}
	return best
}

func downloadLyricAudio(query string, duration float64, audioFile string) bool {
	if _, err := exec.LookPath("yt-dlp"); err != nil {
		return false
	}
	target := "ytsearch1:" + query
	if duration > 0 {
		out, err := exec.Command("yt-dlp", "--dump-json", "--no-playlist", "--flat-playlist", "ytsearch5:"+query).Output()
		if err == nil {
			var candidates []lyricAudioCandidate
			for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
				var c lyricAudioCandidate
				if json.Unmarshal([]byte(line), &c) == nil {
					candidates = append(candidates, c)
				}
			}
			if id := pickLyricAudio(candidates, duration); id != "" {
				target = "https://www.youtube.com/watch?v=" + id
			}
		}
	}
	audioCmd := exec.Command("yt-dlp", "-f", "bestaudio[ext=m4a]/bestaudio", "-o", audioFile, target)
	if audioCmd.Run() != nil {
		return false
	}
	_, err := os.Stat(audioFile)
	return err == nil
}

func renderLyricVideo(title string, lines []lyricLine, query string, duration float64) ([]byte, error) {
	return renderLyricVideoStyle(title, lines, query, duration, styleDefault)
}

func renderLyricVideoStyle(title string, lines []lyricLine, query string, duration float64, style lyricStyle) ([]byte, error) {
	if len(lines) == 0 {
		return nil, fmt.Errorf("no lyrics")
	}
	tmp, err := os.MkdirTemp("", "auric-lyricvideo-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	start := math.Max(0, lines[0].at.Seconds()-0.4)
	end := lines[len(lines)-1].at.Seconds() + 4
	if end-start > 45 {
		end = start + 45
	}
	dur := end - start
	seed := hashSeed(title + "|" + query)
	sc, err := newScene(title, lines, start, dur, seed, style)
	if err != nil {
		return nil, err
	}
	audioFile := filepath.Join(tmp, "audio.m4a")
	hasAudio := downloadLyricAudio(query, duration, audioFile)
	outFile := filepath.Join(tmp, "video.mp4")
	args := []string{"-y", "-v", "error", "-f", "rawvideo", "-pix_fmt", "rgba",
		"-s", fmt.Sprintf("%dx%d", vidW, vidH), "-r", strconv.Itoa(vidFPS), "-i", "pipe:0"}
	if hasAudio {
		args = append(args, "-ss", strconv.FormatFloat(start, 'f', 2, 64),
			"-t", strconv.FormatFloat(dur, 'f', 2, 64), "-i", audioFile,
			"-map", "0:v:0", "-map", "1:a:0")
	}
	args = append(args, "-vf", "fps=40,scale=1080:1920:flags=lanczos,format=yuv420p", "-c:v", "libx264",
		"-preset", "ultrafast", "-crf", "18", "-profile:v", "high", "-g", "60")
	if hasAudio {
		args = append(args, "-c:a", "aac", "-b:a", "160k", "-ar", "44100", "-ac", "2",
			"-af", fmt.Sprintf("afade=t=in:st=0:d=0.25,afade=t=out:st=%.2f:d=0.6,apad", math.Max(0, dur-0.6)),
			"-shortest")
	}
	args = append(args, "-movflags", "+faststart", outFile)
	cmd := exec.Command("ffmpeg", args...)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	frames := int(math.Round(dur * vidFPS))
	cams := make([]camera, frames)
	for f := 0; f < frames; f++ {
		cams[f] = sc.stepCam(float64(f)/vidFPS, 1.0/vidFPS)
	}
	workers := runtime.NumCPU()
	if workers > 4 {
		workers = 4
	}
	workerScenes := make([]*scene, workers)
	for w := 0; w < workers; w++ {
		clone := *sc
		code, err := loadFace(gomono.TTF, fontSize)
		if err != nil {
			return nil, err
		}
		codeItalic, err := loadFace(gomonoitalic.TTF, fontSize)
		if err != nil {
			return nil, err
		}
		ui, err := loadFace(goregular.TTF, fontSize)
		if err != nil {
			return nil, err
		}
		uiBold, err := loadFace(gobold.TTF, fontSize)
		if err != nil {
			return nil, err
		}
		hud, err := loadFace(goregular.TTF, 21)
		if err != nil {
			return nil, err
		}
		clone.faces = faces{code: code, codeItalic: codeItalic, ui: ui, uiBold: uiBold, hud: hud}
		workerScenes[w] = &clone
	}
	rendered := make([]*image.RGBA, workers)
writeLoop:
	for base := 0; base < frames; base += workers {
		var wg sync.WaitGroup
		for w := 0; w < workers && base+w < frames; w++ {
			wg.Add(1)
			go func(w int) {
				defer wg.Done()
				rendered[w] = workerScenes[w].renderFrame(float64(base+w)/vidFPS, cams[base+w])
			}(w)
		}
		wg.Wait()
		for w := 0; w < workers && base+w < frames; w++ {
			if _, err := stdin.Write(rendered[w].Pix); err != nil {
				break writeLoop
			}
		}
	}
	stdin.Close()
	if err := cmd.Wait(); err != nil {
		parts := strings.Split(strings.TrimSpace(stderr.String()), "\n")
		return nil, fmt.Errorf("ffmpeg: %s", parts[len(parts)-1])
	}
	return os.ReadFile(outFile)
}
