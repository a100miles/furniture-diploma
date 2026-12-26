package model

// Values of Attachment.Align, Attachment.Side and Attachment.Facing
// (spec/conventions.md, section 3).
const (
	AlignStart  = "start"  // wall: the item's left edge sits on the anchor
	AlignCenter = "center" // wall and beside
	AlignEnd    = "end"    // wall: the item's right edge sits on the anchor
	AlignBack   = "back"   // beside: backs in line
	AlignFront  = "front"  // beside: fronts in line

	FacingSame = "same" // front_of: same rotation as the reference
	FacingRef  = "ref"  // front_of: the front points at the reference
)
