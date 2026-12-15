.PHONY: test build vet

test:
	go test -v ./...

vet:
	go vet ./...

build:
	CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o mdlgo .

.PHONY: compliance sbom release-gate
compliance:
	python3 tools/compliance.py check
sbom:
	python3 tools/compliance.py sbom
release-gate:
	@test -n "$(RELEASE_DIR)" || (echo 'Specify RELEASE_DIR' >&2; exit 1)
	python3 tools/compliance.py gate --dir "$(RELEASE_DIR)"

.PHONY: catalog-docs catalog-docs-check
catalog-docs:
	python3 tools/catalog_docs.py
catalog-docs-check:
	python3 tools/catalog_docs.py --check
