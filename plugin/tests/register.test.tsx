import { expect, test } from 'claude-code/testing'

const BAND = { plugin: 'takk', component: 'AbovePrompt', props: { hasSurvey: false, isCollapsed: false, isWorking: false, maxRows: 4, bodyColumns: 60, scroll: { offset: 0, bodyRows: 4 }, view: {} }, surface: 'terminal' } as const

test('the band shows open and answered counts', async ($, on) => {
  on('state.get', (_, e) => ({
    value: { value: e.key === 'status' ? { open: 4, answered: 2, isOffline: false } : null, version: 1 },
  }))
  const ui = await $.ui.mount(BAND)
  expect((await ui.find({ type: 'Text', text: /4 open/ }))?.text).toContain('takk board: 4 open')
  expect((await ui.find({ type: 'Text', text: /2 answered/ }))?.text).toContain('2 answered')
  await ui.unmount()
})

test('the band flags an unreachable board', async ($, on) => {
  on('state.get', () => ({ value: { value: { open: 1, answered: 0, isOffline: true }, version: 1 } }))
  const ui = await $.ui.mount(BAND)
  expect(await ui.find({ type: 'Text', text: /offline/ })).toBeTruthy()
  await ui.unmount()
})

test('the band stays out of the way with no status', async ($, on) => {
  on('state.get', () => ({ value: { value: null, version: 1 } }))
  on('ui.render', ($, e) => {
    const { Text } = $.ui.resolve(e)
    return <Text>engine</Text>
  })
  const ui = await $.ui.mount(BAND)
  expect(await ui.find({ type: 'Text', text: /takk board:/ })).toBeFalsy()
  await ui.unmount()
})

test('a survey suppresses the band even with pending answers', async ($, on) => {
  on('state.get', () => ({ value: { value: { open: 1, answered: 2, isOffline: false }, version: 1 } }))
  on('ui.render', ($, e) => {
    const { Text } = $.ui.resolve(e)
    return <Text>survey</Text>
  })
  const ui = await $.ui.mount({ ...BAND, props: { ...BAND.props, hasSurvey: true } })
  expect(await ui.find({ type: 'Text', text: /survey/ })).toBeTruthy()
  expect(await ui.find({ type: 'Text', text: /takk board:/ })).toBeFalsy()
  await ui.unmount()
})

const SET = { value: { open: 1, answered: 2, isOffline: true }, version: 1 }

for (const value of ['1', 'true', 'TRUE', ' Yes ']) {
  test(`TAKK_PLUGIN_DISABLED=${JSON.stringify(value)} empties the band, even offline`, async ($, on) => {
    on('state.get', () => ({ value: SET }))
    on('env.get', (_, e) => ({ value: e.name === 'TAKK_PLUGIN_DISABLED' ? value : undefined }))
    on('ui.render', ($, e) => {
      const { Text } = $.ui.resolve(e)
      return <Text>engine</Text>
    })
    const ui = await $.ui.mount(BAND)
    expect(await ui.find({ type: 'Text', text: /takk board:/ })).toBeFalsy()
    expect(await ui.find({ type: 'Text', text: /offline/ })).toBeFalsy()
    await ui.unmount()
  })
}

test('falsy values leave the band on', async ($, on) => {
  on('state.get', () => ({ value: SET }))
  on('env.get', (_, e) => ({ value: e.name === 'TAKK_PLUGIN_DISABLED' ? '0' : undefined }))
  const ui = await $.ui.mount(BAND)
  expect(await ui.find({ type: 'Text', text: /offline/ })).toBeTruthy()
  await ui.unmount()
})

function recordSession($: any, on: any, disabled: string | undefined) {
  const calls: string[] = []
  on('env.get', (_: unknown, e: { name: string }) => ({
    value: e.name === 'TAKK_PLUGIN_DISABLED' ? disabled : e.name === 'TAKK_TOKEN' ? 'secret' : e.name === 'TAKK_AUTOSTART' ? '1' : undefined,
  }))
  on('session.start', (_: unknown, e: { cwd: string }) => ({ cwd: e.cwd }))
  on('http.fetch', (_: unknown, e: { url: string }) => {
    calls.push(`fetch ${e.url}`)
    return { value: { ok: true, status: 204, text: '{}' } }
  })
  on('command.register', (_: unknown, e: { name: string }) => {
    calls.push('command.register')
    calls.push(`command ${e.name}`)
    return { value: undefined }
  })
  on('clock.every', () => {
    calls.push('clock.every')
    return { value: { cancel() {} } }
  })
  on('clock.after', () => {
    calls.push('clock.after')
    return { value: { cancel() {} } }
  })
  on('process.spawn', async function* () {
    calls.push('process.spawn')
    return { value: undefined }
  })
  return calls
}

test('a disabled session start does nothing: no HTTP, no command, no timer, no service', async ($, on) => {
  const calls = recordSession($, on, 'true')
  await $.session.start({ cwd: '/', surface: 'desktop', isInteractive: true })
  expect(calls).toEqual([])
})

test('an enabled session start registers the command and polls', async ($, on) => {
  const calls = recordSession($, on, undefined)
  await $.session.start({ cwd: '/', surface: 'desktop', isInteractive: true })
  expect(calls).toContain('command.register')
  expect(calls).toContain('command takk')
  expect(calls).not.toContain('command board')
  expect(calls).toContain('clock.every')
})
