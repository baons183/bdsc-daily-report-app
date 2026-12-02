// Khớp đúng bố cục bảng KPI trong file Word gốc: TT/Nhóm gộp dọc theo nhóm,
// "groupSize" chỉ đặt ở chỉ tiêu đầu nhóm (số dòng cần rowspan).
// "auto: true" = Thực hiện tự đếm từ mục Sự cố (server tính, không cho gõ
// tay — xem report.KPIAutoCountMap phía Go).
const KPI_CATEGORIES = [
  { tt: 1, nhom: "Sự cố", chiTieu: "Sự cố", dvt: "Vụ", groupSize: 3, auto: true },
  { tt: 1, nhom: "Sự cố", chiTieu: "Near Miss", dvt: "Vụ", auto: true },
  { tt: 1, nhom: "Sự cố", chiTieu: "Technical event", dvt: "Vụ", auto: true },
  { tt: 2, nhom: "Chất lượng", chiTieu: "Rework", dvt: "WO", groupSize: 1 },
  { tt: 3, nhom: "Hỏng thiết bị", chiTieu: "Dừng ngoài kế hoạch", dvt: "Vụ", groupSize: 1 },
];

const TRANG_THAI = {
  not_started: "Chưa thực hiện",
  in_progress: "Đang thực hiện",
  done: "Hoàn thành",
};
function trangThaiLabel(v) { return TRANG_THAI[v] || TRANG_THAI.in_progress; }
// Bộ lọc trạng thái (chọn nhiều) ở các trang nhập liệu — mỗi trang 1 nhóm
// checkbox .status-cb[data-group=...]. Chỉ lọc lúc vẽ bảng; ROWS_CACHE vẫn
// giữ đủ dòng để nút Sửa dùng. Bỏ tick hết thì không còn dòng nào khớp.
function filterByStatusGroup(group, rows) {
  const want = new Set([...document.querySelectorAll(`.status-cb[data-group="${group}"]:checked`)].map(cb => cb.value));
  return rows.filter(r => want.has(r.trangThai || "in_progress"));
}


let TOKEN = localStorage.getItem("bdsc_token") || "";
let ROLES = localStorage.getItem("bdsc_roles") || "";
let FULLNAME = localStorage.getItem("bdsc_fullname") || "";
let EMPCODE = localStorage.getItem("bdsc_empcode") || "";

// Trả về true nếu người dùng hiện tại được sửa/xóa dòng do `createdBy` tạo
// (chính chủ hoặc Admin) — khớp đúng luật phía server (checkOwnership).
// Sửa: chính chủ, Admin, hoặc Moderator (Moderator sửa được của người khác
// nhưng không được xóa — khớp đúng luật phía server, xem checkEditOwnership).
function canEdit(createdBy) {
  return hasRole("Admin") || hasRole("Moderator") || createdBy === EMPCODE;
}
// Xóa: chỉ chính chủ, Admin, hoặc Approver — khớp checkOwnership phía server.
function canDelete(createdBy) {
  return hasRole("Admin") || hasRole("Approver") || createdBy === EMPCODE;
}

// Ô Thiết bị dạng select có gõ-tìm (input + <datalist>, trình duyệt tự vẽ
// mũi tên/danh sách xổ xuống như 1 select thật): gõ từ 2 ký tự trở lên,
// debounce 250ms, nạp tối đa 20 gợi ý từ Asset_Master (155k+ thiết bị) vào
// datalist tương ứng.
function attachAssetAutocomplete(formEl) {
  const input = formEl.querySelector('input[list^="assets-"]');
  if (!input) return;
  const datalist = document.getElementById(input.getAttribute("list"));
  let timer = null;

  input.addEventListener("input", () => {
    clearTimeout(timer);
    const q = input.value.trim();
    if (q.length < 2) { datalist.innerHTML = ""; return; }
    timer = setTimeout(async () => {
      let hits = [];
      try { hits = (await api("/api/assets/search?q=" + encodeURIComponent(q))) || []; } catch (e) { return; }
      datalist.innerHTML = hits.map(h =>
        `<option value="${esc(h.tagName)}">${esc((h.equipDescription || "").substring(0, 90))}</option>`
      ).join("");
    }, 250);
  });
}

// Khớp đúng auth.HasRole phía server: Admin luôn qua; Approver ngang Admin
// ở MỌI role khác, trừ chính "Admin" (không vào được tab/API Quản trị).
function hasRole(r) {
  const roles = ROLES.split(",").map(s => s.trim());
  if (roles.includes(r) || roles.includes("Admin")) return true;
  return r !== "Admin" && roles.includes("Approver");
}
function hasAnyRole(roles) {
  return roles.some(hasRole);
}

async function api(path, opts = {}) {
  opts.headers = opts.headers || {};
  if (TOKEN) opts.headers["Authorization"] = "Bearer " + TOKEN;
  const res = await fetch(path, opts);
  if (res.status === 401) {
    // Token het han hoac khong hop le - quay lai man hinh dang nhap thay vi
    // de nguoi dung thay 1 loi chung chung roi ket ket tren trang cu.
    logout();
    throw new Error("Phiên đăng nhập đã hết hạn, vui lòng đăng nhập lại.");
  }
  if (!res.ok) {
    const t = await res.text();
    throw new Error(t || res.statusText);
  }
  const ct = res.headers.get("content-type") || "";
  return ct.includes("application/json") ? res.json() : res.text();
}

// ---- Đăng nhập qua Portal (SSO) ----
// App này không còn màn hình đăng nhập/mật khẩu riêng nữa - người dùng chưa
// đăng nhập sẽ được tự động chuyển sang Portal chung (cùng JWT_SECRET_KEY
// với Maintenance Report App/Checksheet), Portal chuyển về đây kèm ?token=,
// đổi lấy token riêng của app này (có sẵn Roles theo UserAppRole, xem
// SsoExchange trong auth_handlers.go) rồi mới vào được nội dung.
// Lấy từ PORTAL_URL trong .env (server trả qua /config.js) — máy chính và
// máy cold standby mỗi máy trỏ về Portal của chính nó.
const PORTAL_URL = window.PORTAL_URL || "http://pcu-mnt-250223:8100";

function redirectToPortal() {
  const here = window.location.origin + window.location.pathname;
  window.location.href = PORTAL_URL + "/?redirect_uri=" + encodeURIComponent(here);
}

async function ssoFetch(path, token) {
  const res = await fetch(path, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ token }),
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    const err = new Error(data.error || res.statusText);
    Object.assign(err, data);
    throw err;
  }
  return data;
}

function applyLoginData(data) {
  TOKEN = data.token; ROLES = data.roles; FULLNAME = data.fullName; EMPCODE = data.employeeCode;
  localStorage.setItem("bdsc_token", TOKEN);
  localStorage.setItem("bdsc_roles", ROLES);
  localStorage.setItem("bdsc_fullname", FULLNAME);
  localStorage.setItem("bdsc_empcode", EMPCODE);
}

async function bootAuth() {
  const urlToken = new URLSearchParams(window.location.search).get("token");
  if (TOKEN && !urlToken) { showApp(); return; }
  if (!urlToken) { redirectToPortal(); return; }

  // Vừa được Portal chuyển về kèm token - xoá khỏi URL ngay (không để lộ
  // trên thanh địa chỉ/lịch sử trình duyệt) rồi đổi sang token thật của app.
  window.history.replaceState({}, "", window.location.pathname);
  try {
    applyLoginData(await ssoFetch("/api/sso-exchange", urlToken));
    showApp();
  } catch (e) {
    if (e.code === "NO_ROLE") {
      showNoRole(e.fullName || e.employeeCode || "");
    } else {
      redirectToPortal();
    }
  }
}

function showNoRole(who) {
  document.getElementById("bootScreen").style.display = "none";
  document.getElementById("noRoleWho").textContent = who;
  document.getElementById("noRoleScreen").style.display = "flex";
}

function logout() {
  localStorage.clear();
  location.reload();
}

function showApp() {
  document.getElementById("bootScreen").style.display = "none";
  document.getElementById("noRoleScreen").style.display = "none";
  document.getElementById("app").style.display = "block";
  document.getElementById("whoami").textContent = FULLNAME || "";
  buildTabs();
}

const TAB_DEFS = [
  { id: "kpi", label: "KPI - Sự cố", role: ["KPI", "SuCo", "Moderator"] },
  { id: "congviec", label: "Công việc", role: ["CongViec", "Moderator"] },
  { id: "giamsat", label: "Giám sát/Chẩn đoán", role: ["GiamSat", "Moderator"] },
  { id: "cbm", label: "Giám sát trực tuyến", role: "GiamSat" },
  { id: "rsm", label: "Reliability", role: ["GiamSat", "Moderator"] },
  { id: "thongke", label: "Báo cáo ngày", role: null },
  { id: "weekly", label: "Báo cáo theo kỳ", role: null },
  { id: "admin", label: "Quản trị", role: "Admin" },
];

// Tài khoản tự đăng ký chỉ có duy nhất role "Viewer" - chỉ được xem 2 tab
// nay, du cac tab khac co role: null (nghia la "ai dang nhap cung xem
// duoc", vd Bao cao ngay/Bao cao theo ky) vi Viewer thi khong duoc tinh la
// "ai cung xem duoc" nhu cac role thao tac khac.
const VIEWER_ONLY_TABS = ["thongke", "weekly"];
function isViewerOnly() {
  const roles = ROLES.split(",").map(s => s.trim()).filter(Boolean);
  return roles.length > 0 && roles.every(r => r === "Viewer");
}

function buildTabs() {
  const nav = document.getElementById("tabs");
  nav.innerHTML = "";
  let first = null;
  TAB_DEFS.forEach(t => {
    if (t.role && !(Array.isArray(t.role) ? hasAnyRole(t.role) : hasRole(t.role))) return;
    if (isViewerOnly() && !VIEWER_ONLY_TABS.includes(t.id)) return;
    if (!first) first = t.id;
    const btn = document.createElement("button");
    btn.textContent = t.label;
    btn.onclick = () => switchTab(t.id);
    btn.dataset.tab = t.id;
    nav.appendChild(btn);
  });
  if (first) switchTab(first);
}

function switchTab(id) {
  document.querySelectorAll("#tabs button").forEach(b => b.classList.toggle("active", b.dataset.tab === id));
  document.querySelectorAll(".panel").forEach(p => p.classList.toggle("active", p.id === "panel-" + id));
  const loaders = { giamsat: loadGiamSat, congviec: loadCongViec, cbm: loadCBM, rsm: initRSMReview, thongke: initThongKe, weekly: initWeeklyReport, kpi: loadKPISuCoPanel, admin: loadAdminPanel };
  if (loaders[id]) loaders[id]().catch(e => alert("Lỗi tải dữ liệu: " + e.message));
}

function fd2obj(form) {
  const obj = {};
  new FormData(form).forEach((v, k) => { if (k !== "photos") obj[k] = v; });
  return obj;
}

// Cache dòng dữ liệu mới tải để nút "Sửa" có sẵn dữ liệu điền lại vào form
// mà không cần thêm API lấy 1 dòng riêng.
const ROWS_CACHE = { suco: {}, giamsat: {}, congviec: {}, rsm: {} };

// Ô Sửa/Xóa chỉ hiện nếu chính chủ tạo dòng đó hoặc là Admin — khớp luật
// checkOwnership phía server (server vẫn chặn lại nếu cố tình gọi API thẳng).
function actionButtons(kind, r) {
  let html = "";
  if (canEdit(r.createdBy)) {
    html += `<button class="btn" style="margin-top:0" onclick="edit${kind}(${r.id})">Sửa</button> `;
  }
  if (canDelete(r.createdBy)) {
    html += `<button class="btn danger" onclick="delRow('${kind.toLowerCase()}', ${r.id})">Xóa</button>`;
  }
  return html;
}

function enterEditMode(form, id, values, submitLabel) {
  form.dataset.editId = id;
  Object.keys(values).forEach(k => {
    const el = form.elements[k];
    if (el) el.value = values[k] ?? "";
  });
  const submitBtn = form.querySelector('button[type=submit]');
  submitBtn.textContent = submitLabel || "Cập nhật";
  let cancelBtn = form.querySelector(".cancel-edit-btn");
  if (!cancelBtn) {
    cancelBtn = document.createElement("button");
    cancelBtn.type = "button";
    cancelBtn.className = "btn cancel-edit-btn";
    cancelBtn.style.cssText = "background:#888;margin-left:8px;margin-top:8px";
    cancelBtn.textContent = "Hủy sửa";
    cancelBtn.onclick = () => exitEditMode(form);
    submitBtn.insertAdjacentElement("afterend", cancelBtn);
  }
  cancelBtn.hidden = false;
  form.scrollIntoView({ behavior: "smooth", block: "start" });
}
function exitEditMode(form) {
  delete form.dataset.editId;
  form.reset();
  form.querySelector('button[type=submit]').textContent = form.id === "form-congviec" ? "Thêm công việc vào báo cáo" : "Thêm dòng";
  const cancelBtn = form.querySelector(".cancel-edit-btn");
  if (cancelBtn) cancelBtn.hidden = true;
  const photos = form.querySelector("#congviec-edit-photos");
  if (photos) { photos.hidden = true; photos.innerHTML = ""; }
  if (form.id === "form-congviec") {
    setCongViecResources([], []);
    setTaskGroups("done", []);
    setTaskGroups("next", []);
    clearNewPhotoCaptions();
  }
}

