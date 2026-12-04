package bot

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/hunterwilliams/familyfinance/internal/ai"
	"github.com/hunterwilliams/familyfinance/internal/domain/funding"
	"github.com/hunterwilliams/familyfinance/internal/domain/namematch"
	"github.com/hunterwilliams/familyfinance/internal/domain/nanny"
	"github.com/hunterwilliams/familyfinance/internal/domain/tz"
	"github.com/hunterwilliams/familyfinance/internal/models"
	"github.com/hunterwilliams/familyfinance/internal/service"
)

type Router struct {
	Svc *service.Service
}

type ExpenseDraft struct {
	AmountSatang   int64  `json:"amount_satang"`
	Description    string `json:"description"`
	Date           string `json:"date"`
	IsJoint        bool   `json:"is_joint"`
	AccountID      string `json:"account_id"`
	PaidByMemberID string `json:"paid_by_member_id"`
}

type HoursDraft struct {
	CaregiverName string  `json:"caregiver_name"`
	Date          string  `json:"date"`
	StartTime     string  `json:"start_time"`
	EndTime       string  `json:"end_time"`
	Hours         float64 `json:"hours"`
	Kind          string  `json:"kind,omitempty"`
	Note          string  `json:"note,omitempty"`
}

func (r *Router) HandleText(ctx context.Context, lineUserID, chatID, text, openaiKey, openaiModel string) (string, error) {
	text = strings.TrimSpace(text)
	lower := strings.ToLower(text)

	if isConfirm(lower) {
		return r.confirm(ctx, lineUserID)
	}
	if isCancel(lower) {
		id, _, _, err := r.Svc.Repo().LatestPending(ctx, lineUserID)
		if err != nil {
			return "", err
		}
		if id != uuid.Nil {
			_ = r.Svc.Repo().DeletePending(ctx, id)
		}
		return "Cancelled.", nil
	}

	if strings.HasPrefix(lower, "/bind") {
		h, err := r.Svc.EnsureHousehold(ctx)
		if err != nil {
			return "", err
		}
		if chatID != "" && chatID != lineUserID {
			_ = r.Svc.Repo().BindLineGroup(ctx, chatID, h.ID)
			return "This group is bound to the household.", nil
		}
		return "Use /bind in a group chat.", nil
	}

	ident, err := r.ensureIdentity(ctx, lineUserID)
	if err != nil {
		return "", err
	}
	if ident.MemberID == nil && !strings.HasPrefix(lower, "/iam") {
		members, _ := r.Svc.ListMembers(ctx)
		var b strings.Builder
		b.WriteString("I don't know who you are yet. Reply with /iam <number>:\n")
		for i, m := range members {
			fmt.Fprintf(&b, "%d. %s\n", i+1, m.Name)
		}
		return b.String(), nil
	}
	if strings.HasPrefix(lower, "/iam") {
		return r.bindMember(ctx, lineUserID, strings.TrimSpace(text[4:]))
	}

	if from, ok := parsePayCommand(text); ok {
		return r.setPayDefault(ctx, ident, from)
	}
	if cmd, ok := parseContributeCommand(text); ok {
		return r.handleContribute(ctx, ident, lineUserID, chatID, cmd)
	}

	now := bangkokNow()
	cgs, _ := r.Svc.ListCaregivers(ctx)
	refs := caregiverRefs(cgs)
	paid := r.paidCalendar(ctx)
	pendingKind, pendingOK := r.latestPendingKind(ctx, lineUserID)
	pendingExpense := pendingOK && pendingKind == "expense"
	parseHints := ParseHints{
		PendingExpense: pendingExpense,
		NannyRefs:      refs,
		PaidHolidays:   paid,
		Now:            now,
	}

	parsed, parsedOK := ParseDeterministic(text, parseHints)
	ask := looksLikeQuestion(text)
	if parsedOK && !pendingOK && (!ask || isQueryKind(parsed.Kind)) {
		return r.dispatchIntent(ctx, ident, lineUserID, chatID, parsed, now, cgs, paid)
	}

	lx := LexMessage(text)
	if !pendingOK && !ask && lx.HasAmount && lx.PaidFrom != "" && lx.Item == "" {
		return fmt.Sprintf("I need what the ฿%.0f was for. Try: %.0f for groceries from %s", lx.Amount, lx.Amount, lx.PaidFrom), nil
	}
	hints := lx.ToolHints(pendingExpense)
	hints.Now = now
	hints.ExtraContext = nannyContext(cgs)
	hints.PendingKind = pendingKind
	hints.PendingSummary = r.pendingExpenseSummary(ctx, lineUserID)
	if pendingOK {
		member, _ := r.linkedMember(ctx, ident)
		members, _ := r.Svc.ListMembers(ctx)
		accounts, _ := r.Svc.ListAccounts(ctx)
		hints.PayOptions = fundingCatalog(member, members, accounts)
		if hints.PendingSummary == "" {
			hints.PendingSummary = pendingKind + " waiting for yes/no"
		}
	}
	client := ai.New(openaiKey, openaiModel)
	intent, err := client.CompleteWithTools(ctx, text, hints)
	if err == nil {
		intent = normalizeIntent(intent, text)
		if strings.TrimSpace(intent.Kind) != "" && intent.Kind != "other" {
			return r.dispatchIntent(ctx, ident, lineUserID, chatID, intent, now, cgs, paid)
		}
	}
	if parsedOK {
		return r.dispatchIntent(ctx, ident, lineUserID, chatID, parsed, now, cgs, paid)
	}
	if fallback, ok := ParseDeterministic(text, parseHints); ok {
		return r.dispatchIntent(ctx, ident, lineUserID, chatID, fallback, now, cgs, paid)
	}
	return r.parseFailMessage(ctx, lineUserID, pendingOK, text), nil
}

