// The programs behind every Go snippet in the wiki (docs/wiki). They build
// against this checkout of fmesh, through the replace below, and against the
// fmesh-hub modules some pages document. A module of its own, so fmesh itself
// keeps no dependency on fmesh-hub.
module github.com/hovsep/fmesh/docs/snippets

go 1.27

replace github.com/hovsep/fmesh => ../..

require github.com/hovsep/fmesh v1.18.1-0.20261215113928-47353e6b569f

require (
	github.com/emicklei/dot v1.11.0 // indirect
	github.com/expr-lang/expr v1.18.2 // indirect
	github.com/hovsep/fmesh-hub/export v0.0.0-20261215114741-481071a44197 // indirect
	github.com/hovsep/fmesh-hub/plugins/autowire v0.0.0-20261215114741-481071a44197 // indirect
	github.com/hovsep/fmesh-hub/plugins/cron v0.0.0-20261215114741-481071a44197 // indirect
	github.com/hovsep/fmesh-hub/plugins/feed v0.0.0-20261215114741-481071a44197 // indirect
	github.com/hovsep/fmesh-hub/plugins/profiler v0.0.0-20261215114741-481071a44197 // indirect
	github.com/hovsep/fmesh-hub/plugins/statestore v0.0.0-20261215114741-481071a44197 // indirect
	github.com/hovsep/fmesh-hub/plugins/statestore-files v0.0.0-20261215114741-481071a44197 // indirect
	github.com/hovsep/fmesh-hub/plugins/typecheck v0.0.0-20261215114741-481071a44197 // indirect
	github.com/hovsep/fmesh-hub/tools/debugger v0.0.0-20261215114741-481071a44197 // indirect
	github.com/hovsep/fmesh-hub/tools/expr2mesh v0.0.0-20261215114741-481071a44197 // indirect
	go.yaml.in/yaml/v3 v3.0.6 // indirect
)
