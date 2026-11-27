package funding

import "github.com/google/uuid"

const (
	FamilyChecking = "family_checking"
	FamilyCredit   = "family_credit"
	Personal       = "personal"
)

func NormalizeDefault(s string) string {
	if s == FamilyChecking {
		return FamilyChecking
	}
	return Personal
}

func NormalizePaidFrom(s string) string {
	switch s {
	case FamilyChecking, FamilyCredit, Personal:
		return s
	default:
		return ""
	}
}

type Accounts struct {
	Checking *uuid.UUID
	Credit   *uuid.UUID
}

type Result struct {
	IsJoint        bool
	PaidByMemberID *uuid.UUID
	AccountID      *uuid.UUID
}

// ResolveFunding maps who funded a family expense.
// paidFrom empty uses memberDefault. Split is handled by the caller (IsJoint false).
func ResolveFunding(paidFrom, memberDefault string, memberID *uuid.UUID, accts Accounts) Result {
	src := NormalizePaidFrom(paidFrom)
	if src == "" {
		src = NormalizeDefault(memberDefault)
	}
	switch src {
	case FamilyChecking:
		return Result{IsJoint: true, AccountID: accts.Checking}
	case FamilyCredit:
		return Result{IsJoint: true, AccountID: accts.Credit}
	default:
		return Result{IsJoint: true, PaidByMemberID: memberID}
	}
}
