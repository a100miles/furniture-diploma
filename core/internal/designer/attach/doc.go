// Package attach derives the pose of every furniture node from its
// attachment (spec/conventions.md, section 3).
//
// A node stores how it is attached (against a wall, beside another node, in
// front of it, opposite it across the room) and never free coordinates, so
// swapping a product for one with other dimensions re-derives the layout:
// flush items stay flush, centred items stay centred, neighbours stay adjacent.
package attach
