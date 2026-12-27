(function () {
  var PFN = (window.PFN = window.PFN || {});
  var root = document.documentElement;
  var reduced = window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches;

  // ---------- pointer / tilt torchlight on home ----------
  if (!reduced) {
    var trackTarget = document.querySelector('[data-torch-track]');
    if (trackTarget) {
      var tx = 50, ty = 18;
      window.addEventListener('pointermove', function (e) {
        var nx = Math.max(15, Math.min(85, (e.clientX / window.innerWidth) * 100));
        var ny = Math.max(8, Math.min(72, (e.clientY / window.innerHeight) * 100));
        tx = tx + (nx - tx) * 0.25;
        ty = ty + (ny - ty) * 0.25;
        root.style.setProperty('--torch-x', tx.toFixed(1) + '%');
        root.style.setProperty('--torch-y', ty.toFixed(1) + '%');
      }, { passive: true });

      window.addEventListener('deviceorientation', function (e) {
        if (e.gamma == null || e.beta == null) return;
        var nx = Math.max(20, Math.min(80, 50 + e.gamma * 0.7));
        var ny = Math.max(10, Math.min(60, 22 + (e.beta - 45) * 0.4));
        root.style.setProperty('--torch-x', nx.toFixed(1) + '%');
        root.style.setProperty('--torch-y', ny.toFixed(1) + '%');
      }, { passive: true });
    }
  }

  // ---------- countdown & burning torch ----------
  var timerTurn = null;
  var timerEnd = 0;
  var timerTotal = 90000;
  var expiredTurn = null;
  var lastBeatAt = 0;

  function syncTimer() {
    var el = document.querySelector('.timer[data-remaining-ms]');
    if (!el) {
      timerTurn = null;
      timerEnd = 0;
      document.body.classList.remove('urgent');
      return;
    }
    var turn = el.dataset.turn || '';
    var rem = Number(el.dataset.remainingMs);
    var tot = Number(el.dataset.totalMs);
    if (isNaN(rem)) return;
    if (!isNaN(tot) && tot > 0) timerTotal = tot;
    var candidateEnd = Date.now() + rem;
    if (turn !== timerTurn || timerEnd === 0 || Math.abs(candidateEnd - timerEnd) > 2500) {
      timerTurn = turn;
      timerEnd = candidateEnd;
    }
  }

  function tickTimer() {
    var el = document.querySelector('.timer[data-remaining-ms]');
    if (!el || timerEnd === 0) {
      document.body.classList.remove('urgent');
      return;
    }
    var now = Date.now();
    var remMs = Math.max(0, timerEnd - now);
    var secs = Math.ceil(remMs / 1000);
    el.textContent = Math.floor(secs / 60) + ':' + String(secs % 60).padStart(2, '0');

    var urgent = secs <= 15 && remMs > 0;
    el.classList.toggle('low', urgent);
    document.body.classList.toggle('urgent', urgent);

    var burn = document.querySelector('.torch-burn');
    if (burn) {
      var pct = Math.max(2, Math.min(100, (remMs / timerTotal) * 100));
      burn.style.setProperty('--torch-pct', pct.toFixed(1) + '%');
    }

    if (urgent && PFN.sound) {
      var interval = secs <= 5 ? 480 : secs <= 10 ? 680 : 920;
      if (now - lastBeatAt >= interval) {
        lastBeatAt = now;
        PFN.sound.heartbeat();
      }
    }

    if (remMs <= 0 && expiredTurn !== timerTurn) {
      expiredTurn = timerTurn;
      var g = document.getElementById('game');
      if (g && window.htmx) htmx.trigger(g, 'refresh');
    }
  }

  // ---------- Wake Lock during active turn ----------
  var wakeLock = null;

  function syncWakeLock() {
    var g = document.getElementById('game');
    var active = g && g.dataset.phase === 'turn' && !document.hidden;
    if (active) {
      if (!wakeLock && navigator.wakeLock && navigator.wakeLock.request) {
        navigator.wakeLock.request('screen').then(function (lock) {
          wakeLock = lock;
          lock.addEventListener('release', function () { wakeLock = null; });
        }).catch(function () {});
      }
    } else if (wakeLock) {
      wakeLock.release().catch(function () {});
      wakeLock = null;
    }
  }

  setInterval(tickTimer, 150);

  PFN.torch = {
    sync: function () {
      syncTimer();
      tickTimer();
      syncWakeLock();
    }
  };
})();
