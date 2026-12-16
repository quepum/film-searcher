package usecase

import (
	"reflect"
	"testing"
)

func TestTokenize(t *testing.T) {
	tests := []struct {
		in   string
		want []string
	}{
		{"", nil},
		{"   ", nil},
		{"Solaris", []string{"solaris"}},
		{"Andrei Tarkovsky!", []string{"andrei", "tarkovsky"}},
		{"Spider-Man 2: No Way Home", []string{"spider", "man", "2", "no", "way", "home"}},
		{"Тарковский, Андрей", []string{"тарковский", "андрей"}},
	}

	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			if got := Tokenize(tt.in); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("Tokenize(%q) = %#v, want %#v", tt.in, got, tt.want)
			}
		})
	}
}
