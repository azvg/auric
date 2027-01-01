package core

import (
	"database/sql"
	"encoding/json"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

var AutoViewStatus atomic.Bool

var StatusViewEmojis = []string{"❤️", "🪻", "🤍", "🎐", "🌸", "💫"}

type Mode string

const (
	ModePublic  Mode = "public"
	ModePrivate Mode = "private"
)

type Settings struct {
	mu             sync.RWMutex
	Prefixes       []string
	Sudoers        []string
	BannedUsers    []string
	Mode           Mode
	Language       string
	DisabledCmds   []string
	GCDisabled     bool
	AlwaysOnline   bool
	AutoStatusView bool
	CallReject     bool
	AntiDelete     bool
	AntiDeleteJID  string
	AntiEditDest   string
	AntiEditScope  string
	AutoRead       bool
}

var BotSettings = &Settings{
	Prefixes: []string{"."},
	Sudoers:  []string{},
	Mode:     ModePrivate,
	Language: "en",
}

type dbWrapper struct {
	db      *sql.DB
	dialect string
}

func (w *dbWrapper) translate(query string) string {
	if w.dialect != "postgres" {
		return query
	}
	query = strings.ReplaceAll(query, "BLOB", "BYTEA")
	query = strings.ReplaceAll(query, "INTEGER PRIMARY KEY AUTOINCREMENT", "SERIAL PRIMARY KEY")
	var sb strings.Builder
	n := 0
	for _, r := range query {
		if r == '?' {
			n++
			sb.WriteString("$")
			sb.WriteString(strconv.Itoa(n))
		} else {
			sb.WriteRune(r)
		}
	}
	return sb.String()
}

func (w *dbWrapper) Exec(query string, args ...any) (sql.Result, error) {
	return w.db.Exec(w.translate(query), args...)
}

func (w *dbWrapper) Query(query string, args ...any) (*sql.Rows, error) {
	return w.db.Query(w.translate(query), args...)
}

func (w *dbWrapper) QueryRow(query string, args ...any) *sql.Row {
	return w.db.QueryRow(w.translate(query), args...)
}

func (w *dbWrapper) Begin() (*txWrapper, error) {
	tx, err := w.db.Begin()
	if err != nil {
		return nil, err
	}
	return &txWrapper{tx: tx, dialect: w.dialect}, nil
}

type txWrapper struct {
	tx      *sql.Tx
	dialect string
}

func (t *txWrapper) translate(query string) string {
	if t.dialect != "postgres" {
		return query
	}
	query = strings.ReplaceAll(query, "BLOB", "BYTEA")
	query = strings.ReplaceAll(query, "INTEGER PRIMARY KEY AUTOINCREMENT", "SERIAL PRIMARY KEY")
	var sb strings.Builder
	n := 0
	for _, r := range query {
		if r == '?' {
			n++
			sb.WriteString("$")
			sb.WriteString(strconv.Itoa(n))
		} else {
			sb.WriteRune(r)
		}
	}
	return sb.String()
}

func (t *txWrapper) Exec(query string, args ...any) (sql.Result, error) {
	return t.tx.Exec(t.translate(query), args...)
}

func (t *txWrapper) Commit() error {
	return t.tx.Commit()
}

func (t *txWrapper) Rollback() error {
	return t.tx.Rollback()
}

var SettingsDB *dbWrapper
var settingsUser string
var loadedSettingKeys = map[string]bool{}

var saveMu sync.Mutex

func InitDB(db *sql.DB, dialect string) error {
	SettingsDB = &dbWrapper{db: db, dialect: dialect}
	_, err := SettingsDB.Exec(`CREATE TABLE IF NOT EXISTS bot_settings (
		owner TEXT NOT NULL,
		key   TEXT NOT NULL,
		value TEXT NOT NULL,
		PRIMARY KEY (owner, key)
	)`)
	if err != nil {
		return err
	}
	return initModTables()
}

func InitSettings(user string) error {
	settingsUser = user
	if err := LoadSettings(); err != nil {
		return err
	}

	if BotSettings.GetAntiDelete() {
		if jid := BotSettings.GetAntiDeleteJID(); jid != "" {
			SetAntiDeleteState(true, jid)
		}
	}

	return SaveSettings()
}

func LoadSettings() error {
	if settingsUser == "" {
		return nil
	}
	rows, err := SettingsDB.Query(
		`SELECT key, value FROM bot_settings WHERE owner = ?`, settingsUser)
	if err != nil {
		return err
	}
	defer rows.Close()

	BotSettings.mu.Lock()
	defer BotSettings.mu.Unlock()

	for rows.Next() {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			return err
		}
		loadedSettingKeys[key] = true
		switch key {
		case "prefixes":
			var p []string
			if json.Unmarshal([]byte(value), &p) == nil {
				BotSettings.Prefixes = p
			}
		case "sudoers":
			var s []string
			if json.Unmarshal([]byte(value), &s) == nil {
				BotSettings.Sudoers = s
			}
		case "mode":
			BotSettings.Mode = Mode(value)
		case "language":
			BotSettings.Language = value
		case "banned_users":
			var b []string
			if json.Unmarshal([]byte(value), &b) == nil {
				BotSettings.BannedUsers = b
			}
		case "disabled_cmds":
			var d []string
			if json.Unmarshal([]byte(value), &d) == nil {
				BotSettings.DisabledCmds = d
			}
		case "gc_disabled":
			BotSettings.GCDisabled = value == "true"
		case "always_online":
			BotSettings.AlwaysOnline = value == "true"
		case "auto_status_view":
			BotSettings.AutoStatusView = value == "true"
		case "call_reject":
			BotSettings.CallReject = value == "true"
		case "anti_delete":
			BotSettings.AntiDelete = value == "true"
		case "anti_delete_jid":
			BotSettings.AntiDeleteJID = value
		case "anti_edit_dest":
			BotSettings.AntiEditDest = value
		case "anti_edit_scope":
			BotSettings.AntiEditScope = value
		case "auto_read":
			BotSettings.AutoRead = value == "true"
		}
	}
	return rows.Err()
}

