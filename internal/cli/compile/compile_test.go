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

package compile

import (
	"testing"

	rpc "github.com/arduino/arduino-cli/rpc/cc/arduino/cli/commands/v1"
	"github.com/arduino/go-paths-helper"
	"github.com/stretchr/testify/require"
)

func TestProfileLibraryDir(t *testing.T) {
	root := paths.New(t.TempDir())
	sketch := root.Join("sketch")
	local := root.Join("libraries", "Servo")
	lib := &rpc.Library{
		Name: "Servo", Version: "1.3.0", InstallDir: local.String(),
		Location: rpc.LibraryLocation_LIBRARY_LOCATION_PROFILE,
	}
	ref := &rpc.ProfileLibraryReference_LocalLibrary{Path: "../libraries/Servo"}
	profile := &rpc.SketchProfile{Libraries: []*rpc.ProfileLibraryReference{
		{Library: &rpc.ProfileLibraryReference_LocalLibrary_{LocalLibrary: ref}},
	}}

	require.Equal(t, ref.Path, profileLibraryDir(lib, sketch, profile, false))
	ref.Path = local.String()
	require.Equal(t, ref.Path, profileLibraryDir(lib, sketch, profile, false))

	// A cached release with the same metadata is not the local copy.
	lib.InstallDir = root.Join("cache", "Servo").String()
	require.Empty(t, profileLibraryDir(lib, sketch, profile, false))
	lib.Location = rpc.LibraryLocation_LIBRARY_LOCATION_USER
	require.Empty(t, profileLibraryDir(lib, sketch, nil, false))
	require.Equal(t, lib.InstallDir, profileLibraryDir(lib, sketch, nil, true))
}
