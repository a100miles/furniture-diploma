// Package solve is the structure search of the designer engine (spec/solver.md,
// sections 2 to 5; system-design.md, section 9.2). It places size envelopes,
// not products: every node of a returned structure has envelope dimensions, an
// attachment and a pose derived from it.
//
// The search is a niched beam over decisions (place an instance or skip it),
// followed by repair of invalid leaves and a large neighbourhood search. Local
// validity (rules H1 to H5) is checked with the geometry kernel while
// candidates are generated; the validator has the last word on every leaf, so
// no returned structure has a violation.
//
// The search is deterministic: it has no wall-clock input, ties are broken by
// a canonical encoding and the only randomness is a seeded generator in the
// large neighbourhood search.
package solve
