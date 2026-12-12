package types

import (
	"slices"
	"testing"
)

func TestErrorRegistryOrdersEqualStatusesByCode(t *testing.T) {
	registry := NewErrorRegistry()
	for _, code := range []string{"Z_CUSTOM", "A_CUSTOM"} {
		if err := registry.Register(CustomError{Code: code, HttpStatus: 404, Message: "Not found"}); err != nil {
			t.Fatal(err)
		}
	}
	want := []string{"A_CUSTOM", "NOT_FOUND", "Z_CUSTOM"}
	for i := 0; i < 20; i++ {
		var got []string
		for _, record := range registry.List() {
			if record.HttpStatus == 404 {
				got = append(got, record.Code)
			}
		}
		if !slices.Equal(want, got) {
			t.Fatalf("codes for HTTP 404 = %v, want %v", got, want)
		}
	}
}
