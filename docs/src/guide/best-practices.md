# Constraints and best practices

This is a collection of recommendations for writing controllers with Metacontroller.

If you have something to add to the collection, please send a pull request against
[this document](https://www.github.com/metacontroller/metacontroller/tree/main/docs/src/guide/best-practices.md).

[[_TOC_]]

## Constraints

### Objects relationship

Because of limitations of Kubernetes [garbage collection](https://github.com/kubernetes/community/blob/master/contributors/design-proposals/api-machinery/garbage-collection.md#api-changes)
we have following restrictions between objects:

| Parent        | Child         | Related  |
| ------------- |-------------| -----|
| Cluster      | - Cluster <br> - Namespaced (any namespace) | - Cluster <br> - Namespaced (any namespace) |
| Namespaced      |  - Namespaced (the same namespace as parent)     | - Cluster (requires hook v2) <br> - Namespaced (any namespace, requires hook v2) |

### Invalid children

An invalid child is a desired child from the sync hook that breaks one of
these rules:

- The controller spec declares the resource of the child, with the same
  `apiVersion`. For a CompositeController, the list is `childResources`. For a
  DecoratorController, the list is `attachments`.
- The scope of the child agrees with the table above. A child of a namespaced
  parent is namespaced and is in the namespace of the parent.
- A cluster-scoped child has no namespace.
- A namespaced child of a cluster-scoped parent has a namespace.

Metacontroller cannot manage invalid children correctly. These are the
known problems:

- Metacontroller does not see a child in another namespace.
- The Kubernetes garbage collector can delete a child in another namespace.
  Then the next sync creates the child again.
- Metacontroller creates a child of an undeclared resource one time. After
  that, Metacontroller does not update or delete the child.

When a sync has invalid children, Metacontroller records two `Warning`
events with the reason `InvalidChild`:

- One event on the parent.
- One event on the CompositeController or DecoratorController. This event
  also gives the parent.

Each event gives the number of invalid children. It also gives the first
five invalid children and the broken rule for each child. Metacontroller
records one event for each object and each sync. The event recorder limits
the number of events for each object. Use the flags `--events-qps` and
`--events-burst` to change the limits.

The event recorder puts the events of a cluster-scoped object in the
namespace `default`.

Metacontroller also writes one log entry for each sync at verbosity level 4.
The log entry gives the identity of the parent and the list of invalid
children. It does not contain the parent object.

At this time, Metacontroller still applies an invalid child.
**A future version of Metacontroller will not apply invalid children.**
Find the `InvalidChild` events and correct your hooks before that change:

```shell
kubectl get events --all-namespaces --field-selector reason=InvalidChild
```


## Lambda Hooks

### Apply Semantics

Because Metacontroller uses [apply semantics](../api/apply.md), you don't have to
think about whether a given object needs to be created (because it doesn't exist)
or patched (because it exists and some fields don't match your desired state).
In either case, you should generate a fresh object from scratch with only the
fields you care about filled in.

For example, suppose you create an object like this:

```yaml
apiVersion: example.com/v1
kind: Foo
metadata:
  name: my-foo
spec:
  importantField: 1
```

Then later you decide to change the value of `importantField` to 2.

Since Kubernetes API objects can be edited by the API server, users, and other
controllers to collaboratively produce emergent behavior, the object you observe
might now look like this:

```yaml
apiVersion: example.com/v1
kind: Foo
metadata:
  name: my-foo
  stuffFilledByAPIServer: blah
spec:
  importantField: 1
  otherField: 5
```

To avoid overwriting the parts of the object you don't care about, you would
ordinarily need to either build a patch or use a retry loop to send
concurrency-safe updates.
With apply semantics, you instead just call your "generate object" function
again with the new values you want, and return this (as JSON):

```yaml
apiVersion: example.com/v1
kind: Foo
metadata:
  name: my-foo
spec:
  importantField: 2
```

Metacontroller will take care of merging your change to `importantField` while
preserving the fields you don't care about that were set by others.

### Side Effects

Your hook code should generally be free of side effects whenever possible.
Ideally, you should interpret a call to your hook as asking,
"Hypothetically, if the observed state of the world were like this, what would
your desired state be?"

In particular, Metacontroller may ask you about such hypothetical scenarios
during rolling updates, when your object is undergoing a slow transition between
two desired states.
If your hook has to produce side effects to work, you should avoid enabling
rolling updates on that controller.

### Status

If your object uses the Spec/Status convention, keep in mind that the Status
returned from your hook should ideally reflect a judgement on only the observed
objects that were sent to you.
The Status you compute should not yet account for your desired state, because
the actual state of the world may not match what you want yet.

For example, if you observe 2 Pods, but you return a desired list of 3 Pods,
you should return a Status that reflects only the observed Pods
(e.g. `replicas: 2`).
This is important so that Status reflects present reality, not future desires.

#### Working with Status subresource in metacontroller
 If you would like to expose and use the `Status` subresource in your custom resource, you should take care of:
 1. having a proper CRD schema definition for `Status` section in order to let metacontroller
 update it successfully - it must be a part of CRD schema, i.e.
 ```yaml
 ---
 apiVersion: apiextensions.k8s.io/v1
 kind: CustomResourceDefinition
 metadata:
   name: configmappropagations.examples.metacontroller.io
 spec:
   ...
   versions:
   - name: v1alpha1
     served: true
     storage: true
     schema:
       openAPIV3Schema:
         type: object
         properties:
           spec:
             ...
           status:
             type: object
             properties:
               expected_copies:
                 type: integer
               actual_copies:
                 type: integer
               observedGeneration:
                 type: integer
         required:
         - spec
     subresources:
       status: {}
 ```
2. your controller must be strict about the types in the schema defined in CRD, i.e., in example above
do not try to set any of the `integer` fields as `string`s, or add additional fields there.


To read more about `Status` subresource please look at:
* Kubernetes documentation - https://kubernetes.io/docs/tasks/extend-kubernetes/custom-resources/custom-resource-definitions/#status-subresource
