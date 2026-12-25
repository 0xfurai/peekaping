# Apprise Notifications

[Apprise](https://github.com/caronc/apprise) sends to a long list of notification services through one interface. An Apprise notification channel uses it to reach services Peekaping has no channel type for. See the [services Apprise supports](https://github.com/caronc/apprise#supported-notifications).

Peekaping talks to an [Apprise API](https://github.com/caronc/apprise-api) server, which you run beside it. Apprise is not part of the Peekaping images: it needs Python, and its own image is a download of about 100 MB that most installs would never use.

If Peekaping has a channel type for your service, such as Telegram or ntfy, use that one. It needs no second server.

## Run an Apprise server

Add the server to the `docker-compose.yml` that runs Peekaping:

```yaml
services:
  apprise:
    image: caronc/apprise:latest
    restart: unless-stopped
    environment:
      # One worker is enough for Peekaping, and keeps memory use low
      APPRISE_WORKER_COUNT: 1
    volumes:
      # Only needed for configurations saved on the server
      - ./apprise-config:/config
```

Peekaping then reaches it at `http://apprise:8000`, as long as both services are on the same Docker network. No port has to be published for that. To open Apprise's own web page, publish it on this machine only, with `ports: ["127.0.0.1:8000:8000"]`.

:::warning

The Apprise API asks for no password by default. Anyone who can reach it can send through it, and can read the configurations saved on it. Keep it off the internet, or put it behind a reverse proxy that asks for a password.

:::

On a host without IPv6 the server fails to start with `Address family not supported by protocol` in its log. Set `IPV4_ONLY: 1` in its environment.

## Create the channel

In Peekaping, create a notification channel of type **Apprise** and set the **Server URL**. For a server behind basic authentication, put the credentials in the URL: `https://user:password@apprise.example.com`. Then choose what to send to.

### Apprise URLs

Enter one URL per line, one for each service. The URL holds the service and its credentials, for example:

```text
tgram://bot-token/chat-id
mailto://user:password@example.com
ntfys://my-topic
```

Peekaping sends each line in a request of its own. When a send fails, the error gives the number of the URL that failed. The URLs are stored as a secret: once saved, Peekaping doesn't show them again.

### A configuration saved on the server

Apprise can keep the URLs itself, under a key. Save them in Apprise's web page or its API, and enter the **Configuration key** in Peekaping. The key is stored as a secret too.

**Tags** picks services from that configuration:

| Tags          | Notifies                            |
| ------------- | ----------------------------------- |
| *(empty)*     | the services without tags           |
| `ops`         | the services tagged `ops`           |
| `ops, family` | the services with either of the two |
| `ops family`  | the services with both              |
| `all`         | every service                       |

A tag no service has is reported as a failed send.

## The message

**Custom Title** and **Custom Message** are [Liquid](https://shopify.github.io/liquid/) templates, such as `{{ monitor.name }} is {{ status }}`. **Message format** tells Apprise whether the message is plain text, Markdown or HTML, and Apprise converts it to what each service takes.

Peekaping also sets Apprise's notification type, which many services show as a color or an icon:

| Event                                     | Apprise type |
| ----------------------------------------- | ------------ |
| A monitor is Down, or a probe is offline  | `failure`    |
| A monitor is Up, or a probe is online     | `success`    |
| A monitor is Pending                      | `warning`    |
| A certificate expires soon                | `warning`    |
| Anything else                             | `info`       |

## If a test fails

- **`Apprise URL 2: Apprise request failed with status 400: There was no valid URLs provided to notify`**: Apprise can't read the second URL. Check it against the service's page in the Apprise documentation.
- **`status 424`**: Apprise read the URL, but the service refused the message, or no service has the tags. The Apprise server's log has the reason.
- **`status 404: There was no configuration found`**: nothing is saved under the configuration key.
- **`target address is not allowed`**: the install blocks private addresses with `BLOCK_PRIVATE_TARGETS`, and the Apprise server is at one.
