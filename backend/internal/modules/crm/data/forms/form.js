"use strict";var __name=function(f){return f;};(function clientMain(createEngine) {
  const E = createEngine();
  const schema = JSON.parse(document.getElementById('schema').textContent);
  const boot = JSON.parse(document.getElementById('boot').textContent);
  const app = document.getElementById('app');
  const steps = schema.steps;
  const REVIEW = steps.length;
  const DRAFT_KEY = `eduline-form:${schema.slug}${boot.draftKey ? `:${boot.draftKey}` : ''}`;
  const startedAt = Date.now();
  const MONTHS = ['1-р сар', '2-р сар', '3-р сар', '4-р сар', '5-р сар', '6-р сар', '7-р сар', '8-р сар', '9-р сар', '10-р сар', '11-р сар', '12-р сар'];
  const COUNTRIES = [
    { cc: '976', label: '🇲🇳 +976' },
    { cc: '82', label: '🇰🇷 +82' },
    { cc: 'other', label: 'Бусад' },
  ];
  const EMAIL_FIX = { 'gmial.com': 'gmail.com', 'gmal.com': 'gmail.com', 'gmail.co': 'gmail.com', 'gamil.com': 'gmail.com', 'gmail.con': 'gmail.com', 'yaho.com': 'yahoo.com', 'hotmial.com': 'hotmail.com', 'outlok.com': 'outlook.com', 'naver.con': 'naver.com', 'icloud.co': 'icloud.com' };

  let current = 0;
  let errors = {};
  let submitting = false;
  let turnstileToken = '';
  let draftRestored = false;
  const dateParts = {};

  let answers = {};
  try {
    const saved = JSON.parse(localStorage.getItem(DRAFT_KEY) || 'null');
    if (saved && typeof saved === 'object' && saved.answers) {
      answers = saved.answers;
      current = Math.min(Number(saved.step) || 0, REVIEW);
      draftRestored = Object.keys(answers).length > 0;
    }
  } catch (_) { /* storage unavailable: start fresh */ }
  for (const [k, v] of Object.entries(boot.prefill || {})) {
    if (answers[k] === undefined || answers[k] === '' || (k === 'phone' && !(answers[k] && answers[k].number))) answers[k] = v;
  }

  const questions = steps.flatMap((s, i) => s.questions.map((q) => ({ q, stepIndex: i })));
  const byId = Object.fromEntries(questions.map((x) => [x.q.id, x.q]));

  function save() {
    try {
      localStorage.setItem(DRAFT_KEY, JSON.stringify({ answers, step: current }));
    } catch (_) { /* ignore */ }
  }

  function clearDraft() {
    try {
      localStorage.removeItem(DRAFT_KEY);
    } catch (_) { /* ignore */ }
  }

  // Small DOM helper: h('div', { class: 'x', onclick: fn }, child, 'text')
  function h(tag, attrs, ...kids) {
    const n = document.createElement(tag);
    for (const [k, v] of Object.entries(attrs || {})) {
      if (v === undefined || v === null || v === false) continue;
      if (k.startsWith('on')) n.addEventListener(k.slice(2), v);
      else if (k === 'class') n.className = v;
      else if (k === 'text') n.textContent = v;
      else n.setAttribute(k, v === true ? '' : v);
    }
    for (const kid of kids.flat()) if (kid !== null && kid !== undefined && kid !== false) n.append(kid);
    return n;
  }

  function setAnswer(id, value, opts) {
    answers[id] = value;
    if (errors[id]) {
      delete errors[id];
      showError(id);
    }
    // Phone country follows "where do you live" while the number is still empty
    for (const { q } of questions) {
      if (q.type === 'phone' && q.ccFrom && q.ccFrom.q === id) {
        const cur = answers[q.id] || {};
        if (!cur.number && q.ccFrom.map[value]) {
          answers[q.id] = { cc: q.ccFrom.map[value], number: '' };
          const sel = document.getElementById(`cc-${q.id}`);
          if (sel) sel.value = q.ccFrom.map[value];
        }
      }
    }
    save();
    if (!opts || !opts.noRefresh) refresh();
  }

  function showError(id) {
    const box = document.getElementById(`err-${id}`);
    const wrap = document.querySelector(`[data-q="${id}"]`);
    if (!box || !wrap) return;
    box.textContent = errors[id] || '';
    box.hidden = !errors[id];
    wrap.classList.toggle('has-error', Boolean(errors[id]));
    wrap.querySelectorAll('input, select, textarea').forEach((el) => {
      if (errors[id]) el.setAttribute('aria-invalid', 'true');
      else el.removeAttribute('aria-invalid');
    });
  }

  // Show/hide questions and options to match the current answers
  function refresh() {
    const clean = E.evaluate(schema, answers).answers;
    const ctx = { ...answers, ...clean };
    document.querySelectorAll('[data-q]').forEach((wrap) => {
      const q = byId[wrap.dataset.q];
      const visible = E.condMet(q.showIf, clean);
      wrap.hidden = !visible;
      wrap.querySelectorAll('[data-opt]').forEach((o) => {
        const opt = q.options.find((x) => String(x.value) === o.dataset.opt);
        o.hidden = !E.condMet(opt && opt.showIf, ctx);
        if (o.tagName === 'OPTION') o.disabled = o.hidden;
      });
    });
  }

  function fieldIds(q) {
    return { input: `q-${q.id}`, hint: q.hint ? `hint-${q.id}` : null, err: `err-${q.id}` };
  }

  function describedBy(q) {
    const ids = fieldIds(q);
    return [ids.hint, ids.err].filter(Boolean).join(' ');
  }

  function wrapField(q, control, { legend } = {}) {
    const ids = fieldIds(q);
    const label = legend
      ? h('legend', { class: 'label' }, q.label, q.required ? null : h('span', { class: 'opt-tag', text: 'заавал биш' }))
      : h('label', { class: 'label', for: ids.input }, q.label, q.required ? null : h('span', { class: 'opt-tag', text: 'заавал биш' }));
    const hint = q.hint ? h('p', { class: 'hint', id: ids.hint, text: q.hint }) : null;
    const err = h('p', { class: 'err', id: ids.err, role: 'alert', hidden: true });
    const box = h(legend ? 'fieldset' : 'div', { class: 'field', 'data-q': q.id }, label, hint, control, err);
    return box;
  }

  function renderText(q) {
    const types = { email: 'email', number: 'text', name: 'text', text: 'text', datalist: 'text' };
    const attrs = {
      id: `q-${q.id}`,
      class: 'input',
      type: types[q.type] || 'text',
      value: answers[q.id] ?? '',
      autocomplete: q.autocomplete || 'off',
      inputmode: q.type === 'email' ? 'email' : q.type === 'number' ? (q.integer ? 'numeric' : 'decimal') : null,
      maxlength: q.maxLength || (q.type === 'name' ? 60 : 200),
      'aria-describedby': describedBy(q),
      spellcheck: q.type === 'email' ? 'false' : null,
      autocapitalize: q.type === 'email' ? 'off' : q.type === 'name' ? 'words' : null,
      list: q.type === 'datalist' ? `dl-${q.id}` : null,
    };
    const input = h('input', {
      ...attrs,
      oninput: (e) => setAnswer(q.id, e.target.value, { noRefresh: true }),
      onblur: (e) => {
        if (q.type === 'email') suggestEmail(q, e.target.value);
        validateOne(q);
      },
    });
    const parts = [input];
    if (q.type === 'datalist') {
      parts.push(h('datalist', { id: `dl-${q.id}` }, (q.suggestions || []).map((s) => h('option', { value: s }))));
    }
    if (q.type === 'email') parts.push(h('p', { class: 'suggest', id: `sug-${q.id}`, hidden: true }));
    return wrapField(q, h('div', {}, parts));
  }

  function suggestEmail(q, value) {
    const box = document.getElementById(`sug-${q.id}`);
    if (!box) return;
    const m = /^([^@\s]+)@([^@\s]+)$/.exec(String(value).trim().toLowerCase());
    const fix = m && EMAIL_FIX[m[2]];
    box.replaceChildren();
    box.hidden = !fix;
    if (fix) {
      const fixed = `${m[1]}@${fix}`;
      box.append('Та ', h('button', {
        type: 'button',
        class: 'link',
        text: fixed,
        onclick: () => {
          document.getElementById(`q-${q.id}`).value = fixed;
          setAnswer(q.id, fixed);
          box.hidden = true;
          validateOne(q);
        },
      }), ' гэж бичих гэсэн үү?');
    }
  }

  function renderSelect(q) {
    const sel = h('select', {
      id: `q-${q.id}`,
      class: 'input',
      'aria-describedby': describedBy(q),
      onchange: (e) => {
        setAnswer(q.id, e.target.value);
        validateOne(q);
      },
    },
    h('option', { value: '', text: 'Сонгох…' }),
    q.options.map((o) => h('option', { value: o.value, 'data-opt': String(o.value), text: o.label, selected: String(answers[q.id]) === String(o.value) })));
    return wrapField(q, sel);
  }

  function renderChoice(q, multi) {
    const name = `q-${q.id}`;
    const list = h('div', { class: `opts${q.layout === 'row' ? ' row' : ''}`, role: multi ? 'group' : 'radiogroup', 'aria-describedby': describedBy(q) },
      q.options.map((o) => {
        const val = String(o.value);
        const checked = multi ? (answers[q.id] || []).map(String).includes(val) : String(answers[q.id]) === val;
        const input = h('input', {
          type: multi ? 'checkbox' : 'radio',
          name,
          value: val,
          checked,
          onchange: (e) => {
            if (!multi) return setAnswer(q.id, val);
            let cur = (answers[q.id] || []).map(String);
            if (e.target.checked) {
              cur = o.exclusive ? [val] : cur.filter((v) => !(q.options.find((x) => String(x.value) === v) || {}).exclusive).concat(val);
            } else cur = cur.filter((v) => v !== val);
            list.querySelectorAll('input').forEach((i) => { i.checked = cur.includes(i.value); });
            setAnswer(q.id, cur);
          },
        });
        return h('label', { class: `opt${o.exclusive ? ' exclusive' : ''}`, 'data-opt': val }, input, h('span', { class: 'opt-box' }), h('span', { class: 'opt-text', text: o.label }));
      }));
    return wrapField(q, list, { legend: true });
  }

  function renderDate(q) {
    const now = new Date().getFullYear();
    const maxY = q.birthdate ? now - (q.minAge || 14) : now + 5;
    const minY = q.birthdate ? now - (q.maxAge || 60) : now - 80;
    const cur = /^(\d{4})-(\d{2})-(\d{2})$/.exec(answers[q.id] || '');
    const parts = dateParts[q.id] || (dateParts[q.id] = cur ? { y: cur[1], m: String(Number(cur[2])), d: String(Number(cur[3])) } : { y: '', m: '', d: '' });
    const update = () => {
      const { y, m, d } = parts;
      setAnswer(q.id, y && m && d ? `${y}-${String(m).padStart(2, '0')}-${String(d).padStart(2, '0')}` : '', { noRefresh: true });
      if (y && m && d) validateOne(q);
    };
    const mk = (key, label, opts) => h('label', { class: 'date-part' },
      h('span', { class: 'sr', text: label }),
      h('select', {
        class: 'input',
        id: key === 'y' ? `q-${q.id}` : `q-${q.id}-${key}`,
        'aria-describedby': describedBy(q),
        onchange: (e) => { parts[key] = e.target.value; update(); },
      }, h('option', { value: '', text: label }), opts.map(([v, t]) => h('option', { value: v, text: t, selected: String(parts[key]) === String(v) }))));
    const years = [];
    for (let y = maxY; y >= minY; y--) years.push([String(y), String(y)]);
    const row = h('div', { class: 'date-row' },
      mk('y', 'Он', years),
      mk('m', 'Сар', MONTHS.map((t, i) => [String(i + 1), t])),
      mk('d', 'Өдөр', Array.from({ length: 31 }, (_, i) => [String(i + 1), String(i + 1)])));
    return wrapField(q, row, { legend: true });
  }

  function renderPhone(q) {
    const val = answers[q.id] && typeof answers[q.id] === 'object' ? answers[q.id] : { cc: q.defaultCc || '976', number: '' };
    if (!val.cc) val.cc = q.defaultCc || '976';
    answers[q.id] = val;
    const placeholder = { 976: '9911 2233', 82: '010-1234-5678', other: '+1 202 555 0123' };
    const input = h('input', {
      id: `q-${q.id}`,
      class: 'input',
      type: 'tel',
      inputmode: 'tel',
      autocomplete: 'tel-national',
      value: val.number || '',
      placeholder: placeholder[val.cc] || '',
      maxlength: 20,
      'aria-describedby': describedBy(q),
      oninput: (e) => setAnswer(q.id, { cc: answers[q.id].cc, number: e.target.value }, { noRefresh: true }),
      onblur: () => validateOne(q),
    });
    const cc = h('select', {
      id: `cc-${q.id}`,
      class: 'input cc',
      'aria-label': 'Улсын код',
      onchange: (e) => {
        setAnswer(q.id, { cc: e.target.value, number: answers[q.id].number || '' }, { noRefresh: true });
        input.placeholder = placeholder[e.target.value] || '';
        if (answers[q.id].number) validateOne(q);
      },
    }, COUNTRIES.map((c) => h('option', { value: c.cc, text: c.label, selected: c.cc === val.cc })));
    return wrapField(q, h('div', { class: 'phone-row' }, cc, input));
  }

  function renderConsent(q) {
    const input = h('input', {
      id: `q-${q.id}`,
      type: 'checkbox',
      checked: answers[q.id] === true,
      'aria-describedby': describedBy(q),
      onchange: (e) => setAnswer(q.id, e.target.checked, { noRefresh: true }),
    });
    const link = q.link ? h('a', { href: q.link.href, target: '_blank', rel: 'noopener', text: q.link.text }) : null;
    const box = h('div', { class: 'field consent', 'data-q': q.id },
      h('label', { class: 'consent-row' }, input, h('span', { class: 'opt-box' }), h('span', {}, q.label, link ? ' ' : '', link)),
      h('p', { class: 'err', id: `err-${q.id}`, role: 'alert', hidden: true }));
    return box;
  }

  function renderNote(q) {
    const link = q.link ? h('a', { class: 'note-link', href: q.link.href, text: `${q.link.text} →` }) : null;
    return h('div', { class: `note${q.tone === 'warning' ? ' note-warning' : ''}`, 'data-q': q.id, role: 'note' }, h('p', { text: q.text }), link);
  }

  function renderQuestion(q) {
    switch (q.type) {
      case 'choice': return renderChoice(q, false);
      case 'multi': return renderChoice(q, true);
      case 'select': return renderSelect(q);
      case 'date': return renderDate(q);
      case 'phone': return renderPhone(q);
      case 'consent': return renderConsent(q);
      case 'note': return renderNote(q);
      default: return renderText(q);
    }
  }

  function validateOne(q) {
    const r = E.evaluate(schema, answers);
    errors[q.id] = r.errors[q.id];
    if (!errors[q.id]) delete errors[q.id];
    showError(q.id);
  }

  function progress() {
    const total = REVIEW + 1;
    const pct = Math.round(((current + 1) / total) * 100);
    const title = current === REVIEW ? 'Шалгаад илгээх' : steps[current].title;
    const bar = h('div', { class: 'bar-fill' });
    bar.style.width = `${pct}%`;
    return h('div', { class: 'progress' },
      h('div', { class: 'progress-text' }, h('span', { class: 'step-no', text: `Алхам ${current + 1}/${total}` }), h('span', { class: 'step-title', text: title })),
      h('div', { class: 'bar', role: 'progressbar', 'aria-valuemin': '0', 'aria-valuemax': '100', 'aria-valuenow': String(pct) }, bar));
  }

  function draftNotice() {
    if (!draftRestored || boot.token) return null;
    return h('div', { class: 'draft' },
      h('span', { text: 'Өмнө бөглөсөн хариултыг сэргээлээ.' }),
      h('button', {
        type: 'button',
        class: 'link',
        text: 'Шинээр эхлэх',
        onclick: () => {
          clearDraft();
          answers = {};
          for (const k of Object.keys(dateParts)) delete dateParts[k];
          Object.assign(answers, boot.prefill || {});
          draftRestored = false;
          current = 0;
          render();
        },
      }));
  }

  function goto(i) {
    current = i;
    save();
    render();
    window.scrollTo({ top: 0, behavior: 'smooth' });
    const head = app.querySelector('h2');
    if (head) head.focus({ preventScroll: true });
  }

  function next() {
    const r = E.evaluate(schema, answers);
    const ids = steps[current].questions.filter((q) => q.type !== 'consent').map((q) => q.id);
    errors = {};
    for (const id of ids) if (r.errors[id]) errors[id] = r.errors[id];
    ids.forEach(showError);
    const first = ids.find((id) => errors[id]);
    if (first) {
      const wrap = document.querySelector(`[data-q="${first}"]`);
      wrap.scrollIntoView({ behavior: 'smooth', block: 'center' });
      const focusable = wrap.querySelector('input, select, textarea');
      if (focusable) focusable.focus({ preventScroll: true });
      return;
    }
    goto(current + 1);
  }

  function renderStep() {
    const s = steps[current];
    const fields = s.questions.filter((q) => q.type !== 'consent').map(renderQuestion);
    const form = h('form', {
      class: 'step',
      novalidate: true,
      onsubmit: (e) => { e.preventDefault(); next(); },
    },
    h('h2', { tabindex: '-1', text: s.title }),
    fields,
    h('div', { class: 'nav' },
      current > 0 ? h('button', { type: 'button', class: 'btn btn-ghost', text: 'Буцах', onclick: () => goto(current - 1) }) : h('span'),
      h('button', { type: 'submit', class: 'btn btn-primary', text: 'Үргэлжлүүлэх' })));
    return form;
  }

  function displayAnswer(q, v) {
    if (q.type === 'phone') return v && v.number ? `${v.cc === 'other' ? '' : `+${v.cc} `}${v.number}` : '';
    return E.displayValue(q, v);
  }

  function renderReview() {
    const clean = E.evaluate(schema, answers).answers;
    const sections = steps.map((s, i) => {
      const rows = s.questions
        .filter((q) => !['note', 'consent'].includes(q.type) && E.condMet(q.showIf, clean) && answers[q.id] !== undefined && answers[q.id] !== '')
        .map((q) => h('div', { class: 'review-row' }, h('dt', { text: q.label }), h('dd', { text: displayAnswer(q, answers[q.id]) || '—' })));
      return h('section', { class: 'review-section' },
        h('div', { class: 'review-head' }, h('h3', { text: s.title }), h('button', { type: 'button', class: 'link', text: 'Засах', onclick: () => goto(i) })),
        h('dl', {}, rows));
    });
    const consents = questions.filter((x) => x.q.type === 'consent').map((x) => renderConsent(x.q));
    const ts = boot.turnstileSiteKey ? h('div', { id: 'turnstile', class: 'turnstile' }) : null;
    const status = h('p', { class: 'submit-status', id: 'submit-status', role: 'status', hidden: true });
    const honeypot = h('div', { class: 'hp', 'aria-hidden': 'true' },
      h('label', {}, 'Website', h('input', { type: 'text', id: 'hp-website', tabindex: '-1', autocomplete: 'off' })));
    const btn = h('button', { type: 'submit', class: 'btn btn-primary', id: 'submit-btn', text: 'Илгээх' });
    const form = h('form', { class: 'step', novalidate: true, onsubmit: (e) => { e.preventDefault(); submit(); } },
      h('h2', { tabindex: '-1', text: 'Шалгаад илгээх' }),
      h('p', { class: 'lead', text: 'Мэдээллээ шалгана уу. Алдаатай бол «Засах» дээр дарна уу.' }),
      sections, consents, honeypot, ts, status,
      h('div', { class: 'nav' }, h('button', { type: 'button', class: 'btn btn-ghost', text: 'Буцах', onclick: () => goto(current - 1) }), btn));
    if (ts) setTimeout(loadTurnstile, 0);
    return form;
  }

  function loadTurnstile() {
    const mount = () => window.turnstile && window.turnstile.render('#turnstile', {
      sitekey: boot.turnstileSiteKey,
      callback: (t) => { turnstileToken = t; },
      'expired-callback': () => { turnstileToken = ''; },
    });
    if (window.turnstile) return mount();
    const s = document.createElement('script');
    s.src = 'https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit';
    s.async = true;
    s.onload = mount;
    document.head.append(s);
  }

  async function submit() {
    if (submitting) return;
    const r = E.evaluate(schema, answers);
    if (!r.ok) {
      errors = r.errors;
      const firstId = Object.keys(r.errors)[0];
      const where = questions.find((x) => x.q.id === firstId);
      if (where && byId[firstId].type !== 'consent') {
        goto(where.stepIndex);
        Object.keys(errors).forEach(showError);
      } else showError(firstId);
      return;
    }
    const status = document.getElementById('submit-status');
    const btn = document.getElementById('submit-btn');
    submitting = true;
    btn.disabled = true;
    btn.textContent = 'Илгээж байна…';
    status.hidden = true;
    try {
      const res = await fetch(boot.submitUrl, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          answers,
          token: boot.token || null,
          consultant: boot.consultant || null,
          hp: (document.getElementById('hp-website') || {}).value || '',
          elapsed: Date.now() - startedAt,
          turnstile: turnstileToken,
        }),
      });
      const data = await res.json().catch(() => ({}));
      if (res.ok && data.ok) {
        clearDraft();
        return renderDone();
      }
      if (data.errors) {
        errors = data.errors;
        const firstId = Object.keys(errors)[0];
        const where = questions.find((x) => x.q.id === firstId);
        if (where) goto(where.stepIndex);
        Object.keys(errors).forEach(showError);
        return;
      }
      throw new Error(data.message || 'Илгээж чадсангүй.');
    } catch (e) {
      status.hidden = false;
      status.textContent = `${e.message || 'Илгээж чадсангүй.'} Интернэт холболтоо шалгаад дахин оролдоно уу. Таны хариулт хадгалагдсан.`;
      if (window.turnstile && boot.turnstileSiteKey) window.turnstile.reset('#turnstile');
    } finally {
      submitting = false;
      const b = document.getElementById('submit-btn');
      if (b) { b.disabled = false; b.textContent = 'Илгээх'; }
    }
  }

  function renderDone() {
    app.replaceChildren(h('div', { class: 'done' },
      h('div', { class: 'done-icon', 'aria-hidden': 'true', text: '✓' }),
      h('h2', { tabindex: '-1', text: 'Баярлалаа! Бүртгэл амжилттай илгээгдлээ.' }),
      h('p', { text: 'Таны зөвлөх тантай удахгүй холбогдоно. Гэрээ болон дараагийн алхмын мэдээллийг и-мэйлээр хүлээн авна.' })));
    window.scrollTo({ top: 0, behavior: 'smooth' });
    app.querySelector('h2').focus({ preventScroll: true });
  }

  function render() {
    app.replaceChildren(...[progress(), draftNotice(), current === REVIEW ? renderReview() : renderStep()].filter(Boolean));
    refresh();
    Object.keys(errors).forEach(showError);
  }

  render();
})(function createEngine() {
  const MSG = {
    required: 'Энэ асуултад хариулна уу.',
    choose: 'Нэг хариулт сонгоно уу.',
    chooseAgain: 'Сонголт өөрчлөгдсөн тул дахин сонгоно уу.',
    tooLong: 'Хэт урт байна.',
    name: 'Латин үсгээр бичнэ үү (кирилл үсэг болохгүй). Жишээ: Batbaatar',
    nameInitial: 'Товчилж болохгүй. Паспорт дээрх бүтэн нэрийг бичнэ үү. Жишээ: «T.» биш «Tumurbaatar».',
    nameDotted: 'Цэг (.) болон товчлол бичихгүй. «T.Batbaatar» биш: овог талбарт «Tumurbaatar», нэр талбарт «Batbaatar».',
    email: 'И-мэйл хаяг буруу байна. Жишээ: bold@gmail.com',
    number: 'Тоо оруулна уу.',
    range: (min, max) => `${min}–${max} хооронд байх ёстой.`,
    date: 'Он, сар, өдрөө бүрэн сонгоно уу.',
    dateInvalid: 'Ийм огноо байхгүй байна.',
    age: (min, max) => `Төрсөн он ${min}–${max} хооронд байх ёстой.`,
    consent: 'Үргэлжлүүлэхийн тулд зөвшөөрнө үү.',
    phoneMn: 'Монгол дугаар 8 оронтой байна. Жишээ: 9911 2233',
    phoneMnLooksKr: 'Энэ Солонгос дугаар шиг байна. Улсын кодоос +82 сонгоно уу.',
    phoneKr: 'Солонгос дугаар 010-1234-5678 хэлбэртэй байна.',
    phoneKrLooksMn: 'Энэ Монгол дугаар шиг байна. Улсын кодоос +976 сонгоно уу.',
    phoneOther: 'Улсын кодтой нь бүтэн бичнэ үү. Жишээ: +1 202 555 0123',
  };

  function asArray(v) {
    if (Array.isArray(v)) return v;
    return v === undefined || v === null || v === '' ? [] : [v];
  }

  // showIf: { q, in: [...] } | { q, notIn: [...] } | { q, filled: true } | { all: [...] } | { any: [...] }
  function condMet(cond, answers) {
    if (!cond) return true;
    if (cond.all) return cond.all.every((c) => condMet(c, answers));
    if (cond.any) return cond.any.some((c) => condMet(c, answers));
    const vals = asArray(answers[cond.q]).map(String);
    if (cond.in) return vals.some((v) => cond.in.map(String).includes(v));
    if (cond.notIn) return vals.length > 0 && !vals.some((v) => cond.notIn.map(String).includes(v));
    if (cond.filled) return vals.length > 0;
    return false;
  }

  function visibleOptions(q, answers) {
    return (q.options || []).filter((o) => condMet(o.showIf, answers));
  }

  function digits(s) {
    return String(s ?? '').replace(/\D/g, '');
  }

  // Returns { e164, national, cc } or { error }
  function normalizePhone(cc, raw) {
    const text = String(raw ?? '').trim();
    if (!text) return { error: MSG.required };
    let d = digits(text);
    if (cc === '976') {
      if (text.startsWith('+') && !text.startsWith('+976')) return { error: MSG.phoneMn };
      if (d.startsWith('976') && d.length === 11) d = d.slice(3);
      if (/^0?1[016789]\d{7,8}$/.test(d) || (d.startsWith('82') && d.length >= 11)) return { error: MSG.phoneMnLooksKr };
      if (!/^[5-9]\d{7}$/.test(d)) return { error: MSG.phoneMn };
      return { cc, e164: `+976${d}`, national: d };
    }
    if (cc === '82') {
      if (text.startsWith('+') && !text.startsWith('+82')) return { error: MSG.phoneKr };
      if (d.startsWith('82') && d.length >= 11) d = d.slice(2);
      if (/^[5-9]\d{7}$/.test(d)) return { error: MSG.phoneKrLooksMn };
      if (d.startsWith('1')) d = `0${d}`;
      if (!/^01[016789]\d{7,8}$/.test(d)) return { error: MSG.phoneKr };
      return { cc, e164: `+82${d.slice(1)}`, national: d };
    }
    if (!/^[1-9]\d{7,14}$/.test(d)) return { error: MSG.phoneOther };
    return { cc: 'other', e164: `+${d}`, national: d };
  }

  function normalizeEmail(raw) {
    const v = String(raw ?? '').trim().toLowerCase().replace(/\s+/g, '');
    if (!/^[^@\s]+@[^@\s]+\.[a-z]{2,}$/.test(v)) return { error: MSG.email };
    return { value: v };
  }

  function isRealDate(y, m, d) {
    const dt = new Date(Date.UTC(y, m - 1, d));
    return dt.getUTCFullYear() === y && dt.getUTCMonth() === m - 1 && dt.getUTCDate() === d;
  }

  // Validate one visible question. Returns { value } or { error } or { skip: true } for empty optional.
  function check(q, raw, answers, now) {
    const empty =
      raw === undefined || raw === null || raw === '' || (Array.isArray(raw) && raw.length === 0) ||
      (q.type === 'phone' && (!raw || !String(raw.number ?? '').trim())) ||
      (q.type === 'consent' && raw !== true);
    if (empty) {
      if (q.type === 'consent' && q.required) return { error: MSG.consent };
      return q.required ? { error: q.type === 'choice' || q.type === 'select' ? MSG.choose : MSG.required } : { skip: true };
    }

    switch (q.type) {
      case 'text':
      case 'textarea':
      case 'datalist': {
        const v = String(raw).trim().replace(/\s+/g, ' ');
        if (!v) return q.required ? { error: MSG.required } : { skip: true };
        if (v.length > (q.maxLength || 200)) return { error: MSG.tooLong };
        return { value: v };
      }
      case 'name': {
        const v = String(raw).trim().replace(/\s+/g, ' ');
        if (!v) return { error: MSG.required };
        if (v.length > 60) return { error: MSG.tooLong };
        if (!/^[A-Za-z][A-Za-z\s.'-]*$/.test(v)) return { error: MSG.name };
        // Full government names only: no initials such as "T." or "T.Batbaatar"
        const parts = v.split(/[\s.'-]+/).filter(Boolean);
        if (parts.length === 1 && parts[0].length < 2) return { error: MSG.nameInitial };
        if (v.includes('.') || parts.some((p) => p.length < 2)) return { error: MSG.nameDotted };
        return { value: v };
      }
      case 'email': {
        const r = normalizeEmail(raw);
        return r.error ? r : { value: r.value };
      }
      case 'phone': {
        const r = normalizePhone(String(raw.cc || q.defaultCc || '976'), raw.number);
        return r.error ? r : { value: r };
      }
      case 'number': {
        const s = String(raw).trim().replace(',', '.');
        if (!/^\d+(\.\d+)?$/.test(s)) return { error: MSG.number };
        const n = Number(s);
        if (q.integer && !Number.isInteger(n)) return { error: MSG.number };
        if ((q.min !== undefined && n < q.min) || (q.max !== undefined && n > q.max)) {
          return { error: MSG.range(q.min ?? 0, q.max ?? '∞') };
        }
        return { value: n };
      }
      case 'date': {
        const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(String(raw));
        if (!m) return { error: MSG.date };
        const [y, mo, d] = [Number(m[1]), Number(m[2]), Number(m[3])];
        if (!isRealDate(y, mo, d)) return { error: MSG.dateInvalid };
        if (q.birthdate) {
          const year = now.getUTCFullYear();
          const min = year - (q.maxAge || 60);
          const max = year - (q.minAge || 14);
          if (y < min || y > max) return { error: MSG.age(min, max) };
        }
        return { value: String(raw) };
      }
      case 'choice':
      case 'select': {
        const v = String(raw);
        const opts = visibleOptions(q, answers);
        if (!(q.options || []).some((o) => String(o.value) === v)) return { error: MSG.choose };
        if (!opts.some((o) => String(o.value) === v)) return { error: MSG.chooseAgain };
        return { value: v };
      }
      case 'multi': {
        const vals = [...new Set(asArray(raw).map(String))];
        const opts = visibleOptions(q, answers);
        if (!vals.every((v) => opts.some((o) => String(o.value) === v))) return { error: MSG.chooseAgain };
        const exclusive = vals.filter((v) => opts.find((o) => String(o.value) === v)?.exclusive);
        if (exclusive.length && vals.length > 1) return { value: exclusive.slice(0, 1) };
        return { value: vals };
      }
      case 'consent':
        return { value: true };
      default:
        return { skip: true };
    }
  }

  function allQuestions(schema) {
    return schema.steps.flatMap((s) => s.questions.map((q) => ({ ...q, step: s.id })));
  }

  // Walks questions in order. Hidden questions are dropped, so later rules only see visible answers.
  function evaluate(schema, raw, now = new Date()) {
    const answers = {};
    const errors = {};
    for (const q of allQuestions(schema)) {
      if (q.type === 'note') continue;
      if (!condMet(q.showIf, answers)) continue;
      const r = check(q, raw ? raw[q.id] : undefined, answers, now);
      if (r.error) errors[q.id] = r.error;
      else if (!r.skip) answers[q.id] = r.value;
    }
    return { answers, errors, ok: Object.keys(errors).length === 0 };
  }

  function optionLabel(q, value) {
    const o = (q.options || []).find((x) => String(x.value) === String(value));
    return o ? o.label : String(value);
  }

  function displayValue(q, v) {
    if (v === undefined || v === null || v === '') return '';
    if (q.type === 'phone') return v.e164 || `${v.cc ? `+${v.cc} ` : ''}${v.number || ''}`;
    if (q.type === 'multi') return asArray(v).map((x) => optionLabel(q, x)).join(', ');
    if (q.type === 'choice' || q.type === 'select') return optionLabel(q, v);
    if (q.type === 'consent') return v ? 'Тийм' : '';
    return String(v);
  }

  return { MSG, condMet, visibleOptions, normalizePhone, normalizeEmail, check, evaluate, allQuestions, displayValue, optionLabel };
});
