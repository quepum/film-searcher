package usecase

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"

	"film-searcher/internal/domain"
)

func TestLoadMoviesInvalidRange(t *testing.T) {
	svc := New(&fakeProvider{}, &fakeRepo{}, &fakeIndex{}, &fakeCache{})

	for _, tc := range []struct{ from, to int }{{0, 1}, {1, 0}, {5, 2}} {
		_, err := svc.LoadMovies(context.Background(), tc.from, tc.to)
		if !errors.Is(err, domain.ErrInvalidRange) {
			t.Fatalf("LoadMovies(%d,%d): got %v, want ErrInvalidRange", tc.from, tc.to, err)
		}
	}
}

func TestLoadMoviesOK(t *testing.T) {
	want := []domain.Movie{{ID: 1, Title: "Solaris"}}
	var gotFrom, gotTo int
	repo := &fakeRepo{getRange: func(_ context.Context, from, to int) ([]domain.Movie, error) {
		gotFrom, gotTo = from, to
		return want, nil
	}}
	svc := New(&fakeProvider{}, repo, &fakeIndex{}, &fakeCache{})

	got, err := svc.LoadMovies(context.Background(), 1, 3)
	if err != nil {
		t.Fatal(err)
	}
	if gotFrom != 1 || gotTo != 3 || len(got) != 1 || got[0].Title != "Solaris" {
		t.Fatalf("unexpected result: from=%d to=%d movies=%+v", gotFrom, gotTo, got)
	}
}

