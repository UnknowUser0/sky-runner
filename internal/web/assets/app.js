// JavaScript konsol: tombol salin, modal pembaruan, dan submit otomatis filter.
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
