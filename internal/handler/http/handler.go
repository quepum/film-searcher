package http

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"film-searcher/internal/domain"
	"film-searcher/internal/usecase"
	"html/template"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

//go:embed templates/*.html
var templatesFS embed.FS

var defaultTemplates = template.Must(template.ParseFS(templatesFS, "templates/*.html"))

// Handler is the HTTP transport adapter.
type Handler struct {
	uc        usecase.MovieUseCase
	timeout   time.Duration
	templates *template.Template
}

func New(uc usecase.MovieUseCase, timeout time.Duration) *Handler {
	return &Handler{
		uc:        uc,
		timeout:   timeout,
		templates: defaultTemplates,
	}
}

func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /{$}", h.searchPage)
	mux.HandleFunc("GET /results", h.searchResults)
	mux.HandleFunc("GET /load-movies", h.loadMovies)
	mux.HandleFunc("GET /last-movie", h.lastMovie)
	mux.HandleFunc("GET /search", h.search)
}

type resultsPage struct {
	Query  string
	Movies []domain.Movie
}

func (h *Handler) searchPage(w http.ResponseWriter, r *http.Request) {
	h.render(w, "search.html", nil)
}

func (h *Handler) searchResults(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")
	if strings.TrimSpace(q) == "" {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), h.timeout)
	defer cancel()

	movies, err := h.uc.SearchMovies(ctx, q)
	if err != nil {
		if errors.Is(err, domain.ErrInvalidQuery) {
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		writeError(w, err)
		return
	}
	if movies == nil {
		movies = []domain.Movie{}
	}

	h.render(w, "results.html", resultsPage{Query: q, Movies: movies})
}

func (h *Handler) render(w http.ResponseWriter, name string, data any) {
	var buf bytes.Buffer
	if err := h.templates.ExecuteTemplate(&buf, name, data); err != nil {
		http.Error(w, "template error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		// ignore
	}
}

func writeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, domain.ErrInvalidRange):
		http.Error(w, "invalid range", http.StatusBadRequest)
	case errors.Is(err, domain.ErrInvalidQuery):
		http.Error(w, "invalid search query", http.StatusBadRequest)
	case errors.Is(err, context.DeadlineExceeded):
		http.Error(w, "timeout", http.StatusGatewayTimeout)
	case errors.Is(err, domain.ErrMovieNotFound):
		http.Error(w, "no movies found", http.StatusNotFound)
	default:
		http.Error(w, err.Error(), http.StatusBadGateway)
	}
}

// loadMovies
// @Summary Load movies in range
// @Description Load movies from stand in range [from; to]
// @Tags movies
// @Accept json
// @Produce json
// @Param from query int true "from"
// @Param to query int true "to"
// @Success 200 {array} domain.Movie
// @Failure 400 {string} string "Bad Request"
// @Router /load-movies [get]
func (h *Handler) loadMovies(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	fromStr := q.Get("from")
	toStr := q.Get("to")

	from, err := strconv.Atoi(fromStr)
	if err != nil {
		http.Error(w, "invalid from", http.StatusBadRequest)
		return
	}
	to, err := strconv.Atoi(toStr)
	if err != nil {
		http.Error(w, "invalid to", http.StatusBadRequest)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), h.timeout)
	defer cancel()

	movies, err := h.uc.LoadMovies(ctx, from, to)
	var partial *domain.PartialError
	if errors.As(err, &partial) {
		ids := make([]int, 0, len(partial.Failed))
		for el := range partial.Failed {
			ids = append(ids, partial.Failed[el].ID)
		}
		sort.Ints(ids)
		parts := make([]string, 0, len(ids))
		for _, id := range ids {
			parts = append(parts, strconv.Itoa(id))
		}
		w.Header().Set("X-Failed-IDs", strings.Join(parts, ","))
		w.Header().Set("X-Failed-Count", strconv.Itoa(len(ids)))
		err = nil
	}

	if err != nil {
		writeError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, movies)
}

// lastMovie
// @Summary Get last movie
// @Description Find last available movie on stand
// @Tags movies
// @Accept json
// @Produce json
// @Success 200 {object} domain.Movie
// @Failure 404 {string} string "Not Found"
// @Failure 502 {string} string "Bad Gateway"
// @Failure 504 {string} string "Gateway Timeout"
// @Router /last-movie [get]
func (h *Handler) lastMovie(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), h.timeout)
	defer cancel()

	movie, err := h.uc.GetLastMovie(ctx)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, movie)
}

// search
// @Summary Search movies
// @Description Search movies by words from title and director
// @Tags movies
// @Accept json
// @Produce json
// @Param q query string true "search query"
// @Success 200 {array} domain.Movie
// @Failure 400 {string} string "Bad Request"
// @Router /search [get]
func (h *Handler) search(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")

	ctx, cancel := context.WithTimeout(r.Context(), h.timeout)
	defer cancel()

	movies, err := h.uc.SearchMovies(ctx, q)
	if err != nil {
		writeError(w, err)
		return
	}
	if movies == nil {
		movies = []domain.Movie{}
	}
	writeJSON(w, http.StatusOK, movies)
}