func SaveSettings() error {
	if settingsUser == "" {
		return nil
	}

	saveMu.Lock()
	defer saveMu.Unlock()

	BotSettings.mu.RLock()
	prefixes := BotSettings.Prefixes
	sudoers := BotSettings.Sudoers
	bannedUsers := BotSettings.BannedUsers
	mode := BotSettings.Mode
	language := BotSettings.Language
	disabledCmds := BotSettings.DisabledCmds
	gcDisabled := BotSettings.GCDisabled
	alwaysOnline := BotSettings.AlwaysOnline
	autoStatusView := BotSettings.AutoStatusView
	callReject := BotSettings.CallReject
	antiDelete := BotSettings.AntiDelete
	antiDeleteJID := BotSettings.AntiDeleteJID
	antiEditDest := BotSettings.AntiEditDest
	antiEditScope := BotSettings.AntiEditScope
	autoRead := BotSettings.AutoRead
	BotSettings.mu.RUnlock()

	pData, _ := json.Marshal(prefixes)
	sData, _ := json.Marshal(sudoers)
	bData, _ := json.Marshal(bannedUsers)
	dData, _ := json.Marshal(disabledCmds)
	gcStr := "false"
	if gcDisabled {
		gcStr = "true"
	}
	onlineStr := "false"
	if alwaysOnline {
		onlineStr = "true"
	}
	statusStr := "false"
	if autoStatusView {
		statusStr = "true"
	}
	callStr := "false"
	if callReject {
		callStr = "true"
	}
	antiDelStr := "false"
	if antiDelete {
		antiDelStr = "true"
	}
	autoReadStr := "false"
	if autoRead {
		autoReadStr = "true"
	}

	upsert := `INSERT INTO bot_settings (owner, key, value) VALUES (?, ?, ?)
		ON CONFLICT(owner, key) DO UPDATE SET value = excluded.value`

	tx, err := SettingsDB.Begin()
	if err != nil {
		return err
	}
	for _, row := range [][2]string{
		{"prefixes", string(pData)},
		{"sudoers", string(sData)},
		{"banned_users", string(bData)},
		{"mode", string(mode)},
		{"language", language},
		{"disabled_cmds", string(dData)},
		{"gc_disabled", gcStr},
		{"always_online", onlineStr},
		{"auto_status_view", statusStr},
		{"call_reject", callStr},
		{"anti_delete", antiDelStr},
		{"anti_delete_jid", antiDeleteJID},
		{"anti_edit_dest", antiEditDest},
		{"anti_edit_scope", antiEditScope},
		{"auto_read", autoReadStr},
	} {
		if _, err = tx.Exec(upsert, settingsUser, row[0], row[1]); err != nil {
			tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}

func (s *Settings) IsSudo(phone string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, p := range s.Sudoers {
		if p == phone {
			return true
		}
	}
	return false
}

func (s *Settings) GetPrefixes() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]string, len(s.Prefixes))
	copy(result, s.Prefixes)
	return result
}

