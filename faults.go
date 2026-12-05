// The codes this module refuses a caller with.
//
// A refusal a person or a client can see is a registered code, never a bare
// English sentence. The code is what a browser half switches on to choose a
// translation, and the English sentence travels beside it so a log line and an
// untranslated screen still read.
//
// Registering a code takes its documentation with it: what went wrong, what the
// caller should do, whether sending the same request again can work, and the
// parameters the sentence names. The sdk refuses a registration without them.
package main

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/prusa3d/prusa-connect/sdk/fault"
)

// faultDomain is the first half of every code below. It is this module's
// namespace, which the host derived from the Go module path github.com/jrx-code/ji-filager-connect, so no
// other author can register a code under it. The sdk refuses the core
// namespace, which is what keeps this module's codes apart from the server's.
//
//nolint:gochecknoglobals // a domain built once at start-up; a const cannot hold one.
var faultDomain = mustDomain("com.github.aux.jrx-code.ji-filager-connect")

// The codes this module raises. Add a code here, and nowhere else, so the list
// a client branches on is one file.
//
//nolint:gochecknoglobals // definitions built once at start-up.
var (
	// RouteNotFound is a path this module does not serve.
	RouteNotFound = fault.Register(faultDomain, "ROUTE_NOT_FOUND", http.StatusNotFound, fault.Document(
		"This module does not serve that path",
		"Read openapi.json. Every path in it is relative to the mount the operator gave this module.",
		fault.RetryNever,
		fault.ShowDetail,
		"path",
	))

	// NotConfigured is a module without its Filager token.
	NotConfigured = fault.Register(faultDomain, "NOT_CONFIGURED", http.StatusServiceUnavailable, fault.Document(
		"The Filager token is not set",
		"Set filager_token in the settings of this extension, or set backend to builtin.",
		fault.RetryNever,
		fault.ShowDetail,
	))

	// NoPrincipal is a change that did not come through the host with a signed-in
	// person. The host already checks the route; the handler checks again so no
	// write runs on a request the host did not authorize.
	NoPrincipal = fault.Register(faultDomain, "NO_PRINCIPAL", http.StatusUnauthorized, fault.Document(
		"The request names no signed-in person",
		"Send the change through Prusa Connect while signed in.",
		fault.RetryNever,
		fault.ShowDetail,
	))

	// BadAssignment is a body that names no spool.
	BadAssignment = fault.Register(faultDomain, "BAD_ASSIGNMENT", http.StatusBadRequest, fault.Document(
		"The assignment is not valid",
		"Send id, the spool to load, and expected, the spool loaded now or 0.",
		fault.RetryNever,
		fault.ShowDetail,
	))

	// AssignRefused is Filager keeping the spool that is on the printer.
	AssignRefused = fault.Register(faultDomain, "ASSIGN_REFUSED", http.StatusConflict, fault.Document(
		"Filager did not change the spool",
		"Read the reason, reload the stock and choose again.",
		fault.RetryAllowed,
		fault.ShowDetail,
		"key",
	))

	// BadRequest is a body with a field that cannot be what the person meant.
	BadRequest = fault.Register(faultDomain, "BAD_REQUEST", http.StatusBadRequest, fault.Document(
		"A field of the request is not valid",
		"Correct the field the refusal names and send the request again.",
		fault.RetryNever,
		fault.ShowDetail,
		"field",
	))

	// ManageRefused is a change to the stock the backend did not make.
	ManageRefused = fault.Register(faultDomain, "MANAGE_REFUSED", http.StatusConflict, fault.Document(
		"The stock was not changed",
		"Read the reason, reload the stock and try again.",
		fault.RetryAllowed,
		fault.ShowDetail,
		"key",
	))

	// StoreFailed is the built-in stock file that could not be read or written.
	StoreFailed = fault.Register(faultDomain, "STORE_FAILED", http.StatusInternalServerError, fault.Document(
		"The stock file could not be read or written",
		"Check the free space and the permissions of the module's data directory.",
		fault.RetryAllowed,
		fault.ShowDetail,
	))

	// FilagerUnavailable is a Filager that did not answer with its stock.
	FilagerUnavailable = fault.Register(faultDomain, "FILAGER_UNAVAILABLE", http.StatusBadGateway, fault.Document(
		"Filager did not answer",
		"Check that Filager runs and that the token is the one it holds, then try again.",
		fault.RetryAllowed,
		fault.ShowDetail,
	))
)

// mustDomain builds this module's fault domain. A name the sdk refuses is a
// mistake in this file, so it stops the process at start-up rather than
// answering a caller with an empty code.
func mustDomain(name string) fault.Domain {
	domain, err := fault.NewDomain(name)
	if err != nil {
		panic(fmt.Sprintf("ji-filager: %s is not a fault domain: %v", name, err))
	}

	return domain
}

// refuse writes one refusal as RFC 9457 frames it, which is the shape the
// generated client reads and the shape describeFault reads in the browser half:
// the code, the English sentence, the values that sentence names, and where the
// code is documented.
func refuse(w http.ResponseWriter, r *http.Request, raised *fault.Fault) {
	problem := raised.ProblemJSON(r.URL.Path)

	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(problem.Status)

	_ = json.NewEncoder(w).Encode(problem)
}
