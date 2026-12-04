package bot

import (
	"testing"

	"github.com/google/uuid"
	"github.com/hunterwilliams/familyfinance/internal/domain/funding"
	"github.com/hunterwilliams/familyfinance/internal/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParsePayCommand(t *testing.T) {
	from, ok := parsePayCommand("/pay family")
	assert.True(t, ok)
	assert.Equal(t, funding.FamilyChecking, from)

	from, ok = parsePayCommand("/default personal")
	assert.True(t, ok)
	assert.Equal(t, funding.Personal, from)

	_, ok = parsePayCommand("spent 350")
	assert.False(t, ok)

	_, ok = parsePayCommand("paid from hunter scb")
	assert.False(t, ok)
}

func TestApplyFundingPhraseHunterSCB(t *testing.T) {
	hunterID, otherID := uuid.New(), uuid.New()
	hunter := models.Member{ID: hunterID, Name: "Hunter"}
	other := models.Member{ID: otherID, Name: "Partner"}
	personal := models.Account{
		ID:          uuid.New(),
		MemberID:    &hunterID,
		Name:        "SCB debit",
		Type:        models.AccountPersonal,
		Institution: "SCB",
	}
	joint := models.Account{ID: uuid.New(), Name: "SCB Joint Checking", Type: models.AccountJointChecking, Institution: "SCB"}
	members := []models.Member{hunter, other}
	accounts := []models.Account{personal, joint}

	d := ExpenseDraft{IsJoint: true, Description: "groceries", Date: "2026-12-04", AmountSatang: 87800}
	next, ok := applyFundingPhrase(d, "hunter scb", &other, members, accounts)
	require.True(t, ok)
	assert.Equal(t, hunterID.String(), next.PaidByMemberID)
	assert.Equal(t, personal.ID.String(), next.AccountID)

	next, ok = applyFundingPhrase(d, "family scb", &hunter, members, accounts)
	require.True(t, ok)
	assert.Equal(t, "", next.PaidByMemberID)
	assert.Equal(t, joint.ID.String(), next.AccountID)

	next, ok = applyFundingPhrase(d, "my scb", &hunter, members, accounts)
	require.True(t, ok)
	assert.Equal(t, hunterID.String(), next.PaidByMemberID)
	assert.Equal(t, personal.ID.String(), next.AccountID)

	next, ok = applyFundingPhrase(d, "scb", &hunter, members, accounts)
	require.True(t, ok)
	assert.Equal(t, hunterID.String(), next.PaidByMemberID)
	assert.Equal(t, personal.ID.String(), next.AccountID)

	next, ok = applyFundingPhrase(d, "me not family checking", &hunter, members, accounts)
	require.True(t, ok)
	assert.Equal(t, hunterID.String(), next.PaidByMemberID)
	assert.Equal(t, "", next.AccountID)

	next, ok = applyFundingPhrase(d, "me", &hunter, members, accounts)
	require.True(t, ok)
	assert.Equal(t, hunterID.String(), next.PaidByMemberID)
}

func TestFundingCatalogIncludesMe(t *testing.T) {
	hunterID := uuid.New()
	hunter := models.Member{ID: hunterID, Name: "Hunter"}
	personal := models.Account{MemberID: &hunterID, Name: "SCB debit", Type: models.AccountPersonal, Institution: "SCB"}
	cat := fundingCatalog(&hunter, []models.Member{hunter}, []models.Account{personal})
	assert.Contains(t, cat, "personal/me")
	assert.Contains(t, cat, "my scb")
	assert.Contains(t, cat, "family_checking")
}

func TestResolveFundingPhraseMissingPersonalSCB(t *testing.T) {
	hunterID := uuid.New()
	hunter := models.Member{ID: hunterID, Name: "Hunter"}
	joint := models.Account{ID: uuid.New(), Name: "SCB Joint Checking", Type: models.AccountJointChecking, Institution: "SCB"}
	d := ExpenseDraft{IsJoint: true, Description: "groceries"}
	_, err := resolveFundingPhrase(d, "my scb", &hunter, []models.Member{hunter}, []models.Account{joint})
	require.NotEmpty(t, err)
	assert.Contains(t, err, "personal SCB")
	assert.Contains(t, err, "Settings")
}
