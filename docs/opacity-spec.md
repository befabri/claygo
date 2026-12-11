# Group opacity

Specification of `Decl.Opacity`, a claygo extension. Upstream Clay cannot
fade an element together with what it contains. Each color carries its own
alpha, so lowering them one by one lets overlapping children show through
each other, and an image or a custom element has no alpha to lower.
`Opacity` is CSS `opacity`: the element and its descendants are drawn as one
layer, and the layer is composited at the given opacity.

claygo does not draw. It brackets the group with a pair of render commands,
as upstream brackets an overlay color, and a renderer draws what lies
between them into an offscreen layer. The feature is implemented twice, in
`opacity.go` and in the C reference `oracle/patches/opacity.h` (spliced into
`clay.h` by `oracle/patches/0004-opacity.patch`), and the `ext_opacity_*`
goldens prove the two agree. The process behind that arrangement is in
`docs/extensions.md`; the catalogue entry is in `oracle/UPSTREAM.md`.

Everything below is normative.

## 1. Scope

- One declaration field, `Decl.Opacity`, of type `OpacityElementConfig`, built
  with `Opacity(value)`. In C: `.opacity`, of type `Clay_OpacityElementConfig`,
  built with `CLAY_OPACITY(value)`, the last field of
  `Clay_ElementDeclaration`.
- Two render command types appended after `Custom`:
  `RenderCommandTypeOpacityStart` (10) and `RenderCommandTypeOpacityEnd` (11),
  with the payload `RenderData.Opacity`. No upstream value is renumbered.
- One transition property, `TransitionPropertyOpacity`, and one field,
  `TransitionData.Opacity`.
- Not affected: sizing, positioning, bounding boxes, scroll state, pointer
  hit testing and hover callbacks. The other render commands are unchanged
  too, except that a hidden group emits none.
- Text elements have no opacity of their own; they belong to their
  ancestors' groups.

## 2. Field shape

```go
type OpacityElementConfig struct { /* unexported */ }

func Opacity(value float32) OpacityElementConfig
func (o OpacityElementConfig) Value() (value float32, set bool)
```

A plain `Opacity float32` cannot be the field. Its zero value has to mean
"not a group", so 0 could not also mean invisible, and a fade that ends at 0
would snap back to opaque on its last frame. The alternatives were:

- A float with the scale turned over (`Transparency`, 0 opaque). Its zero
  value is right, but the name and the number are the inverse of what CSS,
  every renderer API and the render command use, so each reader converts.
- A pointer. It allocates, or forces callers to keep a variable to point at.
- A sentinel, such as a negative value for invisible. It is the trap again
  under another number.
- A struct with exported `Value` and `Enabled` fields. A literal with only a
  value is silently opaque, and one with only the flag is silently hidden.

The type keeps the CSS name and scale and hides its two fields, a value and
a flag whose only job is to make the zero value mean opaque. Outside the
package a config is either the zero value or what `Opacity` returned, so
neither trap compiles. A declaration reads `Opacity: claygo.Opacity(0.5)`,
as `Sizing` reads `SizingFixed(100)`, and `Value` reads a config back.

The C struct keeps plain `value` and `enabled` fields, as C has no other
kind; `CLAY_OPACITY` sets both.

## 3. Effective opacity

Every rule below uses an element's effective opacity `e`:

- `e = 1` for the zero value, when the value is 1 or more or NaN, and for a
  text element.
- `e = 0` when the value is 0 or less.
- `e` is the value otherwise.

A group is drawn at its group opacity `g`. For most elements `g = e`. A
floating element is the root of a tree of its own, and its `g` also carries
what it inherits (section 5).

| `g` | The element is | Output |
|---|---|---|
| 1 | not a group | the baseline, byte for byte |
| between 0 and 1 | a group | the baseline plus one pair (section 4) |
| 0 | hidden | nothing (section 6) |

`Opacity(1)` and the zero value are the same declaration.

