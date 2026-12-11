package claygo

// Group opacity is a claygo extension. Its C reference is
// oracle/patches/opacity.h; changing a rule here means changing that header
// too, or the ext_ goldens diverge. The rules are in docs/opacity-spec.md.

// OpacityElementConfig draws an element and its descendants as one layer
// composited at an opacity, as CSS opacity does. The zero value is opaque;
// Opacity builds every other value.
//
// claygo extension; upstream Clay has no group opacity.
type OpacityElementConfig struct {
	value   float32
	enabled bool
}

// Opacity returns the config for a group at value: 1 and above is opaque,
// the same as leaving the field unset, and 0 and below draws nothing.
// claygo extension; upstream Clay has no group opacity.
func Opacity(value float32) OpacityElementConfig {
	return OpacityElementConfig{value: value, enabled: true}
}

// Value returns the opacity the config was built with, and false for the
// zero value, which has none.
func (o OpacityElementConfig) Value() (value float32, set bool) {
	return o.value, o.enabled
}

// OpacityRenderData is the payload for RenderCommandTypeOpacityStart/End.
// Opacity is strictly between 0 and 1. claygo extension; upstream Clay has
// no group opacity.
type OpacityRenderData struct {
	Opacity float32
}

// opacityGroup is what a DFS node holds about its element's group.
type opacityGroup uint8

const (
	opacityNone opacityGroup = iota
	// opacityPending is a culled group, to open when a descendant is drawn.
	opacityPending
	// opacityOpen means the start was emitted and the end is owed.
	opacityOpen
	// opacityHidden means nothing is drawn until the walk leaves the node.
	opacityHidden
)

// opacityOf returns the opacity element declares: 1 when it is not a group,
// otherwise its value clamped to [0, 1]. NaN counts as 1. Mirrors
// Clay__OpacityOf.
func opacityOf(element *LayoutElement) float32 {
	if element.IsTextElement || !element.Config.Opacity.enabled || !(element.Config.Opacity.value < 1) {
		return 1
	}
	return max(element.Config.Opacity.value, 0)
}

// opacityRecordParent notes the element a newly opened one is declared in.
// Floating elements leave their parent's children, so this is the only way
// back up from one. It has inherited nothing yet, which is what it falls
// back on if that element cannot be found. Mirrors Clay__OpacityRecordParent.
func (c *Context) opacityRecordParent(element *LayoutElement) {
	element.opacityInherited = 1
	depth := c.openLayoutElementStack.Length
	if depth < 2 {
		return
	}
	element.opacityParentID = c.layoutElements.Get(c.openLayoutElementStack.GetValue(depth - 2)).ID
}

// opacityInitTransition starts a transition record at the opacity its
// element declares, so giving a transition to an element already on screen
// moves nothing. Mirrors Clay__OpacityInitTransition.
func opacityInitTransition(data *transitionDataInternal, element *LayoutElement) {
	opacity := opacityOf(element)
	data.InitialState.Opacity = opacity
	data.CurrentState.Opacity = opacity
	data.TargetState.Opacity = opacity
}

// opacityInherited returns the product of the opacities of the elements a
// tree root is declared in, nearest first. Each link is the element that has
// the declaring parent's id in this frame. An exit clone can outlive the
// element it was declared in: the chain then ends with what the clone
// inherited last. Mirrors Clay__OpacityInherited.
func (c *Context) opacityInherited(element *LayoutElement) float32 {
	opacity := float32(1)
	for remaining := c.layoutElements.Capacity; element.opacityParentID != 0 && remaining > 0; remaining-- {
		item := c.clipElement(element.opacityParentID)
		if item == nil {
			return opacity * element.opacityInherited
		}
		element = item.LayoutElement
		opacity *= opacityOf(element)
	}
	return opacity
}

// opacityGroupOf returns the opacity element's group is drawn at. The root
// of the tree being walked carries what it inherits as well. Mirrors
// Clay__OpacityGroup.
func (c *Context) opacityGroupOf(element *LayoutElement) float32 {
	if element == c.opacityRoot {
		return c.opacityRootValue
	}
	return opacityOf(element)
}

