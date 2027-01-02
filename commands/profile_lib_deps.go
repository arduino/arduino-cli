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
	"errors"
	"fmt"
	"strings"

	"github.com/arduino/arduino-cli/commands/cmderrors"
	"github.com/arduino/arduino-cli/internal/arduino/libraries/librariesindex"
	"github.com/arduino/arduino-cli/internal/arduino/sketch"
	"github.com/arduino/arduino-cli/internal/i18n"
	paths "github.com/arduino/go-paths-helper"
	properties "github.com/arduino/go-properties-orderedmap"
	semver "go.bug.st/relaxed-semver"
)

// parseLibraryPropertiesDepends parses the comma-separated `depends=` field of
// a library.properties file into librariesindex.Dependency entries.
// Entries may optionally carry a parenthesized semver constraint, e.g.
// "ArduinoJson (>=6.0.0), Servo (=1.1.2), Wire".
func parseLibraryPropertiesDepends(raw string) ([]*librariesindex.Dependency, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}

	var parts []string
	depth := 0
	start := 0
	for i, r := range raw {
		switch r {
		case '(':
			depth++
		case ')':
			if depth == 0 {
				return nil, fmt.Errorf("unmatched ')' in dependency list %q", raw)
			}
			depth--
		case ',':
			if depth == 0 {
				parts = append(parts, raw[start:i])
				start = i + 1
			}
		}
	}
	if depth != 0 {
		return nil, fmt.Errorf("unmatched '(' in dependency list %q", raw)
	}
	parts = append(parts, raw[start:])

	var deps []*librariesindex.Dependency
	for _, entry := range parts {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		name := entry
		constraintStr := ""
		if openIdx := strings.Index(entry, "("); openIdx != -1 {
			if !strings.HasSuffix(entry, ")") {
				return nil, fmt.Errorf("unexpected text after dependency constraint in %q", entry)
			}
			name = strings.TrimSpace(entry[:openIdx])
			constraintStr = strings.TrimSpace(entry[openIdx+1 : len(entry)-1])
		}
		if name == "" {
			return nil, fmt.Errorf("invalid empty dependency name in %q", entry)
		}
		constraint, err := semver.ParseConstraint(constraintStr)
		if err != nil {
			return nil, fmt.Errorf("invalid dependency constraint %q for %q: %w", constraintStr, name, err)
		}
		deps = append(deps, &librariesindex.Dependency{
			Name:              name,
			VersionConstraint: constraint,
		})
	}
	return deps, nil
}

// resolveLocalLibraryDir resolves a profile folder library path relative to the sketch directory.
func resolveLocalLibraryDir(sk *sketch.Sketch, installDir *paths.Path) (*paths.Path, error) {
	libDir := installDir
	if !libDir.IsAbs() {
		libDir = sk.FullPath.JoinPath(installDir)
	}
	if !libDir.IsDir() {
		return nil, &cmderrors.InvalidArgumentError{
			Message: i18n.Tr("Invalid library directory in sketch project: %s", installDir),
		}
	}
	return libDir, nil
}

// loadLocalLibraryRelease builds a synthetic librariesindex.Release from a folder library's
// library.properties so its dependencies can be resolved through the library index.
// Legacy folder libraries without library.properties are treated as having no declared dependencies.
func loadLocalLibraryRelease(sk *sketch.Sketch, installDir *paths.Path) (*librariesindex.Release, error) {
	libDir, err := resolveLocalLibraryDir(sk, installDir)
	if err != nil {
		return nil, err
	}

	name := libDir.Base()
	version := semver.MustParse("0.0.0")
	var deps []*librariesindex.Dependency

	propsPath := libDir.Join("library.properties")
	if propsPath.Exist() {
		libProps, err := properties.Load(propsPath.String())
		if err != nil {
			return nil, &cmderrors.InvalidArgumentError{
				Message: i18n.Tr("loading library.properties: %s", err),
				Cause:   err,
			}
		}
		if propName := strings.TrimSpace(libProps.Get("name")); propName != "" {
			name = propName
		}
		if propVer := strings.TrimSpace(libProps.Get("version")); propVer != "" {
			if parsed, err := semver.Parse(propVer); err == nil {
				version = parsed
			}
		}
		deps, err = parseLibraryPropertiesDepends(libProps.Get("depends"))
		if err != nil {
			return nil, &cmderrors.InvalidArgumentError{
				Message: i18n.Tr("loading library.properties: %s", err),
				Cause:   err,
			}
		}
	}

	return &librariesindex.Release{
		Library:      &librariesindex.Library{Name: name},
		Version:      version,
		Dependencies: deps,
	}, nil
}

