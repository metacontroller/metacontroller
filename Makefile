PWD := ${CURDIR}
TAG?= dev
ADDITIONAL_BUILD_ARGUMENTS?=""
DOCKERFILE?="Dockerfile"

PKG		:= metacontroller
API_GROUPS := metacontroller/v1alpha1

export GO111MODULE=on
export GOTESTSUM_FORMAT=pkgname

# This is the Kubernetes version of the envtest binaries (etcd and kube-apiserver) for the integration tests.
ENVTEST_K8S_VERSION ?= 1.38.0
ENVTEST_BIN_DIR := $(PWD)/test/integration/hack/bin

PKGS = $(shell go list ./... | grep -v '/test/integration/\|/examples/')
COVER_PKGS = $(shell echo ${PKGS} | tr " " ",")

# Directories in examples/ to search for Chainsaw tests (chainsaw-test.yaml).
# Default: all examples. Example: make e2e-chainsaw CHAINSAW_TESTS="bluegreen catset"
CHAINSAW_TESTS ?= .
# More flags for `chainsaw test`. Example: CHAINSAW_ARGS="--exclude-test-regex chainsaw/prometheus-monitoring"
CHAINSAW_ARGS ?=
# The kubectl context for the tests. Default: the current context. e2e-kind sets it.
# It comes after CHAINSAW_ARGS, so that CHAINSAW_ARGS cannot change it.
CHAINSAW_KUBE_CONTEXT ?=
CHAINSAW_REPORT_PATH ?= $(PWD)/hack/tmp/chainsaw
comma := ,
space := $(subst ,, )

.PHONY: all
all: lint unit-test

.PHONY: build
build: generated_files
	DEBUG=$(DEBUG) goreleaser build --single-target --clean --snapshot --output $(PWD)/metacontroller

.PHONY: build_debug
build_debug: DEBUG=true
build_debug: build

.PHONY: unit-test
unit-test: test-tmp
	@gotestsum -- -race -coverpkg="${COVER_PKGS}" -coverprofile=test/integration/hack/tmp/unit-test-coverage.out ${PKGS}

.PHONY: lint
lint:
	golangci-lint run --timeout 10m ./...
	cd ./test/integration && golangci-lint run --timeout 10m ./...

.PHONY: integration-test
integration-test: test-setup
	@assets="$$(setup-envtest use $(ENVTEST_K8S_VERSION) --bin-dir "$(ENVTEST_BIN_DIR)" -i -p path)" || { \
		echo "setup-envtest failed to find the envtest binaries. Run 'make test-setup'." >&2; exit 1; }; \
	if [ -z "$$assets" ]; then \
		echo "setup-envtest returned an empty path. Run 'make test-setup'." >&2; exit 1; \
	fi; \
	cd ./test/integration; \
	KUBEBUILDER_ASSETS="$$assets" \
	gotestsum -- -coverpkg="${COVER_PKGS}" -coverprofile=hack/tmp/integration-test-coverage.out ./... -timeout 5m -parallel 1

# Local e2e tests on kind. These targets do the same steps as CI.
# Run all e2e tests on a new local kind cluster: make e2e-kind
# Use the server-side apply variant:              make e2e-kind VARIANT=dev-ssa
KIND_CLUSTER ?= metacontroller
KIND_CONTEXT := kind-$(KIND_CLUSTER)
# Default: the newest Kubernetes version that CI tests (the last image in the matrix).
KIND_NODE_IMAGE ?= $(shell grep '"image"' .github/config/kind-matrix-config.json | tail -1 | sed 's/.*"image": *"\([^"]*\)".*/\1/')
VARIANT ?= dev

# Create the kind cluster. If it exists, add its context to the kubeconfig if
# the context is not there.
.PHONY: kind-up
kind-up:
	$(if $(KIND_NODE_IMAGE),,$(error KIND_NODE_IMAGE is empty. Set it, or check .github/config/kind-matrix-config.json))
	@if kind get clusters 2>/dev/null | grep -qx "$(KIND_CLUSTER)"; then \
		echo "The kind cluster $(KIND_CLUSTER) exists."; \
		kubectl config get-contexts "$(KIND_CONTEXT)" >/dev/null 2>&1 || \
			kind export kubeconfig --name "$(KIND_CLUSTER)"; \
	else \
		kind create cluster --name "$(KIND_CLUSTER)" --image "$(KIND_NODE_IMAGE)" --wait 120s; \
	fi

