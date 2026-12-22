package main

// The status of the region the avatar is in, gathered from what a
// viewer is told, and how long it has been up, which a viewer is not.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/quark-idlemind/slgo/internal/session"
	"github.com/quark-idlemind/slgo/msg"
	"github.com/quark-idlemind/slgo/sl"
)

var regionCommands = map[string]*command{
	"region": {
		params:   "[SECTION...]",
		flags:    func() any { return new(regionOptions) },
		brief:    "the status of the region this avatar is in: estate, simulator, load, limits, rules, and uptime",
		keywords: "region status uptime up since restart restarted how long running server version simulator host estate name lag rules flags damage fly push sandbox",
		man:      "region",
		run:      cmdRegion,
	},
}

// regionOptions is what region was asked for.
type regionOptions struct {
	All  bool `getopt:"--all -a   every section, uptime included, which runs a script"`
	Help bool `getopt:"--help -h  show what this command takes"`
}

// regionSection is one part of what region prints.
type regionSection struct {
	name  string
	print func(*regionReport, context.Context)
}

// regionSections are the sections in the order they are printed.
var regionSections = []regionSection{
	{"uptime", (*regionReport).uptime},
	{"estate", (*regionReport).estate},
	{"simulator", (*regionReport).simulator},
	{"load", (*regionReport).load},
	{"limits", (*regionReport).limits},
	{"rules", (*regionReport).rules},
}

// regionReport is one run of the command: what was asked for once and
// is read by several sections.
type regionReport struct {
	sh     *Shell
	out    io.Writer
	region *sl.Region

	// asked says the region was sent RequestRegionInfo, and details and
	// detailsErr what came of it.
	asked      bool
	details    *sl.RegionDetails
	detailsErr error

	// script says that uptime was asked for, and so may run one.
	script bool
}

func cmdRegion(ctx context.Context, sh *Shell, out io.Writer, args []string) error {
	var o regionOptions
	names, done, err := subOptions("region", &o, out, args)
	if err != nil || done {
		return err
	}
	if o.All && len(names) > 0 {
		return usageError("region", "--all and a SECTION are two different lists")
	}
	var known []string
	for _, s := range regionSections {
		known = append(known, s.name)
	}
	for _, n := range names {
		if !slices.Contains(known, n) {
			return usageError("region", fmt.Sprintf("no section is called %q; they are %s",
				n, strings.Join(known, ", ")))
		}
	}

	r, err := sh.s.Region(ctx)
	if err != nil {
		return err
	}
	rep := &regionReport{sh: sh, out: out, region: r,
		script: o.All || slices.Contains(names, "uptime")}
	x, y := msg.GridCoords(r.Handle)
	fmt.Fprintf(out, "%s (%d, %d)\n", r.Name, x, y)
	for _, s := range regionSections {
		if len(names) == 0 || slices.Contains(names, s.name) {
			s.print(rep, ctx)
		}
		// A section that could not be had is a line, but one cut short
		// by the caller ends the command.
		if ctx.Err() != nil {
			return ctx.Err()
		}
	}
	return nil
}

// line prints one labeled line.
func (r *regionReport) line(label, format string, args ...any) {
	fmt.Fprintf(r.out, "  %-11s %s\n", label, fmt.Sprintf(format, args...))
}

// ask is what the region says about itself when asked, asked for once
// however many sections want it.
func (r *regionReport) ask(ctx context.Context) (*sl.RegionDetails, error) {
	if !r.asked {
		r.asked = true
		ctx, cancel := context.WithTimeout(ctx, lookDetailsWait)
		defer cancel()
		r.details, r.detailsErr = r.sh.s.RegionDetails(ctx)
	}
	return r.details, r.detailsErr
}

// uptime says how long the region has been up when a script may be run
// to find out, and otherwise how to have one run.
// Why: doc/simstats.md#how-long-a-region-has-been-up
func (r *regionReport) uptime(ctx context.Context) {
	if !r.script {
		r.line("uptime", `not told to a viewer; "region uptime" runs a script to ask`)
		return
	}
	start, now, err := regionStart(ctx, r.sh.s)
	if err != nil {
		r.line("uptime", "not known: %v", err)
		return
	}
	r.line("uptime", "%s, since %s", upText(now.Sub(start)), start.Local().Format("2006-01-02 15:04:05 MST"))
}

