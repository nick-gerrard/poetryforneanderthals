(function () {
  var PFN = (window.PFN = window.PFN || {});
  var body = document.body;

  // ---------- toast ----------
  var toastEl = document.getElementById('toast');
  var toastTimer = null;
  function toast(msg) {
    if (!toastEl) return;
    toastEl.textContent = msg;
    toastEl.classList.add('show');
    clearTimeout(toastTimer);
    toastTimer = setTimeout(function () { toastEl.classList.remove('show'); }, 3000);
  }
  PFN.toast = toast;

  body.addEventListener('htmx:responseError', function (e) {
    if (e.detail.requestConfig.verb !== 'get') {
      toast(e.detail.xhr.responseText || 'That did not work');
    }
  });

  // ---------- htmx lifecycle ----------
  body.addEventListener('htmx:beforeRequest', function (e) {
    if (e.detail.elt.id === 'game' && document.hidden) e.preventDefault();
  });

  body.addEventListener('htmx:afterSwap', function (e) {
    if (e.detail.target.id !== 'game') return;
    if (PFN.torch) PFN.torch.sync();
    if (PFN.events) PFN.events.sync(false);
  });

  document.addEventListener('visibilitychange', function () {
    if (PFN.torch) PFN.torch.sync();
    if (document.hidden) return;
    var g = document.getElementById('game');
    if (g && window.htmx) htmx.trigger(g, 'refresh');
  });

  // ---------- home code Enter ----------
  document.addEventListener('keydown', function (e) {
    if (e.key !== 'Enter' || e.target.id !== 'code') return;
    e.preventDefault();
    var joinBtn = e.target.form && e.target.form.querySelector('[formaction="/join"]');
    if (joinBtn) joinBtn.click();
  });

  // ---------- sound toggle & share link ----------
  document.addEventListener('click', function (e) {
    if (e.target.closest('#sound-toggle')) {
      if (PFN.sound) PFN.sound.toggleMute();
      return;
    }
    var share = e.target.closest('.copy-link-btn');
    if (!share) return;
    var url = location.origin + share.dataset.path;
    if (navigator.clipboard && navigator.clipboard.writeText) {
      navigator.clipboard.writeText(url).then(
        function () { toast('Link saved!'); },
        function () { prompt('Link:', url); }
      );
    } else {
      prompt('Link:', url);
    }
  });

  // ---------- initial sync ----------
  if (PFN.sound) PFN.sound.syncButton();
  if (PFN.torch) PFN.torch.sync();
  if (PFN.events) PFN.events.sync(true);
})();
