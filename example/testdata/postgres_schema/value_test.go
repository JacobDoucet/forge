package bootstrap_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/persistence/postgres_schema"
	"example.com/forge-bootstrap-fixture/generated/persistence/postgres_value"
)

func TestGeneratedValueValidation(t *testing.T) {
	const canonical = "0123456789abcdef01234567"
	id, err := postgres_value.NormalizeID("0123456789ABCDEF01234567")
	if err != nil || id != canonical {
		t.Fatalf("normalized ID = %q, err = %v", id, err)
	}
	for _, invalid := range []string{"", canonical + "0", " " + canonical[1:], "0123456789abcdeg01234567"} {
		if id, err := postgres_value.NormalizeID(invalid); id != "" || !errors.Is(err, postgres_value.ErrInvalidID) {
			t.Errorf("invalid ID accepted: %q, %v", id, err)
		}
	}
	text := "étiquette 水"
	checkedText, err := postgres_value.Text(&text)
	if err != nil || checkedText == nil || *checkedText != text {
		t.Fatalf("checked text = %v, err = %v", checkedText, err)
	}
	text = "changed"
	if *checkedText != "étiquette 水" {
		t.Fatal("validated text changed with the source pointer")
	}
	for _, invalid := range []string{"contains\x00null", "invalid\xffUTF-8"} {
		if value, err := postgres_value.Text(&invalid); value != nil || err == nil {
			t.Errorf("invalid text accepted: %v, %v", value, err)
		}
	}
	if value, err := postgres_value.Text(nil); value != nil || err != nil {
		t.Fatalf("absent text = %v, err = %v", value, err)
	}
	if value, err := postgres_value.Timestamp(nil); value != nil || err != nil {
		t.Fatalf("absent timestamp = %v, err = %v", value, err)
	}
	var zero time.Time
	if value, err := postgres_value.Timestamp(&zero); value == nil || !value.IsZero() || err != nil {
		t.Fatalf("present zero timestamp = %v, err = %v", value, err)
	}
	outsideWireYear := time.Date(9999, time.December, 31, 23, 59, 59, 0, time.FixedZone("west", -3600))
	if value, err := postgres_value.Timestamp(&outsideWireYear); value != nil || err == nil {
		t.Fatalf("out-of-range UTC timestamp accepted: %v, %v", value, err)
	}
}

func TestGeneratedValuesRoundTripOnPostgres(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	dsn := fixtureDSN(t)
	admin := newPool(t, ctx, dsn, "")
	work := createStore(t, ctx, admin, dsn, "values")
	audit := createStore(t, ctx, admin, dsn, "value_audit")
	if err := postgres_schema.CreateStoreSchemas(ctx, postgres_schema.StoreBindings{"audit": audit, "work": work}); err != nil {
		t.Fatal(err)
	}

	absentID, err := postgres_value.NewID()
	if err != nil {
		t.Fatal(err)
	}
	presentID, err := postgres_value.NewID()
	if err != nil {
		t.Fatal(err)
	}
	if len(presentID) != 24 || presentID == absentID || strings.ToLower(presentID) != presentID {
		t.Fatalf("unexpected generated IDs %q and %q", absentID, presentID)
	}
	label, err := postgres_value.Text(pointer("étiquette 水"))
	if err != nil {
		t.Fatal(err)
	}
	details, err := postgres_value.Text(pointer(""))
	if err != nil {
		t.Fatal(err)
	}
	input := time.Date(1969, time.December, 31, 18, 59, 59, 999999999, time.FixedZone("west", -5*3600))
	timestamp, err := postgres_value.Timestamp(&input)
	wantTime := time.UnixMilli(-1).UTC()
	if err != nil || timestamp == nil || *timestamp != wantTime {
		t.Fatalf("timestamp = %v, want %v, err = %v", timestamp, wantTime, err)
	}

	const insert = `INSERT INTO notes (id, label, details, "observedAt", enabled, counter) VALUES ($1, $2, $3, $4, $5, $6)`
	if _, err := work.Pool.Exec(ctx, insert, absentID, "absent", (*string)(nil), (*time.Time)(nil), (*bool)(nil), (*int64)(nil)); err != nil {
		t.Fatal(err)
	}
	if _, err := work.Pool.Exec(ctx, insert, presentID, label, details, timestamp, pointer(false), pointer(int64(0))); err != nil {
		t.Fatal(err)
	}
	const query = `SELECT label, details, "observedAt", enabled, counter FROM notes WHERE id = $1`
	var gotLabel string
	var gotDetails *string
	var gotTime *time.Time
	var gotEnabled *bool
	var gotCounter *int64
	if err := work.Pool.QueryRow(ctx, query, absentID).Scan(&gotLabel, &gotDetails, &gotTime, &gotEnabled, &gotCounter); err != nil {
		t.Fatal(err)
	}
	if gotDetails != nil || gotTime != nil || gotEnabled != nil || gotCounter != nil {
		t.Fatal("absent scalar values did not round-trip as SQL NULL")
	}
	id, err := postgres_value.NormalizeID(strings.ToUpper(presentID))
	if err != nil || id != presentID {
		t.Fatalf("normalize generated ID = %q, err = %v", id, err)
	}
	if err := work.Pool.QueryRow(ctx, query, id).Scan(&gotLabel, &gotDetails, &gotTime, &gotEnabled, &gotCounter); err != nil {
		t.Fatal(err)
	}
	decoded, err := postgres_value.Timestamp(gotTime)
	if gotLabel != *label || gotDetails == nil || *gotDetails != "" || gotEnabled == nil || *gotEnabled || gotCounter == nil || *gotCounter != 0 ||
		err != nil || decoded == nil || *decoded != wantTime {
		t.Fatalf("present values did not round-trip: label=%q details=%v timestamp=%v enabled=%v counter=%v err=%v", gotLabel, gotDetails, decoded, gotEnabled, gotCounter, err)
	}
}

func pointer[T any](value T) *T { return &value }
