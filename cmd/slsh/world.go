package main

// What is outside inventory: where the avatar is, who else is there,
// and what the simulator will tell you about itself.

import (
	"context"
	"fmt"
	"io"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/quark-idlemind/slgo/agent"
	"github.com/quark-idlemind/slgo/msg"
	"github.com/quark-idlemind/slgo/sl"
)

// neighbors is held in a variable so that both spellings can share it.
var neighbors = &command{
	params:   "[on|off]",
	flags:    func() any { return new(helpOnly) },
	brief:    "the circuits held to the regions around this one, which walking over a border needs",
	keywords: "border crossing adjacent regions circuits walk cross region edge sim",
	man:      "neighbors",
	run:      cmdNeighbors,
}

var worldCommands = map[string]*command{
	"where": {
		flags:    func() any { return new(helpOnly) },
		brief:    "the region and position this avatar is at",
		keywords: "location position coordinates current region sim",
		man:      "where",
		run:      cmdWhere,
	},
	"who": {
		params:   "[am i]",
		flags:    func() any { return new(helpOnly) },
		brief:    "who else is in the region, nearest first, or who this avatar is",
		keywords: "nearby people avatars around near me close region list others distance whoami my own avatar name",
		man:      "who",
		run:      cmdWho,
	},
	"look": {
		flags:    func() any { return new(helpOnly) },
		brief:    "what the simulator said about the region",
		keywords: "region information describe owner water height rating access product estate agent limit avatars object bonus terraform terrain limits",
		man:      "look",
		run:      cmdLook,
	},
	"parcel": {
		params:   "[X,Y]",
		flags:    func() any { return new(parcelOptions) },
		brief:    "the land under this avatar, or under a point in this region",
		keywords: "land parcel owner who owns plot property prim allowance permissions build fly scripts stream",
		man:      "parcel",
		run:      cmdParcel,
	},
	"landmark": {
		params:   "[NAME]",
		flags:    func() any { return new(landmarkOptions) },
		brief:    "the landmarks in inventory, where one goes, going there, and going home or setting it",
		keywords: "home set home go home landmarks places favorite bookmark location teleport saved place create make",
		man:      "landmark",
		run:      cmdLandmark,
	},
	"map": {
		flags:    func() any { return new(mapOptions) },
		brief:    "a picture of who is around this avatar, or of the whole region",
		keywords: "picture radar minimap avatars around nearby positions direction draw",
		man:      "map",
		run:      cmdMap,
	},
	"regions": {
		params:   "NAME",
		flags:    func() any { return new(regionsOptions) },
		brief:    "find regions on the grid's map by the start of a name",
		keywords: "search find region sim location grid map coordinates name",
		man:      "regions",
		run:      cmdRegions,
	},
	// "neighbors" is the same command spelled the other way.
	"neighbors":  neighbors,
	"neighbours": neighbors,
	"caps": {
		params:   "[TEXT]",
		flags:    func() any { return new(helpOnly) },
		brief:    "the capabilities this session was granted",
		keywords: "capabilities services http urls session granted grid what is allowed",
		man:      "caps",
		run:      cmdCaps,
	},
	"features": {
		params:   "[TEXT]",
		flags:    func() any { return new(helpOnly) },
		brief:    "what the simulator says it supports",
		keywords: "simulator region supports mesh upload attachment limit group limit voice server",
		man:      "features",
		run:      cmdFeatures,
	},
	"lsl": {
		params:   "[TEXT]",
		flags:    func() any { return new(lslOptions) },
		brief:    "the LSL this simulator implements: functions, constants, events, types",
		keywords: "lsl scripting language functions constants events reference syntax script",
		man:      "lsl",
		run:      cmdLSL,
	},
	"worn": {
		params:   "[TEXT]",
		flags:    func() any { return new(wornOptions) },
		brief:    "the objects being worn, and where; -l for the ids",
		keywords: "wearing attachments attached clothing outfit what have on body parts hud",
		man:      "worn",
		run:      cmdWorn,
	},
	"objects": {
		params:   "[TEXT]",
		flags:    func() any { return new(objectsOptions) },
		brief:    "the objects the region has described; -c for the prims inside each",
		keywords: "list objects prims nearby around region scan search rezzed things owner who owns",
		man:      "objects",
		run:      cmdObjects,
	},
}

func cmdWhere(ctx context.Context, sh *Shell, out io.Writer, args []string) error {
	var o helpOnly
	args, done, err := subOptions("where", &o, out, args)
	if err != nil || done {
		return err
	}
	p, err := sh.s.Where(ctx)
	if err != nil {
		return err
	}
	fmt.Fprintln(out, positionLine(p))

	// What the avatar is sitting on, when it is sitting on anything.
	//
	// It belongs here because a seated avatar's position is not a
	// place it walked to: a sit picks the avatar up and puts it on the
	// seat from as much as ten meters away, so the coordinates above
	// are the seat's doing and the line saying so is what explains
	// them.  The same shape "sit" prints, since it is the same fact.
	//
	// Nothing when standing, and it costs little then either: the
	// agent's own posture says whether the avatar is sitting, and the
	// listing that names the seat is read only when there is one.
	// Neither asks the region anything.
	//
	// A failure is printed rather than returned.  Where the avatar is
	// standing is the answer to "where", and losing it because the
	// seat could not be named would be the wrong way round.
	switch seat, err := sh.s.Seat(ctx); {
	case err != nil:
		fmt.Fprintf(out, "(whether it is sitting on anything is not known: %v)\n", err)
	case seat != nil:
		fmt.Fprintf(out, "sitting on %s\n", seat)
	}

	if !p.ActiveGroup.IsZero() {
		// Named where a name is to be had.  The key is what everything
		// else takes and stays in the line for that reason, but it is
		// the name that says whether this is the group the land wants,
		// which is the question anybody reading this line has.
		fmt.Fprintf(out, "acting as group %s\n",
			describeGroup(nameOfGroup(p.Groups, p.ActiveGroup), p.ActiveGroup))
	}
	stateLines(out, p)
	return nil
}

