external-dns-volcdns-webhook
============================

A custom provider for Volcengine Public DNS built on the ExternalDNS webhook mode.
After it starts, ExternalDNS calls this service via HTTP webhook to automatically create, update, and delete Volcengine Public DNS records.


Use cases
--------

- Use ExternalDNS to manage Volcengine Public DNS records
- Continue using the ExternalDNS `heritage=` TXT record format
- Access Volcengine Public DNS using AK/SK or IRSA (OIDC)


Build and run locally
--------------

### Build the binary

The project uses Go modules for dependency management. The recommended Go version matches the Dockerfile (1.23 or later):

```bash
go build -o external-dns-volcdns-webhook .
```

After compilation, a binary with the same name will be produced.

### Run the webhook locally

The default port is 8888. You can configure it via command-line flags and environment variables:

```bash
./external-dns-volcdns-webhook start \
  --log-level info \
  --port 8888
```


Authentication and configuration
----------

The webhook uses `viper` to load configuration and supports:

- Configuration files (in the current working directory, such as `config.{yaml,yml,json,toml}`)
- Environment variables (recommended)
- Command-line flags (only for some fields, such as the port)

### Key environment variables (prefix: `VOLCENGINE_`)

The following environment variables are bound in [cmd/root.go](file:///home/maple/code/ai/trae/external-dns-volcdns-webhook/cmd/root.go):

- `VOLCENGINE_ACCESS_KEY`: AccessKey for Volcengine
- `VOLCENGINE_SECRET_KEY`: SecretKey for Volcengine
- `VOLCENGINE_REGION`: Region ID, for example `cn-beijing`
- `VOLCENGINE_STS_ENDPOINT`: STS endpoint; optional, defaults to `sts.volcengineapi.com`
- `VOLCENGINE_OIDC_TOKEN_FILE`: OIDC token file path (for IRSA scenarios)
- `VOLCENGINE_OIDC_ROLE_TRN`: OIDC role TRN (for IRSA scenarios)
- `VOLCENGINE_DOMAIN_FILTER`: comma-separated domain filter list, e.g. `example.com,example.org`

> When both AK/SK and OIDC-related settings are provided, AK/SK takes precedence.

### Example configuration file (optional)

If `config.yaml` exists in the current working directory, the `start` command will try to read configuration from it:

```yaml
port: 8888
access_key: YOUR_ACCESS_KEY
secret_key: YOUR_SECRET_KEY
region: cn-beijing
sts_endpoint: sts.volcengineapi.com
oidc_token_file: ""
oidc_role_trn: ""
domain_filter: "example.com,example.org"
```

Note: environment variables usually take precedence over configuration files.


Docker image
---------------

The project ships with a multi-stage Dockerfile that includes a mainland China Go proxy:

```bash
docker build -t yourrepo/external-dns-volcdns-webhook .
```

Run the container:

```bash
docker run --rm \
  -e VOLCENGINE_ACCESS_KEY=YOUR_ACCESS_KEY \
  -e VOLCENGINE_SECRET_KEY=YOUR_SECRET_KEY \
  -e VOLCENGINE_REGION=cn-beijing \
  -e VOLCENGINE_DOMAIN_FILTER="example.com,example.org" \
  -p 8888:8888 \
  yourrepo/external-dns-volcdns-webhook
```

The image entry command is:

- Executable: `/app/external-dns-volcdns-webhook`
- Default subcommand: `start`


Use with Kubernetes / ExternalDNS
---------------------------------

### 1. Deploy the webhook service

Example Deployment (only key fields shown):

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: external-dns-volcdns-webhook
  namespace: external-dns
spec:
  replicas: 1
  selector:
    matchLabels:
      app: external-dns-volcdns-webhook
  template:
    metadata:
      labels:
        app: external-dns-volcdns-webhook
    spec:
      containers:
        - name: webhook
          image: yourrepo/external-dns-volcdns-webhook:latest
          args:
            - start
            - --log-level
            - info
            - --port
            - "8888"
          env:
            - name: VOLCENGINE_ACCESS_KEY
              valueFrom:
                secretKeyRef:
                  name: volcengine-credentials
                  key: access_key
            - name: VOLCENGINE_SECRET_KEY
              valueFrom:
                secretKeyRef:
                  name: volcengine-credentials
                  key: secret_key
            - name: VOLCENGINE_REGION
              value: cn-beijing
            - name: VOLCENGINE_DOMAIN_FILTER
              value: "example.com,example.org"
          ports:
            - containerPort: 8888
---
apiVersion: v1
kind: Service
metadata:
  name: external-dns-volcdns-webhook
  namespace: external-dns
spec:
  selector:
    app: external-dns-volcdns-webhook
  ports:
    - port: 8888
      targetPort: 8888
      protocol: TCP
```

### 2. Configure ExternalDNS to use the webhook provider

ExternalDNS must use the `webhook` provider and specify the webhook URL.
Example Deployment snippet:

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: external-dns
  namespace: external-dns
spec:
  template:
    spec:
      containers:
        - name: external-dns
          image: k8s.gcr.io/external-dns/external-dns:latest
          args:
            - --source=service
            - --source=ingress
            - --provider=webhook
            - --webhook-provider-url=http://external-dns-volcdns-webhook.external-dns.svc.cluster.local:8888
            - --registry=txt
            - --txt-owner-id=external-dns
```

In the configuration above:

- ExternalDNS sends all record changes to the webhook service via HTTP POST
- The webhook service synchronizes these records to Volcengine Public DNS


TXT records and `heritage` compatibility
----------------------------

This webhook implements TXT record handling compatible with ExternalDNS:

- For TXT records starting with `heritage=`, it escapes and restores values in the way ExternalDNS expects
- For regular TXT records, it automatically adds or removes quotes when needed

You can use ExternalDNS's TXT registry mode (as in the example above with `--registry=txt`) without any additional configuration.


Domain filter and region
--------------

- `VOLCENGINE_REGION` determines which Volcengine Public DNS region is used, e.g. `cn-beijing`
- `VOLCENGINE_DOMAIN_FILTER` controls which domain suffixes are managed, as a comma-separated list

For example:

```bash
export VOLCENGINE_DOMAIN_FILTER="example.com,example.org"
```

Then only records under `example.com` and `example.org` and their subdomains will be synchronized.


Logging
----

Control the log level via the global `--log-level` flag:

```bash
./external-dns-volcdns-webhook --log-level debug start
```

Available values are the same as logrus, such as `debug`, `info`, `warn`, and `error`.
