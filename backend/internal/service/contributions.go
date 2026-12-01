package service

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/hunterwilliams/familyfinance/internal/domain/contribution"
	"github.com/hunterwilliams/familyfinance/internal/domain/tz"
	"github.com/hunterwilliams/familyfinance/internal/models"
	"github.com/hunterwilliams/familyfinance/internal/repository"
	"github.com/jackc/pgx/v5"
)

type ContributionMember struct {
	MemberID            string `json:"member_id"`
	DesiredSatang       int64  `json:"desired_satang"`
	FallbackSatang      int64  `json:"fallback_satang"`
	UsesMonthTarget     bool   `json:"uses_month_target"`
	UsesDefault         bool   `json:"uses_default"`
	CashSatang          int64  `json:"cash_satang"`
	DebtSatang          int64  `json:"debt_satang"`
	AppliedCreditSatang int64  `json:"applied_credit_satang"`
	OutstandingSatang   int64  `json:"outstanding_satang"`
	OverpaidSatang      int64  `json:"overpaid_satang"`
	OverallCash         int64  `json:"overall_cash"`
	OverallDebt         int64  `json:"overall_debt"`
	OverallDesired      int64  `json:"overall_desired"`
	OverallOutstanding  int64  `json:"overall_outstanding"`
}

type ContributionMonthSummary struct {
	Month             string `json:"month"`
	DesiredSatang     int64  `json:"desired_satang"`
	CashSatang        int64  `json:"cash_satang"`
	DebtSatang        int64  `json:"debt_satang"`
	OutstandingSatang int64  `json:"outstanding_satang"`
}

type ContributionLineDTO struct {
	ID                uuid.UUID  `json:"id"`
	MemberID          uuid.UUID  `json:"member_id"`
	Kind              string     `json:"kind"`
	AmountSatang      int64      `json:"amount_satang"`
	AccountID         *uuid.UUID `json:"account_id,omitempty"`
	Note              string     `json:"note,omitempty"`
	ContributionMonth string     `json:"contribution_month"`
}

type ContributionReport struct {
	Month                            string                     `json:"month"`
	StartMonth                       string                     `json:"start_month"`
	DefaultMonthlyContributionSatang int64                      `json:"default_monthly_contribution_satang"`
	OverallCash                      int64                      `json:"overall_cash"`
	OverallDebt                      int64                      `json:"overall_debt"`
	OverallDesired                   int64                      `json:"overall_desired"`
	OverallOutstanding               int64                      `json:"overall_outstanding"`
	Members                          []ContributionMember       `json:"members"`
	History                          []ContributionMonthSummary `json:"history"`
	Lines                            []ContributionLineDTO      `json:"lines"`
}

type ContributionSettings struct {
	DefaultMonthlyContributionSatang int64  `json:"default_monthly_contribution_satang"`
	StartMonth                       string `json:"start_month"`
}

