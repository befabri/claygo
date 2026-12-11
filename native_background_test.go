package claygo

import (
	"slices"
	"testing"
)

// sceneNativeBackgroundPayload mirrors oracle/main.c's
// scene_native_background_payload.
func sceneNativeBackgroundPayload(c *Context) RenderCommandArray {
	size := Sizing{Width: SizingFixed(100), Height: SizingFixed(40)}
	chip := Sizing{Width: SizingFixed(20), Height: SizingFixed(20)}
	image := ImageElementConfig{ImageData: &fakeImageData}
	custom := CustomElementConfig{CustomData: &fakeImageData}
	c.BeginLayout()
	BoxID(c, "column", Decl{Layout: LayoutConfig{LayoutDirection: TopToBottom, ChildGap: 4}}, func() {
		BoxID(c, "image", Decl{
			Layout: LayoutConfig{Sizing: size}, BackgroundColor: RGBA(200, 80, 80, 255), CornerRadius: UniformCornerRadius(4),
			Image: image,
		}, nil)
		BoxID(c, "custom", Decl{
			Layout: LayoutConfig{Sizing: size}, BackgroundColor: RGBA(80, 200, 80, 128),
			CornerRadius: CornerRadius{TopLeft: 1, TopRight: 2, BottomLeft: 3, BottomRight: 4},
			Custom:       custom,
		}, nil)
		BoxID(c, "both", Decl{
			Layout: LayoutConfig{Sizing: size}, BackgroundColor: RGBA(80, 80, 200, 255),
			Image: image, Custom: custom,
		}, nil)
		BoxID(c, "plain", Decl{Layout: LayoutConfig{Sizing: size}, BackgroundColor: RGBA(90, 90, 90, 255)}, nil)
		BoxID(c, "stack", Decl{
			Layout:          LayoutConfig{Sizing: size, Padding: PaddingAll(4), ChildGap: 6},
			BackgroundColor: RGBA(30, 30, 36, 255), OverlayColor: RGBA(0, 0, 255, 80), CornerRadius: UniformCornerRadius(8),
			Image:  image,
			Clip:   ClipElementConfig{Horizontal: true, Vertical: true},
			Border: BorderElementConfig{Color: RGBA(240, 200, 80, 255), Width: BorderWidth{Left: 1, Right: 1, Top: 1, Bottom: 1, BetweenChildren: 2}},
		}, func() {
			BoxID(c, "first", Decl{Layout: LayoutConfig{Sizing: chip}, BackgroundColor: RGBA(200, 80, 80, 255)}, nil)
			BoxID(c, "second", Decl{Layout: LayoutConfig{Sizing: chip}, BackgroundColor: RGBA(80, 200, 80, 255)}, nil)
		})
	})
	return c.EndLayout(0)
}

// backgroundLerp mirrors oracle/main.c's background_lerp.
func backgroundLerp(args TransitionCallbackArguments) bool {
	t := float32(1)
	if args.Duration > 0 {
		t = args.ElapsedTime / args.Duration
	}
	if t >= 1 {
		t = 1
	}
	if args.Properties&TransitionPropertyBackgroundColor != 0 {
		from, to := args.Initial.BackgroundColor, args.Target.BackgroundColor
		args.Current.BackgroundColor = Color{
			R: from.R + (to.R-from.R)*t, G: from.G + (to.G-from.G)*t,
			B: from.B + (to.B-from.B)*t, A: from.A + (to.A-from.A)*t,
		}
	}
	return t >= 1
}

func backgroundExit(state TransitionData, _ TransitionProperty) TransitionData {
	state.BackgroundColor = Color{}
	return state
}

