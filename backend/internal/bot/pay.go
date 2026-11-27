package bot

import (
	"strings"

	"github.com/hunterwilliams/familyfinance/internal/domain/funding"
	"github.com/hunterwilliams/familyfinance/internal/models"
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
