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
BIN_UNPATCHED := oracle-unpatched
# Upstream scenes a native correction changes; see the file.
CORRECTED := CORRECTED_SCENES
PATCHES := $(sort $(wildcard patches/*.patch))
NATIVE_PATCHES := $(sort $(wildcard patches/*-native-*.patch))
EXT_HEADERS := $(sort $(wildcard patches/*.h))
# The native patch behind each native_ scene, by scene name prefix. A scene
# has to come out differently without its patch.
NATIVE_SCENES := \
	native_background_=patches/0000-native-background.patch \
	native_clip_=patches/0000-native-clipping.patch \
	native_text_wrap=patches/0000-native-text-wrap.patch
# native_ scenes verbatim Clay already gets right. They hold a correction to
# the upstream result in a case it must leave alone, and have to come out the
# same without their patch.
NATIVE_GUARDS := native_clip_culled
# oracle-without-<patch>, one for each native patch; see its rule.
WITHOUT := $(patsubst patches/%.patch,oracle-without-%,$(NATIVE_PATCHES))

# clay_ext.h is clay_native.h plus the extensions, and the patches apply in
# name order, here and in rebase-patch.sh.
ifneq ($(strip $(PATCHES)),$(strip $(NATIVE_PATCHES) $(filter-out $(NATIVE_PATCHES),$(PATCHES))))
$(error A native patch sorts after an extension patch. Number the native patches so that they come first: $(PATCHES))
endif

.PHONY: all clean regenerate update-clay verify rebase-patch refresh-patch

all: $(BIN) $(BIN_UPSTREAM) $(BIN_NATIVE) $(BIN_UNPATCHED)

# Writes $@ as the verbatim clay.h plus $(BUILD_PATCHES), in that order. Each
# patch is dry-run first so a rejected hunk is reported (with its number and
# the offending file) before anything is written. Fuzz is disabled: a patch
# that only applies loosely is a patch that needs a rebase.
define apply-patches
@cp clay.h $@.tmp
@for p in $(BUILD_PATCHES); do \
	echo "  patch $$p"; \
	if ! patch --dry-run --silent --fuzz=0 --no-backup-if-mismatch $@.tmp < $$p; then \
		echo "$@: FAILED — $$p does not apply to clay.h."; \
		echo "$(REJECTED)"; \
		rm -f $@.tmp; exit 1; \
	fi; \
	patch --silent --fuzz=0 --no-backup-if-mismatch $@.tmp < $$p; \
done
@mv $@.tmp $@
endef

# clay_ext.h is every patch under patches/ in name order, clay_native.h the
# native ones alone.
clay_ext.h: clay.h $(PATCHES)
clay_ext.h: BUILD_PATCHES = $(PATCHES)
clay_native.h: clay.h $(NATIVE_PATCHES)
clay_native.h: BUILD_PATCHES = $(NATIVE_PATCHES)
clay_ext.h clay_native.h: REJECTED = Upstream changed code the extension patches. Rebase it: make rebase-patch P=$$p, edit clay_ext.h.work, make refresh-patch P=$$p (oracle/UPSTREAM.md, Extensions).
clay_ext.h clay_native.h:
	$(apply-patches)

# clay_without_<patch>.h is clay_native.h short of one native patch.
clay_without_%.h: BUILD_PATCHES = $(filter-out patches/$*.patch,$(NATIVE_PATCHES))
clay_without_%.h: REJECTED = It builds on patches/$*.patch. Native patches have to apply one without the other: verify leaves each out in turn to show which correction a scene needs.
clay_without_%.h: clay.h $(NATIVE_PATCHES)
	$(apply-patches)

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

# The native scene list on the verbatim header. verify runs it to show that
# each native_ scene needs a native patch.
$(BIN_UNPATCHED): $(SRC) clay.h
	$(CC) $(CFLAGS) $(FPFLAGS) -DCLAY_ORACLE_NATIVE -DCLAY_ORACLE_HEADER='"clay.h"' -o $@ $(SRC)

# The native scene list without one native patch. verify builds one for each
# patch to show which correction a scene needs.
oracle-without-%: $(SRC) clay_without_%.h $(wildcard patches/native-*.h)
	$(CC) $(CFLAGS) $(FPFLAGS) -DCLAY_ORACLE_NATIVE -DCLAY_ORACLE_HEADER='"clay_without_$*.h"' -o $@ $(SRC)

# Regenerate every committed golden JSON file under ../testdata/. Upstream
# scenes come from the verbatim binary, native_ scenes from the native-only
# binary, and ext_ scenes from the fully patched one. An upstream scene the
# native baseline changes also gets <scene>.native.golden.json from the
# native-only binary; one it no longer changes loses that file.
#
# sh: stage BINARY SCENE FILE writes the scene's output to FILE.tmp for the
# caller to move into place, so a run that fails leaves no partial golden.
define stage
stage() { ./$$1 $$2 > $$3.tmp || { rm -f $$3.tmp; exit 1; }; }
endef

regenerate: all
	@mkdir -p ../testdata
	@rm -f ../testdata/*.golden.json.tmp
	@set -e; $(stage); for s in $$(./$(BIN_UPSTREAM) --list); do \
		golden=../testdata/$$s.golden.json; native=../testdata/$$s.native.golden.json; \
		echo "  regen $$s.golden.json"; \
		stage $(BIN_UPSTREAM) $$s $$golden; mv $$golden.tmp $$golden; \
		stage $(BIN_NATIVE) $$s $$native; \
		if cmp -s $$native.tmp $$golden; then \
			rm -f $$native.tmp $$native; \
		else \
			echo "  regen $$s.native.golden.json (native correction)"; \
			mv $$native.tmp $$native; \
		fi; \
	done
	@for f in ../testdata/*.native.golden.json; do \
		[ -e "$$f" ] || continue; \
		s=$$(basename "$$f" .native.golden.json); \
		if ! ./$(BIN_UPSTREAM) --list | grep -qx "$$s"; then \
			echo "  remove $$s.native.golden.json (not an upstream scene)"; \
			rm -f "$$f"; \
		fi; \
	done
	@set -e; $(stage); for s in $$(./$(BIN_NATIVE) --list | grep '^native_'); do \
		golden=../testdata/$$s.golden.json; \
		echo "  regen $$s.golden.json (native correction)"; \
		stage $(BIN_NATIVE) $$s $$golden; mv $$golden.tmp $$golden; \
	done
	@set -e; $(stage); for s in $$(./$(BIN) --list | grep '^ext_'); do \
		golden=../testdata/$$s.golden.json; \
		echo "  regen $$s.golden.json (extension)"; \
		stage $(BIN) $$s $$golden; mv $$golden.tmp $$golden; \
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

# The scenes $(CORRECTED) lists, each with its patch. One rule, shared with
# parity_test.go: a line whose first field starts with # is a comment, every
# other line is a scene and its patch, and no scene is listed twice.
corrected = awk '!NF || $$1 ~ /^\#/ { next } \
	NF != 2 { print "verify: FAILED — " FILENAME ":" NR ": want a scene and its patch" > "/dev/stderr"; exit 1 } \
	seen[$$1]++ { print "verify: FAILED — " FILENAME ":" NR ": " $$1 " is listed twice" > "/dev/stderr"; exit 1 } \
	{ print $$1, $$2 }' $(CORRECTED)

# sh: outcome BINARY SCENE sets the variable same to yes when the scene
# reproduces its golden, and to no when it comes out differently or fails an
# assertion of its own, which main.c reports as exit status 1. An engine
# error or a crash is neither, and fails verify. It writes to the directory
# the variable tmp names.
define outcome
outcome() { \
	rc=0; ./$$1 $$2 > $$tmp/out 2> $$tmp/err || rc=$$?; \
	if [ $$rc -gt 1 ]; then \
		echo "verify: FAILED — $$1 $$2 exited $$rc, which is not an assertion of the scene:"; \
		cat $$tmp/err; exit 1; \
	fi; \
	if [ $$rc -eq 0 ] && cmp -s $$tmp/out ../testdata/$$2.golden.json; then same=yes; else same=no; fi; \
}
endef

# Reproducibility guard for CI: a clean rebuild + regenerate must not change any
# committed golden. Fails loudly on a stale/hand-edited golden or a clay.h bump
# that was committed without regenerating. Offline (no network).
#
# Before the rebuild it checks that clay.h is the blob CLAY_VERSION records
# and that the patches it records are the ones under patches/. After it, it
# checks what each build may and may not change:
# - The verbatim binary lists no ext_ scene and reproduces every upstream
#   golden.
# - The native baseline reproduces every upstream golden too, except for the
#   scenes $(CORRECTED) lists, where it reproduces the native golden. An
#   unlisted scene that changes fails, and so does a listed one that no
#   longer changes. Without the patch listed for it, a scene comes out as
#   upstream has it.
# - The patched binary reproduces the same baseline on every upstream and
#   native_ scene, also with disabled scope entries and with an opacity of 1
#   in each declaration that sets none, which every ext_ scene must survive
#   as well.
# - Every native_ scene comes out differently, or fails its own assertions,
#   on the verbatim header and without the patch NATIVE_SCENES gives it, bar
#   the NATIVE_GUARDS, which must come out the same on both.
# These checks serve a rule they cannot check themselves: an upstream scene's
# input and golden are never adapted to a correction. See UPSTREAM.md.
# (Needs: cc, make, patch, git, awk, mktemp.)
verify:
	@want="$$(git hash-object clay.h)"; got="$$(awk '$$1 == "blob:" { print $$2 }' CLAY_VERSION)"; \
	if [ "$$got" != "$$want" ]; then \
		echo "verify: FAILED — clay.h is blob $$want, but CLAY_VERSION records $${got:-none}."; \
		echo "clay.h is only ever replaced by update-clay.sh; our changes to Clay go in patches/."; exit 1; \
	fi
	@want="$(or $(notdir $(PATCHES)),(none))"; got="$$(sed -n 's/^patches:  *//p' CLAY_VERSION)"; \
	if [ "$$got" != "$$want" ]; then \
		echo "verify: FAILED — CLAY_VERSION records the patches"; echo "  $$got"; \
		echo "but patches/ holds"; echo "  $$want"; exit 1; \
	fi
	@$(corrected) > /dev/null
	@$(corrected) | while read -r s patch; do \
		case " $(NATIVE_PATCHES) " in *" $$patch "*) ;; *) \
			echo "verify: FAILED — $(CORRECTED) names $$patch for $$s, which is not a native patch"; exit 1 ;; \
		esac; \
	done
	@for entry in $(NATIVE_SCENES); do \
		case " $(NATIVE_PATCHES) " in *" $${entry#*=} "*) ;; *) \
			echo "verify: FAILED — NATIVE_SCENES names $${entry#*=}, which is not a native patch"; exit 1 ;; \
		esac; \
	done
	@for patch in $(NATIVE_PATCHES); do \
		case " $(NATIVE_SCENES) " in *"=$$patch "*) ;; *) \
			echo "verify: FAILED — NATIVE_SCENES gives $$patch no native_ scene"; exit 1 ;; \
		esac; \
	done
	@$(MAKE) clean
	@$(MAKE) all $(WITHOUT)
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
	@if ./$(BIN_NATIVE) --list | grep -q '^ext_'; then \
		echo "verify: FAILED — $(BIN_NATIVE) lists extension scenes"; exit 1; \
	fi
	@$(corrected) | while read -r s patch; do \
		if ! ./$(BIN_UPSTREAM) --list | grep -qx "$$s"; then \
			echo "verify: FAILED — $(CORRECTED) lists $$s, which is not an upstream scene"; exit 1; \
		fi; \
	done
	@for s in $(NATIVE_GUARDS); do \
		if ! ./$(BIN_NATIVE) --list | grep '^native_' | grep -qx "$$s"; then \
			echo "verify: FAILED — NATIVE_GUARDS lists $$s, which is not a native_ scene"; exit 1; \
		fi; \
	done
	@for entry in $(NATIVE_SCENES); do \
		if ! ./$(BIN_NATIVE) --list | grep -q "^$${entry%%=*}"; then \
			echo "verify: FAILED — NATIVE_SCENES has $${entry%%=*}, which no scene starts with"; exit 1; \
		fi; \
	done
	@for s in $$(./$(BIN_UPSTREAM) --list); do \
		if ! ./$(BIN) --list | grep -qx "$$s"; then \
			echo "verify: FAILED — $(BIN) does not list upstream scene $$s"; exit 1; \
		fi; \
		if ! ./$(BIN_UPSTREAM) $$s | cmp -s - ../testdata/$$s.golden.json; then \
			echo "verify: FAILED — verbatim Clay does not reproduce upstream golden $$s"; exit 1; \
		fi; \
		patch=$$($(corrected) | awk -v s="$$s" '$$1 == s { print $$2 }'); \
		want=../testdata/$$s.golden.json; \
		if ./$(BIN_NATIVE) $$s | cmp -s - $$want; then \
			if [ -n "$$patch" ]; then \
				echo "verify: FAILED — $(CORRECTED) lists $$s, but the native baseline no longer changes it."; \
				echo "If upstream fixed it, drop the line and the matching change in $$patch."; exit 1; \
			fi; \
		else \
			if [ -z "$$patch" ]; then \
				echo "verify: FAILED — the native baseline changes upstream scene $$s, which $(CORRECTED) does not list"; exit 1; \
			fi; \
			if ! ./oracle-without-$$(basename $$patch .patch) $$s | cmp -s - $$want; then \
				echo "verify: FAILED — $(CORRECTED) names $$patch for $$s, but without that patch $$s does not come out as upstream has it"; exit 1; \
			fi; \
			want=../testdata/$$s.native.golden.json; \
		fi; \
		for run in "$(BIN_NATIVE)" "$(BIN)" "$(BIN) --disabled-clip-scopes" "$(BIN) --full-opacity"; do \
			if ! ./$$run $$s | cmp -s - $$want; then \
				echo "verify: FAILED — $$run does not reproduce $$want"; exit 1; \
			fi; \
		done; \
	done
	@tmp=$$(mktemp -d); trap 'rm -rf "$$tmp"' EXIT; $(outcome); \
	for s in $$(./$(BIN_NATIVE) --list | grep '^native_'); do \
		for run in "$(BIN_NATIVE)" "$(BIN)" "$(BIN) --disabled-clip-scopes" "$(BIN) --full-opacity"; do \
			if ! ./$$run $$s | cmp -s - ../testdata/$$s.golden.json; then \
				echo "verify: FAILED — $$run does not reproduce native scene $$s"; exit 1; \
			fi; \
		done; \
		set --; for entry in $(NATIVE_SCENES); do \
			case $$s in "$${entry%%=*}"*) set -- "$$@" "$${entry#*=}" ;; esac; \
		done; \
		if [ $$# -ne 1 ]; then \
			echo "verify: FAILED — NATIVE_SCENES gives $$s $$# patches, want one"; exit 1; \
		fi; \
		case " $(NATIVE_GUARDS) " in *" $$s "*) guard=yes ;; *) guard=no ;; esac; \
		for binary in $(BIN_UNPATCHED) oracle-without-$$(basename $$1 .patch); do \
			outcome $$binary $$s; \
			if [ $$same = yes ] && [ $$guard = no ]; then \
				echo "verify: FAILED — $$binary reproduces $$s: the scene does not exercise $$1"; exit 1; \
			fi; \
			if [ $$same = no ] && [ $$guard = yes ]; then \
				echo "verify: FAILED — NATIVE_GUARDS lists $$s, but $$binary does not reproduce it"; exit 1; \
			fi; \
		done; \
	done
	@for s in $$(./$(BIN) --list | grep '^ext_'); do \
		if ! ./$(BIN) --full-opacity $$s | cmp -s - ../testdata/$$s.golden.json; then \
			echo "verify: FAILED — an opacity of 1 changes $$s"; exit 1; \
		fi; \
	done
	@echo "verify: OK — clay.h and the patches are the recorded ones; goldens reproduce; verbatim Clay reproduces the upstream goldens; native corrections change only the listed upstream scenes, each through its patch; native scenes need their patches; disabled extensions preserve the native baseline"

clean:
	rm -f $(BIN) $(BIN_UPSTREAM) $(BIN_NATIVE) $(BIN_UNPATCHED) oracle-without-* clay_ext.h clay_ext.h.tmp clay_native.h clay_native.h.tmp clay_without_*