// stateLines prints what the simulator has said about the avatar that
// is not where it is: the controls scripts hold, and its health as a
// whole number as the viewer's status bar shows it.  Each line is there
// only when it says something, and health only when it is known and
// below full.
// Why: doc/avatar-state.md
func stateLines(out io.Writer, p *sl.Presence) {
	if p.ScriptControlsTaken != 0 {
		fmt.Fprintf(out, "  controls taken by a script: %s\n", agent.ControlWords(p.ScriptControlsTaken))
	}
	if p.ScriptControlsPassedOn != 0 {
		fmt.Fprintf(out, "  controls taken by a script and passed on: %s\n", agent.ControlWords(p.ScriptControlsPassedOn))
	}
	if p.HealthKnown && p.Health < 100 {
		fmt.Fprintf(out, "  health %d%%\n", int(p.Health))
	}
}

func cmdWho(ctx context.Context, sh *Shell, out io.Writer, args []string) error {
	var o helpOnly
	args, done, err := subOptions("who", &o, out, args)
	if err != nil || done {
		return err
	}
	if len(args) > 0 {
		if !strings.EqualFold(strings.Join(args, " "), "am i") {
			return usageError("who", `it lists who is in range, and "who am i" names this avatar`)
		}
		// Known since login, so it needs nothing from the region, and
		// the last listing keeps its numbers.
		fmt.Fprintln(out, sh.s.Info().AvatarName)
		return nil
	}
	ps, err := sh.s.Nearby(ctx)
	if err != nil {
		return err
	}
	if len(ps) == 0 {
		fmt.Fprintln(out, "nobody else is in range")
		return nil
	}
	listed := make([]person, 0, len(ps))
	for i, p := range ps {
		far := fmt.Sprintf("%6.1fm", p.Distance)
		if p.Distance < 0 {
			// Sitting on something this session has not been told
			// about, so not somewhere it can say.
			far = "     ? "
		}
		fmt.Fprintf(out, "%2d  %-32s %s  %s\n", i+1, p.Name, far, p.ID)
		listed = append(listed, person{ID: p.ID, Name: p.Name})
	}
	sh.setListed(listed)
	return nil
}

// lookDetailsWait is how long look waits for the region to describe
// itself: the one answer measured took 115 ms, and look is not worth
// holding up for longer than this on a region that stays silent.
const lookDetailsWait = 3 * time.Second

func cmdLook(ctx context.Context, sh *Shell, out io.Writer, args []string) error {
	var o helpOnly
	args, done, err := subOptions("look", &o, out, args)
	if err != nil || done {
		return err
	}
	r, err := sh.s.Region(ctx)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "%s\n", r.Name)
	fmt.Fprintf(out, "  id       %s\n", r.ID)
	fmt.Fprintf(out, "  owner    %s\n", r.Owner)
	// In the same words "regions" uses.  It is one datum, and the two
	// commands are run one after the other: a "21" here beside a
	// "moderate" there reads as two different facts.
	fmt.Fprintf(out, "  access   %s\n", sl.AccessName(r.Access))
	fmt.Fprintf(out, "  water    %.1fm\n", r.WaterHeight)
	fmt.Fprintf(out, "  product  %s\n", r.ProductName)
	// From the region's reports rather than its handshake, so not for
	// the first two seconds in a region.
	if r.ObjectCapacity > 0 {
		fmt.Fprintf(out, "  capacity %d objects\n", r.ObjectCapacity)
	}
	// Asked for, since the region says these only when asked.  A region
	// that does not answer costs these lines and nothing else, after at
	// most lookDetailsWait rather than the session's whole timeout.
	// Why: doc/simstats.md#what-a-region-says-about-itself-regioninfo
	ask, cancel := context.WithTimeout(ctx, lookDetailsWait)
	d, err := sh.s.RegionDetails(ask)
	cancel()
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		fmt.Fprintf(out, "  details  the region did not describe itself: %v\n", err)
	} else {
		fmt.Fprintf(out, "  agents   up to %d\n", d.AgentLimit)
		fmt.Fprintf(out, "  bonus    %.2fx objects\n", d.ObjectBonus)
		fmt.Fprintf(out, "  terrain  raise %.1fm, lower %.1fm\n", d.TerrainRaiseLimit, d.TerrainLowerLimit)
	}
	if n, err := sh.s.Known(ctx); err == nil {
		fmt.Fprintf(out, "  objects  %d described so far\n", n)
	}
	return nil
}

// regionsOptions is what regions was asked for.
type regionsOptions struct {
	Wait int  `getopt:"--wait -w=SECONDS  how long to give the map to answer [15]"`
	Help bool `getopt:"--help -h          show what this command takes"`
}

