// JavaScript konsol: tombol salin, modal pembaruan, modal tambah host, refresh
// otomatis, dan submit otomatis filter.
// Halaman tetap bisa dipakai tanpa JavaScript.
// Widget pembaruan membuka modal; tanpa JavaScript tautannya ke halaman /updates.
document.addEventListener("click", (e) => {
  const a = e.target.closest("[data-dialog]");
  const d = a && document.getElementById(a.dataset.dialog);
  if (d && d.showModal) {
    e.preventDefault();
    d.showModal();
  }
});
document.addEventListener("click", (e) => {
  const b = e.target.closest("[data-copy]");
  if (!b) return;
  const el = document.getElementById(b.dataset.copy);
  navigator.clipboard.writeText(el.textContent.trim()).then(() => {
    const t = b.textContent;
    b.textContent = "Tersalin";
    setTimeout(() => { b.textContent = t; }, 1500);
  });
});
document.addEventListener("change", (e) => {
  if (e.target.matches("[data-autosubmit]")) e.target.form.submit();
});
const next = document.getElementById("next");
if (next && !next.value && location.search) {
  next.value = new URLSearchParams(location.search).get("next") || "";
}

// Refresh berkala (halaman ringkasan, host), ditunda selama modal terbuka supaya
// token di modal tambah host tidak hilang. Tanpa JavaScript: <noscript> meta refresh.
const refresh = document.querySelector('meta[name="sky-refresh"]');
if (refresh) {
  setInterval(() => {
    if (!document.querySelector("dialog[open]")) location.reload();
  }, Number(refresh.content) * 1000);
}

// Modal tambah host: buat join token, tampilkan perintah sekali jalan, lalu
// tanyakan status token tiap 3 detik sampai agent online.
document.addEventListener("submit", async (e) => {
  const form = e.target.closest("form[data-join]");
  const d = form && document.getElementById(form.dataset.join);
  if (!d || !d.showModal) return;
  e.preventDefault();
  const cmd = document.getElementById("join-cmd");
  const status = document.getElementById("join-status");
  const steps = document.querySelectorAll("#join-steps li");
  const show = (state, text, tone) => {
    const order = ["waiting", "registered", "online"];
    const at = order.indexOf(state);
    steps.forEach((li, i) => {
      li.classList.toggle("done", at > i || state === "online");
      li.classList.toggle("active", at === i && state !== "online");
    });
    status.textContent = text;
    status.className = "small " + (tone || "muted");
  };
  cmd.textContent = "Membuat token…";
  show("", "");
  d.showModal();
  let res;
  try {
    res = await fetch(form.action, { method: "POST", headers: { Accept: "application/json" }, credentials: "same-origin" });
  } catch (err) {
    cmd.textContent = "Gagal menghubungi control plane.";
    return;
  }
  if (!res.ok) {
    cmd.textContent = res.status === 401 ? "Sesi berakhir. Muat ulang halaman lalu masuk lagi." : "Gagal membuat token (" + res.status + ").";
    return;
  }
  const j = await res.json();
  cmd.textContent = j.command;
  show("waiting", "Menunggu mesin agent menjalankan perintah…");
  const until = Date.now() + j.expires_in * 1000 + 10 * 60 * 1000;
  let timer;
  const stop = () => clearTimeout(timer);
  d.addEventListener("close", () => { stop(); location.reload(); }, { once: true });
  const poll = async () => {
    if (!d.open) return;
    try {
      const r = await fetch("/join-status/" + j.id, { headers: { Accept: "application/json" }, credentials: "same-origin" });
      if (r.ok) {
        const s = await r.json();
        const name = s.host_name || "Host";
        if (s.state === "online") return show("online", name + " online dan siap mengambil job.", "ok-text");
        if (s.state === "expired") return show("", "Token kedaluwarsa sebelum dipakai. Tutup modal lalu buat token baru.", "warn-text");
        if (s.state === "revoked") return show("", name + " sudah dicabut.", "warn-text");
        if (s.state === "registered") show("registered", name + " terdaftar. Agent sedang menyiapkan base image VM…");
      } else if (r.status === 401) {
        return show("", "Sesi berakhir. Muat ulang halaman lalu masuk lagi.", "warn-text");
      }
    } catch (err) { /* jaringan putus sesaat: coba lagi */ }
    if (Date.now() < until) timer = setTimeout(poll, 3000);
    else show("", "Berhenti memeriksa. Lihat daftar host setelah modal ditutup.", "warn-text");
  };
  timer = setTimeout(poll, 3000);
});
