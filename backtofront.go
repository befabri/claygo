package claygo

// BackToFront layout is a claygo extension. Its C reference is
// oracle/patches/back-to-front.h; changing a rule here means changing that
// header too, or the ext_ goldens diverge. Sizing needs no hook: with no
// layout axis, it takes its non-layout-axis branch on both axes.

// closeBackToFront sets the fit size and minimum of a closing BackToFront
// element and moves its children into layoutElementChildren, as closeElement's
// direction branches do. Mirrors Clay__BackToFrontCloseElement.
func (c *Context) closeBackToFront(openLE *LayoutElement, childCount int32) {
	layoutCfg := &openLE.Config.Layout
	leftRightPadding := float32(layoutCfg.Padding.Left) + float32(layoutCfg.Padding.Right)
	topBottomPadding := float32(layoutCfg.Padding.Top) + float32(layoutCfg.Padding.Bottom)
	openLE.Dimensions = Dimensions{Width: leftRightPadding, Height: topBottomPadding}
	openLE.MinDimensions = openLE.Dimensions
	for i := range childCount {
		childIdx := c.layoutElementChildrenBuffer.GetValue(c.layoutElementChildrenBuffer.Length - childCount + i)
		child := c.layoutElements.Get(childIdx)
		openLE.Dimensions.Width = max(openLE.Dimensions.Width, child.Dimensions.Width+leftRightPadding)
		openLE.Dimensions.Height = max(openLE.Dimensions.Height, child.Dimensions.Height+topBottomPadding)
		if !openLE.Config.Clip.Horizontal {
			openLE.MinDimensions.Width = max(openLE.MinDimensions.Width, child.MinDimensions.Width+leftRightPadding)
		}
		if !openLE.Config.Clip.Vertical {
			openLE.MinDimensions.Height = max(openLE.MinDimensions.Height, child.MinDimensions.Height+topBottomPadding)
		}
		c.layoutElementChildren.Add(childIdx)
	}
}

// propagateBackToFrontHeight grows cur to its tallest child plus padding once
// text has wrapped, as propagateTextHeights does for LeftToRight. Mirrors
// Clay__BackToFrontPropagateHeight.
func (c *Context) propagateBackToFrontHeight(cur *LayoutElement) {
	layoutCfg := &cur.Config.Layout
	for j := range cur.Children.Length {
		child := c.layoutElements.Get(cur.Children.Data[j])
		childHWithPad := max(child.Dimensions.Height+float32(layoutCfg.Padding.Top)+float32(layoutCfg.Padding.Bottom), cur.Dimensions.Height)
		cur.Dimensions.Height = clampFloat32(childHWithPad, layoutCfg.Sizing.Height.MinMax.Min, layoutCfg.Sizing.Height.MinMax.Max)
	}
}

// positionBackToFrontChildren aligns every child of cur on both axes within
// its content box, records a scrolling cur's content size, and pushes the
// children onto dfs in reverse so they pop in declaration order; it returns
// the grown slices. Leading space is not clamped at zero as it is along a
// layout axis, so an oversized child overflows both edges when centered.
// Mirrors Clay__BackToFrontPositionChildren.
func (c *Context) positionBackToFrontChildren(cur *LayoutElement, bbox BoundingBox, scrollOffset Vector2,
	scrollData *scrollContainerDataInternal, dfs []layoutTreeNode, visited []bool) ([]layoutTreeNode, []bool) {
	layoutCfg := &cur.Config.Layout
	if scrollData != nil {
		var contentSize Dimensions
		for i := range cur.Children.Length {
			child := c.layoutElements.Get(cur.Children.Data[i])
			if child.Exiting {
				continue
			}
			contentSize.Width = max(contentSize.Width, child.Dimensions.Width)
			contentSize.Height = max(contentSize.Height, child.Dimensions.Height)
		}
		scrollData.ContentSize = Dimensions{
			Width:  contentSize.Width + (float32(layoutCfg.Padding.Left) + float32(layoutCfg.Padding.Right)),
			Height: contentSize.Height + (float32(layoutCfg.Padding.Top) + float32(layoutCfg.Padding.Bottom)),
		}
	}
	childCount := int(cur.Children.Length)
	startIdx := len(dfs)
	for range childCount {
		dfs = append(dfs, layoutTreeNode{})
		visited = append(visited, false)
	}
	for i := range childCount {
		child := c.layoutElements.Get(cur.Children.Data[i])
		offset := Vector2{X: float32(layoutCfg.Padding.Left), Y: float32(layoutCfg.Padding.Top)}
		whiteSpaceX := cur.Dimensions.Width - (float32(layoutCfg.Padding.Left) + float32(layoutCfg.Padding.Right)) - child.Dimensions.Width
		switch layoutCfg.ChildAlignment.X {
		case AlignXCenter:
			offset.X += whiteSpaceX / 2
		case AlignXRight:
			offset.X += whiteSpaceX
		}
		whiteSpaceY := cur.Dimensions.Height - (float32(layoutCfg.Padding.Top) + float32(layoutCfg.Padding.Bottom)) - child.Dimensions.Height
		switch layoutCfg.ChildAlignment.Y {
		case AlignYCenter:
			offset.Y += whiteSpaceY / 2
		case AlignYBottom:
			offset.Y += whiteSpaceY
		}
		newNodeIdx := startIdx + childCount - 1 - i
		dfs[newNodeIdx] = layoutTreeNode{
			element:  child,
			position: Vector2{X: bbox.X + offset.X + scrollOffset.X, Y: bbox.Y + offset.Y + scrollOffset.Y},
			nextChildOffset: Vector2{
				X: float32(child.Config.Layout.Padding.Left),
				Y: float32(child.Config.Layout.Padding.Top),
			},
		}
		visited[newNodeIdx] = false
	}
	return dfs, visited
}
