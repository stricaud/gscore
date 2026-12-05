/*
 * app-listen.js
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * Listening, and the editor starting.
 *
 * One piece of the editor, which is app.js and the app-*.js files beside it:
 * one program in one scope, loaded in the order index.html lists them. See
 * the head of app.js.
 */

/* ---------- listening ---------- */

// Recording an instrument, one note at a time.
//
// The microphone is the page's because a browser hands a page the sound and
// hands a program nothing. What the page does with it is as little as
// possible: take the samples, send them to the core, and show what came
// back. Which note it was, where the sound starts and stops, and where a
// loop can be hidden in it are all worked out in Go — see package
// recording — so that a note recorded in the browser and the same note
// recorded in the application cannot disagree about what it is.
let mic = null;

// askForMicrophone opens the microphone, once, and keeps it.
//
// Kept because opening one is slow and asks the person a question the first
// time: a dialog that records twelve notes should ask once and then be
// ready. It is let go when the dialog closes — a program holding a
// microphone it is not using is a program with a light on for no reason.
async function askForMicrophone() {
  if (mic && mic.stream && mic.stream.active) return mic;
  if (!navigator.mediaDevices || !navigator.mediaDevices.getUserMedia) {
    // Which of the two it is, because they are put right differently. A
    // browser offers a page the microphone only on the machine's own
    // address or over https; and a window that is not a browser — the one
    // gscore opens for itself when it is started from a terminal — is
    // offered one or not by the system, and where it is not there is
    // nothing in the page to ask.
    throw new Error(window.isSecureContext === false
      ? t("this page is at an address a page may not listen from. Open gscore on this machine itself.")
      : t("this window is offered no microphone. Start gscore with -browser to record in a web browser, or use the Gscore application."));
  }
  const stream = await navigator.mediaDevices.getUserMedia({
    audio: {
      // None of the three. They are made for speech on a telephone and
      // every one of them is wrong here: the gate cuts the end of a note,
      // the echo canceller fights the room, and the automatic gain turns
      // a diminuendo into a crescendo.
      echoCancellation: false,
      noiseSuppression: false,
      autoGainControl: false,
      channelCount: 1,
    },
  });
  wakeAudio();
  await audio.resume().catch(() => {});
  mic = { stream, source: audio.createMediaStreamSource(stream) };
  return mic;
}

// closeMicrophone lets it go.
function closeMicrophone() {
  if (!mic) return;
  try {
    for (const t of mic.stream.getTracks()) t.stop();
    mic.source.disconnect();
  } catch (_) {
    /* already gone */
  }
  mic = null;
}

// recordTake listens until stop() is called, and hands back the samples.
//
// Through a ScriptProcessor rather than a MediaRecorder: what is wanted is
// the samples themselves, and a MediaRecorder gives back an encoded file —
// Opus, usually, which is lossy and would put the compression's own noise
// into every sample of the soundfont.
//
// It is the deprecated way of getting at audio in a page. The replacement,
// an AudioWorklet, has to be a separate file fetched from a URL, which the
// browser build cannot do: gscore in the browser is one page with no server
// behind it. A worklet is worth having when there is somewhere to put it.
function recordTake(onLevel) {
  if (!mic) throw new Error("the microphone is not open");
  const size = 4096;
  const node = audio.createScriptProcessor(size, 1, 1);
  const chunks = [];
  let frames = 0;
  let peak = 0;

  node.onaudioprocess = (ev) => {
    const got = ev.inputBuffer.getChannelData(0);
    const copy = new Float32Array(got.length);
    copy.set(got);
    chunks.push(copy);
    frames += copy.length;
    // The loudest thing so far, for the level meter — and for the warning
    // afterwards, since a take that touched the top was already clipped
    // by the time it arrived.
    for (let i = 0; i < copy.length; i++) {
      const a = Math.abs(copy[i]);
      if (a > peak) peak = a;
    }
    if (onLevel) onLevel(peak, frames / audio.sampleRate);
  };
  mic.source.connect(node);
  // Into a gain of nothing: a ScriptProcessor does not run unless it is
  // connected to something, and what it must not do is put the microphone
  // through the speakers, which is a howl.
  const sink = audio.createGain();
  sink.gain.value = 0;
  node.connect(sink);
  sink.connect(audio.destination);

  return {
    rate: audio.sampleRate,
    stop() {
      node.onaudioprocess = null;
      try {
        mic.source.disconnect(node);
        node.disconnect();
        sink.disconnect();
      } catch (_) {
        /* already gone */
      }
      // One run of samples, as 16-bit, which is what a soundfont holds and
      // what the core is expecting.
      const out = new Int16Array(frames);
      let at = 0;
      for (const c of chunks) {
        for (let i = 0; i < c.length; i++) {
          const v = Math.max(-1, Math.min(1, c[i]));
          out[at++] = v < 0 ? v * 32768 : v * 32767;
        }
      }
      return out;
    },
  };
}