## 4. The pair

A group emits `OpacityStart` before the first of its own commands and
`OpacityEnd` after the last. One element emits, in order, those of the
following its config calls for:

```
OPACITY_START
  OVERLAY_COLOR_START
  IMAGE, CUSTOM
  SCISSOR_START
  RECTANGLE (the background, without image or custom data)
    commands of its descendants
  BORDER, between-children RECTANGLEs
  OVERLAY_COLOR_END
  SCISSOR_END
OPACITY_END
```

Both commands carry the same data and differ only in type:

| Field | Value |
|---|---|
| `RenderData.Opacity.Opacity` | `g`, always strictly between 0 and 1 |
| `BoundingBox` | the element's box after transitions and floating expansion |
| `ID`, `UserData` | the element's |
| `ZIndex` | the tree root's |

The end repeats the opacity because that is where a renderer composites.
The box is the element's own, not the extent of the group: descendants may
draw outside it, and the box of a culled group is off screen (section 7).

Inside the pair fall the element's own commands and the commands of every
descendant in the same tree root: text lines, nested groups, exit clones
attached under it, and the scissors of its descendants. Nothing else does.

Nesting:

- A pair encloses the element's own scissor pair and overlay pair, and
  every pair of its descendants. Upstream closes an element's overlay before
  its scissor; that order is unchanged and sits inside the opacity pair.
- A group inside a group nests its pair inside the outer one. Composited in
  order, the inner layer ends up at the product of the two opacities.
- A floating root's inherited scissors (native clipping and `ClipScopes`)
  are emitted around the root, so they enclose the root's opacity pair.

## 5. Floating descendants

A floating element is its own tree root. It is drawn apart from the elements
it is declared in, in z order, possibly before them, so its commands cannot
lie inside their pairs. It fades with them all the same:

- A floating root's group opacity is `g = e × i`, where `i` is the product
  of the effective opacities of the elements it is declared in, nearest
  first, all the way up and through other floating roots.
- One pair is emitted for it, at `g`, with the root's own `ID`, box and
  `UserData`. A second pair for the inherited part alone would enclose
  exactly the first and composite to the same pixels.
- It is hidden when `g = 0`, which is when it or any element it is declared
  in is.
- What counts is where the element is declared, not what it attaches to:
  `AttachToRoot` and `AttachToElementWithID` change its position only.
- `i` is read when the root is walked, from the configs as they then are,
  so a floating child follows an ancestor's opacity transition frame by
  frame, and the order the roots are walked in does not matter.

This is deliberately not what overlay color does: upstream does not tint a
floating child of a tinted element, and that is left as upstream has it. A
tooltip that stays opaque while the panel under it fades out is the fault
opacity is there to prevent.

It is not what CSS does either, where the two overlap. CSS paints a
positioned descendant into its ancestor's layer and composites that layer
once. Here the floating root is a layer of its own, composited apart from
its group's. Away from the group's own drawing the result is the same. Over
it, the group shows through: an opaque dropdown over its panel at 0.5 comes
out as 0.5 dropdown + 0.25 panel + 0.25 background, where CSS gives 0.5
dropdown + 0.5 background. Content that has to cover its group while both
fade belongs in the group's own tree, for instance as a later child of a
`BackToFront` parent.

## 6. Hidden groups

An element with `g = 0` emits no render command, and neither do its
descendants: those in the same tree root because nothing is generated under
it, floating ones because they inherit the 0. A hidden floating root also
drops the scissors it would inherit. Compositing a layer at opacity 0 draws
nothing, so a renderer is not asked to build one.

Only drawing is affected. The subtree is sized and positioned, its bounding
boxes and scroll containers are recorded, and it receives the pointer and
fires hover callbacks, as an element with CSS `opacity: 0` does.

## 7. Offscreen groups

Upstream culls an element whose box is outside the layout but still lays
out and draws descendants that reach the screen. A group follows the rule
the native clipping correction set for owned scissors:

