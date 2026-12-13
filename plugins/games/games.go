package games

import (
	"auric/plugins/core"
	"context"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

const wordListURL = "https://raw.githubusercontent.com/dwyl/english-words/master/words_alpha.txt"

var (
	wordListMu  sync.Mutex
	wordListSet map[string]bool
)

func downloadWordList() (map[string]bool, bool) {
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Get(wordListURL)
	if err != nil {
		return nil, false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, false
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, false
	}
	set := map[string]bool{}
	for _, line := range strings.Split(string(data), "\n") {
		w := strings.TrimSpace(strings.ToLower(line))
		if w == "" {
			continue
		}
		valid := true
		for _, r := range w {
			if r < 'a' || r > 'z' {
				valid = false
				break
			}
		}
		if valid {
			set[w] = true
		}
	}
	return set, len(set) > 0
}

func loadWordList() (map[string]bool, bool) {
	wordListMu.Lock()
	defer wordListMu.Unlock()
	if wordListSet != nil {
		return wordListSet, true
	}
	set, ok := downloadWordList()
	if !ok {
		return nil, false
	}
	wordListSet = set
	return wordListSet, true
}

func jidNum(jid string) string {
	if i := strings.Index(jid, "@"); i >= 0 {
		return jid[:i]
	}
	return jid
}

func isGameCommand(text string) bool {
	for _, p := range core.BotSettings.GetPrefixes() {
		if p != "" && strings.HasPrefix(text, p) {
			return true
		}
	}
	return false
}

func sendGameText(client *whatsmeow.Client, chat types.JID, text string) {
	client.SendMessage(context.Background(), chat,
		&waProto.Message{Conversation: proto.String(text)})
}

type wcgPlayer struct {
	id          string
	longestWord string
	wordCount   int
	letterCount int
}

type wcgRoom struct {
	chat          types.JID
	client        *whatsmeow.Client
	hard          bool
	mode          string
	starter       string
	state         int
	paused        bool
	used          map[string]bool
	players       map[string]*wcgPlayer
	joined        int
	timeLeft      int
	words         int
	round         int
	turnIndex     int
	cool          int
	participants  []string
	currentPlayer string
	nextPlayer    string
	currentLetter string
	minSize       int
	turnTimeLeft  int
	startedAt     time.Time
	done          chan struct{}
}

var (
	wcgMu    sync.Mutex
	wcgRooms = map[string]*wcgRoom{}
)

func wcgRoomKey(chat types.JID) string {
	return chat.String()
}

func wcgDelete(key string) {
	wcgMu.Lock()
	defer wcgMu.Unlock()
	if room, ok := wcgRooms[key]; ok {
		delete(wcgRooms, key)
		close(room.done)
	}
}

func wcgSend(room *wcgRoom, text string) {
	sendGameText(room.client, room.chat, text)
}

func wcgSendMention(room *wcgRoom, text string, jids []string) {
	core.SendMentionToChat(room.client, room.chat, text, jids)
}

func wcgModeLabel(hard bool) string {
	if hard {
		return "Hard"
	}
	return "Easy"
}

func wcgLastLetter(word string) string {
	r := []rune(word)
	if len(r) == 0 {
		return ""
	}
	return strings.ToUpper(string(r[len(r)-1]))
}

func wcgRandomLetter() string {
	return string(rune('A' + rand.Intn(26)))
}

func formatWCGSeconds(total float64) string {
	secs := int(total)
	return fmt.Sprintf("%d:%02d", secs/60, secs%60)
}

func wcgValidateWord(word, letter string, minSize int, used, dict map[string]bool) string {
	if used[word] {
		return "used"
	}
	if word == "" {
		return "letter"
	}
	first := strings.ToUpper(string([]rune(word)[0]))
	if first != letter {
		return "letter"
	}
	if len([]rune(word)) < minSize {
		return "length"
	}
	if !dict[word] {
		return "dict"
	}
	return ""
}

func wcgJoinPlayer(room *wcgRoom, playerJID string) bool {
	wcgMu.Lock()
	defer wcgMu.Unlock()
	if wcgRooms[wcgRoomKey(room.chat)] != room || room.state != 0 || room.paused {
		return false
	}
	if _, ok := room.players[playerJID]; ok {
		return false
	}
	room.players[playerJID] = &wcgPlayer{id: playerJID}
	room.participants = append(room.participants, playerJID)
	room.joined++
	return true
}

func wcgStartGame(client *whatsmeow.Client, chat types.JID, starter, mode, difficulty string) {
	key := wcgRoomKey(chat)
	wcgMu.Lock()
	if room, ok := wcgRooms[key]; ok {
		if room.state == 0 {
			room.hard = strings.ToLower(difficulty) == "hard"
			label := wcgModeLabel(room.hard)
			wcgMu.Unlock()
			sendGameText(client, chat, fmt.Sprintf(core.T().WCGModeUpdate, label))
		} else {
			wcgMu.Unlock()
		}
		return
	}
	wcgMu.Unlock()
	if _, ok := loadWordList(); !ok {
		sendGameText(client, chat, core.T().WCGWordListUnavailable)
		return
	}
	wcgMu.Lock()
	if _, ok := wcgRooms[key]; ok {
		wcgMu.Unlock()
		return
	}
	room := &wcgRoom{
		chat:     chat,
		client:   client,
		hard:     strings.ToLower(difficulty) == "hard",
		mode:     mode,
		starter:  starter,
		state:    0,
		used:     map[string]bool{},
		players:  map[string]*wcgPlayer{},
		timeLeft: 59,
		cool:     40,
		minSize:  3,
		done:     make(chan struct{}),
	}
	wcgRooms[key] = room
	wcgMu.Unlock()
	go wcgLobby(room)
}

func wcgEndGame(chat types.JID, sender string) {
	key := wcgRoomKey(chat)
	wcgMu.Lock()
	room, ok := wcgRooms[key]
	if !ok || room.starter != sender {
		wcgMu.Unlock()
		return
	}
	wcgMu.Unlock()
	wcgSend(room, core.T().WCGGameEnds)
	wcgDelete(key)
}

func wcgLobby(room *wcgRoom) {
	key := wcgRoomKey(room.chat)
	wcgSend(room, fmt.Sprintf(core.T().WCGStarting, wcgModeLabel(room.hard)))
	wcgJoinPlayer(room, room.starter)
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-room.done:
			return
		case <-ticker.C:
			wcgMu.Lock()
			if wcgRooms[key] != room || room.state != 0 {
				wcgMu.Unlock()
				return
			}
			if room.timeLeft <= 0 {
				if len(room.participants) < 2 {
					wcgMu.Unlock()
					wcgSend(room, core.T().WCGTerminated)
					wcgDelete(key)
					return
				}
				room.state = 1
				wcgMu.Unlock()
				wcgSubMain(room)
				return
			}
			room.timeLeft--
			announce := room.timeLeft == 45 || room.timeLeft == 30 || room.timeLeft == 15
			players := ""
			if announce && len(room.participants) > 0 {
				players = fmt.Sprintf(core.T().WCGPlayersCount, len(room.participants))
			}
			seconds := room.timeLeft
			label := wcgModeLabel(room.hard)
			wcgMu.Unlock()
			if announce {
				wcgSend(room, fmt.Sprintf(core.T().WCGStartsIn, seconds, label, players))
			}
		}
	}
}

