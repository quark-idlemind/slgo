package main

// What the world commands print.
//
// These are the commands with the least of their own logic and the most
// formatting, which is exactly the kind of code that is never wrong
// until it is: a column that has moved, a filter that matches nothing,
// an empty listing that says "nothing" where it used to say nothing at
// all.  All of it is reachable over a fake grid, so there is no reason
// for any of it to be checked by eye against a live avatar.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/quark-idlemind/slgo/agent"
	"github.com/quark-idlemind/slgo/msg"
	"github.com/quark-idlemind/slgo/sl"
)

// pcodeAvatar is what marks one of the objects in a region as somebody
// rather than something; the sl package has its own copy and does not
// export it.
const pcodeAvatar = 47

// TestWhereIsTheRegionAndThePosition, and says so in meters rather than
// in whatever the simulator counts in.
func TestWhereIsTheRegionAndThePosition(t *testing.T) {
	x := newTestShell(t)

	if got, want := x.do(t, "where"), "Test Region at 128, 128, 25\n"; got != want {
		t.Errorf("where printed %q, want %q", got, want)
	}
	if strings.Contains(x.out.String(), "acting as group") {
		t.Error("a session with no active group should not claim one")
	}

	// A group is worth saying, because building fails without one and
	// the land blames itself rather than the avatar.  Until the
	// membership list arrives there is nothing to call it but its key.
	group := msg.MustParseUUID("e2a17e57-7e57-c0de-b864-09116b98f7c6")
	x.grid.presence.ActiveGroup = group
	if got := x.do(t, "where"); !strings.Contains(got, "acting as group "+group.String()) {
		t.Errorf("where should name the active group, got %q", got)
	}

	// With the list in, the name goes in front of the key: the key is
	// what everything else takes, and the name is what says whether
	// this is the group the land wants.
	x.grid.presence.Groups = []sl.Group{{ID: group, Name: "Pelmar Reach Builders"}}
	if got := x.do(t, "where"); !strings.Contains(got,
		"acting as group Pelmar Reach Builders ("+group.String()+")") {
		t.Errorf("where should name the group it can name, got %q", got)
	}
}

// TestWhereSaysWhyItCannotAnswer rather than printing a position of
// zeroes, which reads as a real place.
func TestWhereSaysWhyItCannotAnswer(t *testing.T) {
	x := newTestShell(t)
	x.grid.presenceErr = errors.New("the circuit is down")

	if got := x.do(t, "where"); !strings.Contains(got, "the circuit is down") {
		t.Errorf("where should report the failure, got %q", got)
	}
}

// TestWhoNumbersThePeopleItFound, because the number is what the other
// commands take: "give 2 a lamp" means the second line of this.
func TestWhoNumbersThePeopleItFound(t *testing.T) {
	x := newTestShell(t)
	near := msg.MustParseUUID("d22b7e57-7e57-c0de-0e4e-000000000002")
	x.grid.objects = []*sl.Seen{
		{Object: sl.Object{ID: testSomebody, Local: 2}, PCode: pcodeAvatar,
			Position: msg.Vector3{X: 138, Y: 128, Z: 25}},
		{Object: sl.Object{ID: near, Local: 3}, PCode: pcodeAvatar,
			Position: msg.Vector3{X: 130, Y: 128, Z: 25}},
		// A prim, which is not somebody.
		{Object: sl.Object{ID: testLamp, Local: 4, Name: "a lamp"}, PCode: 9},
	}
	x.grid.AnswerNames(t, map[msg.UUID]string{
		testSomebody: "Far Resident", near: "Near Resident",
	})

	got := x.do(t, "who")
	lines := strings.Split(strings.TrimRight(got, "\n"), "\n")
	if len(lines) != 2 {
		t.Fatalf("who listed %d lines, want the two avatars:\n%s", len(lines), got)
	}
	// Nearest first, numbered from one.
	if !strings.HasPrefix(lines[0], " 1  Near Resident") {
		t.Errorf("the nearest should be first and numbered 1: %q", lines[0])
	}
	if !strings.HasPrefix(lines[1], " 2  Far Resident") {
		t.Errorf("the second line should be the far one: %q", lines[1])
	}

	// And the listing is what a number afterwards means.
	id, name, err := x.who(context.Background(), io.Discard, "1")
	if err != nil || id != near || name != "Near Resident" {
		t.Errorf(`who(1) = %v %q %v, want the first line`, id, name, err)
	}
}

// TestWhoSaysSoWhenTheRegionIsEmpty rather than printing nothing, which
// is indistinguishable from a command that failed quietly.
func TestWhoSaysSoWhenTheRegionIsEmpty(t *testing.T) {
	x := newTestShell(t)
	if got, want := x.do(t, "who"), "nobody else is in range\n"; got != want {
		t.Errorf("who printed %q, want %q", got, want)
	}

	x.grid.objectsErr = errors.New("nothing is holding this session")
	if got := x.do(t, "who"); !strings.Contains(got, "nothing is holding this session") {
		t.Errorf("who should report the failure, got %q", got)
	}
}

// TestWhoAmIIsThisAvatarsName and nothing else: no listing is made, so
// the numbers of the last one still mean who they meant.
func TestWhoAmIIsThisAvatarsName(t *testing.T) {
	x := newTestShell(t)
	x.setListed([]person{{ID: testSomebody, Name: "Far Resident"}})
	// Nothing is asked of the region, so one that cannot answer is no
	// obstacle.
	x.grid.objectsErr = errors.New("nothing is holding this session")

	for _, line := range []string{"who am i", "who am I", "who AM I"} {
		if got, want := x.do(t, line), "Quark Idlemind\n"; got != want {
			t.Errorf("%q printed %q, want %q", line, got, want)
		}
	}
	id, _, err := x.who(context.Background(), io.Discard, "1")
	if err != nil || id != testSomebody {
		t.Errorf("who(1) = %v %v, want the listing from before", id, err)
	}
}

// TestWhoRefusesOtherWords rather than listing the region as if they had
// not been typed.
func TestWhoRefusesOtherWords(t *testing.T) {
	x := newTestShell(t)
	for _, line := range []string{"who am", "who i", "who am i now", "who Example Resident"} {
		if got := x.do(t, line); !strings.Contains(got, "usage: who [am i]") {
			t.Errorf("%q should be refused with the usage, got %q", line, got)
		}
	}
}