- A culled group emits nothing while no descendant is drawn.
- When the first on-screen descendant is reached, the pending
  `OpacityStart` of every culled ancestor group is emitted first, outermost
  first. A culled ancestor that also clips emits its `ScissorStart` in the
  same walk, after its own `OpacityStart`, so pairs stay nested.
- A group whose start was emitted emits its end, after its `ScissorEnd`.

This is deliberately not what overlay color does. Upstream drops the overlay
pair of a culled element and draws its visible descendants untinted; a
descendant that flashed to full opacity whenever its group's box left the
screen would be a visible fault.

With culling disabled nothing is deferred.

## 8. Transitions

Opacity transitions like overlay color:

- `TransitionPropertyOpacity` is `1 << 15`, the top bit of the property
  mask, leaving the bits after `BorderWidth` to upstream.
- `TransitionData.Opacity` holds an effective opacity, never an inherited
  one. The target captured each frame is the declared `e`; the handler
  writes `Current.Opacity`; while the property is active the element's
  config becomes `Opacity(Current.Opacity)`, and section 3 applies to that
  value.
- A transition starts when the target differs from the previous frame's,
  compared exactly.
- A new transition record starts with the element's declared `e` as its
  initial, current and target opacity. An element that is already on screen
  when it is first given a transition therefore does not move. Upstream
  starts the other properties of such a record from zero; for opacity that
  would blank the subtree and fade it in.
- `EaseOut` interpolates it linearly along its curve.

An enter transition that starts from 0 is hidden on its first frame. A
handler that overshoots the range is clamped by section 3.

## 9. Exit transitions

An exit clone copies its element's config, opacity included, and so do the
clones of its descendants. A clone attached under its live parent stays
inside its ancestors' groups. With `TransitionPropertyOpacity` among the
transition's properties, a `SetFinalState` that sets `Opacity` to 0 fades
the clone out.

A floating or orphaned clone is its own root and inherits as section 5
says. Its chain is followed by id, one link at a time:

- A link is the element that has, in this frame, the id of the element the
  one before it was declared in: declared again, wherever it now is, or an
  exit clone. It counts at the opacity it has then, and the chain goes on
  from the element that one is declared in. A clone whose declaring element
  comes back elsewhere, at another opacity, follows it there.
- When no element has that id in this frame, the chain ends there, with the
  product the element before the gap inherited when the last frame ended.
  Every frame records that product on the copy of each element an exit
  would clone. A clone whose group is gone without a transition, or whose
  declaring element finished a shorter exit of its own, therefore keeps
  fading from where it was, and does not jump to its own opacity.

An element that is declared always finds the element it is declared in, and
records nothing of use; one that cannot, because the element hash map is
full, inherits 1.

## 10. Invariants

1. **Identity.** With `Opacity` unset or `e = 1` on every element, the render
   commands are the native baseline's, byte for byte.
2. **Brackets only.** Making any elements groups adds `OpacityStart` and
   `OpacityEnd` commands and changes nothing else: removing them gives the
   baseline's commands in the baseline's order.
3. **Balance.** Every `OpacityStart` has one `OpacityEnd` with the same `ID`
   and opacity, and the pairs nest properly with each other and with scissor
   pairs.
4. **Containment.** Every command an element emits lies inside the pairs of
   the groups among the root of its tree, the elements between that root and
   itself, and itself; and inside no other pair.
5. **Layout.** No value of `Opacity` changes a bounding box, a scroll
   container's data, or the result of a pointer query.

