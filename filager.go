package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// filager reads the stock and keeps the last good answer for cacheFor. A
// failure is never hidden behind an older answer.
type filager struct {
	mu       sync.Mutex
	settings Settings
	client   *http.Client
	stock    *Stock
	readAt   time.Time
}

var errNotConfigured = errors.New("filager_token is not set")

func newFilager() *filager {
	return &filager{client: &http.Client{
		Timeout: requestTimeout,
		// Filager answers a missing token with a redirect to the sign-in page.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func (f *filager) configure(sent Settings) error {
	sent.URL = strings.TrimRight(strings.TrimSpace(sent.URL), "/")
	if sent.URL == "" {
		return errors.New("set filager_url when using the Filager backend")
	}

	at, err := url.Parse(sent.URL)
	if err != nil || at.Host == "" || at.User != nil || (at.Scheme != "http" && at.Scheme != "https") {
		return errors.New("filager_url is not an http or https address")
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	f.settings, f.stock = sent, nil

	return nil
}

func (f *filager) read(ctx context.Context) (Stock, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.settings.Token == "" {
		return Stock{}, errNotConfigured
	}

	if f.stock != nil && time.Since(f.readAt) < cacheFor {
		return *f.stock, nil
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, f.settings.URL+statusPath, nil)
	if err != nil {
		return Stock{}, fmt.Errorf("build the request: %w", err)
	}

	request.SetBasicAuth(tokenUser, f.settings.Token)

	response, err := f.client.Do(request)
	if err != nil {
		return Stock{}, fmt.Errorf("ask Filager: %w", err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return Stock{}, fmt.Errorf("Filager answered HTTP %d", response.StatusCode)
	}

	var stock Stock
	if err = json.NewDecoder(io.LimitReader(response.Body, bodyLimit)).Decode(&stock); err != nil {
		return Stock{}, fmt.Errorf("read Filager's answer: %w", err)
	}

	if stock.Spools == nil {
		return Stock{}, errors.New("Filager's answer lists no spools field")
	}

	stock.ConnectPrinter, stock.FilagerURL, stock.Backend = f.settings.Printer, f.settings.URL, backendFilager
	f.stock, f.readAt = &stock, time.Now()

	return stock, nil
}

func (f *filager) assign(ctx context.Context, wanted Assignment) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.settings.Token == "" {
		return errNotConfigured
	}

	body, err := json.Marshal(wanted)
	if err != nil {
		return fmt.Errorf("write the assignment: %w", err)
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, f.settings.URL+assignPath, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("build the request: %w", err)
	}

	request.SetBasicAuth(tokenUser, f.settings.Token)
	request.Header.Set("Content-Type", "application/json")

	// Even a lost answer may have changed the printer, so the next read asks again.
	f.stock = nil

	response, err := f.client.Do(request)
	if err != nil {
		return fmt.Errorf("ask Filager: %w", err)
	}
	defer response.Body.Close()

	switch response.StatusCode {
	case http.StatusOK:
		return nil
	case http.StatusConflict:
		var answer struct {
			Error string `json:"error"`
		}
		if err = json.NewDecoder(io.LimitReader(response.Body, bodyLimit)).Decode(&answer); err != nil || answer.Error == "" {
			return errors.New("Filager answered HTTP 409 without a reason")
		}

		return refusedError{reason: answer.Error}
	default:
		return fmt.Errorf("Filager answered HTTP %d", response.StatusCode)
	}
}

// Filager's management routes, under the same token as the status.
const (
	catalogPath        = "/api/connect/v1/catalog"
	spoolsPath         = "/api/connect/v1/spools"
	removeSpoolPath    = "/api/connect/v1/spools/remove"
	weightPath         = "/api/connect/v1/spools/weight"
	filamentsPath      = "/api/connect/v1/filaments"
	removeFilamentPath = "/api/connect/v1/filaments/remove"
)

// call sends one request to Filager and reads the answer into out. A 400 is a
// bad field and a 409 or 422 a refusal, both with Filager's own sentence. Every
// write drops the cached stock, an unanswered one too.
func (f *filager) call(ctx context.Context, method, path string, body, out any) error {
	f.mu.Lock()
	settings := f.settings
	if method != http.MethodGet {
		f.stock = nil
	}
	f.mu.Unlock()

	if settings.Token == "" {
		return errNotConfigured
	}

	var sent io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("write the request: %w", err)
		}

		sent = bytes.NewReader(raw)
	}

	request, err := http.NewRequestWithContext(ctx, method, settings.URL+path, sent)
	if err != nil {
		return fmt.Errorf("build the request: %w", err)
	}

	request.SetBasicAuth(tokenUser, settings.Token)
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}

	response, err := f.client.Do(request)
	if err != nil {
		return fmt.Errorf("ask Filager: %w", err)
	}
	defer response.Body.Close()

	switch response.StatusCode {
	case http.StatusOK, http.StatusCreated:
		if out == nil {
			return nil
		}

		if err = json.NewDecoder(io.LimitReader(response.Body, bodyLimit)).Decode(out); err != nil {
			return fmt.Errorf("read Filager's answer: %w", err)
		}

		return nil
	case http.StatusBadRequest, http.StatusConflict, http.StatusUnprocessableEntity:
		var answer struct {
			Error string `json:"error"`
		}
		if err = json.NewDecoder(io.LimitReader(response.Body, bodyLimit)).Decode(&answer); err != nil || answer.Error == "" {
			return fmt.Errorf("Filager answered HTTP %d without a reason", response.StatusCode)
		}

		if response.StatusCode == http.StatusBadRequest {
			return badInput{reason: answer.Error}
		}

		return refusedError{reason: answer.Error}
	default:
		return fmt.Errorf("Filager answered HTTP %d", response.StatusCode)
	}
}

func (f *filager) catalog(ctx context.Context) (Catalog, error) {
	var catalog Catalog
	if err := f.call(ctx, http.MethodGet, catalogPath, nil, &catalog); err != nil {
		return Catalog{}, err
	}

	if catalog.Filaments == nil || catalog.Places == nil {
		return Catalog{}, errors.New("Filager's catalog lists no filaments or places field")
	}

	return catalog, nil
}

func (f *filager) addSpool(ctx context.Context, sent NewSpool) (Spool, error) {
	sent, err := checkSpool(sent)
	if err != nil {
		return Spool{}, err
	}

	var made Spool
	err = f.call(ctx, http.MethodPost, spoolsPath, sent, &made)

	return made, err
}

func (f *filager) removeSpool(ctx context.Context, id int) error {
	return f.call(ctx, http.MethodPost, removeSpoolPath, One{ID: id}, nil)
}

func (f *filager) setWeight(ctx context.Context, sent Weight) (Spool, error) {
	if sent.Remaining == nil {
		return Spool{}, badInput{"check the field remaining", "remaining"}
	}

	if err := checkGrams(sent.Remaining, "remaining", 0, maxGrams); err != nil {
		return Spool{}, err
	}

	var changed Spool
	err := f.call(ctx, http.MethodPost, weightPath, sent, &changed)

	return changed, err
}

func (f *filager) addFilament(ctx context.Context, sent NewFilament) (Filament, error) {
	sent, err := checkFilament(sent)
	if err != nil {
		return Filament{}, err
	}

	var made Filament
	err = f.call(ctx, http.MethodPost, filamentsPath, sent, &made)

	return made, err
}

func (f *filager) removeFilament(ctx context.Context, id int) error {
	return f.call(ctx, http.MethodPost, removeFilamentPath, One{ID: id}, nil)
}
