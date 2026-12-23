package airportdata

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// ToolDefinition describes one library function as a tool for a language model. It
// marshals to the shape that function-calling APIs expect: Parameters is a JSON Schema
// (OpenAI "parameters", Anthropic "input_schema").
type ToolDefinition struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  ToolParameters `json:"parameters"`
}

// ToolParameters is the JSON Schema of a tool's arguments.
type ToolParameters struct {
	Type       string                  `json:"type"`
	Properties map[string]ToolProperty `json:"properties"`
	Required   []string                `json:"required"`
	// AdditionalProperties is always false: undeclared arguments are errors.
	AdditionalProperties bool `json:"additionalProperties"`
}

// ToolProperty is the JSON Schema of one argument.
type ToolProperty struct {
	Type        string        `json:"type"`
	Description string        `json:"description,omitempty"`
	Enum        []string      `json:"enum,omitempty"`
	Items       *ToolProperty `json:"items,omitempty"`
	Default     any           `json:"default,omitempty"`
	Minimum     *float64      `json:"minimum,omitempty"`
	Maximum     *float64      `json:"maximum,omitempty"`
	Pattern     string        `json:"pattern,omitempty"`
	MinLength   *int          `json:"minLength,omitempty"`
	MaxLength   *int          `json:"maxLength,omitempty"`
	MinItems    *int          `json:"minItems,omitempty"`
	MaxItems    *int          `json:"maxItems,omitempty"`
}

// The definitions follow airport-data-js/tools; a test compares them with a copy of the
// JS definitions in testdata and lists every intended difference.
//
//go:embed tools.json
var toolsJSON []byte

// AirportTools returns the tool definitions of all functions that ExecuteTool can call.
// Names and schemas match airportTools in airport-data-js. Each call returns a new copy.
//
//	for _, tool := range airportdata.AirportTools() {
//		schema, _ := json.Marshal(tool.Parameters) // pass name, description and schema to an SDK
//	}
func AirportTools() []ToolDefinition {
	var tools []ToolDefinition
	if err := json.Unmarshal(toolsJSON, &tools); err != nil {
		panic("airportdata: embedded tools.json: " + err.Error()) // cannot happen: covered by tests
	}
	return tools
}

var toolSchemas = sync.OnceValue(func() map[string]ToolDefinition {
	schemas := make(map[string]ToolDefinition)
	for _, tool := range AirportTools() {
		schemas[tool.Name] = tool
	}
	return schemas
})

// ExecuteTool calls the library function behind a tool with JSON-like arguments, such as
// those a language model produced for one of the AirportTools definitions. The result is
// the function's result and marshals to JSON.
//
// The arguments are checked against the tool's schema first. An unknown tool name or
// arguments that do not match return an error that wraps ErrInvalidInput and says what is
// wrong, so it can be sent back to the model. Numbers may be any Go number type or a
// json.Number, and arrays any slice.
//
//	var args map[string]any
//	_ = json.Unmarshal([]byte(`{"query": "New York", "limit": 3}`), &args)
//	result, err := airportdata.ExecuteTool("search", args)
func ExecuteTool(name string, args map[string]any) (any, error) {
	schema, known := toolSchemas()[name]
	call, callable := toolCalls[name]
	if !known || !callable {
		available := make([]string, 0, len(toolCalls))
		for n := range toolCalls {
			available = append(available, n)
		}
		sort.Strings(available)
		shown := []rune(name)
		if len(shown) > 64 {
			shown = shown[:64]
		}
		return nil, invalidf("unknown tool: %s. Available tools: %s", string(shown), strings.Join(available, ", "))
	}
	checked, problems := checkToolArgs(schema.Parameters, args)
	if len(problems) > 0 {
		return nil, invalidf("invalid arguments for %s: %s", name, strings.Join(problems, "; "))
	}
	result, err := call(checked)
	if err != nil {
		return nil, err // not a typed nil pointer inside a non-nil any
	}
	return result, nil
}

// toolArgs holds arguments that passed the schema check, as string, float64, bool or
// []string. The getters return the zero value for an argument that was left out.
type toolArgs map[string]any

func (a toolArgs) text(key string) string {
	s, _ := a[key].(string)
	return s
}

func (a toolArgs) texts(key string) []string {
	s, _ := a[key].([]string)
	return s
}

func (a toolArgs) number(key string) float64 {
	f, _ := a[key].(float64)
	return f
}