`TestOpacityIdentity` sets `Opacity(1)`, `Opacity(0.5)` and `Opacity(0)` in
turn in each declaration that sets none, but the root container, of every
scene of every table, multi-frame scenes included, and checks 1 to 3 against the committed golden and 5 against the
plain layout. `TestOpacityRandomTrees` checks 3 to 5, and that hidden
elements and only they draw nothing, on random trees with clips, scroll
offsets, culled elements and floating roots. The oracle's `--full-opacity`
flag sets `CLAY_OPACITY(1)` in each declaration that sets none:
`make -C oracle verify` compares every scene run that way with its golden, and
`TestExtensionsPreserveNativeBaseline` compares the upstream and native
scenes with the native baseline.

The Go port reads the field in one place, `opacityOf`, which returns 1 for
both the zero value and `Opacity(1)`; the inspector's row is the only code
that can tell them apart.

## 11. Memory and capacity

No new pool or arena, and no change to how `MinMemorySize` is computed. Its
value still rises, used or not, because three structs it counts grew by 8
bytes each: `Decl`, and with it every layout element; `RenderCommand`; and
the transition record. At the default limits that is 11,267,776 bytes, up
from 11,135,104. The walk itself adds one byte per DFS node, and each layout
element records the id of the element it is declared in and the opacity it
last inherited, both in space that was padding. A steady frame allocates
nothing.

Each group spends two render commands from the existing budget. When the
budget runs out the engine reports `ErrorTypeElementsCapacityExceeded` and
the command list is truncated, as for any command: groups open at that point
have no end, and no end appears without its start.

## 12. Debug inspector

The Go inspector shows an `Opacity` chip on every element with `e < 1` and an
`Opacity` row, with `e`, in the layout section of every element that sets
the field. The C reference has no inspector hook, as for child wrap and back
to front; no oracle scene runs the inspector.

## 13. Renderer contract

A renderer that draws groups keeps a stack of layers:

- `OpacityStart`: push a transparent layer and draw the following commands
  into it.
- `OpacityEnd`: pop the layer and composite it onto the layer below at
  `RenderData.Opacity.Opacity`.

Four things the commands do not say by themselves:

- **Scissors.** Pairs nest, so the scissors in force at the end are the ones
  in force at the start. They apply to the commands drawn into the layer, as
  they would without a group; applying them to the composite as well changes
  nothing.
- **Overlay color.** An overlay in force at the start, from an ancestor,
  applies to the commands drawn into the layer and not to the composite. A
  renderer that tints both tints twice.
- **Layer size.** `BoundingBox` is not the extent of the group. Descendants
  draw outside it, and a deferred start (section 7) carries the box of a
  culled element, which lies outside the layout. Size a layer from the
  viewport or the scissor in force, never from the box.
- **Truncation.** When the command budget runs out, the list can end with
  groups still open (section 11). Composite whatever is open at the end of
  the list.

A renderer that ignores both types draws the group at full opacity.

## 14. Files

| | |
|---|---|
| Go implementation | `opacity.go`: the config type, effective and inherited opacity, the pass state, and the pair. |
| Go hook sites | Short hooks in `element.go` (the three open helpers), `finallayout.go` (`calculateFinalLayout`, `emitTreeRoot`), `transitions.go`, `setters.go` (`EaseOut`), `debugview.go`. `native_clipping.go` and `clip_scopes.go` take the flag that lets a hidden root drop its scissors. |
| C reference | `oracle/patches/opacity.h`, the same helpers as plain C; `oracle/patches/0004-opacity.patch` adds the types, the enum values and the same hook sites to `clay.h`. |
| Goldens | `testdata/ext_opacity_*.golden.json`, scenes in `oracle/main.c` (extension section) and `scenes_ext_test.go`. |
| Go-only tests | `opacity_test.go`. |

## 15. Relationship to upstream

If upstream ships group opacity, port it under upstream's name. If the
semantics match, keep `Decl.Opacity`, the two command types and the
transition property for one minor version as aliases; otherwise remove them
in the next major. An upstream render command type that takes value 10 or 11
moves the extension's two types after it in the same release. Drop the
patch, its header, and the `ext_` scenes that upstream's own scenes then
cover. The general policy is in `docs/extensions.md`.
