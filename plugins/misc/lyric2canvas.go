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
	l2VidW       = 720
	l2VidH       = 1280
	l2FontSize   = 38.0
	l2LineHeight = 64.0
	l2IndentCols = 4.0
	l2VidFPS     = 60
)

var l2Palette = map[string][3]uint8{
	"kw":  {147, 51, 234},
	"ty":  {13, 148, 136},
	"fn":  {37, 99, 235},
	"var": {234, 88, 12},
	"par": {234, 88, 12},
	"pr":  {13, 148, 136},
	"cls": {13, 148, 136},
	"str": {220, 38, 38},
	"err": {220, 38, 38},
	"cm":  {107, 114, 128},
	"cmt": {107, 114, 128},
	"num": {217, 119, 6},
	"op":  {71, 85, 105},
	"pun": {71, 85, 105},
	"b0":  {217, 119, 6},
	"b1":  {147, 51, 234},
	"b2":  {37, 99, 235},
	"sp":  {31, 41, 55},
}

var l2AdlibWords = map[string]bool{
	"oh": true, "ooh": true, "ohh": true, "ooo": true, "oooh": true, "yeah": true,
	"yea": true, "hey": true, "la": true, "na": true, "nah": true, "uh": true,
	"uhh": true, "ah": true, "aah": true, "ahh": true, "mm": true, "mmm": true,
	"mmmm": true, "hmm": true, "woah": true, "whoa": true, "ay": true, "ayy": true,
	"yo": true, "ha": true, "eh": true, "huh": true, "woo": true, "doo": true,
	"da": true, "du": true,
}

