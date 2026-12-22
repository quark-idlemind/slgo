package main

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/quark-idlemind/slgo/msg"
	"github.com/quark-idlemind/slgo/sl"
)

// regionShell is a shell in a region that answers everything region
// asks, and that fails the test if a script is run for it.
func regionShell(t *testing.T) *testShell {
	t.Helper()
	x := newTestShell(t)
	x.grid.simStats = aMinuteOfStats(time.Now())
	x.grid.region.ObjectCapacity = 15000
	x.grid.region.Extended = sl.RegionAllowVoice | sl.RegionBlockFly | sl.RegionSkipPhysics | sl.RegionSandbox
	x.grid.ServeCap(t, "SimulatorFeatures", func(rw http.ResponseWriter, _ *http.Request) {
		rw.Write([]byte(`<llsd><map><key>HostName</key><string>simhost-example</string></map></llsd>`))
	})
	x.grid.onSend = func(m msg.Message) {
		switch m := m.(type) {
		case *msg.EstateCovenantRequest:
			r := &msg.EstateCovenantReply{}
			r.Data.EstateName = []byte("Example Estate\x00")
			r.Data.EstateOwnerID = testSomebody
			x.grid.Relay(t, r)
		case *msg.UUIDNameRequest:
			r := &msg.UUIDNameReply{}
			for _, b := range m.UUIDNameBlock {
				r.UUIDNameBlock = append(r.UUIDNameBlock, msg.UUIDNameReply_UUIDNameBlock{
					ID: b.ID, FirstName: []byte("Example\x00"), LastName: []byte("Resident\x00")})
			}
			x.grid.Relay(t, r)
		}
	}
	answerUptime(t, func() (time.Time, time.Time, error) {
		t.Error("a script was run that nobody asked for")
		return time.Time{}, time.Time{}, errors.New("not asked for")
	})
	return x
}

// answerUptime stands in for the script.
func answerUptime(t *testing.T, fn func() (time.Time, time.Time, error)) {
	was := regionStart
	regionStart = func(context.Context, *sl.Session) (time.Time, time.Time, error) { return fn() }
	t.Cleanup(func() { regionStart = was })
}

func wantLines(t *testing.T, got string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(got, w) {
			t.Errorf("region should print %q:\n%s", w, got)
		}
	}
}

func TestRegionPrintsWhatAViewerIsToldAndRunsNoScript(t *testing.T) {
	x := regionShell(t)
	wantLines(t, x.do(t, "region"),
		"Test Region (",
		`  uptime      not told to a viewer; "region uptime"`,
		"  estate      Example Estate (",
		"  owner       Example Resident",
		"  product     Estate / Full Region",
		"  rating      general",
		"  host        simhost-example",
		"  dilation    0.7480",
		"  avatars     3 of 40",
		"  objects     6120 of 15000",
		"  bonus       1.50x objects",
		"  allowed     pushing, terraforming, land resale, voice, bots",
		"  blocked     damage, flying, direct teleport",
		"  stopped     physics",
		"  sandbox     yes")
}

func TestRegionPrintsOnlyTheSectionsNamed(t *testing.T) {
	x := regionShell(t)
	got := x.do(t, "region rules load")
	wantLines(t, got, "Test Region (", "  dilation", "  allowed")
	for _, not := range []string{"uptime", "estate", "host", "bonus"} {
		if strings.Contains(got, "  "+not) {
			t.Errorf("region rules load printed %q:\n%s", not, got)
		}
	}
	if strings.Index(got, "dilation") > strings.Index(got, "allowed") {
		t.Errorf("the sections are out of order:\n%s", got)
	}
	wantLines(t, x.do(t, "region bogus"), `no section is called "bogus"`, "uptime, estate, simulator, load, limits, rules")
	wantLines(t, x.do(t, "region -a load"), "two different lists")
}

func TestRegionUptimeIsAskedOfAScript(t *testing.T) {
	x := regionShell(t)
	start := time.Unix(1000000000, 0)
	answerUptime(t, func() (time.Time, time.Time, error) {
		return start, start.Add(76*time.Hour + 12*time.Minute + 9*time.Second), nil
	})
	want := "  uptime      3d 4h 12m 9s, since " + start.Local().Format("2006-01-02 15:04:05")
	wantLines(t, x.do(t, "region uptime"), want)
	wantLines(t, x.do(t, "region -a"), want, "  sandbox")

	answerUptime(t, func() (time.Time, time.Time, error) {
		return time.Time{}, time.Time{}, errors.New("scripts are stopped")
	})
	wantLines(t, x.do(t, "region -a"), "  uptime      not known: scripts are stopped", "  sandbox")
}

// TestRegionCarriesOnWhenThingsDoNotAnswer: each costs its own lines.
func TestRegionCarriesOnWhenThingsDoNotAnswer(t *testing.T) {
	x := regionShell(t)
	x.grid.regionSilent = true
	x.grid.simStats = nil
	x.grid.simStatsErr = errors.New("the daemon went away")
	x.s.SetOptions(sl.Options{RegionInfoTimeout: 300 * time.Millisecond})
	wantLines(t, x.do(t, "region"),
		"  estate      Example Estate\n",
		"  load        not known: the daemon went away",
		"  limits      the region did not describe itself",
		"  sandbox     yes")

	x.grid.regionErr = errors.New("the handshake never arrived")
	wantLines(t, x.do(t, "region"), "the handshake never arrived")
}

func TestParseUptime(t *testing.T) {
	start, now, err := parseUptime("m 1000 5000", "m")
	if err != nil || start.Unix() != 1000 || now.Unix() != 5000 {
		t.Errorf("got %v %v %v", start, now, err)
	}
	// An empty start is what a grid without the key answers, and 0 is
	// what a simulator that does not know does.
	for _, bad := range []string{"m  5000", "m 0 5000", "m 5000 1000", "m x 5000", "other 1 2"} {
		if _, _, err := parseUptime(bad, "m"); err == nil {
			t.Errorf("%q was taken as an answer", bad)
		}
	}
}

func TestUpText(t *testing.T) {
	for d, want := range map[time.Duration]string{
		0:                             "0s",
		61 * time.Second:              "1m 1s",
		time.Hour:                     "1h 0m 0s",
		49*time.Hour + 30*time.Second: "2d 1h 0m 30s",
	} {
		if got := upText(d); got != want {
			t.Errorf("upText(%v) = %q, want %q", d, got, want)
		}
	}
}