func (r *Router) hasPendingExpense(ctx context.Context, lineUserID string) bool {
	kind, ok := r.latestPendingKind(ctx, lineUserID)
	return ok && kind == "expense"
}

func (r *Router) latestPendingKind(ctx context.Context, lineUserID string) (string, bool) {
	id, kind, _, err := r.Svc.Repo().LatestPending(ctx, lineUserID)
	if err != nil || id == uuid.Nil {
		return "", false
	}
	return kind, true
}

func (r *Router) pendingExpenseDraft(ctx context.Context, lineUserID string) (ExpenseDraft, bool) {
	id, kind, payload, err := r.Svc.Repo().LatestPending(ctx, lineUserID)
	if err != nil || id == uuid.Nil || kind != "expense" {
		return ExpenseDraft{}, false
	}
	var d ExpenseDraft
	if err := json.Unmarshal(payload, &d); err != nil {
		return ExpenseDraft{}, false
	}
	return d, true
}

func (r *Router) pendingExpenseSummary(ctx context.Context, lineUserID string) string {
	d, ok := r.pendingExpenseDraft(ctx, lineUserID)
	if !ok {
		return ""
	}
	amt := float64(d.AmountSatang) / 100
	fund := "family checking"
	if d.PaidByMemberID != "" {
		fund = "someone's personal account (reimbursement)"
	}
	return fmt.Sprintf("฿%.2f %s, currently %s", amt, d.Description, fund)
}

func (r *Router) parseFailMessage(ctx context.Context, lineUserID string, pending bool, text string) string {
	if pending {
		if sum := r.pendingExpenseSummary(ctx, lineUserID); sum != "" {
			return "There's still a pending " + sum + ". Reply yes, no, cancel, or how it was paid (paid from my scb / paid from family checking). I couldn't use that last message to change who paid."
		}
		return "There's still a pending confirm. Reply yes, no, cancel, or say who paid (paid from me / paid from family checking)."
	}
	if looksLikeQuestion(text) {
		return "I don't have that. I can answer family spend this month, recent expenses, nanny hours, contributions, checking balance, savings, or payment options."
	}
	return "I could not find that. Try: what's the spend this month? or spent 200 on groceries"
}

