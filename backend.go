package main

import (
	"context"
	"fmt"
	"math"
	"regexp"
	"strings"
)

// backend is where the stock lives: Filager, or the module's own data
// directory. Every route goes through it, so the two behave the same way.
type backend interface {
	read(ctx context.Context) (Stock, error)
	assign(ctx context.Context, wanted Assignment) error
	catalog(ctx context.Context) (Catalog, error)
	addSpool(ctx context.Context, spool NewSpool) (Spool, error)
	removeSpool(ctx context.Context, id int) error
	setWeight(ctx context.Context, weight Weight) (Spool, error)
	addFilament(ctx context.Context, filament NewFilament) (Filament, error)
	removeFilament(ctx context.Context, id int) error
}

// Filament is a filament profile: what a spool is made of.
type Filament struct {
	ID          int      `json:"id"`
	Name        string   `json:"name"`
	Vendor      *string  `json:"vendor"`
	Material    *string  `json:"material"`
	Color       *string  `json:"color"`
	Colors      *string  `json:"colors"`
	Weight      *float64 `json:"weight"`
	SpoolWeight *float64 `json:"spool_weight"`
	Diameter    *float64 `json:"diameter"`
	Density     *float64 `json:"density"`
	// Spools is how many spools use this profile. A used profile cannot go.
	Spools int `json:"spools"`
}

// Place is somewhere a spool can be kept. Free is nil when the place has no
// set capacity.
type Place struct {
	Key  string `json:"key"`
	Name string `json:"name"`
	Free *int   `json:"free"`
}

// Catalog is what the management dialogs choose from.
type Catalog struct {
	Filaments []Filament `json:"filaments"`
	Places    []Place    `json:"places"`
}

// NewSpool is the body of POST /spools. Initial defaults to the profile's
// weight and Remaining to Initial.
type NewSpool struct {
	FilamentID int      `json:"filament_id"`
	Initial    *float64 `json:"initial,omitempty"`
	Remaining  *float64 `json:"remaining,omitempty"`
	Location   string   `json:"location,omitempty"`
}

// Weight is the body of POST /spools/weight.
type Weight struct {
	ID        int      `json:"id"`
	Remaining *float64 `json:"remaining"`
}

// NewFilament is the body of POST /filaments.
type NewFilament struct {
	Name        string   `json:"name"`
	Vendor      string   `json:"vendor,omitempty"`
	Material    string   `json:"material"`
	Color       string   `json:"color,omitempty"`
	Diameter    *float64 `json:"diameter,omitempty"`
	Density     *float64 `json:"density,omitempty"`
	Weight      *float64 `json:"weight,omitempty"`
	SpoolWeight *float64 `json:"spool_weight,omitempty"`
}

// One is a body that names one spool or one profile.
type One struct {
	ID int `json:"id"`
}

// badInput is a body that cannot be what the person meant. The text is shown;
// field names the field, so the browser half can say it in the reader's language.
type badInput struct{ reason, field string }

func (e badInput) Error() string { return e.reason }

// refusedError is a change the backend did not make. reason is shown; key is set
// when the browser half has a sentence of its own for it (the built-in store's
// refusals). Filager's reasons are Polish sentences and carry no key.
type refusedError struct{ reason, key string }

func (e refusedError) Error() string { return e.reason }

const (
	textLimit = 64
	maxGrams  = 20000
	maxTare   = 10000
)

var hexColour = regexp.MustCompile(`^[0-9A-F]{6}$`)

// checkText trims a field and refuses one that is too long, or empty when needed.
func checkText(value, field string, required bool) (string, error) {
	value = strings.TrimSpace(value)
	if len([]rune(value)) > textLimit || (required && value == "") {
		return "", badInput{fmt.Sprintf("check the field %s", field), field}
	}

	return value, nil
}

// checkGrams refuses a number outside [low, high] or not finite.
func checkGrams(value *float64, field string, low, high float64) error {
	if value != nil && (math.IsNaN(*value) || math.IsInf(*value, 0) || *value < low || *value > high) {
		return badInput{fmt.Sprintf("check the field %s", field), field}
	}

	return nil
}

// palette reads one colour or several, `#rrggbb` or `RRGGBB`, comma separated,
// as upper-case RRGGBB. It answers the single colour or the list.
func palette(value string) (single, several string, err error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", "", nil
	}

	parts := strings.Split(value, ",")
	if len(parts) > 10 {
		return "", "", badInput{"give at most ten colours", "color"}
	}

	for i, part := range parts {
		part = strings.ToUpper(strings.TrimPrefix(strings.TrimSpace(part), "#"))
		if !hexColour.MatchString(part) {
			return "", "", badInput{"give colours as RRGGBB, separated by commas", "color"}
		}

		parts[i] = part
	}

	if len(parts) == 1 {
		return parts[0], "", nil
	}

	return "", strings.Join(parts, ","), nil
}

// checkFilament is the validation both backends share.
func checkFilament(sent NewFilament) (NewFilament, error) {
	var err error
	if sent.Name, err = checkText(sent.Name, "name", true); err != nil {
		return sent, err
	}

	if sent.Vendor, err = checkText(sent.Vendor, "vendor", false); err != nil {
		return sent, err
	}

	if sent.Material, err = checkText(sent.Material, "material", true); err != nil {
		return sent, err
	}

	if _, _, err = palette(sent.Color); err != nil {
		return sent, err
	}

	for _, one := range []struct {
		value     *float64
		field     string
		low, high float64
	}{
		{sent.Diameter, "diameter", 1, 4},
		{sent.Density, "density", 0.1, 5},
		{sent.Weight, "weight", 1, maxGrams},
		{sent.SpoolWeight, "spool_weight", 0, maxTare},
	} {
		if err = checkGrams(one.value, one.field, one.low, one.high); err != nil {
			return sent, err
		}
	}

	return sent, nil
}

func checkSpool(sent NewSpool) (NewSpool, error) {
	if sent.FilamentID <= 0 {
		return sent, badInput{"choose a filament", "filament_id"}
	}

	var err error
	if sent.Location, err = checkText(sent.Location, "location", false); err != nil {
		return sent, err
	}

	if err = checkGrams(sent.Initial, "initial", 1, maxGrams); err != nil {
		return sent, err
	}

	return sent, checkGrams(sent.Remaining, "remaining", 0, maxGrams)
}
