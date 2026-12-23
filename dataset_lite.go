//go:build airportdata_lite

package airportdata

import _ "embed"

// The lite dataset: only airports with an IATA code, coordinates rounded to 4 decimals
// and no URL fields. Selected with "go build -tags airportdata_lite".
//
//go:embed data/airports.lite.columns.gz
var airportsPayload []byte
