// The programs behind every Go snippet in the wiki (docs/wiki). They build
// against this checkout of fmesh, through the replace below, and against the
// fmesh-hub modules some pages document. A module of its own, so fmesh itself
// keeps no dependency on fmesh-hub.
module github.com/hovsep/fmesh/docs/snippets

go 1.27

replace github.com/hovsep/fmesh => ../..

require github.com/hovsep/fmesh v1.18.1-0.20261215113928-47353e6b569f

require go.yaml.in/yaml/v3 v3.0.6 // indirect
