// This file is part of arduino-cli.
//
// Copyright 2020 ARDUINO SA (http://www.arduino.cc/)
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
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"fortio.org/safecast"
	"github.com/arduino/arduino-cli/internal/arduino/builder/cpp"
	"github.com/arduino/arduino-cli/internal/arduino/builder/logger"
	"github.com/arduino/arduino-cli/internal/arduino/globals"
	"github.com/arduino/arduino-cli/internal/i18n"
	"github.com/arduino/go-paths-helper"
	"github.com/marcinbor85/gohex"
)

var (
	includesArduinoH = regexp.MustCompile(`(?m)^\s*#\s*include\s*[<\"]Arduino\.h[>\"]`)
)

// stripUTF8BOM removes a UTF-8 BOM if present at the start of the file.
func stripUTF8BOM(b []byte) []byte {
	if len(b) >= 3 && b[0] == 0xEF && b[1] == 0xBB && b[2] == 0xBF {
		return b[3:]
	}
	return b
}

// prepareSketchBuildPath copies the sketch source files in the build path.
// The .ino files are merged together to create a .cpp file (by the way, the
// .cpp file still needs to be Arduino-preprocessed to compile).
func (b *Builder) prepareSketchBuildPath() error {
	if err := b.sketchBuildPath.MkdirAll(); err != nil {
		return fmt.Errorf("%s: %w", i18n.Tr("unable to create a folder to save the sketch"), err)
	}

	offset, mergedSource, err := b.sketchMergeSources(b.sourceOverrides)
	if err != nil {
		return err
	}

	// Save the unpreprocessed merged source to a file named sketch.cpp.merged.
	destFileUnpreprocessed := b.sketchBuildPath.Join(b.sketch.MainFile.Base() + ".cpp.merged")
	oldUnpreprocessedSource, _ := destFileUnpreprocessed.ReadFile()

	// If the merged source is unchanged, skip writing it.
	// This avoids unnecessary rebuilds and keeps the build path clean.
	if !bytes.Equal(oldUnpreprocessedSource, []byte(mergedSource)) {
		if err := destFileUnpreprocessed.WriteFile([]byte(mergedSource)); err != nil {
			return err
		}
	}

	if err := b.sketchCopyAdditionalFiles(b.sketchBuildPath, b.sourceOverrides); err != nil {
		return err
	}

	b.lineOffset = offset

	return nil
}

// sketchMergeSources merges all the .ino source files included in a sketch to produce
// a single .cpp file.
func (b *Builder) sketchMergeSources(overrides map[string]string) (int, string, error) {
	lineOffset := 0
	var mergedSource strings.Builder

	getSource := func(f *paths.Path) (string, error) {
		path, err := b.sketch.FullPath.RelTo(f)
		if err != nil {
			return "", fmt.Errorf("%s: %w", i18n.Tr("unable to compute relative path to the sketch for the item"), err)
		}
		if override, ok := overrides[path.String()]; ok {
			return override, nil
		}
		data, err := f.ReadFile()
		if err != nil {
			return "", errors.New(i18n.Tr("reading file %[1]s: %[2]s", f, err))
		}
		data = stripUTF8BOM(data)
		return string(data), nil
	}

	// add Arduino.h inclusion directive if missing
	mainSrc, err := getSource(b.sketch.MainFile)
	if err != nil {
		return 0, "", err
	}
	if !includesArduinoH.MatchString(mainSrc) {
		mergedSource.WriteString("#include <Arduino.h>\n")
		lineOffset++
	}

	mergedSource.WriteString("#line 1 ")
	mergedSource.WriteString(cpp.QuoteString(b.sketch.MainFile.String()))
	mergedSource.WriteString("\n")
	mergedSource.WriteString(mainSrc)
	mergedSource.WriteString("\n")
	lineOffset++

	for _, file := range b.sketch.OtherSketchFiles {
		src, err := getSource(file)
		if err != nil {
			return 0, "", err
		}
		mergedSource.WriteString("#line 1 ")
		mergedSource.WriteString(cpp.QuoteString(file.String()))
		mergedSource.WriteString("\n")
		mergedSource.WriteString(src)
		mergedSource.WriteString("\n")
	}

	return lineOffset, mergedSource.String(), nil
}

