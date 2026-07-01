BINARY     := hyprland-settings
PREFIX     ?= /usr/local
BINDIR     := $(PREFIX)/bin
DESKTOPDIR := $(PREFIX)/share/applications

.PHONY: all build install uninstall clean

all: build

build:
	go build -o $(BINARY) .

install: build
	install -Dm755 $(BINARY) $(DESTDIR)$(BINDIR)/$(BINARY)
	install -Dm644 $(BINARY).desktop $(DESTDIR)$(DESKTOPDIR)/$(BINARY).desktop

uninstall:
	rm -f $(DESTDIR)$(BINDIR)/$(BINARY)
	rm -f $(DESTDIR)$(DESKTOPDIR)/$(BINARY).desktop

clean:
	rm -f $(BINARY)
