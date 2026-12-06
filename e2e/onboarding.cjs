const assert = require('node:assert/strict');
const fs = require('node:fs');
const http = require('node:http');
const path = require('node:path');
const { chromium } = require('playwright');

async function walk(browser, fixture, phone) {
  const page = await browser.newPage({
    viewport: phone ? { width: 390, height: 844 } : { width: 1280, height: 950 },
    isMobile: phone, hasTouch: phone, reducedMotion: 'reduce',
  });
  page.on('pageerror', error => console.error(error));
  page.setDefaultTimeout(8000);
  let emptyPrompt;
  if (!phone) {
    const empty = await browser.newPage();
    await empty.context().grantPermissions(['clipboard-read', 'clipboard-write']);
    await empty.goto(new URL('/', fixture.launch).href);
    await empty.getByRole('heading', { name: 'No visible boards' }).waitFor();
    await empty.getByText('takk quickstart --no-demo --no-browser', { exact: true }).waitFor();
    await empty.getByRole('button', { name: 'Copy example prompt' }).click();
    emptyPrompt = await empty.evaluate(() => navigator.clipboard.readText());
    assert.match(emptyPrompt, /board_post.*sample decision.*options.*recommendation.*reason/);
    await empty.close();
  }
  await page.goto(fixture.launch);
  const seen = heading => page.getByRole('heading', { name: heading, exact: true }).waitFor();
  const card = heading => page.getByRole('heading', { name: heading, exact: true }).locator('xpath=ancestor::section[1]');
  const openTab = async name => {
    const tab = page.getByRole('tab', { name });
    for (let i = 0; i < 10; i++) {
      await tab.click();
      if (await tab.getAttribute('aria-selected') === 'true') return;
    }
    assert.fail(`Could not select ${name}`);
  };
  const shot = async (name, heading) => {
    if (fixture.screenshots) {
      fs.mkdirSync(fixture.screenshots, { recursive: true });
      if (phone) {
        await page.getByRole('heading', { name: heading, exact: true }).locator('xpath=ancestor::section[1]')
          .evaluate(card => card.scrollIntoView({ block: 'center' }));
      }
      await page.screenshot({ path: path.join(fixture.screenshots, `onboarding-${name}-${phone ? 'phone' : 'desktop'}.png`) });
    }
  };
  const choose = async label => {
    await page.locator('.opt').filter({ has: page.getByRole('radio', { name: label, exact: true }) }).click();
    await page.locator('#submit').click();
  };
  const matchesConfig = async pattern => {
    for (let i = 0; i < 50; i++) {
      if (pattern.test(fs.readFileSync(fixture.config, 'utf8'))) return;
      await new Promise(resolve => setTimeout(resolve, 100));
    }
    assert.fail(`config never matched ${pattern}`);
  };
  await seen('Set up your preferences now?');
  assert.deepEqual(await page.getByRole('radio').evaluateAll(nodes => nodes.map(node => node.getAttribute('aria-label'))), ['Yes', 'Hell yes']);
  await shot('first', 'Set up your preferences now?');
  if (phone) {
    await page.getByRole('button', { name: 'Defer', exact: true }).click();
    await page.getByRole('heading', { name: 'Set up your preferences now?' }).waitFor({ state: 'hidden' });
    await matchesConfig(/^ *address = "localhost"/m);
    await page.getByRole('button', { name: 'More queue actions' }).click();
    await page.getByRole('button', { name: 'Show deferred (1)' }).click();
    await seen('Set up your preferences now?');
    await page.getByRole('button', { name: 'Restore', exact: true }).click();
    await page.getByRole('button', { name: 'Defer', exact: true }).waitFor();
    await page.getByRole('button', { name: 'More queue actions' }).click();
    await page.getByRole('button', { name: 'Hide deferred' }).click();
  }
  await choose(phone ? 'Hell yes' : 'Yes');
  await seen('Where should your board open?');
  assert.deepEqual(await page.getByRole('radio').evaluateAll(nodes => nodes.map(node => node.getAttribute('aria-label'))), ['Lazy localhost', 'Sexy domain']);
  await shot('address', 'Where should your board open?');
  await choose(phone ? 'Lazy localhost' : 'Sexy domain');
  await matchesConfig(phone ? /^ *address = "localhost"/m : /^ *address = "domain"/m);
  await seen('Which board should agents post to?');
  if (!phone) {
    const install = 'Install puma-dev';
    const resolver = 'Let puma-dev answer for .board';
    const restart = 'Restart puma-dev with .board added';
    await openTab(/^Todos, 3 open/);
    for (const [title, command] of [
      [install, 'brew install puma-dev'],
      [resolver, 'sudo puma-dev -setup -d test:board'],
      [restart, 'puma-dev -install -d test:board'],
    ]) {
      await seen(title);
      assert.equal(await card(title).locator('pre').textContent(), command);
      await card(title).getByRole('button', { name: /^Copy step for Todo/ }).waitFor();
    }
    if (fixture.screenshots) {
      const viewport = page.viewportSize();
      await page.setViewportSize({ ...viewport, height: 1240 });
      await shot('puma-todos', install);
      await page.setViewportSize(viewport);
    }
    await page.context().grantPermissions(['clipboard-read', 'clipboard-write']);
    await card(resolver).getByRole('button', { name: /^Copy step for Todo/ }).click();
    await card(resolver).getByText('Copied', { exact: true }).waitFor();
    assert.equal(await page.evaluate(() => navigator.clipboard.readText()), 'sudo puma-dev -setup -d test:board');
    assert.equal(fs.readFileSync(fixture.mapping, 'utf8').trim(), String(fixture.port));
    const stillLocal = () => assert.doesNotMatch(fs.readFileSync(fixture.config, 'utf8'), /^ *domain_origin = "https:/m);
    fs.writeFileSync(fixture.healthy, '');
    fs.writeFileSync(fixture.resolver, '');
    await page.getByRole('tab', { name: /^Todos, 2 open/ }).waitFor();
    await seen(install);
    await seen(restart);
    stillLocal();
    fs.unlinkSync(fixture.healthy);
    fs.writeFileSync(fixture.binary, '#!/bin/sh\nexit 99\n', { mode: 0o700 });
    await page.getByRole('tab', { name: /^Todos, 1 open/ }).waitFor();
    await seen(restart);
    fs.writeFileSync(fixture.plist, fs.readFileSync(fixture.plist, 'utf8').replace('>test<', '>test:board<'));
    await page.getByRole('tab', { name: /^Todos, 0 open/ }).waitFor();
    stillLocal();
    fs.writeFileSync(fixture.healthy, '');
    await matchesConfig(/^ *domain_origin = "https:\/\/[^"]+"/m);
    await openTab(/^FYIs, 1 open/);
    await seen('Your board now lives at https://takk.board');
    const ready = card('Your board now lives at https://takk.board');
    await ready.getByText('takk quickstart --no-demo --no-browser', { exact: true }).waitFor();
    await page.route('https://takk.board/**', async route => {
      // Simulate the local reverse proxy with the original Host and Origin.
      const incoming = route.request();
      const target = new URL(incoming.url());
      const headers = { ...await incoming.allHeaders(), host: target.host };
      await new Promise((resolve, reject) => {
        const upstream = http.request(fixture.origin + target.pathname + target.search, {
          headers, method: incoming.method(),
        }, response => {
          const chunks = [];
          response.on('data', chunk => chunks.push(chunk));
          response.on('end', () => {
            route.fulfill({ status: response.statusCode, headers: response.headers, body: Buffer.concat(chunks) }).then(resolve, reject);
          });
          response.on('error', reject);
        });
        upstream.on('error', reject);
        upstream.end(incoming.postDataBuffer());
      });
    });
    await ready.getByRole('button', { name: 'Open on the new address' }).click();
    await page.waitForURL('https://takk.board/decide?board=*');
    await page.getByRole('heading', { name: 'Getting started', exact: true }).waitFor();
    await shot('domain-handoff', 'Getting started');
    await openTab(/^FYIs, 1 open/);
    await ready.getByRole('button', { name: 'Dismiss', exact: true }).click();
    await page.locator('#submit').click();
    await page.getByRole('tab', { name: /^FYIs, 0 open/ }).waitFor();
    await openTab(/^Decisions/);
  }
  assert.deepEqual(await page.getByRole('radio').evaluateAll(nodes => nodes.map(node => node.getAttribute('aria-label'))),
    ['Per repo', 'Per session', 'Allow agents to choose']);
  await page.getByText('All agents you start in the same repo (folder) post to the same board.', { exact: true }).waitFor();
  await page.getByText(/Agents choose the board they use\. You can give your agents instructions on how to pick\./).waitFor();
  await shot('routing', 'Which board should agents post to?');
  await choose('Per session');
  await matchesConfig(/^ *mode = "session"/m);
  await seen('Can agents switch boards?');
  await page.getByText('This includes telling them which board to use and letting them select it.', { exact: true }).waitFor();
  await shot('override', 'Can agents switch boards?');
  await choose('Keep agents on their default board');
  await matchesConfig(/^ *allow_override = false/m);
  assert.equal(await page.getByRole('heading', { name: /item kinds|item types/i }).count(), 0, 'the types card is gone');
  await seen('Should an answer wake Claude?');
  await page.getByText('The agent stays idle until you send it a message.', { exact: true }).waitFor();
  await shot('wake', 'Should an answer wake Claude?');
  await choose('Wait until I next chat with the agent');
  await matchesConfig(/^ *wake = false/m);
  await seen('Open the board inside the Claude desktop app?');
  const pane = card('Open the board inside the Claude desktop app?');
  assert.equal(await pane.getByText(/operate the board as you/).count(), 0, 'the pane card leaves the warning to Settings');
  await pane.getByText('Choose this if you want to see the decision board inside Claude desktop itself.', { exact: true }).waitFor();
  await pane.getByText('This is the default.', { exact: true }).waitFor();
  assert.equal(await pane.getByText(/Why the agent recommends it/).count(), 0);
  assert.equal(await pane.getByText('Recommended', { exact: true }).count(), 0, 'both pane answers are fine, so neither is recommended');
  await shot('desktop-pane', 'Open the board inside the Claude desktop app?');
  await choose('Open in the app\'s browser pane');
  await matchesConfig(/^ *desktop_pane = true/m);
  const themeTitle = 'Open Settings and try a different theme.';
  if (phone) await openTab(/^Actions/);
  await seen(themeTitle);
  assert.equal(await page.getByRole('heading', { name: 'Open Claude and ask it to add something to your board.' }).count(), 0, 'the first-post card waits for the theme card');
  await shot('theme', themeTitle);
  if (phone) {
    await card(themeTitle).getByRole('button', { name: 'Done', exact: true }).click();
    await page.locator('#submit').click();
  } else {
    await page.locator('#settings-link').click();
    await page.locator('#theme input[value="sparse"]').locator('xpath=..').click();
    await page.getByRole('button', { name: 'Save changes' }).click();
    await matchesConfig(/^theme = "sparse"/m);
    await page.locator('#settings-back').click();
  }
  await seen('Open Claude and ask it to add something to your board.');
  assert.equal(await page.getByRole('heading', { name: "You're set up", exact: true }).count(), 0, 'the walkthrough waits for the first post');
  await page.getByRole('button', { name: 'Copy example prompt' }).waitFor();
  if (!phone) {
    await page.getByRole('button', { name: 'Copy example prompt' }).click();
    assert.equal(await page.evaluate(() => navigator.clipboard.readText()), emptyPrompt);
  }
  await shot('first-post', 'Open Claude and ask it to add something to your board.');
  const posted = await page.request.post(fixture.origin + '/api/v1/boards/resolve', {
    data: {}, headers: { Authorization: `Bearer ${fixture.agent}` },
  });
  assert.equal(posted.status(), 200);
  const board = await posted.json();
  assert.equal(board.mode, 'session');
  const item = await page.request.post(fixture.origin + `/api/v1/boards/${board.id}/items`, {
    data: { kind: 'fyi', subject: 'First real agent item' },
    headers: { Authorization: `Bearer ${fixture.agent}` },
  });
  assert.equal(item.status(), 201);
  if (phone) await openTab(/^FYIs/);
  await seen("You're set up");
  await shot('done', "You're set up");
  assert.equal(await page.getByRole('heading', { name: themeTitle }).count(), 0);
  if (phone) {
    // Reading the last card finishes the walkthrough, so Getting started is archived.
    await card("You're set up").getByRole('button', { name: 'Dismiss', exact: true }).click();
    await page.locator('body:not([data-answering])').waitFor();
    await page.locator('#submit').click();
    await page.locator('#drawer-trigger').click();
    const drawer = page.locator('#phone-nav');
    await drawer.locator('.rail-archived summary', { hasText: 'Archived boards (1)' }).waitFor();
    assert.equal(await drawer.getByRole('button', { name: /^Getting started,/ }).count(), 0);
    await drawer.locator('.rail-archived summary').click();
    assert.equal(await drawer.locator('.rail-archived li .row-name').textContent(), 'Getting started');
    await page.locator('#drawer-close').click();
  }
  await page.close();
}

async function main() {
  const fixtures = JSON.parse(fs.readFileSync(0, 'utf8'));
  const browser = await chromium.launch({ executablePath: fixtures.executablePath || undefined });
  try {
    await walk(browser, { ...fixtures.desktop, screenshots: fixtures.screenshots }, false);
    await walk(browser, { ...fixtures.phone, screenshots: fixtures.screenshots }, true);
  } finally {
    await browser.close();
  }
}

main().catch(error => { console.error(error); process.exitCode = 1; });
