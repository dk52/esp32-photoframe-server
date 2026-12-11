package service

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"rsc.io/qr"
)

func TestGeoURI(t *testing.T) {
	for _, tc := range []struct {
		lat, lon float64
		want     string
	}{
		{36.94730, 22.27410, "geo:36.9473,22.2741"},
		{-33.868820, 151.209296, "geo:-33.8688,151.2093"},
		{51.5, -0.12, "geo:51.5000,-0.1200"},
		{-0.00001, 0.00004, "geo:0.0000,0.0000"},
		{-89.99999, -179.99999, "geo:-90.0000,-180.0000"},
	} {
		assert.Equal(t, tc.want, geoURI(tc.lat, tc.lon), "lat=%v lon=%v", tc.lat, tc.lon)
	}
}

func TestValidPhotoPosition(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	for _, tc := range []struct {
		name     string
		lat, lon *float64
		want     bool
	}{
		{"known", f(36.9473), f(22.2741), true},
		{"on the equator", f(0), f(22.2741), true},
		{"on the prime meridian", f(51.48), f(0), true},
		{"edges of the range", f(-90), f(180), true},
		{"no latitude", nil, f(22.2741), false},
		{"no longitude", f(36.9473), nil, false},
		{"neither", nil, nil, false},
		{"0,0 is a broken fix", f(0), f(0), false},
		{"latitude out of range", f(90.1), f(10), false},
		{"longitude out of range", f(10), f(-180.1), false},
		{"not a number", f(math.NaN()), f(10), false},
	} {
		assert.Equal(t, tc.want, validPhotoPosition(tc.lat, tc.lon), tc.name)
	}
}

// The code is pure black and white, 2 pixels per module, with a white quiet
// zone of 2 modules inside a 1-pixel dark outline, and holds the geo: URI.
func TestLocationQRImageIsPixelExact(t *testing.T) {
	for _, pos := range [][2]float64{
		{36.9473, 22.2741},
		{-89.9999, -179.9999}, // the longest URI there is
	} {
		t.Run(fmt.Sprintf("%v", pos), func(t *testing.T) {
			img, err := locationQRImage(pos[0], pos[1])
			require.NoError(t, err)

			code, err := qr.Encode(geoURI(pos[0], pos[1]), qr.M)
			require.NoError(t, err)
			require.Equal(t, 25, code.Size, "every position fits a version 2 code")

			const inset = locationQROutlinePx + locationQRQuietZone*locationQRModulePx
			side := 2*inset + code.Size*locationQRModulePx
			require.Equal(t, 60, side)
			require.Equal(t, image.Rect(0, 0, side, side), img.Bounds())

			for y := 0; y < side; y++ {
				for x := 0; x < side; x++ {
					got := img.GrayAt(x, y).Y
					var want uint8 = 0xFF
					switch {
					case x < locationQROutlinePx || y < locationQROutlinePx ||
						x >= side-locationQROutlinePx || y >= side-locationQROutlinePx:
						want = 0 // outline
					case x < inset || y < inset || x >= side-inset || y >= side-inset:
						want = 0xFF // quiet zone
					case code.Black((x-inset)/locationQRModulePx, (y-inset)/locationQRModulePx):
						want = 0
					}
					if got != want {
						t.Fatalf("pixel (%d,%d) = %d, want %d", x, y, got, want)
					}
				}
			}
		})
	}
}

// The code lands in the bottom-right corner, the margin away from both edges,
// and nothing else of the image changes.
func TestDrawLocationQR(t *testing.T) {
	const w, h = 800, 480
	photo := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(photo, photo.Bounds(), image.NewUniform(color.RGBA{R: 30, G: 120, B: 200, A: 255}), image.Point{}, draw.Src)
	code, err := locationQRImage(36.9473, 22.2741)
	require.NoError(t, err)
	side := code.Bounds().Dx()

	out := drawLocationQR(photo, code)
	require.Equal(t, photo.Bounds(), out.Bounds())

	at := image.Pt(w-locationQRMarginPx-side, h-locationQRMarginPx-side)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			got := out.RGBAAt(x, y)
			want := photo.RGBAAt(x, y)
			if p := image.Pt(x, y); p.In(image.Rectangle{Min: at, Max: at.Add(image.Pt(side, side))}) {
				g := code.GrayAt(x-at.X, y-at.Y).Y
				want = color.RGBA{R: g, G: g, B: g, A: 255}
			}
			if got != want {
				t.Fatalf("pixel (%d,%d) = %v, want %v", x, y, got, want)
			}
		}
	}
	assert.Equal(t, color.RGBA{R: 30, G: 120, B: 200, A: 255}, photo.RGBAAt(w-1, h-1), "the input is left as it was")
}

