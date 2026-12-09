package postgres_read

import (
	"context"
	"testing"
	"time"

	"example.com/forge-bootstrap-fixture/generated/internal/postgres_search_fixture"
)

func TestProjectedMapMemberExpressionGuardsMalformedShapes(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	store := postgres_search_fixture.Stores(t, ctx, "map_member_guard")["work"]
	query := "SELECT " + projectedMapMemberExpression("payload", "$2::pg_catalog.text[]", "number", 1) +
		" FROM (SELECT $1::pg_catalog.jsonb AS payload) AS fixture"
	for _, tc := range []struct{ payload, want string }{
		{`["private fixture value"]`, "null"},
		{`{"bad":["private fixture value"],"nullable":null}`, `{"bad": [], "nullable": null}`},
	} {
		var projected []byte
		if err := store.Executor().QueryRow(ctx, query, tc.payload, []string{"rank"}).Scan(&projected); err != nil || string(projected) != tc.want {
			t.Fatalf("guard returned %s, want %s, err=%v", projected, tc.want, err)
		}
	}
}
