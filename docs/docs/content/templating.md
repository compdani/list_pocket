# Templating

A template is a re-usable HTML design that can be used across campaigns and transactional messages. Most commonly, templates have standard header and footer areas with logos and branding elements, where campaign content is inserted in the middle.

List Pocket supports [Go template](https://pkg.go.dev/text/template) expressions that let you create powerful, dynamic HTML templates. It also integrates 100+ useful [Sprig template functions](https://masterminds.github.io/sprig/).

!!! Warning
    Sprig template functions are powerful and Turing-complete, allowing programming of complex behaviour in templates. This means that it is also possible to program undesired behaviour, such as overloading memory on the host by concatenating large strings in a loop. Ensure that templating (campaigns, templates) permissions are given only to trusted users.

## Campaign templates

Campaign templates are used in e-mail campaigns. They are created and managed under **Campaigns → Templates**, and are selected when creating or editing campaigns. A campaign template should contain `{{ template "content" . }}` exactly once, where the campaign body is inserted. Visual (`campaign_visual`) and MJML (`campaign_grapes_mjml`) templates store their builder source in `body_source`.

## Transactional templates

Transactional templates (`type: tx`) are used for sending arbitrary transactional messages using the transactional API or workflow email steps. They are created and managed under **Campaigns → Templates** and have their own fixed `subject`, which can itself use template expressions.

## Template expressions

There are several template functions and expressions that can be used in campaign and template bodies. They are written in the form `{{ .Subscriber.Email }}`, that is, an expression between double curly braces `{{` and `}}`.

### Subscriber fields

| Expression                    | Description                                                                                  |
| ----------------------------- | -------------------------------------------------------------------------------------------- |
| `{{ .Subscriber.RecordID }}`  | PocketBase record id of the subscriber (used in `/s/...`, `/o/...` and tracking URLs)        |
| `{{ .Subscriber.UUID }}`      | The randomly generated unique UUID of the subscriber                                         |
| `{{ .Subscriber.Email }}`     | E-mail ID of the subscriber                                                                  |
| `{{ .Subscriber.Phone }}`     | Phone number of the subscriber                                                               |
| `{{ .Subscriber.Name }}`      | Full name of the subscriber                                                                  |
| `{{ .Subscriber.FirstName }}` | First name of the subscriber                                                                 |
| `{{ .Subscriber.LastName }}`  | Last name of the subscriber                                                                  |
| `{{ .Subscriber.Status }}`    | Status of the subscriber (enabled, disabled, blocklisted)                                    |
| `{{ .Subscriber.Attribs }}`   | Map of arbitrary attributes. Fields can be accessed with `.`, eg: `.Subscriber.Attribs.city`  |
| `{{ .Subscriber.CreatedAt }}` | Timestamp when the subscriber was first added                                                |
| `{{ .Subscriber.UpdatedAt }}` | Timestamp when the subscriber was modified                                                   |

### Campaigns

| Expression                 | Description                                              |
| -------------------------- | -------------------------------------------------------- |
| `{{ .Campaign.RecordID }}` | PocketBase record id of the campaign                     |
| `{{ .Campaign.UUID }}`     | The randomly generated unique UUID of the campaign       |
| `{{ .Campaign.Name }}`     | Internal name of the campaign                            |
| `{{ .Campaign.Subject }}`  | E-mail subject of the campaign                           |
| `{{ .Campaign.FromEmail }}`| The e-mail address from which the campaign is being sent |

### Functions

| Function                                    | Description                                                                                                                                                    |
| ------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `{{ Date "2006-01-02" }}`                   | Prints the current datetime for the given format expressed as a [Go date layout](https://yourbasic.org/golang/format-parse-string-time-date-example/)           |
| `{{ TrackLink "https://link.com" }}`       | Takes a URL and generates a public tracking URL (`/l/...`) using PocketBase record ids for the link, campaign, and subscriber (legacy `/link/...` URLs with UUIDs still work for older messages). |
| `https://link.com@TrackLink`                | Shorthand for `TrackLink`. Eg: `<a href="https://link.com@TrackLink">Link</a>`. Do not add it to unsubscribe, manage, view-in-browser, mailto, or tel links.   |
| `{{ TrackView }}`                           | Inserts a single tracking pixel. Should only be used once, ideally in the template footer.                                                                     |
| `{{ UnsubscribeURL }}`                      | Unsubscription URL for the campaign. Ideal for use in the template footer.                                                                                     |
| `{{ ManageURL }}`                           | Subscription management and preferences URL for the subscriber.                                                                                               |
| `{{ MessageURL }}`                          | URL to view the hosted version of an e-mail message.                                                                                                           |
| `{{ OptinURL }}`                            | URL to the double-optin confirmation page.                                                                                                                     |
| `{{ ArchiveURL }}`                          | URL of the public campaign archive.                                                                                                                            |
| `{{ RootURL }}`                             | Configured public root URL of the application (available in campaign and public page templates).                                                               |
| `{{ Safe "<!-- comment -->" }}`             | Add any HTML code as it is.                                                                                                                                    |

Transactional messages use the same functions where relevant; the transactional data passed in the API or workflow step is available as `{{ .Tx.Data.* }}`. See [Transactional API](apis/transactional.md).

### Sprig functions

List Pocket integrates the Sprig library that offers 100+ utility functions for working with strings, numbers, dates etc. that can be used in templating. Refer to the [Sprig documentation](https://masterminds.github.io/sprig/) for the full list of functions. The `env`, `expandenv`, and `getHostByName` functions are disabled.

### Example template

The expression `{{ template "content" . }}` should appear exactly once in every template denoting the spot where an e-mail's content is inserted. Here's a sample HTML e-mail that has a fixed header and footer that inserts the content in the middle.

```html
<!DOCTYPE html>
<html>
  <head>
    <style>
      body {
        background: #eee;
        font-family: Arial, sans-serif;
        font-size: 6px;
        color: #111;
      }
      header {
        border-bottom: 1px solid #ddd;
        padding-bottom: 30px;
        margin-bottom: 30px;
      }
      .container {
        background: #fff;
        width: 450px;
        margin: 0 auto;
        padding: 30px;
      }
    </style>
  </head>
  <body>
    <section class="container">
      <header>
        <!-- This will appear in the header of all e-mails.
             The subscriber's name will be automatically inserted here. //-->
        Hi {{ .Subscriber.FirstName }}!
      </header>

      <!-- This is where the e-mail body will be inserted //-->
      <div class="content">
        {{ template "content" . }}
      </div>

      <footer>
        Copyright 2019. All rights Reserved.
        <a href="{{ UnsubscribeURL }}">Unsubscribe</a>
      </footer>

      <!-- The tracking pixel will be inserted here //-->
      {{ TrackView }}
    </section>
  </body>
</html>
```

!!! info
    For use with plaintext campaigns, create a template with no HTML content and just the placeholder `{{ template "content" . }}`.

### Example campaign body

Campaign bodies can be composed using the built-in rich-text, visual, or HTML editors, or as raw HTML/markdown. Assuming that the subscriber has a set of [attributes defined](querying-and-segmentation.md#sample-attributes), this example shows how to render those values in a campaign.

```
Hey, did you notice how the template showed your first name?
Your last name is {{.Subscriber.LastName }}.

You have done {{ .Subscriber.Attribs.projects }} projects.

{{ if eq .Subscriber.Attribs.city "Bengaluru" }}
  You live in Bangalore!
{{ else }}
  Where do you live?
{{ end }}

Here is a link for you to click that will be tracked.
<a href="{{ TrackLink "https://google.com" }}">Google</a>
```

The above example uses an `if` condition to show one of two messages depending on the value of a subscriber attribute. Many such dynamic expressions are possible with Go templating expressions.

## System templates

System templates are used for rendering public user-facing pages such as the subscription management page, and in automatically generated system e-mails such as the opt-in confirmation e-mail. These are bundled into the binary but can be customized by copying the `static` directory locally and passing its path with `./listpocket --static-dir=your/custom/path` (or a Docker volume mounted over `/app/static`). The built-in files live in the [`static` directory](https://github.com/compdani/list_pocket/tree/main/static).

You can fetch the static files with:

`mkdir -p /home/ubuntu/listpocket/static ; wget -O - https://github.com/compdani/list_pocket/archive/main.tar.gz | tar xz -C /home/ubuntu/listpocket/static --strip=2 "list_pocket-main/static"`

[Docker example](https://yasoob.me/posts/setting-up-listmonk-opensource-newsletter-mailing/#custom-static-files) (upstream listmonk), [binary service example](https://github.com/knadh/listmonk/blob/master/listmonk-simple.service).

### Public pages

Source files live under `static/public/templates/` (served internally as `public/templates/`):

| File | Purpose |
| ---- | ------- |
| `index.html` | Base template with the header and footer that all pages use. |
| `home.html` | Landing page on the root domain with the login button. |
| `message.html` | Generic success / failure message page. |
| `optin.html` | Opt-in confirmation page. |
| `subscription.html` | Subscription management page with options for data export, wipe, and preferences. |
| `subscription-form.html` | List selection and subscription form page, including CAPTCHA support. |
| `archive.html` | Public campaign archive listing page. |
| `login-setup.html` | First-run super admin setup page. |
| `privacy-code.html` | Email code entry page for privacy data export or wipe. |

Static assets for these pages live under `static/public/static/` and are served at `/public/static/*`. To add custom CSS or JavaScript to the public pages, use **Settings → Appearance → Public**; the files are served at `/public/custom.css` and `/public/custom.js`. Admin appearance overrides are served at `/custom.css`, `/custom.js`, and under `/admin/custom.*`.

### System e-mails

Source files live under `static/email-templates/`:

| File | Purpose |
| ---- | ------- |
| `base.html` | Base template with the header and footer that all system generated e-mails use. |
| `campaign-status.html` | E-mail notification sent to admins on campaign start, completion, etc. |
| `import-status.html` | E-mail notification sent to admins on finish of an import job. |
| `subscriber-data.html` | E-mail sent to subscribers when they request a full dump of their private data. |
| `subscriber-optin.html` | Automatic opt-in confirmation e-mail sent to an unconfirmed subscriber when they are added. |
| `subscriber-optin-campaign.html` | E-mail content inserted into a campaign body when starting an opt-in campaign from the lists page. |
| `forgot-password.html` | Password reset e-mail. |
| `smtp-test.html` | Test e-mail sent by **Settings → SMTP → Test**. |
| `default.tpl` | Default campaign template created in Campaigns → Templates on first install. |
| `default-archive.tpl` | Default template for the public campaign archive. |
| `default-visual.tpl` / `default-visual.json` | Default visual email-builder template and its JSON source. |
| `sample-tx.tpl` | Sample transactional template. |

!!! info
    To turn system e-mail templates to plaintext, remove `<!doctype html>` from base.html and remove all HTML tags from the templates while retaining the Go templating code.
