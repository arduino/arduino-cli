// This file is part of arduino-cli.
//
// Copyright 2025 ARDUINO SA (http://www.arduino.cc/)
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

	"github.com/arduino/arduino-cli/commands/cmderrors"
	"github.com/arduino/arduino-cli/internal/arduino/libraries/librariesindex"
	"github.com/arduino/arduino-cli/internal/arduino/sketch"
	rpc "github.com/arduino/arduino-cli/rpc/cc/arduino/cli/commands/v1"
	paths "github.com/arduino/go-paths-helper"
	"github.com/stretchr/testify/require"
)

func createProfileTestIndex(t *testing.T) *librariesindex.Index {
	t.Helper()
	tmp := paths.New(t.TempDir())
	idxFile := tmp.Join("library_index.json")
	idxJSON := `{
  "libraries": [
    {
      "name": "DepLeaf",
      "version": "1.0.0",
      "author": "test",
      "maintainer": "test",
      "sentence": "leaf",
      "architectures": ["*"],
      "url": "https://example.com/DepLeaf-1.0.0.zip",
      "archiveFileName": "DepLeaf-1.0.0.zip",
      "size": 100,
      "checksum": "SHA-256:00"
    },
    {
      "name": "DepLeaf",
      "version": "2.0.0",
      "author": "test",
      "maintainer": "test",
      "sentence": "leaf v2",
      "architectures": ["*"],
      "url": "https://example.com/DepLeaf-2.0.0.zip",
      "archiveFileName": "DepLeaf-2.0.0.zip",
      "size": 100,
      "checksum": "SHA-256:01"
    },
    {
      "name": "DepMid",
      "version": "1.2.0",
      "author": "test",
      "maintainer": "test",
      "sentence": "mid",
      "architectures": ["*"],
      "url": "https://example.com/DepMid-1.2.0.zip",
      "archiveFileName": "DepMid-1.2.0.zip",
      "size": 100,
      "checksum": "SHA-256:02",
      "dependencies": [
        {"name": "DepLeaf", "version": ">=1.0.0"}
      ]
    },
    {
      "name": "SharedDep",
      "version": "1.5.0",
      "author": "test",
      "maintainer": "test",
      "sentence": "shared",
      "architectures": ["*"],
      "url": "https://example.com/SharedDep-1.5.0.zip",
      "archiveFileName": "SharedDep-1.5.0.zip",
      "size": 100,
      "checksum": "SHA-256:03"
    },
    {
      "name": "OnlyIndexDep",
      "version": "1.0.0",
      "author": "test",
      "maintainer": "test",
      "sentence": "only index",
      "architectures": ["*"],
      "url": "https://example.com/OnlyIndexDep-1.0.0.zip",
      "archiveFileName": "OnlyIndexDep-1.0.0.zip",
      "size": 100,
      "checksum": "SHA-256:04"
    },
    {
      "name": "TopIndexLib",
      "version": "1.0.0",
      "author": "test",
      "maintainer": "test",
      "sentence": "top index",
      "architectures": ["*"],
      "url": "https://example.com/TopIndexLib-1.0.0.zip",
      "archiveFileName": "TopIndexLib-1.0.0.zip",
      "size": 100,
      "checksum": "SHA-256:05",
      "dependencies": [
        {"name": "SharedDep"},
        {"name": "OnlyIndexDep"}
      ]
    }
  ]
}`
	require.NoError(t, idxFile.WriteFile([]byte(idxJSON)))
	li, err := librariesindex.LoadIndex(idxFile)
	require.NoError(t, err)
	return li
}

func createTestSketchWithProfile(t *testing.T) *paths.Path {
	t.Helper()
	skDir := paths.New(t.TempDir()).Join("my_sketch")
	require.NoError(t, skDir.MkdirAll())
	require.NoError(t, skDir.Join("my_sketch.ino").WriteFile([]byte("void setup() {}\nvoid loop() {}\n")))
	yamlContent := `profiles:
  test:
    fqbn: arduino:avr:uno
    platforms:
      - platform: arduino:avr (1.8.6)
default_profile: test
`
	require.NoError(t, skDir.Join("sketch.yaml").WriteFile([]byte(yamlContent)))
	return skDir
}

func createFolderLib(t *testing.T, dir *paths.Path, props string) {
	t.Helper()
	require.NoError(t, dir.MkdirAll())
	require.NoError(t, dir.Join("src").MkdirAll())
	require.NoError(t, dir.Join("src", "lib.h").WriteFile([]byte("#pragma once\n")))
	if props != "" {
		require.NoError(t, dir.Join("library.properties").WriteFile([]byte(props)))
	}
}

func localLibRPC(path string) *rpc.ProfileLibraryReference {
	return &rpc.ProfileLibraryReference{
		Library: &rpc.ProfileLibraryReference_LocalLibrary_{
			LocalLibrary: &rpc.ProfileLibraryReference_LocalLibrary{Path: path},
		},
	}
}