func backgroundTransitionFrame(c *Context, color Color, leaving bool) {
	size := Sizing{Width: SizingFixed(40), Height: SizingFixed(40)}
	transition := TransitionElementConfig{
		Handler: backgroundLerp, Duration: 1, Properties: TransitionPropertyBackgroundColor,
		Exit: TransitionExitConfig{SetFinalState: backgroundExit},
	}
	image := ImageElementConfig{ImageData: &fakeImageData}
	c.BeginLayout()
	BoxID(c, "row", Decl{Layout: LayoutConfig{ChildGap: 4}}, func() {
		BoxID(c, "image", Decl{Layout: LayoutConfig{Sizing: size}, BackgroundColor: color, Image: image, Transition: transition}, nil)
		BoxID(c, "custom", Decl{Layout: LayoutConfig{Sizing: size}, BackgroundColor: color, Custom: CustomElementConfig{CustomData: &fakeImageData}, Transition: transition}, nil)
		BoxID(c, "plain", Decl{Layout: LayoutConfig{Sizing: size}, BackgroundColor: color, Transition: transition}, nil)
		if leaving {
			BoxID(c, "leaving", Decl{Layout: LayoutConfig{Sizing: size}, BackgroundColor: RGBA(200, 100, 50, 255), Image: image, Transition: transition}, nil)
		}
	})
}

// sceneNativeBackgroundTransition mirrors oracle/main.c's
// scene_native_background_transition.
func sceneNativeBackgroundTransition(c *Context) RenderCommandArray {
	backgroundTransitionFrame(c, Color{}, true)
	c.EndLayout(oracleTransitionDelta)
	backgroundTransitionFrame(c, RGBA(100, 150, 200, 250), false)
	c.EndLayout(oracleTransitionDelta)
	backgroundTransitionFrame(c, RGBA(100, 150, 200, 250), false)
	return c.EndLayout(oracleTransitionDelta)
}

func commandTypesOf(commands RenderCommandArray, id uint32) []RenderCommandType {
	var types []RenderCommandType
	for _, command := range commands.Commands {
		if command.ID == id {
			types = append(types, command.CommandType)
		}
	}
	return types
}

func TestNativeBackgroundPayload(t *testing.T) {
	background := RGBA(10, 20, 30, 255)
	radius := UniformCornerRadius(3)
	image := ImageElementConfig{ImageData: "image"}
	custom := CustomElementConfig{CustomData: "custom"}
	for _, test := range []struct {
		name string
		decl Decl
		want []RenderCommandType
	}{
		{"image", Decl{BackgroundColor: background, Image: image}, []RenderCommandType{RenderCommandTypeImage}},
		{"custom", Decl{BackgroundColor: background, Custom: custom}, []RenderCommandType{RenderCommandTypeCustom}},
		{"both", Decl{BackgroundColor: background, Image: image, Custom: custom}, []RenderCommandType{RenderCommandTypeImage, RenderCommandTypeCustom}},
		{"clipped image", Decl{BackgroundColor: background, Image: image, Clip: ClipElementConfig{Vertical: true}},
			[]RenderCommandType{RenderCommandTypeImage, RenderCommandTypeScissorStart}},
		{"plain", Decl{BackgroundColor: background}, []RenderCommandType{RenderCommandTypeRectangle}},
		// An image that has not loaded yet shows its background.
		{"no payload", Decl{BackgroundColor: background, Image: ImageElementConfig{}, Custom: CustomElementConfig{}}, []RenderCommandType{RenderCommandTypeRectangle}},
	} {
		t.Run(test.name, func(t *testing.T) {
			c := freshContext(t)
			test.decl.Layout = clipTestLayout(50, 50)
			test.decl.CornerRadius = radius
			c.BeginLayout()
			BoxID(c, "element", test.decl, nil)
			commands := c.EndLayout(0)
			if got := commandTypesOf(commands, GetElementID("element").ID); !slices.Equal(got, test.want) {
				t.Fatalf("commands = %v, want %v", got, test.want)
			}
			for _, command := range commands.Commands {
				switch command.CommandType {
				case RenderCommandTypeImage:
					if data := command.RenderData.Image; data.BackgroundColor != background || data.CornerRadius != radius || data.ImageData != "image" {
						t.Errorf("image data = %+v", data)
					}
				case RenderCommandTypeCustom:
					if data := command.RenderData.Custom; data.BackgroundColor != background || data.CornerRadius != radius || data.CustomData != "custom" {
						t.Errorf("custom data = %+v", data)
					}
				}
			}
		})
	}
}

