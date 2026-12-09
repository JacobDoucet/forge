package postgres_read

import (
	"context"
	"strings"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/internal/postgres_document"
	"example.com/forge-bootstrap-fixture/generated/internal/postgres_search_fixture"
)

func TestProjectedListMemberExpressionGuardsMalformedShapes(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	store := postgres_search_fixture.Stores(t, ctx, "list_member_guard")["work"]
	// Use a derived source to exercise shapes disallowed by the table constraint.
	query := "SELECT " + projectedListMemberExpression("payload", "$2::pg_catalog.text[]", "number", 1) +
		" FROM (SELECT $1::pg_catalog.jsonb AS payload) AS fixture"
	for _, tc := range []struct {
		payload, want string
	}{
		{`{"rank":"private fixture value"}`, "null"},
		{`[{"rank":2},null,["private fixture value"]]`, "[[1, 2], null, null]"},
	} {
		var projected []byte
		if err := store.Executor().QueryRow(ctx, query, tc.payload, []string{"rank"}).Scan(&projected); err != nil || string(projected) != tc.want {
			t.Fatalf("guard returned %s, want %s, err=%v", projected, tc.want, err)
		}
		members, err := postgres_document.DecodeProjectedListMember(projected, false, postgres_document.ScalarDecoder[int64](nil))
		if members != nil || err == nil || !strings.Contains(err.Error(), "invalid projected JSONB list member") ||
			strings.Contains(err.Error(), "private fixture value") {
			t.Fatalf("guard markers returned %+v, %v", members, err)
		}
	}
}