// TestLookIsWhatTheSimulatorSaidAboutItself.
func TestLookIsWhatTheSimulatorSaidAboutItself(t *testing.T) {
	x := newTestShell(t)
	x.grid.objects = []*sl.Seen{{Object: sl.Object{ID: testLamp, Local: 1}, PCode: 9}}

	if got := x.do(t, "look"); strings.Contains(got, "capacity") {
		t.Errorf("a capacity before the region has reported one:\n%s", got)
	}
	x.grid.region.ObjectCapacity = 15000

	got := x.do(t, "look")
	for _, want := range []string{
		"Test Region", "  access   general", "  water    20.0m",
		"Estate / Full Region", "  capacity 15000 objects", "1 described so far",
		"  agents   up to 40", "  bonus    1.50x objects", "  terrain  raise 80.0m, lower -40.0m",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("look should mention %q:\n%s", want, got)
		}
	}

	x.grid.regionErr = errors.New("the handshake never arrived")
	if got := x.do(t, "look"); !strings.Contains(got, "the handshake never arrived") {
		t.Errorf("look should report the failure, got %q", got)
	}
}

// TestLookCarriesOnWhenTheRegionDoesNotDescribeItself: it asks the
// region for its details, and a region that does not answer costs the
// lines they would have been and nothing else.
func TestLookCarriesOnWhenTheRegionDoesNotDescribeItself(t *testing.T) {
	x := newTestShell(t)
	x.grid.region.ObjectCapacity = 15000
	x.grid.regionSilent = true
	x.s.SetOptions(sl.Options{RegionInfoTimeout: 300 * time.Millisecond})

	got := x.do(t, "look")
	for _, want := range []string{"Test Region", "  access   general", "  capacity 15000 objects", "  details  the region did not describe itself"} {
		if !strings.Contains(got, want) {
			t.Errorf("look should still print %q:\n%s", want, got)
		}
	}
	for _, not := range []string{"agents", "bonus", "terrain"} {
		if strings.Contains(got, "  "+not) {
			t.Errorf("look printed %q for a region that did not answer:\n%s", not, got)
		}
	}
}

// TestRegionsSaysWhereANameIsAndWhatToAddressATeleportTo.
//
// The handle is the point of the line as much as the position is: it is
// the number a teleport takes, it cannot be worked out by eye from the
// coordinates, and nothing else in this shell prints one.
func TestRegionsSaysWhereANameIsAndWhatToAddressATeleportTo(t *testing.T) {
	x := newTestShell(t)
	x.grid.AnswerMap(t, mapBlock("Pelmar Reach", 43648, 43648, 21))

	got := x.do(t, "regions Pelmar Reach")
	for _, want := range []string{"Pelmar Reach", "43648, 43648", "moderate", "47991483540340736"} {
		if !strings.Contains(got, want) {
			t.Errorf("regions should print %q:\n%s", want, got)
		}
	}
	// The name asked about travels as it was typed, spaces and all,
	// rather than as the first word of it.
	var asked string
	for _, m := range x.grid.Sent() {
		if q, ok := m.(*msg.MapNameRequest); ok {
			asked = strings.TrimRight(string(q.NameData.Name), "\x00")
		}
	}
	if asked != "Pelmar Reach" {
		t.Errorf("the map was asked about %q", asked)
	}
}

// TestRegionsListsEveryRegionThePrefixMatched, because the search is by
// prefix and the shell has no way to ask for an exact name: picking the
// closest line would be choosing between somebody's several
// possibilities without showing them.
func TestRegionsListsEveryRegionThePrefixMatched(t *testing.T) {
	x := newTestShell(t)
	x.grid.AnswerMap(t,
		mapBlock("Sandbox Two", 43552, 43552, 13),
		mapBlock("Sandbox One", 995, 997, 13),
		mapBlock("Sandbox Adult", 43553, 43552, 42))

	got := x.do(t, "regions Sandbox")
	lines := strings.Split(strings.TrimRight(got, "\n"), "\n")
	if len(lines) != 3 {
		t.Fatalf("regions printed %d lines, want the three that matched:\n%s", len(lines), got)
	}
	// In name order, so that asking twice gives the same listing.
	if !strings.HasPrefix(lines[0], "Sandbox Adult") || !strings.HasPrefix(lines[2], "Sandbox Two") {
		t.Errorf("the listing is not in name order:\n%s", got)
	}
	if !strings.Contains(lines[0], "adult") {
		t.Errorf("the maturity rating should be in words: %q", lines[0])
	}
}

// TestRegionsSaysWhichNameTheMapKnewNothingAbout.
//
// The end of the list arrives with nothing before it, which is the only
// way the grid says there is no such region -- so a command that printed
// nothing would look exactly like one that lost the reply.
func TestRegionsSaysWhichNameTheMapKnewNothingAbout(t *testing.T) {
	x := newTestShell(t)
	x.grid.AnswerMap(t)

	got := x.do(t, "regions Nowhere At All")
	if !strings.Contains(got, "Nowhere At All") {
		t.Errorf("regions should say which name found nothing:\n%s", got)
	}
}

// TestRegionsWithNoNameSaysHowItIsTyped rather than asking the map about
// the empty string.
func TestRegionsWithNoNameSaysHowItIsTyped(t *testing.T) {
	x := newTestShell(t)
	if got := x.do(t, "regions"); !strings.Contains(got, "usage: regions") {
		t.Errorf("regions with nothing to look up printed %q", got)
	}
	if got := x.grid.Sent(); len(got) != 0 {
		t.Errorf("a request for no name went out anyway: %v", got)
	}
}

// TestCapsAreSortedAndFiltered: the list is what the simulator granted,
// and a word narrows it, since a session has forty of them.
func TestCapsAreSortedAndFiltered(t *testing.T) {
	x := newTestShell(t)

	got := x.do(t, "caps")
	want := "LSLSyntax\nSimulatorFeatures\nViewerAsset\n"
	if got != want {
		t.Errorf("caps printed %q, want %q", got, want)
	}
	// The match ignores case, because nobody types a capability name
	// the way Linden Lab spells it.
	if got, want := x.do(t, "caps syntax"), "LSLSyntax\n"; got != want {
		t.Errorf("caps syntax printed %q, want %q", got, want)
	}
	if got := x.do(t, "caps nothing-of-the-sort"); got != "" {
		t.Errorf("a word that matches nothing should print nothing, got %q", got)
	}
}