// ---- Bộ lọc danh sách Sự cố / Giám sát / Công việc ----
// Mặc định hiện ca hiện tại (như cũ); chọn Từ/Đến ngày = mọi dòng có Ngày
// báo cáo (ngày in trên tên file báo cáo) trong khoảng đó, để tìm lại và
// sửa dòng cũ. Ô tìm kiếm + trạng thái chỉ lọc lúc vẽ bảng (LIST_ROWS giữ
// đủ dòng đã tải), không gọi lại server.
const LIST_ROWS = { suco: [], giamsat: [], congviec: [] };
const LIST_RANGED = { suco: false, giamsat: false, congviec: false };
const LIST_RENDER = { suco: () => renderSuCo(), giamsat: () => renderGiamSat(), congviec: () => renderCongViecToday() };
const LIST_LOAD = { suco: () => loadSuCo(), giamsat: () => loadGiamSat(), congviec: () => loadCongViecToday() };
function buildListFilter(kind) {
  const cb = v => `<label style="font-weight:normal; display:inline-flex; align-items:center; gap:3px; margin-left:6px;"><input type="checkbox" class="status-cb" data-group="${kind}" value="${v}" checked onchange="LIST_RENDER.${kind}()">${trangThaiLabel(v)}</label>`;
  document.getElementById(`filter-${kind}`).innerHTML = `
    <label>Báo cáo từ ngày: <input type="date" id="${kind}-start"></label>
    <label>đến ngày: <input type="date" id="${kind}-end"></label>
    <button class="btn" type="button" onclick="LIST_LOAD.${kind}()" style="margin-top:0">Xem</button>
    <button class="btn" type="button" onclick="resetListRange('${kind}')" style="margin-top:0; background:#888">Hôm nay</button>
    <input type="search" id="${kind}-q" placeholder="Tìm thiết bị, phòng, nội dung..." oninput="LIST_RENDER.${kind}()" style="min-width:240px">
    <span>Trạng thái:${["not_started", "in_progress", "done"].map(cb).join("")}</span>
    <span id="${kind}-range-note" style="color:#555"></span>`;
}
["suco", "giamsat", "congviec"].forEach(buildListFilter);
// Tải dòng theo bộ lọc ngày của trang `kind` (chỉ chọn 1 ô ngày = đúng ngày đó).
async function fetchListRows(kind) {
  let start = document.getElementById(`${kind}-start`).value;
  let end = document.getElementById(`${kind}-end`).value;
  if (start && !end) end = start;
  if (end && !start) start = end;
  const ranged = !!start;
  const url = ranged ? `/api/${kind}?start=${encodeURIComponent(start)}&end=${encodeURIComponent(end)}` : `/api/${kind}`;
  const rows = (await api(url)) || [];
  LIST_ROWS[kind] = rows;
  LIST_RANGED[kind] = ranged;
  ROWS_CACHE[kind] = Object.fromEntries(rows.map(r => [r.id, r]));
  document.getElementById(`${kind}-range-note`).dataset.base = ranged
    ? (start === end ? `báo cáo ngày ${fmtDMY(start)}` : `báo cáo ngày ${fmtDMY(start)} đến ${fmtDMY(end)}`)
    : "ca hiện tại (chọn Từ/Đến ngày để tìm bản ghi cũ)";
}
function resetListRange(kind) {
  document.getElementById(`${kind}-start`).value = "";
  document.getElementById(`${kind}-end`).value = "";
  LIST_LOAD[kind]();
}
// Bỏ dấu để gõ "dung may" vẫn khớp "Dừng máy".
function foldVN(s) {
  return String(s).normalize("NFD").replace(/[\u0300-\u036f]/g, "").replace(/đ/g, "d").replace(/Đ/g, "D").toLowerCase();
}
// Lọc theo trạng thái + ô tìm kiếm (mọi từ gõ vào đều phải có trong 1 trong
// các cột chữ của dòng, kể cả Ngày báo cáo dd/mm/yyyy và tên trạng thái).
function filterListRows(kind) {
  const all = LIST_ROWS[kind];
  const terms = foldVN(document.getElementById(`${kind}-q`).value).split(/\s+/).filter(Boolean);
  const rows = filterByStatusGroup(kind, all).filter(r => {
    if (!terms.length) return true;
    const hay = foldVN([
      ...Object.values(r).filter(v => typeof v === "string"),
      r.reportDate ? fmtDMY(r.reportDate) : "", trangThaiLabel(r.trangThai),
    ].join(" "));
    return terms.every(t => hay.includes(t));
  });
  const note = document.getElementById(`${kind}-range-note`);
  note.textContent = `${rows.length}/${all.length} dòng, ${note.dataset.base || ""}`;
  return rows;
}
// Đổi trạng thái ngay tại bảng, không cần bấm Sửa — cùng quyền với nút Sửa
// (canEdit, khớp checkEditOwnership phía server).
function listTrangThaiSelect(kind, r) {
  const disabled = canEdit(r.createdBy) ? "" : "disabled";
  const cur = r.trangThai || "in_progress";
  const opt = v => `<option value="${v}" ${cur === v ? "selected" : ""}>${trangThaiLabel(v)}</option>`;
  return `<select ${disabled} onchange="setListTrangThai('${kind}', ${r.id}, this.value)">${["not_started", "in_progress", "done"].map(opt).join("")}</select>`;
}
async function setListTrangThai(kind, id, trangThai) {
  try {
    await api(`/api/${kind}/${id}/trangthai`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ trangThai }),
    });
    if (ROWS_CACHE[kind][id]) ROWS_CACHE[kind][id].trangThai = trangThai;
    LIST_RENDER[kind]();
  } catch (e) {
    alert("Lỗi: " + e.message);
    LIST_LOAD[kind]();
  }
}

// ---- Sự cố ----
async function loadSuCo() {
  // Moderator xem/sửa được nhưng không tạo dòng mới — ẩn form thêm dòng.
  document.getElementById("form-suco").hidden = !hasRole("SuCo");
  await fetchListRows("suco");
  renderSuCo();
}
function renderSuCo() {
  const ranged = LIST_RANGED.suco;
  const t = document.getElementById("table-suco");
  t.innerHTML = `<tr><th>TT</th>${ranged ? "<th>Ngày báo cáo</th>" : ""}<th>Thiết bị</th><th>Phòng</th><th>Loại sự cố</th><th>Tình trạng</th><th>TG dừng PX (h)</th><th>TG dừng TB (h)</th>
      <th>Phương án xử lý</th><th>Thời hạn</th><th>Đề xuất</th><th>Lưu ý</th><th>Trạng thái</th><th></th></tr>` +
    filterListRows("suco").map(r => `<tr>
      <td>${r.tt}</td>${ranged ? `<td>${r.reportDate ? fmtDMY(r.reportDate) : ""}</td>` : ""}<td>${esc(r.thietBi)}</td><td>${esc(r.dm)}</td><td>${esc(r.loaiSuCo)}</td><td>${esc(r.tinhTrang)}</td>
      <td>${r.thoiGianDungPX ?? 0}</td><td>${r.thoiGianDungTB ?? 0}</td>
      <td>${esc(r.phuongAn)}</td><td>${r.thoiHan ? r.thoiHan.substring(0,10) : ""}</td>
      <td>${esc(r.deXuat)}</td><td>${esc(r.luuY)}</td><td>${listTrangThaiSelect("suco", r)}</td>
      <td>${actionButtons("SuCo", r)}</td>
    </tr>`).join("");
}
function fmtDMY(ymd) {
  const [y, m, d] = ymd.split("-");
  return `${d}/${m}/${y}`;
}
function editSuCo(id) {
  const r = ROWS_CACHE.suco[id];
  if (!r) return;
  enterEditMode(document.getElementById("form-suco"), id, {
    thietBi: r.thietBi, dm: r.dm, loaiSuCo: r.loaiSuCo, tinhTrang: r.tinhTrang,
    thoiGianDungPX: r.thoiGianDungPX ?? 0, thoiGianDungTB: r.thoiGianDungTB ?? 0,
    phuongAn: r.phuongAn, thoiHan: r.thoiHan ? r.thoiHan.substring(0, 10) : "",
    deXuat: r.deXuat, luuY: r.luuY, trangThai: r.trangThai,
  });
}
document.getElementById("form-suco").addEventListener("submit", async e => {
  e.preventDefault();
  const form = e.target;
  const body = fd2obj(form);
  ["thoiGianDungPX","thoiGianDungTB"].forEach(k => body[k] = Number(body[k]) || 0); // để trống = 0
  const editId = form.dataset.editId;
  if (editId) {
    await api(`/api/suco/${editId}`, { method: "PUT", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) });
    exitEditMode(form);
  } else {
    await api("/api/suco", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) });
    form.reset();
  }
  loadSuCo();
  refreshKPIAutoCells(); // KPI Sự cố/Near Miss/Technical event tự đếm từ đây, cần cập nhật theo
});

// ---- Giám sát ----
async function loadGiamSat() {
  // Moderator xem/sửa được nhưng không tạo dòng mới — ẩn form thêm dòng.
  document.getElementById("form-giamsat").hidden = !hasRole("GiamSat");
  await fetchListRows("giamsat");
  renderGiamSat();
}
function renderGiamSat() {
  const ranged = LIST_RANGED.giamsat;
  const t = document.getElementById("table-giamsat");
  t.innerHTML = `<tr><th>TT</th>${ranged ? "<th>Ngày báo cáo</th>" : ""}<th>Thiết bị</th><th>Phòng</th><th>Tình trạng</th><th>Rủi ro</th><th>Phương án xử lý</th>
      <th>Đơn vị thực hiện</th><th>Thời hạn</th><th>Đề xuất</th><th>Lưu ý</th><th>Trạng thái</th><th></th></tr>` +
    filterListRows("giamsat").map(r => `<tr>
      <td>${r.tt}</td>${ranged ? `<td>${r.reportDate ? fmtDMY(r.reportDate) : ""}</td>` : ""}<td>${esc(r.thietBi)}</td><td>${esc(r.dm)}</td><td>${esc(r.tinhTrang)}</td>
      <td>${esc(r.ruiRo)}</td><td>${esc(r.phuongAn)}</td><td>${esc(r.donVi)}</td><td>${r.thoiHan ? r.thoiHan.substring(0,10) : ""}</td>
      <td>${esc(r.deXuat)}</td><td>${esc(r.luuY)}</td><td>${listTrangThaiSelect("giamsat", r)}</td>
      <td>${actionButtons("GiamSat", r)}</td>
    </tr>`).join("");
}
function editGiamSat(id) {
  const r = ROWS_CACHE.giamsat[id];
  if (!r) return;
  enterEditMode(document.getElementById("form-giamsat"), id, {
    thietBi: r.thietBi, dm: r.dm, tinhTrang: r.tinhTrang, ruiRo: r.ruiRo,
    phuongAn: r.phuongAn, donVi: r.donVi, thoiHan: r.thoiHan ? r.thoiHan.substring(0, 10) : "",
    deXuat: r.deXuat, luuY: r.luuY, trangThai: r.trangThai,
  });
}
document.getElementById("form-giamsat").addEventListener("submit", async e => {
  e.preventDefault();
  const form = e.target;
  const body = fd2obj(form);
  const editId = form.dataset.editId;
  if (editId) {
    await api(`/api/giamsat/${editId}`, { method: "PUT", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) });
    exitEditMode(form);
  } else {
    await api("/api/giamsat", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) });
    form.reset();
  }
  loadGiamSat();
});

// ---- Công việc (multipart, có ảnh) ----
async function loadCongViec() {
  // Moderator xem/sửa được nhưng không tạo dòng mới — ẩn form thêm dòng.
  document.getElementById("form-congviec").hidden = !hasRole("CongViec");
  await Promise.all([loadCongViecToday(), loadCongViecYesterday(), loadResourceSuggestions()]);
}
async function loadCongViecToday() {
  await fetchListRows("congviec");
  renderCongViecToday();
}
function renderCongViecToday() {
  const ranged = LIST_RANGED.congviec;
  const t = document.getElementById("table-congviec");
  t.classList.add("cv-table");
  t.innerHTML = `<tr><th class="c-tt">TT</th>${ranged ? `<th class="c-date">Ngày báo cáo</th>` : ""}<th class="c-tb">Thiết bị</th><th class="c-ph">Phòng</th><th class="c-main">Nội dung</th><th class="c-plan">Kế hoạch</th><th class="c-pct">Tiến độ (%)</th>
      <th class="c-task">Công việc đã thực hiện</th><th class="c-task">Công việc tiếp theo</th><th class="c-res">Nguồn lực</th><th class="c-dx">Đề xuất</th><th class="c-ly">Vấn đề kỹ thuật / Lưu ý</th><th class="c-st">Trạng thái</th><th class="c-img">Ảnh</th><th class="c-act"></th></tr>` +
    filterListRows("congviec").map(r => `<tr>
      <td>${r.tt}</td>${ranged ? `<td>${r.reportDate ? fmtDMY(r.reportDate) : ""}</td>` : ""}<td>${esc(r.thietBi)}</td><td>${esc(r.dm)}</td><td>${esc(r.noiDung)}</td><td>${esc(r.keHoach)}</td><td style="text-align:center">${r.tienDo ?? 0}</td>
      <td>${taskHtml(r.doneText ?? r.homNay)}</td><td>${taskHtml(r.nextText ?? r.ngayMai)}</td><td>${resourceHtml(r)}</td><td>${esc(r.deXuat)}</td><td>${esc(r.luuY)}</td><td>${listTrangThaiSelect("congviec", r)}</td>
      <td>${(r.attachments||[]).map(a => `<img class="thumb" src="/uploads/${a.filePath}" title="${esc(a.moTa || "")}">`).join("")}</td>
      <td class="c-act">${actionButtons("CongViec", r)}${canEdit(r.createdBy) ? `<div style="margin-top:6px"><button class="btn cv-send-btn" title="Gửi email + PDF báo cáo ngày chỉ riêng công việc này (không phải báo cáo ngày chung)" onclick="openCongViecReport(${r.id})">Gửi báo cáo ngày riêng cho công việc này</button></div>` : ""}</td>
    </tr>`).join("");
}

