package domain

import (
	"encoding/json"
	"testing"
)

func TestPartialError(t *testing.T) {
	err := &PartialError{Failed: []MovieError{{ID: 1}, {ID: 2}}}
	if err.Error() == "" {
		t.Fatal("empty error string")
	}
}

func TestMovieJSONOptionalFields(t *testing.T) {
	base := Movie{ID: 1, Title: "Solaris", Year: 1972, Director: "Tarkovsky"}
	data, err := json.Marshal(base)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != `{"id":1,"title":"Solaris","year":1972,"director":"Tarkovsky"}` {
		t.Fatalf("unexpected json: %s", data)
	}

	genre := "sci-fi"
	base.Genre = &genre
	data, err = json.Marshal(base)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != `{"id":1,"title":"Solaris","year":1972,"director":"Tarkovsky","genre":"sci-fi"}` {
		t.Fatalf("unexpected json: %s", data)
	}
}