// serveFeatures answers the SimulatorFeatures capability, which is one
// http GET and the only way to learn any of this.
func serveFeatures(t *testing.T, x *testShell, body string) {
	t.Helper()
	x.grid.ServeCap(t, "SimulatorFeatures", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/llsd+xml")
		io.WriteString(w, body)
	})
}

// TestFeaturesPrintsAMapAsItsKeys.
//
// A feature whose value is a map -- GridServices is one -- would print
// as a Go map literal, values and all.  The keys, sorted, are the
// useful half.
func TestFeaturesPrintsAMapAsItsKeys(t *testing.T) {
	x := newTestShell(t)
	serveFeatures(t, x, `<?xml version="1.0" ?><llsd><map>
	  <key>MeshRezEnabled</key><boolean>1</boolean>
	  <key>MaxAgentAttachments</key><integer>38</integer>
	  <key>GridServices</key><map>
	    <key>search</key><string>https://example/search</string>
	    <key>map</key><string>https://example/map</string>
	  </map>
	</map></llsd>`)

	got := x.do(t, "features")
	if !strings.Contains(got, "GridServices                   [map search]") {
		t.Errorf("a map should print as its sorted keys:\n%s", got)
	}
	if !strings.Contains(got, "MaxAgentAttachments            38") {
		t.Errorf("features should print the plain values too:\n%s", got)
	}

	// A word narrows it, as with caps.
	got = x.do(t, "features mesh")
	if !strings.Contains(got, "MeshRezEnabled") || strings.Contains(got, "GridServices") {
		t.Errorf("features mesh should be the one line:\n%s", got)
	}
}

// TestFeaturesReportsACapabilityThatIsNotThere: an avatar attached to a
// simulator that never offered SimulatorFeatures has to be told that,
// not shown an empty list.
func TestFeaturesReportsACapabilityThatIsNotThere(t *testing.T) {
	x := newTestShell(t)
	if got := x.do(t, "features"); !strings.Contains(got, "SimulatorFeatures") {
		t.Errorf("features should say which capability is missing, got %q", got)
	}
}

// wearThings puts objects on the fake avatar, since an attachment is
// only an object that says which item it was worn from.
//
// It hangs them off the avatar, and describes the avatar if nothing has
// yet, because that is what says whose attachments these are: the store
// is the region's and may hold everyone's.
func wearThings(x *testShell, worn ...*sl.Seen) {
	const avatar = uint32(1)
	x.grid.mu.Lock()
	described := false
	for _, o := range x.grid.objects {
		described = described || o.ID == testMe
	}
	if !described {
		x.grid.objects = append(x.grid.objects,
			&sl.Seen{Object: sl.Object{ID: testMe, Local: avatar}, PCode: 47})
	}
	for _, o := range worn {
		if o.Parent == 0 {
			o.Parent = avatar
		}
	}
	x.grid.objects = append(x.grid.objects, worn...)
	x.grid.mu.Unlock()
}

// TestWornNamesAttachmentsFromInventory.
//
// The names come from inventory rather than from the objects, because a
// worn object will not answer a request for its properties -- and the
// inventory name is the one that does not change when it is taken off
// and put on again.
func TestWornNamesAttachmentsFromInventory(t *testing.T) {
	x := newTestShell(t)
	stranger := msg.MustParseUUID("c75d7e57-7e57-c0de-b372-00000000000f")
	wearThings(x,
		&sl.Seen{Object: sl.Object{ID: testSomebody, Local: 10}, PCode: 9,
			AttachItem: testLamp, AttachPoint: 1},
		&sl.Seen{Object: sl.Object{ID: testSomebody, Local: 11}, PCode: 9,
			AttachItem: stranger, AttachPoint: sl.HUDTop},
		// A second thing on the same point, which is allowed and which
		// the ordering has to settle by name rather than leave to the
		// order the region happened to describe them in.
		&sl.Seen{Object: sl.Object{ID: testSomebody, Local: 12}, PCode: 9,
			AttachItem: testNote, AttachPoint: 1},
	)

	got := x.do(t, "worn")
	if !strings.Contains(got, "chest              a lamp") {
		t.Errorf("worn should name the attachment from inventory:\n%s", got)
	}
	// An item the listing did not reach cannot be named, and the id is
	// then the only handle there is; a word claiming to know more would
	// be worse than the number.
	if !strings.Contains(got, stranger.String()) {
		t.Errorf("an unnamed attachment should print its item id:\n%s", got)
	}
	// Sorted by attachment point, so the HUDs group together.
	if strings.Index(got, "chest") > strings.Index(got, "HUD top") {
		t.Errorf("worn should be in attachment point order:\n%s", got)
	}

	// -l adds the ids, item first: the item is the one that survives
	// taking the thing off.
	got = x.do(t, "worn -l")
	if !strings.Contains(got, testLamp.String()+" "+testSomebody.String()) {
		t.Errorf("worn -l should print the item id and then the object id:\n%s", got)
	}
}

// TestWornTellsAnEmptyListFromAnEmptyMatch, since "nothing worn" when
// something is worn would be a lie that reads like an answer.
func TestWornTellsAnEmptyListFromAnEmptyMatch(t *testing.T) {
	x := newTestShell(t)
	if got, want := x.do(t, "worn"), "nothing worn\n"; got != want {
		t.Errorf("worn printed %q, want %q", got, want)
	}

	// Attached, and nothing has put it in the Current Outfit folder --
	// which is what an object attached from this shell before wear
	// kept that folder looked like, and is still what an object
	// attached by anything that does not write the folder looks like.
	// The line says so, because the thing it means is that this will
	// not be on at the next login.
	wearThings(x, &sl.Seen{Object: sl.Object{ID: testSomebody, Local: 10}, PCode: 9,
		AttachItem: testLamp, AttachPoint: 1})
	got := x.do(t, "worn a lamp")
	if !strings.HasPrefix(got, "chest              a lamp") {
		t.Errorf("worn with a word printed %q", got)
	}
	if !strings.Contains(got, "not in the outfit") {
		t.Errorf("worn should say an attachment is unrecorded: %q", got)
	}
	if got, want := x.do(t, "worn hat"), "nothing worn matched\n"; got != want {
		t.Errorf("worn with a word that matches nothing printed %q, want %q", got, want)
	}
}

// TestWornSaysWhyItCannotAnswer.
func TestWornSaysWhyItCannotAnswer(t *testing.T) {
	x := newTestShell(t)
	x.grid.objectsErr = errors.New("nobody is holding this session")
	if got := x.do(t, "worn"); !strings.Contains(got, "nobody is holding this session") {
		t.Errorf("worn should report the failure, got %q", got)
	}
}

