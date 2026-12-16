import DOMPurify from 'dompurify';

// Escape template delimiters inside attribute values before the HTML parser
// sees quoted arguments, e.g. href="{{ TrackLink "https://example.org" }}".
const expression = /{{[^{}]*}}/g;
export function encodeGoTemplates(html) {
  return html.replace(expression, (action) => action.replaceAll('"', '&quot;')
    .replaceAll("'", '&#39;').replaceAll('<', '&lt;').replaceAll('>', '&gt;'));
}

export function decodeGoTemplates(html) {
  return html.replace(expression, (action) => {
    // Never turn an encoded quote into a new HTML attribute.
    const raw = action.replaceAll('&lt;', '<').replaceAll('&gt;', '>')
      .replaceAll('&quot;', '"').replaceAll('&#39;', "'").replaceAll('&amp;', '&');
    return /<\/?[a-z!]|[\s"'/][\w:-]+\s*=/i.test(raw) ? action : raw;
  });
}

export function safeURL(value, image = false) {
  const url = value.replace(/[\u0000-\u0020\u007f-\u009f]/g, '');
  if (!/^[^/?#]+:/.test(url)) return true;
  return /^(https?:|{{)/i.test(url) || (image
    ? /^(cid:|data:image\/(?:gif|png|jpeg|webp|avif);base64,)/i.test(url)
    : /^(mailto|tel|sms):/i.test(url));
}

const config = {
  USE_PROFILES: { html: true },
  FORBID_TAGS: ['script', 'iframe', 'object', 'embed', 'form', 'input', 'button', 'textarea', 'select', 'video', 'audio'],
  FORBID_ATTR: ['srcset', 'autofocus', 'contenteditable', 'formaction', 'ping', 'srcdoc'],
  ADD_ATTR: ['target'],
};

// Browsers move ordinary text between rows or cells outside the table.
// Template elements keep the parser position. Squire strips template nodes,
// so use inert hidden inputs only inside the editor (including undo snapshots).
const tableActions = /(<(?:table|thead|tbody|tfoot|tr|colgroup|\/(?:thead|tbody|tfoot|tr|th|td|caption|colgroup))\b[^>]*>\s*)((?:{{[^{}]*}}\s*)+)/gi;
export function restoreTableActions(html) {
  return html.replace(/<input type="hidden" data-rte-action="([^"]*)">/g,
    (_, action) => decodeGoTemplates(action));
}

function clean(html, whole = false, editing = false) {
  const actions = [];
  html = (html || '').replace(tableActions, (match, tag, group, offset, source) => {
    // Open an implicit row group before the condition, so its closing tag
    // stays outside the condition even when no rows are rendered.
    if (/^<(?:table|\/(?:thead|tbody|caption|colgroup))\b/i.test(tag)
      && /^<tr\b/i.test(source.slice(offset + match.length))) tag += '<tbody>';
    return tag + `<template data-rte-index="${actions.push(group) - 1}"></template>`;
  });
  const root = DOMPurify.sanitize(encodeGoTemplates(html), {
    ...config, WHOLE_DOCUMENT: whole, RETURN_DOM: whole, RETURN_DOM_FRAGMENT: !whole,
    FORBID_TAGS: whole ? config.FORBID_TAGS : [...config.FORBID_TAGS, 'style'],
  });
  for (const el of root.querySelectorAll('[href],[src],[background],[style],style')) {
    for (const key of ['href', 'src', 'background']) {
      if (el.hasAttribute(key) && !safeURL(el.getAttribute(key), key !== 'href')) el.removeAttribute(key);
    }
    const unsafe = /expression\s*\(|(?:javascript|vbscript)\s*:|@import|-moz-binding|behavior\s*:/i;
    if (unsafe.test(el.getAttribute('style'))) el.removeAttribute('style');
    if (el.tagName === 'STYLE' && unsafe.test(el.textContent)) el.remove();
  }
  for (const marker of root.querySelectorAll('template[data-rte-index]')) {
    const action = actions[Number(marker.dataset.rteIndex)];
    if (!action) {
      marker.remove();
    } else if (editing) {
      const input = document.createElement('input');
      input.type = 'hidden';
      input.dataset.rteAction = action;
      marker.replaceWith(input);
    } else {
      marker.replaceWith(document.createTextNode(action));
    }
  }
  return root;
}

export const sanitizeToDOMFragment = (html) => clean(html, false, true);

export function sanitizeHTML(html) {
  if (/<(?:html|body)(?:\s|>)/i.test(html)) {
    const doc = clean(html, true);
    const doctype = /^\s*<!doctype html>/i.test(html) ? '<!DOCTYPE html>\n' : '';
    return doctype + decodeGoTemplates(doc.outerHTML);
  }
  const holder = document.createElement('div');
  holder.append(clean(html));
  return decodeGoTemplates(holder.innerHTML);
}
