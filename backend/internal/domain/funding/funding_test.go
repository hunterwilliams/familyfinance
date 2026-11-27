package funding_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/hunterwilliams/familyfinance/internal/domain/funding"
	"github.com/stretchr/testify/assert"
)

func TestResolveFunding_UsesMemberDefaultWhenEmpty(t *testing.T) {
	member := uuid.New()
	checking := uuid.New()
	accts := funding.Accounts{Checking: &checking}

	family := funding.ResolveFunding("", funding.FamilyChecking, &member, accts)
	assert.True(t, family.IsJoint)
	assert.Nil(t, family.PaidByMemberID)
	assert.Equal(t, &checking, family.AccountID)

	personal := funding.ResolveFunding("", funding.Personal, &member, accts)
	assert.True(t, personal.IsJoint)
	assert.Equal(t, &member, personal.PaidByMemberID)
	assert.Nil(t, personal.AccountID)
}

func TestResolveFunding_ExplicitOverridesDefault(t *testing.T) {
	member := uuid.New()
	checking := uuid.New()
	credit := uuid.New()
	accts := funding.Accounts{Checking: &checking, Credit: &credit}

	got := funding.ResolveFunding(funding.FamilyCredit, funding.Personal, &member, accts)
	assert.Nil(t, got.PaidByMemberID)
	assert.Equal(t, &credit, got.AccountID)

	paid := funding.ResolveFunding(funding.Personal, funding.FamilyChecking, &member, accts)
	assert.Equal(t, &member, paid.PaidByMemberID)
	assert.Nil(t, paid.AccountID)
}
