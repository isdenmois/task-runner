GO ?= go
BIN_DIR ?= $(HOME)/.bin
COMPLETION_DIR ?= $(or $(XDG_CONFIG_HOME),$(HOME)/.config)/fish/completions
ALIASES := rr rt rb ri rid rit ru

.PHONY: build test install

build:
	$(GO) build -o bin/r ./cmd/r

test:
	$(GO) test ./...

install: build
	mkdir -p "$(BIN_DIR)" "$(COMPLETION_DIR)"
	install -m 0755 bin/r "$(BIN_DIR)/r"
	for a in $(ALIASES); do ln -sf r "$(BIN_DIR)/$$a"; done
	for c in r $(ALIASES); do ./bin/r completions fish $$c > "$(COMPLETION_DIR)/$$c.fish"; done
