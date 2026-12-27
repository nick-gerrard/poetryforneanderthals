(function () {
  var PFN = (window.PFN = window.PFN || {});
  var reduced = window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches;

  var lastSeq = -1;
  var lastPhase = '';
  var lastCardKey = '';
  var fxTimer = null;

  function clearFx() {
    var layer = document.getElementById('fx-layer');
    if (layer) layer.textContent = '';
  }

  function spawnSparks(count) {
    if (reduced) return;
    var layer = document.getElementById('fx-layer');
    if (!layer) return;
    for (var i = 0; i < count; i++) {
      var dot = document.createElement('span');
      dot.className = 'fx-spark';
      var ang = (Math.PI * 2 * i) / count + (Math.random() - 0.5) * 0.4;
      var dist = 70 + Math.random() * 95;
      dot.style.setProperty('--sx', Math.round(Math.cos(ang) * dist) + 'px');
      dot.style.setProperty('--sy', Math.round(Math.sin(ang) * dist - 20) + 'px');
      layer.appendChild(dot);
    }
  }

  function showBanner(kind, bigText, subText) {
    var layer = document.getElementById('fx-layer');
    if (!layer) return;
    clearTimeout(fxTimer);
    layer.textContent = '';

    var box = document.createElement('div');
    box.className = 'fx-banner ' + (kind === 'bonk' ? 'fx-bonk' : 'fx-score');

    if (kind === 'bonk') {
      var img = document.createElement('img');
      img.src = '/static/art/club.svg';
      img.alt = '';
      box.appendChild(img);
    }

    var big = document.createElement('div');
    big.className = 'fx-big';
    big.textContent = bigText;
    box.appendChild(big);

    if (subText) {
      var sub = document.createElement('div');
      sub.className = 'fx-sub';
      sub.textContent = subText;
      box.appendChild(sub);
    }

    layer.appendChild(box);
    fxTimer = setTimeout(clearFx, 1200);
  }

  function shakeScreen() {
    if (reduced) return;
    document.body.classList.remove('shaking');
    void document.body.offsetWidth;
    document.body.classList.add('shaking');
    setTimeout(function () { document.body.classList.remove('shaking'); }, 400);
  }

  function handleEvent(kind, by) {
    if (!kind) return;
    if (kind === 'hard') {
      showBanner('score', '+3', '');
      spawnSparks(16);
      if (PFN.sound) {
        PFN.sound.chime(true);
        PFN.sound.buzz([25, 30, 45]);
      }
    } else if (kind === 'easy' || kind === 'bank') {
      // Easy only marks the word; the point is banked on "Take 1".
      showBanner('score', kind === 'easy' ? 'Got it!' : '+1', '');
      spawnSparks(8);
      if (PFN.sound) {
        PFN.sound.chime(false);
        PFN.sound.buzz(25);
      }
    } else if (kind === 'bonk') {
      showBanner('bonk', 'NO!', by ? by + ' swung!' : '');
      shakeScreen();
      if (PFN.sound) {
        PFN.sound.club();
        PFN.sound.buzz([90, 40, 120]);
      }
    } else if (kind === 'skip') {
      if (PFN.sound) PFN.sound.drum();
    }
  }

  function lockNewCard() {
    var slab = document.querySelector('.stone-slab.interactive');
    var main = document.querySelector('.turn-main.bard-layout');
    if (!slab || !main) return;
    slab.classList.add('slab-enter', 'locked');
    main.classList.add('locked');
    setTimeout(function () {
      slab.classList.remove('locked');
      main.classList.remove('locked');
    }, 420);
  }

  function animateTally() {
    var el = document.querySelector('.tally-num[data-tally]');
    if (!el || reduced) return;
    var target = Number(el.dataset.tally);
    if (isNaN(target) || target === 0) return;
    var step = target > 0 ? 1 : -1;
    var cur = 0;
    var ticks = Math.min(Math.abs(target), 16);
    var ms = Math.max(35, Math.floor(420 / ticks));
    el.textContent = '0';
    var iv = setInterval(function () {
      cur += step;
      el.textContent = String(cur);
      if (cur === target) clearInterval(iv);
    }, ms);
  }

  function populateEmbers() {
    if (reduced) return;
    var field = document.querySelector('.ember-field');
    if (!field || field.childElementCount > 0) return;
    for (var i = 0; i < 18; i++) {
      var dot = document.createElement('span');
      dot.className = 'ember-dot';
      dot.style.setProperty('left', (5 + Math.random() * 90).toFixed(1) + '%');
      dot.style.setProperty('animation-delay', (Math.random() * 3.2).toFixed(2) + 's');
      dot.style.setProperty('animation-duration', (2.6 + Math.random() * 2.2).toFixed(2) + 's');
      field.appendChild(dot);
    }
  }

  function sync(isInit) {
    var g = document.getElementById('game');
    if (!g) return;
    var phase = g.dataset.phase || '';
    var seq = Number(g.dataset.eventSeq || 0);
    var cardKey = phase === 'turn' ? (g.dataset.turn + ':' + g.dataset.card) : '';

    if (isInit) {
      lastSeq = seq;
      lastPhase = phase;
      lastCardKey = cardKey;
      populateEmbers();
      return;
    }

    if (phase !== lastPhase) {
      if (phase === 'turn' && lastPhase === 'ready' && PFN.sound) {
        PFN.sound.torch();
      } else if (phase === 'recap' && lastPhase === 'turn') {
        if (PFN.sound) PFN.sound.horn();
        animateTally();
      }
      lastPhase = phase;
    }

    if (cardKey && cardKey !== lastCardKey) {
      lastCardKey = cardKey;
      lockNewCard();
    } else if (!cardKey) {
      lastCardKey = '';
    }

    if (seq > lastSeq) {
      lastSeq = seq;
      handleEvent(g.dataset.eventKind || '', g.dataset.eventBy || '');
    }

    populateEmbers();
  }

  // Immediate local club swing feedback on tap
  document.addEventListener('click', function (e) {
    var btn = e.target.closest('.club-btn');
    if (!btn) return;
    btn.classList.remove('swinging');
    void btn.offsetWidth;
    btn.classList.add('swinging');
    if (PFN.sound) {
      PFN.sound.club();
      PFN.sound.buzz(70);
    }
  });

  PFN.events = { sync: sync };
})();
