package utility

import (
	"auric/plugins/core"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"
)

var budgetTableOnce sync.Once
var budgetTableErr error

func ensureBudgetTable() error {
	budgetTableOnce.Do(func() {
		if core.SettingsDB == nil {
			budgetTableErr = errors.New("database not initialized")
			return
		}
		_, budgetTableErr = core.SettingsDB.Exec(`CREATE TABLE IF NOT EXISTS budget_entries (
			chat_jid    TEXT,
			seq         INTEGER,
			kind        TEXT,
			amount_cents INTEGER,
			note        TEXT,
			month       TEXT,
			created     INTEGER,
			PRIMARY KEY (chat_jid, seq)
		)`)
	})
	return budgetTableErr
}

var budgetMu sync.Mutex

const (
	budgetKindIncome  = "income"
	budgetKindExpense = "expense"
)

func parseBudgetAmount(s string) (int64, error) {
	cleaned := strings.ReplaceAll(strings.TrimSpace(s), ",", "")
	cleaned = strings.TrimPrefix(cleaned, "$")
	cleaned = strings.TrimPrefix(cleaned, "€")
	cleaned = strings.TrimPrefix(cleaned, "£")
	f, err := strconv.ParseFloat(cleaned, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || f <= 0 || f > 1e12 {
		return 0, errors.New("invalid amount")
	}
	return int64(math.Round(f * 100)), nil
}

func formatMoney(cents int64) string {
	sign := ""
	if cents < 0 {
		sign = "-"
		cents = -cents
	}
	return fmt.Sprintf("%s%d.%02d", sign, cents/100, cents%100)
}

func budgetMonthKey(t time.Time) string {
	return t.Format("2006-01")
}

func parseBudgetMonth(s string) (string, error) {
	t, err := time.Parse("2006-01", strings.TrimSpace(s))
	if err != nil {
		return "", errors.New("invalid month")
	}
	return t.Format("2006-01"), nil
}

func addBudgetEntry(chatJID, kind string, cents int64, note string) (int64, error) {
	if err := ensureBudgetTable(); err != nil {
		return 0, err
	}
	budgetMu.Lock()
	defer budgetMu.Unlock()
	var maxSeq sql.NullInt64
	err := core.SettingsDB.QueryRow(
		`SELECT MAX(seq) FROM budget_entries WHERE chat_jid=?`, chatJID,
	).Scan(&maxSeq)
	if err != nil {
		return 0, err
	}
	seq := int64(1)
	if maxSeq.Valid {
		seq = maxSeq.Int64 + 1
	}
	now := time.Now()
	_, err = core.SettingsDB.Exec(
		`INSERT INTO budget_entries (chat_jid, seq, kind, amount_cents, note, month, created)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		chatJID, seq, kind, cents, note, budgetMonthKey(now), now.Unix(),
	)
	if err != nil {
		return 0, err
	}
	return seq, nil
}

type budgetSummary struct {
	Income   int64
	Expenses int64
	Entries  int
}

func (s budgetSummary) Balance() int64 { return s.Income - s.Expenses }

func getBudgetSummary(chatJID, month string) (budgetSummary, error) {
	var out budgetSummary
	if err := ensureBudgetTable(); err != nil {
		return out, err
	}
	rows, err := core.SettingsDB.Query(
		`SELECT kind, SUM(amount_cents), COUNT(*) FROM budget_entries
		 WHERE chat_jid=? AND month=? GROUP BY kind`,
		chatJID, month,
	)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var kind string
		var sum sql.NullInt64
		var count int
		if err := rows.Scan(&kind, &sum, &count); err != nil {
			return out, err
		}
		switch kind {
		case budgetKindIncome:
			out.Income = sum.Int64
		case budgetKindExpense:
			out.Expenses = sum.Int64
		}
		out.Entries += count
	}
	return out, rows.Err()
}

func deleteBudgetEntry(chatJID string, seq int64) (bool, error) {
	if err := ensureBudgetTable(); err != nil {
		return false, err
	}
	res, err := core.SettingsDB.Exec(
		`DELETE FROM budget_entries WHERE chat_jid=? AND seq=?`, chatJID, seq,
	)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

func budgetAmountAndNote(text string) (int64, string, error) {
	fields := strings.Fields(text)
	if len(fields) == 0 {
		return 0, "", errors.New("missing amount")
	}
	cents, err := parseBudgetAmount(fields[0])
	if err != nil {
		return 0, "", err
	}
	note := ""
	if len(fields) > 1 {
		note = strings.Join(fields[1:], " ")
		if len(note) > 200 {
			note = note[:197] + "..."
		}
	}
	return cents, note, nil
}

func budgetRecordCmd(kind string) func(ctx *core.Context) error {
	return func(ctx *core.Context) error {
		cents, note, err := budgetAmountAndNote(ctx.Text)
		if err != nil {
			ctx.Reply(core.T().BudgetBadAmount)
			return nil
		}
		seq, err := addBudgetEntry(ctx.Event.Info.Chat.String(), kind, cents, note)
		if err != nil {
			ctx.Reply(fmt.Sprintf(core.T().SaveFailed, err.Error()))
			return nil
		}
		noteSuffix := ""
		if note != "" {
			noteSuffix = " (" + note + ")"
		}
		if kind == budgetKindIncome {
			ctx.Reply(fmt.Sprintf(core.T().BudgetIncomeAdded, formatMoney(cents), noteSuffix, seq, seq))
		} else {
			ctx.Reply(fmt.Sprintf(core.T().BudgetExpenseAdded, formatMoney(cents), noteSuffix, seq, seq))
		}
		return nil
	}
}

func budgetSummaryCmd(monthArg string) func(ctx *core.Context) error {
	return func(ctx *core.Context) error {
		month := budgetMonthKey(time.Now())
		if monthArg == "" && len(ctx.Args) > 0 {
			parsed, err := parseBudgetMonth(ctx.Args[0])
			if err != nil {
				ctx.Reply(core.T().BudgetBadMonth)
				return nil
			}
			month = parsed
		}
		summary, err := getBudgetSummary(ctx.Event.Info.Chat.String(), month)
		if err != nil {
			ctx.Reply(fmt.Sprintf(core.T().SaveFailed, err.Error()))
			return nil
		}
		if summary.Entries == 0 {
			ctx.Reply(fmt.Sprintf(core.T().BudgetEmpty, month))
			return nil
		}
		ctx.Reply(fmt.Sprintf(core.T().BudgetSummary, month,
			formatMoney(summary.Income), formatMoney(summary.Expenses),
			formatMoney(summary.Balance()), summary.Entries))
		return nil
	}
}

func init() {
	core.Register(&core.Command{
		Pattern:  "income",
		Category: "utility",
		Func:     budgetRecordCmd(budgetKindIncome),
	})

	core.Register(&core.Command{
		Pattern:  "expense",
		Category: "utility",
		Func:     budgetRecordCmd(budgetKindExpense),
	})

	core.Register(&core.Command{
		Pattern:  "budget",
		Category: "utility",
		Func:     budgetSummaryCmd("current"),
	})

	core.Register(&core.Command{
		Pattern:  "summary",
		Category: "utility",
		Func:     budgetSummaryCmd(""),
	})

	core.Register(&core.Command{
		Pattern:  "delbudget",
		Category: "utility",
		Func: func(ctx *core.Context) error {
			if len(ctx.Args) < 1 {
				ctx.Reply(core.T().BudgetDelUsage)
				return nil
			}
			seq, err := strconv.ParseInt(ctx.Args[0], 10, 64)
			if err != nil || seq < 1 {
				ctx.Reply(core.T().BudgetDelUsage)
				return nil
			}
			deleted, err := deleteBudgetEntry(ctx.Event.Info.Chat.String(), seq)
			if err != nil {
				ctx.Reply(fmt.Sprintf(core.T().SaveFailed, err.Error()))
				return nil
			}
			if !deleted {
				ctx.Reply(fmt.Sprintf(core.T().BudgetDelNotFound, seq))
				return nil
			}
			ctx.Reply(fmt.Sprintf(core.T().BudgetDeleted, seq))
			return nil
		},
	})
}