func TestLocationQRReserve(t *testing.T) {
	assert.Equal(t, 72, locationQRReserve(60), "the code plus the margin on both sides")
}

// Every layout keeps the corner free for the code: overlays and bottom strips
// end left of it, side panels above it. Without a code, nothing changes.
func TestEveryLayoutKeepsTheLocationQRCornerFree(t *testing.T) {
	s, err := NewRendererService()
	require.NoError(t, err)
	for _, layout := range []string{"photo_info", "photo_overlay", "side_panel", ""} {
		for _, size := range [][2]int{{800, 480}, {480, 800}} {
			data := templateData{
				Layout: layout, Width: size[0], Height: size[1], BaseUnit: 4.8, PhotoRatio: 0.8,
				IsPortrait: size[1] > size[0], ShowPhotoLocation: true, PhotoLocation: "Chania, Greece",
				LocationQRReserve: 72,
			}
			var buf bytes.Buffer
			require.NoError(t, s.tmpl.Execute(&buf, data), "layout %q", layout)
			html := buf.String()
			assert.Contains(t, html, "padding-right: 72px;", "layout %q %v", layout, size)
			assert.Contains(t, html, "padding-bottom: 72px;", "layout %q %v", layout, size)

			data.LocationQRReserve = 0
			buf.Reset()
			require.NoError(t, s.tmpl.Execute(&buf, data))
			assert.False(t, strings.Contains(buf.String(), "padding-right: 72px") ||
				strings.Contains(buf.String(), "padding-bottom: 72px"), "layout %q %v: room kept without a code", layout, size)
		}
	}
}

// A photo without a location gets neither the place line nor the QR code;
// each shows only when its setting is on and the photo has what it needs.
func TestNoLocationShowsNoPlaceLineAndNoQRCode(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	for _, tc := range []struct {
		name               string
		opts               RenderOptions
		wantLine, wantCode bool
	}{
		{"no location at all",
			RenderOptions{ShowPhotoLocation: true, ShowLocationQR: true}, false, false},
		{"blank place name",
			RenderOptions{ShowPhotoLocation: true, ShowLocationQR: true, PhotoLocation: "  "}, false, false},
		{"position without a place name",
			RenderOptions{ShowPhotoLocation: true, ShowLocationQR: true, PhotoLatitude: f(35.5), PhotoLongitude: f(24)}, false, true},
		{"place name without a position",
			RenderOptions{ShowPhotoLocation: true, ShowLocationQR: true, PhotoLocation: "Chania, Greece"}, true, false},
		{"broken 0,0 position",
			RenderOptions{ShowLocationQR: true, PhotoLatitude: f(0), PhotoLongitude: f(0)}, false, false},
		{"both known, both on",
			RenderOptions{ShowPhotoLocation: true, ShowLocationQR: true, PhotoLocation: "Chania, Greece",
				PhotoLatitude: f(35.5), PhotoLongitude: f(24)}, true, true},
		{"both known, both off",
			RenderOptions{PhotoLocation: "Chania, Greece", PhotoLatitude: f(35.5), PhotoLongitude: f(24)}, false, false},
	} {
		place, line := photoLocationFor(tc.opts)
		assert.Equal(t, tc.wantLine, line, "%s: place line", tc.name)
		if line {
			assert.Equal(t, "Chania, Greece", place, tc.name)
		}
		assert.Equal(t, tc.wantCode, locationQRFor(tc.opts) != nil, "%s: QR code", tc.name)
	}
}

// Without a place line the overlay draws no empty location row.
func TestNoPlaceLineInTheLayoutWithoutALocation(t *testing.T) {
	s, err := NewRendererService()
	require.NoError(t, err)
	for _, layout := range []string{"photo_info", "photo_overlay", "side_panel", ""} {
		var buf bytes.Buffer
		require.NoError(t, s.tmpl.Execute(&buf, templateData{
			Layout: layout, Width: 800, Height: 480, BaseUnit: 4.8, PhotoRatio: 0.8,
			ShowPhotoDate: true, PhotoDateStr: "Jul 12, 2025",
		}))
		assert.NotContains(t, buf.String(), `class="photo-location"`, "layout %q", layout)
		assert.NotContains(t, buf.String(), "location_on", "layout %q", layout)
	}
}
