'use strict';

const applyBoardTheme = (() => {
  const root = document.documentElement;
  const dark = window.matchMedia('(prefers-color-scheme: dark)');
  function followSystem() {
    if (root.dataset.theme === 'system') root.dataset.systemTheme = dark.matches ? 'prism' : 'sparse';
    else delete root.dataset.systemTheme;
  }
  followSystem();
  dark.addEventListener('change', followSystem);
  return (base, custom) => {
    root.dataset.theme = base;
    if (custom) root.dataset.customTheme = custom;
    else delete root.dataset.customTheme;
    followSystem();
  };
})();
