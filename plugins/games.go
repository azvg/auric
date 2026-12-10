package plugins

import (
	"context"
	"fmt"
	"math/rand"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode"

	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

var wordChainWordList = []string{
	"apple", "banana", "mango", "orange", "grape", "lemon", "peach", "cherry",
	"melon", "kiwi", "papaya", "plum", "fig", "date", "olive", "almond",
	"peanut", "walnut", "cashew", "bread", "butter", "cheese", "honey",
	"sugar", "rice", "wheat", "corn", "potato", "tomato", "onion", "garlic",
	"carrot", "cabbage", "spinach", "beans", "soup", "salad", "pizza",
	"pasta", "burger", "coffee", "juice", "water",
	"lion", "tiger", "bear", "wolf", "fox", "deer", "rabbit", "monkey",
	"elephant", "giraffe", "zebra", "horse", "cow", "sheep", "goat", "pig",
	"dog", "cat", "bird", "eagle", "owl", "duck", "goose", "chicken", "fish",
	"shark", "whale", "dolphin", "snake", "frog", "turtle", "lizard",
	"spider", "butterfly", "bee", "ant", "mouse", "rat", "bat", "kangaroo",
	"panda", "koala", "penguin", "camel", "donkey", "buffalo", "leopard",
	"cheetah", "jaguar", "falcon", "parrot", "sparrow", "crow", "pigeon",
	"peacock", "ostrich", "salmon", "trout", "tuna", "crab", "lobster",
	"shrimp", "octopus", "squid", "coral", "shell",
	"sand", "sea", "ocean", "wave", "beach", "island", "mountain", "valley",
	"river", "lake", "forest", "jungle", "desert", "garden", "flower",
	"rose", "tulip", "daisy", "tree", "leaf", "branch", "root", "seed",
	"grass", "stone", "rock", "cloud", "rain", "snow", "wind", "storm",
	"thunder", "sun", "moon", "star", "planet", "earth", "mars", "comet",
	"sky", "night", "morning", "evening", "summer", "winter", "spring",
	"autumn", "fire", "ice", "smoke", "light",
	"house", "home", "door", "window", "table", "chair", "bed", "lamp",
	"book", "pen", "pencil", "paper", "school", "teacher", "student",
	"doctor", "nurse", "farmer", "driver", "cook", "singer", "dancer",
	"writer", "artist", "friend", "family", "mother", "father", "sister",
	"brother", "baby", "child", "king", "queen", "prince", "soldier",
	"captain", "pilot", "city", "town", "village", "street", "road",
	"bridge", "tower", "castle", "temple", "church", "market", "shop",
	"hotel", "bank", "hospital", "library", "museum", "theater", "cinema",
	"park", "zoo", "office", "factory", "farm", "train", "bus", "car",
	"bike", "boat", "ship", "plane", "rocket",
	"ball", "game", "toy", "doll", "kite", "drum", "guitar", "piano",
	"violin", "flute", "song", "music", "dance", "story", "poem", "picture",
	"photo", "movie", "radio", "phone", "computer", "clock", "watch", "key",
	"lock", "ring", "gold", "silver", "iron", "copper", "glass", "wood",
	"cotton", "silk", "wool", "diamond", "ruby", "pearl", "crystal",
	"happy", "brave", "kind", "smart", "strong", "quick", "slow", "big",
	"small", "tall", "short", "long", "high", "low", "deep", "wide", "red",
	"blue", "green", "yellow", "black", "white", "pink", "purple",
	"umbrella", "uncle", "union", "universe", "unique", "uniform", "unit",
	"united", "upon", "upper", "upset", "urban", "used", "useful", "usual",
	"xray",
}

var wordChainDict = func() map[string]bool {
	m := make(map[string]bool, len(wordChainWordList))
	for _, w := range wordChainWordList {
		m[w] = true
	}
	return m
}()

type wordChainGame struct {
	chat     types.JID
	lastWord string
	used     map[string]bool
	random   bool
	need     string
}

var (
	wcgMu     sync.Mutex
	wcgGames  = map[string]*wordChainGame{}
	wcgScores = map[string]map[string]int{}
)

func isChainWord(s string) bool {
	if len(s) < 3 {
		return false
	}
	for _, r := range s {
		if !unicode.IsLetter(r) {
			return false
		}
	}
	return true
}

func lastLetter(word string) string {
	if word == "" {
		return ""
	}
	r := []rune(word)
	return strings.ToLower(string(r[len(r)-1]))
}

func validWordChainLetter(word, need string, used map[string]bool) bool {
	if !isChainWord(word) {
		return false
	}
	if need != "" && !strings.HasPrefix(word, need) {
		return false
	}
	return !used[word]
}

func validWordChainMove(word, lastWord string, used map[string]bool) bool {
	return validWordChainLetter(word, lastLetter(lastWord), used)
}

func randomChainLetter() string {
	return string(rune('a' + rand.Intn(26)))
}

func handleWordChain(client *whatsmeow.Client, evt *events.Message) {
	if evt.Info.IsFromMe {
		return
	}
	text := strings.TrimSpace(extractText(evt))
	if text == "" || strings.Contains(text, " ") {
		return
	}
	word := strings.ToLower(text)
	if !isChainWord(word) {
		return
	}
	chatKey := evt.Info.Chat.String()
	wcgMu.Lock()
	g, ok := wcgGames[chatKey]
	if !ok {
		wcgMu.Unlock()
		return
	}
	if validWordChainLetter(word, g.need, g.used) {
		g.used[word] = true
		g.lastWord = word
		if g.random {
			g.need = randomChainLetter()
		} else {
			g.need = lastLetter(word)
		}
		nextNeed := g.need
		isRandom := g.random
		user := evt.Info.Sender.User
		if wcgScores[chatKey] == nil {
			wcgScores[chatKey] = map[string]int{}
		}
		wcgScores[chatKey][user]++
		wcgMu.Unlock()
		react := client.BuildReaction(evt.Info.Chat, evt.Info.Sender, evt.Info.ID, "✅")
		_, _ = client.SendMessage(context.Background(), evt.Info.Chat, react)
		if isRandom {
			_, _ = client.SendMessage(context.Background(), evt.Info.Chat,
				&waProto.Message{Conversation: proto.String(
					fmt.Sprintf(T().WRGNext, nextNeed))})
		}
		return
	}
	known := wordChainDict[word]
	need := g.need
	isRandom := g.random
	wcgMu.Unlock()
	if known {
		invalid := T().WCGInvalid
		if isRandom {
			invalid = T().WRGInvalid
		}
		_, _ = client.SendMessage(context.Background(), evt.Info.Chat,
			&waProto.Message{Conversation: proto.String(
				fmt.Sprintf(invalid, word, need))})
	}
}

type tttGame struct {
	chat    types.JID
	playerX string
	playerO string
	turn    string
	board   [9]string
}

var (
	tttMu    sync.Mutex
	tttGames = map[string]*tttGame{}
)

var tttWinLines = [8][3]int{
	{0, 1, 2}, {3, 4, 5}, {6, 7, 8},
	{0, 3, 6}, {1, 4, 7}, {2, 5, 8},
	{0, 4, 8}, {2, 4, 6},
}

func tttWinner(board [9]string) string {
	for _, line := range tttWinLines {
		a, b, c := board[line[0]], board[line[1]], board[line[2]]
		if a != "" && a == b && b == c {
			return a
		}
	}
	return ""
}

func tttIsDraw(board [9]string) bool {
	if tttWinner(board) != "" {
		return false
	}
	for _, cell := range board {
		if cell == "" {
			return false
		}
	}
	return true
}

func renderTTTBoard(board [9]string) string {
	cell := func(i int) string {
		if board[i] == "" {
			return strconv.Itoa(i + 1)
		}
		return board[i]
	}
	return fmt.Sprintf("%s | %s | %s\n---------\n%s | %s | %s\n---------\n%s | %s | %s",
		cell(0), cell(1), cell(2), cell(3), cell(4), cell(5), cell(6), cell(7), cell(8))
}

func tttSend(client *whatsmeow.Client, chat types.JID, text string) {
	_, _ = client.SendMessage(context.Background(), chat,
		&waProto.Message{Conversation: proto.String(text)})
}

func handleTTTMove(client *whatsmeow.Client, evt *events.Message) {
	if evt.Info.IsFromMe {
		return
	}
	text := strings.TrimSpace(extractText(evt))
	n, err := strconv.Atoi(text)
	if err != nil || n < 1 || n > 9 {
		return
	}
	chatKey := evt.Info.Chat.String()
	user := evt.Info.Sender.User
	tttMu.Lock()
	g, ok := tttGames[chatKey]
	if !ok {
		tttMu.Unlock()
		return
	}
	if user != g.playerX && user != g.playerO {
		tttMu.Unlock()
		return
	}
	if user != g.turn {
		tttMu.Unlock()
		tttSend(client, evt.Info.Chat, T().TTTNotYourTurn)
		return
	}
	if g.board[n-1] != "" {
		tttMu.Unlock()
		tttSend(client, evt.Info.Chat, T().TTTInvalidMove)
		return
	}
	mark := "X"
	if user == g.playerO {
		mark = "O"
	}
	g.board[n-1] = mark
	boardStr := renderTTTBoard(g.board)
	if winner := tttWinner(g.board); winner != "" {
		winnerUser := g.playerX
		if winner == "O" {
			winnerUser = g.playerO
		}
		delete(tttGames, chatKey)
		tttMu.Unlock()
		tttSend(client, evt.Info.Chat, fmt.Sprintf(T().TTTWin, winnerUser, boardStr))
		return
	}
	if tttIsDraw(g.board) {
		delete(tttGames, chatKey)
		tttMu.Unlock()
		tttSend(client, evt.Info.Chat, fmt.Sprintf(T().TTTDraw, boardStr))
		return
	}
	if g.turn == g.playerX {
		g.turn = g.playerO
	} else {
		g.turn = g.playerX
	}
	next := g.turn
	tttMu.Unlock()
	tttSend(client, evt.Info.Chat, fmt.Sprintf(T().TTTBoard, boardStr, next))
}

func wordChainCmd(ctx *Context, random bool) error {
	chatKey := ctx.Event.Info.Chat.String()
	arg := ""
	if len(ctx.Args) > 0 {
		arg = strings.ToLower(ctx.Args[0])
	}
	switch arg {
	case "stop":
		wcgMu.Lock()
		_, ok := wcgGames[chatKey]
		if ok {
			delete(wcgGames, chatKey)
		}
		wcgMu.Unlock()
		if !ok {
			ctx.Reply(T().WCGNoGame)
		} else {
			ctx.Reply(T().WCGStopped)
		}
		return nil
	case "score":
		wcgMu.Lock()
		scores := wcgScores[chatKey]
		type entry struct {
			user   string
			points int
		}
		var list []entry
		for user, points := range scores {
			list = append(list, entry{user, points})
		}
		wcgMu.Unlock()
		if len(list) == 0 {
			ctx.Reply(T().WCGScoreEmpty)
			return nil
		}
		sort.Slice(list, func(i, j int) bool { return list[i].points > list[j].points })
		var sb strings.Builder
		for i, e := range list {
			if i >= 10 {
				break
			}
			fmt.Fprintf(&sb, "%d. %s — %d pts\n", i+1, e.user, e.points)
		}
		ctx.Reply(fmt.Sprintf(T().WCGScoreList, strings.TrimRight(sb.String(), "\n")))
		return nil
	case "":
		wcgMu.Lock()
		if _, running := wcgGames[chatKey]; running {
			wcgMu.Unlock()
			ctx.Reply(T().WCGAlreadyRunning)
			return nil
		}
		if random {
			need := randomChainLetter()
			wcgGames[chatKey] = &wordChainGame{
				chat:   ctx.Event.Info.Chat,
				used:   map[string]bool{},
				random: true,
				need:   need,
			}
			wcgMu.Unlock()
			ctx.Reply(fmt.Sprintf(T().WRGStarted, need))
			return nil
		}
		start := wordChainWordList[rand.Intn(len(wordChainWordList))]
		wcgGames[chatKey] = &wordChainGame{
			chat:     ctx.Event.Info.Chat,
			lastWord: start,
			used:     map[string]bool{start: true},
			need:     lastLetter(start),
		}
		wcgMu.Unlock()
		ctx.Reply(fmt.Sprintf(T().WCGStarted, start, lastLetter(start)))
		return nil
	default:
		if random {
			ctx.Reply(T().WRGUsage)
		} else {
			ctx.Reply(T().WCGUsage)
		}
		return nil
	}
}

func init() {
	RegisterModerationHook(handleWordChain)
	RegisterModerationHook(handleTTTMove)

	Register(&Command{
		Pattern:  "wcg",
		Category: "group",
		IsGroup:  true,
		Func: func(ctx *Context) error {
			return wordChainCmd(ctx, false)
		},
	})

	Register(&Command{
		Pattern:  "wrg",
		Category: "group",
		IsGroup:  true,
		Func: func(ctx *Context) error {
			return wordChainCmd(ctx, true)
		},
	})

	Register(&Command{
		Pattern:  "ttt",
		Category: "group",
		IsGroup:  true,
		Func: func(ctx *Context) error {
			chatKey := ctx.Event.Info.Chat.String()
			if len(ctx.Args) > 0 && strings.ToLower(ctx.Args[0]) == "stop" {
				tttMu.Lock()
				_, ok := tttGames[chatKey]
				if ok {
					delete(tttGames, chatKey)
				}
				tttMu.Unlock()
				if !ok {
					ctx.Reply(T().TTTNoGame)
				} else {
					ctx.Reply(T().TTTStopped)
				}
				return nil
			}
			if len(ctx.Args) == 0 {
				ctx.Reply(T().TTTUsage)
				return nil
			}
			ci := ctx.Event.Message.GetExtendedTextMessage().GetContextInfo()
			mentioned := ci.GetMentionedJID()
			if len(mentioned) == 0 {
				ctx.Reply(T().TTTNoMention)
				return nil
			}
			parsed, err := types.ParseJID(mentioned[0])
			if err != nil {
				ctx.Reply(T().TTTNoMention)
				return nil
			}
			opponent := parsed.ToNonAD().User
			challenger := ctx.Event.Info.Sender.User
			if opponent == challenger {
				ctx.Reply(T().TTTSelfChallenge)
				return nil
			}
			if isOwnJID(ctx.Client, opponent) {
				ctx.Reply(T().TTTBotChallenge)
				return nil
			}
			tttMu.Lock()
			if _, running := tttGames[chatKey]; running {
				tttMu.Unlock()
				ctx.Reply(T().TTTAlreadyRunning)
				return nil
			}
			g := &tttGame{
				chat:    ctx.Event.Info.Chat,
				playerX: challenger,
				playerO: opponent,
				turn:    challenger,
			}
			tttGames[chatKey] = g
			boardStr := renderTTTBoard(g.board)
			tttMu.Unlock()
			ctx.Reply(fmt.Sprintf(T().TTTStarted, challenger, opponent, boardStr, challenger))
			return nil
		},
	})
}