func (r *regionReport) estate(ctx context.Context) {
	e, err := r.sh.s.Estate(ctx)
	d, derr := r.ask(ctx)
	number := ""
	if derr == nil {
		number = fmt.Sprintf(" (%d)", d.EstateID)
	}
	if err != nil {
		r.line("estate", "the region did not name it%s: %v", number, err)
	} else {
		r.line("estate", "%s%s", e.Name, number)
		if !e.Owner.IsZero() {
			r.sh.s.Names(ctx, []msg.UUID{e.Owner}, 3*time.Second)
			r.line("owner", "%s", r.sh.s.NameOr(e.Owner))
		}
	}
	r.line("product", "%s", r.region.ProductName)
	r.line("rating", "%s", sl.AccessName(r.region.Access))
}

func (r *regionReport) simulator(ctx context.Context) {
	r.line("version", "%s", r.sh.s.Info().Channel)
	if f, err := r.sh.s.Features(ctx); err != nil {
		r.line("host", "not known: %v", err)
	} else if h := f.HostName(); h != "" {
		r.line("host", "%s", h)
	}
}

// load is the newest of the simulator's reports; simstats has the rest
// of it, and the averages.
func (r *regionReport) load(ctx context.Context) {
	st, err := r.sh.s.SimStats(ctx)
	switch {
	case err != nil:
		r.line("load", "not known: %v", err)
		return
	case len(st.Samples) == 0:
		r.line("load", "the simulator has not reported yet; it does every two seconds")
		return
	}
	for _, l := range []struct {
		label string
		id    sl.StatID
		unit  string
	}{
		{"dilation", sl.StatTimeDilation, ""},
		{"physics", sl.StatPhysicsFPS, " frames a second"},
		{"spare", sl.StatSpareTime, " ms a frame"},
		{"scripts", sl.StatActiveScripts, " active"},
		{"scripts run", sl.StatScriptsRun, "%"},
	} {
		if v, ok := st.Latest(l.id); ok {
			r.line(l.label, "%s%s", statText(v), l.unit)
		}
	}
	r.count(st, "avatars", sl.StatAgents, func() uint32 {
		if d, err := r.ask(ctx); err == nil {
			return d.AgentLimit
		}
		return 0
	})
	r.count(st, "objects", sl.StatObjects, func() uint32 { return r.region.ObjectCapacity })
}

// count prints how many of something there are and, where it is known,
// how many there may be.
func (r *regionReport) count(st *sl.SimStats, label string, id sl.StatID, most func() uint32) {
	v, ok := st.Latest(id)
	if !ok {
		return
	}
	if m := most(); m > 0 {
		r.line(label, "%s of %d", statText(v), m)
		return
	}
	r.line(label, "%s", statText(v))
}

func (r *regionReport) limits(ctx context.Context) {
	d, err := r.ask(ctx)
	if err != nil {
		r.line("limits", "the region did not describe itself: %v", err)
		return
	}
	r.line("bonus", "%.2fx objects", d.ObjectBonus)
	r.line("water", "%.1fm", d.WaterHeight)
	r.line("terrain", "raise %.1fm, lower %.1fm", d.TerrainRaiseLimit, d.TerrainLowerLimit)
	if c := d.Chat; c != nil {
		r.line("chat", "whisper %sm, say %sm, shout %sm", statText(float64(c.Whisper)),
			statText(float64(c.Normal)), statText(float64(c.Shout)))
	}
}

