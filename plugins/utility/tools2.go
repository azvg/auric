package utility

import (
	"auric/plugins/core"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"
)

var httpClient = &http.Client{Timeout: 10 * time.Second}

var (
	currencyAPIBase   = "https://api.exchangerate.host"
	dictionaryAPIBase = "https://api.dictionaryapi.dev/api/v2/entries"
	shortenerBase     = "https://is.gd"
)

type calcParser struct {
	input string
	pos   int
}

func evalCalc(input string) (float64, error) {
	p := &calcParser{input: strings.TrimSpace(input)}
	if p.input == "" {
		return 0, errors.New("empty expression")
	}
	v, err := p.parseExpr()
	if err != nil {
		return 0, err
	}
	p.skipSpaces()
	if p.pos != len(p.input) {
		return 0, fmt.Errorf("unexpected character %q", p.input[p.pos])
	}
	return v, nil
}

func (p *calcParser) skipSpaces() {
	for p.pos < len(p.input) && unicode.IsSpace(rune(p.input[p.pos])) {
		p.pos++
	}
}

func (p *calcParser) peek() byte {
	p.skipSpaces()
	if p.pos >= len(p.input) {
		return 0
	}
	return p.input[p.pos]
}

func (p *calcParser) parseExpr() (float64, error) {
	left, err := p.parseTerm()
	if err != nil {
		return 0, err
	}
	for {
		switch p.peek() {
		case '+':
			p.pos++
			right, err := p.parseTerm()
			if err != nil {
				return 0, err
			}
			left += right
		case '-':
			p.pos++
			right, err := p.parseTerm()
			if err != nil {
				return 0, err
			}
			left -= right
		default:
			return left, nil
		}
	}
}

func (p *calcParser) parseTerm() (float64, error) {
	left, err := p.parseFactor()
	if err != nil {
		return 0, err
	}
	for {
		switch p.peek() {
		case '*':
			p.pos++
			right, err := p.parseFactor()
			if err != nil {
				return 0, err
			}
			left *= right
		case '/':
			p.pos++
			right, err := p.parseFactor()
			if err != nil {
				return 0, err
			}
			if right == 0 {
				return 0, errors.New("division by zero")
			}
			left /= right
		case '%':
			p.pos++
			right, err := p.parseFactor()
			if err != nil {
				return 0, err
			}
			if right == 0 {
				return 0, errors.New("division by zero")
			}
			left = float64(int64(left) % int64(right))
		default:
			return left, nil
		}
	}
}

func (p *calcParser) parseFactor() (float64, error) {
	base, err := p.parseUnary()
	if err != nil {
		return 0, err
	}
	if p.peek() == '^' {
		p.pos++
		exp, err := p.parseFactor()
		if err != nil {
			return 0, err
		}
		return math.Pow(base, exp), nil
	}
	return base, nil
}

func (p *calcParser) parseUnary() (float64, error) {
	switch p.peek() {
	case '-':
		p.pos++
		v, err := p.parseUnary()
		return -v, err
	case '+':
		p.pos++
		return p.parseUnary()
	}
	return p.parsePrimary()
}

func (p *calcParser) parsePrimary() (float64, error) {
	p.skipSpaces()
	if p.pos >= len(p.input) {
		return 0, errors.New("unexpected end of expression")
	}
	if p.input[p.pos] == '(' {
		p.pos++
		v, err := p.parseExpr()
		if err != nil {
			return 0, err
		}
		if p.peek() != ')' {
			return 0, errors.New("missing closing parenthesis")
		}
		p.pos++
		return v, nil
	}
	start := p.pos
	dots := 0
	for p.pos < len(p.input) {
		c := p.input[p.pos]
		if c >= '0' && c <= '9' {
			p.pos++
		} else if c == '.' {
			dots++
			if dots > 1 {
				return 0, errors.New("invalid number")
			}
			p.pos++
		} else {
			break
		}
	}
	if start == p.pos {
		return 0, fmt.Errorf("unexpected character %q", p.input[p.pos])
	}
	return strconv.ParseFloat(p.input[start:p.pos], 64)
}

type currencyResponse struct {
	Result float64 `json:"result"`
}

func convertCurrency(amount float64, from, to string) (float64, error) {
	u := fmt.Sprintf("%s/convert?from=%s&to=%s&amount=%s",
		currencyAPIBase, url.QueryEscape(from), url.QueryEscape(to),
		strconv.FormatFloat(amount, 'f', -1, 64))
	resp, err := httpClient.Get(u)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("service returned status %d", resp.StatusCode)
	}
	var out currencyResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return 0, err
	}
	return out.Result, nil
}

