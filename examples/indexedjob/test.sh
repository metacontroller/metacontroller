#!/bin/bash

crd_version=${1:-v1}

cleanup() {
  set +e
  echo "Clean up..."
  kubectl delete -f my-indexedjob.yaml
  kubectl delete po -l app=print-index
  kubectl delete -f my-indexedjob-ttl.yaml --ignore-not-found
  kubectl delete po -l app=print-index-ttl --ignore-not-found
  kubectl delete -k "${crd_version}"
}
trap cleanup EXIT

set -euo

ij="indexedjobs"

echo "Install controller..."
kubectl apply -k "${crd_version}"

echo "Wait until CRD is available..."
until kubectl get $ij; do sleep 1; done

echo "Create an object..."
kubectl apply -f my-indexedjob.yaml

echo "Wait for 10 successful completions..."
until [[ "$(kubectl get $ij print-index -o 'jsonpath={.status.succeeded}')" -eq 10 ]]; do sleep 1; done

echo "Check that correct index is printed..."
if [[ "$(kubectl logs print-index-9)" != "9" ]]; then
  exit 1
fi

echo "Create an object with ttlSecondsAfterFinished..."
kubectl apply -f my-indexedjob-ttl.yaml
uid="$(kubectl get $ij print-index-ttl -o 'jsonpath={.metadata.uid}')"

# Stop with a clear message if a step takes too long. Each step sets its
# own deadline in "end". The sum of the deadlines stays below the 5-minute
# limit of examples/test.sh.
end=$((SECONDS+90))
fail_after_timeout() {
  if (( SECONDS >= end )); then
    echo "Timeout: $1"
    exit 1
  fi
}

echo "Wait until the object finishes and records status.finishedAt..."
until [[ -n "$(kubectl get $ij print-index-ttl -o 'jsonpath={.status.finishedAt}')" ]]; do
  fail_after_timeout "status.finishedAt is not set"
  sleep 1
done
# The finish time from the hook, in seconds since the epoch.
finished_at="$(kubectl get $ij print-index-ttl -o 'jsonpath={.status.finishedAt}')"

echo "Check that the object finished with 2 Pods..."
if [[ "$(kubectl get $ij print-index-ttl -o 'jsonpath={.status.succeeded}')" -ne 2 ]]; then
  echo "status.succeeded is not 2"
  exit 1
fi
# Save the output first. With "set -e", the script stops if kubectl fails.
pods="$(kubectl get po -l app=print-index-ttl -o name)"
if [[ -z "${pods}" ]]; then
  echo "The object has no Pods"
  exit 1
fi

echo "Wait until the sync hook deletes the object after the TTL..."
kubectl wait --for=delete "$ij/print-index-ttl" --timeout=60s

echo "Check that Metacontroller recorded the ParentDeleted event..."
end=$((SECONDS+30))
selector="reason=ParentDeleted,involvedObject.uid=${uid}"
until [[ -n "$(kubectl get events --field-selector "${selector}" -o name)" ]]; do
  fail_after_timeout "no ParentDeleted event"
  sleep 1
done

echo "Check that the delete did not occur before the TTL..."
# Metacontroller records the event when the API server accepts the delete.
# Compare the time of the event with the finish time from the hook. On kind,
# the hook Pod and Metacontroller use the clock of the same host. The event
# time has a precision of 1 second.
deleted_at="$(kubectl get events --field-selector "${selector}" -o 'jsonpath={.items[0].lastTimestamp}')"
elapsed="$(awk -v deleted="$(date -d "${deleted_at}" +%s)" -v start="${finished_at}" 'BEGIN { printf "%.1f", deleted - start }')"
if awk -v elapsed="${elapsed}" 'BEGIN { exit !(elapsed < 14) }'; then
  echo "The object was deleted ${elapsed}s after it finished. The TTL is 15s."
  exit 1
fi

echo "Wait until the garbage collector deletes the Pods of the object..."
end=$((SECONDS+30))
pods="$(kubectl get po -l app=print-index-ttl -o name)"
until [[ -z "${pods}" ]]; do
  fail_after_timeout "the Pods of the object still exist"
  sleep 1
  pods="$(kubectl get po -l app=print-index-ttl -o name)"
done
