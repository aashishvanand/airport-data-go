//go:build !airportdata_lite

package airportdata

import _ "embed"

//go:embed data/airports.columns.gz
var airportsPayload []byte