// ---- Gửi báo cáo ngày riêng cho 1 dòng Công việc trọng tâm ----
// Chỉ nội dung của công việc đó (không KPI/Sự cố/Giám sát). Xem trước đúng
// nội dung sẽ gửi, nhập người nhận mỗi lần gửi. Quyền giống nút Sửa.
// Tiêu đề / Phòng / Người ký: mặc định theo dòng và NGƯỜI TẠO dòng (server
// tính), sửa được - khung xem trước cập nhật sau khi ngừng gõ.
let CV_REPORT_ID = null;
let CV_PREVIEW_TIMER = null;
function cvReportFields() {
  return {
    title: document.getElementById("cvReportTitle").value,
    department: document.getElementById("cvReportDept").value,
    signer: document.getElementById("cvReportSigner").value,
  };
}
async function loadCongViecPreview(overrides) {
  const err = document.getElementById("cvReportErr");
  const qs = overrides ? "?" + new URLSearchParams(overrides).toString() : "";
  try {
    const p = await api(`/api/congviec/${CV_REPORT_ID}/report-preview${qs}`);
    document.getElementById("cvReportSubject").textContent = "Tiêu đề email: " + p.subject;
    document.getElementById("cvReportPreview").srcdoc = p.html;
    err.textContent = "";
    return p;
  } catch (e) {
    err.textContent = "Không tải được nội dung: " + e.message;
    return null;
  }
}
function queueCongViecPreview() {
  clearTimeout(CV_PREVIEW_TIMER);
  CV_PREVIEW_TIMER = setTimeout(() => loadCongViecPreview(cvReportFields()), 400);
}
// ---- Ô chọn người nhận (To/CC): thẻ + gợi ý từ danh bạ email ----
// Danh bạ (/api/email-directory) tải 1 lần, tìm không dấu theo tên/email.
let EMAIL_DIR = null, EMAIL_DIR_BY = {};
const CHIPS = {}; // id ô input -> [email]
function foldVN(s) {
  return String(s || "").normalize("NFD").replace(/[\u0300-\u036f]/g, "").replace(/[đĐ]/g, "d").toLowerCase();
}
async function loadEmailDirectory(force) {
  if (EMAIL_DIR && !force) return;
  try { EMAIL_DIR = (await api("/api/email-directory")) || []; } catch (e) { EMAIL_DIR = EMAIL_DIR || []; return; }
  EMAIL_DIR_BY = {};
  EMAIL_DIR.forEach(d => { d.key = foldVN(d.name + " " + d.email); EMAIL_DIR_BY[d.email.toLowerCase()] = d; });
  Object.keys(CHIPS).forEach(chipRender); // thẻ đã có: hiện tên thay vì email
}
const CHIP_EMAIL_RE = /^[^@\s;,<>"]+@[^@\s;,<>"]+\.[^@\s;,<>"]+$/;
function chipInit(id) {
  if (CHIPS[id]) return;
  CHIPS[id] = [];
  const input = document.getElementById(id);
  const box = input.parentElement, sug = box.nextElementSibling;
  let items = [], on = -1;
  const hide = () => { sug.hidden = true; items = []; on = -1; };
  const show = () => {
    const toks = foldVN(input.value).split(/[\s;,]+/).filter(Boolean);
    if (!toks.length || !EMAIL_DIR) return hide();
    const have = new Set(CHIPS[id].map(e => e.toLowerCase()));
    items = EMAIL_DIR.filter(d => !have.has(d.email.toLowerCase()) && toks.every(t => d.key.includes(t))).slice(0, 10);
    on = items.length ? 0 : -1;
    if (!items.length) return hide();
    sug.innerHTML = items.map((d, i) => `<div data-i="${i}" class="${i === on ? "on" : ""}">${esc(d.name)}<small>${esc(d.email)}</small></div>`).join("");
    sug.hidden = false;
  };
  const mark = () => sug.querySelectorAll("div").forEach((el, i) => { el.classList.toggle("on", i === on); if (i === on) el.scrollIntoView({ block: "nearest" }); });
  const pick = i => { chipAdd(id, items[i].email); input.value = ""; hide(); input.focus(); };
  box.addEventListener("click", e => { if (e.target === box) input.focus(); });
  sug.addEventListener("mousedown", e => {
    const el = e.target.closest("div[data-i]");
    if (el) { e.preventDefault(); pick(+el.dataset.i); }
  });
  input.addEventListener("input", () => {
    // Dán / gõ nhiều địa chỉ có ; , → nhận ngay các địa chỉ đủ, giữ phần đang gõ dở.
    if (/[;,]/.test(input.value)) {
      const parts = input.value.split(/[;,]/);
      const rest = parts.pop();
      const left = parts.filter(p => !chipCommitText(id, p) && p.trim());
      input.value = [...left, rest].join("; ").replace(/^;\s*/, "");
    }
    show();
  });
  input.addEventListener("keydown", e => {
    if (e.key === "ArrowDown" && items.length) { e.preventDefault(); on = (on + 1) % items.length; mark(); }
    else if (e.key === "ArrowUp" && items.length) { e.preventDefault(); on = (on - 1 + items.length) % items.length; mark(); }
    else if (e.key === "Enter" || (e.key === "Tab" && on >= 0 && input.value.trim())) {
      if (on >= 0) { e.preventDefault(); pick(on); }
      else if (e.key === "Enter") { e.preventDefault(); if (chipCommitText(id, input.value)) { input.value = ""; hide(); } }
    }
    else if (e.key === "Escape") { if (!sug.hidden) { e.stopPropagation(); hide(); } }
    else if (e.key === "Backspace" && !input.value && CHIPS[id].length) { CHIPS[id].pop(); chipRender(id); }
  });
  input.addEventListener("blur", () => setTimeout(() => {
    if (chipCommitText(id, input.value)) input.value = "";
    hide();
  }, 150));
}
// Nhận 1 đoạn chữ thành thẻ nếu có địa chỉ email hợp lệ ("Tên <email>" cũng được).
function chipCommitText(id, text) {
  const found = String(text || "").match(/[^\s<>;,"]+@[^\s<>;,"]+/g) || [];
  const ok = found.filter(a => CHIP_EMAIL_RE.test(a));
  ok.forEach(a => chipAdd(id, a));
  return ok.length > 0 && ok.length === found.length;
}
function chipAdd(id, email) {
  email = email.trim();
  if (!CHIP_EMAIL_RE.test(email)) return;
  if (CHIPS[id].some(e => e.toLowerCase() === email.toLowerCase())) return;
  CHIPS[id].push(email);
  chipRender(id);
}
function chipRemove(id, i) { CHIPS[id].splice(i, 1); chipRender(id); document.getElementById(id).focus(); }
function chipRender(id) {
  const input = document.getElementById(id);
  const box = input.parentElement;
  box.querySelectorAll(".chip").forEach(el => el.remove());
  CHIPS[id].forEach((email, i) => {
    const d = EMAIL_DIR_BY[email.toLowerCase()];
    const el = document.createElement("span");
    el.className = "chip" + (d ? "" : " ext");
    el.title = email;
    el.innerHTML = `${esc(d ? d.name : email)}<button type="button" title="Bỏ người này" onclick="chipRemove('${id}', ${i})">×</button>`;
    box.insertBefore(el, input);
  });
}
function chipSet(id, list) {
  chipInit(id);
  CHIPS[id] = [];
  document.getElementById(id).value = "";
  chipCommitText(id, list);
  chipRender(id);
}
// Danh sách gửi đi ("a; b"), kể cả địa chỉ đang gõ dở; null nếu còn chữ không phải email.
function chipValue(id) {
  const input = document.getElementById(id);
  if (input.value.trim()) {
    if (!chipCommitText(id, input.value)) return null;
    input.value = "";
  }
  return CHIPS[id].join("; ");
}

async function openCongViecReport(id) {
  CV_REPORT_ID = id;
  ["cvReportTitle", "cvReportDept", "cvReportSigner"].forEach(k => document.getElementById(k).value = "");
  chipSet("cvReportTo", ""); chipSet("cvReportCc", "");
  loadEmailDirectory();
  document.getElementById("cvReportErr").textContent = "";
  document.getElementById("cvReportSubject").textContent = "Đang tải nội dung...";
  document.getElementById("cvReportPreview").srcdoc = "";
  document.getElementById("cvReportSendBtn").disabled = false;
  document.getElementById("cvReportModal").hidden = false;
  const p = await loadCongViecPreview(null);
  if (p) {
    document.getElementById("cvReportTitle").value = p.title || "";
    document.getElementById("cvReportDept").value = p.department || "";
    document.getElementById("cvReportSigner").value = p.signer || "";
    // To/CC lần gửi trước của cùng Thiết bị - sửa được trước khi gửi.
    chipSet("cvReportTo", p.to || "");
    chipSet("cvReportCc", p.cc || "");
  }
  document.getElementById("cvReportTo").focus();
}
// Mở PDF (đúng như sẽ lưu khi Gửi) ở tab mới - cần gửi kèm token nên tải
// về dạng blob rồi mở, không mở thẳng URL được.
async function viewCongViecReportPdf() {
  const err = document.getElementById("cvReportErr");
  const btn = document.getElementById("cvReportPdfBtn");
  const win = window.open("", "_blank"); // mở ngay trong lúc bấm, tránh bị chặn popup
  btn.disabled = true; btn.textContent = "Đang tạo PDF...";
  try {
    const qs = new URLSearchParams(cvReportFields()).toString();
    const res = await fetch(`/api/congviec/${CV_REPORT_ID}/report-pdf?${qs}`, { headers: { Authorization: "Bearer " + TOKEN } });
    if (!res.ok) throw new Error((await res.text()) || res.statusText);
    const url = URL.createObjectURL(await res.blob());
    if (win) win.location = url; else window.open(url, "_blank");
    setTimeout(() => URL.revokeObjectURL(url), 60000);
    err.textContent = "";
  } catch (e) {
    if (win) win.close();
    err.textContent = "Không tạo được PDF: " + e.message;
  } finally {
    btn.disabled = false; btn.textContent = "Xem PDF";
  }
}
function closeCongViecReport() {
  clearTimeout(CV_PREVIEW_TIMER);
  document.getElementById("cvReportModal").hidden = true;
  CV_REPORT_ID = null;
}
async function sendCongViecReport() {
  const err = document.getElementById("cvReportErr");
  const to = chipValue("cvReportTo"), cc = chipValue("cvReportCc");
  if (to === null || cc === null) { err.textContent = "Có chữ chưa phải địa chỉ email trong ô To/CC — chọn từ gợi ý hoặc gõ đủ email."; return; }
  if (!to) { err.textContent = "Chưa nhập người nhận (To)."; return; }
  const fields = cvReportFields();
  if (!fields.title.trim()) { err.textContent = "Chưa nhập tiêu đề."; return; }
  const btn = document.getElementById("cvReportSendBtn");
  btn.disabled = true; err.textContent = ""; btn.textContent = "Đang gửi...";
  try {
    await api(`/api/congviec/${CV_REPORT_ID}/send-report`, {
      method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ to, cc, ...fields }),
    });
    closeCongViecReport();
    alert("Đã gửi báo cáo tới: " + to + (cc ? "\nCC: " + cc : "") + "\nĐã lưu PDF vào thư mục báo cáo (CongViec).");
  } catch (e) {
    err.textContent = "Không gửi được: " + e.message;
  } finally {
    btn.disabled = false; btn.textContent = "Gửi email";
  }
}
// Danh sách Công việc hôm qua, chỉ để xem/tái sử dụng - không sửa/xoá được
// ở đây (đã bị khoá theo checkNotLocked nếu ngày đó đã Kiểm tra rồi, và dù
// gì cũng không phải trọng tâm của bảng này). Bấm "Dùng cho báo cáo hôm
// nay" chỉ điền vào form thêm dòng, không tự lưu gì cả.
let CONGVIEC_YESTERDAY_CACHE = {};
async function loadCongViecYesterday() {
  const rows = (await api("/api/congviec/yesterday")) || [];
  CONGVIEC_YESTERDAY_CACHE = Object.fromEntries(rows.map(r => [r.id, r]));
  const t = document.getElementById("table-congviec-yesterday");
  t.classList.add("cv-table");
  t.innerHTML = `<tr><th class="c-tb">Thiết bị</th><th class="c-ph">Phòng</th><th class="y-main">Nội dung</th><th class="c-plan">Kế hoạch</th><th class="c-pct">Tiến độ (%)</th>
      <th class="y-task">Công việc đã thực hiện</th><th class="y-task">Công việc tiếp theo</th><th class="y-act"></th></tr>` +
    (rows.length === 0
      ? '<tr><td colspan="8" style="text-align:center;color:#888">Không có dữ liệu hôm qua</td></tr>'
      : rows.map(r => `<tr>
          <td>${esc(r.thietBi)}</td><td>${esc(r.dm)}</td><td>${esc(r.noiDung)}</td><td>${esc(r.keHoach)}</td><td style="text-align:center">${r.tienDo ?? 0}</td>
          <td>${taskHtml(r.doneText ?? r.homNay)}</td><td>${taskHtml(r.nextText ?? r.ngayMai)}</td>
          <td><button class="btn" style="margin-top:0;white-space:nowrap" onclick="reuseCongViecYesterday(${r.id})">Dùng cho báo cáo hôm nay</button></td>
        </tr>`).join(""));
}
function reuseCongViecYesterday(id) {
  const r = CONGVIEC_YESTERDAY_CACHE[id];
  if (!r) return;
  const form = document.getElementById("form-congviec");
  exitEditMode(form); // đảm bảo không đang ở chế độ Sửa dòng khác - đây luôn là thêm dòng mới
  ["thietBi", "dm", "noiDung", "keHoach", "tienDo", "homNay", "ngayMai", "deXuat", "luuY", "trangThai"].forEach(k => {
    const el = form.elements[k];
    if (el) el.value = r[k] ?? "";
  });
  // Đội làm thường giữ nguyên qua nhiều ngày - chép luôn Nguồn lực, người
  // dùng chỉ cần sửa lại số giờ.
  setCongViecResources(r.manpower, r.equipment);
  // Việc con: chép nguyên nhóm + nội dung + % (tiếp tục từ hôm qua), số giờ
  // đã làm để trống cho nhập lại của hôm nay.
  setTaskGroups("done", (r.done || []).map(g => ({ nhom: g.nhom, items: g.items.map(it => ({ ...it, soGio: null })) })));
  setTaskGroups("next", r.next || []);
  form.scrollIntoView({ behavior: "smooth", block: "start" });
}
// ---- Nguồn lực của dòng Công việc: Manpower + Heavy equipment ----
// Mỗi dòng Manpower là 1 nhóm cùng đơn vị, mọi người làm cùng số giờ:
// giờ công = số người × số giờ (không ghi tên). Heavy equipment gõ tự do
// (có gợi ý các tên đã từng nhập), giờ máy = số lượng × số giờ. Các ô này
// không có name= nên FormData không lấy; lúc gửi được gom thành JSON.
function fmtNum(n) { return Math.round(n * 100) / 100; }
function resRowHtml(listId, name, count, hours) {
  return `<td><input class="res-name" list="${listId}" autocomplete="off" value="${esc(name ?? "")}"></td>
    <td><input class="res-count" type="number" min="0" step="1" value="${esc(count ?? "")}"></td>
    <td><input class="res-hours" type="number" min="0" max="24" step="any" value="${esc(hours ?? "")}"></td>
    <td class="res-calc"></td>
    <td><button type="button" title="Xoá dòng" onclick="this.closest('tr').remove(); updateResourceTotals()">✕</button></td>`;
}
function addResRow(tableId, listId, name, count, hours) {
  const tr = document.createElement("tr");
  tr.innerHTML = resRowHtml(listId, name, count, hours);
  tr.addEventListener("input", updateResourceTotals);
  document.querySelector(`#${tableId} tbody`).appendChild(tr);
  updateResourceTotals();
  return tr;
}
function addManpowerRow(m) {
  const tr = addResRow("cv-manpower", "cv-donvi-list", m?.donVi, m?.soNguoi, m?.soGio);
  if (!m) tr.querySelector(".res-name").focus();
}
function addEquipmentRow(e) {
  const tr = addResRow("cv-equipment", "cv-thietbinang-list", e?.tenThietBi, e?.soLuong, e?.soGio);
  if (!e) tr.querySelector(".res-name").focus();
}
function readResRows(tableId) {
  return [...document.querySelectorAll(`#${tableId} tbody tr`)].map(tr => ({
    name: tr.querySelector(".res-name").value.trim(),
    count: Number(tr.querySelector(".res-count").value || 0),
    hours: Number(tr.querySelector(".res-hours").value || 0),
  })).filter(x => x.name || x.count || x.hours);
}
function updateResourceTotals() {
  let people = 0, manHours = 0, machineHours = 0;
  document.querySelectorAll("#cv-manpower tbody tr").forEach(tr => {
    const c = Number(tr.querySelector(".res-count").value || 0), h = Number(tr.querySelector(".res-hours").value || 0);
    tr.querySelector(".res-calc").textContent = c && h ? fmtNum(c * h) : "";
    people += c; manHours += c * h;
  });
  document.querySelectorAll("#cv-equipment tbody tr").forEach(tr => {
    const c = Number(tr.querySelector(".res-count").value || 0), h = Number(tr.querySelector(".res-hours").value || 0);
    tr.querySelector(".res-calc").textContent = c && h ? fmtNum(c * h) : "";
    machineHours += c * h;
  });
  const mp = document.getElementById("cv-manpower-total"), eq = document.getElementById("cv-equipment-total");
  if (mp) mp.textContent = people ? `Tổng: ${people} người – ${fmtNum(manHours)} giờ công` : "";
  if (eq) eq.textContent = machineHours ? `Tổng: ${fmtNum(machineHours)} giờ máy` : "";
}
function setCongViecResources(manpower, equipment) {
  document.querySelector("#cv-manpower tbody").innerHTML = "";
  document.querySelector("#cv-equipment tbody").innerHTML = "";
  (manpower || []).forEach(m => addManpowerRow(m));
  (equipment || []).forEach(e => addEquipmentRow(e));
  updateResourceTotals();
}
function getCongViecResources() {
  const manpower = readResRows("cv-manpower").map(x => {
    if (!x.name) throw new Error("Manpower: chưa nhập tên Đơn vị.");
    if (x.count < 0 || x.hours < 0 || x.hours > 24) throw new Error(`Manpower ${x.name}: số người không âm, số giờ từ 0 đến 24.`);
    return { donVi: x.name, soNguoi: Math.round(x.count), soGio: x.hours };
  });
  const equipment = readResRows("cv-equipment").map(x => {
    if (!x.name) throw new Error("Heavy equipment: chưa nhập tên thiết bị.");
    if (x.count < 0 || x.hours < 0 || x.hours > 24) throw new Error(`Heavy equipment ${x.name}: số lượng không âm, số giờ từ 0 đến 24.`);
    return { tenThietBi: x.name, soLuong: Math.round(x.count), soGio: x.hours };
  });
  return { manpower, equipment };
}
async function loadResourceSuggestions() {
  try {
    const s = await api("/api/congviec/resource-suggestions");
    const fill = (id, list) => { document.getElementById(id).innerHTML = (list || []).map(v => `<option value="${esc(v)}">`).join(""); };
    fill("cv-donvi-list", s.donVi);
    fill("cv-thietbinang-list", s.thietBiNang);
  } catch (e) { /* chỉ là gợi ý - lỗi thì bỏ qua */ }
}
// Ô Nguồn lực trong các bảng xem: mỗi đơn vị / thiết bị nặng 1 dòng.
function resourceLines(c) {
  if (c.resourceSummary) return c.resourceSummary.split("\n");
  return [
    ...(c.manpower || []).map(m => `${m.donVi}: ${m.soNguoi} người – ${fmtNum(m.soNguoi * m.soGio)} giờ công`),
    ...(c.equipment || []).map(e => `${e.tenThietBi} ×${e.soLuong}: ${fmtNum(e.soLuong * e.soGio)} giờ máy`),
  ];
}
// Tên đơn vị / thiết bị nặng (phần trước dấu ":") in đậm.
function resourceHtml(c) {
  return resourceLines(c).map(l => {
    const i = l.indexOf(":");
    return i > 0 ? `<b>${esc(l.slice(0, i + 1))}</b>${esc(l.slice(i + 1))}` : esc(l);
  }).join("<br>");
}
// "Công việc đã thực hiện / tiếp theo": dòng tên nhóm thiết bị (không bắt
// đầu bằng số thứ tự, kết thúc bằng ":") in đậm; **...** cũng in đậm.
function taskHtml(s) {
  return String(s ?? "").split("\n").map(l => {
    const h = esc(l).replace(/\*\*(.+?)\*\*/g, "<b>$1</b>");
    return /^\s*[^\d\s].*:\s*$/.test(l) ? `<b>${h}</b>` : h;
  }).join("<br>");
}
function resourceTotalText(rows) {
  let people = 0, manHours = 0, machineHours = 0, any = false;
  rows.forEach(c => {
    (c.manpower || []).forEach(m => { people += m.soNguoi; manHours += m.soNguoi * m.soGio; any = true; });
    (c.equipment || []).forEach(e => { machineHours += e.soLuong * e.soGio; any = true; });
  });
  return any ? `Tổng nguồn lực: ${people} người – ${fmtNum(manHours)} giờ công; thiết bị nặng: ${fmtNum(machineHours)} giờ máy` : "";
}

