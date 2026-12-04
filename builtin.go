package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// builtin keeps the stock in one JSON file in the module's data directory, for
// a Prusa Connect without Filager. It knows nothing of the printer's state and
// books no filament on its own: a weight is corrected by hand.
type builtin struct {
	mu      sync.Mutex
	path    string
	printer string
}

// store is the file's content. Removed spools are gone; a profile in use stays.
type store struct {
	NextSpool    int             `json:"next_spool"`
	NextFilament int             `json:"next_filament"`
	Filaments    []storedProfile `json:"filaments"`
	Spools       []storedSpool   `json:"spools"`
	Loaded       *int            `json:"loaded"`
}

type storedProfile struct {
	ID          int      `json:"id"`
	Name        string   `json:"name"`
	Vendor      string   `json:"vendor,omitempty"`
	Material    string   `json:"material"`
	Color       string   `json:"color,omitempty"`
	Colors      string   `json:"colors,omitempty"`
	Weight      *float64 `json:"weight,omitempty"`
	SpoolWeight *float64 `json:"spool_weight,omitempty"`
	Diameter    float64  `json:"diameter"`
	Density     *float64 `json:"density,omitempty"`
}

type storedSpool struct {
	ID         int     `json:"id"`
	FilamentID int     `json:"filament_id"`
	Initial    float64 `json:"initial"`
	Remaining  float64 `json:"remaining"`
	Location   string  `json:"location,omitempty"`
}

const stockFile = "stock.json"

func newBuiltin(dir, printer string) *builtin {
	return &builtin{path: filepath.Join(dir, stockFile), printer: printer}
}

func (b *builtin) load() (store, error) {
	raw, err := os.ReadFile(b.path)
	if errors.Is(err, fs.ErrNotExist) {
		return store{NextSpool: 1, NextFilament: 1}, nil
	}

	if err != nil {
		return store{}, fmt.Errorf("read %s: %w", stockFile, err)
	}

	var held store
	if err = json.Unmarshal(raw, &held); err != nil {
		return store{}, fmt.Errorf("read %s: %w", stockFile, err)
	}

	return held, nil
}

// save writes a whole new file and renames it over the old one, so a crash
// leaves either the old stock or the new one, never half of it.
func (b *builtin) save(held store) error {
	raw, err := json.MarshalIndent(held, "", " ")
	if err != nil {
		return fmt.Errorf("write %s: %w", stockFile, err)
	}

	temporary, err := os.CreateTemp(filepath.Dir(b.path), stockFile+".*")
	if err != nil {
		return fmt.Errorf("write %s: %w", stockFile, err)
	}

	defer func() { _ = os.Remove(temporary.Name()) }()

	if _, err = temporary.Write(raw); err == nil {
		err = temporary.Sync()
	}

	if closeErr := temporary.Close(); err == nil {
		err = closeErr
	}

	if err == nil {
		err = os.Rename(temporary.Name(), b.path)
	}

	if err != nil {
		return fmt.Errorf("write %s: %w", stockFile, err)
	}

	return nil
}

func text(value string) *string {
	if value == "" {
		return nil
	}

	return &value
}

func (p storedProfile) public(spools int) Filament {
	diameter := p.Diameter

	return Filament{
		ID: p.ID, Name: p.Name, Vendor: text(p.Vendor), Material: text(p.Material),
		Color: text(p.Color), Colors: text(p.Colors), Weight: p.Weight, SpoolWeight: p.SpoolWeight,
		Diameter: &diameter, Density: p.Density, Spools: spools,
	}
}

func (held store) profile(id int) (storedProfile, bool) {
	for _, one := range held.Filaments {
		if one.ID == id {
			return one, true
		}
	}

	return storedProfile{}, false
}

func (held store) spool(s storedSpool) Spool {
	profile, _ := held.profile(s.FilamentID)
	initial, remaining := s.Initial, s.Remaining

	return Spool{
		ID: s.ID, Name: profile.Name, Material: text(profile.Material), Vendor: text(profile.Vendor),
		Color: text(profile.Color), Colors: text(profile.Colors),
		Remaining: &remaining, Initial: &initial, Location: text(s.Location),
	}
}

func (b *builtin) read(context.Context) (Stock, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	held, err := b.load()
	if err != nil {
		return Stock{}, err
	}

	spools := make([]Spool, 0, len(held.Spools))
	for _, one := range held.Spools {
		spools = append(spools, held.spool(one))
	}

	name := b.printer
	if name == "" {
		name = "Printer"
	}

	return Stock{
		Printer: Printer{Name: name, SpoolID: held.Loaded, Known: true},
		Spools:  spools, ConnectPrinter: b.printer, Backend: backendBuiltin,
	}, nil
}

// refused is a change this backend will not make. key picks the browser half's
// own sentence; reason is the English one for logs and untranslated screens.
func refused(key, reason string) error { return refusedError{reason, key} }

func (b *builtin) change(apply func(*store) error) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	held, err := b.load()
	if err != nil {
		return err
	}

	if err = apply(&held); err != nil {
		return err
	}

	return b.save(held)
}

