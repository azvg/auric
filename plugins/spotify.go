package plugins

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

func init() {
	Register(&Command{Pattern: "spotify", Category: "download", Func: spotifyCmd})
}

var spotifyURLRe = regexp.MustCompile(`(?:open\.spotify\.com/(track|playlist)/|spotify:(track|playlist):)([A-Za-z0-9]+)`)

func parseSpotifyLink(input string) (kind, id string, ok bool) {
	m := spotifyURLRe.FindStringSubmatch(input)
	if m == nil {
		return "", "", false
	}
	kind = m[1]
	if kind == "" {
		kind = m[2]
	}
	return kind, m[3], true
}

type spotifyTrack struct {
	Name    string `json:"name"`
	Artists []struct {
		Name string `json:"name"`
	} `json:"artists"`
}

func (t spotifyTrack) label() string {
	names := make([]string, 0, len(t.Artists))
	for _, a := range t.Artists {
		names = append(names, a.Name)
	}
	return strings.Join(names, ", ") + " - " + t.Name
}

type spotifyPlaylistTracks struct {
	Items []struct {
		Track spotifyTrack `json:"track"`
	} `json:"items"`
}

type spotifyClient struct {
	token string
	http  *http.Client
}

func newSpotifyClient() (*spotifyClient, error) {
	id := os.Getenv("SPOTIFY_CLIENT_ID")
	secret := os.Getenv("SPOTIFY_CLIENT_SECRET")
	if id == "" || secret == "" {
		return nil, fmt.Errorf("missing credentials")
	}
	form := url.Values{}
	form.Set("grant_type", "client_credentials")
	req, err := http.NewRequest(http.MethodPost, "https://accounts.spotify.com/api/token", strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(id+":"+secret)))
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("spotify auth failed: HTTP %d", resp.StatusCode)
	}
	var tokenResp struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.Unmarshal(body, &tokenResp); err != nil {
		return nil, err
	}
	if tokenResp.AccessToken == "" {
		return nil, fmt.Errorf("spotify auth failed: empty token")
	}
	return &spotifyClient{token: tokenResp.AccessToken, http: client}, nil
}

func (c *spotifyClient) getJSON(apiURL string, out any) error {
	req, err := http.NewRequest(http.MethodGet, apiURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("spotify API returned HTTP %d", resp.StatusCode)
	}
	return json.Unmarshal(body, out)
}

func (c *spotifyClient) track(id string) (spotifyTrack, error) {
	var t spotifyTrack
	err := c.getJSON("https://api.spotify.com/v1/tracks/"+id, &t)
	return t, err
}

func (c *spotifyClient) playlistTracks(id string) ([]spotifyTrack, error) {
	var page spotifyPlaylistTracks
	err := c.getJSON("https://api.spotify.com/v1/playlists/"+id+"/tracks?limit=50", &page)
	if err != nil {
		return nil, err
	}
	tracks := make([]spotifyTrack, 0, len(page.Items))
	for _, item := range page.Items {
		if item.Track.Name != "" {
			tracks = append(tracks, item.Track)
		}
	}
	return tracks, nil
}

func downloadTrackAudio(query string, tmpDir string) (string, error) {
	outTemplate := filepath.Join(tmpDir, "%(title).80s.%(ext)s")
	args := []string{
		"--no-playlist", "--no-warnings", "--quiet",
		"-f", "bestaudio[ext=webm]/bestaudio/best",
		"-x", "--audio-format", "mp3", "--audio-quality", "0",
		"--default-search", "ytsearch",
		"--user-agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36",
		"-o", outTemplate, "--", "ytsearch1:" + query,
	}
	cmdCtx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(cmdCtx, "yt-dlp", args...)
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("yt-dlp: %w\n%s", err, string(out))
	}
	files, err := filepath.Glob(filepath.Join(tmpDir, "*"))
	if err != nil || len(files) == 0 {
		return "", fmt.Errorf("no audio file produced")
	}
	sort.Strings(files)
	return files[0], nil
}

func sendSpotifyTrack(ctx *Context, track spotifyTrack) error {
	tmpDir, err := os.MkdirTemp("", "auric-spotify-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmpDir)
	filePath, err := downloadTrackAudio(track.label(), tmpDir)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(filePath)
	if err != nil {
		return err
	}
	filename := track.label() + ".mp3"
	filename = strings.ReplaceAll(filename, "/", "-")
	return sendDocumentBytes(ctx, data, "audio/mpeg", filename)
}

func spotifyCmd(ctx *Context) error {
	input := strings.TrimSpace(ctx.Text)
	if input == "" {
		if quoted := quotedMsg(ctx); quoted != nil {
			input = strings.TrimSpace(quoted.GetExtendedTextMessage().GetText())
			if input == "" {
				input = strings.TrimSpace(quoted.GetConversation())
			}
		}
	}
	kind, id, ok := parseSpotifyLink(input)
	if !ok {
		ctx.Reply(T().SpotifyUsage)
		return nil
	}
	if os.Getenv("SPOTIFY_CLIENT_ID") == "" || os.Getenv("SPOTIFY_CLIENT_SECRET") == "" {
		ctx.Reply(T().SpotifyNoCreds)
		return nil
	}
	client, err := newSpotifyClient()
	if err != nil {
		ctx.Reply(fmt.Sprintf(T().SpotifyFailed, err.Error()))
		return nil
	}
	if kind == "track" {
		track, err := client.track(id)
		if err != nil || track.Name == "" {
			ctx.Reply(T().SpotifyNotFound)
			return nil
		}
		ctx.Reply(fmt.Sprintf(T().SpotifyDownloading, track.label()))
		if err := sendSpotifyTrack(ctx, track); err != nil {
			ctx.Reply(fmt.Sprintf(T().SpotifyFailed, err.Error()))
		}
		return nil
	}
	tracks, err := client.playlistTracks(id)
	if err != nil || len(tracks) == 0 {
		ctx.Reply(T().SpotifyNotFound)
		return nil
	}
	if len(tracks) > 5 {
		tracks = tracks[:5]
	}
	ctx.Reply(fmt.Sprintf(T().SpotifyPlaylist, len(tracks)))
	for _, track := range tracks {
		if err := sendSpotifyTrack(ctx, track); err != nil {
			ctx.Reply(fmt.Sprintf(T().SpotifyFailed, err.Error()))
			return nil
		}
	}
	return nil
}
