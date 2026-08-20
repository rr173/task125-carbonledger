// task125-carbonledger frontend: drives the carbon compliance engine's real
// business flows (register facility → add source → record activity → assess
// → reconcile → close → view compliance report) over the HTTP API.
(function () {
  "use strict";
  const logEl = document.getElementById("log");
  function log(msg) { if (logEl) { logEl.textContent += msg + "\n"; } }

  // Tab switching.
  const tabs = document.querySelectorAll("nav button");
  const sections = document.querySelectorAll(".tab");
  tabs.forEach(function (btn) {
    btn.addEventListener("click", function () {
      tabs.forEach(function (b) { b.classList.remove("active"); });
      btn.classList.add("active");
      sections.forEach(function (s) { s.classList.remove("active"); });
      document.getElementById(btn.dataset.tab).classList.add("active");
    });
  });

  // API helpers.
  async function postJSON(path, body) {
    const resp = await fetch(path, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(body),
    });
    const text = await resp.text();
    let data = null;
    try { data = text ? JSON.parse(text) : null; } catch (e) { data = { raw: text }; }
    if (!resp.ok) { throw new Error("HTTP " + resp.status + ": " + (data && data.error ? data.error : text)); }
    return data;
  }
  async function patchJSON(path, body) {
    const resp = await fetch(path, {
      method: "PATCH",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(body),
    });
    const text = await resp.text();
    let data = null;
    try { data = text ? JSON.parse(text) : null; } catch (e) { data = { raw: text }; }
    if (!resp.ok) { throw new Error("HTTP " + resp.status + ": " + (data && data.error ? data.error : text)); }
    return data;
  }
  async function getJSON(path) {
    const resp = await fetch(path);
    const text = await resp.text();
    let data = null;
    try { data = text ? JSON.parse(text) : null; } catch (e) { data = { raw: text }; }
    if (!resp.ok) { throw new Error("HTTP " + resp.status + ": " + (data && data.error ? data.error : text)); }
    return data;
  }
  function formData(form) {
    const obj = {};
    new FormData(form).forEach(function (v, k) { obj[k] = isNaN(Number(v)) || v === "" ? v : Number(v); });
    return obj;
  }

  // Facility form.
  const facForm = document.getElementById("facility-form");
  facForm.addEventListener("submit", async function (e) {
    e.preventDefault();
    try {
      const d = await postJSON("/api/facilities", formData(facForm));
      log("registered facility id=" + d.id);
      refreshFacilities();
    } catch (err) { log("ERROR: " + err.message); }
  });
  async function refreshFacilities() {
    try {
      const facs = await getJSON("/api/facilities");
      const tbody = document.querySelector("#facility-table tbody");
      tbody.innerHTML = "";
      facs.forEach(function (f) {
        const tr = document.createElement("tr");
        tr.innerHTML = "<td>" + f.id + "</td><td>" + f.code + "</td><td>" + f.scheme + "</td><td>" + (f.total_allowance || 0) + "</td>";
        tbody.appendChild(tr);
      });
    } catch (err) { log("ERROR listing facilities: " + err.message); }
  }

  // Source form.
  document.getElementById("source-form").addEventListener("submit", async function (e) {
    e.preventDefault();
    const form = e.target;
    try {
      const d = await postJSON("/api/facilities/" + form.facility_id.value + "/sources", formData(form));
      log("registered source id=" + d.id);
    } catch (err) { log("ERROR: " + err.message); }
  });

  // Activity form.
  document.getElementById("activity-form").addEventListener("submit", async function (e) {
    e.preventDefault();
    const form = e.target;
    try {
      const d = await postJSON("/api/sources/" + form.source_id.value + "/activities", formData(form));
      log("recorded activity emission=" + (d.computed_emission || 0));
    } catch (err) { log("ERROR: " + err.message); }
  });

  // Compliance ops.
  const assessForm = document.getElementById("assess-form");
  assessForm.querySelectorAll("button").forEach(function (btn) {
    btn.addEventListener("click", async function () {
      const op = btn.dataset.op;
      const fd = formData(assessForm);
      const path = "/api/years/" + fd.year + "/" + op;
      try {
        const d = await postJSON(path, { facility_id: fd.facility_id });
        log(op + " result=" + JSON.stringify(d));
        refreshYears();
      } catch (err) { log("ERROR " + op + ": " + err.message); }
    });
  });
  async function refreshYears() {
    try {
      const years = await getJSON("/api/years");
      const tbody = document.querySelector("#year-table tbody");
      tbody.innerHTML = "";
      years.forEach(function (y) {
        const tr = document.createElement("tr");
        tr.innerHTML = "<td>" + y + "</td>";
        tbody.appendChild(tr);
      });
    } catch (err) { log("ERROR listing years: " + err.message); }
  }

  // Bank / borrow.
  document.querySelector("#bank-form button").addEventListener("click", async function () {
    const fd = formData(document.getElementById("bank-form"));
    try {
      const d = await postJSON("/api/facilities/" + fd.facility_id + "/bank", fd);
      log("banked=" + (d.banked_tons || 0) + " forfeit=" + (d.forfeit_tons || 0));
    } catch (err) { log("ERROR bank: " + err.message); }
  });
  document.querySelector("#borrow-form button").addEventListener("click", async function () {
    const fd = formData(document.getElementById("borrow-form"));
    try {
      const d = await postJSON("/api/facilities/" + fd.facility_id + "/borrow", fd);
      log("borrowed status=" + d.status);
    } catch (err) { log("ERROR borrow: " + err.message); }
  });

  // Trade.
  document.getElementById("trade-form").addEventListener("submit", async function (e) {
    e.preventDefault();
    const form = e.target;
    try {
      const d = await postJSON("/api/trades", formData(form));
      log("created trade id=" + d.id);
    } catch (err) { log("ERROR trade: " + err.message); }
  });

  // Offset project.
  document.getElementById("offset-form").addEventListener("submit", async function (e) {
    e.preventDefault();
    const form = e.target;
    try {
      const d = await postJSON("/api/offset-projects", formData(form));
      log("registered offset project id=" + d.id);
    } catch (err) { log("ERROR offset: " + err.message); }
  });

  // Compliance report.
  document.querySelector("#report-form button").addEventListener("click", async function () {
    const fd = formData(document.getElementById("report-form"));
    try {
      const rows = await getJSON("/api/reports/compliance?year=" + fd.year);
      const tbody = document.querySelector("#report-table tbody");
      tbody.innerHTML = "";
      rows.forEach(function (r) {
        const tr = document.createElement("tr");
        tr.innerHTML = "<td>" + r.facility_code + "</td><td>" + (r.total_emission || 0) + "</td><td>" +
          (r.available_allowance || 0) + "</td><td>" + (r.shortfall || 0) + "</td><td>" +
          (r.penalty || 0) + "</td><td>" + r.status + "</td>";
        tbody.appendChild(tr);
      });
      log("report " + rows.length + " rows");
    } catch (err) { log("ERROR report: " + err.message); }
  });

  // Initial load.
  refreshFacilities();
  fetch("/api/version").then(function (r) { return r.json(); }).then(function (v) {
    document.getElementById("version").textContent = v.version || "carbonledger v1";
  }).catch(function () {});
  log("frontend ready");
})();
