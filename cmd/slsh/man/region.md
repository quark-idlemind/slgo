`region` is the status of the region the avatar is in: which estate it
belongs to, what its simulator is running, how loaded it is, what it
holds and allows, and how long it has been up.

    region
    Testville (43648, 43648)
      uptime      not told to a viewer; "region uptime" runs a script to ask
      estate      Example Estate (999999999)
      owner       Example Resident
      product     Estate / Full Region
      rating      general
      version     Second Life Server 2026-01-01.1000
      host        simhost-example
      dilation    0.9970
      physics     44.90 frames a second
      spare       9.500 ms a frame
      scripts     2100 active
      scripts run 99.50%
      avatars     3 of 40
      objects     6120 of 15000
      bonus       1.50x objects
      water       20.0m
      terrain     raise 80.0m, lower -40.0m
      chat        whisper 10m, say 20m, shout 100m
      allowed     flying, pushing, direct teleport, voice, bots
      blocked     damage, terraforming, land resale
      stopped     nothing
      sandbox     no

Name one or more sections to print only those:

| section | what it has |
|---|---|
| uptime | how long the region has been up, and since when |
| estate | the estate's name, number and owner, the product and the rating |
| simulator | the server version and the host it runs on |
| load | time dilation, physics rate, spare time, scripts, avatars and objects |
| limits | object bonus, water height, terrain limits and chat ranges |
| rules | what the region allows and blocks, and what is switched off in it |

Sections print in that order, whatever order they are named in.  The
name of the region and its square on the grid are always first.

## Options

**-a, --all**

Every section, with the uptime asked for rather than explained.

## Uptime runs a script

Everything but the uptime comes from messages any viewer is sent or may
ask for.  No message to a viewer says when a region started; only
a script can ask.  So `region uptime` and `region -a` compile a short
script in one of the avatar's auto objects, the ones `slrun` uses, and
stop it when it has answered.  A bare `region` runs nothing, and says so
on the uptime line.

    region uptime
    Testville (43648, 43648)
      uptime      3d 4h 12m 9s, since 2026-01-02 03:04:05 PST

Both times are by the simulator's clock, and the one printed is in this
machine's time zone.  The auto object is put on if it is not worn.  With
every auto object in use it waits fifteen seconds for one, and a region
that has scripts stopped cannot answer; the uptime line then says why,
and the rest is printed.

## What the lines mean

The load is the simulator's newest report, which comes every two
seconds.  `simstats` has the rest of the report and its averages.

The rules are the region's.  The parcel the avatar is on may forbid
more, and `parcel` says what it does.

A part the region does not answer for costs its own line, with the
reason, and nothing else.

## Examples

    region
    region uptime
    region load rules
    region -a

See also: `look` for the region's key and how many objects have been
described, `simstats` for the load over the last minute, `parcel` for
the land under the avatar, `features` for what the simulator supports,
and `where` for the avatar's place in the region.
