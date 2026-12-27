# Build NaviBeat Mixes into an installable .ndp (a zip of manifest.json + plugin.wasm).
#
# TinyGo is preferred because it produces a much smaller binary, but plain Go
# works: Navidrome's own example Makefile supports both, and the WASM ABI is
# the same either way. See README for the measured size difference.
#
# TWO DOWNLOADS FROM ONE SOURCE (0.9.20 on), NAMES SWAPPED IN 0.9.35:
#
#   navibeat-mixes.ndp                  built with -tags scrobbles, Navidrome 0.64.0 and newer
#   navibeat-mixes-navidrome-0.63.ndp   default build, Navidrome 0.63.1 to 0.63.x
#
# They cannot be one file. The scrobbles build imports
# scrobbleretriever_getscrobbles, and a server older than 0.64.0 has no such
# host function, so it refuses to load the plugin at all (see history_none.go).
#
# ⛔ THE FILE NAME IS THE PLUGIN'S IDENTITY in Navidrome (plugins/package.go,
# pluginIDFromPath; manager_sync.go on 0.63.2), and its settings row and its KV
# store directory (host_kvstore.go, DataFolder/plugins/<name>) hang off it. One
# release cannot carry two assets of the same name, so one of the two has to be
# renamed by hand to navibeat-mixes.ndp after download, or it is a second
# plugin with an empty listening clock.
#
# Up to 0.9.34 the file that needed renaming was the 0.64 one, and on v0.9.33
# that was 1031 of 1322 downloads: four people in five had to rename a file.
# From 0.9.35 the plain name is the build for current Navidrome, and the long
# name is the one for 0.63.x, which is the shrinking side.
#
# ⛔ THE RISK OF THE SWAP, and every release note for 0.9.35 must LEAD with it:
# somebody on Navidrome 0.63.x who takes navibeat-mixes.ndp out of habit gets a
# file their server refuses to load. They need navibeat-mixes-navidrome-0.63.ndp,
# saved as navibeat-mixes.ndp.
NDP    := navibeat-mixes.ndp
NDP63  := navibeat-mixes-navidrome-0.63.ndp
TINYGO := $(shell command -v tinygo 2> /dev/null)
# The ONE source of truth for the version. Navidrome shows this string in its
# Plugins list, so it is what a user reads back to you in a bug report.
VERSION := $(shell python3 -c "import json;print(json.load(open('manifest.json'))['version'])")

.PHONY: all test test-engine clean check-emdash check-version release-tag

all: $(NDP) $(NDP63)