func (r *Router) amendPendingFundingIfSameAmount(ctx context.Context, ident *models.LineIdentity, lineUserID, phrase string, amountTHB float64) (string, bool, error) {
	d, ok := r.pendingExpenseDraft(ctx, lineUserID)
	if !ok {
		return "", false, nil
	}
	if amountTHB > 0 && absSatang(int64(amountTHB*100)-d.AmountSatang) > 1 {
		return "", false, nil
	}
	return r.amendPendingFunding(ctx, ident, lineUserID, phrase)
}

func absSatang(n int64) int64 {
	if n < 0 {
		return -n
	}
	return n
}

func (r *Router) dispatchIntent(ctx context.Context, ident *models.LineIdentity, lineUserID, chatID string, intent ai.Intent, now time.Time, cgs []models.Caregiver, paid []nanny.CalendarHoliday) (string, error) {
	switch intent.Kind {
	case "set_pay_default":
		from := funding.NormalizePaidFrom(intent.PaidFrom)
		if from == funding.FamilyCredit {
			from = funding.FamilyChecking
		}
		if from == "" {
			return "Say /pay family or /pay personal.", nil
		}
		return r.setPayDefault(ctx, ident, from)
	case "add_expense":
		return r.queueExpense(ctx, ident, lineUserID, chatID, intent, now)
	case "amend_funding":
		phrase := strings.TrimSpace(intent.PaidFrom)
		if phrase == "" {
			phrase = strings.TrimSpace(intent.Description)
		}
		if phrase == "" {
			return r.parseFailMessage(ctx, lineUserID, true, ""), nil
		}
		msg, handled, err := r.amendPendingFunding(ctx, ident, lineUserID, phrase)
		if err != nil {
			return "", err
		}
		if !handled {
			return "Nothing pending to update. Send an expense first, then say paid from my scb.", nil
		}
		return msg, nil
	case "query_nanny_hours", "query_contributions", "query_spend", "query_recent_expenses", "query_balance", "query_savings", "query_pay_options":
		return r.handleQuery(ctx, ident, intent)
	case "contribute":
		cmd := contribAction{AmountTHB: intent.AmountTHB, Kind: models.ContributionKindCash}
		if funding.NormalizePaidFrom(intent.PaidFrom) == funding.Personal {
			cmd.Kind = models.ContributionKindDebt
		}
		if intent.Month != "" {
			cmd.Month = monthFromIntent(intent.Month)
		} else if intent.Date != "" {
			cmd.Month = monthFromIntent(intent.Date)
		}
		if cmd.AmountTHB <= 0 {
			cmd = contribAction{Status: true}
		}
		return r.handleContribute(ctx, ident, lineUserID, chatID, cmd)
	case "nanny_hours":
		date := intent.Date
		if date == "" {
			date = now.Format("2006-01-02")
		}
		cg := pickCaregiver(intent.Caregiver, cgs)
		hours := nanny.HoursIntent{
			CaregiverName: intent.Caregiver,
			Date:          date,
			StartTime:     intent.StartTime,
			EndTime:       intent.EndTime,
			Hours:         intent.Hours,
			Note:          "extra hours",
		}
		if cg != nil {
			hours.CaregiverName = cg.Name
			ref := caregiverRef(*cg)
			if start, end, h, ok := nanny.ApplyShiftDefaults(hours.StartTime, hours.EndTime, hours.Hours, ref); ok {
				hours.StartTime, hours.EndTime, hours.Hours = start, end, h
			}
		}
		return r.queueNannyHours(ctx, lineUserID, chatID, hours)
	case "nanny_holiday":
		date := intent.Date
		if date == "" {
			date = now.Format("2006-01-02")
		}
		cg := pickCaregiver(intent.Caregiver, cgs)
		if cg == nil {
			return "Add the nanny in the web app first, then try again.", nil
		}
		d, err := time.ParseInLocation("2006-01-02", date, now.Location())
		if err != nil {
			d = now
		}
		return r.queueNannyHours(ctx, lineUserID, chatID, nanny.HolidayFor(caregiverRef(*cg), d, paid))
	case "nanny_worked_holiday":
		date := intent.Date
		if date == "" {
			date = now.Format("2006-01-02")
		}
		cg := pickCaregiver(intent.Caregiver, cgs)
		if cg == nil {
			return "Add the nanny in the web app first, then try again.", nil
		}
		d, err := time.ParseInLocation("2006-01-02", date, now.Location())
		if err != nil {
			d = now
		}
		return r.queueNannyHours(ctx, lineUserID, chatID, nanny.WorkedHolidayFor(caregiverRef(*cg), d, paid))
	case "help":
		return helpMessage(), nil
	default:
		if r.hasPendingExpense(ctx, lineUserID) {
			return r.parseFailMessage(ctx, lineUserID, true, ""), nil
		}
		return r.parseFailMessage(ctx, lineUserID, false, "?"), nil
	}
}