func (s *Service) ContributionReport(ctx context.Context, month string) (ContributionReport, error) {
	h, err := s.EnsureHousehold(ctx)
	if err != nil {
		return ContributionReport{}, err
	}
	view, err := repository.ParseMonth(month)
	if err != nil {
		return ContributionReport{}, err
	}
	now, err := repository.ParseMonth(tz.Month())
	if err != nil {
		return ContributionReport{}, err
	}
	members, err := s.repo.ListMembers(ctx, h.ID)
	if err != nil {
		return ContributionReport{}, err
	}
	rows, err := s.repo.ListContributions(ctx, h.ID)
	if err != nil {
		return ContributionReport{}, err
	}
	targetRows, err := s.repo.ListContributionTargets(ctx, h.ID)
	if err != nil {
		return ContributionReport{}, err
	}

	cfgs := make([]contribution.MemberConfig, 0, len(members))
	for _, m := range members {
		cfgs = append(cfgs, contribution.MemberConfig{ID: m.ID.String()})
	}
	lines := make([]contribution.Line, 0, len(rows))
	for _, c := range rows {
		lines = append(lines, contribution.Line{
			MemberID:     c.MemberID.String(),
			Kind:         c.Kind,
			AmountSatang: c.AmountSatang,
			Month:        c.ContributionMonth,
		})
	}
	targets := make([]contribution.MonthTarget, 0, len(targetRows))
	for _, t := range targetRows {
		targets = append(targets, contribution.MonthTarget{
			MemberID:     t.MemberID.String(),
			Month:        t.ContributionMonth,
			AmountSatang: t.AmountSatang,
		})
	}

	var start time.Time
	startMonth := ""
	if h.ContributionStartMonth != nil {
		start = contribution.FirstOfMonth(*h.ContributionStartMonth)
		startMonth = start.Format("2006-01")
	}

	in := contribution.Input{
		Members:       cfgs,
		DefaultSatang: h.DefaultMonthlyContributionSatang,
		StartMonth:    start,
		ViewMonth:     view,
		NowMonth:      now,
		Lines:         lines,
		Targets:       targets,
	}
	built := contribution.Build(in)
	hist := contribution.History(in)

	outMembers := make([]ContributionMember, 0, len(built))
	var overallCash, overallDebt, overallDesired, overallOut int64
	for _, r := range built {
		outMembers = append(outMembers, ContributionMember{
			MemberID:            r.MemberID,
			DesiredSatang:       r.DesiredSatang,
			FallbackSatang:      r.FallbackSatang,
			UsesMonthTarget:     r.UsesMonthTarget,
			UsesDefault:         r.UsesDefault,
			CashSatang:          r.CashSatang,
			DebtSatang:          r.DebtSatang,
			AppliedCreditSatang: r.AppliedCreditSatang,
			OutstandingSatang:   r.OutstandingSatang,
			OverpaidSatang:      r.OverpaidSatang,
			OverallCash:         r.OverallCash,
			OverallDebt:         r.OverallDebt,
			OverallDesired:      r.OverallDesired,
			OverallOutstanding:  r.OverallOutstanding,
		})
		overallCash += r.OverallCash
		overallDebt += r.OverallDebt
		overallDesired += r.OverallDesired
		overallOut += r.OverallOutstanding
	}

	viewStart := contribution.FirstOfMonth(view)
	viewEnd := viewStart.AddDate(0, 1, 0)
	dtos := make([]ContributionLineDTO, 0)
	for _, c := range rows {
		m := contribution.FirstOfMonth(c.ContributionMonth)
		if m.Before(viewStart) || !m.Before(viewEnd) {
			continue
		}
		dtos = append(dtos, ContributionLineDTO{
			ID:                c.ID,
			MemberID:          c.MemberID,
			Kind:              c.Kind,
			AmountSatang:      c.AmountSatang,
			AccountID:         c.AccountID,
			Note:              c.Note,
			ContributionMonth: m.Format("2006-01"),
		})
	}

	if outMembers == nil {
		outMembers = []ContributionMember{}
	}
	history := make([]ContributionMonthSummary, 0, len(hist))
	for _, m := range hist {
		history = append(history, ContributionMonthSummary{
			Month:             m.Month.Format("2006-01"),
			DesiredSatang:     m.DesiredSatang,
			CashSatang:        m.CashSatang,
			DebtSatang:        m.DebtSatang,
			OutstandingSatang: m.OutstandingSatang,
		})
	}

	return ContributionReport{
		Month:                            month,
		StartMonth:                       startMonth,
		DefaultMonthlyContributionSatang: h.DefaultMonthlyContributionSatang,
		OverallCash:                      overallCash,
		OverallDebt:                      overallDebt,
		OverallDesired:                   overallDesired,
		OverallOutstanding:               overallOut,
		Members:                          outMembers,
		History:                          history,
		Lines:                            dtos,
	}, nil
}