// cmdRegions says where a region is, for a region the avatar is not in.
//
// It is "look" asked about somewhere else, and it can say much less:
// what the map answers with is a position, a maturity rating and a
// handle, because the rest of the block -- how many people are there,
// what the region allows, where the water is -- came back zero for every
// region on every run (see the head of sl/worldmap.go).
//
// Plural, because the search is by prefix and a listing is what comes
// back: "Sandbox" finds thirty-three regions and none of them is called
// Sandbox, and an exact name is one row among however many begin with
// it.  Picking the closest match would be this command deciding which of
// thirty-three places somebody meant, and doing it silently.
//
// The handle is in the line because it is the number a teleport is
// addressed to, and nothing else in the shell will tell anybody what it
// is.
func cmdRegions(ctx context.Context, sh *Shell, out io.Writer, args []string) error {
	var o regionsOptions
	args, done, err := subOptions("regions", &o, out, args)
	if err != nil || done {
		return err
	}
	if len(args) == 0 {
		return usageError("regions")
	}
	// Joined with spaces: a region name has them in it, and quoting one
	// at a prompt is a thing to have to remember.
	found, err := sh.s.FindRegions(ctx, strings.Join(args, " "),
		time.Duration(o.Wait)*time.Second)
	if err != nil {
		return err
	}
	printRegions(out, found)
	return nil
}

// printRegions writes what the map answered, a region to a line.
//
// Shared rather than copied, because tp prints the same listing when a
// name matched several and it has to be the same listing: somebody
// reading a refusal and then running regions to look again should not be
// shown the same rows in two different shapes.
func printRegions(out io.Writer, found []sl.MapRegion) {
	for _, r := range found {
		fmt.Fprintf(out, "%-32s %5d, %-5d %-9s %d\n",
			r.Name, r.X, r.Y, sl.AccessName(r.Access), r.Handle)
	}
}

// cmdNeighbors says what circuits this session holds to the regions
// around it, and turns them on and off.
//
// It is the one command here that costs the daemon something lasting:
// on is a socket and a share of the traffic per neighboring region --
// four around Pelmar Reach, up to eight anywhere -- held for as long as it
// is on.  That is why it is off unless somebody says so, and why the
// state is printed after a change rather than the change being silent.
//
// The argument is a word and not a flag.  "neighbors on" reads as the
// sentence somebody means, where "neighbors --set" would be a flag
// whose value is the whole of the command.
func cmdNeighbors(ctx context.Context, sh *Shell, out io.Writer, args []string) error {
	var o helpOnly
	args, done, err := subOptions("neighbors", &o, out, args)
	if err != nil || done {
		return err
	}
	if len(args) > 1 {
		return usageError("neighbors")
	}

	var n *sl.Neighbours
	if len(args) == 1 {
		// Nothing else is accepted, and "yes" is not a synonym here.
		// Anything this took as a word it did not understand would be
		// a session left as it was by a command that looked like it
		// had changed it.
		switch strings.ToLower(args[0]) {
		case "on":
			n, err = sh.s.SetNeighbours(ctx, true)
		case "off":
			n, err = sh.s.SetNeighbours(ctx, false)
		default:
			return usageError("neighbors",
				fmt.Sprintf("%q is neither on nor off", args[0]))
		}
	} else {
		n, err = sh.s.Neighbours(ctx)
	}
	if err != nil {
		return err
	}
	printNeighbors(out, n)
	return nil
}

// printNeighbors writes the state and then a circuit to a line.
//
// It follows printRegions' shape, for the reason printRegions is shared
// with tp: these are regions, and somebody who has just run regions
// should not have to read a second layout to learn the same kind of
// fact.  The name and the square come first because they are what says
// WHICH region; the handle is left out entirely, where regions prints
// it, because nothing is addressed by a neighbor's handle -- a border
// is walked over rather than typed at.
//
// On with nothing held is said as "not yet" rather than as not being
// near a border: an avatar in the middle of a region is offered its
// edges too, and the first circuit is slow to come.  See
// man/neighbors.md.
// Why: doc/slsh.md#neighbors-on-and-no-circuit-yet
func printNeighbors(out io.Writer, n *sl.Neighbours) {
	switch {
	case !n.On:
		fmt.Fprintln(out, "neighbors are off; this avatar cannot walk over a border")
		return
	case len(n.Held) == 0:
		fmt.Fprintln(out, "neighbors are on; no circuit is open yet, "+
			"and the first offer can take a minute to come round")
		return
	}
	fmt.Fprintf(out, "neighbors are on, %d %s held\n",
		len(n.Held), plural(len(n.Held), "circuit", "circuits"))
	for _, c := range n.Held {
		x, y := msg.GridCoords(c.Handle)
		name := c.Name
		switch {
		case !c.Handshook:
			// The name arrives in the handshake, so a circuit
			// without one has none to print.  No handshake, even
			// twice running, is not an offer that came to nothing;
			// Heard is what says the circuit is alive.
			// Why: doc/slsh.md#a-neighbor-with-no-handshake
			name = "(no handshake yet)"
		case name == "":
			name = "(unnamed)"
		}
		// The address column is eighteen because that is what a
		// simulator's address measures: a dotted quad and a port, and
		// the ordinary ones here are seventeen or eighteen
		// ("203.0.113.11:13032" is eighteen).  A fifteen-character
		// quad reaches twenty-one and pads out rather than being cut,
		// so the rare long one grows the line instead of losing an
		// address.  The row is then 72 to 75 columns, which still has
		// room for the four spaces man puts in front of the copy of it
		// in neighbors.md.
		fmt.Fprintf(out, "%-32s %5d, %-5d %-18s %d heard\n", name, x, y, c.Addr, c.Heard)
	}
}

