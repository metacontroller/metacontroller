# TESTING

There are three test levels. Each level has a different location and a
different command.

| Level | Location | Command | Needs |
|-------|----------|---------|-------|
| Unit | `pkg/**/*_test.go`, next to the code | `make unit-test` | nothing external |
| Integration | `test/integration/` (separate Go module) | `make integration-test` | envtest binaries (kube-apiserver, etcd) in `test/integration/hack/bin/` |
| End-to-end | `examples/*/chainsaw-test.yaml` | `make e2e-chainsaw` | a live cluster with metacontroller installed; Chainsaw from `.mise.toml` |

## MAKE TARGETS
```bash
make test-tmp          # creates test/integration/hack/tmp
make test-setup        # runs test-tmp, then setup-envtest downloads envtest binaries to test/integration/hack/bin
make unit-test         # runs test-tmp, then gotestsum -race with coverage; downloads no envtest binaries
make integration-test  # runs test-setup, then gotestsum in test/integration, -timeout 5m -parallel 1
```

- The Makefile sets `KUBEBUILDER_ASSETS` to the envtest binary directory.
  The integration framework needs that. A bare `go test ./...` from the repo
  root does not run the integration suites and does not find the binaries.
- `ENVTEST_K8S_VERSION` in the `Makefile` sets the Kubernetes version of the
  envtest binaries. `setup-envtest` comes from `.mise.toml`.
- `make integration-test` stops with an error if `setup-envtest` fails or
  returns an empty path.
- `make test-setup` needs no network when the binaries of that version are
  already in `test/integration/hack/bin/`.
- `unit-test` covers the root module without `/test/integration/` and `/examples/`.
- Coverage files go to `test/integration/hack/tmp/`. Do not read or commit them.
- Tools come from `.mise.toml`. Run `mise install` if `gotestsum` is not found.

## RUN ONE TEST (FAST LOOP ONLY)
`make` has no filter parameter. For a fast loop, call `gotestsum` directly.
Always complete the work with the full `make` targets.

```bash
# unit: one package, one test
gotestsum -- -race ./pkg/hooks/... -run 'TestResolveCABundle'

# integration: one suite, one test (run make test-setup one time first)
# V is the Kubernetes version from the Makefile. make integration-test uses the same version.
cd test/integration && \
  V="$(sed -n 's/^ENVTEST_K8S_VERSION ?= //p' ../../Makefile)" && \
  KUBEBUILDER_ASSETS="$(setup-envtest use "$V" -i --bin-dir "$PWD/hack/bin" -p path)" \
  gotestsum -- ./composite/... -run 'TestSyncWebhookV2' -timeout 5m -parallel 1
```

## UNIT TESTS
- Name: `Test<Func>_when<Condition>_<expected>`, for example
  `TestResolveCABundle_whenSecretRefKeyNotFound_returnsError`. This is the
  given-when-then format: `<Func>` is the subject, `when<Condition>` is the
  start state or the input, and `<expected>` is the result. Start
  `<expected>` with a verb: `returnsError`, `removesFinalizer`, `isNotDone`.
  Some old tests use other names. Do not rename them only to change the style.
- Body: put the setup, the call, and the assertions in three blocks. Put one
  empty line between the blocks. See
  `pkg/controller/common/finalizer/cleanup_test.go`.
- Assertions: `github.com/stretchr/testify` and `github.com/google/go-cmp`.
- Shared fakes and builders: `pkg/internal/testutils/{common,dynamic,hooks,cleanuprecord}`.
  Use them before you write a new fake. `clientset.NewFakeClients` gives a
  dynamic clientset and discovery that lists more than one resource.
  `cleanuprecord` writes and reads the cleanup record of the parent
  finalizer cleanup.
- `record.FakeRecorder` blocks when its buffer is full. Give it a buffer for
  all events of the test, for example `record.NewFakeRecorder(100)`.
  `cleanuprecord.RequireEvent` checks that a `FakeRecorder` has an event.
- The composite and decorator `Metacontroller` have unit tests for `Reconcile`
  in `metacontroller_test.go`. The fixture sets `newController` to a stub. No
  informer starts.
- `goconst` is off for `_test.go` files. All other linters apply.
- `make lint` also examines the `test/integration` module.
- A change in `pkg/controller/composite` usually needs the same test in
  `pkg/controller/decorator`, and the other way round.

## INTEGRATION TESTS
The framework uses controller-runtime envtest. Envtest starts etcd and
kube-apiserver as processes and installs the metacontroller CRDs. The
framework starts the metacontroller server inside the test binary. There are
no nodes, no kubelets, and no built-in controllers. Pods do not run. The
garbage collector does not delete objects. A deleted namespace stays in the
`Terminating` phase.

Suites, one directory each:
`composite`, `decorator`, `composite_with_auth`, `decorator_with_auth`,
`composite_with_target_label_selector`, `decorator_with_target_label_selector`,
`composite_server_side_apply`, `decorator_server_side_apply` (the
`server-side-apply` apply strategy).

Framework files in `test/integration/framework/`:

