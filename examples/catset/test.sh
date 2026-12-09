#!/bin/bash

crd_version=${1:-v1}

cleanup() {
  set +e
  echo "Clean up..."
  kubectl patch $cs nginx-backend --type=merge -p '{"metadata":{"finalizers":[]}}'
  kubectl delete -f my-catset.yaml
  kubectl delete po,pvc -l app=nginx,component=backend
  kubectl delete -k "${crd_version}"
}
trap cleanup EXIT

set -euo

cs="catsets"
finalizer="metacontroller.io/catset-test"

echo "Install controller..."
kubectl apply -k "${crd_version}"

echo "Wait until CRD is available..."
until kubectl get $cs; do sleep 1; done

echo "Create an object..."
kubectl apply -f my-catset.yaml

echo "Wait for 3 Pods to be Ready..."
until [[ "$(kubectl get $cs nginx-backend -o 'jsonpath={.status.readyReplicas}')" -eq 3 ]]; do sleep 1; done

echo "Scale up to 4 replicas..."
kubectl patch $cs nginx-backend --type=merge -p '{"spec":{"replicas":4}}'

echo "Wait for 4 Pods to be Ready..."
until [[ "$(kubectl get $cs nginx-backend -o 'jsonpath={.status.readyReplicas}')" -eq 4 ]]; do sleep 1; done

echo "Scale down to 2 replicas..."
kubectl patch $cs nginx-backend --type=merge -p '{"spec":{"replicas":2}}'

echo "Wait for 2 Pods to be Ready..."
until [[ "$(kubectl get $cs nginx-backend -o 'jsonpath={.status.readyReplicas}')" -eq 2 ]]; do sleep 1; done

echo "Record the Pod UIDs before the rolling update..."
uid0_before="$(kubectl get po nginx-backend-0 -o 'jsonpath={.metadata.uid}')"
uid1_before="$(kubectl get po nginx-backend-1 -o 'jsonpath={.metadata.uid}')"

echo "Change the Pod template to start a rolling update..."
kubectl patch $cs nginx-backend --type=merge -p '{"spec":{"template":{"metadata":{"annotations":{"rollout":"v2"}}}}}'

echo "Wait until RollingRecreate replaces each Pod with the new template..."
until [[ "$(kubectl get po -l app=nginx,component=backend -o 'jsonpath={range .items[*]}{.metadata.annotations.rollout} {end}')" == "v2 v2 " ]]; do sleep 1; done

echo "Wait for the condition Updated=True..."
until [[ "$(kubectl get $cs nginx-backend -o 'jsonpath={.status.conditions[?(@.type=="Updated")].status}')" == "True" ]]; do sleep 1; done

echo "Wait for 2 Pods with the new template to be Ready..."
# Read the template and the Ready condition of the Pods in one request. The
# status of the parent can show the Ready count from before the replacement.
until [[ "$(kubectl get po -l app=nginx,component=backend -o 'jsonpath={range .items[*]}{.metadata.annotations.rollout}={.status.conditions[?(@.type=="Ready")].status} {end}')" == "v2=True v2=True " ]]; do sleep 1; done

echo "Expect that RollingRecreate replaced each Pod..."
uid0_after="$(kubectl get po nginx-backend-0 -o 'jsonpath={.metadata.uid}')"
uid1_after="$(kubectl get po nginx-backend-1 -o 'jsonpath={.metadata.uid}')"
if [[ "${uid0_after}" == "${uid0_before}" || "${uid1_after}" == "${uid1_before}" ]]; then
  echo "FAIL: a Pod has the same UID after the rolling update"
  echo "nginx-backend-0: ${uid0_before} -> ${uid0_after}"
  echo "nginx-backend-1: ${uid1_before} -> ${uid1_after}"
  exit 1
fi

echo "Append our own finalizer so we can read the final state..."
kubectl patch $cs nginx-backend --type=json -p '[{"op":"add","path":"/metadata/finalizers/-","value":"'${finalizer}'"}]'

echo "Delete CatSet..."
kubectl delete $cs nginx-backend --wait=false

echo "Expect CatSet's finalizer to scale the CatSet to 0 replicas..."
until [[ "$(kubectl get $cs nginx-backend -o 'jsonpath={.status.replicas}')" -eq 0 ]]; do sleep 1; done

echo "Wait for our finalizer to be the only one left, then remove it..."
until [[ "$(kubectl get $cs nginx-backend -o 'jsonpath={.metadata.finalizers}')" == "[\"${finalizer}\"]" ]]; do sleep 1; done
kubectl patch $cs nginx-backend --type=merge -p '{"metadata":{"finalizers":[]}}'
