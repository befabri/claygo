// claygo extension: back to front (Clay_LayoutDirection CLAY_BACK_TO_FRONT).
//
// Not part of upstream Clay. This file is a fragment of clay_ext.h:
// patches/0003-back-to-front.patch splices `#include "patches/back-to-front.h"`
// into the CLAY_IMPLEMENTATION section of clay.h, directly in front of
// Clay__SizeContainersAlongAxis, so every type, macro and function Clay has
// defined by that point is visible here. The patch itself carries only what
// must live inside upstream's own enum and functions: the enum value and
// one-line hooks tagged "claygo extension: back to front". The sizing sweep
// needs no hook: with no layout axis, it takes its cross branch on both axes.
//
// The Go port mirrors this file function for function in backtofront.go; the
// semantics are written up in docs/back-to-front-spec.md.
//
// Same zlib/libpng terms as clay.h; see ../../LICENSE.md.

#ifndef CLAY__ARRAY_DEFINE
#error "patches/back-to-front.h is a fragment of clay_ext.h and cannot be compiled on its own; build the oracle with make (oracle/UPSTREAM.md, Extensions)."
#endif

// Fit size and minimum of a closing BACK_TO_FRONT element, and the hand-off of
// its children to layoutElementChildren that upstream's direction branches do
// in Clay__CloseElement. Each axis starts at its padding and takes the largest
// child plus padding; a clipped axis keeps the padding as its minimum.
void Clay__BackToFrontCloseElement(Clay_Context *context, Clay_LayoutElement *openLayoutElement) {
    Clay_LayoutConfig *layoutConfig = &openLayoutElement->config.layout;
    bool elementHasClipHorizontal = openLayoutElement->config.clip.horizontal;
    bool elementHasClipVertical = openLayoutElement->config.clip.vertical;
    float leftRightPadding = (float)(layoutConfig->padding.left + layoutConfig->padding.right);
    float topBottomPadding = (float)(layoutConfig->padding.top + layoutConfig->padding.bottom);
    openLayoutElement->dimensions = CLAY__INIT(Clay_Dimensions) { leftRightPadding, topBottomPadding };
    openLayoutElement->minDimensions = CLAY__INIT(Clay_Dimensions) { leftRightPadding, topBottomPadding };
    for (int32_t i = 0; i < openLayoutElement->children.length; i++) {
        int32_t childIndex = Clay__int32_tArray_GetValue(&context->layoutElementChildrenBuffer, (int)context->layoutElementChildrenBuffer.length - openLayoutElement->children.length + i);
        Clay_LayoutElement *child = Clay_LayoutElementArray_Get(&context->layoutElements, childIndex);
        openLayoutElement->dimensions.width = CLAY__MAX(openLayoutElement->dimensions.width, child->dimensions.width + leftRightPadding);
        openLayoutElement->dimensions.height = CLAY__MAX(openLayoutElement->dimensions.height, child->dimensions.height + topBottomPadding);
        if (!elementHasClipHorizontal) {
            openLayoutElement->minDimensions.width = CLAY__MAX(openLayoutElement->minDimensions.width, child->minDimensions.width + leftRightPadding);
        }
        if (!elementHasClipVertical) {
            openLayoutElement->minDimensions.height = CLAY__MAX(openLayoutElement->minDimensions.height, child->minDimensions.height + topBottomPadding);
        }
        Clay__int32_tArray_Add(&context->layoutElementChildren, childIndex);
    }
}