func indexLibRPC(name, version string) *rpc.ProfileLibraryReference {
	return &rpc.ProfileLibraryReference{
		Library: &rpc.ProfileLibraryReference_IndexLibrary_{
			IndexLibrary: &rpc.ProfileLibraryReference_IndexLibrary{Name: name, Version: version},
		},
	}
}

func TestParseLibraryPropertiesDepends(t *testing.T) {
	deps, err := parseLibraryPropertiesDepends("DepMid (>=1.0.0), SharedDep, DepLeaf (=1.0.0), ")
	require.NoError(t, err)
	require.Len(t, deps, 3)
	require.Equal(t, "DepMid", deps[0].GetName())
	require.Equal(t, ">=1.0.0", deps[0].GetConstraint().String())
	require.Equal(t, "SharedDep", deps[1].GetName())
	require.Equal(t, "", deps[1].GetConstraint().String())
	require.Equal(t, "DepLeaf", deps[2].GetName())
	require.Equal(t, "=1.0.0", deps[2].GetConstraint().String())

	compound, err := parseLibraryPropertiesDepends("DepLeaf (>=1.0.0 && <2.0.0), SharedDep")
	require.NoError(t, err)
	require.Len(t, compound, 2)
	require.Equal(t, "DepLeaf", compound[0].GetName())
	require.Equal(t, "SharedDep", compound[1].GetName())

	empty, err := parseLibraryPropertiesDepends("   ")
	require.NoError(t, err)
	require.Empty(t, empty)

	_, err = parseLibraryPropertiesDepends("BadLib (not-a-semver!!!)")
	require.Error(t, err)
}

func TestParseLibraryPropertiesDependsRejectsMalformedGroups(t *testing.T) {
	for _, raw := range []string{
		"DepLeaf (>=1.0.0, SharedDep",
		"DepLeaf (>=1.0.0)), SharedDep",
		"DepLeaf )(, SharedDep",
		"DepLeaf (>=1.0.0) trailing, SharedDep",
	} {
		t.Run(raw, func(t *testing.T) {
			deps, err := parseLibraryPropertiesDepends(raw)
			require.Error(t, err)
			require.Nil(t, deps)
		})
	}
}

func TestProfileLibAddFolderLibraryWithDependencies(t *testing.T) {
	li := createProfileTestIndex(t)
	getIdx := func() (*librariesindex.Index, error) { return li, nil }
	skDir := createTestSketchWithProfile(t)

	// Folder library whose depends= pulls DepMid -> DepLeaf (transitive) and constrains DepLeaf (=1.0.0).
	createFolderLib(t, skDir.Join("libs", "MyFolderLib"), `name=MyFolderLib
version=1.0.0
depends=DepMid, DepLeaf (=1.0.0)
`)

	resp, err := profileLibAdd(&rpc.ProfileLibAddRequest{
		SketchPath:      skDir.String(),
		ProfileName:     "test",
		Library:         localLibRPC("libs/MyFolderLib"),
		AddDependencies: new(true),
	}, getIdx)
	require.NoError(t, err)
	require.Len(t, resp.GetAddedLibraries(), 3)
	require.Equal(t, "libs/MyFolderLib", resp.GetAddedLibraries()[0].GetLocalLibrary().GetPath())
	require.Equal(t, "DepLeaf", resp.GetAddedLibraries()[1].GetIndexLibrary().GetName())
	require.Equal(t, "1.0.0", resp.GetAddedLibraries()[1].GetIndexLibrary().GetVersion())
	require.True(t, resp.GetAddedLibraries()[1].GetIndexLibrary().GetIsDependency())
	require.Equal(t, "DepMid", resp.GetAddedLibraries()[2].GetIndexLibrary().GetName())
	require.Equal(t, "1.2.0", resp.GetAddedLibraries()[2].GetIndexLibrary().GetVersion())
	require.True(t, resp.GetAddedLibraries()[2].GetIndexLibrary().GetIsDependency())

	// Reload sketch.yaml and confirm persisted dependency entries.
	sk, err := sketch.New(skDir)
	require.NoError(t, err)
	prof, err := sk.GetProfile("test")
	require.NoError(t, err)
	require.Len(t, prof.Libraries, 3)
	require.Equal(t, "libs/MyFolderLib", prof.Libraries[0].InstallDir.String())
	require.True(t, prof.Libraries[1].IsDependency)
	require.True(t, prof.Libraries[2].IsDependency)
}