// integer rounds up, so a minimum of 4999.5 ft does not let 4999 ft pass.
func (a toolArgs) integer(key string) int {
	return int(math.Min(math.Ceil(a.number(key)), math.MaxInt32))
}

func (a toolArgs) flag(key string) bool {
	b, _ := a[key].(bool)
	return b
}

func (a toolArgs) filter() *FindAirportsFilter {
	f := &FindAirportsFilter{
		CountryCode: a.text("country_code"),
		Continent:   a.text("continent"),
		Type:        a.text("type"),
		MinRunwayFt: a.integer("min_runway_ft"),
		Timezone:    a.text("time"),
		CityCode:    a.text("city_code"),
	}
	if scheduled, ok := a["has_scheduled_service"].(bool); ok {
		f.HasScheduledService = &scheduled
	}
	return f
}

// dateLayouts are the ISO 8601 forms accepted for a date argument. Fractional seconds
// are accepted too; without an offset the time is UTC.
var dateLayouts = []string{
	time.RFC3339, "2006-01-02T15:04Z07:00", "2006-01-02T15:04:05", "2006-01-02T15:04", "2006-01-02",
}

// instant returns the date argument, or the zero time (now) when there is none.
func (a toolArgs) instant() (time.Time, error) {
	value, given := a["date"].(string)
	if !given {
		return time.Time{}, nil
	}
	for _, layout := range dateLayouts {
		if t, err := time.Parse(layout, strings.TrimSpace(value)); err == nil && t.UTC().Year() >= 1 && !t.IsZero() {
			return t, nil
		}
	}
	return time.Time{}, invalidf("invalid date: provide an ISO 8601 date-time, e.g. \"2026-07-01T09:00:00Z\"")
}

var (
	// The layouts of the en-US Intl date and time styles. Go has no long zone names, so
	// the full time style shows the abbreviation, like the long one.
	dateStyles = map[string]string{
		"full": "Monday, January 2, 2006", "long": "January 2, 2006", "medium": "Jan 2, 2006", "short": "1/2/06",
	}
	timeStyles = map[string]string{
		"full": "3:04:05 PM MST", "long": "3:04:05 PM MST", "medium": "3:04:05 PM", "short": "3:04 PM",
	}
)

// timeLayout returns the layout for the dateStyle and timeStyle arguments.
func (a toolArgs) timeLayout() string {
	dateStyle := a.text("dateStyle")
	date, clock := dateStyles[dateStyle], timeStyles[a.text("timeStyle")]
	switch {
	case date == "" || clock == "":
		return date + clock // empty when both are missing: the default layout
	case dateStyle == "full" || dateStyle == "long":
		return date + " at " + clock
	default:
		return date + ", " + clock
	}
}