func cmdCaps(ctx context.Context, sh *Shell, out io.Writer, args []string) error {
	var o helpOnly
	args, done, err := subOptions("caps", &o, out, args)
	if err != nil || done {
		return err
	}
	want := ""
	if len(args) > 0 {
		want = strings.ToLower(args[0])
	}
	caps := append([]string(nil), sh.s.Info().Caps...)
	sort.Strings(caps)
	for _, c := range caps {
		if want == "" || strings.Contains(strings.ToLower(c), want) {
			fmt.Fprintln(out, c)
		}
	}
	return nil
}

func cmdFeatures(ctx context.Context, sh *Shell, out io.Writer, args []string) error {
	var o helpOnly
	args, done, err := subOptions("features", &o, out, args)
	if err != nil || done {
		return err
	}
	f, err := sh.s.Features(ctx)
	if err != nil {
		return err
	}
	want := ""
	if len(args) > 0 {
		want = strings.ToLower(args[0])
	}
	for _, n := range f.Names() {
		if want != "" && !strings.Contains(strings.ToLower(n), want) {
			continue
		}
		switch v := f.Raw[n].(type) {
		case map[string]any:
			keys := make([]string, 0, len(v))
			for k := range v {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			fmt.Fprintf(out, "%-30s %v\n", n, keys)
		default:
			fmt.Fprintf(out, "%-30s %v\n", n, v)
		}
	}
	return nil
}

// wornOptions is what worn was asked for.
type wornOptions struct {
	Long bool `getopt:"-l          the item and object ids as well"`
	Help bool `getopt:"--help -h   show what this command takes"`
}

// cmdWorn lists everything the avatar has on.
//
// Two records, and they are not the same record.  The Current Outfit
// folder is what SHOULD be on: a link per worn thing, clothing and
// body parts and attachments alike, written by whatever put them on.
// The region's description of the objects around us is what IS on, and
// covers only attachments, since a shirt is not an object.
//
// Both are listed, and where they disagree the line says so.  They
// disagree in both directions and neither is a mistake in the reading:
//
//   - a thing in the folder the region has not described.  It may have
//     failed to rez at login, which happens; or this session may simply
//     never have been told, since an attachment is announced when it
//     goes on and at login and never again.
//   - a thing the region describes that the folder does not hold.
//     Anything put on by something that did not write the folder is one
//     of those -- wear here writes it, and says so when it cannot -- so
//     it is on the avatar now and will not come back at the next login.
//
// Why: doc/slsh.md#what-worn-used-to-leave-out
func cmdWorn(ctx context.Context, sh *Shell, out io.Writer, args []string) error {
	var o wornOptions
	rest, done, err := subOptions("worn", &o, out, args)
	if err != nil || done {
		return err
	}
	want := ""
	if len(rest) > 0 {
		want = strings.ToLower(strings.Join(rest, " "))
	}

	worn, err := sh.s.WornObjects(ctx)
	if err != nil {
		return err
	}
	// The folder is read on a best effort.  An inventory that has no
	// Current Outfit folder, or one that cannot be read just now, is a
	// reason to list less rather than to refuse: the attachments are
	// still worth having, and the note at the foot says what is
	// missing.
	outfit, outfitErr := sh.s.Outfit(ctx)

	seen := make(map[msg.UUID]*sl.Attached, len(worn))
	for _, a := range worn {
		seen[a.Item] = a
	}

	var rows []wornRow
	inOutfit := make(map[msg.UUID]bool, len(outfit))
	for _, l := range outfit {
		// A link to a folder names the outfit that was put on.  It is
		// bookkeeping and not a thing anybody is wearing.
		if l.Folder {
			continue
		}
		inOutfit[l.Item] = true
		r := wornRow{name: l.Name, item: l.Item}
		switch {
		case l.Wearable:
			r.group, r.order, r.where = groupWearable, int(l.Slot), l.Slot.String()
		case seen[l.Item] != nil:
			a := seen[l.Item]
			r.group, r.order = groupAttached, a.Point
			r.where, r.obj = sl.AttachPointName(a.Point), a.Object.ID
		default:
			r.group, r.order, r.where = groupAttached, notWornOrder, "-"
			r.note = "in the outfit, not described"
			if !l.Found {
				r.note = "in the outfit, and the item is gone"
			}
		}
		rows = append(rows, r)
	}
	var unnamed []msg.UUID
	for _, a := range worn {
		if !inOutfit[a.Item] {
			unnamed = append(unnamed, a.Item)
		}
	}
	names := sh.itemNames(ctx, unnamed)
	for _, a := range worn {
		if inOutfit[a.Item] {
			continue
		}
		name, ok := names[a.Item]
		if !ok {
			name = a.Item.String()
		}
		rows = append(rows, wornRow{
			group: groupAttached, order: a.Point, where: sl.AttachPointName(a.Point),
			name: name, item: a.Item, obj: a.Object.ID,
			note: "not in the outfit, so it will not come back",
		})
	}

	kept := rows[:0]
	for _, r := range rows {
		if want == "" || strings.Contains(strings.ToLower(r.name), want) {
			kept = append(kept, r)
		}
	}
	rows = kept

	// Wearables first, then attachments by where they are worn, so the
	// HUD ones fall together without being asked for.
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].group != rows[j].group {
			return rows[i].group < rows[j].group
		}
		if rows[i].order != rows[j].order {
			return rows[i].order < rows[j].order
		}
		return rows[i].name < rows[j].name
	})

	if len(rows) == 0 {
		if want != "" {
			fmt.Fprintln(out, "nothing worn matched")
		} else {
			fmt.Fprintln(out, "nothing worn")
		}
	}
	for _, r := range rows {
		line := fmt.Sprintf("%-18s %-30s", r.where, r.name)
		if o.Long {
			// The item first: it is the one that does not change.  A
			// worn object is rezzed afresh, with a new key, every time
			// it goes on and every time the avatar logs in, and a
			// wearable has no object at all.
			obj := "-"
			if !r.obj.IsZero() {
				obj = r.obj.String()
			}
			line += fmt.Sprintf(" %-36s %-36s", r.item, obj)
		}
		if r.note != "" {
			line += "  (" + r.note + ")"
		}
		fmt.Fprintln(out, strings.TrimRight(line, " "))
	}
	if outfitErr != nil {
		fmt.Fprintf(out, "(clothing and body parts are not listed: %v)\n", outfitErr)
	}
	// About the whole avatar, so only under the whole listing: a search
	// that kept two lines has nothing to set a count against.
	if want == "" {
		unplaced := 0
		for _, r := range rows {
			if r.note == "in the outfit, not described" {
				unplaced++
			}
		}
		acct, err := sh.s.AccountForAttachments(ctx, worn)
		simFootnote(out, acct, err, unplaced, o.Long)
	}
	return nil
}

