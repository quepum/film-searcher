package redisadapter

import (
	"context"
	"reflect"
	"sort"
	"testing"
	"time"

	"film-searcher/internal/domain"

	"github.com/alicebob/miniredis/v2"
)

func newTestAdapter(t *testing.T) (*Adapter, *miniredis.Miniredis) {
	t.Helper()
	mr := miniredis.RunT(t)
	a := New(mr.Addr())
	t.Cleanup(func() { _ = a.Close() })
	return a, mr
}

func TestAdapterPingAndClose(t *testing.T) {
	a, mr := newTestAdapter(t)
	if err := a.Ping(context.Background()); err != nil {
		t.Fatal(err)
	}
	mr.Close()
	if err := a.Ping(context.Background()); err == nil {
		t.Fatal("expected ping error")
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestAdapterBuildAndSearch(t *testing.T) {
	a, mr := newTestAdapter(t)
	ctx := context.Background()

	movies := []domain.Movie{
		{ID: 1, Title: "Solaris", Director: "Andrei Tarkovsky"},
		{ID: 2, Title: "Spirited Away", Director: "Hayao Miyazaki"},
	}
	if err := a.Build(ctx, movies); err != nil {
		t.Fatal(err)
	}
	if !mr.Exists("idx:solaris") || !mr.Exists("idx:tarkovsky") {
		t.Fatal("index keys not created")
	}

	ids, err := a.SearchIDs(ctx, []string{"solaris"})
	if err != nil {
		t.Fatal(err)
	}
	sort.Ints(ids)
	if !reflect.DeepEqual(ids, []int{1}) {
		t.Fatalf("single word ids=%v", ids)
	}

	ids, err = a.SearchIDs(ctx, []string{"solaris", "tarkovsky"})
	if err != nil {
		t.Fatal(err)
	}
	sort.Ints(ids)
	if !reflect.DeepEqual(ids, []int{1}) {
		t.Fatalf("intersection ids=%v", ids)
	}

	ids, err = a.SearchIDs(ctx, []string{"solaris", "miyazaki"})
	if err != nil || len(ids) != 0 {
		t.Fatalf("empty intersection ids=%v err=%v", ids, err)
	}

	ids, err = a.SearchIDs(ctx, nil)
	if err != nil || len(ids) != 0 {
		t.Fatalf("nil words ids=%v err=%v", ids, err)
	}

	// non-numeric member is skipped
	mr.SAdd("idx:broken", "x", "7")
	ids, err = a.SearchIDs(ctx, []string{"broken"})
	if err != nil || len(ids) != 1 || ids[0] != 7 {
		t.Fatalf("broken member ids=%v err=%v", ids, err)
	}
}

func TestAdapterCache(t *testing.T) {
	a, mr := newTestAdapter(t)
	ctx := context.Background()

	if _, ok, err := a.Get(ctx, "miss"); err != nil || ok {
		t.Fatalf("miss: ok=%v err=%v", ok, err)
	}

	want := []domain.Movie{{ID: 1, Title: "Solaris"}}
	if err := a.Set(ctx, "key", want, time.Hour); err != nil {
		t.Fatal(err)
	}
	got, ok, err := a.Get(ctx, "key")
	if err != nil || !ok || !reflect.DeepEqual(got, want) {
		t.Fatalf("get: %+v ok=%v err=%v", got, ok, err)
	}

	mr.Set("search:bad", "{")
	if _, _, err := a.Get(ctx, "bad"); err == nil {
		t.Fatal("expected unmarshal error")
	}

	mr.FastForward(2 * time.Hour)
	if _, ok, err := a.Get(ctx, "key"); err != nil || ok {
		t.Fatalf("expired: ok=%v err=%v", ok, err)
	}
}

func TestAdapterClear(t *testing.T) {
	a, mr := newTestAdapter(t)
	ctx := context.Background()
	if err := a.Build(ctx, []domain.Movie{{ID: 1, Title: "Solaris"}}); err != nil {
		t.Fatal(err)
	}
	if err := a.Set(ctx, "key", []domain.Movie{{ID: 1}}, time.Hour); err != nil {
		t.Fatal(err)
	}
	if err := a.Clear(ctx); err != nil {
		t.Fatal(err)
	}
	if mr.Exists("search:key") {
		t.Fatal("cache key must be removed")
	}
	if !mr.Exists("idx:solaris") {
		t.Fatal("index keys must remain")
	}
}

func TestAdapterErrorsOnClosedRedis(t *testing.T) {
	a, mr := newTestAdapter(t)
	ctx := context.Background()
	mr.Close()

	if err := a.Build(ctx, []domain.Movie{{ID: 1, Title: "Solaris"}}); err == nil {
		t.Fatal("expected Build error")
	}
	if _, err := a.SearchIDs(ctx, []string{"solaris"}); err == nil {
		t.Fatal("expected SearchIDs error")
	}
	if _, _, err := a.Get(ctx, "key"); err == nil {
		t.Fatal("expected Get error")
	}
	if err := a.Set(ctx, "key", []domain.Movie{{ID: 1}}, time.Hour); err == nil {
		t.Fatal("expected Set error")
	}
	if err := a.Clear(ctx); err == nil {
		t.Fatal("expected Clear error")
	}
}
