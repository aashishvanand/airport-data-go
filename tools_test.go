//go:build !airportdata_lite

package airportdata

import (
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"
)

// testdata/js_tools.json is JSON.stringify(airportTools) from airport-data-js 4.2.0
// (commit 8761107). These are the only intended differences.
var (
	jsOnlyTools = map[string]bool{ // functions that this library does not have
		"getAirportByFaaCode": true, "getAirportByAnyCode": true, "distanceAndBearing": true, "convertAirportTime": true,
	}
	jsOnlyArguments = map[string]bool{"formatAirportTime.locale": true} // no localisation in Go
	ownDescriptions = map[string]bool{
		"search":                 true, // no search in other scripts
		"formatAirportTime":      true, // no localisation
		"getUtcOffset.date":      true, // the three say what a missing offset means
		"getLocalTime.date":      true,
		"formatAirportTime.date": true,
	}
)

func TestToolsMatchJS(t *testing.T) {
	data, err := os.ReadFile("testdata/js_tools.json")
	if err != nil {
		t.Fatal(err)
	}
	var js []ToolDefinition
	if err := json.Unmarshal(data, &js); err != nil {
		t.Fatal(err)
	}
	own := map[string]ToolDefinition{}
	for _, tool := range AirportTools() {
		own[tool.Name] = tool
	}
	for _, want := range js {
		if jsOnlyTools[want.Name] {
			continue
		}
		got, ok := own[want.Name]
		if !ok {
			t.Errorf("%s is missing", want.Name)
			continue
		}
		delete(own, want.Name)
		if ownDescriptions[want.Name] {
			got.Description = want.Description
		}
		for key, property := range want.Parameters.Properties {
			id := want.Name + "." + key
			if jsOnlyArguments[id] {
				delete(want.Parameters.Properties, key)
			} else if ownDescriptions[id] {
				property.Description = got.Parameters.Properties[key].Description
				want.Parameters.Properties[key] = property
			}
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s differs from JS:\n got %+v\nwant %+v", want.Name, got, want)
		}
	}
	for name := range own {
		t.Errorf("%s is not a JS tool", name)
	}
}

// Every tool is called with every one of its arguments, so none can be declared without
// being accepted.
func TestEveryToolRuns(t *testing.T) {
	filters := map[string]any{
		"country_code": "gb", "continent": " eu ", "type": "Large_Airport", "has_scheduled_service": true,
		"min_runway_ft": 9000, "time": "Europe/London", "city_code": "LON",
	}
	with := func(extra map[string]any) map[string]any {
		all := map[string]any{}
		for k, v := range filters {
			all[k] = v
		}
		for k, v := range extra {
			all[k] = v
		}
		return all
	}
	date := "2026-07-01T12:00:00Z"
	calls := map[string]map[string]any{
		"getAirportByIata":              {"iataCode": " lhr "},
		"getAirportByIcao":              {"icaoCode": "EGLL"},
		"getAirportByCountryCode":       {"countryCode": "SG"},
		"getAirportByContinent":         {"continentCode": "an"},
		"searchByName":                  {"query": "heathrow"},
		"findNearbyAirports":            {"lat": 51.5, "lon": -0.1, "radiusKm": 50, "limit": 3},
		"getAirportsByType":             {"type": " Airport ", "limit": 5},
		"getAutocompleteSuggestions":    {"query": "lon"},
		"calculateDistance":             {"code1": "LHR", "code2": "JFK"},
		"getAirportLinks":               {"code": "SIN"},
		"getAirportsByTimezone":         {"timezone": "Europe/Kiev"},
		"findAirports":                  filters,
		"getAirportStatsByCountry":      {"countryCode": "US"},
		"getAirportStatsByContinent":    {"continentCode": "EU"},
		"getLargestAirportsByContinent": {"continentCode": "EU", "limit": 3, "sortBy": " elevation "},
		"getMultipleAirports":           {"codes": []any{"SIN", " egll ", "ZZZ"}},
		"calculateDistanceMatrix":       {"codes": []string{"SIN", "LHR"}},
		"findNearestAirport":            with(map[string]any{"lat": 51.47, "lon": -0.45}),
		"validateIataCode":              {"code": "SIN"},
		"validateIcaoCode":              {"code": "WSSS"},
		"getAirportCount":               filters,
		"isAirportOperational":          {"code": "SIN"},
		"search": {
			"query": "london", "limit": json.Number("3"), "scheduledOnly": true, "country_code": " gb ",
			"types": []any{" Large_Airport "}, "fuzzy": false,
		},
		"getAirportsByCity":     {"city": "London"},
		"getAirportsByCityCode": {"cityCode": "NYC"},
		"getUtcOffset":          {"code": "JFK", "date": date},
		"getLocalTime":          {"code": "JFK", "date": date},
		"formatAirportTime":     {"code": "JFK", "date": date, "dateStyle": "full", "timeStyle": "short"},
	}
	for _, tool := range AirportTools() {
		args, ok := calls[tool.Name]
		if !ok {
			t.Errorf("%s has no test call", tool.Name)
			continue
		}
		for key := range tool.Parameters.Properties {
			if _, ok := args[key]; !ok {
				t.Errorf("%s: the test call leaves out %s", tool.Name, key)
			}
		}
		result, err := ExecuteTool(tool.Name, args)
		if err != nil || result == nil {
			t.Errorf("%s = %v, %v", tool.Name, result, err)
			continue
		}
		if data, err := json.Marshal(result); err != nil || string(data) == "null" || string(data) == "[]" {
			t.Errorf("%s marshals to %s, %v", tool.Name, data, err)
		}
	}
	if len(calls) != len(toolCalls) || len(toolCalls) != len(AirportTools()) {
		t.Errorf("%d test calls, %d dispatchers and %d definitions", len(calls), len(toolCalls), len(AirportTools()))
	}
}

