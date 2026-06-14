"use strict";

// ---------- Pomocnicze ----------

async function api(method, path, body) {
  const opts = { method, headers: {} };
  if (body !== undefined) {
    opts.headers["Content-Type"] = "application/json";
    opts.body = JSON.stringify(body);
  }
  const res = await fetch(path, opts);
  let data = null;
  if (res.status !== 204) {
    try { data = await res.json(); } catch { data = null; }
  }
  return { ok: res.ok, status: res.status, data };
}

const $ = (sel) => document.querySelector(sel);
const $$ = (sel) => document.querySelectorAll(sel);

function msg(el, text, kind) {
  el.textContent = text || "";
  el.className = "msg" + (kind ? " " + kind : "");
}

const DEVICE_TYPE = { washer: "Pralka", dryer: "Suszarka" };

function deviceLabel(d) {
  return `${DEVICE_TYPE[d.Type] || d.Type} #${d.DeviceID}`;
}

function deviceIcon(type) {
  return `<span class="device-icon ${type === "dryer" ? "dryer" : "washer"}">
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"
      stroke-linecap="round" stroke-linejoin="round">
      <rect x="3" y="3" width="18" height="18" rx="4"/>
      <circle cx="12" cy="13.5" r="4.5"/>
      <circle cx="12" cy="13.5" r="1.4"/>
      <circle cx="6.6" cy="6.6" r="0.5"/>
    </svg></span>`;
}

function fmtDate(iso) {
  return new Date(iso).toLocaleString("pl-PL", {
    day: "2-digit", month: "2-digit", hour: "2-digit", minute: "2-digit",
  });
}

function fmtTime(iso) {
  return new Date(iso).toLocaleTimeString("pl-PL", { hour: "2-digit", minute: "2-digit" });
}

function localInput(date) {
  const pad = (n) => String(n).padStart(2, "0");
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}` +
    `T${pad(date.getHours())}:${pad(date.getMinutes())}`;
}

// ---------- Stan ----------

let currentUser = null;

// ---------- Uwierzytelnianie / nawigacja ----------

function showAuth() {
  $("#authView").classList.remove("hidden");
  $("#appView").classList.add("hidden");
  $("#userBox").classList.add("hidden");
  stopAvailabilityTimer();
}

function showApp(user) {
  currentUser = user;
  $("#authView").classList.add("hidden");
  $("#appView").classList.remove("hidden");
  $("#userBox").classList.remove("hidden");
  const isAdmin = user.role === "admin";
  $("#userLabel").innerHTML =
    `${user.name} <span class="badge badge-role ${isAdmin ? "admin" : ""}">${isAdmin ? "administrator" : "student"}</span>`;
  $$(".admin-only").forEach((el) => el.classList.toggle("hidden", !isAdmin));
  switchTab("reserve");
  startAvailabilityTimer();
}

async function refreshMe() {
  const r = await api("GET", "/api/me");
  if (r.ok) showApp(r.data);
  else showAuth();
}

// Zakładki ekranu logowania
$$("[data-auth-tab]").forEach((btn) => {
  btn.addEventListener("click", () => {
    $$("[data-auth-tab]").forEach((b) => b.classList.remove("active"));
    btn.classList.add("active");
    const tab = btn.dataset.authTab;
    $("#loginForm").classList.toggle("hidden", tab !== "login");
    $("#registerForm").classList.toggle("hidden", tab !== "register");
    msg($("#authMsg"), "");
  });
});

$("#loginForm").addEventListener("submit", async (e) => {
  e.preventDefault();
  const f = e.target;
  const r = await api("POST", "/api/login", { email: f.email.value, password: f.password.value });
  if (r.ok) { f.reset(); showApp(r.data); }
  else msg($("#authMsg"), r.data?.error || "Błąd logowania", "error");
});

$("#registerForm").addEventListener("submit", async (e) => {
  e.preventDefault();
  const f = e.target;
  const r = await api("POST", "/api/register", {
    name: f.name.value, email: f.email.value, password: f.password.value,
  });
  if (r.ok) { f.reset(); showApp(r.data); }
  else msg($("#authMsg"), r.data?.error || "Błąd rejestracji", "error");
});

$("#logoutBtn").addEventListener("click", async () => {
  await api("POST", "/api/logout");
  currentUser = null;
  showAuth();
});

// Zakładki aplikacji
function switchTab(name) {
  $$("[data-tab]").forEach((b) => b.classList.toggle("active", b.dataset.tab === name));
  $$(".tabpanel").forEach((p) => p.classList.add("hidden"));
  $(`#tab-${name}`).classList.remove("hidden");
  if (name === "reserve") loadReserveTab();
  if (name === "mine") loadMine();
  if (name === "admin") loadAdmin();
}
$$("[data-tab]").forEach((btn) => btn.addEventListener("click", () => switchTab(btn.dataset.tab)));

