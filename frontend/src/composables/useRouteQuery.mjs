import { computed, reactive, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';

const names = { perPage: 'per_page', orderBy: 'order_by', subStatus: 'subscription_status', listRecordID: 'list_record_id' };

export function tableQuery(columns, order = 'asc', perPage = 20) {
  return { page: 1, perPage, orderBy: columns, order: [order, order === 'asc' ? 'desc' : 'asc'] };
}

// An array lists allowed values in default-first order. An empty array
// accepts repeated query parameters (for example, multiple tags).
export function readQuery(schema, query) {
  return Object.fromEntries(Object.entries(schema).map(([key, spec]) => {
    const raw = query[names[key] || key];
    const value = typeof raw === 'string' ? raw : '';
    if (Array.isArray(spec)) {
      if (spec.length) return [key, spec.includes(value) ? value : spec[0]];
      return [key, [...new Set([].concat(raw || []).filter((v) => typeof v === 'string' && v))]];
    }
    if (typeof spec === 'number') {
      const n = Number(value);
      const max = key === 'perPage' ? 50 : 1000000;
      return [key, Number.isInteger(n) && n > 0 && n <= max ? n : spec];
    }
    return [key, value || spec];
  }));
}

export function writeQuery(schema, state, query) {
  const next = { ...query };
  const defaults = readQuery(schema, {});
  for (const key of Object.keys(schema)) {
    const name = names[key] || key;
    const val = state[key];
    if (val == null || val === '' || val === defaults[key] || (Array.isArray(val) && !val.length)) delete next[name];
    else next[name] = Array.isArray(val) ? val : String(val);
  }
  return next;
}

export function useRouteQuery(schema) {
  const route = useRoute();
  const router = useRouter();
  const name = route.name;
  const read = () => readQuery(schema, route.query);
  let pending;
  let restore;
  watch(() => route.fullPath, (path) => {
    if (route.name === name && path !== pending) restore?.(read());
    pending = undefined;
  });
  function save(state) {
    if (route.name !== name) return;
    const target = { path: route.path, query: writeQuery(schema, state, route.query), hash: route.hash };
    const path = router.resolve(target).fullPath;
    if (path === route.fullPath || path === pending) return;
    pending = path;
    router.replace(target);
  }
  return { read, save, onChange(fn) { restore = fn; } };
}

export function useLocalTable(columns, defaultOrder = 'asc') {
  const routeQuery = useRouteQuery({ ...tableQuery(columns, defaultOrder, 10), query: '' });
  const local = reactive(routeQuery.read());
  routeQuery.onChange((state) => Object.assign(local, state));
  watch(local, () => routeQuery.save(local));
  const sortBy = computed(() => local.orderBy ? [{ key: local.orderBy, order: local.order }] : []);
  function options({ page, itemsPerPage, sortBy: sort }) {
    Object.assign(local, { page, perPage: itemsPerPage, orderBy: sort[0]?.key || columns[0], order: sort[0]?.order || defaultOrder });
  }
  return { local, sortBy, options };
}