func wcgTurn(room *wcgRoom) {
	key := wcgRoomKey(room.chat)
	wcgMu.Lock()
	if wcgRooms[key] != room || room.state != 1 {
		wcgMu.Unlock()
		return
	}
	if room.turnIndex <= 0 {
		room.turnIndex = len(room.participants)
		if room.hard && room.minSize < 7 || room.round%3 == 0 && room.minSize < 13 {
			room.minSize++
		}
		if room.hard && room.cool > 10 || room.cool > 20 && room.round%3 == 0 {
			room.cool -= 5
		}
		room.round++
	}
	room.turnIndex--
	if len(room.participants) < 2 {
		wcgMu.Unlock()
		return
	}
	room.turnTimeLeft = room.cool
	room.currentPlayer = room.participants[0]
	room.nextPlayer = room.participants[1]
	room.participants = append(room.participants[1:], room.participants[0])
	text := fmt.Sprintf(core.T().WCGTurnInfo,
		jidNum(room.currentPlayer), jidNum(room.nextPlayer),
		room.currentLetter, room.minSize,
		len(room.participants), room.joined,
		room.turnTimeLeft, room.words)
	current := room.currentPlayer
	next := room.nextPlayer
	room.paused = false
	wcgMu.Unlock()
	wcgSendMention(room, text, []string{current, next})
}