# Build the image, load it into the kind cluster, and install Metacontroller.
# The restart makes the Pod use the new image, because the image tag does not change.
# manifests/dev and manifests/dev-ssa use the tag dev. Do not change TAG for this target.
.PHONY: kind-deploy
kind-deploy: kind-up image
	$(if $(filter-out dev,$(TAG)),$(error kind-deploy needs TAG=dev, because manifests/dev uses the tag dev))
	kind load docker-image localhost/metacontroller:$(TAG) --name "$(KIND_CLUSTER)"
	kubectl --context "$(KIND_CONTEXT)" apply -k manifests/$(VARIANT)
	kubectl --context "$(KIND_CONTEXT)" rollout restart statefulset/metacontroller -n metacontroller
	kubectl --context "$(KIND_CONTEXT)" rollout status --watch --timeout=180s statefulset/metacontroller -n metacontroller

# Run the e2e tests on the kind cluster. The tests use only the kind context.
# CHAINSAW_ARGS goes to the next make without a change, so that quotes in it stay correct.
.PHONY: e2e-kind
e2e-kind: kind-up kind-deploy
	$(MAKE) e2e-chainsaw CHAINSAW_KUBE_CONTEXT="$(KIND_CONTEXT)"

# Delete the kind cluster.
.PHONY: kind-down
kind-down:
	kind delete cluster --name "$(KIND_CLUSTER)"

# Run the Chainsaw e2e tests in examples/ against the current kubectl context.
# Chainsaw does not create the report directory, so create it first.
.PHONY: e2e-chainsaw
e2e-chainsaw:
	mkdir -p "$(abspath $(CHAINSAW_REPORT_PATH))"
	cd ./examples && chainsaw test --config .chainsaw.yaml \
		--report-path "$(abspath $(CHAINSAW_REPORT_PATH))" \
		--test-dir $(subst $(space),$(comma),$(CHAINSAW_TESTS)) $(CHAINSAW_ARGS) \
		$(if $(CHAINSAW_KUBE_CONTEXT),--kube-context "$(CHAINSAW_KUBE_CONTEXT)")

.PHONY: test-tmp
test-tmp:
	mkdir -p ./test/integration/hack/tmp

.PHONY: test-setup
test-setup: test-tmp
	setup-envtest use $(ENVTEST_K8S_VERSION) --bin-dir "$(ENVTEST_BIN_DIR)"

.PHONY: image
image: build
	docker build -t localhost/metacontroller:$(TAG) -f $(DOCKERFILE) --build-arg TARGETPLATFORM=. .

.PHONY: image_debug
image_debug: TAG=debug
image_debug: DOCKERFILE=Dockerfile.debug
image_debug: build_debug
image_debug: image


# CRD generation
.PHONY: generate_crds
generate_crds:
	@echo "+ Generating crds"
	@controller-gen +crd +paths="./pkg/apis/..." +output:crd:stdout > manifests/production/metacontroller-crds-v1.yaml
	@cp manifests/production/metacontroller-crds-v1.yaml deploy/helm/metacontroller/crds/

# Code generators
# https://github.com/kubernetes/community/blob/master/contributors/devel/api_changes.md#generate-code

.PHONY: generated_files
generated_files: deepcopy clientset lister informer

.PHONY: deepcopy
deepcopy:
	@echo "+ Generating deepcopy funcs for $(API_GROUPS)"
	@deepcopy-gen \
		--go-header-file ./hack/boilerplate.go.txt \
		--output-file zz_generated.deepcopy.go \
		./pkg/apis/$(API_GROUPS)

.PHONY: clientset
clientset:
	@echo "+ Generating clientsets for $(API_GROUPS)"
	@client-gen \
		--fake-clientset=false \
		--go-header-file ./hack/boilerplate.go.txt \
		--input $(API_GROUPS) \
		--input-base $(PKG)/pkg/apis \
		--output-dir $(PWD)/pkg/client/generated/clientset \
		--output-pkg $(PKG)/pkg/client/generated/clientset \
		--clientset-name internalclientset

.PHONY: lister
lister:
	@echo "+ Generating lister for $(API_GROUPS)"
	@lister-gen \
		--go-header-file ./hack/boilerplate.go.txt \
		--output-dir $(PWD)/pkg/client/generated/lister \
		--output-pkg $(PKG)/pkg/client/generated/lister \
		./pkg/apis/$(API_GROUPS)

.PHONY: informer
informer:
	@echo "+ Generating informer for $(API_GROUPS)"
	@informer-gen \
		--go-header-file ./hack/boilerplate.go.txt \
		--output-dir $(PWD)/pkg/client/generated/informer \
		--output-pkg $(PKG)/pkg/client/generated/informer \
		--versioned-clientset-package $(PKG)/pkg/client/generated/clientset/internalclientset \
		--listers-package $(PKG)/pkg/client/generated/lister \
		./pkg/apis/$(API_GROUPS)
