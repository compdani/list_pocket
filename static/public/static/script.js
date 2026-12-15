// Shared behaviour for the public subscription pages.
(function () {
  'use strict';

  // US phone input: a formatted display field mirrors into a hidden E.164 field.
  function usDigits(value) {
    var digits = (value || '').replace(/\D/g, '');
    if (digits.length === 11 && digits.charAt(0) === '1') {
      digits = digits.slice(1);
    }
    return digits.slice(0, 10);
  }

  function formatUSPhone(value) {
    var d = usDigits(value);
    if (!d) return '';
    if (d.length < 4) return '(' + d;
    if (d.length < 7) return '(' + d.slice(0, 3) + ') ' + d.slice(3);
    return '(' + d.slice(0, 3) + ') ' + d.slice(3, 6) + '-' + d.slice(6);
  }

  function normalizeUSPhone(value) {
    var d = usDigits(value);
    if (!d) return '';
    return d.length === 10 ? '+1' + d : '+' + d;
  }

  function initPhone(form) {
    var stored = form.querySelector('input[name="phone"]');
    var display = form.querySelector('[data-phone-display]');
    if (!stored || !display) return;

    function sync() {
      display.value = formatUSPhone(display.value);
      stored.value = normalizeUSPhone(display.value);
    }

    display.value = formatUSPhone(stored.value);
    stored.value = normalizeUSPhone(display.value);
    display.addEventListener('input', sync);
    display.addEventListener('blur', sync);
    form.addEventListener('submit', sync);
  }

  // Prevent double submits and show that the request is on its way.
  function initSubmitLock(form) {
    form.addEventListener('submit', function (e) {
      if (form.dataset.submitting) {
        e.preventDefault();
        return;
      }
      // Let other submit handlers (eg: confirm dialogs) cancel first.
      setTimeout(function () {
        if (e.defaultPrevented) return;
        form.dataset.submitting = '1';
        var btn = e.submitter || form.querySelector('[type="submit"]');
        if (btn) {
          btn.setAttribute('aria-busy', 'true');
          btn.classList.add('is-loading');
        }
      }, 0);
    });
  }

  // "Unsubscribe from everything" disables the rest of the manage form.
  function initBlocklistToggle(form) {
    var toggle = form.querySelector('[data-blocklist-toggle]');
    if (!toggle) return;

    function apply() {
      form.querySelectorAll('[data-blocklist-dependent]').forEach(function (el) {
        el.disabled = toggle.checked;
      });
      form.classList.toggle('is-blocklisting', toggle.checked);
    }

    toggle.addEventListener('change', apply);
    apply();
  }

  function init() {
    document.querySelectorAll('form').forEach(function (form) {
      initPhone(form);
      initSubmitLock(form);
      initBlocklistToggle(form);
    });

    // Privacy export / wipe form.
    var dataForm = document.getElementById('data-form');
    if (dataForm) {
      dataForm.addEventListener('submit', function (e) {
        var selected = dataForm.querySelector('input[name="data-action"]:checked');
        if (!selected) {
          e.preventDefault();
          return;
        }
        if (selected.value === 'wipe' && !window.confirm(dataForm.dataset.confirmWipe || '')) {
          e.preventDefault();
          return;
        }
        dataForm.action = selected.dataset.action;
      });
    }

    // Show the back button on message pages only when there's history to go back to.
    var back = document.getElementById('btn-back');
    if (back && window.history && window.history.length >= 3) {
      back.style.display = 'inline-flex';
      back.addEventListener('click', function (e) {
        e.preventDefault();
        window.history.go(window.history.length > 2 ? -2 : -1);
      });
    }
  }

  // Coming back via the browser's back/forward cache: unlock the forms again.
  window.addEventListener('pageshow', function (e) {
    if (!e.persisted) return;
    document.querySelectorAll('form[data-submitting]').forEach(function (form) {
      delete form.dataset.submitting;
      form.querySelectorAll('.is-loading').forEach(function (btn) {
        btn.classList.remove('is-loading');
        btn.removeAttribute('aria-busy');
      });
    });
  });

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', init);
  } else {
    init();
  }
})();
