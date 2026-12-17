const visit = (mode = '') => cy.visit('dist/index.html#' + mode);
const first = () => cy.get('richtext-editor').first();
it('preserves unchanged markup and isolates two editors', () => {
  visit();
  cy.get('[data-rte-content]').should('have.length', 3).last().should('have.attr', 'contenteditable', 'false');
  cy.window().its('changes').should('be.empty');
  first().find('[data-rte-content]').type('{home}Edited ');
  cy.window().its('changes').should('not.be.empty').then((changes) => {
    const html = changes.at(-1);
    for (const text of ['Edited', '{{ .Subscriber.Name }}', '{{ template "content" . }}', '@TrackLink', '<table', 'float:']) expect(html).to.include(text);
  });
  cy.get('richtext-editor').eq(1).find('[data-rte-content]').should('have.text', 'Second');
});
it('sanitizes edited HTML and preserves track links and Go attributes', () => {
  visit();
  cy.window().then((w) => {
    const html = w.sanitize('<script>bad()</script><a href="javascript:bad()">unsafe</a><img src="x" onerror="bad()"><a href="{{ TrackLink "https://example.org" }}">ok</a>');
    expect(html).not.to.match(/script|onerror|bad\(/);
    expect(html).to.include('{{ TrackLink "https://example.org" }}');
  });
});
it('uses translated controls and fits a small viewport', () => {
  cy.viewport(380, 780);
  visit('dark');
  first().find('[data-cmd=bold]').should('have.attr', 'title', 'Fett');
  first().find('.rte-overflow').should('be.visible');
  cy.document().then((d) => expect(d.documentElement.scrollWidth).to.be.at.most(380));
});
for (const mode of ['editor','template','variable','compose','campaign']) {
  it('mounts ' + mode, () => { visit(mode); if (mode === 'template') cy.window().then(w => { w.vm.$refs.template.editorMode = 'richtext'; }); first().find('[data-rte-content]').should('exist'); });
}
it('uses selection for the assistant, inserts in one editor, supports undo and redo', () => {
  visit();
  cy.window().then((w) => {
    const vm = w.vm.$refs.rich;
    vm.focus();
    const r = w.document.createRange();
    const text = vm.element.content.querySelector('p').firstChild;
    r.setStart(text, 0);
    r.setEnd(text, 5);
    vm.element.editor.setSelection(r);
    expect(vm.getAssistantSelection()).to.equal('Hello');
    vm.insertHTMLSnippet = '<strong>Replacement</strong>';
    vm.onInsertHTML();
  });
  first().find('.rte-content').should('contain','Replacement');
  first().find('[data-cmd=undo]').click();
  first().find('.rte-content').should('contain','Hello');
  first().find('[data-cmd=redo]').click();
  first().find('.rte-content').should('contain','Replacement');
});
it('handles source changes and keeps a full email shell', () => {
  visit();
  cy.window().then((w) => {
    const vm = w.vm.$refs.rich;
    vm.richTextSourceBody = w.fixture;
    vm.onSaveRichTextSource();
    expect(w.changes).to.be.empty;
    vm.richTextSourceBody = '<!DOCTYPE html><html><head><style>p{color:red}</style></head><body><p onclick="bad()">Body</p><script>bad()</script></body></html>';
    vm.onSaveRichTextSource();
    expect(w.changes.at(-1)).not.to.include('bad()');
  });
  first().find('.rte-content').type('added');
  cy.window().its('changes').should((out) => {
    expect(out.at(-1)).to.include('added').and.include('<style>').and.include('</html>');
  });
});
it('pastes through Pictures and preserves the draft on upload failure', () => {
  visit();
  const paste = (fail) => cy.window().then((w) => {
    w.fail = fail;
    const vm = w.vm.$refs.rich;
    vm.focus();
    const clipboardData = new w.DataTransfer();
    clipboardData.items.add(new w.File(['image'], 'test.png', { type: 'image/png' }));
    vm.element.content.dispatchEvent(new w.ClipboardEvent('paste', { clipboardData, bubbles:true, cancelable:true }));
  });
  paste(true);
  cy.window().its('message').should('eq','failed');
  cy.window().its('changes').should('be.empty');
  paste(false);
  first().find('img[src="/pictures/logo.png"]').should('exist');
});
it('opens the image dialog and the tagged picture picker', () => {
  cy.viewport(1800, 900);
  visit();
  first().find('[data-cmd=image]').click();
  cy.get('dialog[open] [data-rte-act=browse]').click();
  cy.contains('.v-chip', 'Brand').should('exist');
  cy.get('.thumb-link').first().click();
  cy.get('dialog[open] input[name=src]').should('have.value','/pictures/logo.png');
});
it('keyboard link shortcut adds tracked links', () => {
  visit();
  first().find('.rte-content').type('{home}{ctrl+k}');
  cy.get('dialog[open] input[name=url]').type('https://example.org/news');
  cy.get('dialog[open] input[name=text]').type('News');
  cy.get('dialog[open] input[name=track]').check();
  cy.get('dialog[open] button[type=submit]').click();
  first().find('a[href="https://example.org/news@TrackLink"]').should('exist');
});
it('inserts a table and replaces text from the toolbar', () => {
  cy.viewport(1900, 940);
  visit();
  first().find('.rte-content').click();
  first().find('[popovertarget$=rte-tablegrid]').click();
  first().find('.rte-tablegrid-cell[data-r="2"][data-c="2"]').click();
  first().find('.rte-content td').should('have.length',5);
  first().find('[popovertarget$=rte-find]').click();
  first().find('[name=find]').type('Hello');
  first().find('[name=replace]').type('Welcome');
  first().find('[data-rte-act=replaceAll]').click();
  first().find('.rte-content').should('contain','Welcome');
});
it('sanitizes rich clipboard HTML before it enters the editor', () => {
  visit();
  cy.window().then((w) => {
    const vm = w.vm.$refs.rich;
    vm.focus();
    const clipboardData = new w.DataTransfer();
    clipboardData.setData('text/html','<p onclick="bad()">Pasted<a href="javascript:bad()">link</a><script>bad()</script></p>');
    vm.element.content.dispatchEvent(new w.ClipboardEvent('paste', { clipboardData, bubbles:true, cancelable:true }));
  });
  first().find('.rte-content').should('contain','Pasted').find('script,[onclick],a[href^="javascript:"]').should('not.exist');
});

it('keeps conditional rows and repeated cells in place through source and visual edits', () => {
  visit();
  cy.window().then((w) => {
    const vm = w.vm.$refs.rich;
    vm.richTextSourceBody = '<table>{{ if .Subscriber.Name }}<tr>{{ range .Items }}<td>{{ .Title }}</td>{{ end }}</tr>{{ end }}</table><p>Edit</p>';
    vm.onSaveRichTextSource();
  });
  first().find('.rte-content p').last().type('x');
  cy.window().its('changes').should((changes) => {
    expect(changes.at(-1)).to.include('Editx');
    for (const html of changes) {
      expect(html).to.match(/<table><tbody>{{ if .Subscriber.Name }}<tr>{{ range .Items }}<td>{{ .Title }}(?:<br>)?<\/td>{{ end }}<\/tr>{{ end }}<\/tbody><\/table>/);
      expect(html).not.to.include('data-rte-');
    }
  });
});

it('preserves comparison strings without reintroducing unsafe HTML', () => {
  visit();
  const action = '{{ if eq .Subscriber.Name "A < B & C > D" }}';
  cy.window().then(w => {
    w.vm.$refs.rich.load('<p>' + action + 'Hello{{ end }}</p>');
    expect(w.sanitize('<p>{{ " &lt;script&gt; " }}</p>')).not.to.include('<script>');
  });
  first().find('.rte-content').type('x');
  cy.window().its('changes').should(changes => expect(changes.at(-1)).to.include(action));
});

it('saves the first character when the imported body has no closing tag', () => {
  visit();
  cy.window().then(w => w.vm.$refs.rich.load('<html><body><p>Before</p>'));
  first().find('.rte-content').type('x');
  cy.window().its('changes').should(changes => expect(changes[0]).to.include('Beforex'));
});

it('renames an existing personalized link and keeps one tracking marker', () => {
  visit();
  cy.window().then(w => {
    const vm = w.vm.$refs.rich;
    vm.focus();
    const range = w.document.createRange();
    range.setStart(vm.element.content.querySelector('a').firstChild, 2);
    range.collapse(true);
    vm.element.editor.setSelection(range);
  });
  first().find('.rte-content').type('{ctrl+k}');
  cy.get('dialog[open] input[name=text]').should('have.value','Read more').clear().type('Renamed');
  cy.get('dialog[open] input[name=title]').type('Details');
  cy.get('dialog[open] button[type=submit]').click();
  first().find('.rte-content a').should('have.text','Renamed').and('have.attr','title','Details');
  cy.window().its('changes').should(changes => expect(changes.at(-1)).to.include('https://example.org/{{ .Subscriber.UUID }}@TrackLink"'));
});

it('resizes one sandboxed template preview without reloading the message', () => {
  cy.viewport(1366, 800);
  cy.intercept('POST', '**/mailapi/templates/preview', {
    headers: { 'content-type': 'text/html' },
    body: '<h1>Newsletter</h1><script>const report=()=>parent.postMessage({heading:document.querySelector("h1").textContent,width:innerWidth},"*");onresize=report;report()</script>',
  }).as('preview');
  visit('template');
  cy.window().then(w => {
    w.addEventListener('message', e => {
      if (e.data?.heading === 'Newsletter') w.previewWidth = e.data.width;
    });
  });
  cy.get('.preview-button').click();
  cy.get('.preview-iframe').should('have.attr', 'sandbox', 'allow-scripts');
  cy.window().its('previewWidth').should('eq', 900);
  cy.get('[data-cy=preview-phone]').click();
  cy.window().its('previewWidth').should('eq', 390);
  cy.get('[data-cy=preview-wide]').click();
  cy.window().its('previewWidth').should('eq', 900);
  cy.get('@preview.all').should('have.length', 1);
});

it('shows a failed preview as a readable alert', () => {
  cy.intercept('POST', '**/mailapi/templates/preview', { statusCode: 400, body: { message: 'Missing content placeholder' } });
  visit('template');
  cy.get('.preview-button').click();
  cy.get('.preview-card .v-alert').should('contain', 'Missing content placeholder');
  cy.get('.preview-iframe').should('not.exist');
});

it('reviews the current campaign and saves draft edits without sending', () => {
  visit('campaign');
  cy.get('[data-cy=step-content]').should('have.attr', 'aria-selected', 'true');
  cy.get('[data-cy=step-campaign]').click();
  cy.get('input[name=subject]').clear().type('Fresh news');
  cy.contains('Unsaved changes').should('be.visible');
  cy.get('[data-cy=btn-continue]').click();
  cy.window().its('savedCampaign.subject').should('eq', 'Fresh news');
  cy.get('[data-cy=step-audience]').should('have.attr', 'aria-selected', 'true');
  cy.get('[data-cy=btn-start]').should('not.exist');
  cy.get('[data-cy=step-review]').click();
  cy.contains('42 estimated recipients').should('be.visible');
  cy.contains('Fresh news').should('be.visible');
  cy.get('[data-cy=btn-start]').should('be.enabled');
  cy.get('[data-cy=review-audience]').click();
  cy.get('[data-cy=step-audience]').should('have.attr', 'aria-selected', 'true');
  cy.get('[data-cy=open-test]').click();
  cy.get('[role=dialog] textarea').first().should('be.visible');
});

it('creates a draft after details and audience selection', () => {
  visit('new-campaign');
  cy.get('[data-cy=step-content]').should('be.disabled');
  cy.get('input[name=name]').type('Spring launch');
  cy.get('input[name=subject]').type('First look');
  cy.get('[data-cy=btn-continue]').click();
  cy.contains('Choose your audience').should('be.visible');
  cy.window().its('createdCampaign').should('not.exist');
  cy.get('[data-cy=btn-continue]').click();
  cy.window().its('createdCampaign.list_record_ids').should('deep.equal', ['news']);
  cy.get('[data-cy=step-content]').should('have.attr', 'aria-selected', 'true');
});

it('requires a subject before allowing an automatic resend', () => {
  visit('campaign');
  cy.get('[data-cy=step-review]').click();
  cy.get('[data-cy=auto-resend] input[type=checkbox]').check({ force: true });
  cy.get('[data-cy=review-warning]').should('contain', 'subject');
  cy.get('[data-cy=btn-start]').should('be.disabled');
  cy.get('input[name=resend_subject]').type('Still interested?');
  cy.get('[data-cy=btn-start]').should('be.enabled');
  cy.get('[data-cy=btn-save]').click();
  cy.window().its('savedCampaign').should('include', { resend_days: 3, resend_subject: 'Still interested?' });
});

it('pages and searches the current audience from review and clears search on close', () => {
  visit('campaign');
  cy.get('[data-cy=step-review]').click();
  cy.get('[data-cy=review-recipients]').click();
  cy.get('[role=dialog]').within(() => {
    cy.contains('first@example.org').should('be.visible');
    cy.contains('Next').click();
    cy.contains('second@example.org').should('be.visible');
    cy.get('[data-cy=recipient-search] input').type('absent');
    cy.contains('No eligible recipients match this search.').should('be.visible');
    cy.contains('Page 1').should('be.visible');
    cy.get('[aria-label="Close recipients"]').click();
  });
  cy.get('[data-cy=step-audience]').click();
  cy.get('[data-cy=view-recipients]').click();
  cy.contains('first@example.org').should('be.visible');
});

it('saves and reapplies an activity segment to a draft', () => {
  visit('campaign');
  cy.get('[data-cy=step-audience]').click();
  cy.get('[data-cy=activity-source] input').first().click().type('Jan');
  cy.contains('[role=option]', 'January news').click();
  cy.get('[data-cy=activity-condition]').click();
  cy.contains('[role=option]', 'Clicked').click();
  cy.get('[data-cy=my-segments]').click();
  cy.get('[data-cy=segment-name] input').type('January readers');
  cy.get('[data-cy=save-segment]').click();
  cy.get('[role=dialog]').contains('Clicked · January news').should('be.visible');
  cy.get('[aria-label="Close segments"]').click();
  cy.get('[data-cy=activity-condition]').click();
  cy.contains('[role=option]', 'Did not click').click();
  cy.get('[data-cy=my-segments]').click();
  cy.get('[data-cy=apply-segment]').should('be.enabled').click();
  cy.get('[data-cy=step-review]').click();
  cy.get('.review-row').contains('Clicked · January news').should('be.visible');
  cy.get('[data-cy=btn-save]').click();
  cy.window().its('savedCampaign').should('include', { engagement: 'clicked', non_opener_source: 'prev' });
});

it('combines rolling campaign filters and reviews the match mode', () => {
  visit('campaign');
  cy.get('[data-cy=step-audience]').click();
  cy.get('[data-cy=activity-source] input').first().click().type('Jan');
  cy.contains('[role=option]', 'January news').click();
  cy.get('[data-cy=activity-condition]').click();
  cy.contains('[role=option]', 'Opened').click();
  cy.get('[data-cy=activity-days]').click();
  cy.contains('[role=option]', 'Last 7 days').click();
  cy.get('[data-cy=add-condition]').click();
  cy.get('[data-cy=activity-condition]').last().click();
  cy.contains('[role=option]', 'Clicked').click();
  cy.get('[data-cy=activity-match]').click();
  cy.contains('[role=option]', 'Match any').click();
  cy.get('[data-cy=step-review]').click();
  cy.get('.review-row').contains('Match any condition (OR)').should('be.visible');
  cy.get('.review-row').contains('Clicked · January news · Last 7 days').should('be.visible');
  cy.get('[data-cy=btn-save]').click();
  cy.window().its('savedCampaign.activity_rules').should('deep.equal', {
    days: 7, any: true, extra: [{ source: 'prev', activity: 'clicked', days: 7 }],
  });
});

it('creates and renames a private segment from the manager', () => {
  visit('segments');
  cy.get('[data-cy=new-segment]').click();
  cy.get('[data-cy=manager-name] input').type('Fans');
  cy.get('[data-cy=manager-lists]').click();
  cy.contains('[role=option]', 'Newsletter').click();
  cy.get('[data-cy=manager-lists] input').first().type('{esc}', { force: true });
  cy.contains('42 eligible email recipients').should('be.visible');
  cy.get('[data-cy=manager-save]').click();
  cy.get('.segment').should('contain', 'Fans').contains('Edit').click();
  cy.get('[data-cy=manager-name] input').clear().type('Readers');
  cy.get('[data-cy=manager-save]').click();
  cy.get('.segment').should('contain', 'Readers');
});

it('reviews and saves distinct subject variants', () => {
  visit('campaign');
  cy.get('[data-cy=step-campaign]').click();
  cy.get('[data-cy=subject-test] input[type=checkbox]').check({ force: true });
  cy.get('input[name=subject_b]').type('Hi');
  cy.get('[data-cy=step-review]').click();
  cy.get('[data-cy=review-warning]').should('contain', 'different subject');
  cy.get('[data-cy=btn-start]').should('be.disabled');
  cy.get('[data-cy=step-campaign]').click();
  cy.get('input[name=subject_b]').clear().type('Hello again');
  cy.get('[data-cy=step-review]').click();
  cy.contains('Subject B · Hello again').should('be.visible');
  cy.get('[data-cy=btn-save]').click();
  cy.window().its('savedCampaign').should('include', { subject: 'Hi', subject_b: 'Hello again' });
});

it('checks unsaved content, links warnings to the editor and clears resolved warnings', () => {
  visit('campaign');
  cy.window().then((w) => { w.reviewChecks = { invalidLinks: 2, recent: 6, unsubscribe: true, fieldsChecked: true }; });
  cy.get('[data-cy=step-review]').click();
  cy.get('[data-cy=campaign-checks]').should('contain', 'Links to fix (2)').and('contain', '24 hours (6)');
  cy.window().its('reviewRequest.body').should('contain', 'Read more');
  cy.get('[data-cy=fix-content]').click();
  cy.get('[data-cy=step-content]').should('have.attr', 'aria-selected', 'true');
  cy.window().then((w) => { w.reviewChecks = { unsubscribe: true, fieldsChecked: true }; });
  cy.get('[data-cy=step-campaign]').click();
  cy.get('input[name=preheader]').type('Early access starts on Friday');
  cy.get('[data-cy=step-review]').click();
  cy.get('[data-cy=campaign-checks]').should('contain', 'No issues found').and('not.contain', 'Links to fix');
  cy.get('[data-cy=btn-start]').should('be.enabled');
});

it('previews and saves a limited follow-up sequence for readers who did not click', () => {
  visit('campaign');
  cy.get('[data-cy=step-audience]').click();
  cy.get('[data-cy=frequency-limit]').click();
  cy.contains('[role=option]', '48 hours').click();
  cy.get('[data-cy=step-review]').click();
  cy.get('[data-cy=auto-resend] input[type=checkbox]').check({ force: true });
  cy.get('[data-cy=follow-up-mode] input[type=radio]').last().check({ force: true });
  cy.get('[data-cy=stop-tag] input').first().type('Purchased{enter}').blur();
  cy.get('input[name=resend_subject]').type('First reminder');
  cy.get('[data-cy=add-follow-up]').click();
  cy.get('[data-cy=btn-start]').should('be.disabled');
  cy.get('input[name=follow_up_1]').type('Last reminder');
  cy.get('[data-cy=sequence-preview]').should('contain', 'First reminder').and('contain', 'Last reminder');
  cy.get('[data-cy=btn-start]').should('be.enabled');
  cy.get('[data-cy=btn-save]').click();
  cy.window().its('savedCampaign.delivery_rules').should('deep.equal', {
    mode: 'opened_no_click', gap: 48, stop: 'Purchased', prior: [], steps: [{ subject: 'Last reminder', days: 3 }],
  });
});

it('reviews the configured split, wait time and winning metric before saving', () => {
  visit('campaign');
  cy.get('[data-cy=step-campaign]').click();
  cy.get('[data-cy=subject-test] input[type=checkbox]').check({ force: true });
  cy.get('input[name=subject_b]').type('Hello');
  cy.get('[data-cy=test-share]').click();
  cy.contains('[role=option]', /^15% each$/).click();
  cy.get('[data-cy=test-duration]').click();
  cy.contains('[role=option]', /^20 hours$/).click();
  cy.get('[data-cy=test-metric]').click();
  cy.contains('[role=option]', 'Unique click rate').click();
  cy.get('[data-cy=step-review]').click();
  cy.get('.review-row').should('contain', 'groups of 6 each').and('contain', '30 recipients remaining')
    .and('contain', '20 hours').and('contain', 'click rate');
  cy.get('[data-cy=btn-save]').click();
  cy.window().its('savedCampaign.subject_settings').should('deep.equal', { percent: 15, hours: 20, metric: 'clicks' });
});

it('holds delivery until a manual winner is confirmed', () => {
  visit('manual-winner');
  cy.get('[data-cy=step-review]').click();
  cy.get('[data-cy=subject-results]').should('contain', '3 (30.0%)').and('contain', '5 (50.0%)');
  cy.get('[data-cy=btn-recover]').should('not.exist');
  cy.get('[data-cy=choose-A]').click();
  cy.contains('[role=dialog] button', 'Cancel').click();
  cy.window().its('delivery').should('not.exist');
  cy.get('[data-cy=choose-B]').click();
  cy.get('[role=dialog]').should('contain', 'Another subject');
  cy.get('[data-cy=send-winner]').click();
  cy.window().its('delivery').should('deep.equal', { id: 'abc', status: 'running', winner: 'B' });
});

it('reviews calendar overlap before confirming a drag and preserves local time', () => {
  visit('calendar');
  cy.get('.month .day').should('have.length.at.least', 28);
  cy.contains('.event', 'Follow-up').should('be.visible');
  cy.contains('button', 'Week').click();
  cy.get('.week .day').should('have.length', 7);
  cy.get('[aria-label="Next period"]').click();
  cy.get('.week .day').eq(4).contains('.event', 'Summer newsletter').should('be.visible');
  const dataTransfer = new DataTransfer();
  cy.get('.week .day').eq(4).contains('.event', 'Summer newsletter').trigger('dragstart', { dataTransfer });
  cy.get('.week .day').eq(5).trigger('dragover', { dataTransfer }).trigger('drop', { dataTransfer });
  cy.get('[data-cy=overlaps]').should('contain', '8 shared');
  cy.window().its('moved').should('not.exist');
  cy.get('input[type=datetime-local]').invoke('val').should('match', /T14:30$/);
  cy.get('[data-cy=confirm-move]').click();
  cy.window().its('moved').should('include', { id: 'abc', revision: 'version' });
  cy.get('.week .day').eq(5).should('contain', 'Summer newsletter');
});

it('compares lifetime rates and displays an inert heatmap with repeated destination totals', () => {
  visit('insights');
  cy.get('[data-cy=campaign-insights]').should('contain', '+6.0 pp').and('contain', '-10.0 pp');
  cy.get('[data-cy=open-heatmap]').click();
  cy.get('iframe.heatmap').should('have.attr', 'sandbox', '');
  cy.get('iframe.heatmap').invoke('attr', 'srcdoc').then((html) => {
    expect(html.match(/7 clicks/g)).to.have.length(2);
    expect(html).not.to.include('href=');
    expect(html).not.to.include('example.org/pixel');
    expect(html).not.to.include('<script');
  });
});

it('previews and restores a previous message without changing the audience or sending', () => {
  visit('campaign');
  cy.get('[data-cy=message-library]').click();
  cy.get('[data-cy=preview-version]').click();
  cy.contains('Previous preview').should('be.visible');
  cy.window().its('savedCampaign').should('not.exist');
  cy.get('[data-cy=replace-message]').click();
  cy.contains('Unsaved changes').should('be.visible');
  cy.get('[data-cy=btn-save]').first().click();
  cy.window().its('savedCampaign.subject').should('eq', 'Last week');
  cy.window().its('savedCampaign.body').should('contain', 'Restored text');
  cy.window().its('savedCampaign.list_record_ids').should('deep.equal', ['news']);
  cy.window().its('delivery').should('not.exist');
});

it('uses a private preset in a new draft and keeps the chosen list', () => {
  visit('new-campaign');
  cy.get('input[name=name]').type('Spring launch');
  cy.get('[data-cy=message-library]').click();
  cy.contains('[role=dialog] button', 'Preview').click();
  cy.contains('Fresh news').should('be.visible');
  cy.get('[data-cy=replace-message]').click();
  cy.get('input[name=subject]').should('have.value', 'This week');
  cy.get('[data-cy=btn-continue]').click();
  cy.contains('Choose your audience').should('be.visible');
  cy.get('[data-cy=btn-continue]').click();
  cy.window().its('createdCampaign').should('include', {
    body: '<p>Fresh news</p>', body_source: 'Source', altbody: 'Plain text', content_type: 'html', subject: 'This week',
  });
  cy.window().its('createdCampaign.attribs.preheader').should('eq', 'Highlights');
  cy.window().its('createdCampaign.list_record_ids').should('deep.equal', ['news']);
});

it('blocks delivery until a teammate approves the saved draft', () => {
  visit('campaign');
  cy.get('[data-cy=step-review]').click();
  cy.get('[data-cy=team-review] input[type=checkbox]').check({ force: true });
  cy.get('[data-cy=review-comment] textarea').first().type('Please check the offer');
  cy.get('[data-cy=request-review]').click();
  cy.contains('Awaiting review').should('be.visible');
  cy.window().its('reviewEntry.required').should('eq', true);
  cy.get('[data-cy=btn-start]').should('be.disabled');
  cy.get('[data-cy=approve-review]').should('not.exist');
  cy.window().then(win => { win.reviewer = true; });
  cy.contains('[data-cy=team-review] button', 'Refresh').click();
  cy.get('[data-cy=approve-review]').click();
  cy.get('[data-cy=btn-start]').should('be.enabled');
  cy.window().its('delivery').should('not.exist');
  cy.get('[data-cy=step-campaign]').click();
  cy.get('input[name=subject]').type(' changed');
  cy.get('[data-cy=step-review]').click();
  cy.get('[data-cy=btn-start]').should('be.disabled');
});

it('starts the approved version without another save', () => {
  visit('campaign');
  cy.get('[data-cy=step-review]').click();
  cy.get('[data-cy=team-review] input[type=checkbox]').check({ force: true });
  cy.get('[data-cy=request-review]').click();
  cy.contains('Awaiting review').should('be.visible');
  cy.window().then(win => { win.reviewer = true; win.confirmDelivery = true; });
  cy.contains('[data-cy=team-review] button', 'Refresh').click();
  cy.get('[data-cy=approve-review]').click();
  cy.get('[data-cy=btn-start]').should('be.enabled').click();
  cy.window().its('delivery.status').should('eq', 'running');
  cy.window().its('savedCampaign').should('not.exist');
});

it('filters campaign notifications and marks only the selected revision read', () => {
  visit('inbox');
  cy.get('[data-cy=inbox-row]').should('have.length', 4);
  cy.get('[data-cy=inbox-review]').click();
  cy.get('[data-cy=inbox-row]').should('have.length', 1).and('contain', 'Review requested');
  cy.contains('a', 'Review draft').should('have.attr', 'href').and('include', '/campaigns/c0#review');
  cy.contains('button', 'Mark read').click();
  cy.window().its('readItem').should('deep.equal', { id: 'c0', token: 'token-0', seen: true });
  cy.get('[data-cy=inbox-unread] input').check({ force: true });
  cy.contains('No unread items here').should('be.visible');
  cy.get('[data-cy=inbox-scheduled]').click();
  cy.contains('View schedule').should('be.visible');
  cy.get('[data-cy=inbox-failures]').click();
  cy.contains('Delivery interrupted').should('be.visible');
  cy.window().its('delivery').should('not.exist');
});

it('applies a suggested send time and inspects frequent recipients without scheduling', () => {
  visit('campaign');
  cy.window().then(win => {
    win.reviewChecks = { fatigue: 1, unsubscribe: true, fieldsChecked: true };
    win.sendHistory = Array.from({ length: 6 }, (_, i) => ({
      sent: 100, clicks: i < 3 ? 20 : 3, opens: 40,
      started: i < 3 ? '2026-04-01T09:00:00' : '2026-04-02T20:30:00',
    }));
  });
  cy.get('[data-cy=step-review]').click();
  cy.contains('Audience fatigue risk').should('exist');
  cy.get('[data-cy=view-fatigue]').click();
  cy.contains('frequent@example.org').should('be.visible');
  cy.contains('4 campaign emails').should('be.visible');
  cy.get('[aria-label="Close recipients"]').click();
  cy.contains('Find a time').click();
  cy.get('[data-cy=apply-time]').click();
  cy.get('[data-cy=send_at] input').invoke('val').should('match', /T10:00$/);
  cy.get('[data-cy=btn-schedule]').should('exist');
  cy.window().its('delivery').should('not.exist');
});

it('reports unique converters separately from repeat purchases', () => {
  visit('insights');
  cy.get('[data-cy=conversions]').should('contain', 'purchase').and('contain', 'USD 45.00').and('contain', '2.00%');
  cy.contains('How to report conversions').click();
  cy.contains('/mailapi/campaigns/abc/conversions').should('be.visible');
});