// simFootnote says what the simulator's own list of attachments makes
// of the listing: whether a line marked "not described" is on.
//
// Said only when it settles something or finds something.  Most of the
// time every attachment is described and the list agrees, and a line
// saying so under every listing is a line nobody reads.
func simFootnote(out io.Writer, acct *sl.AttachmentAccount, err error, unplaced int, long bool) {
	switch {
	case err != nil:
		fmt.Fprintf(out, "(the simulator's list of what is worn could not be read: %v)\n", err)
	case !acct.Known:
		if unplaced > 0 {
			fmt.Fprintln(out, "(the simulator has not said what is attached, so nothing "+
				"here can say whether what is not described is on)")
		}
	case !acct.Current:
		if unplaced > 0 || len(acct.Undescribed) > 0 {
			fmt.Fprintln(out, "(the simulator's list of what is worn is from before the "+
				"last change to the outfit, so it cannot settle what is not described)")
		}
	case len(acct.Undescribed) > 0:
		n := len(acct.Undescribed)
		fmt.Fprintf(out, "(the simulator lists %d %s that nothing here has described:)\n",
			n, plural(n, "attachment", "attachments"))
		for _, u := range acct.Undescribed {
			line := fmt.Sprintf("%-18s %-30s", sl.AttachPointName(u.Point), "?")
			if long {
				line += fmt.Sprintf(" %-36s %s", "-", u.Object)
			}
			fmt.Fprintln(out, line)
		}
	case unplaced > 0:
		fmt.Fprintln(out, "(the simulator lists nothing that is not described here, so what "+
			"is marked not described is off -- unless it is a HUD, which it never lists)")
	}
	if acct != nil && acct.Known && acct.Current && acct.Pending > 0 {
		fmt.Fprintf(out, "(and %d %s it lists as pending, with no object yet)\n",
			acct.Pending, plural(acct.Pending, "attachment", "attachments"))
	}
}

// wornRow is one line of what is worn, from either record.
type wornRow struct {
	// group and order are the sort: wearables before attachments, and
	// within each, the slot or the attachment point.
	group int
	order int

	// where is the slot for a wearable and the attachment point for an
	// object, or "-" where nothing has said.
	where string
	name  string
	item  msg.UUID

	// obj is the rezzed object, which a wearable does not have and a
	// thing nobody has described is not known to have.
	obj msg.UUID

	// note says how the two records disagreed about this line, and is
	// empty where they agreed.
	note string
}

const (
	groupWearable = iota
	groupAttached

	// notWornOrder sorts the things nothing has described to the end
	// of the attachments, since they have no point to sort by.
	notWornOrder = 1 << 20
)

// itemNames maps inventory item ids to their names, for naming things
// that are known only by id.  Each id is looked up by itself, since the
// tree read whole is, for a large inventory, more than a reply may be.
// An id not found, or an inventory that cannot be read, is left out
// rather than guessed at.
func (sh *Shell) itemNames(ctx context.Context, ids []msg.UUID) map[msg.UUID]string {
	out := map[msg.UUID]string{}
	if len(ids) == 0 {
		return out
	}
	found, err := sh.s.Entries(ctx, ids)
	if err != nil {
		return out
	}
	for id, e := range found {
		if !e.Folder {
			out[id] = e.Name
		}
	}
	return out
}

// objectsOptions is what objects was asked for.
type objectsOptions struct {
	Children bool   `getopt:"--children -c  the prims of each object as well, indented under it"`
	Owner    string `getopt:"--owner=WHO    only one owner's things: a uuid, or a pattern for the name"`
	How      bool   `getopt:"--how          under each object, its link number and how the region described it"`
	Help     bool   `getopt:"--help -h      show what this command takes"`
}

