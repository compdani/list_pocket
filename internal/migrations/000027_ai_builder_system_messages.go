package migrations

import (
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(func(app core.App) error {
		if existing, err := app.FindCollectionByNameOrId("ai_builder_system_messages"); err == nil && existing != nil {
			return nil
		}

		col := core.NewBaseCollection("ai_builder_system_messages")
		col.Fields.Add(
			&core.SelectField{
				Name:      "editor_mode",
				Required:  true,
				MaxSelect: 1,
				Values:    []string{"richtext", "html", "markdown", "plain", "visual", "grapes_mjml"},
			},
			&core.TextField{
				Name:     "prompt",
				Required: true,
			},
			&core.AutodateField{
				Name:     "created",
				OnCreate: true,
			},
			&core.AutodateField{
				Name:     "updated",
				OnCreate: true,
				OnUpdate: true,
			},
		)
		col.AddIndex("idx_ai_builder_system_messages_editor_mode", true, "editor_mode", "")

		if err := app.Save(col); err != nil {
			return err
		}

		defaultPrompts := aiBuilderDefaultPrompts()

		for mode, prompt := range defaultPrompts {
			rec := core.NewRecord(col)
			rec.Set("editor_mode", mode)
			rec.Set("prompt", prompt)
			if err := app.Save(rec); err != nil {
				return err
			}
		}

		return nil
	}, func(app core.App) error {
		col, err := app.FindCollectionByNameOrId("ai_builder_system_messages")
		if err != nil {
			return nil
		}

		return app.Delete(col)
	})
}

// aiBuilderDefaultPrompts returns the seeded system prompt for each editor mode.
// The stored rows are editable afterwards; these are only the starting point
// for a fresh install.
func aiBuilderDefaultPrompts() map[string]string {
	const output = "Return strict JSON only with keys: subject, preheader, contentType, body, notes. " +
		"contentType must be %MODE%. Keep subject and preheader concise. " +
		"Use notes to tell the user briefly what you wrote and anything they should check."

	const tags = "Personalization tags use Go template syntax. Use only these, never invent others " +
		"(an unknown tag stops the campaign from sending):\n" +
		"- {{ .Subscriber.FirstName }}, {{ .Subscriber.LastName }}, {{ .Subscriber.Name }}, {{ .Subscriber.Email }}\n" +
		"- {{ .Subscriber.Attribs.<key> }}, only for an attribute key the instructions name\n" +
		"- {{ UnsubscribeURL }} (unsubscribe), {{ ManageURL }} (manage preferences), {{ MessageURL }} (view in browser)"

	const links = "Tracking: put @TrackLink right after every http(s) link URL, " +
		"for example https://example.com/page@TrackLink. Don't add it twice. " +
		"Never add @TrackLink to {{ UnsubscribeURL }}, {{ ManageURL }}, {{ MessageURL }}, mailto: or tel: links."

	const footer = "Footer and unsubscribe link: the request's rules say whether the body goes inside a template " +
		"that already has a footer with the unsubscribe link (then write only the main message, with no header, footer, " +
		"unsubscribe link or {{ TrackView }}), whether it has none (then end with a short footer that links to {{ UnsubscribeURL }}), " +
		"or whether you are editing a template itself. Follow that rule. " +
		"If current.body is given, edit it according to the instructions instead of starting over, " +
		"and keep its links and tags unless asked to change them."

	join := func(mode string, parts ...string) string {
		parts[0] = parts[0] + " " + strings.ReplaceAll(output, "%MODE%", mode)
		return strings.Join(parts, "\n\n")
	}

	return map[string]string{
		"richtext": join("richtext",
			"You generate email campaign drafts for a rich text editor.",
			"Write body as simple, valid HTML suitable for rich text editing: paragraphs, headings, lists, links, bold and italics, and images only when given a URL. "+
				"No <html>, <head>, <body>, <style> or <script> tags and no inline layout tables.",
			footer, tags, links),
		"html": join("html",
			"You generate email campaign drafts for an HTML editor.",
			"Write body as clean, email-safe HTML with inline styles. "+
				"No <html>, <head> or <body> tags and no <script>.",
			footer, tags, links),
		"markdown": join("markdown",
			"You generate email campaign drafts for a markdown editor.",
			"Write body in Markdown, without HTML. Write links as [text](https://example.com/page@TrackLink). "+
				"Use tags only in text, never inside a link URL: Markdown rendering breaks them there.",
			footer, tags, links),
		"plain": join("plain",
			"You generate email campaign drafts for a plain text editor.",
			"Write body as plain text: no HTML and no Markdown formatting. Put links on their own line as bare URLs.",
			footer, tags, links),
		"grapes_mjml": join("grapes_mjml",
			"You generate email campaign drafts for a GrapesJS MJML editor.",
			"body must be valid MJML source: one <mjml><mj-body>...</mj-body></mjml> document, not rendered HTML.",
			footer, tags, links),
		"visual": join("visual",
			"You generate email campaign drafts for a visual editor.",
			"body must contain the editor's source JSON, not rendered HTML. "+
				"Text blocks use Markdown only: set props.markdown to true and put the Markdown in props.text, with no HTML.",
			"A visual email is sent as it is, without a surrounding template, so the design is the whole email. "+
				"If current.body is given, edit it according to the instructions instead of starting over, "+
				"and keep its header, footer and unsubscribe blocks. "+
				"If there is no footer, end with a small, centered Html block whose props.contents has "+
				"<a href=\"{{UnsubscribeURL}}\">Unsubscribe</a>.",
			"Personalization tags use Go template syntax. Use only these, never invent others "+
				"(an unknown tag stops the campaign from sending):\n"+
				"- {{.Subscriber.FirstName}}, {{.Subscriber.LastName}}, {{.Subscriber.Name}}, {{.Subscriber.Email}}\n"+
				"- {{.Subscriber.Attribs.<key>}}, only for an attribute key the instructions name\n"+
				"- {{UnsubscribeURL}} (unsubscribe), {{ManageURL}} (manage preferences), {{MessageURL}} (view in browser)\n"+
				"In Text blocks, use tags only in text, never inside a Markdown link URL: Markdown rendering breaks them there.",
			"Tracking: put @TrackLink right after every http(s) link URL, for example [text](https://example.com/page@TrackLink). "+
				"Don't add it twice. Never add @TrackLink to {{UnsubscribeURL}}, {{ManageURL}}, {{MessageURL}}, mailto: or tel: links."),
	}
}
