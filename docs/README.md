# Static website and docs

This directory holds the static marketing site and Zensical documentation for **List Pocket**.

- The marketing site lives in `docs/site` and is built with [Hugo](https://gohugo.io/). From `docs/site`, run `hugo serve` to preview locally.

- Documentation source lives in `docs/docs/content` and is built with [Zensical](https://zensical.org/). From `docs/docs`, run `pip install -r requirements.txt` (once), then `zensical serve` to preview or `zensical build` to write `_out/` (the built output is committed and served by the app). The project config stays in `mkdocs.yml`, which Zensical reads directly.

- `docs/i18n` contains a small static UI for editing translation JSON files (served alongside docs when deployed).

- `docs/swagger/collections.yaml` is the OpenAPI spec.

When the main List Pocket binary runs from the repository root, it serves the built Zensical site at **`/docs/`** and the OpenAPI spec plus Swagger UI at **`/openapi.yaml`** and **`/swagger/`**. Override paths with `app.docs_dir` and `app.swagger_dir` in `config.toml` if needed.
