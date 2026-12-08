package plugins

import (
	"testing"
	"time"
)

func TestParseBudgetAmount(t *testing.T) {
	cases := []struct {
		in   string
		want int64
	}{
		{"2500", 250000},
		{"10.50", 1050},
		{"1,000.25", 100025},
		{"$20", 2000},
		{"0.01", 1},
		{"10.999", 1100},
		{"  42  ", 4200},
	}
	for _, c := range cases {
		got, err := parseBudgetAmount(c.in)
		if err != nil || got != c.want {
			t.Errorf("parseBudgetAmount(%q) = %d, %v; want %d", c.in, got, err, c.want)
		}
	}
	invalid := []string{"", "abc", "-5", "0", "-0.01", "1e999", "10.5.2", "NaN"}
	for _, in := range invalid {
		if _, err := parseBudgetAmount(in); err == nil {
			t.Errorf("parseBudgetAmount(%q) = no error, want error", in)
		}
	}
}

func TestFormatMoney(t *testing.T) {
	cases := []struct {
		cents int64
		want  string
	}{
		{1050, "10.50"},
		{250000, "2500.00"},
		{0, "0.00"},
		{-500, "-5.00"},
		{1, "0.01"},
		{99, "0.99"},
	}
	for _, c := range cases {
		if got := formatMoney(c.cents); got != c.want {
			t.Errorf("formatMoney(%d) = %q, want %q", c.cents, got, c.want)
		}
	}
}

func TestParseBudgetMonth(t *testing.T) {
	if got, err := parseBudgetMonth("2026-12"); err != nil || got != "2026-12" {
		t.Errorf("parseBudgetMonth(2026-12) = %q, %v", got, err)
	}
	for _, bad := range []string{"2026-13", "2026-00", "12-2026", "2026/12", "december", ""} {
		if _, err := parseBudgetMonth(bad); err == nil {
			t.Errorf("parseBudgetMonth(%q) = no error, want error", bad)
		}
	}
	if got := budgetMonthKey(time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC)); got != "2026-12" {
		t.Errorf("budgetMonthKey = %q, want 2026-12", got)
	}
}

func TestBudgetAmountAndNote(t *testing.T) {
	cents, note, err := budgetAmountAndNote("2500 salary for december")
	if err != nil || cents != 250000 || note != "salary for december" {
		t.Errorf("budgetAmountAndNote = %d, %q, %v", cents, note, err)
	}
	cents, note, err = budgetAmountAndNote("10.50")
	if err != nil || cents != 1050 || note != "" {
		t.Errorf("budgetAmountAndNote = %d, %q, %v", cents, note, err)
	}
	if _, _, err := budgetAmountAndNote(""); err == nil {
		t.Error("empty input: expected error")
	}
	if _, _, err := budgetAmountAndNote("abc note"); err == nil {
		t.Error("non-numeric amount: expected error")
	}
}

func TestBudgetCRUD(t *testing.T) {
	setupNotesTestDB(t)
	chat := fakeChatJID().String()
	month := budgetMonthKey(time.Now())

	seq1, err := addBudgetEntry(chat, budgetKindIncome, 250000, "salary")
	if err != nil || seq1 != 1 {
		t.Fatalf("addBudgetEntry income = %d, %v", seq1, err)
	}
	seq2, err := addBudgetEntry(chat, budgetKindExpense, 40000, "groceries")
	if err != nil || seq2 != 2 {
		t.Fatalf("addBudgetEntry expense = %d, %v", seq2, err)
	}
	if _, err := addBudgetEntry(chat, budgetKindExpense, 1500, ""); err != nil {
		t.Fatalf("addBudgetEntry: %v", err)
	}

	summary, err := getBudgetSummary(chat, month)
	if err != nil {
		t.Fatalf("getBudgetSummary: %v", err)
	}
	if summary.Income != 250000 || summary.Expenses != 41500 || summary.Entries != 3 {
		t.Fatalf("summary = %+v, want income 250000 expenses 41500 entries 3", summary)
	}
	if summary.Balance() != 208500 {
		t.Fatalf("balance = %d, want 208500", summary.Balance())
	}

	empty, err := getBudgetSummary(chat, "1999-01")
	if err != nil || empty.Entries != 0 || empty.Balance() != 0 {
		t.Fatalf("empty month summary = %+v, %v", empty, err)
	}

	deleted, err := deleteBudgetEntry(chat, 2)
	if err != nil || !deleted {
		t.Fatalf("deleteBudgetEntry(2) = %v, %v", deleted, err)
	}
	deleted, err = deleteBudgetEntry(chat, 2)
	if err != nil || deleted {
		t.Fatalf("second delete should report false, deleted=%v err=%v", deleted, err)
	}
	summary, _ = getBudgetSummary(chat, month)
	if summary.Entries != 2 || summary.Expenses != 1500 {
		t.Fatalf("after delete summary = %+v", summary)
	}

	other := "9999999999@s.whatsapp.net"
	otherSummary, err := getBudgetSummary(other, month)
	if err != nil || otherSummary.Entries != 0 {
		t.Fatalf("budget leaked across chats: %+v, %v", otherSummary, err)
	}
}
