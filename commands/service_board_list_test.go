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

package commands

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/arduino/arduino-cli/commands/internal/instances"
	rpc "github.com/arduino/arduino-cli/rpc/cc/arduino/cli/commands/v1"
	"github.com/stretchr/testify/require"
)

// TestFakeDiscoveryProcess is not a real test: it is the pluggable discovery run
// by TestBoardListPortWithoutProperties, as a subprocess of the test executable.
func TestFakeDiscoveryProcess(t *testing.T) {
	if os.Getenv("ARDUINO_CLI_TEST_FAKE_DISCOVERY") == "" {
		t.Skip("helper process for other tests")
	}
	in := bufio.NewScanner(os.Stdin)
	for in.Scan() {
		switch cmd, _, _ := strings.Cut(in.Text(), " "); cmd {
		case "HELLO":
			fmt.Println(`{"eventType":"hello","message":"OK","protocolVersion":1}`)
		case "START_SYNC":
			fmt.Println(`{"eventType":"start_sync","message":"OK"}`)
			fmt.Println(`{"eventType":"add","port":{"address":"no-props","protocol":"fake"}}`)
			fmt.Println(`{"eventType":"add","port":{"address":"props","protocol":"fake","properties":{"key":"value"}}}`)
		case "QUIT":
			fmt.Println(`{"eventType":"quit","message":"OK"}`)
			os.Exit(0)
		}
	}
	os.Exit(0)
}

func TestBoardListPortWithoutProperties(t *testing.T) {
	t.Setenv("ARDUINO_CLI_TEST_FAKE_DISCOVERY", "1")
	t.Setenv("ARDUINO_DIRECTORIES_DATA", t.TempDir())
	t.Setenv("ARDUINO_DIRECTORIES_DOWNLOADS", t.TempDir())
	t.Setenv("ARDUINO_DIRECTORIES_USER", t.TempDir())
	testExecutable, err := os.Executable()
	require.NoError(t, err)

	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	srv := NewArduinoCoreServer()
	created, err := srv.Create(ctx, &rpc.CreateRequest{})
	require.NoError(t, err)
	inst := created.GetInstance()
	defer srv.Destroy(context.Background(), &rpc.DestroyRequest{Instance: inst})

	pme, release, err := instances.GetPackageManagerExplorer(inst)
	require.NoError(t, err)
	dm := pme.DiscoveryManager()
	release()
	require.NoError(t, dm.Add("fake", testExecutable, "-test.run=^TestFakeDiscoveryProcess$"))
	defer dm.Clear()

	expected := map[string]map[string]string{
		"no-props": {},
		"props":    {"key": "value"},
	}

	// Test BoardListWatch
	stream, watch := BoardListWatchProxyToChan(ctx)
	go srv.BoardListWatch(&rpc.BoardListWatchRequest{Instance: inst, SkipCloudApiForBoardDetection: true}, stream)
	watched := map[string]map[string]string{}
	for len(watched) < len(expected) {
		ev, ok := <-watch
		require.True(t, ok, "timeout waiting for ports")
		require.Equal(t, "add", ev.GetEventType())
		require.Empty(t, ev.GetError())
		watched[ev.GetPort().GetPort().GetAddress()] = ev.GetPort().GetPort().GetProperties()
	}
	require.Equal(t, expected, watched)

	// Test BoardList
	resp, err := srv.BoardList(ctx, &rpc.BoardListRequest{Instance: inst, SkipCloudApiForBoardDetection: true})
	require.NoError(t, err)
	require.Empty(t, resp.GetWarnings())
	listed := map[string]map[string]string{}
	for _, port := range resp.GetPorts() {
		listed[port.GetPort().GetAddress()] = port.GetPort().GetProperties()
	}
	require.Equal(t, expected, listed)
}
