(function () {
  var PFN = (window.PFN = window.PFN || {});
  var ctx = null;
  var muted = false;

  try {
    muted = localStorage.getItem('pfn_muted') === '1';
  } catch (_) {}

  function getCtx() {
    if (muted) return null;
    if (!ctx) {
      var AC = window.AudioContext || window.webkitAudioContext;
      if (!AC) return null;
      ctx = new AC();
    }
    if (ctx.state === 'suspended') {
      ctx.resume().catch(function () {});
    }
    return ctx;
  }

  function unlock() {
    var AC = window.AudioContext || window.webkitAudioContext;
    if (!AC) return;
    if (!ctx) ctx = new AC();
    if (ctx.state === 'suspended') ctx.resume().catch(function () {});
  }

  ['pointerdown', 'keydown', 'touchstart'].forEach(function (ev) {
    window.addEventListener(ev, unlock, { once: true, passive: true });
  });

  function noiseBuf(c, dur) {
    var len = Math.floor(c.sampleRate * dur);
    var buf = c.createBuffer(1, len, c.sampleRate);
    var data = buf.getChannelData(0);
    for (var i = 0; i < len; i++) data[i] = Math.random() * 2 - 1;
    return buf;
  }

  function drum(freqStart, freqEnd, gainPeak, dur, offset) {
    var c = getCtx();
    if (!c) return;
    var t = c.currentTime + (offset || 0);
    var osc = c.createOscillator();
    var g = c.createGain();
    osc.type = 'sine';
    osc.frequency.setValueAtTime(freqStart || 130, t);
    osc.frequency.exponentialRampToValueAtTime(freqEnd || 48, t + (dur || 0.22));
    g.gain.setValueAtTime(0.001, t);
    g.gain.linearRampToValueAtTime(gainPeak || 0.45, t + 0.01);
    g.gain.exponentialRampToValueAtTime(0.001, t + (dur || 0.22));
    osc.connect(g);
    g.connect(c.destination);
    osc.start(t);
    osc.stop(t + (dur || 0.24));
  }

  function club() {
    var c = getCtx();
    if (!c) return;
    var t = c.currentTime;
    // Hollow wood bonk
    var osc = c.createOscillator();
    var g = c.createGain();
    osc.type = 'triangle';
    osc.frequency.setValueAtTime(240, t);
    osc.frequency.exponentialRampToValueAtTime(62, t + 0.16);
    g.gain.setValueAtTime(0.001, t);
    g.gain.linearRampToValueAtTime(0.65, t + 0.008);
    g.gain.exponentialRampToValueAtTime(0.001, t + 0.22);
    osc.connect(g);
    g.connect(c.destination);
    osc.start(t);
    osc.stop(t + 0.24);

    // Wood crack noise
    var src = c.createBufferSource();
    src.buffer = noiseBuf(c, 0.12);
    var filt = c.createBiquadFilter();
    filt.type = 'bandpass';
    filt.frequency.setValueAtTime(750, t);
    filt.Q.setValueAtTime(2.2, t);
    var ng = c.createGain();
    ng.gain.setValueAtTime(0.42, t);
    ng.gain.exponentialRampToValueAtTime(0.001, t + 0.11);
    src.connect(filt);
    filt.connect(ng);
    ng.connect(c.destination);
    src.start(t);

    drum(110, 40, 0.5, 0.24, 0.01);
  }

  function chime(big) {
    var c = getCtx();
    if (!c) return;
    var notes = big ? [523.25, 659.25, 783.99, 1046.5] : [523.25, 659.25];
    var t0 = c.currentTime;
    notes.forEach(function (freq, i) {
      var t = t0 + i * 0.065;
      var osc = c.createOscillator();
      var g = c.createGain();
      osc.type = 'triangle';
      osc.frequency.setValueAtTime(freq, t);
      g.gain.setValueAtTime(0.001, t);
      g.gain.linearRampToValueAtTime(big ? 0.28 : 0.22, t + 0.012);
      g.gain.exponentialRampToValueAtTime(0.001, t + (big ? 0.42 : 0.28));
      osc.connect(g);
      g.connect(c.destination);
      osc.start(t);
      osc.stop(t + 0.45);
    });
  }

  function horn() {
    var c = getCtx();
    if (!c) return;
    var t = c.currentTime;
    var osc = c.createOscillator();
    var filt = c.createBiquadFilter();
    var g = c.createGain();
    osc.type = 'sawtooth';
    osc.frequency.setValueAtTime(148, t);
    osc.frequency.linearRampToValueAtTime(132, t + 0.85);
    filt.type = 'lowpass';
    filt.frequency.setValueAtTime(520, t);
    filt.frequency.exponentialRampToValueAtTime(260, t + 0.85);
    g.gain.setValueAtTime(0.001, t);
    g.gain.linearRampToValueAtTime(0.32, t + 0.08);
    g.gain.setValueAtTime(0.28, t + 0.6);
    g.gain.exponentialRampToValueAtTime(0.001, t + 0.92);
    osc.connect(filt);
    filt.connect(g);
    g.connect(c.destination);
    osc.start(t);
    osc.stop(t + 0.95);
  }

  function torch() {
    var c = getCtx();
    if (!c) return;
    var t = c.currentTime;
    var src = c.createBufferSource();
    src.buffer = noiseBuf(c, 0.4);
    var filt = c.createBiquadFilter();
    filt.type = 'bandpass';
    filt.frequency.setValueAtTime(320, t);
    filt.frequency.exponentialRampToValueAtTime(1100, t + 0.28);
    var g = c.createGain();
    g.gain.setValueAtTime(0.001, t);
    g.gain.linearRampToValueAtTime(0.32, t + 0.09);
    g.gain.exponentialRampToValueAtTime(0.001, t + 0.38);
    src.connect(filt);
    filt.connect(g);
    g.connect(c.destination);
    src.start(t);
    drum(125, 50, 0.42, 0.26, 0.04);
  }

  function heartbeat() {
    drum(95, 44, 0.3, 0.14, 0);
    drum(82, 38, 0.22, 0.14, 0.16);
  }

  function buzz(pattern) {
    if (muted || !navigator.vibrate) return;
    try { navigator.vibrate(pattern); } catch (_) {}
  }

  function syncButton() {
    var b = document.getElementById('sound-toggle');
    if (!b) return;
    b.setAttribute('aria-pressed', muted ? 'true' : 'false');
    b.textContent = muted ? 'Mute' : 'Sound';
  }

  function toggleMute() {
    muted = !muted;
    try { localStorage.setItem('pfn_muted', muted ? '1' : '0'); } catch (_) {}
    syncButton();
    if (!muted) drum(150, 75, 0.25, 0.14, 0);
  }

  PFN.sound = {
    drum: function () { drum(135, 54, 0.36, 0.2, 0); },
    club: club,
    chime: chime,
    horn: horn,
    torch: torch,
    heartbeat: heartbeat,
    buzz: buzz,
    syncButton: syncButton,
    toggleMute: toggleMute
  };
})();