func (s *Service) UpdateContributionSettings(ctx context.Context, defaultSatang int64, startMonth string) (ContributionSettings, error) {
	h, err := s.EnsureHousehold(ctx)
	if err != nil {
		return ContributionSettings{}, err
	}
	if defaultSatang < 0 {
		return ContributionSettings{}, fmt.Errorf("default amount must be >= 0")
	}
	var start *time.Time
	if startMonth != "" {
		t, err := repository.ParseMonth(startMonth)
		if err != nil {
			return ContributionSettings{}, err
		}
		t = contribution.FirstOfMonth(t)
		start = &t
	} else if h.ContributionStartMonth != nil {
		t := contribution.FirstOfMonth(*h.ContributionStartMonth)
		start = &t
	} else {
		t, err := repository.ParseMonth(tz.Month())
		if err != nil {
			return ContributionSettings{}, err
		}
		t = contribution.FirstOfMonth(t)
		start = &t
	}
	h, err = s.repo.UpdateHouseholdContributions(ctx, h.ID, defaultSatang, start)
	if err != nil {
		return ContributionSettings{}, err
	}
	out := ContributionSettings{DefaultMonthlyContributionSatang: h.DefaultMonthlyContributionSatang}
	if h.ContributionStartMonth != nil {
		out.StartMonth = contribution.FirstOfMonth(*h.ContributionStartMonth).Format("2006-01")
	}
	return out, nil
}

type CreateContributionRequest struct {
	MemberID          uuid.UUID
	AccountID         *uuid.UUID
	Kind              string
	ContributionMonth string
	AmountSatang      int64
	Note              string
}

func (s *Service) CreateContribution(ctx context.Context, req CreateContributionRequest) (models.Contribution, error) {
	h, err := s.EnsureHousehold(ctx)
	if err != nil {
		return models.Contribution{}, err
	}
	if req.AmountSatang <= 0 {
		return models.Contribution{}, fmt.Errorf("amount_satang must be > 0")
	}
	kind := req.Kind
	if kind == "" {
		kind = models.ContributionKindCash
	}
	if kind != models.ContributionKindCash && kind != models.ContributionKindDebt {
		return models.Contribution{}, fmt.Errorf("kind must be cash or debt")
	}
	month, err := repository.ParseMonth(req.ContributionMonth)
	if err != nil {
		return models.Contribution{}, err
	}
	if _, err := s.repo.GetMember(ctx, h.ID, req.MemberID); err != nil {
		return models.Contribution{}, fmt.Errorf("unknown member")
	}

	accountID := req.AccountID
	if kind == models.ContributionKindDebt {
		accountID = nil
	} else {
		if accountID == nil {
			accounts, err := s.repo.ListAccounts(ctx, h.ID)
			if err != nil {
				return models.Contribution{}, err
			}
			checking, _ := FamilyAccounts(accounts)
			if checking == nil {
				return models.Contribution{}, fmt.Errorf("no joint checking account to record cash against")
			}
			accountID = &checking.ID
		} else if _, err := s.repo.GetAccount(ctx, h.ID, *accountID); err != nil {
			return models.Contribution{}, fmt.Errorf("unknown account")
		}
	}

	return s.repo.CreateContribution(ctx, models.Contribution{
		HouseholdID:       h.ID,
		MemberID:          req.MemberID,
		AccountID:         accountID,
		Kind:              kind,
		ContributionMonth: contribution.FirstOfMonth(month),
		AmountSatang:      req.AmountSatang,
		Note:              req.Note,
	})
}

func (s *Service) SetContributionTarget(ctx context.Context, memberID uuid.UUID, month string, amount *int64) error {
	h, err := s.EnsureHousehold(ctx)
	if err != nil {
		return err
	}
	if _, err := s.repo.GetMember(ctx, h.ID, memberID); err != nil {
		return fmt.Errorf("unknown member")
	}
	m, err := repository.ParseMonth(month)
	if err != nil {
		return err
	}
	m = contribution.FirstOfMonth(m)
	if amount == nil {
		err := s.repo.DeleteContributionTarget(ctx, h.ID, memberID, m)
		if err == pgx.ErrNoRows {
			return nil
		}
		return err
	}
	if *amount < 0 {
		return fmt.Errorf("amount_satang must be >= 0")
	}
	_, err = s.repo.UpsertContributionTarget(ctx, models.ContributionTarget{
		HouseholdID:       h.ID,
		MemberID:          memberID,
		ContributionMonth: m,
		AmountSatang:      *amount,
	})
	return err
}

func (s *Service) DeleteContribution(ctx context.Context, id uuid.UUID) error {
	h, err := s.EnsureHousehold(ctx)
	if err != nil {
		return err
	}
	err = s.repo.DeleteContribution(ctx, h.ID, id)
	if err == pgx.ErrNoRows {
		return err
	}
	return err
}
