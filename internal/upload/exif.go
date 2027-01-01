package upload

import (
	"bytes"
	"io"

	"github.com/rwcarlsen/goexif/exif"
)

// GPSFromEXIF reads the GPS coordinates embedded in a photo, if any.
//
// A phone picture taken with location enabled carries latitude and longitude
// in its EXIF segment. The function reports ok=false for anything without
// that segment: screenshots, photos with location disabled, PNG, WEBP, and
// files that are not images at all. It never returns an error for a missing
// tag, because "no location" is the normal case, not a failure.
func GPSFromEXIF(raw []byte) (lat, lng float64, ok bool) {
	if len(raw) == 0 {
		return 0, 0, false
	}
	x, err := exif.Decode(bytes.NewReader(raw))
	if err != nil {
		return 0, 0, false
	}
	lat, lng, err = x.LatLong()
	if err != nil {
		return 0, 0, false
	}
	if lat < -90 || lat > 90 || lng < -180 || lng > 180 {
		return 0, 0, false
	}
	return lat, lng, true
}

// GPSFromEXIFReader is GPSFromEXIF for a stream. The reader is consumed.
func GPSFromEXIFReader(r io.Reader) (lat, lng float64, ok bool) {
	raw, err := io.ReadAll(io.LimitReader(r, MaxSize+1))
	if err != nil || len(raw) == 0 || len(raw) > MaxSize {
		return 0, 0, false
	}
	return GPSFromEXIF(raw)
}