func (r *Router) queueExpense(ctx context.Context, ident *models.LineIdentity, lineUserID, chatID string, intent ai.Intent, now time.Time) (string, error) {
	if intent.AmountTHB <= 0 {
		return "I need an amount, like: spent 500 on groceries", nil
	}
	desc := strings.TrimSpace(intent.Description)
	if desc == "" {
		desc = "expense"
	}
	member, _ := r.linkedMember(ctx, ident)
	members, _ := r.Svc.ListMembers(ctx)
	accounts, _ := r.Svc.ListAccounts(ctx)
	if phrase := strings.TrimSpace(intent.PaidFrom); phrase != "" {
		if msg, ok, err := r.amendPendingFundingIfSameAmount(ctx, ident, lineUserID, phrase, intent.AmountTHB); err != nil {
			return "", err
		} else if ok {
			return msg, nil
		}
	}
	isFamily := !intent.IsSplit
	draft := r.expenseDraft(intent.PaidFrom, isFamily, member, accounts)
	draft.AmountSatang = int64(intent.AmountTHB * 100)
	draft.Description = desc
	draft.Date = expenseDate(intent.Date, now)
	if phrase := strings.TrimSpace(intent.PaidFrom); phrase != "" {
		next, ferr := resolveFundingPhrase(draft, phrase, member, members, accounts)
		if ferr != "" {
			return ferr, nil
		}
		draft = next
	}
	_, err := r.Svc.Repo().SavePending(ctx, lineUserID, chatID, "expense", draft, time.Now().Add(15*time.Minute))
	if err != nil {
		return "", err
	}
	return expenseConfirmMessage(intent.AmountTHB, draft, member, members, accounts), nil
}

func (r *Router) amendPendingFunding(ctx context.Context, ident *models.LineIdentity, lineUserID, phrase string) (string, bool, error) {
	id, kind, payload, err := r.Svc.Repo().LatestPending(ctx, lineUserID)
	if err != nil {
		return "", false, err
	}
	if id == uuid.Nil {
		return "", false, nil
	}
	if kind != "expense" {
		return "There's something else waiting for yes/no. Reply yes, no, or cancel first.", true, nil
	}
	var d ExpenseDraft
	if err := json.Unmarshal(payload, &d); err != nil {
		return "Could not read pending expense.", true, nil
	}
	member, _ := r.linkedMember(ctx, ident)
	members, _ := r.Svc.ListMembers(ctx)
	accounts, _ := r.Svc.ListAccounts(ctx)
	next, ferr := resolveFundingPhrase(d, phrase, member, members, accounts)
	if ferr != "" {
		return ferr, true, nil
	}
	if err := r.Svc.Repo().UpdatePending(ctx, id, next, time.Now().Add(15*time.Minute)); err != nil {
		return "", true, err
	}
	amount := float64(next.AmountSatang) / 100
	return expenseConfirmMessage(amount, next, member, members, accounts), true, nil
}

