PWD := ${CURDIR}
TAG?= dev
ADDITIONAL_BUILD_ARGUMENTS?=""
DOCKERFILE?="Dockerfile"

PKG		:= metacontroller
API_GROUPS := metacontroller/v1alpha1

export GO111MODULE=on
export GOTESTSUM_FORMAT=pkgname

# This is the Kubernetes version of the envtest binaries (etcd and kube-apiserver) for the integration tests.
ENVTEST_K8S_VERSION ?= 1.37.0
ENVTEST_BIN_DIR := $(PWD)/test/integration/hack/bin

PKGS = $(shell go list ./... | grep -v '/test/integration/\|/examples/')
COVER_PKGS = $(shell echo ${PKGS} | tr " " ",")

# Examples that have a Chainsaw test (chainsaw-test.yaml).
CHAINSAW_TESTS ?= bluegreen catset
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

# Run the Chainsaw e2e tests in examples/ against the current kubectl context.
# Chainsaw does not create the report directory, so create it first.
.PHONY: e2e-chainsaw
e2e-chainsaw:
	mkdir -p "$(CHAINSAW_REPORT_PATH)"
	cd ./examples && chainsaw test --config .chainsaw.yaml \
		--report-path "$(CHAINSAW_REPORT_PATH)" \
		--test-dir $(subst $(space),$(comma),$(CHAINSAW_TESTS))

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