// cmdObjects lists what the region has described, an object to a line.
//
// An object is a linkset, and what a person means by one is its root:
// listing every prim turns a hundred things into a thousand lines, most
// of them called "Object" and placed at an offset from something the
// listing does not say. So the roots are the listing and -c opens them
// up.
func cmdObjects(ctx context.Context, sh *Shell, out io.Writer, args []string) error {
	var o objectsOptions
	args, done, err := subOptions("objects", &o, out, args)
	if err != nil || done {
		return err
	}
	all, err := sh.s.AllObjects(ctx, 30*time.Second)
	if err != nil {
		return err
	}
	want := ""
	if len(args) > 0 {
		want = strings.ToLower(args[0])
	}
	whose, err := ownerFilter(o.Owner)
	if err != nil {
		return err
	}
	wearers := whoWears(all)
	// One request for the lot: an attachment says which avatar it hangs
	// off and every object says who owns it, and an id is a poor way to
	// say whose anything is.
	sh.s.Names(ctx, namesWanted(wearers, all), 10*time.Second)

	roots, kids, orphans := linksets(all)

	// how says what the store recorded of each prim an object is shown
	// with: where it stands in the link order and how it was described.
	var described map[msg.UUID][]sl.Description
	if o.How {
		if described, err = sh.s.Descriptions(ctx); err != nil {
			return err
		}
	}
	how := func(c *sl.Seen) {
		if o.How {
			printHow(out, c, described[c.ID])
		}
	}

	shown, hidden := 0, 0
	unnamed := 0
	for _, g := range sh.byOwner(roots, orphans) {
		if !whose(g) {
			// Somebody nobody has named is not a match for a pattern
			// about names, and how many were passed over that way is
			// worth a word: it is the difference between "nobody here
			// owns one" and "nobody has said".
			if g.named == "" {
				unnamed += len(g.roots) + len(g.orphans)
			}
			continue
		}
		// The owner heads the group rather than repeating down a
		// column, since a region is mostly one person's things at a
		// time and the name is the longest thing on the line.
		head := func() {
			if g.printed {
				return
			}
			g.printed = true
			fmt.Fprintf(out, "%s\n", g.name)
		}

		for _, r := range g.roots {
			mine := kids[r.Local]
			if !namesAnywhere(want, r, mine) {
				continue
			}
			head()
			fmt.Fprintf(out, "  %-36s %-28s %s\n", r.ID, r.Name, sh.whereIs(r, wearers))
			shown++
			how(r)
			for _, c := range mine {
				// Browsing shows the objects; searching shows what was
				// searched for.  Without -c the prims inside are the
				// object's business, but a prim whose own name was
				// asked for is the answer to the question and is shown
				// either way.
				if !o.Children && !hit(want, c) {
					hidden++
					continue
				}
				fmt.Fprintf(out, "    %-34s %-28s offset %s\n",
					c.ID, c.Name, offsetOf(c.Position))
				shown++
				how(c)
			}
		}

		// A child whose root has not been described has nothing to sit
		// under.  Leaving it out silently would be a listing that says
		// a region holds less than it does.
		for _, c := range g.orphans {
			if !namesAnywhere(want, c, nil) {
				continue
			}
			if !o.Children && !hit(want, c) {
				hidden++
				continue
			}
			head()
			fmt.Fprintf(out, "    %-34s %-28s offset %s, from a root nothing has described\n",
				c.ID, c.Name, offsetOf(c.Position))
			shown++
			how(c)
		}
	}

	switch {
	case shown == 0 && hidden == 0:
		fmt.Fprintln(out, "nothing matched")
	case hidden > 0:
		fmt.Fprintf(out, "%d more %s, not shown: -c lists them\n",
			hidden, pluralPrims(hidden))
	}
	if unnamed > 0 {
		fmt.Fprintf(out, "%d %s whose owner nobody has named were not matched\n",
			unnamed, pluralPrims(unnamed))
	}
	return nil
}

// printHow is the lines --how adds under a prim: its link number and
// whether the store believes it, whether the object's own script gave the
// order, its local id and parent, and each way it was described, oldest
// first. A listed entry is the one that put the
// prim in its parent's list, which fixed its place in the order.
// Why: doc/objects.md#how-an-object-was-described
func printHow(out io.Writer, c *sl.Seen, ds []sl.Description) {
	known := "known"
	if !c.LinkKnown {
		known = "order not known"
	}
	fmt.Fprintf(out, "      link %d, %s; local %d, parent %d\n", c.LinkNumber, known, c.Local, c.Parent)
	if k := c.LinkConfirmed; k != nil {
		line := "order from the object's own script at " + k.At.Format("15:04:05")
		if k.Corrected {
			line += ", the packets said otherwise (" + linkWords(k.Moved) + " changed)"
		}
		fmt.Fprintf(out, "      %s\n", line)
	}
	if c.LinkNote != "" {
		fmt.Fprintf(out, "      %s\n", c.LinkNote)
	}
	if len(ds) == 0 {
		fmt.Fprintln(out, "      no description recorded")
		return
	}
	for _, d := range ds {
		var notes []string
		if d.Listed {
			notes = append(notes, "listed")
		}
		if d.Refill {
			notes = append(notes, "answer to a request")
		}
		line := fmt.Sprintf("      %-10s %s", d.Kind, d.At.Format("15:04:05.000"))
		switch d.Kind {
		case sl.DescFull, sl.DescCompressed:
			line += fmt.Sprintf("  %spacket %d, message %d, block %d of %d, parent %d",
				circuitOf(d), d.Seq, d.Message, d.Block+1, d.Blocks, d.Parent)
		case sl.DescTerse:
			line += fmt.Sprintf("  %spacket %d, %d %s", circuitOf(d), d.Seq, d.Count, plural(d.Count, "update", "updates"))
		default:
			if d.Seq != 0 {
				line += fmt.Sprintf("  packet %d", d.Seq)
			}
		}
		if len(notes) > 0 {
			line += "  (" + strings.Join(notes, ", ") + ")"
		}
		fmt.Fprintln(out, line)
	}
}

