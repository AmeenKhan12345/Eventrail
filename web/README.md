# Eventrail dashboard

Vite + React + TypeScript frontend for the Eventrail API.

## Local development

```bash
# from repo root
make web-dev
```

The Vite dev server proxies `/v1` to the API. Override the target with
`VITE_API_TARGET` (default `http://localhost:8080`):

```bash
VITE_API_TARGET=http://127.0.0.1:8080 make web-dev
```

### Backend cookie settings for local UI

When the API and Vite UI run on different origins (API on `:8080`, UI on
`:5173`), start the backend with:

```bash
PUBLIC_ORIGIN=http://localhost:5173
COOKIE_SECURE=false
```

`PUBLIC_ORIGIN` must match the browser Origin the UI sends (CSRF).
`COOKIE_SECURE=false` lets the session cookie work over plain HTTP on
localhost.

## Scripts

| Command          | Purpose                                    |
| ---------------- | ------------------------------------------ |
| `make web-dev`   | Vite dev server                            |
| `make web-build` | Production build into `web/dist`           |
| `make web-test`  | Vitest suite                               |
| `make build`     | `web-build` then `bin/api` and `bin/worker` |

## Single binary (API serves the UI)

`make build` embeds `web/dist` into the API. Run one process:

```bash
make build
PUBLIC_ORIGIN=http://localhost:8080 COOKIE_SECURE=false ./bin/api
```

When the UI and API share the same origin, set `PUBLIC_ORIGIN` to that
origin (for example `http://localhost:8080` or `https://app.example.com`).
You no longer need the Vite proxy or a separate `5173` origin.