func wcgSubMain(room *wcgRoom) {
	key := wcgRoomKey(room.chat)
	wcgMu.Lock()
	if wcgRooms[key] != room {
		wcgMu.Unlock()
		return
	}
	room.startedAt = time.Now()
	rand.Shuffle(len(room.participants), func(i, j int) {
		room.participants[i], room.participants[j] = room.participants[j], room.participants[i]
	})
	room.currentLetter = wcgRandomLetter()
	room.turnIndex = len(room.participants)
	wcgMu.Unlock()
	wcgTurn(room)
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-room.done:
			return
		case <-ticker.C:
			wcgMu.Lock()
			if wcgRooms[key] != room || room.state != 1 {
				wcgMu.Unlock()
				return
			}
			room.turnTimeLeft--
			if room.turnTimeLeft > 0 {
				wcgMu.Unlock()
				continue
			}
			current := room.currentPlayer
			next := room.nextPlayer
			before := len(room.participants)
			room.participants = removeGameString(room.participants, current)
			wcgMu.Unlock()
			wcgSendMention(room, fmt.Sprintf(core.T().WCGTimeout, jidNum(current)), []string{current})
			if before <= 2 {
				wcgEndWithWinner(room, next)
				return
			}
			wcgTurn(room)
		}
	}
}

func removeGameString(list []string, target string) []string {
	out := list[:0]
	for _, v := range list {
		if v != target {
			out = append(out, v)
		}
	}
	return out
}

func wcgEndWithWinner(room *wcgRoom, winner string) {
	key := wcgRoomKey(room.chat)
	wcgMu.Lock()
	var top *wcgPlayer
	for _, p := range room.players {
		if top == nil || p.letterCount > top.letterCount {
			top = p
		}
	}
	words := room.words
	elapsed := time.Since(room.startedAt).Seconds()
	room.state = 2
	wcgMu.Unlock()
	longest := ""
	count := 0
	topID := ""
	if top != nil {
		longest = top.longestWord
		count = top.letterCount
		topID = top.id
	}
	text := fmt.Sprintf(core.T().WCGWinner,
		jidNum(winner), words, longest, count, jidNum(topID), formatWCGSeconds(elapsed))
	mentions := []string{winner}
	if topID != "" && topID != winner {
		mentions = append(mentions, topID)
	}
	wcgSendMention(room, text, mentions)
	wcgDelete(key)
}

func wcgQuotedReply(client *whatsmeow.Client, evt *events.Message, text string) {
	msg := &waProto.Message{
		ExtendedTextMessage: &waProto.ExtendedTextMessage{
			Text: proto.String(text),
			ContextInfo: &waProto.ContextInfo{
				StanzaID:      proto.String(evt.Info.ID),
				Participant:   proto.String(core.SenderKey(evt)),
				RemoteJID:     proto.String(evt.Info.Chat.String()),
				QuotedMessage: evt.Message,
			},
		},
	}
	client.SendMessage(context.Background(), evt.Info.Chat, msg)
}

