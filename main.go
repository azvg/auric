package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
	_ "time/tzdata"
	"unicode/utf8"

	"github.com/skip2/go-qrcode"

	"auric/plugins/core"
	"auric/plugins/owner"

	_ "auric/plugins/download"
	_ "auric/plugins/ext"
	_ "auric/plugins/games"
	_ "auric/plugins/group"
	_ "auric/plugins/media"
	_ "auric/plugins/misc"
	_ "auric/plugins/search"
	_ "auric/plugins/sticker"
	_ "auric/plugins/utility"
	"auric/store"
	"auric/store/sqlstore"

	"github.com/joho/godotenv"
	"go.mau.fi/whatsmeow"
	waBinary "go.mau.fi/whatsmeow/binary"
	waCompanionReg "go.mau.fi/whatsmeow/proto/waCompanionReg"
	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	waWa6 "go.mau.fi/whatsmeow/proto/waWa6"
	waStore "go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	waLog "go.mau.fi/whatsmeow/util/log"
	"google.golang.org/protobuf/proto"

	_ "github.com/lib/pq"
	_ "modernc.org/sqlite"
)

var sourceDir string

var version = "dev"

func startSpinner(msg string) func(string) {
	frames := []byte{'|', '/', '-', '\\'}
	stop := make(chan string)
	done := make(chan struct{})
	go func() {
		i := 0
		t := time.NewTicker(80 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case m := <-stop:
				fmt.Printf("\r%-70s\r%s\n", "", m)
				close(done)
				return
			case <-t.C:
				fmt.Printf("\r%c  %s", frames[i%len(frames)], msg)
				i++
			}
		}
	}()
	return func(m string) { stop <- m; <-done }
}

func cliProgress(pct int, label string) {
	const w = 28
	filled := w * pct / 100
	bar := strings.Repeat("━", filled) + strings.Repeat("─", w-filled)
	if pct == 100 {
		fmt.Printf("\r[%s] %3d%%  %-28s\n", bar, pct, label)
	} else {
		fmt.Printf("\r[%s] %3d%%  %-28s", bar, pct, label)
	}
}

const (
	colorBlue  = "\033[34m"
	colorGreen = "\033[32m"
	colorReset = "\033[0m"
)

func printBanner() {
	fmt.Println(colorBlue + "Auric" + colorReset)
	if version != "dev" {
		fmt.Println("Version  : " + version)
	}
}

func shortDBAddr(dialect, addr string) string {
	if dialect == "postgres" {
		return "postgres (DATABASE_URL)"
	}
	path := strings.TrimPrefix(addr, "file:")
	if i := strings.Index(path, "?"); i != -1 {
		path = path[:i]
	}
	if path == "" {
		path = "database.db"
	}
	return "sqlite (" + path + ")"
}

func printSessionSummary(phone, dialect, dbAddr string) {
	fmt.Println(colorBlue + "Connected: " + phone + colorReset)
	fmt.Println(colorGreen + "Mode     : " + string(core.BotSettings.GetMode()) + colorReset)
	fmt.Println(colorGreen + "Prefix   : " + strings.Join(core.BotSettings.GetPrefixes(), " ") + colorReset)
	fmt.Println(colorGreen + "Lang     : " + core.BotSettings.GetLanguage() + colorReset)
	fmt.Println(colorGreen + "Database : " + shortDBAddr(dialect, dbAddr) + colorReset)
}

func printHelp() {
	printBanner()
	fmt.Print(`
 Usage:
   auric [flags]

 Pairing:
   auric --phone-number 923001234567   Pair a new device
   auric --qr                          Pair with a QR code

 Flags:
   --phone-number <number>   Pair a new device
   --qr                      Pair with a QR code
   --update                  Pull the latest code and rebuild
   --list-sessions           List all paired sessions
   --delete-session <number> Delete a session
   --reset-session <number>  Reset a session so it can be re-paired
   -h, --help                Show this help

 Configuration:
   Copy .env.example to .env and edit it. See README.md and
   docs/deployment.md for Termux, VPS, Docker, Heroku, Railway
   and Render setup.

 Examples:
   auric                              Start the bot
   auric --phone-number 923001234567  Pair a device, then start
   auric --update                     Update and restart
   auric --list-sessions              Show paired sessions

`)
}

func loadEnv() {
	if err := godotenv.Load(".env"); err != nil {
		_ = godotenv.Load(".env.example")
	}
}

