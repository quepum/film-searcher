package postgres

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"film-searcher/internal/db"
	"film-searcher/internal/domain"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

type fakeDB struct {
	queryFn    func(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	execFn     func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	queryRowFn func(ctx context.Context, sql string, args ...any) pgx.Row
}

func (f *fakeDB) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	if f.execFn == nil {
		return pgconn.CommandTag{}, errors.New("unexpected Exec")
	}
	return f.execFn(ctx, sql, args...)
}

func (f *fakeDB) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	if f.queryFn == nil {
		return nil, errors.New("unexpected Query")
	}
	return f.queryFn(ctx, sql, args...)
}

func (f *fakeDB) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	if f.queryRowFn == nil {
		return fakeRow{err: errors.New("unexpected QueryRow")}
	}
	return f.queryRowFn(ctx, sql, args...)
}

type fakeRows struct {
	rows [][]any
	idx  int
	err  error
}

func newRows(rows ...[]any) *fakeRows {
	return &fakeRows{rows: rows, idx: -1}
}

func (r *fakeRows) Close()                                       {}
func (r *fakeRows) Err() error                                   { return r.err }
func (r *fakeRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (r *fakeRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *fakeRows) Values() ([]any, error) {
	if r.idx < 0 || r.idx >= len(r.rows) {
		return nil, errors.New("no current row")
	}
	return r.rows[r.idx], nil
}
func (r *fakeRows) RawValues() [][]byte  { return nil }
func (r *fakeRows) Conn() *pgx.Conn      { return nil }
func (r *fakeRows) TypeMap() *pgtype.Map { return nil }
func (r *fakeRows) Next() bool {
	r.idx++
	return r.idx < len(r.rows)
}
func (r *fakeRows) Scan(dest ...any) error {
	if r.idx < 0 || r.idx >= len(r.rows) {
		return errors.New("Scan called without Next")
	}
	return scanValues(r.rows[r.idx], dest...)
}

type fakeRow struct {
	values []any
	err    error
}

func (r fakeRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	return scanValues(r.values, dest...)
}

func scanValues(values []any, dest ...any) error {
	if len(values) != len(dest) {
		return fmt.Errorf("got %d values for %d destinations", len(values), len(dest))
	}
	for i, d := range dest {
		if d == nil {
			continue
		}
		dv := reflect.ValueOf(d)
		if dv.Kind() != reflect.Ptr {
			return fmt.Errorf("destination %d is not a pointer", i)
		}
		elem := dv.Elem()
		if values[i] == nil {
			if elem.Kind() == reflect.Ptr {
				elem.Set(reflect.Zero(elem.Type()))
			}
			continue
		}
		v := reflect.ValueOf(values[i])
		if v.Type().AssignableTo(elem.Type()) {
			elem.Set(v)
		} else if v.Type().ConvertibleTo(elem.Type()) {
			elem.Set(v.Convert(elem.Type()))
		} else {
			return fmt.Errorf("cannot assign %T to %s", values[i], elem.Type())
		}
	}
	return nil
}

func newRepo(f *fakeDB) *MovieRepository {
	return &MovieRepository{q: db.New(f)}
}

func TestGetRange(t *testing.T) {
	genre := "comedy"
	dur := int32(90)
	wd := "Q1"
	poster := "http://p"
	rating := 7.5

	f := &fakeDB{queryFn: func(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
		if !strings.Contains(sql, "WHERE id BETWEEN") || len(args) != 2 || args[0] != int64(1) || args[1] != int64(3) {
			t.Fatalf("unexpected query args: %v", args)
		}
		return newRows(
			[]any{int64(1), "Solaris", int32(1972), "D", nil, nil, nil, nil, nil},
			[]any{int64(2), "Rich", int32(2001), "D2", &genre, &dur, &wd, &poster, &rating},
		), nil
	}}

	movies, err := newRepo(f).GetRange(context.Background(), 1, 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(movies) != 2 || movies[0].ID != 1 || movies[0].Genre != nil ||
		movies[1].PosterImageURL == nil || *movies[1].PosterImageURL != "http://p" ||
		movies[1].Ratings == nil || *movies[1].Ratings != 7.5 ||
		movies[1].DurationMinutes == nil || *movies[1].DurationMinutes != 90 {
		t.Fatalf("unexpected movies: %+v", movies)
	}

	f.queryFn = func(context.Context, string, ...any) (pgx.Rows, error) { return nil, errors.New("boom") }
	if _, err := newRepo(f).GetRange(context.Background(), 1, 3); err == nil {
		t.Fatal("expected error")
	}
}

func TestGetLast(t *testing.T) {
	rowValues := []any{int64(5), "Last", int32(2000), "D", nil, nil, nil, nil, nil}

	f := &fakeDB{queryRowFn: func(context.Context, string, ...any) pgx.Row {
		return fakeRow{values: rowValues}
	}}
	m, err := newRepo(f).GetLast(context.Background())
	if err != nil || m.ID != 5 || m.Title != "Last" {
		t.Fatalf("movie=%+v err=%v", m, err)
	}

	f.queryRowFn = func(context.Context, string, ...any) pgx.Row { return fakeRow{err: pgx.ErrNoRows} }
	if _, err := newRepo(f).GetLast(context.Background()); !errors.Is(err, domain.ErrMovieNotFound) {
		t.Fatalf("got %v", err)
	}

	f.queryRowFn = func(context.Context, string, ...any) pgx.Row { return fakeRow{err: errors.New("boom")} }
	if _, err := newRepo(f).GetLast(context.Background()); err == nil {
		t.Fatal("expected error")
	}
}

func TestIDs(t *testing.T) {
	f := &fakeDB{queryFn: func(context.Context, string, ...any) (pgx.Rows, error) {
		return newRows([]any{int64(1)}, []any{int64(2)}), nil
	}}
	ids, err := newRepo(f).IDs(context.Background())
	if err != nil || len(ids) != 2 || ids[0] != 1 || ids[1] != 2 {
		t.Fatalf("ids=%v err=%v", ids, err)
	}

	f.queryFn = func(context.Context, string, ...any) (pgx.Rows, error) { return nil, errors.New("boom") }
	if _, err := newRepo(f).IDs(context.Background()); err == nil {
		t.Fatal("expected error")
	}
}

func TestSave(t *testing.T) {
	f := &fakeDB{execFn: func(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
		if !strings.Contains(sql, "INSERT INTO movies") || len(args) != 9 {
			t.Fatalf("unexpected exec: %s args=%v", sql, args)
		}
		if args[0] != int64(1) || args[1] != "Solaris" || args[2] != int32(1972) || args[3] != "D" {
			t.Fatalf("unexpected args: %v", args)
		}
		return pgconn.NewCommandTag("INSERT 1"), nil
	}}

	genre := "drama"
	dur := int32(120)
	wd := "Q1"
	poster := "http://p"
	rating := 7.0
	err := newRepo(f).Save(context.Background(), domain.Movie{
		ID: 1, Title: "Solaris", Year: 1972, Director: "D",
		Genre: &genre, DurationMinutes: &dur, WikidataID: &wd,
		PosterImageURL: &poster, Ratings: &rating,
	})
	if err != nil {
		t.Fatal(err)
	}

	f.execFn = func(context.Context, string, ...any) (pgconn.CommandTag, error) {
		return pgconn.CommandTag{}, errors.New("boom")
	}
	if err := newRepo(f).Save(context.Background(), domain.Movie{ID: 1}); err == nil {
		t.Fatal("expected error")
	}
}

func TestAll(t *testing.T) {
	f := &fakeDB{queryFn: func(context.Context, string, ...any) (pgx.Rows, error) {
		return newRows([]any{int64(1), "A", int32(2000), "D", nil, nil, nil, nil, nil}), nil
	}}
	movies, err := newRepo(f).All(context.Background())
	if err != nil || len(movies) != 1 || movies[0].Title != "A" {
		t.Fatalf("movies=%+v err=%v", movies, err)
	}

	f.queryFn = func(context.Context, string, ...any) (pgx.Rows, error) { return nil, errors.New("boom") }
	if _, err := newRepo(f).All(context.Background()); err == nil {
		t.Fatal("expected error")
	}
}

func TestGetByIDs(t *testing.T) {
	f := &fakeDB{}
	movies, err := newRepo(f).GetByIDs(context.Background(), nil)
	if err != nil || movies == nil || len(movies) != 0 {
		t.Fatalf("empty ids: movies=%#v err=%v", movies, err)
	}

	f.queryFn = func(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
		if !strings.Contains(sql, "WHERE id = ANY") || len(args) != 1 {
			t.Fatalf("unexpected args: %v", args)
		}
		ids, ok := args[0].([]int64)
		if !ok || len(ids) != 2 || ids[0] != 1 || ids[1] != 2 {
			t.Fatalf("unexpected ids arg: %#v", args[0])
		}
		return newRows([]any{int64(1), "A", int32(2000), "D", nil, nil, nil, nil, nil}), nil
	}
	movies, err = newRepo(f).GetByIDs(context.Background(), []int{1, 2})
	if err != nil || len(movies) != 1 || movies[0].ID != 1 {
		t.Fatalf("movies=%+v err=%v", movies, err)
	}

	f.queryFn = func(context.Context, string, ...any) (pgx.Rows, error) { return nil, errors.New("boom") }
	if _, err := newRepo(f).GetByIDs(context.Background(), []int{1}); err == nil {
		t.Fatal("expected error")
	}
}
