// This file is part of arduino-cli.
//
// Copyright 2020-2022 ARDUINO SA (http://www.arduino.cc/)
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

package sketch

import (
	"testing"

	"github.com/arduino/go-paths-helper"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func TestProjectFileLoading(t *testing.T) {
	{
		sketchProj := paths.New("testdata", "SketchWithProfiles", "sketch.yml")
		proj, err := LoadProjectFile(sketchProj)
		require.NoError(t, err)
		golden, err := sketchProj.ReadFile()
		require.NoError(t, err)
		require.Equal(t, proj.AsYaml(), string(golden))
	}
	{
		sketchProj := paths.New("testdata", "SketchWithDefaultFQBNAndPort", "sketch.yml")
		proj, err := LoadProjectFile(sketchProj)
		require.NoError(t, err)
		golden, err := sketchProj.ReadFile()
		require.NoError(t, err)
		require.Equal(t, proj.AsYaml(), string(golden))
	}
	{
		sketchProj := paths.New("testdata", "profiles", "profile_1.yml")
		proj, err := LoadProjectFile(sketchProj)
		require.NoError(t, err)
		golden, err := sketchProj.ReadFile()
		require.NoError(t, err)
		require.Equal(t, string(golden), proj.AsYaml())
	}
	{
		sketchProj := paths.New("testdata", "profiles", "bad_profile_1.yml")
		_, err := LoadProjectFile(sketchProj)
		require.Error(t, err)
	}
}

func TestProjectFileLibraries(t *testing.T) {
	sketchProj := paths.New("testdata", "profiles", "profile_with_libraries.yml")
	proj, err := LoadProjectFile(sketchProj)
	require.NoError(t, err)
	require.Len(t, proj.Profiles, 1)
	prof := proj.Profiles[0]
	require.Len(t, prof.Libraries, 4)
	require.Equal(t, "FlashStorage@1.2.3", prof.Libraries[0].String())
	require.Equal(t, "@dir:/path/to/system/lib", prof.Libraries[1].String())
	require.Equal(t, "@dir:path/to/sketch/lib", prof.Libraries[2].String())
	require.Equal(t, "DependencyLib@2.3.4 (dep)", prof.Libraries[3].String())
	require.Equal(t, "FlashStorage_1.2.3_e525d7c96b27788f", prof.Libraries[0].InternalUniqueIdentifier())
	require.Panics(t, func() { prof.Libraries[1].InternalUniqueIdentifier() })
	require.Panics(t, func() { prof.Libraries[2].InternalUniqueIdentifier() })
	require.Equal(t, "DependencyLib_2.3.4_ecde631facb47ae5", prof.Libraries[3].InternalUniqueIdentifier())

	orig, err := sketchProj.ReadFile()
	require.NoError(t, err)
	require.Equal(t, string(orig), proj.AsYaml())
}

func TestProjectFileLibraryDirValidation(t *testing.T) {
	parse := func(dir string) (*ProfileLibraryReference, error) {
		var ref ProfileLibraryReference
		data, err := yaml.Marshal(map[string]string{"dir": dir})
		require.NoError(t, err)
		err = yaml.Unmarshal(data, &ref)
		return &ref, err
	}

	for _, dir := range []string{
		"./lib",
		"/path/to/lib",
		"path with spaces/lib",
		"C:\\path\\to\\lib",
		"/home/ççç/lib",
	} {
		ref, err := parse(dir)
		require.NoError(t, err, dir)
		require.Equal(t, dir, ref.InstallDir.String())
	}

	for _, dir := range []string{
		"",
		`./Quoted" -DEXTRA_FLAG -I"`,
		`./Quoted' -DEXTRA_FLAG -I'`,
		"./Quoted\x00lib",
		"./Quoted\nlib",
		"./Quoted\rlib",
		"./Quoted\tlib",
	} {
		_, err := parse(dir)
		require.Error(t, err, "%q", dir)
		require.ErrorContains(t, err, "invalid library reference")
	}
}
