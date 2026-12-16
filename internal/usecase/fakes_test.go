package usecase

import (
	"context"
	"time"

	"film-searcher/internal/domain"
)

type fakeProvider struct {
	fn func(ctx context.Context, id int) (domain.Movie, error)
}

func (f *fakeProvider) GetMovie(ctx context.Context, id int) (domain.Movie, error) {
	if f.fn == nil {
		return domain.Movie{}, domain.ErrMovieNotFound
	}
	return f.fn(ctx, id)
}

type fakeRepo struct {
	getRange func(ctx context.Context, from, to int) ([]domain.Movie, error)
	getLast  func(ctx context.Context) (domain.Movie, error)
	save     func(ctx context.Context, movie domain.Movie) error
	ids      func(ctx context.Context) ([]int, error)
	all      func(ctx context.Context) ([]domain.Movie, error)
	byIDs    func(ctx context.Context, ids []int) ([]domain.Movie, error)
}

func (f *fakeRepo) GetRange(ctx context.Context, from, to int) ([]domain.Movie, error) {
	if f.getRange != nil {
		return f.getRange(ctx, from, to)
	}
	return nil, nil
}

func (f *fakeRepo) GetLast(ctx context.Context) (domain.Movie, error) {
	if f.getLast != nil {
		return f.getLast(ctx)
	}
	return domain.Movie{}, nil
}

func (f *fakeRepo) Save(ctx context.Context, movie domain.Movie) error {
	if f.save != nil {
		return f.save(ctx, movie)
	}
	return nil
}

func (f *fakeRepo) IDs(ctx context.Context) ([]int, error) {
	if f.ids != nil {
		return f.ids(ctx)
	}
	return nil, nil
}

func (f *fakeRepo) All(ctx context.Context) ([]domain.Movie, error) {
	if f.all != nil {
		return f.all(ctx)
	}
	return nil, nil
}

func (f *fakeRepo) GetByIDs(ctx context.Context, ids []int) ([]domain.Movie, error) {
	if f.byIDs != nil {
		return f.byIDs(ctx, ids)
	}
	return nil, nil
}

type fakeIndex struct {
	build     func(ctx context.Context, movies []domain.Movie) error
	searchIDs func(ctx context.Context, words []string) ([]int, error)
}

func (f *fakeIndex) Build(ctx context.Context, movies []domain.Movie) error {
	if f.build != nil {
		return f.build(ctx, movies)
	}
	return nil
}

func (f *fakeIndex) SearchIDs(ctx context.Context, words []string) ([]int, error) {
	if f.searchIDs != nil {
		return f.searchIDs(ctx, words)
	}
	return nil, nil
}

type fakeCache struct {
	get   func(ctx context.Context, key string) ([]domain.Movie, bool, error)
	set   func(ctx context.Context, key string, movies []domain.Movie, ttl time.Duration) error
	clear func(ctx context.Context) error
}

func (f *fakeCache) Get(ctx context.Context, key string) ([]domain.Movie, bool, error) {
	if f.get != nil {
		return f.get(ctx, key)
	}
	return nil, false, nil
}

func (f *fakeCache) Set(ctx context.Context, key string, movies []domain.Movie, ttl time.Duration) error {
	if f.set != nil {
		return f.set(ctx, key, movies, ttl)
	}
	return nil
}

func (f *fakeCache) Clear(ctx context.Context) error {
	if f.clear != nil {
		return f.clear(ctx)
	}
	return nil
}
