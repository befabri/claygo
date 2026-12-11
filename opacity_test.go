package claygo

import (
	"maps"
	"math"
	"math/rand/v2"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func isOpacityCommand(command RenderCommand) bool {
	return command.CommandType == RenderCommandTypeOpacityStart || command.CommandType == RenderCommandTypeOpacityEnd
}

// withoutOpacity returns a copy of commands with the opacity pairs removed.
func withoutOpacity(commands RenderCommandArray) RenderCommandArray {
	return RenderCommandArray{Commands: slices.DeleteFunc(slices.Clone(commands.Commands), isOpacityCommand)}
}

// checkOpacityPairs fails unless every opacity start has an end carrying the
// same data and the pairs nest with each other and with scissor pairs. It
// returns the number of pairs.
func checkOpacityPairs(t *testing.T, commands RenderCommandArray) int {
	t.Helper()
	var open []RenderCommand
	pairs := 0
	for i, command := range commands.Commands {
		switch command.CommandType {
		case RenderCommandTypeOpacityStart:
			if opacity := command.RenderData.Opacity.Opacity; !(opacity > 0 && opacity < 1) {
				t.Fatalf("command %d: group opacity %v is not between 0 and 1", i, opacity)
			}
			open = append(open, command)
		case RenderCommandTypeScissorStart:
			open = append(open, command)
		case RenderCommandTypeScissorEnd:
			if len(open) == 0 || open[len(open)-1].CommandType != RenderCommandTypeScissorStart {
				t.Fatalf("command %d: scissor end does not close the innermost open pair", i)
			}
			open = open[:len(open)-1]
		case RenderCommandTypeOpacityEnd:
			if len(open) == 0 || open[len(open)-1].CommandType != RenderCommandTypeOpacityStart {
				t.Fatalf("command %d: opacity end does not close the innermost open pair", i)
			}
			start := open[len(open)-1]
			start.CommandType = RenderCommandTypeOpacityEnd
			if start != command {
				t.Fatalf("command %d: opacity end %+v differs from its start", i, command)
			}
			open = open[:len(open)-1]
			pairs++
		}
	}
	if len(open) != 0 {
		t.Fatalf("%d pairs are left open", len(open))
	}
	return pairs
}

// layoutState is everything opacity must leave alone: element boxes, scroll
// containers and the answer to a pointer query.
type layoutState struct {
	Boxes   []BoundingBox
	Scroll  []Dimensions
	Pointer []uint32
}

func layoutStateOf(c *Context) layoutState {
	var state layoutState
	for i := range c.layoutElements.Length {
		if item := c.getHashMapItem(c.layoutElements.Get(i).ID); item != nil {
			state.Boxes = append(state.Boxes, item.BoundingBox)
		}
	}
	for i := range c.scrollContainerDatas.Length {
		data := c.scrollContainerDatas.Get(i)
		state.Scroll = append(state.Scroll, data.ContentSize, Dimensions{Width: data.BoundingBox.Width, Height: data.BoundingBox.Height})
	}
	for _, point := range []Vector2{{X: 10, Y: 10}, {X: 100, Y: 60}, {X: 640, Y: 360}} {
		c.SetPointerState(point, false)
		for _, id := range c.GetPointerOverIds() {
			state.Pointer = append(state.Pointer, id.ID)
		}
		state.Pointer = append(state.Pointer, 0)
	}
	return state
}

// allScenes returns every scene of every table as a frame driver.
func allScenes() map[string]func(*Context) RenderCommandArray {
	scenes := map[string]func(*Context) RenderCommandArray{}
	maps.Copy(scenes, goldenTransitionScenes)
	maps.Copy(scenes, nativeScenes)
	maps.Copy(scenes, extensionScenes)
	for name, build := range goldenScenes {
		scenes[name] = func(c *Context) RenderCommandArray {
			c.BeginLayout()
			build(c)
			return c.EndLayout(0)
		}
	}
	return scenes
}

// runSceneWithOpacity runs a scene with forced set in every declaration that
// has no opacity of its own. The root container, configured while it is alone
// on the stack, is left out, as the oracle's --full-opacity leaves it out.
func runSceneWithOpacity(t *testing.T, frames func(*Context) RenderCommandArray, forced *OpacityElementConfig) (*Context, RenderCommandArray) {
	t.Helper()
	ctx := Initialize(CreateArenaWithCapacity(MinMemorySize()), goldenViewport, ErrorHandler{
		Func: func(err ErrorData) { t.Errorf("clay error: type=%d text=%q", err.Type, err.Text) },
	})
	ctx.SetMeasureTextFunction(deterministicMeasureText, nil)
	if forced != nil {
		ctx.declarationHook = func(decl Decl) Decl {
			if ctx.openLayoutElementStack.Length > 1 && !decl.Opacity.enabled {
				decl.Opacity = *forced
			}
			return decl
		}
	}
	return ctx, frames(ctx)
}

// TestOpacityIdentity sets an opacity in every declaration of every scene,
// multi-frame ones included. At 1 the output is the golden. At 0.5 it is the
// golden plus well-formed pairs. At 0 a scene with no opacity of its own
// draws nothing. The layout is the plain one each time, and a repeated pass
// over a single-frame scene gives the same commands.
func TestOpacityIdentity(t *testing.T) {
	groups := 0
	for name, frames := range allScenes() {
		t.Run(name, func(t *testing.T) {
			want, err := loadGolden(name)
			if err != nil {
				t.Fatalf("load golden: %v", err)
			}
			plain, _ := runSceneWithOpacity(t, frames, nil)
			plainState := layoutStateOf(plain)
			wantBare := goldenArray{Commands: slices.DeleteFunc(slices.Clone(want.Commands), func(command goldenCommand) bool {
				return command.Opacity != nil
			})}

			for _, test := range []struct {
				name    string
				opacity OpacityElementConfig
			}{{"full", Opacity(1)}, {"half", Opacity(0.5)}, {"hidden", Opacity(0)}} {
				ctx, commands := runSceneWithOpacity(t, frames, &test.opacity)
				pairs := checkOpacityPairs(t, commands)
				first := toGoldenJSON(commands)
				switch test.name {
				case "full":
					if !reflect.DeepEqual(first, want) {
						t.Errorf("full opacity diverges from the golden\n--- got ---\n%s\n--- want ---\n%s", prettyJSON(first), prettyJSON(want))
					}
				case "half":
					groups += pairs
					if got := toGoldenJSON(withoutOpacity(commands)); !reflect.DeepEqual(got, wantBare) {
						t.Errorf("groups change more than their pairs\n--- got ---\n%s\n--- want ---\n%s", prettyJSON(got), prettyJSON(wantBare))
					}
				case "hidden":
					if !strings.HasPrefix(name, "ext_opacity_") && len(commands.Commands) != 0 {
						t.Errorf("a hidden tree emits %d commands", len(commands.Commands))
					}
				}
				if _, singleFrame := goldenScenes[name]; singleFrame {
					if again := toGoldenJSON(ctx.calculateFinalLayout()); !reflect.DeepEqual(again, first) {
						t.Errorf("%s: a repeated pass diverges from the first", test.name)
					}
				}
				if ctx.opacityHiddenDepth != 0 || ctx.opacityPendingCount != 0 {
					t.Errorf("%s: pass ends with hidden depth %d and %d pending groups", test.name, ctx.opacityHiddenDepth, ctx.opacityPendingCount)
				}
				if state := layoutStateOf(ctx); !reflect.DeepEqual(state, plainState) {
					t.Errorf("%s: opacity changes layout or pointer state\n got %+v\nwant %+v", test.name, state, plainState)
				}
			}
		})
	}
	if groups == 0 {
		t.Error("no element became a group")
	}
}

func TestOpacityEffective(t *testing.T) {
	nan := float32(math.NaN())
	for _, test := range []struct {
		config OpacityElementConfig
		want   float32
	}{
		{OpacityElementConfig{}, 1},
		{OpacityElementConfig{value: 0.25}, 1},
		{Opacity(1), 1},
		{Opacity(1.5), 1},
		{Opacity(nan), 1},
		{Opacity(0.25), 0.25},
		{Opacity(0), 0},
		{Opacity(-2), 0},
	} {
		element := &LayoutElement{Config: Decl{Opacity: test.config}}
		if got := opacityOf(element); got != test.want {
			t.Errorf("opacityOf(%+v) = %v, want %v", test.config, got, test.want)
		}
	}
	if got := opacityOf(&LayoutElement{IsTextElement: true, Config: Decl{Opacity: Opacity(0.5)}}); got != 1 {
		t.Errorf("a text element has opacity %v, want 1", got)
	}
	if value, set := Opacity(0.25).Value(); value != 0.25 || !set {
		t.Errorf("Opacity(0.25).Value() = %v, %v", value, set)
	}
	if value, set := (OpacityElementConfig{}).Value(); value != 0 || set {
		t.Errorf("the zero value reports %v, %v", value, set)
	}
}

// The pair is the first and last command of its element and carries the
// element's box, id, user data and its root's z-index.
func TestOpacityPair(t *testing.T) {
	c := freshContext(t)
	c.BeginLayout()
	BoxID(c, "panel", Decl{
		Layout:          LayoutConfig{Sizing: opacitySize(100, 50), Padding: PaddingAll(4)},
		BackgroundColor: RGBA(30, 30, 36, 255), OverlayColor: RGBA(0, 0, 255, 80),
		Clip:     ClipElementConfig{Vertical: true},
		Border:   BorderElementConfig{Color: RGBA(240, 200, 80, 255), Width: BorderOutside(1)},
		Floating: FloatingElementConfig{AttachTo: AttachToRoot, Offset: Vector2{X: 20, Y: 30}, Expand: Dimensions{Width: 2, Height: 3}, ZIndex: 7},
		UserData: "panel data",
		Opacity:  Opacity(0.25),
	}, func() {
		fixedChip(c, "chip", 0, 10, 10)
	})
	commands := c.EndLayout(0).Commands
	want := RenderCommand{
		BoundingBox: BoundingBox{X: 18, Y: 27, Width: 104, Height: 56},
		RenderData:  RenderData{Opacity: OpacityRenderData{Opacity: 0.25}},
		UserData:    "panel data",
		ID:          GetElementID("panel").ID,
		ZIndex:      7,
		CommandType: RenderCommandTypeOpacityStart,
	}
	if len(commands) != 9 || commands[0] != want {
		t.Fatalf("first of %d commands = %+v, want %+v", len(commands), commands[0], want)
	}
	want.CommandType = RenderCommandTypeOpacityEnd
	if last := commands[len(commands)-1]; last != want {
		t.Fatalf("last command = %+v, want %+v", last, want)
	}
	var types []RenderCommandType
	for _, command := range commands {
		types = append(types, command.CommandType)
	}
	if order := []RenderCommandType{
		RenderCommandTypeOpacityStart, RenderCommandTypeOverlayColorStart, RenderCommandTypeScissorStart,
		RenderCommandTypeRectangle, RenderCommandTypeRectangle, RenderCommandTypeBorder,
		RenderCommandTypeOverlayColorEnd, RenderCommandTypeScissorEnd, RenderCommandTypeOpacityEnd,
	}; !slices.Equal(types, order) {
		t.Errorf("command order = %v, want %v", types, order)
	}
}

// A hidden subtree draws nothing and keeps its layout, its scroll state, its
// hover callbacks and its place under the pointer.
func TestOpacityHidden(t *testing.T) {
	run := func(opacity OpacityElementConfig) (*Context, RenderCommandArray, int) {
		c := freshContext(t)
		hovers := 0
		frame := func() RenderCommandArray {
			c.BeginLayout()
			BoxID(c, "pane", Decl{
				Layout:          LayoutConfig{Sizing: opacitySize(100, 50), LayoutDirection: TopToBottom},
				BackgroundColor: RGBA(30, 30, 36, 255),
				Clip:            ClipElementConfig{Vertical: true, ChildOffset: Vector2{Y: -10}},
				Opacity:         opacity,
			}, func() {
				BoxID(c, "row", Decl{Layout: LayoutConfig{Sizing: opacitySize(100, 80)}, BackgroundColor: RGBA(200, 80, 80, 255)}, func() {
					c.OnHover(func(ElementID, PointerData, any) { hovers++ }, nil)
					opacityText(c, "unseen")
				})
			})
			BoxID(c, "after", Decl{Layout: LayoutConfig{Sizing: opacitySize(10, 10)}, BackgroundColor: extChipColor(0)}, nil)
			return c.EndLayout(0)
		}
		frame()
		c.SetPointerState(Vector2{X: 5, Y: 5}, false)
		return c, frame(), hovers
	}
	shown, shownCommands, shownHovers := run(OpacityElementConfig{})
	hidden, hiddenCommands, hiddenHovers := run(Opacity(0))

	if got := commandTypesOf(hiddenCommands, GetElementID("after").ID); len(hiddenCommands.Commands) != 1 || len(got) != 1 {
		t.Fatalf("hidden frame draws %d commands, want only the chip after the pane", len(hiddenCommands.Commands))
	}
	if len(shownCommands.Commands) != 6 {
		t.Fatalf("shown frame draws %d commands, want 6", len(shownCommands.Commands))
	}
	if shownHovers != 1 || hiddenHovers != 1 {
		t.Errorf("hover callbacks fired %d times shown and %d hidden, want 1 each", shownHovers, hiddenHovers)
	}
	for _, id := range []string{"pane", "row", "after"} {
		if got, want := bboxOfName(t, hidden, id), bboxOfName(t, shown, id); got != want {
			t.Errorf("%s is laid out at %+v when hidden, %+v when shown", id, got, want)
		}
		if got, want := hidden.PointerOver(GetElementID(id)), shown.PointerOver(GetElementID(id)); got != want {
			t.Errorf("pointer over %s = %v when hidden, %v when shown", id, got, want)
		}
	}
	got, want := hidden.GetScrollContainerData(GetElementID("pane")), shown.GetScrollContainerData(GetElementID("pane"))
	if !got.Found || got.ContentDimensions != want.ContentDimensions || got.ScrollContainerDimensions != want.ScrollContainerDimensions {
		t.Errorf("scroll data = %+v when hidden, %+v when shown", got, want)
	}
}

// With culling off nothing is deferred: a group far outside the layout opens
// before its own rectangle.
func TestOpacityWithoutCulling(t *testing.T) {
	c := freshContext(t)
	c.SetCullingEnabled(false)
	commands := sceneExtOpacityOffscreen(c)
	if pairs := checkOpacityPairs(t, commands); pairs != 5 {
		t.Fatalf("%d pairs, want one for each of the 5 groups", pairs)
	}
	gone := GetElementID("gone").ID
	if got, want := commandTypesOf(commands, gone), []RenderCommandType{
		RenderCommandTypeOpacityStart, RenderCommandTypeRectangle, RenderCommandTypeOpacityEnd,
	}; !slices.Equal(got, want) {
		t.Errorf("commands of the group outside the layout = %v, want %v", got, want)
	}
}

// opacityOfGroup returns the opacity of id's pair in commands, 1 if its
// element is drawn without one, and -1 if it draws nothing.
func opacityOfGroup(t *testing.T, commands RenderCommandArray, id uint32) float32 {
	t.Helper()
	checkOpacityPairs(t, commands)
	opacity := float32(-1)
	for _, command := range commands.Commands {
		if command.ID != id {
			continue
		}
		if command.CommandType == RenderCommandTypeOpacityStart {
			return command.RenderData.Opacity.Opacity
		}
		opacity = 1
	}
	return opacity
}

func TestOpacityTransition(t *testing.T) {
	const delta = float32(0.05)
	transition := TransitionElementConfig{
		Handler: EaseOut, Duration: 0.3, Properties: TransitionPropertyOpacity,
		Enter: TransitionEnterConfig{SetInitialState: opacityZero}, Exit: TransitionExitConfig{SetFinalState: opacityZero},
	}
	c := freshContext(t)
	frame := func(declared OpacityElementConfig, entering, leaving bool) RenderCommandArray {
		c.BeginLayout()
		BoxID(c, "panel", Decl{Layout: LayoutConfig{ChildGap: 8}, Opacity: Opacity(0.5)}, func() {
			BoxID(c, "declared", Decl{Layout: LayoutConfig{Sizing: opacitySize(40, 40)}, BackgroundColor: extChipColor(0), Transition: transition, Opacity: declared}, nil)
			if entering {
				BoxID(c, "entering", Decl{Layout: LayoutConfig{Sizing: opacitySize(40, 40)}, BackgroundColor: extChipColor(1), Transition: transition}, nil)
			}
			if leaving {
				BoxID(c, "leaving", Decl{Layout: LayoutConfig{Sizing: opacitySize(40, 40)}, BackgroundColor: extChipColor(2), Transition: transition}, nil)
			}
		})
		return c.EndLayout(delta)
	}
	declared, entering, leaving := GetElementID("declared").ID, GetElementID("entering").ID, GetElementID("leaving").ID

	first := frame(OpacityElementConfig{}, false, true)
	if got := opacityOfGroup(t, first, declared); got != 1 {
		t.Fatalf("an element whose parent appears with it enters at opacity %v, want 1", got)
	}

	// From here "declared" moves from 1 to 0.2, "entering" fades in from 0
	// and "leaving" fades out to 0. Each moves one way only, give or take
	// the rounding of the last interpolated step, and arrives.
	const rounding = 1e-6
	commands := frame(Opacity(0.2), true, false)
	if got := opacityOfGroup(t, commands, entering); got != -1 {
		t.Fatalf("the first frame of a fade in draws at opacity %v, want nothing", got)
	}
	previous := map[uint32]float32{declared: 1, entering: 0, leaving: 1}
	for range 12 {
		commands = frame(Opacity(0.2), true, false)
		for id, rising := range map[uint32]bool{declared: false, entering: true, leaving: false} {
			current := max(opacityOfGroup(t, commands, id), 0)
			if rising && current < previous[id]-rounding || !rising && current > previous[id]+rounding {
				t.Fatalf("element %d went from opacity %v to %v", id, previous[id], current)
			}
			previous[id] = current
		}
		// The exit clone is attached under its live parent and stays in its group.
		panel := GetElementID("panel").ID
		start := slices.IndexFunc(commands.Commands, func(command RenderCommand) bool { return command.ID == panel })
		if start != 0 || commands.Commands[len(commands.Commands)-1].ID != panel {
			t.Fatalf("the panel's pair does not enclose the frame's %d commands", len(commands.Commands))
		}
	}
	if want := map[uint32]float32{declared: 0.2, entering: 1, leaving: 0}; !reflect.DeepEqual(previous, want) {
		t.Errorf("transitions settled at %v, want %v", previous, want)
	}
	if c.transitionDatas.Length != 2 {
		t.Errorf("%d transition records remain, want 2 after the exit completes", c.transitionDatas.Length)
	}
}

// Half way through, EaseOut has covered 1 - 0.5³ of the distance.
func TestOpacityEaseOut(t *testing.T) {
	current := TransitionData{Opacity: 9}
	args := TransitionCallbackArguments{
		Initial: TransitionData{Opacity: 0.25}, Current: &current, Target: TransitionData{Opacity: 0.75},
		ElapsedTime: 0.5, Duration: 1, Properties: TransitionPropertyOpacity,
	}
	if done := EaseOut(args); done || current.Opacity != 0.6875 {
		t.Errorf("half way: opacity %v (done %v), want 0.6875", current.Opacity, done)
	}
	args.ElapsedTime = 1
	if done := EaseOut(args); !done || current.Opacity != 0.75 {
		t.Errorf("at the end: opacity %v (done %v), want 0.75", current.Opacity, done)
	}
	current.Opacity = 9
	args.Properties = TransitionPropertyX
	if EaseOut(args); current.Opacity != 9 {
		t.Errorf("opacity moved to %v without its property", current.Opacity)
	}
}

// A floating element that exits on its own keeps following the element it
// was declared in while that one is part of the frame, here as an exit clone
// fading at the same rate. One whose group is gone without a transition
// keeps what it inherited there.
func TestOpacityFloatingExitClone(t *testing.T) {
	c := freshContext(t)
	frame := func(declared bool) RenderCommandArray {
		opacityExitFloatingFrame(c, declared)
		return c.EndLayout(oracleTransitionDelta)
	}
	fading, follows, kept := GetElementID("fading").ID, GetElementID("follows").ID, GetElementID("kept").ID

	if got := opacityOfGroup(t, frame(true), kept); got != 0.5 {
		t.Fatalf("a floating element in a group at 0.5 is drawn at %v", got)
	}
	// The exits start at an opacity of 1, and "dim" is already gone.
	if got := opacityOfGroup(t, frame(false), kept); got != 0.5 {
		t.Fatalf("the clone whose group is gone starts at %v, want the 0.5 it inherited", got)
	}
	commands := frame(false)
	own := opacityOfGroup(t, commands, fading)
	if !(own > 0 && own < 1) {
		t.Fatalf("the exiting parent is drawn at %v, want a fade under way", own)
	}
	if got := opacityOfGroup(t, commands, follows); got != own*own {
		t.Errorf("the floating clone is drawn at %v, want its fade %v times its parent's", got, own)
	}
	if got := opacityOfGroup(t, commands, kept); got != own*0.5 {
		t.Errorf("the clone whose group is gone is drawn at %v, want its fade %v times 0.5", got, own)
	}
}

// drawnOpacity returns the opacity id's own commands end up at, the product
// of the groups around them, and 0 when it draws nothing.
func drawnOpacity(t *testing.T, commands RenderCommandArray, id uint32) float32 {
	t.Helper()
	checkOpacityPairs(t, commands)
	var open []float32
	for _, command := range commands.Commands {
		switch {
		case command.CommandType == RenderCommandTypeOpacityStart:
			open = append(open, command.RenderData.Opacity.Opacity)
		case command.CommandType == RenderCommandTypeOpacityEnd:
			open = open[:len(open)-1]
		case command.ID == id:
			opacity := float32(1)
			for _, group := range open {
				opacity *= group
			}
			return opacity
		}
	}
	return 0
}

// An exit clone never gets more opaque when the element it was declared in
// leaves the frame, whether that one is gone at once, two frames later, or
// at the end of a shorter exit of its own.
func TestOpacityExitCloneKeepsFading(t *testing.T) {
	c := freshContext(t)
	names := []string{"child", "leaver", "outlives"}
	previous := map[string]float32{}
	for frame := range 14 {
		opacityExitOrphanFrame(c, min(frame, 4))
		commands := c.EndLayout(oracleTransitionDelta)
		for _, name := range names {
			drawn := drawnOpacity(t, commands, GetElementID(name).ID)
			if before, seen := previous[name]; seen && drawn > before {
				t.Fatalf("frame %d: %s went from opacity %v to %v", frame, name, before, drawn)
			}
			if frame == 4 && drawn == 0 {
				t.Fatalf("%s is gone three frames into its fade", name)
			}
			previous[name] = drawn
		}
	}
	for _, name := range names {
		if previous[name] != 0 {
			t.Errorf("%s is still drawn at %v after its exit", name, previous[name])
		}
	}
}

// A culled group whose first drawn descendant repeats its id opens with its
// own box, as in C, which records an element's box after its commands. The
// end comes later and carries the box the descendant recorded.
func TestOpacityDeferredStartOnDuplicateID(t *testing.T) {
	duplicates := 0
	c := Initialize(CreateArenaWithCapacity(MinMemorySize()), goldenViewport, ErrorHandler{Func: func(err ErrorData) {
		if err.Type != ErrorTypeDuplicateID {
			t.Errorf("clay error: type=%d text=%q", err.Type, err.Text)
		}
		duplicates++
	}})
	c.BeginLayout()
	BoxID(c, "twice", Decl{
		Layout:   LayoutConfig{Sizing: opacitySize(100, 30)},
		Floating: FloatingElementConfig{Offset: Vector2{X: 2000, Y: 100}, AttachTo: AttachToRoot},
		Clip:     ClipElementConfig{Vertical: true, ChildOffset: Vector2{X: -2000}}, Opacity: Opacity(0.5),
	}, func() {
		BoxID(c, "twice", Decl{Layout: LayoutConfig{Sizing: opacitySize(20, 20)}, BackgroundColor: extChipColor(1)}, nil)
	})
	commands := c.EndLayout(0).Commands
	if duplicates != 1 || len(commands) != 5 {
		t.Fatalf("%d duplicate id errors and %d commands, want 1 and 5", duplicates, len(commands))
	}
	group, descendant := BoundingBox{X: 2000, Y: 100, Width: 100, Height: 30}, BoundingBox{Y: 100, Width: 20, Height: 20}
	for i, want := range []struct {
		commandType RenderCommandType
		box         BoundingBox
	}{
		{RenderCommandTypeOpacityStart, group},
		{RenderCommandTypeScissorStart, group},
		{RenderCommandTypeRectangle, descendant},
		{RenderCommandTypeScissorEnd, BoundingBox{}},
		{RenderCommandTypeOpacityEnd, descendant},
	} {
		if commands[i].CommandType != want.commandType || commands[i].BoundingBox != want.box {
			t.Errorf("command %d is type %d at %+v, want type %d at %+v", i, commands[i].CommandType, commands[i].BoundingBox, want.commandType, want.box)
		}
	}
}

// A handler may leave the range; the value is clamped where it is used.
func TestOpacityTransitionClamps(t *testing.T) {
	for _, test := range []struct {
		written float32
		want    float32
	}{{1.7, 1}, {-3, -1}, {0.5, 0.5}} {
		c := freshContext(t)
		frame := func(opacity float32) RenderCommandArray {
			c.BeginLayout()
			BoxID(c, "element", Decl{
				Layout: LayoutConfig{Sizing: opacitySize(40, 40)}, BackgroundColor: extChipColor(0), Opacity: Opacity(opacity),
				Transition: TransitionElementConfig{
					Handler:    func(args TransitionCallbackArguments) bool { args.Current.Opacity = test.written; return false },
					Properties: TransitionPropertyOpacity,
				},
			}, nil)
			return c.EndLayout(0.1)
		}
		frame(0.9)
		if got := opacityOfGroup(t, frame(0.8), GetElementID("element").ID); got != test.want {
			t.Errorf("a handler writing %v draws at %v, want %v", test.written, got, test.want)
		}
	}
}

// When the render command array fills up the engine reports it once, and the
// truncated list has no end without its start.
func TestOpacityRenderCapacity(t *testing.T) {
	var errors []ErrorData
	c := clipTestLimitedContext(t, 64, func(e ErrorData) { errors = append(errors, e) })
	c.BeginLayout()
	for i := range 40 {
		BoxIDOffset(c, "group", uint32(i), Decl{Layout: LayoutConfig{Sizing: opacitySize(4, 4)}, BackgroundColor: extChipColor(i), Opacity: Opacity(0.5)}, nil)
	}
	commands := c.EndLayout(0)
	if len(errors) != 1 || errors[0].Type != ErrorTypeElementsCapacityExceeded {
		t.Fatalf("errors = %+v, want one capacity error", errors)
	}
	open := map[uint32]bool{}
	for _, command := range commands.Commands {
		switch command.CommandType {
		case RenderCommandTypeOpacityStart:
			open[command.ID] = true
		case RenderCommandTypeOpacityEnd:
			if !open[command.ID] {
				t.Fatalf("group %d ends without a start", command.ID)
			}
			delete(open, command.ID)
		}
	}
	if len(open) > 1 {
		t.Errorf("%d groups are left open by the truncation, want at most the last", len(open))
	}
}

// When the element hash map is full an element is declared without an entry,
// and a floating child cannot find it. The child then inherits nothing, and
// is drawn rather than hidden.
func TestOpacityHashMapCapacity(t *testing.T) {
	var errors []ErrorData
	c := clipTestLimitedContext(t, 16, func(e ErrorData) { errors = append(errors, e) })
	chip := Decl{Layout: LayoutConfig{Sizing: opacitySize(4, 4)}}
	c.BeginLayout()
	for i := range 10 {
		BoxIDOffset(c, "first frame", uint32(i), chip, nil)
	}
	c.EndLayout(0)
	// Last frame's entries are still held; four more ids fit beside them.
	c.BeginLayout()
	for i := range 4 {
		BoxIDOffset(c, "second frame", uint32(i), chip, nil)
	}
	BoxID(c, "unfound", Decl{Opacity: Opacity(0.5)}, func() {
		opacityFloat(c, "float", 0, 10, FloatingElementConfig{AttachTo: AttachToParent}, OpacityElementConfig{})
	})
	commands := c.EndLayout(0)
	if len(errors) != 1 || errors[0].Type != ErrorTypeHashMapCapacityExceeded {
		t.Fatalf("errors = %+v, want one hash map capacity error", errors)
	}
	if got := commandTypesOf(commands, GetElementID("float").ID); !slices.Equal(got, []RenderCommandType{RenderCommandTypeRectangle}) {
		t.Errorf("commands of the floating child = %v, want its rectangle alone", got)
	}
}

func TestOpacitySteadyFramesAllocateNothing(t *testing.T) {
	c := freshContext(t)
	transition := TransitionElementConfig{Handler: opacityLerp, Duration: 1, Properties: TransitionPropertyOpacity}
	shifted := ClipElementConfig{Vertical: true, ChildOffset: Vector2{X: -2000}}
	chip := Decl{Layout: LayoutConfig{Sizing: opacitySize(20, 20)}, BackgroundColor: extChipColor(0)}
	// Declared without closures, which would allocate on their own.
	frame := func() {
		c.BeginLayout()
		c.OpenElementWithID(GetElementID("group"))
		c.ConfigureOpenElement(Decl{Layout: LayoutConfig{Padding: PaddingAll(4)}, BackgroundColor: RGBA(30, 30, 36, 255), Transition: transition, Opacity: Opacity(0.5)})
		c.OpenElementWithID(GetElementID("nested"))
		c.ConfigureOpenElement(Decl{Opacity: Opacity(0.5)})
		BoxID(c, "chip", chip, nil)
		c.CloseElement()
		c.OpenElementWithID(GetElementID("hidden"))
		c.ConfigureOpenElement(Decl{Opacity: Opacity(0)})
		BoxID(c, "unseen", chip, nil)
		c.CloseElement()
		c.CloseElement()
		c.OpenElementWithID(GetElementID("culled"))
		c.ConfigureOpenElement(Decl{
			Layout:   LayoutConfig{Sizing: opacitySize(100, 30)},
			Floating: FloatingElementConfig{AttachTo: AttachToRoot, Offset: Vector2{X: 2000}}, Clip: shifted, Opacity: Opacity(0.5),
		})
		BoxID(c, "visible", chip, nil)
		c.CloseElement()
		c.EndLayout(0.016)
	}
	for range 5 {
		frame()
	}
	if pairs := checkOpacityPairs(t, RenderCommandArray{Commands: c.renderCommands.Data[:c.renderCommands.Length]}); pairs != 3 {
		t.Fatalf("steady frame has %d pairs, want 3", pairs)
	}
	if allocations := testing.AllocsPerRun(100, frame); allocations != 0 {
		t.Fatalf("a steady frame with opacity groups allocates %v times", allocations)
	}
}

func TestOpacityDebugView(t *testing.T) {
	c := freshContext(t)
	c.SetDebugModeEnabled(true)
	c.SetCullingEnabled(false) // the layout section runs past the 720 px viewport
	c.debugSelectedElementID = GetElementID("faded").ID
	commands := runDebugFrame(c, func() {
		BoxID(c, "faded", Decl{Layout: LayoutConfig{Sizing: opacitySize(40, 40)}, Opacity: Opacity(0.25)}, nil)
		BoxID(c, "opaque", Decl{Layout: LayoutConfig{Sizing: opacitySize(40, 40)}, Opacity: Opacity(1)}, nil)
	})
	labels := map[string]int{}
	for _, command := range commands.Commands {
		if command.CommandType == RenderCommandTypeText {
			labels[command.RenderData.Text.StringContents.Text]++
		}
	}
	// One chip for the group and one title in the selected element's layout section.
	if labels["Opacity"] != 2 || labels["0.25"] != 1 {
		t.Errorf("inspector shows Opacity %d times and its value %d times, want 2 and 1", labels["Opacity"], labels["0.25"])
	}

	// An opacity of 1 that is set is shown too.
	c = freshContext(t)
	c.SetDebugModeEnabled(true)
	c.SetCullingEnabled(false)
	c.debugSelectedElementID = GetElementID("opaque").ID
	commands = runDebugFrame(c, func() {
		BoxID(c, "faded", Decl{Layout: LayoutConfig{Sizing: opacitySize(40, 40)}, Opacity: Opacity(0.25)}, nil)
		BoxID(c, "opaque", Decl{Layout: LayoutConfig{Sizing: opacitySize(40, 40)}, Opacity: Opacity(1)}, nil)
	})
	shown := false
	for i, command := range commands.Commands {
		if command.CommandType == RenderCommandTypeText && command.RenderData.Text.StringContents.Text == "1.00" &&
			i > 0 && commands.Commands[i-1].RenderData.Text.StringContents.Text == "Opacity" {
			shown = true
		}
	}
	if !shown {
		t.Error("the inspector shows no Opacity row for an element set to 1")
	}
}

// opacityTree is a random element tree, declared once with its opacities and
// once without.
type opacityTree struct {
	decl     Decl
	text     bool
	children []opacityTree
}

func randomOpacityTree(rng *rand.Rand, depth int) opacityTree {
	if depth > 0 && rng.IntN(6) == 0 {
		return opacityTree{text: true}
	}
	pick := func(values ...float32) float32 { return values[rng.IntN(len(values))] }
	tree := opacityTree{decl: Decl{
		Layout: LayoutConfig{
			Sizing:          Sizing{Width: SizingFixed(pick(20, 60, 150)), Height: SizingFixed(pick(20, 60, 150))},
			Padding:         PaddingAll(uint16(rng.IntN(6))),
			ChildGap:        uint16(rng.IntN(6)),
			LayoutDirection: LayoutDirection(rng.IntN(3)),
		},
	}}
	if rng.IntN(2) == 0 {
		tree.decl.BackgroundColor = extChipColor(rng.IntN(3))
	}
	if rng.IntN(4) == 0 {
		tree.decl.Border = BorderElementConfig{Color: RGBA(1, 2, 3, 255), Width: BorderAll(1)}
	}
	if rng.IntN(5) == 0 {
		tree.decl.OverlayColor = RGBA(0, 0, 255, 80)
	}
	if rng.IntN(3) == 0 {
		tree.decl.Clip = ClipElementConfig{
			Horizontal: rng.IntN(2) == 0, Vertical: rng.IntN(2) == 0,
			ChildOffset: Vector2{X: pick(0, -30, -2000, 2000), Y: pick(0, -30, -2000)},
		}
	}
	if depth == 0 || rng.IntN(4) == 0 {
		tree.decl.Floating = FloatingElementConfig{
			AttachTo: FloatingAttachToElement(1 + 2*rng.IntN(2)), // parent or root
			Offset:   Vector2{X: pick(0, 40, -100, 2000, -2000), Y: pick(0, 40, -100, 2000)},
			ZIndex:   int16(rng.IntN(4) - 1),
			ClipTo:   FloatingClipToElement(rng.IntN(2)),
		}
	}
	switch rng.IntN(5) {
	case 0, 1:
		tree.decl.Opacity = Opacity(pick(0.25, 0.5, 1))
	case 2:
		tree.decl.Opacity = Opacity(pick(0, 0, 0.5))
	}
	if depth < 4 {
		for range rng.IntN(4) {
			tree.children = append(tree.children, randomOpacityTree(rng, depth+1))
		}
	}
	return tree
}

// opacityPair is one group a command lies in.
type opacityPair struct {
	id      uint32
	opacity float32
}

// opacityPlace is where the specification puts one element's commands:
// nowhere, or inside these groups, outermost first.
type opacityPlace struct {
	hidden bool
	groups []opacityPair
}

// declare declares the tree and works out, from the specification alone,
// where each element's commands belong. Every element gets an id from a
// counter, since automatic ids can equal the id upstream derives for a
// parent's border, and carries its number as user data so that each of its
// commands can be traced back to it. ancestors holds the opacities of the
// elements the tree is declared in, outermost first; place is its parent's.
func (tree opacityTree) declare(c *Context, withOpacity bool, ancestors []float32, place opacityPlace, places *[]opacityPlace) {
	number := uint32(len(*places))
	if tree.text {
		*places = append(*places, place)
		Text(c, "text", TextElementConfig{UserData: number, TextColor: RGBA(240, 240, 240, 255), FontSize: 16})
		return
	}
	decl := tree.decl
	decl.UserData = number
	id := GetElementIDWithIndex("element", number)
	own := float32(1)
	if value, set := decl.Opacity.Value(); set && value < 1 {
		own = max(value, 0)
	}
	opacity := own
	if decl.Floating.AttachTo != AttachToNone {
		// A tree root of its own, at its opacity times what it inherits.
		inherited := float32(1)
		for _, ancestor := range slices.Backward(ancestors) {
			inherited *= ancestor
		}
		opacity *= inherited
		place = opacityPlace{}
	}
	switch {
	case opacity <= 0:
		place.hidden = true
	case opacity < 1:
		place.groups = append(slices.Clone(place.groups), opacityPair{id.ID, opacity})
	}
	if !withOpacity {
		decl.Opacity = OpacityElementConfig{}
	}
	*places = append(*places, place)
	c.OpenElementWithID(id)
	c.ConfigureOpenElement(decl)
	ancestors = append(slices.Clone(ancestors), own)
	for _, child := range tree.children {
		child.declare(c, withOpacity, ancestors, place, places)
	}
	c.CloseElement()
}

func isScissor(command RenderCommand) bool {
	return command.CommandType == RenderCommandTypeScissorStart || command.CommandType == RenderCommandTypeScissorEnd
}

// Random trees with clips, scroll offsets, floating roots above and below
// their parents, and elements far outside the layout. Every command of an
// element lies inside exactly the groups the specification gives it, at
// their opacities; a hidden element draws nothing; and the rest draw what
// they draw without any opacity, in that order.
func TestOpacityRandomTrees(t *testing.T) {
	checked, hiddenCount, deferred := 0, 0, 0
	for seed := range uint64(600) {
		rng := rand.New(rand.NewPCG(seed, 7))
		var roots []opacityTree
		for range 1 + rng.IntN(3) {
			roots = append(roots, randomOpacityTree(rng, 0))
		}
		run := func(withOpacity bool) (*Context, []RenderCommand, []opacityPlace) {
			c := freshContext(t)
			var places []opacityPlace
			c.BeginLayout()
			for _, root := range roots {
				root.declare(c, withOpacity, nil, opacityPlace{}, &places)
			}
			commands := c.EndLayout(0)
			checkOpacityPairs(t, commands)
			return c, slices.Clone(commands.Commands), places
		}
		plain, plainCommands, _ := run(false)
		faded, fadedCommands, places := run(true)

		// Containment, and the commands that must be gone.
		var open []opacityPair
		for i, command := range fadedCommands {
			switch command.CommandType {
			case RenderCommandTypeOpacityStart:
				open = append(open, opacityPair{command.ID, command.RenderData.Opacity.Opacity})
				if faded.elementIsOffscreen(command.BoundingBox) {
					deferred++
				}
				continue
			case RenderCommandTypeOpacityEnd:
				open = open[:len(open)-1]
				continue
			}
			number, owned := command.UserData.(uint32)
			if !owned {
				// The end of a scissor, or a scissor a floating root inherits,
				// which goes around the root's group.
				if !isScissor(command) || command.CommandType == RenderCommandTypeScissorStart && len(open) != 0 {
					t.Fatalf("seed %d: command %d (type %d) belongs to no element or sits inside a group", seed, i, command.CommandType)
				}
				continue
			}
			place := places[number]
			if place.hidden {
				t.Fatalf("seed %d: hidden element %d draws command type %d", seed, number, command.CommandType)
			}
			if !slices.Equal(open, place.groups) {
				t.Fatalf("seed %d: command type %d of element %d lies in groups %v, want %v", seed, command.CommandType, number, open, place.groups)
			}
			checked++
		}

		// What is left is the plain run without the hidden elements. Scissors
		// are compared for order only: one around nothing drawn is dropped.
		bare := slices.DeleteFunc(slices.Clone(fadedCommands), isOpacityCommand)
		next := 0
		for _, command := range bare {
			for next < len(plainCommands) && plainCommands[next] != command {
				next++
			}
			if next == len(plainCommands) {
				t.Fatalf("seed %d: command type %d of %v is not drawn, or not in this order, without opacity", seed, command.CommandType, command.UserData)
			}
			next++
		}
		visible := slices.DeleteFunc(slices.Clone(plainCommands), func(command RenderCommand) bool {
			number, owned := command.UserData.(uint32)
			if owned && places[number].hidden {
				hiddenCount++
			}
			return isScissor(command) || owned && places[number].hidden
		})
		if drawn := slices.DeleteFunc(bare, isScissor); !slices.Equal(drawn, visible) {
			t.Fatalf("seed %d: %d commands drawn with opacity, want the %d of the elements that are not hidden", seed, len(drawn), len(visible))
		}
		if got, want := layoutStateOf(faded), layoutStateOf(plain); !reflect.DeepEqual(got, want) {
			t.Fatalf("seed %d: opacity changes layout or pointer state", seed)
		}
	}
	if checked < 1000 || hiddenCount < 100 || deferred < 10 {
		t.Errorf("the trees exercise too little: %d commands placed, %d hidden, %d deferred starts", checked, hiddenCount, deferred)
	}
}