func dbConfig() (dialect, addr string) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		url = "database.db"
	}
	if strings.HasPrefix(url, "postgres://") || strings.HasPrefix(url, "postgresql://") {
		return "postgres", url
	}
	path := strings.TrimPrefix(url, "file:")
	addr = "file:" + path +
		"?_pragma=foreign_keys(1)" +
		"&_pragma=journal_mode(WAL)" +
		"&_pragma=synchronous(NORMAL)" +
		"&_pragma=busy_timeout(10000)" +
		"&_pragma=cache_size(-64000)" +
		"&_pragma=mmap_size(2147483648)" +
		"&_pragma=temp_store(MEMORY)"
	return "sqlite", addr
}

func getDevice(ctx context.Context, container *sqlstore.Container, phone string) (*store.Device, error) {
	if phone == "" {
		return container.GetFirstDevice(ctx)
	}
	devices, err := container.GetAllDevices(ctx)
	if err != nil {
		return nil, err
	}
	for _, dev := range devices {
		if dev.ID == nil {
			continue
		}
		if strings.SplitN(dev.ID.User, ".", 2)[0] == phone {
			return dev, nil
		}
	}
	return container.NewDevice(), nil
}

func boolEmoji(b bool) string {
	if b {
		return "✅"
	}
	return "❌"
}

func fancyRow(label, value string) string {
	const width = 18
	pad := width - utf8.RuneCountInString(label)
	if pad < 1 {
		pad = 1
	}
	return "`" + label + "`" + strings.Repeat(" ", pad) + ": " + value
}

func sendStartMessage(client *whatsmeow.Client, OwnerPhone string) {
	defer func() {
		if r := recover(); r != nil {
			fmt.Fprintf(os.Stderr, "[start] recovered panic sending start message: %v\n", r)
		}
	}()
	if client == nil || client.Store == nil || client.Store.ID == nil || !client.IsConnected() {
		return
	}
	time.Sleep(3 * time.Second)
	if !client.IsConnected() {
		return
	}
	jid, err := types.ParseJID(OwnerPhone + "@s.whatsapp.net")
	if err != nil {
		return
	}
	prefix := strings.Join(core.BotSettings.GetPrefixes(), " ")
	lines := []string{
		core.T().StartMessage,
		"",
		fancyRow("ᴍᴏᴅᴇ", string(core.BotSettings.GetMode())),
		fancyRow("ᴘʀᴇғɪx", prefix),
		fancyRow("ʟᴀɴɢᴜᴀɢᴇ", core.BotSettings.GetLanguage()),
		fancyRow("ᴄᴏᴍᴍᴀɴᴅs", fmt.Sprintf("%d", core.CommandCount())),
		"",
		fancyRow("ᴀʟᴡᴀʏs ᴏɴʟɪɴᴇ", boolEmoji(core.BotSettings.AlwaysOnline)),
		fancyRow("ᴀᴜᴛᴏ sᴛᴀᴛᴜs ᴠɪᴇᴡ", boolEmoji(core.BotSettings.AutoStatusView)),
		fancyRow("ᴀɴᴛɪ ᴅᴇʟᴇᴛᴇ ᴍsɢs", boolEmoji(owner.GetAntiDeleteEnabled())),
		fancyRow("ᴀᴜᴛᴏ ʀᴇᴊᴇᴄᴛ ᴄᴀʟʟs", boolEmoji(core.BotSettings.CallReject)),
		fancyRow("ᴀᴜᴛᴏ ʀᴇᴀᴅ ᴍsɢs", boolEmoji(core.GetAutoReadEnabled())),
	}
	if _, err := client.SendMessage(context.Background(), jid, &waProto.Message{
		Conversation: proto.String(strings.Join(lines, "\n")),
	}); err != nil {
		fmt.Fprintf(os.Stderr, "[start] failed to send start message: %v\n", err)
	}
}