// toolCalls maps every tool to its library function.
var toolCalls = map[string]func(a toolArgs) (any, error){
	"getAirportByIata":           func(a toolArgs) (any, error) { return GetAirportByIata(a.text("iataCode")) },
	"getAirportByIcao":           func(a toolArgs) (any, error) { return GetAirportByIcao(a.text("icaoCode")) },
	"getAirportByCountryCode":    func(a toolArgs) (any, error) { return GetAirportByCountryCode(a.text("countryCode")) },
	"getAirportByContinent":      func(a toolArgs) (any, error) { return GetAirportByContinent(a.text("continentCode")) },
	"searchByName":               func(a toolArgs) (any, error) { return SearchByName(a.text("query")) },
	"getAutocompleteSuggestions": func(a toolArgs) (any, error) { return GetAutocompleteSuggestions(a.text("query")) },
	"findNearbyAirports": func(a toolArgs) (any, error) {
		radius := 100.0
		if r, ok := a["radiusKm"].(float64); ok {
			radius = r
		}
		return FindNearbyAirportsWithLimit(a.number("lat"), a.number("lon"), radius, a.integer("limit"))
	},
	"getAirportsByType": func(a toolArgs) (any, error) {
		return GetAirportsByTypeWithLimit(a.text("type"), a.integer("limit"))
	},
	"calculateDistance": func(a toolArgs) (any, error) {
		return CalculateDistance(a.text("code1"), a.text("code2"))
	},
	"getAirportLinks":       func(a toolArgs) (any, error) { return GetAirportLinks(a.text("code")) },
	"getAirportsByTimezone": func(a toolArgs) (any, error) { return GetAirportsByTimezone(a.text("timezone")) },
	"findAirports":          func(a toolArgs) (any, error) { return FindAirports(*a.filter()) },
	"getAirportCount":       func(a toolArgs) (any, error) { return GetAirportCount(a.filter()) },
	"findNearestAirport": func(a toolArgs) (any, error) {
		return FindNearestAirport(a.number("lat"), a.number("lon"), a.filter())
	},
	"getAirportStatsByCountry": func(a toolArgs) (any, error) {
		return GetAirportStatsByCountry(a.text("countryCode"))
	},
	"getAirportStatsByContinent": func(a toolArgs) (any, error) {
		return GetAirportStatsByContinent(a.text("continentCode"))
	},
	"getLargestAirportsByContinent": func(a toolArgs) (any, error) {
		return GetLargestAirportsByContinent(a.text("continentCode"), a.integer("limit"), a.text("sortBy"))
	},
	"getMultipleAirports":     func(a toolArgs) (any, error) { return GetMultipleAirports(a.texts("codes")) },
	"calculateDistanceMatrix": func(a toolArgs) (any, error) { return CalculateDistanceMatrix(a.texts("codes")) },
	"validateIataCode":        func(a toolArgs) (any, error) { return ValidateIataCode(a.text("code")) },
	"validateIcaoCode":        func(a toolArgs) (any, error) { return ValidateIcaoCode(a.text("code")) },
	"isAirportOperational":    func(a toolArgs) (any, error) { return IsAirportOperational(a.text("code")) },
	"search": func(a toolArgs) (any, error) {
		fuzzy, given := a["fuzzy"].(bool)
		return Search(a.text("query"), &SearchOptions{
			Limit:         a.integer("limit"),
			ScheduledOnly: a.flag("scheduledOnly"),
			Types:         a.texts("types"),
			CountryCode:   a.text("country_code"),
			DisableFuzzy:  given && !fuzzy,
		})
	},
	"getAirportsByCity":     func(a toolArgs) (any, error) { return GetAirportsByCity(a.text("city")) },
	"getAirportsByCityCode": func(a toolArgs) (any, error) { return GetAirportsByCityCode(a.text("cityCode")) },
	"getUtcOffset": func(a toolArgs) (any, error) {
		t, err := a.instant()
		if err != nil {
			return nil, err
		}
		return GetUtcOffset(a.text("code"), t)
	},
	"getLocalTime": func(a toolArgs) (any, error) {
		t, err := a.instant()
		if err != nil {
			return nil, err
		}
		return GetLocalTime(a.text("code"), t)
	},
	"formatAirportTime": func(a toolArgs) (any, error) {
		t, err := a.instant()
		if err != nil {
			return nil, err
		}
		return FormatAirportTime(a.text("code"), t, a.timeLayout())
	},
}

// maxToolString is the longest string accepted for any argument, whatever its schema says.
const maxToolString = 1000

