package claygo

import (
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// extensionScenes maps scene name -> Go layout builder for the claygo
// extensions upstream Clay does not have. Each name carries the ext_ prefix,
// must match a scene compiled into the patched oracle binary (oracle/main.c,
// excluded from both baseline builds), and has a testdata/<name>.golden.json
// regenerated from that binary. Builders drive their own frames so the one
// multi-frame transition scene fits the same table.
var extensionScenes = map[string]func(*Context) RenderCommandArray{
	"ext_wrap_rows_basic":              sceneExtWrapRowsBasic,
	"ext_wrap_rows_single_line":        sceneExtWrapRowsSingleLine,
	"ext_wrap_rows_grow":               sceneExtWrapRowsGrow,
	"ext_wrap_rows_percent":            sceneExtWrapRowsPercent,
	"ext_wrap_rows_align_center":       sceneExtWrapRowsAlignCenter,
	"ext_wrap_rows_align_right_bottom": sceneExtWrapRowsAlignRightBottom,
	"ext_wrap_rows_gap_borders":        sceneExtWrapRowsGapBorders,
	"ext_wrap_rows_lone_wide":          sceneExtWrapRowsLoneWide,
	"ext_wrap_rows_text_children":      sceneExtWrapRowsTextChildren,
	"ext_wrap_rows_fit_in_grow":        sceneExtWrapRowsFitInGrow,
	"ext_wrap_rows_clip_scroll":        sceneExtWrapRowsClipScroll,
	"ext_wrap_rows_nested":             sceneExtWrapRowsNested,
	"ext_wrap_exit_transition":         sceneExtWrapExitTransition,
	"ext_wrap_cols_fixed_height":       sceneExtWrapColsFixedHeight,
	"ext_wrap_cols_grow_height":        sceneExtWrapColsGrowHeight,
	"ext_wrap_clip_shrink":             sceneExtWrapClipShrink,
	"ext_wrap_rows_short_parent":       sceneExtWrapRowsShortParent,
	"ext_wrap_cols_clip_grow":          sceneExtWrapColsClipGrow,
	"ext_wrap_rows_line_gap":           sceneExtWrapRowsLineGap,
	"ext_wrap_rows_line_gap_slack":     sceneExtWrapRowsLineGapSlack,
	"ext_wrap_rows_line_gap_borders":   sceneExtWrapRowsLineGapBorders,
	"ext_wrap_cols_line_gap":           sceneExtWrapColsLineGap,
	"ext_wrap_rows_line_gap_scroll":    sceneExtWrapRowsLineGapScroll,
	"ext_clip_scopes_axes":             sceneExtClipScopesAxes,

	"ext_clip_scopes_missing": sceneExtClipScopesMissing,

	"ext_clip_scopes_transition": sceneExtClipScopesTransition,
	"ext_clip_scopes_exit":       sceneExtClipScopesExit,

	"ext_back_to_front_layers":          sceneExtBackToFrontLayers,
	"ext_back_to_front_fit":             sceneExtBackToFrontFit,
	"ext_back_to_front_overflow":        sceneExtBackToFrontOverflow,
	"ext_back_to_front_sizing":          sceneExtBackToFrontSizing,
	"ext_back_to_front_text_wrap":       sceneExtBackToFrontTextWrap,
	"ext_back_to_front_clip_scroll":     sceneExtBackToFrontClipScroll,
	"ext_back_to_front_exit_transition": sceneExtBackToFrontExitTransition,

	"ext_opacity_group":        sceneExtOpacityGroup,
	"ext_opacity_nested":       sceneExtOpacityNested,
	"ext_opacity_floating":     sceneExtOpacityFloating,
	"ext_opacity_offscreen":    sceneExtOpacityOffscreen,
	"ext_opacity_transition":   sceneExtOpacityTransition,
	"ext_opacity_enter_hidden": sceneExtOpacityEnterHidden,

	"ext_opacity_transition_added":         sceneExtOpacityTransitionAdded,
	"ext_opacity_transition_while_running": sceneExtOpacityTransitionWhileRunning,
	"ext_opacity_ease_out":                 sceneExtOpacityEaseOut,
	"ext_opacity_exit_floating":            sceneExtOpacityExitFloating,
	"ext_opacity_exit_orphan":              sceneExtOpacityExitOrphan,
}

// extensionScenePrefix separates extension scenes from the upstream corpus in
// every list the parity test compares.
const extensionScenePrefix = "ext_"

func extensionKeys(m map[string]func(*Context) RenderCommandArray) []string {
	return slices.Collect(maps.Keys(m))
}

// TestExtensionSceneNaming pins the naming contract the oracle Makefile and
// parity test rely on: extension scenes and only extension scenes start with
// ext_.
func TestExtensionSceneNaming(t *testing.T) {
	for name := range extensionScenes {
		if !strings.HasPrefix(name, extensionScenePrefix) {
			t.Errorf("extensionScenes has %q, which lacks the %q prefix", name, extensionScenePrefix)
		}
	}
	for _, name := range append(keys(goldenScenes), transitionKeys(goldenTransitionScenes)...) {
		if strings.HasPrefix(name, extensionScenePrefix) {
			t.Errorf("upstream scene %q carries the %q prefix reserved for extensions", name, extensionScenePrefix)
		}
	}
}

// TestExtensionGoldens asserts the Go port reproduces the patched oracle's
// output for every extension scene, byte for byte, the same way TestGoldens
// does for the upstream corpus.
func TestExtensionGoldens(t *testing.T) {
	for name, frames := range extensionScenes {
		t.Run(name, func(t *testing.T) {
			cmds := runTransitionScene(t, frames)
			got := toGoldenJSON(cmds)
			want, err := loadGolden(name)
			if err != nil {
				t.Fatalf("load golden: %v", err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("scene %q diverges from oracle\n--- got  (%d commands) ---\n%s\n--- want (%d commands) ---\n%s",
					name, len(got.Commands), prettyJSON(got), len(want.Commands), prettyJSON(want))
			}
		})
	}
}

// extChipColor mirrors oracle/main.c::ext_chip_color.
func extChipColor(i int) Color {
	palette := [3]Color{RGBA(200, 80, 80, 255), RGBA(80, 200, 80, 255), RGBA(80, 80, 200, 255)}
	return palette[i%3]
}

// extChip mirrors oracle/main.c::ext_chip: a fixed-size chip with the i-th
// palette color.
func extChip(c *Context, i int, w, h float32) {
	Box(c, Decl{
		Layout:          LayoutConfig{Sizing: Sizing{Width: SizingFixed(w), Height: SizingFixed(h)}},
		BackgroundColor: extChipColor(i),
	}, nil)
}

func extStripDecl(width float32, gap uint16) Decl {
	return Decl{
		Layout: LayoutConfig{
			Sizing:       Sizing{Width: SizingFixed(width), Height: SizingFit()},
			Padding:      PaddingAll(8),
			ChildGap:     gap,
			WrapChildren: true,
			WrapLineGap:  gap,
		},
		BackgroundColor: RGBA(30, 30, 36, 255),
	}
}

func singleFrame(c *Context, build func()) RenderCommandArray {
	c.BeginLayout()
	build()
	return c.EndLayout(0)
}

func sceneExtWrapRowsBasic(c *Context) RenderCommandArray {
	return singleFrame(c, func() {
		Box(c, extStripDecl(650, 8), func() {
			for i := range 14 {
				extChip(c, i, 118, 28)
			}
		})
	})
}

func sceneExtWrapRowsSingleLine(c *Context) RenderCommandArray {
	return singleFrame(c, func() {
		Box(c, Decl{Layout: LayoutConfig{Sizing: Sizing{Width: SizingFit(), Height: SizingFit()}, ChildGap: 16, LayoutDirection: TopToBottom}}, func() {
			for strip := range 2 {
				Box(c, Decl{
					Layout: LayoutConfig{
						Sizing:         Sizing{Width: SizingFixed(650), Height: SizingFit()},
						Padding:        PaddingAll(8),
						ChildGap:       8,
						ChildAlignment: ChildAlignment{X: AlignXCenter, Y: AlignYCenter},
						WrapChildren:   strip == 0,
						WrapLineGap:    8,
					},
					BackgroundColor: RGBA(30, 30, 36, 255),
				}, func() {
					extChip(c, 0, 118, 28)
					extChip(c, 1, 118, 40)
					extChip(c, 2, 118, 28)
				})
			}
		})
	})
}

func sceneExtWrapRowsGrow(c *Context) RenderCommandArray {
	grow := func(i int, w SizingAxis) {
		Box(c, Decl{Layout: LayoutConfig{Sizing: Sizing{Width: w, Height: SizingFixed(30)}}, BackgroundColor: extChipColor(i)}, nil)
	}
	return singleFrame(c, func() {
		Box(c, extStripDecl(400, 8), func() {
			grow(0, SizingGrow(100))
			grow(1, SizingGrow(150))
			grow(2, SizingGrow(120))
			grow(0, SizingGrow(200))
			grow(1, SizingGrow(90))
			grow(2, SizingGrow(80, 100))
		})
	})
}

func sceneExtWrapRowsPercent(c *Context) RenderCommandArray {
	percent := func(p float32) {
		Box(c, Decl{Layout: LayoutConfig{Sizing: Sizing{Width: SizingPercent(p), Height: SizingFixed(40)}}, BackgroundColor: extChipColor(0)}, nil)
	}
	return singleFrame(c, func() {
		Box(c, Decl{
			Layout: LayoutConfig{
				Sizing:       Sizing{Width: SizingFixed(500), Height: SizingFit()},
				Padding:      PaddingAll(10),
				ChildGap:     10,
				WrapChildren: true,
				WrapLineGap:  10,
			},
			BackgroundColor: RGBA(30, 30, 36, 255),
		}, func() {
			percent(0.5)
			extChip(c, 1, 100, 40)
			extChip(c, 2, 100, 40)
			percent(0.25)
			extChip(c, 1, 200, 40)
		})
	})
}

func sceneExtWrapRowsAligned(c *Context, alignment ChildAlignment) RenderCommandArray {
	return singleFrame(c, func() {
		Box(c, Decl{
			Layout: LayoutConfig{
				Sizing:         Sizing{Width: SizingFixed(300), Height: SizingFixed(200)},
				Padding:        PaddingAll(8),
				ChildGap:       6,
				ChildAlignment: alignment,
				WrapChildren:   true,
				WrapLineGap:    6,
			},
			BackgroundColor: RGBA(30, 30, 36, 255),
		}, func() {
			extChip(c, 0, 90, 20)
			extChip(c, 1, 120, 30)
			extChip(c, 2, 60, 24)
			extChip(c, 3, 100, 20)
			extChip(c, 4, 80, 40)
			extChip(c, 5, 110, 28)
		})
	})
}

func sceneExtWrapRowsAlignCenter(c *Context) RenderCommandArray {
	return sceneExtWrapRowsAligned(c, ChildAlignment{X: AlignXCenter, Y: AlignYCenter})
}

func sceneExtWrapRowsAlignRightBottom(c *Context) RenderCommandArray {
	return sceneExtWrapRowsAligned(c, ChildAlignment{X: AlignXRight, Y: AlignYBottom})
}

func sceneExtWrapRowsGapBorders(c *Context) RenderCommandArray {
	return singleFrame(c, func() {
		decl := extStripDecl(300, 9)
		decl.Border = BorderElementConfig{Color: RGBA(240, 200, 80, 255), Width: BorderWidth{BetweenChildren: 2}}
		Box(c, decl, func() {
			for i := range 7 {
				extChip(c, i, 80, 30)
			}
		})
	})
}

func sceneExtWrapRowsLoneWide(c *Context) RenderCommandArray {
	return singleFrame(c, func() {
		Box(c, extStripDecl(200, 8), func() {
			extChip(c, 0, 60, 30)
			Box(c, Decl{
				Layout:          LayoutConfig{Sizing: Sizing{Width: SizingFit(), Height: SizingFit()}, Padding: PaddingAll(4)},
				BackgroundColor: RGBA(80, 80, 120, 255),
			}, func() {
				Text(c, "The quick brown fox jumps over", TextElementConfig{
					TextColor: RGBA(240, 240, 240, 255),
					FontSize:  16,
					WrapMode:  TextWrapWords,
				})
			})
			extChip(c, 2, 300, 30)
		})
	})
}

func sceneExtWrapRowsTextChildren(c *Context) RenderCommandArray {
	labels := [8]string{"Workspaces", "Layout", "Window", "Status", "Alerts", "System", "Clock", "Battery"}
	return singleFrame(c, func() {
		Box(c, Decl{
			Layout: LayoutConfig{
				Sizing:         Sizing{Width: SizingFixed(320), Height: SizingFit()},
				Padding:        PaddingAll(8),
				ChildGap:       8,
				ChildAlignment: ChildAlignment{X: AlignXLeft, Y: AlignYCenter},
				WrapChildren:   true,
				WrapLineGap:    8,
			},
			BackgroundColor: RGBA(30, 30, 36, 255),
		}, func() {
			for i, label := range labels {
				Box(c, Decl{
					Layout:          LayoutConfig{Sizing: Sizing{Width: SizingFit(), Height: SizingFit()}, Padding: PaddingAll(6)},
					BackgroundColor: extChipColor(i),
				}, func() {
					Text(c, label, TextElementConfig{
						TextColor: RGBA(240, 240, 240, 255),
						FontSize:  14,
						WrapMode:  TextWrapWords,
					})
				})
			}
		})
	})
}

func sceneExtWrapRowsFitInGrow(c *Context) RenderCommandArray {
	return singleFrame(c, func() {
		Box(c, Decl{
			Layout: LayoutConfig{
				Sizing:          Sizing{Width: SizingGrow(0), Height: SizingGrow(0)},
				Padding:         PaddingAll(8),
				ChildGap:        8,
				LayoutDirection: LeftToRight,
			},
			BackgroundColor: RGBA(30, 30, 36, 255),
		}, func() {
			Box(c, Decl{
				Layout:          LayoutConfig{Sizing: Sizing{Width: SizingFixed(900), Height: SizingFixed(200)}},
				BackgroundColor: RGBA(60, 60, 80, 255),
			}, nil)
			Box(c, Decl{
				Layout: LayoutConfig{
					Sizing:       Sizing{Width: SizingFit(), Height: SizingFit()},
					Padding:      PaddingAll(6),
					ChildGap:     6,
					WrapChildren: true,
					WrapLineGap:  6,
				},
				BackgroundColor: RGBA(80, 80, 120, 255),
			}, func() {
				for i := range 8 {
					extChip(c, i, 100, 30)
				}
			})
		})
	})
}

func sceneExtWrapRowsClipScroll(c *Context) RenderCommandArray {
	return singleFrame(c, func() {
		Box(c, Decl{
			Layout: LayoutConfig{
				Sizing:       Sizing{Width: SizingFixed(300), Height: SizingFixed(80)},
				Padding:      PaddingAll(8),
				ChildGap:     8,
				WrapChildren: true,
				WrapLineGap:  8,
			},
			BackgroundColor: RGBA(30, 30, 36, 255),
			Clip:            ClipElementConfig{Horizontal: true, Vertical: true, ChildOffset: Vector2{X: 0, Y: -30}},
		}, func() {
			for i := range 9 {
				extChip(c, i, 80, 30)
			}
		})
	})
}

func sceneExtWrapRowsNested(c *Context) RenderCommandArray {
	return singleFrame(c, func() {
		Box(c, extStripDecl(400, 8), func() {
			extChip(c, 0, 120, 30)
			extChip(c, 1, 120, 30)
			Box(c, Decl{
				Layout: LayoutConfig{
					Sizing:       Sizing{Width: SizingFit(), Height: SizingFit()},
					Padding:      PaddingAll(4),
					ChildGap:     4,
					WrapChildren: true,
					WrapLineGap:  4,
				},
				BackgroundColor: RGBA(80, 80, 120, 255),
			}, func() {
				for i := range 8 {
					extChip(c, i, 50, 20)
				}
			})
			extChip(c, 2, 120, 30)
			extChip(c, 0, 120, 30)
		})
	})
}

// extDeclareWrapExit mirrors oracle/main.c::ext_declare_wrap_exit.
func extDeclareWrapExit(c *Context, withB bool) {
	transition := goldenTransitionConfig()
	chip := func(id string, i int, withTransition bool) {
		decl := Decl{
			Layout:          LayoutConfig{Sizing: Sizing{Width: SizingFixed(80), Height: SizingFixed(30)}},
			BackgroundColor: extChipColor(i),
		}
		if withTransition {
			decl.Transition = transition
		}
		BoxID(c, id, decl, nil)
	}
	c.BeginLayout()
	BoxID(c, "WrapExitStrip", extStripDecl(300, 8), func() {
		chip("WrapExitA", 0, false)
		if withB {
			chip("WrapExitB", 1, true)
		}
		chip("WrapExitC", 2, false)
		chip("WrapExitD", 0, false)
		chip("WrapExitE", 1, false)
	})
}

func sceneExtWrapExitTransition(c *Context) RenderCommandArray {
	extDeclareWrapExit(c, true)
	c.EndLayout(oracleTransitionDelta)
	extDeclareWrapExit(c, false)
	c.EndLayout(oracleTransitionDelta)
	extDeclareWrapExit(c, false)
	return c.EndLayout(oracleTransitionDelta)
}

func sceneExtWrapColsFixedHeight(c *Context) RenderCommandArray {
	sizes := [9][2]float32{{100, 40}, {80, 60}, {120, 50}, {60, 30}, {90, 70}, {110, 40}, {70, 40}, {100, 60}, {80, 20}}
	return singleFrame(c, func() {
		Box(c, Decl{
			Layout: LayoutConfig{
				Sizing:          Sizing{Width: SizingFit(), Height: SizingFixed(200)},
				Padding:         PaddingAll(8),
				ChildGap:        8,
				LayoutDirection: TopToBottom,
				WrapChildren:    true,
				WrapLineGap:     8,
			},
			BackgroundColor: RGBA(30, 30, 36, 255),
		}, func() {
			for i, s := range sizes {
				extChip(c, i, s[0], s[1])
			}
		})
	})
}

func sceneExtWrapColsGrowHeight(c *Context) RenderCommandArray {
	return singleFrame(c, func() {
		Box(c, Decl{
			Layout: LayoutConfig{
				Sizing:          Sizing{Width: SizingFixed(400), Height: SizingFixed(160)},
				Padding:         PaddingAll(8),
				ChildGap:        8,
				LayoutDirection: TopToBottom,
				WrapChildren:    true,
				WrapLineGap:     8,
			},
			BackgroundColor: RGBA(30, 30, 36, 255),
		}, func() {
			for i := range 6 {
				if i%2 == 0 {
					Box(c, Decl{
						Layout:          LayoutConfig{Sizing: Sizing{Width: SizingGrow(0), Height: SizingFit()}, Padding: PaddingAll(4)},
						BackgroundColor: extChipColor(i),
					}, func() {
						Text(c, "Quick brown fox", TextElementConfig{
							TextColor: RGBA(240, 240, 240, 255),
							FontSize:  16,
							WrapMode:  TextWrapWords,
						})
					})
				} else {
					Box(c, Decl{
						Layout:          LayoutConfig{Sizing: Sizing{Width: SizingFixed(60), Height: SizingGrow(20)}},
						BackgroundColor: extChipColor(i),
					}, nil)
				}
			}
		})
	})
}

func sceneExtWrapClipShrink(c *Context) RenderCommandArray {
	return singleFrame(c, func() {
		Box(c, Decl{Layout: LayoutConfig{Sizing: Sizing{Width: SizingFit(), Height: SizingFit()}, ChildGap: 8, LayoutDirection: TopToBottom}}, func() {
			Box(c, Decl{
				Layout: LayoutConfig{
					Sizing:          Sizing{Width: SizingFixed(300), Height: SizingFixed(120)},
					Padding:         PaddingAll(8),
					ChildGap:        8,
					LayoutDirection: TopToBottom,
				},
				BackgroundColor: RGBA(30, 30, 36, 255),
			}, func() {
				Box(c, Decl{
					Layout: LayoutConfig{
						Sizing:       Sizing{Width: SizingGrow(0), Height: SizingFit()},
						Padding:      PaddingAll(8),
						ChildGap:     8,
						WrapChildren: true,
						WrapLineGap:  8,
					},
					BackgroundColor: RGBA(80, 80, 120, 255),
					Clip:            ClipElementConfig{Horizontal: true, Vertical: true},
				}, func() {
					for i := range 9 {
						extChip(c, i, 80, 30)
					}
				})
				Box(c, Decl{
					Layout:          LayoutConfig{Sizing: Sizing{Width: SizingFixed(100), Height: SizingFixed(30)}},
					BackgroundColor: RGBA(60, 60, 80, 255),
				}, nil)
			})
			Box(c, Decl{
				Layout: LayoutConfig{
					Sizing:          Sizing{Width: SizingFixed(200), Height: SizingFixed(150)},
					Padding:         PaddingAll(8),
					ChildGap:        8,
					LayoutDirection: LeftToRight,
				},
				BackgroundColor: RGBA(30, 30, 36, 255),
			}, func() {
				Box(c, Decl{
					Layout: LayoutConfig{
						Sizing:          Sizing{Width: SizingFit(), Height: SizingGrow(0)},
						Padding:         PaddingAll(8),
						ChildGap:        8,
						LayoutDirection: TopToBottom,
						WrapChildren:    true,
						WrapLineGap:     8,
					},
					BackgroundColor: RGBA(80, 80, 120, 255),
					Clip:            ClipElementConfig{Horizontal: true, Vertical: true},
				}, func() {
					for i := range 8 {
						extChip(c, i, 60, 40)
					}
				})
				Box(c, Decl{
					Layout:          LayoutConfig{Sizing: Sizing{Width: SizingFixed(60), Height: SizingFixed(100)}},
					BackgroundColor: RGBA(60, 60, 80, 255),
				}, nil)
			})
		})
	})
}

func sceneExtWrapRowsShortParent(c *Context) RenderCommandArray {
	return singleFrame(c, func() {
		Box(c, Decl{
			Layout: LayoutConfig{
				Sizing:       Sizing{Width: SizingFixed(120), Height: SizingFixed(40)},
				ChildGap:     10,
				WrapChildren: true,
				WrapLineGap:  10,
			},
			BackgroundColor: RGBA(30, 30, 36, 255),
			Border:          BorderElementConfig{Color: RGBA(240, 200, 80, 255), Width: BorderWidth{BetweenChildren: 2}},
		}, func() {
			for i := range 6 {
				extChip(c, i, 50, 30)
			}
		})
	})
}

func sceneExtWrapColsClipGrow(c *Context) RenderCommandArray {
	return singleFrame(c, func() {
		Box(c, Decl{Layout: LayoutConfig{Sizing: Sizing{Width: SizingFit(), Height: SizingFit()}, ChildGap: 8, LayoutDirection: TopToBottom}}, func() {
			for pane := range 2 {
				Box(c, Decl{
					Layout: LayoutConfig{
						Sizing:          Sizing{Width: SizingFixed(400), Height: SizingFixed(100)},
						Padding:         PaddingAll(8),
						ChildGap:        8,
						LayoutDirection: TopToBottom,
						WrapChildren:    true,
						WrapLineGap:     8,
					},
					BackgroundColor: RGBA(30, 30, 36, 255),
					Clip:            ClipElementConfig{Horizontal: pane == 1, Vertical: pane == 1},
				}, func() {
					for i := range 4 {
						Box(c, Decl{
							Layout:          LayoutConfig{Sizing: Sizing{Width: SizingGrow(60), Height: SizingFixed(30)}},
							BackgroundColor: extChipColor(i),
						}, nil)
					}
				})
			}
		})
	})
}

func sceneExtWrapRowsLineGap(c *Context) RenderCommandArray {
	lineGaps := [2]uint16{24, 0}
	return singleFrame(c, func() {
		Box(c, Decl{Layout: LayoutConfig{Sizing: Sizing{Width: SizingFit(), Height: SizingFit()}, ChildGap: 16, LayoutDirection: TopToBottom}}, func() {
			for strip := range 2 {
				Box(c, Decl{
					Layout: LayoutConfig{
						Sizing:       Sizing{Width: SizingFixed(300), Height: SizingFit()},
						Padding:      PaddingAll(8),
						ChildGap:     8,
						WrapChildren: true,
						WrapLineGap:  lineGaps[strip],
					},
					BackgroundColor: RGBA(30, 30, 36, 255),
				}, func() {
					for i := range 7 {
						extChip(c, i, 85, 30)
					}
				})
			}
		})
	})
}

func sceneExtWrapRowsLineGapSlack(c *Context) RenderCommandArray {
	return singleFrame(c, func() {
		Box(c, Decl{
			Layout: LayoutConfig{
				Sizing:         Sizing{Width: SizingFixed(300), Height: SizingFixed(220)},
				Padding:        PaddingAll(8),
				ChildGap:       8,
				ChildAlignment: ChildAlignment{X: AlignXCenter, Y: AlignYCenter},
				WrapChildren:   true,
				WrapLineGap:    20,
			},
			BackgroundColor: RGBA(30, 30, 36, 255),
		}, func() {
			extChip(c, 0, 90, 20)
			extChip(c, 1, 120, 30)
			extChip(c, 2, 60, 24)
			extChip(c, 3, 100, 20)
			extChip(c, 4, 80, 40)
			extChip(c, 5, 110, 28)
		})
	})
}

func sceneExtWrapRowsLineGapBorders(c *Context) RenderCommandArray {
	return singleFrame(c, func() {
		Box(c, Decl{
			Layout: LayoutConfig{
				Sizing:       Sizing{Width: SizingFixed(300), Height: SizingFit()},
				Padding:      PaddingAll(8),
				ChildGap:     7,
				WrapChildren: true,
				WrapLineGap:  13,
			},
			BackgroundColor: RGBA(30, 30, 36, 255),
			Border:          BorderElementConfig{Color: RGBA(240, 200, 80, 255), Width: BorderWidth{BetweenChildren: 2}},
		}, func() {
			for i := range 7 {
				extChip(c, i, 80, 30)
			}
		})
	})
}

func sceneExtWrapColsLineGap(c *Context) RenderCommandArray {
	widths := [7]float32{60, 70, 50, 80, 55, 65, 45}
	return singleFrame(c, func() {
		Box(c, Decl{
			Layout: LayoutConfig{
				Sizing:          Sizing{Width: SizingFixed(320), Height: SizingFixed(200)},
				Padding:         PaddingAll(8),
				ChildGap:        6,
				LayoutDirection: TopToBottom,
				WrapChildren:    true,
				WrapLineGap:     20,
			},
			BackgroundColor: RGBA(30, 30, 36, 255),
		}, func() {
			for i := range 7 {
				extChip(c, i, widths[i], 50)
			}
		})
	})
}

func sceneExtWrapRowsLineGapScroll(c *Context) RenderCommandArray {
	return singleFrame(c, func() {
		Box(c, Decl{
			Layout: LayoutConfig{
				Sizing:       Sizing{Width: SizingFixed(300), Height: SizingFixed(80)},
				Padding:      PaddingAll(8),
				ChildGap:     8,
				WrapChildren: true,
				WrapLineGap:  22,
			},
			BackgroundColor: RGBA(30, 30, 36, 255),
			Clip:            ClipElementConfig{Horizontal: true, Vertical: true, ChildOffset: Vector2{X: 0, Y: -30}},
		}, func() {
			for i := range 9 {
				extChip(c, i, 80, 30)
			}
		})
	})
}

// These scenes mirror the independent C declarations in oracle/main.c.
// Geometry, command order, and axis flags are checked against C-made goldens.
func sceneExtClipScopesAxes(c *Context) RenderCommandArray {
	c.BeginLayout()
	BoxID(c, "behind", Decl{Layout: clipTestLayout(100, 100)}, nil)
	BoxID(c, "front", Decl{
		Layout: clipTestLayout(100, 100), BackgroundColor: RGBA(200, 80, 80, 255),
		Image: ImageElementConfig{ImageData: 1}, Custom: CustomElementConfig{CustomData: 1},
		Floating: FloatingElementConfig{AttachTo: AttachToRoot, ZIndex: 2, ClipScopes: []ClipScope{
			{ElementID: GetElementID("horizontal"), Horizontal: true},
			{ElementID: GetElementID("vertical"), Vertical: true},
		}},
	}, nil)
	clipTestScope(c, "horizontal", BoundingBox{20, 0, 40, 100}, 10)
	clipTestScope(c, "vertical", BoundingBox{0, 10, 100, 20}, 10)
	return c.EndLayout(0)
}

func sceneExtClipScopesMissing(c *Context) RenderCommandArray {
	var commands RenderCommandArray
	for frame := range 2 {
		c.BeginLayout()
		BoxID(c, "front", Decl{
			Layout: clipTestLayout(100, 100), BackgroundColor: RGBA(200, 80, 80, 255),
			Floating: FloatingElementConfig{AttachTo: AttachToRoot, ClipScopes: []ClipScope{{ElementID: GetElementID("target"), Vertical: true}}},
		}, nil)
		if frame == 0 {
			clipTestScope(c, "target", BoundingBox{0, 0, 100, 30}, 10)
		}
		commands = c.EndLayout(0)
	}
	return commands
}

func sceneExtClipScopesTransition(c *Context) RenderCommandArray {
	var commands RenderCommandArray
	for _, width := range []float32{40, 100} {
		c.BeginLayout()
		BoxID(c, "front", Decl{
			Layout: clipTestLayout(width, 100), BackgroundColor: RGBA(200, 80, 80, 255),
			Floating:   FloatingElementConfig{AttachTo: AttachToRoot, ClipScopes: []ClipScope{{ElementID: GetElementID("front"), Horizontal: true}}},
			Transition: TransitionElementConfig{Handler: keepTransitionRunning, Duration: 1, Properties: TransitionPropertyWidth},
		}, nil)
		commands = c.EndLayout(0)
	}
	return commands
}

func sceneExtClipScopesExit(c *Context) RenderCommandArray {
	var commands RenderCommandArray
	for frame := range 4 {
		c.BeginLayout()
		clipTestScope(c, "original", BoundingBox{0, 0, 30, 100}, 0)
		clipTestScope(c, "unrelated", BoundingBox{0, 0, 100, 100}, 0)
		if frame == 0 {
			BoxID(c, "exiting", Decl{
				Layout: clipTestLayout(100, 100), BackgroundColor: RGBA(200, 80, 80, 255),
				Floating:   FloatingElementConfig{AttachTo: AttachToRoot, ZIndex: 2, ClipScopes: []ClipScope{{ElementID: GetElementID("original"), Horizontal: true}}},
				Transition: clipTestExitConfig(),
			}, nil)
		} else {
			BoxID(c, "new", Decl{
				Layout:   clipTestLayout(100, 100),
				Floating: FloatingElementConfig{AttachTo: AttachToRoot, Offset: Vector2{Y: 200}, ClipScopes: []ClipScope{{ElementID: GetElementID("unrelated"), Vertical: true}}},
			}, nil)
		}
		commands = c.EndLayout(0)
	}
	return commands
}

// Back to front: mirrors oracle/main.c's scene_ext_back_to_front_* scenes.

func sceneExtBackToFrontLayers(c *Context) RenderCommandArray {
	lines := [2]string{"let x = 1", "let y = x + 2"}
	backgrounds := [2]Color{RGBA(50, 50, 60, 255), RGBA(40, 80, 40, 255)}
	return singleFrame(c, func() {
		Box(c, Decl{
			Layout:          LayoutConfig{Sizing: Sizing{Width: SizingFixed(300), Height: SizingFit()}, LayoutDirection: TopToBottom},
			BackgroundColor: RGBA(30, 30, 36, 255),
		}, func() {
			for row := range 2 {
				Box(c, Decl{
					Layout: LayoutConfig{
						Sizing:          Sizing{Width: SizingGrow(0), Height: SizingFixed(20)},
						Padding:         Padding{Left: 4},
						ChildAlignment:  ChildAlignment{Y: AlignYCenter},
						LayoutDirection: BackToFront,
					},
				}, func() {
					Box(c, Decl{Layout: LayoutConfig{Sizing: Sizing{Width: SizingGrow(0), Height: SizingGrow(0)}}, BackgroundColor: backgrounds[row]}, nil)
					Box(c, Decl{Layout: LayoutConfig{Sizing: Sizing{Width: SizingFit(), Height: SizingGrow(0)}}}, func() {
						Box(c, Decl{Layout: LayoutConfig{Sizing: Sizing{Width: SizingFixed(float32(30 + 40*row)), Height: SizingGrow(0)}}}, nil)
						Box(c, Decl{Layout: LayoutConfig{Sizing: Sizing{Width: SizingFixed(50), Height: SizingGrow(0)}}, BackgroundColor: extChipColor(row + 2)}, nil)
					})
					Text(c, lines[row], TextElementConfig{TextColor: RGBA(240, 240, 240, 255), FontSize: 14})
				})
			}
		})
	})
}

func sceneExtBackToFrontFit(c *Context) RenderCommandArray {
	return singleFrame(c, func() {
		Box(c, Decl{
			Layout:          LayoutConfig{Sizing: Sizing{Width: SizingFit(), Height: SizingFit()}, Padding: PaddingAll(10), ChildGap: 10},
			BackgroundColor: RGBA(30, 30, 36, 255),
		}, func() {
			Box(c, Decl{
				Layout: LayoutConfig{
					Sizing:          Sizing{Width: SizingFit(), Height: SizingFit()},
					Padding:         Padding{Left: 8, Right: 12, Top: 4, Bottom: 6},
					ChildGap:        10,
					ChildAlignment:  ChildAlignment{X: AlignXCenter, Y: AlignYCenter},
					LayoutDirection: BackToFront,
					WrapChildren:    true,
					WrapLineGap:     5,
				},
				BackgroundColor: RGBA(60, 60, 80, 255),
				Border:          BorderElementConfig{Color: RGBA(220, 220, 220, 255), Width: BorderWidth{Left: 1, Right: 1, Top: 1, Bottom: 1, BetweenChildren: 2}},
			}, func() {
				extChip(c, 0, 100, 20)
				extChip(c, 1, 40, 60)
				extChip(c, 2, 70, 30)
			})
			Box(c, Decl{Layout: LayoutConfig{Padding: PaddingAll(8), LayoutDirection: BackToFront}, BackgroundColor: RGBA(80, 80, 120, 255)}, nil)
		})
	})
}

func sceneExtBackToFrontOverflow(c *Context) RenderCommandArray {
	alignments := [2]ChildAlignment{{X: AlignXRight, Y: AlignYBottom}, {X: AlignXCenter, Y: AlignYCenter}}
	return singleFrame(c, func() {
		Box(c, Decl{
			Layout:          LayoutConfig{Sizing: Sizing{Width: SizingFixed(400), Height: SizingFixed(200)}, Padding: PaddingAll(60), ChildGap: 80},
			BackgroundColor: RGBA(30, 30, 36, 255),
		}, func() {
			for _, alignment := range alignments {
				Box(c, Decl{
					Layout:          LayoutConfig{Sizing: Sizing{Width: SizingFixed(60), Height: SizingFixed(40)}, ChildAlignment: alignment, LayoutDirection: BackToFront},
					BackgroundColor: RGBA(60, 60, 80, 255),
				}, func() {
					extChip(c, 0, 100, 20)
					extChip(c, 1, 20, 70)
				})
			}
		})
	})
}

func sceneExtBackToFrontSizing(c *Context) RenderCommandArray {
	return singleFrame(c, func() {
		Box(c, Decl{
			Layout: LayoutConfig{
				Sizing:          Sizing{Width: SizingFixed(200), Height: SizingFixed(100)},
				Padding:         PaddingAll(10),
				ChildGap:        10,
				LayoutDirection: BackToFront,
			},
			BackgroundColor: RGBA(30, 30, 36, 255),
		}, func() {
			Box(c, Decl{Layout: LayoutConfig{Sizing: Sizing{Width: SizingGrow(0, 150), Height: SizingGrow(0)}}, BackgroundColor: extChipColor(0)}, nil)
			Box(c, Decl{Layout: LayoutConfig{Sizing: Sizing{Width: SizingPercent(0.5), Height: SizingPercent(0.25)}}, BackgroundColor: extChipColor(1)}, nil)
			extChip(c, 2, 250, 30)
			Box(c, Decl{Layout: LayoutConfig{Padding: PaddingAll(2)}, BackgroundColor: RGBA(200, 200, 80, 255)}, func() {
				Text(c, "a fit box whose words are wider than the stack", TextElementConfig{TextColor: RGBA(20, 20, 20, 255), FontSize: 12})
			})
		})
	})
}

func sceneExtBackToFrontTextWrap(c *Context) RenderCommandArray {
	return singleFrame(c, func() {
		Box(c, Decl{
			Layout:          LayoutConfig{Sizing: Sizing{Width: SizingFixed(120), Height: SizingFit()}, Padding: PaddingAll(4), LayoutDirection: BackToFront},
			BackgroundColor: RGBA(30, 30, 36, 255),
		}, func() {
			Box(c, Decl{Layout: LayoutConfig{Sizing: Sizing{Width: SizingGrow(0), Height: SizingGrow(0)}}, BackgroundColor: extChipColor(0)}, nil)
			Text(c, "the quick brown fox jumps over the lazy dog", TextElementConfig{TextColor: RGBA(240, 240, 240, 255), FontSize: 14})
			extChip(c, 1, 2, 16)
		})
	})
}

func sceneExtBackToFrontClipScroll(c *Context) RenderCommandArray {
	return singleFrame(c, func() {
		Box(c, Decl{
			Layout: LayoutConfig{
				Sizing:          Sizing{Width: SizingFixed(100), Height: SizingFixed(50)},
				Padding:         PaddingAll(5),
				ChildAlignment:  ChildAlignment{X: AlignXRight, Y: AlignYTop},
				LayoutDirection: BackToFront,
			},
			BackgroundColor: RGBA(30, 30, 36, 255),
			Clip:            ClipElementConfig{Horizontal: true, Vertical: true, ChildOffset: Vector2{X: -20, Y: -10}},
		}, func() {
			Box(c, Decl{Layout: LayoutConfig{Sizing: Sizing{Width: SizingGrow(0), Height: SizingGrow(0)}}, BackgroundColor: extChipColor(0)}, nil)
			extChip(c, 1, 150, 80)
			extChip(c, 2, 30, 20)
		})
	})
}

// extDeclareBackToFrontExit mirrors oracle/main.c::ext_declare_back_to_front_exit.
func extDeclareBackToFrontExit(c *Context, withB bool) {
	layer := func(id string, i int, w, h float32, transition *TransitionElementConfig) {
		decl := Decl{
			Layout:          LayoutConfig{Sizing: Sizing{Width: SizingFixed(w), Height: SizingFixed(h)}},
			BackgroundColor: extChipColor(i),
		}
		if transition != nil {
			decl.Transition = *transition
		}
		BoxID(c, id, decl, nil)
	}
	transition := goldenTransitionConfig()
	c.BeginLayout()
	BoxID(c, "BackToFrontExitStack", Decl{
		Layout: LayoutConfig{
			Sizing:          Sizing{Width: SizingFixed(200), Height: SizingFixed(100)},
			Padding:         PaddingAll(10),
			ChildAlignment:  ChildAlignment{X: AlignXCenter, Y: AlignYCenter},
			LayoutDirection: BackToFront,
		},
		BackgroundColor: RGBA(30, 30, 36, 255),
	}, func() {
		layer("BackToFrontExitA", 0, 120, 60, nil)
		if withB {
			layer("BackToFrontExitB", 1, 80, 40, &transition)
		}
		layer("BackToFrontExitC", 2, 40, 20, nil)
	})
}

func sceneExtBackToFrontExitTransition(c *Context) RenderCommandArray {
	extDeclareBackToFrontExit(c, true)
	c.EndLayout(oracleTransitionDelta)
	extDeclareBackToFrontExit(c, false)
	c.EndLayout(oracleTransitionDelta)
	extDeclareBackToFrontExit(c, false)
	return c.EndLayout(oracleTransitionDelta)
}

func opacitySize(w, h float32) Sizing {
	return Sizing{Width: SizingFixed(w), Height: SizingFixed(h)}
}

func opacityText(c *Context, text string) {
	Text(c, text, TextElementConfig{TextColor: RGBA(240, 240, 240, 255), FontSize: 16})
}

func sceneExtOpacityGroup(c *Context) RenderCommandArray {
	plain := func(id string, opacity OpacityElementConfig) {
		BoxID(c, id, Decl{Layout: LayoutConfig{Sizing: opacitySize(40, 40)}, BackgroundColor: extChipColor(2), Opacity: opacity}, nil)
	}
	return singleFrame(c, func() {
		BoxID(c, "row", Decl{Layout: LayoutConfig{ChildGap: 8}}, func() {
			extChip(c, 0, 40, 40)
			BoxID(c, "group", Decl{
				Layout:          LayoutConfig{Sizing: opacitySize(200, 100), Padding: PaddingAll(8), ChildGap: 8},
				BackgroundColor: RGBA(30, 30, 36, 255), OverlayColor: RGBA(0, 0, 255, 80), CornerRadius: UniformCornerRadius(6),
				Clip:    ClipElementConfig{Horizontal: true, Vertical: true},
				Border:  BorderElementConfig{Color: RGBA(240, 200, 80, 255), Width: BorderWidth{Left: 1, Right: 1, Top: 1, Bottom: 1, BetweenChildren: 2}},
				Opacity: Opacity(0.5),
			}, func() {
				extChip(c, 1, 40, 40)
				opacityText(c, "faded")
			})
			BoxID(c, "picture", Decl{
				Layout: LayoutConfig{Sizing: opacitySize(40, 40)},
				Image:  ImageElementConfig{ImageData: &fakeImageData}, Custom: CustomElementConfig{CustomData: &fakeImageData},
				Opacity: Opacity(0.25),
			}, nil)
			plain("full", Opacity(1))
			plain("over", Opacity(1.5))
			plain("unset", OpacityElementConfig{value: 0.25})
		})
	})
}

func sceneExtOpacityNested(c *Context) RenderCommandArray {
	return singleFrame(c, func() {
		BoxID(c, "outer", Decl{Layout: LayoutConfig{Padding: PaddingAll(10), ChildGap: 10}, BackgroundColor: RGBA(30, 30, 36, 255), Opacity: Opacity(0.8)}, func() {
			BoxID(c, "inner", Decl{Layout: LayoutConfig{Padding: PaddingAll(5)}, BackgroundColor: RGBA(50, 50, 60, 255), Opacity: Opacity(0.5)}, func() {
				extChip(c, 0, 40, 40)
			})
			BoxID(c, "hidden", Decl{
				Layout: LayoutConfig{Padding: PaddingAll(5), ChildGap: 5}, BackgroundColor: RGBA(50, 50, 60, 255),
				Clip:    ClipElementConfig{Vertical: true},
				Border:  BorderElementConfig{Color: RGBA(240, 200, 80, 255), Width: BorderAll(1)},
				Opacity: Opacity(0),
			}, func() {
				extChip(c, 1, 40, 40)
				opacityText(c, "unseen")
				BoxID(c, "group-in-hidden", Decl{Layout: LayoutConfig{Sizing: opacitySize(20, 20)}, BackgroundColor: extChipColor(2), Opacity: Opacity(0.5)}, nil)
			})
			BoxID(c, "negative", Decl{Layout: LayoutConfig{Sizing: opacitySize(40, 40)}, BackgroundColor: extChipColor(2), Opacity: Opacity(-1)}, nil)
			extChip(c, 2, 40, 40)
		})
	})
}

// opacityFloat mirrors oracle/main.c::opacity_float.
func opacityFloat(c *Context, id string, chip int, size float32, floating FloatingElementConfig, opacity OpacityElementConfig) {
	BoxID(c, id, Decl{Layout: LayoutConfig{Sizing: opacitySize(size, size)}, BackgroundColor: extChipColor(chip), Floating: floating, Opacity: opacity}, nil)
}

func sceneExtOpacityFloating(c *Context) RenderCommandArray {
	var unset OpacityElementConfig
	return singleFrame(c, func() {
		BoxID(c, "viewport", Decl{Layout: LayoutConfig{Sizing: opacitySize(300, 100), ChildGap: 10}, Clip: ClipElementConfig{Horizontal: true, Vertical: true}}, func() {
			BoxID(c, "group", Decl{Layout: LayoutConfig{Sizing: opacitySize(100, 60)}, BackgroundColor: RGBA(30, 30, 36, 255), Opacity: Opacity(0.5)}, func() {
				extChip(c, 0, 20, 20)
				opacityFloat(c, "float", 1, 30, FloatingElementConfig{Offset: Vector2{X: 10, Y: 10}, AttachTo: AttachToParent}, unset)
				opacityFloat(c, "float-under", 0, 30, FloatingElementConfig{Offset: Vector2{X: 10, Y: 50}, ZIndex: -1, AttachTo: AttachToParent}, unset)
				BoxID(c, "float-group", Decl{
					Layout: LayoutConfig{Sizing: opacitySize(30, 30)}, BackgroundColor: extChipColor(2),
					Floating: FloatingElementConfig{Offset: Vector2{X: 50, Y: 10}, ZIndex: 1, AttachTo: AttachToParent, ClipTo: ClipToAttachedParent},
					Opacity:  Opacity(0.25),
				}, func() {
					opacityFloat(c, "float-nested", 0, 10, FloatingElementConfig{Offset: Vector2{X: 5, Y: 5}, ZIndex: 2, AttachTo: AttachToParent}, unset)
				})
				opacityFloat(c, "float-hidden", 0, 30, FloatingElementConfig{Offset: Vector2{X: 90, Y: 10}, ZIndex: 3, AttachTo: AttachToParent, ClipTo: ClipToAttachedParent}, Opacity(0))
				opacityFloat(c, "float-root", 1, 30, FloatingElementConfig{Offset: Vector2{X: 200, Y: 200}, ZIndex: 4, AttachTo: AttachToRoot}, unset)
				opacityFloat(c, "float-elsewhere", 2, 30, FloatingElementConfig{Offset: Vector2{Y: 300}, ParentID: GetElementID("viewport").ID, ZIndex: 5, AttachTo: AttachToElementWithID}, unset)
				// Groups and floats without an id, or with an indexed one,
				// record where they are declared the same way.
				Box(c, Decl{Layout: LayoutConfig{Sizing: opacitySize(10, 10)}, Opacity: Opacity(0.5)}, func() {
					opacityFloat(c, "float-in-auto", 0, 10, FloatingElementConfig{Offset: Vector2{X: 150, Y: 10}, ZIndex: 8, AttachTo: AttachToRoot}, unset)
				})
				Box(c, Decl{Layout: LayoutConfig{Sizing: opacitySize(10, 10)}, BackgroundColor: extChipColor(1), Floating: FloatingElementConfig{Offset: Vector2{X: 170, Y: 10}, ZIndex: 9, AttachTo: AttachToRoot}}, nil)
				BoxIDOffset(c, "indexed", 1, Decl{Layout: LayoutConfig{Sizing: opacitySize(10, 10)}, Opacity: Opacity(0.5)}, func() {
					BoxIDOffset(c, "float-indexed", 1, Decl{Layout: LayoutConfig{Sizing: opacitySize(10, 10)}, BackgroundColor: extChipColor(2), Floating: FloatingElementConfig{Offset: Vector2{X: 190, Y: 10}, ZIndex: 10, AttachTo: AttachToRoot}}, nil)
				})
			})
			BoxID(c, "hidden", Decl{Layout: LayoutConfig{Sizing: opacitySize(100, 60)}, BackgroundColor: RGBA(30, 30, 36, 255), Opacity: Opacity(0)}, func() {
				opacityFloat(c, "float-of-hidden", 1, 30, FloatingElementConfig{Offset: Vector2{X: 10, Y: 10}, ZIndex: 6, AttachTo: AttachToParent}, unset)
			})
			opacityFloat(c, "float-plain", 2, 30, FloatingElementConfig{Offset: Vector2{X: 250, Y: 10}, ZIndex: 7, AttachTo: AttachToParent}, unset)
		})
	})
}

func sceneExtOpacityOffscreen(c *Context) RenderCommandArray {
	shifted := ClipElementConfig{Vertical: true, ChildOffset: Vector2{X: -2000}}
	root := func(x, y float32, z int16) FloatingElementConfig {
		return FloatingElementConfig{Offset: Vector2{X: x, Y: y}, ZIndex: z, AttachTo: AttachToRoot}
	}
	return singleFrame(c, func() {
		BoxID(c, "above", Decl{
			Layout: LayoutConfig{Sizing: opacitySize(100, 30)}, BackgroundColor: RGBA(30, 30, 36, 255),
			Floating: root(0, -50, 0), Opacity: Opacity(0.5),
		}, func() {
			extChip(c, 0, 100, 100)
		})
		BoxID(c, "clipping", Decl{Layout: LayoutConfig{Sizing: opacitySize(100, 30)}, Floating: root(2000, 100, 1), Clip: shifted, Opacity: Opacity(0.5)}, func() {
			extChip(c, 1, 100, 20)
		})
		BoxID(c, "clip-outside", Decl{Layout: LayoutConfig{Sizing: opacitySize(100, 30)}, Floating: root(2000, 200, 2), Clip: ClipElementConfig{Vertical: true}}, func() {
			BoxID(c, "group-inside", Decl{Layout: LayoutConfig{Sizing: opacitySize(100, 30)}, Clip: shifted, Opacity: Opacity(0.5)}, func() {
				extChip(c, 2, 100, 20)
			})
		})
		BoxID(c, "group-outside", Decl{Layout: LayoutConfig{Sizing: opacitySize(100, 30)}, Floating: root(2000, 300, 3), Opacity: Opacity(0.5)}, func() {
			BoxID(c, "clip-inside", Decl{Layout: LayoutConfig{Sizing: opacitySize(100, 30)}, Clip: shifted}, func() {
				extChip(c, 0, 100, 20)
			})
		})
		BoxID(c, "gone", Decl{
			Layout: LayoutConfig{Sizing: opacitySize(100, 30)}, BackgroundColor: RGBA(30, 30, 36, 255),
			Floating: root(3000, 0, 4), Opacity: Opacity(0.5),
		}, func() {
			extChip(c, 1, 20, 20)
		})
	})
}

// opacityLerp mirrors oracle/main.c::opacity_lerp.
func opacityLerp(args TransitionCallbackArguments) bool {
	t := float32(1)
	if args.Duration > 0 {
		t = args.ElapsedTime / args.Duration
	}
	if t >= 1 {
		t = 1
	}
	if args.Properties&TransitionPropertyOpacity != 0 {
		args.Current.Opacity = args.Initial.Opacity + (args.Target.Opacity-args.Initial.Opacity)*t
	}
	return t >= 1
}

func opacityZero(state TransitionData, _ TransitionProperty) TransitionData {
	state.Opacity = 0
	return state
}

// opacityTransitionFrame mirrors oracle/main.c::opacity_transition_frame.
func opacityTransitionFrame(c *Context, steady float32, entering, leaving bool) {
	transition := TransitionElementConfig{
		Handler: opacityLerp, Duration: 1, Properties: TransitionPropertyOpacity,
		Enter: TransitionEnterConfig{SetInitialState: opacityZero}, Exit: TransitionExitConfig{SetFinalState: opacityZero},
	}
	var unset OpacityElementConfig
	c.BeginLayout()
	BoxID(c, "panel", Decl{Layout: LayoutConfig{ChildGap: 8}}, func() {
		BoxID(c, "steady", Decl{Layout: LayoutConfig{Sizing: opacitySize(40, 40)}, BackgroundColor: extChipColor(0), Transition: transition, Opacity: Opacity(steady)}, func() {
			opacityFloat(c, "steady-float", 1, 10, FloatingElementConfig{Offset: Vector2{Y: 100}, AttachTo: AttachToParent}, unset)
			if leaving {
				BoxID(c, "leaving-float", Decl{
					Layout: LayoutConfig{Sizing: opacitySize(10, 10)}, BackgroundColor: extChipColor(0),
					Floating: FloatingElementConfig{Offset: Vector2{Y: 140}, AttachTo: AttachToParent}, Transition: transition,
				}, nil)
			}
		})
		if entering {
			BoxID(c, "entering", Decl{Layout: LayoutConfig{Sizing: opacitySize(40, 40)}, BackgroundColor: extChipColor(1), Transition: transition}, func() {
				opacityFloat(c, "entering-float", 2, 10, FloatingElementConfig{Offset: Vector2{Y: 120}, AttachTo: AttachToParent}, unset)
			})
		}
		if leaving {
			BoxID(c, "leaving", Decl{Layout: LayoutConfig{Padding: PaddingAll(4)}, BackgroundColor: RGBA(30, 30, 36, 255), Transition: transition}, func() {
				extChip(c, 2, 20, 20)
			})
		}
	})
}

func sceneExtOpacityTransition(c *Context) RenderCommandArray {
	opacityTransitionFrame(c, 0.8, false, true)
	c.EndLayout(oracleTransitionDelta)
	opacityTransitionFrame(c, 0.4, false, false)
	c.EndLayout(oracleTransitionDelta)
	opacityTransitionFrame(c, 0.4, false, false)
	return c.EndLayout(oracleTransitionDelta)
}

func sceneExtOpacityEnterHidden(c *Context) RenderCommandArray {
	opacityTransitionFrame(c, 0.8, false, true)
	c.EndLayout(oracleTransitionDelta)
	opacityTransitionFrame(c, 0.8, true, false)
	return c.EndLayout(oracleTransitionDelta)
}

// opacityAddedFrame mirrors oracle/main.c::opacity_added_frame.
func opacityAddedFrame(c *Context, withTransition bool) {
	var transition TransitionElementConfig
	if withTransition {
		transition = TransitionElementConfig{Handler: opacityLerp, Duration: 1, Properties: TransitionPropertyOpacity}
	}
	element := func(id string, chip int, opacity OpacityElementConfig) {
		BoxID(c, id, Decl{Layout: LayoutConfig{Sizing: opacitySize(40, 40)}, BackgroundColor: extChipColor(chip), Transition: transition, Opacity: opacity}, nil)
	}
	c.BeginLayout()
	BoxID(c, "row", Decl{Layout: LayoutConfig{ChildGap: 8}}, func() {
		element("faded", 0, Opacity(0.5))
		element("opaque", 1, OpacityElementConfig{})
		element("unseen", 2, Opacity(0))
	})
}

func sceneExtOpacityTransitionAdded(c *Context) RenderCommandArray {
	opacityAddedFrame(c, false)
	c.EndLayout(oracleTransitionDelta)
	opacityAddedFrame(c, true)
	return c.EndLayout(oracleTransitionDelta)
}

// opacityBackgroundLerp mirrors oracle/main.c::opacity_background_lerp.
func opacityBackgroundLerp(args TransitionCallbackArguments) bool {
	backgroundLerp(args)
	return opacityLerp(args)
}

// opacityRunningFrame mirrors oracle/main.c::opacity_running_frame.
func opacityRunningFrame(c *Context, withTransition bool, opacity float32) {
	var transition TransitionElementConfig
	if withTransition {
		transition = TransitionElementConfig{
			Handler: opacityBackgroundLerp, Duration: 1,
			Properties: TransitionPropertyOpacity | TransitionPropertyBackgroundColor,
		}
	}
	c.BeginLayout()
	BoxID(c, "faded", Decl{Layout: LayoutConfig{Sizing: opacitySize(40, 40)}, BackgroundColor: extChipColor(0), Transition: transition, Opacity: Opacity(opacity)}, func() {
		extChip(c, 1, 20, 20)
	})
}

func sceneExtOpacityTransitionWhileRunning(c *Context) RenderCommandArray {
	opacityRunningFrame(c, false, 0.5)
	c.EndLayout(oracleTransitionDelta)
	opacityRunningFrame(c, true, 0.5)
	c.EndLayout(oracleTransitionDelta)
	opacityRunningFrame(c, true, 0.4)
	return c.EndLayout(oracleTransitionDelta)
}

// opacityEaseFrame mirrors oracle/main.c::opacity_ease_frame.
func opacityEaseFrame(c *Context, opacity float32) {
	c.BeginLayout()
	BoxID(c, "eased", Decl{
		Layout: LayoutConfig{Sizing: opacitySize(40, 40)}, BackgroundColor: extChipColor(0),
		Transition: TransitionElementConfig{Handler: EaseOut, Duration: 0.3, Properties: TransitionPropertyOpacity},
		Opacity:    Opacity(opacity),
	}, nil)
}

func sceneExtOpacityEaseOut(c *Context) RenderCommandArray {
	opacityEaseFrame(c, 0.3)
	c.EndLayout(oracleTransitionDelta)
	opacityEaseFrame(c, 0.7)
	c.EndLayout(oracleTransitionDelta)
	opacityEaseFrame(c, 0.7)
	c.EndLayout(oracleTransitionDelta)
	opacityEaseFrame(c, 0.69)
	return c.EndLayout(oracleTransitionDelta)
}

// opacityLeave mirrors oracle/main.c::opacity_leave.
func opacityLeave() TransitionElementConfig {
	return TransitionElementConfig{
		Handler: opacityLerp, Duration: 1, Properties: TransitionPropertyOpacity,
		Exit: TransitionExitConfig{SetFinalState: opacityZero, Trigger: TransitionExitTriggerWhenParentExits},
	}
}

// opacityLeavingFloat mirrors oracle/main.c::opacity_leaving_float.
func opacityLeavingFloat(c *Context, id string, y float32) {
	BoxID(c, id, Decl{
		Layout: LayoutConfig{Sizing: opacitySize(10, 10)}, BackgroundColor: extChipColor(0),
		Floating: FloatingElementConfig{Offset: Vector2{Y: y}, AttachTo: AttachToParent}, Transition: opacityLeave(),
	}, nil)
}

// opacityExitFloatingFrame mirrors oracle/main.c::opacity_exit_floating_frame.
func opacityExitFloatingFrame(c *Context, declared bool) {
	c.BeginLayout()
	if declared {
		BoxID(c, "fading", Decl{Layout: LayoutConfig{Sizing: opacitySize(40, 40)}, BackgroundColor: extChipColor(1), Transition: opacityLeave()}, func() {
			opacityLeavingFloat(c, "follows", 0)
		})
		BoxID(c, "dim", Decl{Layout: LayoutConfig{Sizing: opacitySize(40, 40)}, BackgroundColor: extChipColor(2), Opacity: Opacity(0.5)}, func() {
			opacityLeavingFloat(c, "kept", 0)
		})
		return
	}
	for i := range 4 {
		BoxIDOffset(c, "decoy", uint32(i), Decl{Layout: LayoutConfig{Sizing: opacitySize(5, 5)}, Opacity: Opacity(0.25)}, nil)
	}
}

func sceneExtOpacityExitFloating(c *Context) RenderCommandArray {
	opacityExitFloatingFrame(c, true)
	c.EndLayout(oracleTransitionDelta)
	opacityExitFloatingFrame(c, false)
	c.EndLayout(oracleTransitionDelta)
	opacityExitFloatingFrame(c, false)
	return c.EndLayout(oracleTransitionDelta)
}

func opacityFaint(state TransitionData, _ TransitionProperty) TransitionData {
	state.Opacity = 0.4
	return state
}

// opacityExitOrphanFrame mirrors oracle/main.c::opacity_exit_orphan_frame.
func opacityExitOrphanFrame(c *Context, frame int) {
	brief := TransitionElementConfig{
		Handler: opacityLerp, Duration: 0.15, Properties: TransitionPropertyOpacity,
		Exit: TransitionExitConfig{SetFinalState: opacityFaint},
	}
	idle := TransitionElementConfig{Handler: opacityLerp, Duration: 1, Properties: TransitionPropertyOpacity}
	c.BeginLayout()
	BoxID(c, "row", Decl{Layout: LayoutConfig{ChildGap: 8}}, func() {
		if frame == 0 {
			BoxID(c, "brief", Decl{Layout: LayoutConfig{Sizing: opacitySize(40, 40)}, BackgroundColor: extChipColor(0), Transition: brief, Opacity: Opacity(0.8)}, func() {
				opacityLeavingFloat(c, "outlives", 60)
			})
			BoxID(c, "parent", Decl{Layout: LayoutConfig{Padding: PaddingAll(4)}, BackgroundColor: extChipColor(1), Opacity: Opacity(0.5)}, func() {
				BoxID(c, "child", Decl{Layout: LayoutConfig{Sizing: opacitySize(20, 20)}, BackgroundColor: extChipColor(0), Transition: opacityLeave()}, nil)
			})
			BoxID(c, "holder", Decl{Layout: LayoutConfig{Sizing: opacitySize(30, 30)}, BackgroundColor: extChipColor(2), Opacity: Opacity(0.5)}, func() {
				opacityLeavingFloat(c, "carried", 60)
			})
		}
		if frame < 3 {
			BoxID(c, "late", Decl{Layout: LayoutConfig{Padding: PaddingAll(4)}, BackgroundColor: extChipColor(1), Opacity: Opacity(0.6)}, func() {
				if frame == 0 {
					BoxID(c, "leaver", Decl{Layout: LayoutConfig{Sizing: opacitySize(20, 20)}, BackgroundColor: extChipColor(2), Transition: opacityLeave()}, nil)
				}
			})
		}
		if frame > 0 {
			BoxID(c, "other", Decl{Layout: LayoutConfig{Padding: PaddingAll(4)}, BackgroundColor: extChipColor(1)}, func() {
				BoxID(c, "holder", Decl{Layout: LayoutConfig{Sizing: opacitySize(30, 30)}, BackgroundColor: extChipColor(2), Transition: idle, Opacity: Opacity(0.25)}, nil)
			})
		}
	})
}

func sceneExtOpacityExitOrphan(c *Context) RenderCommandArray {
	for frame := range 4 {
		opacityExitOrphanFrame(c, frame)
		c.EndLayout(oracleTransitionDelta)
	}
	opacityExitOrphanFrame(c, 4)
	return c.EndLayout(oracleTransitionDelta)
}