// readTake sends a recording to the core and says what it turned out to be.
async function readTake(samples, rate) {
  const res = await fetch("/api/take?rate=" + encodeURIComponent(rate), {
    method: "POST",
    headers: { "Content-Type": "application/octet-stream" },
    body: samples.buffer.slice(samples.byteOffset,
      samples.byteOffset + samples.byteLength),
  });
  if (!res.ok) {
    throw new Error((await res.text()).trim());
  }
  return res.json();
}

/* ---------- an instrument of one's own ---------- */

// takesBody is the recordings as they are sent to be made into a soundfont:
// one after another, each its rate and its length as two 32-bit numbers and
// then its samples. See sentTakes in the core, which reads it.
function takesBody(taken) {
  let size = 0;
  for (const tk of taken) size += 8 + 2 * tk.samples.length;
  const out = new ArrayBuffer(size);
  const view = new DataView(out);
  let at = 0;
  for (const tk of taken) {
    view.setUint32(at, Math.round(tk.rate), true);
    view.setUint32(at + 4, tk.samples.length, true);
    at += 8;
    for (let i = 0; i < tk.samples.length; i++, at += 2) {
      view.setInt16(at, tk.samples[i], true);
    }
  }
  return out;
}

// takeKept puts a recording among the ones already made, lowest note first.
// A note recorded again takes the place of the first go at it: that is what
// playing it again was for.
function takeKept(taken, one) {
  const rest = taken.filter((tk) => tk.info.key !== one.info.key);
  rest.push(one);
  rest.sort((a, b) => a.info.key - b.info.key);
  return rest;
}

// takeSaid is what there is to say about a recording, and whether it is a
// warning: how long it is, whether a held key will hold it, and whether it
// was made too quietly or too loudly to be worth keeping.
function takeSaid(info) {
  const seconds = (Math.round(info.seconds * 10) / 10).toFixed(1);
  if (info.loud) {
    return { warn: true, text: t("{s} s — so loud it may be distorted: move back and record it again").replace("{s}", seconds) };
  }
  if (info.quiet) {
    return { warn: true, text: t("{s} s — very quiet: move closer and record it again").replace("{s}", seconds) };
  }
  if (!(info.loopEnd > info.loopStart)) {
    return { warn: false, text: t("{s} s — no steady stretch was found, so a note lasts no longer than this").replace("{s}", seconds) };
  }
  return { warn: false, text: t("{s} s — holds for as long as the note is written").replace("{s}", seconds) };
}

// takesClef is the clef the recorded notes are shown in: the bass clef for
// an instrument that sits below middle C and the treble clef for one that
// sits above it, by the note in the middle of what has been recorded.
//
// One clef for the list and not one for each note, because it is one
// instrument: a cello's top notes are still a cello's, and a list that
// changed clef from row to row would have to be read a row at a time.
function takesClef(keys) {
  if (!keys.length) return "treble";
  const sorted = [...keys].sort((a, b) => a - b);
  return sorted[Math.floor((sorted.length - 1) / 2)] < 60 ? "bass" : "treble";
}

