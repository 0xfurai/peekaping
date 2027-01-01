---
sidebar_position: 4
---

# Chromium for browser monitors

[Browser monitors](../browser-monitor.md) open their pages in a Chromium that you run beside Peekaping. It isn't in the Peekaping images: the `0xfurai/peekaping` image is under 40 MB to download, and Chromium alone is about 240 MB. If you don't use browser monitors, skip this page.

Setting it up takes three steps, whatever your install:

1. Run Chromium where Peekaping can reach it, and nobody else can.
2. Set `BROWSER_URL` on the process that runs the checks.
3. [Check that it works](#check-that-it-works).

| Your install | Go to |
| --- | --- |
| One container, with Docker Compose | [Docker Compose, single mode](#docker-compose-single-mode) |
| One container, with `docker run` | [docker run](#docker-run) |
| The `api`, `probe` and `web` containers | [Docker Compose, cluster mode](#docker-compose-cluster-mode) |
| The Helm chart | [Kubernetes](#kubernetes) |
| A probe on another machine | [A remote probe](#a-remote-probe) |
| No Docker | [Without Docker](#without-docker) |

:::note Needs a release after 0.3.0
Release 0.3.0 and earlier have no browser monitors and ignore `BROWSER_URL`.
:::

The examples use [`chromedp/headless-shell`](https://hub.docker.com/r/chromedp/headless-shell), a small image with only Chromium's headless build, for amd64 and arm64. Its `stable` tag follows Chrome's stable releases.

:::warning Never publish port 9222
Chromium's debugging port has no password. Whoever reaches it controls the browser, and through it can reach your network. Don't add `ports` to the Chromium container: Peekaping reaches it over the containers' own network.
:::

## Docker Compose, single mode

Add the `chromium` service and the `BROWSER_URL` line to your `docker-compose.yml`, and keep the rest as it is. This is a complete file for SQLite:

```yaml
services:
  peekaping:
    image: 0xfurai/peekaping:latest
    restart: unless-stopped
    stop_grace_period: 35s
    ports:
      - "8383:8383"
    environment:
      - BROWSER_URL=http://chromium:9222
    volumes:
      - ./.data/sqlite:/app/data

  chromium:
    image: chromedp/headless-shell:stable
    restart: unless-stopped
    init: true
    # Chromium keeps pages in shared memory. Docker's default of 64 MB is too little for heavy ones
    shm_size: 512m
```

Start it:

```bash
docker compose up -d
```

`chromium` in `BROWSER_URL` is the name of the service. If your `peekaping` service has a `networks` list, give `chromium` the same one.

With [PostgreSQL](./docker-with-postgres.md#single-mode), or wherever `environment` in your file has lines like `DB_TYPE: postgres`, write the variable the same way, without the dash:

```yaml
    environment:
      BROWSER_URL: http://chromium:9222
```

## docker run

Containers find each other by name only on a network you create:

```bash
docker network create peekaping

docker run -d --restart=always \
  --network peekaping \
  --init --shm-size 512m \
  --name chromium \
  chromedp/headless-shell:stable
```

Then start Peekaping on that network with `BROWSER_URL`. A container's variables can't be changed, so remove the one you have and start it again with the options you used before, plus `--network` and `-e BROWSER_URL`. Your data stays in the volume. For the command from [the SQLite guide](./docker-with-sqlite.md#single-mode), that is:

```bash
docker stop -t 35 peekaping && docker rm peekaping

docker run -d --restart=always \
  --network peekaping \
  -p 8383:8383 \
  -e BROWSER_URL=http://chromium:9222 \
  -e TRUSTED_PROXIES \
  -v $(pwd)/.data/sqlite:/app/data \
  --name peekaping \
  0xfurai/peekaping:latest
```

Run it in the folder you first started Peekaping from. Keep your own `-p` option: behind a reverse proxy it may be `-p 127.0.0.1:8383:8383`, and `-p 8383:8383` would open the port to other machines. The new network also has another gateway address, so if you set `TRUSTED_PROXIES` to the old one, read it again and change it: see [Reverse proxy and HTTPS](./docker-with-sqlite.md#reverse-proxy-and-https).

## Docker Compose, cluster mode

The `probe` service runs the checks, and the cluster Compose files already pass `BROWSER_URL` on to it. Add the browser to the `services` of your `docker-compose.yml`:

```yaml
  chromium:
    image: chromedp/headless-shell:stable
    restart: unless-stopped
    init: true
    shm_size: 512m
    networks:
      - appnet
```

Name it in `.env`:

```env
BROWSER_URL=http://chromium:9222
```

Then apply both:

```bash
docker compose up -d
```

If your Compose file is older, it may lack the line that passes the variable on. Add it to the `environment` of the `probe` service: `BROWSER_URL: ${BROWSER_URL:-}`.

## Kubernetes

The Helm chart doesn't deploy Chromium. Save this as `chromium.yaml`:

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: chromium
spec:
  # Keep it at one: a check makes two connections, and both must reach the same Chromium
  replicas: 1
  selector:
    matchLabels:
      app: chromium
  template:
    metadata:
      labels:
        app: chromium
    spec:
      automountServiceAccountToken: false
      containers:
        - name: chromium
          image: chromedp/headless-shell:stable
          ports:
            - containerPort: 9222
          readinessProbe:
            tcpSocket:
              port: 9222
          resources:
            requests:
              cpu: 100m
              memory: 256Mi
            limits:
              memory: 2Gi
          volumeMounts:
            - name: shm
              mountPath: /dev/shm
      volumes:
        - name: shm
          emptyDir:
            medium: Memory
            sizeLimit: 512Mi
---
apiVersion: v1
kind: Service
metadata:
  name: chromium
spec:
  selector:
    app: chromium
  ports:
    - port: 9222
---
# Only the probe pods may connect. It needs a network plugin that enforces policies
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: chromium
spec:
  podSelector:
    matchLabels:
      app: chromium
  policyTypes: [Ingress]
  ingress:
    - from:
        - podSelector:
            matchLabels:
              app.kubernetes.io/component: probe
      ports:
        - port: 9222
```

Apply it in the namespace of the release:

```bash
kubectl apply -n peekaping -f chromium.yaml
```

Add the address to your `peekaping-values.yaml`, and upgrade the release with it as in [Upgrading](./kubernetes-helm.md#upgrading). Give `--version` a release newer than 0.3.0, not the one in the example there:

```yaml
config:
  env:
    BROWSER_URL: http://chromium:9222
```

## A remote probe

A [remote probe](./remote-probes.md) uses a browser of its own, so the pages open from where the probe is. Run one beside it. The `.env` file holds the probe's token, as in [Run a probe](./remote-probes.md#run-a-probe):

```yaml
services:
  peekaping-probe:
    image: 0xfurai/peekaping-probe:latest
    restart: unless-stopped
    environment:
      PEEKAPING_URL: https://peekaping.example.com
      PROBE_TOKEN: ${PROBE_TOKEN}
      BROWSER_URL: http://chromium:9222

  chromium:
    image: chromedp/headless-shell:stable
    restart: unless-stopped
    init: true
    shm_size: 512m
```

The slim probe image runs browser monitors too. A probe without `BROWSER_URL` runs none, and the monitor form doesn't let you choose it for one.

## Without Docker

On an install [without Docker](./without-docker.md), run Chromium as a service of its own. On Debian, install the `chromium` package. On Ubuntu that package is a snap, which doesn't suit a service, so install [Google Chrome](https://www.google.com/chrome/) and use `/usr/bin/google-chrome-stable` below.

```bash
sudo apt install chromium
sudo useradd --system --user-group --home-dir /var/lib/peekaping-chromium --shell /usr/sbin/nologin peekaping-chromium
```

Create `/etc/systemd/system/peekaping-chromium.service`:

```ini
[Unit]
Description=Chromium for Peekaping's browser monitors
After=network-online.target
Wants=network-online.target

[Service]
User=peekaping-chromium
Group=peekaping-chromium
StateDirectory=peekaping-chromium
Environment=HOME=/var/lib/peekaping-chromium
ExecStart=/usr/bin/chromium --headless=new --remote-debugging-port=9222 --user-data-dir=/var/lib/peekaping-chromium/profile --no-first-run --disable-gpu about:blank
Restart=always
RestartSec=5

[Install]
WantedBy=multi-user.target
```

Chromium then listens on `127.0.0.1` only, so other machines can't reach it. Every user of this machine can.

Add the address to `/etc/peekaping/peekaping.env`:

```env
BROWSER_URL=http://127.0.0.1:9222
```

Start the browser and restart Peekaping:

```bash
sudo systemctl daemon-reload
sudo systemctl enable --now peekaping-chromium
sudo systemctl restart peekaping
```

## Check that it works

First ask Chromium for its version from Peekaping's container:

```bash
docker compose exec peekaping wget -qO- --header 'Host: localhost' http://chromium:9222/json/version
```

Put the name of your service in place of `peekaping`: `probe` in cluster mode, `peekaping-probe` for a remote probe. For `docker run`, start the line with `docker exec peekaping`. On Kubernetes, start it with `kubectl exec -n peekaping deploy/<release>-probe --`. Without Docker, use `curl http://127.0.0.1:9222/json/version`. Keep the `Host` header: Chromium answers a request by another name with an error 500.

The answer starts like this:

```json
{
   "Browser": "Chrome/160.0.8195.45",
```

Then create a monitor in Peekaping: choose the type **Browser Monitor**, the URL `https://example.com` and the keyword `Example Domain`. Its first check should be Up with the message `200 - page loaded`.

| What you see | What to do |
| --- | --- |
| `wget: bad address` or `no such host` | The two containers aren't on the same network, Chromium isn't running, or the name in `BROWSER_URL` isn't the service's. See `docker compose ps`. |
| `connection refused` | Chromium is still starting, or it stopped. See `docker compose logs chromium`. |
| The monitor is Down with `no browser is set up for browser checks: set BROWSER_URL` | The process that runs the check doesn't have the variable. Run `docker compose up -d` after you change `.env` or the Compose file: `docker compose restart` doesn't apply changes. |
| The monitor is Down with `net::ERR_NAME_NOT_RESOLVED` or `net::ERR_CONNECTION_REFUSED` | Chromium works, but can't reach the page. See [What Chromium needs to reach](#what-chromium-needs-to-reach). |
| There is no **Browser Monitor** in the list of types | The install is on 0.3.0 or older. |

[Messages](../browser-monitor.md#messages) lists what else a browser monitor can say.

## What Chromium needs to reach

Chromium opens the page, not Peekaping. So the page's name is looked up from Chromium's container, and the connection starts there:

- For a page of another container, put `chromium` on that container's network too, and use the container's name in the monitor's URL.
- `localhost` in a monitor's URL is Chromium's own container. For a page on the Docker host, use the host's address.
- For a page whose certificate comes from your own authority, switch on **Ignore TLS/SSL errors** in the monitor.

## Settings

| Variable | Default | What it does |
| --- | --- | --- |
| `BROWSER_URL` | | The address of Chromium's debugging port, such as `http://chromium:9222`. The `ws://` or `wss://` address of a service that speaks the Chrome DevTools Protocol works too. |
| `BROWSER_CONCURRENCY` | `4` | How many pages are open at the same time. A check waits for its turn, and that wait doesn't count toward its timeout. A check that gets no turn for a whole check interval is skipped. |

An address of another kind, such as `chromium:9222`, stops startup.

Chromium takes some 50 MB of memory when idle. Each open page adds to that, from a few tens of MB to several hundred for a heavy one. On a small machine, set `BROWSER_CONCURRENCY` to `1` or `2`. In cluster mode each probe instance counts for itself, so three instances can have three times as many pages open.

## Keep it up to date

Chromium runs the scripts of the pages you monitor, and the image runs it as root in the container and without Chromium's own sandbox. So update it often, and monitor only pages you trust:

```bash
docker compose pull chromium
docker compose up -d chromium
```

A check that is running at that moment can fail. The next one uses the new browser.

To give the container fewer rights, add these lines to the `chromium` service. Chromium then logs that it has no folder for its font cache, which does no harm:

```yaml
    user: "65534:65534"
    cap_drop:
      - ALL
    security_opt:
      - no-new-privileges:true
```

## Remove it

Delete your browser monitors or move them to another type, take `BROWSER_URL` and the `chromium` service out again, and run `docker compose up -d --remove-orphans`.
