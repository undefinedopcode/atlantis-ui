# As atlantis's:
#
#   make                  bin/atlui (and bin/demo, bin/spike)
#   make test             go test -race ./...
#   make install          $(PREFIX)/bin/atlui (PREFIX: ~/.local)
#   make uninstall
PREFIX ?= $(HOME)/.local
BINDIR ?= $(PREFIX)/bin
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)

.PHONY: all build test install uninstall
all: build

build:
	go build -ldflags "-X main.version=$(VERSION)" -o bin/ ./cmd/...

test:
	go test -race ./...

install: build
	install -d "$(DESTDIR)$(BINDIR)"
	install -m 0755 bin/atlui "$(DESTDIR)$(BINDIR)/atlui"
	@echo "installed $(DESTDIR)$(BINDIR)/atlui"

uninstall:
	rm -f "$(DESTDIR)$(BINDIR)/atlui"