// A background transition moves the color the IMAGE command carries and never
// brings the rectangle back, on a live element or on its exit clone.
func TestNativeBackgroundTransition(t *testing.T) {
	c := freshContext(t)
	image, leaving := GetElementID("image").ID, GetElementID("leaving").ID
	target := RGBA(100, 150, 200, 250)
	alpha := func(commands RenderCommandArray, id uint32) (float32, bool) {
		t.Helper()
		found, value := false, float32(0)
		for _, command := range commands.Commands {
			if command.ID != id {
				continue
			}
			if command.CommandType != RenderCommandTypeImage || found {
				t.Fatalf("element %d draws %v", id, commandTypesOf(commands, id))
			}
			found, value = true, command.RenderData.Image.BackgroundColor.A
		}
		return value, found
	}

	backgroundTransitionFrame(c, Color{}, true)
	c.EndLayout(oracleTransitionDelta)
	previous, exiting := float32(0), float32(255)
	for frame := range 14 {
		backgroundTransitionFrame(c, target, false)
		commands := c.EndLayout(oracleTransitionDelta)
		current, found := alpha(commands, image)
		if !found || current < previous || current > target.A {
			t.Fatalf("frame %d: image alpha %v after %v (found %v)", frame, current, previous, found)
		}
		previous = current
		if fading, found := alpha(commands, leaving); found {
			if fading > exiting {
				t.Fatalf("frame %d: exit clone alpha rose from %v to %v", frame, exiting, fading)
			}
			exiting = fading
		} else if frame < 10 {
			t.Fatalf("frame %d: exit clone is gone before its transition ends", frame)
		}
	}
	if previous != target.A {
		t.Errorf("image alpha settled at %v, want %v", previous, target.A)
	}
	if exiting >= 255*0.2 {
		t.Errorf("exit clone alpha only fell to %v", exiting)
	}
}

// The inspector reads the declaration, not the commands: it still lists the
// background of an image element.
func TestNativeBackgroundDebugView(t *testing.T) {
	c := freshContext(t)
	c.SetDebugModeEnabled(true)
	commands := runDebugFrame(c, func() {
		BoxID(c, "picture", Decl{
			Layout: clipTestLayout(50, 50), BackgroundColor: RGBA(10, 20, 30, 255),
			Image: ImageElementConfig{ImageData: "image"},
		}, nil)
	})
	if got := commandTypesOf(commands, GetElementID("picture").ID); !slices.Equal(got, []RenderCommandType{RenderCommandTypeImage}) {
		t.Fatalf("commands = %v, want one IMAGE", got)
	}
	labels := map[string]bool{}
	for _, command := range commands.Commands {
		if command.CommandType == RenderCommandTypeText {
			labels[command.RenderData.Text.StringContents.Text] = true
		}
	}
	if !labels["Background"] || !labels["Image"] {
		t.Errorf("inspector labels Background=%v Image=%v, want both", labels["Background"], labels["Image"])
	}
}

// A typed nil pointer is data, to the background as to the IMAGE and CUSTOM
// commands: only the nil interface leaves a plain element.
func TestNativeBackgroundTypedNil(t *testing.T) {
	c := freshContext(t)
	c.BeginLayout()
	BoxID(c, "image", Decl{Layout: clipTestLayout(50, 50), BackgroundColor: RGBA(10, 20, 30, 255), Image: ImageElementConfig{ImageData: (*int)(nil)}}, nil)
	BoxID(c, "custom", Decl{Layout: clipTestLayout(50, 50), BackgroundColor: RGBA(10, 20, 30, 255), Custom: CustomElementConfig{CustomData: (*int)(nil)}}, nil)
	commands := c.EndLayout(0)
	if got := commandTypesOf(commands, GetElementID("image").ID); !slices.Equal(got, []RenderCommandType{RenderCommandTypeImage}) {
		t.Errorf("typed nil image data draws %v, want one IMAGE", got)
	}
	if got := commandTypesOf(commands, GetElementID("custom").ID); !slices.Equal(got, []RenderCommandType{RenderCommandTypeCustom}) {
		t.Errorf("typed nil custom data draws %v, want one CUSTOM", got)
	}
}
