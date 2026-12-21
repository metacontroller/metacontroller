# CompositeController

CompositeController is an API provided by Metacontroller, designed to facilitate
custom controllers whose primary purpose is to manage a set of child objects
based on the desired state specified in a parent object.

Workload controllers like [Deployment][] and [StatefulSet][] are examples of
existing controllers that fit this pattern.

This page is a detailed reference of all the features available in this API.
See the [Create a Controller](../guide/create.md) guide for a step-by-step walkthrough.

[Deployment]: https://kubernetes.io/docs/concepts/workloads/controllers/deployment/
[StatefulSet]: https://kubernetes.io/docs/concepts/workloads/controllers/statefulset/

[[_TOC_]]

## Example

This [example CompositeController](../examples.md#compositecontroller)
defines a controller that behaves like StatefulSet.

```yaml
apiVersion: metacontroller.k8s.io/v1alpha1
kind: CompositeController
metadata:
  name: catset-controller
spec:
  parentResource:
    apiVersion: ctl.enisoc.com/v1
    resource: catsets
    revisionHistory:
      fieldPaths:
      - spec.template
  childResources:
  - apiVersion: v1
    resource: pods
    updateStrategy:
      method: RollingRecreate
      statusChecks:
        conditions:
        - type: Ready
          status: "True"
  - apiVersion: v1
    resource: persistentvolumeclaims
  hooks:
    sync:
      webhook:
        url: http://catset-controller.metacontroller/sync
        timeout: 10s
```

## Spec

[spec]: #spec

A CompositeController `spec` has the following fields:

| Field | Description |
| ----- | ----------- |
| [`parentResource`](#parent-resource) | A single resource rule specifying the parent resource. |
| [`childResources`](#child-resources) | A list of resource rules specifying the child resources. |
| [`resyncPeriodSeconds`](#resync-period) | How often, in seconds, you want every parent object to be resynced (sent to your hook), even if no changes are detected. |
| [`generateSelector`](#generate-selector) | If `true`, ignore the selector in each parent object and instead generate a unique selector that prevents overlap with other objects. The default is `false`. If you do not set it to `true`, each parent object must have a valid `spec.selector`. See [Label Selector](#label-selector). |
| [`hooks`](#hooks) | A set of lambda hooks for defining your controller's behavior. |

## Parent Resource

[parent resource]: #parent-resource

The parent resource is the "entry point" for the CompositeController.
It should contain the information your controller needs to create
children, such as a Pod template if your controller creates Pods.
This is often a custom resource that you define (e.g. with CRD),
and for which you are now implementing a custom controller.

CompositeController expects to have full control over this resource.
That is, you shouldn't define a CompositeController with a parent
resource that already has its own controller.
See [DecoratorController](./decoratorcontroller.md) for an API that's
better suited for adding behavior to existing resources.

The `parentResource` rule has the following fields:

| Field                               | Description                                                                                                                                                                           |
|-------------------------------------|---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| `apiVersion`                        | The API `<group>/<version>` of the parent resource, or just `<version>` for core APIs. (e.g. `v1`, `apps/v1`, `batch/v1`)                                                             |
| `resource`                          | The canonical, lowercase, plural name of the parent resource. (e.g. `deployments`, `replicasets`, `statefulsets`)                                                                     |
| `labelSelector`                     | An optional label selector for narrowing down the objects to target. When not set defaults to all objects                                                                             |
| [`revisionHistory`](#revision-history) | If any [child resources][] use rolling updates, this field specifies how parent revisions are tracked.                                                                                |
| `ignoreStatusChanges`               | An optional field through which status changes can be ignored for reconcilation. If set to `true`, only spec changes or labels/annotations changes will reconcile the parent resource. A change of the owner references also starts a sync, because it can change the result of `deleteParent`. |

### Label Selector

Kubernetes APIs use [labels and selectors][labels] to define subsets of
objects, such as the Pods managed by a given ReplicaSet.

The parent resource of a CompositeController is assumed to have a
`spec.selector` that matches the form of `spec.selector` in built-in resources
like Deployment and StatefulSet (with `matchLabels` and/or `matchExpressions`).

If [`generateSelector`](#generate-selector) is `false` or not set, the sync
of a parent fails in these conditions:

* The parent has no `spec.selector`.
* `spec.selector` has no `matchLabels` and no `matchExpressions`.
  Metacontroller does not accept an empty selector.
  An empty selector selects all objects.
* Metacontroller cannot parse `spec.selector`.

Metacontroller then does not call the sync hook for this parent.
It records a `Warning` event with the reason `SyncError` on the parent.

If your controller has a [finalize hook](#finalize-hook), Metacontroller adds
its finalizer to the parent before it reads the selector.
Metacontroller cannot remove this finalizer while the selector is not valid.
Thus a parent with a selector that is not valid stays pending deletion.
To delete the parent, correct the selector, or remove the finalizer manually.

The parent's label selector determines which child objects a given parent
will try to manage, according to the [ControllerRef rules][controller-ref].
Metacontroller automatically handles orphaning and adoption for you,
and will only send you the observed states of children you own.

These rules imply:

* **Children you create must have labels that satisfy the parent's selector.**
  If a child in the sync hook response does not satisfy the selector, the sync
  fails. The sync hook has already run at this time.
  Metacontroller does not create, update, or delete children of this parent.
  It does not update the parent `status`.
  It records a `Warning` event with the reason `SyncError` on the parent.
  Other changes of this sync can stay. For example, with a rolling update,
  Metacontroller can change ControllerRevisions before it finds the error.
* If other controllers or users create orphaned objects that match the parent's
  selector, Metacontroller will try to adopt them for you.
* If Metacontroller adopts an object, and you subsequently decline to list that
  object in your [desired list of children](#sync-hook-response),
  it will get deleted (because you now own it, but said you don't want it).

To avoid confusion, it's therefore important that users of your custom
controller specify a `spec.selector` (on each parent object) that is
sufficiently precise to discriminate its child objects from those of other
parents in the same namespace.

[labels]: https://kubernetes.io/docs/concepts/overview/working-with-objects/labels/
[controller-ref]: https://github.com/kubernetes/community/blob/master/contributors/design-proposals/api-machinery/controller-ref.md#behavior

### Revision History

Within the `parentResource` rule, the `revisionHistory` field has the following subfields:

| Field | Description |
| ----- | ----------- |
| `fieldPaths` | A list of field path strings (e.g. `spec.template`) specifying which parent fields trigger rolling updates of children (for any [child resources][] that use rolling updates). Changes to other parent fields (e.g. `spec.replicas`) apply immediately. Defaults to `["spec"]`, meaning any change in the parent's `spec` triggers a rolling update. |

## Child Resources

[child resources]: #child-resources

This list should contain a rule for every type of child resource
that your controller creates on behalf of each parent.

Each entry in the `childResources` list has the following fields:

| Field | Description |
| ----- | ----------- |
| `apiVersion` | The API `group/version` of the child resource, or just `version` for core APIs. (e.g. `v1`, `apps/v1`, `batch/v1`) |
| `resource`   | The canonical, lowercase, plural name of the child resource. (e.g. `deployments`, `replicasets`, `statefulsets`) |
| [`updateStrategy`](#child-update-strategy) | An optional field that specifies how to update children when they already exist but don't match your desired state. **If no update strategy is specified, children of that type will never be updated if they already exist.** |
| [`ignoreStatusChanges`](#ignore-child-status-changes) | An optional field. If it is `true`, a change of only the `status` of a child of this type does not start a sync. This field is not the same as `ignoreStatusChanges` of the parent resource. |

The sync hook must return only objects of the resources in this list.
A child must also obey the scope rules.
Metacontroller records `Warning` events when a child breaks a rule.
The event reason is `InvalidChild`.
Metacontroller records one event on the parent and one event on the CompositeController.
A future version of Metacontroller will not apply such objects.
See [Invalid children](../guide/best-practices.md#invalid-children).

### Ignore Child Status Changes

Each update of a child object starts a sync of its parent. This also
occurs when only the `status` of the child changes. Some controllers write the
`status` often. For example, the HorizontalPodAutoscaler controller
writes the `status` of each HPA when its metrics change.

Set `ignoreStatusChanges: true` in a rule to stop these syncs. Then a sync
does not start when the old and the new child object are different only in
these fields:

- `status`
- `metadata.resourceVersion`
- `metadata.managedFields`

All other changes start a sync, for example a change of `spec`, `data`,
labels, annotations, finalizers, or owner references. Create and delete
events always start a sync.

Do not set this field if your `sync` hook reads the `status` of these
children. For example, a hook that copies `readyReplicas` of a Deployment to the
parent `status` needs the status changes. If you set the field, the hook sees a
new child `status` only at the next sync or resync. Thus, a parent `status`
that the hook makes from the child `status` can be old until then.

You cannot use this field with the `RollingInPlace` update method. You also
cannot use it with a rolling update that has [status checks](#child-update-status-checks).
These updates read the child `status` to continue. The API server rejects
such a rule.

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

### Child Update Strategy

Within each rule in the `childResources` list, the `updateStrategy` field
has the following subfields:

| Field | Description |
| ----- | ----------- |
| [`method`](#child-update-methods) | A string indicating the overall method that should be used for updating this type of child resource. **The default is `OnDelete`, which means don't try to update children that already exist.** |
| [`statusChecks`](#child-update-status-checks) | If any rolling update method is selected, children that have already been updated must pass these status checks before the rollout will continue, please also read [this section](../guide/best-practices.md#Status) |

### Child Update Methods

Within each child resource's `updateStrategy`, the `method` field can have
these values:

| Method | Description |
| ------ | ----------- |
| `OnDelete` | Don't update existing children unless they get deleted by some other agent. |
| `Recreate` | Immediately delete any children that differ from the desired state, and recreate them in the desired state. |
| `InPlace` | Immediately update any children that differ from the desired state. |
| `RollingRecreate` | Delete each child that differs from the desired state, one at a time, and recreate each child before moving on to the next one. Pause the rollout if at any time one of the children that have already been updated fails one or more [status checks](#child-update-status-checks). |
| `RollingInPlace` | Update each child that differs from the desired state, one at a time. Pause the rollout if at any time one of the children that have already been updated fails one or more [status checks](#child-update-status-checks). |

If a child resource uses a rolling update method, Metacontroller sets the
condition `Updated` in the parent status at each sync that manages the
rolling children. This also applies after a rollout is complete.

Metacontroller does not manage the children of a parent that is being deleted
in these cases:

- The parent does not have the finalizer of Metacontroller.
- The parent has a finalizer of the garbage collector.

In these cases, Metacontroller does not set the condition. The condition comes
from the hook response only. If the finalize hook is enabled, this is the
response of the finalize hook. Otherwise, it is the response of the sync hook.
Metacontroller still sets `status.observedGeneration`, as at each sync.

The condition is `True` with reason `OnLatestRevision` only when all of these
statements are true:

- Metacontroller observes every rolling child. Metacontroller does not
  observe a child that is not in its cache.
- Every rolling child is up to date with the latest revision. The apply
  strategy decides this. Usually the child must match the desired state.
  With server-side apply, the `RollingRecreate` method can keep a child that
  does not match. This occurs when the dry-run request for the child returns
  an Invalid error, and the desired child did not change since the last
  successful create or apply. For example, the API server rejects an
  immutable field change, or an admission webhook rejects the request with
  an Invalid error. Such a child counts as up to date. Refer to
  [Recreate Update Methods with Server-Side Apply](apply.md#recreate-update-methods-with-server-side-apply).
- No rolling child is being deleted.
- Each `RollingInPlace` child that reports `status.observedGeneration` as an
  integer has observed its current `metadata.generation`. Metacontroller
  ignores a value that is not an integer. A custom resource can have no
  status subresource. If such a resource sets `status.observedGeneration`, it
  can never pass this check, because a status write also increments
  `metadata.generation`. Do not set
  `status.observedGeneration` in such a resource. Use the status checks
  instead.
- Every rolling child passes the [status checks](#child-update-status-checks).

Otherwise, the condition is `False`. The reason is `RolloutProgressing`
or `RolloutWaiting`. After a rollout is complete, a rolling child can fail
one of these checks. Then the condition changes to `False` with reason
`RolloutWaiting`. For example, a rolling child fails a status check, or a
rolling child is missing.

With server-side apply, the check can send a dry-run request for a child.
If this request fails, the condition is also `False` with reason
`RolloutWaiting`, except in the `RollingRecreate` case above. Metacontroller
then syncs the parent again after a delay. In the `RollingRecreate` case, a
child with an Invalid dry-run error can count as up to date. The message of
the condition names the child, but it does not contain the error. The error
text can change at each request, and a new message changes the parent status
at each sync. Metacontroller writes the error to its log.

If the condition has `lastTransitionTime`, Metacontroller sets it to the
current time only when the status of the condition changes. It compares the
status with the condition in the stored parent, not with the condition in the
hook response. The stored parent is the parent that Metacontroller reads from
the API server when it writes the status. If the stored parent does not have
the condition, Metacontroller compares the status with the condition in the
hook response.

The sync hook can return `"status": null` or no `status`. Then Metacontroller
uses an empty status. Metacontroller always adds `status.observedGeneration`.
The rollout adds the condition `Updated`.

Sometimes Metacontroller does not finalize a parent that is being deleted. For
such a parent, Metacontroller does not do the rollout. Thus the status does
not get the condition `Updated`.

These checks apply to the rolling children that the latest revision desires.
These are the children in the latest hook response. A child that the
latest hook response does not return is not in the desired state. An
example is a child that a scale-down removes. Such a child does not keep the
condition `False` while it is being deleted.

### Child Update Status Checks

Within each `updateStrategy`, the `statusChecks` field has the following subfields:

| Field | Description |
| ----- | ----------- |
| [`conditions`](#status-condition-check) | A list of status condition checks that must all pass on already-updated children for the rollout to continue. |

### Status Condition Check

Within a set of `statusChecks`, each item in the `conditions` list has the following subfields:

| Field | Description |
| ----- | ----------- |
| `type` | A string specifying the status condition `type` to check. |
| `status` | A string specifying the required `status` of the given status condition. If none is specified, the condition's `status` is not checked. |
| `reason` | A string specifying the required `reason` of the given status condition. If none is specified, the condition's `reason` is not checked. |

## Resync Period

By default, your [sync hook](#sync-hook) will only be called when
something changes in one of the resources you're watching,
or when the [local cache is flushed](../guide/configuration.md).

Sometimes you may want to sync periodically even if nothing has
changed in the Kubernetes API objects, either to simply observe the passage
of time, or because your hook takes external state into account.
For example, CronJob uses a periodic resync to check whether it's time
to start a new Job.

The `resyncPeriodSeconds` value specifies how often to do this.
Each time it triggers, Metacontroller will send sync hook requests for
all objects of the parent resource type, with the latest observed
values of all the necessary objects.

Note that these objects will be retrieved from Metacontroller's local
cache (kept up-to-date through watches), so adding a resync shouldn't
add more load on the API server, unless you actually change objects.
For example, it's relatively cheap to use this setting to poll until
it's time to trigger some change, as long as most sync calls result in
a no-op (no CRUD operations needed to achieve desired state).

## Generate Selector

Usually, each parent object managed by a CompositeController must have its own
user-specified [label selector](#label-selector), just like each
Deployment has its own label selector in `spec.selector`.
However, sometimes it makes more sense to let the user of your API pretend there
are no labels or label selectors.

For example, the built-in [Job][] API doesn't make you specify labels for your
Pods, and you can leave `spec.selector` unset.
Because each Job object represents a unique invocation at a point in time,
you wouldn't expect a newly-created Job to be satisfied by finding a
pre-existing Pod that just happens to have the right labels.
On the other hand, a ReplicaSet assumes all Pods that match its selector are
interchangeable, so it would be happy to have one less replica it has to create.

If you set `spec.generateSelector` to `true` in your CompositeController
definition, Metacontroller will do the following:

* When creating children for you, Metacontroller will automatically add a label
  that points to the parent object's unique ID (`metadata.uid`).
* Metacontroller will *not* expect each parent object to contain a
  `spec.selector`, and will ignore the value even if one is set.
* Metacontroller will manage children as if each parent object had an
  "imaginary" label selector that points to the unique ID label that
  Metacontroller added to all your children.

The label is `controller-uid: <parent UID>`.
Metacontroller adds it only to a child that does not have the `controller-uid`
label. If your sync hook sets this label, the value must be the parent UID.
If the value is different, the child does not satisfy the selector.
Then the sync fails.

The end result is that you and the users of your API don't have to think about
labels or selectors, similar to the Job API.
The downside is that your API won't support all the same capabilities as
built-in APIs.
For example, with ReplicaSet or StatefulSet, you can delete the controller with
`kubectl delete --cascade=orphan` to keep the Pods around, and later create a new
controller with the same selector to adopt those existing Pods instead of making
new ones from scratch.

If `generateSelector` is `false` or not set, Metacontroller uses the
`spec.selector` of each parent object. See [Label Selector](#label-selector).
Metacontroller does not add labels to children.
Your sync hook must set the labels on the children.
The labels of ControllerRevisions also come from the parent.
See [ControllerRevision labels](./controllerrevision.md#labels).

[Job]: https://kubernetes.io/docs/concepts/workloads/controllers/jobs-run-to-completion/

## Hooks

Within the CompositeController `spec`, the `hooks` field has the following subfields:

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

The `sync` hook is how you specify which children to create/maintain
for a given parent -- in other words, your desired state.

Based on the CompositeController [spec][], Metacontroller gathers up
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

A separate request will be sent for each parent object,
so your hook only needs to think about one parent at a time.

The body of the request (a POST in the case of a [webhook][])
will be a JSON object with the following fields:

| Field | Description |
| ----- | ----------- |
| `controller` | The whole CompositeController object, like what you might get from `kubectl get compositecontroller <name> -o json`. |
| `parent` | The parent object, like what you might get from `kubectl get <parent-resource> <parent-name> -o json`. |
| `children` | An associative array of child objects that already exist. |
| `related` | An associative array of related objects that exists, if `customize` hook was specified. See the [`customize` hook](./customize.md#customize-hook) |
| `finalizing` | This is always `false` for the `sync` hook. See the [`finalize` hook](#finalize-hook) for details. |

Each field of the `children` object represents one of the types of [child resources][]
you specified in your CompositeController [spec][].
The field name for each child type is `<Kind>.<apiVersion>`,
where `<apiVersion>` could be just `<version>` (for a core resource)
or `<group>/<version>`, just like you'd write in a YAML file.

For example, the field name for Pods would be `Pod.v1`,
while the field name for StatefulSets might be `StatefulSet.apps/v1`.

For resources that exist in multiple versions, the `apiVersion` you specify
in the [child resource rule][child resources] is the one you'll be sent.
Metacontroller requires you to be explicit about the version you expect
because it does conversion for you as needed, so your hook doesn't need
to know how to convert between different versions of a given resource.

Within each child type (e.g. in `children['Pod.v1']`), there is another
associative array that maps from the child's path to the JSON representation, 
like what you might get from `kubectl get <child-resource> <child-name> -o json`.

The format of the keys in this associative array depends on the hook `version`:

##### Hook Version v1 (RelativeObjectMap)

If the parent and child are of the same scope - both cluster or both namespace -
then the key is only the child's `.metadata.name`. If the parent is
cluster scoped and the child is namespace scoped, then the key will be of the
form `{.metadata.namespace}/{.metadata.name}`. This is to disambiguate between
two children with the same name in different namespaces. A parent may never be
namespace scoped while a child is cluster scoped.

##### Hook Version v2 (UniformObjectMap)

In v2, a uniform naming convention is used regardless of the parent's scope.
If the child resource is namespaced, the key will always be of the form 
`{.metadata.namespace}/{.metadata.name}`. If the child resource is 
cluster scoped, the key is only the child's `.metadata.name`.

For example, a Pod named `my-pod` in the `my-namespace` namespace could be
accessed as follows:

```js
// v1 (if parent is also in 'my-namespace')
request.children['Pod.v1']['my-pod']

// v2 (always)
request.children['Pod.v1']['my-namespace/my-pod']
```

Alternatively, if the parent resource is cluster scoped, the Pod in v1 would be
accessed as:

```js
request.children['Pod.v1']['my-namespace/my-pod']
```

Note that you will only be sent children that you "own" according to the
[ControllerRef rules][controller-ref].
That means, for a given parent object, **you will only see children whose
labels match the [parent's label selector](#label-selector), *and* that
don't belong to any other parent**.

There will always be an entry in `children` for every [child resource rule][child resources],
even if no children of that type were observed at the time of the sync.
For example, if you listed Pods as a child resource rule, but no existing Pods
matched the parent's selector, you will receive:

```json
{
  "children": {
    "Pod.v1": {}
  }
}
```

as opposed to:

```json
{
  "children": {}
}
```

Related resources, represented under `related` field, are present in the same form as `children`, 
but representing resources matching `customize` hook response for given `parent` object. 
Those object are not managed by controller, therefore are unmodificable, but you can use them to calculate `children`'s.
Some existing examples implementing this approach are :
* ConfigMapPropagation - makes copy of given ConfigMap in several namespaces.
* GlobalConfigMap - makes copy of given ConfigMap in every namespace.
* SecretPropagation - makes copy of given Secret in reach namespace satisfying label selector.

Please note, than when related resources is updated, `sync` hook is triggered again (even if `parent` object and `children` does not change) - and you can recalculate
children state according to fresh view of related objects.

#### Sync Hook Response

The body of your response should be a JSON object with the following fields:

| Field | Description |
| ----- | ----------- |
| `status` | A JSON object that will completely replace the `status` field within the parent object. |
| `children` | A list of JSON objects representing all the desired children for this parent object. |
| `resyncAfterSeconds` | Set the delay (in seconds, as a float) before an optional, one-time, per-object resync. |
| `gracePeriodSeconds` | Optional. The grace period (in seconds, as an integer) for each child that Metacontroller deletes. See [Grace period for deleted children](#grace-period-for-deleted-children). |
| `deleteParent` | Optional. A request to delete the parent object. Metacontroller refuses it if the parent has a controller reference. See [Delete the parent](#delete-the-parent). |

What you put in `status` is up to you, but usually it's best to follow
conventions established by controllers like Deployment.
You should compute `status` based only on the children that existed
when your hook was called; **status represents a report on the last
observed state, not the new desired state**.

The `children` field should contain a flat list of objects,
not an associative array.
Metacontroller groups the objects it sends you by type and name as a
convenience to simplify your scripts, but it's actually redundant
since each object contains its own `apiVersion`, `kind`, and `metadata.name`.

It's important to include the `apiVersion` and `kind` in objects
you return, and also to ensure that you list every type of
[child resource][child resources] you plan to create in the
CompositeController spec.

If the parent resource is cluster scoped and the child resource is namespaced,
it's important to include the `.metadata.namespace` since the namespace cannot
be inferred from the parent's namespace.

Any objects sent as children in the request that you decline to return
in your response list **will be deleted**.
However, you shouldn't directly copy children from the request into the
response because they're in different forms.

Instead, you should think of each entry in the list of `children` as being
sent to [`kubectl apply`][kubectl apply].
That is, you should [set only the fields that you care about](./apply.md).

Metacontroller adds a controller reference to the parent to each child. A
controller reference is the owner reference with `controller: true`. You do
not have to set it. If a child in the response has an owner reference to
the parent without `controller: true`, Metacontroller replaces this owner
reference with the controller reference. Metacontroller keeps all other owner
references. Without the controller reference, Metacontroller does not see the
child in the next sync. Issue
[#1412](https://github.com/metacontroller/metacontroller/issues/1412) gives
more information.

Do not set `controller: true` on an owner reference to another object. An
object can have only one controller reference. The API server rejects a
child with two controller references.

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

##### Grace period for deleted children

You can optionally set `gracePeriodSeconds` to change the grace period that
Metacontroller uses when it deletes children.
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
* The value applies to all children that this response deletes.
  To use a different value for each child, delete the children in more than one
  response.
  For example, return `gracePeriodSeconds: 0` and `resyncAfterSeconds: 1`
  first.
  Then return a different value.
  Delete the children with the shortest grace period first.
* The value also applies to children that are already terminating and that are
  not in the response.
  If the value is shorter than the current grace period of the child,
  Metacontroller deletes the child again with the shorter value.
  A longer value has no effect.
  For example, response A deletes Pod X with the default of 30 seconds.
  Then response B deletes Pod Y with `gracePeriodSeconds: 0`.
  Metacontroller then also deletes Pod X at once.
* During a rolling update, Metacontroller uses only the value from the latest
  parent revision.
  The update methods `RollingRecreate` and `RollingInPlace` do a rolling
  update.
  See [Child Update Methods](#child-update-methods).
* The update methods `Recreate` and `RollingRecreate` do not use the value.
  When these methods replace a child, Metacontroller deletes the child with
  its default grace period.
* The value has no effect when Kubernetes garbage collection deletes the
  children.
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
delete the parent object.
This is a request, and Metacontroller can refuse it.
Use it for a parent that completed its work, or for a parent that is not
valid and cannot become valid.
With `resyncAfterSeconds`, you can delete a parent some time after it
finishes (see the example below).

What Metacontroller does:

| Case | Result | Event |
|---|---|---|
| `finalize` call | Ignores `deleteParent`. | None |
| The parent has `metadata.deletionTimestamp` | Ignores `deleteParent`. | None |
| The parent has a controller reference | Does not delete the parent. Continues the sync with the other fields of the response. | `Warning` `ParentDeleteRefused` |
| The API server accepts the delete request | Does not apply `children`. Does not update the parent. | `Normal` `ParentDeleted` |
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
  Kubernetes deletes the children that have an owner reference to the parent
  after it removes the parent.
  Kubernetes does not delete a cluster-scoped child of a namespaced parent.
  Kubernetes also does not delete a child that has a different owner that
  still exists.
* Metacontroller records the events only on the parent.
  For a cluster-scoped parent, the event is in the `default` namespace.
* `deleteParent` must be a boolean.
  Older Metacontroller versions ignored this field in a v1 hook response.
  Now `true` asks Metacontroller to delete the parent, and a value that is
  not a boolean makes the hook call fail, also for a `finalize` call.
  If an old hook sends this field for a different purpose, remove it.
  The event recorder of Metacontroller merges events that are the same.
* Before the hook call, Metacontroller adopts objects that have no owner and
  that match the parent selector.
  It adds an owner reference to them, and the hook gets them in `children`.
  If the hook deletes the parent, Kubernetes also deletes these children.
* If the controller has a `finalize` hook, Metacontroller calls it after the
  delete, as it does for all other deletes.
  See [Finalize Hook](#finalize-hook).
* In a `sync` call, Metacontroller deletes the parent before it reads
  `finalized`.
* During a rolling update, Metacontroller uses only the value from the latest
  parent revision.
  But Metacontroller calls the hook for each parent revision.
  If the hook fails for an older revision, Metacontroller does not delete the
  parent until the hook works again.
  See [Child Update Methods](#child-update-methods).
* The Metacontroller service account needs the `delete` permission on the
  parent resource. The default RBAC rules give it. If you change
  `clusterRole.rules` in the Helm chart, keep this permission.
* A tool that applies manifests again, for example a GitOps tool, can create
  a deleted parent again. Remove the parent from the source of the tool too.

Always return the usual fields together with `deleteParent`.
If Metacontroller refuses the delete and the response has no `children`,
Metacontroller deletes all children.
It also replaces the parent `status` with the `status` of the response.

###### Example: delete a parent some time after it finishes

Use `deleteParent` with `resyncAfterSeconds` to delete a parent some time
after it finishes.
This is like `ttlSecondsAfterFinished` of a Job.
You can use a different time for success and for failure.
The hook below keeps the finish time in `status.finishedAt` of the parent.
The parent CRD schema must declare `status.finishedAt` as a number, or the
`status` must keep unknown fields (`x-kubernetes-preserve-unknown-fields: true`).
If not, the API server removes the field, and Metacontroller never deletes
the parent.

```python
import time

# Time to keep a finished parent, in seconds, for each result.
TTL_SECONDS = {"Succeeded": 3600, "Failed": 86400}

def sync(parent, children):
    status = compute_status(parent, children)  # your own function
    # Always return the usual fields. Metacontroller uses them if it
    # does not delete the parent.
    response = {"status": status, "children": desired_children(parent)}
    ttl = TTL_SECONDS.get(status.get("phase"))
    if ttl is None:
        return response

    # Keep the finish time from an earlier sync.
    finished_at = (parent.get("status") or {}).get("finishedAt", time.time())
    status["finishedAt"] = finished_at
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

This is useful for doing ordered teardown of children, or for cleaning up
resources you may have created in an external system.
If you don't define a `finalize` hook, then when a parent object is deleted,
the garbage collector will delete all your children immediately,
and no hooks will be called.

If the `finalize` hook is defined, Metacontroller also adds the finalizer
`metacontroller.io/parent-finalizer-cleanup` to the CompositeController object.
When you delete the CompositeController, Metacontroller stops the controller,
removes its finalizer from all objects of the parent resource in the spec, and
then lets the CompositeController be deleted. Thus the delete command can take
some time when there are many parent objects. The cleanup removes the
finalizer from approximately `--client-go-qps` objects each second. This
[flag](../guide/configuration.md) sets the maximum number of requests that
Metacontroller sends to the API server each second. The cleanup and all
controllers share this limit.

If you change the parent resources of a CompositeController, Metacontroller
removes the finalizer from the objects of the old resources. See
[Change of the parent resources](#change-of-the-parent-resources).

Metacontroller does not call your `finalize` hook during this cleanup.
Your children stay until the parent object is deleted.
A parent object that is already pending deletion and has no other finalizer
is deleted immediately, without a `finalize` call. The garbage collector then
deletes its children. If your `finalize` hook cleans up resources in an
external system, delete the parent objects before you delete the
CompositeController.

Metacontroller must be in operation to do this cleanup. If it is not, the
CompositeController stays pending deletion until Metacontroller starts again.
The same occurs in these conditions:

- You use `--target-label-selector` and no Metacontroller instance selects the
  CompositeController, for example because you removed its label. Put the label
  back, or remove the finalizer manually.
- You go back to a Metacontroller version that does not have this cleanup.
  Remove the finalizer manually.

Delete your CompositeController objects before you uninstall Metacontroller.
If you uninstall Metacontroller first, you must remove the finalizer from the
CompositeController objects and from the parent objects manually. Until you do
that, the deletion of the Metacontroller CRDs does not complete.

If you use your own ClusterRole for Metacontroller, it must permit these
operations for the cleanup:

- `patch` on `compositecontrollers` and `decoratorcontrollers`
  (`metacontroller.k8s.io`). Without it, a CompositeController that has a
  `finalize` hook does not start.
- `list` and `update` on the parent resources.
- `get` on `customresourcedefinitions` (`apiextensions.k8s.io`) and on
  `apiservices` (`apiregistration.k8s.io`). Metacontroller uses them only when
  a parent resource is not in the discovery data.

Without these permissions, the CompositeController stays pending deletion, and
Metacontroller records a `SyncError` event on it.

The semantics of the `finalize` hook are mostly equivalent to those of
the [`sync` hook](#sync-hook).
Metacontroller will attempt to reconcile the desired states you return in the
`children` field, and will set `status` on the parent.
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

Metacontroller keeps a record of the parent resources on the CompositeController
object, in the annotation `metacontroller.io/parent-finalizer-cleanup-state`.
Metacontroller writes the record only if the CompositeController object has the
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

When you change `spec.parentResource`, Metacontroller does these steps:

1. It moves the old resource from `active` to `removeParentFinalizerFrom` in
   the record. If the write of the record fails, the old controller
   continues, and Metacontroller tries again later.
2. It stops the old controller and starts the controller for the new spec.
3. It removes the finalizer `metacontroller.io/compositecontroller-<name>`
   from the objects of each resource in `removeParentFinalizerFrom`. When no
   object of a resource has the finalizer, it removes the resource from the
   list.

If Metacontroller cannot use the new parent resource, for example because its
CRD does not have the `status` subresource, it does not change the record. The
old controller continues. If the new controller cannot start for a different
reason, Metacontroller has already changed the record and stopped the old
controller. It tries the start again later. In both cases, the cleanup of the
resources in `removeParentFinalizerFrom` continues.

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
watch the children of these objects. The new controller does not watch them.
The results are:

- A resource in an external system that your hook deletes is not deleted.
- A parent object that has a deletion timestamp is deleted at once.
  The garbage collector then deletes its children.

Before you change the parent resources, delete the objects of the old
resource, or let your hook finish its work for them. Assume that your
external cleanup did not run.

##### Objects from an earlier version

Metacontroller does not know a resource that left the spec before this
version wrote the record. This occurs if you changed the spec before you
installed this version.

Do not set `spec.parentResource` to the old resource to clean it. The field
holds one resource, so the controller of the current resource stops and a
controller for the old resource starts.

Instead, add the old resource to `removeParentFinalizerFrom` in the
annotation, for example
`{"apiVersion": "example.com/v1", "resource": "widgets"}`. The next reconcile
cleans the resource. The controller of the current spec continues. If the API
of the old resource does not exist any more, remove the finalizer from its
objects manually.

To remove the finalizer manually, use `kubectl edit <resource> <object>` and
delete the line of the finalizer `metacontroller.io/compositecontroller-<name>`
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
You cannot delete the CompositeController until you repair the annotation.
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

To perform ordered teardown, you can generate children just like you would for
`sync`, but omit some children from the desired state depending on the observed
set of children that are left.
For example, if you observe `[A,B,C]`, generate only `[A,B]` as your desired
state; if you observe `[A,B]`, generate only `[A]`; if you observe `[A]`,
return an empty desired list `[]`.

Once the observed state passed in with the `finalize` request meets all your
criteria (e.g. no more children were observed), and you have checked all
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

If the parent is pending deletion and you use `gracePeriodSeconds` in the
`finalize` hook, return `finalized: false` until the children are gone.
In a response with `finalized: true` for a parent that is pending deletion,
Metacontroller removes its finalizer and does not delete children.
Kubernetes garbage collection then deletes the children with their default
grace period.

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