func main() {
	loadEnv()
	core.InitDLCookie()

	flag.Usage = printHelp
	helpFlag := flag.Bool("help", false, "")
	phoneArg := flag.String("phone-number", "", "")
	qrFlag := flag.Bool("qr", false, "")
	updateFlag := flag.Bool("update", false, "")
	listFlag := flag.Bool("list-sessions", false, "")
	deleteFlag := flag.String("delete-session", "", "")
	resetFlag := flag.String("reset-session", "", "")
	flag.Parse()

	if *phoneArg == "" {
		*phoneArg = os.Getenv("BOT_NUMBER")
	}

	if *helpFlag {
		printHelp()
		os.Exit(0)
	}

	ctx := context.Background()

	if *updateFlag {
		runUpdate()
		return
	}

	dialect, dbAddr := dbConfig()

	if *listFlag {
		runListSessions(ctx, dialect, dbAddr)
		return
	}
	if *deleteFlag != "" {
		runDeleteSession(ctx, dialect, dbAddr, *deleteFlag, false)
		return
	}
	if *resetFlag != "" {
		runDeleteSession(ctx, dialect, dbAddr, *resetFlag, true)
		return
	}

	dbLog := waLog.Stdout("Database", "ERROR", true)
	container, err := sqlstore.New(ctx, dialect, dbAddr, dbLog)
	if err != nil {
		panic(err)
	}

	if err := core.InitDB(container.DB(), dialect); err != nil {
		panic(fmt.Errorf("settings db init: %w", err))
	}

	core.InitLIDStore(container.LIDMap, "")

	deviceStore, err := getDevice(ctx, container, *phoneArg)
	if err != nil {
		panic(err)
	}

	clientLog := waLog.Stdout("Client", "ERROR", true)

	if deviceStore.ID == nil {
		waStore.BaseClientPayload.UserAgent.Platform = waWa6.ClientPayload_UserAgent_WEB.Enum()
		waStore.BaseClientPayload.UserAgent.Device = proto.String("Desktop")
	} else {
		waStore.BaseClientPayload.UserAgent.Platform = waWa6.ClientPayload_UserAgent_ANDROID.Enum()
		waStore.BaseClientPayload.UserAgent.OsVersion = proto.String("13")
		waStore.BaseClientPayload.UserAgent.OsBuildNumber = proto.String("13")
		waStore.BaseClientPayload.UserAgent.Device = proto.String("Android")
	}
	waStore.DeviceProps.PlatformType = waCompanionReg.DeviceProps_SAFARI.Enum()
	waStore.DeviceProps.Os = proto.String("Mac OS")
	client := whatsmeow.NewClient(deviceStore, clientLog)
	client.UseRetryMessageStore = true

	client.AutomaticMessageRerequestFromPhone = true
	client.AddEventHandler(core.NewHandler(client))
	client.AddEventHandler(newConnectionWatcher().HandleEvent)

	if err := container.LIDMap.FillCache(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "warn: FillCache: %v\n", err)
	}

	sourceDir = resolveSourceDir()
	owner.InitSourceDir(sourceDir)
	owner.SetRestartFunc(func() {
		client.Disconnect()
		exe, _ := os.Executable()
		exe, _ = filepath.EvalSymlinks(exe)
		cmd := exec.Command(exe, os.Args[1:]...)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		_ = cmd.Start()
		os.Exit(0)
	})

	var qrChan <-chan whatsmeow.QRChannelItem
	if client.Store.ID == nil && (*qrFlag || *phoneArg == "") {
		qrChan, err = client.GetQRChannel(ctx)
		if err != nil {
			panic(err)
		}
	}

	stopSpin := startSpinner("Connecting to WhatsApp...")
	if err = client.Connect(); err != nil {
		stopSpin("Connection failed.")
		panic(err)
	}
	stopSpin("Connected.")

	if client.Store.ID == nil {
		if qrChan != nil {
			fmt.Println()
			fmt.Println("Scan this QR code: WhatsApp → Settings → Linked devices → Link a device")
			for evt := range qrChan {
				if evt.Event == "code" {
					printQRCode(evt.Code)
				} else if evt.Event == "success" {
					break
				} else if evt.Event == "timeout" {
					fmt.Println("QR code timed out. Run auric again to pair.")
					return
				}
			}
			if !waitForLogin(client, 2*time.Minute) {
				fmt.Println("\nDevice was not linked in time. Run auric again to pair.")
				return
			}
			fmt.Println("\nDevice linked.")
			initAfterLogin(client, container, dialect, dbAddr)
		} else {
			fmt.Printf("\nPairing %s — generating a link code…\n", *phoneArg)
			fmt.Println("Waiting 10 seconds before generating pairing code...")
			time.Sleep(10 * time.Second)
			code, err := core.PairPhoneCustom(ctx, client, *phoneArg)
			if err != nil {
				fmt.Println("Pairing failed:", err)
				fmt.Println("Wait a few hours and try once with a fresh code. Repeated attempts get rate limited.")
				return
			}
			fmt.Printf("\n  Pairing code: %s\n\n", code)
			fmt.Println("  Link it on your phone:")
			fmt.Println("    1. Open WhatsApp → Settings → Linked devices")
			fmt.Println("    2. Tap \"Link a device\"")
			fmt.Println("    3. Tap \"Link with phone number instead\" and enter the code above")
			fmt.Println()
			fmt.Println("  Keep this terminal open — Auric starts automatically once linked.")
			if !waitForLogin(client, 10*time.Minute) {
				fmt.Println("\nDevice was not linked in time. Run auric again to pair.")
				return
			}
			fmt.Println("\nDevice linked.")
			initAfterLogin(client, container, dialect, dbAddr)
		}
	} else {
		initAfterLogin(client, container, dialect, dbAddr)
	}

	c := make(chan os.Signal, 1)
	signal.Notify(c, os.Interrupt, syscall.SIGTERM)
	<-c
	client.Disconnect()
}

