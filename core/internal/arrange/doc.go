// Package arrange places given furniture in a rectangular room.
//
// Hard rules decide what is possible: inside the room, lower than the ceiling,
// no overlap, door swings and window strips free. Scores only choose between
// positions that pass them: interior design rules written as terms, spacing
// measured in designer rooms, the user's wishes, and a small network trained
// on where professional designers put the same kind of piece.
//
// Units are metres, x to the right and z towards the viewer from the back left
// corner; a position is the centre of a footprint. Two turning conventions
// meet here. The web planner turns clockwise seen from above (90 faces -x) and
// that is what requests and responses use. The solver counts the other way
// (90 faces +x). Flip converts either into the other.
package arrange
