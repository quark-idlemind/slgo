who lists the other avatars in the region, nearest first.  It is the
people half of what `objects` does for the furniture: `where` says
where this avatar is standing, `look` describes the region, and this
names who else is in it.

    who
    who am i

With no argument it lists them.  Each line is a number, the name, the
distance in meters and the key.  The distance is a straight line
through all three axes rather than a distance across the ground, so
somebody a hundred meters overhead is a hundred meters away and not the
nearest person in the room.  This avatar is not in its own listing.
When nobody else is in range, it says so.

## The number down the left is meant to be typed

It is not decoration.  Every command that names a person -- `im`,
`chat`, `give`, `offer` -- takes a number in place of a name, and it
means whoever was on that line of the last listing this shell printed.

That makes it the shell's count rather than the region's.  A second run
renumbers everybody, since somebody who has walked closer changes
places; and a listing from some other command -- `friends`, `lookup` --
replaces it, so the number to use is always the one from the listing
still on the screen.

## Who this avatar is

`who am i` prints the name of the avatar this shell is running as, and
nothing else.  The case of the words does not matter, so `who am I` is
the same.  It leaves the numbers of the last listing as they were.

## A name that has not arrived yet

An avatar's name is only had by asking, and the answer is given a few
seconds to come back before the listing is printed.  Whoever is still
unanswered appears as the first eight characters of their key, in
brackets.  That is a question in flight rather than a person with no
name, and the next run usually has it.

## Examples

Who is here, and then a word to the second of them:

    who
    im 2 is the lantern by the gate yours?

See also: `map` for the same people drawn as a picture, `where`,
`look`, `objects`, `lookup` and `profile` for somebody who is not
standing here, and `im` for talking to one who is.
