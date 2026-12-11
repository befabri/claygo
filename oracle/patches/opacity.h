// claygo extension: opacity (Clay_ElementDeclaration .opacity).
//
// Not part of upstream Clay. This file is a fragment of clay_ext.h:
// patches/0004-opacity.patch splices `#include "patches/opacity.h"` into the
// CLAY_IMPLEMENTATION section of clay.h, after the native clipping helpers it
// builds on and in front of the functions that open elements, so every type
// and macro Clay has defined by that point is visible here. The patch itself
// carries only what must live inside upstream's own types and functions.
//
// The Go port mirrors this file function for function in opacity.go; the
// semantics are written up in docs/opacity-spec.md.
//
// Same zlib/libpng terms as clay.h; see ../../LICENSE.md.

#ifndef CLAY__ARRAY_DEFINE
#error "patches/opacity.h is a fragment of clay_ext.h and cannot be compiled on its own; build the oracle with make (oracle/UPSTREAM.md, Extensions)."
#endif

// Defined further down in clay.h.
void Clay__AddRenderCommand(Clay_RenderCommand renderCommand);
bool Clay__ElementIsOffscreen(Clay_BoundingBox *boundingBox);

// What a tree node's opacityGroup holds.
enum {
    CLAY__OPACITY_NONE,
    CLAY__OPACITY_PENDING, // a culled group, to open when a descendant is drawn
    CLAY__OPACITY_OPEN,    // its start was emitted and its end is owed
    CLAY__OPACITY_HIDDEN,  // nothing is drawn until the walk leaves it
};

// The opacity an element declares: 1 when it is not a group, otherwise its
// value clamped to [0, 1]. NaN counts as 1.
static float Clay__OpacityOf(Clay_LayoutElement *element) {
    if (element->isTextElement || !element->config.opacity.enabled || !(element->config.opacity.value < 1)) return 1;
    return CLAY__MAX(element->config.opacity.value, 0);
}

// Notes the element a newly opened one is declared in. Floating elements
// leave their parent's children, so this is the only way back up from one.
// It has inherited nothing yet, which is what it falls back on if that
// element cannot be found.
static void Clay__OpacityRecordParent(Clay_Context *context, Clay_LayoutElement *openLayoutElement) {
    openLayoutElement->opacityInherited = 1;
    int32_t depth = context->openLayoutElementStack.length;
    if (depth < 2) return;
    openLayoutElement->opacityParentId = Clay_LayoutElementArray_Get(&context->layoutElements, Clay__int32_tArray_GetValue(&context->openLayoutElementStack, depth - 2))->id;
}

// A transition record starts at the opacity its element declares, so giving
// a transition to an element already on screen moves nothing. A full array
// hands out its shared default, which stays as it is.
static void Clay__OpacityInitTransition(Clay__TransitionDataInternal *transitionData, Clay_LayoutElement *element) {
    if (transitionData == &Clay__TransitionDataInternal_DEFAULT) return;
    float opacity = Clay__OpacityOf(element);
    transitionData->initialState.opacity = opacity;
    transitionData->currentState.opacity = opacity;
    transitionData->targetState.opacity = opacity;
}

// The product of the opacities of the elements a tree root is declared in,
// nearest first. Each link is the element that has the declaring parent's id
// in this frame. An exit clone can outlive the element it was declared in:
// the chain then ends with what the clone inherited last.
static float Clay__OpacityInherited(Clay_Context *context, Clay_LayoutElement *element) {
    float opacity = 1;
    for (int32_t remaining = context->layoutElements.capacity; element->opacityParentId && remaining; remaining--) {
        Clay_LayoutElementHashMapItem *item = Clay__ClipElement(element->opacityParentId);
        if (!item) return opacity * element->opacityInherited;
        element = item->layoutElement;
        opacity *= Clay__OpacityOf(element);
    }
    return opacity;
}

// The opacity an element's group is drawn at. The root of the tree being
// walked carries what it inherits as well.
static float Clay__OpacityGroup(Clay_Context *context, Clay_LayoutElement *element) {
    return element == context->opacityRoot ? context->opacityRootValue : Clay__OpacityOf(element);
}

static bool Clay__OpacityGenerates(Clay_Context *context) {
    return context->opacityGenerate && context->opacityHiddenDepth == 0;
}

static void Clay__OpacityBeginLayout(Clay_Context *context, bool generateRenderCommands) {
    context->opacityGenerate = generateRenderCommands;
    context->opacityHiddenDepth = 0;
    context->opacityPendingCount = 0;
    context->opacityRoot = CLAY__NULL;
}

