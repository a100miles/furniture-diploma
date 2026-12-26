// Package bench is the benchmark of the room designer: it generates the
// rooms of spec/benchmark.md, runs the joint engine, the sequential
// baselines, the ablations and the random placement on them, measures every
// result with its own validator call, and writes the tables and charts of the
// thesis.
//
// Everything except elapsed time is deterministic: the rooms come from a
// fixed seed, every method is seeded, the cases run in a worker pool but the
// results are sorted canonically before they are written.
package bench
