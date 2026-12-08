package plugins

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/rand"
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


func parseDiceArg(arg string) (count, sides int, err error) {
	arg = strings.TrimSpace(strings.ToLower(arg))
	if arg == "" {
		return 1, 6, nil
	}
	if strings.Contains(arg, "d") {
		parts := strings.SplitN(arg, "d", 2)
		if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
			return 0, 0, errors.New("bad dice format")
		}
		count, err = strconv.Atoi(parts[0])
		if err != nil {
			return 0, 0, errors.New("bad dice format")
		}
		sides, err = strconv.Atoi(parts[1])
		if err != nil {
			return 0, 0, errors.New("bad dice format")
		}
	} else {
		sides, err = strconv.Atoi(arg)
		if err != nil {
			return 0, 0, errors.New("bad dice format")
		}
		count = 1
	}
	if count < 1 || count > 20 || sides < 2 || sides > 1000 {
		return 0, 0, errors.New("dice out of range (1-20 dice, 2-1000 sides)")
	}
	return count, sides, nil
}

func rollDice(count, sides int) []int {
	out := make([]int, count)
	for i := range out {
		out[i] = rand.Intn(sides) + 1
	}
	return out
}


var eightBallAnswers = []string{
	"It is certain.", "Without a doubt.", "Yes, definitely.", "Most likely.",
	"Ask again later.", "Cannot predict now.", "Don't count on it.",
	"My reply is no.", "Outlook not so good.", "Signs point to yes.",
	"Yes.", "No.", "Maybe.", "Definitely not.", "It is decidedly so.",
	"Very doubtful.", "You may rely on it.", "Concentrate and ask again.",
	"Better not tell you now.", "As I see it, yes.",
}

var truthQuestions = []string{
	"What is the most embarrassing thing you have ever done?",
	"What is your biggest fear?",
	"Have you ever lied to your best friend? What about?",
	"What is the strangest dream you have ever had?",
	"What is one thing you would change about yourself?",
	"Who was your first crush?",
	"What is the silliest thing you are afraid of?",
	"Have you ever pretended to be sick to skip something?",
	"What is your most used emoji and why?",
	"What is the weirdest food combination you enjoy?",
	"Have you ever talked to yourself in the mirror?",
	"What is the funniest thing that has happened to you this year?",
	"If you could have any superpower, what would it be?",
	"What is your guilty pleasure TV show or song?",
	"Have you ever been caught singing in the shower?",
	"What is the most childish thing you still do?",
	"Who in this group would you trust with your phone for a day?",
	"What is the biggest lie you told as a kid?",
	"If you could switch lives with anyone for a day, who would it be?",
	"What is something you have never told anyone?",
}

