// Command ji-filager is the process half of the JI-Filager extension for Prusa
// Connect Local. It serves the spool stock, puts a spool on the printer and
// manages spools and filament profiles. The stock lives in Filager, or, without
// Filager, in a file in the module's own data directory (builtin.go).
package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"time"

	"github.com/prusa3d/prusa-connect/sdk/extension"
	"github.com/prusa3d/prusa-connect/sdk/fault"
	"github.com/prusa3d/prusa-connect/sdk/routesapi"
	"github.com/prusa3d/prusa-connect/sdk/wire"
	"github.com/prusa3d/prusa-connect/sdk/wirerpc"
)

const (
	name    = "ji-filager"
	release = extension.Version("0.5.2")

	statusPath = "/api/connect/v1/status"
	assignPath = "/api/connect/v1/assign"
	tokenUser  = "connect"

	requestTimeout = 8 * time.Second
	cacheFor       = 10 * time.Second
	bodyLimit      = 4 << 20
)

// Settings is this instance's config block over the defaults of module.yaml.
type Settings struct {
	Backend string `json:"backend"`
	URL     string `json:"filager_url"`
	Token   string `json:"filager_token"`
	Printer string `json:"printer"`
}

// The values of the backend setting. Auto is Filager when a token is set.
const (
	backendAuto    = "auto"
	backendFilager = "filager"
	backendBuiltin = "builtin"
)

// choose names the backend the settings ask for.
func (s Settings) choose() (string, error) {
	switch strings.ToLower(strings.TrimSpace(s.Backend)) {
	case "", backendAuto:
		if strings.TrimSpace(s.Token) != "" {
			return backendFilager, nil
		}

		return backendBuiltin, nil
	case backendFilager:
		return backendFilager, nil
	case backendBuiltin:
		return backendBuiltin, nil
	default:
		return "", errors.New("backend is auto, filager or builtin")
	}
}

// Printer is what Filager knows about the printer. Known is false when Filager
// could not ask FilaBridge, which is not the same as an empty toolhead.
type Printer struct {
	Name    string  `json:"name"`
	State   *string `json:"state"`
	SpoolID *int    `json:"spool_id"`
	Known   bool    `json:"known"`
}

// Spool is one active spool as Filager lists it.
type Spool struct {
	ID        int      `json:"id"`
	Name      string   `json:"name"`
	Material  *string  `json:"material"`
	Vendor    *string  `json:"vendor"`
	Color     *string  `json:"color"`
	Colors    *string  `json:"colors"`
	Remaining *float64 `json:"remaining"`
	Initial   *float64 `json:"initial"`
	Location  *string  `json:"location"`
}

// Stock is the answer of GET /status.
type Stock struct {
	Printer Printer `json:"printer"`
	Spools  []Spool `json:"spools"`
	// ConnectPrinter is the `printer` setting, so the bundle knows whose card
	// the loaded spool belongs on. Empty means every printer.
	ConnectPrinter string `json:"connect_printer"`
	// FilagerURL is where a person opens a spool in Filager, empty without one.
	FilagerURL string `json:"filager_url"`
	// Backend is where the stock lives: filager or builtin.
	Backend string `json:"backend"`
}

// Assignment is the body of POST /assign. Expected is the spool the person saw on
// the printer, 0 for none, so a change made elsewhere is refused, not overwritten.
type Assignment struct {
	ID       int  `json:"id"`
	Expected *int `json:"expected"`
}

// openAPI describes the routes. Their paths are relative to the mount.
//
//go:embed openapi.json
var openAPI []byte

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", name, err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	line, err := wire.Handshake{
		Protocol: wire.ProtocolMajor,
		MinMinor: wire.MinMinor,
		MaxMinor: wire.MaxMinor,
		Address:  wire.StdioAddress,
	}.Line()
	if err != nil {
		return fmt.Errorf("render the handshake: %w", err)
	}

	if _, err = os.Stdout.WriteString(line); err != nil {
		return fmt.Errorf("write the handshake: %w", err)
	}

	held := &app{filager: newFilager()}

	conn, err := wirerpc.NewConn(stdio{}, wirerpc.Options{Role: wirerpc.RoleChild, Methods: methods(held)})
	if err != nil {
		return fmt.Errorf("build the session: %w", err)
	}

	fmt.Fprintf(os.Stderr, "%s %s is serving on stdio as pid %d\n", name, release, os.Getpid())

	if err = conn.Serve(ctx); err != nil {
		return fmt.Errorf("serve: %w", err)
	}

	return nil
}

