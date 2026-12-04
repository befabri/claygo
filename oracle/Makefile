CC      ?= cc
CFLAGS  ?= -O2 -Wall -Wextra -Wno-unused-parameter -Wno-missing-field-initializers
# Goldens are compared byte for byte, so every float operation must round on
# its own. A compiler that fuses multiply-adds, as builds for x86-64-v3 or
# arm64 do, moves results by the last bit; Go does not fuse them here.
FPFLAGS := -ffp-contract=off
SRC     := main.c
BIN     := oracle
BIN_UPSTREAM := oracle-upstream
BIN_NATIVE := oracle-native
PATCHES := $(sort $(wildcard patches/*.patch))
NATIVE_PATCHES := $(sort $(wildcard patches/*-native-*.patch))
EXT_HEADERS := $(sort $(wildcard patches/*.h))

.PHONY: all clean regenerate update-clay verify rebase-patch refresh-patch

all: $(BIN) $(BIN_UPSTREAM) $(BIN_NATIVE)

# clay_ext.h is the verbatim clay.h plus every patch under patches/, applied in
# name order. Each patch is dry-run first so a rejected hunk is reported (with
# its number and the offending file) before anything is written. Fuzz is
# disabled: a patch that only applies loosely is a patch that needs a rebase.
clay_ext.h: clay.h $(PATCHES)
clay_ext.h: BUILD_PATCHES = $(PATCHES)
clay_native.h: clay.h $(NATIVE_PATCHES)
clay_native.h: BUILD_PATCHES = $(NATIVE_PATCHES)
clay_ext.h clay_native.h:
	@cp clay.h $@.tmp
	@for p in $(BUILD_PATCHES); do \
		echo "  patch $$p"; \
		if ! patch --dry-run --silent --fuzz=0 --no-backup-if-mismatch $@.tmp < $$p; then \
			echo "$@: FAILED — $$p does not apply to clay.h."; \
			echo "Upstream changed code the extension patches. Rebase it: make rebase-patch P=$$p, edit clay_ext.h.work, make refresh-patch P=$$p (oracle/UPSTREAM.md, Extensions)."; \
			rm -f $@.tmp; exit 1; \
		fi; \
		patch --silent --fuzz=0 --no-backup-if-mismatch $@.tmp < $$p; \
	done
	@mv $@.tmp $@

# The patched oracle: every scene, upstream and extension. clay_ext.h
# #includes patches/*.h, so the binary depends on them directly.
$(BIN): $(SRC) clay_ext.h $(EXT_HEADERS)
	$(CC) $(CFLAGS) $(FPFLAGS) -o $@ $(SRC)

# The verbatim oracle: built straight from clay.h, lists only upstream scenes.
$(BIN_UPSTREAM): $(SRC) clay.h
	$(CC) $(CFLAGS) $(FPFLAGS) -DCLAY_ORACLE_UPSTREAM -o $@ $(SRC)

# Native corrections only: no extension fields or implementation are compiled.
$(BIN_NATIVE): $(SRC) clay_native.h $(wildcard patches/native-*.h)
	$(CC) $(CFLAGS) $(FPFLAGS) -DCLAY_ORACLE_NATIVE -o $@ $(SRC)

# Regenerate every committed golden JSON file under ../testdata/. Upstream
# scenes come from the verbatim binary, native_ scenes from the native-only
# binary, and ext_ scenes from the fully patched one.
regenerate: all
	@mkdir -p ../testdata
	@set -e; for s in $$(./$(BIN_UPSTREAM) --list); do \
		echo "  regen $$s.golden.json"; \
		./$(BIN_UPSTREAM) $$s > ../testdata/$$s.golden.json; \
	done
	@set -e; for s in $$(./$(BIN_NATIVE) --list | grep '^native_'); do \
		echo "  regen $$s.golden.json (native correction)"; \
		./$(BIN_NATIVE) $$s > ../testdata/$$s.golden.json; \
	done
	@set -e; for s in $$(./$(BIN) --list | grep '^ext_'); do \
		echo "  regen $$s.golden.json (extension)"; \
		./$(BIN) $$s > ../testdata/$$s.golden.json; \
	done

# Re-vendor clay.h from upstream and regenerate goldens, recording the exact
# commit in CLAY_VERSION. Run this when the Clay repo changes. Examples:
#   make update-clay REF=v0.15
#   make update-clay REF=e6cc369
#   make update-clay CLAY_SRC=/path/to/clay     # offline, from a local checkout
update-clay:
	@CLAY_SRC="$(CLAY_SRC)" ./update-clay.sh $(REF)

# Edit or rebase an extension patch without touching its hunks by hand.
# rebase-patch applies P loosely onto its base (clay.h plus the patches that
# sort before it) and leaves the result in clay_ext.h.work, with any rejected
# hunks in clay_ext.h.work.rej, for editing as ordinary C. refresh-patch
# re-diffs clay_ext.h.work into P with current line numbers and context and
# proves the result applies with --fuzz=0. P defaults to the only patch under
# patches/ and must be given once there are several. See UPSTREAM.md.
P ?= $(if $(filter 1,$(words $(PATCHES))),$(PATCHES),)
rebase-patch:
	@./rebase-patch.sh rebase "$(P)"
refresh-patch:
	@./rebase-patch.sh refresh "$(P)"

# Reproducibility guard for CI: a clean rebuild + regenerate must not change any
# committed golden. Fails loudly on a stale/hand-edited golden or a clay.h bump
# that was committed without regenerating. Offline (no network).
#
# It also checks the disabled-extension contract against both corpora: the
# verbatim binary must list no ext_ scene, the patched binary must list every
# upstream scene, and the patched binary must reproduce every upstream golden
# byte for byte. Corrected native cases must match the independent native
# binary, including disabled scope entries. (Needs: cc, make, patch, git.)
verify:
	@$(MAKE) clean
	@$(MAKE) all
	@$(MAKE) regenerate
	@dirty="$$(git -C .. status --porcelain -- testdata/)"; \
	if [ -n "$$dirty" ]; then \
		echo "verify: FAILED — regenerated goldens differ from what is committed:"; \
		echo "$$dirty"; \
		echo "Run 'make -C oracle regenerate' and commit, or fix the divergence."; \
		exit 1; \
	fi
	@if ./$(BIN_UPSTREAM) --list | grep -q '^ext_'; then \
		echo "verify: FAILED — $(BIN_UPSTREAM) lists extension (ext_) scenes"; exit 1; \
	fi
	@for s in $$(./$(BIN_UPSTREAM) --list); do \
		if ! ./$(BIN) --list | grep -qx "$$s"; then \
			echo "verify: FAILED — $(BIN) does not list upstream scene $$s"; exit 1; \
		fi; \
		if ! ./$(BIN) $$s | cmp -s - ../testdata/$$s.golden.json; then \
			echo "verify: FAILED — the patched $(BIN) changes upstream scene $$s"; exit 1; \
		fi; \
	done
	@if ./$(BIN_NATIVE) --list | grep -q '^ext_'; then \
		echo "verify: FAILED — $(BIN_NATIVE) lists extension scenes"; exit 1; \
	fi
	@for s in $$(./$(BIN_NATIVE) --list); do \
		if ! ./$(BIN_NATIVE) $$s | cmp -s - ../testdata/$$s.golden.json; then \
			echo "verify: FAILED — native baseline changes golden $$s"; exit 1; \
		fi; \
		if ! ./$(BIN) $$s | cmp -s - ../testdata/$$s.golden.json; then \
			echo "verify: FAILED — extensions change native baseline $$s"; exit 1; \
		fi; \
		if ! ./$(BIN) --disabled-clip-scopes $$s | cmp -s - ../testdata/$$s.golden.json; then \
			echo "verify: FAILED — disabled ClipScopes change native baseline $$s"; exit 1; \
		fi; \
	done
	@echo "verify: OK — goldens reproduce; upstream corpus unchanged; disabled extensions preserve the native baseline"

clean:
	rm -f $(BIN) $(BIN_UPSTREAM) $(BIN_NATIVE) clay_ext.h clay_ext.h.tmp clay_native.h clay_native.h.tmp
