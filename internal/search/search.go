package search

import (
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/qdxiao/ddk/internal/model"
)

type result struct {
	session model.Session
	score   int
}

func Sessions(sessions []model.Session, query string, includeArchived bool) []model.Session {
	query = normalize(query)
	results := make([]result, 0, len(sessions))
	for _, session := range sessions {
		if !includeArchived && session.Status == "archived" {
			continue
		}
		score, ok := score(session, query)
		if ok {
			results = append(results, result{session: session, score: score})
		}
	}
	sort.SliceStable(results, func(i, j int) bool {
		if results[i].score != results[j].score {
			return results[i].score > results[j].score
		}
		if results[i].session.Favorite != results[j].session.Favorite {
			return results[i].session.Favorite
		}
		pi, pj := model.PriorityRank(results[i].session.Priority), model.PriorityRank(results[j].session.Priority)
		if pi != pj {
			return pi < pj
		}
		ti, tj := recency(results[i].session), recency(results[j].session)
		return ti.After(tj)
	})
	out := make([]model.Session, len(results))
	for i := range results {
		out[i] = results[i].session
	}
	return out
}

func score(s model.Session, query string) (int, bool) {
	if query == "" {
		return 1, true
	}
	id, title := normalize(s.SessionID), normalize(s.Title)
	if id == query {
		return 1000, true
	}
	if title == query {
		return 900, true
	}
	if strings.HasPrefix(title, query) {
		return 800, true
	}
	if strings.Contains(title, query) {
		return 700, true
	}
	for _, tag := range s.Tags {
		if strings.Contains(normalize(tag), query) {
			return 600, true
		}
	}
	if strings.Contains(normalize(s.Description), query) {
		return 500, true
	}
	if strings.Contains(normalize(filepath.Base(s.CWD)), query) || strings.Contains(normalize(s.CWD), query) {
		return 400, true
	}
	haystack := title + " " + normalize(s.Provider) + " " + normalize(s.Description) + " " + normalize(strings.Join(s.Tags, " "))
	if subsequence(haystack, query) {
		return 100, true
	}
	return 0, false
}

func normalize(value string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return ' '
		}
		return unicode.ToLower(r)
	}, strings.TrimSpace(value))
}

func subsequence(value, query string) bool {
	q := []rune(query)
	if len(q) == 0 {
		return true
	}
	i := 0
	for _, r := range []rune(value) {
		if r == q[i] {
			i++
			if i == len(q) {
				return true
			}
		}
	}
	return false
}

func recency(s model.Session) time.Time {
	if !s.LastOpenedAt.IsZero() {
		return s.LastOpenedAt
	}
	if !s.UpdatedAt.IsZero() {
		return s.UpdatedAt
	}
	return s.CreatedAt
}