func (r *Router) queueNannyHours(ctx context.Context, lineUserID, chatID string, hours nanny.HoursIntent) (string, error) {
	name := hours.CaregiverName
	if name == "" {
		name = "nanny"
	}
	if hours.Kind == nanny.KindPaidHoliday {
		label := hours.Note
		if label == "" {
			label = "paid holiday"
		}
		return fmt.Sprintf("%s is a paid holiday (%s). No hours owed unless they work that day.", hours.Date, label), nil
	}
	if hours.Kind == nanny.KindHoliday {
		if hours.Hours == 0 {
			day := hours.Date
			if d, err := time.Parse("2006-01-02", hours.Date); err == nil {
				day = d.Weekday().String()
			}
			return fmt.Sprintf("%s does not usually work on %s. Set usual days in the Nanny tab if that is wrong.", name, day), nil
		}
	} else if hours.Kind == nanny.KindWorkedHoliday && hours.Hours == 0 {
		return fmt.Sprintf("%s is not a paid holiday. Add it on the Nanny tab, or log extra hours if they stayed late.", hours.Date), nil
	} else if hours.Hours <= 0 || hours.StartTime == "" || hours.EndTime == "" {
		return "I need usual nanny hours to calculate extra time. Set the default start and end in the Nanny tab, then try again.", nil
	}
	if hours.Kind == "" {
		hours.Kind = nanny.KindExtra
	}
	draft := HoursDraft{
		CaregiverName: hours.CaregiverName,
		Date:          hours.Date,
		StartTime:     hours.StartTime,
		EndTime:       hours.EndTime,
		Hours:         hours.Hours,
		Kind:          hours.Kind,
		Note:          hours.Note,
	}
	_, err := r.Svc.Repo().SavePending(ctx, lineUserID, chatID, "nanny_hours", draft, time.Now().Add(15*time.Minute))
	if err != nil {
		return "", err
	}
	if draft.Kind == nanny.KindHoliday {
		return fmt.Sprintf("Confirm holiday for %s on %s (%s-%s, %.2fh owed, offsets extra)? Reply yes or no.", name, draft.Date, draft.StartTime, draft.EndTime, draft.Hours), nil
	}
	if draft.Kind == nanny.KindWorkedHoliday {
		return fmt.Sprintf("Confirm %s worked a paid holiday on %s (%s-%s, %.2fh extra pay)? Reply yes or no.", name, draft.Date, draft.StartTime, draft.EndTime, draft.Hours), nil
	}
	return fmt.Sprintf("Confirm extra hours for %s on %s (%s-%s, %.2fh)? Reply yes or no.", name, draft.Date, draft.StartTime, draft.EndTime, draft.Hours), nil
}

func (r *Router) HandleImage(ctx context.Context, lineUserID, chatID, openaiKey, openaiModel, b64, mime string) (string, error) {
	if _, err := r.ensureIdentity(ctx, lineUserID); err != nil {
		return "", err
	}
	members, _ := r.Svc.ListMembers(ctx)
	client := ai.New(openaiKey, openaiModel)
	hint := ""
	for i, m := range members {
		if i > 0 {
			hint += "; "
		}
		hint += m.Name
		if m.NameTh != "" {
			hint += " / " + m.NameTh
		}
	}
	fields, err := client.ParseReceiptImage(ctx, b64, mime, hint)
	if err != nil {
		return "Could not read that image. Try again or type the amount.", nil
	}
	date := fields.Date
	if date == "" {
		date = tz.Today()
	} else if t, err := time.Parse("2006-01-02", date); err == nil && t.Year() < tz.Now().Year()-1 {
		date = tz.Today()
	}
	hit := namematch.MatchAll(append([]string{fields.AccountHolder}, fields.NamesVisible...), members)
	ident, _ := r.ensureIdentity(ctx, lineUserID)
	sender, _ := r.linkedMember(ctx, ident)
	payer := sender
	accounts, _ := r.Svc.ListAccounts(ctx)
	paidFrom := ""
	if hit.IsJoint {
		paidFrom = funding.FamilyChecking
		blob := strings.ToLower(fields.AccountHolder + " " + fields.Merchant)
		if strings.Contains(blob, "ktc") || strings.Contains(blob, "credit") {
			paidFrom = funding.FamilyCredit
		}
	} else if hit.MemberID != nil {
		paidFrom = funding.Personal
		for _, m := range members {
			if m.ID == *hit.MemberID {
				mm := m
				payer = &mm
				break
			}
		}
	}
	draft := r.expenseDraft(paidFrom, true, payer, accounts)
	draft.AmountSatang = int64(fields.AmountTHB * 100)
	draft.Description = fields.Merchant
	draft.Date = date
	_, err = r.Svc.Repo().SavePending(ctx, lineUserID, chatID, "expense", draft, time.Now().Add(15*time.Minute))
	if err != nil {
		return "", err
	}
	return expenseConfirmMessage(fields.AmountTHB, draft, sender, members, accounts), nil
}