// opacityGenerates mirrors Clay__OpacityGenerates; the Go pass always
// generates commands outside a hidden subtree.
func (c *Context) opacityGenerates() bool {
	return c.opacityHiddenDepth == 0
}

func (c *Context) opacityBeginLayout() {
	c.opacityHiddenDepth = 0
	c.opacityPendingCount = 0
	c.opacityRoot = nil
}

// opacityBeginRoot runs before a tree root is walked and reports whether the
// commands around it are generated. The scissors a floating root inherits
// are emitted before the walk reaches the root, so a hidden root has to be
// known here. Mirrors Clay__OpacityBeginRoot.
func (c *Context) opacityBeginRoot(root *LayoutElement) bool {
	c.opacityRoot = root
	c.opacityRootValue = opacityOf(root) * c.opacityInherited(root)
	return c.opacityRootValue > 0
}

func (c *Context) opacityEmit(element *LayoutElement, box BoundingBox, z int16, commandType RenderCommandType) {
	c.emitCommand(RenderCommand{
		BoundingBox: box,
		RenderData:  RenderData{Opacity: OpacityRenderData{Opacity: c.opacityGroupOf(element)}},
		UserData:    element.Config.UserData,
		ID:          element.ID,
		ZIndex:      z,
		CommandType: commandType,
	})
}

func (c *Context) opacityOpen(node *layoutTreeNode, box BoundingBox, z int16) {
	c.opacityEmit(node.element, box, z, RenderCommandTypeOpacityStart)
	node.opacityGroup = opacityOpen
}

// opacityEnter runs on the way down, before anything is emitted for node,
// and reports whether commands are generated from here on. A hidden element
// stops them for its subtree; a culled group waits for a descendant that is
// drawn. Mirrors Clay__OpacityEnter.
func (c *Context) opacityEnter(node *layoutTreeNode, box BoundingBox) bool {
	opacity := c.opacityGroupOf(node.element)
	if opacity <= 0 {
		node.opacityGroup = opacityHidden
		c.opacityHiddenDepth++
	} else if opacity < 1 && c.elementIsOffscreen(box) {
		node.opacityGroup = opacityPending
		c.opacityPendingCount++
	}
	return c.opacityGenerates()
}

// opacityFlushPending opens the groups still pending among ancestors,
// outermost first. Owned clips pending on the same path open in the same
// walk, as flushPendingOwnedClips opens them, so each element's scissor
// stays inside its own group and outside the groups of its descendants.
// Mirrors Clay__OpacityFlushPending.
func (c *Context) opacityFlushPending(ancestors []layoutTreeNode, z int16) {
	for i := range ancestors {
		node := &ancestors[i]
		if node.opacityGroup == opacityPending {
			var box BoundingBox
			if item := c.getHashMapItem(node.element.ID); item != nil {
				box = item.BoundingBox
			}
			c.opacityOpen(node, box, z)
		}
		if node.clipPending {
			node.clipPending = false
			box, _ := c.clipBounds(node.element.ID)
			c.beginOwnedClip(node.element, box, z)
		}
	}
	c.opacityPendingCount = 0
}

// opacityBegin opens the group of an on-screen element, ahead of its own
// commands. Mirrors Clay__OpacityBegin.
func (c *Context) opacityBegin(node *layoutTreeNode, box BoundingBox, z int16) {
	if node.opacityGroup == opacityNone && c.opacityGroupOf(node.element) < 1 {
		c.opacityOpen(node, box, z)
	}
}

// opacityLeave runs on the way up, after node's last command. Mirrors
// Clay__OpacityLeave.
func (c *Context) opacityLeave(node *layoutTreeNode, box BoundingBox, z int16) {
	switch node.opacityGroup {
	case opacityOpen:
		c.opacityEmit(node.element, box, z, RenderCommandTypeOpacityEnd)
	case opacityPending:
		c.opacityPendingCount--
	case opacityHidden:
		c.opacityHiddenDepth--
	}
}
