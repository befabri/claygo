package claygo

import (
	"slices"
	"testing"
)

// sceneNativeTextWrap mirrors oracle/main.c's scene_native_text_wrap.
func sceneNativeTextWrap(c *Context) RenderCommandArray {
	c.BeginLayout()
	text := func(value string, spacing uint16, wrap TextWrapMode, alignment TextAlignment) {
		Text(c, value, TextElementConfig{
			TextColor: RGBA(240, 240, 240, 255), FontSize: 16, LetterSpacing: spacing, WrapMode: wrap, TextAlignment: alignment,
		})
	}
	box := func(id string, width float32, value string, spacing uint16, wrap TextWrapMode, alignment TextAlignment) {
		sizing := Sizing{Width: SizingFit(0), Height: SizingFit(0)}
		if width > 0 {
			sizing.Width = SizingFixed(width)
		}
		BoxID(c, id, Decl{Layout: LayoutConfig{Sizing: sizing}, BackgroundColor: RGBA(30, 30, 36, 255)}, func() {
			text(value, spacing, wrap, alignment)
		})
	}
	BoxID(c, "column", Decl{Layout: LayoutConfig{LayoutDirection: TopToBottom, ChildGap: 4}}, func() {
		box("wrapped", 200, "The quick brown fox jumps over the lazy dog", 2, TextWrapWords, TextAlignLeft)
		box("word", 0, "spacing", 3, TextWrapNone, TextAlignLeft)
		box("lines", 0, "first line\nsecond", 1, TextWrapNewlines, TextAlignLeft)
		box("narrow", 30, "unbreakable words", 2, TextWrapWords, TextAlignLeft)
		box("exact", 48, "abcd ab cd", 2, TextWrapWords, TextAlignLeft)
		box("centred", 120, "centre these uneven lines", 4, TextWrapWords, TextAlignCenter)
		box("loading", 30, "Loading \nplease wait", 2, TextWrapWords, TextAlignLeft)
		BoxID(c, "row", Decl{BackgroundColor: RGBA(50, 50, 60, 255)}, func() {
			text("", 3, TextWrapWords, TextAlignLeft)
			text("x", 0, TextWrapWords, TextAlignLeft)
		})
		BoxID(c, "squeeze", Decl{Layout: LayoutConfig{
			LayoutDirection: TopToBottom, Sizing: Sizing{Width: SizingFixed(40), Height: SizingFit(0)},
		}}, func() {
			box("shrunk", 0, "wide words", 2, TextWrapWords, TextAlignLeft)
			box("shrunk-first", 0, "words wide", 2, TextWrapWords, TextAlignLeft)
		})
	})
	return c.EndLayout(0)
}

// textLines returns the text commands of a layout.
func textLines(commands RenderCommandArray) []RenderCommand {
	var lines []RenderCommand
	for _, command := range commands.Commands {
		if command.CommandType == RenderCommandTypeText {
			lines = append(lines, command)
		}
	}
	return lines
}

// Every line a letter-spaced text is drawn as, wrapped or not, is as wide as
// that line's text measured alone, less the spacing after its last
// character: the measure adds a spacing after every character and claygo
// takes the last one off the line.
func TestSpacedLinesMeasureAsTheirText(t *testing.T) {
	for _, command := range textLines(sceneNativeTextWrap(freshContext(t))) {
		data := command.RenderData.Text
		if data.StringContents.Text == "" {
			continue
		}
		config := TextElementConfig{FontSize: data.FontSize, LetterSpacing: data.LetterSpacing}
		alone := deterministicMeasureTextForTest(StringSlice{Text: data.StringContents.Text}, &config, nil).Width - float32(data.LetterSpacing)
		if command.BoundingBox.Width != alone {
			t.Errorf("line %q is %v wide, its text alone %v", data.StringContents.Text, command.BoundingBox.Width, alone)
		}
	}
}

// A spaced text breaks only where a line would not fit without the spacing
// after its last character; the empty line after a too-wide word ending in a
// space draws nothing; an empty text takes no room beside another; and a
// squeezed text shrinks to its widest word, first or last.
func TestTextWrapsWhereItFits(t *testing.T) {
	ctx := freshContext(t)
	lines := textLines(sceneNativeTextWrap(ctx))
	var drawn []string
	for _, line := range lines {
		drawn = append(drawn, line.RenderData.Text.StringContents.Text)
	}
	want := []string{
		"The quick brown fox", "jumps over the lazy", "dog",
		"spacing",
		"first line", "second",
		"unbreakable ", "words",
		"abcd", "ab cd",
		"centre", "these", "uneven", "lines",
		"Loading ", "please", "wait",
		"x",
		"wide", "words",
		// A lone word too wide for its line keeps its space, as upstream.
		"words ", "wide",
	}
	if !slices.Equal(drawn, want) {
		t.Fatalf("lines\n got %q\nwant %q", drawn, want)
	}
	for _, line := range lines {
		if line.BoundingBox.Width < 0 {
			t.Errorf("line %q is %v wide", line.RenderData.Text.StringContents.Text, line.BoundingBox.Width)
		}
		if line.RenderData.Text.StringContents.Text == "x" && line.BoundingBox.X != 0 {
			t.Errorf("the text beside an empty one starts at %v, want 0", line.BoundingBox.X)
		}
	}
	for id, width := range map[string]float32{
		// "spacing": 7 characters of 8 and the 6 spacings of 3 between them.
		"word": 7*8 + 6*3,
		// Squeezed, a text shrinks to its widest word, "words": 5*8 + 4*2.
		"shrunk":       5*8 + 4*2,
		"shrunk-first": 5*8 + 4*2,
	} {
		if got := ctx.GetElementData(GetElementID(id)).BoundingBox.Width; got != width {
			t.Errorf("box %q is %v wide, want %v", id, got, width)
		}
	}
	// Centred lines of different widths sit about the box's middle.
	box := ctx.GetElementData(GetElementID("centred")).BoundingBox
	for _, line := range lines {
		if text := line.RenderData.Text.StringContents.Text; text == "centre" || text == "uneven" {
			middle := line.BoundingBox.X + line.BoundingBox.Width/2
			if middle != box.X+box.Width/2 {
				t.Errorf("centred line %q is centred on %v, want %v", text, middle, box.X+box.Width/2)
			}
		}
	}
}