func TestExecuteToolResults(t *testing.T) {
	run := func(name string, args map[string]any) any {
		t.Helper()
		result, err := ExecuteTool(name, args)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return result
	}
	if got := run("search", map[string]any{"query": "New York", "limit": 3.0}).([]SearchResult); len(got) != 3 || got[0].IATA != "JFK" {
		t.Errorf("search = %v", got)
	}
	if got := run("findNearestAirport", map[string]any{"lat": 51.47, "lon": -0.45, "min_runway_ft": 10000}).(*NearbyAirport); got.IATA != "LHR" {
		t.Errorf("findNearestAirport = %v", got.IATA)
	}
	total, _ := GetAirportCount(nil)
	if got := run("getAirportCount", nil); got != total {
		t.Errorf("getAirportCount without arguments = %v, want %d", got, total)
	}
	// Without a radius the documented default of 100 km applies.
	within100, _ := FindNearbyAirports(51.5, 0, 100)
	if got := run("findNearbyAirports", map[string]any{"lat": 51.5, "lon": 0}).([]NearbyAirport); len(got) != len(within100) {
		t.Errorf("findNearbyAirports = %d airports, want %d", len(got), len(within100))
	}
	if got := run("search", map[string]any{"query": "frankfrut", "fuzzy": false}).([]SearchResult); len(got) != 0 {
		t.Errorf("search without fuzzy = %v", got)
	}
	if got := run("getAirportCount", map[string]any{"min_runway_ft": 1e300}); got != 0 {
		t.Errorf("huge minimum runway = %v", got)
	}

	for _, c := range []struct {
		args map[string]any
		want string
	}{
		{map[string]any{}, "Jul 1, 2026, 8:00 AM"},
		{map[string]any{"dateStyle": "full", "timeStyle": "long"}, "Wednesday, July 1, 2026 at 8:00:00 AM EDT"},
		{map[string]any{"dateStyle": "short", "timeStyle": "medium"}, "7/1/26, 8:00:00 AM"},
		{map[string]any{"timeStyle": "short"}, "8:00 AM"},
		{map[string]any{"dateStyle": "long"}, "July 1, 2026"},
	} {
		c.args["code"], c.args["date"] = "JFK", "2026-07-01T12:00:00Z"
		if got := run("formatAirportTime", c.args); got != c.want {
			t.Errorf("formatAirportTime(%v) = %q, want %q", c.args, got, c.want)
		}
	}
	for _, date := range []string{
		"2026-07-01T12:00:00Z", "2026-07-01T08:00:00.5-04:00", "2026-07-01T12:00Z", "2026-07-01T12:00", "2026-07-01T12:00:00", "2026-07-01",
	} {
		if got := run("getUtcOffset", map[string]any{"code": "JFK", "date": date}); got != -4.0 {
			t.Errorf("getUtcOffset at %s = %v", date, got)
		}
	}
}

