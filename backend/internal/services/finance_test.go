package services

import (
	"testing"
	"vault/internal/models"
)

func ptr(s string) *string { return &s }

func TestLedgerAndValuation(t *testing.T) {
	s := models.Snapshot{
		Accounts: []models.Account{
			{ID: "cash", Kind: "spending", Opening: 100000, OpeningDate: "2027-01-01"},
			{ID: "save", Kind: "savings", OpeningDate: "2027-01-01"},
			{ID: "fund", Kind: "investment", OpeningDate: "2027-01-01"},
			{ID: "emergency", Kind: "emergency", Opening: 5000, OpeningDate: "2027-01-01"},
		},
		Investments: []models.Investment{{ID: "holding", AccountID: "fund"}},
		Valuations:  []models.Valuation{{InvestmentID: "holding", Date: "2027-01-06", Amount: 24000}},
		Categories:  []models.Category{{ID: "food", Name: "Food"}},
		Budgets:     []models.Budget{{ID: "b", Month: "2027-01-01", Amount: 25000, Warning: 80}},
		Goals:       []models.Goal{{ID: "g", Kind: "monthly_contribution", Target: 50000, Start: "2027-01-01", Deadline: "2027-12-31"}},
		Transactions: []models.Transaction{
			{Kind: "income", Date: "2027-01-02", Amount: 50000, Destination: ptr("cash")},
			{Kind: "expense", Date: "2027-01-03", Amount: 20000, Source: ptr("cash"), Category: ptr("food"), Classification: ptr("necessary")},
			{Kind: "transfer", Date: "2027-01-04", Amount: 50000, Source: ptr("cash"), Destination: ptr("save")},
			{Kind: "transfer", Date: "2027-01-05", Amount: 20000, Source: ptr("save"), Destination: ptr("fund")},
			{Kind: "transfer", Date: "2027-01-07", Amount: 3000, Source: ptr("fund"), Destination: ptr("cash")},
		},
	}
	got, err := BuildReport(s, "2027-01")
	if err != nil {
		t.Fatal(err)
	}
	if got.Assets != 139000 || got.Income != 50000 || got.Expenses != 20000 || got.Net != 30000 || got.Contributions != 47000 || got.Gain != 4000 || got.Investments != 21000 || got.Emergency != 5000 || got.Savings != 30000 {
		t.Fatalf("unexpected ledger: %+v", got)
	}
	if got.Goals[0].Percent != "94" || got.Budgets[0].Status != "approaching limit" || got.Holdings[0].Unrealized != nil {
		t.Fatalf("unexpected metrics: %+v", got)
	}
	s.Transactions[1].Amount = 25000
	edited, _ := BuildReport(s, "2027-01")
	if edited.Assets != 134000 || edited.Budgets[0].Status != "limit reached" {
		t.Fatal("edit did not update balances and budget")
	}
	s.Transactions = append(s.Transactions[:1], s.Transactions[2:]...)
	deleted, _ := BuildReport(s, "2027-01")
	if deleted.Assets != 159000 || deleted.Expenses != 0 {
		t.Fatal("deletion did not update financial calculations")
	}
}

func TestProjectionAndSchedule(t *testing.T) {
	zero, err := Calculate(ProjectionInput{Initial: 10000, Monthly: 2000, Rate: "0", Months: 12})
	if err != nil || zero.Future != 34000 || zero.Profit != 0 {
		t.Fatalf("zero-rate projection: %+v, %v", zero, err)
	}
	negative, err := Calculate(ProjectionInput{Initial: 10000, Rate: "-12", Months: 1})
	if err != nil || negative.Future != 9900 {
		t.Fatalf("negative-rate projection: %+v, %v", negative, err)
	}
	if _, err = Calculate(ProjectionInput{Initial: -1, Rate: "0", Months: 1}); err == nil {
		t.Fatal("negative initial amount accepted")
	}
	feb, _ := NextDue("2027-01-31", "2027-01-31", "monthly")
	mar, _ := NextDue(feb, "2027-01-31", "monthly")
	if feb != "2027-02-28" || mar != "2027-03-31" {
		t.Fatalf("month-end schedule drifted: %s %s", feb, mar)
	}
}