// collectProfileLocalReleases loads synthetic releases for all folder (`dir:`) libraries
// currently present in the profile so dependency resolution can satisfy local-to-local
// references and avoid overwriting folder libraries with index entries.
func collectProfileLocalReleases(sk *sketch.Sketch, profile *sketch.Profile) ([]*librariesindex.Release, map[string]bool, error) {
	var overrides []*librariesindex.Release
	localNames := map[string]bool{}
	for _, profLib := range profile.Libraries {
		if profLib.InstallDir == nil {
			continue
		}
		rel, err := loadLocalLibraryRelease(sk, profLib.InstallDir)
		if err != nil {
			return nil, nil, err
		}
		if !localNames[rel.GetName()] {
			overrides = append(overrides, rel)
			localNames[rel.GetName()] = true
		}
	}
	return overrides, localNames, nil
}

// resolveLocalLibraryDependencies resolves the transitive index dependency tree
// for a folder library (`dir:` entry) using its library.properties `depends=`.
func resolveLocalLibraryDependencies(
	li *librariesindex.Index,
	sk *sketch.Sketch,
	profile *sketch.Profile,
	installDir *paths.Path,
) ([]*librariesindex.ReleaseReference, error) {
	rootRelease, err := loadLocalLibraryRelease(sk, installDir)
	if err != nil {
		return nil, err
	}
	if len(rootRelease.GetDependencies()) == 0 {
		return nil, nil
	}

	overrides, localNames, err := collectProfileLocalReleases(sk, profile)
	if err != nil {
		return nil, err
	}
	if !localNames[rootRelease.GetName()] {
		overrides = append(overrides, rootRelease)
		localNames[rootRelease.GetName()] = true
	}

	deps := li.ResolveDependencies(rootRelease, overrides)
	if len(deps) == 0 {
		for _, directDep := range rootRelease.GetDependencies() {
			if !localNames[directDep.GetName()] && !li.HasLibrary(directDep.GetName()) {
				cause := errors.New(i18n.Tr("dependency '%s' is not available", directDep.GetName()))
				return nil, &cmderrors.LibraryDependenciesResolutionFailedError{Cause: cause}
			}
		}
		return nil, &cmderrors.LibraryDependenciesResolutionFailedError{}
	}

	var indexDeps []*librariesindex.ReleaseReference
	for _, dep := range deps {
		if localNames[dep.GetName()] {
			continue
		}
		indexDeps = append(indexDeps, dep)
	}
	return indexDeps, nil
}

// resolveProfileLibraryDependencies resolves the index dependencies of either a
// folder (`dir:`) library or an index library in a sketch profile.
func resolveProfileLibraryDependencies(
	li *librariesindex.Index,
	sk *sketch.Sketch,
	profile *sketch.Profile,
	libRef *sketch.ProfileLibraryReference,
) ([]*librariesindex.ReleaseReference, error) {
	if libRef.InstallDir != nil {
		return resolveLocalLibraryDependencies(li, sk, profile, libRef.InstallDir)
	}
	if libRef.Library == "" {
		return nil, nil
	}
	overrides, localNames, err := collectProfileLocalReleases(sk, profile)
	if err != nil {
		return nil, err
	}
	deps, err := libraryResolveDependencies(li, libRef.Library, libRef.Version.String(), overrides)
	if err != nil {
		return nil, err
	}
	var filtered []*librariesindex.ReleaseReference
	for _, dep := range deps {
		if localNames[dep.GetName()] {
			continue
		}
		filtered = append(filtered, dep)
	}
	return filtered, nil
}