func TestExecuteToolRejects(t *testing.T) {
	for _, c := range []struct {
		tool string
		args map[string]any
		want string
	}{
		{"constructor", nil, "unknown tool: constructor"},
		{"__proto__", nil, "unknown tool"},
		{"", nil, "unknown tool"},
		{"GetAirportByIata", nil, "unknown tool"},
		{strings.Repeat("é", 500), nil, "unknown tool: " + strings.Repeat("é", 64) + "."},
		{"getAirportByIata", nil, "iataCode is required"},
		{"getAirportByIata", map[string]any{"iataCode": nil}, "must be a string, got null"},
		{"getAirportByIata", map[string]any{"iataCode": 123}, "must be a string, got number"},
		{"getAirportByIata", map[string]any{"iataCode": "LHRX"}, "does not match"},
		{"getAirportByIata", map[string]any{"iataCode": "LHR", "extra": 1}, `"extra" is not an argument`},
		{"search", map[string]any{"query": "x"}, "at least 2 characters"},
		{"search", map[string]any{"query": "lo", "limit": 1.5}, "limit must be an integer"},
		{"search", map[string]any{"query": "lo", "limit": 0}, "limit must be >= 1"},
		{"search", map[string]any{"query": "lo", "limit": "3"}, "finite number, got string"},
		{"search", map[string]any{"query": "lo", "fuzzy": "no"}, "must be a boolean, got string"},
		{"search", map[string]any{"query": "london", "types": []any{"airfield"}}, "types[0] must be one of"},
		{"search", map[string]any{"query": "london", "types": []any{nil}}, "types[0] must be a string, got null"},
		{"search", map[string]any{"query": "london", "types": "large_airport"}, "must be an array"},
		{"findNearbyAirports", map[string]any{"lat": 91, "lon": 0}, "lat must be <= 90"},
		{"findNearbyAirports", map[string]any{"lat": 0, "lon": 0, "radiusKm": -5}, "radiusKm must be >= 1"},
		{"findNearbyAirports", map[string]any{"lat": 0, "lon": 0, "limit": 1.5}, "must be an integer"},
		{"getAirportsByType", map[string]any{"type": "spaceport"}, "type must be one of"},
		{"getMultipleAirports", map[string]any{"codes": []any{}}, "at least 1 item"},
		{"calculateDistanceMatrix", map[string]any{"codes": make([]string, 101)}, "at most 100 item"},
		{"findAirports", map[string]any{"continent": "XX"}, "continent must be one of"},
		{"getAirportsByCity", map[string]any{"city": strings.Repeat("x", 101)}, "at most 100 characters"},
		{"getAirportLinks", map[string]any{"code": strings.Repeat("x", 5000)}, "longer than 1000"},
		{"getUtcOffset", map[string]any{"code": "JFK", "date": "tomorrow"}, "invalid date"},
		{"getLocalTime", map[string]any{"code": "JFK", "date": "0001-01-01T00:00:00Z"}, "invalid date"},
	} {
		result, err := ExecuteTool(c.tool, c.args)
		if result != nil || !errors.Is(err, ErrInvalidInput) || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%.40s(%.80v) = %v, %v; want %q", c.tool, c.args, result, err, c.want)
		}
	}
	if result, err := ExecuteTool("getAirportLinks", map[string]any{"code": "ZZZ"}); result != nil || !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown airport = %v, %v", result, err)
	}
}

func TestAirportToolsReturnsCopies(t *testing.T) {
	AirportTools()[0].Parameters.Properties["iataCode"] = ToolProperty{Type: "number"}
	if _, err := ExecuteTool("getAirportByIata", map[string]any{"iataCode": "LHR"}); err != nil {
		t.Error(err)
	}
}
