package bot

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/hunterwilliams/familyfinance/internal/domain/tz"
	"github.com/hunterwilliams/familyfinance/internal/models"
	"github.com/hunterwilliams/familyfinance/internal/service"
)

type ContribDraft struct {
	MemberID     string `json:"member_id"`
	AmountSatang int64  `json:"amount_satang"`
	Kind         string `json:"kind"`
	Month        string `json:"month"`
}

type contribAction struct {
	Status    bool
	Kind      string
	AmountTHB float64
	Month     string
}

func parseContributeCommand(text string) (contribAction, bool) {
	lower := strings.ToLower(strings.TrimSpace(text))
	lower = strings.TrimPrefix(lower, "/")
	fields := strings.Fields(lower)
	if len(fields) == 0 {
		return contribAction{}, false
	}
	switch fields[0] {
	case "due", "owed":
		return contribAction{Status: true}, true
	case "contrib", "contribute", "contribution":
	default:
		return contribAction{}, false
	}
	rest := fields[1:]
	if len(rest) == 0 || rest[0] == "status" || rest[0] == "due" || rest[0] == "owed" {
		return contribAction{Status: true}, true
	}
	kind := models.ContributionKindCash
	switch rest[0] {
	case "debt", "credit":
		kind = models.ContributionKindDebt
		rest = rest[1:]
	case "cash":
		rest = rest[1:]
	}
	if len(rest) == 0 {
		return contribAction{}, false
	}
	amt, ok := parseTHBToken(rest[0])
	if !ok {
		return contribAction{}, false
	}
	month := ""
	if len(rest) > 1 {
		if _, err := time.Parse("2006-01", rest[1]); err == nil {
			month = rest[1]
		}
	}
	return contribAction{Kind: kind, AmountTHB: amt, Month: month}, true
}

func parseTHBToken(s string) (float64, bool) {
	s = strings.ReplaceAll(s, ",", "")
	n, err := strconv.ParseFloat(s, 64)
	if err != nil || n <= 0 {
		return 0, false
	}
	return n, true
}

func formatSatangTHB(satang int64) string {
	return strconv.FormatFloat(float64(satang)/100, 'f', 2, 64)
}

func (r *Router) handleContribute(ctx context.Context, ident *models.LineIdentity, lineUserID, chatID string, cmd contribAction) (string, error) {
	member, err := r.linkedMember(ctx, ident)
	if err != nil {
		return "", err
	}
	if member == nil {
		return "I don't know who you are yet. Reply with /iam first.", nil
	}
	if cmd.Status {
		month := cmd.Month
		if month == "" {
			month = tz.Month()
		}
		return r.contribStatus(ctx, member, month)
	}
	month := cmd.Month
	if month == "" {
		month = tz.Month()
	}
	kind := cmd.Kind
	if kind == "" {
		kind = models.ContributionKindCash
	}
	draft := ContribDraft{
		MemberID:     member.ID.String(),
		AmountSatang: int64(cmd.AmountTHB * 100),
		Kind:         kind,
		Month:        month,
	}
	_, err = r.Svc.Repo().SavePending(ctx, lineUserID, chatID, "contribution", draft, time.Now().Add(15*time.Minute))
	if err != nil {
		return "", err
	}
	label := "cash"
	if kind == models.ContributionKindDebt {
		label = "paid via debt"
	}
	return fmt.Sprintf("Confirm %s contribution of THB %.2f for %s (%s)? Reply yes or no.", label, cmd.AmountTHB, month, member.Name), nil
}

func (r *Router) contribStatus(ctx context.Context, member *models.Member, month string) (string, error) {
	if month == "" {
		month = tz.Month()
	}
	report, err := r.Svc.ContributionReport(ctx, month)
	if err != nil {
		return "", err
	}
	return formatContribMe(member, month, report), nil
}

func (r *Router) confirmContribution(ctx context.Context, payload []byte) (string, error) {
	var d ContribDraft
	if err := json.Unmarshal(payload, &d); err != nil {
		return "Could not read pending contribution.", nil
	}
	memberID, err := uuid.Parse(d.MemberID)
	if err != nil {
		return "Could not read pending contribution.", nil
	}
	_, err = r.Svc.CreateContribution(ctx, service.CreateContributionRequest{
		MemberID:          memberID,
		Kind:              d.Kind,
		ContributionMonth: d.Month,
		AmountSatang:      d.AmountSatang,
	})
	if err != nil {
		return "Failed to save contribution: " + err.Error(), nil
	}
	label := "Cash"
	if d.Kind == models.ContributionKindDebt {
		label = "Paid via debt"
	}
	return fmt.Sprintf("%s contribution saved for %s.", label, d.Month), nil
}