// takeStaff is a recorded note as a picture of it: the clef, the note where
// it is written, a sharp before it where it has one, and the ledger lines
// under or over it. In the terms knobPicture draws, where a place on the
// staff is counted in steps from its middle line.
//
// Sharps and no flats, as the name beside it says it: the key between A and
// B is A sharp in both.
function takeStaff(key, clef) {
  const letters = [0, 0, 1, 1, 2, 3, 3, 4, 4, 5, 5, 6];
  const sharp = [0, 1, 0, 1, 0, 0, 1, 0, 1, 0, 1, 0];
  const pc = ((key % 12) + 12) % 12;
  const place = 7 * (Math.floor(key / 12) - 1) + letters[pc];
  // The middle line is the B above middle C in the treble clef and the D
  // below it in the bass.
  const step = place - (clef === "bass" ? 22 : 34);
  const x = 5.6;
  const g = [clef === "bass" ? ["\ue062", 0.6, 2] : ["\ue050", 0.6, -2],
    ["\ue0a2", x, step]];
  if (sharp[pc]) g.push(["\ue262", x - 1.4, step]);
  const l = [];
  for (let s = 6; s <= step; s += 2) l.push([x - 0.4, s, x + 2.1, s, 0.16]);
  for (let s = -6; s >= step; s -= 2) l.push([x - 0.4, s, x + 2.1, s, 0.16]);
  // Tall enough for the note and a space beyond it, and never less than a
  // staff with room round it.
  return { g, l, z: 6, h: Math.max(8, Math.abs(step) + 3), step };
}

// How long a take may run before it is stopped for whoever forgot to: a
// note is a few seconds, and a microphone left open is a minute of room.
const takeLongest = 12;

// takePlayer plays a recording through the speakers, one at a time: a
// second one asked for stops the first.
const takePlayer = { now: null };

function stopTakePlaying() {
  if (!takePlayer.now) return;
  try {
    takePlayer.now.stop();
  } catch (_) {
    /* already at its end */
  }
  takePlayer.now = null;
}

async function playTakeSamples(samples, rate) {
  stopTakePlaying();
  wakeAudio();
  await audio.resume().catch(() => {});
  const buf = audio.createBuffer(1, Math.max(1, samples.length), rate);
  const ch = buf.getChannelData(0);
  for (let i = 0; i < samples.length; i++) ch[i] = samples[i] / 32768;
  const src = audio.createBufferSource();
  src.buffer = buf;
  src.connect(audio.destination);
  src.start();
  takePlayer.now = src;
}

// makeRequest is what is asked of the core when the window's button is
// pressed: the name, which instrument it is, the notes carried over from
// the instrument that was opened, and where it is to go.
//
// An instrument opened and saved under its own name goes back into the
// soundfont it came out of, that being what opening it and pressing Save
// says — and whatever else that soundfont holds stays as it is. Anything
// else is a soundfont of its own, and one that would land on a soundfont
// already there is asked about first: see makeSoundfontDialog.
function makeRequest(called, taken, opened, inPage, sound) {
  const p = new URLSearchParams({ name: called });
  if (sound) p.set("sound", sound);
  const kept = taken.filter((tk) => !tk.samples);
  if (kept.length) {
    p.set("from", kept[0].from);
    p.set("instrument", kept[0].of);
    p.set("keep", kept.map((tk) => tk.info.key).join(","));
  }
  if (inPage) p.set("as", "file");
  else if (opened && opened.name === called) p.set("into", opened.font);
  else p.set("exists", "ask");
  return p;
}

// askSoundfontThere is the question put when a soundfont of the name asked
// for is already there: what it holds, and whether to keep both or replace
// it. Keeping both is the answer offered, and nothing is the answer to
// closing the question.
function askSoundfontThere(there) {
  return ask({
    title: t("There is already a soundfont called {name}").replace("{name}", there.name),
    label: t("What to do"),
    value: "number",
    note: there.recorded
      ? t("It holds {what}. Replaced, that is gone.").replace("{what}", (there.holds || []).join("; "))
      : t("It was not recorded here: it is a soundfont that was downloaded or put in the folder. Replaced, it is gone."),
    options: [
      { value: "number", label: t("Keep both, and number the new one") },
      { value: "replace", label: t("Replace it") },
    ],
  });
}

