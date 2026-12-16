package adapter

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"film-searcher/internal/domain"
)

func TestGetMovieFull(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/1/info.0.json" {
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":1,"title":"Solaris","year":1972,"director":"Andrei Tarkovsky","genre":"sci-fi","duration_minutes":167,"wikidata_id":"Q29658","poster_image_url":"http://img","ratings":8.5}`))
	}))
	defer srv.Close()

	m, err := New(srv.URL, time.Second).GetMovie(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if m.Title != "Solaris" || m.Genre == nil || *m.Genre != "sci-fi" || m.DurationMinutes == nil || *m.DurationMinutes != 167 ||
		m.WikidataID == nil || *m.WikidataID != "Q29658" || m.PosterImageURL == nil || *m.PosterImageURL != "http://img" ||
		m.Ratings == nil || *m.Ratings != 8.5 {
		t.Fatalf("unexpected movie: %+v", m)
	}
}

func TestGetMovieMissingFields(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"title":"NoDetails","year":2000,"director":"D","genre":null}`))
	}))
	defer srv.Close()

	m, err := New(srv.URL, time.Second).GetMovie(context.Background(), 42)
	if err != nil {
		t.Fatal(err)
	}
	if m.ID != 42 {
		t.Fatalf("ID fallback failed: %d", m.ID)
	}
	if m.Genre != nil || m.DurationMinutes != nil || m.WikidataID != nil || m.PosterImageURL != nil || m.Ratings != nil {
		t.Fatalf("expected nil optional fields: %+v", m)
	}
}

func TestGetMovieErrors(t *testing.T) {
	t.Run("not found", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNotFound)
		}))
		defer srv.Close()
		_, err := New(srv.URL, time.Second).GetMovie(context.Background(), 1)
		if !errors.Is(err, domain.ErrMovieNotFound) {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("bad status", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("oops"))
		}))
		defer srv.Close()
		_, err := New(srv.URL, time.Second).GetMovie(context.Background(), 1)
		if err == nil || !strings.Contains(err.Error(), "500") {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("invalid json", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{`))
		}))
		defer srv.Close()
		if _, err := New(srv.URL, time.Second).GetMovie(context.Background(), 1); err == nil {
			t.Fatal("expected json error")
		}
	})

	t.Run("bad url", func(t *testing.T) {
		if _, err := New("http://bad host", time.Second).GetMovie(context.Background(), 1); err == nil {
			t.Fatal("expected request error")
		}
	})

	t.Run("canceled", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
		defer srv.Close()
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if _, err := New(srv.URL, time.Second).GetMovie(ctx, 1); err == nil {
			t.Fatal("expected context error")
		}
	})
}
