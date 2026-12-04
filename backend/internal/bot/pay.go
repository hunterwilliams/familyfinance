package bot

import (
	"strings"

	"github.com/google/uuid"
	"github.com/hunterwilliams/familyfinance/internal/domain/funding"
	"github.com/hunterwilliams/familyfinance/internal/domain/namematch"
	"github.com/hunterwilliams/familyfinance/internal/models"
	"github.com/hunterwilliams/familyfinance/internal/service"
)

func parsePayCommand(text string) (string, bool) {
	lower := strings.ToLower(strings.TrimSpace(text))
	lower = strings.TrimPrefix(lower, "/")
	fields := strings.Fields(lower)
	if len(fields) < 2 {
		return "", false
	}
	if fields[0] != "pay" && fields[0] != "default" {
		return "", false
	}
	arg := strings.Join(fields[1:], " ")
	switch {
	case strings.Contains(arg, "personal"), strings.Contains(arg, "my money"), strings.Contains(arg, "card"):
		return funding.Personal, true
	case strings.Contains(arg, "family"), strings.Contains(arg, "joint"), strings.Contains(arg, "scb"), strings.Contains(arg, "checking"):
		return funding.FamilyChecking, true
	default:
		return "", false
	}
}

func defaultPayMessage(from string) string {
	if funding.NormalizeDefault(from) == funding.FamilyChecking {
		return "Default pay is now family checking."
	}
	return "Default pay is now your money (SCB will owe you)."
}

func currentDefaultHint(m models.Member) string {
	if funding.NormalizeDefault(m.DefaultPaidFrom) == funding.FamilyChecking {
		return "Default pay: family checking. Change with /pay personal or /pay family."
	}
	return "Default pay: your money (SCB will owe you). Change with /pay family or /pay personal."
}

func applyFundingPhrase(d ExpenseDraft, phrase string, sender *models.Member, members []models.Member, accounts []models.Account) (ExpenseDraft, bool) {
	next, err := resolveFundingPhrase(d, phrase, sender, members, accounts)
	if err != "" {
		return d, false
	}
	return next, true
}

func isSelfFundingPhrase(lower string) bool {
	lower = strings.TrimSpace(lower)
	if lower == "me" || lower == "i" || lower == "mine" || lower == "myself" {
		return true
	}
	if strings.HasPrefix(lower, "my ") || strings.Contains(lower, " my ") {
		return true
	}
	if strings.Contains(lower, "my money") || strings.Contains(lower, "my card") || strings.Contains(lower, "personal") {
		return true
	}
	first := strings.Fields(strings.NewReplacer(",", " ", ".", " ").Replace(lower))
	if len(first) > 0 {
		switch first[0] {
		case "me", "i", "mine", "myself":
			return true
		}
	}
	return strings.HasSuffix(lower, " via me") || strings.Contains(lower, " via me ")
}

func resolveFundingPhrase(d ExpenseDraft, phrase string, sender *models.Member, members []models.Member, accounts []models.Account) (ExpenseDraft, string) {
	phrase = strings.TrimSpace(phrase)
	if phrase == "" {
		return d, "I didn't catch who paid. Try: paid from my scb, paid from family checking, or paid from hunter scb."
	}
	if src := funding.NormalizePaidFrom(phrase); src != "" {
		return mergeFundingDraft(d, src, sender, accounts, phrase), ""
	}

	lower := strings.ToLower(phrase)
	member := matchMemberName(phrase, members)
	if member == nil {
		if hit := namematch.Match(phrase, members); hit.MemberID != nil && !hit.IsJoint {
			member = memberByID(members, hit.MemberID.String())
		}
	}
	family := strings.Contains(lower, "family") || strings.Contains(lower, "joint") || strings.Contains(lower, "household")
	if negatedFamilyRe.MatchString(lower) {
		family = false
		if sender != nil {
			member = sender
		}
	}
	ktc := strings.Contains(lower, "ktc") || (strings.Contains(lower, "credit") && !strings.Contains(lower, "debit"))
	scb := strings.Contains(lower, "scb")
	checking := strings.Contains(lower, "checking") && !negatedFamilyRe.MatchString(lower)
	mine := isSelfFundingPhrase(lower)
	if mine && sender != nil {
		member = sender
	}

	if member != nil && !family {
		d.IsJoint = true
		d.PaidByMemberID = member.ID.String()
		d.AccountID = ""
		if acc := matchPersonalAccount(member.ID, phrase, accounts); acc != nil {
			d.AccountID = acc.ID.String()
			return d, ""
		}
		if scb {
			return d, personalAccountMissing("SCB", member, accounts)
		}
		return mergeFundingDraft(d, funding.Personal, member, accounts, phrase), ""
	}
	if ktc && member == nil {
		return mergeFundingDraft(d, funding.FamilyCredit, sender, accounts, phrase), ""
	}
	if family || (checking && member == nil) {
		return mergeFundingDraft(d, funding.FamilyChecking, sender, accounts, phrase), ""
	}
	if scb && sender != nil {
		if acc := matchPersonalAccount(sender.ID, phrase, accounts); acc != nil {
			d.IsJoint = true
			d.PaidByMemberID = sender.ID.String()
			d.AccountID = acc.ID.String()
			return d, ""
		}
		return d, personalAccountMissing("SCB", sender, accounts)
	}
	if scb {
		return mergeFundingDraft(d, funding.FamilyChecking, sender, accounts, phrase), ""
	}
	return d, "I don't know the account \"" + phrase + "\". " + fundingOptionsHint(sender, members, accounts)
}

