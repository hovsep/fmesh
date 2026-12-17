fmt:
	go fmt ./...

test:
	go test ./...

race:
	go test -race ./...

lint:
	golangci-lint run ./...

fix:
	golangci-lint run ./... --fix

bench:
	go test -run=^$$ -bench=. -benchmem ./...

fuzz:
	go test -run=^$$ -fuzz=^FuzzSignalCoW$$ -fuzztime=30s ./signal/
	go test -run=^$$ -fuzz=^FuzzGroupOps$$ -fuzztime=30s ./signal/
	go test -run=^$$ -fuzz=^FuzzGroupBranches$$ -fuzztime=30s ./signal/
	go test -run=^$$ -fuzz=^FuzzCollectionNameLookup$$ -fuzztime=30s ./port/
	go test -run=^$$ -fuzz=^FuzzCollectionCounters$$ -fuzztime=30s ./port/

# -coverpkg=./... because the integration suites live in their own packages and
# contribute nothing to the figures without it — the per-package numbers land in
# the mid-70s instead of the low 90s.
cover:
	go test -coverpkg=./... -coverprofile=coverage.out ./...
	@go tool cover -func=coverage.out | tail -1

# race + cover in one pass; what CI's test job runs.
ci-test:
	go test -race -coverpkg=./... -coverprofile=coverage.out ./...

cover-html: cover
	go tool cover -html=coverage.out

# The coverage site the Coverage workflow publishes to GitHub Pages, in _site/.
cover-site: cover
	.github/scripts/coverage-site.sh coverage.out _site

fmt-check:
	@unformatted=$$(gofmt -l .); \
	if [ -n "$$unformatted" ]; then echo "These files need gofmt:"; echo "$$unformatted"; exit 1; fi

# What CI runs. Keep the two in step: if this passes locally, CI should pass.
check: race lint fmt-check docs-check

deps:
	go mod tidy

# The wiki's Go snippets are programs in docs/snippets (its own module).
# docs rewrites docs/wiki from them; docs-output also reruns the programs and
# accepts what they print; docs-check is what CI runs.
docs:
	cd docs/snippets && go run ./cmd/docgen

docs-output:
	cd docs/snippets && go run ./cmd/docgen -update-output

docs-check:
	cd docs/snippets && go vet ./... && go test ./...
