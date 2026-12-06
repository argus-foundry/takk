// Adds a Copy button to each code block. The page works without it.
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
