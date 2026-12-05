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
    throw new Error("this browser will not let a page listen");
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

/* ---------- starting ---------- */

// The editor starts here, at the end of its last piece, and nowhere before.
//
// main was called from the middle of app.js while that was one file, which
// worked because a script's functions all exist before any of it runs. In
// pieces that is no longer so: started from an earlier one, main would run
// with the pieces after it not yet read, and whatever it reached for in them
// would not be there.
main();