// TestItemNamesGivesUpQuietly: naming things is a convenience on top of
// a listing, so an inventory that cannot be read should cost the
// listing its names and not the command.
func TestItemNamesGivesUpQuietly(t *testing.T) {
	x := newTestShell(t)
	x.grid.mu.Lock()
	x.grid.caps = map[string]string{} // no inventory capability at all
	x.grid.mu.Unlock()

	if got := x.itemNames(context.Background(), []msg.UUID{testLamp}); len(got) != 0 {
		t.Errorf("an unreadable inventory should name nothing, got %v", got)
	}
}

// TestObjectsSkipsAvatars: who is for people, and an avatar in the
// object listing would be counted twice by anything reading both.
func TestObjectsSkipsAvatars(t *testing.T) {
	x := newTestShell(t)
	x.grid.objects = []*sl.Seen{
		{Object: sl.Object{ID: testLamp, Local: 1, Name: "a lamp"}, PCode: 9,
			Position: msg.Vector3{X: 10, Y: 20, Z: 30}},
		{Object: sl.Object{ID: testSomebody, Local: 2, Name: "Somebody"}, PCode: pcodeAvatar},
	}

	got := x.do(t, "objects")
	if !strings.Contains(got, "a lamp") {
		t.Errorf("objects should list the prim:\n%s", got)
	}
	if strings.Contains(got, "Somebody") {
		t.Errorf("objects should leave the avatars to who:\n%s", got)
	}
	if !strings.Contains(got, "10, 20, 30") {
		t.Errorf("objects should print where each one is:\n%s", got)
	}

	if got, want := x.do(t, "objects nothing-like-it"), "nothing matched\n"; got != want {
		t.Errorf("objects with a word that matches nothing printed %q, want %q", got, want)
	}
	if got := x.do(t, "objects lamp"); !strings.Contains(got, "a lamp") {
		t.Errorf("objects should match part of a name:\n%s", got)
	}

	x.grid.objectsErr = errors.New("nobody is holding this session")
	if got := x.do(t, "objects"); !strings.Contains(got, "nobody is holding this session") {
		t.Errorf("objects should report the failure, got %q", got)
	}
}

// TestObjectsHowPrintsTheLinkOrderAndHowEachPrimWasDescribed: a prim whose
// number is in doubt is read off the record, not guessed at.
// Why: doc/objects.md#how-an-object-was-described
func TestObjectsHowPrintsTheLinkOrderAndHowEachPrimWasDescribed(t *testing.T) {
	var (
		root = msg.MustParseUUID("139a7e57-7e57-c0de-1d15-f67d88024deb")
		box  = msg.MustParseUUID("5cca7e57-7e57-c0de-2bd3-aa1299ec7507")
		sign = msg.MustParseUUID("a1817e57-7e57-c0de-3a38-39e5c1ef23ff")
	)
	x := newTestShell(t)
	x.grid.objects = []*sl.Seen{
		{Object: sl.Object{ID: root, Local: 40, Name: "a lamp"}, PCode: 9,
			LinkNumber: 1, LinkKnown: false},
		{Object: sl.Object{ID: box, Local: 41, Name: "a box"}, PCode: 9, Parent: 40,
			LinkNumber: 2, LinkKnown: false},
		{Object: sl.Object{ID: sign, Local: 42, Name: "a sign"}, PCode: 9, Parent: 40,
			LinkNumber: 3, LinkKnown: false},
	}
	at := time.Date(2026, 1, 2, 3, 4, 5, 678000000, time.Local)
	x.grid.how = map[msg.UUID][]sl.Description{
		root: {{Kind: sl.DescFull, Seq: 90, Message: 7, Block: 0, Blocks: 2, At: at}},
		box: {
			{Kind: sl.DescCached, Seq: 88, At: at},
			{Kind: sl.DescRequested, At: at},
			{Kind: sl.DescFull, Parent: 40, Seq: 91, Message: 8, Block: 0, Blocks: 1, Refill: true, Listed: true, At: at},
			{Kind: sl.DescTerse, Seq: 99, Count: 12, At: at},
		},
	}

	// Without the flag, nothing of it.
	if got := x.do(t, "objects lamp"); strings.Contains(got, "link ") || strings.Contains(got, "packet") {
		t.Errorf("objects without --how printed the record:\n%s", got)
	}

	got := x.do(t, "objects --how -c lamp")
	for _, want := range []string{
		"      link 1, order not known; local 40, parent 0\n",
		"      full       03:04:05.678  packet 90, message 7, block 1 of 2, parent 0\n",
		"      link 2, order not known; local 41, parent 40\n",
		"      cached     03:04:05.678  packet 88\n",
		"      requested  03:04:05.678\n",
		"      full       03:04:05.678  packet 91, message 8, block 1 of 1, parent 40  (listed, answer to a request)\n",
		"      terse      03:04:05.678  packet 99, 12 updates\n",
		"      link 3, order not known; local 42, parent 40\n      no description recorded\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("--how is missing %q:\n%s", want, got)
		}
	}

	// Circuits that disagree are named, and the note says so.
	x.grid.objects[1].LinkNote = "circuits 1 and 2 each described every child and disagree on the order"
	x.grid.how[box] = []sl.Description{{Kind: sl.DescFull, Parent: 40, Circuit: 2, Seq: 41, Message: 3, Block: 1, Blocks: 2, Listed: true, At: at}}
	got = x.do(t, "objects --how -c lamp")
	for _, want := range []string{
		"      link 2, order not known; local 41, parent 40\n      circuits 1 and 2 each described every child and disagree on the order\n",
		"circuit 2, packet 41, message 3, block 2 of 2, parent 40  (listed)\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("--how is missing %q:\n%s", want, got)
		}
	}

	// Without -c only the roots, as for the listing.
	if got := x.do(t, "objects --how lamp"); strings.Contains(got, "local 41") {
		t.Errorf("--how listed a child without -c:\n%s", got)
	}

	// A set the object's own script numbered says so, and what it changed.
	x.grid.objects[0].LinkConfirmed = &sl.LinkConfirmation{At: at}
	x.grid.objects[1].LinkConfirmed = &sl.LinkConfirmation{At: at, Corrected: true, Moved: []int{2, 3}}
	x.grid.objects[1].LinkKnown, x.grid.objects[1].LinkNote = true, ""
	got = x.do(t, "objects --how -c lamp")
	for _, want := range []string{
		"      link 1, order not known; local 40, parent 0\n      order from the object's own script at 03:04:05\n",
		"      link 2, known; local 41, parent 40\n      order from the object's own script at 03:04:05, the packets said otherwise (links 2 and 3 changed)\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("--how is missing %q:\n%s", want, got)
		}
	}
}

