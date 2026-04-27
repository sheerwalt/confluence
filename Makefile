PREFIX ?= /usr/local
BINDIR := $(PREFIX)/bin
MANDIR := $(PREFIX)/share/man/man1
BASHCOMPDIR := $(PREFIX)/share/bash-completion/completions
ZSHCOMPDIR  := $(PREFIX)/share/zsh/site-functions
FISHCOMPDIR := $(PREFIX)/share/fish/vendor_completions.d

.PHONY: build test install uninstall man completions clean

build:
	go build -o confluence .

test:
	go test ./... -v

man: build
	./confluence man ./man

completions: build
	mkdir -p completions
	./confluence completion bash > completions/confluence.bash
	./confluence completion zsh  > completions/_confluence
	./confluence completion fish > completions/confluence.fish

install: build man completions
	install -d $(BINDIR)
	install -m 755 confluence $(BINDIR)/confluence
	install -d $(MANDIR)
	install -m 644 man/confluence.1 $(MANDIR)/
	install -d $(BASHCOMPDIR)
	install -m 644 completions/confluence.bash $(BASHCOMPDIR)/confluence
	install -d $(ZSHCOMPDIR)
	install -m 644 completions/_confluence $(ZSHCOMPDIR)/_confluence
	install -d $(FISHCOMPDIR)
	install -m 644 completions/confluence.fish $(FISHCOMPDIR)/confluence.fish

uninstall:
	rm -f $(BINDIR)/confluence
	rm -f $(MANDIR)/confluence.1
	rm -f $(BASHCOMPDIR)/confluence
	rm -f $(ZSHCOMPDIR)/_confluence
	rm -f $(FISHCOMPDIR)/confluence.fish

clean:
	rm -f confluence
	rm -rf man/ completions/
