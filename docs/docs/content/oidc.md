# Single sign-on

List Pocket does **not** currently include built-in OIDC/OpenID Connect single sign-on. The **Settings → Security** tab only configures CAPTCHA and CORS origins.

## Signing in

- **Regular users** sign in at `/admin/login` with a username and password. Accounts can enable TOTP two-factor authentication from the user profile.
- **API users** are created in **Users** with type `api` and receive a generated token for the HTTP API. See [APIs](apis/apis.md#authentication).

## Trusted token exchange

For a trusted upstream portal, the server exposes `GET /user_token`. Send a signed HS256 JWT in the `ExchangeToken` header, signed with the `shared_secret` environment variable and containing an `email` claim and an expiry. If a matching enabled regular user exists, does not have TOTP enabled, and is not an API user, the response is a normal PocketBase auth payload that can be used as the bearer token for `/mailapi` and `/mcp`.

The endpoint requires a non-empty `shared_secret`; without it, exchange is disabled. List Pocket does not validate issuer or audience claims, so only use this with an issuer you control.