var dareChallenges = []string{
	"Send a voice note singing your favourite song.",
	"Do 10 push-ups right now.",
	"Text the 3rd person in your contacts 'I owe you lunch'.",
	"Speak in rhymes for the next 5 minutes.",
	"Take a selfie making your funniest face and send it here.",
	"Do your best impression of a celebrity.",
	"Say the alphabet backwards as fast as you can.",
	"Let the group choose a new display picture for you for a day.",
	"Talk in a robot voice for your next 3 messages.",
	"Do 20 jumping jacks and send a video.",
	"Type your next 3 messages with your eyes closed.",
	"Pretend to be a news reporter and report on what is happening around you.",
	"Send a voice note in a movie-trailer voice.",
	"Balance a book on your head for 30 seconds.",
	"Name 5 countries in 10 seconds.",
	"Do your best animal impression.",
	"Send the last photo in your gallery to the group.",
	"Talk like a pirate for the next 5 minutes.",
	"Draw a cat with your non-dominant hand and share it.",
	"Give a compliment to every person in this group.",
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
	Register(&Command{
		Pattern:  "calc",
		Category: "utility",
		Func: func(ctx *Context) error {
			expr := strings.TrimSpace(ctx.Text)
			if expr == "" {
				ctx.Reply(T().CalcUsage)
				return nil
			}
			v, err := evalCalc(expr)
			if err != nil {
				ctx.Reply(T().CalcError)
				return nil
			}
			ctx.Reply(fmt.Sprintf(T().CalcResult, expr, strconv.FormatFloat(v, 'f', -1, 64)))
			return nil
		},
	})

	Register(&Command{
		Pattern:  "coin",
		Category: "utility",
		Func: func(ctx *Context) error {
			if rand.Intn(2) == 0 {
				ctx.Reply(fmt.Sprintf(T().CoinResult, "Heads"))
			} else {
				ctx.Reply(fmt.Sprintf(T().CoinResult, "Tails"))
			}
			return nil
		},
	})

	Register(&Command{
		Pattern:  "dice",
		Category: "utility",
		Func: func(ctx *Context) error {
			count, sides, err := parseDiceArg(ctx.Text)
			if err != nil {
				ctx.Reply(T().DiceUsage)
				return nil
			}
			rolls := rollDice(count, sides)
			total := 0
			parts := make([]string, len(rolls))
			for i, r := range rolls {
				total += r
				parts[i] = strconv.Itoa(r)
			}
			if count == 1 {
				ctx.Reply(fmt.Sprintf(T().DiceResult, total))
			} else {
				ctx.Reply(fmt.Sprintf("🎲 %s = *%d*", strings.Join(parts, " + "), total))
			}
			return nil
		},
	})

	Register(&Command{
		Pattern:  "8ball",
		Aliases:  []string{"eightball"},
		Category: "utility",
		Func: func(ctx *Context) error {
			ctx.Reply(fmt.Sprintf(T().EightBallResult, eightBallAnswers[rand.Intn(len(eightBallAnswers))]))
			return nil
		},
	})

	Register(&Command{
		Pattern:  "truth",
		Category: "group",
		IsGroup:  true,
		Func: func(ctx *Context) error {
			ctx.Reply(fmt.Sprintf(T().TruthResult, truthQuestions[rand.Intn(len(truthQuestions))]))
			return nil
		},
	})

	Register(&Command{
		Pattern:  "dare",
		Category: "group",
		IsGroup:  true,
		Func: func(ctx *Context) error {
			ctx.Reply(fmt.Sprintf(T().DareResult, dareChallenges[rand.Intn(len(dareChallenges))]))
			return nil
		},
	})

	Register(&Command{
		Pattern:  "currency",
		Aliases:  []string{"convert"},
		Category: "utility",
		Func: func(ctx *Context) error {
			if len(ctx.Args) != 3 {
				ctx.Reply(T().CurrencyUsage)
				return nil
			}
			amount, err := strconv.ParseFloat(ctx.Args[0], 64)
			if err != nil {
				ctx.Reply(T().CurrencyUsage)
				return nil
			}
			from := strings.ToUpper(ctx.Args[1])
			to := strings.ToUpper(ctx.Args[2])
			if len(from) != 3 || len(to) != 3 {
				ctx.Reply(T().CurrencyUsage)
				return nil
			}
			result, err := convertCurrency(amount, from, to)
			if err != nil {
				ctx.Reply(fmt.Sprintf(T().CurrencyFailed, err.Error()))
				return nil
			}
			ctx.Reply(fmt.Sprintf(T().CurrencyResult,
				strconv.FormatFloat(amount, 'f', -1, 64), from,
				strconv.FormatFloat(result, 'f', 2, 64), to))
			return nil
		},
	})

	Register(&Command{
		Pattern:  "define",
		Category: "utility",
		Func: func(ctx *Context) error {
			word := strings.TrimSpace(ctx.Text)
			if word == "" || strings.Contains(word, " ") {
				ctx.Reply(T().DefineUsage)
				return nil
			}
			entry, err := defineWord(strings.ToLower(word))
			if err != nil {
				if err == errWordNotFound {
					ctx.Reply(fmt.Sprintf(T().DefineNotFound, word))
				} else {
					ctx.Reply(fmt.Sprintf(T().DefineFailed, err.Error()))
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
			ctx.Reply(fmt.Sprintf(T().DefineResult, entry.Word, strings.TrimRight(sb.String(), "\n")))
			return nil
		},
	})

	Register(&Command{
		Pattern:  "short",
		Category: "utility",
		Func: func(ctx *Context) error {
			longURL := strings.TrimSpace(ctx.Text)
			if longURL == "" {
				ctx.Reply(T().ShortUsage)
				return nil
			}
			short, err := shortenURL(longURL)
			if err != nil {
				ctx.Reply(fmt.Sprintf(T().ShortFailed, err.Error()))
				return nil
			}
			ctx.Reply(fmt.Sprintf(T().ShortResult, short))
			return nil
		},
	})
}
