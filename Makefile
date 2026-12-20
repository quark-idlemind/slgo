# Build and install the commands in cmd/.
#
#	make                    build every command into bin/
#	make install            install every command where go install puts them
#	make slsh               build one into bin/
#	make slsh/install       install one
#	make install GOBIN=~/bin    install somewhere else
#	make clean              remove bin/
#
# The version every command prints for --version is read from what the Go
# toolchain records (internal/version).  Two things it does not record are
# set here: the branch, since a binary installed from a branch and then used
# should say so, and when a tree with edits in it was built, since its commit
# does not say.

PKG := github.com/quark-idlemind/slgo/internal/version

# Every directory in cmd is a command, so a new one needs nothing here.
CMDS := $(notdir $(wildcard cmd/*))

BRANCH := $(shell git rev-parse --abbrev-ref HEAD 2>/dev/null)
# The same test the toolchain makes for vcs.modified.
DIRTY := $(shell git status --porcelain 2>/dev/null | head -1)
LDFLAGS := -X $(PKG).branch=$(BRANCH)
ifneq ($(DIRTY),)
LDFLAGS += -X $(PKG).buildTime=$(shell date -u +%Y-%m-%dT%H:%M:%SZ)
endif

# Not into this directory, where go build would put them: slate is a
# package here, and a binary cannot be a directory's name.
BIN := bin

# Every target is a command, not a file, and slate is a directory too, so
# without .PHONY make would call it up to date.
.PHONY: all install clean $(CMDS) $(CMDS:%=%/install)

all:
	go build -ldflags "$(LDFLAGS)" -o $(BIN)/ ./cmd/...

install:
	go install -ldflags "$(LDFLAGS)" ./cmd/...

$(CMDS):
	go build -ldflags "$(LDFLAGS)" -o $(BIN)/ ./cmd/$@

$(CMDS:%=%/install): %/install:
	go install -ldflags "$(LDFLAGS)" ./cmd/$*

clean:
	rm -rf $(BIN)