// circuitOf is "circuit N, " for an update that came on a named circuit:
// a packet's number means something only against another of its circuit.
func circuitOf(d sl.Description) string {
	if d.Circuit == 0 {
		return ""
	}
	return fmt.Sprintf("circuit %d, ", d.Circuit)
}

func pluralPrims(n int) string {
	if n == 1 {
		return "prim"
	}
	return "prims"
}

// whereIs is the last column: a place for something standing in the
// region, and who is wearing it for an attachment.
func (sh *Shell) whereIs(o *sl.Seen, wearers map[uint32]wearer) string {
	who, worn := wearers[o.Local]
	if !worn {
		return fmt.Sprintf("%.0f, %.0f, %.0f", o.Position.X, o.Position.Y, o.Position.Z)
	}
	where := "worn"
	if who.point != 0 {
		where = "worn on " + sl.AttachPointName(who.point)
	}
	// Whose it is has its own column, and an avatar wears its own
	// things, so saying the name again is noise.  It is worth saying
	// only when the two differ, which is the case worth noticing.
	if who.avatar != o.Owner {
		where += ", by " + sh.s.NameOr(who.avatar)
	}
	return where
}

// hit is whether this object's own name is what was searched for.  An
// empty search is browsing rather than searching, and hits nothing.
func hit(want string, o *sl.Seen) bool {
	return want != "" && strings.Contains(strings.ToLower(o.Name), want)
}

// namesAnywhere is whether a listing filtered by text should show this
// object.
//
// A root matches on its children's names as well as its own, because
// the name a person remembers is often on a prim inside: searching for
// "HearthEmbers" and being told nothing is here, when it is a prim of
// the chimney standing in front of them, would be a lie by omission.
func namesAnywhere(want string, root *sl.Seen, kids []*sl.Seen) bool {
	if want == "" {
		return true
	}
	if strings.Contains(strings.ToLower(root.Name), want) {
		return true
	}
	for _, c := range kids {
		if strings.Contains(strings.ToLower(c.Name), want) {
			return true
		}
	}
	return false
}

// linksets sorts objects into roots, the prims under each root, and the
// children whose root is not here.
//
// A root is a prim with no prim above it: one standing in the region,
// or the root of an attachment, which hangs off an avatar rather than
// off another prim.  Avatars themselves are not objects for this
// purpose -- an avatar is a person, and listing one among the furniture
// helps nobody.
func linksets(all []*sl.Seen) (roots []*sl.Seen, kids map[uint32][]*sl.Seen, orphans []*sl.Seen) {
	byLocal := make(map[uint32]*sl.Seen, len(all))
	for _, o := range all {
		byLocal[o.Local] = o
	}
	kids = map[uint32][]*sl.Seen{}
	for _, o := range all {
		if o.IsAvatar() {
			continue
		}
		up := byLocal[o.Parent]
		switch {
		case o.Parent == 0, up != nil && up.IsAvatar():
			roots = append(roots, o)
		case up == nil:
			orphans = append(orphans, o)
		default:
			root := rootOf(o, byLocal)
			if root == nil {
				orphans = append(orphans, o)
				continue
			}
			kids[root.Local] = append(kids[root.Local], o)
		}
	}
	return roots, kids, orphans
}

// rootOf walks up to the prim nothing is above, or nil if the chain
// leaves the store before it gets there.
func rootOf(o *sl.Seen, byLocal map[uint32]*sl.Seen) *sl.Seen {
	for up := 0; up < 16; up++ {
		if o.Parent == 0 {
			return o // standing in the region
		}
		parent := byLocal[o.Parent]
		if parent == nil {
			return nil // the chain leaves the store before the top
		}
		if parent.IsAvatar() {
			return o // the root of an attachment
		}
		o = parent
	}
	return nil
}

// offsetOf writes an offset to a tenth of a meter.
//
// A region coordinate is worth a whole meter and no more, but an offset
// of a tenth is a real difference between one prim and the next, and
// rounding those to meters printed a linkset as a column of zeros.
func offsetOf(v msg.Vector3) string {
	return tenth(v.X) + ", " + tenth(v.Y) + ", " + tenth(v.Z)
}

func tenth(f float32) string {
	r := math.Round(float64(f)*10) / 10
	if r == 0 {
		// Negative zero prints as "-0", which is a distinction
		// without a difference.
		r = 0
	}
	return strconv.FormatFloat(r, 'g', -1, 64)
}

// wearer is the avatar an attachment hangs off, and where on them.
type wearer struct {
	avatar msg.UUID
	point  int
}