// sketchCopyAdditionalFiles copies the additional files for a sketch to the
// specified destination directory.
func (b *Builder) sketchCopyAdditionalFiles(buildPath *paths.Path, overrides map[string]string) error {
	mainFileName := filepath.Clean(b.sketch.MainFile.Base())
	expectedFiles := map[string]bool{
		mainFileName + ".cpp":                     true,
		mainFileName + ".cpp.merged":              true,
		mainFileName + ".cpp.merged.libsdetect.d": true,
		mainFileName + ".cpp.o":                   true,
		mainFileName + ".cpp.d":                   true,
	}
	for _, file := range b.sketch.AdditionalFiles {
		relpath, err := b.sketch.FullPath.RelTo(file)
		if err != nil {
			return fmt.Errorf("%s: %w", i18n.Tr("unable to compute relative path to the sketch for the item"), err)
		}

		targetPath := buildPath.JoinPath(relpath)
		relpathString := filepath.Clean(relpath.String())
		expectedFiles[relpathString] = true
		if _, ok := globals.SourceFilesValidExtensions[file.Ext()]; ok {
			expectedFiles[filepath.Clean(relpathString+".o")] = true
			expectedFiles[filepath.Clean(relpathString+".d")] = true
			expectedFiles[filepath.Clean(relpathString+".libsdetect.d")] = true
		}
		// create the directory containing the target
		if err = targetPath.Parent().MkdirAll(); err != nil {
			return fmt.Errorf("%s: %w", i18n.Tr("unable to create the folder containing the item"), err)
		}

		var sourceBytes []byte
		if override, ok := overrides[relpath.String()]; ok {
			// use override source
			sourceBytes = []byte(override)
		} else {
			// read the source file
			s, err := file.ReadFile()
			if err != nil {
				return fmt.Errorf("%s: %w", i18n.Tr("unable to read contents of the source item"), err)
			}
			s = stripUTF8BOM(s)
			sourceBytes = s

		}

		// tag each additional file with the filename of the source it was copied from
		sourceBytes = append([]byte("#line 1 "+cpp.QuoteString(file.String())+"\n"), sourceBytes...)

		err = writeIfDifferent(sourceBytes, targetPath)
		if err != nil {
			return fmt.Errorf("%s: %w", i18n.Tr("unable to write to destination file"), err)
		}
	}

	buildFiles, err := buildPath.ReadDirRecursiveFiltered(
		func(*paths.Path) bool { return true },
		paths.FilterOutDirectories(),
	)
	if err != nil {
		return err
	}
	for _, buildFile := range buildFiles {
		relpath, err := buildPath.RelTo(buildFile)
		if err != nil {
			return err
		}
		relpathString := filepath.Clean(relpath.String())
		if expectedFiles[relpathString] || globals.MainFileValidExtensions[relpath.Ext()] || !isStaleSketchBuildFile(relpathString) {
			continue
		}
		if err := buildFile.RemoveAll(); err != nil {
			return fmt.Errorf("removing stale sketch build file %s: %w", buildFile, err)
		}
	}

	return nil
}

func isStaleSketchBuildFile(relpath string) bool {
	if strings.HasSuffix(relpath, ".cpp.merged") {
		return true
	}

	ext := filepath.Ext(relpath)
	if ext == ".o" || ext == ".d" {
		base := strings.TrimSuffix(relpath, ext)
		base = strings.TrimSuffix(base, ".libsdetect")
		return isSketchFileExtension(filepath.Ext(base)) || strings.HasSuffix(base, ".cpp.merged")
	}
	return isSketchFileExtension(ext)
}

func isSketchFileExtension(ext string) bool {
	if globals.AdditionalFileValidExtensions[ext] {
		return true
	}
	_, ok := globals.SourceFilesValidExtensions[ext]
	return ok
}

func writeIfDifferent(source []byte, destPath *paths.Path) error {
	// Check whether the destination file exists
	if destPath.NotExist() {
		// Write directly
		return destPath.WriteFile(source)
	}

	// Read the destination file if it exists
	existingBytes, err := destPath.ReadFile()
	if err != nil {
		return fmt.Errorf("%s: %w", i18n.Tr("unable to read contents of the destination item"), err)
	}

	// Overwrite if contents are different
	if !bytes.Equal(existingBytes, source) {
		return destPath.WriteFile(source)
	}

	// Source and destination are the same, don't write anything
	return nil
}

// buildSketch fixdoc
func (b *Builder) buildSketch(includesFolders paths.PathList) error {
	includes, err := cpp.WrapAllWithHyphenI(includesFolders.AsStrings())
	if err != nil {
		return err
	}

	if err := b.sketchBuildPath.MkdirAll(); err != nil {
		return err
	}

	sketchObjectFiles, err := b.compileFiles(
		b.sketchBuildPath, b.sketchBuildPath,
		false, /** recursive **/
		includes,
	)
	if err != nil {
		return err
	}

	// The "src/" subdirectory of a sketch is compiled recursively
	sketchSrcPath := b.sketchBuildPath.Join("src")
	if sketchSrcPath.IsDir() {
		srcObjectFiles, err := b.compileFiles(
			sketchSrcPath, sketchSrcPath,
			true, /** recursive **/
			includes,
		)
		if err != nil {
			return err
		}
		sketchObjectFiles.AddAll(srcObjectFiles)
	}

	b.buildArtifacts.sketchObjectFiles = sketchObjectFiles
	return nil
}

