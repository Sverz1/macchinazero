// Dismiss shortcuts through the newest publication shown in this tab.
// The next submission can still appear, and the ranked list stays intact.
(() => {
  const justPosted = document.currentScript.parentElement;
  const dismiss = justPosted.querySelector('button');
  const shortcuts = justPosted.querySelectorAll('[data-fresh-for]');
  function dismissedThrough() {
    try { return Number(localStorage.getItem('dismissedThrough')) || 0; }
    catch { return 0; }
  }
  const through = dismissedThrough();
  for (const shortcut of shortcuts) {
    function retire() {
      shortcut.remove();
      if (!justPosted.querySelector('[data-fresh-for]')) justPosted.remove();
    }
    if (+shortcut.dataset.published <= through) retire();
    else setTimeout(retire,Number(shortcut.dataset.freshFor)*1000);
  }
  justPosted.classList.add('ready');
  dismiss.hidden = false;
  dismiss.onclick = event => {
    // Stories are newest first. An older tab must not undo a later dismissal.
    const newest = Math.max(dismissedThrough(),+shortcuts[0].dataset.published);
    try { localStorage.setItem('dismissedThrough',newest); } catch {}
    const next = justPosted.nextElementSibling?.querySelector('.headline');
    justPosted.remove();
    if (event.detail === 0) next?.focus({preventScroll:true});
  };
})();
