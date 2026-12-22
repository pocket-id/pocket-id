# Pocket ID Helm chart

Installs [Pocket ID](https://pocket-id.org) on Kubernetes in high-availability mode, so several replicas run at once and an upgrade replaces them without downtime.

It needs a Postgres database, which the chart doesn't install, and [Postgres with CloudNativePG](#postgres-with-cloudnativepg) shows one way to run it in the cluster.
To run Pocket ID with SQLite, use [Docker](https://pocket-id.org/docs/setup/installation) instead.

## Install

Passkeys only work over HTTPS with a trusted certificate, so this expects an ingress controller and a TLS certificate for the host, for example from [cert-manager](https://cert-manager.io).
The ingress controller terminates TLS, and Pocket ID serves plain HTTP behind it.

Create a Secret with the encryption key and the connection string of the database:

```sh
kubectl create secret generic pocket-id-secrets \
  --from-literal=ENCRYPTION_KEY="$(openssl rand -base64 32)" \
  --from-literal=DB_CONNECTION_STRING=postgres://pocket-id:password@postgres:5432/pocket-id
```

Then install the chart:

```sh
helm install pocket-id oci://ghcr.io/pocket-id/charts/pocket-id \
  --set appUrl=https://id.example.com \
  --set existingSecret=pocket-id-secrets \
  --set ingress.enabled=true \
  --set ingress.className=nginx \
  --set ingress.tlsSecretName=pocket-id-tls
```

This runs 2 replicas that keep the uploaded files in the database. Set `replicaCount` to run more, and see [More than 3 replicas](#more-than-3-replicas) to go beyond 3.

With cert-manager, add `--set-string 'ingress.annotations.cert-manager\.io/cluster-issuer=letsencrypt'` to have it issue the certificate into `pocket-id-tls`.

Then open `https://id.example.com` to create the first admin account.

Back up the encryption key, because the data can't be read without it:

```sh
kubectl get secret pocket-id-secrets -o jsonpath='{.data.ENCRYPTION_KEY}' | base64 -d
```

## Configuration

Pocket ID is configured through [environment variables](https://pocket-id.org/docs/configuration/environment-variables).
Put plain ones in `env`, and secret ones in the Secret named in `existingSecret` or in `secretEnv`, which the chart stores in a Secret of its own:

```yaml
appUrl: https://id.example.com

env:
  FILE_BACKEND: s3
  S3_BUCKET: pocket-id
  S3_REGION: eu-central-1
  S3_ACCESS_KEY_ID: AKIAIOSFODNN7EXAMPLE

# A Secret with the keys ENCRYPTION_KEY, DB_CONNECTION_STRING and S3_SECRET_ACCESS_KEY
existingSecret: pocket-id-secrets
```

## Postgres with CloudNativePG

[CloudNativePG](https://cloudnative-pg.io) runs a Postgres that fails over on its own, which fits a Pocket ID with several replicas.
With its operator installed, this creates a database with three instances in the namespace of Pocket ID:

```yaml
apiVersion: postgresql.cnpg.io/v1
kind: Cluster
metadata:
  name: pocket-id-db
spec:
  # One primary and two standbys, so a standby can still take over while another instance is down for maintenance
  instances: 3
  storage:
    size: 5Gi
```

The operator keeps the connection string in the Secret `pocket-id-db-app` under the key `uri`.
`extraEnv` reads a single key of a Secret, so Pocket ID takes it from there, and the encryption key from a Secret of your own:

```yaml
appUrl: https://id.example.com

# A Secret with the key ENCRYPTION_KEY
existingSecret: pocket-id-secrets

extraEnv:
  - name: DB_CONNECTION_STRING
    valueFrom:
      secretKeyRef:
        name: pocket-id-db-app
        key: uri
```

## Uploaded files

Every replica must reach the uploaded files, so `FILE_BACKEND` is one of:

- `database`, the default, which keeps them in Postgres
- `s3`, which keeps them in a bucket
- `shared-filesystem`, which keeps them on a volume the chart mounts in every replica, so the StorageClass must support ReadWriteMany

## More than 3 replicas

The replicas coordinate among themselves, which works for up to 3 of them.
Beyond that they connect to a coordinator, which the chart runs once you enable it:

```yaml
replicaCount: 6

coordinator:
  enabled: true
```

The coordinator is a [Francis](https://gofrancis.dev) runtime, which each replica otherwise embeds.
It needs no settings of its own, because it uses the database of Pocket ID and keys derived from the encryption key.

When the encryption key or the connection string changes in a Secret of your own, restart it together with Pocket ID: `kubectl rollout restart statefulset/pocket-id-coordinator`.

To connect to a Francis runtime you run yourself instead, set `FRANCIS_RUNTIME_ADDRESS` in `env`, which lifts the limit as well.

## Network

The replicas reach each other on UDP port 1414, and the coordinator on UDP port 7400, so a NetworkPolicy has to allow both between the pods.

## Upgrade

Upgrade with the values you installed with, from a values file or with `--reuse-values`.
Each new replica migrates the database when it starts, and the older replicas keep running on the newer schema until they are replaced, which also makes `helm rollback` safe.

## Uninstall

`helm uninstall pocket-id` keeps the Secret you created and the PersistentVolumeClaim of `shared-filesystem`.
Delete them yourself to remove the encryption key and the uploaded files too: `kubectl delete secret pocket-id-secrets` and `kubectl delete pvc pocket-id`.