func (s *Settings) GetMode() Mode {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.Mode
}

func (s *Settings) SetPrefixes(raw string) {
	parts := strings.Fields(raw)
	for i, p := range parts {
		if strings.ToLower(p) == "empty" {
			parts[i] = ""
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Prefixes = parts
}

func (s *Settings) AddSudo(phone string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, p := range s.Sudoers {
		if p == phone {
			return
		}
	}
	s.Sudoers = append(s.Sudoers, phone)
}

func (s *Settings) RemoveSudo(phone string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, p := range s.Sudoers {
		if p == phone {
			s.Sudoers = append(s.Sudoers[:i], s.Sudoers[i+1:]...)
			return true
		}
	}
	return false
}

func (s *Settings) SetMode(m Mode) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Mode = m
}

func (s *Settings) GetLanguage() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.Language == "" {
		return "en"
	}
	return s.Language
}

func (s *Settings) SetLanguage(lang string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Language = lang
	go SaveSettings()
}

func (s *Settings) DisableCmd(name string) {
	name = strings.ToLower(name)
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, d := range s.DisabledCmds {
		if d == name {
			return
		}
	}
	s.DisabledCmds = append(s.DisabledCmds, name)
}

func (s *Settings) EnableCmd(name string) bool {
	name = strings.ToLower(name)
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, d := range s.DisabledCmds {
		if d == name {
			s.DisabledCmds = append(s.DisabledCmds[:i], s.DisabledCmds[i+1:]...)
			return true
		}
	}
	return false
}

func (s *Settings) IsCmdDisabled(name string) bool {
	name = strings.ToLower(name)
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, d := range s.DisabledCmds {
		if d == name {
			return true
		}
	}
	return false
}

func (s *Settings) SetGCDisabled(v bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.GCDisabled = v
}

func (s *Settings) IsGCDisabled() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.GCDisabled
}

func (s *Settings) BanUser(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if slices.Contains(s.BannedUsers, id) {
		return
	}
	s.BannedUsers = append(s.BannedUsers, id)
}

func (s *Settings) UnbanUser(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, b := range s.BannedUsers {
		if b == id {
			s.BannedUsers = append(s.BannedUsers[:i], s.BannedUsers[i+1:]...)
			return true
		}
	}
	return false
}

func (s *Settings) IsBanned(id string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, b := range s.BannedUsers {
		if b == id {
			return true
		}
	}
	return false
}

func (s *Settings) IsOnlineMode() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.AlwaysOnline
}

func (s *Settings) SetOnlineMode(v bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.AlwaysOnline = v
}

func (s *Settings) SetAutoStatusView(v bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.AutoStatusView = v
}

func (s *Settings) SetCallReject(v bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.CallReject = v
}

func (s *Settings) SetAntiDelete(v bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.AntiDelete = v
}

func (s *Settings) GetAntiDelete() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.AntiDelete
}

func (s *Settings) GetAntiDeleteJID() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.AntiDeleteJID
}

func (s *Settings) SetAntiDeleteJID(jid string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.AntiDeleteJID = jid
}

func (s *Settings) GetAntiEditDest() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.AntiEditDest
}

func (s *Settings) GetAntiEditScope() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.AntiEditScope
}

func (s *Settings) SetAntiEdit(dest, scope string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.AntiEditDest = dest
	s.AntiEditScope = scope
}

func (s *Settings) SetAutoRead(v bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.AutoRead = v
}

func SetAutoViewStatus(v bool) {
	AutoViewStatus.Store(v)
}