func (r *Router) confirm(ctx context.Context, lineUserID string) (string, error) {
	id, kind, payload, err := r.Svc.Repo().LatestPending(ctx, lineUserID)
	if err != nil {
		return "", err
	}
	if id == uuid.Nil {
		return "Nothing to confirm.", nil
	}
	defer r.Svc.Repo().DeletePending(ctx, id)

	switch kind {
	case "expense":
		var d ExpenseDraft
		if err := json.Unmarshal(payload, &d); err != nil {
			return "Could not read pending expense.", nil
		}
		date, _ := time.Parse("2006-01-02", d.Date)
		var accountID *uuid.UUID
		if d.AccountID != "" {
			if id, err := uuid.Parse(d.AccountID); err == nil {
				accountID = &id
			}
		}
		var paidBy *uuid.UUID
		if d.PaidByMemberID != "" {
			if id, err := uuid.Parse(d.PaidByMemberID); err == nil {
				paidBy = &id
			}
		}
		_, err := r.Svc.CreateTransaction(ctx, service.CreateTransactionRequest{
			AccountID:       accountID,
			PaidByMemberID:  paidBy,
			IsJoint:         d.IsJoint,
			TransactionDate: date,
			Description:     d.Description,
			AmountSatang:    d.AmountSatang,
		})
		if err != nil {
			return "Failed to save expense: " + err.Error(), nil
		}
		return "Saved.", nil
	case "nanny_hours":
		var d HoursDraft
		if err := json.Unmarshal(payload, &d); err != nil {
			return "Could not read pending hours.", nil
		}
		h, err := r.Svc.EnsureHousehold(ctx)
		if err != nil {
			return "", err
		}
		cg, err := r.Svc.Repo().FindCaregiverByName(ctx, h.ID, d.CaregiverName)
		if err != nil {
			return "", err
		}
		if cg == nil {
			return fmt.Sprintf("No caregiver named %s. Add them in the web app first.", d.CaregiverName), nil
		}
		workDate, _ := time.Parse("2006-01-02", d.Date)
		var start, end *string
		if d.StartTime != "" {
			start = &d.StartTime
		}
		if d.EndTime != "" {
			end = &d.EndTime
		}
		kind := d.Kind
		if kind == "" {
			kind = nanny.KindExtra
		}
		_, err = r.Svc.CreateHourEntry(ctx, models.CaregiverHourEntry{
			CaregiverID: cg.ID,
			WorkDate:    workDate,
			StartTime:   start,
			EndTime:     end,
			Hours:       d.Hours,
			Kind:        kind,
			Note:        d.Note,
		})
		if err != nil {
			return "Failed to save hours: " + err.Error(), nil
		}
		if kind == nanny.KindHoliday {
			return "Holiday saved. It offsets extra hours.", nil
		}
		if kind == nanny.KindWorkedHoliday {
			return "Worked holiday saved as extra pay.", nil
		}
		return "Hours saved.", nil
	case "contribution":
		return r.confirmContribution(ctx, payload)
	default:
		return "Unknown confirmation.", nil
	}
}

