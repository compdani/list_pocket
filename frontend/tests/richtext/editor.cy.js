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