// app holds the backend the settings chose. A changed setting restarts the
// process, so it is chosen once per configure.
type app struct {
	mu      sync.RWMutex
	filager *filager
	current backend
}

func (a *app) configure(sent Settings, data string) error {
	chosen, err := sent.choose()
	if err != nil {
		return err
	}

	var next backend

	switch chosen {
	case backendFilager:
		if err = a.filager.configure(sent); err != nil {
			return err
		}

		next = a.filager
	default:
		if data == "" {
			return errors.New("the built-in stock needs the module's data directory; install the module with -approve")
		}

		next = newBuiltin(data, strings.TrimSpace(sent.Printer))
	}

	a.mu.Lock()
	a.current = next
	a.mu.Unlock()

	return nil
}

// get answers the configured backend, or one that refuses everything as not set up.
func (a *app) get() backend {
	a.mu.RLock()
	defer a.mu.RUnlock()

	if a.current == nil {
		return a.filager
	}

	return a.current
}

func methods(held *app) wirerpc.Methods {
	return wirerpc.Methods{
		wirerpc.MethodInfo: func(context.Context, wirerpc.Call) (any, error) {
			return routesapi.Describe(wirerpc.Info{
				Name:     name,
				Version:  release,
				Contract: wirerpc.Contract,
				Serves:   []wirerpc.Method{wirerpc.MethodConfigure},
			}, openAPI)
		},
		wirerpc.MethodConfigure: wirerpc.ConfigureGranted(func(_ context.Context, sent Settings, grants wirerpc.Grants) error {
			return held.configure(sent, grants.Data)
		}),
		wirerpc.MethodShutdown: func(context.Context, wirerpc.Call) (any, error) { return nil, nil },
		routesapi.MethodServe:  routesapi.Serve(routes(held.get)),
	}
}

// authorized refuses a change the host did not pass on with a principal. Every
// write route calls it first, before it reads the body or touches the stock.
func authorized(w http.ResponseWriter, r *http.Request) bool {
	if routesapi.PrincipalOf(r) == "" {
		refuse(w, r, NoPrincipal.New("no signed-in person came with this change"))

		return false
	}

	return true
}

const requestLimit = 4096

// decode reads a JSON body into wanted, refusing a large or malformed one.
func decode(w http.ResponseWriter, r *http.Request, wanted any) bool {
	if err := json.NewDecoder(io.LimitReader(r.Body, requestLimit)).Decode(wanted); err != nil {
		refuse(w, r, BadRequest.New("the body is not the JSON this route takes").With(fault.StringParam("field", "")))

		return false
	}

	return true
}