func wcgHandleWord(client *whatsmeow.Client, evt *events.Message) bool {
	chatKey := wcgRoomKey(evt.Info.Chat)
	sender := core.SenderKey(evt)
	wcgMu.Lock()
	room, ok := wcgRooms[chatKey]
	if !ok || room.state != 1 || room.currentPlayer != sender || room.paused {
		wcgMu.Unlock()
		return false
	}
	word := strings.ToLower(strings.TrimSpace(core.ExtractText(evt)))
	used := room.used
	letter := room.currentLetter
	minSize := room.minSize
	wcgMu.Unlock()
	dict, ok := loadWordList()
	if !ok {
		return true
	}
	switch wcgValidateWord(word, letter, minSize, used, dict) {
	case "used":
		wcgQuotedReply(client, evt, core.T().WCGAlreadyUsed)
		return true
	case "letter":
		wcgQuotedReply(client, evt, fmt.Sprintf(core.T().WCGNotStartingWith, word, letter))
		return true
	case "length":
		wcgQuotedReply(client, evt, fmt.Sprintf(core.T().WCGLengthLimit, minSize))
		return true
	case "dict":
		wcgQuotedReply(client, evt, core.T().WCGNotInList)
		return true
	}
	wcgMu.Lock()
	if wcgRooms[chatKey] != room || room.state != 1 || room.currentPlayer != sender {
		wcgMu.Unlock()
		return true
	}
	room.paused = true
	room.turnTimeLeft = room.cool
	room.used[word] = true
	room.words++
	if room.mode == "random" {
		room.currentLetter = wcgRandomLetter()
	} else {
		room.currentLetter = wcgLastLetter(word)
	}
	if p, ok := room.players[sender]; ok {
		p.wordCount++
		if len([]rune(word)) > p.letterCount {
			p.longestWord = word
			p.letterCount = len([]rune(word))
		}
	}
	wcgMu.Unlock()
	wcgTurn(room)
	react := client.BuildReaction(evt.Info.Chat, evt.Info.Sender, evt.Info.ID, "✅")
	client.SendMessage(context.Background(), evt.Info.Chat, react)
	return true
}

func wcgHandleJoin(client *whatsmeow.Client, evt *events.Message) {
	text := strings.TrimSpace(core.ExtractText(evt))
	if text == "" || !strings.HasSuffix(strings.ToLower(text), "join") {
		return
	}
	sender := core.SenderKey(evt)
	wcgMu.Lock()
	room, ok := wcgRooms[wcgRoomKey(evt.Info.Chat)]
	wcgMu.Unlock()
	if !ok {
		return
	}
	if wcgJoinPlayer(room, sender) {
		wcgSendMention(room, fmt.Sprintf(core.T().WCGJoined, jidNum(sender)), []string{sender})
	}
}

func handleWCG(client *whatsmeow.Client, evt *events.Message) {
	if evt.Info.IsFromMe {
		return
	}
	text := strings.TrimSpace(core.ExtractText(evt))
	if text == "" || isGameCommand(text) {
		return
	}
	if wcgHandleWord(client, evt) {
		return
	}
	wcgHandleJoin(client, evt)
}

func wcgCmd(mode string) func(ctx *core.Context) error {
	return func(ctx *core.Context) error {
		usage := core.T().WCGUsage
		if mode == "random" {
			usage = core.T().WRGUsage
		}
		match := strings.ToLower(strings.TrimSpace(ctx.Text))
		if match == "" {
			ctx.Reply(usage)
			return nil
		}
		sender := core.SenderKey(ctx.Event)
		switch match {
		case "end":
			wcgEndGame(ctx.Event.Info.Chat, sender)
			return nil
		case "start", "hard", "easy":
			difficulty := match
			if difficulty == "start" {
				difficulty = "easy"
			}
			wcgStartGame(ctx.Client, ctx.Event.Info.Chat, sender, mode, difficulty)
			return nil
		default:
			wcgStartGame(ctx.Client, ctx.Event.Info.Chat, sender, mode, match)
			return nil
		}
	}
}

var tttNumEmoji = []string{"1️⃣", "2️⃣", "3️⃣", "4️⃣", "5️⃣", "6️⃣", "7️⃣", "8️⃣", "9️⃣"}

