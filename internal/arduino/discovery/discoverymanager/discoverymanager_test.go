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

package discoverymanager

import (
	"strconv"
	"testing"
	"time"

	discovery "github.com/arduino/pluggable-discovery-protocol-handler/v2"
	"github.com/stretchr/testify/require"
)

func TestCloseWatcherWithUnreadEvents(t *testing.T) {
	dm := New("test")

	// Simulate a discovery with more active ports than the capacity of the watcher feed
	ports := map[string]*discovery.Event{}
	for i := range 40 {
		address := strconv.Itoa(i)
		ports[address] = &discovery.Event{
			Type:        "add",
			Port:        &discovery.Port{Address: address, Protocol: "test"},
			DiscoveryID: "test",
		}
	}
	dm.watchersCache["test"] = ports

	watcher, err := dm.Watch()
	require.NoError(t, err)

	// Wait until the feed is full, without reading from it
	feed := watcher.Feed()
	require.Eventually(t, func() bool { return len(feed) == cap(feed) }, 5*time.Second, time.Millisecond)

	closed := make(chan struct{})
	go func() {
		watcher.Close()
		close(closed)
	}()
	select {
	case <-closed:
	case <-time.After(5 * time.Second):
		require.FailNow(t, "deadlock closing a watcher with unread events")
	}

	// The DiscoveryManager must still be usable
	require.Len(t, dm.List(), 40)
}
