# Common tasks. Each target runs a script in scripts/, which also run alone.

.PHONY: generate test check-generated update-spec

# Regenerate internal/apigen and types.gen.go from openapi.yaml.
generate:
	scripts/generate

# gofmt, go vet, golangci-lint and the unit tests.
test:
	scripts/test

# Regenerate and fail when the generated code differs from what is committed,
# a new file that is not committed included.
check-generated: generate
	git diff --exit-code -- internal/apigen types.gen.go go.mod go.sum
	@test -z "$$(git status --porcelain -- internal/apigen types.gen.go go.mod go.sum)" || \
		{ git status --porcelain -- internal/apigen types.gen.go go.mod go.sum; echo "check-generated: generated files are not committed" >&2; exit 1; }

# Take a new API spec: make update-spec SPEC=/path/to/api/openapi.yaml COMMIT=<sha>
update-spec:
	@test -n "$(SPEC)" || { echo "usage: make update-spec SPEC=/path/to/api/openapi.yaml [COMMIT=<sha>]" >&2; exit 2; }
	scripts/update-spec "$(SPEC)" $(COMMIT)
