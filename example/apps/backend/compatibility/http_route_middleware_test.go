package compatibility

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/JacobDoucet/forge/example/apps/backend/generated/permissions"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/task_http"
)

func TestGeneratedRouteMiddlewareBeforeParsingAndAuthorization(t *testing.T) {
	var seen []string
	var actorCalls int
	props := task_http.HandlerProps{
		Api: legacyPublic{},
		ResolveActor: func(r *http.Request) (permissions.Actor, error) {
			actorCalls++
			return nil, errors.New("denied")
		},
	}
	mux, err := task_http.RegisterRoutesWithMiddleware(props, func(pattern string, next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			seen = append(seen, pattern)
			next.ServeHTTP(w, r)
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	// A malformed select request fails before ResolveActor. Instrumentation
	// must still see the registered route, not the private identifier.
	for _, path := range []string{"/id/private-one", "/id/private-two"} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, nil))
		if rec.Code < 400 {
			t.Fatalf("unexpected status %d", rec.Code)
		}
	}
	if actorCalls != 0 || len(seen) != 2 || seen[0] != "/id/{id}" || seen[1] != "/id/{id}" {
		t.Fatalf("actor calls=%d routes=%v", actorCalls, seen)
	}
	// Legacy registration remains callable without middleware.
	if _, err := task_http.RegisterRoutes(props); err != nil {
		t.Fatal(err)
	}
}