function editCongViec(id) {
  const r = ROWS_CACHE.congviec[id];
  if (!r) return;
  enterEditMode(document.getElementById("form-congviec"), id, {
    thietBi: r.thietBi, dm: r.dm, noiDung: r.noiDung, keHoach: r.keHoach, tienDo: r.tienDo ?? 0,
    homNay: r.homNay, ngayMai: r.ngayMai, deXuat: r.deXuat, luuY: r.luuY, trangThai: r.trangThai,
  });
  setCongViecResources(r.manpower, r.equipment);
  setTaskGroups("done", r.done || []);
  setTaskGroups("next", r.next || []);
  clearNewPhotoCaptions(); // ảnh đang chờ của dòng khác/dòng mới không mang sang
  renderCongViecEditPhotos(id);
}
// Ảnh hiện có của dòng đang sửa, mỗi ảnh có nút ✕ xoá ngay (gọi API luôn,
// không đợi bấm Cập nhật). Ảnh chọn thêm ở ô Hình ảnh vẫn được thêm vào khi
// bấm Cập nhật (ảnh đã lưu không bao giờ bị thay - chỉ thêm vào).
function renderCongViecEditPhotos(id) {
  const box = document.getElementById("congviec-edit-photos");
  const r = ROWS_CACHE.congviec[id];
  const atts = (r && r.attachments) || [];
  box.hidden = false;
  box.innerHTML = atts.length === 0
    ? '<span style="color:#888">Dòng này chưa có ảnh.</span>'
    : `<div style="margin-bottom:4px">Ảnh hiện có (bấm ✕ để xoá ảnh; ảnh chọn thêm ở trên sẽ được thêm vào khi bấm Cập nhật):</div>` +
      atts.map(a => `<span class="edit-photo"><a href="/uploads/${esc(a.filePath)}" target="_blank"><img src="/uploads/${esc(a.filePath)}" title="${esc(a.fileName)}"></a>` +
        `<button type="button" title="Xoá ảnh này" onclick="deleteCongViecPhoto(${id}, ${a.id})">✕</button>` +
        `<input class="cap-edit" placeholder="Mô tả ảnh" maxlength="500" value="${esc(a.moTa || "")}" onchange="saveCongViecPhotoCaption(${id}, ${a.id}, this)"></span>`).join("");
}
// Sửa mô tả 1 ảnh đã có - lưu ngay khi rời ô (không đợi bấm Cập nhật).
async function saveCongViecPhotoCaption(id, attId, input) {
  input.disabled = true;
  try {
    const remaining = await api(`/api/congviec/${id}/attachments/${attId}`, {
      method: "PUT", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ moTa: input.value }),
    });
    if (ROWS_CACHE.congviec[id]) ROWS_CACHE.congviec[id].attachments = remaining || [];
    input.style.borderColor = "#1e8449";
  } catch (e) {
    alert("Không lưu được mô tả ảnh: " + e.message);
  } finally {
    input.disabled = false;
  }
}
// Ảnh vừa chọn (chưa upload). Ô chọn file của trình duyệt chỉ giữ lần chọn
// gần nhất, nên app tự giữ danh sách: mỗi lần "Choose Files" là CỘNG THÊM
// (bỏ qua ảnh trùng tên + dung lượng), mỗi ảnh có ô mô tả + nút ✕ bỏ riêng
// ảnh đó; gửi cả danh sách khi bấm Thêm / Cập nhật.
let CV_NEW_PHOTOS = []; // [{file, url, moTa}]
function renderNewPhotoCaptions(input) {
  syncNewPhotoCaptions();
  for (const f of [...(input.files || [])]) {
    if (CV_NEW_PHOTOS.some(p => p.file.name === f.name && p.file.size === f.size)) continue;
    CV_NEW_PHOTOS.push({ file: f, url: URL.createObjectURL(f), moTa: "" });
  }
  input.value = ""; // để lần chọn sau (kể cả chọn lại đúng ảnh vừa bỏ) vẫn kích hoạt onchange
  drawNewPhotos();
}
// Lưu mô tả đang gõ vào danh sách trước khi vẽ lại.
function syncNewPhotoCaptions() {
  document.querySelectorAll("#cv-new-photos .new-cap").forEach(i => {
    const p = CV_NEW_PHOTOS[+i.dataset.i];
    if (p) p.moTa = i.value;
  });
}
function drawNewPhotos() {
  const box = document.getElementById("cv-new-photos");
  box.hidden = CV_NEW_PHOTOS.length === 0;
  box.innerHTML = CV_NEW_PHOTOS.length === 0 ? "" :
    `<div style="margin-bottom:4px">Ảnh sẽ thêm khi bấm lưu (${CV_NEW_PHOTOS.length}) — bấm Choose Files để chọn thêm, ✕ để bỏ ảnh:</div>` +
    CV_NEW_PHOTOS.map((p, i) =>
      `<span class="photo-cap"><span class="new-photo-wrap"><img src="${p.url}" title="${esc(p.file.name)}"><button type="button" title="Bỏ ảnh này" onclick="removeNewPhoto(${i})">✕</button></span><input class="new-cap" data-i="${i}" placeholder="Mô tả ảnh (không bắt buộc)" maxlength="500" value="${esc(p.moTa)}"></span>`).join("");
}
function removeNewPhoto(i) {
  syncNewPhotoCaptions();
  const [p] = CV_NEW_PHOTOS.splice(i, 1);
  if (p) URL.revokeObjectURL(p.url);
  drawNewPhotos();
}
function clearNewPhotoCaptions() {
  CV_NEW_PHOTOS.forEach(p => URL.revokeObjectURL(p.url));
  CV_NEW_PHOTOS = [];
  const input = document.querySelector('#form-congviec input[name="photos"]');
  if (input) input.value = "";
  drawNewPhotos();
}

// ---- Việc con: "Công việc đã thực hiện" / "tiếp theo" theo nhóm thiết bị ----
// Mỗi nhóm = 1 mã thiết bị (vd P-1519B) + các việc con (nội dung, số giờ,
// % hoàn thành - "tiếp theo" thì chỉ có số giờ dự kiến). Các ô không có
// name= nên FormData không lấy; lúc gửi được gom thành JSON "done"/"next".
function taskItemRowHtml(kind, it) {
  const pct = kind === "done"
    ? `<td><input class="task-pct" type="number" min="0" max="100" step="any" value="${esc(it?.phanTram ?? "")}" placeholder="%"></td>` : "";
  return `<td class="task-no"></td>
    <td><input class="task-nd" value="${esc(it?.noiDung ?? "")}" placeholder="Nội dung công việc"></td>
    <td><input class="task-h" type="number" min="0" max="24" step="any" value="${esc(it?.soGio ?? "")}" placeholder="giờ"></td>
    ${pct}<td><button type="button" class="task-del" title="Xoá việc này" onclick="this.closest('tr').remove(); renumberTasks()">✕</button></td>`;
}
function addTaskItem(groupEl, kind, it) {
  const tr = document.createElement("tr");
  tr.innerHTML = taskItemRowHtml(kind, it);
  groupEl.querySelector("tbody").appendChild(tr);
  renumberTasks();
  if (!it) tr.querySelector(".task-nd").focus();
}
function addTaskGroup(kind, g) {
  const box = document.getElementById(kind === "done" ? "cv-done" : "cv-next");
  const div = document.createElement("div");
  div.className = "task-group";
  const pctHead = kind === "done" ? "<th>% hoàn thành</th>" : "";
  const hHead = kind === "done" ? "Thời lượng (giờ)" : "Thời lượng dự kiến (giờ)";
  // Nhóm đầu tiên mặc định lấy mã Thiết bị của dòng (sửa được).
  const defName = g ? (g.nhom || "") : (box.children.length === 0 ? (document.querySelector('#form-congviec [name="thietBi"]').value || "") : "");
  div.innerHTML = `<div class="task-group-head"><input class="task-nhom" placeholder="Nhóm thiết bị (vd P-1519B) - để trống nếu chỉ 1 thiết bị" value="${esc(defName)}">
      <button type="button" title="Xoá cả nhóm" onclick="if (confirm('Xoá cả nhóm này?')) { this.closest('.task-group').remove(); }">✕</button></div>
    <table class="res-table task-table"><thead><tr><th>TT</th><th>Công việc</th><th>${hHead}</th>${pctHead}<th></th></tr></thead><tbody></tbody></table>
    <button type="button" class="btn res-add" onclick="addTaskItem(this.closest('.task-group'), '${kind}')">+ Thêm việc</button>`;
  box.appendChild(div);
  const items = g ? (g.items || []) : [];
  if (items.length === 0) addTaskItem(div, kind);
  else items.forEach(it => addTaskItem(div, kind, it));
}
function renumberTasks() {
  document.querySelectorAll("#cv-done .task-group, #cv-next .task-group").forEach(gr =>
    gr.querySelectorAll("tbody tr").forEach((tr, i) => { tr.querySelector(".task-no").textContent = i + 1; }));
}
function setTaskGroups(kind, groups) {
  document.getElementById(kind === "done" ? "cv-done" : "cv-next").innerHTML = "";
  (groups || []).forEach(g => addTaskGroup(kind, g));
}
function numOrNullInput(el) {
  if (!el || el.value.trim() === "") return null;
  return Number(el.value);
}
function getTaskGroups(kind) {
  const label = kind === "done" ? "Công việc đã thực hiện" : "Công việc tiếp theo";
  const out = [];
  document.querySelectorAll(`#${kind === "done" ? "cv-done" : "cv-next"} .task-group`).forEach(gr => {
    const nhom = gr.querySelector(".task-nhom").value.trim();
    const items = [];
    gr.querySelectorAll("tbody tr").forEach(tr => {
      const noiDung = tr.querySelector(".task-nd").value.trim();
      const soGio = numOrNullInput(tr.querySelector(".task-h"));
      const phanTram = numOrNullInput(tr.querySelector(".task-pct"));
      if (!noiDung && soGio === null && phanTram === null) return;
      if (!noiDung) throw new Error(`${label}${nhom ? " - " + nhom : ""}: có dòng chưa nhập nội dung công việc.`);
      if (soGio !== null && (soGio < 0 || soGio > 24)) throw new Error(`${label}: "${noiDung}" - thời lượng phải từ 0 đến 24 giờ.`);
      if (phanTram !== null && (phanTram < 0 || phanTram > 100)) throw new Error(`${label}: "${noiDung}" - % hoàn thành phải từ 0 đến 100.`);
      const it = { noiDung, soGio };
      if (kind === "done") it.phanTram = phanTram;
      items.push(it);
    });
    if (items.length) out.push({ nhom, items });
  });
  return out;
}
async function deleteCongViecPhoto(id, attId) {
  if (!confirm("Xoá ảnh này?")) return;
  let remaining;
  try {
    remaining = await api(`/api/congviec/${id}/attachments/${attId}`, { method: "DELETE" });
  } catch (e) {
    alert("Không xoá được ảnh: " + e.message);
    return;
  }
  if (ROWS_CACHE.congviec[id]) ROWS_CACHE.congviec[id].attachments = remaining || [];
  const row = LIST_ROWS.congviec.find(x => x.id === id);
  if (row) row.attachments = remaining || [];
  renderCongViecEditPhotos(id);
  renderCongViecToday();
}
document.getElementById("form-congviec").addEventListener("submit", async e => {
  e.preventDefault();
  const form = e.target;
  const fd = new FormData(form);
  let res, done, next;
  try {
    res = getCongViecResources();
    done = getTaskGroups("done");
    next = getTaskGroups("next");
  } catch (err) { alert(err.message); return; }
  fd.set("manpower", JSON.stringify(res.manpower));
  fd.set("equipment", JSON.stringify(res.equipment));
  fd.set("done", JSON.stringify(done));
  fd.set("next", JSON.stringify(next));
  syncNewPhotoCaptions();
  fd.delete("photos");
  CV_NEW_PHOTOS.forEach(p => fd.append("photos", p.file, p.file.name));
  fd.set("photoCaptions", JSON.stringify(CV_NEW_PHOTOS.map(p => p.moTa.trim())));
  const editId = form.dataset.editId;
  try {
    if (editId) {
      await api(`/api/congviec/${editId}`, { method: "PUT", body: fd });
      exitEditMode(form);
    } else {
      await api("/api/congviec", { method: "POST", body: fd });
      form.reset();
      setCongViecResources([], []);
      setTaskGroups("done", []);
      setTaskGroups("next", []);
      clearNewPhotoCaptions();
    }
  } catch (err) {
    alert("Không lưu được: " + err.message);
    return;
  }
  loadCongViec();
});