// rules prints the region's flags as what is allowed and what is not,
// and what of the simulator has been switched off.  They are the
// region's; a parcel may forbid more.
func (r *regionReport) rules(ctx context.Context) {
	f := r.region.Extended
	if f == 0 {
		f = uint64(r.region.Flags)
	}
	var allowed, blocked []string
	for _, l := range []struct {
		what string
		ok   bool
	}{
		{"damage", f&sl.RegionAllowDamage != 0},
		{"flying", f&sl.RegionBlockFly == 0},
		{"pushing", f&sl.RegionRestrictPush == 0},
		{"direct teleport", f&sl.RegionAllowDirectTeleport != 0},
		{"terraforming", f&sl.RegionBlockTerraform == 0},
		{"land resale", f&sl.RegionBlockLandResell == 0},
		{"voice", f&sl.RegionAllowVoice != 0},
		{"bots", f&sl.RegionDenyBots == 0},
	} {
		if l.ok {
			allowed = append(allowed, l.what)
		} else {
			blocked = append(blocked, l.what)
		}
	}
	if len(allowed) > 0 {
		r.line("allowed", "%s", strings.Join(allowed, ", "))
	}
	if len(blocked) > 0 {
		r.line("blocked", "%s", strings.Join(blocked, ", "))
	}
	var off []string
	for _, l := range []struct {
		what string
		bits uint64
	}{
		{"scripts", sl.RegionSkipScripts | sl.RegionEstateSkipScripts},
		{"collisions", sl.RegionSkipCollisions},
		{"physics", sl.RegionSkipPhysics},
	} {
		if f&l.bits != 0 {
			off = append(off, l.what)
		}
	}
	if len(off) == 0 {
		off = []string{"nothing"}
	}
	r.line("stopped", "%s", strings.Join(off, ", "))
	sandbox := "no"
	if f&sl.RegionSandbox != 0 {
		sandbox = "yes"
	}
	r.line("sandbox", "%s", sandbox)
}

// Asking a script how long the region has been up.
const (
	// uptimeScript is the name slrun uses in the same objects, so that
	// this replaces its script rather than leaving another beside it.
	uptimeScript = "slrun"
	uptimeWait   = 15 * time.Second // for a free object
	uptimeRun    = 30 * time.Second // for the script to answer
)

// regionStart runs a one-line script in one of the avatar's auto
// objects and returns when the region started and the simulator's own
// time, both from the simulator's clock.  A variable so that a test can
// answer without a grid that compiles LSL.
var regionStart = func(ctx context.Context, s *sl.Session) (start, now time.Time, err error) {
	a, err := session.UseAutoHere(ctx, s, 1, uptimeWait)
	if err != nil {
		return start, now, err
	}
	defer a.Release()

	// Marked for this run: the object may still hold somebody else's
	// script, talking.
	mark := "uptime-" + strconv.FormatInt(time.Now().UnixNano(), 36)
	res, err := s.Run(ctx, sl.Script{
		In: a.Objects[0], Name: uptimeScript, Source: uptimeSource(mark),
		Done: mark, Timeout: uptimeRun,
	})
	switch {
	case err != nil:
		return start, now, err
	case !res.Compiled:
		return start, now, fmt.Errorf("the script would not compile: %s", strings.Join(res.Errors, "; "))
	case res.Fault != nil:
		return start, now, errors.New(res.Fault.String())
	case res.Blocked != "":
		return start, now, errors.New(res.Blocked)
	}
	for _, l := range res.Said() {
		if strings.Contains(l, mark) {
			return parseUptime(l, mark)
		}
	}
	return start, now, fmt.Errorf("the script did not answer within %v", uptimeRun)
}

func uptimeSource(mark string) string {
	return fmt.Sprintf(`default
{
    state_entry()
    {
        llOwnerSay("%s " + llGetEnv("region_start_time") + " " + (string)llGetUnixTime());
    }
}
`, mark)
}

// parseUptime reads what the script said: the mark, when the region
// started and what the time is, in unix seconds.
func parseUptime(line, mark string) (start, now time.Time, err error) {
	f := strings.Fields(line)
	if len(f) != 3 || f[0] != mark {
		return start, now, fmt.Errorf("the script answered %q", line)
	}
	from, err1 := strconv.ParseInt(f[1], 10, 64)
	to, err2 := strconv.ParseInt(f[2], 10, 64)
	if err1 != nil || err2 != nil || from <= 0 || to < from {
		return start, now, fmt.Errorf("the script answered %q", line)
	}
	return time.Unix(from, 0), time.Unix(to, 0), nil
}

// upText is a length of time from its largest unit down to seconds:
// "3d 4h 0m 9s".
func upText(d time.Duration) string {
	secs := int64(d / time.Second)
	parts := []struct {
		n    int64
		unit string
	}{{secs / 86400, "d"}, {secs / 3600 % 24, "h"}, {secs / 60 % 60, "m"}, {secs % 60, "s"}}
	var out []string
	for i, p := range parts {
		if p.n > 0 || len(out) > 0 || i == len(parts)-1 {
			out = append(out, fmt.Sprintf("%d%s", p.n, p.unit))
		}
	}
	return strings.Join(out, " ")
}
