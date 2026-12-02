# Mock Studio

A desktop and mobile app for mock HTTP APIs, built on [mock.go](https://github.com/shibisty/mock.go)
and [Fyne](https://fyne.io). Run as many mock servers as you need at once — from OpenAPI
documents, Postman collections, or presets of popular services — edit their documents and
settings in the app, and watch every request live.

> **Status: in development (0.1.0 unreleased).** Windows, macOS, Linux, Android and iOS
> builds come from GitHub Actions; see [publishing](docs/stores.md).

![Routes of a running server](docs/screenshots/routes.png)

## What it does

- **Servers from anything:** a blank OpenAPI document or Postman collection, a file, a URL,
  or a preset — Stripe (and Stripe beta), OpenAI, GitHub's recorded scenarios, an OAuth 2.0 /
  OpenID Connect server, Google sign-in and the Google APIs (Gmail, Drive, Calendar, Sheets,
  YouTube Data, FCM, Firebase Auth, Places, OAuth2).
- **Many at once:** each server listens on its own host and port; start and stop them one by
  one, all together, or with the app.
- **OpenAPI 2.0/3.x** answers like `prism mock`: request validation, examples, or responses
  generated from the schemas (dynamic), response validation (errors), a seed for repeatable
  data.
- **Postman collections** answer like a Postman mock server (saved examples matched by URL,
  query, headers and body; `x-mock-response-*` headers; environment, wildcard and dynamic
  variables; template helpers) or like Prism.
- **Request log:** every request and response with headers and bodies.
- **Document editor:** edit, check, save (a running server restarts), import, export, reload
  from the source URL.
- **Postman export:** any OpenAPI document or preset as a Postman collection, converted the
  way Postman imports it.
- **HTTPS:** a server can answer on `https://` with a certificate from a local CA (mkcert's,
  so a CA trusted with mkcert works as is) or with your own certificate and key files. The
  HTTPS menu installs the CA in this system's trust stores or exports it for other devices.
- English, Ukrainian and Russian, by the system language.

| Requests | Settings | Phone |
|---|---|---|
| ![Requests](docs/screenshots/requests.png) | ![Settings](docs/screenshots/settings.png) | ![Phone](docs/screenshots/mobile.png) |

## Install

Download a package from the [releases](https://github.com/shibisty/mock.go-gui/releases):
`.msix` or `.exe` (Windows), `.dmg` (macOS), `.tar.xz` (Linux: `make install` inside), `.apk`
(Android). Store listings follow.

## Build

The project is managed by [gtr](https://github.com/shibisty/gtr): `gtr.json` is the source of
truth and `go.mod` is generated.

```sh
gtr install                        # dependencies into gtr_modules/, go.mod
go run .                           # needs a C compiler and, on Linux, the OpenGL/X11 headers
go test ./...                      # the UI is tested with Fyne's test driver
go install fyne.io/tools/cmd/fyne@v1.7.5
fyne package -os windows -release  # or darwin, linux, android, ios
```

Linux needs `gcc libgl1-mesa-dev xorg-dev libxkbcommon-dev`; Android packaging needs the
Android NDK (`ANDROID_NDK_HOME`); iOS needs Xcode. See [Fyne's prerequisites](https://docs.fyne.io/started/).

The screenshots are rendered by the test driver:
`SHOT=../../docs/screenshots go test -run TestShot ./internal/ui/`.

## Layout

| Path | Content |
|---|---|
| `main.go` | the app: storage, window, lifecycle |
| `internal/workspace` | servers and documents, saved as `workspace.json` + `documents/` in the app's storage |
| `internal/runner` | starts and stops servers (mock.go handlers), request logs |
| `internal/ui` | the interface; `translations/` — Ukrainian and Russian |
| `packaging/` | the icon source, the MSIX manifest and assets |
| `.github/workflows` | CI (tests, staticcheck) and releases for every platform |

## License

MIT — see [LICENSE](LICENSE) and [NOTICE](NOTICE).
