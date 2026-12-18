package download

import (
	"auric/plugins/core"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"go.mau.fi/whatsmeow"
	waAICommon "go.mau.fi/whatsmeow/proto/waAICommon"
	waAICommonDeprecated "go.mau.fi/whatsmeow/proto/waAICommonDeprecated"
	waCommon "go.mau.fi/whatsmeow/proto/waCommon"
	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/proto"
)

type songMeta struct {
	Title      string     `json:"title"`
	Duration   float64    `json:"duration"`
	WebpageURL string     `json:"webpage_url"`
	Thumbnail  string     `json:"thumbnail"`
	Entries    []songMeta `json:"entries"`
}

func init() {
	core.Register(&core.Command{
		Pattern:  "song",
		Category: "download",
		Func:     songCmd,
	})
}

func songSearch(target string) (songMeta, string, error) {
	searches := []string{target}
	if !strings.HasPrefix(target, "http") {
		searches = []string{"ytsearch1:" + target, "scsearch1:" + target}
	}
	var lastErr error
	for _, search := range searches {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		out, err := exec.CommandContext(ctx, "yt-dlp", "--dump-single-json", "--no-playlist", "--match-filter", "title !~= (?i)slowed|reverb|remix|karaoke", "--", search).Output()
		cancel()
		if err != nil {
			lastErr = err
			continue
		}
		var meta songMeta
		if err := json.Unmarshal(out, &meta); err == nil && len(meta.Entries) > 0 {
			meta = meta.Entries[0]
		}
		if err != nil || meta.Title == "" {
			lastErr = fmt.Errorf("no result")
			continue
		}
		return meta, search, nil
	}
	return songMeta{}, "", lastErr
}

func songDownload(search, dir string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	out, err := exec.CommandContext(ctx, "yt-dlp", "-f", "ba/best", "-x", "--audio-format", "mp3", "--audio-quality", "0", "--no-playlist", "--no-part", "-o", filepath.Join(dir, "song.%(ext)s"), "--", search).CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("%s", dlErrorLine(string(out)))
	}
	files, _ := filepath.Glob(filepath.Join(dir, "song.*"))
	sort.Strings(files)
	if len(files) == 0 {
		return "", fmt.Errorf("no file")
	}
	return files[0], nil
}

func songCover(url string) []byte {
	if url != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err == nil {
			if resp, err := http.DefaultClient.Do(req); err == nil {
				defer resp.Body.Close()
				if data, err := io.ReadAll(io.LimitReader(resp.Body, 5<<20)); err == nil && len(data) > 0 {
					if img, _, err := image.Decode(bytes.NewReader(data)); err == nil {
						var buf bytes.Buffer
						if jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90}) == nil {
							return buf.Bytes()
						}
					}
					return data
				}
			}
		}
	}
	return core.DefaultThumbnail()
}

func mediaDetails(uploaded whatsmeow.UploadResponse, mimetype string) *waAICommon.BotUnifiedResponseMutation_MediaDetailsMetadata {
	media := &waAICommon.BotMediaMetadata{
		FileSHA256:        proto.String(base64.StdEncoding.EncodeToString(uploaded.FileSHA256)),
		MediaKey:          proto.String(base64.StdEncoding.EncodeToString(uploaded.MediaKey)),
		FileEncSHA256:     proto.String(base64.StdEncoding.EncodeToString(uploaded.FileEncSHA256)),
		DirectPath:        proto.String(uploaded.DirectPath),
		MediaKeyTimestamp: proto.Int64(time.Now().Unix()),
		Mimetype:          proto.String(mimetype),
	}
	id := sha256.Sum256([]byte(uploaded.DirectPath))
	return &waAICommon.BotUnifiedResponseMutation_MediaDetailsMetadata{
		ID:           proto.String(hex.EncodeToString(id[:])),
		HighResMedia: media,
		PreviewMedia: media,
	}
}