// TestACommandsOutputIsShownRatherThanObeyed.
//
// An object is called whatever its owner typed, and a command's output
// is where names like that are printed: to the command's writer, not
// through the funnel chat takes.  That writer is the other way to the
// screen and has to make the same text visible, on a terminal that is
// a terminal, round the escapes the shell draws with.
func TestACommandsOutputIsShownRatherThanObeyed(t *testing.T) {
	x := newTestShell(t)
	x.term.plain = false
	x.grid.objects = []*sl.Seen{
		{Object: sl.Object{ID: testLamp, Local: 1, Name: "a\x1b[2J\x1b]0;owned\x07lamp"}, PCode: 9,
			Position: msg.Vector3{X: 10, Y: 20, Z: 30}},
	}

	got := x.do(t, "objects")
	if rest := shellFraming.ReplaceAllString(got, ""); strings.ContainsAny(rest, "\x1b\x07") {
		t.Errorf("a control character in a name reached the terminal:\n%q", got)
	}
	if !strings.Contains(got, "a^[[2J^[]0;owned^Glamp") {
		t.Errorf("the name should be shown as text:\n%q", got)
	}

	// A CRLF arriving through the writer is a line break, even though
	// the writer cuts its lines at the newline before Print sees them.
	x.out.Reset()
	fmt.Fprint(x.stdout(), "one\r\ntwo\n")
	if got := x.out.String(); strings.Contains(got, "^M") ||
		!strings.Contains(got, "\x1b[Kone\r\n") || !strings.Contains(got, "\x1b[Ktwo\r\n") {
		t.Errorf("a CRLF should be one line break:\n%q", got)
	}
}

// TestWorldCommandsAllAnswerForHelp.
//
// --help is the one flag every command has, and it has to stop the
// command rather than run it with no arguments: "worn --help" that went
// on to list the attachments would be a command ignoring what it was
// asked.
func TestWorldCommandsAllAnswerForHelp(t *testing.T) {
	x := newTestShell(t)
	x.grid.objectsErr = errors.New("this must not be reached")
	x.grid.presenceErr = x.grid.objectsErr
	x.grid.regionErr = x.grid.objectsErr
	x.grid.neighboursErr = x.grid.objectsErr

	for _, name := range []string{
		"where", "who", "look", "neighbors", "caps", "features", "worn", "objects",
	} {
		got := x.do(t, name+" --help")
		if !strings.Contains(got, name) {
			t.Errorf("%s --help should print its own usage, got %q", name, got)
		}
		if strings.Contains(got, "this must not be reached") {
			t.Errorf("%s --help ran the command anyway:\n%s", name, got)
		}
	}
}

// TestObjectsListsTheObjectsAndThenTheirPrims.
//
// An object is a linkset, and what a person means by one is its root.
// Listing every prim turns a hundred things into a thousand lines, most
// of them called "Object" and placed at an offset from something the
// listing does not name -- so the roots are the listing, and -c opens
// them up.
func TestObjectsListsTheObjectsAndThenTheirPrims(t *testing.T) {
	x := newTestShell(t)
	child := msg.MustParseUUID("f3a97e57-7e57-c0de-7a4e-4489268eda7a")
	x.grid.objects = []*sl.Seen{
		{Object: sl.Object{ID: testLamp, Local: 1, Name: "TrioBox"}, PCode: 9,
			Position: msg.Vector3{X: 30, Y: 76, Z: 1000}},
		{Object: sl.Object{ID: child, Local: 2, Name: "TrioChild"}, PCode: 9,
			Parent: 1, Position: msg.Vector3{X: 3}},
	}

	got := x.do(t, "objects")
	if !strings.Contains(got, "TrioBox") {
		t.Errorf("the object itself should be listed:\n%s", got)
	}
	if strings.Contains(got, "TrioChild") {
		t.Errorf("a prim inside an object should not be a line of its own:\n%s", got)
	}
	// What was left out is said, rather than a listing that quietly
	// claims the region holds less than it does.
	if !strings.Contains(got, "1 more prim, not shown") {
		t.Errorf("the prims left out should be counted:\n%s", got)
	}

	got = x.do(t, "objects -c")
	if !strings.Contains(got, "  "+child.String()) {
		t.Errorf("-c should list the prims, indented under the object:\n%s", got)
	}
	if !strings.Contains(got, "offset 3, 0, 0") {
		t.Errorf("a prim's position is an offset from its root:\n%s", got)
	}
	if strings.Contains(got, "not shown") {
		t.Errorf("nothing was left out, so nothing should be counted:\n%s", got)
	}
}

// TestObjectsSearchesTheNamesInsideToo: browsing shows the objects,
// searching shows what was searched for.  The name a person remembers
// is often on a prim inside, and being told nothing is here -- when it
// is standing in front of them -- would be a lie by omission.
func TestObjectsSearchesTheNamesInsideToo(t *testing.T) {
	x := newTestShell(t)
	child := msg.MustParseUUID("f3a97e57-7e57-c0de-7a4e-4489268eda7a")
	other := msg.MustParseUUID("95647e57-7e57-c0de-6f38-c33b7242cf23")
	x.grid.objects = []*sl.Seen{
		{Object: sl.Object{ID: testLamp, Local: 1, Name: "TrioBox"}, PCode: 9},
		{Object: sl.Object{ID: child, Local: 2, Name: "HearthEmbers"}, PCode: 9, Parent: 1},
		{Object: sl.Object{ID: other, Local: 3, Name: "Flames"}, PCode: 9, Parent: 1},
	}

	got := x.do(t, "objects HearthEmbers")
	if !strings.Contains(got, "TrioBox") {
		t.Errorf("the object holding the match should be named:\n%s", got)
	}
	if !strings.Contains(got, "HearthEmbers") {
		t.Errorf("the prim that was searched for should be shown without -c:\n%s", got)
	}
	if strings.Contains(got, "Flames") {
		t.Errorf("a prim nobody asked about should stay inside:\n%s", got)
	}
}