["form-suco", "form-giamsat", "form-congviec", "form-rsm"].forEach(id => {
  attachAssetAutocomplete(document.getElementById(id));
});


// ---- Giám sát trực tuyến (CBM) — chỉ xem, dữ liệu tự động từ hệ thống ngoài ----
// Chỉ GiamSat/Moderator/Approver/Admin mới được tick "Đưa vào báo cáo" —
// khớp đúng luật phía server (SetCBMInclusion), tab CBM thì ai đăng nhập
// cũng xem được (role: null) nhưng quyết định dữ liệu nào vào báo cáo thật
// thì không phải hành động chỉ-xem. Mặc định KHÔNG đưa vào báo cáo (r.included
// = false) — phải tick mới đưa vào, ngược với trước đây (mặc định có, tick
// để loại ra).
function canToggleCBMInclude() {
  return hasRole("GiamSat") || hasRole("Moderator") || hasRole("Approver");
}
async function loadCBM() {
  const dateInput = document.getElementById("cbm-date");
  if (!dateInput.value) dateInput.value = new Date().toISOString().slice(0, 10);
  const rows = (await api("/api/cbm?date=" + encodeURIComponent(dateInput.value))) || [];
  window.CBM_ROWS_CACHE = rows;
  const canToggle = canToggleCBMInclude();
  const t = document.getElementById("table-cbm");
  t.innerHTML = "<tr><th>TT</th><th>Thời gian</th><th>Tagname</th><th>Thiết bị</th><th>Mô tả</th><th>Giá trị cảnh báo</th><th>Mức cảnh báo</th><th>Đưa vào báo cáo</th></tr>" +
    (rows.length === 0
      ? '<tr><td colspan="8" style="text-align:center;color:#888">Không có dữ liệu trong khung giờ báo cáo hiện tại</td></tr>'
      : rows.map((r, i) => `<tr>
          <td>${i + 1}</td><td>${fmtDateTime(r.dataTime)}</td><td>${esc(r.tagname)}</td><td>${esc(r.equipment)}</td>
          <td>${esc(r.description)}</td><td>${esc(r.alarmValue)}</td><td>${esc(r.alarmLevel)}</td>
          <td style="text-align:center"><input type="checkbox" ${r.included ? "checked" : ""} ${canToggle ? "" : "disabled"} onchange="toggleCBMInclude(${i}, this.checked)"></td>
        </tr>`).join(""));
}
// Tick/bỏ tick "Đưa vào báo cáo" cho 1 dòng cụ thể — lưu ngay qua API, ảnh
// hưởng tới PDF/email/Báo cáo ngày/Báo cáo tuần lần sinh báo cáo kế tiếp, chứ
// không ẩn dòng khỏi tab Giám sát trực tuyến này (vẫn thấy để tick lại được).
async function toggleCBMInclude(idx, included) {
  const r = (window.CBM_ROWS_CACHE || [])[idx];
  if (!r) return;
  try {
    await api("/api/cbm/include", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ tagname: r.tagname, description: r.description, dataTime: r.dataTime, included }),
    });
  } catch (e) {
    alert("Lỗi: " + e.message);
    loadCBM();
  }
}
function fmtDateTime(iso) {
  if (!iso) return "";
  const d = new Date(iso);
  if (isNaN(d)) return iso;
  const pad = n => String(n).padStart(2, "0");
  return `${pad(d.getHours())}:${pad(d.getMinutes())} ${pad(d.getDate())}/${pad(d.getMonth() + 1)}`;
}

// ---- Reliability (mục 3.3 báo cáo) ----
// Kết hợp nhập tay và tự động: mỗi lần tải tab này, server tự đồng bộ
// thêm các vấn đề mới từ file RSM PDF của "hôm nay" (nếu có) vào cùng
// bảng — dòng tự động (createdBy rỗng) sửa/xoá được như dòng nhập tay,
// không còn cơ chế tick "đưa vào báo cáo" riêng nữa (xoá dòng là cách
// duy nhất để bỏ nó khỏi báo cáo).
async function initRSMReview() {
  return loadRSMReview();
}
// Không chọn ngày = ca hiện tại (như các tab nhập liệu khác); chọn Từ/Đến
// ngày = mọi dòng có Ngày báo cáo (ngày in trên tên file báo cáo) trong
// khoảng đó — mỗi ngày là 1 bộ dòng riêng (vấn đề còn mở được chuyển tiếp
// sang ngày sau), nên cùng 1 tag có thể hiện nhiều lần, mỗi lần 1 ngày.
async function loadRSMReview() {
  document.getElementById("form-rsm").hidden = !hasRole("GiamSat");
  const start = document.getElementById("rsm-start").value;
  const end = document.getElementById("rsm-end").value;
  const ranged = !!(start || end);
  const note = document.getElementById("rsm-range-note");
  if (ranged && !(start && end)) { note.textContent = "Chọn đủ Từ ngày/Đến ngày."; return; }
  const url = ranged ? `/api/reliability?start=${encodeURIComponent(start)}&end=${encodeURIComponent(end)}` : "/api/reliability";
  const rows = (await api(url)) || [];
  ROWS_CACHE.rsm = Object.fromEntries(rows.map(r => [r.id, r]));
  RSM_VIEW = { rows, ranged, start, end };
  renderRSMReview();
}
// Dữ liệu lần tải gần nhất — đổi Sắp xếp/Hiện dòng không đưa vào báo cáo
// chỉ vẽ lại bảng, không gọi lại API (API khoảng ngày còn đồng bộ RSM từng
// ngày nên tương đối chậm).
let RSM_VIEW = null;
function renderRSMReview() {
  if (!RSM_VIEW) return;
  const { rows, ranged, start, end } = RSM_VIEW;
  const note = document.getElementById("rsm-range-note");
  // Mặc định chỉ hiện những dòng đã tick "Đưa vào báo cáo" — dòng bị loại
  // vẫn còn trong ROWS_CACHE/API, chỉ ẩn khỏi bảng trừ khi người dùng tự
  // bật lại ô "Hiện cả dòng không đưa vào báo cáo" để tìm và tick lại.
  const showExcluded = document.getElementById("rsm-show-excluded").checked;
  const visible = filterByStatusGroup("rsm", showExcluded ? rows : rows.filter(r => r.included));
  // Theo ngày: ngày báo cáo mới nhất trước (trong cùng ngày giữ thứ tự
  // server trả về). Theo tag: Tagname A→Z (so số tự nhiên, TK-2 trước
  // TK-10), cùng tag thì ngày mới nhất trước.
  const byTag = document.getElementById("rsm-sort").value === "tag";
  const byDateDesc = (a, b) => (b.reportDate || "").localeCompare(a.reportDate || "");
  visible.sort(byTag
    ? (a, b) => a.thietBi.localeCompare(b.thietBi, "vi", { numeric: true, sensitivity: "base" }) || byDateDesc(a, b)
    : byDateDesc);
  note.textContent = ranged ? `${visible.length} dòng, báo cáo ngày ${fmtDMY(start)} đến ${fmtDMY(end)}` : "Đang hiện ca hiện tại";
  const t = document.getElementById("table-rsm");
  t.innerHTML = `<tr><th>TT</th>${ranged ? "<th>Ngày báo cáo</th>" : ""}<th>Tagname</th><th>Vấn đề phát hiện</th><th>Phương án xử lý</th><th>Đơn vị thực hiện</th><th>Thời hạn</th><th>Trạng thái</th><th>Đưa vào báo cáo</th><th></th></tr>` +
    visible.map((r, i) => `<tr>
      <td>${ranged || byTag ? i + 1 : r.tt}</td>${ranged ? `<td>${r.reportDate ? fmtDMY(r.reportDate) : ""}</td>` : ""}<td>${esc(r.thietBi)}</td><td>${esc(r.vanDe)}</td><td>${esc(r.phuongAn)}</td>
      <td>${esc(r.donVi)}</td><td>${r.thoiHan ? r.thoiHan.substring(0, 10) : ""}</td>
      <td>${trangThaiSelect(r)}</td>
      <td style="text-align:center">${reliabilityIncludeCheckbox(r)}</td>
      <td>${reliabilityActionButtons(r)}</td>
    </tr>`).join("");
}
function resetRSMRange() {
  document.getElementById("rsm-start").value = "";
  document.getElementById("rsm-end").value = "";
  loadRSMReview();
}
// Đổi trạng thái ngay tại bảng (cạnh checkbox "Đưa vào báo cáo"), không
// cần bấm Sửa — cùng quyền sửa/xoá dòng (canEditReliability).
function trangThaiSelect(r) {
  const disabled = canEditReliability(r.createdBy) ? "" : "disabled";
  const cur = r.trangThai || "in_progress";
  const opt = v => `<option value="${v}" ${cur === v ? "selected" : ""}>${trangThaiLabel(v)}</option>`;
  return `<select ${disabled} onchange="setReliabilityTrangThai(${r.id}, this.value)">${["not_started", "in_progress", "done"].map(opt).join("")}</select>`;
}
async function setReliabilityTrangThai(id, trangThai) {
  try {
    await api(`/api/reliability/${id}/trangthai`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ trangThai }),
    });
  } catch (e) {
    alert("Lỗi: " + e.message);
    loadRSMReview();
  }
}
// Dòng tự động lấy từ RSM PDF có createdBy rỗng (không thuộc về ai cụ
// thể) — cho phép bất kỳ ai có quyền GiamSat sửa/xoá, khác với các bảng
// khác chỉ cho chính chủ hoặc Moderator/Admin (khớp canTouchReliability
// phía server).
function canEditReliability(createdBy) {
  return hasRole("Admin") || hasRole("Approver") || createdBy === "" || createdBy === EMPCODE;
}
// Dòng tự động (createdBy rỗng): xoá không có tác dụng (lần đồng bộ kế
// tiếp sẽ chèn lại y hệt vì key Thiết bị+Vấn đề vẫn còn trong PDF nguồn) -
// nên thay nút Xoá bằng checkbox "Đưa vào báo cáo" (giống Giám sát trực
// tuyến), vẫn sửa được như thường. Dòng nhập tay thì giữ nguyên Sửa/Xoá.
function reliabilityIncludeCheckbox(r) {
  if (r.createdBy !== "") return "";
  const disabled = canEditReliability(r.createdBy) ? "" : "disabled";
  return `<input type="checkbox" ${r.included ? "checked" : ""} ${disabled} onchange="toggleReliabilityInclude(${r.id}, this.checked)">`;
}
async function toggleReliabilityInclude(id, included) {
  try {
    await api(`/api/reliability/${id}/include`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ included }),
    });
  } catch (e) {
    alert("Lỗi: " + e.message);
    loadRSMReview();
  }
}
function reliabilityActionButtons(r) {
  if (!canEditReliability(r.createdBy)) return "";
  const editBtn = `<button class="btn" style="margin-top:0" onclick="editReliability(${r.id})">Sửa</button>`;
  if (r.createdBy === "") return editBtn; // tu dong: khong co nut Xoa, dung checkbox o tren
  return `${editBtn} <button class="btn danger" onclick="delRow('reliability', ${r.id})">Xóa</button>`;
}
function editReliability(id) {
  const r = ROWS_CACHE.rsm[id];
  if (!r) return;
  enterEditMode(document.getElementById("form-rsm"), id, {
    thietBi: r.thietBi, vanDe: r.vanDe, phuongAn: r.phuongAn, donVi: r.donVi,
    thoiHan: r.thoiHan ? r.thoiHan.substring(0, 10) : "", trangThai: r.trangThai,
  });
}
document.getElementById("form-rsm").addEventListener("submit", async e => {
  e.preventDefault();
  const form = e.target;
  const body = fd2obj(form);
  const editId = form.dataset.editId;
  if (editId) {
    await api(`/api/reliability/${editId}`, { method: "PUT", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) });
    exitEditMode(form);
  } else {
    await api("/api/reliability", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) });
    form.reset();
    // Dòng mới luôn thuộc ca hiện tại (server dùng window.EntryWindow), bất
    // kể đang lọc xem khoảng ngày nào - xoá bộ lọc về ca hiện tại để dòng
    // vừa thêm hiện ra ngay, thay vì "biến mất" nếu đang xem ngày cũ.
    document.getElementById("rsm-start").value = "";
    document.getElementById("rsm-end").value = "";
  }
  loadRSMReview();
});

// ---- Báo cáo ngày (xem lại báo cáo theo ngày, giao diện giống PDF) ----
async function initThongKe() {
  const dateInput = document.getElementById("thongke-date");
  if (!dateInput.value) dateInput.value = new Date().toISOString().slice(0, 10);
  document.getElementById("thongke-admin-tools").hidden = !hasRole("Admin");
  return loadThongKe();
}

