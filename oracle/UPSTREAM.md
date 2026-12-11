# Tracking upstream Clay

The oracle is a small C program that runs the same test layouts as claygo.
It writes expected render commands to [`testdata/`](../testdata/), and the Go
tests compare their output with those files, known as goldens.

Use this guide when updating Clay, adding a test scene, or changing a C patch.
The original [clay.h](clay.h) stays untouched; [CLAY_VERSION](CLAY_VERSION)
records its upstream commit, its Git blob id and our patches.

## Running the checks

Run these commands from the repository root. You need Go, a C compiler, Make,
`patch`, and Git:

```sh
make -C oracle
go test ./...
```

The build produces four programs so we can check fixes and extensions
separately:

| Program | Includes | Test scenes |
|---|---|---|
| `oracle-upstream` | Original upstream code | Upstream behavior |
| `oracle-native` | Upstream code with our native fixes | Upstream behavior and fixes |
| `oracle` | All fixes and extensions | All scenes |
| `oracle-unpatched` | Original upstream code | Upstream behavior and fixes, to show each fix scene needs its fix |

To run a single scene, use its name from the list:

```sh
./oracle/oracle --list
./oracle/oracle row_3_fixed
```

For a clean rebuild and a check against the committed goldens, run:

```sh
make -C oracle verify
```

It first checks that `clay.h` is the file `CLAY_VERSION` records, by its blob
id, and that the patches recorded there are the ones under `patches/`. It
then regenerates the expected files and fails if they differ from what is
committed. After that it checks, scene by scene:

- The original code reproduces every upstream golden.
- Our native fixes change only the upstream scenes listed in
  [CORRECTED_SCENES](CORRECTED_SCENES), and still change each of those (see
  [Upstream scenes a fix changes](#upstream-scenes-a-fix-changes)). Each
  changes through the patch listed for it: built without that patch, the
  scene comes out as upstream has it.
- Every `native_` scene comes out differently or fails its own assertions,
  both on the original code and without the one patch the Makefile's
  `NATIVE_SCENES` gives it. The few that hold a fix to the upstream result,
  named in `NATIVE_GUARDS`, must come out the same. A scene that stops on an
  engine error fails the check; it does not count as different.
- Adding extensions leaves the upstream and native scenes as the native fixes
  have them, with `ClipScopes` unset and with its entries disabled, and an
  `Opacity` of 1 in every declaration that sets none leaves every scene
  unchanged.

For the checks on single patches, `verify` also builds one
`oracle-without-<patch>` for each native patch: the scenes of `oracle-native`
on the native fixes short of that one.

These comparisons cover the test scenes, not every possible layout. Two
things about the upstream scenes they cannot tell: that a scene's input was
edited together with its golden, and that a scene was deleted outright, with
its C and Go entries, its goldens and its line in `CORRECTED_SCENES`. Only
the history shows either, so that much is left to review: read the diff of
[main.c](main.c).

A scene must finish without engine errors. The oracle stops at the first error
before writing JSON, and the Go checks also reject unexpected error output.

## Updating Clay

Choose a tag, branch, or full commit ID and use it in place of `TAG_OR_COMMIT`:

```sh
make -C oracle update-clay REF=TAG_OR_COMMIT
```

Or copy from a local Clay checkout without fetching from GitHub:

```sh
make -C oracle update-clay CLAY_SRC=/path/to/clay
```

This updates `clay.h` and `CLAY_VERSION`, applies our patches, and regenerates
the goldens. If a patch no longer applies, it stops before regeneration.
[Rebase that patch](#editing-patches), then run regeneration again.

Review `git diff -- testdata/` to see which layouts changed, and run
`go test ./...` to check the Go port. Resolve any differences before committing
the header, version file, patch changes, Go changes, and goldens together.

## Adding a scene

Write the layout in both C and Go, using the same scene name:

1. Add the C scene function and a `SCENES[]` entry in [main.c](main.c).
2. Add the Go builder to the matching table below.
3. Run `make -C oracle regenerate`, review the generated JSON, then run
   `go test ./...`.

| Scene kind | Name prefix | Go table |
|---|---|---|
| Upstream layout | No reserved prefix | `goldenScenes` in [scenes_test.go](../scenes_test.go) |
| Upstream transition | No reserved prefix | `goldenTransitionScenes` in [scenes_transition_test.go](../scenes_transition_test.go) |
| Native fix | `native_` | `nativeScenes` in [native_clip_test.go](../native_clip_test.go) |
| Extension | `ext_` | `extensionScenes` in [scenes_ext_test.go](../scenes_ext_test.go) |

In `main.c`, put native scenes inside the existing native guard and extension
scenes inside the extension guard. This keeps them in the appropriate builds.
A `native_` scene's name starts with the prefix the Makefile's `NATIVE_SCENES`
gives its patch; a new fix adds its prefix there.
Regeneration uses the matching program for each kind of scene; never edit a
golden by hand. The tests check that the C scenes, Go scenes, and golden files
have matching names.

### Upstream scenes a fix changes

An upstream scene and its golden record what the original code does. When a
native fix changes that output, leave both alone:

1. Add the scene and the patch that changes it to
   [CORRECTED_SCENES](CORRECTED_SCENES).
2. Run `make -C oracle regenerate`. It keeps `<scene>.golden.json` from the
   original code and writes `<scene>.native.golden.json` from `oracle-native`.

The Go port, `oracle-native` and `oracle` are compared with the native golden
where one exists. `make verify` fails when an unlisted upstream scene
changes, and when a listed one stops changing; the second is how an upstream
fix shows up after an update, and the cue to drop the line, the native
golden, and the matching change in the patch.

Keep scenes within both implementations' capacity limits. The pinned C version
has 100 scroll-container slots, and clipping containers use these slots too.
Raising the element limit does not raise that separate limit.

## Editing patches

The C functions for each feature live in `patches/*.h`; edit those files
directly. The accompanying `.patch` files connect them to Clay's structures
and functions. Make generates `clay_native.h` and `clay_ext.h` from these
patches; neither generated header is committed.

To change a patch or adapt it after an upstream update, work on the resulting
C code rather than editing the diff by hand. For example:

```sh
make -C oracle rebase-patch P=patches/0002-clip-scopes.patch
```

Edit `oracle/clay_ext.h.work`. Any changes that could not be applied are in
`oracle/clay_ext.h.work.rej`; apply them by hand and remove that file once
resolved. Then save the revised patch and check it:

```sh
make -C oracle refresh-patch P=patches/0002-clip-scopes.patch
make -C oracle regenerate
go test ./...
```

Use the same patch path for both commands. If several patches need updating,
work in filename order. The refresh command checks that the patch reproduces
your edited C file. Normal builds require exact patch context (`--fuzz=0`).

## Native corrections

Native corrections are fixes to existing Clay behavior. They apply by default,
including when `ClipScopes` is unset. Their `*-native-*.patch` files are applied
before extension patches and must build without any extension code. Each must
also apply without the others, which is how `make verify` tells which fix a
scene needs.

### Clipping

The clipping fixes change these cases compared with the pinned upstream code:

- A floating element's own clipping no longer leaks onto later siblings.
- Nested viewports clip drawing, text, and pointer input along each viewport's
  selected axes. Pointer clipping includes the top and left edges and excludes
  the bottom and right; ordinary element hit boxes still include all edges.
- Clipping follows the final layout bounds, including animations. Missing
  targets never reuse the previous frame's bounds.
- A container outside the screen still clips any visible children. If neither
  the container nor its children are visible, its clipping commands are skipped.
- Exiting panels keep their clipping parents but follow their current settings.
  Turning off an inner clip leaves any active outer clips in place.
- Attachment parents must be present in the current declaration. External
  scroll offsets apply once, at the nearest inherited viewport.

The implementation is in [native_clipping.go](../native_clipping.go) and
[native-clipping.h](patches/native-clipping.h), connected to Clay by
[0000-native-clipping.patch](patches/0000-native-clipping.patch).
[native_clip_test.go](../native_clip_test.go) contains the regression tests
and `native_clip_*` scenes.

### Text wrapping

Clay asks the measure function to include letter spacing; its raylib and
GLES3 renderers add one spacing after every character measured. Clay takes
the last one off a text it lays out on one line, but its wrapping did not
agree with that. The correction, which upstream's open pull request
[nicbarker/clay#642](https://github.com/nicbarker/clay/pull/642) also makes
to the wrap loop, changes these cases:

- A wrapped line no longer gains a spacing per word, and every line, not
  only the last, drops the spacing after its last character. A spaced
  paragraph no longer wraps early, and a text split only at newlines no
  longer wraps inside its own fitted box.
- Whether a word fits is decided without the spacing its line drops.
- A text's minimum width, its widest word, drops that spacing too.
- A text with nothing measured stays at zero width instead of minus a
  spacing.
- An empty line has no final character to trim. Upstream read the previous
  line's, so a newline after a lone word too wide for its line, ending in a
  space, gave a line of length -1; the Go port panicked on it.

A measure function that adds no spacing, as most of Clay's other renderers
do, or adds it only between glyphs, gets every line one spacing narrower
than its text, where before only an unwrapped text was.

The deterministic measure in [main.c](main.c) and the Go tests counts
spacing as the raylib renderer does. The implementation is in
[measure.go](../measure.go) and [wraptext.go](../wraptext.go), with
[0000-native-text-wrap.patch](patches/0000-native-text-wrap.patch) as the C
reference. [textwrap_test.go](../textwrap_test.go) holds the
`native_text_wrap` scene, checks each line against its text measured alone,
and pins where the lines break, how wide the boxes are, and where centred
lines sit.

### Image and custom backgrounds

Clay documents that `backgroundColor` generates a RECTANGLE "if no other
config is specified, otherwise it will be passed as a property to IMAGE or
CUSTOM render commands", and its README promises a single IMAGE command for
an image element. Releases up to v0.14 did that. Since the transition API
([nicbarker/clay#579](https://github.com/nicbarker/clay/pull/579)) the code
emits the IMAGE and CUSTOM commands and then a RECTANGLE as well, so a
renderer that draws in order paints the background over the image or the
custom drawing. The correction follows the documented contract and changes
these cases:

- An element with image data, custom data, or both emits no RECTANGLE for
  its background. The color and the corner radius stay in the IMAGE and
  CUSTOM commands; whether the color tints the image, fills behind it or is
  ignored is the renderer's choice, as it was.
- The rule follows the data, not the color. An element whose image or
  custom data is nil is a plain element and keeps its RECTANGLE, so a
  placeholder color shows until an image arrives. In Go only the nil
  interface is nil: a typed nil pointer is data, here as for the IMAGE and
  CUSTOM commands themselves.
- A background color transition on such an element moves the color the
  IMAGE or CUSTOM command carries. No RECTANGLE appears at any point of it,
  including when the alpha rises from zero.
- An exit clone keeps its element's image or custom data, and stays without
  a RECTANGLE while it leaves.
- The rest of the element's commands and their order are unchanged:
  OVERLAY_COLOR_START, IMAGE, CUSTOM, SCISSOR_START, the children, BORDER,
  OVERLAY_COLOR_END, SCISSOR_END. Dividers between children are still
  RECTANGLE commands in the border's color.
- The debug inspector reads declarations, so it still lists the background
  of an image element. Its own panel has no image or custom element with a
  background; upstream's image preview has none.

A renderer that relied on the rectangle, to show a color behind an image
that does not cover its box, draws `RenderData.Image.BackgroundColor` itself.

The implementation is the background rectangle's condition in
[finallayout.go](../finallayout.go), with
[0000-native-background.patch](patches/0000-native-background.patch) as the
C reference. [native_background_test.go](../native_background_test.go) holds
the `native_background_*` scenes and pins the cases above. The upstream
scenes `image_basic` and `image_full_stack` set a background on an image, so
the fix changes them: they are listed in
[CORRECTED_SCENES](CORRECTED_SCENES), their goldens still show the original
IMAGE followed by a RECTANGLE, and their native goldens show the IMAGE alone.

When upstream fixes one of these cases, port its implementation. Remove our
matching patch changes once the regression also passes against original Clay.

## Extensions

Extensions add features and are off by default. When disabled, they must leave
output unchanged from the **native baseline**: Clay with the fixes above.
Follow the [extension guide](../docs/extensions.md) when adding one.

| Extension | Go implementation | C reference |
|---|---|---|
| [Child wrapping](#child-wrap) | [wrapchildren.go](../wrapchildren.go) | [Header](patches/child-wrap.h), [patch](patches/0001-child-wrap.patch) |
| [Floating clip scopes](#floating-clip-scopes) | [clip_scopes.go](../clip_scopes.go) | [Header](patches/clip-scopes.h), [patch](patches/0002-clip-scopes.patch) |
| [Back to front](#back-to-front) | [backtofront.go](../backtofront.go) | [Header](patches/back-to-front.h), [patch](patches/0003-back-to-front.patch) |
| [Group opacity](#group-opacity) | [opacity.go](../opacity.go) | [Header](patches/opacity.h), [patch](patches/0004-opacity.patch) |

### Child wrap

`LayoutConfig.WrapChildren` starts a new row or column when children do not
fit. `WrapLineGap` sets the gap between those lines. If the children fit on one
line, enabling wrapping must leave the layout unchanged.

Regression tests live in [wrapchildren_test.go](../wrapchildren_test.go).
The shared C and Go scenes use the `ext_wrap_*` prefix.

### Floating clip scopes

`FloatingElementConfig.ClipScopes` keeps a floating panel's drawing and pointer
input within selected viewports, including ones outside its parent tree.
An empty list, or a list with every entry disabled, must leave both unchanged.

Regression tests live in [clip_scopes_test.go](../clip_scopes_test.go).
The `ext_clip_scopes_*` scenes cover clipping directions, missing targets,
animations, and exiting panels. They also check pointer input and capture.
See the [clip scopes specification](../docs/clip-scopes-spec.md) for the full
behavior and limits.

### Back to front

The `BackToFront` layout direction gives every child the parent's whole
content box and draws later children over earlier ones, in tree order. A
tree that does not use the value is unchanged, and a parent with one child
lays out as a row or column would, outside the cases the specification lists.

Regression tests live in [backtofront_test.go](../backtofront_test.go).
The shared C and Go scenes use the `ext_back_to_front_*` prefix.

### Group opacity

`Decl.Opacity` draws an element and its descendants as one layer at a given
opacity. claygo brackets the group's commands with
`RenderCommandTypeOpacityStart` and `RenderCommandTypeOpacityEnd`, appended
after upstream's command types, and adds `TransitionPropertyOpacity`. A
floating descendant is drawn apart, in a group of its own at the opacity it
inherits. An unset field, or an opacity of 1, must leave every command
unchanged; an opacity of 0 emits nothing for the subtree and leaves its
layout and pointer state alone.

Regression tests live in [opacity_test.go](../opacity_test.go). The shared C
and Go scenes use the `ext_opacity_*` prefix. The oracle's `--full-opacity`
flag sets an opacity of 1 in each declaration that sets none, for
the checks above.

### When upstream adds an equivalent feature

Adopt the upstream API. Keep compatible aliases for one minor release and
remove the extension API in the next major release. Remove the C reference
patch and header, along with any extension scenes covered by upstream tests.
