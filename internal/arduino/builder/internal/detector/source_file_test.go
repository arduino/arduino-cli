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
	"runtime"
	"testing"

	"github.com/arduino/arduino-cli/internal/arduino/builder/cpp"
	"github.com/arduino/go-paths-helper"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"
)

func TestSourceFileObjFileIsUpToDateShortSourcePath(t *testing.T) {
	dir := paths.New(t.TempDir())
	nonASCII := dir.Join("мікроконтролер")
	require.NoError(t, nonASCII.MkdirAll())

	src := nonASCII.Join("sketch.cpp")
	require.NoError(t, src.WriteFile([]byte("source")))
	if runtime.GOOS == "windows" && cpp.ToShortPath(src.String()) == src.String() {
		t.Skip("8.3 short paths are unavailable on this volume")
	}

	depFile := dir.Join("sketch.cpp.d")
	// On Windows the compiler receives the 8.3 short form of the source path,
	// so the dependency file records the short path instead of the original.
	depContent := "sketch.cpp.o: \\\n\t" + cpp.ToShortPath(src.String())
	require.NoError(t, depFile.WriteFile([]byte(depContent)))

	f := sourceFile{SourcePath: src, DepfilePath: depFile}
	upToDate, err := f.ObjFileIsUpToDate(logrus.WithField("test", "short-source-path"))
	require.NoError(t, err)
	require.True(t, upToDate)
}
