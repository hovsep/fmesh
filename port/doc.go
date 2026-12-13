// Package port provides [Port], the data endpoint of a component, along with
// [Group] (ordered port list) and [Collection] (name-keyed port map).
//
// Ports are connected output→input with [Port.PipeTo] and disconnected with
// [Port.Unpipe]; [Port.Flush] fans a port's signal buffer out through its
// pipes and clears the source. Unlike the copy-on-write signal package, port
// types mutate in place.
//
// [MultiPipe], [MultiUnpipe] and [MultiForward] take a list of edges instead of
// one call per edge, and name the edge that failed.
package port
