package usecase

import (
	"context"
	"errors"
	"film-searcher/internal/domain"
	"fmt"

	"golang.org/x/sync/errgroup"
)

const syncWorkers = 16

type Service struct {
	provider MovieProvider
	repo     MovieRepository
	index    SearchIndex
	cache    SearchCache
}

func New(provider MovieProvider, repo MovieRepository, index SearchIndex, cache SearchCache) *Service {
	return &Service{
		provider: provider,
		repo:     repo,
		index:    index,
		cache:    cache,
	}
}

func (s *Service) GetLastMovie(ctx context.Context) (domain.Movie, error) {
	movie, err := s.repo.GetLast(ctx)
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrMovieNotFound):
			return domain.Movie{}, domain.ErrMovieNotFound
		default:
			return domain.Movie{}, err
		}
	}

	return movie, nil
}

func (s *Service) LoadMovies(ctx context.Context, from, to int) ([]domain.Movie, error) {
	if from <= 0 || to <= 0 || from > to {
		return []domain.Movie{}, fmt.Errorf("%w: from=%d to=%d", domain.ErrInvalidRange, from, to)
	}

	return s.repo.GetRange(ctx, from, to)
}

func (s *Service) findLastOnStand(ctx context.Context) (int, error) {
	left := 1
	right := 100000
	lastFound := -1

	for left <= right {
		mid := (left + right) / 2
		_, err := s.provider.GetMovie(ctx, mid)
		if err != nil {
			if errors.Is(err, domain.ErrMovieNotFound) {
				right = mid - 1
				continue
			}
			return 0, err
		}
		lastFound = mid
		left = mid + 1
	}

	if lastFound < 1 {
		return -1, domain.ErrMovieNotFound
	}
	return lastFound, nil
}

func hasDetails(m domain.Movie) bool {
	return m.Genre != nil ||
		m.DurationMinutes != nil ||
		m.WikidataID != nil ||
		m.PosterImageURL != nil ||
		m.Ratings != nil
}

func (s *Service) Sync(ctx context.Context) error {
	last, err := s.findLastOnStand(ctx)
	if err != nil {
		if errors.Is(err, domain.ErrMovieNotFound) {
			return nil
		}
		return err
	}

	existing, err := s.repo.All(ctx)
	if err != nil {
		return fmt.Errorf("load existing movies: %w", err)
	}
	upToDate := make(map[int]bool, len(existing))
	for _, m := range existing {
		if hasDetails(m) {
			upToDate[m.ID] = true
		}
	}

	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(syncWorkers)

	for id := 1; id <= last; id++ {
		if upToDate[id] {
			continue
		}
		id := id
		g.Go(func() error {
			m, err := s.provider.GetMovie(gctx, id)
			if err != nil {
				if errors.Is(err, domain.ErrMovieNotFound) {
					return nil
				}
				return fmt.Errorf("fetch movie %d: %w", id, err)
			}
			if err := s.repo.Save(gctx, m); err != nil {
				return fmt.Errorf("save movie %d: %w", id, err)
			}
			return nil
		})
	}

	return g.Wait()
}
