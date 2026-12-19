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

package detector

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/arduino/arduino-cli/internal/arduino/builder/logger"
	"github.com/arduino/go-paths-helper"
	"github.com/stretchr/testify/require"
)

func TestCacheLoadMissingFile(t *testing.T) {
	c := newDetectorCache()
	require.NoError(t, c.Load(paths.New(t.TempDir(), "includes.cache")))
	require.Empty(t, c.entries)
}

func TestCacheLoadCorruptFile(t *testing.T) {
	cacheFile := paths.New(t.TempDir(), "includes.cache")
	require.NoError(t, cacheFile.WriteFile([]byte("{not valid json")))

	c := newDetectorCache()
	require.Error(t, c.Load(cacheFile))
}

func TestCacheSaveLoadRoundtrip(t *testing.T) {
	dir := t.TempDir()
	cacheFile := paths.New(dir, "includes.cache")

	c := newDetectorCache()
	c.ExpectAddedIncludePath(paths.New("/some/include/path"))
	c.ExpectMissingIncludeH("SPI.h")
	require.NoError(t, c.Save(cacheFile))

	// The cache must be readable back with the same content...
	loaded := newDetectorCache()
	require.NoError(t, loaded.Load(cacheFile))
	require.Equal(t, c.String(), loaded.String())

	// ...and the atomic write must not leave temp files behind.
	leftovers, err := filepath.Glob(filepath.Join(dir, "*.tmp-*"))
	require.NoError(t, err)
	require.Empty(t, leftovers)
}

func TestWriteFileAtomic(t *testing.T) {
	dir := t.TempDir()

	t.Run("NewFile", func(t *testing.T) {
		target := paths.New(dir, "libraries.cache")
		require.NoError(t, writeFileAtomic(target, []byte(`["a"]`)))
		data, err := target.ReadFile()
		require.NoError(t, err)
		require.Equal(t, `["a"]`, string(data))
	})

	t.Run("OverwriteExisting", func(t *testing.T) {
		target := paths.New(dir, "overwrite.cache")
		require.NoError(t, target.WriteFile([]byte("old")))
		require.NoError(t, writeFileAtomic(target, []byte("new")))
		data, err := target.ReadFile()
		require.NoError(t, err)
		require.Equal(t, "new", string(data))
		// The replacement must be a rename, keeping WriteFile permissions.
		// Compare against a reference file after Chmod since Windows reports
		// writable files as 0666 regardless of the mode passed to Chmod.
		reference := paths.New(dir, "reference.cache")
		require.NoError(t, reference.WriteFile([]byte("ref")))
		require.NoError(t, reference.Chmod(0o644))
		refInfo, err := os.Stat(reference.String())
		require.NoError(t, err)
		info, err := os.Stat(target.String())
		require.NoError(t, err)
		require.Equal(t, refInfo.Mode().Perm(), info.Mode().Perm())
	})

	t.Run("NoTempLitter", func(t *testing.T) {
		leftovers, err := filepath.Glob(filepath.Join(dir, "*.tmp-*"))
		require.NoError(t, err)
		require.Empty(t, leftovers)
	})
}

func newTestDetector(useCachedLibrariesResolution bool) (*SketchLibrariesDetector, *bytes.Buffer, *bytes.Buffer) {
	stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}
	l := NewSketchLibrariesDetector(nil, nil, useCachedLibrariesResolution, false, logger.New(stdout, stderr, logger.VerbosityNormal, "none"), nil)
	return l, stdout, stderr
}

func TestLoadCachedIncludeFolders(t *testing.T) {
	writeCache := func(t *testing.T, content string) *paths.Path {
		p := paths.New(t.TempDir(), "libraries.cache")
		require.NoError(t, p.WriteFile([]byte(content)))
		return p
	}

	t.Run("MissingCache", func(t *testing.T) {
		l, _, _ := newTestDetector(false)
		folders, useCache, err := l.loadCachedIncludeFolders(paths.New(t.TempDir(), "libraries.cache"))
		require.NoError(t, err)
		require.False(t, useCache)
		require.Nil(t, folders)
	})

	t.Run("ValidCacheNormalMode", func(t *testing.T) {
		p := writeCache(t, `["/foo", "/bar"]`)
		l, _, _ := newTestDetector(false)
		folders, useCache, err := l.loadCachedIncludeFolders(p)
		require.NoError(t, err)
		require.False(t, useCache)
		require.Equal(t, []string{"/foo", "/bar"}, folders.AsStrings())
	})

	t.Run("ValidCacheSkipMode", func(t *testing.T) {
		p := writeCache(t, `["/foo"]`)
		l, _, _ := newTestDetector(true)
		folders, useCache, err := l.loadCachedIncludeFolders(p)
		require.NoError(t, err)
		require.True(t, useCache)
		require.Equal(t, []string{"/foo"}, folders.AsStrings())
	})

	t.Run("CorruptCacheNormalModeIsRebuilt", func(t *testing.T) {
		// A truncated cache (e.g. from an interrupted build, see #3368) must
		// not fail the build: warn and proceed with a full discovery.
		p := writeCache(t, "")
		l, _, stderr := newTestDetector(false)
		folders, useCache, err := l.loadCachedIncludeFolders(p)
		require.NoError(t, err)
		require.False(t, useCache)
		require.Nil(t, folders)
		require.Contains(t, stderr.String(), "libraries.cache")
	})

	t.Run("CorruptJSONNormalModeIsRebuilt", func(t *testing.T) {
		p := writeCache(t, "{not valid json")
		l, _, stderr := newTestDetector(false)
		folders, useCache, err := l.loadCachedIncludeFolders(p)
		require.NoError(t, err)
		require.False(t, useCache)
		require.Nil(t, folders)
		require.Contains(t, stderr.String(), "libraries.cache")
	})

	t.Run("CorruptCacheSkipModeIsAnError", func(t *testing.T) {
		// With --skip-libraries-discovery the cache cannot be rebuilt,
		// so a corrupt cache must still fail, with a clear error.
		p := writeCache(t, "")
		l, _, _ := newTestDetector(true)
		_, _, err := l.loadCachedIncludeFolders(p)
		require.Error(t, err)
		require.Contains(t, err.Error(), "libraries.cache")
		require.Contains(t, err.Error(), "--skip-libraries-discovery")
	})
}

func TestLibrariesResolutionCacheAtomicRoundtrip(t *testing.T) {
	// The libraries.cache write path must produce a loadable cache.
	p := paths.New(t.TempDir(), "libraries.cache")
	folders := paths.PathList{paths.New("/foo"), paths.New("/bar")}
	d, err := json.Marshal(folders)
	require.NoError(t, err)
	require.NoError(t, writeFileAtomic(p, d))

	l, _, _ := newTestDetector(false)
	loaded, useCache, err := l.loadCachedIncludeFolders(p)
	require.NoError(t, err)
	require.False(t, useCache)
	require.Equal(t, folders.AsStrings(), loaded.AsStrings())
}
