package core

import (
	"context"
	"fmt"
	"os"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/binary"
	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/proto"
)

const SendTimeout = 20 * time.Second

const enqueueTimeout = 5 * time.Second

type SendTask struct {
	Client *whatsmeow.Client
	To     types.JID
	Msg    *waProto.Message
	ID     types.MessageID
	Nodes  []binary.Node
}

var sendQueue = make(chan SendTask, 512)

func EnqueueSend(task SendTask) bool {
	select {
	case sendQueue <- task:
		return true
	case <-time.After(enqueueTimeout):
		fmt.Fprintf(os.Stderr, "[Send DROP] queue full, dropping %s → %s\n", task.ID, task.To)
		return false
	}
}

func init() {
	go sendWorker()
}

func sendWorker() {
	for task := range sendQueue {
		_, err := task.Client.SendMessage(
			context.Background(),
			task.To,
			task.Msg,
			whatsmeow.SendRequestExtra{
				ID:              task.ID,
				Timeout:         SendTimeout,
				AdditionalNodes: &task.Nodes,
			},
		)
		if err != nil {
			fmt.Fprintf(os.Stderr, "[Send ERROR] %s → %s: %v\n", task.ID, task.To, err)
		}
	}
}

func SendMention(ctx *Context, text string, jids []string) {
	msg := &waProto.Message{
		ExtendedTextMessage: &waProto.ExtendedTextMessage{
			Text: proto.String(text),
			ContextInfo: &waProto.ContextInfo{
				MentionedJID: jids,
			},
		},
	}
	id := ctx.Client.GenerateMessageID()
	EnqueueSend(SendTask{
		Client: ctx.Client,
		To:     ctx.Event.Info.Chat,
		Msg:    msg,
		ID:     id,
	})
}
