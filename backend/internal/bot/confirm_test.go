package bot

import (
	"testing"

	"github.com/google/uuid"
	"github.com/hunterwilliams/familyfinance/internal/models"
	"github.com/stretchr/testify/assert"
)

func TestExpenseConfirmMessage_YouPaid(t *testing.T) {
	id := uuid.New()
	you := models.Member{ID: id, Name: "Hunter"}
	d := ExpenseDraft{IsJoint: true, PaidByMemberID: id.String(), Description: "lunch", Date: "2026-11-27"}
	msg := expenseConfirmMessage(350, d, &you, []models.Member{you}, nil)
	assert.Contains(t, msg, "you paid (SCB will owe you)")
	assert.NotContains(t, msg, "Hunter paid")
}

func TestExpenseConfirmMessage_OtherPaid(t *testing.T) {
	youID, themID := uuid.New(), uuid.New()
	you := models.Member{ID: youID, Name: "Hunter"}
	them := models.Member{ID: themID, Name: "Partner"}
	d := ExpenseDraft{IsJoint: true, PaidByMemberID: themID.String(), Description: "lunch", Date: "2026-11-27"}
	msg := expenseConfirmMessage(350, d, &you, []models.Member{you, them}, nil)
	assert.Contains(t, msg, "Partner paid (SCB will owe Partner)")
	assert.NotContains(t, msg, "owe you")
}

func TestExpenseConfirmMessage_FamilyAccount(t *testing.T) {
	accID := uuid.New()
	d := ExpenseDraft{IsJoint: true, AccountID: accID.String(), Description: "7-Eleven", Date: "2026-11-27"}
	accounts := []models.Account{{ID: accID, Type: models.AccountJointChecking, Name: "SCB"}}
	msg := expenseConfirmMessage(200, d, nil, nil, accounts)
	assert.Contains(t, msg, "paid from family checking (no reimbursement)")
}
