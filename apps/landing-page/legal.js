// The privacy and support pages hold both languages in the page (data-lang="mn" / "en") and show one. Same rules as
// the landing page: Mongolian by default, ?lang=en or the EN/MN button, the choice remembered on this browser.
const titles = { mn: document.title, en: document.documentElement.dataset.titleEn || document.title };

function setLang(lang) {
  document.querySelectorAll('[data-lang]').forEach((el) => (el.hidden = el.dataset.lang !== lang));
  document.documentElement.lang = lang;
  document.title = titles[lang];
  const btn = document.getElementById('lang');
  btn.textContent = lang === 'en' ? 'MN' : 'EN';
  btn.setAttribute('aria-label', lang === 'en' ? 'Монгол хэл рүү шилжих' : 'Switch to English');
  try { localStorage.setItem('eduline.lang', lang); } catch { /* private mode */ }
}

const asked = new URLSearchParams(location.search).get('lang');
let saved = null;
try { saved = localStorage.getItem('eduline.lang'); } catch { /* private mode */ }
setLang(asked === 'en' || asked === 'mn' ? asked : saved === 'en' ? 'en' : 'mn');
document.getElementById('lang').addEventListener('click', () => setLang(document.documentElement.lang === 'en' ? 'mn' : 'en'));
document.getElementById('year').textContent = new Date().getFullYear();
