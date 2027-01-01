package geo

import (
	"encoding/json"
	"math"
)

// PointInGeoJSON returns true if lat/lng is inside the first Polygon / MultiPolygon
// found in a GeoJSON Feature, FeatureCollection, or raw Geometry.
func PointInGeoJSON(lat, lng float64, geojson string) bool {
	if geojson == "" {
		return false
	}
	var raw map[string]any
	if err := json.Unmarshal([]byte(geojson), &raw); err != nil {
		return false
	}
	return pointInObject(lat, lng, raw)
}

func pointInObject(lat, lng float64, obj map[string]any) bool {
	t, _ := obj["type"].(string)
	switch t {
	case "Feature":
		if g, ok := obj["geometry"].(map[string]any); ok {
			return pointInObject(lat, lng, g)
		}
	case "FeatureCollection":
		feats, _ := obj["features"].([]any)
		for _, f := range feats {
			if m, ok := f.(map[string]any); ok && pointInObject(lat, lng, m) {
				return true
			}
		}
	case "Polygon":
		return pointInPolygonCoords(lat, lng, obj["coordinates"])
	case "MultiPolygon":
		mp, _ := obj["coordinates"].([]any)
		for _, poly := range mp {
			if pointInPolygonCoords(lat, lng, poly) {
				return true
			}
		}
	case "GeometryCollection":
		geoms, _ := obj["geometries"].([]any)
		for _, g := range geoms {
			if m, ok := g.(map[string]any); ok && pointInObject(lat, lng, m) {
				return true
			}
		}
	}
	return false
}

// Polygon coordinates: [ outerRing, hole1, ... ] where ring = [[lng,lat], ...]
// When iterating MultiPolygon, each element is already a polygon coordinate array.
func pointInPolygonCoords(lat, lng float64, coords any) bool {
	rings, ok := coords.([]any)
	if !ok || len(rings) == 0 {
		return false
	}
	// Detect if this is a ring ([[lng,lat],...]) vs polygon ([ring,...])
	if isRing(rings) {
		return rayCast(lat, lng, rings)
	}
	outer, ok := rings[0].([]any)
	if !ok {
		return false
	}
	if !rayCast(lat, lng, outer) {
		return false
	}
	for i := 1; i < len(rings); i++ {
		hole, ok := rings[i].([]any)
		if ok && rayCast(lat, lng, hole) {
			return false
		}
	}
	return true
}

func isRing(arr []any) bool {
	if len(arr) == 0 {
		return false
	}
	first, ok := arr[0].([]any)
	if !ok || len(first) < 2 {
		return false
	}
	_, ok = toFloat(first[0])
	return ok
}

func rayCast(lat, lng float64, ring []any) bool {
	n := len(ring)
	if n < 3 {
		return false
	}
	inside := false
	j := n - 1
	for i := 0; i < n; i++ {
		xi, yi, ok1 := pairXY(ring[i])
		xj, yj, ok2 := pairXY(ring[j])
		if ok1 && ok2 && (yi > lat) != (yj > lat) {
			den := yj - yi
			if den != 0 {
				xIntersect := (xj-xi)*(lat-yi)/den + xi
				if lng < xIntersect {
					inside = !inside
				}
			}
		}
		j = i
	}
	return inside
}

func pairXY(v any) (x, y float64, ok bool) {
	arr, ok := v.([]any)
	if !ok || len(arr) < 2 {
		return 0, 0, false
	}
	x, ok1 := toFloat(arr[0])
	y, ok2 := toFloat(arr[1])
	return x, y, ok1 && ok2
}

func toFloat(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	default:
		return 0, false
	}
}

// ApproxAreaGeoJSON returns absolute planar area in deg² (good enough to compare
// overlapping zones — smaller area wins for enclaves). Holes are subtracted.
func ApproxAreaGeoJSON(geojson string) float64 {
	if geojson == "" {
		return 0
	}
	var raw map[string]any
	if err := json.Unmarshal([]byte(geojson), &raw); err != nil {
		return 0
	}
	return math.Abs(areaObject(raw))
}

func areaObject(obj map[string]any) float64 {
	t, _ := obj["type"].(string)
	switch t {
	case "Feature":
		if g, ok := obj["geometry"].(map[string]any); ok {
			return areaObject(g)
		}
	case "FeatureCollection":
		var sum float64
		feats, _ := obj["features"].([]any)
		for _, f := range feats {
			if m, ok := f.(map[string]any); ok {
				sum += areaObject(m)
			}
		}
		return sum
	case "Polygon":
		return areaPolygonCoords(obj["coordinates"])
	case "MultiPolygon":
		var sum float64
		mp, _ := obj["coordinates"].([]any)
		for _, poly := range mp {
			sum += areaPolygonCoords(poly)
		}
		return sum
	}
	return 0
}

func areaPolygonCoords(coords any) float64 {
	rings, ok := coords.([]any)
	if !ok || len(rings) == 0 {
		return 0
	}
	if isRing(rings) {
		return ringArea(rings)
	}
	outer, ok := rings[0].([]any)
	if !ok {
		return 0
	}
	a := math.Abs(ringArea(outer))
	for i := 1; i < len(rings); i++ {
		if hole, ok := rings[i].([]any); ok {
			a -= math.Abs(ringArea(hole))
		}
	}
	if a < 0 {
		return 0
	}
	return a
}

// Shoelace on [lng,lat] ring.
func ringArea(ring []any) float64 {
	n := len(ring)
	if n < 3 {
		return 0
	}
	var sum float64
	for i := 0; i < n; i++ {
		x1, y1, ok1 := pairXY(ring[i])
		x2, y2, ok2 := pairXY(ring[(i+1)%n])
		if !ok1 || !ok2 {
			continue
		}
		sum += x1*y2 - x2*y1
	}
	return sum / 2
}
