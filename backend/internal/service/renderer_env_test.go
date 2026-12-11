package service

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
)

// Chrome keeps a writable HOME as it is, and gets the fallback for a HOME it
// cannot write to or none at all (the server running as a user without a
// home, such as TrueNAS's apps user).
func TestChromeEnvGivesChromeAWritableHome(t *testing.T) {
	writable := func(dir string) bool { return dir == "/home/frame" }

	for _, tc := range []struct {
		name    string
		environ []string
		want    []string
	}{
		{
			"writable home is kept",
			[]string{"PATH=/usr/bin", "HOME=/home/frame", "TZ=Europe/Vienna"},
			[]string{"PATH=/usr/bin", "HOME=/home/frame", "TZ=Europe/Vienna"},
		},
		{
			"unwritable home is replaced",
			[]string{"PATH=/usr/bin", "HOME=/", "TZ=Europe/Vienna"},
			[]string{"PATH=/usr/bin", "TZ=Europe/Vienna", "HOME=/tmp"},
		},
		{
			"missing home is added",
			[]string{"PATH=/usr/bin"},
			[]string{"PATH=/usr/bin", "HOME=/tmp"},
		},
		{
			"empty home is replaced",
			[]string{"HOME=", "PATH=/usr/bin"},
			[]string{"PATH=/usr/bin", "HOME=/tmp"},
		},
		{
			"the last of several HOME entries counts, and all go",
			[]string{"HOME=/home/frame", "HOME=/", "PATH=/usr/bin"},
			[]string{"PATH=/usr/bin", "HOME=/tmp"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, chromeEnv(tc.environ, writable, "/tmp"))
		})
	}
}

func TestDirWritable(t *testing.T) {
	dir := t.TempDir()
	assert.True(t, dirWritable(dir))
	assert.False(t, dirWritable(filepath.Join(dir, "missing")))

	matches, err := filepath.Glob(filepath.Join(dir, "*"))
	assert.NoError(t, err)
	assert.Empty(t, matches, "the probe file is removed")
}
