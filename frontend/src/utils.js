import dayjs from 'dayjs';
import dayDuration from 'dayjs/plugin/duration';
import relativeTime from 'dayjs/plugin/relativeTime';
import updateLocale from 'dayjs/plugin/updateLocale';

import { openConfirm, openPrompt } from './utils/confirmDialog';
import { pushToast } from './utils/toast';

dayjs.extend(updateLocale);
dayjs.extend(relativeTime);
dayjs.extend(dayDuration);

const reEmail = /(.+?)@(.+?)/ig;
const prefKey = 'listpocket_pref';
const legacyPrefKey = 'listmonk_pref';

const htmlEntities = {
  '&': '&amp;',
  '<': '&lt;',
  '>': '&gt;',
  '"': '&quot;',
  "'": '&#39;',
  '/': '&#x2F;',
  '`': '&#x60;',
  '=': '&#x3D;',
};

export default class Utils {
  constructor(i18n) {
    this.i18n = i18n;
    this.intlNumFormat = new Intl.NumberFormat();

    if (i18n) {
      this.updateRelativeTimeLocale();
    }
  }

  updateRelativeTimeLocale = () => {
    if (!this.i18n) {
      return;
    }

    dayjs.updateLocale('en', {
      relativeTime: {
        future: '%s',
        past: '%s',
        s: `${this.i18n.tc('globals.terms.second', 2)}`,
        m: `1 ${this.i18n.tc('globals.terms.minute', 1)}`,
        mm: `%d ${this.i18n.tc('globals.terms.minute', 2)}`,
        h: `1 ${this.i18n.tc('globals.terms.hour', 1)}`,
        hh: `%d ${this.i18n.tc('globals.terms.hour', 2)}`,
        d: `1 ${this.i18n.tc('globals.terms.day', 1)}`,
        dd: `%d ${this.i18n.tc('globals.terms.day', 2)}`,
        M: `1 ${this.i18n.tc('globals.terms.month', 1)}`,
        MM: `%d ${this.i18n.tc('globals.terms.month', 2)}`,
        y: `${this.i18n.tc('globals.terms.year', 1)}`,
        yy: `%d ${this.i18n.tc('globals.terms.year', 2)}`,
      },
    });
  };

  getDate = (d) => dayjs(d);

  // Parses an ISO timestamp to a simpler form.
  niceDate = (stamp, showTime) => {
    if (!stamp) {
      return '';
    }

    const d = dayjs(stamp);
    const day = this.i18n.t(`globals.days.${d.day() + 1}`);
    const month = this.i18n.t(`globals.months.${d.month() + 1}`);
    let out = d.format(`[${day},] DD [${month}] YYYY`);
    if (showTime) {
      out += d.format(', HH:mm');
    }

    return out;
  };

  duration = (start, end) => {
    const a = dayjs(start);
    const b = dayjs(end);
    const d = dayjs.duration(Math.abs(b.diff(a)));

    const parts = [
      Math.floor(d.asDays()) && `${Math.floor(d.asDays())}d`,
      d.hours() && `${d.hours()}h`,
      d.minutes() && `${d.minutes()}m`,
      d.seconds() && `${d.seconds()}s`,
    ].filter(Boolean);

    return `${b.isBefore(a) ? '-' : ''}${parts.join(' ')}`;
  };

  // Simple, naive, e-mail address check.
  validateEmail = (e) => e.match(reEmail);

  niceNumber = (n) => {
    if (n === null || n === undefined) {
      return 0;
    }

    let pfx = '';
    let div = 1;

    if (n >= 1.0e+9) {
      pfx = 'b';
      div = 1.0e+9;
    } else if (n >= 1.0e+6) {
      pfx = 'm';
      div = 1.0e+6;
    } else if (n >= 1.0e+4) {
      pfx = 'k';
      div = 1.0e+3;
    } else {
      return n;
    }

    // Whole number without decimals.
    const out = (n / div);
    if (Math.floor(out) === n) {
      return out + pfx;
    }

    return out.toFixed(2) + pfx;
  };

