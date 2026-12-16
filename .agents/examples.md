# EXAMPLES AND END-TO-END TESTS (`examples/`)

Each subdirectory is an example controller that you can run: a webhook, the
manifests, and an end-to-end (e2e) test for a live cluster. CI runs these
tests with [Chainsaw](https://kyverno.github.io/chainsaw/). Chainsaw is a tool
for e2e tests on Kubernetes. You write each test as YAML.

## LAYOUT OF ONE EXAMPLE
```
examples/<name>/
├── README.md
├── chainsaw-test.yaml  # e2e test
├── manifest/           # controller object + hook server (Python standard library, Jsonnet, or Node.js)
└── v1/                 # kustomize overlay with `bases: ../manifest`
```

`catset/` and `bluegreen/` also have `api/` (Go types) and a `Makefile`.
`nodejs/` is not an example. It is the image source for the Node.js hook server.
`_templates/` is not an example. It has the files that more than one test uses.

## WHERE TO LOOK
| Task | Location |
|------|----------|
| Shared Chainsaw configuration (timeouts, parallel tests, logs on failure, report) | `examples/.chainsaw.yaml` |
| Install the controller of an example | `_templates/install-controller.yaml` (step template; binding `kustomization`, default `v1`) |
| Examples with Go types for the CRD | `catset/`, `bluegreen/` |
| Webhook authorization (TLS, basic, bearer) | `webhook-auth/`; needs `openssl` |
| Secret and ConfigMap propagation | `secretpropagation/`, `configmappropagation/`, `globalconfigmap/` |
| Jsonnet hooks | `service-per-pod/`, `service-per-pod-v2/` |
| Update strategies and rollouts | `update-strategy/`, `bluegreen/`, `catset/` |
| Hook API v2 | directories with the `-v2` suffix |

## RUN
The tests need a live cluster with metacontroller installed and `kubectl`
configured. No test runs offline. `mise install` installs Chainsaw.

Run all tests on a local kind cluster. The targets do the same steps as CI:

```bash
make e2e-kind                    # create the cluster, build and install Metacontroller, run all tests
make e2e-kind VARIANT=dev-ssa    # use manifests/dev-ssa
make e2e-kind CHAINSAW_TESTS="bluegreen catset"
make kind-down                   # delete the cluster
```

| Target | What it does |
|--------|--------------|
| `kind-up` | Creates the kind cluster `metacontroller` (`KIND_CLUSTER`). The node image is the last one in `.github/config/kind-matrix-config.json` (`KIND_NODE_IMAGE`). If the cluster exists, it only adds the context `kind-$(KIND_CLUSTER)` to the kubeconfig when the context is not there. |
| `kind-deploy` | Runs `make image` (this also runs the code generators), loads the image into kind, applies `manifests/$(VARIANT)`, and restarts Metacontroller. |
| `e2e-kind` | `kind-up`, `kind-deploy`, then `e2e-chainsaw` with `CHAINSAW_KUBE_CONTEXT=kind-$(KIND_CLUSTER)`. The tests use only the kind context. |
| `kind-down` | Deletes the kind cluster. |

To run the tests against another cluster, use the current kubectl context:

```bash
make e2e-chainsaw                                    # all tests
make e2e-chainsaw CHAINSAW_TESTS="bluegreen catset"  # some tests
make e2e-chainsaw CHAINSAW_ARGS="--exclude-test-regex chainsaw/prometheus-monitoring"
```

CI runs all tests for each entry in `.github/config/kind-matrix-config.json`,
and keeps the JUnit report.

## HOW THE TESTS RUN
- Each test gets a new namespace. A namespaced object without a namespace goes
  there. Chainsaw deletes the objects that a test applied, and then the
  namespace, in the reverse order.
- Tests with `concurrent: false` run first, one at a time. Then the other tests
  run in parallel (`parallel` in `.chainsaw.yaml`).
- When a test fails, Chainsaw shows the logs of all Pods in the `metacontroller`
  namespace and the events of the test namespace.
- A script gets the test namespace in `$NAMESPACE`. Give `-n` to each `kubectl`
  command in a script.

## RULES
- Set `concurrent: false` on a test that changes the Metacontroller
  StatefulSet. Also set it on tests that install objects with the same names
  (`service-per-pod` and `service-per-pod-v2`).
- Use the `install-controller` step template to install a controller.
- Python hooks use only the standard library (`http.server`). Do not add a web
  framework or a third-party package.
- `v1/crdv1.yaml` in `catset/` and `bluegreen/` is generated from the Go types
  in `api/`. Edit the types and run `make generate_crds` in that directory. Do
  not edit the YAML.
- A new example needs `README.md`, `manifest/`, `v1/`, `chainsaw-test.yaml`, and
  a line in `docs/src/examples.md`.
- `.golangci.yaml` excludes `examples/`. `make unit-test` excludes it too.

## TRAPS
- The Chainsaw `apply` operation does not read kustomize directories. The
  `install-controller` template runs `kubectl apply -k` in a script.
- A Chainsaw `patch` is a merge patch. A merge patch replaces a full list, for
  example `metadata.finalizers`. Use a `script` with `kubectl patch --type=json`
  to add one item to a list.
- The Chainsaw `delete` operation waits until no object has the name. If the
  controller creates the child again with the same name, the operation does not
  stop. Use a script with `kubectl delete --wait=true`. It waits for the old
  object only (by UID).
- Chainsaw does not expand YAML anchors (`&name`, `*name`) unless you give
  `--remarshal`. Do not use anchors.
- In JMESPath, `!` binds more strongly than `.`. `(!data."x")` is `(!data)."x"`,
  which is always null. Write `(!(data."x"))`.
- In the cleanup of one step, Chainsaw first deletes the objects of the
  `apply` operations. Then it runs the `cleanup` operations. Chainsaw
  registers the cleanup of a step when the step starts. It runs the cleanups
  of the steps in the reverse order. Thus, to run a cleanup operation before
  the deletion (for example, to remove finalizers), put it in a later step.
- Directly after the create, a CRD can have `status.conditions: null`. Then
  `kubectl wait --for=condition=Established` fails at once with
  `.status.conditions accessor error`. It does not wait. The install template
  tries again only for this error.
- A list in an assertion must match in full: the same length and the same
  items.
- Chainsaw does not create the report directory. `make e2e-chainsaw` creates it.
- The `webhook-auth` test must not run on a production cluster.
- The `catset` and `bluegreen` Makefiles set `CODE_GENERATOR_VERSION`, but they
  install `controller-gen@latest`. The pin has no effect, and the generated
  output can change between runs.
