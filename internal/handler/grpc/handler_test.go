package grpc

import (
	"context"
	"errors"
	"testing"

	"film-searcher/internal/domain"
	pb "film-searcher/proto"

	grpccodes "google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type fakeUC struct {
	loadMovies func(ctx context.Context, from, to int) ([]domain.Movie, error)
	getLast    func(ctx context.Context) (domain.Movie, error)
}

func (f *fakeUC) LoadMovies(ctx context.Context, from, to int) ([]domain.Movie, error) {
	if f.loadMovies != nil {
		return f.loadMovies(ctx, from, to)
	}
	return nil, nil
}

func (f *fakeUC) GetLastMovie(ctx context.Context) (domain.Movie, error) {
	if f.getLast != nil {
		return f.getLast(ctx)
	}
	return domain.Movie{}, nil
}

func (f *fakeUC) SearchMovies(context.Context, string) ([]domain.Movie, error) {
	return nil, nil
}

func TestLoadMoviesGRPC(t *testing.T) {
	boom := errors.New("boom")

	t.Run("ok", func(t *testing.T) {
		s := New(&fakeUC{loadMovies: func(context.Context, int, int) ([]domain.Movie, error) {
			return []domain.Movie{{ID: 1, Title: "Solaris", Year: 1972, Director: "Tarkovsky"}}, nil
		}})
		resp, err := s.LoadMovies(context.Background(), &pb.LoadMoviesRequest{From: 1, To: 3})
		if err != nil {
			t.Fatal(err)
		}
		if len(resp.Movies) != 1 || resp.Movies[0].Title != "Solaris" || resp.Movies[0].Id != 1 {
			t.Fatalf("resp=%+v", resp)
		}
	})

	t.Run("partial error", func(t *testing.T) {
		s := New(&fakeUC{loadMovies: func(context.Context, int, int) ([]domain.Movie, error) {
			return []domain.Movie{{ID: 1, Title: "A"}}, &domain.PartialError{Failed: []domain.MovieError{
				{ID: 2, Err: domain.ErrMovieNotFound},
				{ID: 3, Err: boom},
			}}
		}})
		resp, err := s.LoadMovies(context.Background(), &pb.LoadMoviesRequest{From: 1, To: 3})
		if err != nil {
			t.Fatal(err)
		}
		if len(resp.Failed) != 2 || resp.Failed[0].Error != "not found" || resp.Failed[1].Error != "boom" {
			t.Fatalf("failed=%+v", resp.Failed)
		}
	})

	for _, tc := range []struct {
		name string
		err  error
		code grpccodes.Code
	}{
		{"invalid range", domain.ErrInvalidRange, grpccodes.InvalidArgument},
		{"deadline", context.DeadlineExceeded, grpccodes.DeadlineExceeded},
		{"other", boom, grpccodes.Internal},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := New(&fakeUC{loadMovies: func(context.Context, int, int) ([]domain.Movie, error) {
				return nil, tc.err
			}})
			_, err := s.LoadMovies(context.Background(), &pb.LoadMoviesRequest{From: 1, To: 3})
			if status.Code(err) != tc.code {
				t.Fatalf("code=%v want=%v err=%v", status.Code(err), tc.code, err)
			}
		})
	}
}

func TestGetLastMovieGRPC(t *testing.T) {
	boom := errors.New("boom")

	t.Run("ok", func(t *testing.T) {
		s := New(&fakeUC{getLast: func(context.Context) (domain.Movie, error) {
			return domain.Movie{ID: 2, Title: "Last", Year: 2001, Director: "D"}, nil
		}})
		m, err := s.GetLastMovie(context.Background(), &pb.GetLastMovieRequest{})
		if err != nil || m.Title != "Last" || m.Id != 2 {
			t.Fatalf("movie=%+v err=%v", m, err)
		}
	})

	for _, tc := range []struct {
		name string
		err  error
		code grpccodes.Code
	}{
		{"not found", domain.ErrMovieNotFound, grpccodes.NotFound},
		{"deadline", context.DeadlineExceeded, grpccodes.DeadlineExceeded},
		{"other", boom, grpccodes.Internal},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := New(&fakeUC{getLast: func(context.Context) (domain.Movie, error) {
				return domain.Movie{}, tc.err
			}})
			_, err := s.GetLastMovie(context.Background(), &pb.GetLastMovieRequest{})
			if status.Code(err) != tc.code {
				t.Fatalf("code=%v want=%v", status.Code(err), tc.code)
			}
		})
	}
}
