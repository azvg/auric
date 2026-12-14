package core

import (
	"strings"
	"time"
)

func initModTables() error {
	tables := []string{
		`CREATE TABLE IF NOT EXISTS warns (
			chat_jid TEXT,
			user_id  TEXT,
			count    INTEGER DEFAULT 0,
			PRIMARY KEY (chat_jid, user_id)
		)`,
		`CREATE TABLE IF NOT EXISTS shh_users (
			chat_jid TEXT,
			user_id  TEXT,
			PRIMARY KEY (chat_jid, user_id)
		)`,
		`CREATE TABLE IF NOT EXISTS antilink_settings (
			chat_jid TEXT PRIMARY KEY,
			mode     TEXT DEFAULT 'off'
		)`,
		`CREATE TABLE IF NOT EXISTS antiword_settings (
			chat_jid TEXT,
			word     TEXT,
			PRIMARY KEY (chat_jid, word)
		)`,
		`CREATE TABLE IF NOT EXISTS antispam_settings (
			chat_jid TEXT PRIMARY KEY,
			mode     TEXT DEFAULT 'off'
		)`,
		`CREATE TABLE IF NOT EXISTS antispam_whitelist (
			chat_jid TEXT,
			user_id  TEXT,
			PRIMARY KEY (chat_jid, user_id)
		)`,
		`CREATE TABLE IF NOT EXISTS afk_status (
			user_id TEXT PRIMARY KEY,
			message TEXT,
			set_at  INTEGER
		)`,
		`CREATE TABLE IF NOT EXISTS filters (
			scope    TEXT,
			chat_jid TEXT,
			keyword  TEXT,
			response TEXT,
			PRIMARY KEY (scope, chat_jid, keyword)
		)`,
		`CREATE TABLE IF NOT EXISTS antifake_settings (
			chat_jid TEXT PRIMARY KEY,
			enabled  INTEGER DEFAULT 0,
			code     TEXT DEFAULT ''
		)`,
		`CREATE TABLE IF NOT EXISTS antigm_settings (
			chat_jid TEXT PRIMARY KEY,
			enabled  INTEGER DEFAULT 0,
			action   TEXT DEFAULT 'delete',
			filter   TEXT DEFAULT ''
		)`,
		`CREATE TABLE IF NOT EXISTS antivv_settings (
			chat_jid TEXT PRIMARY KEY,
			mode     TEXT DEFAULT ''
		)`,
		`CREATE TABLE IF NOT EXISTS vv_media (
			id            TEXT PRIMARY KEY,
			kind          TEXT,
			direct_path   TEXT,
			media_key     BLOB,
			file_sha256   BLOB,
			file_enc_sha256 BLOB,
			mimetype      TEXT,
			file_length   INTEGER,
			caption       TEXT,
			ptt           INTEGER,
			seconds       INTEGER,
			waveform      BLOB,
			created_at    INTEGER
		)`,
	}
	for _, q := range tables {
		if _, err := SettingsDB.Exec(q); err != nil {
			return err
		}
	}
	return nil
}

func AddWarn(chatJID, userID string) int {
	SettingsDB.Exec(
		`INSERT INTO warns (chat_jid, user_id, count) VALUES (?, ?, 1)
		 ON CONFLICT(chat_jid, user_id) DO UPDATE SET count = count + 1`,
		chatJID, userID,
	)
	return getWarnCount(chatJID, userID)
}

func ResetWarns(chatJID, userID string) {
	SettingsDB.Exec(`DELETE FROM warns WHERE chat_jid = ? AND user_id = ?`, chatJID, userID)
}

func getWarnCount(chatJID, userID string) int {
	var n int
	SettingsDB.QueryRow(
		`SELECT count FROM warns WHERE chat_jid = ? AND user_id = ?`, chatJID, userID,
	).Scan(&n)
	return n
}

func IsShhed(chatJID, userID string) bool {
	var dummy string
	err := SettingsDB.QueryRow(
		`SELECT user_id FROM shh_users WHERE chat_jid = ? AND user_id = ?`, chatJID, userID,
	).Scan(&dummy)
	return err == nil
}

func SetShh(chatJID, userID string) {
	SettingsDB.Exec(
		`INSERT INTO shh_users (chat_jid, user_id) VALUES (?, ?) ON CONFLICT DO NOTHING`, chatJID, userID,
	)
}

func SetUnShh(chatJID, userID string) {
	SettingsDB.Exec(
		`DELETE FROM shh_users WHERE chat_jid = ? AND user_id = ?`, chatJID, userID,
	)
}

