package services

import (
	"fmt"
	"github.com/shopspring/decimal"
	"regexp"
	"sort"
	"time"
	"vault/internal/models"
)

type Metric struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Current   int64  `json:"current"`
	Target    int64  `json:"target"`
	Remaining int64  `json:"remaining"`
	Percent   string `json:"percent"`
	Status    string `json:"status"`
}
type Point struct {
	Month           string `json:"month"`
	Income          int64  `json:"income"`
	Expenses        int64  `json:"expenses"`
	Contributions   int64  `json:"contributions"`
	Savings         int64  `json:"savings"`
	Investments     int64  `json:"investments"`
	SavingsBalance  int64  `json:"savings_balance"`
	InvestmentValue int64  `json:"investment_value"`
}
type Group struct {
	Name   string `json:"name"`
	Amount int64  `json:"amount"`
}
type Holding struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Contributions int64  `json:"contributions"`
	Withdrawals   int64  `json:"withdrawals"`
	Value         int64  `json:"value"`
	TotalGain     int64  `json:"total_gain"`
	Unrealized    *int64 `json:"unrealized"`
	Realized      *int64 `json:"realized"`
}
type Report struct {
	AsOf                    string           `json:"as_of"`
	Income                  int64            `json:"income"`
	Expenses                int64            `json:"expenses"`
	Net                     int64            `json:"net"`
	Assets                  int64            `json:"assets"`
	Spending                int64            `json:"spending"`
	Savings                 int64            `json:"savings"`
	Emergency               int64            `json:"emergency"`
	Investments             int64            `json:"investments"`
	Gain                    int64            `json:"gain"`
	Contributions           int64            `json:"contributions"`
	SavingsContributions    int64            `json:"savings_contributions"`
	SavingsWithdrawals      int64            `json:"savings_withdrawals"`
	InvestmentContributions int64            `json:"investment_contributions"`
	Necessary               int64            `json:"necessary"`
	Unnecessary             int64            `json:"unnecessary"`
	Balances                map[string]int64 `json:"balances"`
	Goals                   []Metric         `json:"goals"`
	Budgets                 []Metric         `json:"budgets"`
	Holdings                []Holding        `json:"holdings"`
	Trend                   []Point          `json:"trend"`
	Categories              []Group          `json:"categories"`
	Merchants               []Group          `json:"merchants"`
	IncomeCategories        []Group          `json:"income_categories"`
	Phase                   *models.Phase    `json:"phase"`
	Planned                 int64            `json:"planned"`
	PlannedCumulative       int64            `json:"planned_cumulative"`
	ActualCumulative        int64            `json:"actual_cumulative"`
}