// TestObjectsShowsAPrimWhoseRootIsNotThere: a child whose root has not
// been described has nothing to sit under, and the region really does
// hold it.
func TestObjectsShowsAPrimWhoseRootIsNotThere(t *testing.T) {
	x := newTestShell(t)
	orphan := msg.MustParseUUID("d7a97e57-7e57-c0de-6e78-35d45dd1cdb0")
	x.grid.objects = []*sl.Seen{
		{Object: sl.Object{ID: orphan, Local: 9, Name: "HearthEmbers"}, PCode: 9,
			Parent: 4242, Position: msg.Vector3{X: -29.2}},
	}

	if got := x.do(t, "objects"); !strings.Contains(got, "1 more prim, not shown") {
		t.Errorf("an orphan prim should be counted, not dropped:\n%s", got)
	}
	got := x.do(t, "objects -c")
	if !strings.Contains(got, "HearthEmbers") {
		t.Errorf("-c should list it:\n%s", got)
	}
	if !strings.Contains(got, "from a root nothing has described") {
		t.Errorf("and should say why it is not under anything:\n%s", got)
	}
}

// TestObjectsNamesTheOwner: "whose is that" is the question a listing
// of a region full of other people's things is usually being asked.
func TestObjectsNamesTheOwner(t *testing.T) {
	x := newTestShell(t)
	owner := msg.MustParseUUID("d22b7e57-7e57-c0de-0e4e-00000000000a")
	stranger := msg.MustParseUUID("d22b7e57-7e57-c0de-0e4e-00000000000b")
	child := msg.MustParseUUID("f3a97e57-7e57-c0de-7a4e-4489268eda7a")
	unowned := msg.MustParseUUID("95647e57-7e57-c0de-6f38-c33b7242cf23")
	x.grid.objects = []*sl.Seen{
		{Object: sl.Object{ID: testSomebody, Local: 1, Name: "Wearer"}, PCode: pcodeAvatar, Owner: owner},
		{Object: sl.Object{ID: testLamp, Local: 2, Name: "a lamp"}, PCode: 9, Owner: owner},
		{Object: sl.Object{ID: child, Local: 3, Name: "the shade"}, PCode: 9, Parent: 2, Owner: owner},
		// Nobody has said who owns this one, which is not the same as
		// saying nobody owns it.
		{Object: sl.Object{ID: unowned, Local: 4, Name: "a mystery"}, PCode: 9},
	}
	x.grid.AnswerNames(t, map[msg.UUID]string{
		owner: "Kerra Yule", stranger: "Somebody Else", testSomebody: "Wearer Resident",
	})

	got := x.do(t, "objects -c")

	// The owner heads their things and is said once, not down a column.
	if !strings.Contains(got, "\nKerra Yule\n") && !strings.HasPrefix(got, "Kerra Yule\n") {
		t.Errorf("the owner should head their objects:\n%s", got)
	}
	if n := strings.Count(got, "Kerra Yule"); n != 1 {
		t.Errorf("the owner was named %d times, want once:\n%s", n, got)
	}
	// Their object is under it, and the prim inside is under that.
	if !strings.Contains(got, "\n  "+testLamp.String()) {
		t.Errorf("an object should be indented under its owner:\n%s", got)
	}
	if !strings.Contains(got, "\n    "+child.String()) {
		t.Errorf("a prim should be indented under its object:\n%s", got)
	}
	// Things no owner has been said for are a group of their own, last,
	// and named as the open question it is rather than as an id.
	if !strings.Contains(got, "(owner not known)") {
		t.Errorf("an object whose owner is unknown should say so:\n%s", got)
	}
	if strings.Index(got, "(owner not known)") < strings.Index(got, "Kerra Yule") {
		t.Errorf("the nameless group should come last:\n%s", got)
	}
	if strings.Contains(got, "00000000-0000") {
		t.Errorf("an unknown owner should not print as an id:\n%s", got)
	}
}

// TestObjectsSaysWhoIsWearingSomethingOnlyWhenItIsNotTheirs: an avatar
// wears its own things, so naming the wearer beside the owner is the
// same word twice.  The case worth a word is the other one.
func TestObjectsSaysWhoIsWearingSomethingOnlyWhenItIsNotTheirs(t *testing.T) {
	x := newTestShell(t)
	wearer := msg.MustParseUUID("d22b7e57-7e57-c0de-0e4e-00000000000c")
	other := msg.MustParseUUID("d22b7e57-7e57-c0de-0e4e-00000000000d")
	borrowed := msg.MustParseUUID("95647e57-7e57-c0de-6f38-c33b7242cf23")
	x.grid.objects = []*sl.Seen{
		{Object: sl.Object{ID: wearer, Local: 1}, PCode: pcodeAvatar},
		{Object: sl.Object{ID: testLamp, Local: 2, Name: "own hat"}, PCode: 9,
			Parent: 1, AttachPoint: 4, Owner: wearer},
		{Object: sl.Object{ID: borrowed, Local: 3, Name: "borrowed hat"}, PCode: 9,
			Parent: 1, AttachPoint: 5, Owner: other},
	}
	x.grid.AnswerNames(t, map[msg.UUID]string{
		wearer: "Wearer Resident", other: "Somebody Else",
	})

	got := x.do(t, "objects")
	for _, line := range strings.Split(got, "\n") {
		if strings.Contains(line, "own hat") && strings.Contains(line, ", by ") {
			t.Errorf("an avatar wearing its own thing needs no second name: %q", line)
		}
		if strings.Contains(line, "borrowed hat") && !strings.Contains(line, "by Wearer Resident") {
			t.Errorf("somebody wearing another's thing is worth saying: %q", line)
		}
	}
}

