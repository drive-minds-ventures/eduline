// Mongolian by default (the page is written in it), English on request: the EN/MN button, or ?lang=en in a link.
// The choice is remembered on this browser.
const en = {
  'nav.paths': 'Paths',
  'nav.features': 'Features',
  'nav.steps': 'How it works',
  'nav.parents': 'For parents',
  'hero.tag': 'For Mongolian students heading to Korea',
  'hero.title': 'Study in Korea, one step at a time',
  'hero.lead': 'Training center, language preparation or degree program: what matters to you, and your next step, always in one place.',
  'store.soon': 'Coming soon',
  'hero.note': 'The app is launching soon. Until then, talk to an Eduline advisor directly.',
  'paths.eyebrow': 'Your path',
  'paths.title': 'The app adapts to where you are on your journey',
  'paths.academy.t': 'Training center',
  'paths.academy.d': 'Start Korean in Ulaanbaatar, pick your program and prepare for TOPIK.',
  'paths.language.t': 'Language preparation',
  'paths.language.d': 'University language centres in Seoul, Busan, Daejeon and more, with a D-4 visa.',
  'paths.higher.t': 'Degree program',
  'paths.higher.d': "Bachelor's, master's and doctoral programs, scholarships, deadlines and the D-2 visa.",
  'features.eyebrow': 'Features',
  'features.title': 'Everything you need to study in Korea, in one app',
  'f1.tag': 'Universities',
  'f1.t': "Korea's universities in one place",
  'f1.d': "Search by school, city or major, and filter by bachelor's, master's or college. Find schools open for applications, admitting without TOPIK, or offering scholarships in one tap.",
  'f1.l1': 'Sorted by application deadline',
  'f1.l2': 'Save the schools you like',
  'f1.alt': 'University list',
  'f2.tag': 'Details',
  'f2.t': 'Tuition, scholarships and deadlines, made clear',
  'f2.d': "See each school's tuition per semester, language requirement, top scholarship, application fee and how many days are left until the next deadline. Then choose your program from the list.",
  'f2.alt': 'University details',
  'f3.tag': 'Your journey',
  'f3.t': 'Your next step is always in view',
  'f3.d': "Follow your progress from sign-up to contract, step by step, and always know what to do next. Who your advisor is and when things last changed: all on the home screen.",
  'f3.alt': 'Home screen',
  'j.1': 'Sign-up',
  'j.2': 'School',
  'j.3': 'Details',
  'j.4': 'Visa',
  'j.5': 'Contract',
  'f4.tag': 'Language schools',
  'f4.t': 'Compare language centres city by city',
  'f4.d': 'Seoul, Busan, Daejeon, Incheon, Daegu… Filter for dormitories, instalment plans and open spring intakes, and choose in one tap.',
  'f4.alt': 'Language schools',
  'f5.tag': 'Partner services',
  'f5.t': 'Be ready before you land in Korea',
  'f5.d': 'You need a Korean number for the bank, school and ARC registration. New SIM, phone rental or instalments: partner services straight from the app.',
  'f5.alt': 'Phone and number',
  'more.eyebrow': 'And',
  'more.title': 'Your advisor is always by your side',
  'm1.t': 'Chat with your advisor',
  'm1.d': "Write to your advisor directly. You're notified when a new message arrives.",
  'm2.t': 'Notifications',
  'm2.d': 'Admissions, deadlines and announcements arrive right on your phone.',
  'm3.t': 'Documents',
  'm3.d': "See what's needed and what's missing, and send it from the app.",
  'm4.t': 'Courses and news',
  'm4.d': 'Language courses, life in Korea and visa information, all together.',
  'steps.eyebrow': 'How it works',
  'steps.title': 'Five steps to Korea',
  's1.t': 'Sign up',
  's1.d': 'Create your account and choose your path.',
  's2.t': 'Choose a school',
  's2.d': 'Compare schools and programs, and talk it over with your advisor.',
  's3.t': 'Fill in your details',
  's3.d': 'Add your documents and your guarantor.',
  's4.t': 'Visa',
  's4.d': 'Prepare your visa documents ahead of the deadline.',
  's5.t': 'Contract',
  's5.d': "Confirm your contract, and you're off to Korea.",
  'parents.eyebrow': 'For parents',
  'parents.title': "Follow your child's progress together",
  'parents.d': "Parents and guardians sign in with their own account and see where their child's journey stands. You confirm the contract together, and the advisor stays in touch with you.",
  'cta.title': 'Coming soon to the App Store and Google Play',
  'cta.d': 'This page will tell you as soon as the Eduline app is out.',
  'foot.privacy': 'Privacy policy',
  'foot.terms': 'Terms of service',
  'foot.support': 'Support',
};

const titles = { mn: document.title, en: 'Eduline — Study in Korea, one step at a time' };
const mn = {};
document.querySelectorAll('[data-i18n]').forEach((el) => (mn[el.dataset.i18n] = el.textContent));
document.querySelectorAll('[data-i18n-alt]').forEach((el) => (mn[el.dataset.i18nAlt] = el.alt));

function setLang(lang) {
  const dict = lang === 'en' ? en : mn;
  document.querySelectorAll('[data-i18n]').forEach((el) => {
    const t = dict[el.dataset.i18n];
    if (t) el.textContent = t;
  });
  document.querySelectorAll('[data-i18n-alt]').forEach((el) => {
    const t = dict[el.dataset.i18nAlt];
    if (t) el.alt = t;
  });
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
const start = asked === 'en' || asked === 'mn' ? asked : saved === 'en' ? 'en' : 'mn';
if (start === 'en') setLang('en');
document.getElementById('lang').addEventListener('click', () => setLang(document.documentElement.lang === 'en' ? 'mn' : 'en'));

// Nav border once the page scrolls; sections fade in as they come into view.
const nav = document.querySelector('.nav');
addEventListener('scroll', () => nav.classList.toggle('scrolled', scrollY > 8), { passive: true });

const io = new IntersectionObserver((entries) => {
  entries.forEach((e) => {
    if (e.isIntersecting) {
      e.target.classList.add('in');
      io.unobserve(e.target);
    }
  });
}, { threshold: 0.12 });
document.querySelectorAll('.path, .feature, .tile, .steps li, .parents, .cta-row').forEach((el) => {
  el.classList.add('reveal');
  io.observe(el);
});

document.getElementById('year').textContent = new Date().getFullYear();