func TestProfileLibAddFolderLibraryWithGroupedConstraint(t *testing.T) {
	li := createProfileTestIndex(t)
	getIdx := func() (*librariesindex.Index, error) { return li, nil }
	skDir := createTestSketchWithProfile(t)

	createFolderLib(t, skDir.Join("libs", "GroupedLib"), `name=GroupedLib
version=1.0.0
depends=DepLeaf ((>0.1.0 && <2.0.0) || >2.1.0)
`)

	resp, err := profileLibAdd(&rpc.ProfileLibAddRequest{
		SketchPath:      skDir.String(),
		ProfileName:     "test",
		Library:         localLibRPC("libs/GroupedLib"),
		AddDependencies: new(true),
	}, getIdx)
	require.NoError(t, err)
	require.Len(t, resp.GetAddedLibraries(), 2)
	require.Equal(t, "DepLeaf", resp.GetAddedLibraries()[1].GetIndexLibrary().GetName())
	require.Equal(t, "1.0.0", resp.GetAddedLibraries()[1].GetIndexLibrary().GetVersion())
}

func TestProfileLibAddFolderLibraryMissingDependencyDoesNotMutateSketch(t *testing.T) {
	li := createProfileTestIndex(t)
	getIdx := func() (*librariesindex.Index, error) { return li, nil }
	skDir := createTestSketchWithProfile(t)

	createFolderLib(t, skDir.Join("libs", "BrokenLib"), `name=BrokenLib
version=1.0.0
depends=NonExistentLib
`)

	before, err := skDir.Join("sketch.yaml").ReadFile()
	require.NoError(t, err)

	_, err = profileLibAdd(&rpc.ProfileLibAddRequest{
		SketchPath:      skDir.String(),
		ProfileName:     "test",
		Library:         localLibRPC("libs/BrokenLib"),
		AddDependencies: new(true),
	}, getIdx)
	var depErr *cmderrors.LibraryDependenciesResolutionFailedError
	require.ErrorAs(t, err, &depErr)

	after, err := skDir.Join("sketch.yaml").ReadFile()
	require.NoError(t, err)
	require.Equal(t, string(before), string(after))
}

func TestProfileLibRemoveFolderLibraryAndSharedDependencies(t *testing.T) {
	li := createProfileTestIndex(t)
	getIdx := func() (*librariesindex.Index, error) { return li, nil }
	skDir := createTestSketchWithProfile(t)

	// Two folder libraries: LibA depends on DepMid (which needs DepLeaf) and SharedDep.
	// LibB depends on SharedDep.
	createFolderLib(t, skDir.Join("libs", "LibA"), `name=LibA
version=1.0.0
depends=DepMid, SharedDep
`)
	createFolderLib(t, skDir.Join("libs", "LibB"), `name=LibB
version=1.0.0
depends=SharedDep
`)

	_, err := profileLibAdd(&rpc.ProfileLibAddRequest{
		SketchPath:      skDir.String(),
		ProfileName:     "test",
		Library:         localLibRPC("libs/LibA"),
		AddDependencies: new(true),
	}, getIdx)
	require.NoError(t, err)

	_, err = profileLibAdd(&rpc.ProfileLibAddRequest{
		SketchPath:      skDir.String(),
		ProfileName:     "test",
		Library:         localLibRPC("libs/LibB"),
		AddDependencies: new(true),
	}, getIdx)
	require.NoError(t, err)

	// Remove LibA with remove_dependencies=true: must remove LibA, DepMid, DepLeaf,
	// while keeping SharedDep because LibB still needs it.
	remA, err := profileLibRemove(&rpc.ProfileLibRemoveRequest{
		SketchPath:         skDir.String(),
		ProfileName:        "test",
		Library:            localLibRPC("libs/LibA"),
		RemoveDependencies: new(true),
	}, getIdx)
	require.NoError(t, err)
	require.Len(t, remA.GetRemovedLibraries(), 3)
	require.Equal(t, "libs/LibA", remA.GetRemovedLibraries()[0].GetLocalLibrary().GetPath())
	require.Equal(t, "DepLeaf", remA.GetRemovedLibraries()[1].GetIndexLibrary().GetName())
	require.Equal(t, "DepMid", remA.GetRemovedLibraries()[2].GetIndexLibrary().GetName())

	sk, err := sketch.New(skDir)
	require.NoError(t, err)
	prof, err := sk.GetProfile("test")
	require.NoError(t, err)
	require.Len(t, prof.Libraries, 2) // SharedDep + libs/LibB

	// Now remove LibB with remove_dependencies=true: SharedDep is no longer needed and must be removed.
	remB, err := profileLibRemove(&rpc.ProfileLibRemoveRequest{
		SketchPath:         skDir.String(),
		ProfileName:        "test",
		Library:            localLibRPC("libs/LibB"),
		RemoveDependencies: new(true),
	}, getIdx)
	require.NoError(t, err)
	require.Len(t, remB.GetRemovedLibraries(), 2)
	require.Equal(t, "libs/LibB", remB.GetRemovedLibraries()[0].GetLocalLibrary().GetPath())
	require.Equal(t, "SharedDep", remB.GetRemovedLibraries()[1].GetIndexLibrary().GetName())

	sk, err = sketch.New(skDir)
	require.NoError(t, err)
	prof, err = sk.GetProfile("test")
	require.NoError(t, err)
	require.Empty(t, prof.Libraries)
}

