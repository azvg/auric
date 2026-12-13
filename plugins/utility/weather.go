package utility

import (
	"auric/plugins/core"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

var (
	weatherGeoBase      = "https://geocoding-api.open-meteo.com/v1/search"
	weatherForecastBase = "https://api.open-meteo.com/v1/forecast"
)

var weatherHTTPClient = &http.Client{Timeout: 10 * time.Second}

type geoResult struct {
	Results []struct {
		Name      string  `json:"name"`
		Country   string  `json:"country"`
		Latitude  float64 `json:"latitude"`
		Longitude float64 `json:"longitude"`
	} `json:"results"`
}

type forecastResult struct {
	Current struct {
		Temperature float64 `json:"temperature_2m"`
		FeelsLike   float64 `json:"apparent_temperature"`
		Humidity    int     `json:"relative_humidity_2m"`
		WeatherCode int     `json:"weather_code"`
		WindSpeed   float64 `json:"wind_speed_10m"`
	} `json:"current"`
}

func weatherDescription(code int) string {
	switch code {
	case 0:
		return "Clear sky"
	case 1:
		return "Mainly clear"
	case 2:
		return "Partly cloudy"
	case 3:
		return "Overcast"
	case 45, 48:
		return "Foggy"
	case 51, 53, 55:
		return "Drizzle"
	case 56, 57:
		return "Freezing drizzle"
	case 61:
		return "Light rain"
	case 63:
		return "Rain"
	case 65:
		return "Heavy rain"
	case 66, 67:
		return "Freezing rain"
	case 71:
		return "Light snow"
	case 73:
		return "Snow"
	case 75:
		return "Heavy snow"
	case 77:
		return "Snow grains"
	case 80:
		return "Light showers"
	case 81:
		return "Showers"
	case 82:
		return "Violent showers"
	case 85, 86:
		return "Snow showers"
	case 95:
		return "Thunderstorm"
	case 96, 99:
		return "Thunderstorm with hail"
	default:
		return "Unknown"
	}
}

func lookupWeather(city string) (place string, country string, f forecastResult, err error) {
	geoURL := weatherGeoBase + "?name=" + url.QueryEscape(city) + "&count=1&language=en&format=json"
	resp, err := weatherHTTPClient.Get(geoURL)
	if err != nil {
		return "", "", f, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", "", f, fmt.Errorf("geocoding returned status %d", resp.StatusCode)
	}
	var geo geoResult
	if err := json.NewDecoder(resp.Body).Decode(&geo); err != nil {
		return "", "", f, err
	}
	if len(geo.Results) == 0 {
		return "", "", f, errPlaceNotFound
	}
	loc := geo.Results[0]
	fcURL := fmt.Sprintf("%s?latitude=%f&longitude=%f&current=temperature_2m,relative_humidity_2m,apparent_temperature,weather_code,wind_speed_10m&timezone=auto",
		weatherForecastBase, loc.Latitude, loc.Longitude)
	resp2, err := weatherHTTPClient.Get(fcURL)
	if err != nil {
		return "", "", f, err
	}
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK {
		return "", "", f, fmt.Errorf("forecast returned status %d", resp2.StatusCode)
	}
	if err := json.NewDecoder(resp2.Body).Decode(&f); err != nil {
		return "", "", f, err
	}
	return loc.Name, loc.Country, f, nil
}

var errPlaceNotFound = errors.New("place not found")

func init() {
	core.Register(&core.Command{
		Pattern:  "weather",
		Category: "utility",
		Func: func(ctx *core.Context) error {
			city := strings.TrimSpace(ctx.Text)
			if city == "" {
				ctx.Reply(core.T().WeatherUsage)
				return nil
			}
			place, country, f, err := lookupWeather(city)
			if err != nil {
				if err == errPlaceNotFound {
					ctx.Reply(fmt.Sprintf(core.T().WeatherNotFound, city))
				} else {
					ctx.Reply(fmt.Sprintf(core.T().WeatherFailed, err.Error()))
				}
				return nil
			}
			ctx.Reply(fmt.Sprintf(core.T().WeatherResult,
				place, country,
				f.Current.Temperature, f.Current.FeelsLike,
				f.Current.Humidity, f.Current.WindSpeed,
				weatherDescription(f.Current.WeatherCode),
			))
			return nil
		},
	})
}