// Ngày báo cáo thực sự đang hiển thị (vd "2026-09-15") - LUÔN lệch 1 ngày
// so với ô "Chọn ngày" (vốn là ngày cửa sổ ĐÓNG, không phải ngày báo cáo -
// xem GetReportView). Nút Kiểm tra/Phê duyệt/Reject phải dùng đúng giá trị
// này (server trả về sẵn qua d.reportDate) thay vì đọc thẳng ô ngày, nếu
// không sẽ đánh dấu nhầm sang ngày hôm sau (cửa sổ chưa đóng).
let THONGKE_REPORT_DATE = "";
async function loadThongKe() {
  const date = document.getElementById("thongke-date").value;
  const content = document.getElementById("thongke-content");
  content.innerHTML = "Đang tải...";
  let data;
  try {
    data = await api("/api/report/view?date=" + encodeURIComponent(date));
  } catch (e) {
    content.innerHTML = "Lỗi: " + e.message;
    return;
  }
  THONGKE_REPORT_DATE = data.reportDate;
  content.innerHTML = renderReportView(data);
}

// ---- Báo cáo theo kỳ (Sự cố + 2 phần Giám sát, khoảng ngày tự chọn) ----
async function initWeeklyReport() {
  const startInput = document.getElementById("weekly-start");
  const endInput = document.getElementById("weekly-end");
  if (!endInput.value) {
    const today = new Date();
    const weekAgo = new Date(today.getTime() - 6 * 24 * 60 * 60 * 1000);
    startInput.value = weekAgo.toISOString().slice(0, 10);
    endInput.value = today.toISOString().slice(0, 10);
  }
  return loadWeeklyReport();
}

let WEEKLY_DATA = null;
async function loadWeeklyReport() {
  const start = document.getElementById("weekly-start").value;
  const end = document.getElementById("weekly-end").value;
  const content = document.getElementById("weekly-content");
  if (!start || !end) { content.innerHTML = "Chọn đủ Từ ngày/Đến ngày."; return; }
  content.innerHTML = "Đang tải...";
  let d;
  try {
    d = await api(`/api/report/weekly?start=${encodeURIComponent(start)}&end=${encodeURIComponent(end)}`);
  } catch (e) {
    content.innerHTML = "Lỗi: " + e.message;
    return;
  }
  WEEKLY_DATA = d;
  document.querySelectorAll(".weekly-status-cb").forEach(cb => cb.checked = true);
  content.innerHTML = renderWeeklyReport(d);
}

// Bộ lọc trạng thái (chọn nhiều: Chưa thực hiện/Đang thực hiện/Hoàn thành)
// áp dụng cho các mục có trạng thái thực hiện (Sự cố, Giám sát offline,
// Reliability, Công việc) — lọc ngay trên dữ liệu đã tải (WEEKLY_DATA),
// không gọi lại API. Bỏ tick hết thì không còn dòng nào khớp (đúng nghĩa
// "không chọn trạng thái nào") thay vì ngầm hiểu là "tất cả".
function renderWeeklyReportFiltered() {
  if (!WEEKLY_DATA) return;
  document.getElementById("weekly-content").innerHTML = renderWeeklyReport(WEEKLY_DATA);
}
function filterByTrangThai(rows) {
  const checked = [...document.querySelectorAll(".weekly-status-cb:checked")].map(cb => cb.value);
  if (checked.length === 3) return rows; // tat ca deu tick - khong can loc
  const want = new Set(checked);
  return rows.filter(r => want.has(r.trangThai || "in_progress"));
}

function renderWeeklyReport(d) {
  const sum = d.sucoSummary || {};
  const cbmList = d.cbm || [];
  const giamsatList = filterByTrangThai(d.giamsat || []);
  const sucoRows = filterByTrangThai(d.suco || []).map(s => [s.tt, s.thietBi, s.dm, s.loaiSuCo, s.tinhTrang, s.thoiGianDungPX ?? 0, s.thoiGianDungTB ?? 0, s.phuongAn, s.thoiHan ? s.thoiHan.substring(0, 10) : "", trangThaiLabel(s.trangThai)].map(esc));
  const giamsatRows = giamsatList.map(s => [s.tt, s.thietBi, s.dm, s.tinhTrang, s.ruiRo, s.phuongAn, s.donVi, s.thoiHan ? s.thoiHan.substring(0, 10) : "", trangThaiLabel(s.trangThai)].map(esc));
  const cbmRows = cbmList.map((c, i) => [i + 1, fmtDateTime(c.dataTime), c.tagname, c.equipment, c.description, c.alarmValue, c.alarmLevel].map(esc));
  const reliabilityRows = filterByTrangThai(d.reliability || []).map(r => [
    esc(r.tt), esc(r.thietBi), esc(r.vanDe), esc(r.phuongAn), esc(r.donVi),
    r.thoiHan ? `<span style="white-space:nowrap">${esc(r.thoiHan.substring(0, 10))}</span>` : "",
    esc(trangThaiLabel(r.trangThai)),
  ]);
  const congviecRows = filterByTrangThai(d.congviec || []).map(c => [
  esc(c.tt), esc(c.thietBi), esc(c.dm), esc(c.noiDung), esc(c.keHoach), esc(c.tienDo ?? 0),
  taskHtml(c.doneText ?? c.homNay),
  taskHtml(c.nextText ?? c.ngayMai), resourceHtml(c), esc(trangThaiLabel(c.trangThai)),
]);
  const dexuatRows = (d.deXuat || []).map(it => [it.tt, it.thietBi, it.note].map(esc));
  const luuyRows = (d.luuY || []).map(it => [it.tt, it.thietBi, it.note].map(esc));
  const images = d.images || [];

  // Số lượng giám sát thiết bị: tổng số lượt + số thiết bị khác nhau, cho
  // cả 2 phần Giám sát (trực tuyến + chẩn đoán), cộng thêm phân loại theo
  // mức cảnh báo của phần trực tuyến (dữ liệu đã có sẵn, tận dụng luôn).
  const cbmEquip = new Set(cbmList.map(c => c.equipment).filter(Boolean));
  const giamsatEquip = new Set(giamsatList.map(s => s.thietBi).filter(Boolean));
  const allEquip = new Set([...cbmEquip, ...giamsatEquip]);
  const cbmByLevel = {};
  cbmList.forEach(c => { const k = c.alarmLevel || "(khác)"; cbmByLevel[k] = (cbmByLevel[k] || 0) + 1; });
  const cbmLevelKeys = Object.keys(cbmByLevel);

  return `
    <div class="report-view">
      <div class="rv-heading">CÁC CHỈ SỐ KPI</div>
      ${renderKPITable(d.kpi)}

      <div class="rv-heading">TỔNG SỰ CỐ THEO LOẠI</div>
      <table><tr><th>Accident</th><th>Near Miss</th><th>Technical Event</th><th>Tổng</th></tr>
        <tr><td>${sum["Accident"] ?? 0}</td><td>${sum["Near Miss"] ?? 0}</td><td>${sum["Technical Event"] ?? 0}</td>
          <td>${(sum["Accident"] ?? 0) + (sum["Near Miss"] ?? 0) + (sum["Technical Event"] ?? 0)}</td></tr>
      </table>

      <div class="rv-heading">CHI TIẾT SỰ CỐ/VẤN ĐỀ KỸ THUẬT ẢNH HƯỞNG VẬN HÀNH</div>
      ${rvTable(["TT", "Thiết bị", "Phòng", "Loại sự cố", "Tình trạng", "Downtime<br>PX (h)", "Downtime<br>TB (h)", "Phương án", "Thời hạn", "Trạng thái"], sucoRows, "Không có sự cố/vấn đề kỹ thuật ảnh hưởng vận hành.",
        { 5: "width:62px; text-align:center", 6: "width:62px; text-align:center" })}
      
      <div class="rv-heading">TỔNG SỐ LƯỢT BẤT THƯỜNG PHÁT HIỆN QUA CÔNG TÁC GIÁM SÁT THIẾT BỊ</div>
      <table><tr><th></th><th>Số lượt</th><th>Số thiết bị</th></tr>
        <tr><td>Giám sát trực tuyến</td><td>${cbmList.length}</td><td>${cbmEquip.size}</td></tr>
        <tr><td>Chẩn đoán chuyên dụng</td><td>${giamsatList.length}</td><td>${giamsatEquip.size}</td></tr>
        <tr><td><b>Tổng</b></td><td><b>${cbmList.length + giamsatList.length}</b></td><td><b>${allEquip.size}</b></td></tr>
      </table>
      ${cbmLevelKeys.length ? `
      <div class="rv-heading">GIÁM SÁT ONLINE - SỐ LƯỢT BẤT THƯỜNG THEO MỨC CẢNH BÁO</div>
      <table><tr>${cbmLevelKeys.map(k => `<th>${esc(k)}</th>`).join("")}</tr>
        <tr>${cbmLevelKeys.map(k => `<td>${cbmByLevel[k]}</td>`).join("")}</tr>
      </table>` : ""}

      <div class="rv-heading">GIÁM SÁT ONLINE - DANH SÁCH BẤT THƯỜNG ĐƯỢC PHÁT HIỆN</div>
      ${rvTable(["TT", "Thời gian", "Tagname", "Thiết bị", "Mô tả", "Giá trị cảnh báo", "Mức cảnh báo"], cbmRows)}

      <div class="rv-heading">GIÁM SÁT OFFLINE BẰNG THIẾT BỊ CHUYÊN DỤNG/ PHÁT HIỆN TẠI HIỆN TRƯỜNG</div>
      ${rvTable(["TT", "Thiết bị", "Phòng", "Tình trạng", "Rủi ro", "Phương án", "Đơn vị", "Thời hạn", "Trạng thái"], giamsatRows)}

      <div class="rv-heading">VẤN ĐỀ KỸ THUẬT ẢNH HƯỞNG TOÀN VẸN VÀ ĐỘ TIN CẬY THIẾT BỊ</div>
      ${rvTable(["TT", "Thiết bị", "Vấn đề phát hiện", "Phương án xử lý", "Đơn vị thực hiện", "Thời hạn", "Trạng thái"], reliabilityRows)}

      <div class="rv-heading">KẾT QUẢ THỰC HIỆN CÔNG VIỆC BDSC TRỌNG TÂM</div>
      ${rvTable(["TT", "Thiết bị", "Phòng", "Nội dung", "Kế hoạch", "Tiến độ (%)", "Công việc đã thực hiện", "Công việc tiếp theo", "Nguồn lực", "Trạng thái"], congviecRows)}
      ${d.resourceTotal ? `<div style="text-align:right;font-weight:bold;margin-top:4px">${esc(d.resourceTotal)}</div>` : ""}

      <div class="rv-heading">VẤN ĐỀ CẦN ĐỀ XUẤT</div>
      ${rvTable(["TT", "Thiết bị", "Đề xuất"], dexuatRows, "Không có đề xuất.")}

      <div class="rv-heading">LƯU Ý QUAN TRỌNG</div>
      ${rvTable(["TT", "Thiết bị", "Lưu ý"], luuyRows,"Không có đề xuất.")}

      <div class="rv-heading">MỘT SỐ HÌNH ẢNH THỰC HIỆN CÔNG VIỆC TẠI HIỆN TRƯỜNG</div>
      ${renderImagesTable(images)}
    </div>
  `;
}

// colStyles (tuỳ chọn): { chỉ số cột: "css" } áp cho cả th và td của cột đó,
// vd để thu hẹp cột chỉ chứa số ngắn.
function rvTable(headers, rows, emptyMsg, colStyles = {}) {
  if (!rows || rows.length === 0) return `<div class="rv-nodata">${emptyMsg || "(Không có dữ liệu)"}</div>`;
  const st = i => colStyles[i] ? ` style="${colStyles[i]}"` : "";
  return `<table><tr>${headers.map((h, i) => `<th${st(i)}>${h}</th>`).join("")}</tr>` +
    rows.map(r => `<tr>${r.map((c, i) => `<td${st(i)}>${String(c ?? "").replace(/\n/g, "<br>")}</td>`).join("")}</tr>`).join("") +
    `</table>`;
}

// Bảng KPI gộp ô TT/Nhóm theo groupSize, giống PDF/email.
function renderKPITable(kpiData) {
  const rows = KPI_CATEGORIES.map(c => {
    const e = (kpiData || []).find(k => k.chiTieu === c.chiTieu) || {};
    const groupCells = c.groupSize
      ? `<td rowspan="${c.groupSize}" style="vertical-align:middle">${c.tt}</td><td rowspan="${c.groupSize}" style="vertical-align:middle">${esc(c.nhom)}</td>`
      : "";
    return `<tr>${groupCells}
      <td>${esc(c.chiTieu)}</td><td>${esc(c.dvt)}</td>
      <td>${esc(e.keHoach ?? 0)}</td><td>${esc(e.thucHien ?? 0)}</td>
      <td>${esc(e.luyKeThang ?? 0)}</td><td>${esc(e.danhGia || "-")}</td>
    </tr>`;
  }).join("");
  return `<table><tr><th>TT</th><th>Nhóm</th><th>Chỉ tiêu</th><th>ĐVT</th><th>Kế hoạch</th><th>Thực hiện</th><th>Lũy kế tháng</th><th>Đánh giá</th></tr>${rows}</table>`;
}

// Bảng ảnh 3 cột (TT | Nội dung | Hình ảnh), gộp ô TT/Nội dung theo nhóm ảnh
// liên tiếp cùng thiết bị — khớp đúng bố cục bảng ảnh trong PDF.
function renderImagesTable(images) {
  if (!images || images.length === 0) return `<div class="rv-nodata">Các công việc đang được lập kế hoạch và chuẩn bị nguồn lực.</div>`;
  const groups = [];
  images.forEach(img => {
    const last = groups[groups.length - 1];
    if (last && last.thietBi === img.thietBi) last.images.push(img);
    else groups.push({ thietBi: img.thietBi, images: [img] });
  });
  let rows = "";
  groups.forEach((g, gi) => {
    g.images.forEach((img, pi) => {
      rows += "<tr>";
      if (pi === 0) {
        rows += `<td rowspan="${g.images.length}" style="text-align:center">${gi + 1}</td>`;
        rows += `<td rowspan="${g.images.length}">${esc(g.thietBi)}</td>`;
      }
      rows += `<td style="text-align:center">${img.moTa ? `<div class="img-caption">${esc(img.moTa)}</div>` : ""}<img src="/uploads/${img.filePath}" style="max-width:350px;max-height:260px"></td>`;
      rows += "</tr>";
    });
  });
  return `<table><tr><th>TT</th><th>Nội dung</th><th>Hình ảnh</th></tr>${rows}</table>`;
}

