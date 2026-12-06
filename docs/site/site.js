// Adds a Copy button to each code block, and plays the illustrations once they scroll into view. The page works without it.
'use strict';
(() => {
  if (!navigator.clipboard) return;
  for (const block of document.querySelectorAll('.code-block')) {
    const code = block.querySelector('code');
    const button = document.createElement('button');
    button.type = 'button';
    button.className = 'copy';
    button.textContent = 'Copy';
    button.setAttribute('aria-label', 'Copy command: ' + code.innerText.split('\n')[0]);
    const status = document.createElement('span');
    status.className = 'visually-hidden';
    status.setAttribute('role', 'status');
    button.addEventListener('click', async () => {
      try {
        await navigator.clipboard.writeText(code.innerText.trim());
        button.textContent = 'Copied';
        status.textContent = 'Copied to the clipboard';
      } catch {
        button.textContent = 'Select and copy';
        status.textContent = 'Copy failed. Select the text and copy it.';
      }
      setTimeout(() => { button.textContent = 'Copy'; status.textContent = ''; }, 2000);
    });
    block.append(button, status);
  }
})();

(() => {
  if (matchMedia('(prefers-reduced-motion: reduce)').matches || !('IntersectionObserver' in window)) return;
  const scenes = document.querySelectorAll('.scene');
  for (const scene of scenes) {
    // Number the parts in reading order: left to right, then the band under the terminal.
    const parts = [...scene.querySelectorAll('.dm-card, .term-body > p, .t-band')];
    parts.forEach((part, i) => part.style.setProperty('--i', i));
  }
  const all = document.querySelectorAll('.scene, .swarm'); // .swarm sets its own order inline
  document.documentElement.classList.add('motion');
  const seen = new IntersectionObserver(entries => {
    for (const e of entries) if (e.isIntersecting) { e.target.classList.add('in'); seen.unobserve(e.target); }
  }, { threshold: 0.35 });
  all.forEach(scene => seen.observe(scene));
})();
