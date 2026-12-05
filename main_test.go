package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/prusa3d/prusa-connect/sdk/routesapi"
)

const stockAnswer = `{"printer":{"name":"P","state":"IDLE","spool_id":1,"known":true},"spools":[{"id":1,"name":"Black","remaining":120.5}]}`

func get(t *testing.T, f *filager, path string) *httptest.ResponseRecorder {
	t.Helper()

	recorder := httptest.NewRecorder()
	routes(func() backend { return f }).ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))

	return recorder
}

func code(t *testing.T, recorder *httptest.ResponseRecorder) string {
	t.Helper()

	var problem struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &problem); err != nil {
		t.Fatalf("not JSON: %v", err)
	}

	return problem.Code
}

func configured(t *testing.T, handler http.HandlerFunc) *filager {
	t.Helper()

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	f := newFilager()
	if err := f.configure(Settings{URL: server.URL + "/", Token: "secret", Printer: "CORE"}); err != nil {
		t.Fatal(err)
	}

	return f
}

func TestStatusSendsTheTokenAndAnswersTheStock(t *testing.T) {
	calls := 0
	f := configured(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		if user, pass, _ := r.BasicAuth(); user != tokenUser || pass != "secret" || r.URL.Path != statusPath || r.Method != http.MethodGet {
			t.Errorf("unexpected request %s %s as %s", r.Method, r.URL.Path, user)
		}
		_, _ = w.Write([]byte(stockAnswer))
	})

	for range 2 {
		recorder := get(t, f, "/status")
		if recorder.Code != http.StatusOK {
			t.Fatalf("answered %d", recorder.Code)
		}

		var stock Stock
		if err := json.Unmarshal(recorder.Body.Bytes(), &stock); err != nil {
			t.Fatal(err)
		}

		if *stock.Printer.SpoolID != 1 || *stock.Spools[0].Remaining != 120.5 || stock.ConnectPrinter != "CORE" || !strings.HasPrefix(stock.FilagerURL, "http://127.0.0.1") {
			t.Fatalf("wrong stock: %s", recorder.Body)
		}
	}

	if calls != 1 {
		t.Fatalf("Filager was asked %d times, want 1", calls)
	}
}

func TestEveryBadAnswerIsARefusal(t *testing.T) {
	for label, handler := range map[string]http.HandlerFunc{
		"refused token": func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusForbidden) },
		"redirect": func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Location", "/login")
			w.WriteHeader(http.StatusFound)
		},
		"not JSON":  func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("<html>")) },
		"no spools": func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("{}")) },
	} {
		recorder := get(t, configured(t, handler), "/status")
		if recorder.Code != http.StatusBadGateway || code(t, recorder) != FilagerUnavailable.Code().String() {
			t.Errorf("%s: answered %d %s", label, recorder.Code, recorder.Body)
		}

		if strings.Contains(recorder.Body.String(), "secret") {
			t.Errorf("%s: the answer holds the token", label)
		}
	}
}

func TestNoTokenIsNotConfigured(t *testing.T) {
	f := newFilager()
	if err := f.configure(Settings{URL: "https://filager.example"}); err != nil {
		t.Fatal(err)
	}

	if got := code(t, get(t, f, "/status")); got != NotConfigured.Code().String() {
		t.Fatalf("got %s", got)
	}
}

func TestABadAddressIsRefused(t *testing.T) {
	for _, address := range []string{"ftp://x", "filamenty", "https://a:b@host"} {
		if newFilager().configure(Settings{URL: address}) == nil {
			t.Errorf("%s was accepted", address)
		}
	}
}

func TestAnUnknownPathIsRefusedByCode(t *testing.T) {
	recorder := get(t, newFilager(), "/nothing")
	if recorder.Code != http.StatusNotFound || code(t, recorder) != RouteNotFound.Code().String() {
		t.Fatalf("answered %d %s", recorder.Code, recorder.Body)
	}
}

func TestFilagerRequiresAnExplicitURL(t *testing.T) {
	f := newFilager()
	if err := f.configure(Settings{Token: "secret"}); err == nil {
		t.Fatal("configured Filager without an explicit address")
	}
}

func TestTheManifestAgreesWithTheCode(t *testing.T) {
	manifest, err := os.ReadFile("module.yaml")
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{"version: " + string(release), "name: " + name} {
		if !strings.Contains(string(manifest), want) {
			t.Errorf("module.yaml lacks %q", want)
		}
	}
}

func post(f *filager, body string) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	request, err := routesapi.Request{Method: http.MethodPost, Path: "/assign", Body: []byte(body), Principal: "tester"}.HTTP(context.Background())
	if err != nil {
		panic(err)
	}
	routes(func() backend { return f }).ServeHTTP(recorder, request)

	return recorder
}

