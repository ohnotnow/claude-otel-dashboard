# Build the dashboard from a clone. It needs Go and Node.
#
#   make                               # build ./claude-otel-dashboard
#   make install                       # and copy it into ~/.local/bin
#   make install PREFIX=/somewhere     # or into /somewhere/bin

NAME := claude-otel-dashboard

PREFIX ?= $(HOME)/.local
BINDIR := $(PREFIX)/bin

VERSION := $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
BUILT   := $(shell date -u +%Y-%m-%d)

.PHONY: build install test

# The pages go inside the program, so they have to be built first.
build: node_modules
	npm run build
	go build -ldflags "-X main.version=$(VERSION) -X main.built=$(BUILT)" -o $(NAME) .

node_modules: package-lock.json
	npm ci
	touch node_modules

# Copy to a temporary name, then rename over the old program: macOS kills a
# program whose file has been overwritten in place.
install: build
	mkdir -p "$(BINDIR)"
	cp $(NAME) "$(BINDIR)/.$(NAME).tmp"
	mv -f "$(BINDIR)/.$(NAME).tmp" "$(BINDIR)/$(NAME)"
	@echo "Installed $(VERSION) to $(BINDIR)/$(NAME)"
	@case ":$$PATH:" in *":$(BINDIR):"*) ;; *) echo "$(BINDIR) isn't on your PATH yet." ;; esac

test:
	go vet ./...
	go test ./...
	npm run check
	npm run test
