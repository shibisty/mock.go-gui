# Changelog

All notable changes to this project are documented in this file. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project uses
[Semantic Versioning](https://semver.org/).

## Unreleased

### Added

- Mock Studio: a Fyne app that runs any number of mock servers at once.
  - Servers from a blank OpenAPI document or Postman collection, a file, a URL, or a
    preset of mock.go 0.2.0 (Stripe, Stripe beta, OpenAI, GitHub, OAuth 2.0 / OpenID
    Connect, Google sign-in and the Google APIs).
  - Each server: start and stop, its address (copy, open in the browser), its routes, a
    live request log with the full request and response, the document editor (check,
    save, revert, import, export, reload from the source URL) and its settings —
    connection (name, host, port, CORS, start with the app), Prism's options (dynamic
    responses, errors, examples, optional properties, seed) and the Postman mock server's
    (mode, environment, body and header matching, delay, seed).
  - HTTPS: a server can answer on `https://` with a certificate from the local CA
    (mkcert's, through mock.go 0.3.0) or from its own certificate and key files; the HTTPS
    menu installs the CA in the system's trust stores or exports it.
  - Export as a Postman collection: an OpenAPI document or a preset's specification,
    converted as Postman imports it.
  - The workspace (servers and documents) is saved in the app's storage.
  - English, Ukrainian and Russian, by the system language.
  - Desktop (Windows, macOS, Linux) and mobile (Android, iOS) layouts.
- Packaging: FyneApp.toml, the icon, an MSIX manifest for the Microsoft Store, and GitHub
  Actions: CI (tests on Linux, Windows and macOS, staticcheck) and releases (Linux amd64 and
  arm64, Windows .exe and .msix, macOS universal .dmg, Android .apk/.aab, iOS .ipa, or an
  iOS compile check without signing secrets) with optional signing.
