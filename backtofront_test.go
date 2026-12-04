package claygo

import (
	"reflect"
	"testing"
)

// TestBackToFrontLayout checks by hand-computed numbers the rules the goldens
// do not show: a clipping parent's minimum, a scrolling parent's content size,
// WrapChildren cleared at configuration, and the inspector's direction row.
func TestBackToFrontLayout(t *testing.T) {
	ctx := freshContext(t)
	ctx.BeginLayout()
	// The clipping stack's minimum is its padding, so it shrinks to the 50
	// its fixed sibling leaves.
	Box(ctx, Decl{Layout: LayoutConfig{Sizing: Sizing{Width: SizingFixed(100)}}}, func() {
		BoxID(ctx, "Clipped", Decl{
			Layout: LayoutConfig{Padding: PaddingAll(2), LayoutDirection: BackToFront},
			Clip:   ClipElementConfig{Horizontal: true},
		}, func() {
			fixedChip(ctx, "Wide", 0, 150, 10)
		})
		fixedChip(ctx, "Beside", 0, 50, 10)
	})
	BoxID(ctx, "Pane", Decl{
		Layout: LayoutConfig{
			Sizing:          Sizing{Width: SizingFixed(100), Height: SizingFixed(50)},
			Padding:         Padding{Left: 5, Right: 7, Top: 3, Bottom: 1},
			LayoutDirection: BackToFront,
			WrapChildren:    true,
		},
		Clip: ClipElementConfig{Horizontal: true, Vertical: true},
	}, func() {
		fixedChip(ctx, "Layer", 0, 150, 20)
		fixedChip(ctx, "Layer", 1, 40, 80)
	})
	ctx.EndLayout(0)

	if width := bboxOfName(t, ctx, "Clipped").Width; width != 50 {
		t.Errorf("clipping stack width = %v, want 50", width)
	}
	// Largest live child on each axis plus padding: 150 + 12 by 80 + 4.
	data := ctx.GetScrollContainerData(GetElementID("Pane"))
	if want := (Dimensions{Width: 162, Height: 84}); !data.Found || data.ContentDimensions != want {
		t.Errorf("content size = %+v (found %v), want %+v", data.ContentDimensions, data.Found, want)
	}
	if item := ctx.getHashMapItem(GetElementID("Pane").ID); item.LayoutElement.Config.Layout.WrapChildren {
		t.Error("WrapChildren is still set on a BackToFront element")
	}

	ctx.SetDebugModeEnabled(true)
	ctx.SetCullingEnabled(false) // the layout section runs past the 720 px viewport
	ctx.debugSelectedElementID = GetElementID("Pane").ID
	cmds := runDebugFrame(ctx, func() {
		BoxID(ctx, "Pane", Decl{Layout: LayoutConfig{LayoutDirection: BackToFront}}, nil)
	})
	shown := false
	for _, cmd := range cmds.Commands {
		shown = shown || (cmd.CommandType == RenderCommandTypeText && cmd.RenderData.Text.StringContents.Text == "BACK_TO_FRONT")
	}
	if !shown {
		t.Error("inspector does not show BACK_TO_FRONT")
	}
}

// TestBackToFrontIdentity forces BackToFront on every element with exactly one
// child in every upstream scene and checks the output still matches the
// committed golden, on the first pass and on a repeated one. Elements whose
// clipped minimum would change keep their direction, and scenes where a lone
// child overflows a center- or end-aligned layout axis are skipped.
func TestBackToFrontIdentity(t *testing.T) {
	flipped := 0
	for name, build := range goldenScenes {
		t.Run(name, func(t *testing.T) {
			ctx := freshContext(t)
			ctx.BeginLayout()
			build(ctx)
			// Every element but the root has already closed and measured itself
			// as a row or column, which with one child is BackToFront's measure
			// unless backToFrontMinimumDiffers. The root closes after the flip.
			var forced []*LayoutElement
			for i := range ctx.layoutElements.Length {
				le := ctx.layoutElements.Get(i)
				if le.IsTextElement || le.Children.Length != 1 || backToFrontMinimumDiffers(le) {
					continue
				}
				forced = append(forced, le)
			}
			formerDirections := make([]LayoutDirection, len(forced))
			for i, le := range forced {
				formerDirections[i] = le.Config.Layout.LayoutDirection
				le.Config.Layout.LayoutDirection = BackToFront
			}
			cmds := ctx.EndLayout(0)
			for i, le := range forced {
				if overflowsLayoutAxis(ctx, le, formerDirections[i]) {
					t.Skipf("a single child overflows the former layout axis of a %v-aligned parent", le.Config.Layout.ChildAlignment)
				}
			}
			flipped += len(forced)
			want, err := loadGolden(name)
			if err != nil {
				t.Fatalf("load golden: %v", err)
			}
			if got := toGoldenJSON(cmds); !reflect.DeepEqual(got, want) {
				t.Errorf("scene %q with BackToFront forced on diverges from its golden\n--- got ---\n%s\n--- want ---\n%s",
					name, prettyJSON(got), prettyJSON(want))
			}
			forcedAgain := toGoldenJSON(ctx.calculateFinalLayout())
			plain := freshContext(t)
			plain.BeginLayout()
			build(plain)
			plain.EndLayout(0)
			if plainAgain := toGoldenJSON(plain.calculateFinalLayout()); !reflect.DeepEqual(forcedAgain, plainAgain) {
				t.Errorf("scene %q second pass with BackToFront forced on diverges from the plain second pass\n--- forced ---\n%s\n--- plain ---\n%s",
					name, prettyJSON(forcedAgain), prettyJSON(plainAgain))
			}
		})
	}
	if flipped == 0 {
		t.Fatal("no element was forced to BackToFront")
	}
}

// backToFrontMinimumDiffers reports whether le clips its non-layout axis and
// has padding on it, which upstream's minimum leaves out and BackToFront's
// keeps.
func backToFrontMinimumDiffers(le *LayoutElement) bool {
	padding := le.Config.Layout.Padding
	if le.Config.Layout.LayoutDirection == TopToBottom {
		return le.Config.Clip.Horizontal && padding.Left+padding.Right > 0
	}
	return le.Config.Clip.Vertical && padding.Top+padding.Bottom > 0
}

// overflowsLayoutAxis reports whether le's child is larger than its content
// box along le's former layout axis with an alignment other than the start,
// where upstream clamps the leading space and BackToFront does not.
func overflowsLayoutAxis(ctx *Context, le *LayoutElement, former LayoutDirection) bool {
	child := ctx.layoutElements.Get(le.Children.Data[0])
	layout := le.Config.Layout
	if former == TopToBottom {
		inner := le.Dimensions.Height - float32(layout.Padding.Top) - float32(layout.Padding.Bottom)
		return layout.ChildAlignment.Y != AlignYTop && child.Dimensions.Height > inner
	}
	inner := le.Dimensions.Width - float32(layout.Padding.Left) - float32(layout.Padding.Right)
	return layout.ChildAlignment.X != AlignXLeft && child.Dimensions.Width > inner
}
