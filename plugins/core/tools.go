package core

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

func EnsureTools() {
	if runtime.GOOS != "linux" {
		return
	}
	dir := filepath.Join(os.TempDir(), "auric-tools")
	_ = os.MkdirAll(dir, 0o755)
	_ = os.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	if runtime.GOARCH != "amd64" && runtime.GOARCH != "arm64" {
		return
	}
	if os.Getenv("TERMUX_VERSION") != "" || strings.Contains(os.Getenv("PREFIX"), "com.termux") {
		for _, name := range []string{"ffmpeg", "yt-dlp"} {
			if !toolWorks(name) {
				fmt.Printf("%s missing, run: pkg install %s\n", name, name)
			}
		}
		return
	}
	if !toolWorks("ffmpeg") || !toolWorks("ffprobe") {
		if err := downloadTool(dir, "ffmpeg", ffmpegURL()); err != nil {
			fmt.Println("ffmpeg download failed:", err)
		} else if !toolWorks("ffmpeg") || !toolWorks("ffprobe") {
			fmt.Println("ffmpeg download failed: downloaded ffmpeg does not run on this system")
		}
	}
	if !toolWorks("yt-dlp") {
		if err := downloadTool(dir, "yt-dlp", "https://github.com/yt-dlp/yt-dlp/releases/latest/download/"+ytDlpAsset()); err != nil {
			fmt.Println("yt-dlp download failed:", err)
		} else if !toolWorks("yt-dlp") {
			fmt.Println("yt-dlp download failed: downloaded yt-dlp does not run on this system")
		}
	}
}

func toolWorks(name string) bool {
	arg := "-version"
	if name == "yt-dlp" {
		arg = "--version"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, name, arg).Run() == nil
}

func ytDlpAsset() string {
	if runtime.GOARCH == "arm64" {
		return "yt-dlp_linux_aarch64"
	}
	return "yt-dlp_linux"
}

func ffmpegURL() string {
	return fmt.Sprintf("https://github.com/BtbN/FFmpeg-Builds/releases/download/latest/ffmpeg-master-latest-linux%s-gpl.tar.xz", archSuffix())
}

func archSuffix() string {
	if runtime.GOARCH == "arm64" {
		return "arm64"
	}
	return "64"
}

func downloadTool(dir, name, url string) error {
	client := &http.Client{Timeout: 5 * time.Minute}
	resp, err := client.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s", resp.Status)
	}
	if name == "yt-dlp" {
		target := filepath.Join(dir, name)
		tmp := target + ".tmp"
		file, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
		if err != nil {
			return err
		}
		_, err = io.Copy(file, resp.Body)
		file.Close()
		if err != nil {
			_ = os.Remove(tmp)
			return err
		}
		return os.Rename(tmp, target)
	}
	archive := filepath.Join(dir, "ffmpeg.tar.xz")
	file, err := os.Create(archive)
	if err != nil {
		return err
	}
	_, err = io.Copy(file, resp.Body)
	file.Close()
	if err != nil {
		_ = os.Remove(archive)
		return err
	}
	out, err := exec.Command("tar", "-xJf", archive, "-C", dir, "--strip-components=2", "--wildcards", "*/bin/ffmpeg", "*/bin/ffprobe").CombinedOutput()
	_ = os.Remove(archive)
	if err != nil {
		return fmt.Errorf("%s: %s", err, strings.TrimSpace(string(out)))
	}
	_ = os.Chmod(filepath.Join(dir, "ffmpeg"), 0o755)
	_ = os.Chmod(filepath.Join(dir, "ffprobe"), 0o755)
	return nil
}
