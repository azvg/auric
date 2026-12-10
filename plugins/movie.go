package plugins

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

func init() {
	Register(&Command{Pattern: "movie", Category: "search", Func: movieCmd})
}

var movieFields = []string{"Title", "Year", "Rated", "Released", "Runtime", "Genre", "Director", "Writer", "Actors", "Plot", "Language", "Country", "Awards", "Metascore", "imdbRating", "imdbVotes", "imdbID", "Type", "DVD", "BoxOffice", "Production", "Website"}

func formatMovieInfo(movie map[string]any) string {
	var sb strings.Builder
	for _, field := range movieFields {
		v, ok := movie[field]
		if !ok {
			continue
		}
		s, _ := v.(string)
		if s == "" || s == "N/A" {
			continue
		}
		fmt.Fprintf(&sb, "*%s :* %s\n", field, s)
	}
	return strings.TrimSpace(sb.String())
}

func movieCmd(ctx *Context) error {
	apiKey := os.Getenv("OMDB_API_KEY")
	if apiKey == "" {
		ctx.Reply(T().MovieNoKey)
		return nil
	}
	title := strings.TrimSpace(ctx.Text)
	if title == "" {
		ctx.Reply(T().MovieUsage)
		return nil
	}
	apiURL := "http://www.omdbapi.com/?apikey=" + url.QueryEscape(apiKey) + "&t=" + url.QueryEscape(title) + "&plot=full"
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Get(apiURL)
	if err != nil {
		ctx.Reply(fmt.Sprintf(T().MovieFailed, err.Error()))
		return nil
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		ctx.Reply(fmt.Sprintf(T().MovieFailed, err.Error()))
		return nil
	}
	var movie map[string]any
	if err := json.Unmarshal(body, &movie); err != nil {
		ctx.Reply(fmt.Sprintf(T().MovieFailed, err.Error()))
		return nil
	}
	if movie["Response"] != "True" {
		ctx.Reply(fmt.Sprintf(T().MovieNotFound, title))
		return nil
	}
	info := formatMovieInfo(movie)
	poster, _ := movie["Poster"].(string)
	if poster == "" || poster == "N/A" {
		ctx.Reply(info)
		return nil
	}
	posterResp, err := client.Get(poster)
	if err != nil {
		ctx.Reply(info)
		return nil
	}
	defer posterResp.Body.Close()
	posterBytes, err := io.ReadAll(io.LimitReader(posterResp.Body, 10*1024*1024))
	if err != nil || len(posterBytes) == 0 {
		ctx.Reply(info)
		return nil
	}
	if err := sendImageBytes(ctx, posterBytes, "image/jpeg", info); err != nil {
		ctx.Reply(info)
	}
	return nil
}