func SetCallReject(v bool) {
	AutoRejectCalls.Store(v)
}

func applyTimezone() {
	if tz := os.Getenv("TZ"); tz != "" {
		if loc, err := time.LoadLocation(tz); err == nil {
			time.Local = loc
		}
	}
}

func ApplyEnvDefaults() {
	applyTimezone()
	if prefix := os.Getenv("BOT_PREFIX"); prefix != "" && !loadedSettingKeys["prefixes"] {
		BotSettings.SetPrefixes(prefix)
		SaveSettings()
	}
	if sudo := os.Getenv("SUDO"); sudo != "" {
		for _, s := range strings.Split(sudo, ",") {
			s = strings.TrimSpace(s)
			if s != "" {
				BotSettings.AddSudo(s)
			}
		}
		SaveSettings()
	}
	if os.Getenv("READ_MSGS") == "true" {
		SetAutoReadEnabled(true)
	}
	if antiEdit := os.Getenv("ANTI_EDIT"); antiEdit != "" && BotSettings.GetAntiEditDest() == "" {
		parts := strings.Fields(strings.ToLower(antiEdit))
		if len(parts) > 0 && parts[0] != "off" && parts[0] != "false" {
			scope := ""
			if len(parts) > 1 {
				scope = parts[1]
			}
			BotSettings.SetAntiEdit(parts[0], scope)
			SaveSettings()
		}
	}
	if os.Getenv("ALWAYS_ONLINE") == "true" && !BotSettings.AlwaysOnline {
		BotSettings.mu.Lock()
		BotSettings.AlwaysOnline = true
		BotSettings.mu.Unlock()
		SaveSettings()
	}
	if os.Getenv("AUTO_STATUS_VIEW") == "true" {
		SetAutoViewStatus(true)
	}
	if os.Getenv("CALL_REJECT") == "true" {
		SetCallReject(true)
	}
	if mode := os.Getenv("BOT_MODE"); mode != "" && !loadedSettingKeys["mode"] {
		BotSettings.SetMode(Mode(mode))
		SaveSettings()
	}
	if lang := os.Getenv("BOT_LANG"); lang != "" && !loadedSettingKeys["language"] {
		BotSettings.SetLanguage(lang)
		SaveSettings()
	}
	if emoji := os.Getenv("STATUS_VIEW_EMOJI"); emoji != "" {
		parts := strings.Split(emoji, ",")
		for i, p := range parts {
			parts[i] = strings.TrimSpace(p)
		}
		StatusViewEmojis = parts
	}
}

var antiDeleteState struct {
	sync.RWMutex
	enabled bool
	jid     string
}

func GetAntiDeleteState() (bool, string) {
	antiDeleteState.RLock()
	defer antiDeleteState.RUnlock()
	return antiDeleteState.enabled, antiDeleteState.jid
}

func SetAntiDeleteState(enabled bool, jid string) {
	antiDeleteState.Lock()
	defer antiDeleteState.Unlock()
	antiDeleteState.enabled, antiDeleteState.jid = enabled, jid
}

var AutoRejectCalls atomic.Bool

var AutoReadMessages atomic.Bool

func GetAutoReadEnabled() bool { return AutoReadMessages.Load() }

func SetAutoReadEnabled(v bool) { AutoReadMessages.Store(v) }

func (s *Settings) Lock()    { s.mu.Lock() }
func (s *Settings) Unlock()  { s.mu.Unlock() }
func (s *Settings) RLock()   { s.mu.RLock() }
func (s *Settings) RUnlock() { s.mu.RUnlock() }

func GetBotSetting(key string) string {
	if SettingsDB == nil || settingsUser == "" {
		return ""
	}
	var value string
	err := SettingsDB.QueryRow(
		`SELECT value FROM bot_settings WHERE owner = ? AND key = ?`, settingsUser, key).Scan(&value)
	if err != nil {
		return ""
	}
	return value
}

func SetBotSetting(key, value string) {
	if SettingsDB == nil || settingsUser == "" {
		return
	}
	SettingsDB.Exec(`INSERT INTO bot_settings (owner, key, value) VALUES (?, ?, ?)
		ON CONFLICT(owner, key) DO UPDATE SET value = excluded.value`, settingsUser, key, value)
}
