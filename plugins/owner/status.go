package owner

import (
	"auric/plugins/core"
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

func quotedStatusMessage(ctx *core.Context) *waProto.Message {
	quoted := core.QuotedMsg(ctx)
	if quoted == nil {
		return nil
	}
	hasContent := quoted.GetImageMessage() != nil ||
		quoted.GetVideoMessage() != nil ||
		quoted.GetConversation() != "" ||
		quoted.GetExtendedTextMessage() != nil
	if !hasContent {
		return nil
	}
	return proto.Clone(quoted).(*waProto.Message)
}

func init() {
	core.Register(&core.Command{
		Pattern:  "setstatus",
		IsSudo:   true,
		Category: "owner",
		Func: func(ctx *core.Context) error {
			core.NoteSchedulerClient(ctx.Client)
			msg := quotedStatusMessage(ctx)
			if msg == nil {
				ctx.Reply(core.T().SetStatusUsage)
				return nil
			}
			if _, err := ctx.Client.SendMessage(context.Background(), types.StatusBroadcastJID, msg); err != nil {
				ctx.Reply(fmt.Sprintf(core.T().SaveFailed, err.Error()))
				return nil
			}
			ctx.Reply(core.T().SetStatusSent)
			return nil
		},
	})

	core.Register(&core.Command{
		Pattern:  "scstatus",
		IsSudo:   true,
		Category: "owner",
		Func: func(ctx *core.Context) error {
			core.NoteSchedulerClient(ctx.Client)
			arg := strings.TrimSpace(ctx.Text)
			lower := strings.ToLower(arg)

			if lower == "list" {
				list, err := core.ListScheduledStatus()
				if err != nil {
					ctx.Reply(fmt.Sprintf(core.T().SaveFailed, err.Error()))
					return nil
				}
				if len(list) == 0 {
					ctx.Reply(core.T().ScStatusListEmpty)
					return nil
				}
				var sb strings.Builder
				for _, m := range list {
					var decoded waProto.Message
					label := ""
					if err := protojson.Unmarshal([]byte(m.Msg), &decoded); err == nil {
						label = statusMessageLabel(&decoded)
					}
					fmt.Fprintf(&sb, "#%d — %s\n> %s\n", m.ID,
						m.FireAt.Format("2006-01-02 15:04"), label)
				}
				ctx.Reply(fmt.Sprintf(core.T().ScStatusList, strings.TrimRight(sb.String(), "\n")))
				return nil
			}

			if strings.HasPrefix(lower, "delete") {
				rest := strings.TrimSpace(arg[len("delete"):])
				if strings.ToLower(rest) == "all" {
					if err := core.DeleteAllScheduledStatus(); err != nil {
						ctx.Reply(fmt.Sprintf(core.T().SaveFailed, err.Error()))
						return nil
					}
					core.StatusSchedMu.Lock()
					for id, t := range core.StatusSchedTimers {
						t.Stop()
						delete(core.StatusSchedTimers, id)
					}
					core.StatusSchedMu.Unlock()
					ctx.Reply(core.T().ScStatusDeleted)
					return nil
				}
				id, err := strconv.ParseInt(strings.TrimPrefix(rest, "#"), 10, 64)
				if err != nil {
					ctx.Reply(core.T().ScStatusUsage)
					return nil
				}
				deleted, err := core.DeleteScheduledStatus(id)
				if err != nil {
					ctx.Reply(fmt.Sprintf(core.T().SaveFailed, err.Error()))
					return nil
				}
				if !deleted {
					ctx.Reply(core.T().ScStatusNotFound)
					return nil
				}
				core.CancelArmedStatus(id)
				ctx.Reply(core.T().ScStatusDeleted)
				return nil
			}

			msg := quotedStatusMessage(ctx)
			if msg == nil {
				ctx.Reply(core.T().SetStatusUsage)
				return nil
			}
			target, err := core.ParseScheduleTarget(arg, time.Now())
			if err != nil {
				ctx.Reply(core.T().ScStatusUsage)
				return nil
			}
			if time.Until(target) > 30*24*time.Hour {
				ctx.Reply(core.T().TooFarAhead)
				return nil
			}
			encoded, err := protojson.Marshal(msg)
			if err != nil {
				ctx.Reply(fmt.Sprintf(core.T().SaveFailed, err.Error()))
				return nil
			}
			id, err := core.SaveScheduledStatus(ctx.Event.Info.Sender.User, string(encoded), target)
			if err != nil {
				ctx.Reply(fmt.Sprintf(core.T().SaveFailed, err.Error()))
				return nil
			}
			core.ArmScheduledStatus(id, string(encoded), target)
			ctx.Reply(fmt.Sprintf(core.T().ScStatusScheduled, target.Format("2006-01-02 15:04"), id))
			return nil
		},
	})
}

func statusMessageLabel(msg *waProto.Message) string {
	if msg.GetImageMessage() != nil {
		if c := msg.GetImageMessage().GetCaption(); c != "" {
			return fmt.Sprintf(core.T().ScStatusImage, c)
		}
		return core.T().ScStatusImageOnly
	}
	if msg.GetVideoMessage() != nil {
		if c := msg.GetVideoMessage().GetCaption(); c != "" {
			return fmt.Sprintf(core.T().ScStatusVideo, c)
		}
		return core.T().ScStatusVideoOnly
	}
	if t := msg.GetExtendedTextMessage().GetText(); t != "" {
		return t
	}
	return msg.GetConversation()
}