var l2ReservedWords = map[string]bool{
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

var l2CtrlIfWords = map[string]bool{
	"if": true, "when": true, "whenever": true, "once": true, "unless": true,
	"since": true, "because": true, "cause": true, "though": true, "although": true,
}

var l2CtrlWhileWords = map[string]bool{"while": true, "until": true, "till": true, "during": true}

var l2BuiltinWords = map[byte][]string{
	'a': {"apply", "at", "all", "assign"}, 'b': {"bind", "blur"},
	'c': {"call", "concat", "catch", "clear"}, 'd': {"delete", "dispatch"},
	'e': {"emit", "every", "entries"}, 'f': {"find", "filter", "flat", "fill", "forEach"},
	'g': {"get", "group"}, 'h': {"has", "hash"}, 'i': {"includes", "indexOf", "insert"},
	'j': {"join"}, 'k': {"keys"}, 'l': {"log", "length", "lastIndexOf"},
	'm': {"map", "merge", "match"}, 'n': {"l2Next", "normalize"},
	'o': {"on", "once", "open"}, 'p': {"push", "pop", "parse", "pipe"},
	'q': {"query"}, 'r': {"reduce", "replace", "resolve", "reverse"},
	's': {"slice", "split", "sort", "some", "send"}, 't': {"then", "toString", "trim"},
	'u': {"unshift", "update"}, 'v': {"values", "valueOf"},
	'w': {"wait", "write", "watch"}, 'x': {"xor"}, 'y': {"yield"}, 'z': {"zip"},
}

type l2StatementTpl struct {
	min, max int
	tpl      string
}

var l2StatementTpls = []l2StatementTpl{
	{1, 1, "fn:{0} pun:( pun:) pun:;"},
	{1, 1, "kw:let _ var:{0} _ pun:= _ var:{0} pun:;"},
	{1, 1, "pun:. fn:{0} pun:( pun:) pun:;"},
	{2, 2, "kw:let _ var:{0} _ pun:= _ fn:{1} pun:( pun:) pun:;"},
	{2, 2, "var:{0} pun:. fn:{1} pun:( pun:) pun:;"},
	{2, 2, "fn:{0} pun:( NL > var:{1} pun:) pun:;"},
	{2, 2, "pun:. fn:{0} pun:( NL > err:{'1} pun:) pun:;"},
	{3, 3, "var:{0} pun:. fn:{1} pun:( NL > var:{2} pun:) pun:;"},
	{3, 3, "fn:{0} pun:( var:{1} pun:) NL > pun:. fn:{2} pun:( pun:) pun:;"},
	{3, 3, "kw:let _ var:{0} _ pun:= _ var:{1} pun:. fn:{2} pun:( pun:) pun:;"},
	{3, 3, "pun:. fn:{0} pun:( NL > var:{1} pun:. err:{2} pun:) pun:;"},
	{4, 4, "fn:{0} pun:( var:{1} pun:) NL > pun:. fn:{2} pun:( NL > err:{'3} pun:) pun:;"},
	{4, 4, "var:{0} pun:. fn:{1} pun:( NL > var:{2} pun:. err:{3} pun:) pun:;"},
	{4, 99, "fn:{0..1} pun:( NL > var:{2..} pun:) pun:;"},
	{5, 99, "var:{0} pun:. fn:{1..2} pun:( NL > var:{3..} pun:) pun:;"},
	{5, 99, "fn:{0..1} pun:( var:{2} pun:) NL > pun:. fn:{3} pun:( NL > err:{'4..} pun:) pun:;"},
	{6, 99, "var:{0..1} pun:. fn:{2..3} pun:( NL > var:{4} pun:. err:{5..} pun:) pun:;"},
}

func l2ClampF(v, a, b float64) float64 {
	return math.Min(b, math.Max(a, v))
}

func l2MixF(a, b, t float64) float64 {
	return a + (b-a)*t
}

func l2SmoothF(t float64) float64 {
	t = l2ClampF(t, 0, 1)
	return t * t * (3 - 2*t)
}

type l2Rng struct{ state uint32 }

func l2NewRng(seed uint32) *l2Rng {
	if seed == 0 {
		seed = 0x9e3779b9
	}
	return &l2Rng{state: seed}
}

func (r *l2Rng) l2Next() float64 {
	r.state ^= r.state << 13
	r.state ^= r.state >> 17
	r.state ^= r.state << 5
	return float64(r.state) / 4294967296.0
}

func l2HashSeed(s string) uint32 {
	h := fnv.New32a()
	h.Write([]byte(s))
	return h.Sum32()
}

type l2CodeWord struct {
	raw, id, capID string
}

func l2CleanID(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func l2PrepWords(text string) []l2CodeWord {
	replacer := strings.NewReplacer("(", " ", ")", " ", "[", " ", "]", " ", "{", " ", "}", " ", "\"", " ")
	var out []l2CodeWord
	for _, part := range strings.Fields(replacer.Replace(text)) {
		id := l2CleanID(part)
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
		out = append(out, l2CodeWord{raw: raw, id: id, capID: capID})
	}
	return out
}

type l2CodeToken struct {
	text     string
	role     string
	wi, wiTo int
	c0, c1   int
	err      bool
	pop      []string
	t0, t1   float64
}

type l2DocLine struct {
	ind          int
	tokens       []l2CodeToken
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

type l2CodeUnit struct {
	time, end float64
	words     []l2CodeWord
}

var l2PlaceholderRe = regexp.MustCompile(`^\{([='` + "`" + `]?)(\d+)(?:(\.\.)(\d*))?(\^?)\}$`)

func l2ExpandTpl(tpl string, ws []l2CodeWord) []l2DocLine {
	n := len(ws)
	lines := []l2DocLine{{ind: 0}}
	ind := 0
	cur := func() *l2DocLine { return &lines[len(lines)-1] }
	for _, part := range strings.Split(tpl, " ") {
		if part == "" {
			continue
		}
		if part == "NL" {
			lines = append(lines, l2DocLine{ind: ind})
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
			cur().tokens = append(cur().tokens, l2CodeToken{text: " ", role: "sp", wi: -1, wiTo: -1})
			continue
		}
		colon := strings.Index(part, ":")
		role := part[:colon]
		body := part[colon+1:]
		ph := l2PlaceholderRe.FindStringSubmatch(body)
		if ph == nil {
			cur().tokens = append(cur().tokens, l2CodeToken{text: body, role: role, wi: -1, wiTo: -1})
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
			text = strings.Join(pieces, "_")
		}
		cur().tokens = append(cur().tokens, l2CodeToken{text: text, role: role, wi: a, wiTo: b})
	}
	return lines
}

func l2CondTpl(a, n int) string {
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

func l2HeaderTpl(kind string, n int) (string, string) {
	switch kind {
	case "if":
		return "kw:if _ pun:( " + l2CondTpl(0, n) + " pun:) _ pun:{", "}"
	case "while":
		return "kw:while _ pun:( " + l2CondTpl(0, n) + " pun:) _ pun:{", "}"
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
		return "kw:if _ pun:( " + l2CondTpl(1, n) + " pun:) _ pun:{", "}"
	case "ctrlWhile":
		return "kw:while _ pun:( " + l2CondTpl(1, n) + " pun:) _ pun:{", "}"
	}
	return "kw:if _ pun:( " + l2CondTpl(0, n) + " pun:) _ pun:{", "}"
}

func l2CloserLine(text string, ind int) l2DocLine {
	line := l2DocLine{ind: ind, closer: true}
	for _, ch := range text {
		role := "pun"
		if ch == ' ' {
			role = "sp"
		} else if unicode.IsDigit(ch) {
			role = "num"
		}
		line.tokens = append(line.tokens, l2CodeToken{text: string(ch), role: role, wi: -1, wiTo: -1})
	}
	return line
}

func l2PickHeaderKind(words []l2CodeWord, r *l2Rng, depth int) string {
	n := len(words)
	if n >= 2 && l2CtrlIfWords[words[0].id] {
		return "ctrlIf"
	}
	if n >= 2 && l2CtrlWhileWords[words[0].id] {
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
		return pool[int(r.l2Next()*2)]
	}
	return pool[int(r.l2Next()*float64(len(pool)))]
}

type l2CompiledDoc struct {
	units []l2CodeUnit
	lines []l2DocLine
}

func l2CompileDoc(src []lyricLine, start float64, fnName string, seed uint32) l2CompiledDoc {
	r := l2NewRng(seed)
	var units []l2CodeUnit
	var doc []l2DocLine
	doc = append(doc,
		l2DocLine{ind: 0, unit: -1, tokens: []l2CodeToken{
			{text: "use", role: "kw", wi: -1, wiTo: -1},
			{text: " ", role: "sp", wi: -1, wiTo: -1},
			{text: "memory::", role: "pun", wi: -1, wiTo: -1},
			{text: "{", role: "pun", wi: -1, wiTo: -1},
			{text: "Memory", role: "ty", wi: -1, wiTo: -1},
			{text: ", ", role: "pun", wi: -1, wiTo: -1},
			{text: "Echo", role: "ty", wi: -1, wiTo: -1},
			{text: "};", role: "pun", wi: -1, wiTo: -1},
		}},
		l2DocLine{ind: 0, unit: -1, tokens: []l2CodeToken{
			{text: "// status: forgetting -> failed", role: "cmt", wi: -1, wiTo: -1},
		}},
		l2DocLine{ind: 0, unit: -1, tokens: []l2CodeToken{
			{text: "async fn", role: "kw", wi: -1, wiTo: -1},
			{text: " ", role: "sp", wi: -1, wiTo: -1},
			{text: fnName, role: "fn", wi: -1, wiTo: -1},
			{text: "() -> ", role: "pun", wi: -1, wiTo: -1},
			{text: "Result", role: "ty", wi: -1, wiTo: -1},
			{text: "<(), ", role: "pun", wi: -1, wiTo: -1},
			{text: "Memory", role: "ty", wi: -1, wiTo: -1},
			{text: "> {", role: "pun", wi: -1, wiTo: -1},
		}},
	)
	vocabSet := map[string]bool{}
	for _, l := range src {
		for _, w := range l2PrepWords(l.text) {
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
		words := l2PrepWords(l.text)
		if len(words) == 0 {
			continue
		}
		end := l.at.Seconds() + 4
		if i+1 < len(src) {
			end = src[i+1].at.Seconds()
		}
		unit := l2CodeUnit{time: l.at.Seconds() - start, end: end - start, words: words}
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
			if !l2AdlibWords[w.id] {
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
				cl := l2CloserLine(closer, 1+len(stack))
				cl.unit = unitIdx
				doc = append(doc, cl)
			}
			since = 0
		}
		depth := len(stack)
		var tpl, close string
		if allAdlib || dup {
			tpl = "cm:// _ cmt:{=0..}"
		} else if len(words) >= 2 && depth < 3 && (fresh || (depth == 1 && since >= 2 && len(words) >= 3 && r.l2Next() < 0.3) || l2CtrlIfWords[words[0].id] || l2CtrlWhileWords[words[0].id]) {
			tpl, close = l2HeaderTpl(l2PickHeaderKind(words, r, depth), len(words))
		} else {
			var pool []string
			for _, s := range l2StatementTpls {
				if len(words) >= s.min && len(words) <= s.max && s.tpl != lastTpl {
					pool = append(pool, s.tpl)
				}
			}
			if len(pool) == 0 {
				for _, s := range l2StatementTpls {
					if len(words) >= s.min && len(words) <= s.max {
						pool = append(pool, s.tpl)
					}
				}
			}
			tpl = pool[int(r.l2Next()*float64(len(pool)))]
		}
		lastTpl = tpl
		body := l2ExpandTpl(tpl, words)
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
				if l2ReservedWords[w.id] && (tok.role == "var" || tok.role == "par" || tok.role == "cls") {
					tok.err = true
				}
				if tok.role == "fn" && !tok.err && len(tok.text) >= 5 && r.l2Next() < 0.5 {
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
					picks = append(picks, l2BuiltinWords[f]...)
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
		cl := l2CloserLine(closer, 1+len(stack))
		cl.unit = -2
		doc = append(doc, cl)
	}
	last := l2CloserLine("}", 0)
	last.unit = -2
	doc = append(doc, last)
	brackets := map[string]string{"(": ")", "[": "]", "{": "}"}
	depth := 0
	for li := range doc {
		line := &doc[li]
		line.x0 = float64(line.ind) * l2IndentCols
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
	return l2CompiledDoc{units: units, lines: doc}
}

func l2SyllableCount(s string) int {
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

type l2WordWindow struct{ a, b float64 }

func l2WordWindows(u l2CodeUnit) []l2WordWindow {
	n := len(u.words)
	weights := make([]float64, n)
	total := 0.0
	syl := 0
	for i, w := range u.words {
		s := l2SyllableCount(w.raw)
		syl += s
		weights[i] = float64(s) + 0.07*float64(len(w.raw))
		if i == n-1 {
			weights[i] *= 1.4
		}
		total += weights[i]
	}
	span := l2ClampF(u.end-u.time-0.15, 0.4, math.Max(1.2, float64(syl)*0.55+0.6))
	out := make([]l2WordWindow, n)
	acc := 0.0
	for i, w := range weights {
		a := u.time + acc/total*span
		acc += w
		out[i] = l2WordWindow{a: a, b: u.time + acc/total*span}
	}
	return out
}

type l2CharEvent struct {
	li, col, unit int
	t             float64
	anch          bool
}

func l2BuildTimeline(doc []l2DocLine, units []l2CodeUnit, dur float64) (gaps [][2]float64, firstBorn float64) {
	wins := make([][]l2WordWindow, len(units))
	for i, u := range units {
		wins[i] = l2WordWindows(u)
	}
	var ev []l2CharEvent
	for li := range doc {
		line := &doc[li]
		line.times = make([]float64, len([]rune(line.text)))
		for _, tok := range line.tokens {
			base := len(ev)
			for k := 0; k < tok.c1-tok.c0; k++ {
				ev = append(ev, l2CharEvent{li: li, col: tok.c0 + k, unit: line.unit})
			}
			if line.unit >= 0 && tok.wi >= 0 {
				total := tok.c1 - tok.c0
				spanStart := wins[line.unit][tok.wi].a
				spanEnd := wins[line.unit][tok.wiTo].b
				step := l2ClampF((spanEnd-spanStart)*0.9/float64(total), 0.018, 0.12)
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

func l2BuildStyles(doc []l2DocLine, units []l2CodeUnit, seed uint32) {
	r := l2NewRng(seed ^ 0x2f6b9d)
	sign := 1.0
	if r.l2Next() < 0.5 {
		sign = -1
	}
	pitch, yaw, mag := 0.03, 0.1, 0.06
	for li := range doc {
		line := &doc[li]
		if line.unit >= 0 && !line.closer {
			sign = -sign
			if line.unit == 0 || units[line.unit].time-units[line.unit-1].end > 1.8 {
				pitch = (r.l2Next() - 0.4) * 0.08
				yawSign := 1.0
				if r.l2Next() < 0.5 {
					yawSign = -1
				}
				yaw = yawSign * (0.05 + r.l2Next()*0.1)
				mag = 0.045 + r.l2Next()*0.05
			}
		}
		line.roll = sign*mag + (r.l2Next()-0.5)*0.03
		line.pitch = pitch + (r.l2Next()-0.5)*0.025
		line.yaw = yaw + (r.l2Next()-0.5)*0.05
	}
}

type l2SpringVal struct{ x, v float64 }

func l2SpringStep(o *l2SpringVal, target, w, dt float64) {
	f := 1 + 2*dt*w
	oo := w * w
	hoo := dt * oo
	hhoo := dt * hoo
	det := 1 / (f + hhoo)
	nx := (f*o.x + dt*o.v + hhoo*target) * det
	o.v = (o.v + hoo*(target-o.x)) * det
	o.x = nx
}

type l2Camera struct {
	fx, fy, z, roll, pitch, yaw float64
	pull, out, intro, dof       float64
	caretLine, caretCol         int
	caretLast                   float64
}

type l2Projector func(x, y float64) (float64, float64, float64)

func l2MakeProj(cam l2Camera) l2Projector {
	cr, sr := math.Cos(cam.roll), math.Sin(cam.roll)
	cp, sp := math.Cos(cam.pitch), math.Sin(cam.pitch)
	cy, sy := math.Cos(cam.yaw), math.Sin(cam.yaw)
	r00 := cy*cr - sy*sp*sr
	r01 := -cp * sr
	r10 := cy*sr + sy*sp*cr
	r11 := cp * cr
	r20 := -sy * cp
	r21 := sp
	focal := 1.15 * l2VidW
	return func(x, y float64) (float64, float64, float64) {
		qx := (x - cam.fx) * cam.z
		qy := (y - cam.fy) * cam.z
		k := focal / math.Max(80, focal+r20*qx+r21*qy)
		return l2VidW/2 + (r00*qx+r01*qy)*k, l2VidH/2 + (r10*qx+r11*qy)*k, k * cam.z
	}
}

type l2Faces struct {
	code, codeItalic, ui, uiBold, hud, small, smallBold, tiny font.Face
}

func l2LoadFace(ttf []byte, size float64) (font.Face, error) {
	f, err := opentype.Parse(ttf)
	if err != nil {
		return nil, err
	}
	return opentype.NewFace(f, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingFull})
}

type l2Particle struct {
	x, y, r, vy, ph, a float64
	sprite             int
	front              bool
}

type l2Scene struct {
	doc       []l2DocLine
	units     []l2CodeUnit
	gaps      [][2]float64
	cw        float64
	l2Faces   l2Faces
	bg        *image.RGBA
	vig       []uint8
	particles []l2Particle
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
		fx, fy, lz, roll, pitch, yaw l2SpringVal
		seen                         int
		rnd                          *l2Rng
	}
}

func l2NameParts(track string) (fn, file string) {
	ws := l2PrepWords(track)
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
	return strings.Join(fileParts, "_"), strings.Join(fileParts, "_")
}

func l2MakeBackground() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, l2VidW, l2VidH))
	top := [3]float64{255, 255, 255}
	mid := [3]float64{248, 250, 252}
	bot := [3]float64{238, 242, 247}
	for y := 0; y < l2VidH; y++ {
		t := float64(y) / l2VidH
		var c [3]float64
		if t < 0.55 {
			k := t / 0.55
			for i := 0; i < 3; i++ {
				c[i] = l2MixF(top[i], mid[i], k)
			}
		} else {
			k := (t - 0.55) / 0.45
			for i := 0; i < 3; i++ {
				c[i] = l2MixF(mid[i], bot[i], k)
			}
		}
		for x := 0; x < l2VidW; x++ {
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
		{0.88, 0.14, 0.75, [3]float64{191, 219, 254}, 0.05},
		{0.06, 0.86, 0.65, [3]float64{254, 205, 211}, 0.04},
		{0.5, 0.5, 0.55, [3]float64{226, 232, 240}, 0.04},
	}
	for _, g := range glows {
		cx, cy, rad := g.x*l2VidW, g.y*l2VidH, g.r*l2VidH
		x0 := int(math.Max(0, cx-rad))
		x1 := int(math.Min(l2VidW-1, cx+rad))
		y0 := int(math.Max(0, cy-rad))
		y1 := int(math.Min(l2VidH-1, cy+rad))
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

func l2MakeVignette() []uint8 {
	vig := make([]uint8, l2VidW*l2VidH)
	for y := 0; y < l2VidH; y++ {
		for x := 0; x < l2VidW; x++ {
			dx := (float64(x) - l2VidW/2) / (l2VidW / 2)
			dy := (float64(y) - l2VidH/2) / (l2VidH / 2)
			r := math.Sqrt(dx*dx*0.9 + dy*dy*0.55)
			v := 1 - 0.16*l2SmoothF((r-0.38)/0.95)
			vig[y*l2VidW+x] = uint8(v * 255)
		}
	}
	return vig
}

func l2NewScene(title string, src []lyricLine, start, dur float64, seed uint32) (*l2Scene, error) {
	code, err := l2LoadFace(gomono.TTF, l2FontSize)
	if err != nil {
		return nil, err
	}
	codeItalic, err := l2LoadFace(gomonoitalic.TTF, l2FontSize)
	if err != nil {
		return nil, err
	}
	ui, err := l2LoadFace(goregular.TTF, l2FontSize)
	if err != nil {
		return nil, err
	}
	uiBold, err := l2LoadFace(gobold.TTF, l2FontSize)
	if err != nil {
		return nil, err
	}
	hud, err := l2LoadFace(goregular.TTF, 21)
	if err != nil {
		return nil, err
	}
	small, err := l2LoadFace(goregular.TTF, 19)
	if err != nil {
		return nil, err
	}
	smallBold, err := l2LoadFace(gobold.TTF, 19)
	if err != nil {
		return nil, err
	}
	tiny, err := l2LoadFace(gobold.TTF, 13)
	if err != nil {
		return nil, err
	}
	cw := float64(font.MeasureString(code, "M").Ceil())
	track := title
	if idx := strings.Index(title, " - "); idx >= 0 {
		track = title[:idx]
	}
	fnName, fileBase := l2NameParts(track)
	compiled := l2CompileDoc(src, start, fnName, seed)
	doc := compiled.lines
	units := compiled.units
	if len(units) == 0 {
		return nil, fmt.Errorf("no lyrics")
	}
	gaps, firstBorn := l2BuildTimeline(doc, units, dur)
	l2BuildStyles(doc, units, seed)
	maxCols := 24.0
	for _, line := range doc {
		maxCols = math.Max(maxCols, line.x0+float64(len([]rune(line.text))))
	}
	mapX := (maxCols + 6) * cw
	right := mapX + maxCols*0.45*cw + 3*cw
	top := -5.6 * l2LineHeight
	bottom := (float64(len(doc)) + 0.6) * l2LineHeight
	s := &l2Scene{
		doc: doc, units: units, gaps: gaps, cw: cw,
		l2Faces:  l2Faces{code: code, codeItalic: codeItalic, ui: ui, uiBold: uiBold, hud: hud, small: small, smallBold: smallBold, tiny: tiny},
		bg:       l2MakeBackground(),
		vig:      l2MakeVignette(),
		title:    title,
		fileTab:  fileBase + ".rs",
		fnName:   fnName,
		mapX:     mapX,
		zMacro:   0.052 * l2VidW / cw,
		zFit:     math.Min(0.8*l2VidH/(bottom-top), 0.8*l2VidW/(right+5*cw)),
		docCx:    (right - 5*cw) / 2,
		docCy:    (top + bottom) / 2,
		titleX:   10 * cw,
		titleY:   0.4 * l2LineHeight,
		introEnd: l2ClampF(firstBorn-0.1, 0.7, 1.6),
		dur:      dur,
	}
	r := l2NewRng(seed ^ 0x1234abc)
	for i := 0; i < 26; i++ {
		s.particles = append(s.particles, l2Particle{
			x: r.l2Next() * l2VidW, y: r.l2Next() * l2VidH,
			r: 8 + r.l2Next()*r.l2Next()*70, vy: 6 + r.l2Next()*26,
			ph: r.l2Next() * 6.28, a: 0.05 + r.l2Next()*0.16,
			sprite: int(r.l2Next() * 2), front: r.l2Next() < 0.3,
		})
	}
	s.dir.fx = l2SpringVal{x: s.titleX}
	s.dir.fy = l2SpringVal{x: s.titleY}
	s.dir.lz = l2SpringVal{x: math.Log(s.zMacro * 0.5)}
	s.dir.roll = l2SpringVal{x: -0.13}
	s.dir.pitch = l2SpringVal{x: -0.05}
	s.dir.yaw = l2SpringVal{x: 0.12}
	s.dir.rnd = l2NewRng(seed ^ 0x51ed27)
	return s, nil
}

func (s *l2Scene) l2CaretAt(t float64) (li, col int, last float64) {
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

func (s *l2Scene) l2PullAt(t float64) float64 {
	p := 0.0
	for _, g := range s.gaps {
		up := l2SmoothF((t - g[0]) / 0.45)
		dn := l2SmoothF((g[1] - t) / 0.45)
		p = math.Max(p, math.Min(up, dn))
	}
	return p
}

func (s *l2Scene) l2StepCam(t, dt float64) l2Camera {
	carLi, carCol, carLast := s.l2CaretAt(t + 0.2)
	_, _, _ = carCol, carLast, carLi
	lookLi, lookCol, _ := s.l2CaretAt(t + 0.27)
	pull := s.l2PullAt(t)
	out := l2SmoothF((t - (s.dur - 2.3)) / 1.5)
	intro := 1 - l2SmoothF(t/s.introEnd)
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
		s.dir.roll.v += -sgn * 3.6 * k
		s.dir.pitch.v += (s.dir.rnd.l2Next() - 0.5) * 2.4 * k
		s.dir.yaw.v += (s.dir.rnd.l2Next() - 0.5) * 3.4 * k
		s.dir.lz.v += 1.4 * k
	}
	bass := 0.5 + 0.3*math.Sin(t*2*math.Pi*1.9)
	zt := s.zMacro * l2MixF(1, 0.4, pull) * l2MixF(1, s.zFit/s.zMacro, out) * l2MixF(1, 0.5, intro) * (1 + 0.03*bass + 0.012*math.Sin(t*0.9))
	zFocus := s.zMacro * l2MixF(1, 0.4, pull)
	lookLine := s.doc[lookLi]
	cx := (lookLine.x0 + float64(lookCol)) * s.cw
	sx := lookLine.x0 * s.cw
	fxT := math.Max(cx-0.08*l2VidW/zFocus, sx+0.42*l2VidW/zFocus)
	fyT := float64(carLi)*l2LineHeight - 0.28*l2FontSize - pull*2.1*l2LineHeight
	fxT = l2MixF(fxT, s.docCx, pull*0.45)
	fxT = l2MixF(fxT, s.docCx, out)
	fyT = l2MixF(fyT, s.docCy, out)
	fxT = l2MixF(fxT, s.titleX, intro)
	fyT = l2MixF(fyT, s.titleY, intro)
	st := s.doc[carLi]
	calm := 1 - out
	rollT := (st.roll*calm - 0.13*intro) * (1 - 0.5*pull)
	pitchT := st.pitch*calm - 0.05*intro - 0.1*pull
	yawT := st.yaw*calm + 0.12*intro + 0.2*pull + 0.05*math.Sin(t*0.7)*out
	errX := math.Abs(fxT-s.dir.fx.x) * math.Exp(s.dir.lz.x)
	l2SpringStep(&s.dir.fx, fxT, 7.5+7*l2SmoothF((errX-0.3*l2VidW)/(0.7*l2VidW)), dt)
	l2SpringStep(&s.dir.fy, fyT, 8.5, dt)
	l2SpringStep(&s.dir.lz, math.Log(zt), 4.6, dt)
	l2SpringStep(&s.dir.roll, rollT+0.004*math.Sin(t*1.7), 6.2, dt)
	l2SpringStep(&s.dir.pitch, pitchT, 6.2, dt)
	l2SpringStep(&s.dir.yaw, yawT, 6.2, dt)
	li, col, last := s.l2CaretAt(t)
	return l2Camera{
		fx: s.dir.fx.x, fy: s.dir.fy.x, z: math.Exp(s.dir.lz.x),
		roll: s.dir.roll.x, pitch: s.dir.pitch.x, yaw: s.dir.yaw.x,
		pull: pull, out: out, intro: intro,
		dof:       l2ClampF(1-0.78*pull-0.92*out, 0.05, 1),
		caretLine: li, caretCol: col, caretLast: last,
	}
}

func l2BlendPixel(img *image.RGBA, x, y int, col [3]uint8, alpha float64) {
	if x < 0 || x >= l2VidW || y < 0 || y >= l2VidH || alpha <= 0 {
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

func l2AddPixel(img *image.RGBA, x, y int, col [3]uint8, alpha float64) {
	if x < 0 || x >= l2VidW || y < 0 || y >= l2VidH || alpha <= 0 {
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

func l2FillQuad(img *image.RGBA, p l2Projector, x0, y0, x1, y1 float64, col [3]uint8, alpha float64) {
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
	yEnd := int(math.Min(l2VidH-1, math.Ceil(maxY)))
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
		xEnd := int(math.Min(l2VidW-1, math.Ceil(xs[len(xs)-1])))
		for x := xStart; x <= xEnd; x++ {
			l2BlendPixel(img, x, y, col, alpha)
		}
	}
}

func l2WarpImage(dst *image.RGBA, p l2Projector, src *image.RGBA, docX, docY, docW, docH float64) {
	p0x, p0y, _ := p(docX, docY)
	p1x, p1y, _ := p(docX+docW, docY)
	p2x, p2y, _ := p(docX, docY+docH)
	if p0y > l2VidH+200 && p2y > l2VidH+200 {
		return
	}
	if p0y < -200 && p2y < -200 {
		return
	}
	if p0x > l2VidW+200 && p1x > l2VidW+200 {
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

func l2ScaleAlpha(img *image.RGBA, alpha float64) {
	if alpha >= 0.999 {
		return
	}
	for i := 0; i < len(img.Pix); i++ {
		img.Pix[i] = uint8(float64(img.Pix[i]) * alpha)
	}
}

func (s *l2Scene) l2TextImage(str string, face font.Face, col [3]uint8) *image.RGBA {
	w := font.MeasureString(face, str).Ceil() + 4
	if w < 4 {
		w = 4
	}
	h := int(math.Ceil(l2FontSize * 1.45))
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	d := &font.Drawer{
		Dst:  img,
		Src:  image.NewUniform(color.RGBA{col[0], col[1], col[2], 255}),
		Face: face,
		Dot:  fixed.P(2, int(l2FontSize)),
	}
	d.DrawString(str)
	return img
}

func (s *l2Scene) l2DrawDocText(dst *image.RGBA, p l2Projector, str string, x, yBase float64, col [3]uint8, alpha float64, face font.Face, scale float64) {
	if alpha < 0.02 || str == "" {
		return
	}
	img := s.l2TextImage(str, face, col)
	l2ScaleAlpha(img, alpha)
	docW := float64(img.Bounds().Dx()) * scale
	docH := float64(img.Bounds().Dy()) * scale
	l2WarpImage(dst, p, img, x, yBase-l2FontSize*scale, docW, docH)
}

func l2BrightAt(d float64) float64 {
	if d < 0.55 {
		return 1
	}
	return 0.22 + 0.78*math.Exp(-(d-0.55)*0.55)
}

func (s *l2Scene) l2LineImage(line *l2DocLine, t float64) *image.RGBA {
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
	h := int(math.Ceil(l2FontSize * 1.45))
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
		col := l2Palette[tok.role]
		face := s.l2Faces.code
		if tok.role == "cm" || tok.role == "cmt" {
			face = s.l2Faces.codeItalic
		}
		d := &font.Drawer{
			Dst:  img,
			Src:  image.NewUniform(color.RGBA{col[0], col[1], col[2], 255}),
			Face: face,
			Dot:  fixed.P(int((line.x0+float64(tok.c0))*s.cw)+4, int(l2FontSize)),
		}
		d.DrawString(string(runes[tok.c0 : tok.c0+n]))
		if tok.err && t >= tok.t1+0.25 && cnt >= tok.c1 {
			xa := int((line.x0+float64(tok.c0))*s.cw) + 4
			xb := int((line.x0+float64(tok.c1))*s.cw) + 4
			for x, k := xa, 0; x <= xb; x, k = x+3, k+1 {
				y := int(math.Ceil(l2FontSize*1.3)) + 2
				if k%2 == 0 {
					y -= 3
				}
				for dy := 0; dy < 2; dy++ {
					if x >= 0 && x < w && y+dy >= 0 && y+dy < h {
						o := img.PixOffset(x, y+dy)
						img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3] = 220, 38, 38, 242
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
		col := l2Palette[role]
		for i := 0; i < 3; i++ {
			col[i] = uint8(float64(col[i]) * hot * (1 - hot*0.35))
		}
		d := &font.Drawer{
			Dst:  img,
			Src:  image.NewUniform(color.RGBA{col[0], col[1], col[2], uint8(hot * 255)}),
			Face: s.l2Faces.code,
			Dot:  fixed.P(int((line.x0+float64(c))*s.cw)+4, int(l2FontSize)),
		}
		d.DrawString(string(runes[c]))
	}
	return img
}

func (s *l2Scene) l2DrawBand(img *image.RGBA, p l2Projector, cam l2Camera, amt, t float64) {
	if amt < 0.01 {
		return
	}
	yc := cam.fy
	hh := 0.5 * l2LineHeight
	xa := cam.fx - 1.6*l2VidW/cam.z
	xb := cam.fx + 1.6*l2VidW/cam.z
	steps := 16
	for i := 0; i < steps; i++ {
		k0 := float64(i) / float64(steps)
		k1 := float64(i+1) / float64(steps)
		mid := (k0 + k1) / 2
		alpha := amt * 0.85 * math.Sin(mid*math.Pi)
		y0 := yc - hh*1.25 + k0*2.5*hh
		y1 := yc - hh*1.25 + k1*2.5*hh
		l2FillQuad(img, p, xa, y0, xb, y1, [3]uint8{219, 234, 254}, alpha)
	}
	for _, y := range []float64{yc - hh*0.82, yc + hh*0.82} {
		l2FillQuad(img, p, xa, y-1, xb, y+1, [3]uint8{147, 197, 253}, 0.7*amt)
	}
	sweep := math.Mod(t, 2.6) / 2.6
	sx := xa + (xb-xa)*sweep
	for i := 0; i < 28; i++ {
		k0 := float64(i) / 28
		k1 := float64(i+1) / 28
		mx := xa + (xb-xa)*(k0+k1)/2
		d := math.Abs(mx-sx) / (0.16 * (xb - xa))
		if d >= 1 {
			continue
		}
		l2FillQuad(img, p, xa+(xb-xa)*k0, yc-hh*0.82, xa+(xb-xa)*k1, yc+hh*0.82, [3]uint8{255, 255, 255}, 0.16*amt*(1-d)*(1-d))
	}
}

func (s *l2Scene) l2DrawParticles(img *image.RGBA, t float64, front bool) {
	cols := [][3]uint8{{147, 197, 253}, {216, 180, 254}}
	for _, pt := range s.particles {
		if pt.front != front {
			continue
		}
		y := math.Mod(math.Mod(pt.y-t*pt.vy, l2VidH+160)+l2VidH+160, l2VidH+160) - 80
		x := pt.x + math.Sin(t*0.4+pt.ph)*24
		r := pt.r
		a := pt.a * (0.7 + 0.3*math.Sin(t*0.8+pt.ph))
		x0 := int(math.Max(0, x-r))
		x1 := int(math.Min(l2VidW-1, x+r))
		y0 := int(math.Max(0, y-r))
		y1 := int(math.Min(l2VidH-1, y+r))
		for yy := y0; yy <= y1; yy++ {
			for xx := x0; xx <= x1; xx++ {
				d := math.Hypot(float64(xx)-x, float64(yy)-y) / r
				if d >= 1 {
					continue
				}
				l2BlendPixel(img, xx, yy, cols[pt.sprite], a*(1-d)*(1-d))
			}
		}
	}
}

func (s *l2Scene) l2DrawChrome(img *image.RGBA, p l2Projector, cam l2Camera, t float64) {
	amt := 1 - l2SmoothF((math.Abs(-3.3*l2LineHeight-cam.fy)/l2LineHeight-1.5)/3.5)
	if amt < 0.02 {
		return
	}
	tx := -3.2 * s.cw
	tabY := -3.3 * l2LineHeight
	tabW := float64(font.MeasureString(s.l2Faces.ui, s.fileTab).Ceil()) * 0.8
	inactiveW := 7.2 * s.cw
	switchP := l2SmoothF((t - 0.75) / 0.65)
	switchP = switchP * switchP * (3 - 2*switchP)
	l2FillQuad(img, p, tx, tabY-1.02*l2LineHeight, tx+inactiveW, tabY+0.38*l2LineHeight, [3]uint8{241, 245, 249}, 0.9*amt*switchP)
	l2FillQuad(img, p, tx+0.55*s.cw, tabY-0.62*l2LineHeight, tx+1.75*s.cw, tabY-0.08*l2LineHeight, [3]uint8{203, 140, 100}, 0.85*amt*switchP)
	s.l2DrawDocText(img, p, "RS", tx+0.62*s.cw, tabY-0.18*l2LineHeight, [3]uint8{255, 255, 255}, amt*switchP, s.l2Faces.uiBold, 0.55)
	s.l2DrawDocText(img, p, "main.rs", tx+2.3*s.cw, tabY-0.14*l2LineHeight, [3]uint8{100, 116, 139}, amt*switchP, s.l2Faces.ui, 0.72)
	ax := tx + inactiveW*switchP
	l2FillQuad(img, p, ax+3, tabY-0.94*l2LineHeight+5, ax+tabW+6.4*s.cw+3, tabY+0.44*l2LineHeight, [3]uint8{100, 116, 139}, 0.14*amt)
	l2FillQuad(img, p, ax, tabY-1.02*l2LineHeight, ax+tabW+6.4*s.cw, tabY+0.38*l2LineHeight, [3]uint8{255, 255, 255}, 0.97*amt)
	l2FillQuad(img, p, ax, tabY-1.02*l2LineHeight, ax+(tabW+6.4*s.cw)*l2SmoothF((t-0.85)/0.55), tabY-1.02*l2LineHeight+3, [3]uint8{239, 68, 68}, 0.95*amt)
	l2FillQuad(img, p, ax+0.7*s.cw, tabY-0.68*l2LineHeight, ax+2.3*s.cw, tabY-0.02*l2LineHeight, [3]uint8{185, 92, 48}, 0.95*amt)
	s.l2DrawDocText(img, p, "RS", ax+0.78*s.cw, tabY-0.18*l2LineHeight, [3]uint8{255, 255, 255}, amt, s.l2Faces.uiBold, 0.62)
	s.l2DrawDocText(img, p, s.fileTab, ax+2.9*s.cw, tabY-0.14*l2LineHeight, [3]uint8{31, 41, 55}, amt, s.l2Faces.ui, 0.8)
	s.l2DrawDocText(img, p, "x", ax+tabW+4.9*s.cw, tabY-0.16*l2LineHeight, [3]uint8{148, 163, 184}, amt*l2SmoothF((t-1.3)/0.4), s.l2Faces.ui, 0.66)
	crumbY := -1.7 * l2LineHeight
	s.l2DrawDocText(img, p, "src", tx, crumbY, [3]uint8{100, 116, 139}, amt, s.l2Faces.ui, 0.74)
	srcW := float64(font.MeasureString(s.l2Faces.ui, "src").Ceil()) * 0.74
	s.l2DrawDocText(img, p, ">", tx+srcW+0.5*s.cw, crumbY, [3]uint8{148, 163, 184}, amt, s.l2Faces.code, 0.7)
	fileX := tx + srcW + 1.7*s.cw
	sheenX := fileX + tabW*0.925*math.Mod(t*0.4, 1.5)/1.5
	l2FillQuad(img, p, sheenX-1.6*s.cw, crumbY-0.55*l2LineHeight, sheenX+1.6*s.cw, crumbY+0.08*l2LineHeight, [3]uint8{219, 234, 254}, 0.35*amt)
	s.l2DrawDocText(img, p, s.fileTab, fileX, crumbY, [3]uint8{71, 85, 105}, amt, s.l2Faces.ui, 0.74)
	bx := fileX + tabW*0.925 + 0.6*s.cw
	s.l2DrawDocText(img, p, ">", bx, crumbY, [3]uint8{148, 163, 184}, amt, s.l2Faces.code, 0.7)
	l2FillQuad(img, p, bx+1.5*s.cw, crumbY-0.52*l2LineHeight, bx+2.1*s.cw, crumbY-0.14*l2LineHeight, [3]uint8{147, 51, 234}, 0.9*amt)
	fnRunes := []rune(s.fnName)
	reveal := int(l2ClampF((t-1.05)/0.85, 0, 1) * float64(len(fnRunes)+1))
	if reveal > len(fnRunes) {
		reveal = len(fnRunes)
	}
	shown := string(fnRunes[:reveal])
	fnW := float64(font.MeasureString(s.l2Faces.ui, shown).Ceil()) * 0.74
	pillA := 0.16 + 0.1*math.Sin(t*4)
	l2FillQuad(img, p, bx+2.45*s.cw, crumbY-0.58*l2LineHeight, bx+2.75*s.cw+fnW, crumbY+0.1*l2LineHeight, [3]uint8{147, 197, 253}, pillA*amt)
	s.l2DrawDocText(img, p, shown, bx+2.6*s.cw, crumbY, [3]uint8{37, 99, 235}, amt, s.l2Faces.ui, 0.74)
	if reveal < len(fnRunes) && int(t*2.4)%2 == 0 {
		l2FillQuad(img, p, bx+2.7*s.cw+fnW, crumbY-0.55*l2LineHeight, bx+2.7*s.cw+fnW+2.5, crumbY+0.05*l2LineHeight, [3]uint8{37, 99, 235}, 0.9*amt)
	}
}

func (s *l2Scene) l2DrawGutter(img *image.RGBA, p l2Projector, t float64, cam l2Camera, lo, hi int) {
	for li := lo; li <= hi; li++ {
		line := &s.doc[li]
		if line.born > t {
			continue
		}
		yb := float64(li) * l2LineHeight
		d := math.Abs(yb-0.28*l2FontSize-cam.fy) / l2LineHeight
		b := l2BrightAt(d)
		if b < 0.02 {
			continue
		}
		num := strconv.Itoa(li + 1)
		col := [3]uint8{148, 163, 184}
		if d < 0.55 {
			col = [3]uint8{71, 85, 105}
		}
		s.l2DrawDocText(img, p, num, -(2+float64(len(num)))*s.cw, yb, col, b, s.l2Faces.code, 1)
		if li > 0 {
			l2FillQuad(img, p, -1.0*s.cw, yb-0.28*l2FontSize-0.44*l2LineHeight, -0.84*s.cw, yb-0.28*l2FontSize+0.44*l2LineHeight, [3]uint8{22, 163, 74}, 0.8*b)
		}
		for k := 0; k < line.ind; k++ {
			gx := float64(k)*l2IndentCols*s.cw + 0.3*s.cw
			a := 0.08 * b
			if d < 1.2 {
				a = 0.16 * b
			}
			l2FillQuad(img, p, gx, yb-0.28*l2FontSize-0.5*l2LineHeight, gx+1.6, yb-0.28*l2FontSize+0.5*l2LineHeight, [3]uint8{203, 213, 225}, a*2)
		}
	}
}

func (s *l2Scene) l2DrawMinimap(img *image.RGBA, p l2Projector, t float64, cam l2Camera, lo, hi int, amt float64) {
	if amt < 0.02 {
		return
	}
	for li := lo; li <= hi; li++ {
		line := &s.doc[li]
		if line.born > t {
			continue
		}
		yb := float64(li)*l2LineHeight - 0.28*l2FontSize
		for _, tok := range line.tokens {
			if tok.role == "sp" {
				continue
			}
			x0 := s.mapX + (line.x0+float64(tok.c0))*s.cw*0.45
			l2FillQuad(img, p, x0, yb-0.17*l2LineHeight, x0+float64(tok.c1-tok.c0)*s.cw*0.45-1, yb+0.17*l2LineHeight, l2Palette[tok.role], 0.62*amt)
		}
	}
	l2FillQuad(img, p, s.mapX-0.6*s.cw, -0.6*l2LineHeight, s.mapX-0.6*s.cw+2, float64(len(s.doc))*l2LineHeight, [3]uint8{203, 213, 225}, 0.5*amt)
	span := 0.95 * l2VidH / cam.z
	vy0 := cam.fy - span
	vy1 := cam.fy + span
	mw := 15 * s.cw
	pulse := 0.75 + 0.25*math.Sin(t*3.2)
	l2FillQuad(img, p, s.mapX-0.8*s.cw, vy0, s.mapX+mw, vy1, [3]uint8{147, 197, 253}, 0.14*amt*pulse)
	for _, e := range []struct{ x0, y0, x1, y1 float64 }{
		{s.mapX - 0.8*s.cw, vy0, s.mapX + mw, vy0 + 3},
		{s.mapX - 0.8*s.cw, vy1 - 3, s.mapX + mw, vy1},
		{s.mapX - 0.8*s.cw, vy0, s.mapX - 0.8*s.cw + 3, vy1},
		{s.mapX + mw - 3, vy0, s.mapX + mw, vy1},
	} {
		l2FillQuad(img, p, e.x0, e.y0, e.x1, e.y1, [3]uint8{59, 130, 246}, 0.55*amt*pulse)
	}
	ay := float64(cam.caretLine)*l2LineHeight - 0.28*l2FontSize
	l2FillQuad(img, p, s.mapX-1.1*s.cw, ay-0.3*l2LineHeight, s.mapX-0.8*s.cw, ay+0.3*l2LineHeight, [3]uint8{37, 99, 235}, 0.95*amt)
}

func (s *l2Scene) l2DrawPopup(img *image.RGBA, p l2Projector, t float64, cam l2Camera, amt float64) {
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
			a := l2SmoothF((t-tin)/0.22) * (1 - l2SmoothF((t-tout)/0.2)) * amt
			a = a * a * (3 - 2*a)
			if a < 0.02 {
				continue
			}
			rows := append([]string{tok.text}, tok.pop...)
			cols := 0
			for _, r := range rows {
				cols = int(math.Max(float64(cols), float64(len(r))))
			}
			cols += 8
			rh := 0.8 * l2LineHeight
			x0 := (line.x0+float64(tok.c0))*s.cw - 0.5*s.cw - (1-a)*7
			y0 := float64(li)*l2LineHeight + 0.48*l2LineHeight + (1-a)*18
			x1 := x0 + float64(cols)*s.cw
			y1 := y0 + float64(len(rows))*rh
			l2FillQuad(img, p, x0-2, y0+4, x1+8, y1+10, [3]uint8{100, 116, 139}, 0.16*a)
			l2FillQuad(img, p, x0-6, y0-6, x1+6, y1+6, [3]uint8{147, 197, 253}, 0.25*a)
			l2FillQuad(img, p, x0, y0, x1, y1, [3]uint8{255, 255, 255}, 0.98*a)
			l2FillQuad(img, p, x0+1, y0+1, x1-1, y0+rh-1, [3]uint8{219, 234, 254}, 0.95*a)
			sheen := x0 + (x1-x0)*math.Mod(t*0.55, 1.4)/1.4
			l2FillQuad(img, p, sheen-2.2*s.cw, y0+1, sheen+2.2*s.cw, y0+rh-1, [3]uint8{255, 255, 255}, 0.22*a)
			for i, r := range rows {
				ry := y0 + float64(i)*rh
				iconCol := [3]uint8{147, 51, 234}
				textCol := [3]uint8{31, 41, 55}
				kind := "fn"
				if i > 0 {
					iconCol = [3]uint8{168, 85, 247}
					textCol = [3]uint8{71, 85, 105}
					kind = "method"
				}
				l2FillQuad(img, p, x0+0.5*s.cw, ry+0.22*rh, x0+1.3*s.cw, ry+0.78*rh, iconCol, 0.95*a)
				s.l2DrawDocText(img, p, r, x0+2.0*s.cw, ry+0.7*rh, textCol, a, s.l2Faces.code, 0.82)
				s.l2DrawDocText(img, p, kind, x1-6.2*s.cw, ry+0.7*rh, [3]uint8{100, 116, 139}, a*0.8, s.l2Faces.code, 0.6)
			}
		}
	}
}

func (s *l2Scene) l2DrawCaret(img *image.RGBA, p l2Projector, t float64, cam l2Camera, amt float64) {
	if amt < 0.02 {
		return
	}
	line := &s.doc[cam.caretLine]
	x := (line.x0+float64(cam.caretCol))*s.cw - 1.4
	yb := float64(cam.caretLine) * l2LineHeight
	idle := t - cam.caretLast
	on := 1.0
	if idle >= 0.5 && int((idle-0.5)*2.3)%2 != 0 {
		on = 0.1
	}
	hot := math.Max(0, 1-idle/0.3)
	for _, g := range []struct {
		w   float64
		a   float64
		col [3]uint8
	}{
		{26, 0.05, [3]uint8{147, 197, 253}},
		{14, 0.1, [3]uint8{96, 165, 250}},
		{7, 0.18, [3]uint8{59, 130, 246}},
	} {
		l2FillQuad(img, p, x-g.w/2+1.6, yb-0.98*l2FontSize, x+g.w/2+1.6, yb+0.27*l2FontSize, g.col, g.a*on*amt*(0.8+0.5*hot))
	}
	l2FillQuad(img, p, x, yb-0.98*l2FontSize, x+3.4, yb+0.27*l2FontSize, [3]uint8{37, 99, 235}, 0.98*on*amt)
}

func l2FillRect(img *image.RGBA, x0, y0, x1, y1 float64, col [3]uint8, alpha float64) {
	ix0 := int(math.Max(0, math.Floor(x0)))
	iy0 := int(math.Max(0, math.Floor(y0)))
	ix1 := int(math.Min(l2VidW-1, math.Ceil(x1)))
	iy1 := int(math.Min(l2VidH-1, math.Ceil(y1)))
	for y := iy0; y <= iy1; y++ {
		for x := ix0; x <= ix1; x++ {
			l2BlendPixel(img, x, y, col, alpha)
		}
	}
}

func l2RoundRect(img *image.RGBA, x0, y0, x1, y1, r float64, col [3]uint8, alpha float64) {
	ix0 := int(math.Max(0, math.Floor(x0)))
	iy0 := int(math.Max(0, math.Floor(y0)))
	ix1 := int(math.Min(l2VidW-1, math.Ceil(x1)))
	iy1 := int(math.Min(l2VidH-1, math.Ceil(y1)))
	for y := iy0; y <= iy1; y++ {
		for x := ix0; x <= ix1; x++ {
			fx, fy := float64(x)+0.5, float64(y)+0.5
			cx := l2ClampF(fx, x0+r, x1-r)
			cy := l2ClampF(fy, y0+r, y1-r)
			if math.Hypot(fx-cx, fy-cy) <= r {
				l2BlendPixel(img, x, y, col, alpha)
			}
		}
	}
}

func (s *l2Scene) l2DrawScreenText(img *image.RGBA, str string, x, yBase float64, col [3]uint8, alpha float64, face font.Face) float64 {
	if alpha < 0.02 || str == "" {
		return 0
	}
	w := font.MeasureString(face, str).Ceil() + 4
	h := 56
	txt := image.NewRGBA(image.Rect(0, 0, w, h))
	d := &font.Drawer{
		Dst:  txt,
		Src:  image.NewUniform(color.RGBA{col[0], col[1], col[2], 255}),
		Face: face,
		Dot:  fixed.P(2, 38),
	}
	d.DrawString(str)
	l2ScaleAlpha(txt, alpha)
	draw.Draw(img, image.Rect(int(x), int(yBase)-38, int(x)+w, int(yBase)-38+h), txt, image.Point{}, draw.Over)
	return float64(w - 4)
}

func l2TruncRunes(str string, n int) string {
	r := []rune(str)
	if len(r) <= n {
		return str
	}
	return string(r[:n-1]) + "…"
}

func (s *l2Scene) l2DrawSidebar(img *image.RGBA, t float64, cam l2Camera) {
	introVis := l2SmoothF((t-0.15)/0.85) * (1 - l2SmoothF((t-2.75)/0.75))
	pullVis := 0.0
	if t > 3.6 {
		pullVis = cam.pull
	}
	vis := math.Max(introVis, pullVis)
	if vis < 0.01 {
		return
	}
	ease := vis * vis * (3 - 2*vis)
	width := 254.0
	x0 := 8 - (1-ease)*(width+26)
	x1 := x0 + width
	y0, y1 := 8.0, 588.0
	l2RoundRect(img, x0+5, y0+7, x1+5, y1+7, 14, [3]uint8{100, 116, 139}, 0.16*vis)
	l2RoundRect(img, x0, y0, x1, y1, 14, [3]uint8{243, 244, 246}, 0.97*vis)
	l2FillRect(img, x1-1.5, y0+14, x1, y1-14, [3]uint8{203, 213, 225}, 0.8*vis)
	s.l2DrawScreenText(img, "EXPLORER", x0+20, y0+40, [3]uint8{100, 116, 139}, vis, s.l2Faces.tiny)
	s.l2DrawScreenText(img, "···", x1-46, y0+40, [3]uint8{148, 163, 184}, vis, s.l2Faces.smallBold)
	type row struct {
		indent float64
		kind   string
		label  string
		active bool
		open   bool
	}
	rows := []row{
		{0, "folder", strings.ToUpper(l2TruncRunes(s.fnName, 18)), false, true},
		{1, "folder", "src", false, true},
		{2, "file", "main.rs", false, false},
		{2, "file", l2TruncRunes(s.fileTab, 20), true, false},
		{2, "file", "memory.rs", false, false},
		{2, "file", "echo.rs", false, false},
		{1, "folder", "assets", false, false},
		{1, "file", "Cargo.toml", false, false},
		{1, "file", "README.md", false, false},
		{1, "file", ".gitignore", false, false},
	}
	ry := y0 + 62
	for i, r := range rows {
		rowIn := l2SmoothF((t - 0.35 - float64(i)*0.09) / 0.45)
		a := vis * math.Max(rowIn, pullVis)
		if a < 0.02 {
			ry += 37
			continue
		}
		slide := (1 - math.Max(rowIn, pullVis)) * 20
		rx := x0 + 16 + r.indent*20 + slide
		if r.active {
			l2RoundRect(img, x0+8, ry-24, x1-8, ry+9, 7, [3]uint8{219, 234, 254}, 0.95*a)
			l2FillRect(img, x0+8, ry-24, x0+11.5, ry+9, [3]uint8{37, 99, 235}, 0.95*a)
			sheen := x0 + 8 + (width-16)*math.Mod(t*0.45, 1.6)/1.6
			l2FillRect(img, sheen-26, ry-24, sheen+26, ry+9, [3]uint8{255, 255, 255}, 0.18*a)
		}
		if r.kind == "folder" {
			chev := ">"
			if r.open {
				chev = "v"
			}
			s.l2DrawScreenText(img, chev, rx, ry, [3]uint8{100, 116, 139}, a, s.l2Faces.tiny)
			l2RoundRect(img, rx+15, ry-16, rx+37, ry-1, 3, [3]uint8{245, 197, 66}, 0.95*a)
			l2FillRect(img, rx+15, ry-19, rx+27, ry-14, [3]uint8{245, 197, 66}, 0.95*a)
			s.l2DrawScreenText(img, r.label, rx+45, ry, [3]uint8{51, 65, 85}, a, s.l2Faces.smallBold)
		} else {
			badge := "RS"
			bcol := [3]uint8{185, 92, 48}
			if strings.HasSuffix(r.label, ".toml") {
				badge = "T"
				bcol = [3]uint8{100, 116, 139}
			} else if strings.HasSuffix(r.label, ".md") {
				badge = "M"
				bcol = [3]uint8{37, 99, 235}
			} else if strings.HasPrefix(r.label, ".") {
				badge = "G"
				bcol = [3]uint8{71, 85, 105}
			}
			l2RoundRect(img, rx+15, ry-17, rx+38, ry, 3, bcol, 0.95*a)
			s.l2DrawScreenText(img, badge, rx+18, ry-3, [3]uint8{255, 255, 255}, a, s.l2Faces.tiny)
			tcol := [3]uint8{71, 85, 105}
			face := s.l2Faces.small
			if r.active {
				tcol = [3]uint8{30, 58, 138}
				face = s.l2Faces.smallBold
			}
			s.l2DrawScreenText(img, r.label, rx+46, ry, tcol, a, face)
			if r.active {
				dot := 0.6 + 0.4*math.Sin(t*4.5)
				l2RoundRect(img, x1-26, ry-12, x1-18, ry-4, 4, [3]uint8{37, 99, 235}, a*dot)
			}
		}
		ry += 37
	}
	oy := ry + 26
	l2FillRect(img, x0+16, oy-28, x1-16, oy-27, [3]uint8{203, 213, 225}, 0.7*vis)
	s.l2DrawScreenText(img, "OUTLINE", x0+20, oy, [3]uint8{100, 116, 139}, vis, s.l2Faces.tiny)
	l2RoundRect(img, x0+22, oy+14, x0+30, oy+22, 4, [3]uint8{147, 51, 234}, 0.9*vis)
	s.l2DrawScreenText(img, l2TruncRunes(s.fnName, 20), x0+40, oy+28, [3]uint8{37, 99, 235}, vis, s.l2Faces.small)
}

func (s *l2Scene) l2DrawStatusBar(img *image.RGBA, t float64, cam l2Camera) {
	a := l2SmoothF(t / 0.7)
	if a < 0.01 {
		return
	}
	h := 36.0
	y1 := float64(l2VidH) - 8
	y0 := y1 - h*a
	l2RoundRect(img, 8, y0, l2VidW-8, y1, 10, [3]uint8{0, 122, 204}, 0.97*a)
	l2FillRect(img, 8, y0, l2VidW-8, y0+1.5, [3]uint8{125, 211, 252}, 0.5*a)
	by := y1 - 11
	white := [3]uint8{255, 255, 255}
	l2RoundRect(img, 24, by-14, 31, by-7, 3.5, white, 0.95*a)
	l2RoundRect(img, 24, by-5, 31, by+2, 3.5, white, 0.95*a)
	l2RoundRect(img, 38, by-14, 45, by-7, 3.5, white, 0.95*a)
	l2FillRect(img, 26.5, by-10, 28.5, by-2, white, 0.9*a)
	l2FillRect(img, 28, by-11.5, 40, by-9.5, white, 0.9*a)
	s.l2DrawScreenText(img, "main", 54, by, white, a, s.l2Faces.small)
	l2RoundRect(img, 112, by-15, 128, by+1, 8, [3]uint8{239, 68, 68}, 0.95*a)
	s.l2DrawScreenText(img, "x", 116.5, by-1, white, a, s.l2Faces.tiny)
	s.l2DrawScreenText(img, "0", 133, by, white, a, s.l2Faces.small)
	l2FillRect(img, 158, by-2, 174, by+1, [3]uint8{250, 204, 21}, 0.95*a)
	l2FillRect(img, 164, by-15, 168, by-2, [3]uint8{250, 204, 21}, 0.95*a)
	s.l2DrawScreenText(img, "0", 179, by, white, a, s.l2Faces.small)
	col := cam.caretCol + 1
	if cam.caretLine >= 0 && cam.caretLine < len(s.doc) {
		col += int(s.doc[cam.caretLine].x0)
	}
	right := fmt.Sprintf("Ln %d, Col %d    UTF-8    Rust", cam.caretLine+1, col)
	rw := float64(font.MeasureString(s.l2Faces.small, right).Ceil())
	pulse := 0.55 + 0.45*math.Sin(t*4.5)
	l2RoundRect(img, l2VidW-40-rw, by-13, l2VidW-32-rw, by-5, 4, [3]uint8{74, 222, 128}, a*pulse)
	s.l2DrawScreenText(img, right, l2VidW-24-rw, by, white, a, s.l2Faces.small)
}

func l2InsideWindow(x, y float64) bool {
	const inset, r = 8.0, 18.0
	if x < inset || y < inset || x > l2VidW-inset || y > l2VidH-inset {
		return false
	}
	cx := l2ClampF(x, inset+r, l2VidW-inset-r)
	cy := l2ClampF(y, inset+r, l2VidH-inset-r)
	return math.Hypot(x-cx, y-cy) <= r
}

func (s *l2Scene) l2DrawWindowFrame(img *image.RGBA, t float64) {
	a := l2SmoothF(t / 0.6)
	if a < 0.01 {
		return
	}
	for y := 0; y < l2VidH; y++ {
		for x := 0; x < l2VidW; x++ {
			if x >= 26 && x < l2VidW-26 && y >= 26 && y < l2VidH-26 {
				continue
			}
			fx, fy := float64(x)+0.5, float64(y)+0.5
			if !l2InsideWindow(fx, fy) {
				l2BlendPixel(img, x, y, [3]uint8{226, 232, 240}, a)
			} else if !l2InsideWindow(fx-2, fy) || !l2InsideWindow(fx+2, fy) || !l2InsideWindow(fx, fy-2) || !l2InsideWindow(fx, fy+2) {
				l2BlendPixel(img, x, y, [3]uint8{203, 213, 225}, 0.85*a)
			}
		}
	}
	gy := 30.0
	grey := [3]uint8{148, 163, 184}
	l2FillRect(img, l2VidW-118, gy, l2VidW-102, gy+2.5, grey, 0.75*a)
	l2FillRect(img, l2VidW-84, gy-7, l2VidW-68, gy-4.5, grey, 0.75*a)
	l2FillRect(img, l2VidW-84, gy+4.5, l2VidW-68, gy+7, grey, 0.75*a)
	l2FillRect(img, l2VidW-84, gy-7, l2VidW-81.5, gy+7, grey, 0.75*a)
	l2FillRect(img, l2VidW-70.5, gy-7, l2VidW-68, gy+7, grey, 0.75*a)
	for i := 0; i < 9; i++ {
		k := float64(i) / 8
		l2FillRect(img, l2VidW-50+k*14, gy-7+k*14, l2VidW-47+k*14, gy-4+k*14, grey, 0.75*a)
		l2FillRect(img, l2VidW-50+k*14, gy+4-k*14, l2VidW-47+k*14, gy+7-k*14, grey, 0.75*a)
	}
}

func (s *l2Scene) l2Finalize(img *image.RGBA, fade, gAmt float64) {
	gw, gh := l2VidW/8, l2VidH/8
	glow := make([][3]int32, gw*gh)
	for gy := 0; gy < gh; gy++ {
		for gx := 0; gx < gw; gx++ {
			var acc [3]int32
			for _, off := range [][2]int{{2, 2}, {6, 2}, {2, 6}, {6, 6}} {
				o := ((gy*8+off[1])*l2VidW + gx*8 + off[0]) * 4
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
	_ = gAmt
	fadeI := int32(fade * 256)
	for y := 0; y < l2VidH; y++ {
		gy := y / 8
		row := y * l2VidW
		for x := 0; x < l2VidW; x++ {
			o := (row + x) * 4
			_ = glow[gy*gw+x/8]
			v := int32(s.vig[row+x]) * fadeI / 255
			for i := 0; i < 3; i++ {
				val := int32(img.Pix[o+i]) * v / 256
				if val > 255 {
					val = 255
				}
				img.Pix[o+i] = uint8(val)
			}
			img.Pix[o+3] = 255
		}
	}
}

func (s *l2Scene) l2RenderFrame(t float64, cam l2Camera) *image.RGBA {
	p := l2MakeProj(cam)
	img := image.NewRGBA(image.Rect(0, 0, l2VidW, l2VidH))
	draw.Draw(img, img.Bounds(), s.bg, image.Point{}, draw.Src)
	s.l2DrawParticles(img, t, false)
	span := 0.95 * l2VidH / cam.z
	lo := int(l2ClampF(math.Floor((cam.fy-span)/l2LineHeight), 0, float64(len(s.doc)-1)))
	hi := int(l2ClampF(math.Ceil((cam.fy+span)/l2LineHeight), 0, float64(len(s.doc)-1)))
	calm := (1 - 0.8*cam.pull) * (1 - cam.out)
	bass := 0.5 + 0.3*math.Sin(t*2*math.Pi*1.9)
	s.l2DrawBand(img, p, cam, (0.85+0.3*bass)*calm, t)
	for li := lo; li <= hi; li++ {
		line := &s.doc[li]
		if line.born > t {
			continue
		}
		yb := float64(li) * l2LineHeight
		d := math.Abs(yb-0.28*l2FontSize-cam.fy) / l2LineHeight
		bright := l2BrightAt(d)
		if bright < 0.015 {
			continue
		}
		lineImg := s.l2LineImage(line, t)
		if lineImg == nil {
			continue
		}
		l2ScaleAlpha(lineImg, bright)
		docW := float64(lineImg.Bounds().Dx())
		docH := float64(lineImg.Bounds().Dy())
		strip := 8 * s.cw
		for sx := 0.0; sx < docW; sx += strip {
			sw := math.Min(strip, docW-sx)
			sub := lineImg.SubImage(image.Rect(int(sx), 0, int(sx+sw), int(docH))).(*image.RGBA)
			l2WarpImage(img, p, sub, -4+sx, yb-l2FontSize, sw, docH)
		}
		if d < 0.55 {
			refl := image.NewRGBA(lineImg.Bounds())
			for ry := 0; ry < int(docH); ry++ {
				srcRow := lineImg.Pix[(int(docH)-1-ry)*lineImg.Stride : (int(docH)-ry)*lineImg.Stride]
				copy(refl.Pix[ry*refl.Stride:(ry+1)*refl.Stride], srcRow)
			}
			l2ScaleAlpha(refl, 0.16)
			for sx := 0.0; sx < docW; sx += strip {
				sw := math.Min(strip, docW-sx)
				sub := refl.SubImage(image.Rect(int(sx), 0, int(sx+sw), int(docH))).(*image.RGBA)
				l2WarpImage(img, p, sub, -4+sx, yb-l2FontSize+docH+6, sw, docH)
			}
		}
	}
	s.l2DrawGutter(img, p, t, cam, lo, hi)
	s.l2DrawChrome(img, p, cam, t)
	s.l2DrawMinimap(img, p, t, cam, lo, hi, math.Max(cam.out, cam.pull*0.45))
	s.l2DrawPopup(img, p, t, cam, calm)
	s.l2DrawCaret(img, p, t, cam, 1-0.7*cam.out)
	s.l2DrawParticles(img, t, true)
	s.l2DrawSidebar(img, t, cam)
	s.l2DrawStatusBar(img, t, cam)
	s.l2DrawWindowFrame(img, t)
	fade := math.Min(l2SmoothF(t/0.8), 1-l2SmoothF((t-(s.dur-1.0))/1.0))
	s.l2Finalize(img, fade, 0.9*(0.6+0.4*fade))
	return img
}

type l2LyricAudioCandidate struct {
	ID       string  `json:"id"`
	Title    string  `json:"title"`
	Channel  string  `json:"channel"`
	Uploader string  `json:"uploader"`
	Duration float64 `json:"duration"`
}

func l2PickLyricAudio(candidates []l2LyricAudioCandidate, duration float64) string {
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

func l2DownloadLyricAudio(query string, duration float64, audioFile string) bool {
	if _, err := exec.LookPath("yt-dlp"); err != nil {
		return false
	}
	target := "ytsearch1:" + query
	if duration > 0 {
		out, err := exec.Command("yt-dlp", "--dump-json", "--no-playlist", "--flat-playlist", "ytsearch5:"+query).Output()
		if err == nil {
			var candidates []l2LyricAudioCandidate
			for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
				var c l2LyricAudioCandidate
				if json.Unmarshal([]byte(line), &c) == nil {
					candidates = append(candidates, c)
				}
			}
			if id := l2PickLyricAudio(candidates, duration); id != "" {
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

func l2RenderLyricVideo(title string, lines []lyricLine, query string, duration float64) ([]byte, error) {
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
	seed := l2HashSeed(title + "|" + query)
	sc, err := l2NewScene(title, lines, start, dur, seed)
	if err != nil {
		return nil, err
	}
	audioFile := filepath.Join(tmp, "audio.m4a")
	hasAudio := l2DownloadLyricAudio(query, duration, audioFile)
	outFile := filepath.Join(tmp, "video.mp4")
	args := []string{"-y", "-v", "error", "-f", "rawvideo", "-pix_fmt", "rgba",
		"-s", fmt.Sprintf("%dx%d", l2VidW, l2VidH), "-r", strconv.Itoa(l2VidFPS), "-i", "pipe:0"}
	if hasAudio {
		args = append(args, "-ss", strconv.FormatFloat(start, 'f', 2, 64),
			"-t", strconv.FormatFloat(dur, 'f', 2, 64), "-i", audioFile,
			"-map", "0:v:0", "-map", "1:a:0")
	}
	args = append(args, "-vf", "fps=60,scale=1080:1920:flags=lanczos,format=yuv420p", "-c:v", "libx264",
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
	frames := int(math.Round(dur * l2VidFPS))
	cams := make([]l2Camera, frames)
	for f := 0; f < frames; f++ {
		cams[f] = sc.l2StepCam(float64(f)/l2VidFPS, 1.0/l2VidFPS)
	}
	workers := runtime.NumCPU()
	if workers > 4 {
		workers = 4
	}
	workerScenes := make([]*l2Scene, workers)
	for w := 0; w < workers; w++ {
		clone := *sc
		code, err := l2LoadFace(gomono.TTF, l2FontSize)
		if err != nil {
			return nil, err
		}
		codeItalic, err := l2LoadFace(gomonoitalic.TTF, l2FontSize)
		if err != nil {
			return nil, err
		}
		ui, err := l2LoadFace(goregular.TTF, l2FontSize)
		if err != nil {
			return nil, err
		}
		uiBold, err := l2LoadFace(gobold.TTF, l2FontSize)
		if err != nil {
			return nil, err
		}
		hud, err := l2LoadFace(goregular.TTF, 21)
		if err != nil {
			return nil, err
		}
		small, err := l2LoadFace(goregular.TTF, 19)
		if err != nil {
			return nil, err
		}
		smallBold, err := l2LoadFace(gobold.TTF, 19)
		if err != nil {
			return nil, err
		}
		tiny, err := l2LoadFace(gobold.TTF, 13)
		if err != nil {
			return nil, err
		}
		clone.l2Faces = l2Faces{code: code, codeItalic: codeItalic, ui: ui, uiBold: uiBold, hud: hud, small: small, smallBold: smallBold, tiny: tiny}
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
				rendered[w] = workerScenes[w].l2RenderFrame(float64(base+w)/l2VidFPS, cams[base+w])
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