// ---------- Wspólne renderowanie urządzeń ----------

// deviceBadge wybiera status wyświetlany przy urządzeniu. Priorytet: serwis
// (Niedostępne) > bieżąca rezerwacja (Zajęte) > Dostępne. Pole "busy" liczy
// serwer na podstawie aktualnej godziny.
function deviceBadge(d) {
  if (d.Status === "unavailable") return '<span class="badge badge-bad">Niedostępne</span>';
  if (d.busy) {
    return `<span class="badge badge-busy">Zajęte${d.busyUntil ? " do " + fmtTime(d.busyUntil) : ""}</span>`;
  }
  return '<span class="badge badge-ok">Dostępne</span>';
}

function renderDeviceList(wrap, devices, admin) {
  if (!devices.length) { wrap.innerHTML = '<p class="empty">Brak urządzeń.</p>'; return; }
  wrap.innerHTML = "";
  devices.forEach((d) => {
    const available = d.Status === "available"; // status serwisowy (dla przełącznika admina)
    const badge = deviceBadge(d);
    const row = document.createElement("div");
    row.className = "device";
    let action = "";
    if (admin) {
      action = `<button class="btn btn-outline btn-small" data-toggle="${d.DeviceID}" data-to="${available ? "unavailable" : "available"}">
        ${available ? "Wyłącz" : "Włącz"}</button>`;
    }
    row.innerHTML = `${deviceIcon(d.Type)}
      <span class="device-meta">
        <span class="device-name">${deviceLabel(d)}</span>
        <span class="device-sub">${DEVICE_TYPE[d.Type] || d.Type}</span>
      </span>${badge}${action}`;
    wrap.appendChild(row);
  });
  if (admin) {
    wrap.querySelectorAll("[data-toggle]").forEach((btn) =>
      btn.addEventListener("click", async () => {
        const r = await api("PATCH", `/api/admin/devices/${btn.dataset.toggle}`, { status: btn.dataset.to });
        if (r.ok) loadAdmin(); else alert(r.data?.error || "Nie udało się zmienić statusu");
      }));
  }
}

// ---------- Zakładka: dostępność i rezerwacja ----------

let reserveDevices = [];
let reservePrograms = [];

// Typ aktualnie wybranego w formularzu urządzenia.
function selectedDeviceType() {
  const id = Number($('#reservationForm select[name="deviceId"]').value);
  const d = reserveDevices.find((x) => x.DeviceID === id);
  return d ? d.Type : null;
}

// Wypełnia listę programów tylko tymi pasującymi do wybranego urządzenia
// (np. suszarka → wyłącznie programy suszenia, pralka → bez suszenia). Łatwo
// rozszerzalne: filtr opiera się na polu DeviceType programu, więc dodanie
// kolejnego programu nie wymaga zmian w tej logice.
function populatePrograms() {
  const progSel = $('#reservationForm select[name="programId"]');
  const type = selectedDeviceType();
  progSel.innerHTML = '<option value="0">— bez programu —</option>';
  reservePrograms
    .filter((p) => !type || p.DeviceType === type)
    .forEach((p) => {
      const o = document.createElement("option");
      o.value = p.ProgramID;
      o.textContent = `${p.Name} (${p.DurationMinutes} min)`;
      progSel.appendChild(o);
    });
}

// Po zmianie urządzenia odśwież dopasowaną listę programów.
$('#reservationForm select[name="deviceId"]').addEventListener("change", populatePrograms);

