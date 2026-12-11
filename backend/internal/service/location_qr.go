package service

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"log"
	"math"
	"strings"

	"rsc.io/qr"
)

// The location QR code is a small QR code in the bottom-right corner of the
// overlay that opens where the photo was taken in a maps app. It is drawn into
// the rendered image pixel by pixel, after the browser has rendered the
// layout, so every pixel is pure black or pure white: colors the panel shows
// as they are, which dithering leaves in place. Text, drawn by the browser
// with smoothed edges, has no such guarantee.
const (
	// locationQRModulePx is the size of a QR module in panel pixels: 0.4 mm
	// on a 7.3" 800x480 panel, small but still read reliably by a phone.
	locationQRModulePx = 2
	// locationQRQuietZone is the white margin around the code, in modules.
	// The standard asks for 4; 2 is enough for phone cameras when the margin
	// is pure white, and keeps the code small.
	locationQRQuietZone = 2
	// locationQROutlinePx is a dark line around the white margin that sets
	// the code apart from light photos (sky, beaches).
	locationQROutlinePx = 1
	// locationQRMarginPx is the gap between the outline and the screen edge.
	locationQRMarginPx = 6
)

// geoURI is the geo: URI (RFC 5870) of a position, with 4 decimals (about
// 10 m), which keeps every position within a version 2 (25x25) code.
func geoURI(lat, lon float64) string {
	return fmt.Sprintf("geo:%s,%s", geoCoordinate(lat), geoCoordinate(lon))
}

// geoCoordinate formats one coordinate with 4 decimals, without a sign on
// zero ("-0.0000" for a value just below zero).
func geoCoordinate(v float64) string {
	s := fmt.Sprintf("%.4f", v)
	if s == "-0.0000" {
		return "0.0000"
	}
	return s
}

// validPhotoPosition reports whether lat and lon are a known position worth
// a QR code: both set, in range, and not 0,0 (which sources report for
// photos with a broken GPS fix rather than for the Gulf of Guinea).
func validPhotoPosition(lat, lon *float64) bool {
	if lat == nil || lon == nil {
		return false
	}
	la, lo := *lat, *lon
	if math.IsNaN(la) || math.IsNaN(lo) || la < -90 || la > 90 || lo < -180 || lo > 180 {
		return false
	}
	return la != 0 || lo != 0
}

// locationQRImage draws the QR code of geoURI(lat, lon): black modules of
// locationQRModulePx pixels on a white margin of locationQRQuietZone modules,
// inside a dark outline of locationQROutlinePx. Every pixel is pure black or
// pure white.
func locationQRImage(lat, lon float64) (*image.Gray, error) {
	code, err := qr.Encode(geoURI(lat, lon), qr.M)
	if err != nil {
		return nil, fmt.Errorf("location QR code: %w", err)
	}
	inset := locationQROutlinePx + locationQRQuietZone*locationQRModulePx
	side := 2*inset + code.Size*locationQRModulePx

	img := image.NewGray(image.Rect(0, 0, side, side))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.Gray{Y: 0xFF}), image.Point{}, draw.Src)
	black := image.NewUniform(color.Gray{Y: 0})
	// Outline: the outermost locationQROutlinePx pixels on every side.
	for _, r := range []image.Rectangle{
		image.Rect(0, 0, side, locationQROutlinePx),
		image.Rect(0, side-locationQROutlinePx, side, side),
		image.Rect(0, 0, locationQROutlinePx, side),
		image.Rect(side-locationQROutlinePx, 0, side, side),
	} {
		draw.Draw(img, r, black, image.Point{}, draw.Src)
	}
	for y := 0; y < code.Size; y++ {
		for x := 0; x < code.Size; x++ {
			if !code.Black(x, y) {
				continue
			}
			px, py := inset+x*locationQRModulePx, inset+y*locationQRModulePx
			draw.Draw(img, image.Rect(px, py, px+locationQRModulePx, py+locationQRModulePx), black, image.Point{}, draw.Src)
		}
	}
	return img, nil
}

// photoLocationFor returns the place line to show and whether to show it:
// only when the frame shows it and the photo has a place, so a photo
// without one gets no empty line.
func photoLocationFor(opts RenderOptions) (string, bool) {
	place := strings.TrimSpace(opts.PhotoLocation)
	return place, opts.ShowPhotoLocation && place != ""
}

// locationQRFor returns the location QR code to draw, or nil: when the frame
// does not show it, or the photo has no known position.
func locationQRFor(opts RenderOptions) *image.Gray {
	if !opts.ShowLocationQR || !validPhotoPosition(opts.PhotoLatitude, opts.PhotoLongitude) {
		return nil
	}
	code, err := locationQRImage(*opts.PhotoLatitude, *opts.PhotoLongitude)
	if err != nil {
		log.Printf("Renderer: %v", err)
		return nil
	}
	return code
}

// locationQRReserve is the room, in pixels from the bottom and right edges,
// that the layout keeps free for a location QR code of the given side.
func locationQRReserve(side int) int {
	return side + 2*locationQRMarginPx
}

// drawLocationQR returns dst with the QR code drawn into its bottom-right
// corner, locationQRMarginPx from the edges.
func drawLocationQR(dst image.Image, code *image.Gray) *image.RGBA {
	b := dst.Bounds()
	out := image.NewRGBA(b)
	draw.Draw(out, b, dst, b.Min, draw.Src)
	side := code.Bounds().Dx()
	at := image.Pt(b.Max.X-locationQRMarginPx-side, b.Max.Y-locationQRMarginPx-side)
	draw.Draw(out, image.Rectangle{Min: at, Max: at.Add(image.Pt(side, side))}, code, image.Point{}, draw.Src)
	return out
}
