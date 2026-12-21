# DecoratorController

DecoratorController is an API provided by Metacontroller, designed to facilitate
adding new behavior to existing resources. You can define rules for which
resources to watch, as well as filters on labels and annotations.

This page is a detailed reference of all the features available in this API.
See the [Create a Controller](../guide/create.md) guide for a step-by-step walkthrough.

[[_TOC_]]

## Example

This [example DecoratorController](../examples.md#decoratorcontroller)
attaches a Service for each Pod belonging to a StatefulSet,
for any StatefulSet that requests this behavior through a set of
annotations.

```yaml
apiVersion: metacontroller.k8s.io/v1alpha1
kind: DecoratorController
metadata:
  name: service-per-pod
spec:
  resources:
  - apiVersion: apps/v1
    resource: statefulsets
    annotationSelector:
      matchExpressions:
      - {key: service-per-pod-label, operator: Exists}
      - {key: service-per-pod-ports, operator: Exists}
  attachments:
  - apiVersion: v1
    resource: services
  hooks:
    sync:
      webhook:
        url: http://service-per-pod.metacontroller/sync-service-per-pod
        timeout: 10s
```

## Spec

[spec]: #spec

A DecoratorController `spec` has the following fields:

| Field | Description |
| ----- | ----------- |
| [`resources`](#resources) | A list of resource rules specifying which objects to target for decoration (adding behavior). |
| [`attachments`](#attachments) | A list of resource rules specifying what this decorator can attach to the target resources. |
| [`resyncPeriodSeconds`](#resync-period) | How often, in seconds, you want every target object to be resynced (sent to your hook), even if no changes are detected. |
| [`hooks`](#hooks) | A set of lambda hooks for defining your controller's behavior. |

## Resources

Each DecoratorController can target one or more types of resources.
For every object that matches one of these rules, Metacontroller will
call your [sync hook](#sync-hook) to ask for your desired state.

Each entry in the `resources` list has the following fields:

| Field                                        | Description                                                                                                                                                                            |
|----------------------------------------------|----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| `apiVersion`                                 | The API `<group>/<version>` of the target resource, or just `<version>` for core APIs. (e.g. `v1`, `apps/v1`, `batch/v1`)                                                              |
| `resource`                                   | The canonical, lowercase, plural name of the target resource. (e.g. `deployments`, `replicasets`, `statefulsets`)                                                                      |
| [`labelSelector`](#label-selector)           | An optional label selector for narrowing down the objects to target.                                                                                                                   |
| [`annotationSelector`](#annotation-selector) | An optional annotation selector for narrowing down the objects to target.                                                                                                              |
| `ignoreStatusChanges`                        | An optional field through which status changes can be ignored for reconcilation. If set to `true`, only spec changes or labels/annotations changes will reconcile the parent resource. A change of the owner references also starts a sync, because it can change the result of `deleteParent`. |
| `allowDeleteParent`                          | Optional. The default is `false`. If `true`, the sync hook can ask Metacontroller to delete the target object with `deleteParent`. See [Delete the parent](#delete-the-parent).                             |

### Label Selector

The `labelSelector` field within a [resource rule](#resources) has the following subfields:

| Field | Description |
| ----- | ----------- |
| `matchLabels` | A map of key-value pairs representing labels that must exist and have the specified values in order for an object to satisfy the selector. |
| `matchExpressions` | A list of [set-based requirements] on labels in order for an object to satisfy the selector. |

This label selector has the same format and semantics as the selector in
built-in APIs like Deployment.

If a `labelSelector` is specified for a given resource type,
the DecoratorController will ignore any objects of that type
that don't satisfy the selector.

If a resource rule has both a `labelSelector` and an `annotationSelector`,
the DecoratorController will only target objects of that type that satisfy
*both* selectors.

[set-based requirements]: https://kubernetes.io/docs/concepts/overview/working-with-objects/labels/#resources-that-support-set-based-requirements

### Annotation Selector

The `annotationSelector` field within a [resource rule](#resources) has the following subfields:

| Field | Description |
| ----- | ----------- |
| `matchAnnotations` | A map of key-value pairs representing annotations that must exist and have the specified values in order for an object to satisfy the selector. |
| `matchExpressions` | A list of [set-based requirements] on annotations in order for an object to satisfy the selector. |

The annotation selector has an analogous format and semantics to the
[label selector](#label-selector) (note the field name `matchAnnotations`
rather than `matchLabels`).

If an `annotationSelector` is specified for a given resource type,
the DecoratorController will ignore any objects of that type
that don't satisfy the selector.

If a resource rule has both a `labelSelector` and an `annotationSelector`,
the DecoratorController will only target objects of that type that satisfy
*both* selectors.

## Attachments

This list should contain a rule for every type of resource
your controller wants to attach to an object of one of the
[targeted resources](#resources).

Unlike [child resources in CompositeController](./compositecontroller.md#child-resources),
attachments are *not* related to the target object through
labels and label selectors.
This allows you to attach arbitrary things (which may not have any labels)
to other arbitrary things (which may not even have a selector).

Instead, attachments are only connected to the target object
through owner references, meaning they will get cleaned up
if the target object is deleted.

Each entry in the `attachments` list has the following fields:

| Field | Description |
| ----- | ----------- |
| `apiVersion` | The API `group/version` of the attached resource, or just `version` for core APIs. (e.g. `v1`, `apps/v1`, `batch/v1`) |
| `resource`   | The canonical, lowercase, plural name of the attached resource. (e.g. `deployments`, `replicasets`, `statefulsets`) |
| [`updateStrategy`](#attachment-update-strategy) | An optional field that specifies how to update attachments when they already exist but don't match your desired state. **If no update strategy is specified, attachments of that type will never be updated if they already exist.** |
| [`ignoreStatusChanges`](#ignore-attachment-status-changes) | An optional field. If it is `true`, a change of only the `status` of an attachment of this type does not start a sync. This field is not the same as `ignoreStatusChanges` of a resource in `resources`. |

The sync hook must return only objects of the resources in this list.
An attachment must also obey the scope rules.
Metacontroller records `Warning` events when an attachment breaks a rule.
The event reason is `InvalidChild`.
Metacontroller records one event on the parent and one event on the DecoratorController.
A future version of Metacontroller will not apply such objects.
See [Invalid children](../guide/best-practices.md#invalid-children).

### Ignore Attachment Status Changes

Each update of an attachment object starts a sync of its target object. This also
occurs when only the `status` of the attachment changes. Some controllers write the
`status` often. For example, the HorizontalPodAutoscaler controller
writes the `status` of each HPA when its metrics change.

Set `ignoreStatusChanges: true` in a rule to stop these syncs. Then a sync
does not start when the old and the new attachment object are different only in
these fields:

- `status`
- `metadata.resourceVersion`
- `metadata.managedFields`

All other changes start a sync, for example a change of `spec`, `data`,
labels, annotations, finalizers, or owner references. Create and delete
events always start a sync.

Do not set this field if your `sync` hook reads the `status` of these
attachments. For example, a hook that copies `readyReplicas` of a Deployment to the
target object `status` needs the status changes. If you set the field, the hook
sees a new attachment `status` only at the next sync or resync. Thus, a target
object `status` that the hook makes from the attachment `status` can be old
until then.

In some cases, the field has no effect. This is safe. Examples:

- A kind has no `status`, for example `ConfigMap`, `Secret`, or
  `ServiceAccount`. Each change of these objects starts a sync.
- A kind writes status data outside `status`. For example, the `autoscaling/v1`
  HPA writes conditions and metrics into annotations. Use `autoscaling/v2`.
  Other examples are `Endpoints`, `EndpointSlice`, and `Lease`.
- A custom resource has no status subresource. Then a change of `status` also
  increments `metadata.generation`.

Status changes of [related objects](./customize.md) still start a sync.

Helm does not upgrade the CRDs in the `crds/` directory of a chart. If the
cluster has old CompositeController or DecoratorController CRDs, the API
server removes this field without a message. Then the field has no effect.
Apply the new CRDs before you use this field.

### Attachment Update Strategy

Within each rule in the `attachments` list, the `updateStrategy` field
has the following subfields:

| Field | Description |
| ----- | ----------- |
| [`method`](#attachment-update-methods) | A string indicating the overall method that should be used for updating this type of attachment resource. **The default is `OnDelete`, which means don't try to update attachments that already exist.** |

### Attachment Update Methods

Within each attachment resource's `updateStrategy`, the `method` field can have
these values:

| Method | Description |
| ------ | ----------- |
| `OnDelete` | Don't update existing attachments unless they get deleted by some other agent. |
| `Recreate` | Immediately delete any attachments that differ from the desired state, and recreate them in the desired state. |
| `InPlace` | Immediately update any attachments that differ from the desired state. |

Note that DecoratorController doesn't directly support rolling update
of attachments because you can compose such behavior by attaching
a [CompositeController](./compositecontroller.md)
(or any other API that supports declarative rolling update,
like Deployment or StatefulSet).

## Resync Period

The `resyncPeriodSeconds` field in DecoratorController's `spec`
works similarly to the same field in
[CompositeController](./compositecontroller.md#resync-period).

## Hooks

Within the DecoratorController `spec`, the `hooks` field has the following subfields:

| Field | Description |
| ----- | ----------- |
| [`sync`](#sync-hook) | Specifies how to call your sync hook, if any. |
| [`finalize`](#finalize-hook) | Specifies how to call your finalize hook, if any. |
| [`customize`](./customize.md#customize-hook) | Specifies how to call your customize hook, if any. |

Each field of `hooks` contains [subfields][hook] that specify how to invoke
that hook, such as by sending a request to a [webhook][].

[hook]: ./hook.md
[webhook]: ./hook.md#webhook

### Sync Hook

The `sync` hook is how you specify which attachments to create/maintain
for a given target object -- in other words, your desired state.

Based on the DecoratorController [spec][], Metacontroller gathers up
all the resources you said you need to decide on the desired state,
and sends you their latest observed states.

After you return your desired state, Metacontroller begins to take action
to converge towards it -- creating, deleting, and updating objects as appropriate.

A simple way to think about your sync hook implementation is like a script
that generates JSON to be sent to [`kubectl apply`][kubectl apply].
However, unlike a one-off client-side generator, your script has access to
the latest observed state in the cluster, and will automatically get called
any time that observed state changes.

[kubectl apply]: https://kubernetes.io/docs/concepts/cluster-administration/manage-deployment/#kubectl-apply

#### Sync Hook Request

A separate request will be sent for each target object,
so your hook only needs to think about one target object at a time.

The body of the request (a POST in the case of a [webhook][])
will be a JSON object with the following fields:

| Field | Description |
| ----- | ----------- |
| `controller` | The whole DecoratorController object, like what you might get from `kubectl get decoratorcontroller <name> -o json`. |
| `object` | The target object, like what you might get from `kubectl get <target-resource> <target-name> -o json`. |
| `attachments` | An associative array of attachments that already exist. |
| `related` | An associative array of related objects that exists, if `customize` hook was specified. See the [`customize` hook](./customize.md#customize-hook) |
| `finalizing` | This is always `false` for the `sync` hook. See the [`finalize` hook](#finalize-hook) for details. |

Each field of the `attachments` object represents one of the types of
[attachment resources](#attachments) in your DecoratorController [spec][].
The field name for each attachment type is `<Kind>.<apiVersion>`,
where `<apiVersion>` could be just `<version>` (for a core resource)
or `<group>/<version>`, just like you'd write in a YAML file.

For example, the field name for Pods would be `Pod.v1`,
while the field name for StatefulSets might be `StatefulSet.apps/v1`.

For resources that exist in multiple versions, the `apiVersion` you specify
in the [attachment resource rule](#attachments) is the one you'll be sent.
Metacontroller requires you to be explicit about the version you expect
because it does conversion for you as needed, so your hook doesn't need
to know how to convert between different versions of a given resource.

Within each attachment type (e.g. in `attachments['Pod.v1']`), there is another
associative array that maps from the attachment's path to the JSON representation, 
like what you might get from `kubectl get <attachment-resource> <attachment-name> -o json`.

The format of the keys in this associative array depends on the hook `version`:

##### Hook Version v1 (RelativeObjectMap)

If the parent and attachment are of the same scope - both cluster or both namespace -
then the key is only the object's `.metadata.name`. If the parent is
cluster scoped and the attachment is namespace scoped, then the key will be of the
form `{.metadata.namespace}/{.metadata.name}`. This is to disambiguate between
two attachments with the same name in different namespaces. A parent may never
be namespace scoped while an attachment is cluster scoped.

##### Hook Version v2 (UniformObjectMap)

In v2, a uniform naming convention is used regardless of the parent's scope.
If the attachment resource is namespaced, the key will always be of the form 
`{.metadata.namespace}/{.metadata.name}`. If the attachment resource is 
cluster scoped, the key is only the object's `.metadata.name`.

For example, a Pod named `my-pod` in the `my-namespace` namespace could be
accessed as follows:

```js
// v1 (if parent is also in 'my-namespace')
request.attachments['Pod.v1']['my-pod']

// v2 (always)
request.attachments['Pod.v1']['my-namespace/my-pod']
```

Alternatively, if the parent resource is cluster scoped, the Pod in v1 would be
accessed as:

```js
request.attachments['Pod.v1']['my-namespace/my-pod']
```

Note that you will only be sent objects that are owned by the target
(i.e. objects you attached), not all objects of that resource type.

There will always be an entry in `attachments` for every [attachment resource rule](#attachments),
even if no attachments of that type were observed at the time of the sync.
For example, if you listed Pods as an attachment resource rule,
but no existing Pods have been attached, you will receive:

```json
{
  "attachments": {
    "Pod.v1": {}
  }
}
```

as opposed to:

```json
{
  "attachments": {}
}
```


Related resources, represented under `related` field, are present in the same form as `attachements`, 
but representing resources matching `customize` hook response for given `parent` object. 
Those object are not managed by controller, therefore are unmodificable, but you can use them to calculate `attachements`.
Some existing examples implementing this approach are :
* ConfigMapPropagation - makes copy of given ConfigMap in several namespaces.
* GlobalConfigMap - makes copy of given ConfigMap in every namespace.
* SecretPropagation - makes copy of given Secret in reach namespace satisfying label selector.

Please note, than when related resources is updated, `sync` hook is triggered again (even if `parent` object and `attachements` does not change) - and you can recalculate
children state according to fresh view of related objects.

#### Sync Hook Response

The body of your response should be a JSON object with the following fields:

| Field | Description |
| ----- | ----------- |
| `labels` | A map of key-value pairs for labels to set on the target object. |
| `annotations` | A map of key-value pairs for annotations to set on the target object. |
| `status` | A JSON object that will completely replace the `status` field within the target object. Leave unspecified or `null` to avoid changing `status`. |
| `attachments` | A list of JSON objects representing all the desired attachments for this target object. |
| `resyncAfterSeconds` | Set the delay (in seconds, as a float) before an optional, one-time, per-object resync. |
| `gracePeriodSeconds` | Optional. The grace period (in seconds, as an integer) for each attachment that Metacontroller deletes. See [Grace period for deleted attachments](#grace-period-for-deleted-attachments). |
| `deleteParent` | Optional. A request to delete the target object. Metacontroller refuses it if the resource rule does not have `allowDeleteParent: true`, or if the target object has a controller reference. See [Delete the parent](#delete-the-parent). |

By convention, the controller for a given resource should not
modify its own spec, so your decorator can't mutate the target's spec.

As a result, decorators currently cannot modify the target object except
to optionally set labels, annotations, and status on it.
Note that if the target resource already has its own controller,
that controller might ignore and overwrite any status updates you make.

The `attachments` field should contain a flat list of objects,
not an associative array.
Metacontroller groups the objects it sends you by type and name as a
convenience to simplify your scripts, but it's actually redundant
since each object contains its own `apiVersion`, `kind`, and `metadata.name`.

It's important to include the `apiVersion` and `kind` in objects
you return, and also to ensure that you list every type of
[attachment resource](#attachments) you plan to create in the
DecoratorController spec.

If the parent resource is cluster scoped and the child resource is namespaced,
it's important to include the `.metadata.namespace` since the namespace cannot
be inferred from the parent's namespace.

Any objects sent as attachments in the request that you decline to return
in your response list **will be deleted**.
However, you shouldn't directly copy attachments from the request into the
response because they're in different forms.

Instead, you should think of each entry in the list of `attachments` as being
sent to [`kubectl apply`][kubectl apply].
That is, you should [set only the fields that you care about](./apply.md).

Metacontroller adds a controller reference to the target object to each
attachment. A controller reference is the owner reference with
`controller: true`. You do not have to set it. If an attachment in the
response has an owner reference to the target object without
`controller: true`, Metacontroller replaces this owner reference with the
controller reference. Metacontroller keeps all other owner references.
Without the controller reference, Metacontroller does not see the attachment
in the next sync. Issue
[#1412](https://github.com/metacontroller/metacontroller/issues/1412) gives
more information.

Do not set `controller: true` on an owner reference to another object. An
object can have only one controller reference. The API server rejects an
attachment with two controller references.

You can optionally set `resyncAfterSeconds` to a value greater than 0 to request
that the `sync` hook be called again with this particular parent object after
some delay (specified in seconds, with decimal fractions allowed).
Unlike the controller-wide [`resyncPeriodSeconds`](#resync-period), this is a
one-time request (not a request to start periodic resyncs), although you can
always return another `resyncAfterSeconds` value from subsequent `sync` calls.
Also unlike the controller-wide setting, this request only applies to the
particular parent object that this `sync` call sent, so you can request
different delays (or omit the request) depending on the state of each object.

Note that your webhook handler must return a response with a status code of `200`
to be considered successful. Metacontroller will wait for a response for up to the
amount defined in the [Webhook spec](./hook.md#webhook).

##### Grace period for deleted attachments

You can optionally set `gracePeriodSeconds` to change the grace period that
Metacontroller uses when it deletes attachments.
The grace period is the time that Kubernetes gives an object to shut down
before Kubernetes removes the object.
It has the same meaning as `kubectl delete --grace-period`.

* The value is an integer number of seconds.
  It is not a float like `resyncAfterSeconds`.
* If you do not set the value, Metacontroller uses the default grace period of
  each object.
  For a Pod, this is `terminationGracePeriodSeconds`.
* A negative value is not valid.
  The sync fails with an error.
  Metacontroller does not use any part of the response.
* The value applies to all attachments that this response deletes.
  To use a different value for each attachment, delete the attachments in
  more than one response.
  For example, return `gracePeriodSeconds: 0` and `resyncAfterSeconds: 1`
  first.
  Then return a different value.
  Delete the attachments with the shortest grace period first.
* The value also applies to attachments that are already terminating and
  that are not in the response.
  If the value is shorter than the current grace period of the attachment,
  Metacontroller deletes the attachment again with the shorter value.
  A longer value has no effect.
  For example, response A deletes Pod X with the default of 30 seconds.
  Then response B deletes Pod Y with `gracePeriodSeconds: 0`.
  Metacontroller then also deletes Pod X at once.
* The update method `Recreate` does not use the value.
  When this method replaces an attachment, Metacontroller deletes the
  attachment with its default grace period.
* The value has no effect when Kubernetes garbage collection deletes the
  attachments.
  This occurs when you delete the parent object and the controller has no
  `finalize` hook.

**Warning:** For a Pod, `gracePeriodSeconds: 0` is a force delete.
The API server removes the Pod object at once.
The containers can continue to run on the node for a short time.
This also applies to Pods that are already terminating.
Do not use `0` for Pods that must not run as more than one copy at the same
time, for example the Pods of a StatefulSet.

##### Delete the parent

Set `deleteParent: true` in the sync hook response to ask Metacontroller to
delete the parent object (the target object of the sync hook).
This is a request, and Metacontroller can refuse it.
Use it for a parent that completed its work, or for a parent that is not
valid and cannot become valid.
With `resyncAfterSeconds`, you can delete a parent some time after it
finishes (see the example below).

A DecoratorController can select objects that other tools or teams own, for
example Pods or Namespaces.
For this reason, the delete is off by default.
To turn it on, set `allowDeleteParent: true` in the resource rule of the
parent. A resource rule is one item in `spec.resources`
(see [Resources](#resources)).
If more than one resource rule has the same API group and kind, each of
them must allow the delete.
Helm does not upgrade the CRDs in the `crds/` directory of a chart. If the
cluster has an old DecoratorController CRD, the API server removes
`allowDeleteParent` without a message, and Metacontroller does not delete the
parent. Apply the new CRDs before you use this field.

What Metacontroller does:

| Case | Result | Event |
|---|---|---|
| `finalize` call | Ignores `deleteParent`. | None |
| The parent has `metadata.deletionTimestamp` | Ignores `deleteParent`. | None |
| The parent has a controller reference, or the resource rule does not allow the delete | Does not delete the parent. Continues the sync with the other fields of the response. | `Warning` `ParentDeleteRefused` |
| The API server accepts the delete request | Does not apply `attachments`. Does not update the parent. | `Normal` `ParentDeleted` |
| The parent changed (conflict) | Does not apply the response. Syncs the parent again after a delay that increases after each failure, or at once when the parent changes again. | None |
| The parent is already gone | Does nothing. | None |
| Other error, for example no RBAC permission | Does not apply the response. Tries again. | `Warning` `SyncError` |

* A controller reference is the owner reference (an item in
  `metadata.ownerReferences`) with `controller: true`.
  It shows that a different controller owns the parent.
* Metacontroller deletes the parent only if it is the same version that
  Metacontroller read (same `metadata.uid` and `metadata.resourceVersion`).
  If the parent changed after Metacontroller read it, the API server refuses
  the delete.
  Then Metacontroller syncs the parent again, and the hook decides again with
  the new data.
* Metacontroller uses background propagation.
  Kubernetes deletes the attachments that have an owner reference to the parent
  after it removes the parent.
  Kubernetes does not delete a cluster-scoped attachment of a namespaced parent.
  Kubernetes also does not delete an attachment that has a different owner that
  still exists.
* Metacontroller records the events only on the parent.
  For a cluster-scoped parent, the event is in the `default` namespace.
* `deleteParent` must be a boolean.
  Older Metacontroller versions ignored this field in a v1 hook response.
  Now `true` asks Metacontroller to delete the parent, and a value that is
  not a boolean makes the hook call fail, also for a `finalize` call.
  If an old hook sends this field for a different purpose, remove it.
  The event recorder of Metacontroller merges events that are the same.
* If the controller has a `finalize` hook, Metacontroller calls it after the
  delete, as it does for all other deletes.
  See [Finalize Hook](#finalize-hook).
* In a `sync` call, Metacontroller deletes the parent before it reads
  `finalized`.
* The Metacontroller service account needs the `delete` permission on the
  parent resource. The default RBAC rules give it. If you change
  `clusterRole.rules` in the Helm chart, keep this permission.
* A tool that applies manifests again, for example a GitOps tool, can create
  a deleted parent again. Remove the parent from the source of the tool too.

Always return the usual fields together with `deleteParent`.
If Metacontroller refuses the delete and the response has no `attachments`,
Metacontroller deletes all attachments of the parent.

**Warning:** A delete of a Namespace deletes all objects in it. A delete of
a CRD deletes all its custom resources. Be careful when you set
`allowDeleteParent: true` for such resources.

###### Example: delete a parent some time after it finishes

Use `deleteParent` with `resyncAfterSeconds` to delete a parent some time
after it finishes.
This is like `ttlSecondsAfterFinished` of a Job.
You can use a different time for success and for failure.
The resource rule must have `allowDeleteParent: true`.

The status of the target object usually belongs to a different controller.
Also, the API server removes status fields that the schema does not declare.
For this reason, the hook below keeps the finish time in an annotation of
the parent.
The hook sets the annotation with the `annotations` field of the response.
Users and tools that can edit the parent can also change this annotation.
An earlier time makes Metacontroller delete the parent earlier.
If this is a risk, use an admission policy that allows only Metacontroller
to change the annotation.

```python
import math
import time

# The annotation that keeps the finish time, in seconds since the epoch.
FINISHED_AT = "example.com/finished-at"
# Time to keep a finished parent, in seconds, for each result.
TTL_SECONDS = {"Succeeded": 3600, "Failed": 86400}

def sync(parent, attachments):
    # Your own function. It reads the status of the target object.
    status = observed_status(parent, attachments)
    # Always return the usual fields. Metacontroller uses them if it
    # does not delete the parent.
    response = {"attachments": desired_attachments(parent)}
    ttl = TTL_SECONDS.get(status.get("phase"))
    if ttl is None:
        # Remove an old finish time. A null value removes the annotation.
        response["annotations"] = {FINISHED_AT: None}
        return response

    # Keep the finish time from an earlier sync.
    # Start again if the value is not a finite number.
    annotations = parent["metadata"].get("annotations") or {}
    try:
        finished_at = float(annotations[FINISHED_AT])
    except (KeyError, ValueError):
        finished_at = time.time()
    if not math.isfinite(finished_at):
        finished_at = time.time()
    # Annotation values must be strings.
    response["annotations"] = {FINISHED_AT: str(finished_at)}
    remaining = finished_at + ttl - time.time()
    if remaining <= 0:
        response["deleteParent"] = True
    else:
        response["resyncAfterSeconds"] = remaining
    return response
```

### Finalize Hook

If the `finalize` hook is defined, Metacontroller will add a finalizer to the
parent object, which will prevent it from being deleted until your hook has had
a chance to run and the response indicates that you're done cleaning up.

This is useful for doing ordered teardown of attachments, or for cleaning up
resources you may have created in an external system.
If you don't define a `finalize` hook, then when a parent object is deleted,
the garbage collector will delete all your attachments immediately,
and no hooks will be called.

In addition to finalizing when an object is deleted, Metacontroller will also
call your `finalize` hook on objects that were previously sent to `sync`
but now no longer match the DecoratorController's label and annotation selectors.
This allows you to clean up after yourself when the object has been updated to
opt out of the functionality added by your decorator, even if the object is not
being deleted.
If you don't define a `finalize` hook, then when the object opts out, any
attachments you added will remain until the object is deleted,
and no hooks will be called.

If the `finalize` hook is defined, Metacontroller also adds the finalizer
`metacontroller.io/parent-finalizer-cleanup` to the DecoratorController object.
When you delete the DecoratorController, Metacontroller stops the controller,
removes its finalizer from all objects of the resources in the spec, and
then lets the DecoratorController be deleted. Thus the delete command can take
some time when there are many parent objects. The cleanup removes the
finalizer from approximately `--client-go-qps` objects each second. This
[flag](../guide/configuration.md) sets the maximum number of requests that
Metacontroller sends to the API server each second. The cleanup and all
controllers share this limit.

If you change the parent resources of a DecoratorController, Metacontroller
removes the finalizer from the objects of the old resources. See
[Change of the parent resources](#change-of-the-parent-resources).

Metacontroller does not call your `finalize` hook during this cleanup.
Your attachments stay until the parent object is deleted.
A parent object that is already pending deletion and has no other finalizer
is deleted immediately, without a `finalize` call. The garbage collector then
deletes its attachments. If your `finalize` hook cleans up resources in an
external system, delete the parent objects before you delete the
DecoratorController.

Metacontroller must be in operation to do this cleanup. If it is not, the
DecoratorController stays pending deletion until Metacontroller starts again.
The same occurs in these conditions:

- You use `--target-label-selector` and no Metacontroller instance selects the
  DecoratorController, for example because you removed its label. Put the label
  back, or remove the finalizer manually.
- You go back to a Metacontroller version that does not have this cleanup.
  Remove the finalizer manually.

Delete your DecoratorController objects before you uninstall Metacontroller.
If you uninstall Metacontroller first, you must remove the finalizer from the
DecoratorController objects and from the parent objects manually. Until you do
that, the deletion of the Metacontroller CRDs does not complete.

If you use your own ClusterRole for Metacontroller, it must permit these
operations for the cleanup:

- `patch` on `compositecontrollers` and `decoratorcontrollers`
  (`metacontroller.k8s.io`). Without it, a DecoratorController that has a
  `finalize` hook does not start.
- `list` and `update` on the parent resources.
- `get` on `customresourcedefinitions` (`apiextensions.k8s.io`) and on
  `apiservices` (`apiregistration.k8s.io`). Metacontroller uses them only when
  a parent resource is not in the discovery data.

Without these permissions, the DecoratorController stays pending deletion, and
Metacontroller records a `SyncError` event on it.

The semantics of the `finalize` hook are mostly equivalent to those of
the [`sync` hook](#sync-hook).
Metacontroller will attempt to reconcile the desired states you return in the
`attachments` field, and will set labels and annotations as requested.
The main difference is that `finalize` will be called instead of `sync` when
it's time to clean up because the parent object is pending deletion.

Note that, just like `sync`, your `finalize` handler must be idempotent.
Metacontroller might call your hook multiple times as the observed state
changes, possibly even after you first indicate that you're done finalizing.
Your handler should know how to check what still needs to be done
and report success if there's nothing left to do.

Both `sync` and `finalize` have a request field called `finalizing` that
indicates which hook was actually called.
This lets you implement `finalize` either as a separate handler or as a check
within your `sync` handler, depending on how much logic they share.
To use the same handler for both, just define a `finalize` hook and set it to
the same value as your `sync` hook.

#### Change of the parent resources

Metacontroller keeps a record of the parent resources on the DecoratorController
object, in the annotation `metacontroller.io/parent-finalizer-cleanup-state`.
Metacontroller writes the record only if the DecoratorController object has the
finalizer `metacontroller.io/parent-finalizer-cleanup`. The object gets this
finalizer when it has a `finalize` hook. The finalizer stays if you remove the
hook later. The value is JSON:

```json
{
  "version": 1,
  "active": [{"apiVersion": "example.com/v1", "resource": "widgets"}],
  "removeParentFinalizerFrom": [{"apiVersion": "example.com/v1", "resource": "gadgets"}]
}
```

- `active` lists the parent resources that the running controller uses.
- `removeParentFinalizerFrom` lists the parent resources that left the spec.
  Their objects can still have the finalizer.

Metacontroller compares resources by API group and resource name. A change of
only the version in `apiVersion` does not remove the finalizer, because the
objects are the same. If the API server does not serve the version of an entry
any more, Metacontroller uses another served version of the same resource.

Two API groups can serve the same objects, for example `events` in the core
API group and in `events.k8s.io`. Metacontroller treats them as two resources.
If you change from one to the other, the cleanup removes the finalizer from
objects that the new controller uses. The new controller adds it again at its
next sync. Your `finalize` hook does not run for an object that is deleted
between these two steps.

When you remove a resource from `spec.resources`, Metacontroller does these
steps:

1. It moves the old resource from `active` to `removeParentFinalizerFrom` in
   the record. If the write of the record fails, the old controller
   continues, and Metacontroller tries again later.
2. It stops the controller and starts it again with the new spec.
3. It removes the finalizer `metacontroller.io/decoratorcontroller-<name>`
   from the objects of each resource in `removeParentFinalizerFrom`. When no
   object of a resource has the finalizer, it removes the resource from the
   list.

If the new controller cannot start, Metacontroller has already changed the
record and stopped the old controller. It tries the start again later. The
cleanup of the resources in `removeParentFinalizerFrom` continues.

The cleanup runs in slices of about 5 seconds, with 1 second between the
slices. Other controller objects reconcile between the slices. Like the
cleanup at deletion, it shares the `--client-go-qps` limit with all
controllers. A cleanup error does not stop the controller of the current
spec. Metacontroller records a `SyncError` event and tries again after
30 seconds.

If a person or a tool removes the annotation, Metacontroller writes it again
from the running controller. If Metacontroller restarts after the removal, it
writes the annotation from the current spec only. The resources that were in
`removeParentFinalizerFrom` are then not cleaned. Clean them as described in
[Objects from an earlier version](#objects-from-an-earlier-version).

##### The `finalize` hook and retired resources

Metacontroller does not call your `finalize` hook for the objects of a
resource that left the spec. To make a correct request, Metacontroller must
watch the attachments of these objects. The new controller does not watch them.
The results are:

- A resource in an external system that your hook deletes is not deleted.
- A parent object that has a deletion timestamp is deleted at once.
  The garbage collector then deletes its attachments.

Before you change the parent resources, delete the objects of the old
resource, or let your hook finish its work for them. Assume that your
external cleanup did not run.

##### Objects from an earlier version

Metacontroller does not know a resource that left the spec before this
version wrote the record. This occurs if you changed the spec before you
installed this version.

Do these steps:

1. Add the old resource to `spec.resources`.
2. Wait until the annotation shows the resource in `active`.
3. Remove the resource from `spec.resources` again. Metacontroller then moves
   it to `removeParentFinalizerFrom` and cleans it.

**Warning:** while the old resource is in the spec, Metacontroller watches it
and calls your `sync` hook for each object of the resource that matches the
selectors. Expect webhook calls and attachment changes during this time.

You can also add the old resource to `removeParentFinalizerFrom` in the
annotation, for example
`{"apiVersion": "example.com/v1", "resource": "widgets"}`. If the API of the
old resource does not exist any more, remove the finalizer from its objects
manually.

To remove the finalizer manually, use `kubectl edit <resource> <object>` and
delete the line of the finalizer `metacontroller.io/decoratorcontroller-<name>`
from `metadata.finalizers`.

Metacontroller can write the annotation while you edit it. Use `kubectl edit`,
because it rejects a write if the object changed after you read it. Do not
use `kubectl annotate --overwrite`. Or stop Metacontroller before you edit
the annotation.

##### Problems with the record

If discovery does not list the resource of an entry, Metacontroller asks for
the CRD of the resource:

- The CRD exists: Metacontroller keeps the entry and tries again later.
  Discovery can list the resource later.
- No CRD, and discovery lists the `apiVersion` but not the resource:
  Metacontroller removes the entry and records a `SyncError` warning event.
  The API exists and does not have the resource.
- No CRD, and the APIService of the `apiVersion` exists: Metacontroller keeps
  the entry and tries again later. This is an aggregated API, that is, an API
  that a separate API server serves. The server can be down for a short time,
  and its objects stay in that server.
- No CRD and no APIService: Metacontroller removes the entry and records a
  `SyncError` warning event. This occurs, for example, after a person deletes
  a CRD, or for a resource with a typo in its group. Kubernetes deletes all
  objects of a CRD before it deletes the CRD.

If a person deletes the APIService of an aggregated API during the cleanup,
Metacontroller removes the entry. When the API is available again, remove the
finalizer from its objects manually.

If the annotation is not valid JSON, has an unknown `version`, or has an entry
without `apiVersion` or `resource`, Metacontroller does not change the
annotation and does not remove a finalizer. It records a `SyncError` event.
The controller of the current spec continues, but a change of the spec waits.
You cannot delete the DecoratorController until you repair the annotation.
Repair the JSON, or remove the annotation. If you remove it, clean the
resources that were in `removeParentFinalizerFrom` as described above.

The total size of all annotations of an object must not be more than 256 KiB.
If the record does not fit, Metacontroller does not write it. It records a
`SyncError` event at each try, and a change of the spec waits. After a restart
of Metacontroller, the controller does not start until the record fits. Make
the other annotations smaller, or remove entries from
`removeParentFinalizerFrom`.

##### Operation with more than one replica

If you run more than one Metacontroller replica, enable
`--leader-election`. Without it, two instances can run the same controller.
An instance with the old spec can then add the finalizer again after the
cleanup.

##### Going back to an earlier version

A Metacontroller version without this record does not read or update the
annotation. It does not record spec changes. After you upgrade again,
Metacontroller compares the current spec with an old `active` list. A
resource that you added and removed while the earlier version ran is not
cleaned. Use the steps in
[Objects from an earlier version](#objects-from-an-earlier-version) for it.

#### Finalize Hook Request

The `finalize` hook request has all the same fields as the
[`sync` hook request](#sync-hook-request), with the following changes:

| Field | Description |
| ----- | ----------- |
| `finalizing` | This is always `true` for the `finalize` hook. See the [`finalize` hook](#finalize-hook) for details. |

If you share the same handler for both `sync` and `finalize`, you can use the
`finalizing` field to tell whether it's time to clean up or whether it's a
normal sync.
If you define a separate handler just for `finalize`, there's no need to check
the `finalizing` field since it will always be `true`.

#### Finalize Hook Response

The `finalize` hook response has all the same fields as the
[`sync` hook response](#sync-hook-response), with the following additions:

| Field | Description |
| ----- | ----------- |
| `finalized` | A boolean indicating whether you are done finalizing. |

If you set `gracePeriodSeconds`, Metacontroller also uses it for the
attachments that a response with `finalized: true` deletes.

To perform ordered teardown, you can generate attachments just like you would for
`sync`, but omit some attachments from the desired state depending on the observed
set of attachments that are left.
For example, if you observe `[A,B,C]`, generate only `[A,B]` as your desired
state; if you observe `[A,B]`, generate only `[A]`; if you observe `[A]`,
return an empty desired list `[]`.

Once the observed state passed in with the `finalize` request meets all your
criteria (e.g. no more attachments were observed), and you have checked all
other criteria (e.g. no corresponding external resource exists), return `true`
for the `finalized` field in your response.

Note that you should *not* return `finalized: true` the first time you return
a desired state that you consider "final", since there's no guarantee that your
desired state will be reached immediately.
Instead, you should wait until the *observed* state matches what you want.

If the observed state passed in with the request doesn't meet your criteria,
you can return a successful response (HTTP code 200) with `finalized: false`,
and Metacontroller will call your hook again automatically if anything changes
in the observed state.

If the only thing you're still waiting for is a state change in an external
system, and you don't need to assert any new desired state for your children,
returning success from the `finalize` hook may mean that Metacontroller doesn't
call your hook again until the next [periodic resync](#resync-period).
To reduce the delay, you can request a one-time, per-object resync by setting
`resyncAfterSeconds` in your [hook response](#sync-hook-response), giving you
a chance to recheck the external state without holding up a slot in the work
queue.

## Customize Hook

See [Customize hook spec](./customize.md#customize-hook)