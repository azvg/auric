package utility

import (
	"auric/plugins/core"
	"context"
	"fmt"
	"strings"
	"time"

	"go.mau.fi/whatsmeow"
	waBinary "go.mau.fi/whatsmeow/binary"
	"go.mau.fi/whatsmeow/types"
)

func init() {
	core.Register(&core.Command{
		Pattern:  "coverdp",
		Category: "utility",
		Func:     coverdpCmd,
	})
}

func coverdpCmd(ctx *core.Context) error {
	number := strings.TrimSpace(strings.TrimPrefix(strings.Join(ctx.Args, ""), "+"))
	if number == "" {
		ctx.Reply("Usage: .coverdp <business number>")
		return nil
	}
	jid := types.NewJID(number, types.DefaultUserServer)
	iqCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	resp, err := ctx.Client.DangerousInternals().SendIQ(iqCtx, whatsmeow.DangerousInfoQuery{
		Namespace: "w:biz",
		Type:      "get",
		To:        types.ServerJID,
		Content: []waBinary.Node{{
			Tag:   "business_profile",
			Attrs: waBinary.Attrs{"v": "244"},
			Content: []waBinary.Node{{
				Tag:   "profile",
				Attrs: waBinary.Attrs{"jid": jid},
			}},
		}},
	})
	if err != nil {
		ctx.Reply("Error: " + err.Error())
		return nil
	}
	var lines []string
	dumpNode(resp, 0, &lines)
	coverID := ""
	var findCover func(node *waBinary.Node)
	findCover = func(node *waBinary.Node) {
		if node.Tag == "cover_photo" {
			coverID = node.AttrGetter().String("id")
		}
		for _, child := range node.GetChildren() {
			findCover(&child)
		}
	}
	findCover(resp)
	lines = append(lines, "cover id: "+coverID)
	for _, picType := range []string{"preview", "image"} {
		picCtx, picCancel := context.WithTimeout(context.Background(), 15*time.Second)
		picResp, picErr := ctx.Client.DangerousInternals().SendIQ(picCtx, whatsmeow.DangerousInfoQuery{
			Namespace: "w:profile:picture",
			Type:      "get",
			To:        types.ServerJID,
			Target:    jid,
			Content: []waBinary.Node{{
				Tag:   "picture",
				Attrs: waBinary.Attrs{"type": picType, "query": "url", "id": coverID},
			}},
		})
		picCancel()
		lines = append(lines, "--- picture type="+picType)
		if picErr != nil {
			lines = append(lines, "error: "+picErr.Error())
		} else {
			dumpNode(picResp, 0, &lines)
		}
	}
	text := strings.Join(lines, "\n")
	if len(text) > 3500 {
		text = text[:3500]
	}
	ctx.Reply(text)
	return nil
}

func dumpNode(node *waBinary.Node, depth int, lines *[]string) {
	attrs := ""
	for key, value := range node.Attrs {
		attrs += fmt.Sprintf(" %s=%v", key, value)
	}
	*lines = append(*lines, strings.Repeat("  ", depth)+node.Tag+attrs)
	for _, child := range node.GetChildren() {
		dumpNode(&child, depth+1, lines)
	}
}
