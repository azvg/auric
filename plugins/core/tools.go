package core

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"
)

func EnsureTools() {
	if runtime.GOOS != "linux" {
		return
	}
	dir := filepath.Join(os.TempDir(), "auric-tools")
	_ = os.MkdirAll(dir, 0o755)
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		downloadTool(dir, "ffmpeg", ffmpegURL())
		downloadTool(dir, "ffprobe", ffprobeURL())
	}
	if _, err := exec.LookPath("yt-dlp"); err != nil {
		downloadTool(dir, "yt-dlp", "https://github.com/yt-dlp/yt-dlp/releases/latest/download/"+ytDlpAsset())
	}
	_ = os.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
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

func ffprobeURL() string {
	return ffmpegURL()
}

func archSuffix() string {
	if runtime.GOARCH == "arm64" {
		return "arm64"
	}
	return "64"
}

func downloadTool(dir, name, url string) {
	target := filepath.Join(dir, name)
	if _, err := os.Stat(target); err == nil {
		return
	}
	client := &http.Client{Timeout: 5 * time.Minute}
	resp, err := client.Get(url)
	if err != nil {
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return
	}
	if name == "yt-dlp" {
		file, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
		if err != nil {
			return
		}
		defer file.Close()
		_, _ = io.Copy(file, resp.Body)
		return
	}
	archive := filepath.Join(dir, "ffmpeg.tar.xz")
	file, err := os.Create(archive)
	if err != nil {
		return
	}
	_, err = io.Copy(file, resp.Body)
	file.Close()
	if err != nil {
		return
	}
	_ = exec.Command("tar", "-xJf", archive, "-C", dir, "--strip-components=2", "--wildcards", "*/bin/ffmpeg", "*/bin/ffprobe").Run()
	_ = os.Remove(archive)
	_ = os.Chmod(filepath.Join(dir, "ffmpeg"), 0o755)
	_ = os.Chmod(filepath.Join(dir, "ffprobe"), 0o755)
}