func GetAntilinkMode(chatJID string) string {
	var mode string
	if err := SettingsDB.QueryRow(
		`SELECT mode FROM antilink_settings WHERE chat_jid = ?`, chatJID,
	).Scan(&mode); err != nil {
		return "off"
	}
	return mode
}

func SetAntilinkMode(chatJID, mode string) {
	SettingsDB.Exec(
		`INSERT INTO antilink_settings (chat_jid, mode) VALUES (?, ?)
		 ON CONFLICT(chat_jid) DO UPDATE SET mode = excluded.mode`,
		chatJID, mode,
	)
}

func GetAntiwords(chatJID string) []string {
	rows, err := SettingsDB.Query(
		`SELECT word FROM antiword_settings WHERE chat_jid = ?`, chatJID,
	)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var words []string
	for rows.Next() {
		var w string
		if rows.Scan(&w) == nil {
			words = append(words, w)
		}
	}
	return words
}

func AddAntiword(chatJID, word string) {
	SettingsDB.Exec(
		`INSERT INTO antiword_settings (chat_jid, word) VALUES (?, ?) ON CONFLICT DO NOTHING`, chatJID, word,
	)
}

func RemoveAntiword(chatJID, word string) {
	SettingsDB.Exec(
		`DELETE FROM antiword_settings WHERE chat_jid = ? AND word = ?`, chatJID, word,
	)
}

func GetAntispamMode(chatJID string) string {
	var mode string
	if err := SettingsDB.QueryRow(
		`SELECT mode FROM antispam_settings WHERE chat_jid = ?`, chatJID,
	).Scan(&mode); err != nil {
		return "off"
	}
	return mode
}

func SetAntispamMode(chatJID, mode string) {
	SettingsDB.Exec(
		`INSERT INTO antispam_settings (chat_jid, mode) VALUES (?, ?)
		 ON CONFLICT(chat_jid) DO UPDATE SET mode = excluded.mode`,
		chatJID, mode,
	)
}

func isAntispamWhitelisted(chatJID, userID string) bool {
	var dummy string
	err := SettingsDB.QueryRow(
		`SELECT user_id FROM antispam_whitelist WHERE chat_jid = ? AND user_id = ?`, chatJID, userID,
	).Scan(&dummy)
	return err == nil
}

func SetAntispamWhitelist(chatJID, userID string, allow bool) {
	if allow {
		SettingsDB.Exec(
			`INSERT INTO antispam_whitelist (chat_jid, user_id) VALUES (?, ?) ON CONFLICT DO NOTHING`, chatJID, userID,
		)
	} else {
		SettingsDB.Exec(
			`DELETE FROM antispam_whitelist WHERE chat_jid = ? AND user_id = ?`, chatJID, userID,
		)
	}
}

type AFKStatus struct {
	Message string
	SetAt   time.Time
}

func GetAFK(userID string) *AFKStatus {
	var msg string
	var setAt int64
	err := SettingsDB.QueryRow(
		`SELECT message, set_at FROM afk_status WHERE user_id = ?`, userID,
	).Scan(&msg, &setAt)
	if err != nil {
		return nil
	}
	return &AFKStatus{Message: msg, SetAt: time.Unix(setAt, 0)}
}

func SetAFK(userID, message string) {
	SettingsDB.Exec(
		`INSERT INTO afk_status (user_id, message, set_at) VALUES (?, ?, ?)
		 ON CONFLICT(user_id) DO UPDATE SET message = excluded.message, set_at = excluded.set_at`,
		userID, message, time.Now().Unix(),
	)
}

func ClearAFK(userID string) {
	SettingsDB.Exec(`DELETE FROM afk_status WHERE user_id = ?`, userID)
}

func GetFilters(scope, chatJID string) map[string]string {
	rows, err := SettingsDB.Query(
		`SELECT keyword, response FROM filters WHERE scope = ? AND chat_jid = ?`, scope, chatJID,
	)
	if err != nil {
		return nil
	}
	defer rows.Close()
	m := map[string]string{}
	for rows.Next() {
		var k, v string
		if rows.Scan(&k, &v) == nil {
			m[k] = v
		}
	}
	return m
}

func SetFilter(scope, chatJID, keyword, response string) {
	SettingsDB.Exec(
		`INSERT INTO filters (scope, chat_jid, keyword, response) VALUES (?, ?, ?, ?)
		 ON CONFLICT(scope, chat_jid, keyword) DO UPDATE SET response = excluded.response`,
		scope, chatJID, keyword, response,
	)
}

