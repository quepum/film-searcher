package usecase

import (
	"context"
	"errors"
	"testing"
	"time"

	"film-searcher/internal/domain"
)

func TestBuildIndex(t *testing.T) {
	boom := errors.New("boom")

	t.Run("ok", func(t *testing.T) {
		var built, cleared bool
		repo := &fakeRepo{all: func(context.Context) ([]domain.Movie, error) {
			return []domain.Movie{{ID: 1}}, nil
		}}
		index := &fakeIndex{build: func(_ context.Context, movies []domain.Movie) error {
			built = len(movies) == 1
			return nil
		}}
		cache := &fakeCache{clear: func(context.Context) error {
			cleared = true
			return nil
		}}
		if err := New(&fakeProvider{}, repo, index, cache).BuildIndex(context.Background()); err != nil {
			t.Fatal(err)
		}
		if !built || !cleared {
			t.Fatalf("built=%v cleared=%v", built, cleared)
		}
	})

	for _, tc := range []struct {
		name  string
		repo  *fakeRepo
		index *fakeIndex
		cache *fakeCache
	}{
		{"repo", &fakeRepo{all: func(context.Context) ([]domain.Movie, error) { return nil, boom }}, &fakeIndex{}, &fakeCache{}},
		{"index", &fakeRepo{}, &fakeIndex{build: func(context.Context, []domain.Movie) error { return boom }}, &fakeCache{}},
		{"cache", &fakeRepo{}, &fakeIndex{}, &fakeCache{clear: func(context.Context) error { return boom }}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := New(&fakeProvider{}, tc.repo, tc.index, tc.cache).BuildIndex(context.Background())
			if !errors.Is(err, boom) {
				t.Fatalf("got %v", err)
			}
		})
	}
}

func TestSearchMoviesValidation(t *testing.T) {
	svc := New(&fakeProvider{}, &fakeRepo{}, &fakeIndex{}, &fakeCache{})
	for _, q := range []string{"", "   "} {
		if _, err := svc.SearchMovies(context.Background(), q); !errors.Is(err, domain.ErrInvalidQuery) {
			t.Fatalf("q=%q: got %v", q, err)
		}
	}
}

func TestSearchMoviesCacheHit(t *testing.T) {
	cached := []domain.Movie{{ID: 5, Title: "Cached"}}
	indexCalled := false
	cache := &fakeCache{get: func(_ context.Context, key string) ([]domain.Movie, bool, error) {
		if key != "solaris" {
			t.Fatalf("key=%q", key)
		}
		return cached, true, nil
	}}
	index := &fakeIndex{searchIDs: func(context.Context, []string) ([]int, error) {
		indexCalled = true
		return nil, nil
	}}
	got, err := New(&fakeProvider{}, &fakeRepo{}, index, cache).SearchMovies(context.Background(), "  Solaris ")
	if err != nil || len(got) != 1 || got[0].Title != "Cached" {
		t.Fatalf("got %+v err %v", got, err)
	}
	if indexCalled {
		t.Fatal("index must not be called on cache hit")
	}
}

func TestSearchMoviesCacheMiss(t *testing.T) {
	var setKey string
	var setTTL time.Duration
	repo := &fakeRepo{byIDs: func(_ context.Context, ids []int) ([]domain.Movie, error) {
		if len(ids) != 2 || ids[0] != 1 || ids[1] != 2 {
			t.Fatalf("ids=%v", ids)
		}
		return []domain.Movie{{ID: 1, Title: "Solaris"}}, nil
	}}
	index := &fakeIndex{searchIDs: func(_ context.Context, words []string) ([]int, error) {
		if len(words) != 1 || words[0] != "solaris" {
			t.Fatalf("words=%v", words)
		}
		return []int{1, 2}, nil
	}}
	cache := &fakeCache{set: func(_ context.Context, key string, movies []domain.Movie, ttl time.Duration) error {
		setKey, setTTL = key, ttl
		return nil
	}}
	got, err := New(&fakeProvider{}, repo, index, cache).SearchMovies(context.Background(), "Solaris")
	if err != nil || len(got) != 1 {
		t.Fatalf("got %+v err %v", got, err)
	}
	if setKey != "solaris" || setTTL != searchCacheTTL {
		t.Fatalf("setKey=%q ttl=%v", setKey, setTTL)
	}
}

func TestSearchMoviesEdges(t *testing.T) {
	boom := errors.New("boom")

	t.Run("only punctuation", func(t *testing.T) {
		got, err := New(&fakeProvider{}, &fakeRepo{}, &fakeIndex{}, &fakeCache{}).SearchMovies(context.Background(), "!!!")
		if err != nil || got == nil || len(got) != 0 {
			t.Fatalf("got %#v err %v", got, err)
		}
	})

	t.Run("repo returns nil slice", func(t *testing.T) {
		index := &fakeIndex{searchIDs: func(context.Context, []string) ([]int, error) { return []int{1}, nil }}
		got, err := New(&fakeProvider{}, &fakeRepo{}, index, &fakeCache{}).SearchMovies(context.Background(), "x")
		if err != nil || got == nil || len(got) != 0 {
			t.Fatalf("got %#v err %v", got, err)
		}
	})

	t.Run("cache get error", func(t *testing.T) {
		cache := &fakeCache{get: func(context.Context, string) ([]domain.Movie, bool, error) { return nil, false, boom }}
		_, err := New(&fakeProvider{}, &fakeRepo{}, &fakeIndex{}, cache).SearchMovies(context.Background(), "x")
		if !errors.Is(err, boom) {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("index error", func(t *testing.T) {
		index := &fakeIndex{searchIDs: func(context.Context, []string) ([]int, error) { return nil, boom }}
		_, err := New(&fakeProvider{}, &fakeRepo{}, index, &fakeCache{}).SearchMovies(context.Background(), "x")
		if !errors.Is(err, boom) {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("repo error", func(t *testing.T) {
		index := &fakeIndex{searchIDs: func(context.Context, []string) ([]int, error) { return []int{1}, nil }}
		repo := &fakeRepo{byIDs: func(context.Context, []int) ([]domain.Movie, error) { return nil, boom }}
		_, err := New(&fakeProvider{}, repo, index, &fakeCache{}).SearchMovies(context.Background(), "x")
		if !errors.Is(err, boom) {
			t.Fatalf("got %v", err)
		}
	})
}
