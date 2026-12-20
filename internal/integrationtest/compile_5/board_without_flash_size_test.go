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

package compile_test

import (
	"testing"

	"github.com/arduino/arduino-cli/internal/integrationtest"
	"github.com/arduino/go-paths-helper"
	"github.com/stretchr/testify/require"
)

func TestCompileBoardWithoutFlashSizeDefined(t *testing.T) {
	env, cli := integrationtest.CreateArduinoCLIWithEnvironment(t)
	t.Cleanup(env.CleanUp)

	// Install Arduino AVR Boards
	_, _, err := cli.Run("core", "install", "arduino:avr@1.8.6")
	require.NoError(t, err)

	sketch, err := paths.New("testdata", "EmptySketch").Abs()
	require.NoError(t, err)

	_, _, err = cli.Run("compile", "-b", "arduino:avr:uno", sketch.String(), "--build-property", "upload.maximum_size=0")
	require.NoError(t, err)
}

func TestCompileBoardWithHexadecimalSizeLimits(t *testing.T) {
	env, cli := integrationtest.CreateArduinoCLIWithEnvironment(t)
	t.Cleanup(env.CleanUp)

	_, _, err := cli.Run("core", "install", "arduino:avr@1.8.6")
	require.NoError(t, err)

	sketch, err := paths.New("testdata", "EmptySketch").Abs()
	require.NoError(t, err)

	buildPath := cli.DataDir().Join("build")
	out, _, err := cli.Run("compile", "-b", "arduino:avr:uno", sketch.String(), "--build-path", buildPath.String(),
		"--build-property", "upload.maximum_size=0x7800",
		"--build-property", "upload.maximum_data_size=0X400")
	require.NoError(t, err)
	require.Contains(t, string(out), "Maximum is 30720 bytes.")
	require.Contains(t, string(out), "Maximum is 1024 bytes.")
	require.FileExists(t, buildPath.Join("EmptySketch.ino.with_bootloader.bin").String())
}
