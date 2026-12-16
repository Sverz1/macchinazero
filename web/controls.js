'use strict';

// Shared with app.js. Threads load this script before the story so the
// controls are usable while the browser is still parsing the comments.
const $ = (selector, root = document) => root.querySelector(selector);

let hideToast;
function toast(message, undo) {
  const box = $('#toast');
  clearTimeout(hideToast);
  box.replaceChildren(message);
  if (undo) {
    const button = document.createElement('button');
    button.textContent = 'Undo';
    button.onclick = () => undo.click();
    box.append(button);
  }
  box.hidden = false;
  hideToast = setTimeout(() => {box.hidden = true;},box.querySelector('a') ? 12000 : 7000);
}

async function copyURL(link) {
  try {
    await navigator.clipboard.writeText(link);
    toast('Link copied');
  } catch {
    window.prompt('Copy link',link);
  }
}

// The fragment is authoritative. Older links may carry only ?focus=ID.
function commentID(params) {
  if (!location.hash) return params.get('focus');
  return /^#c([1-9]\d{0,18})$/.exec(location.hash)?.[1];
}

function initThread() {
  const bar = $('[data-thread]');
  const openAll = $('[data-open-all]',bar);
  function fold(button, closed) {
    const branch = button.closest('.comment');
    branch.classList.toggle('collapsed',closed);
    button.setAttribute('aria-expanded',!closed);
    button.setAttribute('aria-label',closed ? 'Expand branch' : 'Collapse branch');
    button.textContent = closed ? '[+ ' + (button.dataset.count || 1) + ']' : '[−]';
  }
  document.addEventListener('click',event => {
    const button = event.target.closest('.fold');
    if (!button) return;
    fold(button,button.getAttribute('aria-expanded') === 'true');
    openAll.hidden = !$('.comment.collapsed');
  });
  openAll.onclick = () => {
    // Include folded replies hidden inside another closed branch.
    for (const button of document.querySelectorAll('.fold[aria-expanded="false"]')) fold(button,false);
    openAll.hidden = true;
    $('[aria-current="page"]',bar).focus({preventScroll:true});
  };
  document.documentElement.classList.add('fold-ready');
  try { threadVisit(bar); } catch { /* Browser history is optional. */ }
}

// Share the discussion, even when the headline opens an external article.
// Keep one menu outside the scrollable threads so it can't be clipped.
function enableSharing(shareMenu) {
  const copyLink = $('[data-copy-link]',shareMenu);
  const more = $('[data-native-share]',shareMenu);
  let trigger, url;
  function closeShare(restoreFocus = false) {
    if (!trigger) return;
    shareMenu.hidden = true;
    trigger.setAttribute('aria-expanded','false');
    if (restoreFocus) trigger.focus({preventScroll:true});
    trigger = null;
  }
  function positionShare() {
    if (!trigger) return;
    const rect = trigger.getBoundingClientRect();
    if (rect.bottom <= 0 || rect.top >= window.innerHeight) return closeShare();
    const {width:w, height:h} = shareMenu.getBoundingClientRect();
    const above = rect.bottom + h + 8 > window.innerHeight;
    const maxLeft = document.documentElement.clientWidth - w - 8;
    const left = rect.left <= maxLeft ? rect.left : rect.right - w;
    shareMenu.style.top = (above ? rect.top - h : rect.bottom) + 'px';
    shareMenu.style.left = Math.max(8,Math.min(left,maxLeft)) + 'px';
  }
  document.addEventListener('click',e => {
    if (shareMenu.contains(e.target)) return;
    const button = e.target.closest('[data-share]');
    const opening = button && button !== trigger;
    closeShare();
    if (!opening) return;
    trigger = button;
    // In a full thread the comment link is just #cID. Drop any view filters.
    const link = new URL(button.dataset.share,location.href);
    link.search = '';
    url = link.href;
    more.hidden = !navigator.share || navigator.canShare?.({url}) === false;
    button.setAttribute('aria-expanded','true');
    shareMenu.hidden = false;
    positionShare();
    copyLink.focus({preventScroll:true});
  });
  document.addEventListener('focusin',e => {
    if (trigger && e.target !== trigger && !shareMenu.contains(e.target)) closeShare();
  });
  shareMenu.addEventListener('keydown',e => {
    if (e.key === 'Escape') closeShare(true);
    // Continue tabbing from this item, not the end of the document.
    if (e.key === 'Tab' && (e.shiftKey ? e.target === copyLink : more.hidden || e.target === more)) {
      if (e.shiftKey) e.preventDefault();
      closeShare(true);
    }
  });
  window.addEventListener('resize',positionShare);
  document.addEventListener('scroll',positionShare,true);
  copyLink.onclick = () => {
    const link = url;
    closeShare(true);
    return copyURL(link);
  };
  more.onclick = async () => {
    // Keep the native share popover anchored to the visible menu item on macOS.
    more.focus({preventScroll:true});
    try {
      await navigator.share({url});
    } catch (err) {
      if (err.name !== 'AbortError') toast('Sharing unavailable. Try Copy link.');
    }
  };
}

// Thread navigation uses a separate publication boundary in this browser.
// Keep the previous boundary across view changes in this tab.
function threadVisit(bar, record = false) {
  const {thread, latest, since} = bar.dataset;
  const history = JSON.parse(localStorage.getItem('threads') || '{}');
  const previous = history[thread] || 0;
  const key = 'visit-' + thread;
  const params = new URLSearchParams(location.search);
  // A post from Replies also redirects to a comment. It starts a fresh
  // visit, even when this tab was used to read the thread long ago.
  const focus = commentID(params);
  const ownFocus = record && focus && document.getElementById('c'+focus)?.hasAttribute('data-own');
  // The Thread tab drops the filter but stays in the same visit.
  const changingView = params.has('show') || location.hash === '#comments' || (focus && !ownFocus);
  const start = +since || (changingView && +sessionStorage.getItem(key)) || previous;
  const link = $('[data-since-link]',bar);
  const search = '?show=new&since=' + start;
  if (start && link.search !== search) link.search = search;
  if (link.hidden !== !start) link.hidden = !start;
  if (!record) return;
  // A partial response must not advance the reader's last visit.
  sessionStorage.setItem(key, start);
  delete history[thread];
  history[thread] = Math.max(previous,+latest);
  const recent = Object.entries(history).sort((a,b) => b[1]-a[1]).slice(0,200);
  localStorage.setItem('threads',JSON.stringify(Object.fromEntries(recent)));
  if (!ownFocus && !params.has('show')) return start;
}

// The menu precedes the story. One listener covers every arriving share button.
const shareMenu = $('#share-menu');
if (shareMenu) {
  enableSharing(shareMenu);
  document.documentElement.classList.add('share-ready');
}
