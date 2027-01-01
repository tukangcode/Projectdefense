package handlers

import (
	"math"
	"net/http"
	"strconv"
	"strings"
)

// RadiusMilesMin and RadiusMilesMax bound the search radius offered for a
// missing-child (Amber) alert: the last place the child was seen, out to the
// distance searchers should cover.
const (
	RadiusMilesMin = 1
	RadiusMilesMax = 50
)

// parseRadiusMiles reads the optional radius_miles field. An empty value means
// "not applicable" and returns nil. Anything outside 1..50 is rejected so a
// crafted form cannot store a meaningless circle.
func parseRadiusMiles(r *http.Request) (*float64, bool) {
	raw := strings.TrimSpace(r.FormValue("radius_miles"))
	if raw == "" {
		return nil, true
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < RadiusMilesMin || v > RadiusMilesMax {
		return nil, false
	}
	return &v, true
}
