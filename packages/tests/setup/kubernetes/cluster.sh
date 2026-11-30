#!/bin/sh
# Creates the kind cluster the end-to-end tests install the Helm chart into, unless it exists already
# It doesn't need the images, so CI runs it while they build
set -eu

cd "$(dirname "$0")"
CLUSTER=pocket-id-e2e
# A kubeconfig of its own keeps the cluster out of the developer's contexts
export KUBECONFIG="$PWD/.kubeconfig"

if kind get clusters | grep -q -x "$CLUSTER"; then
  exit 0
fi
kind create cluster --name "$CLUSTER" --config kind.yaml --wait 120s

# The node pulls one image at a time when a pod needs it, so the images of the services up.sh starts are pulled in parallel now
for image in busybox:1.36 $(sed -n 's/^ *image: //p' services.yaml | grep -v pocket-id-test-lldap); do
  docker exec "$CLUSTER-control-plane" crictl pull "$image" > /dev/null &
done

# Pods reach the servers the tests start on the host under the name the Docker Compose stack uses
# Docker Desktop and OrbStack resolve that name inside the node, and on Linux the host is the gateway of the node
host_ip=$(docker exec "$CLUSTER-control-plane" getent ahostsv4 host.docker.internal | awk '{ print $1; exit }')
if [ -z "$host_ip" ]; then
  host_ip=$(docker exec "$CLUSTER-control-plane" ip -4 route show default | awk '{ print $3; exit }')
fi
if [ -z "$host_ip" ]; then
  echo "Failed to find the address the pods reach the host at" >&2
  exit 1
fi
echo "Pods reach the host at $host_ip"
kubectl -n kube-system get configmap coredns -o jsonpath='{.data.Corefile}' |
  sed "s/^\(  *\)forward /\1hosts {\n\1    $host_ip host.docker.internal\n\1    fallthrough\n\1}\n\1forward /" > .Corefile
kubectl -n kube-system create configmap coredns --from-file=Corefile=.Corefile --dry-run=client -o yaml | kubectl apply -f -
rm .Corefile
kubectl -n kube-system rollout restart deployment coredns

# CoreDNS keeps its old pods running when it can't load the new configuration, so the name is checked from a pod
# A terminating old pod still answers for a moment after the rollout, so the check retries
kubectl -n kube-system rollout status deployment coredns --timeout=120s
wait
if ! kubectl run dns-check --rm -i --quiet --restart=Never --image=busybox:1.36 -- \
  sh -c 'for i in $(seq 30); do nslookup host.docker.internal > /dev/null 2>&1 && exit; sleep 1; done; nslookup host.docker.internal'; then
  kubectl -n kube-system get configmap coredns -o jsonpath='{.data.Corefile}'
  kubectl -n kube-system logs -l k8s-app=kube-dns --tail=50
  exit 1
fi
