package http

import (
	"context"
	"encoding/json"
	"errors"
	"html/template"
	nethttp "net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"film-searcher/internal/domain"
	"film-searcher/internal/usecase"
)

type fakeUC struct {
	loadMovies func(ctx context.Context, from, to int) ([]domain.Movie, error)
	getLast    func(ctx context.Context) (domain.Movie, error)
	search     func(ctx context.Context, q string) ([]domain.Movie, error)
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

func (f *fakeUC) SearchMovies(ctx context.Context, q string) ([]domain.Movie, error) {
	if f.search != nil {
		return f.search(ctx, q)
	}
	return nil, nil
}

func doRequest(t *testing.T, mux *nethttp.ServeMux, method, target string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func TestSearchPage(t *testing.T) {
	mux := nethttp.NewServeMux()
	New(&fakeUC{}, time.Second).RegisterRoutes(mux)

	rec := doRequest(t, mux, nethttp.MethodGet, "/")
	if rec.Code != nethttp.StatusOK {
		t.Fatalf("status=%d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Fatalf("content-type=%q", ct)
	}
	body := rec.Body.String()
	for _, want := range []string{`action="/results"`, `method="GET"`, `name="q"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("body does not contain %q", want)
		}
	}

	if rec := doRequest(t, mux, nethttp.MethodGet, "/unknown"); rec.Code != nethttp.StatusNotFound {
		t.Fatalf("unknown path status=%d", rec.Code)
	}
}

func TestSearchResultsHTML(t *testing.T) {
	genre := "sci-fi"
	rating := 8.5
	duration := int32(167)
	poster := "http://img/poster.jpg"
	wikidata := "Q29658"

	var gotQuery string
	uc := &fakeUC{search: func(_ context.Context, q string) ([]domain.Movie, error) {
		gotQuery = q
		return []domain.Movie{{
			ID: 1, Title: "Solaris", Year: 1972, Director: "Andrei Tarkovsky",
			Genre: &genre, Ratings: &rating, DurationMinutes: &duration,
			PosterImageURL: &poster, WikidataID: &wikidata,
		}}, nil
	}}
	mux := nethttp.NewServeMux()
	New(uc, time.Second).RegisterRoutes(mux)

	rec := doRequest(t, mux, nethttp.MethodGet, "/results?q=Solaris")
	if rec.Code != nethttp.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Fatalf("content-type=%q", ct)
	}
	if gotQuery != "Solaris" {
		t.Fatalf("query=%q", gotQuery)
	}
	body := rec.Body.String()
	for _, want := range []string{"Solaris", "Andrei Tarkovsky", "sci-fi", "8.5", "167", "Q29658", "poster.jpg"} {
		if !strings.Contains(body, want) {
			t.Fatalf("body does not contain %q", want)
		}
	}
}

func TestSearchResultsEmptyAndErrors(t *testing.T) {
	t.Run("empty result", func(t *testing.T) {
		uc := &fakeUC{search: func(context.Context, string) ([]domain.Movie, error) { return nil, nil }}
		mux := nethttp.NewServeMux()
		New(uc, time.Second).RegisterRoutes(mux)
		rec := doRequest(t, mux, nethttp.MethodGet, "/results?q=zzz")
		if rec.Code != nethttp.StatusOK || !strings.Contains(rec.Body.String(), "ничего не найдено") {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("empty query redirect", func(t *testing.T) {
		called := false
		uc := &fakeUC{search: func(context.Context, string) ([]domain.Movie, error) {
			called = true
			return nil, nil
		}}
		mux := nethttp.NewServeMux()
		New(uc, time.Second).RegisterRoutes(mux)
		rec := doRequest(t, mux, nethttp.MethodGet, "/results?q=%20%20")
		if rec.Code != nethttp.StatusSeeOther || rec.Header().Get("Location") != "/" {
			t.Fatalf("status=%d location=%q", rec.Code, rec.Header().Get("Location"))
		}
		if called {
			t.Fatal("search must not be called for blank query")
		}
	})

	t.Run("invalid query redirect", func(t *testing.T) {
		uc := &fakeUC{search: func(context.Context, string) ([]domain.Movie, error) {
			return nil, domain.ErrInvalidQuery
		}}
		mux := nethttp.NewServeMux()
		New(uc, time.Second).RegisterRoutes(mux)
		rec := doRequest(t, mux, nethttp.MethodGet, "/results?q=x")
		if rec.Code != nethttp.StatusSeeOther {
			t.Fatalf("status=%d", rec.Code)
		}
	})

	t.Run("usecase error", func(t *testing.T) {
		uc := &fakeUC{search: func(context.Context, string) ([]domain.Movie, error) {
			return nil, context.DeadlineExceeded
		}}
		mux := nethttp.NewServeMux()
		New(uc, time.Second).RegisterRoutes(mux)
		rec := doRequest(t, mux, nethttp.MethodGet, "/results?q=x")
		if rec.Code != nethttp.StatusGatewayTimeout {
			t.Fatalf("status=%d", rec.Code)
		}
	})

	t.Run("template error", func(t *testing.T) {
		mux := nethttp.NewServeMux()
		tmpl := template.Must(template.New("other").Parse("x"))
		h := &Handler{uc: &fakeUC{}, timeout: time.Second, templates: tmpl}
		h.RegisterRoutes(mux)
		rec := doRequest(t, mux, nethttp.MethodGet, "/")
		if rec.Code != nethttp.StatusInternalServerError {
			t.Fatalf("status=%d", rec.Code)
		}
	})

	t.Run("html escaping", func(t *testing.T) {
		uc := &fakeUC{search: func(context.Context, string) ([]domain.Movie, error) {
			return []domain.Movie{{ID: 1, Title: `<script>alert(1)</script>`, Year: 2000}}, nil
		}}
		mux := nethttp.NewServeMux()
		New(uc, time.Second).RegisterRoutes(mux)
		body := doRequest(t, mux, nethttp.MethodGet, "/results?q=x").Body.String()
		if strings.Contains(body, "<script>alert(1)</script>") || !strings.Contains(body, "&lt;script&gt;") {
			t.Fatalf("html not escaped: %s", body)
		}
	})
}

func TestJSONHandlers(t *testing.T) {
	t.Run("load movies bad params", func(t *testing.T) {
		mux := nethttp.NewServeMux()
		New(&fakeUC{}, time.Second).RegisterRoutes(mux)
		for _, target := range []string{"/load-movies?from=x&to=2", "/load-movies?from=1&to=x", "/load-movies"} {
			if rec := doRequest(t, mux, nethttp.MethodGet, target); rec.Code != nethttp.StatusBadRequest {
				t.Fatalf("%s: status=%d", target, rec.Code)
			}
		}
	})

	t.Run("load movies ok and partial", func(t *testing.T) {
		uc := &fakeUC{loadMovies: func(context.Context, int, int) ([]domain.Movie, error) {
			return []domain.Movie{{ID: 1, Title: "A"}}, &domain.PartialError{Failed: []domain.MovieError{
				{ID: 2, Err: errors.New("boom")},
				{ID: 1, Err: domain.ErrMovieNotFound},
			}}
		}}
		mux := nethttp.NewServeMux()
		New(uc, time.Second).RegisterRoutes(mux)
		rec := doRequest(t, mux, nethttp.MethodGet, "/load-movies?from=1&to=3")
		if rec.Code != nethttp.StatusOK {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
		if rec.Header().Get("X-Failed-IDs") != "1,2" || rec.Header().Get("X-Failed-Count") != "2" {
			t.Fatalf("headers: %v", rec.Header())
		}
		var movies []domain.Movie
		if err := json.Unmarshal(rec.Body.Bytes(), &movies); err != nil || len(movies) != 1 {
			t.Fatalf("body=%s err=%v", rec.Body.String(), err)
		}
	})

	t.Run("writeError mapping", func(t *testing.T) {
		cases := []struct {
			err  error
			code int
		}{
			{domain.ErrInvalidRange, nethttp.StatusBadRequest},
			{domain.ErrInvalidQuery, nethttp.StatusBadRequest},
			{context.DeadlineExceeded, nethttp.StatusGatewayTimeout},
			{domain.ErrMovieNotFound, nethttp.StatusNotFound},
			{errors.New("other"), nethttp.StatusBadGateway},
		}
		for _, tc := range cases {
			uc := &fakeUC{search: func(context.Context, string) ([]domain.Movie, error) { return nil, tc.err }}
			mux := nethttp.NewServeMux()
			New(uc, time.Second).RegisterRoutes(mux)
			rec := doRequest(t, mux, nethttp.MethodGet, "/search?q=x")
			if rec.Code != tc.code {
				t.Fatalf("err=%v: status=%d want=%d", tc.err, rec.Code, tc.code)
			}
		}
	})

	t.Run("last movie", func(t *testing.T) {
		uc := &fakeUC{getLast: func(context.Context) (domain.Movie, error) {
			return domain.Movie{ID: 9, Title: "Last"}, nil
		}}
		mux := nethttp.NewServeMux()
		New(uc, time.Second).RegisterRoutes(mux)
		rec := doRequest(t, mux, nethttp.MethodGet, "/last-movie")
		if rec.Code != nethttp.StatusOK || !strings.Contains(rec.Body.String(), "Last") {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}

		uc.getLast = func(context.Context) (domain.Movie, error) { return domain.Movie{}, domain.ErrMovieNotFound }
		rec = doRequest(t, mux, nethttp.MethodGet, "/last-movie")
		if rec.Code != nethttp.StatusNotFound {
			t.Fatalf("status=%d", rec.Code)
		}
	})

	t.Run("search nil movies returns empty array", func(t *testing.T) {
		uc := &fakeUC{search: func(context.Context, string) ([]domain.Movie, error) { return nil, nil }}
		mux := nethttp.NewServeMux()
		New(uc, time.Second).RegisterRoutes(mux)
		rec := doRequest(t, mux, nethttp.MethodGet, "/search?q=x")
		if rec.Code != nethttp.StatusOK || strings.TrimSpace(rec.Body.String()) != "[]" {
			t.Fatalf("status=%d body=%q", rec.Code, rec.Body.String())
		}
	})

	t.Run("search ok", func(t *testing.T) {
		uc := &fakeUC{search: func(context.Context, string) ([]domain.Movie, error) {
			return []domain.Movie{{ID: 1, Title: "Solaris"}}, nil
		}}
		mux := nethttp.NewServeMux()
		New(uc, time.Second).RegisterRoutes(mux)
		rec := doRequest(t, mux, nethttp.MethodGet, "/search?q=Solaris")
		if rec.Code != nethttp.StatusOK || !strings.Contains(rec.Body.String(), "Solaris") {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
		if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
			t.Fatalf("content-type=%q", ct)
		}
	})
}

var _ usecase.MovieUseCase = (*fakeUC)(nil)
