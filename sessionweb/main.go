package main

import (
	"auric/store/sqlstore"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/skip2/go-qrcode"
	"go.mau.fi/whatsmeow"
	waWa6 "go.mau.fi/whatsmeow/proto/waWa6"
	waStore "go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/types/events"
	waLog "go.mau.fi/whatsmeow/util/log"
	"google.golang.org/protobuf/proto"
)

type pairSession struct {
	mu      sync.Mutex
	state   string
	code    string
	qr      string
	session string
	err     string
}

var sessions = map[string]*pairSession{}
var sessionsMu sync.Mutex

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, page)
	})
	http.HandleFunc("/pair", handlePair)
	http.HandleFunc("/status", handleStatus)
	fmt.Println("Auric session web on :" + port)
	http.ListenAndServe(":"+port, nil)
}

func handlePair(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Phone string `json:"phone"`
		QR    bool   `json:"qr"`
	}
	json.NewDecoder(r.Body).Decode(&req)
	req.Phone = strings.TrimSpace(strings.TrimPrefix(req.Phone, "+"))
	if !req.QR && req.Phone == "" {
		writeJSON(w, map[string]string{"error": "phone number required"})
		return
	}
	idBytes := make([]byte, 8)
	rand.Read(idBytes)
	id := hex.EncodeToString(idBytes)
	s := &pairSession{state: "starting"}
	sessionsMu.Lock()
	sessions[id] = s
	sessionsMu.Unlock()
	go runPairing(s, req.Phone, req.QR)
	writeJSON(w, map[string]string{"id": id})
}