async function loadReserveTab() {
  const [devicesR, programsR, scheduleR] = await Promise.all([
    api("GET", "/api/devices"),
    api("GET", "/api/programs"),
    api("GET", "/api/schedule"),
  ]);
  reserveDevices = devicesR.data || [];
  reservePrograms = programsR.data || [];

  renderDeviceList($("#deviceList"), reserveDevices, false);

  // Wybór urządzenia (tylko dostępne)
  const devSel = $('#reservationForm select[name="deviceId"]');
  devSel.innerHTML = "";
  const free = reserveDevices.filter((d) => d.Status === "available");
  if (!free.length) {
    devSel.innerHTML = '<option value="">brak dostępnych urządzeń</option>';
  } else {
    free.forEach((d) => {
      const o = document.createElement("option");
      o.value = d.DeviceID; o.textContent = deviceLabel(d);
      devSel.appendChild(o);
    });
  }

  // Programy dopasowane do aktualnie wybranego urządzenia.
  populatePrograms();

  // Domyślne godziny: najbliższa pełna godzina + 1h
  const from = new Date();
  from.setMinutes(0, 0, 0); from.setHours(from.getHours() + 1);
  const to = new Date(from.getTime() + 60 * 60 * 1000);
  $('#reservationForm input[name="from"]').value = localInput(from);
  $('#reservationForm input[name="to"]').value = localInput(to);

  renderSchedule(scheduleR.data || [], reserveDevices);
}

function scheduleTable(wrap, list, devices, emptyMsg) {
  if (!list.length) { wrap.innerHTML = `<p class="empty">${emptyMsg}</p>`; return; }
  const byId = Object.fromEntries(devices.map((d) => [d.DeviceID, d]));
  const rows = list.map((r) => {
    const dev = byId[r.deviceId];
    const name = dev ? deviceLabel(dev) : `Urządzenie #${r.deviceId}`;
    return `<tr><td>${name}</td><td>${fmtDate(r.from)}</td><td>${fmtDate(r.to)}</td>
      <td>${r.programName || "—"}</td></tr>`;
  }).join("");
  wrap.innerHTML =
    `<table><thead><tr><th>Urządzenie</th><th>Od</th><th>Do</th><th>Program</th></tr></thead>
     <tbody>${rows}</tbody></table>`;
}

// renderSchedule dzieli rezerwacje wg bieżącej godziny: trwające i zaplanowane
// trafiają do harmonogramu, a zakończone (archiwalne) do zwijanej sekcji
// "Historia rezerwacji".
function renderSchedule(schedule, devices) {
  const now = Date.now();
  const upcoming = [];
  const history = [];
  schedule.forEach((r) => {
    (new Date(r.to).getTime() > now ? upcoming : history).push(r);
  });
  history.sort((a, b) => new Date(b.to) - new Date(a.to)); // najnowsze archiwalne na górze

  scheduleTable($("#scheduleList"), upcoming, devices, "Brak aktywnych ani zaplanowanych rezerwacji.");
  scheduleTable($("#historyList"), history, devices, "Brak archiwalnych rezerwacji.");
  $("#historyCount").textContent = history.length ? `(${history.length})` : "";
}

$("#reservationForm").addEventListener("submit", async (e) => {
  e.preventDefault();
  const f = e.target;
  const r = await api("POST", "/api/reservations", {
    deviceId: Number(f.deviceId.value),
    programId: Number(f.programId.value),
    from: f.from.value, to: f.to.value,
  });
  if (r.ok) { msg($("#reserveMsg"), "Rezerwacja utworzona!", "success"); loadReserveTab(); }
  else msg($("#reserveMsg"), r.data?.error || "Nie udało się utworzyć rezerwacji", "error");
});

// Lekkie odświeżanie samej dostępności (bez ruszania formularza) — realizuje
// wymaganie podglądu dostępności urządzeń "w czasie rzeczywistym". Dzięki temu
// urządzenie samo zmieni status na "Zajęte"/"Dostępne", gdy rezerwacja
// rozpocznie się lub zakończy.
async function refreshAvailability() {
  const [devicesR, scheduleR] = await Promise.all([
    api("GET", "/api/devices"),
    api("GET", "/api/schedule"),
  ]);
  if (devicesR.data) reserveDevices = devicesR.data;
  renderDeviceList($("#deviceList"), reserveDevices, false);
  renderSchedule(scheduleR.data || [], reserveDevices);
}

let availabilityTimer = null;
function startAvailabilityTimer() {
  stopAvailabilityTimer();
  availabilityTimer = setInterval(() => {
    if (!$("#tab-reserve").classList.contains("hidden")) refreshAvailability();
  }, 30000);
}
function stopAvailabilityTimer() {
  if (availabilityTimer) { clearInterval(availabilityTimer); availabilityTimer = null; }
}

