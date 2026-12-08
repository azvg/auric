package plugins

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestWeatherDescription(t *testing.T) {
	cases := map[int]string{
		0: "Clear sky", 2: "Partly cloudy", 45: "Foggy",
		61: "Light rain", 65: "Heavy rain", 71: "Light snow",
		95: "Thunderstorm", 999: "Unknown",
	}
	for code, want := range cases {
		if got := weatherDescription(code); got != want {
			t.Errorf("weatherDescription(%d): got %q, want %q", code, got, want)
		}
	}
}

func TestLookupWeatherHTTptest(t *testing.T) {
	geo := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"results":[{"name":"Karachi","country":"Pakistan","latitude":24.8608,"longitude":67.0104}]}`)
	}))
	defer geo.Close()
	fc := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"current":{"temperature_2m":30.5,"apparent_temperature":33.0,"relative_humidity_2m":60,"weather_code":0,"wind_speed_10m":12.3}}`)
	}))
	defer fc.Close()
	oldGeo, oldFc := weatherGeoBase, weatherForecastBase
	weatherGeoBase, weatherForecastBase = geo.URL, fc.URL
	defer func() { weatherGeoBase, weatherForecastBase = oldGeo, oldFc }()

	place, country, f, err := lookupWeather("Karachi")
	if err != nil {
		t.Fatalf("lookupWeather: %v", err)
	}
	if place != "Karachi" || country != "Pakistan" {
		t.Fatalf("place = %q, %q", place, country)
	}
	if f.Current.Temperature != 30.5 || f.Current.Humidity != 60 || f.Current.WeatherCode != 0 {
		t.Fatalf("unexpected forecast: %+v", f.Current)
	}
}

func TestLookupWeatherNotFound(t *testing.T) {
	geo := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"results":[]}`)
	}))
	defer geo.Close()
	oldGeo := weatherGeoBase
	weatherGeoBase = geo.URL
	defer func() { weatherGeoBase = oldGeo }()

	if _, _, _, err := lookupWeather("Nowhereville"); err != errPlaceNotFound {
		t.Fatalf("expected errPlaceNotFound, got %v", err)
	}
}