func designated(k string) bool { return k == "savings" || k == "emergency" || k == "investment" }
func id(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}
func Percentage(n, d int64) string {
	if d == 0 {
		return "0"
	}
	return decimal.NewFromInt(n).Mul(decimal.NewFromInt(100)).Div(decimal.NewFromInt(d)).Round(2).String()
}
func progress(id, name string, current, target int64) Metric {
	return Metric{ID: id, Name: name, Current: current, Target: target, Remaining: max(0, target-current), Percent: Percentage(current, target)}
}
func groups(m map[string]int64) []Group {
	out := []Group{}
	for n, v := range m {
		out = append(out, Group{n, v})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Amount == out[j].Amount {
			return out[i].Name < out[j].Name
		}
		return out[i].Amount > out[j].Amount
	})
	return out
}
func aggregate(s models.Snapshot, start, end string) Report {
	r := Report{AsOf: end, Balances: map[string]int64{}, Goals: []Metric{}, Budgets: []Metric{}, Holdings: []Holding{}, Trend: []Point{}}
	kinds := map[string]string{}
	cats := map[string]string{}
	expenseCats := map[string]int64{}
	merchants := map[string]int64{}
	incomeCats := map[string]int64{}
	for _, a := range s.Accounts {
		kinds[a.ID] = a.Kind
		if a.OpeningDate <= end {
			r.Balances[a.ID] = a.Opening
		}
	}
	for _, c := range s.Categories {
		cats[c.ID] = c.Name
	}
	for _, t := range s.Transactions {
		if t.Date > end {
			continue
		}
		src, dst := id(t.Source), id(t.Destination)
		if src != "" {
			r.Balances[src] -= t.Amount
		}
		if dst != "" {
			r.Balances[dst] += t.Amount
		}
		if t.Date < start {
			continue
		}
		switch t.Kind {
		case "income":
			r.Income += t.Amount
			incomeCats[cats[id(t.Category)]] += t.Amount
		case "expense":
			r.Expenses += t.Amount
			expenseCats[cats[id(t.Category)]] += t.Amount
			if t.Merchant != "" {
				merchants[t.Merchant] += t.Amount
			}
			if id(t.Classification) == "necessary" {
				r.Necessary += t.Amount
			} else {
				r.Unnecessary += t.Amount
			}
		}
		if designated(kinds[dst]) && !designated(kinds[src]) {
			r.Contributions += t.Amount
		}
		if designated(kinds[src]) && !designated(kinds[dst]) {
			r.Contributions -= t.Amount
		}
		if kinds[dst] == "savings" && kinds[src] != "savings" {
			r.SavingsContributions += t.Amount
		}
		if kinds[src] == "savings" && kinds[dst] != "savings" {
			r.SavingsWithdrawals += t.Amount
		}
		if kinds[dst] == "investment" && kinds[src] != "investment" {
			r.InvestmentContributions += t.Amount
		}
		if kinds[src] == "investment" && kinds[dst] != "investment" {
			r.InvestmentContributions -= t.Amount
		}
	}
	values := map[string]int64{}
	for a, v := range r.Balances {
		values[a] = v
	}
	for _, h := range s.Investments {
		value := r.Balances[h.AccountID]
		latest := ""
		for _, v := range s.Valuations {
			if v.InvestmentID == h.ID && v.Date <= end && v.Date >= latest {
				latest = v.Date
				value = v.Amount
			}
		}
		if latest != "" {
			for _, t := range s.Transactions {
				if t.Date > latest && t.Date <= end {
					if id(t.Destination) == h.AccountID {
						value += t.Amount
					}
					if id(t.Source) == h.AccountID {
						value -= t.Amount
					}
				}
			}
		}
		x := Holding{ID: h.ID, Name: h.Name, Value: value}
		for _, a := range s.Accounts {
			if a.ID == h.AccountID && a.OpeningDate <= end {
				x.Contributions = a.Opening
			}
		}
		for _, t := range s.Transactions {
			if t.Date <= end {
				if id(t.Destination) == h.AccountID {
					x.Contributions += t.Amount
				}
				if id(t.Source) == h.AccountID {
					x.Withdrawals += t.Amount
				}
			}
		}
		x.TotalGain = x.Value + x.Withdrawals - x.Contributions
		if x.Withdrawals == 0 {
			g := x.TotalGain
			x.Unrealized = &g
		}
		values[h.AccountID] = value
		r.Gain += x.TotalGain
		r.Holdings = append(r.Holdings, x)
	}
	for a, v := range values {
		r.Assets += v
		switch kinds[a] {
		case "spending", "cash":
			r.Spending += v
		case "savings":
			r.Savings += v
		case "emergency":
			r.Emergency += v
		case "investment":
			r.Investments += v
		}
	}
	r.Net = r.Income - r.Expenses
	r.Categories = groups(expenseCats)
	r.Merchants = groups(merchants)
	r.IncomeCategories = groups(incomeCats)
	for _, g := range s.Goals {
		current := r.Assets
		if g.Kind == "emergency" {
			current = r.Emergency
		}
		if g.Kind == "monthly_contribution" {
			current = r.Contributions
		}
		m := progress(g.ID, g.Name, current, g.Target)
		if end < g.Start {
			m.Status = "upcoming"
		} else if end > g.Deadline {
			m.Status = "ended"
		} else {
			m.Status = "active"
		}
		r.Goals = append(r.Goals, m)
	}
	for _, b := range s.Budgets {
		if b.Month[:7] != start[:7] {
			continue
		}
		var spent int64
		for _, t := range s.Transactions {
			if t.Kind == "expense" && t.Date >= start && t.Date <= end && (b.Category == nil || id(t.Category) == id(b.Category)) && (!b.Unnecessary || id(t.Classification) == "unnecessary") {
				spent += t.Amount
			}
		}
		m := progress(b.ID, b.Name, spent, b.Amount)
		m.Remaining = b.Amount - spent
		m.Status = "within budget"
		if spent > b.Amount {
			m.Status = "exceeded"
		} else if spent == b.Amount {
			m.Status = "limit reached"
		} else if decimal.NewFromInt(spent).Mul(decimal.NewFromInt(100)).GreaterThanOrEqual(decimal.NewFromInt(b.Amount).Mul(decimal.NewFromInt(b.Warning))) {
			m.Status = "approaching limit"
		}
		r.Budgets = append(r.Budgets, m)
	}
	for i := range s.Phases {
		p := s.Phases[i]
		if p.Start <= end && p.End >= end {
			r.Phase = &p
			r.Planned = p.Savings + p.Investments
		}
	}
	return r
}
func BuildReport(s models.Snapshot, month string) (Report, error) {
	d, err := time.Parse("2006-01", month)
	if err != nil {
		return Report{}, fmt.Errorf("month must be YYYY-MM")
	}
	start := d.Format("2006-01-02")
	end := d.AddDate(0, 1, -1).Format("2006-01-02")
	r := aggregate(s, start, end)
	for i := 1; i <= 12; i++ {
		m := time.Date(d.Year(), time.Month(i), 1, 0, 0, 0, 0, time.UTC)
		x := aggregate(s, m.Format("2006-01-02"), m.AddDate(0, 1, -1).Format("2006-01-02"))
		r.Trend = append(r.Trend, Point{m.Format("2006-01"), x.Income, x.Expenses, x.Contributions, x.SavingsContributions - x.SavingsWithdrawals, x.InvestmentContributions, x.Savings, x.Investments})
		if i <= int(d.Month()) {
			r.ActualCumulative += x.Contributions
		}
		for _, p := range s.Phases {
			if p.Start <= m.AddDate(0, 1, -1).Format("2006-01-02") && p.End >= m.Format("2006-01-02") && i <= int(d.Month()) {
				r.PlannedCumulative += p.Savings + p.Investments
			}
		}
	}
	return r, nil
}

