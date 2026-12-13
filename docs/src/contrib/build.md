# Building

The page describes how to build Metacontroller for yourself.

[[_TOC_]]

First, check out the code:

```sh
# If you're going to build locally, make sure to
# place the repo according to the Go import path:
#   $GOPATH/src/metacontroller.io
cd $GOPATH/src
git clone git@github.com:metacontroller/metacontroller.git metacontroller
cd metacontroller
```

Metacontroller pins the versions of the tools its `Makefile` targets need
(Go, golangci-lint, goreleaser, kind, helm, kubectl, gotestsum, controller-gen,
etc.) via [mise](https://mise.jdx.dev). Before running any `make` target,
install `mise` and run `mise install` in the repo root to download the
expected tool versions. If you use [direnv](https://direnv.net), running
`direnv allow` (a `.envrc` is provided) will auto-activate those tools on your
`PATH` whenever you `cd` into the repo — but it does not install them, so you
still need to run `mise install` at least once.

Then you can build a `metacontroller` binary like so:

```sh
make build
```

## Local build and development

Check [debug section](./debug.md)

## Documentation build

Documentation is generated from `.md` files with [mdbook](https://github.com/rust-lang/mdBook).
To generate documentation, you need to install:
* mdbook
* mdbook plugins:
    * [linkcheck](https://crates.io/crates/mdbook-linkcheck) - verifies link corectness
    * [toc](https://crates.io/crates/mdbook-toc) - creates TOC's - table of content
    * [graphviz](https://crates.io/crates/mdbook-graphviz) - generation of dot diagrams
    * [open-on-gh](https://crates.io/crates/mdbook-open-on-gh) - adds open-on-gh link
* graphviz

To generate documentation
* `cd docs`
* `mdbook build`
There will be `book` folder generated with html content.

You can also use `mdbook serve` to expose documentation on `http://localhost:3000`.

## Tests

To run tests, first make sure you can successfully complete a [local build](#local-build).

### Unit Tests

Unit tests in Metacontroller focus on code that does some kind of non-trival
local computation without depending on calls to remote servers -- for example,
the `./dynamic/apply` package.

Unit tests live in `_test.go` files alongside the code that they test.
To run only unit tests (excluding [integration tests](#integration-tests))
for all Metacontroller packages, use this command:

```sh
make unit-test
```

### Integration Tests

Integration tests in Metacontroller focus on verifying behavior at the level of
calls to remote services like user-provided webhooks and the Kubernetes API server.
Since Metacontroller's job is ultimately to manipulate Kubernetes API objects in
response to other Kubernetes API objects, most of the important features or
behaviors of Metacontroller can and should be tested at this level.

In the integration test environment, we use
[envtest](https://book.kubebuilder.io/reference/envtest) from controller-runtime.
Envtest starts a standalone `kube-apiserver` to serve the REST APIs, and an
`etcd` instance to back it.
We do *not* run any kubelets (Nodes), nor any controllers other than
Metacontroller.
This makes it easy for tests to control exactly what API objects Metacontroller
sees without interference from the normal controller for each API,
and also greatly reduces the requirements to run tests.

Other than the Metacontroller codebase, the integration tests need the
`etcd` and `kube-apiserver` binaries.
The `setup-envtest` tool downloads them.
Run `mise install` to install `setup-envtest` at the version in `.mise.toml`.
Then run this command from the repository root.
It downloads the binaries to `test/integration/hack/bin`:

```sh
make test-setup
```

Run the integration tests with this command.
It sets the `KUBEBUILDER_ASSETS` environment variable to the binary directory:

```sh
make integration-test
```

Unlike unit tests, integration tests do not live alongside the code they test,
but instead are gathered in `./test/integration/...`.
This makes it easier to run them separately, since they require a special
environment, and also enforces that they test packages at the level of their
public interfaces.

### End-to-End Tests

End-to-end tests in Metacontroller focus on verifying example workflows that we
expect to be typical for end users. That is, we run the same `kubectl` commands
that a human might run when using Metacontroller.

Since these tests verify end-to-end behavior, they require a fully-functioning
Kubernetes cluster.
Before running them, you should have `kubectl` in your PATH, and it should be
configured to talk to a suitable, empty test cluster that has had the
Metacontroller manifests applied.

To run all end-to-end tests on a new local [kind](https://kind.sigs.k8s.io/)
cluster, run:

```sh
make e2e-kind
```

This target creates the cluster `metacontroller`, builds the Metacontroller
image, installs it from `manifests/dev`, and runs the tests. Use
`VARIANT=dev-ssa` for the server-side apply manifests. Run `make kind-down` to
delete the cluster.

The end-to-end tests use [Chainsaw](https://kyverno.github.io/chainsaw/).
Each example has a `chainsaw-test.yaml` file. Run `mise install` to install
Chainsaw. Then run all end-to-end tests against your cluster:

```sh
make e2e-chainsaw
```

To run only some tests, give their directories:

```sh
make e2e-chainsaw CHAINSAW_TESTS="bluegreen catset"
```

Chainsaw shows the output of each step. When a test fails, it also shows the
Metacontroller logs and the events.

CI runs the end-to-end tests on kind clusters for each pull request.
