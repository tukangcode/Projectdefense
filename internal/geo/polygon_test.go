package geo_test

import (
	"testing"

	"civil-defense/internal/geo"
)

func TestPointInSeedZone(t *testing.T) {
	gj := `{"type":"Feature","properties":{"name":"Inti"},"geometry":{"type":"Polygon","coordinates":[[[116.95,-0.35],[117.05,-0.35],[117.05,-0.48],[116.95,-0.48],[116.95,-0.35]]]}}`
	if !geo.PointInGeoJSON(-0.40, 117.00, gj) {
		t.Fatal("expected inside inti")
	}
	if geo.PointInGeoJSON(-1.0, 117.00, gj) {
		t.Fatal("expected outside")
	}
}

func TestHoleAndArea(t *testing.T) {
	// outer big square with hole (enclave cut)
	gj := `{"type":"Polygon","coordinates":[
		[[116.9,-0.3],[117.1,-0.3],[117.1,-0.5],[116.9,-0.5],[116.9,-0.3]],
		[[116.97,-0.38],[117.03,-0.38],[117.03,-0.42],[116.97,-0.42],[116.97,-0.38]]
	]}`
	if !geo.PointInGeoJSON(-0.35, 117.00, gj) {
		t.Fatal("expected outside hole but in outer")
	}
	if geo.PointInGeoJSON(-0.40, 117.00, gj) {
		t.Fatal("expected inside hole → not in zone")
	}
	big := `{"type":"Polygon","coordinates":[[[116.9,-0.3],[117.1,-0.3],[117.1,-0.5],[116.9,-0.5],[116.9,-0.3]]]}`
	small := `{"type":"Polygon","coordinates":[[[116.97,-0.38],[117.03,-0.38],[117.03,-0.42],[116.97,-0.42],[116.97,-0.38]]]}`
	if geo.ApproxAreaGeoJSON(small) >= geo.ApproxAreaGeoJSON(big) {
		t.Fatal("small should have smaller area")
	}
}