type ProjectionInput struct {
	Initial int64  `json:"initial"`
	Monthly int64  `json:"monthly"`
	Rate    string `json:"annual_rate"`
	Months  int64  `json:"months"`
}
type Projection struct {
	Contributed int64  `json:"contributed"`
	Future      int64  `json:"future"`
	Profit      int64  `json:"profit"`
	Assumption  string `json:"assumption"`
}

var ratePattern = regexp.MustCompile(`^-?[0-9]{1,3}(\.[0-9]{1,8})?$`)

func Calculate(p ProjectionInput) (Projection, error) {
	if !ratePattern.MatchString(p.Rate) {
		return Projection{}, fmt.Errorf("annual rate must be a plain decimal with up to eight decimal places")
	}
	rate, e := decimal.NewFromString(p.Rate)
	if e != nil || len(p.Rate) > 20 || rate.LessThanOrEqual(decimal.NewFromInt(-100)) || rate.GreaterThan(decimal.NewFromInt(100)) || p.Initial < 0 || p.Monthly < 0 || p.Initial > 1000000000000 || p.Monthly > 1000000000000 || p.Months < 1 || p.Months > 600 {
		return Projection{}, fmt.Errorf("use nonnegative amounts, 1–600 months and annual rate greater than -100 and at most 100")
	}
	// Nominal annual rate / 12. End-of-month contributions; decimal arithmetic, final rounding only.
	factor := decimal.NewFromInt(1).Add(rate.Div(decimal.NewFromInt(1200)))
	v := decimal.NewFromInt(p.Initial)
	for i := int64(0); i < p.Months; i++ {
		v = v.Mul(factor).Add(decimal.NewFromInt(p.Monthly)).Round(12)
	}
	if v.GreaterThan(decimal.NewFromInt(9000000000000000)) {
		return Projection{}, fmt.Errorf("projection exceeds supported display range")
	}
	c := p.Initial + p.Monthly*p.Months
	f := v.Round(0).IntPart()
	return Projection{c, f, f - c, "Hypothetical projection. Nominal annual rate divided by 12; contributions at month end. Rounded to paise at the end. No fees, taxes or inflation."}, nil
}
func NextDue(current, anchor, frequency string) (string, error) {
	d, e := time.Parse("2006-01-02", current)
	if e != nil {
		return "", e
	}
	a, e := time.Parse("2006-01-02", anchor)
	if e != nil {
		return "", e
	}
	if frequency == "weekly" {
		return d.AddDate(0, 0, 7).Format("2006-01-02"), nil
	}
	y, m := d.Year(), d.Month()+1
	if frequency == "yearly" {
		y++
		m = a.Month()
	}
	first := time.Date(y, m, 1, 0, 0, 0, 0, time.UTC)
	last := first.AddDate(0, 1, -1).Day()
	return time.Date(first.Year(), first.Month(), min(a.Day(), last), 0, 0, 0, 0, time.UTC).Format("2006-01-02"), nil
}

func BuildAnnual(s models.Snapshot, year string, trend []Point) Report {
	r := aggregate(s, year+"-01-01", year+"-12-31")
	r.Trend = trend
	r.Budgets = []Metric{}
	for _, p := range trend {
		d, _ := time.Parse("2006-01", p.Month)
		month := aggregate(s, p.Month+"-01", d.AddDate(0, 1, -1).Format("2006-01-02"))
		for _, budget := range month.Budgets {
			budget.Name = p.Month + " · " + budget.Name
			r.Budgets = append(r.Budgets, budget)
		}
	}
	return r
}