// Runs before a tree root is walked and returns whether the commands around
// it are generated. The scissors a floating root inherits are emitted before
// the walk reaches the root, so a hidden root has to be known here.
static bool Clay__OpacityBeginRoot(Clay_Context *context, Clay_LayoutElement *rootElement) {
    context->opacityRoot = rootElement;
    context->opacityRootValue = Clay__OpacityOf(rootElement) * Clay__OpacityInherited(context, rootElement);
    return context->opacityGenerate && context->opacityRootValue > 0;
}

static void Clay__OpacityEmit(Clay_Context *context, Clay_LayoutElement *element, Clay_BoundingBox box, int16_t zIndex, Clay_RenderCommandType commandType) {
    Clay__AddRenderCommand(CLAY__INIT(Clay_RenderCommand) {
        .boundingBox = box,
        .renderData = { .opacity = { .opacity = Clay__OpacityGroup(context, element) } },
        .userData = element->config.userData,
        .id = element->id,
        .zIndex = zIndex,
        .commandType = commandType,
    });
}

static void Clay__OpacityOpen(Clay_Context *context, Clay__LayoutElementTreeNode *node, Clay_BoundingBox box, int16_t zIndex) {
    Clay__OpacityEmit(context, node->layoutElement, box, zIndex, CLAY_RENDER_COMMAND_TYPE_OPACITY_START);
    node->opacityGroup = CLAY__OPACITY_OPEN;
}

// Runs on the way down, before anything is emitted for the node, and returns
// whether commands are generated from here on. A hidden element stops them
// for its subtree; a culled group waits for a descendant that is drawn.
static bool Clay__OpacityEnter(Clay_Context *context, Clay__LayoutElementTreeNode *node, Clay_BoundingBox box) {
    float opacity = Clay__OpacityGroup(context, node->layoutElement);
    if (opacity <= 0) {
        node->opacityGroup = CLAY__OPACITY_HIDDEN;
        context->opacityHiddenDepth++;
    } else if (opacity < 1 && Clay__ElementIsOffscreen(&box)) {
        node->opacityGroup = CLAY__OPACITY_PENDING;
        context->opacityPendingCount++;
    }
    return Clay__OpacityGenerates(context);
}

// Opens the groups still pending on the path to the node about to be drawn,
// outermost first. Owned clips pending on the same path open in the same
// walk, as Clay__ClipFlushPendingOwned opens them, so each element's scissor
// stays inside its own group and outside the groups of its descendants.
static void Clay__OpacityFlushPending(Clay_Context *context, Clay__LayoutElementTreeNodeArray *dfsBuffer, int16_t zIndex) {
    for (int32_t i = 0; i < dfsBuffer->length - 1; i++) {
        Clay__LayoutElementTreeNode *node = &dfsBuffer->internalArray[i];
        if (node->opacityGroup == CLAY__OPACITY_PENDING) {
            Clay__OpacityOpen(context, node, Clay__GetHashMapItem(node->layoutElement->id)->boundingBox, zIndex);
        }
        if (node->clipPending) {
            node->clipPending = false;
            Clay_LayoutElementHashMapItem *item = Clay__ClipElement(node->layoutElement->id);
            Clay__ClipBeginOwned(node->layoutElement, item ? item->boundingBox : CLAY__INIT(Clay_BoundingBox) CLAY__DEFAULT_STRUCT, zIndex);
        }
    }
    context->opacityPendingCount = 0;
}

// The start of an on-screen group, ahead of the element's own commands.
static void Clay__OpacityBegin(Clay_Context *context, Clay__LayoutElementTreeNode *node, Clay_BoundingBox box, int16_t zIndex) {
    if (node->opacityGroup == CLAY__OPACITY_NONE && Clay__OpacityGroup(context, node->layoutElement) < 1) {
        Clay__OpacityOpen(context, node, box, zIndex);
    }
}

// Runs on the way up, after the node's last command, and returns whether
// commands are generated from here on.
static bool Clay__OpacityLeave(Clay_Context *context, Clay__LayoutElementTreeNode *node, Clay_BoundingBox box, int16_t zIndex) {
    switch (node->opacityGroup) {
        case CLAY__OPACITY_OPEN: Clay__OpacityEmit(context, node->layoutElement, box, zIndex, CLAY_RENDER_COMMAND_TYPE_OPACITY_END); break;
        case CLAY__OPACITY_PENDING: context->opacityPendingCount--; break;
        case CLAY__OPACITY_HIDDEN: context->opacityHiddenDepth--; break;
        default: break;
    }
    return Clay__OpacityGenerates(context);
}
