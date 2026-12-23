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

package builder

import (
	"bytes"
	"testing"

	"github.com/arduino/arduino-cli/internal/arduino/builder/logger"
	"github.com/arduino/arduino-cli/internal/arduino/libraries"
	"github.com/arduino/go-paths-helper"
	"github.com/arduino/go-properties-orderedmap"
	"github.com/stretchr/testify/require"
)

func TestFindExpectedPrecompiledLibFolder(t *testing.T) {
	srcDir := paths.New(t.TempDir())
	mcuDir := srcDir.Join("cortex-m7")
	fpuDir := mcuDir.Join("fpv5-d16-softfp")
	require.NoError(t, fpuDir.MkdirAll())
	require.NoError(t, mcuDir.Join("libfoo.a").WriteFile([]byte("dummy")))
	require.NoError(t, fpuDir.Join("libfoo.a").WriteFile([]byte("dummy")))
	lib := &libraries.Library{Name: "foo", SourceDir: srcDir}

	const recipeWithFpu = `"arm-none-eabi-g++" -c -mcpu={build.mcu} {build.fpu} {build.float-abi} -mfpu=fpv5-d16 -mfloat-abi=softfp "{source_file}"`
	const recipeWithoutFpu = `"arm-none-eabi-g++" -c -mcpu={build.mcu} {build.fpu} {build.float-abi} "{source_file}"`

	tests := []struct {
		name     string
		props    map[string]string
		expected *paths.Path
	}{
		// build.fpu and build.float-abi properties
		{"properties with bare values",
			map[string]string{"build.fpu": "fpv5-d16", "build.float-abi": "softfp", "recipe.cpp.o.pattern": recipeWithoutFpu},
			fpuDir},
		{"properties with full compiler flags",
			map[string]string{"build.fpu": "-mfpu=fpv5-d16", "build.float-abi": "-mfloat-abi=softfp", "recipe.cpp.o.pattern": recipeWithoutFpu},
			fpuDir},
		{"properties with whitespace",
			map[string]string{"build.fpu": " -mfpu=fpv5-d16 ", "build.float-abi": "softfp", "recipe.cpp.o.pattern": recipeWithoutFpu},
			fpuDir},
		{"properties take precedence over recipe",
			map[string]string{"build.fpu": "fpv4-sp-d16", "build.float-abi": "hard", "recipe.cpp.o.pattern": recipeWithFpu},
			mcuDir},
		// Fallback: parse recipe.cpp.o.pattern
		{"recipe flags",
			map[string]string{"recipe.cpp.o.pattern": recipeWithFpu},
			fpuDir},
		{"recipe flags when only build.fpu is set",
			map[string]string{"build.fpu": "fpv4-sp-d16", "recipe.cpp.o.pattern": recipeWithFpu},
			fpuDir},
		{"recipe flags when only build.float-abi is set",
			map[string]string{"build.float-abi": "hard", "recipe.cpp.o.pattern": recipeWithFpu},
			fpuDir},
		{"recipe without fpu flags",
			map[string]string{"recipe.cpp.o.pattern": recipeWithoutFpu},
			mcuDir},
		{"recipe with fpu flags not matching any folder",
			map[string]string{"recipe.cpp.o.pattern": `"arm-none-eabi-g++" -c -mfpu=fpv4-sp-d16 -mfloat-abi=hard`},
			mcuDir},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out bytes.Buffer
			b := &Builder{logger: logger.New(&out, &out, logger.VerbosityVerbose, "")}
			props := properties.NewFromHashmap(tt.props)
			props.Set("build.mcu", "cortex-m7")
			res := b.findExpectedPrecompiledLibFolder(lib, props)
			require.NotNil(t, res, out.String())
			require.Equal(t, tt.expected.String(), res.String(), out.String())
		})
	}
}
