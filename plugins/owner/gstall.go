package owner

import (
	"auric/plugins/core"
	"context"
	"fmt"
	"time"

	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"google.golang.org/protobuf/proto"
)

func init() {
	core.Register(&core.Command{
		Pattern:  "gstall",
		IsSudo:   true,
		Category: "owner",
		Func:     gstAllCmd,
	})
}

func gstAllCmd(ctx *core.Context) error {
	ci := ctx.Event.Message.GetExtendedTextMessage().GetContextInfo()
	if ci == nil || ci.GetQuotedMessage() == nil {
		ctx.Reply(core.T().GstallUsage)
		return nil
	}
	quoted := ci.GetQuotedMessage()

	hasContent := quoted.GetImageMessage() != nil ||
		quoted.GetVideoMessage() != nil ||
		quoted.GetConversation() != "" ||
		quoted.GetExtendedTextMessage() != nil

	if !hasContent {
		ctx.Reply(core.T().GstallUsage)
		return nil
	}

	groups, err := ctx.Client.GetJoinedGroups(context.Background())
	if err != nil {
		ctx.Reply(fmt.Sprintf(core.T().GstallGroupsFailed, err.Error()))
		return nil
	}
	if len(groups) == 0 {
		ctx.Reply(core.T().GstallNoGroups)
		return nil
	}

	statusMsg := proto.Clone(quoted).(*waProto.Message)
	markAsGroupStatus(statusMsg)
	wrapped := &waProto.Message{
		GroupStatusMessageV2: &waProto.FutureProofMessage{
			Message: statusMsg,
		},
	}

	ctx.Reply(fmt.Sprintf(core.T().GstallSending, len(groups)))

	sent := 0
	failed := 0
	for _, g := range groups {
		_, err := ctx.Client.SendMessage(context.Background(), g.JID, wrapped)
		if err != nil {
			failed++
		} else {
			sent++
		}
		time.Sleep(700 * time.Millisecond)
	}

	ctx.Reply(fmt.Sprintf(core.T().GstallDone, sent, failed))
	return nil
}
