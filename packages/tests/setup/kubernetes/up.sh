#!/bin/sh
# Installs the Helm chart and the services the end-to-end tests need into a local kind cluster
# NAMESPACE, APP_PORT and SCIM_PORT select one of several stacks in the same cluster, like COMPOSE_PROJECT_NAME does for Docker Compose
set -eu

cd "$(dirname "$0")"
NAMESPACE=${NAMESPACE:-e2e}
APP_PORT=${APP_PORT:-1511}
SCIM_PORT=${SCIM_PORT:-18123}
CLUSTER=pocket-id-e2e
# A kubeconfig of its own keeps the cluster out of the developer's contexts
export KUBECONFIG="$PWD/.kubeconfig"

# Create the cluster once, with the images built by `docker compose build` loaded into it
if ! kind get clusters | grep -q -x "$CLUSTER"; then
  kind create cluster --name "$CLUSTER" --config kind.yaml --wait 120s

  # Pods reach the servers the tests start on the host under the name the Docker Compose stack uses
  # Docker Desktop resolves it inside the node, and on Linux the host is the gateway of the cluster's network
  host_ip=$(docker exec "$CLUSTER-control-plane" getent ahostsv4 host.docker.internal | awk '{ print $1; exit }')
  if [ -z "$host_ip" ]; then
    host_ip=$(docker network inspect kind --format '{{ range .IPAM.Config }}{{ println .Gateway }}{{ end }}' | grep -m 1 -v :)
  fi
  kubectl -n kube-system get configmap coredns -o jsonpath='{.data.Corefile}' |
    sed "s/^\(  *\)forward /\1hosts {\n\1    $host_ip host.docker.internal\n\1    fallthrough\n\1}\n\1forward /" > .Corefile
  kubectl -n kube-system create configmap coredns --from-file=Corefile=.Corefile --dry-run=client -o yaml | kubectl apply -f -
  rm .Corefile
  kubectl -n kube-system rollout restart deployment coredns
fi
kind load docker-image pocket-id:test pocket-id-test-lldap --name "$CLUSTER"

# Start the services Pocket ID depends on and wait for the database, since Pocket ID exits without it
kubectl create namespace "$NAMESPACE" --dry-run=client -o yaml | kubectl apply -f -
kubectl -n "$NAMESPACE" create secret tls test-tls --cert=../tls/cert.pem --key=../tls/key.pem --dry-run=client -o yaml | kubectl apply -f -
sed -e "s/\${APP_PORT}/$APP_PORT/" -e "s/\${SCIM_PORT}/$SCIM_PORT/" services.yaml | kubectl -n "$NAMESPACE" apply -f -
kubectl -n "$NAMESPACE" wait --for=condition=Ready pod/postgres --timeout=180s

# The image keeps its tag when it is rebuilt, so its ID in an annotation is what replaces the pods then
helm upgrade --install pocket-id ../../../../charts/pocket-id --namespace "$NAMESPACE" --values values.yaml \
  --set "appUrl=https://localhost:$APP_PORT" --set-string "podAnnotations.image=$(docker image inspect --format '{{ .Id }}' pocket-id:test)" \
  --wait --timeout 180s
kubectl -n "$NAMESPACE" wait --for=condition=Ready pod --all --timeout=180s
