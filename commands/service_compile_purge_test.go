// This file is part of arduino-cli.
//
// Copyright 2026 ARDUINO SA (http://www.arduino.cc/)
//
// This software is released under the GNU General Public License version 3,
// which covers the main part of arduino-cli.
// The terms of this license can be found at:
// https://www.gnu.org/licenses/gpl-3.0.en.html
//
// You can be released from the requirements of the above licenses by purchasing
// a commercial license. Buying such a license is mandatory if you want to
// modify or otherwise use the software for commercial activities involving the
// Arduino software without disclosing the source code of your own applications.
// To purchase a commercial license, send an email to license@arduino.cc.

package commands

import (
	"testing"
	"time"

	"github.com/arduino/arduino-cli/internal/inventory"
	paths "github.com/arduino/go-paths-helper"
	"github.com/stretchr/testify/require"
)

const purgeCounterKey = "build_cache.compilation_count_since_last_purge"

// makeStaleCacheEntry creates a cache entry dir with a backdated .last-used file.
func makeStaleCacheEntry(t *testing.T, dir *paths.Path, lastUsed time.Time) {
	t.Helper()
	require.NoError(t, dir.MkdirAll())
	lastUsedFile := dir.Join(".last-used")
	require.NoError(t, lastUsedFile.WriteFile([]byte{}))
	require.NoError(t, lastUsedFile.Chtimes(time.Now(), lastUsed))
}

// TestMaybePurgeBuildCachePurgesResolvedCachePath is a regression test for
// https://github.com/arduino/arduino-cli/issues/3330: the purge must target the
// resolved build cache path (cores + sketches subdirs), not the legacy temp dir.
func TestMaybePurgeBuildCachePurgesResolvedCachePath(t *testing.T) {
	ttl := time.Minute

	buildCachePath := paths.New(t.TempDir())
	staleTime := time.Now().Add(-ttl - time.Hour)
	freshTime := time.Now().Add(-ttl + time.Minute)

	oldCore := buildCachePath.Join("cores", "old-core")
	oldSketch := buildCachePath.Join("sketches", "old-sketch")
	freshSketch := buildCachePath.Join("sketches", "fresh-sketch")
	makeStaleCacheEntry(t, oldCore, staleTime)
	makeStaleCacheEntry(t, oldSketch, staleTime)
	makeStaleCacheEntry(t, freshSketch, freshTime)

	// Drive the inventory counter to the purge threshold.
	prevCounter := inventory.Store.GetUint(purgeCounterKey)
	const compilationsBeforePurge = 3
	inventory.Store.Set(purgeCounterKey, compilationsBeforePurge-1)
	t.Cleanup(func() { inventory.Store.Set(purgeCounterKey, prevCounter) })

	maybePurgeBuildCache(buildCachePath, compilationsBeforePurge, ttl)

	require.False(t, oldCore.Exist(), "stale core cache should have been purged")
	require.False(t, oldSketch.Exist(), "stale sketch cache should have been purged")
	require.True(t, freshSketch.Exist(), "fresh sketch cache should have been kept")
	require.Equal(t, uint(0), inventory.Store.GetUint(purgeCounterKey), "counter should reset after purge")
}

// TestMaybePurgeBuildCacheBelowThreshold ensures no purge happens (and the
// counter increments) when the compilation count is below the threshold.
func TestMaybePurgeBuildCacheBelowThreshold(t *testing.T) {
	ttl := time.Minute

	buildCachePath := paths.New(t.TempDir())
	oldSketch := buildCachePath.Join("sketches", "old-sketch")
	makeStaleCacheEntry(t, oldSketch, time.Now().Add(-ttl-time.Hour))

	prevCounter := inventory.Store.GetUint(purgeCounterKey)
	const compilationsBeforePurge = 10
	inventory.Store.Set(purgeCounterKey, 1)
	t.Cleanup(func() { inventory.Store.Set(purgeCounterKey, prevCounter) })

	maybePurgeBuildCache(buildCachePath, compilationsBeforePurge, ttl)

	require.True(t, oldSketch.Exist(), "stale cache should be kept below the purge threshold")
	require.Equal(t, uint(2), inventory.Store.GetUint(purgeCounterKey), "counter should increment without purging")
}
