/* Aplikasi Monitor Pro — klien
 * Tanpa framework, tanpa inline script (CSP: script-src 'self').
 */
"use strict";

(function () {
  var $ = function (id) { return document.getElementById(id); };

  var MAX_POINTS = 60;
  var charts = {};
  var reconnectDelay = 1000;
  var ws = null;
  var wsTimer = null;

  // ---------- format ----------
  function pct(v) {
    if (v == null || isNaN(v)) return "—";
    return v.toFixed(1).replace(".", ",") + "%";
  }
  function bytes(v) {
    if (v == null || isNaN(v)) return "—";
    var u = ["B", "KB", "MB", "GB", "TB"], i = 0, n = v;
    while (n >= 1024 && i < u.length - 1) { n /= 1024; i++; }
    return n.toFixed(i === 0 ? 0 : 1).replace(".", ",") + " " + u[i];
  }
  function rate(v) {
    if (v == null || isNaN(v)) return "—";
    if (v >= 1024 * 1024) return (v / 1024 / 1024).toFixed(1).replace(".", ",") + " MB/s";
    if (v >= 1024) return (v / 1024).toFixed(1).replace(".", ",") + " KB/s";
    return Math.round(v) + " B/s";
  }
  function uptime(sec) {
    if (!sec || sec < 0) return "—";
    var d = Math.floor(sec / 86400);
    var h = Math.floor((sec % 86400) / 3600);
    var m = Math.floor((sec % 3600) / 60);
    if (d > 0) return d + " hari " + h + " jam";
    if (h > 0) return h + " jam " + m + " mnt";
    return m + " menit";
  }
  function clock(d) {
    var x = d instanceof Date ? d : new Date(d);
    if (isNaN(x.getTime())) return "--:--:--";
    return String(x.getHours()).padStart(2, "0") + ":" +
           String(x.getMinutes()).padStart(2, "0") + ":" +
           String(x.getSeconds()).padStart(2, "0");
  }
  function tone(el, v) {
    if (!el) return;
    el.classList.remove("warn", "danger");
    if (v >= 85) el.classList.add("danger");
    else if (v >= 70) el.classList.add("warn");
  }

  // ---------- status ----------
  function setStatus(state) {
    var el = $("status");
    if (!el) return;
    el.classList.remove("pill-on", "pill-wait", "pill-off");
    if (state === "online") { el.classList.add("pill-on"); el.textContent = "ONLINE"; }
    else if (state === "wait") { el.classList.add("pill-wait"); el.textContent = "MENGHUBUNGKAN"; }
    else { el.classList.add("pill-off"); el.textContent = "TERPUTUS"; }
  }

  // ---------- chart dasar ----------
  function baseOptions(unit) {
    return {
      responsive: true,
      maintainAspectRatio: false,
      animation: { duration: 260 },
      interaction: { mode: "index", intersect: false },
      // Ruang bawah WAJIB >= tinggi label waktu (Chart.js butuh ~36 px untuk
      // padding 12 + font 10 + line-height). Tanpa ini label terpotong.
      layout: { padding: { top: 8, right: 10, bottom: 46, left: 2 } },
      plugins: {
        legend: { display: false },
        tooltip: {
          backgroundColor: "#0d1526",
          borderColor: "#1b2740",
          borderWidth: 1,
          titleColor: "#e9effb",
          bodyColor: "#93a4c2",
          padding: 10,
          callbacks: {
            label: function (ctx) {
              var v = ctx.parsed.y;
              return " " + ctx.dataset.label + ": " +
                (unit === "%" ? v.toFixed(1).replace(".", ",") + " %" : rate(v));
            }
          }
        }
      },
      scales: {
        x: {
          grid: { color: "rgba(27,39,64,.6)", drawTicks: false },
          border: { display: false },
          ticks: {
            color: "#6b7f9f",
            font: { size: 10 },
            maxTicksLimit: 7,
            maxRotation: 0,
            padding: 12,        // jarak label waktu ke garis chart
            align: "center"
          }
        },
        y: {
          beginAtZero: true,
          grid: { color: "rgba(27,39,64,.6)", drawTicks: false },
          border: { display: false },
          ticks: {
            color: "#6b7f9f",
            font: { size: 10 },
            maxTicksLimit: 5,
            padding: 10,        // jarak angka ke sumbu
            callback: function (v) { return unit === "%" ? v + "%" : v; }
          }
        }
      }
    };
  }

  function lineChart(id, label, color, unit) {
    var el = $(id);
    if (!el) return null;
    return new Chart(el, {
      type: "line",
      data: {
        labels: [],
        datasets: [{
          label: label,
          data: [],
          borderColor: color,
          backgroundColor: color + "22",
          fill: true,
          tension: 0.35,
          pointRadius: 0,
          borderWidth: 2
        }]
      },
      options: baseOptions(unit)
    });
  }

  function netChart() {
    var el = $("netChart");
    if (!el) return null;
    var opt = baseOptions("B/s");
    return new Chart(el, {
      type: "line",
      data: {
        labels: [],
        datasets: [
          {
            label: "RX", data: [],
            borderColor: "#f59e0b", backgroundColor: "rgba(245,158,11,.12)",
            fill: true, tension: 0.35, pointRadius: 0, borderWidth: 2
          },
          {
            label: "TX", data: [],
            borderColor: "#ef4444", backgroundColor: "rgba(239,68,68,.10)",
            fill: true, tension: 0.35, pointRadius: 0, borderWidth: 2
          }
        ]
      },
      options: opt
    });
  }

  function gauge(id, color) {
    var el = $(id);
    if (!el) return null;
    return new Chart(el, {
      type: "doughnut",
      data: {
        datasets: [{
          data: [0, 100],
          backgroundColor: [color, "#162034"],
          borderWidth: 0,
          circumference: 360
        }]
      },
      options: {
        responsive: true,
        maintainAspectRatio: false,
        cutout: "76%",
        animation: { duration: 420 },
        plugins: { legend: { display: false }, tooltip: { enabled: false } }
      }
    });
  }

  function initCharts() {
    charts.cpu = lineChart("cpuChart", "CPU", "#22c55e", "%");
    charts.ram = lineChart("ramChart", "RAM", "#3b82f6", "%");
    charts.net = netChart();
    charts.cpuG = gauge("cpuGauge", "#22c55e");
    charts.ramG = gauge("ramGauge", "#3b82f6");
    charts.diskG = gauge("diskGauge", "#f59e0b");
  }

  // ---------- render snapshot ----------
  function render(d) {
    if (!d || d.ready === false) return;

    var cpu = d.cpu_usage || 0;
    var ram = d.ram_usage || 0;
    var disk = d.disk_usage || 0;
    var rx = d.rx_speed || 0;
    var tx = d.tx_speed || 0;

    $("cpu").textContent = pct(cpu);
    $("ram").textContent = pct(ram);
    $("disk").textContent = pct(disk);
    $("net").textContent = rate(rx);
    $("net-sub").textContent = "↓ " + rate(rx) + " · ↑ " + rate(tx);

    tone($("cpu"), cpu);
    tone($("ram"), ram);
    tone($("disk"), disk);

    $("cpu-sub").textContent = (d.cpu_core || 0) + " core";
    $("ram-sub").textContent = bytes(d.ram_used) + " / " + bytes(d.ram_total);
    $("disk-sub").textContent = bytes(d.disk_used) + " / " + bytes(d.disk_total);

    $("cpu-hint").textContent = (d.cpu_core || 0) + " core";
    $("ram-hint").textContent = bytes(d.ram_used) + " / " + bytes(d.ram_total);
    $("disk-hint").textContent = bytes(d.disk_used) + " / " + bytes(d.disk_total);

    $("cpuGaugeValue").textContent = pct(cpu);
    $("ramGaugeValue").textContent = pct(ram);
    $("diskGaugeValue").textContent = pct(disk);

    if (charts.cpuG) { charts.cpuG.data.datasets[0].data = [cpu, Math.max(0, 100 - cpu)]; charts.cpuG.update(); }
    if (charts.ramG) { charts.ramG.data.datasets[0].data = [ram, Math.max(0, 100 - ram)]; charts.ramG.update(); }
    if (charts.diskG) { charts.diskG.data.datasets[0].data = [disk, Math.max(0, 100 - disk)]; charts.diskG.update(); }

    $("load").textContent = (d.load1 || 0).toFixed(2) + " / " + (d.load5 || 0).toFixed(2) + " / " + (d.load15 || 0).toFixed(2);
    $("uptime").textContent = uptime(d.uptime);
    $("uptime-note").textContent = "sejak boot";

    $("server-status").textContent = d.degraded ? "SEBAGIAN" : "AKTIF";
    $("server-status").className = "info-value " + (d.degraded ? "warn" : "ok");
    $("server-note").textContent = d.degraded
      ? "ada metrik gagal dibaca"
      : "semua metrik terbaca";
  }

  // ---------- titik grafik ----------
  // appendSample menambah satu titik ke ketiga chart sekaligus sehingga
  // jumlah label dan data selalu sinkron.
  function appendSample(label, sample) {
    addPoint(charts.cpu, label, sample.cpu);
    addPoint(charts.ram, label, sample.ram);
    addPointMulti(charts.net, label, [sample.rx, sample.tx]);
  }

  function resetCharts() {
    [charts.cpu, charts.ram, charts.net].forEach(function (c) {
      if (!c) return;
      c.data.labels = [];
      c.data.datasets.forEach(function (ds) { ds.data = []; });
    });
  }

  function pushPoint(d) {
    appendSample(clock(d.collected_at ? new Date(d.collected_at) : new Date()), {
      cpu: d.cpu_usage || 0,
      ram: d.ram_usage || 0,
      rx: d.rx_speed || 0,
      tx: d.tx_speed || 0
    });
    [charts.cpu, charts.ram, charts.net].forEach(function (c) {
      if (c) c.update("none");
    });
  }

  function addPoint(chart, label, value) {
    if (!chart) return;
    chart.data.labels.push(label);
    chart.data.datasets[0].data.push(value);
    while (chart.data.labels.length > MAX_POINTS) {
      chart.data.labels.shift();
      chart.data.datasets[0].data.shift();
    }
  }

  function addPointMulti(chart, label, values) {
    if (!chart) return;
    chart.data.labels.push(label);
    chart.data.datasets.forEach(function (ds, i) { ds.data.push(values[i] || 0); });
    while (chart.data.labels.length > MAX_POINTS) {
      chart.data.labels.shift();
      chart.data.datasets.forEach(function (ds) { ds.data.shift(); });
    }
  }

  // ---------- riwayat awal ----------
  function loadHistory() {
    fetch("/api/history?minutes=60&limit=" + MAX_POINTS, { credentials: "same-origin" })
      .then(function (r) { if (!r.ok) throw new Error("HTTP " + r.status); return r.json(); })
      .then(function (rows) {
        if (!Array.isArray(rows) || rows.length === 0) return;

        // Bangun ulang dari nol agar label & data ketiga chart identik.
        resetCharts();
        rows.forEach(function (row) {
          appendSample(clock(new Date(row.time)), {
            cpu: row.cpu, ram: row.ram, rx: row.rx, tx: row.tx
          });
        });

        [charts.cpu, charts.ram, charts.net].forEach(function (c) {
          if (c) c.update("none");
        });

        // JANGAN memanggil render() di sini. Riwayat hanya berisi cpu/ram/disk/
        // rx/tx; memanggil render dengan objek parsial akan menimpa nilai
        // lengkap (core, total RAM, uptime) dengan "—".
      })
      .catch(function () { /* riwayat opsional */ });
  }

  // ---------- snapshot awal ----------
  function loadSummary() {
    return fetch("/api/summary", { credentials: "same-origin" })
      .then(function (r) { if (!r.ok) throw new Error("HTTP " + r.status); return r.json(); })
      .then(function (d) {
        if (d && d.ready !== false) render(d);
      })
      .catch(function () {});
  }

  function loadInfo() {
    fetch("/api/info", { credentials: "same-origin" })
      .then(function (r) { return r.json(); })
      .then(function (i) {
        if (i.version) $("ver").textContent = i.version;
        if (i.hostname) $("host").textContent = i.hostname;
        if (i.os) $("server-note").title = i.os + " · " + i.kernel + " · " + i.arch;
      })
      .catch(function () {});
  }

  // ---------- websocket ----------
  function wsURL() {
    var proto = location.protocol === "https:" ? "wss:" : "ws:";
    return proto + "//" + location.host + "/ws";
  }

  // Sesi habis: cek sekali lalu arahkan ke halaman login.
  var checking = false;
  function redirectIfLoggedOut() {
    if (checking) return;
    checking = true;
    fetch("/api/summary", { credentials: "same-origin" })
      .then(function (r) {
        if (r.status === 401) { location.href = "/login"; return; }
        checking = false;
      })
      .catch(function () { checking = false; });
  }

  function connect() {
    clearTimeout(wsTimer);
    setStatus("wait");

    try {
      ws = new WebSocket(wsURL());
    } catch (e) {
      scheduleReconnect();
      return;
    }

    ws.onopen = function () {
      reconnectDelay = 1000;
      setStatus("online");
      var l = $("live-url");
      if (l) l.textContent = wsURL();
      // Ambil snapshot terbaru saat tersambung (mis. setelah server restart).
      loadSummary().then(loadHistory);
    };

    ws.onmessage = function (ev) {
      var d;
      try { d = JSON.parse(ev.data); } catch (e) { return; }
      if (!d || d.ready === false) return;
      render(d);
      pushPoint(d);
    };

    ws.onclose = function () {
      setStatus("off");
      redirectIfLoggedOut();
      scheduleReconnect();
    };

    ws.onerror = function () {
      try { ws.close(); } catch (e) {}
    };
  }

  function scheduleReconnect() {
    clearTimeout(wsTimer);
    wsTimer = setTimeout(connect, reconnectDelay);
    reconnectDelay = Math.min(reconnectDelay * 1.7, 15000);
  }

  // ---------- start ----------
  function boot() {
    initCharts();
    setStatus("wait");
    loadInfo();
    loadSummary().then(loadHistory);
    connect();
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", boot);
  } else {
    boot();
  }
})();
