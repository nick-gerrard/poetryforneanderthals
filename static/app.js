(function () {
  var body = document.body;

  // ---------- toast ----------
  var toastEl = document.getElementById('toast'), toastTimer;
  function toast(msg) {
    if (!toastEl) return;
    toastEl.textContent = msg;
    toastEl.classList.add('show');
    clearTimeout(toastTimer);
    toastTimer = setTimeout(function () { toastEl.classList.remove('show'); }, 3500);
  }
  body.addEventListener('htmx:responseError', function (e) {
    if (e.detail.requestConfig.verb !== 'get') {
      toast(e.detail.xhr.responseText || "That didn't work");
    }
  });

  // ---------- countdown ----------
  // The server sends remaining ms; we anchor a local end timestamp per turn so
  // htmx redraws never reset or stutter the countdown.
  var timerTurn = null;
  var timerEnd = 0;
  var expiredTurn = null;

  function syncTimer() {
    var el = document.querySelector('.timer[data-remaining-ms]');
    if (!el) {
      timerTurn = null;
      timerEnd = 0;
      return;
    }
    var turn = el.dataset.turn || '';
    var rem = Number(el.dataset.remainingMs);
    if (isNaN(rem)) return;
    var candidateEnd = Date.now() + rem;
    if (turn !== timerTurn || timerEnd === 0 || Math.abs(candidateEnd - timerEnd) > 2500) {
      timerTurn = turn;
      timerEnd = candidateEnd;
    }
  }

  function tickTimer() {
    var el = document.querySelector('.timer[data-remaining-ms]');
    if (!el || timerEnd === 0) return;
    var remMs = Math.max(0, timerEnd - Date.now());
    var secs = Math.ceil(remMs / 1000);
    el.textContent = Math.floor(secs / 60) + ':' + String(secs % 60).padStart(2, '0');
    el.classList.toggle('low', secs <= 10);
    if (remMs <= 0 && expiredTurn !== timerTurn) {
      expiredTurn = timerTurn;
      var g = document.getElementById('game');
      if (g && window.htmx) htmx.trigger(g, 'refresh');
    }
  }

  syncTimer();
  tickTimer();
  setInterval(tickTimer, 200);

  // ---------- htmx lifecycle ----------
  body.addEventListener('htmx:beforeRequest', function (e) {
    if (e.detail.elt.id === 'game' && document.hidden) e.preventDefault();
  });
  body.addEventListener('htmx:afterSwap', function (e) {
    if (e.detail.target.id !== 'game') return;
    syncTimer();
    tickTimer();
  });
  document.addEventListener('visibilitychange', function () {
    if (document.hidden) return;
    var g = document.getElementById('game');
    if (g && window.htmx) htmx.trigger(g, 'refresh');
  });

  // ---------- home ----------
  document.addEventListener('keydown', function (e) {
    if (e.key !== 'Enter' || e.target.id !== 'code') return;
    e.preventDefault();
    e.target.form.querySelector('[formaction="/join"]').click();
  });

  // ---------- invite link ----------
  document.addEventListener('click', function (e) {
    var b = e.target.closest('#copy-link');
    if (!b) return;
    var url = location.origin + b.dataset.path;
    if (navigator.clipboard) {
      navigator.clipboard.writeText(url).then(
        function () { toast('Invite link copied'); },
        function () { prompt('Copy this link:', url); }
      );
    } else {
      prompt('Copy this link:', url);
    }
  });
})();
