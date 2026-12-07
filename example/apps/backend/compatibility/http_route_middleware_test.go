package compatibility

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/JacobDoucet/forge/example/apps/backend/generated/api"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/coded_error"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/http_server"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/permissions"
	"github.com/JacobDoucet/forge/example/apps/backend/generated/task_http"
)

type routeObservationWriter struct {
	http.ResponseWriter
	status int
}

func (w *routeObservationWriter) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *routeObservationWriter) Write(p []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(p)
}

type routeObservation struct {
	pattern string
	status  int
}

func observeGeneratedRoutes(seen *[]routeObservation) func(string, http.Handler) http.Handler {
	return func(pattern string, next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			observed := &routeObservationWriter{ResponseWriter: w}
			next.ServeHTTP(observed, r)
			*seen = append(*seen, routeObservation{pattern, observed.status})
		})
	}
}

func TestGeneratedRouteMiddlewareBeforeParsingAndAuthorization(t *testing.T) {
	var seen []routeObservation
	actorCalls := 0
	props := task_http.HandlerProps{
		Api: legacyPublic{},
		ResolveActor: func(r *http.Request) (permissions.Actor, error) {
			actorCalls++
			return nil, coded_error.NewUnauthorizedError()
		},
	}
	mux, err := task_http.RegisterRoutesWithMiddleware(props, observeGeneratedRoutes(&seen))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/id/private-one", "/id/private-two"} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, nil))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("unexpected status %d", rec.Code)
		}
	}
	want := []routeObservation{{"/id/{id}", 400}, {"/id/{id}", 400}}
	if actorCalls != 0 || !reflect.DeepEqual(seen, want) {
		t.Fatalf("actor calls=%d routes=%v; want no actor calls and %v", actorCalls, seen, want)
	}
}

func TestGeneratedServerRouteMiddlewareIncludesModelPrefix(t *testing.T) {
	client := api.NewUnimplementedClient()
	client.UseTaskClient(legacyPublic{})
	var resolveErr error = coded_error.NewUnauthorizedError()
	actorCalls := 0
	props := http_server.ServeMuxProps{
		ResolveActor: func(r *http.Request) (permissions.Actor, error) {
			actorCalls++
			return nil, resolveErr
		},
	}
	var seen []routeObservation
	mux, err := http_server.ServeMuxWithRouteMiddleware(&client, props, observeGeneratedRoutes(&seen))
	if err != nil {
		t.Fatal(err)
	}
	legacy, err := http_server.ServeMux(&client, props)
	if err != nil {
		t.Fatal(err)
	}
	explicitNil, err := http_server.ServeMuxWithRouteMiddleware(&client, props, nil)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		method, path, pattern string
		err                   error
		status                int
	}{
		{http.MethodGet, "/tasks/search", "/tasks/search", coded_error.NewUnauthorizedError(), 401},
		{http.MethodGet, "/tasks/id/private-one", "/tasks/id/{id}", coded_error.NewUnauthorizedError(), 401},
		{http.MethodGet, "/tasks/id/private-two", "/tasks/id/{id}", coded_error.NewUnauthorizedError(), 401},
		{http.MethodPost, "/tasks/create", "/tasks/create", coded_error.NewUnauthorizedError(), 401},
		{http.MethodPatch, "/tasks/update", "/tasks/update", coded_error.NewUnauthorizedError(), 401},
		{http.MethodDelete, "/tasks/delete/private-one", "/tasks/delete/{id}", coded_error.NewUnauthorizedError(), 401},
		{http.MethodPost, "/tasks/aggregate", "/tasks/aggregate", coded_error.NewUnauthorizedError(), 401},
		// Search already respects the coded error contract before #52.
		{http.MethodGet, "/tasks/search", "/tasks/search", errors.New("private backend failure"), 500},
	}
	for _, tc := range cases {
		t.Run(tc.method+tc.path+tc.err.Error(), func(t *testing.T) {
			resolveErr = tc.err
			before := len(seen)
			var body string
			for i, handler := range []http.Handler{mux, legacy, explicitNil} {
				rec := httptest.NewRecorder()
				handler.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, strings.NewReader("{}")))
				if rec.Code != tc.status {
					t.Fatalf("handler %d status=%d; want %d", i, rec.Code, tc.status)
				}
				if i == 0 {
					body = rec.Body.String()
				} else if rec.Body.String() != body {
					t.Fatalf("legacy/nil body differs: %q vs %q", rec.Body.String(), body)
				}
			}
			if len(seen) != before+1 || seen[before] != (routeObservation{tc.pattern, tc.status}) {
				t.Fatalf("observations = %v; want one new %v", seen, routeObservation{tc.pattern, tc.status})
			}
		})
	}
	if actorCalls != len(cases)*3 {
		t.Fatalf("actor calls=%d; want %d", actorCalls, len(cases)*3)
	}

	// The wrapper only sees matched leaves. Redirects and unmatched requests
	// remain the responsibility of the outer HTTP server.
	before, calls := len(seen), actorCalls
	for _, tc := range []struct {
		path   string
		status int
	}{{"/tasks", http.StatusMovedPermanently}, {"/tasks/no-such-route", http.StatusNotFound}, {"/no-such-model", http.StatusNotFound}} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if rec.Code != tc.status {
			t.Fatalf("%s status=%d; want %d", tc.path, rec.Code, tc.status)
		}
	}
	if len(seen) != before || actorCalls != calls {
		t.Fatalf("non-leaf routes invoked middleware or actor resolver")
	}
}

func TestGeneratedRouteMiddlewareRejectsNilHandler(t *testing.T) {
	resolve := func(*http.Request) (permissions.Actor, error) {
		return nil, coded_error.NewUnauthorizedError()
	}
	wrap := func(string, http.Handler) http.Handler { return nil }
	props := task_http.HandlerProps{Api: legacyPublic{}, ResolveActor: resolve}
	if mux, err := task_http.RegisterRoutesWithMiddleware(props, wrap); mux != nil || err == nil || !strings.Contains(err.Error(), "middleware returned nil handler") {
		t.Fatalf("model registration = %v, %v; want descriptive error", mux, err)
	}
	client := api.NewUnimplementedClient()
	if mux, err := http_server.ServeMuxWithRouteMiddleware(&client, http_server.ServeMuxProps{ResolveActor: resolve}, wrap); mux != nil || err == nil || !strings.Contains(err.Error(), "middleware returned nil handler") {
		t.Fatalf("server registration = %v, %v; want descriptive error", mux, err)
	}
}