// TestObjectsFiltersByOwner: a region is mostly other people's things,
// so "only mine" and "only theirs" are the questions being asked.
func TestObjectsFiltersByOwner(t *testing.T) {
	x := newTestShell(t)
	kerra := msg.MustParseUUID("d22b7e57-7e57-c0de-0e4e-00000000000a")
	somebody := msg.MustParseUUID("d22b7e57-7e57-c0de-0e4e-00000000000b")
	theirs := msg.MustParseUUID("95647e57-7e57-c0de-6f38-c33b7242cf23")
	nameless := msg.MustParseUUID("f3a97e57-7e57-c0de-7a4e-4489268eda7a")
	unknown := msg.MustParseUUID("d22b7e57-7e57-c0de-0e4e-00000000000e")
	x.grid.objects = []*sl.Seen{
		{Object: sl.Object{ID: testLamp, Local: 1, Name: "a lamp"}, PCode: 9, Owner: kerra},
		{Object: sl.Object{ID: theirs, Local: 2, Name: "a bench"}, PCode: 9, Owner: somebody},
		{Object: sl.Object{ID: nameless, Local: 3, Name: "a mystery"}, PCode: 9, Owner: unknown},
	}
	x.grid.AnswerNames(t, map[msg.UUID]string{
		kerra: "Kerra Yule", somebody: "Somebody Else",
	})

	// A pattern, matched without regard to case: nobody types a
	// resident's capitals the way they were registered.
	got := x.do(t, "objects --owner kerra")
	if !strings.Contains(got, "a lamp") || strings.Contains(got, "a bench") {
		t.Errorf("--owner kerra should be one person's things:\n%s", got)
	}
	if got2 := x.do(t, "objects --owner KERRA"); got2 != got {
		t.Errorf("the match should ignore case:\n%s", got2)
	}
	// It is a regular expression, not a word.
	if got := x.do(t, "objects --owner '^Somebody'"); !strings.Contains(got, "a bench") {
		t.Errorf("--owner should take a pattern:\n%s", got)
	}

	// A uuid names somebody exactly, which is the only way to tell two
	// residents of the same name apart -- or to ask about one the
	// region has not answered about at all.
	if got := x.do(t, "objects --owner "+somebody.String()); !strings.Contains(got, "a bench") ||
		strings.Contains(got, "a lamp") {
		t.Errorf("--owner UUID should be that owner exactly:\n%s", got)
	}
	if got := x.do(t, "objects --owner "+unknown.String()); !strings.Contains(got, "a mystery") {
		t.Errorf("a uuid should find an owner nobody has named:\n%s", got)
	}

	// A pattern cannot match a name nobody has answered with, and how
	// many were passed over that way is worth saying: it is the
	// difference between "nobody here owns one" and "nobody has said".
	got = x.do(t, "objects --owner kerra")
	if !strings.Contains(got, "1 prim whose owner nobody has named") {
		t.Errorf("the unnamed owners passed over should be counted:\n%s", got)
	}

	// And a pattern that is not one says so rather than matching
	// nothing quietly.
	if got := x.do(t, "objects --owner '['"); !strings.Contains(got, "--owner wants a uuid or a pattern") {
		t.Errorf("a broken pattern should be reported: %q", got)
	}
}

// TestNeighboursSaysWhetherThisAvatarCanWalkOutOfTheRegion: off is the
// answer somebody gets when the avatar has stopped at a border, so it
// has to say what it means rather than printing an empty list.
func TestNeighboursSaysWhetherThisAvatarCanWalkOutOfTheRegion(t *testing.T) {
	x := newTestShell(t)

	got := x.do(t, "neighbors")
	if !strings.Contains(got, "off") || !strings.Contains(got, "walk over a border") {
		t.Errorf("neighbors off printed %q", got)
	}

	// On with nothing held is the ordinary state away from a border,
	// and reads nothing like a failure.
	x.grid.neighbours = sl.Neighbours{On: true}
	got = x.do(t, "neighbors")
	if !strings.Contains(got, "on") || !strings.Contains(got, "no circuit is open") {
		t.Errorf("neighbors on with nothing held printed %q", got)
	}
}

// TestNeighboursIsNeighborsSpeltTheOtherWay: both spellings are one
// command, so either turns the circuits on and off.
func TestNeighboursIsNeighborsSpeltTheOtherWay(t *testing.T) {
	if commands["neighbours"] != commands["neighbors"] {
		t.Fatal("neighbours and neighbors are different commands")
	}
	x := newTestShell(t)
	x.do(t, "neighbours on")
	if !x.grid.neighbours.On {
		t.Error("neighbours on did not turn the circuits on")
	}
	if got := x.do(t, "neighbors"); !strings.Contains(got, "neighbors are on") {
		t.Errorf("neighbors after neighbours on printed %q", got)
	}
}

// TestNeighboursListsWhatIsHeldTheWayRegionsDoes: the name and the grid
// square are what say which region, which is why they lead the line, and
// the packet count is what says the circuit is alive.
func TestNeighboursListsWhatIsHeldTheWayRegionsDoes(t *testing.T) {
	x := newTestShell(t)
	x.grid.neighbours = sl.Neighbours{
		On: true,
		Held: []sl.Neighbour{
			{
				Handle: msg.RegionHandle(43646, 43648), Addr: "203.0.113.11:13032",
				Name: "Pelmar Mill", Handshook: true, Heard: 412,
			},
			// One that was dialed and has sent no handshake yet,
			// which is not the same as an offer that came to nothing.
			{Handle: msg.RegionHandle(43648, 43647), Addr: "203.0.113.12:13011"},
		},
	}

	got := x.do(t, "neighbors")
	lines := strings.Split(strings.TrimRight(got, "\n"), "\n")
	if len(lines) != 3 {
		t.Fatalf("neighbors printed %d lines, want a state and its two circuits:\n%s",
			len(lines), got)
	}
	if !strings.Contains(lines[0], "2 circuits held") {
		t.Errorf("the state line reads %q", lines[0])
	}
	for _, want := range []string{"Pelmar Mill", "43646, 43648", "203.0.113.11:13032", "412 heard"} {
		if !strings.Contains(lines[1], want) {
			t.Errorf("the listing should carry %q: %q", want, lines[1])
		}
	}
	// A name arrives in the handshake, so a circuit without one has
	// none to print and says so rather than leaving the column blank.
	if !strings.Contains(lines[2], "no handshake yet") || !strings.Contains(lines[2], "43648, 43647") {
		t.Errorf("an unanswered circuit reads %q", lines[2])
	}
	// The handle is deliberately not in the line: nothing is addressed
	// by a neighbor's, and regions is where a number is wanted.
	if strings.Contains(got, "47991483540340736") {
		t.Errorf("the listing carries a handle nobody can use:\n%s", got)
	}
}

