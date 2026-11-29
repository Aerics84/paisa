package goal

import (
	"time"

	"github.com/ananthakumaran/paisa/internal/accounting"
	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/ananthakumaran/paisa/internal/query"
	"github.com/ananthakumaran/paisa/internal/server/assets"
	"github.com/ananthakumaran/paisa/internal/service"
	"github.com/ananthakumaran/paisa/internal/utils"
	"github.com/samber/lo"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

const retirementContributionWindowMonths = 12

func getRetirementSummary(db *gorm.DB, ps []posting.Posting, conf config.RetirementGoal) GoalSummary {
	savings := accounting.FilterByGlob(ps, conf.Savings)
	savingsTotal := accounting.CurrentBalance(savings)

	yearlyExpenses := decimal.NewFromFloat(conf.YearlyExpenses)
	if !(yearlyExpenses.GreaterThan(decimal.Zero)) {
		yearlyExpenses = calculateAverageExpense(db, conf)
	}

	target := yearlyExpenses.Div(decimal.NewFromFloat(conf.SWR)).Mul(decimal.NewFromFloat(100))

	return GoalSummary{
		Type:     "retirement",
		Id:       "retirement-" + conf.Name,
		Name:     conf.Name,
		Current:  savingsTotal,
		Target:   target,
		Icon:     conf.Icon,
		Priority: conf.Priority,
	}
}

func calculateAverageExpense(db *gorm.DB, conf config.RetirementGoal) decimal.Decimal {
	now := utils.Now()
	end := utils.BeginningOfMonth(now)
	start := end.AddDate(-2, 0, 0)
	expenses := accounting.FilterByGlob(query.Init(db).UntilToday().Like("Expenses:%").Where("date between ? AND ?", start, end).All(), conf.Expenses)
	if len(expenses) == 0 {
		return decimal.Zero
	}

	earliest := expenses[0].Date
	for _, p := range expenses[1:] {
		if p.Date.Before(earliest) {
			earliest = p.Date
		}
	}
	months := completeMonthsBetween(earliest, end)
	if months <= 0 {
		months = 1
	}
	total := utils.SumBy(expenses, func(p posting.Posting) decimal.Decimal { return p.Amount })
	return total.Mul(decimal.NewFromInt(12)).Div(decimal.NewFromInt(int64(months)))
}

// completeMonthsBetween counts the complete months from the first recorded
// posting to the end of the averaging window. Dividing by a fixed two years
// understates the target by a multiple for a young ledger.
func completeMonthsBetween(from time.Time, end time.Time) int {
	months := (end.Year()-from.Year())*12 + int(end.Month()-from.Month())
	if months < 0 {
		return 0
	}
	return months
}

func calculateMonthlyContribution(postings []posting.Posting, current time.Time) decimal.Decimal {
	end := utils.BeginningOfMonth(current)
	start := end.AddDate(0, -retirementContributionWindowMonths, 0)

	windowPostings := lo.Filter(postings, func(p posting.Posting, _ int) bool {
		return (p.Date.Equal(start) || p.Date.After(start)) &&
			p.Date.Before(end) &&
			p.Amount.GreaterThan(decimal.Zero)
	})

	total := utils.SumBy(windowPostings, func(p posting.Posting) decimal.Decimal {
		return p.Amount
	})

	return total.Div(decimal.NewFromInt(retirementContributionWindowMonths))
}

func getRetirementDetail(db *gorm.DB, conf config.RetirementGoal) RetirementGoalDetail {
	savings := accounting.FilterByGlob(query.Init(db).UntilToday().Like("Assets:%").All(), conf.Savings)
	savings = service.PopulateMarketPrice(db, savings)
	savingsWithCapitalGains := accounting.FilterByGlob(query.Init(db).UntilToday().Like("Assets:%", "Income:CapitalGains:%").All(), conf.Savings)
	savingsWithCapitalGains = service.PopulateMarketPrice(db, savingsWithCapitalGains)
	savingsTotal := accounting.CurrentBalance(savings)
	investmentPostings := make([]posting.Posting, 0, len(savings))
	for _, p := range savings {
		if !service.IsInterest(db, p) {
			investmentPostings = append(investmentPostings, p)
		}
	}
	investmentTotal := accounting.CostBalance(investmentPostings)
	gainsTotal := savingsTotal.Sub(investmentTotal)

	yearlyExpenses := decimal.NewFromFloat(conf.YearlyExpenses)
	if !(yearlyExpenses.GreaterThan(decimal.Zero)) {
		yearlyExpenses = calculateAverageExpense(db, conf)
	}

	targetSavings := yearlyExpenses.Div(decimal.NewFromFloat(conf.SWR)).Mul(decimal.NewFromFloat(100))
	monthlyContribution := calculateMonthlyContribution(savings, utils.Now())
	forecastRate := 0.0
	balances := assets.ComputeBreakdowns(db, savingsWithCapitalGains, false)

	return RetirementGoalDetail{
		Type:                "retirement",
		Name:                conf.Name,
		Icon:                conf.Icon,
		SavingsTimeline:     nonNilPoints(accounting.RunningBalance(db, savings)),
		SavingsTotal:        savingsTotal,
		InvestmentTotal:     investmentTotal,
		GainTotal:           gainsTotal,
		TargetSavings:       targetSavings,
		MonthlyContribution: monthlyContribution,
		ForecastRate:        forecastRate,
		SWR:                 conf.SWR,
		YearlyExpense:       yearlyExpenses,
		XIRR:                service.XIRR(db, savingsWithCapitalGains),
		Postings:            nonNilPostings(savingsWithCapitalGains),
		Balances:            balances,
		Intelligence:        analyze("retirement", savingsTotal, targetSavings, "", 0, 0, nil),
	}
}