// Trạng thái Kiểm tra/Phê duyệt hiển thị + nút hành động, dựa trên
// d.approval (report/view trả về, xem reportapproval.go/reportview.go).
// Moderator chỉ thấy "Kiểm tra" khi còn draft; Approver chỉ thấy
// "Phê duyệt"/"Reject" khi đã reviewed — khớp đúng luật phía server.
function renderApprovalBlock(a) {
  a = a || { status: "draft", reviewedByName: "", approvedByName: "" };
  const statusLabel = { draft: "Chưa kiểm tra", reviewed: "Đã kiểm tra, chờ phê duyệt", approved: "Đã phê duyệt" }[a.status] || a.status;
  const buttons = [];
  if (a.status === "draft" && hasRole("Moderator")) {
    buttons.push(`<button class="btn" onclick="doReviewReport()">Kiểm tra</button>`);
  }
  if (a.status === "reviewed" && hasRole("Approver")) {
    buttons.push(`<button class="btn" onclick="doApproveReport()">Phê duyệt</button>`);
    buttons.push(`<button class="btn" style="background:#a33" onclick="doRejectReport()">Reject</button>`);
  }
  return `
    <div class="rv-heading">Trạng thái Kiểm tra / Phê duyệt</div>
    <div style="display:flex; align-items:center; gap:12px; margin-bottom:10px; flex-wrap:wrap;">
      <span><b>${esc(statusLabel)}</b></span>
      ${buttons.join("")}
    </div>
    <table>
      <tr><th style="width:50%">NGƯỜI LẬP</th><th style="width:50%">PHÊ DUYỆT</th></tr>
      <tr><td style="text-align:center">${esc(a.reviewedByName || "")}</td><td style="text-align:center">${esc(a.approvedByName || "")}</td></tr>
    </table>
  `;
}
async function doReviewReport() {
  const date = THONGKE_REPORT_DATE;
  if (!confirm("Xác nhận Kiểm tra báo cáo ngày " + date + "? Sau khi Kiểm tra, dữ liệu ngày này sẽ bị khoá không sửa được nữa (trừ Admin).")) return;
  try {
    await api("/api/report-approval/review", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ date }) });
  } catch (e) { alert("Lỗi: " + e.message); return; }
  loadThongKe();
}
async function doApproveReport() {
  const date = THONGKE_REPORT_DATE;
  if (!confirm("Xác nhận Phê duyệt báo cáo ngày " + date + "?")) return;
  try {
    await api("/api/report-approval/approve", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ date }) });
  } catch (e) { alert("Lỗi: " + e.message); return; }
  loadThongKe();
}
async function doRejectReport() {
  const date = THONGKE_REPORT_DATE;
  if (!confirm("Reject báo cáo ngày " + date + "? Dữ liệu sẽ mở lại để sửa như ban đầu.")) return;
  try {
    await api("/api/report-approval/reject", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ date }) });
  } catch (e) { alert("Lỗi: " + e.message); return; }
  loadThongKe();
}

function renderReportView(d) {
  const sucoRows = (d.suco || []).map(s => [s.tt, s.thietBi, s.dm, s.tinhTrang, s.thoiGianDungPX ?? 0, s.thoiGianDungTB ?? 0, s.phuongAn, s.thoiHan ? s.thoiHan.substring(0, 10) : ""].map(esc));
  const cbmRows = (d.cbm || []).map((c, i) => [i + 1, fmtDateTime(c.dataTime), c.tagname, c.equipment, c.description, c.alarmValue, c.alarmLevel].map(esc));
  const giamsatRows = (d.giamSat || []).map(s => [s.tt, s.thietBi, s.dm, s.tinhTrang, s.ruiRo, s.phuongAn, s.donVi, s.thoiHan ? s.thoiHan.substring(0, 10) : ""].map(esc));
  const reliabilityRows = (d.reliability || []).map(r => [
    esc(r.tt), esc(r.thietBi), esc(r.vanDe), esc(r.phuongAn), esc(r.donVi),
    r.thoiHan ? `<span style="white-space:nowrap">${esc(r.thoiHan.substring(0, 10))}</span>` : "",
  ]);
  const congviecRows = (d.congViec || []).map(c => [...[c.tt, c.thietBi, c.dm, c.noiDung, c.keHoach, c.tienDo ?? 0].map(esc), taskHtml(c.doneText ?? c.homNay), taskHtml(c.nextText ?? c.ngayMai), resourceHtml(c)]);
  const congviecTotal = resourceTotalText(d.congViec || []);
  const dexuatRows = (d.deXuat || []).map(it => [it.tt, it.thietBi, it.note].map(esc));
  const luuyRows = (d.luuY || []).map(it => [it.tt, it.thietBi, it.note].map(esc));
  const images = d.images || [];

  return `
    <div class="report-view">
      <p class="rv-org">TỔNG CÔNG TY LỌC HÓA DẦU VIỆT NAM</p>
      <p class="rv-company">BAN BẢO DƯỠNG SỬA CHỮA</p>
      <p class="rv-title">BÁO CÁO NGÀY BDSC</p>
      <p class="rv-meta">Ngày: ${esc(d.runAt)} — Dữ liệu từ ${esc(d.start)} đến ${esc(d.end)}</p>

      <div class="rv-heading">1. CÁC CHỈ SỐ KPI</div>
      ${renderKPITable(d.kpi)}

      <div class="rv-heading">2. SỰ CỐ, VẤN ĐỀ KỸ THUẬT ẢNH HƯỞNG VHSX</div>
      ${rvTable(["TT", "Thiết bị", "DM", "Tình trạng", "PX (h)", "TB (h)", "Phương án", "Thời hạn"], sucoRows, "Không có sự cố/vấn đề kỹ thuật ảnh hưởng vận hành.")}

      <div class="rv-heading">3. KẾT QUẢ GIÁM SÁT, CHẨN ĐOÁN THIẾT BỊ</div>
      <div class="rv-sub">3.1. GIÁM SÁT TRỰC TUYẾN (ONLINE MONITORING)</div>
      ${rvTable(["TT", "Thời gian", "Tagname", "Thiết bị", "Mô tả", "Giá trị cảnh báo", "Mức cảnh báo"], cbmRows,"Các thiết bị hoạt động ổn định.")}
      <div class="rv-sub">3.2. GIÁM SÁT OFFLINE BẰNG THIẾT BỊ CHUYÊN DỤNG/ PHÁT HIỆN TẠI HIỆN TRƯỜNG</div>
      ${rvTable(["TT", "Thiết bị", "DM", "Tình trạng", "Rủi ro", "Phương án", "Đơn vị", "Thời hạn"], giamsatRows,"Các thiết bị hoạt động ổn định.")}
      <div class="rv-sub">3.3. VẤN ĐỀ KỸ THUẬT ẢNH HƯỞNG TOÀN VẸN VÀ ĐỘ TIN CẬY THIẾT BỊ</div>
      ${rvTable(["TT", "Thiết bị", "Vấn đề phát hiện", "Phương án xử lý", "Đơn vị thực hiện", "Thời hạn"], reliabilityRows,"Các thiết bị hoạt động ổn định.")}

      <div class="rv-heading">4. KẾT QUẢ THỰC HIỆN CÁC CÔNG VIỆC TRỌNG TÂM</div>
      ${rvTable(["TT", "Thiết bị", "DM", "Nội dung", "Kế hoạch", "Tiến độ (%)", "Công việc đã thực hiện", "Công việc tiếp theo", "Nguồn lực"], congviecRows, "Các công việc đang được lập kế hoạch và chuẩn bị nguồn lực.")}
      ${congviecTotal ? `<div style="text-align:right;font-weight:bold;margin-top:4px">${esc(congviecTotal)}</div>` : ""}

      <div class="rv-heading">5. VẤN ĐỀ CẦN ĐỀ XUẤT</div>
      ${rvTable(["TT", "Thiết bị", "Đề xuất"], dexuatRows, "Không có đề xuất.")}

      <div class="rv-heading">6. LƯU Ý QUAN TRỌNG</div>
      ${rvTable(["TT", "Thiết bị", "Lưu ý"], luuyRows,"Không có đề xuất.")}

      <div class="rv-heading">7. MỘT SỐ HÌNH ẢNH THỰC HIỆN CÔNG VIỆC TẠI HIỆN TRƯỜNG</div>
      ${renderImagesTable(images)}

      ${renderApprovalBlock(d.approval)}
    </div>
  `;
}

// ---- KPI - Sự cố (trang gộp) ----
async function loadKPISuCoPanel() {
  const canSeeSuCo = hasRole("SuCo") || hasRole("Moderator");
  document.getElementById("kpi-block").hidden = !hasRole("KPI");
  document.getElementById("suco-block").hidden = !canSeeSuCo;
  const tasks = [];
  if (hasRole("KPI")) tasks.push(loadKPI());
  if (canSeeSuCo) tasks.push(loadSuCo());
  await Promise.all(tasks);
}

async function loadKPI() {
  const existing = (await api("/api/kpi")) || [];
  const byChiTieu = Object.fromEntries(existing.map(k => [k.chiTieu, k]));
  const tbody = document.getElementById("kpi-rows");
  tbody.innerHTML = KPI_CATEGORIES.map((c, i) => {
    const e = byChiTieu[c.chiTieu] || {};
    // TT/Nhóm chỉ in ở dòng đầu nhóm, dùng rowspan để gộp dọc — đúng bố cục
    // bảng KPI trong file Word (mỗi nhóm chỉ có 1 ô TT/Nhóm chung).
    const groupCells = c.groupSize
      ? `<td rowspan="${c.groupSize}">${c.tt}</td><td rowspan="${c.groupSize}" class="left">${esc(c.nhom)}</td>`
      : "";
    // Thực hiện của các chỉ tiêu "auto" là server tự đếm từ mục Sự cố — chỉ
    // hiển thị, không cho gõ tay (xem app.js loadKPISuCoPanel/report.go).
    const thCell = c.auto
      ? `<td class="k-th-display">${e.thucHien ?? 0}</td>`
      : `<td><input class="k-th" type="number" step="any" placeholder="0" value="${e.thucHien ?? 0}"></td>`;
    return `<tr data-idx="${i}" data-orig-th="${e.thucHien ?? 0}" data-orig-lk="${e.luyKeThang ?? 0}">
      ${groupCells}
      <td class="left">${esc(c.chiTieu)}<input type="hidden" class="k-chitieu" value="${esc(c.chiTieu)}"></td>
      <td>${esc(c.dvt)}<input type="hidden" class="k-dvt" value="${esc(c.dvt)}"></td>
      <td><input class="k-kh" type="number" step="any" placeholder="0" value="${e.keHoach ?? 0}"></td>
      ${thCell}
      <td class="k-lk-display">${e.luyKeThang ?? 0}</td>
      <td class="k-dg-display">${esc(e.danhGia || "")}</td>
    </tr>`;
  }).join("");

  // Gõ Kế hoạch/Thực hiện là tính Đánh giá (và với 2 chỉ tiêu nhập tay,
  // Lũy kế tháng) ngay trên trình duyệt, khỏi đợi bấm Lưu KPI mới thấy —
  // khớp đúng công thức server dùng (report.KPIDanhGia/ApplyKPIAutoCounts).
  document.querySelectorAll("#kpi-rows tr").forEach(tr => {
    tr.querySelectorAll(".k-kh, .k-th").forEach(inp => {
      inp.addEventListener("input", () => liveUpdateDanhGia(tr));
    });
  });
}
function liveUpdateDanhGia(tr) {
  const khInput = tr.querySelector(".k-kh");
  const thInput = tr.querySelector(".k-th");
  const thDisplay = tr.querySelector(".k-th-display");
  const kh = khInput ? khInput.value : 0;
  const th = thInput ? thInput.value : (thDisplay ? thDisplay.textContent : 0);
  const dg = tr.querySelector(".k-dg-display");
  if (dg) dg.textContent = (Number(th) || 0) <= (Number(kh) || 0) ? "Đạt" : "Không đạt";

  // Lũy kế tháng của 2 chỉ tiêu nhập tay (Rework, Dừng ngoài kế hoạch) là
  // tổng Thực hiện đã lưu mỗi ngày trong tháng — số hiển thị lúc tải trang
  // đã gồm sẵn giá trị CŨ của hôm nay, nên xem trước = số đó trừ giá trị cũ
  // cộng số mới đang gõ.
  if (thInput) {
    const origTh = Number(tr.dataset.origTh || 0);
    const origLk = Number(tr.dataset.origLk || 0);
    const lk = tr.querySelector(".k-lk-display");
    if (lk) lk.textContent = origLk - origTh + (Number(thInput.value) || 0);
  }
}
async function saveKPI() {
  const rows = [...document.querySelectorAll("#kpi-rows tr")].map(tr => {
    const thInput = tr.querySelector(".k-th");
    return {
      chiTieu: tr.querySelector(".k-chitieu").value,
      nhom: KPI_CATEGORIES[Number(tr.dataset.idx)].nhom,
      dvt: tr.querySelector(".k-dvt").value,
      keHoach: Number(tr.querySelector(".k-kh").value) || 0, // để trống = 0
      thucHien: thInput ? numOrNull(thInput.value) : null,
    };
  });
  await api("/api/kpi", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(rows) });
  alert("Đã lưu KPI hôm nay.");
  loadKPI();
}
function numOrNull(v) { return v === "" ? null : Number(v); }

// Cập nhật số đếm tự động + Đánh giá sau khi Sự cố thay đổi, mà KHÔNG vẽ
// lại toàn bộ bảng KPI (tránh xoá mất Kế hoạch người dùng đang gõ dở mà
// chưa bấm Lưu KPI).
async function refreshKPIAutoCells() {
  const existing = (await api("/api/kpi")) || [];
  const byChiTieu = Object.fromEntries(existing.map(k => [k.chiTieu, k]));
  document.querySelectorAll("#kpi-rows tr").forEach(tr => {
    const chiTieu = tr.querySelector(".k-chitieu").value;
    const e = byChiTieu[chiTieu] || {};
    const th = tr.querySelector(".k-th-display");
    if (th) th.textContent = e.thucHien ?? 0;
    const lk = tr.querySelector(".k-lk-display");
    if (lk) lk.textContent = e.luyKeThang ?? 0;
    const dg = tr.querySelector(".k-dg-display");
    if (dg) dg.textContent = e.danhGia || "";
  });
}

// ---- Admin ----
document.getElementById("form-user").addEventListener("submit", async e => {
  e.preventDefault();
  const body = fd2obj(e.target);
  await api("/api/users", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) });
  e.target.reset();
  alert("Đã tạo tài khoản.");
  loadUsersList();
});