func (r *Router) ensureIdentity(ctx context.Context, lineUserID string) (*models.LineIdentity, error) {
	ident, err := r.Svc.Repo().GetLineIdentity(ctx, lineUserID)
	if err != nil {
		return nil, err
	}
	if ident != nil {
		return ident, nil
	}
	h, err := r.Svc.EnsureHousehold(ctx)
	if err != nil {
		return nil, err
	}
	id := models.LineIdentity{LineUserID: lineUserID, HouseholdID: h.ID}
	if err := r.Svc.Repo().UpsertLineIdentity(ctx, id); err != nil {
		return nil, err
	}
	return r.Svc.Repo().GetLineIdentity(ctx, lineUserID)
}

func (r *Router) bindMember(ctx context.Context, lineUserID, num string) (string, error) {
	members, err := r.Svc.ListMembers(ctx)
	if err != nil {
		return "", err
	}
	var idx int
	if _, err := fmt.Sscanf(num, "%d", &idx); err != nil || idx < 1 || idx > len(members) {
		return "Reply /iam 1 or /iam 2 with a valid number.", nil
	}
	m := members[idx-1]
	if err := r.Svc.Repo().BindLineMember(ctx, lineUserID, m.ID); err != nil {
		return "", err
	}
	return "Linked to " + m.Name + ". " + currentDefaultHint(m), nil
}

func (r *Router) setPayDefault(ctx context.Context, ident *models.LineIdentity, from string) (string, error) {
	if ident == nil || ident.MemberID == nil {
		return "I don't know who you are yet. Reply with /iam first.", nil
	}
	m, err := r.Svc.GetMember(ctx, *ident.MemberID)
	if err != nil {
		return "", err
	}
	from = funding.NormalizeDefault(from)
	if _, err := r.Svc.UpdateMember(ctx, m.ID, m.Name, m.NameTh, from, nil, false); err != nil {
		return "", err
	}
	return defaultPayMessage(from), nil
}

func (r *Router) linkedMember(ctx context.Context, ident *models.LineIdentity) (*models.Member, error) {
	if ident == nil || ident.MemberID == nil {
		return nil, nil
	}
	m, err := r.Svc.GetMember(ctx, *ident.MemberID)
	if err != nil {
		return nil, err
	}
	return &m, nil
}

func (r *Router) expenseDraft(paidFrom string, isFamily bool, member *models.Member, accounts []models.Account) ExpenseDraft {
	checking, credit := service.FamilyAccounts(accounts)
	accts := funding.Accounts{}
	if checking != nil {
		id := checking.ID
		accts.Checking = &id
	}
	if credit != nil {
		id := credit.ID
		accts.Credit = &id
	}
	var memberID *uuid.UUID
	def := funding.Personal
	if member != nil {
		memberID = &member.ID
		def = member.DefaultPaidFrom
	}
	res := funding.ResolveFunding(paidFrom, def, memberID, accts)
	d := ExpenseDraft{IsJoint: isFamily}
	if !isFamily {
		d.IsJoint = false
		if memberID != nil {
			d.PaidByMemberID = memberID.String()
		}
		return d
	}
	if res.PaidByMemberID != nil {
		d.PaidByMemberID = res.PaidByMemberID.String()
	}
	if res.AccountID != nil {
		d.AccountID = res.AccountID.String()
	}
	return d
}

func expenseConfirmMessage(amount float64, d ExpenseDraft, sender *models.Member, members []models.Member, accounts []models.Account) string {
	if !d.IsJoint {
		return fmt.Sprintf("Confirm split expense: ฿%.2f — %s on %s (split between members)?\nReply yes or no.", amount, d.Description, d.Date)
	}
	if d.PaidByMemberID != "" {
		payer := memberByID(members, d.PaidByMemberID)
		name := "someone"
		you := false
		if payer != nil {
			name = payer.Name
			if sender != nil && payer.ID == sender.ID {
				you = true
			}
		} else if sender != nil && sender.ID.String() == d.PaidByMemberID {
			name = sender.Name
			you = true
		}
		if you {
			return fmt.Sprintf("Confirm expense: ฿%.2f — %s on %s — family, you paid (SCB will owe you).\nReply yes or no.", amount, d.Description, d.Date)
		}
		return fmt.Sprintf("Confirm expense: ฿%.2f — %s on %s — family, %s paid (SCB will owe %s).\nReply yes or no.", amount, d.Description, d.Date, name, name)
	}
	fund := "family checking"
	if d.AccountID != "" {
		for _, a := range accounts {
			if a.ID.String() == d.AccountID && a.Type == models.AccountJointCredit {
				fund = "family credit (KTC)"
				break
			}
		}
	}
	return fmt.Sprintf("Confirm expense: ฿%.2f — %s on %s — paid from %s (no reimbursement).\nReply yes or no.", amount, d.Description, d.Date, fund)
}