// checkToolArgs checks arguments against a tool's schema. It returns them in the form
// that toolArgs documents, with codes and enum values normalized the way the check
// compared them, or the list of problems.
func checkToolArgs(schema ToolParameters, args map[string]any) (toolArgs, []string) {
	var problems []string
	for _, key := range schema.Required {
		if _, ok := args[key]; !ok {
			problems = append(problems, key+" is required")
		}
	}
	keys := make([]string, 0, len(args))
	for key := range args {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	checked := make(toolArgs, len(args))
	for _, key := range keys {
		property, declared := schema.Properties[key]
		if !declared {
			problems = append(problems, fmt.Sprintf("%.64q is not an argument of this tool", key))
			continue
		}
		value, problem := checkToolValue(key, key, args[key], property)
		if problem != "" {
			problems = append(problems, problem)
			continue
		}
		checked[key] = value
	}
	return checked, problems
}

// checkToolValue returns the value to use, or a problem. name is the argument's name and
// path what to call the value in a message ("codes[2]").
func checkToolValue(name, path string, value any, schema ToolProperty) (any, string) {
	switch schema.Type {
	case "string":
		s, ok := value.(string)
		if !ok {
			return nil, fmt.Sprintf("%s must be a string, got %s", path, jsonType(value))
		}
		return checkToolString(name, path, s, schema)
	case "number", "integer":
		f, ok := toFloat(value)
		switch {
		case !ok:
			return nil, fmt.Sprintf("%s must be a finite number, got %s", path, jsonType(value))
		case math.IsNaN(f) || math.IsInf(f, 0):
			return nil, path + " must be a finite number"
		case schema.Type == "integer" && f != math.Trunc(f):
			return nil, path + " must be an integer"
		case schema.Minimum != nil && f < *schema.Minimum:
			return nil, fmt.Sprintf("%s must be >= %v", path, *schema.Minimum)
		case schema.Maximum != nil && f > *schema.Maximum:
			return nil, fmt.Sprintf("%s must be <= %v", path, *schema.Maximum)
		}
		return f, ""
	case "boolean":
		b, ok := value.(bool)
		if !ok {
			return nil, fmt.Sprintf("%s must be a boolean, got %s", path, jsonType(value))
		}
		return b, ""
	case "array":
		return checkToolArray(name, value, schema)
	default:
		return nil, fmt.Sprintf("%s has unsupported schema type %q", path, schema.Type)
	}
}

func checkToolString(name, path, s string, schema ToolProperty) (any, string) {
	length := utf8.RuneCountInString(s)
	if length > maxToolString {
		return nil, fmt.Sprintf("%s is longer than %d characters", path, maxToolString)
	}
	if schema.MinLength != nil && length < *schema.MinLength {
		return nil, fmt.Sprintf("%s must have at least %d characters", path, *schema.MinLength)
	}
	if schema.MaxLength != nil && length > *schema.MaxLength {
		return nil, fmt.Sprintf("%s must have at most %d characters", path, *schema.MaxLength)
	}
	if schema.Pattern == "" && schema.Enum == nil {
		return s, ""
	}
	// Models vary case and padding; accept what the library functions accept.
	s = strings.TrimSpace(s)
	switch name {
	case "continent", "continentCode":
		s = strings.ToUpper(s)
	case "type", "types":
		s = strings.ToLower(s)
	}
	if schema.Pattern != "" && !toolPattern(schema.Pattern).MatchString(s) {
		return nil, fmt.Sprintf("%s does not match %s", path, schema.Pattern)
	}
	if schema.Enum != nil && !slices.Contains(schema.Enum, s) {
		return nil, fmt.Sprintf("%s must be one of %s", path, strings.Join(schema.Enum, ", "))
	}
	return s, ""
}

// checkToolArray checks an array of strings, the only kind the tools use.
func checkToolArray(name string, value any, schema ToolProperty) (any, string) {
	list := reflect.ValueOf(value)
	if value == nil || list.Kind() != reflect.Slice {
		return nil, fmt.Sprintf("%s must be an array, got %s", name, jsonType(value))
	}
	if schema.MinItems != nil && list.Len() < *schema.MinItems {
		return nil, fmt.Sprintf("%s must have at least %d item(s)", name, *schema.MinItems)
	}
	if schema.MaxItems != nil && list.Len() > *schema.MaxItems {
		return nil, fmt.Sprintf("%s must have at most %d item(s)", name, *schema.MaxItems)
	}
	items := make([]string, list.Len())
	for i := range items {
		item, problem := checkToolValue(name, fmt.Sprintf("%s[%d]", name, i), list.Index(i).Interface(), *schema.Items)
		if problem != "" {
			return nil, problem
		}
		items[i], _ = item.(string)
	}
	return items, ""
}

var toolPatterns sync.Map // pattern -> *regexp.Regexp

func toolPattern(pattern string) *regexp.Regexp {
	if re, ok := toolPatterns.Load(pattern); ok {
		return re.(*regexp.Regexp)
	}
	re := regexp.MustCompile(pattern)
	toolPatterns.Store(pattern, re)
	return re
}

// toFloat converts any Go number or a json.Number.
func toFloat(value any) (float64, bool) {
	if n, ok := value.(json.Number); ok {
		f, err := n.Float64()
		return f, err == nil
	}
	v := reflect.ValueOf(value)
	switch {
	case !v.IsValid():
		return 0, false
	case v.CanInt():
		return float64(v.Int()), true
	case v.CanUint():
		return float64(v.Uint()), true
	case v.CanFloat():
		return v.Float(), true
	}
	return 0, false
}

// jsonType names a value's type the way a language model knows it.
func jsonType(value any) string {
	if value == nil {
		return "null"
	}
	if _, ok := toFloat(value); ok {
		return "number"
	}
	switch reflect.ValueOf(value).Kind() {
	case reflect.String:
		return "string"
	case reflect.Bool:
		return "boolean"
	case reflect.Slice, reflect.Array:
		return "array"
	default:
		return "object"
	}
}