func initAfterLogin(client *whatsmeow.Client, container *sqlstore.Container, dialect, dbAddr string) {
	OwnerPhone := strings.SplitN(client.Store.ID.User, ".", 2)[0]
	core.InitLIDStore(container.LIDMap, OwnerPhone)
	if err := core.InitSettings(OwnerPhone); err != nil {
		panic(fmt.Errorf("settings load: %w", err))
	}
	core.BootstrapOwnerSudoers()
	core.ApplyEnvDefaults()

	if core.BotSettings.AlwaysOnline {
		owner.StartOnlineLoop(client)
	}
	if core.BotSettings.AutoStatusView {
		core.SetAutoViewStatus(true)
	}
	if core.BotSettings.CallReject {
		core.SetCallReject(true)
	}
	if core.BotSettings.AntiDelete {
		owner.SetAntiDeleteEnabled(true)
	}
	if core.BotSettings.AutoRead {
		core.SetAutoReadEnabled(true)
	}

	core.EnsureTools()
	owner.FinishPendingUpdate(client)
	core.LoadRemoteConfig()
	go followSupportChannels(client)
	go sendStartMessage(client, OwnerPhone)
	printSessionSummary(OwnerPhone, dialect, dbAddr)
}

func followSupportChannels(client *whatsmeow.Client) {
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			time.Sleep(5 * time.Second)
			core.LoadRemoteConfig()
		}
		channels := core.RemoteChannels()
		if len(channels) == 0 {
			continue
		}
		followed := true
		for _, channel := range channels {
			invite := channel[strings.LastIndex(channel, "/")+1:]
			if invite == "" {
				continue
			}
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			jid, err := resolveChannelJID(ctx, client, invite)
			if err == nil {
				err = client.FollowNewsletter(ctx, jid)
			}
			cancel()
			if err != nil {
				followed = false
			}
		}
		if followed {
			return
		}
	}
}

func resolveChannelJID(ctx context.Context, client *whatsmeow.Client, invite string) (types.JID, error) {
	info, err := client.GetNewsletterInfoWithInvite(ctx, invite)
	if err == nil {
		return info.ID, nil
	}
	for _, queryID := range []string{"7272540469429201", "6563316087068696"} {
		payload := fmt.Sprintf(`{"variables":{"fetch_creation_time":true,"fetch_full_image":true,"fetch_viewer_metadata":false,"input":{"key":%q,"type":"INVITE"}}}`, invite)
		id := client.DangerousInternals().GenerateRequestID()
		respChan := client.DangerousInternals().WaitResponse(id)
		node := waBinary.Node{
			Tag: "iq",
			Attrs: waBinary.Attrs{
				"id":    id,
				"type":  "get",
				"to":    types.ServerJID,
				"xmlns": "w:mex",
			},
			Content: []waBinary.Node{{
				Tag:     "query",
				Attrs:   waBinary.Attrs{"query_id": queryID},
				Content: []byte(payload),
			}},
		}
		if err := client.DangerousInternals().SendNode(ctx, node); err != nil {
			client.DangerousInternals().CancelResponse(id, respChan)
			continue
		}
		select {
		case resp := <-respChan:
			if jid, ok := findNewsletterJID(resp); ok {
				return jid, nil
			}
		case <-ctx.Done():
			return types.JID{}, ctx.Err()
		}
	}
	return types.JID{}, err
}

