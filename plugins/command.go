package plugins

import (
	"context"
	"strings"
	"sync"
	"time"

	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

type Command struct {
	Pattern  string
	Aliases  []string
	IsSudo   bool
	IsOwner  bool
	IsAdmin  bool
	IsGroup  bool
	Category string
	Func     func(ctx *Context) error
}

type Context struct {
	Client     *whatsmeow.Client
	Event      *events.Message
	Args       []string
	Text       string
	Prefix     string
	Matched    string
	ReceivedAt time.Time
}

func (c *Context) Reply(text string) (whatsmeow.SendResponse, error) {
	id := c.Client.GenerateMessageID()
	enqueueSend(sendTask{
		client: c.Client,
		to:     c.Event.Info.Chat,
		msg:    &waProto.Message{Conversation: proto.String(text)},
		id:     id,
	})
	return whatsmeow.SendResponse{ID: id}, nil
}

func (c *Context) ReplySync(text string) (whatsmeow.SendResponse, error) {
	return c.Client.SendMessage(context.Background(), c.Event.Info.Chat,
		&waProto.Message{Conversation: proto.String(text)},
		whatsmeow.SendRequestExtra{Timeout: sendTimeout},
	)
}

func (c *Context) QueueEdit(originalID types.MessageID, newText string) {
	enqueueSend(sendTask{
		client: c.Client,
		to:     c.Event.Info.Chat,
		msg: c.Client.BuildEdit(c.Event.Info.Chat, originalID, &waProto.Message{
			Conversation: proto.String(newText),
		}),
		id: c.Client.GenerateMessageID(),
	})
}

var registry []*Command

var registryMap = make(map[string]*Command)

var categoryMap = make(map[string][]*Command)

const groupInfoCacheTTL = 10 * time.Second

type groupInfoEntry struct {
	info *types.GroupInfo
	at   time.Time
}

var (
	groupInfoCache   = map[types.JID]groupInfoEntry{}
	groupInfoCacheMu sync.RWMutex
)

func getCachedGroupInfo(client *whatsmeow.Client, chat types.JID) (*types.GroupInfo, error) {
	groupInfoCacheMu.RLock()
	if e, ok := groupInfoCache[chat]; ok && time.Since(e.at) < groupInfoCacheTTL {
		groupInfoCacheMu.RUnlock()
		return e.info, nil
	}
	groupInfoCacheMu.RUnlock()

	gi, err := client.GetGroupInfo(context.Background(), chat)
	if err != nil {
		return nil, err
	}
	groupInfoCacheMu.Lock()
	if len(groupInfoCache) > 1000 {
		now := time.Now()
		for k, v := range groupInfoCache {
			if now.Sub(v.at) >= groupInfoCacheTTL {
				delete(groupInfoCache, k)
			}
		}
	}
	groupInfoCache[chat] = groupInfoEntry{info: gi, at: time.Now()}
	groupInfoCacheMu.Unlock()
	return gi, nil
}

func Register(cmd *Command) {
	registry = append(registry, cmd)
	registryMap[strings.ToLower(cmd.Pattern)] = cmd
	for _, alias := range cmd.Aliases {
		registryMap[strings.ToLower(alias)] = cmd
	}
	cat := strings.ToLower(cmd.Category)
	if cat == "" {
		cat = "general"
	}
	categoryMap[cat] = append(categoryMap[cat], cmd)
}

func parseCommand(text string, prefixes []string) (prefix, name, rest string, ok bool) {
	lower := strings.ToLower(text)
	for _, p := range prefixes {
		var afterOrig, afterLower string
		if p == "" {
			afterOrig = text
			afterLower = lower
		} else {
			lp := strings.ToLower(p)
			if !strings.HasPrefix(lower, lp) {
				continue
			}
			afterOrig = text[len(lp):]
			afterLower = lower[len(lp):]
		}
		afterLower = strings.TrimLeft(afterLower, " ")
		if afterLower == "" {
			continue
		}

		trimmed := len(afterOrig) - len(strings.TrimLeft(afterOrig, " "))
		afterOrig = afterOrig[trimmed:]
		if i := strings.IndexByte(afterLower, ' '); i != -1 {
			name = afterLower[:i]
			rest = strings.TrimSpace(afterOrig[i+1:])
		} else {
			name = afterLower
		}
		return p, name, rest, true
	}
	return "", "", "", false
}

func findCommand(name string) *Command {
	return registryMap[name]
}

func extractText(evt *events.Message) string {
	if t := evt.Message.GetConversation(); t != "" {
		return t
	}
	if t := evt.Message.GetExtendedTextMessage().GetText(); t != "" {
		return t
	}
	if t := evt.Message.GetImageMessage().GetCaption(); t != "" {
		return t
	}
	if t := evt.Message.GetVideoMessage().GetCaption(); t != "" {
		return t
	}
	return ""
}

func Dispatch(client *whatsmeow.Client, evt *events.Message) {
	receivedAt := time.Now()
	text := extractText(evt)
	if text == "" {
		return
	}

	senderID := evt.Info.Sender.User
	isGroup := evt.Info.Chat.Server == types.GroupServer

	if isGroup && BotSettings.IsGCDisabled() {
		return
	}

	prefix, name, rest, ok := parseCommand(text, BotSettings.GetPrefixes())
	if !ok {
		return
	}

	cmd := findCommand(name)
	if cmd == nil {

		if menu := CategoryMenu(name); menu != "" {
			miniCtx := &Context{Client: client, Event: evt}
			miniCtx.Reply(menu)
		}
		return
	}

	ctx := &Context{
		Client:     client,
		Event:      evt,
		Args:       strings.Fields(rest),
		Text:       rest,
		Prefix:     prefix,
		Matched:    name,
		ReceivedAt: receivedAt,
	}

	isSudo := BotSettings.IsSudo(senderID)

	if !isSudo && evt.Info.SenderAlt.User != "" {
		isSudo = BotSettings.IsSudo(evt.Info.SenderAlt.User)
	}

	isOwner := ownerPhone != "" && (senderID == ownerPhone || (evt.Info.SenderAlt.User != "" && evt.Info.SenderAlt.User == ownerPhone))

	isBanned := BotSettings.IsBanned(senderID)
	if !isBanned && evt.Info.SenderAlt.User != "" {
		isBanned = BotSettings.IsBanned(evt.Info.SenderAlt.User)
	}
	if isBanned && !isSudo && !isOwner {
		return
	}
	mode := BotSettings.GetMode()

	if mode == ModePrivate && !isSudo {
		return
	}

	isAllowed := false
	if mode == ModePublic && !isSudo && !isOwner {
		isAllowed = isUserAllowed(senderID)
		if !isAllowed && evt.Info.SenderAlt.User != "" {
			isAllowed = isUserAllowed(evt.Info.SenderAlt.User)
		}
	}

	if cmd.IsGroup && !isGroup {
		ctx.Reply(T().GroupOnly)
		return
	}

	if cmd.IsOwner && !isOwner && !(isAllowed && !isAllowDenied(cmd.Pattern)) {
		ctx.Reply(T().SudoOnly)
		return
	}

	if cmd.IsSudo && !isSudo && !(isAllowed && !isAllowDenied(cmd.Pattern)) {
		ctx.Reply(T().SudoOnly)
		return
	}

	if cmd.IsAdmin && isGroup {
		if client.Store.ID == nil {
			ctx.Reply(T().BotNotAdmin)
			return
		}
		botJID := client.Store.ID.ToNonAD()
		group, err := getCachedGroupInfo(client, evt.Info.Chat)
		if err == nil {
			if !botIsAdmin(group.Participants, ownerPhone, botJID.User) {
				ctx.Reply(T().BotNotAdmin)
				return
			}
			if !isSudo {
				p := findParticipant(group.Participants, evt.Info.Sender.User, evt.Info.SenderAlt.User)
				if p == nil || (!p.IsAdmin && !p.IsSuperAdmin) {
					ctx.Reply(T().SenderNotAdmin)
					return
				}
			}
		}
	}

	if BotSettings.IsCmdDisabled(name) {
		ctx.Reply(T().CmdIsDisabled)
		return
	}

	if isGroup && strings.ToLower(cmd.Pattern) != "tog" && isCommandToggledOff(evt.Info.Chat.String(), cmd.Pattern) {
		ctx.Reply(toggleOffReply)
		return
	}

	if !isSudo && !isOwner {
		if restricted, allowed := nrIsCommandAllowed(evt.Info.Chat.String(), cmd.Pattern); restricted && !allowed {
			ctx.Reply(T().NRNotAllowed)
			return
		}
	}

	reactMsg := client.BuildReaction(evt.Info.Chat, evt.Info.Sender, evt.Info.ID, "⏳")
	client.SendMessage(context.Background(), evt.Info.Chat, reactMsg)

	_ = cmd.Func(ctx)

	go func() {
		time.Sleep(3 * time.Second)
		removeReact := client.BuildReaction(evt.Info.Chat, evt.Info.Sender, evt.Info.ID, "")
		client.SendMessage(context.Background(), evt.Info.Chat, removeReact)
	}()
}
