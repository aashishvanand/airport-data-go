package airportdata

import (
	"fmt"
	"sync"
	"time"
)

// AirportLocalTime is the local time at an airport for a given instant.
type AirportLocalTime struct {
	// TimeZone is the airport's IANA time zone (e.g. "America/New_York").
	TimeZone string `json:"timeZone"`
	// ISO is the local date-time with offset, e.g. "2026-11-10T07:00:00-05:00".
	ISO string `json:"iso"`
	// Date is the local calendar date, "YYYY-MM-DD".
	Date string `json:"date"`
	// Time is the local wall-clock time, "HH:mm:ss" (24-hour).
	Time string `json:"time"`
	// UTCOffset is the UTC offset in hours at that instant (e.g. -5, 5.5).
	UTCOffset float64 `json:"utcOffset"`
	// UTCOffsetString is the offset as "+HH:MM" / "-HH:MM".
	UTCOffsetString string `json:"utcOffsetString"`
	// IsDST reports whether daylight saving time is in effect at that instant.
	IsDST bool `json:"isDst"`
	// Local is the instant in the airport's time zone.
	Local time.Time `json:"-"`
}

// DefaultTimeLayout is the layout FormatAirportTime uses when none is given,
// e.g. "Nov 10, 2026, 9:00 AM".
const DefaultTimeLayout = "Jan 2, 2006, 3:04 PM"

var locationCache sync.Map // IANA name -> *time.Location

// airportLocation resolves an airport code (IATA or ICAO) to its time zone.
// Time zones come from the system zoneinfo database; programs that run where it is
// missing (scratch containers, some Windows setups) can add `import _ "time/tzdata"`.
func airportLocation(code string) (*time.Location, error) {
	if err := ensureLoaded(); err != nil {
		return nil, err
	}
	a, err := resolveAirport(code)
	if err != nil {
		return nil, err
	}
	if a.Timezone == "" {
		return nil, fmt.Errorf("no time zone for airport: %s", code)
	}
	if loc, ok := locationCache.Load(a.Timezone); ok {
		return loc.(*time.Location), nil
	}
	name := a.Timezone
	if current, ok := legacyTimezones[name]; ok {
		name = current
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return nil, fmt.Errorf("failed to load time zone %q: %w", a.Timezone, err)
	}
	locationCache.Store(a.Timezone, loc)
	return loc, nil
}

func instantOrNow(t time.Time) time.Time {
	if t.IsZero() {
		return time.Now()
	}
	return t
}

func formatOffset(seconds int) string {
	minutes := seconds / 60
	sign := '+'
	if minutes < 0 {
		sign = '-'
		minutes = -minutes
	}
	return fmt.Sprintf("%c%02d:%02d", sign, minutes/60, minutes%60)
}

// GetUtcOffset returns an airport's real UTC offset in hours at instant t, accounting
// for daylight saving time (e.g. -4 for JFK in July, -5 in December, 5.5 for DEL).
// A zero t means now. Prefer this over Airport.UTC, which is a July snapshot.
func GetUtcOffset(code string, t time.Time) (float64, error) {
	loc, err := airportLocation(code)
	if err != nil {
		return 0, err
	}
	_, offset := instantOrNow(t).In(loc).Zone()
	return float64(offset) / 3600, nil
}

// GetLocalTime returns the local date and time at an airport for instant t,
// accounting for daylight saving time. A zero t means now.
func GetLocalTime(code string, t time.Time) (*AirportLocalTime, error) {
	loc, err := airportLocation(code)
	if err != nil {
		return nil, err
	}
	local := instantOrNow(t).In(loc)
	_, offset := local.Zone()

	// The standard offset is the lower of the January/July offsets (works in both
	// hemispheres). When they agree, any other offset is a temporary shift such as
	// Morocco's Ramadan change, which is a negative DST.
	_, jan := time.Date(local.Year(), time.January, 1, 0, 0, 0, 0, time.UTC).In(loc).Zone()
	_, jul := time.Date(local.Year(), time.July, 1, 0, 0, 0, 0, time.UTC).In(loc).Zone()
	standard := min(jan, jul)

	offsetString := formatOffset(offset)
	date := local.Format("2006-01-02")
	clock := local.Format("15:04:05")
	return &AirportLocalTime{
		TimeZone:        loc.String(),
		ISO:             date + "T" + clock + offsetString,
		Date:            date,
		Time:            clock,
		UTCOffset:       float64(offset) / 3600,
		UTCOffsetString: offsetString,
		IsDST:           offset != standard,
		Local:           local,
	}, nil
}

// FormatAirportTime formats instant t in an airport's local time with a Go time layout.
// A zero t means now; an empty layout means DefaultTimeLayout ("Nov 10, 2026, 9:00 AM").
func FormatAirportTime(code string, t time.Time, layout string) (string, error) {
	loc, err := airportLocation(code)
	if err != nil {
		return "", err
	}
	if layout == "" {
		layout = DefaultTimeLayout
	}
	return instantOrNow(t).In(loc).Format(layout), nil
}

// legacyTimezones maps retired IANA zone names to their current names. Some zoneinfo
// databases (minimal Linux images) omit the backward-compatible aliases.
var legacyTimezones = map[string]string{
	"America/Godthab":      "America/Nuuk",
	"America/Pangnirtung":  "America/Iqaluit",
	"America/Rainy_River":  "America/Winnipeg",
	"America/Thunder_Bay":  "America/Toronto",
	"America/Nipigon":      "America/Toronto",
	"America/Yellowknife":  "America/Edmonton",
	"America/Montreal":     "America/Toronto",
	"America/Santa_Isabel": "America/Tijuana",
	"America/Buenos_Aires": "America/Argentina/Buenos_Aires",
	"America/Indianapolis": "America/Indiana/Indianapolis",
	"Europe/Kiev":          "Europe/Kyiv",
	"Europe/Uzhgorod":      "Europe/Kyiv",
	"Europe/Zaporozhye":    "Europe/Kyiv",
	"Asia/Calcutta":        "Asia/Kolkata",
	"Asia/Katmandu":        "Asia/Kathmandu",
	"Asia/Rangoon":         "Asia/Yangon",
	"Asia/Saigon":          "Asia/Ho_Chi_Minh",
	"Asia/Dacca":           "Asia/Dhaka",
	"Asia/Thimbu":          "Asia/Thimphu",
	"Asia/Ulan_Bator":      "Asia/Ulaanbaatar",
	"Asia/Choibalsan":      "Asia/Ulaanbaatar",
	"Asia/Chongqing":       "Asia/Shanghai",
	"Asia/Harbin":          "Asia/Shanghai",
	"Asia/Kashgar":         "Asia/Urumqi",
	"Atlantic/Faeroe":      "Atlantic/Faroe",
	"Australia/Currie":     "Australia/Hobart",
	"Pacific/Enderbury":    "Pacific/Kanton",
	"Pacific/Johnston":     "Pacific/Honolulu",
	"Pacific/Ponape":       "Pacific/Pohnpei",
	"Pacific/Truk":         "Pacific/Chuuk",
	"Africa/Asmera":        "Africa/Asmara",
}
