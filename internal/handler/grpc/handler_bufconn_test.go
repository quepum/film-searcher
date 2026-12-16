package grpc

import (
	"context"
	"net"
	"testing"

	"film-searcher/internal/domain"
	pb "film-searcher/proto"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"
)

func TestGRPCBufconn(t *testing.T) {
	uc := &fakeUC{
		loadMovies: func(context.Context, int, int) ([]domain.Movie, error) {
			return []domain.Movie{{ID: 1, Title: "Solaris", Year: 1972, Director: "Tarkovsky"}}, &domain.PartialError{
				Failed: []domain.MovieError{{ID: 2, Err: domain.ErrMovieNotFound}},
			}
		},
		getLast: func(context.Context) (domain.Movie, error) {
			return domain.Movie{ID: 1, Title: "Solaris", Year: 1972, Director: "Tarkovsky"}, nil
		},
	}

	lis := bufconn.Listen(1024 * 1024)
	srv := grpc.NewServer()
	pb.RegisterMovieServiceServer(srv, New(uc))
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(func() {
		srv.Stop()
		_ = lis.Close()
	})

	conn, err := grpc.NewClient(
		"passthrough:///bufnet",
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return lis.Dial() }),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	client := pb.NewMovieServiceClient(conn)

	req := &pb.LoadMoviesRequest{From: 1, To: 3}
	if req.GetFrom() != 1 || req.GetTo() != 3 {
		t.Fatal("request getters failed")
	}
	resp, err := client.LoadMovies(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.GetMovies()) != 1 || resp.GetMovies()[0].GetTitle() != "Solaris" ||
		resp.GetMovies()[0].GetId() != 1 || resp.GetMovies()[0].GetYear() != 1972 ||
		resp.GetMovies()[0].GetDirector() != "Tarkovsky" || resp.GetMovies()[0].String() == "" {
		t.Fatalf("unexpected movies: %+v", resp.GetMovies())
	}
	if len(resp.GetFailed()) != 1 || resp.GetFailed()[0].GetId() != 2 ||
		resp.GetFailed()[0].GetError() != "not found" || resp.GetFailed()[0].String() == "" {
		t.Fatalf("unexpected failed: %+v", resp.GetFailed())
	}
	resp.Reset()
	if len(resp.GetMovies()) != 0 {
		t.Fatal("reset failed")
	}

	last, err := client.GetLastMovie(context.Background(), &pb.GetLastMovieRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if last.GetId() != 1 || last.GetTitle() != "Solaris" || last.GetYear() != 1972 || last.GetDirector() != "Tarkovsky" {
		t.Fatalf("unexpected last movie: %+v", last)
	}
	last.Reset()
}
