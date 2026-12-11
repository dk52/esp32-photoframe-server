package service

import (
	"bytes"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aitjcize/esp32-photoframe-server/backend/internal/imagesource"
	"github.com/aitjcize/esp32-photoframe-server/backend/internal/model"
	"github.com/aitjcize/esp32-photoframe-server/backend/pkg/weather"
)

func TestFormatPhotoLocation(t *testing.T) {
	for _, tc := range []struct {
		city, state, country, want string
	}{
		{"Chania", "Crete", "Greece", "Chania, Greece"},
		{"", "Crete", "Greece", "Crete, Greece"},
		{"", "", "Greece", "Greece"},
		{"Chania", "Crete", "", "Chania"},
		{"Monaco", "", "Monaco", "Monaco"},
		{"  Chania ", "", " Greece ", "Chania, Greece"},
		{"", "", "", ""},
	} {
		assert.Equal(t, tc.want, formatPhotoLocation(tc.city, tc.state, tc.country),
			"city=%q state=%q country=%q", tc.city, tc.state, tc.country)
	}
}

// A sync stores the place of new photos, and brings the place of photos
// synced before (or since geotagged upstream) up to date.
func TestSyncAlbumSourceStoresAndRefreshesThePhotoLocation(t *testing.T) {
	db := setupAlbumDB(t)
	mkAlbum(t, db, "trip")

	location := func(ext string) string {
		var img model.Image
		require.NoError(t, db.Where("external_id = ?", ext).First(&img).Error)
		return img.PhotoLocation
	}

	src := &fakeAlbumSource{assets: map[string][]RemoteAsset{
		"trip": {
			{ExternalID: "beach", Width: 100, Height: 50, PhotoLocation: "Chania, Greece"},
			{ExternalID: "nogps", Width: 100, Height: 50},
		},
	}}
	_, err := SyncAlbumSource(db, src)
	require.NoError(t, err)
	assert.Equal(t, "Chania, Greece", location("beach"))
	assert.Equal(t, "", location("nogps"))

	src.assets["trip"] = []RemoteAsset{
		{ExternalID: "beach", Width: 100, Height: 50, PhotoLocation: "Chania, Greece"},
		{ExternalID: "nogps", Width: 100, Height: 50, PhotoLocation: "Rethymno, Greece"},
	}
	newCount, err := SyncAlbumSource(db, src)
	require.NoError(t, err)
	assert.Zero(t, newCount, "no photo is new")
	assert.Equal(t, "Rethymno, Greece", location("nogps"), "a place added upstream is picked up")
	assert.Equal(t, "Chania, Greece", location("beach"))
}

// The served photo's place reaches the handler only for frames that show it.
func TestRunDBPhotoFlowReturnsThePhotoLocationWhenShown(t *testing.T) {
	db := setupAlbumDB(t)
	img := mkOrientedImage(t, db, "beach", "landscape")
	require.NoError(t, db.Model(&img).Update("photo_location", "Chania, Greece").Error)

	for _, show := range []bool{false, true} {
		req := &imagesource.Request{
			Orientation: "landscape", Width: 800, Height: 480,
			Device: &model.Device{ShowPhotoLocation: show},
		}
		resp, err := RunDBPhotoFlow(req, db, dbPicker(db), stubLoader)
		require.NoError(t, err)
		want := ""
		if show {
			want = "Chania, Greece"
		}
		assert.Equal(t, want, resp.PhotoLocation, "show=%v", show)
		assert.Nil(t, resp.PhotoTakenAt, "the photo date stays off with show=%v", show)
	}
}

// Every layout shows the photo's place on its own, and nothing (not even an
// empty overlay strip) when it is the only option and the place is unknown.
func TestEveryLayoutShowsThePhotoLocation(t *testing.T) {
	s, err := NewRendererService()
	require.NoError(t, err)
	const place = "Chania, Greece"
	for _, layout := range []string{"photo_info", "photo_overlay", "side_panel", ""} {
		for _, showWeather := range []bool{false, true} {
			data := templateData{
				Layout: layout, Width: 800, Height: 480, BaseUnit: 4.8, PhotoRatio: 0.8,
				ShowPhotoLocation: true, PhotoLocation: place,
				ShowWeather: showWeather,
			}
			if showWeather {
				data.Weather = &weather.CurrentWeather{Temperature: 21.5, Humidity: 40}
			}
			var buf bytes.Buffer
			require.NoError(t, s.tmpl.Execute(&buf, data), "layout %q", layout)
			html := buf.String()
			assert.Contains(t, html, place, "layout %q weather=%v", layout, showWeather)
			assert.Contains(t, html, "location_on", "layout %q weather=%v", layout, showWeather)
		}

		var buf bytes.Buffer
		require.NoError(t, s.tmpl.Execute(&buf, templateData{
			Layout: layout, Width: 800, Height: 480, BaseUnit: 4.8, PhotoRatio: 0.8,
			PhotoLocation: place,
		}))
		assert.False(t, strings.Contains(buf.String(), place), "layout %q: place shown though turned off", layout)
	}
}