// whoWears works out which of these objects are attachments, by local
// id.
//
// Being worn is not a property of the object alone: what says so is the
// avatar it is parented to.  A linked attachment is parented to its own
// root rather than to the avatar, so this walks up until it finds one
// -- otherwise every prim of a linked hud but the root would be listed
// as if it were standing in the region.
//
// The store holds everyone's attachments, not only ours, since that is
// how a viewer draws other people; so the answer is whose, not whether.
func whoWears(all []*sl.Seen) map[uint32]wearer {
	byLocal := make(map[uint32]*sl.Seen, len(all))
	for _, o := range all {
		byLocal[o.Local] = o
	}
	out := map[uint32]wearer{}
	for _, o := range all {
		if o.IsAvatar() || o.Parent == 0 {
			continue
		}
		point := o.AttachPoint
		for up, at := 0, byLocal[o.Parent]; at != nil && up < 8; up, at = up+1, byLocal[at.Parent] {
			if at.IsAvatar() {
				out[o.Local] = wearer{avatar: at.ID, point: point}
				break
			}
			if point == 0 {
				point = at.AttachPoint
			}
			if at.Parent == 0 {
				break
			}
		}
	}
	return out
}

// namesWanted is every avatar the listing will have to name: the ones
// wearing something, and the ones who own anything.
func namesWanted(wearers map[uint32]wearer, all []*sl.Seen) []msg.UUID {
	seen := map[msg.UUID]bool{}
	var ids []msg.UUID
	add := func(id msg.UUID) {
		if id.IsZero() || seen[id] {
			return
		}
		seen[id] = true
		ids = append(ids, id)
	}
	for _, w := range wearers {
		add(w.avatar)
	}
	for _, s := range all {
		add(s.Owner)
	}
	return ids
}

// owned is one person's things: what they own that is standing here or
// worn, and the prims of theirs whose root is not here.
//
// id and named are what --owner is matched against.  The heading is not:
// it reads "(owner not known)" where no owner is known, and the owner's
// id shortened in brackets where nobody has answered for the name, and a
// pattern for a person's name should not start matching those.
type owned struct {
	id      msg.UUID
	named   string
	name    string
	roots   []*sl.Seen
	orphans []*sl.Seen
	printed bool
}

// ownerFilter reads what --owner was given: a uuid, or a pattern for
// the name.
//
// A uuid is taken as one because nothing else looks like one, and it is
// the only way to name somebody the region has not answered about yet
// -- or to tell two people with the same name apart.  Anything else is
// a regular expression, matched without regard to case, since nobody
// types a resident's capitals the way they were registered.
//
// An empty filter matches everybody, which is what asking for nothing
// in particular means.
func ownerFilter(want string) (func(*owned) bool, error) {
	if want == "" {
		return func(*owned) bool { return true }, nil
	}
	if id, err := msg.ParseUUID(want); err == nil {
		return func(g *owned) bool { return g.id == id }, nil
	}
	re, err := regexp.Compile("(?i)" + want)
	if err != nil {
		return nil, fmt.Errorf("--owner wants a uuid or a pattern: %w", err)
	}
	// Somebody nobody has named cannot be matched by a pattern for a
	// name.  Saying so is better than quietly listing them, and better
	// than quietly leaving them out of a listing that claims to be
	// everything.
	return func(g *owned) bool { return g.named != "" && re.MatchString(g.named) }, nil
}

// byOwner gathers objects under whoever owns them, sorted by name.
//
// Whoever nobody has answered for goes last: a group of things with no
// name on it is the least useful group, and putting it first would be
// the first thing anybody read.
func (sh *Shell) byOwner(roots, orphans []*sl.Seen) []*owned {
	groups := map[msg.UUID]*owned{}
	group := func(s *sl.Seen) *owned {
		g := groups[s.Owner]
		if g == nil {
			g = &owned{id: s.Owner, named: sh.ownerName(s)}
			switch {
			case g.named != "":
				g.name = g.named
			case s.Owner.IsZero():
				g.name = "(owner not known)"
			default:
				// Known to be somebody, but nobody has said who.  The
				// shortened id at least tells one such owner from
				// another, which a shared heading would not.
				g.name = sh.s.NameOr(s.Owner)
			}
			groups[s.Owner] = g
		}
		return g
	}
	for _, r := range roots {
		g := group(r)
		g.roots = append(g.roots, r)
	}
	for _, c := range orphans {
		g := group(c)
		g.orphans = append(g.orphans, c)
	}

	out := make([]*owned, 0, len(groups))
	for _, g := range groups {
		out = append(out, g)
	}
	// Whoever has a name first, in name order; the rest after, since a
	// heap of things under an id is the least useful thing to read and
	// should not be the first thing anybody reads.
	sort.Slice(out, func(i, j int) bool {
		if (out[i].named == "") != (out[j].named == "") {
			return out[j].named == ""
		}
		return strings.ToLower(out[i].name) < strings.ToLower(out[j].name)
	})
	return out
}

// ownerName is what whoever owns this is called, and "" when nobody has
// said -- either because no owner is known at all, or because the name
// behind the id has not been answered for.
//
// The two are worth telling apart from a name that IS known: a pattern
// for a person's name cannot match what nobody has named, and quietly
// leaving those out of a filtered listing would be the difference
// between "nobody here owns one" and "nobody has said" going unsaid.
//
// A group owned object is the other case with no name: nothing here
// resolves a group name, so it stays an id.
func (sh *Shell) ownerName(o *sl.Seen) string {
	if o.Owner.IsZero() {
		return ""
	}
	return sh.s.Name(o.Owner)
}
