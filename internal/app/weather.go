package app

import (
	"context"
	"fmt"
	"math"
	"time"

	tea "charm.land/bubbletea/v2"

	"tickr/internal/config"
	"tickr/internal/weather"
)

type weatherState struct {
	fetching bool
	lastErr  string
	next     time.Time // wall clock (no monotonic reading), see wallNow
	rev      int       // bumped when the location changes; older replies are ignored
}

type weatherMsg struct {
	rev  int
	city string
	cur  weather.Current
	err  error
	// set when the city was looked up from the timezone
	place *weather.Place
}

// wallNow is the current time without Go's monotonic clock reading, so
// comparisons count the time the computer was suspended.
func (m *Model) wallNow() time.Time { return m.now().Round(0) }

// resetWeather forgets the reading and fetches again (settings changed).
func (m *Model) resetWeather() {
	m.state.Weather = nil
	m.ws.next = time.Time{}
	m.ws.lastErr = ""
	m.ws.rev++
	m.ws.fetching = false // a reply still on its way is ignored (old rev)
}

// timezoneCity is the city of the system timezone, read at most every 10 min.
func (m *Model) timezoneCity() string {
	now := m.wallNow()
	if m.tzChecked.IsZero() || now.Sub(m.tzChecked) > 10*time.Minute || now.Before(m.tzChecked) {
		m.tzCity = weather.CityFromTimezone(weather.SystemTimezone())
		m.tzChecked = now
	}
	return m.tzCity
}

// location returns the city to show, or "" when none is set (then no
// network calls are made).
func (m *Model) location() string {
	w := m.cfg.Weather
	if w.Auto {
		return m.timezoneCity()
	}
	if w.City == "" || (w.Latitude == 0 && w.Longitude == 0) {
		return ""
	}
	return w.City
}

// weatherCmd starts a fetch when one is due (or now, if force).
func (m *Model) weatherCmd(force bool) tea.Cmd {
	now := m.wallNow()
	if m.ws.fetching || !m.cfg.Clock.ShowWeather {
		return nil
	}
	if !force && now.Before(m.ws.next) {
		return nil
	}
	city := m.location()
	if city == "" {
		return nil
	}
	m.ws.fetching = true
	w := m.cfg.Weather
	client := m.wclient
	rev := m.ws.rev
	lat, lon := w.Latitude, w.Longitude
	needLookup := false
	if w.Auto {
		lat, lon = w.AutoLatitude, w.AutoLongitude
		needLookup = w.AutoCity != city || (lat == 0 && lon == 0)
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		var place *weather.Place
		if needLookup {
			ps, err := client.Search(ctx, city)
			if err != nil {
				return weatherMsg{rev: rev, city: city, err: err}
			}
			if len(ps) == 0 {
				return weatherMsg{rev: rev, city: city, err: fmt.Errorf("city %q not found", city)}
			}
			place = &ps[0]
			lat, lon = place.Lat, place.Lon
		}
		cur, err := client.Current(ctx, lat, lon)
		return weatherMsg{rev: rev, city: city, cur: cur, err: err, place: place}
	}
}

func (m *Model) onWeather(msg weatherMsg) {
	if msg.rev != m.ws.rev {
		return // a reply for a location that has changed since
	}
	m.ws.fetching = false
	now := m.wallNow()
	if msg.place != nil && m.cfg.Weather.Auto {
		w := &m.cfg.Weather
		w.AutoCity, w.AutoLatitude, w.AutoLongitude = msg.city, msg.place.Lat, msg.place.Lon
		m.saveConfig()
	}
	if msg.err != nil {
		m.ws.lastErr = msg.err.Error()
		m.ws.next = now.Add(5 * time.Minute)
		return
	}
	if msg.city != m.location() {
		m.ws.next = time.Time{} // settings changed meanwhile
		return
	}
	m.ws.lastErr = ""
	m.state.Weather = &config.WeatherReading{City: msg.city, TempC: msg.cur.TempC, Code: msg.cur.Code, IsDay: msg.cur.IsDay, At: now}
	m.saveState()
	m.ws.next = now.Add(time.Duration(m.cfg.Weather.RefreshMinutes) * time.Minute)
}

func ago(d time.Duration) string {
	switch {
	case d < 2*time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%d min ago", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%d h ago", int(d.Hours()))
	}
	if days := int(d.Hours() / 24); days != 1 {
		return fmt.Sprintf("%d days ago", days)
	}
	return "1 day ago"
}

// weatherLine is the text under the clock and whether to dim it.
func (m *Model) weatherLine(now time.Time) (string, bool) {
	city := m.location()
	if city == "" {
		if m.cfg.Weather.Auto {
			return "Weather: no city in your timezone · set one in Customize (c)", true
		}
		return "Set a city in Customize (c)", true
	}
	r := m.state.Weather
	if r != nil && r.City == city {
		icon, text := weather.Describe(r.Code, r.IsDay)
		temp := int(math.Round(r.TempC))
		line := fmt.Sprintf("%s %d°C  %s · %s", icon, temp, text, city)
		age := now.Sub(r.At)
		stale := age > time.Duration(m.cfg.Weather.RefreshMinutes)*time.Minute*2 || (m.ws.lastErr != "" && age > 10*time.Minute)
		if stale {
			return line + " (updated " + ago(age) + ")", true
		}
		return line, false
	}
	if m.ws.fetching {
		return "Loading weather for " + city + "…", true
	}
	if m.ws.lastErr != "" {
		return "Weather unavailable (" + city + ") · retrying soon", true
	}
	return "", false
}
