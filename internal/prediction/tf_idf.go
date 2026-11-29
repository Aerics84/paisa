package prediction

import (
	"fmt"
	"math"
	"regexp"
	"sync"
	"sync/atomic"

	"strings"

	"github.com/ananthakumaran/paisa/internal/model/posting"
	"github.com/ananthakumaran/paisa/internal/query"
	"github.com/gin-gonic/gin"
	"github.com/samber/lo"
	"gorm.io/gorm"
)

type index struct {
	Docs   map[string]map[string]int64 `json:"docs"`
	Tokens map[string]map[string]int64 `json:"tokens"`
}

type tfidfSnapshot struct {
	vector map[string]map[string]float64
	index  index
}

var (
	cache     atomic.Pointer[tfidfSnapshot]
	cacheOnce sync.Mutex
)

func loadVectorCache(db *gorm.DB) *tfidfSnapshot {
	postings := query.Init(db).All()
	idx := buldIndex(postings)

	snapshot := &tfidfSnapshot{
		index:  idx,
		vector: make(map[string]map[string]float64),
	}
	for account := range idx.Docs {
		snapshot.vector[account] = tfidf(account, idx)
	}
	return snapshot
}

func ClearCache() {
	cache.Store(nil)
}

func tfidfSnapshotFor(db *gorm.DB) *tfidfSnapshot {
	if cached := cache.Load(); cached != nil {
		return cached
	}
	cacheOnce.Lock()
	defer cacheOnce.Unlock()
	if cached := cache.Load(); cached != nil {
		return cached
	}
	loaded := loadVectorCache(db)
	cache.Store(loaded)
	return loaded
}

func buldIndex(postings []posting.Posting) index {
	idx := index{
		Docs:   make(map[string]map[string]int64),
		Tokens: make(map[string]map[string]int64),
	}
	for _, p := range postings {
		if idx.Docs[p.Account] == nil {
			idx.Docs[p.Account] = make(map[string]int64)
		}
		for _, token := range tokenize(strings.Join([]string{strings.TrimRight(strings.TrimRight(fmt.Sprintf("%f", p.Amount.InexactFloat64()), "0"), "."), p.Payee}, " ")) {
			if idx.Tokens[token] == nil {
				idx.Tokens[token] = make(map[string]int64)
			}
			idx.Tokens[token][p.Account]++
			idx.Docs[p.Account][token]++
		}
	}
	return idx
}

func tfidf(account string, idx index) map[string]float64 {
	tfidf := make(map[string]float64)
	for token, freq := range idx.Docs[account] {
		tf := float64(freq) / float64(len(idx.Docs[account]))
		idf := math.Log(float64(len(idx.Docs))/(1+float64(len(idx.Tokens[token])))) + 1
		tfidf[token] = tf * idf
	}
	return tfidf
}

func tokenize(s string) []string {
	tokens := regexp.MustCompile("[ .()/:]+").Split(s, -1)
	tokens = lo.Map(tokens, func(s string, _ int) string {
		return strings.ToLower(s)
	})
	return lo.Filter(tokens, func(s string, _ int) bool {
		return strings.TrimSpace(s) != ""
	})
}

func GetTfIdf(db *gorm.DB) gin.H {
	snapshot := tfidfSnapshotFor(db)
	return gin.H{"tf_idf": snapshot.vector, "index": snapshot.index}
}
