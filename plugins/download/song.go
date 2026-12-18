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
	"go.mau.fi/whatsmeow/binary"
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

type songResource struct {
	kind        string
	sandboxPath string
	filename    string
	displayAlt  string
	sectionText string
	uploaded    whatsmeow.UploadResponse
	mimetype    string
	size        int
}

func (r songResource) jarvisURL() string {
	sum := sha256.Sum256([]byte(r.sandboxPath))
	return "jarvis-media://" + hex.EncodeToString(sum[:])
}

func (r songResource) details() *waAICommon.BotUnifiedResponseMutation_MediaDetailsMetadata {
	media := &waAICommon.BotMediaMetadata{
		FileSHA256:        proto.String(base64.StdEncoding.EncodeToString(r.uploaded.FileSHA256)),
		MediaKey:          proto.String(base64.StdEncoding.EncodeToString(r.uploaded.MediaKey)),
		FileEncSHA256:     proto.String(base64.StdEncoding.EncodeToString(r.uploaded.FileEncSHA256)),
		DirectPath:        proto.String(r.uploaded.DirectPath),
		MediaKeyTimestamp: proto.Int64(time.Now().Unix()),
		Mimetype:          proto.String(r.mimetype),
	}
	sum := sha256.Sum256([]byte(r.jarvisURL()))
	return &waAICommon.BotUnifiedResponseMutation_MediaDetailsMetadata{
		ID:           proto.String(hex.EncodeToString(sum[:])),
		HighResMedia: media,
		PreviewMedia: media,
	}
}

