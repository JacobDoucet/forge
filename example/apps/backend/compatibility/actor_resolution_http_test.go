package compatibility

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/JacobDoucet/forge/example/apps/backend/generated/coded_error"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/permissions"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/task_api"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/task_http"
)

// A non-nil client with a nil embedded interface deliberately panics if a
// handler enters a model operation after actor resolution has failed.
type actorResolutionUnreachableClient struct {
	task_api.Client
}

func TestGeneratedActorResolutionErrorContract(t *testing.T) {
	operations := []struct {
		name, method, path string
	}{
		{"Search", http.MethodGet, "/search"},
		{"SelectById", http.MethodGet, "/id/507f1f77bcf86cd799439011"},
		{"Create", http.MethodPost, "/create"},
		{"Update", http.MethodPatch, "/update"},
		{"Delete", http.MethodDelete, "/delete/507f1f77bcf86cd799439011"},
		{"Aggregate", http.MethodPost, "/aggregate"},
	}
	cases := []struct {
		name   string
		err    error
		status int
		code   string
	}{
		{"unauthenticated", coded_error.NewUnauthorizedError(), http.StatusUnauthorized, "UNAUTHORIZED"},
		{"wrapped unauthenticated", fmt.Errorf("resolve: %w", coded_error.NewUnauthorizedError()), http.StatusUnauthorized, "UNAUTHORIZED"},
		{"forbidden", coded_error.NewActorAccessForbiddenError(), http.StatusForbidden, "ACTOR_ACCESS_FORBIDDEN"},
		{"wrapped forbidden", fmt.Errorf("resolve: %w", coded_error.NewActorAccessForbiddenError()), http.StatusForbidden, "ACTOR_ACCESS_FORBIDDEN"},
		{"internal", errors.New("private backend failure"), http.StatusInternalServerError, "UNEXPECTED"},
		{"wrapped internal", fmt.Errorf("resolve: %w", errors.New("private backend failure")), http.StatusInternalServerError, "UNEXPECTED"},
	}

	for _, op := range operations {
		for _, tc := range cases {
			t.Run(op.name+"/"+tc.name, func(t *testing.T) {
				resolved, reported := 0, 0
				routes, err := task_http.RegisterRoutes(task_http.HandlerProps{
					Api: &actorResolutionUnreachableClient{},
					ResolveActor: func(*http.Request) (permissions.Actor, error) {
						resolved++
						return nil, tc.err
					},
					OnError: func(handler string, err error) {
						reported++
						if handler != op.name+"<Task>" || err != tc.err {
							t.Errorf("OnError(%q, %v), want %q and original error", handler, err, op.name+"<Task>")
						}
					},
				})
				if err != nil {
					t.Fatal(err)
				}
				req := httptest.NewRequest(op.method, op.path, strings.NewReader("{}"))
				rec := httptest.NewRecorder()
				routes.ServeHTTP(rec, req)
				if rec.Code != tc.status || strings.TrimSpace(rec.Body.String()) != tc.code {
					t.Errorf("response = %d %q; want %d %q", rec.Code, rec.Body.String(), tc.status, tc.code)
				}
				if resolved != 1 || reported != 1 {
					t.Errorf("resolver calls = %d, error hook calls = %d; want 1 each", resolved, reported)
				}
			})
		}
	}
}