var tttWinLines = [8][3]int{
	{0, 1, 2}, {3, 4, 5}, {6, 7, 8},
	{0, 3, 6}, {1, 4, 7}, {2, 5, 8},
	{0, 4, 8}, {2, 4, 6},
}

type tttRoom struct {
	chat    types.JID
	client  *whatsmeow.Client
	x       string
	o       string
	board   [9]string
	marks   [9]string
	current string
	mode    string
	moves   map[string][]int
}

var (
	tttMu    sync.Mutex
	tttRooms = map[string]*tttRoom{}
)

func tttRenderBoard(board [9]string) string {
	cells := make([]string, 9)
	for i, v := range board {
		switch v {
		case "X":
			cells[i] = "❌"
		case "O":
			cells[i] = "⭕"
		default:
			cells[i] = tttNumEmoji[i]
		}
	}
	return cells[0] + cells[1] + cells[2] + "\n" +
		cells[3] + cells[4] + cells[5] + "\n" +
		cells[6] + cells[7] + cells[8]
}

func tttGameText(room *tttRoom, showTurn bool) string {
	players := fmt.Sprintf("%s\n❌ : @%s\n⭕ : @%s\n\n",
		core.T().TTTPlayers, jidNum(room.x), jidNum(room.o))
	if !showTurn {
		return players + tttRenderBoard(room.board)
	}
	return core.T().TTTHeader + "\n\n" + players +
		fmt.Sprintf("%s : @%s \n\n", core.T().TTTCurrentPlayer, jidNum(room.current)) +
		tttRenderBoard(room.board)
}

func tttCheckWin(marks [9]string, symbol string) bool {
	for _, line := range tttWinLines {
		if marks[line[0]] == symbol && marks[line[1]] == symbol && marks[line[2]] == symbol {
			return true
		}
	}
	return false
}

func tttDeleteGame(chat types.JID) bool {
	tttMu.Lock()
	defer tttMu.Unlock()
	key := chat.String()
	if _, ok := tttRooms[key]; !ok {
		return false
	}
	delete(tttRooms, key)
	return true
}

func tttNewGame(client *whatsmeow.Client, chat types.JID, x, o, mode string) *tttRoom {
	tttMu.Lock()
	defer tttMu.Unlock()
	key := chat.String()
	delete(tttRooms, key)
	starting := x
	if rand.Intn(2) == 1 {
		starting = o
	}
	room := &tttRoom{
		chat: chat, client: client, x: x, o: o,
		current: starting, mode: mode,
		moves: map[string][]int{},
	}
	tttRooms[key] = room
	return room
}

func parseGameJID(arg string) (string, bool) {
	arg = strings.TrimSpace(strings.TrimPrefix(arg, "@"))
	if arg == "" {
		return "", false
	}
	if strings.Contains(arg, "@") {
		jid, err := types.ParseJID(arg)
		if err != nil {
			return "", false
		}
		return jid.String(), true
	}
	for _, r := range arg {
		if r < '0' || r > '9' {
			return "", false
		}
	}
	return types.NewJID(arg, types.DefaultUserServer).String(), true
}

func tttOpponent(ctx *core.Context) string {
	ci := ctx.Event.Message.GetExtendedTextMessage().GetContextInfo()
	if ci == nil {
		return ""
	}
	if mentions := ci.GetMentionedJID(); len(mentions) > 0 {
		return mentions[0]
	}
	return ci.GetParticipant()
}