func songUUID() string {
	b := make([]byte, 16)
	rand.Read(b)
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func songResponseID() string {
	const chars = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	b := make([]byte, 12)
	rand.Read(b)
	for i := range b {
		b[i] = chars[int(b[i])%len(chars)]
	}
	return string(b)
}

func songMessage(ctx *core.Context, meta songMeta, resources []songResource) *waProto.Message {
	duration := fmt.Sprintf("%d:%02d", int(meta.Duration)/60, int(meta.Duration)%60)
	section := func(text string) map[string]any {
		return map[string]any{"view_model": map[string]any{
			"__typename": "GenAISingleLayoutViewModel",
			"primitive":  map[string]any{"__typename": "GenAIMarkdownTextUXPrimitive", "text": text},
		}}
	}
	now := time.Now()
	sections := []map[string]any{section(fmt.Sprintf("🎵 %s\n⏱️ %s\n🔗 %s", meta.Title, duration, meta.WebpageURL))}
	displayHead := sections[0]["view_model"].(map[string]any)["primitive"].(map[string]any)["text"].(string)
	var display []string
	fileMetadata := map[string]any{}
	var details []*waAICommon.BotUnifiedResponseMutation_MediaDetailsMetadata
	for _, r := range resources {
		sections = append(sections, section(r.sectionText))
		display = append(display, fmt.Sprintf("![%s](%s)", r.displayAlt, r.sandboxPath))
		fileMetadata[r.sandboxPath] = map[string]any{
			"content_hash": base64.StdEncoding.EncodeToString(r.uploaded.FileSHA256),
			"encrypted_media": map[string]any{
				"direct_path":            r.uploaded.DirectPath,
				"file_enc_sha256_b64":    base64.StdEncoding.EncodeToString(r.uploaded.FileEncSHA256),
				"file_length":            r.size,
				"file_sha256_b64":        base64.StdEncoding.EncodeToString(r.uploaded.FileSHA256),
				"media_key_b64":          base64.StdEncoding.EncodeToString(r.uploaded.MediaKey),
				"media_key_timestamp_ms": now.Unix(),
				"media_transport":        "mmg",
				"media_type":             r.kind,
				"mime_type":              r.mimetype,
			},
			"filename":   r.filename,
			"mime_type":  r.mimetype,
			"size_bytes": r.size,
			"url":        r.jarvisURL(),
		}
		details = append(details, r.details())
	}
	sections = append(sections, section("Media in this message can be viewed in \u2068WhatsApp\u2069 on a device that supports it."))
	msgUUID := songUUID()
	envelope, _ := json.Marshal(map[string]any{
		"envelope_version": 1,
		"file_metadata":    fileMetadata,
		"stream_event_row": map[string]any{
			"display_text":               displayHead + "\n\n" + strings.Join(display, "\n\n"),
			"display_text_ready":         true,
			"display_text_updated_at_ms": now.UnixMilli(),
			"event_name":                 "message.assistant",
			"is_thread":                  true,
			"message_id":                 "assistant-msg-" + msgUUID,
			"occurred_at_ms":             now.UnixMilli(),
			"parent_agent_id":            songUUID(),
			"payload":                    map[string]any{},
			"reply_to_message_id":        msgUUID,
			"resources":                  []any{},
			"role":                       "assistant",
			"seq":                        1,
			"session_id":                 songUUID(),
			"transcript_surface":         "main_chat",
			"visibility":                 "public",
		},
	})
	data, _ := json.Marshal(map[string]any{
		"response_id": songResponseID(),
		"sections":    sections,
		"passthrough_payload": map[string]any{
			"__typename":              "iEnzCommandTestAuthJobFetch",
			"envelope_schema_version": "1",
			"jarvis_envelope":         string(envelope),
		},
	})
	secret := make([]byte, 32)
	rand.Read(secret)
	quotedSecret := make([]byte, 32)
	rand.Read(quotedSecret)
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
						StanzaID:    proto.String(ctx.Event.Info.ID),
						Participant: proto.String(ctx.Event.Info.Sender.String()),
						QuotedMessage: &waProto.Message{
							Conversation:       proto.String(core.ExtractText(ctx.Event)),
							MessageContextInfo: &waProto.MessageContextInfo{MessageSecret: quotedSecret},
						},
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
	stamp := time.Now().UnixMilli()
	isolate := func(s string) string { return "\u2068" + s + "\u2069" }
	var resources []songResource
	for i := 0; i < 2; i++ {
		uploaded, err := ctx.Client.Upload(context.Background(), audio, whatsmeow.MediaAudio)
		if err != nil {
			ctx.Reply(core.T().SongFailed)
			return nil
		}
		filename := fmt.Sprintf("track-%d.mp3", stamp)
		sandboxPath := "sandbox://workspace/your_files/jarvis/" + filename
		if i == 1 {
			filename = "podcast-track.mp3"
			sandboxPath = fmt.Sprintf("sandbox://workspace/podcasts/podcast-track-%d/%s", stamp, filename)
		}
		resources = append(resources, songResource{
			kind: "audio", filename: filename, displayAlt: meta.Title,
			sandboxPath: sandboxPath,
			sectionText: "Audio: " + isolate(meta.Title),
			uploaded:    uploaded, mimetype: "audio/mpeg", size: len(audio),
		})
	}
	for i := 0; i < 2; i++ {
		uploaded, err := ctx.Client.Upload(context.Background(), cover, whatsmeow.MediaImage)
		if err != nil {
			ctx.Reply(core.T().SongFailed)
			return nil
		}
		filename := "cover.jpg"
		alt := "Custom Cover"
		sandboxPath := fmt.Sprintf("sandbox://workspace/podcasts/podcast-track-%d/cover/%s", stamp, filename)
		if i == 1 {
			filename = fmt.Sprintf("image-%d.jpg", stamp)
			alt = "Custom Image"
			sandboxPath = fmt.Sprintf("sandbox://workspace/imagine_media/%d/%s", stamp, filename)
		}
		resources = append(resources, songResource{
			kind: "image", filename: filename, displayAlt: alt,
			sandboxPath: sandboxPath,
			sectionText: "Photo: " + isolate(alt),
			uploaded:    uploaded, mimetype: "image/jpeg", size: len(cover),
		})
	}
	core.EnqueueSend(core.SendTask{
		Client: ctx.Client,
		To:     ctx.Event.Info.Chat,
		Msg:    songMessage(ctx, meta, resources),
		ID:     ctx.Client.GenerateMessageID(),
		Nodes: []binary.Node{{
			Tag:   "bot",
			Attrs: binary.Attrs{"biz_bot": "1"},
		}},
	})
	return nil
}
