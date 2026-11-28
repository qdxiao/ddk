package search

import (
	"testing"
	"time"

	"github.com/qdxiao/ddk/internal/model"
)

func TestSessionsMatchesChineseDescription(t *testing.T) {
	now := time.Now()
	sessions := []model.Session{
		{SessionID: "one", Title: "订单功能", Description: "实现退款申请和审核", Priority: "P2", Status: "active", UpdatedAt: now},
		{SessionID: "two", Title: "登录修复", Description: "处理 token", Priority: "P0", Status: "active", UpdatedAt: now},
	}
	got := Sessions(sessions, "退款", false)
	if len(got) != 1 || got[0].SessionID != "one" {
		t.Fatalf("unexpected matches: %#v", got)
	}
}

func TestSessionsRanking(t *testing.T) {
	now := time.Now()
	sessions := []model.Session{
		{SessionID: "description", Title: "其他", Description: "退款", Priority: "P0", Status: "active", UpdatedAt: now},
		{SessionID: "title", Title: "退款功能", Priority: "P3", Status: "active", UpdatedAt: now},
		{SessionID: "exact", Title: "退款", Priority: "P3", Status: "active", UpdatedAt: now},
	}
	got := Sessions(sessions, "退款", false)
	if len(got) != 3 || got[0].SessionID != "exact" || got[1].SessionID != "title" {
		t.Fatalf("unexpected order: %#v", got)
	}
}

func TestSessionsExcludesArchived(t *testing.T) {
	sessions := []model.Session{{SessionID: "one", Title: "test", Priority: "P2", Status: "archived"}}
	if got := Sessions(sessions, "", false); len(got) != 0 {
		t.Fatalf("expected no active matches, got %#v", got)
	}
	if got := Sessions(sessions, "", true); len(got) != 1 {
		t.Fatalf("expected archived match, got %#v", got)
	}
}

func TestSessionsRanksFavoriteFirstForEqualMatches(t *testing.T) {
	now := time.Now()
	sessions := []model.Session{
		{SessionID: "normal", Title: "normal", Priority: "P0", Status: "active", UpdatedAt: now},
		{SessionID: "favorite", Title: "favorite", Priority: "P3", Status: "active", Favorite: true, UpdatedAt: now},
	}
	got := Sessions(sessions, "", false)
	if len(got) != 2 || got[0].SessionID != "favorite" {
		t.Fatalf("favorites should rank first: %#v", got)
	}
}
