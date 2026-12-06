# Takk promo audio

Original chiptune score and sound effects, synthesized from note data. There are no samples and no voice. The only dependency is Node (ESM), plus ffmpeg for the m4a encode.

## Run

```
node audio/synth.mjs
```

- Run it from `promo/` or anywhere else. Paths resolve relative to the script.
- It takes about 5 seconds.
- It writes `out/audio/mix.wav` (44.1 kHz, stereo, 16-bit, 91.000 s) and `out/audio/mix.m4a` (AAC 192k).
- It prints the loudness estimate and a mean loudness for each scene.
- It is deterministic: the same inputs give a byte-identical WAV, because all randomness is seeded.
- Each section and each event reseeds its own random generator. Retiming one event does not change the other sounds.

Check the result for repeated stretches (the score must never be a short phrase pasted to fill time):

```
node audio/loopcheck.mjs            # exits 1 and names the time when 3+ windows in a row are near copies of earlier ones
```

Then loudness and a spectrogram:

```
ffmpeg -i out/audio/mix.wav -af ebur128=peak=true -f null -
ffmpeg -y -i out/audio/mix.wav -lavfi "showspectrumpic=s=1800x700:legend=1:scale=log:fscale=log:stop=16000" out/audio/spectrogram.png
```

Target: about -16 LUFS integrated, true peak under -1 dBTP. The script finds the master gain itself. It uses a BS.1770 meter, a 3 ms lookahead limiter with a ceiling of 0.76 linear, and a final true-peak trim.

## Inputs

- `timeline.json`: the `scenes` and `events` blocks are the contract. The script uses scene boundaries for the section fades and starts, and event times for every SFX.
- `out/real_events.json`: optional, with the format `{"events":[{"t":<s from real-section start>,"type":"..."}]}`. It is used if present. Otherwise the script uses `real_events_default` from `timeline.json`.
  - Supported types: `board_snap`, `click`, `type_note`, `submit`, `fold`, `agent_inset`, `all_clear`.
  - Unknown types are skipped with a warning.
  - The real section's SFX are placed at `scenes.real.start + t`.

## Section map

| Time | Scene | Music | Timeline events driving SFX |
|---|---|---|---|
| 0-23 | desk, cubicle, screens | C minor, 96 bpm. Square bass pulse (Cm, Ab, Fm, G), cold detuned pad, 16th-note pulse arpeggio through a ping-pong delay. The arp density builds from about 10% to 100% of the 16ths, and the bass goes to 16ths from about 16 s. The mix is lowpassed from 1.1 kHz up to 2.8 kHz. | `typing_bursts`: keyboard noise ticks, faster and louder over time. `popup_blips`: square blips, pitch rising up the C minor scale and getting shorter. |
| 23-28 | phone | The music bus drops to 6%. A held drone (C2, G2, a dissonant D-flat) swells and is lowpassed. | `phone_buzz`: three buzzes, each a 58 Hz square amplitude-modulated at 26 Hz plus a rattle, a dissonant 1.9/2.0 kHz ring and a table knock. |
| 28-38.5 | crt, fly | Falling-digit pentatonic arp in 16ths. The drone climbs about an octave and a half. The lowpass opens up to 9 kHz. | `code_flood`: noise riser, arp and glitch stutters. `box_appear`: click and two-note chime. `glass_break`: crack, thump and a shower of high pings. `fly_start`: eight doppler whooshes, a pitch sweep and a rising noise bed. `flash`: sweep, noise-burst impact and sub boom, then everything is gated to near silence until about 38.9 s. |
| 38.5-54 | loft, walk | D dorian, 85.7 bpm. The beat length is the footstep spacing, and the bar grid is anchored so `footsteps[0]` lands on a downbeat. Chords are Dm9, G6, Cmaj7, Am7. Parts: 16-step triangle bass, soft square pad with chorus, pulse arp, offbeat noise hat, and an 8-bar melody. | `cards_fly`: whoosh and pop. `footsteps`: soft thumps. `card_take`: two-note blip. |
| 54-57 | zoom | The theme fades out. | `zoom_whoosh`: swelling whoosh. `pixelize`: bit-crushed crackle plus blocky blips, denser toward the end. |
| 41-85 | pixboard, real | G major, one 19-bar arrangement laid out on the video's own beats. Bar 4 is the real board arriving, bar 16 is Submit and bar 18 is the final chord under "All clear". The tempo is whatever puts 12 bars between the board arriving and Submit (about 104 bpm for this cut; it falls back to 108 bpm if the capture is retimed far enough to leave 98-114). Bars 0-3 set-up (sparse bass, pad, arp from bar 2, snare fill). Bars 4-7 theme A (full groove, lead). Bars 8-11 theme B (new lead on a pulse with chorus, syncopated kick, new bass line, 16th hats, bells). Bars 12-15 bridge (Am D C Dsus: drums drop out for two bars, then pumping bass, a snare roll and a riser). Bars 16-17 payoff (four on the floor, octave bass, high lead with an octave double, bells). Bar 18 the final G chord, then it rings out. No bar is repeated to fill time. | The real events, as listed under Inputs. `submit` sets the grid. |
| 85-91 | endcard | Nothing but the sting and its tail. | `endcard_sting`: G major add9 chord, triangle sub, bells. A squared fade over the last 0.6 s ends in silence at 91.0. |

## Retiming

- To retime SFX, edit `events` in `timeline.json` and rerun. Event-driven sounds follow automatically.
- To retime the real section, write `out/real_events.json`, or edit `real_events_default`, and rerun.
- Musical grids follow the timeline. Section starts come from `scenes`. The loft beat comes from `events.footsteps`. The real section's bar grid is anchored to the `submit` event in the real events (see the section map), so retiming the capture moves the arrangement with it.
- Hard-coded musical choices live in the chord tables near each section header:
  - `TENS`
  - `LOFT` and `LOFT_MEL`
  - `REAL`, `FORM` and the `LEAD_*` melodies
- The bus balance is `TRIM` near the end of the mix stage. The master gain adjusts itself to the loudness target.

## Layout

- `tone()` is the ADSR chip voice, with square, pulse, tri, saw and sine, polyBLEP, chorus, slide and vibrato.
- `noise()` is state-variable-filter noise with sweeps and bit-crush.
- `bell()` makes the chimes.
- Each section writes to one of these buses: `tens`, `theme`, `real`, `sfx`, `sting`. A bus ending in `Arp` feeds its parent through a ping-pong delay.
- Each bus gets its own reverb and gain automation before the sum.