func tttCmd(ctx *core.Context) error {
	chat := ctx.Event.Info.Chat
	if strings.ToLower(strings.TrimSpace(ctx.Text)) == "end" {
		if tttDeleteGame(chat) {
			ctx.Reply(core.T().TTTGameEnded)
		}
		return nil
	}
	me := core.SenderKey(ctx.Event)
	action := ""
	id := ""
	if len(ctx.Args) > 0 {
		action = strings.ToLower(ctx.Args[0])
	}
	if len(ctx.Args) > 1 {
		id = ctx.Args[1]
	}
	opponent := tttOpponent(ctx)
	var jids []string
	for _, arg := range ctx.Args {
		if jid, ok := parseGameJID(arg); ok {
			jids = append(jids, jid)
		}
	}
	if len(jids) >= 2 {
		me = jids[0]
		opponent = jids[1]
	} else if len(jids) == 1 && opponent == "" {
		opponent = jids[0]
	}
	if (action == "restart" || action == "normal") && id != "" {
		if jid, ok := parseGameJID(id); ok {
			opponent = jid
		}
	}
	if action == "restart" {
		tttDeleteGame(chat)
	}
	if opponent == "" || opponent == me {
		ctx.Reply(core.T().TTTUsage)
		return nil
	}
	mode := "infinite"
	if action == "normal" {
		mode = "normal"
	}
	room := tttNewGame(ctx.Client, chat, me, opponent, mode)
	core.SendMentionToChat(ctx.Client, chat, tttGameText(room, true), []string{room.x, room.o})
	return nil
}

func handleTTT(client *whatsmeow.Client, evt *events.Message) {
	if evt.Info.IsFromMe {
		return
	}
	text := strings.TrimSpace(core.ExtractText(evt))
	if text == "" || isGameCommand(text) {
		return
	}
	n, err := strconv.Atoi(text)
	if err != nil || n < 1 || n > 9 {
		return
	}
	chatKey := evt.Info.Chat.String()
	sender := core.SenderKey(evt)
	tttMu.Lock()
	room, ok := tttRooms[chatKey]
	if !ok || room.current != sender {
		tttMu.Unlock()
		return
	}
	idx := n - 1
	if room.board[idx] == "X" || room.board[idx] == "O" {
		tttMu.Unlock()
		sendGameText(client, evt.Info.Chat, core.T().TTTAlreadyOccupied)
		return
	}
	symbol := "X"
	if room.o == sender {
		symbol = "O"
	}
	room.board[idx] = symbol
	room.marks[idx] = symbol
	if tttCheckWin(room.marks, symbol) {
		winner := sender
		loser := room.x
		if sender == room.x {
			loser = room.o
		}
		text := "---" + core.T().TTTGameFinish + "---\n\n" +
			core.T().TTTWinner + " : @" + jidNum(winner) + "\n\n" +
			tttGameText(room, false)
		tttMu.Unlock()
		tttDeleteGame(evt.Info.Chat)
		core.SendMentionToChat(client, evt.Info.Chat, text, []string{winner, loser})
		return
	}
	full := true
	for _, m := range room.marks {
		if m == "" {
			full = false
			break
		}
	}
	if full {
		text := core.T().TTTGameTie + "\n\n" + tttGameText(room, false)
		tttMu.Unlock()
		tttDeleteGame(evt.Info.Chat)
		core.SendMentionToChat(client, evt.Info.Chat, text, []string{room.o, room.x})
		return
	}
	room.moves[sender] = append(room.moves[sender], idx)
	if room.mode == "infinite" && len(room.moves[sender]) > 3 {
		oldest := room.moves[sender][0]
		room.moves[sender] = room.moves[sender][1:]
		room.board[oldest] = ""
	}
	if sender == room.x {
		room.current = room.o
	} else {
		room.current = room.x
	}
	text = tttGameText(room, true)
	current := room.current
	x := room.x
	o := room.o
	tttMu.Unlock()
	core.SendMentionToChat(client, evt.Info.Chat, text, []string{x, o, current})
}

func init() {
	core.Register(&core.Command{Pattern: "wcg", Category: "games", IsGroup: true, Func: wcgCmd("chain")})
	core.Register(&core.Command{Pattern: "wrg", Category: "games", IsGroup: true, Func: wcgCmd("random")})
	core.Register(&core.Command{Pattern: "ttt", Category: "games", IsGroup: true, Func: tttCmd})
	core.Register(&core.Command{Pattern: "tictactoe", Category: "games", Hidden: true, IsGroup: true, Func: tttCmd})
	core.RegisterModerationHook(handleWCG)
	core.RegisterModerationHook(handleTTT)
}