func handleStatus(w http.ResponseWriter, r *http.Request) {
	sessionsMu.Lock()
	s := sessions[r.URL.Query().Get("id")]
	sessionsMu.Unlock()
	if s == nil {
		writeJSON(w, map[string]string{"error": "unknown session"})
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	writeJSON(w, map[string]string{
		"state":   s.state,
		"code":    s.code,
		"qr":      s.qr,
		"session": s.session,
		"error":   s.err,
	})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func (s *pairSession) set(state, code, qr, session, err string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if state != "" {
		s.state = state
	}
	if code != "" {
		s.code = code
	}
	if qr != "" {
		s.qr = qr
	}
	if session != "" {
		s.session = session
	}
	if err != "" {
		s.err = err
	}
}

func runPairing(s *pairSession, phone string, useQR bool) {
	ctx := context.Background()
	dir, err := os.MkdirTemp("", "auric-session-*")
	if err != nil {
		s.set("failed", "", "", "", err.Error())
		return
	}
	defer os.RemoveAll(dir)
	dbPath := filepath.Join(dir, "database.db")
	container, err := sqlstore.New(ctx, "sqlite", "file:"+dbPath+"?_pragma=journal_mode(DELETE)", waLog.Noop)
	if err != nil {
		s.set("failed", "", "", "", err.Error())
		return
	}
	device := container.NewDevice()
	waStore.BaseClientPayload.UserAgent.Platform = waWa6.ClientPayload_UserAgent_ANDROID.Enum()
	waStore.BaseClientPayload.UserAgent.OsVersion = proto.String("13")
	waStore.BaseClientPayload.UserAgent.OsBuildNumber = proto.String("13")
	waStore.BaseClientPayload.UserAgent.Device = proto.String("Android")
	client := whatsmeow.NewClient(device, waLog.Noop)
	loggedIn := make(chan struct{}, 1)
	client.AddEventHandler(func(evt any) {
		if _, ok := evt.(*events.Connected); ok && client.Store.ID != nil {
			select {
			case loggedIn <- struct{}{}:
			default:
			}
		}
	})
	var qrChan <-chan whatsmeow.QRChannelItem
	if useQR {
		qrChan, err = client.GetQRChannel(ctx)
		if err != nil {
			s.set("failed", "", "", "", err.Error())
			return
		}
	}
	if err := client.Connect(); err != nil {
		s.set("failed", "", "", "", err.Error())
		return
	}
	defer client.Disconnect()
	if useQR {
		s.set("waiting", "", "", "", "")
		go func() {
			for evt := range qrChan {
				if evt.Event == "code" {
					png, err := qrcode.Encode(evt.Code, qrcode.Medium, 320)
					if err == nil {
						s.set("", "", "data:image/png;base64,"+base64.StdEncoding.EncodeToString(png), "", "")
					}
				}
			}
		}()
	} else {
		time.Sleep(3 * time.Second)
		code, err := client.PairPhone(ctx, phone, true, whatsmeow.PairClientChrome, "Chrome (Linux)")
		if err != nil {
			s.set("failed", "", "", "", err.Error())
			return
		}
		s.set("waiting", code, "", "", "")
	}
	select {
	case <-loggedIn:
	case <-time.After(5 * time.Minute):
		s.set("failed", "", "", "", "timed out, try again")
		return
	}
	time.Sleep(2 * time.Second)
	client.Disconnect()
	container.DB().Close()
	data, err := os.ReadFile(dbPath)
	if err != nil {
		s.set("failed", "", "", "", err.Error())
		return
	}
	s.set("done", "", "", "AURIC~"+base64.StdEncoding.EncodeToString(data), "")
}

const page = `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Auric Session</title>
<style>
body{font-family:system-ui,sans-serif;background:#0b141a;color:#e9edef;display:flex;justify-content:center;padding:24px}
.card{background:#111b21;border-radius:16px;padding:28px;max-width:440px;width:100%}
h1{margin:0 0 4px;font-size:26px}
p{color:#8696a0;margin:0 0 20px}
input{width:100%;box-sizing:border-box;padding:14px;border-radius:10px;border:1px solid #2a3942;background:#202c33;color:#e9edef;font-size:16px;margin-bottom:12px}
button{width:100%;padding:14px;border:0;border-radius:10px;background:#00a884;color:#fff;font-size:16px;font-weight:600;cursor:pointer;margin-bottom:10px}
button.alt{background:#202c33;color:#e9edef}
#code{font-size:34px;letter-spacing:6px;text-align:center;font-weight:700;margin:18px 0}
#qr{display:block;margin:18px auto;max-width:280px;border-radius:12px}
#session{word-break:break-all;background:#202c33;border-radius:10px;padding:12px;font-size:12px;max-height:140px;overflow:auto}
#msg{color:#8696a0;text-align:center;margin-top:12px}
</style>
</head>
<body>
<div class="card">
<h1>Auric Session</h1>
<p>Link your WhatsApp and get a session ID for your bot.</p>
<input id="phone" placeholder="Phone number with country code" inputmode="numeric">
<button onclick="pair(false)">Get pairing code</button>
<button class="alt" onclick="pair(true)">Use QR code</button>
<div id="code"></div>
<img id="qr" style="display:none">
<div id="session" style="display:none"></div>
<button id="copy" style="display:none" onclick="copySession()">Copy session ID</button>
<div id="msg"></div>
</div>
<script>
let timer;
async function pair(qr){
  const phone=document.getElementById('phone').value.trim();
  if(!qr&&!phone){msg('Enter your phone number first');return}
  msg('Connecting...');
  const res=await fetch('/pair',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({phone,qr})});
  const data=await res.json();
  if(data.error){msg(data.error);return}
  clearInterval(timer);
  timer=setInterval(()=>status(data.id),2000);
  status(data.id);
}
async function status(id){
  const res=await fetch('/status?id='+id);
  const d=await res.json();
  if(d.code)document.getElementById('code').textContent=d.code;
  if(d.qr){const img=document.getElementById('qr');img.src=d.qr;img.style.display='block'}
  if(d.state==='waiting')msg('Open WhatsApp, Linked devices, link this device');
  if(d.state==='done'){
    clearInterval(timer);
    const box=document.getElementById('session');
    box.textContent=d.session;box.style.display='block';
    document.getElementById('copy').style.display='block';
    msg('Done. Put this session ID in your bot SESSION_ID setting.');
  }
  if(d.state==='failed'){clearInterval(timer);msg(d.error||'Failed, try again')}
}
function copySession(){navigator.clipboard.writeText(document.getElementById('session').textContent);msg('Copied')}
function msg(t){document.getElementById('msg').textContent=t}
</script>
</body>
</html>`
