package weather

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func server(t *testing.T) (*Client, *int) {
	calls := 0
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if !strings.HasPrefix(r.Header.Get("User-Agent"), "tickr/") {
			t.Errorf("user agent %q", r.Header.Get("User-Agent"))
		}
		switch r.URL.Path {
		case "/geo":
			if r.URL.Query().Get("name") != "London" || r.URL.Query().Get("count") != "5" {
				t.Errorf("query %v", r.URL.Query())
			}
			w.Write([]byte(`{"results":[{"name":"London","latitude":51.5074,"longitude":-0.1278,"country":"United Kingdom","admin1":"England"}]}`))
		case "/fc":
			if r.URL.Query().Get("current") != "temperature_2m,weather_code,is_day" {
				t.Errorf("query %v", r.URL.Query())
			}
			w.Write([]byte(`{"latitude":51.5,"current":{"time":"2026-11-11T14:00","temperature_2m":27.4,"weather_code":2,"is_day":1}}`))
		default:
			w.WriteHeader(500)
		}
	}))
	t.Cleanup(ts.Close)
	c := New("0.1.0")
	c.GeoURL, c.ForecastURL = ts.URL+"/geo", ts.URL+"/fc"
	return c, &calls
}

func TestSearchAndCurrent(t *testing.T) {
	c, _ := server(t)
	ps, err := c.Search(context.Background(), "London")
	if err != nil || len(ps) != 1 {
		t.Fatal(ps, err)
	}
	if ps[0].Label() != "London, England, United Kingdom" {
		t.Fatal(ps[0].Label())
	}
	cur, err := c.Current(context.Background(), ps[0].Lat, ps[0].Lon)
	if err != nil || cur.TempC != 27.4 || cur.Code != 2 || !cur.IsDay {
		t.Fatal(cur, err)
	}
}

func TestServerError(t *testing.T) {
	c, _ := server(t)
	c.ForecastURL = c.ForecastURL + "/nope"
	if _, err := c.Current(context.Background(), 1, 2); err == nil {
		t.Fatal("want error")
	}
}

func TestDescribe(t *testing.T) {
	cases := []struct {
		code int
		day  bool
		icon string
		text string
	}{
		{0, true, "☀", "Clear"}, {0, false, "☾", "Clear"}, {2, true, "☁", "Partly cloudy"},
		{45, true, "≋", "Fog"}, {55, true, "☂", "Drizzle"}, {63, true, "☂", "Rain"},
		{73, true, "❄", "Snow"}, {81, true, "☂", "Showers"}, {86, true, "❄", "Snow showers"},
		{96, true, "ϟ", "Thunderstorm"},
	}
	for _, c := range cases {
		i, tx := Describe(c.code, c.day)
		if i != c.icon || tx != c.text {
			t.Errorf("%d: %s %s", c.code, i, tx)
		}
	}
}

func TestCityFromTimezone(t *testing.T) {
	m := map[string]string{"Europe/London": "London", "America/Argentina/Buenos_Aires": "Buenos Aires", "UTC": "", "Etc/GMT+3": "", "": ""}
	for in, want := range m {
		if got := CityFromTimezone(in); got != want {
			t.Errorf("%q → %q want %q", in, got, want)
		}
	}
}
