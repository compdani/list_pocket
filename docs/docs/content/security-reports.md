If you spot a security vulnerability in List Pocket, please report it via GitHub [security advisories](https://github.com/compdani/list_pocket/security/advisories) on this repository.

## Notes

### Subscriber SQL queries

The subscribers UI (and APIs) support issuing of arbitrary SQL expressions via a `query` parameter. While List Pocket ensures that the queries are executed as readonly and has basic checks for target tables to prevent accidental side-effects, it is not really possible to prevent arbitrary Turing-complete SQL expressions from calling various SQLite built-in functions. SQLite does not offer a fine-grained way to allow or disallow specific functions per connection in this context.

That's why this feature is behind a special permission `subscribers:sql_query` and its risks are documented in [User roles and permissions](roles-and-permissions.md#user-roles). In a multi-user scenario, it is up to an admin to allow this permission to trusted users.

### Media uploads

The editor media library stores images in PocketBase's `pictures` collection (JPEG, PNG, GIF, WebP, AVIF, and SVG, up to 20 MiB each). SVG files can contain scripts and are not sanitized.

The legacy media attachment API (`/mailapi/media`) and upload store allow file types configured through `upload.extensions`, which may include `.html`, `.js`, `.svg`, or `*`. Those files are stored without transformation, so they can contain `<script>`s or other arbitrary content. Filesystem `/uploads/*` and the S3 proxy responses send `Content-Security-Policy: default-src 'none'; ...; sandbox` and `X-Content-Type-Options: nosniff` headers to reduce direct-execution risk, but do not rely on that in place of restricting which file types and users can upload. Many environments legitimately want SVGs and other file types to be available.

### Campaign HTML

List Pocket is a full-fledged HTML content management system (similar to WordPress). It allows campaign messages to have arbitrary HTML, including `<script>`s, which is a legitimate use case in many environments. While campaign previews within the admin are iframe-sandboxed, when a campaign is published as a webpage (archive view), it will obviously execute whatever `<script>` it has. This is expected of a content management and publishing system. In a multi-user scenario, it is up to the admin to give appropriate permissions to trusted users if they deem this undesirable.

### Templates

List Pocket is a full-fledged HTML content management system (similar to WordPress) which provides the full power of the Go templating language in addition to bundling [Sprig functions](https://masterminds.github.io/sprig/). This allows executing Turing-complete code within templates where it is possible to write code that does loop-within-loop or memory-allocation code that runs within loops that could cause a DoS. There is no way to prevent this. In a multi-user scenario, it is up to the admin to give appropriate permissions to trusted users if they deem this undesirable. Sprig's `env`, `expandenv`, and `getHostByName` functions are disabled.

### Workflows

Workflow code nodes run JavaScript in a sandbox with a 10-second time limit and 1 MiB output cap, and cannot reach the network or files or call tools. Memory allocation is not separately capped, so code that allocates without stopping can exhaust server memory; anyone with `workflows:manage` can write code nodes. See [Workflows](workflows.md).
