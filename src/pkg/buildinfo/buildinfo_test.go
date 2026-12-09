package buildinfo

import (
	"runtime/debug"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func vcsInfo(revision, vcsTime string) *debug.BuildInfo {
	return &debug.BuildInfo{
		Settings: []debug.BuildSetting{
			{Key: "vcs.revision", Value: revision},
			{Key: "vcs.time", Value: vcsTime},
		},
	}
}

func TestResolvePrefersInjectedValues(t *testing.T) {
	info := resolve("2edb78b4", "2026-12-09T12:00:00Z", vcsInfo("ffffffffffffffff", "2020-01-01T00:00:00Z"))

	assert.Equal(t, "2edb78b4", info.Version)
	assert.True(t, info.Time.Equal(time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)))
}

func TestResolveFallsBackToVCS(t *testing.T) {
	info := resolve("", "", vcsInfo("2edb78b4001298c7c4f7a91e154a36fa2f92d0b1", "2026-12-09T09:05:09-03:00"))

	assert.Equal(t, "2edb78b4", info.Version)
	assert.True(t, info.Time.Equal(time.Date(2026, 12, 9, 12, 5, 9, 0, time.UTC)))
}

func TestResolveWithoutMetadata(t *testing.T) {
	info := resolve("", "", nil)

	assert.Empty(t, info.Version)
	assert.True(t, info.Time.IsZero())
}

func TestResolveNormalizesBuildTimeToUTC(t *testing.T) {
	info := resolve("abc", "2026-12-09T09:00:00-03:00", nil)

	assert.True(t, info.Time.Equal(time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)))
	assert.Equal(t, time.UTC, info.Time.Location())
}

func TestResolveIgnoresInvalidBuildTime(t *testing.T) {
	info := resolve("abc", "não-é-uma-data", nil)

	assert.Equal(t, "abc", info.Version)
	assert.True(t, info.Time.IsZero())
}

func TestResolveUsesPackageVars(t *testing.T) {
	originalVersion, originalBuildTime := Version, BuildTime

	t.Cleanup(func() {
		Version = originalVersion
		BuildTime = originalBuildTime
	})

	Version = "abcdef12"
	BuildTime = "2026-12-09T12:00:00Z"

	info := Resolve()

	assert.Equal(t, "abcdef12", info.Version)
	assert.True(t, info.Time.Equal(time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)))
}

func TestShortRevision(t *testing.T) {
	cases := []struct {
		name     string
		revision string
		expected string
	}{
		{"revisão completa", "2edb78b4001298c7c4f7a91e154a36fa2f92d0b1", "2edb78b4"},
		{"já curta", "2edb78b4", "2edb78b4"},
		{"tag curta", "v1.2.3", "v1.2.3"},
		{"vazia", "", ""},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			assert.Equal(t, testCase.expected, shortRevision(testCase.revision))
		})
	}
}