// A sync stores the GPS position of new photos, and brings the position of
// photos synced before (or since geotagged upstream) up to date.
func TestSyncAlbumSourceStoresAndRefreshesThePhotoPosition(t *testing.T) {
	db := setupAlbumDB(t)
	mkAlbum(t, db, "trip")
	f := func(v float64) *float64 { return &v }

	position := func(ext string) (*float64, *float64) {
		var img model.Image
		require.NoError(t, db.Where("external_id = ?", ext).First(&img).Error)
		return img.PhotoLatitude, img.PhotoLongitude
	}

	src := &fakeAlbumSource{assets: map[string][]RemoteAsset{
		"trip": {
			{ExternalID: "beach", Width: 100, Height: 50, PhotoLatitude: f(35.5138), PhotoLongitude: f(24.018)},
			{ExternalID: "nogps", Width: 100, Height: 50},
		},
	}}
	_, err := SyncAlbumSource(db, src)
	require.NoError(t, err)
	lat, lon := position("beach")
	require.NotNil(t, lat)
	require.NotNil(t, lon)
	assert.Equal(t, 35.5138, *lat)
	assert.Equal(t, 24.018, *lon)
	lat, lon = position("nogps")
	assert.Nil(t, lat)
	assert.Nil(t, lon)

	src.assets["trip"] = []RemoteAsset{
		{ExternalID: "beach", Width: 100, Height: 50},
		{ExternalID: "nogps", Width: 100, Height: 50, PhotoLatitude: f(35.3667), PhotoLongitude: f(24.4833)},
	}
	newCount, err := SyncAlbumSource(db, src)
	require.NoError(t, err)
	assert.Zero(t, newCount, "no photo is new")
	lat, lon = position("nogps")
	require.NotNil(t, lat, "a position added upstream is picked up")
	assert.Equal(t, 35.3667, *lat)
	assert.Equal(t, 24.4833, *lon)
	lat, lon = position("beach")
	assert.Nil(t, lat, "a position removed upstream is cleared")
	assert.Nil(t, lon)
}

func TestPlaceChanges(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	stored := model.Image{PhotoLocation: "Chania, Greece", PhotoLatitude: f(35.5138), PhotoLongitude: f(24.018)}

	assert.Empty(t, placeChanges(stored, RemoteAsset{
		PhotoLocation: "Chania, Greece", PhotoLatitude: f(35.5138), PhotoLongitude: f(24.018),
	}), "the same place")
	assert.Equal(t, map[string]interface{}{"photo_location": "Rethymno, Greece"}, placeChanges(stored, RemoteAsset{
		PhotoLocation: "Rethymno, Greece", PhotoLatitude: f(35.5138), PhotoLongitude: f(24.018),
	}), "only the name changed")

	moved := placeChanges(stored, RemoteAsset{
		PhotoLocation: "Chania, Greece", PhotoLatitude: f(35.5138), PhotoLongitude: f(24.1),
	})
	require.Len(t, moved, 2, "a moved position updates both coordinates")
	assert.Equal(t, 35.5138, *moved["photo_latitude"].(*float64))
	assert.Equal(t, 24.1, *moved["photo_longitude"].(*float64))

	cleared := placeChanges(stored, RemoteAsset{PhotoLocation: "Chania, Greece"})
	require.Len(t, cleared, 2)
	assert.Nil(t, cleared["photo_latitude"].(*float64), "a removed position is cleared")
	assert.Nil(t, cleared["photo_longitude"].(*float64))

	assert.Empty(t, placeChanges(model.Image{}, RemoteAsset{}), "nothing known on either side")
}

// The served photo's position reaches the handler only for frames that
// show the location QR code.
func TestRunDBPhotoFlowReturnsThePhotoPositionWhenTheQRCodeIsShown(t *testing.T) {
	db := setupAlbumDB(t)
	img := mkOrientedImage(t, db, "beach", "landscape")
	require.NoError(t, db.Model(&img).Updates(map[string]interface{}{
		"photo_location": "Chania, Greece", "photo_latitude": 35.5138, "photo_longitude": 24.018,
	}).Error)

	for _, show := range []bool{false, true} {
		req := &imagesource.Request{
			Orientation: "landscape", Width: 800, Height: 480,
			Device: &model.Device{ShowLocationQR: show},
		}
		resp, err := RunDBPhotoFlow(req, db, dbPicker(db), stubLoader)
		require.NoError(t, err)
		if show {
			require.NotNil(t, resp.PhotoLatitude)
			require.NotNil(t, resp.PhotoLongitude)
			assert.Equal(t, 35.5138, *resp.PhotoLatitude)
			assert.Equal(t, 24.018, *resp.PhotoLongitude)
		} else {
			assert.Nil(t, resp.PhotoLatitude)
			assert.Nil(t, resp.PhotoLongitude)
		}
		assert.Empty(t, resp.PhotoLocation, "the place name stays off with show=%v", show)
		assert.Nil(t, resp.PhotoTakenAt, "the photo date stays off with show=%v", show)
	}
}
