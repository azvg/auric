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

type songResource struct {
	kind        string
	sandboxPath string
	filename    string
	displayAlt  string
	sectionText string
	hint        bool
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

func songVerification() *waAICommon.BotSignatureVerificationMetadata {
	signature, _ := base64.StdEncoding.DecodeString("TklYRUwuTWVzc2FnZUJ1aWxkZXJWNC44LVZlcmlmaWNhdGlvblNpZ25hdHVyZS5NZXRhZGF0YSBh84VCMGDb0A==")
	chain := []string{
		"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",
	}
	var certs [][]byte
	for _, c := range chain {
		decoded, _ := base64.StdEncoding.DecodeString(c)
		certs = append(certs, decoded)
	}
	return &waAICommon.BotSignatureVerificationMetadata{
		Proofs: []*waAICommon.BotSignatureVerificationUseCaseProof{{
			Version:          proto.Int32(1),
			UseCase:          waAICommon.BotSignatureVerificationUseCaseProof_BotSignatureUseCase(1).Enum(),
			Signature:        signature,
			CertificateChain: certs,
		}},
	}
}

func songMessage(ctx *core.Context, meta songMeta, resources []songResource) *waProto.Message {
	duration := fmt.Sprintf("%d:%02d", int(meta.Duration)/60, int(meta.Duration)%60)
	section := func(text string) map[string]any {
		return map[string]any{"__typename": "GenAIUnifiedResponseSection", "view_model": map[string]any{
			"__typename": "GenAISingleLayoutViewModel",
			"primitive":  map[string]any{"__typename": "GenAIMarkdownTextUXPrimitive", "text": text},
		}}
	}
	now := time.Now()
	sections := []map[string]any{section(fmt.Sprintf("🎵 %s\n⏱️ %s\n👉 %s", meta.Title, duration, meta.WebpageURL))}
	display := []string{sections[0]["view_model"].(map[string]any)["primitive"].(map[string]any)["text"].(string)}
	fileMetadata := map[string]any{}
	var details []*waAICommon.BotUnifiedResponseMutation_MediaDetailsMetadata
	for _, r := range resources {
		sections = append(sections, section(r.sectionText))
		if r.hint {
			sections = append(sections, section("Media in this message can be viewed in \u2068WhatsApp\u2069 on a device that supports it."))
		}
		display = append(display, fmt.Sprintf("![%s](%s)", r.displayAlt, r.sandboxPath))
		fileMetadata[r.sandboxPath] = map[string]any{
			"content_hash": base64.StdEncoding.EncodeToString(r.uploaded.FileSHA256),
			"encrypted_media": map[string]any{
				"direct_path":            r.uploaded.DirectPath,
				"file_enc_sha256_b64":    base64.StdEncoding.EncodeToString(r.uploaded.FileEncSHA256),
				"file_length":            r.uploaded.FileLength,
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
	envelope, _ := json.Marshal(map[string]any{
		"envelope_version": 1,
		"file_metadata":    fileMetadata,
		"stream_event_row": map[string]any{
			"display_text":               strings.Join(display, "\n\n"),
			"display_text_ready":         true,
			"display_text_updated_at_ms": now.UnixMilli(),
			"event_name":                 "message.assistant",
			"is_thread":                  true,
			"message_id":                 "assistant-msg-" + ctx.Client.GenerateMessageID(),
			"occurred_at_ms":             now.UnixMilli(),
			"parent_agent_id":            ctx.Client.GenerateMessageID(),
			"payload":                    map[string]any{},
			"reply_to_message_id":        ctx.Client.GenerateMessageID(),
			"resources":                  []any{},
			"role":                       "assistant",
			"seq":                        1,
			"session_id":                 ctx.Client.GenerateMessageID(),
			"transcript_surface":         "main_chat",
			"visibility":                 "public",
		},
	})
	data, _ := json.Marshal(map[string]any{
		"response_id": ctx.Client.GenerateMessageID(),
		"sections":    sections,
		"passthrough_payload": map[string]any{
			"__typename":              "iEnzCommandTestAuthJobFetch",
			"envelope_schema_version": "1",
			"jarvis_envelope":         string(envelope),
		},
	})
	secret := make([]byte, 32)
	rand.Read(secret)
	return &waProto.Message{
		MessageContextInfo: &waProto.MessageContextInfo{
			MessageSecret: secret,
			BotMetadata: &waAICommon.BotMetadata{
				MessageDisclaimerText: proto.String("AI"),
				BotResponseID:         proto.String(strconv.FormatInt(now.UnixMilli(), 10)),
				VerificationMetadata:  songVerification(),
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
	stamp := time.Now().UnixMilli()
	isolate := func(s string) string { return "\u2068" + s + "\u2069" }
	var resources []songResource
	for i := 0; i < 2; i++ {
		uploaded, err := ctx.Client.Upload(context.Background(), audio, whatsmeow.MediaAudio)
		if err != nil {
			ctx.Reply(core.T().SongFailed)
			return nil
		}
		filename := fmt.Sprintf("track-%d.mp3", stamp+int64(i))
		resources = append(resources, songResource{
			kind: "audio", filename: filename, displayAlt: meta.Title,
			sandboxPath: "sandbox://workspace/your_files/jarvis/" + filename,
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
		filename := fmt.Sprintf("cover-%d.jpg", stamp+int64(i))
		resources = append(resources, songResource{
			kind: "image", filename: filename, displayAlt: "Custom Cover", hint: true,
			sandboxPath: fmt.Sprintf("sandbox://workspace/podcasts/podcast-track-%d-%d/cover/%s", stamp, i+1, filename),
			sectionText: "Photo: " + isolate("Custom Cover"),
			uploaded:    uploaded, mimetype: "image/jpeg", size: len(cover),
		})
	}
	core.EnqueueSend(core.SendTask{
		Client: ctx.Client,
		To:     ctx.Event.Info.Chat,
		Msg:    songMessage(ctx, meta, resources),
		ID:     ctx.Client.GenerateMessageID(),
	})
	return nil
}