// Height after text wrapping: upstream's LEFT_TO_RIGHT branch of the
// bottom-up pass in Clay__CalculateFinalLayout, which only grows the parent.
void Clay__BackToFrontPropagateHeight(Clay_Context *context, Clay_LayoutElement *currentElement) {
    Clay_LayoutConfig *layoutConfig = &currentElement->config.layout;
    for (int32_t j = 0; j < currentElement->children.length; ++j) {
        Clay_LayoutElement *childElement = Clay_LayoutElementArray_Get(&context->layoutElements, currentElement->children.elements[j]);
        float childHeightWithPadding = CLAY__MAX(childElement->dimensions.height + layoutConfig->padding.top + layoutConfig->padding.bottom, currentElement->dimensions.height);
        currentElement->dimensions.height = CLAY__MIN(CLAY__MAX(childHeightWithPadding, layoutConfig->sizing.height.size.minMax.min), layoutConfig->sizing.height.size.minMax.max);
    }
}

// Places every child in the content box by upstream's non-layout-axis
// alignment, on both axes, and pushes it onto the DFS buffer as upstream's
// positioning loop does. Whitespace is not clamped, so an oversized child
// overflows both ends when centered.
void Clay__BackToFrontPositionChildren(Clay_Context *context, Clay__LayoutElementTreeNodeArray *dfsBuffer, Clay_LayoutElement *currentElement, Clay_BoundingBox currentElementBoundingBox, Clay_Vector2 scrollOffset, Clay__ScrollContainerDataInternal *scrollContainerData) {
    Clay_LayoutConfig *layoutConfig = &currentElement->config.layout;
    if (scrollContainerData) {
        Clay_Dimensions contentSize = {};
        for (int32_t i = 0; i < currentElement->children.length; ++i) {
            Clay_LayoutElement *childElement = Clay_LayoutElementArray_Get(&context->layoutElements, currentElement->children.elements[i]);
            if (childElement->exiting) continue;
            contentSize.width = CLAY__MAX(contentSize.width, childElement->dimensions.width);
            contentSize.height = CLAY__MAX(contentSize.height, childElement->dimensions.height);
        }
        scrollContainerData->contentSize = CLAY__INIT(Clay_Dimensions) { contentSize.width + (float)(layoutConfig->padding.left + layoutConfig->padding.right), contentSize.height + (float)(layoutConfig->padding.top + layoutConfig->padding.bottom) };
    }
    dfsBuffer->length += currentElement->children.length;
    for (int32_t i = 0; i < currentElement->children.length; ++i) {
        Clay_LayoutElement *childElement = Clay_LayoutElementArray_Get(&context->layoutElements, currentElement->children.elements[i]);
        Clay_Vector2 childOffset = { (float)layoutConfig->padding.left, (float)layoutConfig->padding.top };
        float whiteSpaceX = currentElement->dimensions.width - (float)(layoutConfig->padding.left + layoutConfig->padding.right) - childElement->dimensions.width;
        switch (layoutConfig->childAlignment.x) {
            case CLAY_ALIGN_X_LEFT: break;
            case CLAY_ALIGN_X_CENTER: childOffset.x += whiteSpaceX / 2; break;
            case CLAY_ALIGN_X_RIGHT: childOffset.x += whiteSpaceX; break;
        }
        float whiteSpaceY = currentElement->dimensions.height - (float)(layoutConfig->padding.top + layoutConfig->padding.bottom) - childElement->dimensions.height;
        switch (layoutConfig->childAlignment.y) {
            case CLAY_ALIGN_Y_TOP: break;
            case CLAY_ALIGN_Y_CENTER: childOffset.y += whiteSpaceY / 2; break;
            case CLAY_ALIGN_Y_BOTTOM: childOffset.y += whiteSpaceY; break;
        }
        uint32_t newNodeIndex = dfsBuffer->length - 1 - i;
        dfsBuffer->internalArray[newNodeIndex] = CLAY__INIT(Clay__LayoutElementTreeNode) {
            .layoutElement = childElement,
            .position = { currentElementBoundingBox.x + childOffset.x + scrollOffset.x, currentElementBoundingBox.y + childOffset.y + scrollOffset.y },
            .nextChildOffset = { .x = (float)childElement->config.layout.padding.left, .y = (float)childElement->config.layout.padding.top },
        };
        context->treeNodeVisited.internalArray[newNodeIndex] = false;
    }
}