// recordedKey is one recorded instrument as a tick box knows it: the
// soundfont it is in and its name there.
function recordedKey(inst) {
  return inst.font + "\n" + inst.name;
}

// makeSoundfontDialog records an instrument a note at a time and makes a
// soundfont of it, which the editor then plays through.
//
// It is also where one already recorded is come back to: the instruments
// recorded so far are listed, and one chosen has its notes put in the list
// to be heard, played again, taken away or added to. And where several are
// put into one soundfont: ticked in that list, and combined.
//
// Everything that decides anything is the core's: which note a take is,
// where it loops, how the notes are laid along the keyboard, and whether a
// name is taken. What is here is the window.
async function makeSoundfontDialog() {
  const dlg = $("#makefont");
  const recBtn = $("#makefont-rec");
  const makeBtn = $("#makefont-make");
  const level = $("#makefont-level");
  const said = $("#makefont-said");
  const list = $("#makefont-list");
  const name = $("#makefont-name");
  const have = $("#makefont-have");
  const haveList = $("#makefont-have-list");
  const isBtn = $("#makefont-is");
  const combineBtn = $("#makefont-combine");
  const inPage = !!state.info?.inBrowser;
  let taken = [];
  let recorded = [];   // the instruments already there
  let opened = null;   // the one of them whose notes are in the list
  let sound = "";      // which instrument this is, where it has been said
  let soundName = "";
  const ticked = new Set(); // the ones to be put in one soundfont
  let rec = null;
  let aim = null;      // the note being played again, where one is
  let busy = false;
  let made = null;

  const say = (msg) => { said.textContent = msg; };
  const calledNow = () => name.value.trim() || t("My instrument");
  const unsaved = () => taken.some((tk) => tk.samples);
  const button = (words, press) => {
    const b = document.createElement("button");
    b.type = "button";
    b.textContent = words;
    b.disabled = busy || !!rec;
    b.onclick = press;
    return b;
  };

  const draw = () => {
    // What is already recorded, each with its notes: to be seen before a
    // name is chosen for a new one, and to be opened.
    have.hidden = !recorded.length;
    haveList.textContent = "";
    for (const inst of recorded) {
      const li = document.createElement("li");
      const tick = document.createElement("input");
      tick.type = "checkbox";
      tick.checked = ticked.has(recordedKey(inst));
      tick.disabled = busy || !!rec;
      tick.setAttribute("aria-label", inst.name);
      tick.onchange = () => {
        if (tick.checked) ticked.add(recordedKey(inst));
        else ticked.delete(recordedKey(inst));
        draw();
      };
      const b = button("", () => open(inst));
      const on = opened && opened.font === inst.font && opened.name === inst.name;
      b.className = "makefont-inst" + (on ? " on" : "");
      const called = document.createElement("b");
      called.textContent = inst.name;
      // Which instrument it is and where it is kept, where that is not a
      // soundfont of its own; then its notes.
      const holds = document.createElement("span");
      holds.textContent = [inst.is,
        inst.alone ? "" : t("in {soundfont}").replace("{soundfont}", inst.in),
        inst.notes.join(" ")].filter(Boolean).join(" · ");
      b.append(called, holds);
      li.append(tick, b);
      haveList.append(li);
    }
    combineBtn.disabled = busy || !!rec || ticked.size < 2;
    isBtn.disabled = busy || !!rec;
    isBtn.textContent = soundName || t("Not said. Choose…");

    list.textContent = "";
    // The notes as they are written, and not only as they are called: A4
    // is a name, and where it sits on the staff is what a player reads.
    const clef = takesClef(taken.map((tk) => tk.info.key));
    for (const tk of taken) {
      const li = document.createElement("li");
      const pic = document.createElement("span");
      pic.className = "makefont-staff";
      pic.innerHTML = knobPicture(takeStaff(tk.info.key, clef));
      const words = document.createElement("div");
      const note = document.createElement("b");
      note.textContent = tk.info.name;
      const about = document.createElement("span");
      const what = takeSaid(tk.info);
      about.textContent = what.text;
      if (what.warn) about.className = "warn";
      words.append(note, about);
      const does = document.createElement("span");
      does.className = "makefont-does";
      does.append(
        button(t("Listen"), () => play(tk)),
        button(t("Record again"), () => start(tk.info.key)),
        button(t("Remove"), () => {
          taken = taken.filter((other) => other !== tk);
          draw();
        }));
      li.append(pic, words, does);
      list.append(li);
    }
    makeBtn.disabled = busy || !!rec || !taken.length;
    makeBtn.textContent = opened && opened.name === calledNow()
      ? t("Save the changes") : t("Create the soundfont");
    recBtn.disabled = busy;
    recBtn.textContent = rec ? t("Stop") : t("Record a note");
    recBtn.classList.toggle("on", !!rec);
  };

  // A note, heard. One just played is in hand; one from an instrument
  // already recorded is in its file, and is fetched the first time.
  const play = async (tk) => {
    let heard = tk.samples ? { samples: tk.samples, rate: tk.rate } : tk.heard;
    if (!heard) {
      const q = new URLSearchParams({ font: tk.from, instrument: tk.of, key: String(tk.info.key) });
      let res = null;
      try {
        res = await fetch("/api/soundfont/made?" + q.toString());
      } catch (e) {
        say(String(e.message || e));
        return;
      }
      if (!res.ok) {
        say((await res.text()).trim());
        return;
      }
      heard = {
        rate: Number(res.headers.get("X-Gscore-Rate")) || 44100,
        samples: new Int16Array(await res.arrayBuffer()),
      };
      tk.heard = heard;
    }
    await playTakeSamples(heard.samples, heard.rate);
  };

  // One of the instruments already recorded, opened: its notes in the list.
  const open = async (inst) => {
    if (busy || rec) return;
    if (unsaved()) {
      say(t("There are notes here that are not saved yet. Save them, or remove them, first."));
      return;
    }
    let res = null;
    try {
      res = await fetch("/api/soundfont/made?" +
        new URLSearchParams({ font: inst.font, instrument: inst.name }).toString());
    } catch (e) {
      say(String(e.message || e));
      return;
    }
    if (!res.ok) {
      say((await res.text()).trim());
      return;
    }
    const d = await res.json();
    stopTakePlaying();
    opened = { font: d.font, name: d.name };
    taken = (d.takes || []).map((info) => ({ info, from: d.font, of: d.name }));
    name.value = d.name;
    sound = d.sound || "";
    soundName = d.is || "";
    say(t("{name} is open. Listen to a note, record one again, or add new ones.").replace("{name}", d.name));
    draw();
  };

  // The end of a take: the samples go to the core, and what it heard goes
  // in the list.
  const finish = async () => {
    const mine = rec;
    const wanted = aim;
    rec = null;
    aim = null;
    const samples = mine.stop();
    busy = true;
    draw();
    say(t("Listening to what was played…"));
    let info = null;
    try {
      info = await readTake(samples, mine.rate);
    } catch (e) {
      say(String(e.message || e));
    }
    busy = false;
    if (info && info.error) {
      say(t("There was no sound in that. Is the microphone the right one, and near enough?"));
    } else if (info && !info.name) {
      say(t("No note could be heard in that. Play one steady note and try again."));
    } else if (info && wanted !== null && info.key !== wanted) {
      // Asked for one note and given another: nothing is changed, because
      // the note that was to be replaced has not been.
      const was = taken.find((tk) => tk.info.key === wanted);
      say(t("That was {heard}, not {wanted}, so nothing was changed.")
        .replace("{heard}", info.name).replace("{wanted}", was ? was.info.name : ""));
    } else if (info) {
      const again = taken.some((tk) => tk.info.key === info.key);
      taken = takeKept(taken, { samples, rate: mine.rate, info });
      say((again ? t("{note} recorded again, in place of the one before.")
                 : t("{note} recorded. Play the next one.")).replace("{note}", info.name));
    }
    level.style.width = "0";
    draw();
  };

  // The start of one: a new note, or with a key the note to be played again.
  const start = async (again) => {
    if (busy || rec) return;
    stopTakePlaying();
    // The button waits while the microphone opens, which the first time is
    // as long as somebody takes to answer whether it may. Pressed again in
    // that wait it started a second recording beside the first.
    busy = true;
    draw();
    say(t("Opening the microphone…"));
    let refused = null;
    try {
      await askForMicrophone();
    } catch (e) {
      refused = e;
    }
    busy = false;
    if (refused) {
      say(t("The microphone could not be opened:") + " " + String(refused.message || refused));
      draw();
      return;
    }
    // Closed while the question about the microphone was being answered.
    if (!dlg.open) {
      closeMicrophone();
      return;
    }
    level.classList.remove("over");
    aim = again === undefined ? null : again;
    rec = recordTake((peak, seconds) => {
      level.style.width = Math.min(100, Math.round(peak * 100)) + "%";
      level.classList.toggle("over", peak > 0.98);
      if (seconds > takeLongest && rec) void finish();
    });
    say(t("Listening — play the note, let it ring, then press Stop."));
    draw();
  };

  recBtn.onclick = async () => {
    if (busy) return;
    if (rec) await finish();
    else await start();
  };
  name.oninput = () => draw();

  // Which instrument this is a recording of, chosen from the list a staff's
  // instrument is chosen from. It is what a soundfont of several goes by: a
  // staff scored for a flute is played by the one in it that is a flute.
  isBtn.onclick = async () => {
    if (busy || rec) return;
    await instrumentOptions();
    const seen = new Set();
    const options = [{ value: "", label: t("Not said") }];
    for (const x of instrumentCatalogue || []) {
      if (x.percussion || seen.has(x.sound)) continue;
      seen.add(x.sound);
      options.push({ value: x.sound, label: x.name, group: x.group });
    }
    const got = await ask({
      title: t("Which instrument it is"),
      label: t("A staff scored for this one is played by it"),
      value: sound, options, search: true,
    });
    if (got === null) return;
    sound = got;
    soundName = got ? (options.find((o) => o.value === got) || {}).label || "" : "";
    draw();
  };

  // The ticked ones, put into one soundfont. Each goes in as it is, and
  // the soundfonts they come from are left where they were.
  combineBtn.onclick = async () => {
    if (busy || rec || ticked.size < 2) return;
    if (unsaved()) {
      say(t("There are notes here that are not saved yet. Save them, or remove them, first."));
      return;
    }
    const picked = recorded.filter((inst) => ticked.has(recordedKey(inst)));
    const called = await ask({
      title: t("Combine into one soundfont"),
      label: t("Called"),
      value: t("My instruments"),
      note: t("{n} instruments go into it, each as it is. A staff is played by the one in it that it is scored for, so each has to say which instrument it is.")
        .replace("{n}", String(picked.length)),
    });
    if (called === null) return;
    const p = new URLSearchParams({ name: called.trim() || t("My instruments"), exists: "ask" });
    const send = () => fetch("/api/soundfont/combine?" + p.toString(), {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ instruments: picked.map((inst) => ({ font: inst.font, name: inst.name })) }),
    });
    busy = true;
    draw();
    say(t("Making the soundfont…"));
    let res = null;
    try {
      res = await send();
      if (res.status === 409) {
        const what = await askSoundfontThere(await res.json());
        if (!what) {
          busy = false;
          say("");
          draw();
          return;
        }
        p.set("exists", what);
        res = await send();
      }
    } catch (e) {
      say(String(e.message || e));
      res = null;
    }
    if (res && !res.ok) say((await res.text()).trim());
    if (res && res.ok) {
      const d = await res.json();
      made = d.font;
      made.words = `Playing through ${d.font.name}, which holds ${d.instruments} instruments` +
        ((d.unfound || []).length
          ? `. No staff will find ${d.unfound.join(", ")}: open it and say which instrument it is, or it is a second of its kind`
          : "");
    }
    busy = false;
    draw();
    if (made) dlg.close();
  };

  const send = (p) => fetch("/api/soundfont/make?" + p.toString(), {
    method: "POST",
    headers: { "Content-Type": "application/octet-stream" },
    body: takesBody(taken.filter((tk) => tk.samples)),
  });

  makeBtn.onclick = async () => {
    if (busy || rec || !taken.length) return;
    stopTakePlaying();
    const called = calledNow();
    const p = makeRequest(called, taken, opened, inPage, sound);
    busy = true;
    draw();
    say(t("Making the soundfont…"));
    let res = null;
    try {
      res = await send(p);
      // One of that name is there already, and it is not the one that was
      // opened. Nothing has been written: what is there is said, and
      // replacing it is something to choose.
      if (res.status === 409) {
        const what = await askSoundfontThere(await res.json());
        if (!what) {
          busy = false;
          say("");
          draw();
          return;
        }
        p.set("exists", what);
        res = await send(p);
      }
    } catch (e) {
      say(String(e.message || e));
      res = null;
    }
    if (res && !res.ok) say((await res.text()).trim());
    if (res && res.ok) {
      // In a page it comes back as the file, to be kept by the page.
      made = inPage
        ? { name: called, bytes: await res.arrayBuffer() }
        : (await res.json()).font;
      made.notes = taken.length;
    }
    busy = false;
    draw();
    if (made) dlg.close();
  };

  $("#makefont-cancel").onclick = () => dlg.close();
  // Escape is not let throw an evening's recording away: with notes in the
  // list that are saved nowhere the window closes by its buttons, which say
  // what they do.
  dlg.oncancel = (ev) => {
    if (!unsaved() && !rec) return;
    ev.preventDefault();
    say(t("Press Cancel to close this and throw the recordings away."));
  };

  name.value = "";
  name.placeholder = t("My instrument");
  sound = "";
  soundName = "";
  level.style.width = "0";
  say("");
  draw();
  // What has been recorded before, asked for as the window opens. Not in a
  // page, which keeps the one instrument and has no folder of them.
  if (!inPage) {
    try {
      const res = await fetch("/api/soundfont/made");
      if (res.ok) recorded = (await res.json()).recorded || [];
    } catch (_) {
      /* a list that could not be read is a window without one */
    }
    draw();
  }
  await new Promise((resolve) => {
    const done = () => {
      dlg.removeEventListener("close", done);
      resolve();
    };
    dlg.addEventListener("close", done);
    dlg.showModal();
  });
  if (rec) {
    rec.stop();
    rec = null;
  }
  stopTakePlaying();
  // Unless the notes are being sung in as well, which is listening to it.
  if (!voiceIn.on) closeMicrophone();
  if (!made) return;

  if (inPage) {
    // Kept under an address of its own, so that the next visit finds it
    // where it would find one that was downloaded.
    const url = new URL("made/" + encodeURIComponent(made.name) + ".sf2", location.href).href;
    const kept = await keepInstruments(url, made.bytes);
    pageFont.loaded = false;
    if (!(await giveInstrumentsToCore(made.bytes, made.name))) return;
    if (kept) pageFont.url = url;
  } else {
    record.fonts = [made, ...record.fonts.filter((f) => f.path !== made.path)];
    record.font = made.path;
    await saveSetting("playbackFont", made.path);
  }
  status(made.words || `Playing through ${made.name}, made of ${made.notes} recorded ` +
    (made.notes === 1 ? "note" : "notes"));
}

/* ---------- starting ---------- */

// The editor starts here, at the end of its last piece, and nowhere before.
//
// main was called from the middle of app.js while that was one file, which
// worked because a script's functions all exist before any of it runs. In
// pieces that is no longer so: started from an earlier one, main would run
// with the pieces after it not yet read, and whatever it reached for in them
// would not be there.
main();