func answer(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

// fail turns a backend error into a refusal. The log line names the address and
// the status, never the token.
func fail(w http.ResponseWriter, r *http.Request, b backend, err error, refusal *fault.Definition) {
	var (
		bad     badInput
		refused refusedError
	)

	switch {
	case errors.Is(err, errNotConfigured):
		refuse(w, r, NotConfigured.New("set filager_token, or set backend to builtin"))
	case errors.As(err, &bad):
		refuse(w, r, BadRequest.New(bad.reason).With(fault.StringParam("field", bad.field)))
	case errors.As(err, &refused):
		refuse(w, r, refusal.New(refused.reason).With(fault.StringParam("key", refused.key)))
	default:
		fmt.Fprintf(os.Stderr, "%s: %v\n", name, err)

		if _, local := b.(*builtin); local {
			refuse(w, r, StoreFailed.New("the stock file could not be read or written"))
		} else {
			refuse(w, r, FilagerUnavailable.New("Filager did not answer"))
		}
	}
}

// routes is the surface of this module. The host authorizes the caller: a
// write takes operate_resource on this module's instance.
func routes(current func() backend) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /status", func(w http.ResponseWriter, r *http.Request) {
		b := current()
		if stock, err := b.read(r.Context()); err != nil {
			fail(w, r, b, err, AssignRefused)
		} else {
			answer(w, http.StatusOK, stock)
		}
	})

	mux.HandleFunc("POST /assign", func(w http.ResponseWriter, r *http.Request) {
		if !authorized(w, r) {
			return
		}

		var wanted Assignment
		if err := json.NewDecoder(io.LimitReader(r.Body, requestLimit)).Decode(&wanted); err != nil || wanted.ID <= 0 || wanted.Expected == nil || *wanted.Expected < 0 {
			refuse(w, r, BadAssignment.New("id and expected must be spool numbers"))
			return
		}

		b := current()
		if err := b.assign(r.Context(), wanted); err != nil {
			fail(w, r, b, err, AssignRefused)
			return
		}

		fmt.Fprintf(os.Stderr, "%s: spool %d assigned by %s\n", name, wanted.ID, routesapi.PrincipalOf(r))
		answer(w, http.StatusOK, map[string]int{"id": wanted.ID})
	})

	mux.HandleFunc("GET /catalog", func(w http.ResponseWriter, r *http.Request) {
		b := current()
		if catalog, err := b.catalog(r.Context()); err != nil {
			fail(w, r, b, err, ManageRefused)
		} else {
			answer(w, http.StatusOK, catalog)
		}
	})

	mux.HandleFunc("POST /spools", func(w http.ResponseWriter, r *http.Request) {
		if !authorized(w, r) {
			return
		}

		var sent NewSpool
		if !decode(w, r, &sent) {
			return
		}

		b := current()
		made, err := b.addSpool(r.Context(), sent)
		if err != nil {
			fail(w, r, b, err, ManageRefused)
			return
		}

		fmt.Fprintf(os.Stderr, "%s: spool %d added by %s\n", name, made.ID, routesapi.PrincipalOf(r))
		answer(w, http.StatusCreated, made)
	})

	mux.HandleFunc("POST /spools/remove", func(w http.ResponseWriter, r *http.Request) {
		if !authorized(w, r) {
			return
		}

		var sent One
		if !decode(w, r, &sent) {
			return
		}

		if sent.ID <= 0 {
			refuse(w, r, BadRequest.New("id must be a spool number").With(fault.StringParam("field", "id")))
			return
		}

		b := current()
		if err := b.removeSpool(r.Context(), sent.ID); err != nil {
			fail(w, r, b, err, ManageRefused)
			return
		}

		fmt.Fprintf(os.Stderr, "%s: spool %d removed by %s\n", name, sent.ID, routesapi.PrincipalOf(r))
		answer(w, http.StatusOK, sent)
	})

	mux.HandleFunc("POST /spools/weight", func(w http.ResponseWriter, r *http.Request) {
		if !authorized(w, r) {
			return
		}

		var sent Weight
		if !decode(w, r, &sent) {
			return
		}

		if sent.ID <= 0 {
			refuse(w, r, BadRequest.New("id must be a spool number").With(fault.StringParam("field", "id")))
			return
		}

		b := current()
		changed, err := b.setWeight(r.Context(), sent)
		if err != nil {
			fail(w, r, b, err, ManageRefused)
			return
		}

		fmt.Fprintf(os.Stderr, "%s: weight of spool %d set by %s\n", name, sent.ID, routesapi.PrincipalOf(r))
		answer(w, http.StatusOK, changed)
	})

	mux.HandleFunc("POST /filaments", func(w http.ResponseWriter, r *http.Request) {
		if !authorized(w, r) {
			return
		}

		var sent NewFilament
		if !decode(w, r, &sent) {
			return
		}

		b := current()
		made, err := b.addFilament(r.Context(), sent)
		if err != nil {
			fail(w, r, b, err, ManageRefused)
			return
		}

		fmt.Fprintf(os.Stderr, "%s: filament %d added by %s\n", name, made.ID, routesapi.PrincipalOf(r))
		answer(w, http.StatusCreated, made)
	})

	mux.HandleFunc("POST /filaments/remove", func(w http.ResponseWriter, r *http.Request) {
		if !authorized(w, r) {
			return
		}

		var sent One
		if !decode(w, r, &sent) {
			return
		}

		if sent.ID <= 0 {
			refuse(w, r, BadRequest.New("id must be a filament number").With(fault.StringParam("field", "id")))
			return
		}

		b := current()
		if err := b.removeFilament(r.Context(), sent.ID); err != nil {
			fail(w, r, b, err, ManageRefused)
			return
		}

		fmt.Fprintf(os.Stderr, "%s: filament %d removed by %s\n", name, sent.ID, routesapi.PrincipalOf(r))
		answer(w, http.StatusOK, sent)
	})

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		refuse(w, r, RouteNotFound.
			New("this module serves no route at "+r.URL.Path).
			With(fault.StringParam("path", r.URL.Path)))
	})

	return mux
}

type stdio struct{}

func (stdio) Read(p []byte) (int, error)  { return os.Stdin.Read(p) }
func (stdio) Write(p []byte) (int, error) { return os.Stdout.Write(p) }
func (stdio) Close() error                { return os.Stdin.Close() }
