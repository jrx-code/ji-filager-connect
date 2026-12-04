package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func serve(t *testing.T, b backend, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()

	recorder := httptest.NewRecorder()
	routes(func() backend { return b }).ServeHTTP(recorder, httptest.NewRequest(method, path, strings.NewReader(body)))

	return recorder
}

func into[T any](t *testing.T, recorder *httptest.ResponseRecorder, want int) T {
	t.Helper()

	if recorder.Code != want {
		t.Fatalf("answered %d, want %d: %s", recorder.Code, want, recorder.Body)
	}

	var value T
	if err := json.Unmarshal(recorder.Body.Bytes(), &value); err != nil {
		t.Fatal(err)
	}

	return value
}

func refusal(t *testing.T, recorder *httptest.ResponseRecorder) (string, map[string]any) {
	t.Helper()

	var problem struct {
		Code   string         `json:"code"`
		Params map[string]any `json:"params"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &problem); err != nil {
		t.Fatalf("not JSON: %s", recorder.Body)
	}

	return problem.Code, problem.Params
}

func TestTheBuiltInStockKeepsWhatIsAdded(t *testing.T) {
	dir := t.TempDir()
	b := newBuiltin(dir, "CORE")

	made := into[Filament](t, serve(t, b, http.MethodPost, "/filaments",
		`{"name":"Galaxy Black","vendor":"Prusament","material":"PETG","color":"#222222","weight":1000}`), http.StatusCreated)
	if made.ID != 1 || *made.Color != "222222" || *made.Diameter != 1.75 {
		t.Fatalf("wrong profile: %+v", made)
	}

	spool := into[Spool](t, serve(t, b, http.MethodPost, "/spools",
		`{"filament_id":1,"remaining":640,"location":"Shelf A"}`), http.StatusCreated)
	if spool.ID != 1 || *spool.Initial != 1000 || *spool.Remaining != 640 || *spool.Location != "Shelf A" {
		t.Fatalf("wrong spool: %+v", spool)
	}

	// A new process reads the same file.
	stock := into[Stock](t, serve(t, newBuiltin(dir, "CORE"), http.MethodGet, "/status", ""), http.StatusOK)
	if len(stock.Spools) != 1 || stock.Spools[0].Name != "Galaxy Black" || stock.Backend != backendBuiltin ||
		stock.FilagerURL != "" || !stock.Printer.Known || stock.Printer.SpoolID != nil {
		t.Fatalf("wrong stock: %+v", stock)
	}

	catalog := into[Catalog](t, serve(t, b, http.MethodGet, "/catalog", ""), http.StatusOK)
	if len(catalog.Filaments) != 1 || catalog.Filaments[0].Spools != 1 || len(catalog.Places) != 1 || catalog.Places[0].Free != nil {
		t.Fatalf("wrong catalog: %+v", catalog)
	}

	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Fatalf("the data directory holds %d files, want only %s", len(entries), stockFile)
	}
}

func TestTheBuiltInStockRefusesWhatFilagerRefuses(t *testing.T) {
	b := newBuiltin(t.TempDir(), "")
	serve(t, b, http.MethodPost, "/filaments", `{"name":"Black","material":"PLA","weight":750}`)
	serve(t, b, http.MethodPost, "/spools", `{"filament_id":1}`)
	serve(t, b, http.MethodPost, "/spools", `{"filament_id":1,"remaining":0}`)

	cases := []struct {
		label, method, path, body, code, key string
	}{
		{"duplicate profile", "POST", "/filaments", `{"name":"black","material":"pla"}`, "MANAGE_REFUSED", "duplicate"},
		{"profile in use", "POST", "/filaments/remove", `{"id":1}`, "MANAGE_REFUSED", "inUse"},
		{"unknown profile", "POST", "/spools", `{"filament_id":9}`, "MANAGE_REFUSED", "gone"},
		{"too much left", "POST", "/spools", `{"filament_id":1,"remaining":800}`, "BAD_REQUEST", ""},
		{"bad colour", "POST", "/filaments", `{"name":"X","material":"PLA","color":"red"}`, "BAD_REQUEST", ""},
		{"no name", "POST", "/filaments", `{"name":" ","material":"PLA"}`, "BAD_REQUEST", ""},
		{"empty spool", "POST", "/assign", `{"id":2,"expected":0}`, "ASSIGN_REFUSED", "empty"},
		{"stale view", "POST", "/assign", `{"id":1,"expected":5}`, "ASSIGN_REFUSED", "changed"},
		{"weight over initial", "POST", "/spools/weight", `{"id":1,"remaining":751}`, "BAD_REQUEST", ""},
		{"not JSON", "POST", "/spools", `nope`, "BAD_REQUEST", ""},
	}

	for _, one := range cases {
		recorder := serve(t, b, one.method, one.path, one.body)

		code, params := refusal(t, recorder)
		if !strings.HasSuffix(code, one.code) || (one.key != "" && params["key"] != one.key) {
			t.Errorf("%s: answered %d %s %v", one.label, recorder.Code, code, params)
		}
	}
}

func TestTheLoadedSpoolStaysUntilAnotherIsLoaded(t *testing.T) {
	b := newBuiltin(t.TempDir(), "")
	serve(t, b, http.MethodPost, "/filaments", `{"name":"Black","material":"PLA","weight":750}`)
	serve(t, b, http.MethodPost, "/spools", `{"filament_id":1}`)
	serve(t, b, http.MethodPost, "/spools", `{"filament_id":1}`)

	into[map[string]int](t, serve(t, b, http.MethodPost, "/assign", `{"id":1,"expected":0}`), http.StatusOK)

	if code, params := refusal(t, serve(t, b, http.MethodPost, "/spools/remove", `{"id":1}`)); !strings.HasSuffix(code, "MANAGE_REFUSED") || params["key"] != "loaded" {
		t.Fatalf("removing the loaded spool answered %s %v", code, params)
	}

	into[map[string]int](t, serve(t, b, http.MethodPost, "/assign", `{"id":2,"expected":1}`), http.StatusOK)
	into[One](t, serve(t, b, http.MethodPost, "/spools/remove", `{"id":1}`), http.StatusOK)

	changed := into[Spool](t, serve(t, b, http.MethodPost, "/spools/weight", `{"id":2,"remaining":12.5}`), http.StatusOK)
	if *changed.Remaining != 12.5 {
		t.Fatalf("weight not set: %+v", changed)
	}

	stock := into[Stock](t, serve(t, b, http.MethodGet, "/status", ""), http.StatusOK)
	if len(stock.Spools) != 1 || *stock.Printer.SpoolID != 2 {
		t.Fatalf("wrong stock: %+v", stock)
	}

	into[One](t, serve(t, b, http.MethodPost, "/spools/remove", `{"id":7}`), http.StatusOK)
}

func TestABrokenStockFileIsAStoreFailure(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, stockFile), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}

	recorder := serve(t, newBuiltin(dir, ""), http.MethodGet, "/status", "")
	if code, _ := refusal(t, recorder); recorder.Code != http.StatusInternalServerError || !strings.HasSuffix(code, "STORE_FAILED") {
		t.Fatalf("answered %d %s", recorder.Code, code)
	}
}

func TestTheBackendSetting(t *testing.T) {
	for _, one := range []struct {
		backend, token, want string
	}{
		{"", "", backendBuiltin},
		{"auto", "secret", backendFilager},
		{"AUTO", "", backendBuiltin},
		{"filager", "", backendFilager},
		{"builtin", "secret", backendBuiltin},
		{"spoolman", "", ""},
	} {
		got, err := Settings{Backend: one.backend, Token: one.token}.choose()
		if got != one.want || (one.want == "") != (err != nil) {
			t.Errorf("%q with token %q chose %q, %v", one.backend, one.token, got, err)
		}
	}

	held := &app{filager: newFilager()}
	if err := held.configure(Settings{Backend: "builtin"}, ""); err == nil {
		t.Fatal("the built-in stock started without a data directory")
	}

	if err := held.configure(Settings{}, t.TempDir()); err != nil {
		t.Fatal(err)
	}

	if _, local := held.get().(*builtin); !local {
		t.Fatal("no token chose Filager")
	}
}

func TestFilagerManagementSendsTheTokenAndRelaysRefusals(t *testing.T) {
	var seen []string

	f := configured(t, func(w http.ResponseWriter, r *http.Request) {
		user, pass, _ := r.BasicAuth()
		seen = append(seen, r.Method+" "+r.URL.Path+" "+user+":"+pass)

		switch r.URL.Path {
		case catalogPath:
			_, _ = w.Write([]byte(`{"filaments":[{"id":10,"name":"Black","spools":2}],"places":[{"key":"filager:shelf:A","name":"Półka A","free":4}]}`))
		case spoolsPath:
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":30,"name":"Black","remaining":900,"initial":1000}`))
		case removeFilamentPath:
			w.WriteHeader(http.StatusConflict)
			_, _ = w.Write([]byte(`{"error":"Profil filamentu jest używany przez szpulę."}`))
		case filamentsPath:
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"Sprawdź pole nazwa."}`))
		default:
			w.WriteHeader(http.StatusTeapot)
		}
	})

	catalog := into[Catalog](t, serve(t, f, http.MethodGet, "/catalog", ""), http.StatusOK)
	if *catalog.Places[0].Free != 4 || catalog.Filaments[0].Spools != 2 {
		t.Fatalf("wrong catalog: %+v", catalog)
	}

	into[Spool](t, serve(t, f, http.MethodPost, "/spools", `{"filament_id":10,"remaining":900}`), http.StatusCreated)

	recorder := serve(t, f, http.MethodPost, "/filaments/remove", `{"id":10}`)
	if code, params := refusal(t, recorder); recorder.Code != http.StatusConflict || !strings.HasSuffix(code, "MANAGE_REFUSED") ||
		params["key"] != "" || !strings.Contains(recorder.Body.String(), "używany") {
		t.Fatalf("refusal lost: %d %s", recorder.Code, recorder.Body)
	}

	recorder = serve(t, f, http.MethodPost, "/filaments", `{"name":"X","material":"PLA"}`)
	if code, _ := refusal(t, recorder); recorder.Code != http.StatusBadRequest || !strings.HasSuffix(code, "BAD_REQUEST") {
		t.Fatalf("bad field lost: %d %s", recorder.Code, recorder.Body)
	}

	recorder = serve(t, f, http.MethodPost, "/spools/remove", `{"id":3}`)
	if code, _ := refusal(t, recorder); !strings.HasSuffix(code, "FILAGER_UNAVAILABLE") || strings.Contains(recorder.Body.String(), "secret") {
		t.Fatalf("an unexpected status is not unavailable: %s", recorder.Body)
	}

	// A body the extension refuses itself never reaches Filager.
	before := len(seen)
	serve(t, f, http.MethodPost, "/filaments", `{"name":"","material":"PLA"}`)
	serve(t, f, http.MethodPost, "/spools", `{"filament_id":0}`)

	if len(seen) != before {
		t.Fatalf("Filager was asked about a bad body: %v", seen[before:])
	}

	for _, line := range seen {
		if !strings.HasSuffix(line, "connect:secret") {
			t.Fatalf("a request without the token: %s", line)
		}
	}
}