func memberByID(members []models.Member, id string) *models.Member {
	for i := range members {
		if members[i].ID.String() == id {
			return &members[i]
		}
	}
	return nil
}

func caregiverRef(c models.Caregiver) nanny.Ref {
	return nanny.Ref{
		Name:         c.Name,
		DefaultStart: derefTime(c.DefaultStartTime),
		DefaultEnd:   derefTime(c.DefaultEndTime),
		DefaultDays:  c.DefaultWeekdays,
	}
}

func caregiverRefs(cgs []models.Caregiver) []nanny.Ref {
	out := make([]nanny.Ref, 0, len(cgs))
	for _, c := range cgs {
		out = append(out, caregiverRef(c))
	}
	return out
}

func nannyContext(cgs []models.Caregiver) string {
	if len(cgs) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("Known nannies, usual hours, and usual days:\n")
	for _, c := range cgs {
		start := derefTime(c.DefaultStartTime)
		end := derefTime(c.DefaultEndTime)
		if start == "" {
			start = "?"
		}
		if end == "" {
			end = "?"
		}
		fmt.Fprintf(&b, "- %s usual %s-%s %s\n", c.Name, start, end, nanny.FormatWeekdays(c.DefaultWeekdays))
	}
	b.WriteString("Personal day off on a usual work day logs negative hours that cancel extra.\n")
	b.WriteString("Thai government paid holidays do not change hours owed unless they work that day (then pay the usual shift as extra).\n")
	return b.String()
}

func (r *Router) paidCalendar(ctx context.Context) []nanny.CalendarHoliday {
	items, err := r.Svc.ListPaidHolidays(ctx)
	if err != nil {
		return nil
	}
	out := make([]nanny.CalendarHoliday, 0, len(items))
	for _, h := range items {
		out = append(out, nanny.CalendarHoliday{Date: h.Date, Name: h.Name})
	}
	return out
}

func pickCaregiver(name string, cgs []models.Caregiver) *models.Caregiver {
	n := strings.TrimSpace(strings.ToLower(name))
	if n == "" || n == "nanny" || n == "the nanny" {
		if len(cgs) == 1 {
			return &cgs[0]
		}
		if len(cgs) > 0 && (n == "nanny" || n == "the nanny") {
			return &cgs[0]
		}
		return nil
	}
	for i := range cgs {
		if strings.EqualFold(cgs[i].Name, name) {
			return &cgs[i]
		}
	}
	var hit *models.Caregiver
	for i := range cgs {
		lower := strings.ToLower(cgs[i].Name)
		if strings.Contains(lower, n) || strings.Contains(n, lower) {
			if hit != nil {
				return nil
			}
			hit = &cgs[i]
		}
	}
	return hit
}

func derefTime(p *string) string {
	if p == nil {
		return ""
	}
	return strings.TrimSpace(*p)
}

func bangkokNow() time.Time {
	return tz.Now()
}

func isConfirm(s string) bool {
	s = strings.TrimSpace(s)
	return s == "yes" || s == "y" || s == "confirm"
}

func isCancel(s string) bool {
	s = strings.TrimSpace(s)
	return s == "no" || s == "n" || s == "cancel"
}

func EncodeB64(b []byte) string {
	return base64.StdEncoding.EncodeToString(b)
}