// TestANeighbourRowFitsAnEightyColumnTerminal: the listing is copied
// into "man neighbors", where every example line is indented by four
// spaces, so a row that only just fits 80 on its own wraps on the page
// and reads as two circuits instead of one.
//
// The row is checked at its widest ordinary size rather than at the
// size of any particular neighbor: a name that fills its column, and
// an address of a dotted quad and a five-digit simulator port.  Nothing
// here is truncated -- a name or an address longer than its column pads
// out rather than being cut, and the line grows -- so what this holds
// to is that the ordinary line has room for the indent.
func TestANeighbourRowFitsAnEightyColumnTerminal(t *testing.T) {
	x := newTestShell(t)
	const (
		fullName = "Pelmar Reach Waterside Crossings" // 32, the name column
		indent   = 4                                  // what man puts in front of an example
	)
	if len(fullName) != 32 {
		t.Fatalf("the name column is 32 wide; this test's name is %d", len(fullName))
	}
	x.grid.neighbours = sl.Neighbours{
		On: true,
		Held: []sl.Neighbour{{
			Handle: msg.RegionHandle(43646, 43648), Addr: "203.0.113.11:13032",
			Name: fullName, Handshook: true, Heard: 412,
		}},
	}

	got := x.do(t, "neighbors")
	if !strings.Contains(got, fullName) {
		t.Fatalf("neighbors printed %q", got)
	}
	for _, line := range strings.Split(strings.TrimRight(got, "\n"), "\n") {
		if n := len(line) + indent; n > 78 {
			t.Errorf("a line is %d columns once man has indented it, which wraps:\n%s",
				n, line)
		}
	}
}

// TestNeighboursTurnsThemOnAndOffAndSaysWhatItGot: the change costs the
// daemon a socket per neighboring region for as long as it is on, so it
// is worth being sure the word reached the session and that the answer
// describes what is held afterwards rather than before.
func TestNeighboursTurnsThemOnAndOffAndSaysWhatItGot(t *testing.T) {
	x := newTestShell(t)

	if got := x.do(t, "neighbors on"); !strings.Contains(got, "on") {
		t.Errorf("neighbors on printed %q", got)
	}
	if !x.grid.neighbours.On {
		t.Error("the session was not turned on")
	}

	// Turning them off drops what is held, so the state and the listing
	// have to agree about it in the one answer.
	x.grid.neighbours.Held = []sl.Neighbour{
		{Handle: msg.RegionHandle(43646, 43648), Name: "Pelmar Mill", Handshook: true},
	}
	got := x.do(t, "neighbors off")
	if !strings.Contains(got, "off") || strings.Contains(got, "Pelmar Mill") {
		t.Errorf("neighbors off printed %q", got)
	}
	if x.grid.neighbours.On || len(x.grid.neighbours.Held) != 0 {
		t.Errorf("the session is %+v after being turned off", x.grid.neighbours)
	}

	// Case is not the argument's business: somebody typing at a prompt
	// has the shift key wherever they left it.
	if got := x.do(t, "neighbors ON"); !strings.Contains(got, "on") || !x.grid.neighbours.On {
		t.Errorf("neighbors ON printed %q", got)
	}
}

// TestNeighboursRefusesAWordItDoesNotUnderstand: anything taken as a
// word it did not know would be a session left exactly as it was by a
// command that looked like it had changed it.
func TestNeighboursRefusesAWordItDoesNotUnderstand(t *testing.T) {
	x := newTestShell(t)

	for _, bad := range []string{"neighbors yes", "neighbors 1", "neighbors on off"} {
		got := x.do(t, bad)
		if !strings.Contains(got, "usage: neighbors") {
			t.Errorf("%q printed %q, want the usage line", bad, got)
		}
		if x.grid.neighbours.On {
			t.Fatalf("%q turned them on anyway", bad)
		}
	}
	// The one that names a word says which word, since "on off" is a
	// count and "yes" is a synonym somebody expected to work.
	if got := x.do(t, "neighbors yes"); !strings.Contains(got, `"yes" is neither on nor off`) {
		t.Errorf("the refusal should quote the word: %q", got)
	}
}

// TestNeighboursSaysWhyItCannotAnswer rather than printing "off", which
// is a real state and would be a lie.
func TestNeighboursSaysWhyItCannotAnswer(t *testing.T) {
	x := newTestShell(t)
	x.grid.neighboursErr = errors.New("the circuit is down")

	if got := x.do(t, "neighbors"); !strings.Contains(got, "the circuit is down") {
		t.Errorf("neighbors should report the failure, got %q", got)
	}
	if got := x.do(t, "neighbors on"); !strings.Contains(got, "the circuit is down") {
		t.Errorf("neighbors on should report the failure, got %q", got)
	}
}

// TestWhereSaysWhichControlsAScriptHolds: a line for the controls kept
// from the avatar and another for the ones passed on, each only when
// there are some, in words.
func TestWhereSaysWhichControlsAScriptHolds(t *testing.T) {
	x := newTestShell(t)

	if got := x.do(t, "where"); strings.Contains(got, "controls") {
		t.Errorf("where mentions controls when no script holds any:\n%s", got)
	}

	x.grid.presence.ScriptControlsTaken = agent.ControlAtPos | agent.ControlAtNeg
	got := x.do(t, "where")
	if !strings.Contains(got, "\n  controls taken by a script: forward, back\n") {
		t.Errorf("where did not name the controls taken:\n%s", got)
	}
	if strings.Contains(got, "passed on") {
		t.Errorf("where mentions controls passed on when there are none:\n%s", got)
	}

	x.grid.presence.ScriptControlsTaken = 0
	x.grid.presence.ScriptControlsPassedOn = agent.ControlUpPos | 0x40
	got = x.do(t, "where")
	if !strings.Contains(got, "\n  controls taken by a script and passed on: up, 0x00000040\n") ||
		strings.Contains(got, "controls taken by a script:") {
		t.Errorf("where did not name the controls passed on:\n%s", got)
	}
}

// TestWhereSaysTheHealthOnlyWhenItIsKnownAndBelowFull.
func TestWhereSaysTheHealthOnlyWhenItIsKnownAndBelowFull(t *testing.T) {
	x := newTestShell(t)

	// Not told: nothing, and a health of zero that was not said is not
	// a dead avatar.
	if got := x.do(t, "where"); strings.Contains(got, "health") {
		t.Errorf("where mentions health nobody said:\n%s", got)
	}

	x.grid.presence.HealthKnown, x.grid.presence.Health = true, 100
	if got := x.do(t, "where"); strings.Contains(got, "health") {
		t.Errorf("where mentions full health:\n%s", got)
	}

	// A whole number, as the viewer's status bar has it.
	x.grid.presence.Health = 73.9
	if got := x.do(t, "where"); !strings.Contains(got, "\n  health 73%\n") {
		t.Errorf("where did not say the health:\n%s", got)
	}

	x.grid.presence.Health = 0
	if got := x.do(t, "where"); !strings.Contains(got, "\n  health 0%\n") {
		t.Errorf("where did not say a health of zero that was said:\n%s", got)
	}
}