func TestAssignSendsTheSpoolAndDropsTheOldStock(t *testing.T) {
	reads, sent := 0, ""
	f := configured(t, func(w http.ResponseWriter, r *http.Request) {
		if user, pass, _ := r.BasicAuth(); user != tokenUser || pass != "secret" {
			t.Error("wrong credential")
		}
		if r.Method == http.MethodPost && r.URL.Path == assignPath {
			body, _ := io.ReadAll(r.Body)
			sent = string(body)
			_, _ = w.Write([]byte(`{"id":2}`))

			return
		}
		reads++
		_, _ = w.Write([]byte(stockAnswer))
	})

	get(t, f, "/status")

	if recorder := post(f, `{"id":2,"expected":0}`); recorder.Code != http.StatusOK {
		t.Fatalf("answered %d %s", recorder.Code, recorder.Body)
	}

	get(t, f, "/status")

	if sent != `{"id":2,"expected":0}` || reads != 2 {
		t.Fatalf("sent %s, %d reads", sent, reads)
	}
}

func TestAssignRefusals(t *testing.T) {
	for _, one := range []struct {
		status     int
		body, want string
	}{
		{http.StatusConflict, `{"error":"Trwa wydruk."}`, AssignRefused.Code().String()},
		{http.StatusConflict, `{}`, FilagerUnavailable.Code().String()},
		{http.StatusForbidden, `{"error":"x"}`, FilagerUnavailable.Code().String()},
		{http.StatusFound, ``, FilagerUnavailable.Code().String()},
	} {
		f := configured(t, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(one.status)
			_, _ = w.Write([]byte(one.body))
		})

		recorder := post(f, `{"id":2,"expected":1}`)
		if got := code(t, recorder); got != one.want {
			t.Errorf("%d %s: got %s", one.status, one.body, got)
		}

		if one.want == AssignRefused.Code().String() && !strings.Contains(recorder.Body.String(), "Trwa wydruk.") {
			t.Errorf("the reason is lost: %s", recorder.Body)
		}
	}
}

func TestABadAssignmentNeverReachesFilager(t *testing.T) {
	f := configured(t, func(http.ResponseWriter, *http.Request) { t.Error("Filager was asked") })
	for _, body := range []string{``, `{}`, `{"id":2}`, `{"id":0,"expected":1}`, `{"id":2,"expected":-1}`, `{"id":"2","expected":1}`} {
		if got := code(t, post(f, body)); got != BadAssignment.Code().String() {
			t.Errorf("%s: got %s", body, got)
		}
	}
}

// hosted builds a request as the host hands it to the module, with the
// principal the host authorized; an empty principal is a request that did not
// come through the host.
func hosted(t *testing.T, method, path, body, principal string) *http.Request {
	t.Helper()

	request, err := routesapi.Request{Method: method, Path: path, Body: []byte(body), Principal: principal}.HTTP(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	return request
}

// writeBodies is a valid body for each write route. The routes come from
// openapi.json, so a new write route without a body here fails the test.
var writeBodies = map[string]string{ //nolint:gochecknoglobals // test table.
	"/assign":           `{"id":2,"expected":0}`,
	"/spools":           `{"filament_id":1}`,
	"/spools/remove":    `{"id":1}`,
	"/spools/weight":    `{"id":1,"remaining":100}`,
	"/filaments":        `{"name":"x","material":"PLA"}`,
	"/filaments/remove": `{"id":1}`,
}

// writeRoutes is every path openapi.json documents with a method other than GET.
func writeRoutes(t *testing.T) []string {
	t.Helper()

	var doc struct {
		Paths map[string]map[string]json.RawMessage `json:"paths"`
	}
	if err := json.Unmarshal(openAPI, &doc); err != nil {
		t.Fatal(err)
	}

	var out []string
	for path, methods := range doc.Paths {
		for method := range methods {
			if method != "get" {
				out = append(out, path)

				break
			}
		}
	}

	if len(out) == 0 {
		t.Fatal("openapi.json documents no write route")
	}

	return out
}

func TestEveryWriteRouteRefusesARequestWithoutAPrincipal(t *testing.T) {
	routesSeen := writeRoutes(t)
	if len(routesSeen) != len(writeBodies) {
		t.Errorf("openapi.json has %d write routes, the test knows %d", len(routesSeen), len(writeBodies))
	}

	for _, path := range routesSeen {
		body, known := writeBodies[path]
		if !known {
			t.Errorf("%s is a write route with no body in writeBodies", path)

			continue
		}

		for _, principal := range []string{"", "user:operator"} {
			b := newBuiltin(t.TempDir(), "")
			calls := 0
			recorder := httptest.NewRecorder()
			routes(func() backend { calls++; return b }).ServeHTTP(recorder, hosted(t, http.MethodPost, path, body, principal))

			if principal == "" {
				if got := code(t, recorder); got != NoPrincipal.Code().String() || recorder.Code != http.StatusUnauthorized {
					t.Errorf("%s without a principal: %d %s", path, recorder.Code, got)
				}
				if calls != 0 {
					t.Errorf("%s without a principal reached the backend", path)
				}

				continue
			}

			// positive control: the same request with a principal gets past the guard
			if calls == 0 || recorder.Code == http.StatusUnauthorized {
				t.Errorf("%s with a principal: %d, backend calls %d", path, recorder.Code, calls)
			}
		}
	}
}
