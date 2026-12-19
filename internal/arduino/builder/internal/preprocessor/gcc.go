// This file is part of arduino-cli.
//
// Copyright 2023 ARDUINO SA (http://www.arduino.cc/)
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

package preprocessor

import (
	"strings"

	"github.com/arduino/arduino-cli/internal/arduino/builder/cpp"
	"github.com/arduino/arduino-cli/internal/arduino/builder/internal/runner"
	"github.com/arduino/go-paths-helper"
	"github.com/arduino/go-properties-orderedmap"
	"go.bug.st/f"
)

// GCC performs a run of the gcc preprocess (macro/includes expansion). The function outputs the result
// to targetFilePath. Returns the stdout/stderr of gcc if any.
func GCC(
	sourceFilePath, targetFilePath *paths.Path,
	includes paths.PathList, buildProperties *properties.Map,
	depFile *paths.Path,
) *runner.Task {
	gccBuildProperties := properties.NewMap()
	gccBuildProperties.Set("preproc.macros.flags", "-w -x c++ -E")
	gccBuildProperties.Merge(buildProperties)
	gccBuildProperties.Set("build.library_discovery_phase", "1")
	gccBuildProperties.SetPath("source_file", sourceFilePath)
	gccBuildProperties.SetPath("preprocessed_file_path", targetFilePath)

	if err := cpp.ValidateRecipePathProperties(gccBuildProperties); err != nil {
		return runner.NewFailedTask(err)
	}
	includesStrings, err := cpp.WrapAllWithHyphenI(includes.AsStrings())
	if err != nil {
		return runner.NewFailedTask(err)
	}
	gccBuildProperties.Set("includes", strings.Join(includesStrings, " "))

	const gccPreprocRecipeProperty = "recipe.preproc.macros"
	if gccBuildProperties.Get(gccPreprocRecipeProperty) == "" {
		// autogenerate preprocess macros recipe from compile recipe
		preprocPattern := gccBuildProperties.Get("recipe.cpp.o.pattern")
		// add {preproc.macros.flags} to {compiler.cpp.flags}
		preprocPattern = strings.Replace(preprocPattern, "{compiler.cpp.flags}", "{compiler.cpp.flags} {preproc.macros.flags}", 1)
		// replace "{object_file}" with "{preprocessed_file_path}"
		preprocPattern = strings.Replace(preprocPattern, "{object_file}", "{preprocessed_file_path}", 1)

		gccBuildProperties.Set(gccPreprocRecipeProperty, preprocPattern)
	}

	pattern := gccBuildProperties.Get(gccPreprocRecipeProperty)
	commandLine := gccBuildProperties.ExpandPropsInString(pattern)
	commandLine = properties.DeleteUnexpandedPropsFromString(commandLine)
	args, _ := properties.SplitQuotedString(commandLine, `"'`, false)

	// Remove -MMD argument if present. Leaving it will make gcc try
	// to create a /dev/null.d dependency file, which won't work.
	args = f.Filter(args, f.NotEquals("-MMD"))

	// No reader of the output needs the comments
	args = f.Filter(args, func(arg string) bool { return arg != "-C" && arg != "-CC" })

	// If a depFile has been specified add the necessary arguments to generate it
	if depFile != nil {
		args = append(args, "-MMD", "-MF", depFile.String())
	}

	// Convert non-ASCII paths to 8.3 short form for old Windows GCC
	// toolchains that cannot open them (see #1239). No-op elsewhere.
	args = cpp.ShortenCompilerArgs(args)

	// Limit the stderr output to 100 KiB
	// https://github.com/arduino/arduino-cli/pull/2883
	return runner.NewTaskWithLimitedStderr(100*1024, args...)
}