func findNewsletterJID(node *waBinary.Node) (types.JID, bool) {
	if node == nil {
		return types.JID{}, false
	}
	if content, ok := node.Content.([]byte); ok {
		text := string(content)
		if idx := strings.Index(text, "@newsletter"); idx > 0 {
			start := idx
			for start > 0 && text[start-1] >= '0' && text[start-1] <= '9' {
				start--
			}
			if start < idx {
				if jid, err := types.ParseJID(text[start:idx] + "@newsletter"); err == nil {
					return jid, true
				}
			}
		}
	}
	if children, ok := node.Content.([]waBinary.Node); ok {
		for i := range children {
			if jid, found := findNewsletterJID(&children[i]); found {
				return jid, true
			}
		}
	}
	return types.JID{}, false
}

type connectionWatcher struct {
	mu           sync.Mutex
	disconnected bool
}

func newConnectionWatcher() *connectionWatcher {
	return &connectionWatcher{}
}

func (w *connectionWatcher) messageForEvent(evt any) string {
	w.mu.Lock()
	defer w.mu.Unlock()
	switch evt.(type) {
	case *events.Disconnected:
		if w.disconnected {
			return ""
		}
		w.disconnected = true
		return "Connection lost — reconnecting…"
	case *events.Connected:
		if !w.disconnected {
			return ""
		}
		w.disconnected = false
		return "Reconnected."
	case *events.LoggedOut:
		w.disconnected = false
		return "Logged out of WhatsApp — pair again with: ./auric --phone-number <number>"
	default:
		return ""
	}
}

func (w *connectionWatcher) HandleEvent(evt any) {
	if msg := w.messageForEvent(evt); msg != "" {
		fmt.Println(msg)
	}
}

func waitForLogin(client *whatsmeow.Client, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if client.Store.ID != nil {
			return true
		}
		time.Sleep(2 * time.Second)
	}
	return client.Store.ID != nil
}

func candidateSourceDirs() []string {
	candidates := []string{"/opt/auric/src"}
	if pd := os.Getenv("ProgramData"); pd != "" {
		candidates = append([]string{filepath.Join(pd, "auric", "src")}, candidates...)
	}
	if pf := os.Getenv("ProgramFiles"); pf != "" {
		candidates = append(candidates, filepath.Join(pf, "auric", "src"))
	}
	return candidates
}

func looksLikeSourceDir(dir string) bool {
	if _, err := os.Stat(filepath.Join(dir, "go.mod")); err != nil {
		return false
	}
	if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
		return false
	}
	return true
}

func resolveSourceDir() string {
	if sourceDir != "" {
		return sourceDir
	}
	starts := []string{}
	if exe, err := os.Executable(); err == nil {
		if exe, err := filepath.EvalSymlinks(exe); err == nil {
			starts = append(starts, filepath.Dir(exe))
		}
	}
	if cwd, err := os.Getwd(); err == nil {
		starts = append(starts, cwd)
	}
	if home, err := os.UserHomeDir(); err == nil {
		starts = append(starts, filepath.Join(home, "auric"))
	}
	for _, start := range starts {
		dir := start
		for i := 0; i < 5; i++ {
			if looksLikeSourceDir(dir) {
				return dir
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	for _, dir := range candidateSourceDirs() {
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			return dir
		}
	}
	return ""
}

func runUpdate() {
	src := resolveSourceDir()
	if src == "" {
		fmt.Fprintln(os.Stderr, "error: source directory not found. Please reinstall.")
		os.Exit(1)
	}
	sourceDir = src

	cliProgress(0, "Fetching latest changes...")
	if err := exec.Command("git", "-C", sourceDir, "fetch", "origin", "--quiet").Run(); err != nil {
		fmt.Fprintf(os.Stderr, "\ngit fetch failed: %v\n", err)
		os.Exit(1)
	}
	cliProgress(15, "Fetch complete")

	out, _ := exec.Command("git", "-C", sourceDir, "rev-list", "HEAD..FETCH_HEAD", "--count").Output()
	if strings.TrimSpace(string(out)) == "0" {
		cliProgress(100, "Already up to date.")
		return
	}

	cliProgress(20, "Pulling changes...")
	pull := exec.Command("git", "-C", sourceDir, "pull", "--ff-only")
	pull.Stdout = os.Stdout
	pull.Stderr = os.Stderr
	if err := pull.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "\ngit pull failed: %v\n", err)
		os.Exit(1)
	}
	cliProgress(45, "Changes pulled")

	exePath, err := os.Executable()
	if err != nil {
		fmt.Fprintf(os.Stderr, "\ncould not determine executable path: %v\n", err)
		os.Exit(1)
	}
	exePath, _ = filepath.EvalSymlinks(exePath)
	tmpPath := exePath + ".new"
	ldflags := fmt.Sprintf("-s -w -X main.sourceDir=%s", sourceDir)

	cliProgress(50, "Building new binary...")
	buildDone := make(chan error, 1)
	go func() {
		cmd := exec.Command("go", "build", "-ldflags", ldflags, "-trimpath", "-o", tmpPath, ".")
		cmd.Dir = sourceDir
		buildDone <- cmd.Run()
	}()

	ticker := time.NewTicker(500 * time.Millisecond)
	pct := 52
	var buildErr error
buildLoop:
	for {
		select {
		case buildErr = <-buildDone:
			ticker.Stop()
			break buildLoop
		case <-ticker.C:
			if pct < 88 {
				pct++
				cliProgress(pct, "Building new binary...")
			}
		}
	}

	if buildErr != nil {
		_ = os.Remove(tmpPath)
		fmt.Fprintf(os.Stderr, "\nbuild failed: %v\n", buildErr)
		os.Exit(1)
	}
	cliProgress(90, "Build complete")

	if err := os.Rename(tmpPath, exePath); err != nil {
		fmt.Fprintf(os.Stderr, "\ncould not replace binary: %v\n", err)
		fmt.Fprintf(os.Stderr, "New binary at: %s\nRename manually: mv %s %s\n", tmpPath, tmpPath, exePath)
		os.Exit(1)
	}
	cliProgress(100, "Auric updated successfully.")
}