func personalAccountMissing(bank string, who *models.Member, accounts []models.Account) string {
	name := "you"
	if who != nil && who.Name != "" {
		name = who.Name
	}
	return "I don't have a personal " + bank + " payment method for " + name + ". Family checking is the joint SCB. Add yours in Settings, or say paid from family checking. " + fundingOptionsHint(who, nil, accounts)
}

func fundingCatalog(sender *models.Member, members []models.Member, accounts []models.Account) string {
	parts := []string{
		"family_checking (joint SCB, no reimbursement)",
		"family_credit (KTC)",
		"personal/me (sender paid, SCB reimburses)",
	}
	for _, a := range accounts {
		if a.Type != models.AccountPersonal {
			continue
		}
		label := strings.TrimSpace(a.Institution)
		if label == "" {
			label = a.Name
		}
		if sender != nil && a.MemberID != nil && *a.MemberID == sender.ID {
			parts = append(parts, "my "+strings.ToLower(label)+" ("+a.Name+")")
			continue
		}
		who := ""
		for _, m := range members {
			if a.MemberID != nil && m.ID == *a.MemberID {
				who = m.Name
				break
			}
		}
		if who != "" {
			parts = append(parts, strings.ToLower(who+" "+label))
		}
	}
	return strings.Join(parts, "; ")
}

func fundingOptionsHint(sender *models.Member, members []models.Member, accounts []models.Account) string {
	opts := []string{"paid from family checking", "paid from family credit"}
	for _, a := range accounts {
		if a.Type != models.AccountPersonal {
			continue
		}
		label := strings.TrimSpace(a.Institution)
		if label == "" {
			label = a.Name
		}
		if sender != nil && a.MemberID != nil && *a.MemberID == sender.ID {
			opts = append(opts, "paid from my "+strings.ToLower(label))
			continue
		}
		who := ""
		for _, m := range members {
			if a.MemberID != nil && m.ID == *a.MemberID {
				who = m.Name
				break
			}
		}
		if who != "" && label != "" {
			opts = append(opts, "paid from "+strings.ToLower(who+" "+label))
		}
	}
	return "Try: " + strings.Join(opts, ", ") + "."
}

func mergeFundingDraft(d ExpenseDraft, src string, sender *models.Member, accounts []models.Account, phrase string) ExpenseDraft {
	checking, credit := service.FamilyAccounts(accounts)
	d.IsJoint = true
	d.PaidByMemberID = ""
	d.AccountID = ""
	switch funding.NormalizePaidFrom(src) {
	case funding.FamilyChecking:
		if checking != nil {
			d.AccountID = checking.ID.String()
		}
	case funding.FamilyCredit:
		if credit != nil {
			d.AccountID = credit.ID.String()
		}
	default:
		if sender != nil {
			d.PaidByMemberID = sender.ID.String()
			if acc := matchPersonalAccount(sender.ID, phrase, accounts); acc != nil {
				d.AccountID = acc.ID.String()
			}
		}
	}
	return d
}

func matchMemberName(phrase string, members []models.Member) *models.Member {
	lower := strings.ToLower(strings.TrimSpace(phrase))
	var hit *models.Member
	for i := range members {
		for _, n := range []string{members[i].Name, members[i].NameTh} {
			n = strings.ToLower(strings.TrimSpace(n))
			if n == "" {
				continue
			}
			if n == lower || containsWord(lower, n) {
				if hit != nil && hit.ID != members[i].ID {
					return nil
				}
				mm := members[i]
				hit = &mm
			}
		}
	}
	return hit
}

func containsWord(haystack, word string) bool {
	if word == "" || !strings.Contains(haystack, word) {
		return false
	}
	for _, tok := range strings.Fields(haystack) {
		if tok == word {
			return true
		}
	}
	return false
}

func matchPersonalAccount(memberID uuid.UUID, phrase string, accounts []models.Account) *models.Account {
	lower := strings.ToLower(phrase)
	var fallback *models.Account
	for i := range accounts {
		a := &accounts[i]
		if a.Type != models.AccountPersonal || a.MemberID == nil || *a.MemberID != memberID {
			continue
		}
		blob := strings.ToLower(strings.TrimSpace(a.Name + " " + a.Institution))
		if blob == "" {
			continue
		}
		if strings.Contains(lower, "scb") && strings.Contains(blob, "scb") {
			return a
		}
		if strings.Contains(lower, blob) || strings.Contains(blob, lower) {
			fallback = a
			continue
		}
		if a.Institution != "" && strings.Contains(lower, strings.ToLower(a.Institution)) {
			fallback = a
		}
	}
	return fallback
}