func DelFilter(scope, chatJID, keyword string) bool {
	res, err := SettingsDB.Exec(
		`DELETE FROM filters WHERE scope = ? AND chat_jid = ? AND keyword = ?`, scope, chatJID, keyword,
	)
	if err != nil {
		return false
	}
	n, _ := res.RowsAffected()
	return n > 0
}

func MatchFilter(scope, chatJID, text string) (response string, found bool) {
	rows, err := SettingsDB.Query(
		`SELECT keyword, response FROM filters WHERE scope = ? AND chat_jid = ?`, scope, chatJID,
	)
	if err != nil {
		return "", false
	}
	defer rows.Close()
	lower := strings.ToLower(text)
	for rows.Next() {
		var k, v string
		if rows.Scan(&k, &v) == nil {
			if strings.Contains(lower, strings.ToLower(k)) {
				return v, true
			}
		}
	}
	return "", false
}

type AntifakeConfig struct {
	Enabled bool
	Code    string
}

func GetAntifake(chatJID string) AntifakeConfig {
	var enabled int
	var code string
	if err := SettingsDB.QueryRow(
		`SELECT enabled, code FROM antifake_settings WHERE chat_jid = ?`, chatJID,
	).Scan(&enabled, &code); err != nil {
		return AntifakeConfig{}
	}
	return AntifakeConfig{Enabled: enabled == 1, Code: code}
}

func SetAntifake(chatJID string, enabled bool, code string) {
	v := 0
	if enabled {
		v = 1
	}
	SettingsDB.Exec(
		`INSERT INTO antifake_settings (chat_jid, enabled, code) VALUES (?, ?, ?)
		 ON CONFLICT(chat_jid) DO UPDATE SET enabled = excluded.enabled, code = excluded.code`,
		chatJID, v, code,
	)
}

func setAntifakeEnabled(chatJID string, enabled bool) {
	cfg := GetAntifake(chatJID)
	SetAntifake(chatJID, enabled, cfg.Code)
}

func setAntifakeCode(chatJID, code string) {
	cfg := GetAntifake(chatJID)
	SetAntifake(chatJID, cfg.Enabled, code)
}

type AntigmConfig struct {
	Enabled bool
	Action  string
	Filter  string
}

func GetAntigm(chatJID string) AntigmConfig {
	var enabled int
	var action, filter string
	if err := SettingsDB.QueryRow(
		`SELECT enabled, action, filter FROM antigm_settings WHERE chat_jid = ?`, chatJID,
	).Scan(&enabled, &action, &filter); err != nil {
		return AntigmConfig{Action: "delete"}
	}
	if action == "" {
		action = "delete"
	}
	return AntigmConfig{Enabled: enabled == 1, Action: action, Filter: filter}
}

func SetAntigm(chatJID string, cfg AntigmConfig) {
	v := 0
	if cfg.Enabled {
		v = 1
	}
	if cfg.Action == "" {
		cfg.Action = "delete"
	}
	SettingsDB.Exec(
		`INSERT INTO antigm_settings (chat_jid, enabled, action, filter) VALUES (?, ?, ?, ?)
		 ON CONFLICT(chat_jid) DO UPDATE SET enabled = excluded.enabled, action = excluded.action, filter = excluded.filter`,
		chatJID, v, cfg.Action, cfg.Filter,
	)
}

func GetAntiVV(chatJID string) string {
	var mode string
	if err := SettingsDB.QueryRow(
		`SELECT mode FROM antivv_settings WHERE chat_jid = 'global'`,
	).Scan(&mode); err == nil && mode != "" {
		return mode
	}
	if err := SettingsDB.QueryRow(
		`SELECT mode FROM antivv_settings WHERE chat_jid = ?`, chatJID,
	).Scan(&mode); err != nil {
		return ""
	}
	return mode
}

func SetAntiVV(chatJID, mode string) error {
	if mode == "" {
		_, err := SettingsDB.Exec(`DELETE FROM antivv_settings WHERE chat_jid = ?`, chatJID)
		return err
	}
	_, err := SettingsDB.Exec(
		`INSERT INTO antivv_settings (chat_jid, mode) VALUES (?, ?)
		 ON CONFLICT(chat_jid) DO UPDATE SET mode = excluded.mode`,
		chatJID, mode,
	)
	return err
}
