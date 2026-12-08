package plugins

import (
	"context"
	"fmt"
	"math/rand"
	"sort"
	"strings"
	"sync"
	"time"

	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

type triviaQuestion struct {
	Question string
	Options  [4]string
	Answer   int
}

var triviaBank = []triviaQuestion{
	{"What is the capital of France?", [4]string{"London", "Berlin", "Paris", "Madrid"}, 2},
	{"Which planet is known as the Red Planet?", [4]string{"Venus", "Mars", "Jupiter", "Saturn"}, 1},
	{"How many continents are there on Earth?", [4]string{"5", "6", "7", "8"}, 2},
	{"What is the largest ocean on Earth?", [4]string{"Atlantic", "Indian", "Arctic", "Pacific"}, 3},
	{"Which gas do plants absorb from the atmosphere?", [4]string{"Oxygen", "Carbon dioxide", "Nitrogen", "Hydrogen"}, 1},
	{"What is 12 x 8?", [4]string{"96", "84", "108", "88"}, 0},
	{"Who wrote the play Romeo and Juliet?", [4]string{"Charles Dickens", "William Shakespeare", "Jane Austen", "Mark Twain"}, 1},
	{"What is the chemical symbol for gold?", [4]string{"Gd", "Go", "Au", "Ag"}, 2},
	{"Which animal is the largest land mammal?", [4]string{"Hippo", "Giraffe", "African elephant", "Rhino"}, 2},
	{"In which year did humans first land on the Moon?", [4]string{"1965", "1969", "1972", "1959"}, 1},
	{"What is the main language spoken in Brazil?", [4]string{"Spanish", "Portuguese", "French", "Italian"}, 1},
	{"How many sides does a hexagon have?", [4]string{"5", "6", "7", "8"}, 1},
	{"Which instrument has 88 keys?", [4]string{"Guitar", "Violin", "Piano", "Harp"}, 2},
	{"What is the smallest prime number?", [4]string{"0", "1", "2", "3"}, 2},
	{"Which country is home to the kangaroo?", [4]string{"India", "South Africa", "Australia", "Brazil"}, 2},
	{"What is the boiling point of water at sea level?", [4]string{"90°C", "95°C", "100°C", "110°C"}, 2},
	{"Which metal is liquid at room temperature?", [4]string{"Iron", "Mercury", "Copper", "Aluminium"}, 1},
	{"How many minutes are there in 2.5 hours?", [4]string{"120", "130", "150", "180"}, 2},
	{"What is the largest desert in the world?", [4]string{"Gobi", "Sahara", "Kalahari", "Mojave"}, 1},
	{"Which bird is a symbol of peace?", [4]string{"Eagle", "Owl", "Dove", "Crow"}, 2},
	{"What is the capital of Japan?", [4]string{"Seoul", "Beijing", "Bangkok", "Tokyo"}, 3},
	{"Which organ pumps blood through the human body?", [4]string{"Liver", "Heart", "Lung", "Kidney"}, 1},
	{"How many legs does a spider have?", [4]string{"6", "8", "10", "4"}, 1},
	{"What is the square root of 144?", [4]string{"11", "12", "13", "14"}, 1},
	{"Which season follows summer?", [4]string{"Winter", "Spring", "Autumn", "Monsoon"}, 2},
	{"What do bees produce?", [4]string{"Milk", "Silk", "Honey", "Wax only"}, 2},
	{"Which is the longest river in the world?", [4]string{"Amazon", "Yangtze", "Nile", "Mississippi"}, 2},
	{"What is the capital of Canada?", [4]string{"Toronto", "Vancouver", "Ottawa", "Montreal"}, 2},
	{"Which shape has three sides?", [4]string{"Square", "Triangle", "Circle", "Pentagon"}, 1},
	{"How many days are there in a leap year?", [4]string{"365", "366", "364", "367"}, 1},
	{"What is the fastest land animal?", [4]string{"Lion", "Horse", "Cheetah", "Gazelle"}, 2},
	{"Which vitamin does sunlight help the body produce?", [4]string{"Vitamin A", "Vitamin B", "Vitamin C", "Vitamin D"}, 3},
}

const triviaTimeout = 30 * time.Second

var triviaLetters = []string{"A", "B", "C", "D"}

type triviaGame struct {
	question triviaQuestion
	timer    *time.Timer
	client   *whatsmeow.Client
	chat     types.JID
}

var (
	triviaMu     sync.Mutex
	triviaGames  = map[string]*triviaGame{}
	triviaScores = map[string]map[string]int{}
)

func formatTriviaQuestion(q triviaQuestion) string {
	var sb strings.Builder
	sb.WriteString(q.Question + "\n\n")
	for i, opt := range q.Options {
		fmt.Fprintf(&sb, "%s. %s\n", triviaLetters[i], opt)
	}
	return strings.TrimRight(sb.String(), "\n")
}

func parseTriviaAnswer(text string) int {
	t := strings.TrimSpace(strings.ToUpper(text))
	switch t {
	case "A", "1":
		return 0
	case "B", "2":
		return 1
	case "C", "3":
		return 2
	case "D", "4":
		return 3
	}
	return -1
}

func handleTriviaTimeout(g *triviaGame) {
	triviaMu.Lock()
	current, ok := triviaGames[g.chat.String()]
	if !ok || current != g {
		triviaMu.Unlock()
		return
	}
	delete(triviaGames, g.chat.String())
	triviaMu.Unlock()
	answer := g.question.Options[g.question.Answer]
	_, _ = g.client.SendMessage(context.Background(), g.chat,
		&waProto.Message{Conversation: proto.String(fmt.Sprintf(T().TriviaTimeout, answer))})
}

func handleTriviaAnswer(client *whatsmeow.Client, evt *events.Message) {
	if evt.Info.IsFromMe {
		return
	}
	text := strings.TrimSpace(extractText(evt))
	if text == "" || len(text) > 2 {
		return
	}
	answer := parseTriviaAnswer(text)
	if answer < 0 {
		return
	}
	triviaMu.Lock()
	g, ok := triviaGames[evt.Info.Chat.String()]
	if !ok {
		triviaMu.Unlock()
		return
	}
	if answer != g.question.Answer {
		triviaMu.Unlock()
		return
	}
	g.timer.Stop()
	delete(triviaGames, evt.Info.Chat.String())
	chatKey := evt.Info.Chat.String()
	user := evt.Info.Sender.User
	if triviaScores[chatKey] == nil {
		triviaScores[chatKey] = map[string]int{}
	}
	triviaScores[chatKey][user]++
	score := triviaScores[chatKey][user]
	question := g.question
	triviaMu.Unlock()

	correct := question.Options[question.Answer]
	_, _ = client.SendMessage(context.Background(), evt.Info.Chat,
		&waProto.Message{Conversation: proto.String(
			fmt.Sprintf(T().TriviaCorrect, user, correct, score))})
}

func init() {
	RegisterModerationHook(handleTriviaAnswer)

	Register(&Command{
		Pattern:  "trivia",
		Category: "group",
		IsGroup:  true,
		Func: func(ctx *Context) error {
			chatKey := ctx.Event.Info.Chat.String()
			triviaMu.Lock()
			if _, running := triviaGames[chatKey]; running {
				triviaMu.Unlock()
				ctx.Reply(T().TriviaAlreadyRunning)
				return nil
			}
			q := triviaBank[rand.Intn(len(triviaBank))]
			g := &triviaGame{question: q, client: ctx.Client, chat: ctx.Event.Info.Chat}
			triviaGames[chatKey] = g
			g.timer = time.AfterFunc(triviaTimeout, func() { handleTriviaTimeout(g) })
			triviaMu.Unlock()
			ctx.Reply(fmt.Sprintf(T().TriviaQuestion, formatTriviaQuestion(q)))
			return nil
		},
	})

	Register(&Command{
		Pattern:  "triviascore",
		Aliases:  []string{"tscore"},
		Category: "group",
		IsGroup:  true,
		Func: func(ctx *Context) error {
			chatKey := ctx.Event.Info.Chat.String()
			triviaMu.Lock()
			scores := triviaScores[chatKey]
			type entry struct {
				user   string
				points int
			}
			var list []entry
			for user, points := range scores {
				list = append(list, entry{user, points})
			}
			triviaMu.Unlock()
			if len(list) == 0 {
				ctx.Reply(T().TriviaScoreEmpty)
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
			ctx.Reply(fmt.Sprintf(T().TriviaScoreList, strings.TrimRight(sb.String(), "\n")))
			return nil
		},
	})
}