func (b *builtin) assign(_ context.Context, wanted Assignment) error {
	return b.change(func(held *store) error {
		loaded := 0
		if held.Loaded != nil {
			loaded = *held.Loaded
		}

		if loaded == wanted.ID {
			return nil
		}

		if loaded != *wanted.Expected {
			return refused("changed", "The spool on the printer changed. Reload the list and choose again.")
		}

		for _, one := range held.Spools {
			if one.ID == wanted.ID {
				if one.Remaining <= 0 {
					return refused("empty", "This spool is empty. Choose another one.")
				}

				id := wanted.ID
				held.Loaded = &id

				return nil
			}
		}

		return refused("gone", "This spool is gone. Reload the list.")
	})
}

func (b *builtin) catalog(context.Context) (Catalog, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	held, err := b.load()
	if err != nil {
		return Catalog{}, err
	}

	used := map[int]int{}
	places := map[string]bool{}

	for _, one := range held.Spools {
		used[one.FilamentID]++

		if one.Location != "" {
			places[one.Location] = true
		}
	}

	catalog := Catalog{Filaments: []Filament{}, Places: []Place{}}
	for _, one := range held.Filaments {
		catalog.Filaments = append(catalog.Filaments, one.public(used[one.ID]))
	}

	sort.Slice(catalog.Filaments, func(i, j int) bool {
		a, b := catalog.Filaments[i], catalog.Filaments[j]
		av, bv := strings.ToLower(deref(a.Vendor)), strings.ToLower(deref(b.Vendor))
		if av != bv {
			return av < bv
		}

		return strings.ToLower(a.Name) < strings.ToLower(b.Name)
	})

	for name := range places {
		catalog.Places = append(catalog.Places, Place{Key: name, Name: name})
	}

	sort.Slice(catalog.Places, func(i, j int) bool { return catalog.Places[i].Name < catalog.Places[j].Name })

	return catalog, nil
}

func deref(value *string) string {
	if value == nil {
		return ""
	}

	return *value
}

func (b *builtin) addSpool(_ context.Context, sent NewSpool) (Spool, error) {
	sent, err := checkSpool(sent)
	if err != nil {
		return Spool{}, err
	}

	var made Spool

	err = b.change(func(held *store) error {
		profile, ok := held.profile(sent.FilamentID)
		if !ok {
			return refused("gone", "This filament is gone. Reload the list.")
		}

		initial := profile.Weight
		if sent.Initial != nil {
			initial = sent.Initial
		}

		if initial == nil {
			return badInput{"give the weight of a full spool", "initial"}
		}

		remaining := *initial
		if sent.Remaining != nil {
			if *sent.Remaining > *initial {
				return badInput{"check the field remaining", "remaining"}
			}

			remaining = *sent.Remaining
		}

		spool := storedSpool{ID: held.NextSpool, FilamentID: profile.ID, Initial: *initial, Remaining: remaining, Location: sent.Location}
		held.NextSpool++
		held.Spools = append(held.Spools, spool)
		made = held.spool(spool)

		return nil
	})

	return made, err
}

func (b *builtin) removeSpool(_ context.Context, id int) error {
	return b.change(func(held *store) error {
		if held.Loaded != nil && *held.Loaded == id {
			return refused("loaded", "Take the spool off the printer first.")
		}

		for i, one := range held.Spools {
			if one.ID == id {
				held.Spools = append(held.Spools[:i], held.Spools[i+1:]...)

				return nil
			}
		}

		return nil
	})
}

func (b *builtin) setWeight(_ context.Context, sent Weight) (Spool, error) {
	if sent.Remaining == nil {
		return Spool{}, badInput{"check the field remaining", "remaining"}
	}

	var changed Spool

	err := b.change(func(held *store) error {
		for i, one := range held.Spools {
			if one.ID != sent.ID {
				continue
			}

			if err := checkGrams(sent.Remaining, "remaining", 0, one.Initial); err != nil {
				return err
			}

			held.Spools[i].Remaining = *sent.Remaining
			changed = held.spool(held.Spools[i])

			return nil
		}

		return refused("gone", "This spool is gone. Reload the list.")
	})

	return changed, err
}

func (b *builtin) addFilament(_ context.Context, sent NewFilament) (Filament, error) {
	sent, err := checkFilament(sent)
	if err != nil {
		return Filament{}, err
	}

	color, colors, _ := palette(sent.Color)

	var made Filament

	err = b.change(func(held *store) error {
		for _, one := range held.Filaments {
			if strings.EqualFold(one.Name, sent.Name) && strings.EqualFold(one.Vendor, sent.Vendor) &&
				strings.EqualFold(one.Material, sent.Material) && one.Color == color && one.Colors == colors {
				return refused("duplicate", "This filament is already in the catalog.")
			}
		}

		diameter := 1.75
		if sent.Diameter != nil {
			diameter = *sent.Diameter
		}

		profile := storedProfile{
			ID: held.NextFilament, Name: sent.Name, Vendor: sent.Vendor, Material: sent.Material,
			Color: color, Colors: colors, Weight: sent.Weight, SpoolWeight: sent.SpoolWeight,
			Diameter: diameter, Density: sent.Density,
		}
		held.NextFilament++
		held.Filaments = append(held.Filaments, profile)
		made = profile.public(0)

		return nil
	})

	return made, err
}

func (b *builtin) removeFilament(_ context.Context, id int) error {
	return b.change(func(held *store) error {
		for _, one := range held.Spools {
			if one.FilamentID == id {
				return refused("inUse", "A spool uses this filament. Remove the spool first.")
			}
		}

		for i, one := range held.Filaments {
			if one.ID == id {
				held.Filaments = append(held.Filaments[:i], held.Filaments[i+1:]...)

				return nil
			}
		}

		return nil
	})
}
