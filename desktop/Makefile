# Burrow desktop (Wails). Every target is a plain `make <target>`: no env vars to set by hand.
#   make            build the app for this OS (build/bin/Burrow + burrow-hook)
#   make test       Go tests
#   make test-frontend   frontend tests (vitest: accented input in xterm.js)
#   make vet        go vet for this OS
#   make windows    cross-check (vet) and build for Windows (build/bin/Burrow.exe + burrow-hook.exe)
#   make package-windows   Windows installer build/bin/Burrow-amd64-installer.exe (needs makensis: apt install nsis)
#   make frontend   type-check + build the frontend only
#   make install    Linux: register Burrow in the app menu / dock

SHELL := /bin/bash

# wails lives in $(go env GOPATH)/bin, which is often missing from PATH.
export PATH := $(PATH):$(shell go env GOPATH)/bin

# Linux distros with webkit2gtk 4.1 only (Ubuntu 24.04+) need the webkit2_41 build tag.
ifeq ($(shell uname -s),Linux)
  ifeq ($(shell pkg-config --exists webkit2gtk-4.0 && echo y),)
    TAGS := -tags webkit2_41
  endif
endif

.DEFAULT_GOAL := build
.PHONY: build test test-frontend vet windows vet-windows build-windows package-windows frontend install help

build:
	scripts/build.sh $(TAGS)

test:
	go test ./...

test-frontend:
	npm --prefix frontend test

vet:
	go vet ./...

windows: vet-windows build-windows

vet-windows:
	GOOS=windows GOARCH=amd64 go vet ./...

build-windows:
	GOOS=windows GOARCH=amd64 scripts/build.sh -platform windows/amd64

package-windows:
	@command -v makensis >/dev/null || { echo "makensis not found: sudo apt install nsis" >&2; exit 1; }
	GOOS=windows GOARCH=amd64 scripts/build.sh -platform windows/amd64 -nsis

frontend:
	npm --prefix frontend run build

install: build
	scripts/install-desktop.sh

help:
	@sed -n '1,10p' Makefile
