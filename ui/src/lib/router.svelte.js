// Router hash sederhana: #/hosts, #/jobs/12, ...
function parse() {
  const h = location.hash.replace(/^#\/?/, '')
  const [name = 'overview', ...rest] = h.split('/')
  return { name: name || 'overview', params: rest }
}

export const route = $state(parse())

window.addEventListener('hashchange', () => Object.assign(route, parse()))

export function go(path) {
  location.hash = '#/' + path
}