// mergeSketchWithBootloader fixdoc
func (b *Builder) mergeSketchWithBootloader() error {
	if b.onlyUpdateCompilationDatabase {
		return nil
	}

	if !b.buildProperties.ContainsKey("bootloader.noblink") && !b.buildProperties.ContainsKey("bootloader.file") {
		return nil
	}

	sketchFileName := b.sketch.MainFile.Base()
	sketchInBuildPath := b.buildPath.Join(sketchFileName + ".hex")
	sketchInSubfolder := b.buildPath.Join("sketch", sketchFileName+".hex")

	var builtSketchPath *paths.Path
	if sketchInBuildPath.Exist() {
		builtSketchPath = sketchInBuildPath
	} else if sketchInSubfolder.Exist() {
		builtSketchPath = sketchInSubfolder
	} else {
		return nil
	}

	bootloader := ""
	if bootloaderNoBlink, ok := b.buildProperties.GetOk("bootloader.noblink"); ok {
		bootloader = bootloaderNoBlink
	} else {
		bootloader = b.buildProperties.Get("bootloader.file")
	}
	bootloader = b.buildProperties.ExpandPropsInString(bootloader)

	bootloaderPath := b.buildProperties.GetPath("runtime.platform.path").Join("bootloaders", bootloader)
	if bootloaderPath.NotExist() {
		if b.logger.VerbosityLevel() == logger.VerbosityVerbose {
			b.logger.Warn(i18n.Tr("Bootloader file specified but missing: %[1]s", bootloaderPath))
		}
		return nil
	}

	mergedSketchPath := builtSketchPath.Parent().Join(sketchFileName + ".with_bootloader.hex")

	// Ignore merger errors for the first iteration
	maximumBinSize := 16000000
	if uploadMaxSize, ok := b.buildProperties.GetOk("upload.maximum_size"); ok {
		maximumBinSize, _ = strconv.Atoi(uploadMaxSize)
		maximumBinSize *= 2
	}
	err := merge(builtSketchPath, bootloaderPath, mergedSketchPath, maximumBinSize)
	if err != nil && b.logger.VerbosityLevel() == logger.VerbosityVerbose {
		b.logger.Info(err.Error())
	}

	return nil
}

func merge(builtSketchPath, bootloaderPath, mergedSketchPath *paths.Path, maximumBinSize int) error {
	if bootloaderPath.Ext() == ".bin" {
		bootloaderPath = paths.New(strings.TrimSuffix(bootloaderPath.String(), ".bin") + ".hex")
	}

	memBoot := gohex.NewMemory()
	if bootFile, err := bootloaderPath.Open(); err == nil {
		defer bootFile.Close()
		if err := memBoot.ParseIntelHex(bootFile); err != nil {
			return errors.New(bootFile.Name() + " " + err.Error())
		}
	} else {
		return err
	}

	memSketch := gohex.NewMemory()
	if buildFile, err := builtSketchPath.Open(); err == nil {
		defer buildFile.Close()
		if err := memSketch.ParseIntelHex(buildFile); err != nil {
			return errors.New(buildFile.Name() + " " + err.Error())
		}
	} else {
		return err
	}

	memMerged := gohex.NewMemory()
	initialAddress := uint32(math.MaxUint32)
	lastAddress := uint32(0)

	for _, segment := range memBoot.GetDataSegments() {
		if err := memMerged.AddBinary(segment.Address, segment.Data); err != nil {
			continue
		}
		if segment.Address < initialAddress {
			initialAddress = segment.Address
		}
		lenData, err := safecast.Convert[uint32](len(segment.Data))
		if err != nil {
			return err
		}
		if segment.Address+lenData > lastAddress {
			lastAddress = segment.Address + lenData
		}
	}
	for _, segment := range memSketch.GetDataSegments() {
		if err := memMerged.AddBinary(segment.Address, segment.Data); err != nil {
			continue
		}
		if segment.Address < initialAddress {
			initialAddress = segment.Address
		}
		lenData, err := safecast.Convert[uint32](len(segment.Data))
		if err != nil {
			return err
		}
		if segment.Address+lenData > lastAddress {
			lastAddress = segment.Address + lenData
		}
	}

	if mergeFile, err := mergedSketchPath.Create(); err == nil {
		defer mergeFile.Close()
		memMerged.DumpIntelHex(mergeFile, 16)
	} else {
		return err
	}

	// Write out a .bin if the addresses doesn't go too far away from origin
	// (and consequently produce a very large bin)
	size := lastAddress - initialAddress
	maximumBinSizeUint32, err := safecast.Convert[uint32](maximumBinSize)
	if err != nil {
		return nil
	}
	if size > maximumBinSizeUint32 {
		return nil
	}
	mergedSketchPathBin := paths.New(strings.TrimSuffix(mergedSketchPath.String(), ".hex") + ".bin")
	data := memMerged.ToBinary(initialAddress, size, 0xFF)
	return mergedSketchPathBin.WriteFile(data)
}