| File | Role |
|------|------|
| `main.go` | `TestMain`, `TestMainWithTargetLabelSelector`, `TestMainWithServerSideApply`, `ApiserverConfig`; starts envtest and the metacontroller server |
| `fixture.go` | `Fixture`, `NewFixture`, `TearDown`, `Wait`, `CreateNamespace` |
| `crd.go` | `CreateCRD`, `CreateCRDWithSchema` (a CRD with an OpenAPI schema), `UnstructuredCRD` |
| `metacontroller.go` | `CreateCompositeController`, `CreateDecoratorController`, `CRDResourceRule` |
| `webhook.go` | `ServeWebhook` |
| `secret.go` | Secrets for the authorization suites |
| `finalizer.go` | `RunFinalizerCleanupOnDelete`, `RunFinalizerCleanupNotInOperation`; shared tests for the two controller kinds |
| `rolling_update.go` | `RunCompositeRollingUpdate`: a rolling update of three namespaced children. The `composite` and `composite_server_side_apply` suites share it. |
| `owned_field_drift.go` | `RunOwnedFieldDrift`: another client changes a label that Metacontroller applied with server-side apply. Metacontroller must set the label back (issue 1393). The two server-side apply suites share it. |
| `hook_owner_reference.go` | `RunHookOwnerReference`: the hook returns a child with an owner reference to the parent without `controller: true`. Metacontroller must give the child a controller reference, and later syncs must not change the child (issue 1412). The composite and decorator suites share it, with dynamic apply and with server-side apply. |
| `spec_change.go` | `RunSpecChangeCleanup`: the end-to-end test of the cleanup after a change of the parent resource. Both controller kinds share it. The unit tests in `pkg/controller/common/finalizer` and in the two `metacontroller_test.go` files cover the other rules. |

Pattern for a new test (see `test/integration/composite/composite_v2_test.go`):
```go
f := framework.NewFixture(t)
defer f.TearDown()

f.CreateNamespace(ns)
parentCRD, parentClient := f.CreateCRD("MyTestParent", apiextensions.NamespaceScoped)
childCRD, childClient := f.CreateCRD("MyTestChild", apiextensions.NamespaceScoped)

hook := f.ServeWebhook(func(body []byte) ([]byte, error) { /* decode request, build response */ })
f.CreateCompositeController("my-test", hook.URL, "", framework.CRDResourceRule(parentCRD), framework.CRDResourceRule(childCRD), nil)

err := f.Wait(func() (bool, error) { /* poll until the expected state */ })
```

Rules:
- Name a new test in the given-when-then format of unit tests:
  `Test<Feature>_when<Condition>_<expected>`. `<Feature>` is the behavior
  that the test examines, not a function. For example:
  `TestFinalizerCleanup_whenControllerIsDeleted_removesParentFinalizers`.
- Use a namespace and CRD kinds that are unique for each test. All tests in
  a suite share one apiserver.
- Poll with `f.Wait`. Do not use `time.Sleep`.
- Use `framework.SetMatchLabels` to set the selector of a parent object.
  Use `framework.SelectorLabel` as the label key.
- Put hook API v2 tests in a `_v2_test.go` file in the same directory. Do not
  make a new directory for v2.
- Make a new suite directory only if the test needs a different server
  configuration. Add a `TestMain(m *testing.M)` function in its test file that
  calls `framework.TestMain(m.Run)`, or a new variant from `framework/main.go`.
- All suites import `framework/`. After a framework change, run the full
  `make integration-test`.
- The suites install the CRDs from `manifests/production/`. After a type change,
  run `make generate_crds` before the tests.

## END-TO-END TESTS
- Each example has a Chainsaw test, `chainsaw-test.yaml`. Read
  [examples.md](examples.md).
- CI runs them on kind for each entry in `.github/config/kind-matrix-config.json`,
  with `manifests/dev` and `manifests/dev-ssa`.
- Local run on kind: `make e2e-kind`. Read [examples.md](examples.md).
- The `webhook-auth` test must not run on a production cluster.

## WHICH TESTS FOR WHICH CHANGE
| Change | Minimum tests |
|--------|---------------|
| Pure logic in one package | unit test in that package |
| Sync behavior, hooks, finalizers, selectors | unit test + integration test for composite and decorator |
| CRD type or schema | regenerate, then unit + integration |
| Helm chart | a values file in `deploy/helm/metacontroller/ci/`; CI runs `ct lint-and-install` |
| User-visible workflow | an example in `examples/` with a `chainsaw-test.yaml` |

## TRAPS
- The test client is a user in the `system:masters` group. This user passes
  all RBAC checks. RBAC errors do not show in integration tests.
- Do not use the same namespace name twice in one suite package. There is no
  namespace controller. A deleted namespace stays in the `Terminating` phase.
  If you create a namespace with the same name again, the operation fails.
- Envtest sets high client limits (QPS and Burst) on its `rest.Config`. The
  framework sets the limits of the metacontroller server to the defaults of
  the `--client-go-qps` and `--client-go-burst` flags. The helper clients of
  the tests keep the high limits. If you change these flag defaults, change
  the values in `framework/main.go` too.
- The garbage collector does not run. An integration test cannot check that
  Kubernetes deletes a child object through its `ownerReferences` after the
  parent is deleted. Check that the child has the correct `ownerReferences`.
  Use an end-to-end test on kind to check the cascading deletion.
- The framework disables the metrics server of metacontroller
  (`MetricsEndpoint` is `"0"`). An integration test cannot read metrics. Use a
  unit test for metrics.
- The framework waits for the first discovery refresh before the tests start.
  Discovery finds a new CRD only after the next refresh. `f.CreateCRD` waits
  for it. If you create a CRD in a different way, wait with `f.Wait`.
- `-parallel 1` is intentional. Do not add `t.Parallel()` to integration tests.
- `test/integration/hack/bin/` keeps the binaries of old envtest versions.
  You can delete the directory. `make test-setup` downloads the binaries again.
