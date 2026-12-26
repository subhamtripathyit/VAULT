package models

type Account struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Kind        string `json:"kind"`
	Opening     int64  `json:"opening_balance"`
	OpeningDate string `json:"opening_date"`
	Archived    bool   `json:"archived"`
}
type Category struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Archived bool   `json:"archived"`
}
type Transaction struct {
	ID             string  `json:"id"`
	Kind           string  `json:"kind"`
	Amount         int64   `json:"amount"`
	Date           string  `json:"date"`
	Source         *string `json:"source_account_id"`
	Destination    *string `json:"destination_account_id"`
	Category       *string `json:"category_id"`
	Classification *string `json:"classification"`
	Merchant       string  `json:"merchant"`
	Description    string  `json:"description"`
}
type Investment struct {
	ID        string `json:"id"`
	AccountID string `json:"account_id"`
	Name      string `json:"name"`
	Kind      string `json:"kind"`
	Notes     string `json:"notes"`
}
type Valuation struct {
	ID           string `json:"id"`
	InvestmentID string `json:"investment_id"`
	Amount       int64  `json:"amount"`
	Date         string `json:"date"`
}
type Goal struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Target   int64  `json:"target"`
	Start    string `json:"start_date"`
	Deadline string `json:"deadline"`
}
type Budget struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Month       string  `json:"month"`
	Amount      int64   `json:"amount"`
	Category    *string `json:"category_id"`
	Unnecessary bool    `json:"unnecessary_only"`
	Warning     int64   `json:"warning_percent"`
}
type Plan struct {
	InternshipLow  int64  `json:"internship_conservative"`
	InternshipHigh int64  `json:"internship_optimistic"`
	ID             string `json:"id"`
	Name           string `json:"name"`
	Start          string `json:"start_date"`
	End            string `json:"end_date"`
	Target         int64  `json:"annual_target"`
}
type Phase struct {
	ID          string `json:"id"`
	PlanID      string `json:"plan_id"`
	Name        string `json:"name"`
	Start       string `json:"start_date"`
	End         string `json:"end_date"`
	Savings     int64  `json:"monthly_savings"`
	Investments int64  `json:"monthly_investments"`
}
type Recurring struct {
	ID             string  `json:"id"`
	Name           string  `json:"name"`
	Kind           string  `json:"kind"`
	Amount         int64   `json:"amount"`
	CategoryID     string  `json:"category_id"`
	AccountID      string  `json:"account_id"`
	Classification *string `json:"classification"`
	Frequency      string  `json:"frequency"`
	Start          string  `json:"start_date"`
	End            *string `json:"end_date"`
	Next           string  `json:"next_due_date"`
	Active         bool    `json:"active"`
}
type Snapshot struct {
	Accounts     []Account     `json:"accounts"`
	Categories   []Category    `json:"categories"`
	Transactions []Transaction `json:"transactions"`
	Investments  []Investment  `json:"investments"`
	Valuations   []Valuation   `json:"valuations"`
	Goals        []Goal        `json:"goals"`
	Budgets      []Budget      `json:"budgets"`
	Plans        []Plan        `json:"plans"`
	Phases       []Phase       `json:"phases"`
	Recurring    []Recurring   `json:"recurring_transactions"`
}
