package ai

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/hunterwilliams/familyfinance/internal/domain/tz"
)

type ToolHints struct {
	PendingExpense bool
	HasAmount      bool
	Question       bool
	PaidFromPhrase string
	NannyCue       bool
	ExtraContext   string
	PendingSummary string
	PayOptions     string
	PendingKind    string
	Now            time.Time
}

func BotTools() []map[string]any {
	str := map[string]any{"type": "string"}
	num := map[string]any{"type": "number"}
	bol := map[string]any{"type": "boolean"}
	expenseProps := map[string]any{
		"amount_thb":  num,
		"description": str,
		"paid_from":   str,
		"date":        str,
		"is_split":    bol,
	}
	queryProps := map[string]any{
		"month":     str,
		"date":      str,
		"caregiver": str,
		"scope":     str,
	}
	nannyProps := map[string]any{
		"caregiver":  str,
		"date":       str,
		"start_time": str,
		"end_time":   str,
		"hours":      num,
	}
	return []map[string]any{
		fn("add_expense", "Log a family expense they just spent. Not a question about totals.", expenseProps),
		fn("amend_funding", "Update who paid / which account on the pending expense confirm.", map[string]any{"paid_from": str}),
		fn("query_spend", "Family/joint spend total for a month. No new purchase amount.", queryProps),
		fn("query_recent_expenses", "Last few family expenses.", queryProps),
		fn("query_nanny_hours", "Look up extra hours already logged. Do not create hours. scope last = most recently recorded shift; omit scope for a month total.", queryProps),
		fn("query_contributions", "Contribution remaining vs paid. scope me or all.", queryProps),
		fn("query_balance", "Family checking / SCB effective balance.", map[string]any{}),
		fn("query_pay_options", "List how they can say who paid / which account.", map[string]any{}),
		fn("query_savings", "Savings goals progress.", map[string]any{}),
		fn("contribute", "They paid a household contribution (not a grocery spend).", map[string]any{
			"amount_thb": num, "paid_from": str, "date": str, "month": str,
		}),
		fn("set_pay_default", "Change default pay for future expenses. paid_from family_checking or personal.", map[string]any{"paid_from": str}),
		fn("nanny_hours", "Log extra nanny hours (came early / stayed late).", nannyProps),
		fn("nanny_holiday", "Nanny takes a usual work day off.", nannyProps),
		fn("nanny_worked_holiday", "Nanny worked a paid government holiday.", nannyProps),
		fn("help", "User asked for help or examples.", map[string]any{}),
	}
}

func fn(name, desc string, props map[string]any) map[string]any {
	return map[string]any{
		"type": "function",
		"function": map[string]any{
			"name":        name,
			"description": desc,
			"parameters": map[string]any{
				"type":                 "object",
				"properties":           props,
				"additionalProperties": false,
			},
		},
	}
}

func IntentFromTool(name, argsJSON string) Intent {
	in := Intent{Kind: strings.TrimSpace(name)}
	raw := strings.TrimSpace(argsJSON)
	if raw == "" {
		return in
	}
	_ = json.Unmarshal([]byte(raw), &in)
	in.Kind = strings.TrimSpace(name)
	if in.IsSplit {
		in.IsJoint = false
	} else if in.Kind == "add_expense" {
		in.IsJoint = true
	}
	return in
}

func clockFromHints(hints ToolHints) (today, thisMonth, lastMonth string) {
	now := hints.Now
	if now.IsZero() {
		now = tz.Now()
	} else {
		now = now.In(tz.Location())
	}
	today = now.Format("2006-01-02")
	thisMonth = now.Format("2006-01")
	lastMonth = now.AddDate(0, -1, 0).Format("2006-01")
	return today, thisMonth, lastMonth
}

func toolSystemPrompt(hints ToolHints) string {
	var b strings.Builder
	today, thisMonth, lastMonth := clockFromHints(hints)
	b.WriteString("You are the LINE bot for a household finance app. Call exactly one function.\n")
	b.WriteString("Today is " + today + " (Asia/Bangkok). This month is " + thisMonth + ". Last month is " + lastMonth + ".\n")
	b.WriteString("Relative dates use that clock: this month → " + thisMonth + ", last month → " + lastMonth + ", today → " + today + ". Never invent a year like 2023. If they say this month and you are unsure, omit month/date so the app uses " + thisMonth + ".\n")
	b.WriteString("Writes: they spent/paid/bought an amount on something → add_expense. Never query_spend if they include an amount and what it was for.\n")
	b.WriteString("Questions (especially with ?) about totals, expenses this month, extra hours, last recorded nanny hours, contributions, balance, savings → the matching query_* tool. Never reply with kind other to a question if a query_* tool fits.\n")
	b.WriteString("Last recorded / last logged / most recent nanny hours → query_nanny_hours with scope last and caregiver if named.\n")
	b.WriteString("What payment options / methods / accounts can I pay from → query_pay_options.\n")
	b.WriteString("Follow-up with no amount naming who paid or which account → amend_funding (especially if a pending expense exists). paid from me / via me / not family checking means personal reimbursement.\n")
	b.WriteString("paid_from: family_checking, family_credit, personal, me, or a free phrase like \"hunter scb\".\n")
	if hints.PendingExpense || strings.TrimSpace(hints.PendingKind) != "" {
		kind := hints.PendingKind
		if kind == "" {
			kind = "expense"
		}
		b.WriteString("A pending " + kind + " is waiting for yes/no. This message is a follow-up, not a new yes/no. If they change who paid or which account, call amend_funding. If they ask what they can pay from, call query_pay_options. Do not start a new add_expense unless the amount or item is clearly a different purchase.\n")
		if strings.TrimSpace(hints.PendingSummary) != "" {
			b.WriteString("Pending confirm: " + hints.PendingSummary + "\n")
		}
		if strings.TrimSpace(hints.PayOptions) != "" {
			b.WriteString("Known payment options: " + hints.PayOptions + "\n")
			b.WriteString("paid_from me / personal / via me / not family checking = the sender paid (reimbursement). family checking / joint SCB = no reimbursement.\n")
		}
	}
	if hints.Question {
		b.WriteString("Lexer: this looks like a question.\n")
	}
	if hints.HasAmount {
		b.WriteString("Lexer: an amount was found.\n")
	}
	if hints.PaidFromPhrase != "" {
		b.WriteString("Lexer paid-from phrase: " + hints.PaidFromPhrase + "\n")
	}
	if hints.NannyCue {
		b.WriteString("Lexer: nanny-related wording.\n")
	}
	if strings.TrimSpace(hints.ExtraContext) != "" {
		b.WriteString(hints.ExtraContext)
		b.WriteString("\n")
	}
	return b.String()
}
