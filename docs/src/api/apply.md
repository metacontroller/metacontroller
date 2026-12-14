# Apply Semantics

This page describes how Metacontroller applies changes to managed resources. Historically, Metacontroller has used a dynamic apply approach, which emulates [`kubectl apply`](https://kubernetes.io/docs/reference/kubectl/generated/kubectl_apply/), particularly for working with CRDs.

Now, Metacontroller also supports Kubernetes server-side apply (SSA), which is the recommended approach for declarative resource management in Kubernetes. SSA enables better field ownership tracking and is the future of Kubernetes resource application.

Below, we explain the motivation behind Metacontroller's apply mechanisms and describe both dynamic apply and server-side apply, including their use cases and trade-offs.

[[_TOC_]]

## Motivation

This section explains why Metacontroller uses `apply` semantics.

As an example, suppose you create a simple Pod like this
with `kubectl apply -f`:

```yaml
apiVersion: v1
kind: Pod
metadata:
  name: my-pod
  labels:
    app: my-app
spec:
  containers:
    - name: nginx
      image: nginx
```

If you then read back the Pod you created with `kubectl get pod my-pod -o yaml`,
you'll see a lot of extra fields filled in that you never set:

```yaml
apiVersion: v1
kind: Pod
metadata:
  annotations:
    kubernetes.io/limit-ranger: 'LimitRanger plugin set: cpu request for container
      nginx'
  creationTimestamp: 2018-04-13T00:46:51Z
  labels:
    app: my-app
  name: my-pod
  namespace: default
  resourceVersion: "28573496"
  selfLink: /api/v1/namespaces/default/pods/my-pod
  uid: 27f1b2e1-3eb4-11e8-88d2-42010a800051
spec:
  containers:
  - image: nginx
    imagePullPolicy: Always
    name: nginx
    resources:
      requests:
        cpu: 100m
    terminationMessagePath: /dev/termination-log
    terminationMessagePolicy: File
[...]
```

These fields may represent materialized default values and other metadata
set by the API server, values set by built-in admission control or
external admission plugins, or even values set by other controllers.

Rather than sifting through all that to find the fields you care about,
`kubectl apply` lets you go back to your original, simple file,
and make a change:

```yaml
apiVersion: v1
kind: Pod
metadata:
  name: my-pod
  labels:
    app: my-app
    role: staging # added a label
spec:
  containers:
    - name: nginx
      image: nginx
```

If you try to `kubectl create -f` your updated file, it will fail because
you can't create something that already exists.
If you try to `kubectl replace -f` your updated file, it will fail because
it thinks you're trying to unset all those extra fields.

However, if you use `kubectl apply -f` with your updated file,
it will update only the part you changed (adding a label),
and leave all those extra fields untouched.

Metacontroller treats the desired objects you return from your
hook in much the same way (but with [some differences](#dynamic-apply),
such as support for strategic merge inside CRDs).
As a result, you should always return the short form containing
only the fields you care about, not the long form containing
all the extra fields.

This generally means you should use the same code path to update things
as you do to create them.
Just generate a full JSON object from scratch every time,
containing all the fields you care about,
and only the fields you care about.

Metacontroller will figure out whether the object needs to be created
or updated, and which fields it should and shouldn't touch in the case
of an update.

## Dynamic Apply

The biggest difference between kubectl's implementation of apply
and Metacontroller's is that Metacontroller can emulate strategic
merge inside CRDs.

For example, suppose you have a CRD with an embedded Pod template:

```yaml
apiVersion: ctl.enisoc.com/v1
kind: CatSet # this resource is served via CRD
metadata:
  name: my-catset
spec:
  template: # embedded Pod template in CRD
    metadata:
      labels:
        app: nginx
    spec:
      containers:
        - name: nginx
          image: nginx
          ports:
            - containerPort: 80
              name: web
```

You create this with apply:

```sh
kubectl apply -f catset.yaml
```

The promise of `apply` is that it will "apply the changes you’ve made, without overwriting any automated changes to properties you haven’t specified".

As an example, suppose some other automation decides to edit your Pod template
and add a sidecar container:

```yaml
apiVersion: ctl.enisoc.com/v1
kind: CatSet # this resource is served via CRD
metadata:
  name: my-catset
spec:
  template: # embedded Pod template in CRD
    metadata:
      labels:
        app: nginx
    spec:
      containers:
        - name: nginx
          image: nginx
          ports:
            - containerPort: 80
              name: web
        - name: sidecar
          image: log-uploader # fake sidecar example
```

Now suppose you change something in your local file and reapply it:

```sh
kubectl apply -f catset.yaml
```

Because `kubectl apply` doesn't support strategic merge inside CRDs,
this will completely replace the `containers` list with yours,
removing the `sidecar` container.
By contrast, if this had been a Deployment or StatefulSet,
`kubectl apply` would have preserved the `sidecar` container.

As a result, if a controller uses kubectl's apply implementation
with CRDs, that controller will fight against automation that tries
to add sidecar containers or makes other changes to lists of objects
that Kubernetes expects to be treated like associative arrays
(ports, volumes, etc.).

To avoid this fighting, and to make the experience of using CRDs beter match
that of native resources, Metacontroller uses an alternative implementation
of apply logic that's based on convention instead of configuration.

### Conventions

The main convention that Metacontroller enforces on apply semantics
is how to detect and handle "associative lists".

In Kubernetes API conventions, an associative list is a list of objects
or scalars that should be treated as if it were a map (associative array),
but because of limitations in JSON/YAML it looks the same as an ordered list
when serialized.

For native resources, `kubectl apply` determines which lists are associative
lists by configuration: it must have compiled-in knowledge of all the resources,
and metadata about how each of their fields should be treated.
There is currently no mechanism for CRDs to specify this metadata,
which is why `kubectl apply` falls back to assuming all lists are "atomic",
and should never be merged (only replaced entirely).

Even if there were a mechanism for CRDs to specify metadata for every field
(e.g. through extensions to OpenAPI),
it's not clear that it makes sense to _require_ every CRD author to do so
in order for their resources to behave correctly when used with `kubecl apply`.
One alternative that has been considered for such "schemaless CRDs" is to
establish a convention -- as long as your CRD follows the convention, you
don't need to provide configuration.

Metacontroller implements one such convention that empirically handles
many common cases encountered when embedding Pod templates in CRDs
(although it has [limitations](#limitations)),
developed by surveying the use of associative lists across the resources
built into Kubernetes:

- A list is detected as an associative list if and only if all of the
  following conditions are met:
  - All items in the list are JSON objects
    (not scalars, nor other lists).
  - All objects in the list have some field name in common,
    where that field name is one of the conventional merge keys
    (most commonly `name`).
- If a list is detected as an associative list, the conventional
  field name that all objects have in common (e.g. `name`) is used
  as the merge key.
  - If more than one conventional merge key might work,
    pick only one according to a fixed order.

This allows Metacontroller to "do the right thing" in the majority of cases,
without requiring advance knowledge about the resources it's working with --
knowledge that's not available anywhere in the case of CRDs.

### Limitations

A convention-based approach is necessarily more limiting than
the native apply implementation, which supports arbitrary per-field
configuration.
The trade-off is that conventions reduce boilerplate and lower the
barrier to entry for simple use cases.

This section lists some examples of configurations that the native
apply allows, but are currently not supported in Metacontroller's
convention-based apply.
If any of these are blockers for you,
please [file an issue](https://www.github.com/metacontroller/metacontroller/issues) describing your
use case.

- Atomic object lists
  - A list of objects that share one of the conventional keys,
    but should nevertheless be treated atomically (replaced rather than merged).
- Unconventional associative list keys
  - An associative list that doesn't use one of the conventional keys.
- Multi-field associative list keys
  - A key that's composed of two or more fields (e.g. both `port` and `protocol`).
- Scalar-valued associative lists
  - A list of scalars (not objects) that should be merged as if the
    scalar values were field names in an object.

## Server-Side Apply

Server-side apply (SSA) is a Kubernetes-native declarative update mechanism that allows clients (e.g., controllers) to send a full object definition to the API server, which then manages field ownership and performs merges. Since SSA is a new feature for Metacontroller, it's advisable to use it with caution - especially in production environments - until you fully understand its implications and field ownership model.

SSA provides several advantages over client-side apply:

- **Field Ownership Tracking**: The Kubernetes API server tracks which controller or user modified each field, preventing unintended overwrites.
- **Strategic Merging**: Unlike dynamic apply, SSA applies **strategic merges** even inside CRDs, similar to native Kubernetes resources.
- **Better Handling of Concurrent Updates**: SSA provides better conflict resolution when multiple controllers modify the same resource.

### How Metacontroller Uses Server-Side Apply

When enabled, Metacontroller will:

- Use the `apply` verb with `server-side=true` when updating managed objects.
- Allow multiple controllers to modify different fields of the same resource without conflicts.
- Automatically merge updates to associative lists like `containers`, `volumes`, and `ports` without deleting unexpected changes.

### Create of a Child with Server-Side Apply

Sometimes Metacontroller does not see a desired child. Then it sends a create
request. It does not send a forced server-side apply patch, because such a
patch can change an object that already exists.

Sometimes an object with the name of the desired child already exists, and
the parent does not own it. Then the create request gets an AlreadyExists
error. Metacontroller does not change this object, and it does not add an
owner reference. Dynamic apply works the same way. Issue
[#1383](https://github.com/metacontroller/metacontroller/issues/1383) gives
more information.

Metacontroller does not try the create again when the other object is
deleted. The next sync of the parent creates the child. A sync occurs when
the parent changes. It also occurs after the resync period
(`resyncPeriodSeconds`), after the delay in `resyncAfterSeconds` of the hook
response, and at the cache flush interval (`--cache-flush-interval`). Some of
these events can be off. With `ignoreStatusChanges` on the parent resource, a
change of only the status of the parent does not start a sync. With
`--cache-flush-interval=0`, `resyncPeriodSeconds` has no effect. It also has
no effect if it is not shorter than `--cache-flush-interval`. Issue
[#1403](https://github.com/metacontroller/metacontroller/issues/1403) tracks
a retry after AlreadyExists.

Each desired child must have a `metadata.name`. Server-side apply does not
support `metadata.generateName`. Metacontroller returns an error for a desired
child without a name.

The create request uses the field manager of server-side apply with the
suffix `-create`. The default is `metacontroller-create`. Do not use this name
in other clients. The API server accepts a field manager name of 128 bytes or
less. Thus the server-side apply field manager must have 121 bytes or less.
Otherwise Metacontroller does not start.

After the create, Metacontroller sends a JSON patch. The patch moves the
fields of the create to the `Apply` entry of Metacontroller in
`managedFields`. Then a later server-side apply can remove a field that the
hook no longer returns. The fields of the create can also contain default
values that the API server set. Metacontroller then owns these fields. A
later server-side apply that changes the child can remove them, and the API
server sets the default values again.

If the JSON patch fails, the next sync tries it again. Until the patch
succeeds, a field that the hook removes stays on the child. With the
`OnDelete` method, Metacontroller does not change the child, so it does not
send the patch.

The create of a child needs these verbs on the child resource:

- `create` for the create request.
- `patch` for the JSON patch and for server-side apply.
- `get` to read the child again after a Conflict error.
- `update` to adopt an orphan. Only a CompositeController adopts orphans.

### Update of an Observed Child with Server-Side Apply

The informer can show an old child. Another client can delete this child.
Then this client can create a different object with the same name.
Metacontroller must not change this different object.

Each server-side apply patch to an observed child contains the UID of the
observed child. The dry-run and apply requests of the Recreate methods also
contain the UID. The JSON patch that removes the last-applied annotation of
dynamic apply tests the UID first.

The API server does these checks:

- If the object with this name has a different UID, the API server rejects
  the patch with an `Invalid` error.
- If no object has this name, the API server rejects the server-side apply
  patch with a `Conflict` error. The patch does not create the deleted child
  again.

A later sync sees the current objects. A status change of the child does not
change the UID. Thus the patch works after a status change.

### Recreate Update Methods with Server-Side Apply

With the `Recreate` and `RollingRecreate` update methods, Metacontroller does
these steps for each child that exists:

1. It sends a server-side apply dry-run request with the desired child. The
   request is an update of the existing child. It contains the
   `resourceVersion` of the observed child. The API server does not save the
   result.
2. It compares the result of the dry-run with the observed child. If they are
   equal, Metacontroller does not delete the child. Then it compares the
   managed fields of Metacontroller in the result with the observed child.
   If they are equal, Metacontroller sends no other request. If they are
   different, Metacontroller applies the desired child in place (see below).
3. If the result of the dry-run is different from the observed child,
   Metacontroller checks the creation baseline (see below). If it matches,
   Metacontroller keeps the child. Otherwise, it sends a create dry-run
   request with the desired child of this sync. The API server first validates the object.
   Then it runs the validating admission. After that, it examines if the
   object exists. The old child still exists. Thus a valid desired child gets
   an AlreadyExists error.
4. If the create dry-run returns AlreadyExists, Metacontroller deletes the
   child. The delete request has two preconditions: the UID and the
   `resourceVersion` of the observed child.
5. On the next sync, Metacontroller calls the hook again and creates the
   child from the new desired child. Usually the hook returns the same desired
   child. If the hook returns a different child, no dry-run examined it before
   the delete. Sometimes another client creates an object with the same name
   after the delete. If this object is a matching orphan, a
   CompositeController adopts it as usual. Otherwise
   the create gets an AlreadyExists error, and Metacontroller does not change
   this object.

The in-place apply of step 2 is a server-side apply request. It also
contains the `resourceVersion` of the observed child. Usually it changes only
the managed fields. The admission webhooks run again for this request, and
they can change the child. The apply can also remove a field. This occurs if
only Metacontroller owns the field and the desired child does not contain it.
An example is the last-applied annotation of dynamic apply. After this apply,
the field manager of Metacontroller owns all fields of the desired child.
This includes a field that another field manager set to the same value
before. Thus Metacontroller finds a later change of such a field by another
client.

Admission can reject the in-place apply with a Forbidden, BadRequest, or
Invalid error. For example, a ValidatingAdmissionPolicy can allow only
dry-run requests, and it rejects with an Invalid error by default. The update
dry-run passed, so such an error does not come from the desired child. Then
Metacontroller keeps the child and logs the error. It does not own the fields
of the other field managers. Thus it does not find a later change of such a
field.

After such an error, Metacontroller stores a cache entry for the child. It
does not send the in-place apply again until one of these events occurs:

- The desired child changes.
- The generation of the child changes.
- Another client changes a field that Metacontroller applied.

For a child kind without a generation, each change of
the child causes a new try. A new UID of the child also causes a new try. A
change of the admission policy does not cause a new try. In this case, the
rollout check of a rolling update also does not cause a new try. The reason
is that the values of the child match the desired child. After you change the
policy, restart Metacontroller. Metacontroller keeps the cache in memory
only, so the restart removes the cache entry.

The child can change after Metacontroller reads it. Then the API server
returns a Conflict error for the dry-run, for the apply in step 2, or for the
delete.
Metacontroller does not delete the child. It tries the sync again after a delay.

If the update dry-run in step 1 or the delete in step 4 returns a NotFound
error, Metacontroller tries the sync again after a delay. The child can be
deleted, or the API server does not serve the API version of the child for a
short time. If the child is deleted, the next sync creates it.

The API server can reject the update dry-run with an Invalid error. For
example, the desired child changes an immutable field, such as the spec of a
Pod. An update cannot make this change, but a new child can. An Invalid error
can also come from a desired child that is not valid. Thus Metacontroller
sends the create dry-run of step 3. If the desired child is valid as a new
object, Metacontroller deletes the child (step 4) and creates it again
(step 5).

An update dry-run can differ from the live child after a mutating webhook
changed a field during creation. If the field is immutable, the dry-run
returns Invalid. For both results, Metacontroller checks the creation
baseline. It keeps the child if the desired child and the live fields
owned by Metacontroller still match the baseline.

Metacontroller records a baseline for `Recreate` and `RollingRecreate`.
It first creates the child and moves the managed fields to the Apply entry.
If the move fails or the child changes during the move, it skips the baseline.
Otherwise, it writes the `metacontroller.io/ssa-recreate-baseline` annotation.
One hash identifies the desired child.
A second hash covers all field paths and values that Metacontroller owned at creation.

An admission webhook can change an owned field when Metacontroller adds the annotation.
If the fields matched the baseline before the write, Metacontroller updates the second hash once.
It uses the values that the API server returned for that write.
Configure webhooks to leave these fields unchanged on subsequent annotation updates.

Metacontroller uses HMAC-SHA256 to authenticate the annotation.
The check covers both hashes, the child UID and API version, the parent UID,
and the field manager. A client that can edit the child cannot change these
values without the key.

To keep the baseline across restarts, set `METACONTROLLER_RECREATE_HMAC_KEY`
from a Kubernetes Secret. Use the same key for all replicas.
For example, store the output of `openssl rand -hex 32` in the Secret.
Restrict access to the Secret. The key must contain at least 32 bytes.
With Helm, add this entry to `env` in your values file.

```yaml
env:
  - name: METACONTROLLER_RECREATE_HMAC_KEY
    valueFrom:
      secretKeyRef:
        name: metacontroller-recreate
        key: hmac-key
```

Without this setting, each process generates a random key at startup.
A restart or a key change then makes the old annotation fail verification.
A failed check can cause a one-time replacement when the dry-run differs
or returns Invalid.

A change to the desired child or an owned field can cause replacement.
For example, another client can lower a Pod's `activeDeadlineSeconds`.
An update cannot raise the value again.
Metacontroller detects the change and sends a create dry-run before deletion.
For a collection, it excludes fields that another manager owns in the same API version.
It compares the remaining fields with the baseline.
It cannot use ownership paths from another API version for this comparison.

Children created before this change can have no baseline. A child can also
lack a baseline if the annotation write fails or Metacontroller stops before the write.
Metacontroller treats an annotation from an older baseline format as a missing baseline.
Metacontroller keeps the pending baseline in memory for up to three retries
after a temporary write error.
When a child has no baseline, the existing dry-run rules apply. For an
Invalid result, Metacontroller keeps a child if its memory cache shows that
the desired child did not change since the last apply. A restart clears this
cache. The first reconcile with a differing dry-run or an Invalid result
can then replace the child if a create dry-run passes. The replacement can
record a new baseline.

If the create dry-run in step 3 returns an Invalid, BadRequest, or Forbidden
error, Metacontroller does not delete the child. It logs the error and tries
the sync again after a delay. The old child stays until the hook returns a
valid child. Other errors from the create dry-run also keep the child.
The old child exists during the create dry-run, so the create dry-run can
exceed a full `ResourceQuota`. Usually the delete gives the quota back. Thus
for a Forbidden error from the `ResourceQuota` admission plugin about an
exceeded quota, Metacontroller deletes the child. Metacontroller does not
calculate the quota. If the desired child uses a different quota than the old
child, the delete does not give quota back. An example is a Pod that moves to
a different priority class. Then the create after the delete fails, and the
child stays deleted until the quota has space.

If the API server rejects the update dry-run with a BadRequest or Forbidden
error, Metacontroller does not delete the child. It logs the error. An
admission webhook can return such an error. Metacontroller does not try again
until one of these events occurs:

- The desired child changes.
- The generation of the child changes.
- Another client changes a field that Metacontroller applied.

For a child kind with a generation, a change to only the status of the child
usually does not cause a new try. A custom resource without a status
subresource is an exception. For such a resource, a change to the status also
increments `metadata.generation`. Thus each status change can cause a new
update dry-run. A change to a label, an annotation, a
finalizer, or an owner reference causes a new try only if Metacontroller
applied this field. Some kinds have no generation, for example a ConfigMap.
For these kinds, each change of the child causes a new try. A new UID of the
child or a restart of Metacontroller also causes a new try. A change of the
admission policy alone does not cause a new try. Only the rollout check of a
rolling update can find this change. The rollout check examines only the child
kinds that use the `RollingInPlace` or `RollingRecreate` method. It examines a
child on the latest revision while the rollout waits to move another child. It
sends its own dry-run. These results of the dry-run cause a new try in the
same sync:

- The dry-run succeeds and shows a change.
- For `RollingRecreate`, the dry-run returns an Invalid error that causes a
  recreate.
- For `RollingRecreate`, the dry-run is equal to the child, but it changes the
  managed fields of Metacontroller.

For the other update methods, the rollout check does not occur. After you
change the policy, restart Metacontroller. The restart removes the cache
entry.

The new child contains only the fields of the desired child. It does not keep
the fields that other field managers set on the old child. The update dry-run
in step 1 merges these fields into the result. Thus the update dry-run can
pass when the desired child alone is not valid. The create dry-run in step 3 sends
only the desired child. Thus it finds a missing required field before the
delete. Make sure that your hook returns a complete, valid child for these
update methods.

Be careful with a mutating admission webhook that changes a child only on
create, for example a sidecar injector. The API server records the managed
fields before the webhook runs. Thus a field that the webhook adds has no
field manager, and the update dry-run keeps it. But if the webhook changes the
value of a field that the desired child also sets, the field manager of
Metacontroller owns this field. Then the update dry-run sets the field back to
the desired value:

- If the field is mutable, the update dry-run can return a different value.
- If the field is immutable, the update dry-run can return Invalid.

The create baseline lets Metacontroller keep the child in both cases while
the desired child and its admitted owned fields stay the same. See
[#1376](https://github.com/metacontroller/metacontroller/issues/1376).

### Example of Server-Side Apply

Instead of performing a full replacement, SSA updates only the fields specified:

```yaml
apiVersion: v1
kind: Pod
metadata:
  name: my-pod
  labels:
    app: my-app
    role: staging # added a label
spec:
  containers:
    - name: nginx
      image: nginx
```

When applied using SSA, Kubernetes ensures that fields like `resourceVersion`, `creationTimestamp`, and dynamically added containers (e.g., sidecars) **remain untouched**, unlike dynamic apply which would overwrite lists.

### Comparison: Dynamic Apply vs. Server-Side Apply

| Feature               | Dynamic Apply                       | Server-Side Apply (SSA)           |
| --------------------- | ----------------------------------- | --------------------------------- |
| Merging of CRD fields | Uses conventions (e.g., `name` key) | Full strategic merge support      |
| Field ownership       | Not explicitly tracked              | Kubernetes tracks field ownership |
| Concurrent updates    | Risk of overwriting fields          | Controlled conflict resolution    |
| Associative lists     | Convention-based merging            | Kubernetes-native merging         |
| Performance           | Fast (no API tracking)              | Slightly higher API overhead      |

### Enabling Server-Side Apply

To enable SSA in Metacontroller, configure the controller with:

```sh
--apply-strategy=server-side-apply
```

This setting ensures Metacontroller applies resources using Kubernetes-native [`server-side-apply`](https://kubernetes.io/docs/reference/using-api/server-side-apply) rather than dynamic apply.

## Future Direction

Previously, Metacontroller relied solely on a custom **dynamic apply** implementation to handle strategic merges within CRDs. However, with the introduction of Kubernetes **server-side apply (SSA)**, Metacontroller now supports SSA as a preferred alternative.

While **dynamic apply** remains available for compatibility, SSA is the recommended method for most use cases because it provides **native field ownership tracking**, **strategic merging**, and **better concurrency handling**.
