# Development

## Environment

Standard development and testing run inside the neca-dev container to avoid host Go/toolchain drift:

~~~bash
docker compose run --rm dev make all
docker compose run --rm dev make test
docker compose run --rm dev bash
~~~

Equivalent entry: make dev.

- make all: formatting, vet, ASCII, locales, docs, fixtures, tests and cross-compilation.
- Running make all directly on the host uses host Go and is not an isolated environment; use it only for quick checks.
- neca-dev contains Go, OpenSSL, Python, gcc and make; the source is mounted at /src.

## Testing

~~~bash
docker compose run --rm dev make test
docker compose run --rm dev make test-integration
~~~

Test-machine E2E:

~~~bash
BIN=/path/to/neca bash scripts/v3-e2e.sh
BIN=/path/to/neca bash scripts/v3-stress.sh 120 20
~~~

VBox is used for real platform integration/E2E; Docker runtime tests inside VBox do not equal the neca-dev development container isolation.

## Documentation

~~~bash
python3 scripts/check-docs.py
python3 scripts/check-i18n.py
python3 scripts/check-i18n-raw.py
~~~

The help site is published from a separate repository; local changes do not go live automatically. Do not push or deploy the public site without explicit authorization.

## Conventions

- Keep Chinese purpose comments at the top of Go/Shell/Python/template files.
- User-visible text uses i18n; errors use semantic codes.
- Table/markup/JSON field names remain stable and are not force-translated.
- Never commit production paths, hosts, credentials or private keys.
