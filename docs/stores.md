# Publishing Mock Studio

The release workflow (`.github/workflows/release.workflow.yml`) builds every platform when a
`v*` tag is pushed and attaches the packages to the tag's GitHub release. Signing is
optional: each signing step runs only when its secrets are set (repository settings →
Secrets and variables → Actions).

| Package | Built | Signed with | For |
|---|---|---|---|
| `MockStudio-<v>-linux-amd64.tar.xz`, `-linux-arm64.tar.xz` | always | — | Linux (`make install` inside) |
| `MockStudio-<v>-windows-amd64.exe` | always | `WINDOWS_CERTIFICATE` (optional) | direct download |
| `MockStudio-<v>-windows-amd64.msix` | always | the Store (or `WINDOWS_CERTIFICATE` for sideloading) | Microsoft Store |
| `MockStudio-<v>-macos-universal.dmg` | always | `MACOS_*` + notarization with `APPLE_*` | direct download |
| `MockStudio-<v>-android.apk` | always (debug key) | — | direct install |
| `MockStudio-<v>-android.aab` | with `ANDROID_*` | the upload key | Google Play |
| `MockStudio-<v>-ios.ipa` | with `IOS_*` | Apple Distribution | App Store / TestFlight (without the secrets the job only checks that the app compiles for iOS: fyne needs a certificate even for simulator builds) |

The app ID everywhere is `io.github.shibisty.mockstudio` (FyneApp.toml); it cannot change
once the app is published.

## Microsoft Store

1. Create a developer account at storedeveloper.microsoft.com ("Individual developer";
   registration is free for individuals).
2. In Partner Center → Apps and games → New product → MSIX or PWA app, reserve the name
   **Mock Studio**.
3. Product identity (Product management → Product identity) shows three values; store them
   as repository **variables** (not secrets):
   - `MSIX_IDENTITY_NAME` — Package/Identity/Name (like `12345Shibisty.MockStudio`);
   - `MSIX_PUBLISHER` — Package/Identity/Publisher (`CN=…`);
   - `MSIX_PUBLISHER_DISPLAY_NAME` — Package/Properties/PublisherDisplayName.
4. Push a tag; upload `MockStudio-<v>-windows-amd64.msix` from the release to a new
   submission (Packages). The Store signs the package; no certificate is needed.
5. Store listing: the description and screenshots below; category Developer tools; the
   app needs the `runFullTrust` capability (a desktop app) — explain it in "Submission
   options" as: "Mock Studio is a desktop developer tool that runs local HTTP mock
   servers."

`packaging/msix/AppxManifest.xml` is the manifest; its assets are in
`packaging/msix/Assets` (rendered from `packaging/icon.svg`).

## Fyne Apps (apps.fyne.io)

The listing takes open-source Fyne apps that are publicly hosted, available in English and
that compile without extra configuration. Submit the form at developer.fyne.io/submit with:

- name **Mock Studio**, ID `io.github.shibisty.mockstudio`, category Development;
- source `https://github.com/shibisty/mock.go-gui`, icon `Icon.png`;
- the summary and description below, and screenshots from `docs/screenshots`.

Note: the repository is managed by gtr (go.mod is generated, dependencies come from
`gtr install`), so `fyne install github.com/shibisty/mock.go-gui` does not work out of the
box. Releases are the way to install it; mention that in the submission.

## Google Play

1. Create an upload keystore:
   `keytool -genkeypair -v -keystore upload.keystore -alias upload -keyalg RSA -keysize 2048 -validity 10000`.
2. Secrets: `ANDROID_KEYSTORE` (base64 of the file), `ANDROID_KEYSTORE_PASSWORD`,
   `ANDROID_KEY_NAME` (the alias), `ANDROID_KEY_PASSWORD`.
3. The release then has `MockStudio-<v>-android.aab` for the Play Console (Play App
   Signing on).

## Apple (macOS and iOS)

An Apple Developer Program membership is needed for both.

- macOS, outside the Mac App Store: a "Developer ID Application" certificate —
  `MACOS_CERTIFICATE` (base64 of the .p12), `MACOS_CERTIFICATE_PASSWORD`,
  `MACOS_SIGNING_IDENTITY` (like `Developer ID Application: Name (TEAMID)`); notarization:
  `APPLE_ID`, `APPLE_TEAM_ID`, `APPLE_APP_PASSWORD` (an app-specific password).
- iOS, App Store / TestFlight: an "Apple Distribution" certificate and an App Store
  provisioning profile for `io.github.shibisty.mockstudio` — `IOS_CERTIFICATE` (base64 .p12),
  `IOS_CERTIFICATE_PASSWORD`, `IOS_CERTIFICATE_NAME` (like `Apple Distribution: Name (TEAMID)`),
  `IOS_PROVISIONING_PROFILE` (base64 .mobileprovision), `IOS_PROFILE_NAME`. Upload the .ipa
  with Transporter.

On iOS a server runs while the app is in the foreground; iOS suspends background apps.

## Listing text

**Summary:** Mock HTTP APIs from OpenAPI documents, Postman collections and presets.

**Description:**

Mock Studio runs mock HTTP servers on your computer or phone — as many as you need, at the
same time. Create one from an OpenAPI (Swagger) document, a Postman collection, a URL, or a
preset of a popular service: Stripe, OpenAI, GitHub, Google APIs, Google sign-in, or an
OAuth 2.0 / OpenID Connect server. Edit the document in the app, set the host and port,
and watch every request and response live.

- OpenAPI 2.0/3.x mocks answer like Prism: request validation, examples, or data generated
  from the schemas.
- Postman collections answer like a Postman mock server — saved examples matched by URL,
  query, headers and body, with dynamic variables and templates — or like Prism.
- Export any OpenAPI document or preset as a Postman collection.
- HTTPS with a certificate from a local CA (compatible with mkcert) or your own files.
- English, Ukrainian and Russian.

Built on mock.go and Fyne; open source under the MIT license.
