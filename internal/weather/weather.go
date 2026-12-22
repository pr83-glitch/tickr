// Package weather talks to Open-Meteo (free, no API key) for city search and
// current weather in Celsius.
package weather

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Client fetches weather. The URLs can be changed for tests.
type Client struct {
	HTTP        *http.Client
	GeoURL      string
	ForecastURL string
	UserAgent   string
}

// New returns a client with a 10 s timeout.
func New(version string) *Client {
	return &Client{
		HTTP:        &http.Client{Timeout: 10 * time.Second},
		GeoURL:      "https://geocoding-api.open-meteo.com/v1/search",
		ForecastURL: "https://api.open-meteo.com/v1/forecast",
		UserAgent:   "tickr/" + version,
	}
}

// Place is a city search result.
type Place struct {
	Name    string  `json:"name"`
	Admin1  string  `json:"admin1"`
	Country string  `json:"country"`
	Lat     float64 `json:"latitude"`
	Lon     float64 `json:"longitude"`
}

// Label is "Name, Region, Country".
func (p Place) Label() string {
	parts := []string{p.Name}
	if p.Admin1 != "" && p.Admin1 != p.Name {
		parts = append(parts, p.Admin1)
	}
	if p.Country != "" {
		parts = append(parts, p.Country)
	}
	return strings.Join(parts, ", ")
}

func (c *Client) get(ctx context.Context, u string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", c.UserAgent)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("weather service answered %s", resp.Status)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// Search finds up to 5 places named name.
func (c *Client) Search(ctx context.Context, name string) ([]Place, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, errors.New("type a city name")
	}
	q := url.Values{"name": {name}, "count": {"5"}, "language": {"en"}, "format": {"json"}}
	var body struct {
		Results []Place `json:"results"`
	}
	if err := c.get(ctx, c.GeoURL+"?"+q.Encode(), &body); err != nil {
		return nil, err
	}
	return body.Results, nil
}

// Current is the weather right now.
type Current struct {
	TempC float64
	Code  int
	IsDay bool
}

// Current fetches current weather for a location.
func (c *Client) Current(ctx context.Context, lat, lon float64) (Current, error) {
	q := url.Values{
		"latitude":  {strconv.FormatFloat(lat, 'f', 4, 64)},
		"longitude": {strconv.FormatFloat(lon, 'f', 4, 64)},
		"current":   {"temperature_2m,weather_code,is_day"},
		"timezone":  {"auto"},
	}
	var body struct {
		Current *struct {
			Temp  float64 `json:"temperature_2m"`
			Code  int     `json:"weather_code"`
			IsDay int     `json:"is_day"`
		} `json:"current"`
	}
	if err := c.get(ctx, c.ForecastURL+"?"+q.Encode(), &body); err != nil {
		return Current{}, err
	}
	if body.Current == nil {
		return Current{}, errors.New("no current weather in answer")
	}
	return Current{TempC: body.Current.Temp, Code: body.Current.Code, IsDay: body.Current.IsDay == 1}, nil
}

// Describe maps a WMO weather code to a simple icon and text.
func Describe(code int, isDay bool) (icon, text string) {
	switch {
	case code == 0:
		if isDay {
			return "☀", "Clear"
		}
		return "☾", "Clear"
	case code == 1:
		if isDay {
			return "☀", "Mainly clear"
		}
		return "☾", "Mainly clear"
	case code == 2:
		return "☁", "Partly cloudy"
	case code == 3:
		return "☁", "Overcast"
	case code == 45 || code == 48:
		return "≋", "Fog"
	case code >= 51 && code <= 57:
		return "☂", "Drizzle"
	case code >= 61 && code <= 67:
		return "☂", "Rain"
	case code >= 71 && code <= 77:
		return "❄", "Snow"
	case code >= 80 && code <= 82:
		return "☂", "Showers"
	case code == 85 || code == 86:
		return "❄", "Snow showers"
	case code >= 95 && code <= 99:
		return "ϟ", "Thunderstorm"
	}
	return "·", "Unknown"
}

// SystemTimezone returns the IANA name of the local timezone ("Europe/London"),
// or "" if unknown.
func SystemTimezone() string {
	if tz := os.Getenv("TZ"); tz != "" && !strings.HasPrefix(tz, ":/") {
		return strings.TrimPrefix(tz, ":")
	}
	if l, err := os.Readlink("/etc/localtime"); err == nil {
		if i := strings.Index(l, "zoneinfo/"); i >= 0 {
			return l[i+len("zoneinfo/"):]
		}
	}
	if b, err := os.ReadFile("/etc/timezone"); err == nil {
		return strings.TrimSpace(string(b))
	}
	return ""
}

// CityFromTimezone turns "Europe/London" into "London" and
// "America/Argentina/Buenos_Aires" into "Buenos Aires". UTC and similar give "".
func CityFromTimezone(tz string) string {
	if tz == "" || !strings.Contains(tz, "/") || strings.HasPrefix(tz, "Etc/") {
		return ""
	}
	city := filepath.Base(tz)
	return strings.ReplaceAll(city, "_", " ")
}