async function loadAdminPanel() {
  await Promise.all([loadUsersList(), loadReportSchedule(), loadCBMExcelPath(), loadRSMPdfFolder(), loadSendAllDays(), loadScheduleOverrides(), loadKPIBaseline(), loadApprovalSchedule(), loadEmailDirectoryCount()]);
}
async function loadEmailDirectoryCount() {
  await loadEmailDirectory(true);
  document.getElementById("emailDirCount").textContent = `(${EMAIL_DIR.length} địa chỉ)`;
}
async function importEmailDirectory() {
  const file = document.getElementById("emailDirFile").files[0];
  const text = document.getElementById("emailDirText").value.trim();
  const out = document.getElementById("emailDirResult");
  if (!file && !text) { out.style.color = "#c0392b"; out.textContent = "Chọn file Excel hoặc dán danh sách trước."; return; }
  const fd = new FormData();
  if (file) fd.append("file", file);
  if (text) fd.append("text", text);
  const btn = document.getElementById("emailDirBtn");
  btn.disabled = true; btn.textContent = "Đang cập nhật...";
  try {
    const r = await api("/api/email-directory/import", { method: "POST", body: fd });
    out.style.color = "#1e8449";
    out.textContent = `Đã thêm ${r.added}, cập nhật tên ${r.updated}, không đổi ${r.unchanged}. Danh bạ hiện có ${r.total} địa chỉ.` +
      (r.skipped && r.skipped.length ? ` Bỏ qua (không đọc được): ${r.skipped.join(" | ")}` : "");
    document.getElementById("emailDirFile").value = "";
    document.getElementById("emailDirText").value = "";
    await loadEmailDirectoryCount();
  } catch (e) {
    out.style.color = "#c0392b"; out.textContent = "Không cập nhật được: " + e.message;
  } finally {
    btn.disabled = false; btn.textContent = "Cập nhật danh bạ";
  }
}

// ---- Danh sách user / sửa thông tin (kể cả role) ----
let USERS_CACHE = [];
async function loadUsersList() {
  USERS_CACHE = (await api("/api/users")) || [];
  document.getElementById("usersCount").textContent = `(${USERS_CACHE.length} người)`;
  renderUsersList();
}
// Danh sách user mặc định ẩn (dài, chiếm chỗ) - bấm Hiện/Ẩn để mở/đóng.
function toggleUsersList() {
  const box = document.getElementById("usersBox");
  box.hidden = !box.hidden;
  document.getElementById("usersToggleBtn").textContent = box.hidden ? "Hiện" : "Ẩn";
  if (!box.hidden) document.getElementById("userSearch").focus();
}
// Lọc client-side theo mã NV/họ tên/quyền — danh sách user hiếm khi lớn tới
// mức cần gọi lại API mỗi lần gõ, nên lọc thẳng trên USERS_CACHE đã tải.
function renderUsersList() {
  const q = (document.getElementById("userSearch").value || "").trim().toLowerCase();
  const rows = !q ? USERS_CACHE : USERS_CACHE.filter(u =>
    (u.employeeCode || "").toLowerCase().includes(q) ||
    (u.fullName || "").toLowerCase().includes(q) ||
    (u.roles || "").toLowerCase().includes(q));
  const t = document.getElementById("table-users");
  t.innerHTML = "<tr><th>Mã NV</th><th>Họ tên</th><th>Quyền</th><th></th></tr>" +
    (rows.length === 0
      ? '<tr><td colspan="4" style="text-align:center;color:#888">Không tìm thấy user nào</td></tr>'
      : rows.map(u => `<tr>
          <td>${esc(u.employeeCode)}</td><td>${esc(u.fullName)}</td><td>${esc(u.roles)}</td>
          <td><button class="btn" style="margin-top:0" onclick="openEditUser('${esc(u.employeeCode)}')">Sửa</button></td>
        </tr>`).join(""));
}
function openEditUser(employeeCode) {
  const u = USERS_CACHE.find(x => x.employeeCode === employeeCode);
  if (!u) return;
  document.getElementById("editUserModal").dataset.employeeCode = employeeCode;
  document.getElementById("editUserCode").textContent = u.employeeCode;
  document.getElementById("editUserRoles").value = u.roles;
  document.getElementById("editUserErr").textContent = "";
  document.getElementById("editUserModal").hidden = false;
}
function closeEditUser() {
  document.getElementById("editUserModal").hidden = true;
}
async function submitEditUser() {
  const employeeCode = document.getElementById("editUserModal").dataset.employeeCode;
  const roles = document.getElementById("editUserRoles").value.trim();
  const errBox = document.getElementById("editUserErr");
  errBox.textContent = "";
  try {
    await api("/api/users/" + encodeURIComponent(employeeCode), {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ roles }),
    });
  } catch (e) {
    errBox.textContent = "Lỗi: " + e.message;
    return;
  }
  closeEditUser();
  loadUsersList();
}

// ---- Gửi báo cáo tất cả các ngày (kể cả T7/CN) hay chỉ ngày thường ----
async function loadSendAllDays() {
  const s = await api("/api/send-all-days");
  document.getElementById("sendAllDays").checked = s.sendAllDays;
  document.getElementById("scheduleExceptionsBlock").hidden = s.sendAllDays;
}
async function saveSendAllDays() {
  const sendAllDays = document.getElementById("sendAllDays").checked;
  document.getElementById("scheduleExceptionsBlock").hidden = sendAllDays;
  await api("/api/send-all-days", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ sendAllDays }) });
}

// ---- Đường dẫn file Excel CBM ----
async function loadCBMExcelPath() {
  const s = await api("/api/cbm-excel-path");
  document.getElementById("cbmExcelPath").value = s.cbmExcelPath || "";
}
async function saveCBMExcelPath() {
  const cbmExcelPath = document.getElementById("cbmExcelPath").value;
  await api("/api/cbm-excel-path", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ cbmExcelPath }) });
  alert("Đã lưu.");
}

// ---- Thư mục file RSM Night Shift Report (PDF) ----
async function loadRSMPdfFolder() {
  const s = await api("/api/rsm-pdf-folder");
  document.getElementById("rsmPdfFolder").value = s.rsmPdfFolder || "";
}
async function saveRSMPdfFolder() {
  const rsmPdfFolder = document.getElementById("rsmPdfFolder").value;
  await api("/api/rsm-pdf-folder", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ rsmPdfFolder }) });
  alert("Đã lưu.");
}

// ---- Giờ tự động gửi báo cáo hàng ngày ----
async function loadReportSchedule() {
  const s = await api("/api/report-schedule");
  const hh = String(s.reportHour).padStart(2, "0");
  const mm = String(s.reportMinute).padStart(2, "0");
  document.getElementById("reportScheduleTime").value = `${hh}:${mm}`;
}
async function saveReportSchedule() {
  const val = document.getElementById("reportScheduleTime").value;
  if (!val) { alert("Chọn giờ trước đã."); return; }
  const [hh, mm] = val.split(":").map(Number);
  await api("/api/report-schedule", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ reportHour: hh, reportMinute: mm }) });
  alert("Đã lưu. Có tác dụng trong vòng 1 phút.");
}

// ---- Hạn Kiểm tra / Phê duyệt báo cáo ----
async function loadApprovalSchedule() {
  const s = await api("/api/approval-schedule");
  document.getElementById("kiemTraDeadline").value = `${String(s.kiemTraHour).padStart(2, "0")}:${String(s.kiemTraMinute).padStart(2, "0")}`;
  document.getElementById("pheDuyetDeadline").value = `${String(s.pheDuyetHour).padStart(2, "0")}:${String(s.pheDuyetMinute).padStart(2, "0")}`;
}
async function saveApprovalSchedule() {
  const kt = document.getElementById("kiemTraDeadline").value;
  const pd = document.getElementById("pheDuyetDeadline").value;
  if (!kt || !pd) { alert("Chọn đủ 2 giờ trước đã."); return; }
  const [kh, km] = kt.split(":").map(Number);
  const [ph, pm] = pd.split(":").map(Number);
  await api("/api/approval-schedule", {
    method: "POST", headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ kiemTraHour: kh, kiemTraMinute: km, pheDuyetHour: ph, pheDuyetMinute: pm })
  });
  alert("Đã lưu.");
}

// ---- Ngày ngoại lệ chạy báo cáo vào Thứ 7/CN ----
async function loadScheduleOverrides() {
  const rows = (await api("/api/schedule-overrides")) || [];
  const t = document.getElementById("table-overrides");
  t.innerHTML = "<tr><th>Ngày</th><th>Người thêm</th><th></th></tr>" +
    rows.map(r => `<tr>
      <td>${esc(r.overrideDate)}</td><td>${esc(r.createdBy)}</td>
      <td><button class="btn danger" onclick="deleteScheduleOverride(${r.id})">Xóa</button></td>
    </tr>`).join("");
}
async function addScheduleOverride() {
  const date = document.getElementById("overrideDate").value;
  if (!date) { alert("Chọn ngày trước đã."); return; }
  await api("/api/schedule-overrides", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ date }) });
  document.getElementById("overrideDate").value = "";
  loadScheduleOverrides();
}
async function deleteScheduleOverride(id) {
  if (!confirm("Xóa ngoại lệ này?")) return;
  await api(`/api/schedule-overrides/${id}`, { method: "DELETE" });
  loadScheduleOverrides();
}

// ---- Số lũy kế tháng ban đầu (KPI) ----
async function loadKPIBaseline() {
  const rows = (await api("/api/kpi-baseline")) || [];
  const t = document.getElementById("table-kpi-baseline");
  t.innerHTML = `<tr><th>Chỉ tiêu</th><th>Tháng</th><th>Số lũy kế có sẵn</th><th></th></tr>` +
    rows.map(r => `<tr data-chitieu="${esc(r.chiTieu)}">
      <td>${esc(r.chiTieu)}</td><td>${esc(r.yearMonth)}</td>
      <td><input class="kb-value" type="number" step="any" value="${r.baselineValue}"></td>
      <td><button class="btn" style="margin-top:0" onclick="saveKPIBaseline(this)">Lưu</button></td>
    </tr>`).join("");
}
async function saveKPIBaseline(btn) {
  const tr = btn.closest("tr");
  const chiTieu = tr.dataset.chitieu;
  const baselineValue = Number(tr.querySelector(".kb-value").value) || 0;
  await api("/api/kpi-baseline", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ chiTieu, baselineValue }) });
  alert("Đã lưu.");
}
function reportTestDateQuery() {
  const date = document.getElementById("thongke-date").value;
  return date ? "?date=" + encodeURIComponent(date) : "";
}
async function runReportNow() {
  document.getElementById("runResult").textContent = "Đang chạy...";
  try {
    const path = await api("/api/report/run-now" + reportTestDateQuery(), { method: "POST" });
    document.getElementById("runResult").textContent = "Xong: " + path;
    loadThongKe();
  } catch (e) {
    document.getElementById("runResult").textContent = "Lỗi: " + e.message;
  }
}
async function sendTestEmail() {
  document.getElementById("runResult").textContent = "Đang sinh báo cáo và gửi email...";
  try {
    const result = await api("/api/report/send-test-email" + reportTestDateQuery(), { method: "POST" });
    document.getElementById("runResult").textContent = result;
    loadThongKe();
  } catch (e) {
    document.getElementById("runResult").textContent = "Lỗi: " + e.message;
  }
}

// Gửi lại email báo cáo THẬT (EMAIL_FLOW_URL — tới toàn bộ danh sách nhận
// của Flow) cho ngày đang chọn, khi lần gửi tự động 9:00 bị lỗi. Ô "Chọn
// ngày" là ngày sinh báo cáo; ngày in trên báo cáo là ngày trước đó.
async function resendReportEmail() {
  const date = document.getElementById("thongke-date").value;
  if (!date) { alert("Chọn ngày trước."); return; }
  const d = new Date(date + "T00:00:00"); d.setDate(d.getDate() - 1);
  const printed = d.toLocaleDateString("vi-VN", { day: "2-digit", month: "2-digit", year: "numeric" });
  if (!confirm(`Gửi lại email báo cáo ngày ${printed} tới TẤT CẢ người nhận thật?

Chỉ dùng khi email lúc 9:00 không gửi được.`)) return;
  document.getElementById("runResult").textContent = "Đang sinh báo cáo và gửi lại email...";
  try {
    document.getElementById("runResult").textContent = await api("/api/report/resend-email" + reportTestDateQuery(), { method: "POST" });
  } catch (e) {
    document.getElementById("runResult").textContent = "Lỗi: " + e.message;
  }
  const box = document.getElementById("email-log");
  if (!box.hidden) loadEmailLog();
}
async function toggleEmailLog() {
  const box = document.getElementById("email-log");
  box.hidden = !box.hidden;
  if (!box.hidden) loadEmailLog();
}
async function loadEmailLog() {
  const box = document.getElementById("email-log");
  try {
    const rows = (await api("/api/report/email-log")) || [];
    const label = { schedule: "Tự động", resend: "Gửi lại", congviec: "Báo cáo công việc riêng" };
    box.innerHTML = rows.length === 0
      ? '<span style="color:#888">Chưa có lần gửi email nào được ghi lại.</span>'
      : `<table><tr><th>Thời gian gửi</th><th>Báo cáo ngày</th><th>Cách gửi</th><th>Gửi tới</th><th>Kết quả</th><th>Lỗi</th></tr>` +
        rows.map(r => `<tr><td>${esc(r.sentAt)}</td><td>${fmtDMY(r.reportDate)}</td><td>${esc(label[r.trigger] || r.trigger)}</td><td>${esc(r.target || "")}</td>
          <td style="color:${r.status === "OK" ? "#1e8449" : "#c0392b"}">${r.status === "OK" ? "Đã gửi" : esc(r.status)}</td><td>${esc(r.error)}</td></tr>`).join("") +
        `</table>`;
  } catch (e) {
    box.textContent = "Lỗi: " + e.message;
  }
}

async function delRow(kind, id) {
  if (!confirm("Xóa dòng này?")) return;
  try {
    await api(`/api/${kind}/${id}`, { method: "DELETE" });
  } catch (e) {
    alert("Không xóa được: " + e.message);
    return;
  }
  if (kind === "suco") { loadSuCo(); refreshKPIAutoCells(); }
  if (kind === "giamsat") loadGiamSat();
  if (kind === "congviec") loadCongViec();
  if (kind === "reliability") loadRSMReview();
}

// Văn bản nhiều dòng (vd việc con "P-1519B:\n1. ...") hiển thị đúng xuống dòng.
function multiline(s) { return esc(s).replace(/\n/g, "<br>"); }
function esc(s) {
  if (s == null) return "";
  return String(s).replace(/[&<>"']/g, c => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
}

bootAuth();

// Lưới an toàn chung: mọi lỗi API không được bắt riêng (VD: submit form bị
// chặn do không phải chính chủ tạo dòng) vẫn hiện được thông báo cho người
// dùng thay vì im lặng thất bại.
window.addEventListener("unhandledrejection", e => {
  alert("Lỗi: " + (e.reason && e.reason.message ? e.reason.message : e.reason));
});