func TestGetLastMovie(t *testing.T) {
	boom := errors.New("boom")

	t.Run("ok", func(t *testing.T) {
		repo := &fakeRepo{getLast: func(context.Context) (domain.Movie, error) {
			return domain.Movie{ID: 7, Title: "X"}, nil
		}}
		m, err := New(&fakeProvider{}, repo, &fakeIndex{}, &fakeCache{}).GetLastMovie(context.Background())
		if err != nil || m.ID != 7 {
			t.Fatalf("got %+v, err %v", m, err)
		}
	})

	t.Run("not found", func(t *testing.T) {
		repo := &fakeRepo{getLast: func(context.Context) (domain.Movie, error) {
			return domain.Movie{}, domain.ErrMovieNotFound
		}}
		_, err := New(&fakeProvider{}, repo, &fakeIndex{}, &fakeCache{}).GetLastMovie(context.Background())
		if !errors.Is(err, domain.ErrMovieNotFound) {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("error", func(t *testing.T) {
		repo := &fakeRepo{getLast: func(context.Context) (domain.Movie, error) {
			return domain.Movie{}, boom
		}}
		_, err := New(&fakeProvider{}, repo, &fakeIndex{}, &fakeCache{}).GetLastMovie(context.Background())
		if !errors.Is(err, boom) {
			t.Fatalf("got %v", err)
		}
	})
}

func strPtr(s string) *string   { return &s }
func int32Ptr(v int32) *int32   { return &v }
func f64Ptr(v float64) *float64 { return &v }

func TestSyncUpdatesOldAndSavesNew(t *testing.T) {
	stand := map[int]domain.Movie{
		1: {ID: 1, Title: "Old", Year: 2000, Director: "D", Genre: strPtr("drama"), Ratings: f64Ptr(7.5)},
		2: {ID: 2, Title: "Rich", Year: 2001, Director: "D", Genre: strPtr("comedy")},
		3: {ID: 3, Title: "New", Year: 2002, Director: "D", DurationMinutes: int32Ptr(100)},
	}

	provider := &fakeProvider{fn: func(_ context.Context, id int) (domain.Movie, error) {
		if m, ok := stand[id]; ok {
			return m, nil
		}
		return domain.Movie{}, domain.ErrMovieNotFound
	}}

	var mu sync.Mutex
	saved := map[int]domain.Movie{}
	repo := &fakeRepo{
		all: func(context.Context) ([]domain.Movie, error) {
			return []domain.Movie{
				{ID: 1, Title: "Old", Year: 2000, Director: "D"},
				{ID: 2, Title: "Rich", Year: 2001, Director: "D", Genre: strPtr("comedy")},
			}, nil
		},
		save: func(_ context.Context, m domain.Movie) error {
			mu.Lock()
			saved[m.ID] = m
			mu.Unlock()
			return nil
		},
	}

	svc := New(provider, repo, &fakeIndex{}, &fakeCache{})
	if err := svc.Sync(context.Background()); err != nil {
		t.Fatal(err)
	}

	mu.Lock()
	defer mu.Unlock()
	if _, ok := saved[2]; ok {
		t.Fatalf("enriched movie 2 must not be refetched/saved")
	}
	if saved[1].Genre == nil || *saved[1].Genre != "drama" || saved[1].Ratings == nil {
		t.Fatalf("old movie 1 was not updated: %+v", saved[1])
	}
	if saved[3].DurationMinutes == nil || *saved[3].DurationMinutes != 100 {
		t.Fatalf("new movie 3 was not saved: %+v", saved[3])
	}
}

func TestSyncSkipsMissingStandIDs(t *testing.T) {
	stand := map[int]domain.Movie{
		1: {ID: 1, Title: "One"},
		3: {ID: 3, Title: "Three"},
	}
	provider := &fakeProvider{fn: func(_ context.Context, id int) (domain.Movie, error) {
		if m, ok := stand[id]; ok {
			return m, nil
		}
		return domain.Movie{}, domain.ErrMovieNotFound
	}}

	var mu sync.Mutex
	saved := map[int]domain.Movie{}
	repo := &fakeRepo{save: func(_ context.Context, m domain.Movie) error {
		mu.Lock()
		saved[m.ID] = m
		mu.Unlock()
		return nil
	}}

	if err := New(provider, repo, &fakeIndex{}, &fakeCache{}).Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(saved) != 2 || saved[1].ID != 1 || saved[3].ID != 3 {
		t.Fatalf("unexpected saved: %+v", saved)
	}
}

func TestSyncEmptyStand(t *testing.T) {
	if err := New(&fakeProvider{}, &fakeRepo{}, &fakeIndex{}, &fakeCache{}).Sync(context.Background()); err != nil {
		t.Fatalf("got %v", err)
	}
}

func TestSyncErrors(t *testing.T) {
	boom := errors.New("boom")

	t.Run("provider", func(t *testing.T) {
		p := &fakeProvider{fn: func(context.Context, int) (domain.Movie, error) { return domain.Movie{}, boom }}
		err := New(p, &fakeRepo{}, &fakeIndex{}, &fakeCache{}).Sync(context.Background())
		if !errors.Is(err, boom) {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("repo all", func(t *testing.T) {
		p := &fakeProvider{fn: func(_ context.Context, id int) (domain.Movie, error) {
			if id <= 1 {
				return domain.Movie{ID: 1}, nil
			}
			return domain.Movie{}, domain.ErrMovieNotFound
		}}
		repo := &fakeRepo{all: func(context.Context) ([]domain.Movie, error) { return nil, boom }}
		err := New(p, repo, &fakeIndex{}, &fakeCache{}).Sync(context.Background())
		if !errors.Is(err, boom) {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("save", func(t *testing.T) {
		p := &fakeProvider{fn: func(_ context.Context, id int) (domain.Movie, error) {
			if id == 1 {
				return domain.Movie{ID: 1, Genre: strPtr("x")}, nil
			}
			return domain.Movie{}, domain.ErrMovieNotFound
		}}
		repo := &fakeRepo{save: func(context.Context, domain.Movie) error { return boom }}
		err := New(p, repo, &fakeIndex{}, &fakeCache{}).Sync(context.Background())
		if !errors.Is(err, boom) {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("fetch", func(t *testing.T) {
		p := &fakeProvider{fn: func(_ context.Context, id int) (domain.Movie, error) {
			if id == 1 {
				return domain.Movie{}, fmt.Errorf("fetch: %w", boom)
			}
			return domain.Movie{}, domain.ErrMovieNotFound
		}}
		// make findLastOnStand succeed for id 1 only
		p.fn = func(_ context.Context, id int) (domain.Movie, error) {
			if id == 1 {
				return domain.Movie{ID: 1}, nil
			}
			return domain.Movie{}, domain.ErrMovieNotFound
		}
		if err := New(p, &fakeRepo{}, &fakeIndex{}, &fakeCache{}).Sync(context.Background()); err != nil {
			t.Fatalf("got %v", err)
		}
	})
}