  formatNumber(v) {
    return this.intlNumFormat.format(v);
  }

  // Parse one or more query ids and return as an array of strings.
  parseQueryIDs = (ids) => {
    if (!ids) {
      return [];
    }

    if (typeof ids === 'string') {
      return [ids];
    }

    if (typeof ids === 'number') {
      return [`${ids}`];
    }

    return ids.map((id) => `${id}`);
  };

  // https://stackoverflow.com/a/12034334
  escapeHTML = (html) => html.replace(/[&<>"'`=/]/g, (s) => htmlEntities[s]);

  titleCase = (str) => str[0].toUpperCase() + str.substr(1).toLowerCase();

  // UI shortcuts. Returns a promise; callbacks are optional for existing call sites.
  confirm = (msg, onConfirm, onCancel) => {
    const message = !msg && this.i18n ? this.i18n.t('globals.messages.confirm') : msg;
    return openConfirm({ message }).then((ok) => {
      if (ok) {
        if (typeof onConfirm === 'function') {
          onConfirm();
        }
        return true;
      }
      if (typeof onCancel === 'function') {
        onCancel();
      }
      return false;
    });
  };

  prompt = (msg, inputAttrs, onConfirm, onCancel) => {
    const attrs = inputAttrs && typeof inputAttrs === 'object' ? inputAttrs : {};
    return openPrompt({
      message: msg || '',
      title: msg || '',
      value: attrs.value || '',
      placeholder: attrs.placeholder || '',
    }).then((value) => {
      if (value !== null && value !== false) {
        if (typeof onConfirm === 'function') {
          onConfirm(value);
        }
        return value;
      }
      if (typeof onCancel === 'function') {
        onCancel();
      }
      return null;
    });
  };

  toast = (msg, typ, duration) => {
    pushToast(msg, typ, duration);
  };

  // Takes a props.row from a Buefy b-column <td> template and
  // returns a `data-id` attribute which Buefy then applies to the td.
  tdID = (row) => ({ 'data-id': row.id.toString() });

  camelString = (str) => {
    const s = str.replace(/[-_\s]+(.)?/g, (match, chr) => (chr ? chr.toUpperCase() : ''));
    return s.substr(0, 1).toLowerCase() + s.substr(1);
  };

  // camelKeys recursively camelCases all keys in a given object (array or {}).
  // For each key it traverses, it passes a dot separated key path to an optional testFunc() bool.
  // so that it can camelcase or leave a particular key alone based on what testFunc() returns.
  // eg: The keypath for {"data": {"results": ["created_at": 123]}} is
  // .data.results.*.created_at (array indices become *)
  // testFunc() can examine this key and return true to convert it to camelcase
  // or false to leave it as-is.
  camelKeys = (obj, testFunc, keys) => {
    if (obj === null) {
      return obj;
    }

    if (Array.isArray(obj)) {
      return obj.map((o) => this.camelKeys(o, testFunc, `${keys || ''}.*`));
    }

    if (obj.constructor === Object) {
      // Built in place: spreading the accumulator per key made this
      // quadratic in the number of keys on large API responses.
      const result = {};
      Object.keys(obj).forEach((key) => {
        const keyPath = `${keys || ''}.${key}`;
        let k = key;

        // If there's no testfunc or if a function is defined and it returns true, convert.
        if (testFunc === undefined || testFunc(keyPath)) {
          k = this.camelString(key);
        }

        result[k] = this.camelKeys(obj[key], testFunc, keyPath);
      });
      return result;
    }

    return obj;
  };

  readPrefs = () => {
    const raw = localStorage.getItem(prefKey) ?? localStorage.getItem(legacyPrefKey);
    if (raw === null) {
      return {};
    }

    try {
      return JSON.parse(raw) || {};
    } catch {
      return {};
    }
  };

  getPref = (key) => {
    const p = this.readPrefs();
    return key in p ? p[key] : null;
  };

  setPref = (key, val) => {
    const p = this.readPrefs();
    p[key] = val;
    localStorage.setItem(prefKey, JSON.stringify(p));
  };
}