// ---------- Zakładka: moje rezerwacje ----------

async function loadMine() {
  const r = await api("GET", "/api/reservations");
  renderReservations($("#myReservations"), r.data || [], false);
}

function statusBadge(status) {
  return status === "active"
    ? '<span class="badge badge-active">aktywna</span>'
    : '<span class="badge badge-cancelled">anulowana</span>';
}

function renderReservations(wrap, list, withUser) {
  if (!list.length) { wrap.innerHTML = '<p class="empty">Brak rezerwacji.</p>'; return; }
  const head = `<tr>${withUser ? "<th>Użytkownik</th>" : ""}<th>Urządzenie</th>
    <th>Od</th><th>Do</th><th>Program</th><th>Status</th><th></th></tr>`;
  const rows = list.map((r) => {
    const dev = `${DEVICE_TYPE[r.deviceType] || r.deviceType || "Urządzenie"} #${r.deviceId}`;
    const cancelBtn = r.status === "active"
      ? `<button class="btn btn-danger btn-small" data-cancel="${r.reservationId}">Anuluj</button>`
      : "";
    return `<tr>${withUser ? `<td>${r.userName || r.userId}</td>` : ""}
      <td>${dev}</td><td>${fmtDate(r.from)}</td><td>${fmtDate(r.to)}</td>
      <td>${r.programName || "—"}</td><td>${statusBadge(r.status)}</td><td>${cancelBtn}</td></tr>`;
  }).join("");
  wrap.innerHTML = `<table><thead>${head}</thead><tbody>${rows}</tbody></table>`;

  wrap.querySelectorAll("[data-cancel]").forEach((btn) =>
    btn.addEventListener("click", async () => {
      const r = await api("DELETE", `/api/reservations/${btn.dataset.cancel}`);
      if (r.ok) { wrap.id === "myReservations" ? loadMine() : loadAdmin(); }
      else alert(r.data?.error || "Nie udało się anulować rezerwacji");
    }));
}

// ---------- Zakładka: panel administratora ----------

async function loadAdmin() {
  const [usersR, resR, devR] = await Promise.all([
    api("GET", "/api/admin/users"),
    api("GET", "/api/admin/reservations"),
    api("GET", "/api/devices"),
  ]);
  renderUsers(usersR.data || []);
  renderDeviceList($("#adminDevices"), devR.data || [], true);
  renderReservations($("#adminReservations"), resR.data || [], true);
}

function renderUsers(users) {
  const rows = users.map((u) => {
    const you = currentUser && u.userId === currentUser.userId
      ? '<span class="you-tag">(Ty)</span>' : "";
    const sel = `<select class="role-select" data-role="${u.userId}">
        <option value="student" ${u.role === "student" ? "selected" : ""}>Student</option>
        <option value="admin" ${u.role === "admin" ? "selected" : ""}>Administrator</option>
      </select>`;
    return `<tr><td>${u.userId}</td><td>${u.name}${you}</td><td>${u.email}</td><td>${sel}</td></tr>`;
  }).join("");
  $("#adminUsers").innerHTML =
    `<table><thead><tr><th>ID</th><th>Imię</th><th>E-mail</th><th>Rola</th></tr></thead>
     <tbody>${rows}</tbody></table>`;

  $("#adminUsers").querySelectorAll("[data-role]").forEach((sel) =>
    sel.addEventListener("change", async () => {
      const id = Number(sel.dataset.role);
      const r = await api("PATCH", `/api/admin/users/${id}`, { role: sel.value });
      if (!r.ok) {
        alert(r.data?.error || "Nie udało się zmienić roli");
        loadAdmin(); // przywróć poprzedni stan
        return;
      }
      // Jeśli admin zmienił własną rolę — odśwież widok (np. ukryj panel).
      if (id === currentUser.userId) refreshMe();
      else loadAdmin();
    }));
}

$("#addDeviceForm").addEventListener("submit", async (e) => {
  e.preventDefault();
  const f = e.target;
  const r = await api("POST", "/api/admin/devices", { type: f.type.value, status: f.status.value });
  if (r.ok) { msg($("#addDeviceMsg"), "Dodano urządzenie", "success"); loadAdmin(); }
  else msg($("#addDeviceMsg"), r.data?.error || "Błąd", "error");
});

// ---------- Start ----------

refreshMe();
