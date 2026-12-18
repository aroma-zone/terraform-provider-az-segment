## az-segment Terraform provider — build, test, docs.
##
## All commands run from this directory (providers/az-segment).
## Developer tools install locally to ./bin so this provider's
## toolchain is independent from the rest of the monorepo.

SHELL          := /usr/bin/env bash
PROVIDER_NAME  := az-segment
# HCL local name / resource-type prefix (no separator — see README).
# tfplugindocs matches resource types against this, not PROVIDER_NAME.
PROVIDER_TYPE  := azsegment
GOBIN          := $(CURDIR)/bin
PATH           := $(GOBIN):$(PATH)
export GOBIN PATH

# Pinned developer tools (bump intentionally).
TFPLUGINDOCS := v0.25.0

.PHONY: help tools build test docs clean

help:  ## Show available targets
	@awk 'BEGIN{FS=":.*## "} /^[a-zA-Z_-]+:.*## / {printf "  %-12s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

tools:  ## Install pinned developer tools (tfplugindocs) into ./bin
	@mkdir -p $(GOBIN)
	go install github.com/hashicorp/terraform-plugin-docs/cmd/tfplugindocs@$(TFPLUGINDOCS)

build:  ## Compile the provider binary into ./bin/
	go build -o bin/terraform-provider-$(PROVIDER_NAME) .

test:  ## Run unit tests
	go test ./...

docs: tools  ## Generate Terraform Registry docs from the compiled provider
	$(GOBIN)/tfplugindocs generate --provider-name $(PROVIDER_TYPE)

clean:  ## Remove build artifacts and locally installed tools
	rm -rf bin/ dist/