func TestProfileLibRemoveIndexLibraryWithFolderLibraryPresent(t *testing.T) {
	li := createProfileTestIndex(t)
	getIdx := func() (*librariesindex.Index, error) { return li, nil }
	skDir := createTestSketchWithProfile(t)

	// Folder library depends on SharedDep; index library TopIndexLib depends on SharedDep and OnlyIndexDep.
	createFolderLib(t, skDir.Join("libs", "LocalSensor"), `name=LocalSensor
version=1.0.0
depends=SharedDep
`)

	_, err := profileLibAdd(&rpc.ProfileLibAddRequest{
		SketchPath:      skDir.String(),
		ProfileName:     "test",
		Library:         localLibRPC("libs/LocalSensor"),
		AddDependencies: new(true),
	}, getIdx)
	require.NoError(t, err)

	_, err = profileLibAdd(&rpc.ProfileLibAddRequest{
		SketchPath:      skDir.String(),
		ProfileName:     "test",
		Library:         indexLibRPC("TopIndexLib", "1.0.0"),
		AddDependencies: new(true),
	}, getIdx)
	require.NoError(t, err)

	// Removing TopIndexLib with remove_dependencies=true must NOT fail with
	// "Library 'LocalSensor@latest' not found", must remove OnlyIndexDep,
	// and must keep SharedDep because LocalSensor depends on it.
	remResp, err := profileLibRemove(&rpc.ProfileLibRemoveRequest{
		SketchPath:         skDir.String(),
		ProfileName:        "test",
		Library:            indexLibRPC("TopIndexLib", "1.0.0"),
		RemoveDependencies: new(true),
	}, getIdx)
	require.NoError(t, err)
	require.Len(t, remResp.GetRemovedLibraries(), 2)
	require.Equal(t, "TopIndexLib", remResp.GetRemovedLibraries()[0].GetIndexLibrary().GetName())
	require.Equal(t, "OnlyIndexDep", remResp.GetRemovedLibraries()[1].GetIndexLibrary().GetName())

	sk, err := sketch.New(skDir)
	require.NoError(t, err)
	prof, err := sk.GetProfile("test")
	require.NoError(t, err)
	require.Len(t, prof.Libraries, 2)
	require.Equal(t, "libs/LocalSensor", prof.Libraries[0].InstallDir.String())
	require.Equal(t, "SharedDep", prof.Libraries[1].Library)
}

func TestProfileLibFolderDependingOnSiblingFolderAndLegacyFolder(t *testing.T) {
	li := createProfileTestIndex(t)
	getIdx := func() (*librariesindex.Index, error) { return li, nil }
	skDir := createTestSketchWithProfile(t)

	// Legacy folder library without library.properties
	createFolderLib(t, skDir.Join("libs", "LegacyLib"), "")
	// Sibling folder library B depends on DepLeaf; folder library A depends on LocalB
	createFolderLib(t, skDir.Join("libs", "LocalB"), `name=LocalB
version=1.0.0
depends=DepLeaf (=2.0.0)
`)
	createFolderLib(t, skDir.Join("libs", "LocalA"), `name=LocalA
version=1.0.0
depends=LocalB
`)

	_, err := profileLibAdd(&rpc.ProfileLibAddRequest{
		SketchPath:      skDir.String(),
		ProfileName:     "test",
		Library:         localLibRPC("libs/LegacyLib"),
		AddDependencies: new(true),
	}, getIdx)
	require.NoError(t, err)

	_, err = profileLibAdd(&rpc.ProfileLibAddRequest{
		SketchPath:      skDir.String(),
		ProfileName:     "test",
		Library:         localLibRPC("libs/LocalB"),
		AddDependencies: new(false),
	}, getIdx)
	require.NoError(t, err)

	resp, err := profileLibAdd(&rpc.ProfileLibAddRequest{
		SketchPath:      skDir.String(),
		ProfileName:     "test",
		Library:         localLibRPC("libs/LocalA"),
		AddDependencies: new(true),
	}, getIdx)
	require.NoError(t, err)
	require.Len(t, resp.GetAddedLibraries(), 2)
	require.Equal(t, "libs/LocalA", resp.GetAddedLibraries()[0].GetLocalLibrary().GetPath())
	require.Equal(t, "DepLeaf", resp.GetAddedLibraries()[1].GetIndexLibrary().GetName())
	require.Equal(t, "2.0.0", resp.GetAddedLibraries()[1].GetIndexLibrary().GetVersion())
}
