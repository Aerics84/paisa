package server

import (
	"sort"

	"github.com/ananthakumaran/paisa/internal/accounting"
	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/ananthakumaran/paisa/internal/model/transaction"
	"github.com/ananthakumaran/paisa/internal/query"

	"gorm.io/gorm"
)

func GetTransactions(db *gorm.DB) TransactionResponse {
	postings := query.Init(db).Desc().All()
	transactions := transaction.Build(postings)

	sort.Slice(transactions, func(i, j int) bool { return transactions[i].ID > transactions[j].ID })
	sort.SliceStable(transactions, func(i, j int) bool { return transactions[i].Date.After(transactions[j].Date) })

	return TransactionResponse{Transactions: transactions}
}

func GetBalancedPostings(db *gorm.DB) BalanceResponse {
	postings := query.Init(db).Desc().All()
	transactions := transaction.Build(postings)
	balancePostings := accounting.BuildBalancedPostings(transactions)

	return BalanceResponse{BalancedPostings: balancePostings}
}

func GetLatestTransactions(db *gorm.DB) []transaction.Transaction {
	// Limit transactions, not postings. Limiting the posting rows truncates the
	// oldest transaction in the window and renders it with missing legs.
	var ids []string
	db.Model(&posting.Posting{}).
		Where("forecast = ?", false).
		Select("transaction_id").
		Group("transaction_id").
		Order("max(date) desc").
		Limit(200).
		Pluck("transaction_id", &ids)
	if len(ids) == 0 {
		return []transaction.Transaction{}
	}

	postings := query.Init(db).Where("transaction_id in ?", ids).Desc().All()
	transactions := transaction.Build(postings)

	sort.Slice(transactions, func(i, j int) bool { return transactions[i].ID > transactions[j].ID })
	sort.SliceStable(transactions, func(i, j int) bool { return transactions[i].Date.After(transactions[j].Date) })

	return transactions
}
