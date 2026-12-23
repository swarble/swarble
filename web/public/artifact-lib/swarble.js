// Swarble's helper for the pages of artifacts, which Swarble loads into
// every page before its own scripts. A page runs sandboxed, in a frame of
// Swarble's web UI, and reaches nothing but its own files: the UI hands it
// its data, as a message, each time it is fetched.
//
//   swarble.onData((data, info) => { ... })
//     data.<source name> is what that source gave: JSON as it came, or
//     text, as a string. info.refreshedAt is when the data was fetched
//     (Unix milliseconds), info.fetchedAt.<name> when each source's was,
//     and info.errors.<name> why a source couldn't be fetched the last
//     time, if it couldn't: its data is then what it gave before.
//   swarble.refresh()
//     asks for fresh data, which comes to onData.
//   swarble.data, swarble.info
//     the data and info it got last; null until then.
//
// Links to other sites open in a new tab: the page's frame stays the page.
;(function () {
  if (window.swarble) return
  var listeners = []
  var last = null

  function call(fn, m) {
    try {
      fn(m.data, m.info)
    } catch (err) {
      console.error(err)
    }
  }

  window.swarble = {
    onData: function (fn) {
      listeners.push(fn)
      if (last) call(fn, last)
    },
    refresh: function () {
      window.parent.postMessage({ swarble: 'refresh' }, '*')
    },
    get data() {
      return last ? last.data : null
    },
    get info() {
      return last ? last.info : null
    },
  }

  window.addEventListener('message', function (e) {
    var m = e.data
    if (e.source !== window.parent || !m || m.swarble !== 'data') return
    last = m
    listeners.slice().forEach(function (fn) {
      call(fn, m)
    })
  })

  document.addEventListener(
    'click',
    function (e) {
      var a = e.target && e.target.closest && e.target.closest('a[href]')
      if (!a || a.getAttribute('href').charAt(0) === '#' || (a.target && a.target !== '_self')) return
      a.target = '_blank'
      a.rel = 'noopener'
    },
    true,
  )

  window.parent.postMessage({ swarble: 'ready' }, '*')
})()
