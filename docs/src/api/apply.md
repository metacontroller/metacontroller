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

Before a CompositeController manages the children, it adopts matching
orphans. An orphan is an object without a controller owner reference. A
matching orphan matches the label selector of the parent. Server-side apply
does not change this adoption. A DecoratorController does not adopt orphans.

After the adoption, Metacontroller sees only the children that the parent
owns. Sometimes it does not see a desired child. Then it sends a create
request. It does not send a server-side apply patch. A forced patch can change
an object that already exists.

Sometimes an object with the name of the desired child already exists, but
the parent does not own it. For example, the object does not match the label
selector, or another controller owns it. Then the create request gets an
AlreadyExists error. Metacontroller does not change this object. It does not
add an owner reference. Dynamic apply works the same way. Issue
[#1383](https://github.com/metacontroller/metacontroller/issues/1383) gives
more information.

Each desired child must have a `metadata.name`. Server-side apply does not
support `metadata.generateName`. Metacontroller returns an error for a desired
child without a name. It does not create this child.

#### Managed Fields After the Create

The API server records the fields of a create request in a `managedFields`
entry. This entry has the `Update` operation. Server-side apply does not
remove a field that another entry also owns. Thus Metacontroller sends a
second request after the create. This JSON patch moves the fields of the
`Update` entry into the `Apply` entry of Metacontroller. Then the next
server-side apply can remove a field that the hook no longer returns.

The JSON patch contains the `resourceVersion` of the child as a precondition.
If another client changed the child, the API server returns a Conflict error.
Then Metacontroller reads the child again and sends the JSON patch again. It
does not change an object with a different UID. If the content of the child
changed after the create, Metacontroller does not store a cache entry. Then
the next sync examines the child.

The create request has a different field manager. Its name is the server-side
apply field manager with the suffix `-create`. The default is
`metacontroller-create`. Sometimes the JSON patch fails. Then the sync fails,
and the child keeps the `Update` entry of `metacontroller-create`. The next
sync sees the child. It sends the JSON patch again before it updates the
child. Metacontroller does not move other `Update` entries. For example, an
`Update` entry of `metacontroller` from dynamic apply does not change.

The `Update` entry can also contain fields with default values. The API
server sets these values during the create. After the JSON patch,
Metacontroller owns these fields. Sometimes the desired child does not contain
these fields. Then the next server-side apply that changes the child removes
them. After that, the API server sets the default values again.

#### Permissions for the Create

The create of a child with server-side apply needs these verbs on the child
resource:

- `create` for the create request.
- `patch` for the JSON patch of the managed fields, and for server-side apply.
- `get` to read the child again after a Conflict error.

The default ClusterRole of the Helm chart and of the manifests in
`manifests/production` gives all verbs on all resources. If you use a custom
role, make sure that it gives these verbs. Without `get`, the JSON patch fails
after a Conflict error. Then the next sync tries the JSON patch again.

### Recreate Update Methods with Server-Side Apply

With the `Recreate` and `RollingRecreate` update methods, Metacontroller does
these steps for each child that exists:

1. It sends a server-side apply dry-run request with the desired child. The
   request is an update of the existing child. It contains the
   `resourceVersion` of the observed child. The API server does not save the
   result.
2. It compares the result of the dry-run with the observed child. If they are
   equal, Metacontroller does not change the child.
3. If they are different, Metacontroller sends a create dry-run request with
   the desired child of this sync. The API server first validates the object.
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

If the child changes after Metacontroller reads it, the API server returns a
Conflict error for the dry-run or for the delete. Metacontroller does not
delete the child. It tries the sync again after a delay.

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

Metacontroller does not send the create dry-run for an Invalid error if the
desired child did not change since Metacontroller created or applied the
child. Then the hook did not change an immutable field. A desired child that
the API server rejected, or that the `OnDelete` method did not apply, does not
count. The Invalid error
can come from a mutating admission webhook (see below). Metacontroller keeps
the child. It does not try again until the desired child changes, or until the
generation of the child changes. Metacontroller keeps the last desired child
in memory only. After a restart, Metacontroller does not know the last
desired child. Then an Invalid error causes the create dry-run of step 3, and
Metacontroller can recreate the child one time.

This rule has a limit. Metacontroller cannot tell an Invalid error from a
webhook apart from an Invalid error that another client caused after the
create. Some fields of a Pod can change in only one direction. For example,
a client can lower `activeDeadlineSeconds`, but not raise it. If another
client lowers this field, the update dry-run cannot set the value of the hook
again. The desired child did not change, so Metacontroller keeps the child
with the lower value. Without this rule, Metacontroller also keeps such a
child, but each sync gives an error. Issue
[#1376](https://github.com/metacontroller/metacontroller/issues/1376) tracks
a better rule.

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
until the desired child changes, or until the generation of the child changes.
For a child kind with a generation, a change to only the labels, annotations,
or status of the child does not cause a new try. Some kinds have no
generation, for example a ConfigMap. For these kinds, each change of the
child causes a new try. A new UID of the child or a restart of Metacontroller
also causes a new try. In a rolling update, the rollout check sends its own
dry-run. The check runs for a child on the latest revision while the rollout
waits to move another child. Assume that this dry-run succeeds and shows a
change, or returns an Invalid error that causes a recreate. This can occur
after a change of the admission policy. Then the same sync also causes a new
try.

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

- If the field is mutable, the result is different from the observed child.
  Metacontroller deletes the child, and the webhook changes the new child
  again. This can occur again each time the generation of the child changes.
- If the field is immutable, the API server returns Invalid. Metacontroller
  keeps the child if the desired child did not change since the last apply.
  After a restart, Metacontroller can recreate the child one time.

Do not set a field in the desired child if a webhook changes this field on
create. Issue
[#1376](https://github.com/metacontroller/metacontroller/issues/1376) tracks
this risk.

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