SOURCES := main.go $(wildcard *.go) $(wildcard internal/*/*.go) go.mod

# The wasm for Navidrome 0.64.0 and newer, with the play history read compiled
# in (history_scrobbles.go, similar_scrobbles.go).
build/navidrome-0.64/plugin.wasm: $(SOURCES)
	@mkdir -p $(dir $@)
ifdef TINYGO
	tinygo build -tags scrobbles -target wasip1 -buildmode=c-shared -o $@ .
else
	GOOS=wasip1 GOARCH=wasm go build -tags scrobbles -buildmode=c-shared -o $@ .
endif

# The wasm for Navidrome 0.63.x: the default build, which imports no host
# function a 0.63 server lacks (history_none.go).
build/navidrome-0.63/plugin.wasm: $(SOURCES)
	@mkdir -p $(dir $@)
ifdef TINYGO
	tinygo build -target wasip1 -buildmode=c-shared -o $@ .
else
	GOOS=wasip1 GOARCH=wasm go build -buildmode=c-shared -o $@ .
endif

# manifest.json in the repo is the manifest of the 0.64 and newer build: it
# declares scrobbleRetriever, which that build needs, because Navidrome
# registers the scrobble host functions only for a plugin that declares it
# (plugins/manager_loader.go).
#
# The 0.63 package gets a copy WITHOUT that permission. Declaring it would not
# break anything (0.63.x drops the unknown key), but it would show the admin a
# permission whose reason describes a read that build never makes.
build/navidrome-0.63/manifest.json: manifest.json
	@mkdir -p $(dir $@)
	python3 -c "import json,sys;m=json.load(open('manifest.json'));m['permissions'].pop('scrobbleRetriever',None);json.dump(m,open(sys.argv[1],'w'),ensure_ascii=False,indent=2)" $@

$(NDP): build/navidrome-0.64/plugin.wasm manifest.json
	@rm -f $@
	zip -j $@ manifest.json build/navidrome-0.64/plugin.wasm

$(NDP63): build/navidrome-0.63/plugin.wasm build/navidrome-0.63/manifest.json
	@rm -f $@
	zip -j $@ build/navidrome-0.63/manifest.json build/navidrome-0.63/plugin.wasm

# Unit tests run natively. The PDK ships stub implementations behind
# `//go:build !wasip1` precisely so plugin logic stays testable off-target.
#
# ./internal/... and not ./...: the root package imports the extism PDK, whose
# host bindings exist only for wasip1, so it cannot compile for the host at
# all. Everything worth testing lives under internal/ for exactly that reason.
test:
	go test ./internal/...

# The same code inside the engine Navidrome runs plugins in (#504184): native
# tests passed while every arm64 server outside UTC crashed. Needs TinyGo, and
# proves something only on an arm64 machine. See dev/enginetest/main.go.
test-engine:
	@mkdir -p build
	tinygo build -target wasip1 -o build/enginecheck.wasm ./internal/collector/enginecheck
	cd dev/enginetest && go run . ../../build/enginecheck.wasm

# Hard project rule: no em dash anywhere, including code and comments.
#
# Portable on purpose. The old line used `grep -P`, which macOS's BSD grep
# rejects ("invalid option -- P", exit 2); with stderr discarded and the exit
# negated, that error read as a pass, so the check passed on every Mac build
# whatever the tree held (measured 2026-10-21 with a planted em dash). The
# pattern is now the literal UTF-8 bytes, and any grep exit other than
# 0 (found) or 1 (clean) fails the target instead of passing it.
check-emdash:
	@out=$$(grep -rn --exclude-dir=.git "$$(printf '\342\200\224')" .); rc=$$?; \
	if [ $$rc -eq 0 ]; then echo "$$out"; echo "em dash found"; exit 1; fi; \
	if [ $$rc -ne 1 ]; then echo "em dash check could not run (grep exit $$rc)"; exit 1; fi
	@echo "no em dash"

# THE GUARD, and it exists because the two drifted for four releases.
#
# The git tag and the version inside manifest.json are independent strings and
# nothing ever compared them. Measured 2026-08-07:
#
#   tag v0.1.0 -> manifest 0.1.0   ok
#   tag v0.3.0 -> manifest 0.3.0   ok
#   tag v0.4.0 -> manifest 0.3.0   DRIFT
#   tag v0.6.0 -> manifest 0.5.0   DRIFT, and this is the newest release
#
# The consequence is not cosmetic. Navidrome shows the MANIFEST version in its
# Plugins list, so a user on the latest release reads "0.5.0" while the repo
# calls it v0.6.0, and neither of you can tell whether they are up to date. A
# reporter saying "it does not work well at this version" then means nothing.
check-version:
	@test -n "$(VERSION)" || (echo "manifest.json has no version"; exit 1)
	@if git rev-parse "v$(VERSION)" >/dev/null 2>&1; then \
		echo "tag v$(VERSION) already exists; bump manifest.json first"; exit 1; \
	fi
	@echo "manifest version $(VERSION), tag v$(VERSION) is free"

# Tag from the manifest rather than by hand, so they cannot disagree again.
# Pushing the tag and cutting the release stay manual on purpose: publishing is
# a decision, not a build step.
check-schema:
	@python3 scripts/check-manifest-schema.py

release-tag: check-version check-schema test test-engine check-emdash $(NDP) $(NDP63)
	git tag "v$(VERSION)"
	@echo "tagged v$(VERSION). Now: git push origin v$(VERSION) && gh release create v$(VERSION) $(NDP) $(NDP63)"
	@echo "Release notes must LEAD with the files (CHANGELOG.md has the text): $(NDP) is for Navidrome 0.64.0 and newer;"
	@echo "on 0.63.x download $(NDP63) and save it as $(NDP) in the plugins folder."

# The last two names are what builds before 0.9.35 left behind: the default
# wasm in the repo root, and the 0.64 asset under its old long name.
clean:
	rm -rf build $(NDP) $(NDP63) plugin.wasm navibeat-mixes-navidrome-0.64.ndp
