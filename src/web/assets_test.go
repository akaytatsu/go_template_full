package web

import (
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStaticVersion(t *testing.T) {
	version, err := StaticVersion()
	require.NoError(t, err)

	assert.Regexp(t, `^[0-9a-f]{16}$`, version)

	again, err := StaticVersion()
	require.NoError(t, err)
	assert.Equal(t, version, again)
}

func TestComputeStaticVersion(t *testing.T) {
	base := fstest.MapFS{
		"css/app.css":      &fstest.MapFile{Data: []byte("body{}")},
		"fonts/font.woff2": &fstest.MapFile{Data: []byte("wOF2data")},
	}

	version, err := computeStaticVersion(base)
	require.NoError(t, err)
	assert.Len(t, version, staticVersionLength)
	assert.Regexp(t, `^[0-9a-f]+$`, version)

	again, err := computeStaticVersion(base)
	require.NoError(t, err)
	assert.Equal(t, version, again)

	changed := fstest.MapFS{
		"css/app.css":      &fstest.MapFile{Data: []byte("body{color:red}")},
		"fonts/font.woff2": &fstest.MapFile{Data: []byte("wOF2data")},
	}

	changedVersion, err := computeStaticVersion(changed)
	require.NoError(t, err)
	assert.NotEqual(t, version, changedVersion)

	renamed := fstest.MapFS{
		"css/other.css":    &fstest.MapFile{Data: []byte("body{}")},
		"fonts/font.woff2": &fstest.MapFile{Data: []byte("wOF2data")},
	}

	renamedVersion, err := computeStaticVersion(renamed)
	require.NoError(t, err)
	assert.NotEqual(t, version, renamedVersion)

	extra := fstest.MapFS{
		"css/app.css":      &fstest.MapFile{Data: []byte("body{}")},
		"css/extra.txt":    &fstest.MapFile{Data: []byte("licença")},
		"fonts/font.woff2": &fstest.MapFile{Data: []byte("wOF2data")},
	}

	extraVersion, err := computeStaticVersion(extra)
	require.NoError(t, err)
	assert.NotEqual(t, version, extraVersion)
}

func TestAssetFunc(t *testing.T) {
	asset := assetFunc("abc123")

	assert.Equal(t, "/static/abc123/css/app.css", asset("css/app.css"))
	assert.Equal(t, "/static/abc123/css/app.css", asset("/css/app.css"))
	assert.Equal(t, "#", asset("."))
	assert.Equal(t, "#", asset("../etc/passwd"))
	assert.Equal(t, "#", asset(""))
	assert.Equal(t, "#", asset("//evil.example/app.css"))
}
