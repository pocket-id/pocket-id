#!/bin/sh
# Installs the Helm chart and the services the end-to-end tests need into a local kind cluster
# Without an argument it installs one stack, and `./up.sh N` installs N stacks side by side for the shards of CI, like COMPOSE_PROJECT_NAME does for Docker Compose
set -eu

cd "$(dirname "$0")"
CLUSTER=pocket-id-e2e
export KUBECONFIG="$PWD/.kubeconfig"

# Create the cluster on first use and load the images built by `docker compose build`
./cluster.sh
kind load docker-image pocket-id:test pocket-id-test-lldap --name "$CLUSTER"
# The image keeps its tag when it is rebuilt, so its ID in an annotation is what replaces the pods then
image_id=$(docker image inspect --format '{{ .Id }}' pocket-id:test)

install_stack() {
  namespace=$1
  app_port=$2
  scim_port=$3
  siem_port=$4

  # Start the services Pocket ID depends on and wait for the database, since Pocket ID exits without it, and for the SIEM stand-in, since the audit log stream backs off while it is down
  kubectl create namespace "$namespace" --dry-run=client -o yaml | kubectl apply -f -
  kubectl -n "$namespace" create secret tls test-tls --cert=../tls/cert.pem --key=../tls/key.pem --dry-run=client -o yaml | kubectl apply -f -
  sed -e "s/\${APP_PORT}/$app_port/" -e "s/\${SCIM_PORT}/$scim_port/" -e "s/\${SIEM_PORT}/$siem_port/" services.yaml | kubectl -n "$namespace" apply -f -
  kubectl -n "$namespace" wait --for=condition=Ready pod/postgres pod/siem --timeout=180s

  helm upgrade --install pocket-id ../../../../charts/pocket-id --namespace "$namespace" --values values.yaml \
    --set "appUrl=https://localhost:$app_port" --set-string "podAnnotations.image=$image_id" \
    --wait --timeout 180s
  kubectl -n "$namespace" wait --for=condition=Ready pod --all --timeout=180s
}

if [ $# -eq 0 ]; then
  install_stack e2e 1511 18123 18125
  exit
fi

# The stacks mostly wait for their pods, so they are installed in parallel, with the output of each one printed once it is done
logs=$(mktemp -d)
pids=""
for shard in $(seq "$1"); do
  install_stack "e2e-$shard" $((1510 + shard)) $((18200 + shard)) $((18300 + shard)) > "$logs/$shard.log" 2>&1 &
  pids="$pids $!"
done
status=0
shard=0
for pid in $pids; do
  shard=$((shard + 1))
  wait "$pid" || status=1
  echo "== Stack e2e-$shard"
  cat "$logs/$shard.log"
done
rm -r "$logs"
exit "$status"