func songMessage(ctx *core.Context, meta songMeta, details []*waAICommon.BotUnifiedResponseMutation_MediaDetailsMetadata) *waProto.Message {
	duration := fmt.Sprintf("%d:%02d", int(meta.Duration)/60, int(meta.Duration)%60)
	section := func(text string) map[string]any {
		return map[string]any{"view_model": map[string]any{
			"__typename": "GenAISingleLayoutViewModel",
			"primitive":  map[string]any{"__typename": "GenAIMarkdownTextUXPrimitive", "text": text},
		}}
	}
	data, _ := json.Marshal(map[string]any{
		"response_id": ctx.Client.GenerateMessageID(),
		"sections": []map[string]any{
			section(fmt.Sprintf("🎵 %s\n⏱️ %s\n👉 %s", meta.Title, duration, meta.WebpageURL)),
			section("Audio: ⧉ " + meta.Title),
			section("Photo: ⧉ Custom Cover"),
			section("Media in this message can be viewed in WhatsApp on a device that supports it."),
		},
	})
	secret := make([]byte, 32)
	rand.Read(secret)
	now := time.Now()
	return &waProto.Message{
		MessageContextInfo: &waProto.MessageContextInfo{
			MessageSecret: secret,
			BotMetadata: &waAICommon.BotMetadata{
				MessageDisclaimerText: proto.String("AI"),
				BotResponseID:         proto.String(strconv.FormatInt(now.UnixMilli(), 10)),
				UnifiedResponseMutation: &waAICommon.BotUnifiedResponseMutation{
					MediaDetailsMetadataList: details,
				},
			},
			LimitSharingV2: &waCommon.LimitSharing{
				SharingLimited:               proto.Bool(false),
				Trigger:                      waCommon.LimitSharing_Trigger(1).Enum(),
				LimitSharingSettingTimestamp: proto.Int64(now.UnixMilli()),
				InitiatedByMe:                proto.Bool(true),
			},
		},
		BotForwardedMessage: &waProto.FutureProofMessage{
			Message: &waProto.Message{
				RichResponseMessage: &waProto.AIRichResponseMessage{
					MessageType: waAICommonDeprecated.AIRichResponseMessageType(1).Enum(),
					UnifiedResponse: &waAICommon.AIRichResponseUnifiedResponse{
						Data: data,
					},
					ContextInfo: &waProto.ContextInfo{
						StanzaID:        proto.String(ctx.Event.Info.ID),
						Participant:     proto.String(ctx.Event.Info.Sender.String()),
						RemoteJID:       proto.String(ctx.Event.Info.Chat.String()),
						QuotedMessage:   &waProto.Message{Conversation: proto.String(core.ExtractText(ctx.Event))},
						ForwardingScore: proto.Uint32(2),
						IsForwarded:     proto.Bool(true),
						ForwardedAiBotMessageInfo: &waAICommon.ForwardedAIBotMessageInfo{
							BotJID: proto.String(types.MuseJID.String()),
						},
						ForwardOrigin: waProto.ContextInfo_ForwardOrigin(5).Enum(),
						BotMessageSharingInfo: &waAICommon.BotMessageSharingInfo{
							ForwardScore: proto.Uint32(2),
						},
					},
				},
			},
		},
	}
}

func songCmd(ctx *core.Context) error {
	target := strings.TrimSpace(ctx.Text)
	if target == "" || strings.HasPrefix(target, "-") {
		ctx.Reply(core.T().SongUsage)
		return nil
	}
	meta, search, err := songSearch(target)
	if err != nil {
		ctx.Reply(core.T().SongFailed)
		return nil
	}
	ctx.Reply(fmt.Sprintf(core.T().DlDownloading, meta.Title))
	tmpDir, err := os.MkdirTemp("", "song-*")
	if err != nil {
		ctx.Reply(core.T().SongFailed)
		return nil
	}
	defer os.RemoveAll(tmpDir)
	filePath, err := songDownload(search, tmpDir)
	if err != nil {
		ctx.Reply(core.T().SongFailed + "\n> " + err.Error())
		return nil
	}
	audio, err := os.ReadFile(filePath)
	if err != nil {
		ctx.Reply(core.T().SongFailed)
		return nil
	}
	cover := songCover(meta.Thumbnail)
	var details []*waAICommon.BotUnifiedResponseMutation_MediaDetailsMetadata
	for i := 0; i < 2; i++ {
		uploaded, err := ctx.Client.Upload(context.Background(), audio, whatsmeow.MediaAudio)
		if err != nil {
			ctx.Reply(core.T().SongFailed)
			return nil
		}
		details = append(details, mediaDetails(uploaded, "audio/mpeg"))
	}
	for i := 0; i < 2; i++ {
		uploaded, err := ctx.Client.Upload(context.Background(), cover, whatsmeow.MediaImage)
		if err != nil {
			ctx.Reply(core.T().SongFailed)
			return nil
		}
		details = append(details, mediaDetails(uploaded, "image/jpeg"))
	}
	core.EnqueueSend(core.SendTask{
		Client: ctx.Client,
		To:     ctx.Event.Info.Chat,
		Msg:    songMessage(ctx, meta, details),
		ID:     ctx.Client.GenerateMessageID(),
	})
	return nil
}