type dictionaryEntry struct {
	Word     string `json:"word"`
	Meanings []struct {
		PartOfSpeech string `json:"partOfSpeech"`
		Definitions  []struct {
			Definition string `json:"definition"`
			Example    string `json:"example"`
		} `json:"definitions"`
	} `json:"meanings"`
}

func defineWord(word string) (*dictionaryEntry, error) {
	u := dictionaryAPIBase + "/en/" + url.PathEscape(word)
	resp, err := httpClient.Get(u)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, errWordNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("service returned status %d", resp.StatusCode)
	}
	var entries []dictionaryEntry
	if err := json.NewDecoder(resp.Body).Decode(&entries); err != nil {
		return nil, err
	}
	if len(entries) == 0 {
		return nil, errWordNotFound
	}
	return &entries[0], nil
}

var errWordNotFound = errors.New("word not found")

type shortResponse struct {
	ShortURL string `json:"shorturl"`
}

func shortenURL(longURL string) (string, error) {
	if !strings.HasPrefix(longURL, "http://") && !strings.HasPrefix(longURL, "https://") {
		return "", errors.New("URL must start with http:// or https://")
	}
	u := shortenerBase + "/create.php?format=json&url=" + url.QueryEscape(longURL)
	resp, err := httpClient.Get(u)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("service returned status %d", resp.StatusCode)
	}
	var out shortResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", err
	}
	if out.ShortURL == "" {
		return "", errors.New("shortener returned no URL")
	}
	return out.ShortURL, nil
}

func init() {
	core.Register(&core.Command{
		Pattern:  "calc",
		Category: "utility",
		Func: func(ctx *core.Context) error {
			expr := strings.TrimSpace(ctx.Text)
			if expr == "" {
				ctx.Reply(core.T().CalcUsage)
				return nil
			}
			v, err := evalCalc(expr)
			if err != nil {
				ctx.Reply(core.T().CalcError)
				return nil
			}
			ctx.Reply(fmt.Sprintf(core.T().CalcResult, expr, strconv.FormatFloat(v, 'f', -1, 64)))
			return nil
		},
	})

	core.Register(&core.Command{
		Pattern:  "currency",
		Category: "utility",
		Func: func(ctx *core.Context) error {
			if len(ctx.Args) != 3 {
				ctx.Reply(core.T().CurrencyUsage)
				return nil
			}
			amount, err := strconv.ParseFloat(ctx.Args[0], 64)
			if err != nil {
				ctx.Reply(core.T().CurrencyUsage)
				return nil
			}
			from := strings.ToUpper(ctx.Args[1])
			to := strings.ToUpper(ctx.Args[2])
			if len(from) != 3 || len(to) != 3 {
				ctx.Reply(core.T().CurrencyUsage)
				return nil
			}
			result, err := convertCurrency(amount, from, to)
			if err != nil {
				ctx.Reply(fmt.Sprintf(core.T().CurrencyFailed, err.Error()))
				return nil
			}
			ctx.Reply(fmt.Sprintf(core.T().CurrencyResult,
				strconv.FormatFloat(amount, 'f', -1, 64), from,
				strconv.FormatFloat(result, 'f', 2, 64), to))
			return nil
		},
	})

	core.Register(&core.Command{
		Pattern:  "define",
		Category: "utility",
		Func: func(ctx *core.Context) error {
			word := strings.TrimSpace(ctx.Text)
			if word == "" || strings.Contains(word, " ") {
				ctx.Reply(core.T().DefineUsage)
				return nil
			}
			entry, err := defineWord(strings.ToLower(word))
			if err != nil {
				if err == errWordNotFound {
					ctx.Reply(fmt.Sprintf(core.T().DefineNotFound, word))
				} else {
					ctx.Reply(fmt.Sprintf(core.T().DefineFailed, err.Error()))
				}
				return nil
			}
			var sb strings.Builder
			shown := 0
			for _, m := range entry.Meanings {
				for _, d := range m.Definitions {
					if shown >= 2 {
						break
					}
					fmt.Fprintf(&sb, "_%s_\n%s\n", m.PartOfSpeech, d.Definition)
					shown++
				}
				if shown >= 2 {
					break
				}
			}
			ctx.Reply(fmt.Sprintf(core.T().DefineResult, entry.Word, strings.TrimRight(sb.String(), "\n")))
			return nil
		},
	})

	core.Register(&core.Command{
		Pattern:  "short",
		Category: "utility",
		Func: func(ctx *core.Context) error {
			longURL := strings.TrimSpace(ctx.Text)
			if longURL == "" {
				ctx.Reply(core.T().ShortUsage)
				return nil
			}
			short, err := shortenURL(longURL)
			if err != nil {
				ctx.Reply(fmt.Sprintf(core.T().ShortFailed, err.Error()))
				return nil
			}
			ctx.Reply(fmt.Sprintf(core.T().ShortResult, short))
			return nil
		},
	})
}