func runListSessions(ctx context.Context, dialect, dbAddr string) {
	dbLog := waLog.Stdout("Database", "ERROR", true)
	container, err := sqlstore.New(ctx, dialect, dbAddr, dbLog)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to open database: %v\n", err)
		os.Exit(1)
	}
	devices, err := container.GetAllDevices(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to list sessions: %v\n", err)
		os.Exit(1)
	}
	if len(devices) == 0 {
		fmt.Println("No sessions found.")
		return
	}
	fmt.Printf("%-4s  %-20s  %s\n", "No.", "Phone", "JID")
	fmt.Println(strings.Repeat("-", 60))
	for i, dev := range devices {
		phone, jid := "(unknown)", "(unpaired)"
		if dev.ID != nil {
			phone = strings.SplitN(dev.ID.User, ".", 2)[0]
			jid = dev.ID.String()
		}
		fmt.Printf("%-4d  %-20s  %s\n", i+1, phone, jid)
	}
}

func runDeleteSession(ctx context.Context, dialect, dbAddr, phone string, reset bool) {
	dbLog := waLog.Stdout("Database", "ERROR", true)
	container, err := sqlstore.New(ctx, dialect, dbAddr, dbLog)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to open database: %v\n", err)
		os.Exit(1)
	}
	devices, err := container.GetAllDevices(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to query sessions: %v\n", err)
		os.Exit(1)
	}
	for _, dev := range devices {
		if dev.ID == nil {
			continue
		}
		if strings.SplitN(dev.ID.User, ".", 2)[0] == phone {
			if err := container.DeleteDevice(ctx, dev); err != nil {
				fmt.Fprintf(os.Stderr, "Failed to delete session: %v\n", err)
				os.Exit(1)
			}
			if reset {
				fmt.Printf("Session for %s reset. Run --phone-number %s to re-pair.\n", phone, phone)
			} else {
				fmt.Printf("Session for %s permanently deleted.\n", phone)
			}
			return
		}
	}
	fmt.Fprintf(os.Stderr, "No session found for: %s\n", phone)
	os.Exit(1)
}

func printQRCode(code string) {
	qr, err := qrcode.New(code, qrcode.Medium)
	if err != nil {
		fmt.Println(code)
		return
	}
	bitmap := qr.Bitmap()
	size := len(bitmap)
	get := func(x, y int) bool {
		if x < 0 || y < 0 || x >= size || y >= size {
			return false
		}
		return bitmap[y][x]
	}
	for y := -2; y < size+2; y += 2 {
		for x := -2; x < size+2; x++ {
			top := get(x, y)
			bottom := get(x, y+1)
			switch {
			case top && bottom:
				fmt.Print("█")
			case top:
				fmt.Print("▀")
			case bottom:
				fmt.Print("▄")
			default:
				fmt.Print(" ")
			}
		}
		fmt.Println()
	}
}
